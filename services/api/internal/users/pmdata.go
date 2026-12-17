package users

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/reh3376/career-site/services/api/internal/pmworkflow"
)

// What the PM data API reads (FSD §5.18).
//
// Every query here is against a v_pmw_* view or pmw_instruments, never
// a pmw_* table: the views are the one definition of what a dataset
// holds and of what curated and usable mean, and they carry no
// follow-up address, no curator's note and no review history. A filter
// is always one of pmworkflow.DataScopeFilter's, which never lets an
// excluded response through.

// PMWCursor is a place in a keyset-ordered list: the time and id of the
// last row a caller was given.
type PMWCursor struct {
	At time.Time
	ID string
}

// PMWDataColumns is a dataset's columns, in the order a row carries
// them, read off the view itself so it cannot drift from the export.
func (r *Repo) PMWDataColumns(ctx context.Context, dataset string) ([]string, error) {
	view, ok := pmworkflow.Datasets[dataset]
	if !ok {
		return nil, fmt.Errorf("%w: unknown dataset %q", pmworkflow.ErrInvalid, dataset)
	}
	rows, err := r.pool.Query(ctx, "SELECT * FROM "+view+" WHERE false")
	if err != nil {
		return nil, fmt.Errorf("pm data: columns of %s: %w", view, err)
	}
	defer rows.Close()
	cols := make([]string, 0, len(rows.FieldDescriptions()))
	for _, f := range rows.FieldDescriptions() {
		cols = append(cols, f.Name)
	}
	return cols, rows.Err()
}

// PMWDataCounts is respondents by review status at one scope. The empty
// status, not yet reviewed, comes back as "unreviewed".
func (r *Repo) PMWDataCounts(ctx context.Context, scope string) (map[string]int, error) {
	_, filter, err := pmworkflow.DataScopeFilter(scope)
	if err != nil {
		return nil, err
	}
	rows, err := r.pool.Query(ctx, `
    SELECT CASE WHEN review_status = '' THEN 'unreviewed' ELSE review_status END, count(*)
      FROM v_pmw_respondents WHERE (`+filter+`) GROUP BY 1`)
	if err != nil {
		return nil, fmt.Errorf("pm data: counts: %w", err)
	}
	defer rows.Close()
	out := map[string]int{}
	for rows.Next() {
		var status string
		var n int
		if err := rows.Scan(&status, &n); err != nil {
			return nil, fmt.Errorf("pm data: counts row: %w", err)
		}
		out[status] = n
	}
	return out, rows.Err()
}

// anyScope is the filter for a row readable at any of some scopes.
func anyScope(scopes []string) (string, error) {
	if len(scopes) == 0 {
		return "", fmt.Errorf("%w: no scope", pmworkflow.ErrInvalid)
	}
	parts := make([]string, 0, len(scopes))
	for _, s := range scopes {
		_, f, err := pmworkflow.DataScopeFilter(s)
		if err != nil {
			return "", err
		}
		parts = append(parts, "("+f+")")
	}
	return strings.Join(parts, " OR "), nil
}

// PMWDataVersions is the form and consent versions among the
// respondents readable at any of the scopes, and when one of them last
// changed (nil when there are none).
func (r *Repo) PMWDataVersions(ctx context.Context, scopes []string) (forms, consents []string, maxUpdated *time.Time, err error) {
	filter, err := anyScope(scopes)
	if err != nil {
		return nil, nil, nil, err
	}
	err = r.pool.QueryRow(ctx, `
    SELECT COALESCE(array_agg(DISTINCT form_version ORDER BY form_version), '{}'),
           COALESCE(array_agg(DISTINCT consent_version ORDER BY consent_version), '{}'),
           max(updated_at)
      FROM v_pmw_respondents WHERE `+filter).Scan(&forms, &consents, &maxUpdated)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("pm data: versions: %w", err)
	}
	return forms, consents, maxUpdated, nil
}

