package users

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/reh3376/career-site/services/api/internal/pmworkflow"
)

// The PM workflow lifecycle against Postgres: submit, curate with
// history, export by scope and user_id, withdraw with a tombstone. The
// governance rules live in SQL (views, CHECKs, cascades), which only a
// real database can prove.
// pmwFix is a throwaway instrument version and admin, and a way to
// store a response under them, all removed when the test ends.
type pmwFix struct {
	r       *Repo
	ctx     context.Context
	adminID int64
	// submit stores a response, with a follow-up address when email is
	// not empty, as a test run when test is set.
	submit func(email string, test bool) string
	// submitFrom is submit for a respondent who gave this company name.
	submitFrom func(company string, test bool) string
}

func pmwFixture(t *testing.T) pmwFix {
	t.Helper()
	r, ctx := dtTestRepo(t)
	// A throwaway instrument version, so the test never writes the real
	// version's pmw_instruments row with a stand-in definition.
	in := pmworkflow.Current
	suffix, _ := pmworkflow.NewPublicID()
	in.FormVersion = "pmw-test-" + suffix
	def := []byte(`{"formVersion":"` + in.FormVersion + `"}`)
	t.Cleanup(func() { _, _ = r.pool.Exec(ctx, `DELETE FROM pmw_instruments WHERE form_version = $1`, in.FormVersion) })

	var adminID int64
	if err := r.pool.QueryRow(ctx, `
    INSERT INTO users (email, name, status, role)
    VALUES ('pmw-admin-' || gen_random_uuid()::text || '@example.test', 'PMW Admin', 'active', 'admin')
    RETURNING id`).Scan(&adminID); err != nil {
		t.Fatalf("make admin: %v", err)
	}
	t.Cleanup(func() { _, _ = r.pool.Exec(ctx, `DELETE FROM users WHERE id = $1`, adminID) })

	store := func(company, email string, test bool) string {
		t.Helper()
		hours, pain := 6.5, 5
		resp := pmworkflow.Response{
			Consent: true, FormVersion: in.FormVersion, ConsentVersion: in.ConsentVersion,
			Profile: pmworkflow.Profile{Company: company, Role: "Project manager", FirmSize: "11-50"},
			Tasks: []pmworkflow.TaskAnswer{
				{TaskID: "M01", KCR: "keep", Hours: &hours, Pain: &pain, Tools: "=SUM(A1)"},
				{Added: true, SectionID: "daily", Text: "Badge in visitors", KCR: "keep"},
			},
			Tools:        []pmworkflow.ToolAnswer{{ToolID: "T05", Uses: "yes", Product: "Vista"}},
			TimeSplit:    []pmworkflow.SplitAnswer{{SplitID: "S1", Percent: 35}, {SplitID: "S3", Percent: 25}},
			Open:         []pmworkflow.OpenAnswer{{QuestionID: "Q5", Answer: "Cash position"}},
			ContactEmail: email, WantsFollowup: email != "", Synthetic: test,
		}
		if err := in.Check(&resp); err != nil {
			t.Fatal(err)
		}
		id, err := r.PMWInsert(ctx, &in, def, &resp)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _, _ = r.pool.Exec(ctx, `DELETE FROM pmw_respondents WHERE public_id = $1`, id) })
		return id
	}
	return pmwFix{
		r: r, ctx: ctx, adminID: adminID,
		submit:     func(email string, test bool) string { return store("Northfield Builders", email, test) },
		submitFrom: func(company string, test bool) string { return store(company, "", test) },
	}
}

