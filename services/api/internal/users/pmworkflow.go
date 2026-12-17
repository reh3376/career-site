package users

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/reh3376/career-site/services/api/internal/pmworkflow"
)

// The PM workflow review's storage (docs/fsd-pm-workflow.md).
//
// Writes go to the pmw_* tables; every read that leaves the server as a
// dataset goes through the v_pmw_* views, which are the one definition
// of what a dataset contains and of what "usable" and "curated" mean.
// Nothing here re-derives either.

// PMWSummary is one row of the admin list.
type PMWSummary struct {
	PublicID       string
	SubmittedAt    time.Time
	FormVersion    string
	Role, FirmSize string
	// Company is the name as given, or as the owner corrected it;
	// CompanyKey is what it groups under. Both empty for a response to
	// a form version before the question existed.
	Company, CompanyKey string
	ReviewStatus        string
	ReviewReason        string
	AnsweredTasks       int
	SecondsToComplete   int
	HasContact          bool
	Synthetic           bool
}

// PMWReviewEvent is one entry in a response's history: a judgement
// (Kind "review"), or the response marked as a test run ("test") or as
// a real response ("real"), or its company corrected ("company"), when
// Status and Reason are the verdict it already had.
type PMWReviewEvent struct {
	Kind, Status, Reason, Note, ReviewerEmail string
	CreatedAt                                 time.Time
}

// PMWDetail is one response in full, for the admin detail page.
type PMWDetail struct {
	Summary        PMWSummary
	ConsentVersion string
	Response       pmworkflow.Response
	ReviewNote     string
	History        []PMWReviewEvent
}

// PMWDataset is a rendered export.
type PMWDataset struct {
	Filename    string
	ContentType string
	Content     string
	Rows        int
	Respondents int
}