// PMWDataPage is one page of respondents at a scope, oldest change
// first, as row objects keyed by the view's column names.
//
// The order is (updated_at, user_id), and a page starts after the
// cursor, so a caller walking the pages sees every row once even while
// rows are being judged: a row that changes moves to the end and is
// seen again there, which is what "changed since" should do. next is
// nil on the last page.
func (r *Repo) PMWDataPage(
	ctx context.Context, scope string,
	since *time.Time, formVersion string,
	after *PMWCursor, limit int, withhold []string,
) (rows []map[string]any, next *PMWCursor, err error) {
	_, filter, err := pmworkflow.DataScopeFilter(scope)
	if err != nil {
		return nil, nil, err
	}
	var afterAt *time.Time
	afterID := ""
	if after != nil {
		afterAt, afterID = &after.At, after.ID
	}
	header, raw, err := r.pmwQuery(ctx, `
    SELECT * FROM v_pmw_respondents
     WHERE (`+filter+`)
       AND ($1::timestamptz IS NULL OR updated_at > $1)
       AND ($2 = '' OR form_version = $2)
       AND ($3::timestamptz IS NULL OR (updated_at, user_id) > ($3, $4))
     ORDER BY updated_at, user_id
     LIMIT $5`, since, formVersion, afterAt, afterID, limit+1)
	if err != nil {
		return nil, nil, fmt.Errorf("pm data: page: %w", err)
	}
	// The cursor is read off the whole row; what the caller may not
	// read comes off after.
	rows, next, err = pageOf(header, raw, limit, "updated_at")
	for _, row := range rows {
		for _, name := range withhold {
			delete(row, name)
		}
	}
	return rows, next, err
}

// PMWDataRespondent is one respondent with every dataset nested, if it
// is readable at any of the scopes. ErrNotFound otherwise, whatever the
// reason: outside the scopes, excluded, withdrawn, or never there.
func (r *Repo) PMWDataRespondent(ctx context.Context, scopes []string, publicID string, withhold []string) (map[string]any, error) {
	filter, err := anyScope(scopes)
	if err != nil {
		return nil, err
	}
	docs, err := r.pmwDocs(ctx, filter, []string{publicID}, withhold)
	if err != nil {
		return nil, err
	}
	if len(docs) == 0 {
		return nil, ErrNotFound
	}
	return docs[0], nil
}

// PMWStoredInstrument is an instrument as it was served: the one a form
// version names, or the newest stored when the version is empty.
type PMWStoredInstrument struct {
	FormVersion, ConsentVersion string
	Definition                  []byte
	FirstServedAt               time.Time
}

// PMWInstrument reads a stored instrument, or ErrNotFound.
func (r *Repo) PMWInstrument(ctx context.Context, formVersion string) (*PMWStoredInstrument, error) {
	var in PMWStoredInstrument
	err := r.pool.QueryRow(ctx, `
    SELECT form_version, consent_version, definition, first_served_at
      FROM pmw_instruments
     WHERE ($1 = '' OR form_version = $1)
     ORDER BY first_served_at DESC, form_version DESC
     LIMIT 1`, formVersion).Scan(&in.FormVersion, &in.ConsentVersion, &in.Definition, &in.FirstServedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("pm data: instrument: %w", err)
	}
	return &in, nil
}

// PMWInstruments is every stored instrument, oldest first: the order
// the codebook compares versions in.
func (r *Repo) PMWInstruments(ctx context.Context) ([]PMWStoredInstrument, error) {
	rows, err := r.pool.Query(ctx, `
    SELECT form_version, consent_version, definition, first_served_at
      FROM pmw_instruments
     ORDER BY first_served_at, form_version`)
	if err != nil {
		return nil, fmt.Errorf("pm data: instruments: %w", err)
	}
	defer rows.Close()
	var out []PMWStoredInstrument
	for rows.Next() {
		var in PMWStoredInstrument
		if err := rows.Scan(&in.FormVersion, &in.ConsentVersion, &in.Definition, &in.FirstServedAt); err != nil {
			return nil, fmt.Errorf("pm data: instruments row: %w", err)
		}
		out = append(out, in)
	}
	return out, rows.Err()
}