func TestPMWorkflowLifecycleAgainstPostgres(t *testing.T) {
	f := pmwFixture(t)
	r, ctx, adminID := f.r, f.ctx, f.adminID
	a := f.submit("pm@example.test", false)
	b := f.submit("", false)

	// Not curated until accepted.
	if d, err := r.PMWExport(ctx, "respondents", "curated", []string{a, b}); err != nil || d.Rows != 0 {
		t.Fatalf("curated before review: rows %d err %v", d.Rows, err)
	}
	if err := r.PMWSetReview(ctx, a, "accepted", "", "clean", adminID); err != nil {
		t.Fatal(err)
	}
	if err := r.PMWSetReview(ctx, b, "excluded", "", "", adminID); err == nil {
		t.Fatal("an exclusion without a reason was accepted")
	}
	if err := r.PMWSetReview(ctx, b, "excluded", "duplicate", "same as a", adminID); err != nil {
		t.Fatal(err)
	}

	d, err := r.PMWExport(ctx, "tasks", "curated", []string{a, b})
	if err != nil {
		t.Fatal(err)
	}
	if d.Respondents != 1 || d.Rows != 2 || !strings.HasPrefix(d.Content, "user_id,") || !strings.Contains(d.Content, a) {
		t.Fatalf("curated tasks export:\n%s", d.Content)
	}
	if !strings.Contains(d.Content, "'=SUM(A1)") {
		t.Fatalf("formula not defused:\n%s", d.Content)
	}
	if d, _ := r.PMWExport(ctx, "respondents", "everything", []string{a, b}); d.Respondents != 2 {
		t.Fatalf("everything scope: %d respondents", d.Respondents)
	}
	if d, _ := r.PMWExport(ctx, "respondents", "usable", []string{a, b}); d.Respondents != 1 {
		t.Fatalf("usable scope: %d respondents", d.Respondents)
	}

	// The contact never reaches a dataset.
	all, err := r.PMWExport(ctx, "all", "everything", []string{a, b})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(all.Content, "example.test") || strings.Contains(all.Content, "same as a") {
		t.Fatal("an email or a curator note leaked into the export")
	}
	var docs []map[string]any
	if err := json.Unmarshal([]byte(all.Content), &docs); err != nil || len(docs) != 2 {
		t.Fatalf("json export: %v (%d docs)", err, len(docs))
	}
	if tasks, _ := docs[0]["tasks"].([]any); len(tasks) != 2 {
		t.Fatalf("nested tasks: %v", docs[0]["tasks"])
	}

	// Every answer in one table, in the form's order: the profile, then
	// tasks, tools, time split and open questions, each respondent whole
	// before the next. This is the single-respondent CSV's source.
	tab, err := r.PMWTable(ctx, "answers", "everything", []string{a, b})
	if err != nil {
		t.Fatal(err)
	}
	col := map[string]int{}
	for i, c := range tab.Columns {
		col[c] = i
	}
	for _, c := range []string{"user_id", "part", "part_order", "item_id", "item_text", "kcr", "tools", "percent", "answer", "curated"} {
		if _, ok := col[c]; !ok {
			t.Fatalf("answers view has no %s column: %v", c, tab.Columns)
		}
	}
	// The company is on every row, last, where it moves no column a
	// reader already has (migration 00085): its opaque group, then the
	// name and the key.
	if n := len(tab.Columns); tab.Columns[n-3] != "company_group" || tab.Columns[n-2] != "company_name" || tab.Columns[n-1] != "company_key" {
		t.Fatalf("the answers view does not end with company_group, company_name and company_key: %v", tab.Columns)
	}
	if tab.Columns[0] != "user_id" || tab.Respondents != 2 || len(tab.Rows) != 16 {
		t.Fatalf("answers table: %d respondents, %d rows, columns %v", tab.Respondents, len(tab.Rows), tab.Columns)
	}
	var parts []string
	for _, row := range tab.Rows {
		if row[0] == a {
			parts = append(parts, row[col["part"]])
		}
		for _, cell := range row {
			if strings.Contains(cell, "example.test") || cell == "same as a" {
				t.Fatalf("a contact or curator note reached the answers table: %v", row)
			}
		}
	}
	want := "profile,profile,task,task,tool,time_split,time_split,open_question"
	if got := strings.Join(parts, ","); got != want {
		t.Fatalf("answers out of the form's order:\n got %s\nwant %s", got, want)
	}
	// The company is not an answer row: its answer would be the name, in
	// a column every data API token reads. It is on every row instead,
	// in columns of its own, with one group for the two respondents.
	for _, row := range tab.Rows {
		if row[col["item_id"]] == "company" || row[col["answer"]] == "Northfield Builders" {
			t.Fatalf("the company is an answer row: %v", row)
		}
		if row[col["company_name"]] != "Northfield Builders" || row[col["company_key"]] != "northfield-builders" ||
			row[col["company_group"]] != tab.Rows[0][col["company_group"]] || !strings.HasPrefix(row[col["company_group"]], "cg_") {
			t.Fatalf("a row without its respondent's company: %v", row)
		}
	}
	var sawDefused, sawSplit bool
	for _, row := range tab.Rows {
		sawDefused = sawDefused || (row[col["part"]] == "task" && row[col["tools"]] == "'=SUM(A1)")
		sawSplit = sawSplit || (row[col["item_id"]] == "S1" && row[col["percent"]] == "35" && row[col["kcr"]] == "")
	}
	if !sawDefused || !sawSplit {
		t.Fatalf("answers cells: defused formula %v, time split %v", sawDefused, sawSplit)
	}
	// The CSV export of the same dataset agrees with the table, scope
	// included: only the accepted respondent is curated.
	if d, err := r.PMWExport(ctx, "answers", "curated", []string{a, b}); err != nil || d.Respondents != 1 || d.Rows != 8 {
		t.Fatalf("curated answers export: %d respondents, %d rows, err %v", d.Respondents, d.Rows, err)
	}
	if _, err := r.PMWTable(ctx, "contacts", "everything", nil); !errors.Is(err, pmworkflow.ErrInvalid) {
		t.Fatalf("an unknown dataset was read: %v", err)
	}

	det, err := r.PMWGet(ctx, a)
	if err != nil {
		t.Fatal(err)
	}
	if det.Response.ContactEmail != "pm@example.test" || len(det.History) != 1 || det.Summary.ReviewStatus != "accepted" {
		t.Fatalf("detail: %+v", det)
	}
	if h := det.Response.Tasks[0]; h.Hours == nil || *h.Hours != 6.5 || h.Pain == nil || *h.Pain != 5 {
		t.Fatalf("numbers did not round-trip: %+v", h)
	}

	// Withdrawal deletes everything and leaves a tombstone.
	ok, err := r.PMWWithdraw(ctx, a, "asked by email", adminID)
	if err != nil || !ok {
		t.Fatalf("withdraw: %v %v", ok, err)
	}
	t.Cleanup(func() { _, _ = r.pool.Exec(ctx, `DELETE FROM pmw_withdrawals WHERE public_id = $1`, a) })
	var left, tomb int
	_ = r.pool.QueryRow(ctx, `SELECT count(*) FROM pmw_contacts c JOIN pmw_respondents p ON p.id = c.respondent_id WHERE p.public_id = $1`, a).Scan(&left)
	_ = r.pool.QueryRow(ctx, `SELECT count(*) FROM pmw_withdrawals WHERE public_id = $1`, a).Scan(&tomb)
	if left != 0 || tomb != 1 {
		t.Fatalf("after withdraw: contacts %d tombstones %d", left, tomb)
	}
	if ok, _ := r.PMWWithdraw(ctx, a, "", adminID); ok {
		t.Fatal("a second withdrawal reported a deletion")
	}
}

