package users

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/reh3376/career-site/services/api/internal/pmquery"
	"github.com/reh3376/career-site/services/api/internal/pmworkflow"
)

// PMWQueryPage is one page of a compiled query (FR-PMD-18).
type PMWQueryPage struct {
	// AsOf is the moment the query reads: the one given, or for a first
	// page the database's clock when the page was read.
	AsOf time.Time
	// Rows are the rows asked for, in order. Each is the plan's columns
	// followed by the row's sort key, every value of it as text or nil.
	// A grouped plan's rows are its groups, and each ends with one value
	// more: how many respondents the group holds.
	Rows [][]any
	// Total is every row the question matches as of AsOf; nil unless
	// asked for.
	Total *int
	// For a grouped plan: LeftOut is how many groups hold fewer
	// respondents than the plan's minimum and so are in no page,
	// LeftOutHeld how many respondents those groups hold between them,
	// Matched how many respondents the question matches in all, and
	// OfEnough how many groups hold at least the minimum, before any
	// having. The last three are for deciding what may be said, and are
	// never themselves served.
	LeftOut, LeftOutHeld, Matched, OfEnough int
	// Counts is the scope's respondents as of AsOf by review status
	// (the empty status as "unreviewed"), and Forms their form versions,
	// in order. Together with AsOf they are what a snapshot hash is
	// made of.
	Counts map[string]int
	Forms  []string
}

// ErrQueryTooExpensive is a query whose statement ran past its time.
var ErrQueryTooExpensive = errors.New("pm data: query ran past its time limit")

// PMWRunQuery runs one page of a plan.
//
// Everything is read in one transaction that is read-only and
// repeatable-read. Read-only, because a query engine that takes its
// shape from a caller should not be able to write whatever it is
// handed, and here the database refuses on its behalf. Repeatable-read,
// because a page, its total and the snapshot's counts are three
// statements that have to describe one state.
//
// asOf is nil for a first page, which reads the database's clock and
// fixes it; later pages pass the first page's back. The plan's own
// statements hold every row to it. timeout is the longest any one
// statement may run.
func (r *Repo) PMWRunQuery(
	ctx context.Context, p *pmquery.Plan,
	asOf *time.Time, after []*string, rows int, total bool, timeout time.Duration,
) (*PMWQueryPage, error) {
	_, filter, err := pmworkflow.DataScopeFilter(p.Scope)
	if err != nil {
		return nil, err
	}
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return nil, fmt.Errorf("pm data: query: begin: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	// SET takes no parameters; the value is a number this function made.
	if _, err := tx.Exec(ctx, fmt.Sprintf("SET LOCAL statement_timeout = %d", max(timeout.Milliseconds(), 1))); err != nil {
		return nil, fmt.Errorf("pm data: query: timeout: %w", err)
	}

	out := &PMWQueryPage{Counts: map[string]int{}}
	if asOf != nil {
		out.AsOf = *asOf
	} else if err := tx.QueryRow(ctx, "SELECT clock_timestamp()").Scan(&out.AsOf); err != nil {
		// The first statement of the transaction, so the clock is read
		// at or after the moment its snapshot is taken: every row the
		// snapshot holds was committed, and so stamped, before it.
		return nil, fmt.Errorf("pm data: query: clock: %w", err)
	}

	q, args, err := p.Page(out.AsOf, after, rows)
	if err != nil {
		return nil, err
	}
	res, err := tx.Query(ctx, q, args...)
	if err != nil {
		return nil, queryErr(ctx, "page", err)
	}
	for res.Next() {
		v, err := res.Values()
		if err != nil {
			res.Close()
			return nil, queryErr(ctx, "page row", err)
		}
		out.Rows = append(out.Rows, v)
	}
	res.Close()
	if err := res.Err(); err != nil {
		return nil, queryErr(ctx, "page", err)
	}

	if total {
		q, args := p.Count(out.AsOf)
		var n int
		if err := tx.QueryRow(ctx, q, args...).Scan(&n); err != nil {
			return nil, queryErr(ctx, "count", err)
		}
		out.Total = &n
	}

	if p.Grouped() {
		q, args := p.Stats(out.AsOf)
		if err := tx.QueryRow(ctx, q, args...).Scan(&out.LeftOut, &out.LeftOutHeld, &out.Matched, &out.OfEnough); err != nil {
			return nil, queryErr(ctx, "left out", err)
		}
	}

	stats, err := tx.Query(ctx, `
    SELECT CASE WHEN review_status = '' THEN 'unreviewed' ELSE review_status END, form_version, count(*)
      FROM v_pmw_respondents
     WHERE (`+filter+`) AND updated_at <= $1
     GROUP BY 1, 2`, out.AsOf)
	if err != nil {
		return nil, queryErr(ctx, "snapshot", err)
	}
	defer stats.Close()
	for stats.Next() {
		var status, form string
		var n int
		if err := stats.Scan(&status, &form, &n); err != nil {
			return nil, queryErr(ctx, "snapshot row", err)
		}
		out.Counts[status] += n
		if !slices.Contains(out.Forms, form) {
			out.Forms = append(out.Forms, form)
		}
	}
	if err := stats.Err(); err != nil {
		return nil, queryErr(ctx, "snapshot", err)
	}
	slices.Sort(out.Forms)
	return out, nil
}

// queryErr names a failed statement, and tells one the time limit
// stopped (SQLSTATE 57014, query_canceled) from every other failure. A
// caller who hung up cancels a statement with the same code, so the
// time limit is only blamed while the request is still alive.
func queryErr(ctx context.Context, what string, err error) error {
	var pg *pgconn.PgError
	if ctx.Err() == nil && errors.As(err, &pg) && pg.Code == "57014" {
		return ErrQueryTooExpensive
	}
	return fmt.Errorf("pm data: query: %s: %w", what, err)
}