// PMWInsert stores one checked response and returns its public id.
//
// One transaction: a respondent row without its answers would be a
// response that looks complete and is not. The instrument row is
// written on first use of a version and never updated, so every
// response points at the instrument and consent text it answered.
func (r *Repo) PMWInsert(ctx context.Context, in *pmworkflow.Instrument, definition []byte, resp *pmworkflow.Response) (string, error) {
	publicID, err := pmworkflow.NewPublicID()
	if err != nil {
		return "", err
	}
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return "", fmt.Errorf("pm workflow: begin: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if _, err := tx.Exec(ctx, `
		INSERT INTO pmw_instruments (form_version, consent_version, consent_text, definition)
		VALUES ($1, $2, $3, $4)
		ON CONFLICT (form_version) DO NOTHING`,
		in.FormVersion, in.ConsentVersion, in.ConsentText(), definition); err != nil {
		return "", fmt.Errorf("pm workflow: instrument: %w", err)
	}

	var started *time.Time
	var secs *int
	now := time.Now()
	if !resp.StartedAt.IsZero() && resp.StartedAt.Before(now) {
		s := resp.StartedAt
		started = &s
		d := int(now.Sub(s).Seconds())
		secs = &d
	}
	p := resp.Profile

	var id int64
	if err := tx.QueryRow(ctx, `
		INSERT INTO pmw_respondents (public_id, form_version, consent_version, consented_at, started_at,
		  submitted_at, seconds_to_complete, is_synthetic, role, role_other, firm_size, years_pm,
		  active_jobs, job_size, job_types, support, time_split_other, notes, company, company_key)
		VALUES ($1, $2, $3, $4, $5, $4, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19)
		RETURNING id`,
		publicID, resp.FormVersion, resp.ConsentVersion, now, started, secs, resp.Synthetic,
		p.Role, p.RoleOther, p.FirmSize, p.YearsPM, p.ActiveJobs, p.JobSize, p.JobTypes, p.Support,
		resp.TimeSplitOther, resp.Notes, p.Company, p.CompanyKey).Scan(&id); err != nil {
		return "", fmt.Errorf("pm workflow: respondent: %w", err)
	}

	b := &pgx.Batch{}
	for _, t := range resp.Tasks {
		b.Queue(`INSERT INTO pmw_task_answers (respondent_id, task_id, section_id, task_group, task_text, is_added,
			position, kcr, frequency, hours, hours_unit, tools, pain, note)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14)`,
			id, t.TaskID, t.SectionID, t.Group, t.Text, t.Added, t.Position, t.KCR, t.Frequency, t.Hours,
			t.HoursUnit, t.Tools, t.Pain, t.Note)
	}
	for _, t := range resp.Tools {
		b.Queue(`INSERT INTO pmw_tool_answers (respondent_id, tool_id, tool_name, is_added, position, uses,
			product, used_for, hours, frustration) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)`,
			id, t.ToolID, t.Name, t.Added, t.Position, t.Uses, t.Product, t.UsedFor, t.Hours, t.Frustration)
	}
	for _, s := range resp.TimeSplit {
		b.Queue(`INSERT INTO pmw_time_split (respondent_id, split_id, activity, position, percent)
			VALUES ($1,$2,$3,$4,$5)`, id, s.SplitID, s.Activity, s.Position, s.Percent)
	}
	for _, o := range resp.Open {
		b.Queue(`INSERT INTO pmw_open_answers (respondent_id, question_id, question_text, position, answer)
			VALUES ($1,$2,$3,$4,$5)`, id, o.QuestionID, o.Question, o.Position, o.Answer)
	}
	if resp.ContactEmail != "" {
		b.Queue(`INSERT INTO pmw_contacts (respondent_id, email, wants_followup) VALUES ($1,$2,$3)`,
			id, resp.ContactEmail, resp.WantsFollowup)
	}
	if b.Len() > 0 {
		if err := tx.SendBatch(ctx, b).Close(); err != nil {
			return "", fmt.Errorf("pm workflow: answers: %w", err)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return "", fmt.Errorf("pm workflow: commit: %w", err)
	}
	return publicID, nil
}

const pmwSummarySelect = `
	SELECT r.public_id, r.submitted_at, r.form_version, r.role, r.firm_size, r.review_status, r.review_reason,
	  (SELECT count(*) FROM pmw_task_answers t WHERE t.respondent_id = r.id),
	  coalesce(r.seconds_to_complete, 0),
	  EXISTS (SELECT 1 FROM pmw_contacts c WHERE c.respondent_id = r.id),
	  r.is_synthetic, r.company, r.company_key
	FROM pmw_respondents r`

func scanPMWSummary(row pgx.Row) (PMWSummary, error) {
	var s PMWSummary
	err := row.Scan(&s.PublicID, &s.SubmittedAt, &s.FormVersion, &s.Role, &s.FirmSize, &s.ReviewStatus,
		&s.ReviewReason, &s.AnsweredTasks, &s.SecondsToComplete, &s.HasContact, &s.Synthetic,
		&s.Company, &s.CompanyKey)
	return s, err
}

// PMWList returns responses newest first, at most 500, filtered by
// review status ("", "all", "unreviewed" or a status), with counts per
// status across every real response. Real responses only, unless
// includeSynthetic adds the test runs or testRuns lists them alone.
// companyKey, when given, narrows the list to one company.
func (r *Repo) PMWList(ctx context.Context, status string, includeSynthetic, testRuns bool, companyKey string) ([]PMWSummary, map[string]int, error) {
	var where []string
	var args []any
	if companyKey != "" {
		args = append(args, companyKey)
		where = append(where, fmt.Sprintf("r.company_key = $%d", len(args)))
	}
	switch status {
	case "", "all":
	case "unreviewed":
		where = append(where, "r.review_status = ''")
	default:
		args = append(args, status)
		where = append(where, fmt.Sprintf("r.review_status = $%d", len(args)))
	}
	switch {
	case testRuns:
		where = append(where, "r.is_synthetic")
	case !includeSynthetic:
		where = append(where, "NOT r.is_synthetic")
	}
	q := pmwSummarySelect
	if len(where) > 0 {
		q += " WHERE " + strings.Join(where, " AND ")
	}
	q += " ORDER BY r.submitted_at DESC LIMIT 500"

	rows, err := r.pool.Query(ctx, q, args...)
	if err != nil {
		return nil, nil, fmt.Errorf("pm workflow: list: %w", err)
	}
	var out []PMWSummary
	for rows.Next() {
		s, err := scanPMWSummary(rows)
		if err != nil {
			rows.Close()
			return nil, nil, fmt.Errorf("pm workflow: list scan: %w", err)
		}
		out = append(out, s)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, nil, fmt.Errorf("pm workflow: list rows: %w", err)
	}

	counts := map[string]int{}
	crow, err := r.pool.Query(ctx,
		`SELECT review_status, count(*) FROM pmw_respondents WHERE NOT is_synthetic GROUP BY review_status`)
	if err != nil {
		return nil, nil, fmt.Errorf("pm workflow: counts: %w", err)
	}
	defer crow.Close()
	for crow.Next() {
		var st string
		var n int
		if err := crow.Scan(&st, &n); err != nil {
			return nil, nil, fmt.Errorf("pm workflow: counts scan: %w", err)
		}
		counts[st] = n
	}
	return out, counts, crow.Err()
}

// PMWSummaryByID returns one list row.
func (r *Repo) PMWSummaryByID(ctx context.Context, publicID string) (PMWSummary, error) {
	s, err := scanPMWSummary(r.pool.QueryRow(ctx, pmwSummarySelect+" WHERE r.public_id = $1", publicID))
	if errors.Is(err, pgx.ErrNoRows) {
		return s, ErrNotFound
	}
	if err != nil {
		return s, fmt.Errorf("pm workflow: summary: %w", err)
	}
	return s, nil
}

// PMWGet returns one response in full.
func (r *Repo) PMWGet(ctx context.Context, publicID string) (*PMWDetail, error) {
	sum, err := r.PMWSummaryByID(ctx, publicID)
	if err != nil {
		return nil, err
	}
	d := &PMWDetail{Summary: sum}
	resp := &d.Response
	var id int64
	var email *string
	var followup *bool
	if err := r.pool.QueryRow(ctx, `
		SELECT r.id, r.form_version, r.consent_version, r.role, r.role_other, r.firm_size, r.years_pm,
		  r.active_jobs, r.job_size, r.job_types, r.support, r.time_split_other, r.notes, r.review_note,
		  c.email, c.wants_followup, r.company, r.company_key
		FROM pmw_respondents r LEFT JOIN pmw_contacts c ON c.respondent_id = r.id
		WHERE r.public_id = $1`, publicID).Scan(
		&id, &resp.FormVersion, &d.ConsentVersion, &resp.Profile.Role, &resp.Profile.RoleOther,
		&resp.Profile.FirmSize, &resp.Profile.YearsPM, &resp.Profile.ActiveJobs, &resp.Profile.JobSize,
		&resp.Profile.JobTypes, &resp.Profile.Support, &resp.TimeSplitOther, &resp.Notes, &d.ReviewNote,
		&email, &followup, &resp.Profile.Company, &resp.Profile.CompanyKey); err != nil {
		return nil, fmt.Errorf("pm workflow: get: %w", err)
	}
	resp.ConsentVersion = d.ConsentVersion
	if email != nil {
		resp.ContactEmail = *email
	}
	if followup != nil {
		resp.WantsFollowup = *followup
	}

	if err := collect(ctx, r, `SELECT task_id, section_id, task_group, task_text, is_added, position, kcr,
		frequency, hours::float8, hours_unit, tools, pain::int, note
		FROM pmw_task_answers WHERE respondent_id = $1 ORDER BY position`, id, func(row pgx.Rows) error {
		var t pmworkflow.TaskAnswer
		if err := row.Scan(&t.TaskID, &t.SectionID, &t.Group, &t.Text, &t.Added, &t.Position, &t.KCR,
			&t.Frequency, &t.Hours, &t.HoursUnit, &t.Tools, &t.Pain, &t.Note); err != nil {
			return err
		}
		resp.Tasks = append(resp.Tasks, t)
		return nil
	}); err != nil {
		return nil, err
	}
	if err := collect(ctx, r, `SELECT tool_id, tool_name, is_added, position, uses, product, used_for,
		hours::float8, frustration FROM pmw_tool_answers WHERE respondent_id = $1 ORDER BY position`, id,
		func(row pgx.Rows) error {
			var t pmworkflow.ToolAnswer
			if err := row.Scan(&t.ToolID, &t.Name, &t.Added, &t.Position, &t.Uses, &t.Product, &t.UsedFor,
				&t.Hours, &t.Frustration); err != nil {
				return err
			}
			resp.Tools = append(resp.Tools, t)
			return nil
		}); err != nil {
		return nil, err
	}
	if err := collect(ctx, r, `SELECT split_id, activity, position, percent FROM pmw_time_split
		WHERE respondent_id = $1 ORDER BY position`, id, func(row pgx.Rows) error {
		var s pmworkflow.SplitAnswer
		if err := row.Scan(&s.SplitID, &s.Activity, &s.Position, &s.Percent); err != nil {
			return err
		}
		resp.TimeSplit = append(resp.TimeSplit, s)
		return nil
	}); err != nil {
		return nil, err
	}
	if err := collect(ctx, r, `SELECT question_id, question_text, position, answer FROM pmw_open_answers
		WHERE respondent_id = $1 ORDER BY position`, id, func(row pgx.Rows) error {
		var o pmworkflow.OpenAnswer
		if err := row.Scan(&o.QuestionID, &o.Question, &o.Position, &o.Answer); err != nil {
			return err
		}
		resp.Open = append(resp.Open, o)
		return nil
	}); err != nil {
		return nil, err
	}
	if err := collect(ctx, r, `SELECT e.kind, e.status, e.reason, e.note, coalesce(u.email::text, ''), e.created_at
		FROM pmw_review_events e LEFT JOIN users u ON u.id = e.reviewed_by
		WHERE e.respondent_id = $1 ORDER BY e.created_at DESC, e.id DESC`, id, func(row pgx.Rows) error {
		var e PMWReviewEvent
		if err := row.Scan(&e.Kind, &e.Status, &e.Reason, &e.Note, &e.ReviewerEmail, &e.CreatedAt); err != nil {
			return err
		}
		d.History = append(d.History, e)
		return nil
	}); err != nil {
		return nil, err
	}
	return d, nil
}

func collect(ctx context.Context, r *Repo, q string, id int64, each func(pgx.Rows) error) error {
	rows, err := r.pool.Query(ctx, q, id)
	if err != nil {
		return fmt.Errorf("pm workflow: query: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		if err := each(rows); err != nil {
			return fmt.Errorf("pm workflow: scan: %w", err)
		}
	}
	return rows.Err()
}

// PMWSetReview records a judgement: the current verdict on the
// respondent row and an appended history event, in one transaction.
func (r *Repo) PMWSetReview(ctx context.Context, publicID, status, reason, note string, reviewerID int64) error {
	if err := pmworkflow.CheckReview(status, reason); err != nil {
		return err
	}
	note = strings.TrimSpace(note)
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("pm workflow: review begin: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var id int64
	err = tx.QueryRow(ctx, `
		UPDATE pmw_respondents
		SET review_status = $2, review_reason = $3, review_note = $4,
		    reviewed_at = CASE WHEN $2 = '' THEN NULL ELSE now() END,
		    reviewed_by = CASE WHEN $2 = '' THEN NULL ELSE $5::bigint END
		WHERE public_id = $1 RETURNING id`, publicID, status, reason, note, reviewerID).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("pm workflow: review: %w", err)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO pmw_review_events (respondent_id, status, reason, note, reviewed_by)
		VALUES ($1, $2, $3, $4, $5)`, id, status, reason, note, reviewerID); err != nil {
		return fmt.Errorf("pm workflow: review event: %w", err)
	}
	return tx.Commit(ctx)
}