// PMWVersionCount is how many respondents readable at a scope answered
// one form version, and when the last of them submitted.
type PMWVersionCount struct {
	Respondents     int
	LastSubmittedAt time.Time
}

// PMWVersionCounts is respondents by form version at one scope.
func (r *Repo) PMWVersionCounts(ctx context.Context, scope string) (map[string]PMWVersionCount, error) {
	_, filter, err := pmworkflow.DataScopeFilter(scope)
	if err != nil {
		return nil, err
	}
	rows, err := r.pool.Query(ctx, `
    SELECT form_version, count(*), max(submitted_at)
      FROM v_pmw_respondents WHERE (`+filter+`) GROUP BY 1`)
	if err != nil {
		return nil, fmt.Errorf("pm data: version counts: %w", err)
	}
	defer rows.Close()
	out := map[string]PMWVersionCount{}
	for rows.Next() {
		var v string
		var c PMWVersionCount
		if err := rows.Scan(&v, &c.Respondents, &c.LastSubmittedAt); err != nil {
			return nil, fmt.Errorf("pm data: version counts row: %w", err)
		}
		out[v] = c
	}
	return out, rows.Err()
}

// PMWRemovals is one page of the ids that have left a scope, oldest
// first: user_id, removed_at and reason, and nothing else.
func (r *Repo) PMWRemovals(
	ctx context.Context, scope string,
	since *time.Time, after *PMWCursor, limit int,
) (rows []map[string]any, next *PMWCursor, err error) {
	col, err := pmworkflow.RemovalColumn(scope)
	if err != nil {
		return nil, nil, err
	}
	var afterAt *time.Time
	afterID := ""
	if after != nil {
		afterAt, afterID = &after.At, after.ID
	}
	header, raw, err := r.pmwQuery(ctx, `
    SELECT user_id, removed_at, reason FROM v_pmw_removals
     WHERE `+col+`
       AND ($1::timestamptz IS NULL OR removed_at > $1)
       AND ($2::timestamptz IS NULL OR (removed_at, user_id) > ($2, $3))
     ORDER BY removed_at, user_id
     LIMIT $4`, since, afterAt, afterID, limit+1)
	if err != nil {
		return nil, nil, fmt.Errorf("pm data: removals: %w", err)
	}
	return pageOf(header, raw, limit, "removed_at")
}

// pmwQuery runs a query and returns its column names and raw rows.
func (r *Repo) pmwQuery(ctx context.Context, q string, args ...any) ([]string, [][]any, error) {
	rows, err := r.pool.Query(ctx, q, args...)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	header := make([]string, 0, len(rows.FieldDescriptions()))
	for _, f := range rows.FieldDescriptions() {
		header = append(header, f.Name)
	}
	var out [][]any
	for rows.Next() {
		v, err := rows.Values()
		if err != nil {
			return nil, nil, err
		}
		out = append(out, v)
	}
	return header, out, rows.Err()
}

// pageOf turns limit+1 raw rows into a page of row objects and the
// cursor for the next one, taken from the last row kept. The cursor
// reads the raw time, not the row object's: a row object carries times
// to the second, and a cursor cut to the second would skip rows.
func pageOf(header []string, raw [][]any, limit int, timeCol string) ([]map[string]any, *PMWCursor, error) {
	more := len(raw) > limit
	if more {
		raw = raw[:limit]
	}
	out := make([]map[string]any, 0, len(raw))
	for _, row := range raw {
		out = append(out, rowMap(header, row))
	}
	if !more || len(raw) == 0 {
		return out, nil, nil
	}
	ti, ii := indexOf(header, timeCol), indexOf(header, "user_id")
	if ti < 0 || ii < 0 {
		return nil, nil, fmt.Errorf("pm data: no %s or user_id column to page on", timeCol)
	}
	last := raw[len(raw)-1]
	at, ok1 := last[ti].(time.Time)
	id, ok2 := last[ii].(string)
	if !ok1 || !ok2 {
		return nil, nil, fmt.Errorf("pm data: cursor columns have unexpected types %T, %T", last[ti], last[ii])
	}
	return out, &PMWCursor{At: at, ID: id}, nil
}