// Test runs are a lane of their own (FR-PMW-14). One submitted through
// the test link, and a real response the owner marks as a test, both
// leave every real scope, even accepted, and appear only under the test
// scope and the test-runs list. Marking is not reviewing: the verdict
// stays. Marking one back returns it. Each change is in its history and
// moves updated_at, so a sync reading changes by time sees it.
func TestPMWorkflowTestRunsStayApartAgainstPostgres(t *testing.T) {
	f := pmwFixture(t)
	r, ctx := f.r, f.ctx
	real := f.submit("", false)
	linked := f.submit("", true)
	marked := f.submit("", false)
	ids := []string{real, linked, marked}
	for _, id := range ids {
		if err := r.PMWSetReview(ctx, id, "accepted", "", "", f.adminID); err != nil {
			t.Fatal(err)
		}
	}
	var before time.Time
	_ = r.pool.QueryRow(ctx, `SELECT updated_at FROM pmw_respondents WHERE public_id = $1`, marked).Scan(&before)
	if err := r.PMWSetTest(ctx, marked, true, "the owner's own check", f.adminID); err != nil {
		t.Fatal(err)
	}
	if err := r.PMWSetTest(ctx, "pmw_aaaaaaaaaaaa", true, "", f.adminID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("marking an unknown response: %v", err)
	}

	holds := func(dataset, scope string) map[string]bool {
		t.Helper()
		tab, err := r.PMWTable(ctx, dataset, scope, ids)
		if err != nil {
			t.Fatal(err)
		}
		got := map[string]bool{}
		for _, row := range tab.Rows {
			got[row[0]] = true
		}
		return got
	}
	for _, ds := range []string{"respondents", "tasks", "answers"} {
		for _, scope := range []string{"curated", "usable", "everything"} {
			if got := holds(ds, scope); !got[real] || got[linked] || got[marked] {
				t.Fatalf("%s/%s: %v, want the real response only", ds, scope, got)
			}
		}
		if got := holds(ds, "test"); got[real] || !got[linked] || !got[marked] {
			t.Fatalf("%s/test: %v, want the two test runs only", ds, got)
		}
	}
	if d, err := r.PMWExport(ctx, "all", "test", ids); err != nil || d.Respondents != 2 || strings.Contains(d.Content, real) {
		t.Fatalf("json export of the test runs: %d respondents, err %v", d.Respondents, err)
	}
	if !strings.Contains(func() string { d, _ := r.PMWExport(ctx, "tasks", "test", ids); return d.Filename }(), "-test-") {
		t.Fatal("a test export's file name does not say test")
	}

	listed := func(includeSynthetic, testRuns bool) map[string]bool {
		t.Helper()
		rows, _, err := r.PMWList(ctx, "all", includeSynthetic, testRuns, "")
		if err != nil {
			t.Fatal(err)
		}
		got := map[string]bool{}
		for _, s := range rows {
			got[s.PublicID] = true
		}
		return got
	}
	if got := listed(false, false); !got[real] || got[linked] || got[marked] {
		t.Fatal("the real list shows a test run")
	}
	if got := listed(false, true); got[real] || !got[linked] || !got[marked] {
		t.Fatal("the test-runs list is not the test runs alone")
	}
	if got := listed(true, false); !got[real] || !got[linked] || !got[marked] {
		t.Fatal("include_synthetic does not show both")
	}

	det, err := r.PMWGet(ctx, marked)
	if err != nil {
		t.Fatal(err)
	}
	if !det.Summary.Synthetic || det.Summary.ReviewStatus != "accepted" || len(det.History) != 2 {
		t.Fatalf("after marking: synthetic %v status %q history %d", det.Summary.Synthetic, det.Summary.ReviewStatus, len(det.History))
	}
	if h := det.History[0]; h.Kind != "test" || h.Status != "accepted" || h.Note != "the owner's own check" || h.ReviewerEmail == "" {
		t.Fatalf("the marking's history entry: %+v", h)
	}
	if det.History[1].Kind != "review" {
		t.Fatalf("a judgement's history entry: %+v", det.History[1])
	}
	var after time.Time
	_ = r.pool.QueryRow(ctx, `SELECT updated_at FROM pmw_respondents WHERE public_id = $1`, marked).Scan(&after)
	if !after.After(before) {
		t.Fatalf("updated_at did not move: %v then %v", before, after)
	}

	if err := r.PMWSetTest(ctx, marked, false, "real after all", f.adminID); err != nil {
		t.Fatal(err)
	}
	if got := holds("respondents", "curated"); !got[marked] {
		t.Fatal("marked back as real, it is not curated again")
	}
	if got := holds("respondents", "test"); got[marked] {
		t.Fatal("marked back as real, it is still a test run")
	}
	if det, _ := r.PMWGet(ctx, marked); det == nil || det.History[0].Kind != "real" || det.Summary.Synthetic {
		t.Fatal("marking back is not in the history")
	}
}