// PMWSetTest marks a response as a test run (test true) or as a real
// response, and appends the change to its history, in one transaction.
// A test run leaves every real scope and is exported only under the
// test scope. Its verdict is untouched: marking is not reviewing. The
// row's updated_at moves (trigger), so a sync that reads changes by
// time sees it leave or join the real data.
func (r *Repo) PMWSetTest(ctx context.Context, publicID string, test bool, note string, by int64) error {
	note = strings.TrimSpace(note)
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("pm workflow: mark begin: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var id int64
	var status, reason string
	err = tx.QueryRow(ctx, `
		UPDATE pmw_respondents SET is_synthetic = $2
		WHERE public_id = $1 RETURNING id, review_status, review_reason`, publicID, test).Scan(&id, &status, &reason)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("pm workflow: mark: %w", err)
	}
	kind := "real"
	if test {
		kind = "test"
	}
	if _, err := tx.Exec(ctx, `INSERT INTO pmw_review_events (respondent_id, kind, status, reason, note, reviewed_by)
		VALUES ($1, $2, $3, $4, $5, $6)`, id, kind, status, reason, note, by); err != nil {
		return fmt.Errorf("pm workflow: mark event: %w", err)
	}
	return tx.Commit(ctx)
}

// ErrNoChange is returned when a correction would change nothing.
var ErrNoChange = errors.New("nothing to change")

