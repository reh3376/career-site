package users

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/reh3376/career-site/services/api/internal/pmworkflow"
)

// The PM workflow lifecycle against Postgres: submit, curate with
// history, export by scope and user_id, withdraw with a tombstone. The
// governance rules live in SQL (views, CHECKs, cascades), which only a
// real database can prove.
func TestPMWorkflowLifecycleAgainstPostgres(t *testing.T) {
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

	submit := func(email string) string {
		t.Helper()
		hours, pain := 6.5, 5
		resp := pmworkflow.Response{
			Consent: true, FormVersion: in.FormVersion, ConsentVersion: in.ConsentVersion,
			Profile: pmworkflow.Profile{Role: "Project manager", FirmSize: "11-50"},
			Tasks: []pmworkflow.TaskAnswer{
				{TaskID: "M01", KCR: "keep", Hours: &hours, Pain: &pain, Tools: "=SUM(A1)"},
				{Added: true, SectionID: "daily", Text: "Badge in visitors", KCR: "keep"},
			},
			Tools:        []pmworkflow.ToolAnswer{{ToolID: "T05", Uses: "yes", Product: "Vista"}},
			TimeSplit:    []pmworkflow.SplitAnswer{{SplitID: "S1", Percent: 35}, {SplitID: "S3", Percent: 25}},
			Open:         []pmworkflow.OpenAnswer{{QuestionID: "Q5", Answer: "Cash position"}},
			ContactEmail: email, WantsFollowup: email != "",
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
	a := submit("pm@example.test")
	b := submit("")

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