// PMWCompany is one company among the responses of a lane.
type PMWCompany struct {
	Key, Name string
	Count     int
}

// PMWCompanies lists the companies among the real responses, or among
// the test runs, with how many responses each has, most first. The name
// is the one most of a key's responses gave, so a group has one label
// however its members spelled it. Responses with no company (a form
// version before the question existed) are not a group.
func (r *Repo) PMWCompanies(ctx context.Context, testRuns bool) ([]PMWCompany, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT company_key, mode() WITHIN GROUP (ORDER BY company), count(*)
		FROM pmw_respondents
		WHERE company_key <> '' AND is_synthetic = $1
		GROUP BY company_key
		ORDER BY count(*) DESC, company_key
		LIMIT 500`, testRuns)
	if err != nil {
		return nil, fmt.Errorf("pm workflow: companies: %w", err)
	}
	defer rows.Close()
	var out []PMWCompany
	for rows.Next() {
		var c PMWCompany
		if err := rows.Scan(&c.Key, &c.Name, &c.Count); err != nil {
			return nil, fmt.Errorf("pm workflow: companies scan: %w", err)
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// PMWSetCompany corrects the company of one response and appends the
// change to its history, in one transaction. name and key are the pair
// pmworkflow.CheckCompany returned; nothing here works a key out. The
// history row keeps the name it replaced beside the owner's note, so
// what the respondent typed is never lost to a correction. The verdict
// is untouched, and the row's updated_at moves (trigger), so a sync that
// reads changes by time picks the new company up.
//
// A correction that changes nothing is refused as ErrNoChange: a
// history row that records no change would read as one.
func (r *Repo) PMWSetCompany(ctx context.Context, publicID, name, key, note string, by int64) error {
	note = strings.TrimSpace(note)
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("pm workflow: company begin: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var id int64
	var was, wasKey, status, reason string
	err = tx.QueryRow(ctx, `
		SELECT id, company, company_key, review_status, review_reason
		FROM pmw_respondents WHERE public_id = $1 FOR UPDATE`, publicID).Scan(&id, &was, &wasKey, &status, &reason)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("pm workflow: company read: %w", err)
	}
	if was == name && wasKey == key {
		return ErrNoChange
	}
	if _, err := tx.Exec(ctx, `UPDATE pmw_respondents SET company = $2, company_key = $3 WHERE id = $1`,
		id, name, key); err != nil {
		return fmt.Errorf("pm workflow: company: %w", err)
	}
	from := "no company"
	if was != "" {
		from = fmt.Sprintf("%q (%s)", was, wasKey)
	}
	record := fmt.Sprintf("Company changed from %s to %q (%s).", from, name, key)
	if note != "" {
		record += " " + note
	}
	if _, err := tx.Exec(ctx, `INSERT INTO pmw_review_events (respondent_id, kind, status, reason, note, reviewed_by)
		VALUES ($1, 'company', $2, $3, $4, $5)`, id, status, reason, record, by); err != nil {
		return fmt.Errorf("pm workflow: company event: %w", err)
	}
	return tx.Commit(ctx)
}

// PMWIsTest reports whether a response is a test run. A response that
// does not exist (never did, or was withdrawn) is not one.
func (r *Repo) PMWIsTest(ctx context.Context, publicID string) (bool, error) {
	var test bool
	err := r.pool.QueryRow(ctx, `SELECT is_synthetic FROM pmw_respondents WHERE public_id = $1`, publicID).Scan(&test)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("pm workflow: is test: %w", err)
	}
	return test, nil
}

// PMWWithdraw deletes a response at the respondent's request and
// leaves a tombstone. Returns false when no such response exists.
func (r *Repo) PMWWithdraw(ctx context.Context, publicID, note string, by int64) (bool, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return false, fmt.Errorf("pm workflow: withdraw begin: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	tag, err := tx.Exec(ctx, `
		WITH gone AS (DELETE FROM pmw_respondents WHERE public_id = $1
		              RETURNING public_id, form_version, submitted_at)
		INSERT INTO pmw_withdrawals (public_id, form_version, submitted_at, withdrawn_by, note)
		SELECT public_id, form_version, submitted_at, $2, $3 FROM gone`, publicID, by, strings.TrimSpace(note))
	if err != nil {
		return false, fmt.Errorf("pm workflow: withdraw: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return false, nil
	}
	return true, tx.Commit(ctx)
}

// PMWExport renders one dataset as CSV, or every dataset as one JSON
// document with one object per user_id.
//
// Like the decision test's export, the columns come from the view, not
// from a list here, so the file always matches the view's definition.
// Test runs leave only under the test scope, which holds nothing else.
func (r *Repo) PMWExport(ctx context.Context, dataset, scope string, userIDs []string) (PMWDataset, error) {
	filter, err := pmworkflow.ScopeFilter(scope)
	if err != nil {
		return PMWDataset{}, err
	}
	if scope == "" {
		scope = "curated"
	}
	return r.pmwRender(ctx, dataset, scope, filter, "", userIDs, nil)
}

// PMWDataExport is PMWExport at one of the PM data API's scopes, with
// the format chosen: one dataset as CSV or as a JSON array of row
// objects, or every dataset as the one nested JSON document. It is the
// same renderer, so a file from the API and a file from the console
// differ only in which rows the scope let through.
//
// withhold names columns the caller may not read (the company's name
// and key, for a token without pmw.read.company): they are left out of
// every row and of the CSV's header, in every dataset.
func (r *Repo) PMWDataExport(ctx context.Context, dataset, scope, format string, userIDs, withhold []string) (PMWDataset, error) {
	name, filter, err := pmworkflow.DataScopeFilter(scope)
	if err != nil {
		return PMWDataset{}, err
	}
	return r.pmwRender(ctx, dataset, name, filter, format, userIDs, withhold)
}

// pmwRender writes a dataset at a filter. format is "csv", "json", or
// empty for the dataset's own: CSV for a single dataset, JSON for all.
func (r *Repo) pmwRender(ctx context.Context, dataset, scope, filter, format string, userIDs, withhold []string) (PMWDataset, error) {
	var out PMWDataset
	stamp := time.Now().UTC().Format("2006-01-02")

	if dataset == "all" {
		if format == "csv" {
			return out, fmt.Errorf("%w: all is one JSON document and has no CSV form; ask for answers to get every answer in one CSV", pmworkflow.ErrInvalid)
		}
		docs, err := r.pmwDocs(ctx, filter, userIDs, withhold)
		if err != nil {
			return out, err
		}
		doc, err := json.MarshalIndent(docs, "", "  ")
		if err != nil {
			return out, fmt.Errorf("pm workflow: export json: %w", err)
		}
		out.Content, out.Rows, out.Respondents = string(doc), len(docs), len(docs)
		out.ContentType = "application/json"
		out.Filename = fmt.Sprintf("pm-workflow-%s-%s.json", scope, stamp)
		return out, nil
	}

	view, ok := pmworkflow.Datasets[dataset]
	if !ok {
		return out, fmt.Errorf("%w: unknown dataset %q", pmworkflow.ErrInvalid, dataset)
	}
	if format == "json" {
		header, rows, err := r.pmwSelect(ctx, view, filter, userIDs, withhold)
		if err != nil {
			return out, err
		}
		objs := make([]map[string]any, 0, len(rows))
		ids := map[string]struct{}{}
		for _, row := range rows {
			m := rowMap(header, row)
			ids[fmt.Sprint(m["user_id"])] = struct{}{}
			objs = append(objs, m)
		}
		doc, err := json.MarshalIndent(objs, "", "  ")
		if err != nil {
			return out, fmt.Errorf("pm workflow: export json: %w", err)
		}
		out.Content, out.Rows, out.Respondents = string(doc), len(objs), len(ids)
		out.ContentType = "application/json"
		out.Filename = fmt.Sprintf("pm-workflow-%s-%s-%s.json", dataset, scope, stamp)
		return out, nil
	}

	t, err := r.pmwTable(ctx, view, filter, userIDs, withhold)
	if err != nil {
		return out, err
	}
	var b strings.Builder
	w := csv.NewWriter(&b)
	if err := w.Write(t.Columns); err != nil {
		return out, fmt.Errorf("pm workflow: export header: %w", err)
	}
	if err := w.WriteAll(t.Rows); err != nil {
		return out, fmt.Errorf("pm workflow: export write: %w", err)
	}
	out.Content, out.Rows, out.Respondents = b.String(), len(t.Rows), t.Respondents
	out.ContentType = "text/csv"
	out.Filename = fmt.Sprintf("pm-workflow-%s-%s-%s.csv", dataset, scope, stamp)
	return out, nil
}

// PMWTable is a dataset as rows of cells: the admin export builder's
// source, and PMWExport's. Every cell is already in the form a CSV
// carries it (pmwCell), so a file the builder writes from any subset of
// these rows and columns says exactly what the full export would.
type PMWTable struct {
	Columns     []string
	Rows        [][]string
	Respondents int
}

// PMWTable reads one dataset view at a scope, optionally limited to
// some respondents. Test runs appear only under the test scope.
func (r *Repo) PMWTable(ctx context.Context, dataset, scope string, userIDs []string) (PMWTable, error) {
	filter, err := pmworkflow.ScopeFilter(scope)
	if err != nil {
		return PMWTable{}, err
	}
	view, ok := pmworkflow.Datasets[dataset]
	if !ok {
		return PMWTable{}, fmt.Errorf("%w: unknown dataset %q", pmworkflow.ErrInvalid, dataset)
	}
	return r.pmwTable(ctx, view, filter, userIDs, nil)
}

// pmwTable reads one view at a filter as rows of CSV cells.
func (r *Repo) pmwTable(ctx context.Context, view, filter string, userIDs, withhold []string) (PMWTable, error) {
	var out PMWTable
	header, rows, err := r.pmwSelect(ctx, view, filter, userIDs, withhold)
	if err != nil {
		return out, err
	}
	ids := map[string]struct{}{}
	out.Columns = header
	out.Rows = make([][]string, 0, len(rows))
	for _, row := range rows {
		rec := make([]string, len(row))
		for i, v := range row {
			rec[i] = pmwCell(v)
		}
		ids[rec[0]] = struct{}{}
		out.Rows = append(out.Rows, rec)
	}
	out.Respondents = len(ids)
	return out, nil
}

// pmwSelect reads a view, filtered, with the view's own column names.
// Every view's first column is user_id. Columns named in withhold are
// read and dropped here, the one place every export passes through, so
// no caller above can forget to.
func (r *Repo) pmwSelect(ctx context.Context, view, filter string, userIDs, withhold []string) ([]string, [][]any, error) {
	q := "SELECT * FROM " + view + " WHERE (" + filter + ")"
	var args []any
	if len(userIDs) > 0 {
		q += " AND user_id = ANY($1)"
		args = append(args, userIDs)
	}
	// Within a respondent, rows keep the form's order. The answers view
	// restarts position in each part of the form, so it sorts by part
	// first.
	order := "user_id, position"
	switch view {
	case "v_pmw_respondents":
		order = "user_id"
	case "v_pmw_answers":
		order = "user_id, part_order, position"
	}
	rows, err := r.pool.Query(ctx, q+" ORDER BY submitted_at, "+order, args...)
	if err != nil {
		return nil, nil, fmt.Errorf("pm workflow: export %s: %w", view, err)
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
			return nil, nil, fmt.Errorf("pm workflow: export %s row: %w", view, err)
		}
		out = append(out, v)
	}
	if err := rows.Err(); err != nil {
		return nil, nil, err
	}
	header, out = dropColumns(header, out, withhold)
	return header, out, nil
}

// dropColumns takes the named columns out of a header and its rows.
func dropColumns(header []string, rows [][]any, names []string) ([]string, [][]any) {
	if len(names) == 0 {
		return header, rows
	}
	keep := make([]int, 0, len(header))
	for i, h := range header {
		if !slices.Contains(names, h) {
			keep = append(keep, i)
		}
	}
	if len(keep) == len(header) {
		return header, rows
	}
	h := make([]string, 0, len(keep))
	for _, i := range keep {
		h = append(h, header[i])
	}
	for r, row := range rows {
		kept := make([]any, 0, len(keep))
		for _, i := range keep {
			kept = append(kept, row[i])
		}
		rows[r] = kept
	}
	return h, rows
}

// pmwDocs nests every dataset under its user_id:
// [{"user_id": ..., <respondent columns>, "tasks": [...], "tools": [...],
// "time_split": [...], "open_answers": [...]}]. It is the `all` export
// before it is written out, and one element of it is what the PM data
// API returns for one respondent.
func (r *Repo) pmwDocs(ctx context.Context, filter string, userIDs, withhold []string) ([]map[string]any, error) {
	header, rows, err := r.pmwSelect(ctx, "v_pmw_respondents", filter, userIDs, withhold)
	if err != nil {
		return nil, err
	}
	docs := make([]map[string]any, 0, len(rows))
	byID := map[string]map[string]any{}
	for _, row := range rows {
		m := rowMap(header, row)
		m["tasks"], m["tools"], m["time_split"], m["open_answers"] = []any{}, []any{}, []any{}, []any{}
		docs = append(docs, m)
		byID[fmt.Sprint(m["user_id"])] = m
	}
	for _, name := range []string{"tasks", "tools", "time_split", "open_answers"} {
		h, rs, err := r.pmwSelect(ctx, pmworkflow.Datasets[name], filter, userIDs, withhold)
		if err != nil {
			return nil, err
		}
		for _, row := range rs {
			m := rowMap(h, row)
			parent := byID[fmt.Sprint(m["user_id"])]
			if parent == nil {
				continue
			}
			// The respondent-level columns repeat on every child row in
			// the CSVs so each file stands alone; nested, they are noise.
			for _, k := range []string{"user_id", "submitted_at", "form_version", "is_synthetic",
				"review_status", "usable", "curated", "role", "firm_size",
				"company_group", "company_name", "company_key"} {
				delete(m, k)
			}
			parent[name] = append(parent[name].([]any), m)
		}
	}
	return docs, nil
}

func rowMap(header []string, row []any) map[string]any {
	m := make(map[string]any, len(header))
	for i, h := range header {
		v := row[i]
		if t, ok := v.(time.Time); ok {
			v = t.UTC().Format(time.RFC3339)
		}
		m[h] = v
	}
	return m
}

// pmwCell renders a CSV cell. Free text from the public goes into the
// owner's spreadsheet, so a leading = + - @ is defused with a quote
// mark: a spreadsheet would otherwise run it as a formula.
func pmwCell(v any) string {
	s := csvValue(v)
	if _, isText := v.(string); isText && s != "" && strings.ContainsRune("=+-@\t\r", rune(s[0])) {
		return "'" + s
	}
	return s
}
