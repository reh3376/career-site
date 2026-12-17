package users

import (
	"errors"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/reh3376/career-site/services/api/internal/pmworkflow"
)

// The company question against Postgres (FSD FR-PMW-20): one company
// written several ways is one group, every dataset carries the group,
// and a correction moves a response between groups and leaves a record.
func TestPMWCompanyGroupsFiltersAndCorrectionsAgainstPostgres(t *testing.T) {
	f := pmwFixture(t)
	r, ctx := f.r, f.ctx

	// Three spellings of one company, one of another, and a test run of
	// the first. A suffix keeps the groups this test's own: the scratch
	// database may hold other tests' rows under the plain names.
	tag, _ := pmworkflow.NewPublicID()
	tag = strings.TrimPrefix(tag, "pmw_")
	harlow := "Harlow " + tag + " Contracting"
	a := f.submitFrom(harlow+" Co., Inc.", false)
	b := f.submitFrom(strings.ToUpper(harlow), false)
	c := f.submitFrom("The "+harlow+" Company", false)
	d := f.submitFrom("Pruitt "+tag+" Mechanical", false)
	e := f.submitFrom(harlow, true)
	harlowKey, pruittKey := "harlow-"+tag+"-contracting", "pruitt-"+tag+"-mechanical"

	// Each is stored as given, and all three under one key.
	for id, name := range map[string]string{a: harlow + " Co., Inc.", b: strings.ToUpper(harlow), c: "The " + harlow + " Company"} {
		s, err := r.PMWSummaryByID(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		if s.Company != name || s.CompanyKey != harlowKey {
			t.Errorf("%s stored as (%q, %q), want (%q, %q)", id, s.Company, s.CompanyKey, name, harlowKey)
		}
	}

	// The list narrows to one company, in the lane asked for.
	ids := func(testRuns bool, key string) map[string]bool {
		t.Helper()
		rows, _, err := r.PMWList(ctx, "all", false, testRuns, key)
		if err != nil {
			t.Fatal(err)
		}
		got := map[string]bool{}
		for _, s := range rows {
			got[s.PublicID] = true
		}
		return got
	}
	if got := ids(false, harlowKey); len(got) != 3 || !got[a] || !got[b] || !got[c] {
		t.Errorf("the real list for %s: %v, want the three real responses", harlowKey, got)
	}
	if got := ids(false, pruittKey); len(got) != 1 || !got[d] {
		t.Errorf("the real list for %s: %v", pruittKey, got)
	}
	if got := ids(true, harlowKey); len(got) != 1 || !got[e] {
		t.Errorf("the test-run list for %s: %v, want the one test run", harlowKey, got)
	}
	if got := ids(false, "no-such-company-"+tag); len(got) != 0 {
		t.Errorf("a company nobody gave lists %v", got)
	}

	// The companies of a lane, counted by key. A test run is never
	// counted among the real responses, nor the other way.
	count := func(testRuns bool, key string) (name string, n int) {
		t.Helper()
		list, err := r.PMWCompanies(ctx, testRuns)
		if err != nil {
			t.Fatal(err)
		}
		for _, c := range list {
			if c.Key == "" || c.Name == "" || c.Count < 1 {
				t.Fatalf("a company row with nothing in it: %+v", c)
			}
			if c.Key == key {
				name, n = c.Name, c.Count
			}
		}
		return name, n
	}
	if name, n := count(false, harlowKey); n != 3 || name == "" {
		t.Errorf("real responses for %s: %d (%q), want 3", harlowKey, n, name)
	}
	if _, n := count(false, pruittKey); n != 1 {
		t.Errorf("real responses for %s: %d, want 1", pruittKey, n)
	}
	if _, n := count(true, harlowKey); n != 1 {
		t.Errorf("test runs for %s: %d, want 1", harlowKey, n)
	}
	if _, n := count(true, pruittKey); n != 0 {
		t.Errorf("test runs for %s: %d, want none", pruittKey, n)
	}

	// Every response with a company carries its company's group: an
	// opaque id, the same for every spelling of one company, random and
	// never made from the key (FR-PMD-17). Test runs have groups of their
	// own, so nobody can learn a company's group by submitting a test run
	// under its name.
	group := func(id string) string {
		t.Helper()
		var g *string
		if err := r.pool.QueryRow(ctx, `SELECT company_group FROM pmw_respondents WHERE public_id = $1`, id).Scan(&g); err != nil {
			t.Fatal(err)
		}
		if g == nil {
			return ""
		}
		return *g
	}
	harlowGroup, pruittGroup, testGroup := group(a), group(d), group(e)
	groupID := regexp.MustCompile(`^cg_[0-9a-f]{12}$`)
	for what, g := range map[string]string{"the first company's": harlowGroup, "the second's": pruittGroup, "the test run's": testGroup} {
		if !groupID.MatchString(g) {
			t.Fatalf("%s group is %q, want cg_ and twelve hex characters", what, g)
		}
	}
	if group(b) != harlowGroup || group(c) != harlowGroup {
		t.Errorf("three spellings of one company are in the groups %s, %s and %s", harlowGroup, group(b), group(c))
	}
	if pruittGroup == harlowGroup {
		t.Error("two companies share a group")
	}
	if testGroup == harlowGroup {
		t.Error("a test run shares its company's group with the real responses")
	}

	// Every dataset carries the three columns, last, with the
	// respondent's own values on every row: the group, the name, the key.
	// The console reads all three; the data API withholds the last two
	// from a token without pmw.read.company.
	for _, dataset := range []string{"respondents", "tasks", "tools", "time_split", "open_answers", "answers"} {
		tab, err := r.PMWTable(ctx, dataset, "everything", []string{a, d})
		if err != nil {
			t.Fatal(err)
		}
		n := len(tab.Columns)
		if !slices.Equal(tab.Columns[n-3:], []string{"company_group", "company_name", "company_key"}) {
			t.Errorf("%s does not end with company_group, company_name and company_key: %v", dataset, tab.Columns)
			continue
		}
		if len(tab.Rows) == 0 {
			t.Errorf("%s has no rows for the two respondents", dataset)
		}
		for _, row := range tab.Rows {
			want := []string{harlowGroup, harlow + " Co., Inc.", harlowKey}
			if row[0] == d {
				want = []string{pruittGroup, "Pruitt " + tag + " Mechanical", pruittKey}
			}
			if !slices.Equal(row[n-3:], want) {
				t.Errorf("%s row for %s carries %v, want %v", dataset, row[0], row[n-3:], want)
			}
		}
		// Withheld, the two that name the firm are gone from the header
		// and every row, and the group stays.
		header, rows, err := r.pmwSelect(ctx, pmworkflow.Datasets[dataset], "true", []string{a, d}, []string{"company_name", "company_key"})
		if err != nil {
			t.Fatal(err)
		}
		if header[len(header)-1] != "company_group" || slices.Contains(header, "company_name") || slices.Contains(header, "company_key") {
			t.Errorf("%s with the company withheld has the header %v", dataset, header)
		}
		for _, row := range rows {
			if len(row) != len(header) {
				t.Fatalf("%s: a withheld row has %d cells under %d columns", dataset, len(row), len(header))
			}
			for _, cell := range row {
				if s, ok := cell.(string); ok && strings.Contains(strings.ToLower(s), strings.ToLower(tag)) {
					t.Errorf("%s with the company withheld still carries %q", dataset, s)
				}
			}
		}
	}

	// A correction: d was Harlow all along. It moves groups, keeps its
	// verdict, moves updated_at so a sync sees it, and the history keeps
	// what the respondent typed.
	if err := r.PMWSetReview(ctx, d, "accepted", "", "", f.adminID); err != nil {
		t.Fatal(err)
	}
	updatedAt := func(id string) time.Time {
		t.Helper()
		var at time.Time
		if err := r.pool.QueryRow(ctx, `SELECT updated_at FROM pmw_respondents WHERE public_id = $1`, id).Scan(&at); err != nil {
			t.Fatal(err)
		}
		return at
	}
	before := updatedAt(d)
	time.Sleep(5 * time.Millisecond)
	name, key, problem := pmworkflow.CheckCompany(harlow + " Company")
	if problem != pmworkflow.CompanyOK || key != harlowKey {
		t.Fatalf("the correction itself is not a valid company: %q %q %q", name, key, problem)
	}
	if err := r.PMWSetCompany(ctx, d, name, key, "  same firm, their mechanical arm  ", f.adminID); err != nil {
		t.Fatal(err)
	}
	if !updatedAt(d).After(before) {
		t.Error("a correction did not move updated_at, so a sync by time would miss it")
	}
	det, err := r.PMWGet(ctx, d)
	if err != nil {
		t.Fatal(err)
	}
	if det.Summary.Company != name || det.Summary.CompanyKey != harlowKey || det.Response.Profile.Company != name {
		t.Errorf("after the correction: summary (%q, %q), profile %q", det.Summary.Company, det.Summary.CompanyKey, det.Response.Profile.Company)
	}
	if det.Summary.ReviewStatus != "accepted" {
		t.Errorf("a correction changed the verdict to %q", det.Summary.ReviewStatus)
	}
	if len(det.History) != 2 || det.History[0].Kind != "company" || det.History[0].Status != "accepted" || det.History[0].ReviewerEmail == "" {
		t.Fatalf("the history after a correction: %+v", det.History)
	}
	for _, want := range []string{"Pruitt " + tag + " Mechanical", pruittKey, name, harlowKey, "same firm, their mechanical arm"} {
		if !strings.Contains(det.History[0].Note, want) {
			t.Errorf("the history entry %q does not keep %q", det.History[0].Note, want)
		}
	}
	if _, n := count(false, harlowKey); n != 4 {
		t.Errorf("real responses for %s after the correction: %d, want 4", harlowKey, n)
	}
	if _, n := count(false, pruittKey); n != 0 {
		t.Errorf("real responses for %s after the correction: %d, want none", pruittKey, n)
	}
	// The group follows the key: d now reads as one of Harlow's, and no
	// second group was made for a key that already had one.
	var after string
	if err := r.pool.QueryRow(ctx, `SELECT company_group FROM v_pmw_respondents WHERE user_id = $1`, d).Scan(&after); err != nil || after != harlowGroup {
		t.Errorf("the group after the correction: %q (%v), want %q", after, err, harlowGroup)
	}
	if g := group(a); g != harlowGroup {
		t.Errorf("the correction changed the group of %s from %s to %s", harlowKey, harlowGroup, g)
	}
	// A correction that respells the name and keeps the key keeps the group.
	respelt, sameKey, _ := pmworkflow.CheckCompany(harlow + " Co.")
	if sameKey != harlowKey {
		t.Fatalf("the respelling has the key %q", sameKey)
	}
	if err := r.PMWSetCompany(ctx, b, respelt, sameKey, "", f.adminID); err != nil {
		t.Fatal(err)
	}
	if g := group(b); g != harlowGroup {
		t.Errorf("a respelling moved the response from %s to %s", harlowGroup, g)
	}

	// Marked as a test run, a response leaves its company's group for the
	// test runs' one; marked back, it returns.
	if err := r.PMWSetTest(ctx, c, true, "", f.adminID); err != nil {
		t.Fatal(err)
	}
	if g := group(c); g != testGroup {
		t.Errorf("marked as a test run, the response is in %s, want the test runs' %s", g, testGroup)
	}
	if err := r.PMWSetTest(ctx, c, false, "", f.adminID); err != nil {
		t.Fatal(err)
	}
	if g := group(c); g != harlowGroup {
		t.Errorf("marked real again, the response is in %s, want %s", g, harlowGroup)
	}

	// The group goes with the last response that names the company:
	// nothing of a withdrawn response's company is kept anywhere, and the
	// company named again is a new group.
	solo := "Solo " + tag + " Builders"
	one := f.submitFrom(solo, false)
	soloGroup := group(one)
	t.Cleanup(func() { _, _ = r.pool.Exec(ctx, `DELETE FROM pmw_withdrawals WHERE public_id = $1`, one) })
	if ok, err := r.PMWWithdraw(ctx, one, "", f.adminID); err != nil || !ok {
		t.Fatalf("withdraw: %t %v", ok, err)
	}
	var left int
	if err := r.pool.QueryRow(ctx, `
		SELECT (SELECT count(*) FROM pmw_respondents WHERE company_group = $1 OR company_key = $2)
		     + (SELECT count(*) FROM pmw_review_events WHERE note ILIKE '%' || $3 || '%')
		     + (SELECT count(*) FROM pmw_withdrawals w WHERE w.public_id = $4 AND row_to_json(w)::text ILIKE '%solo%')`,
		soloGroup, "solo-"+tag+"-builders", solo, one).Scan(&left); err != nil || left != 0 {
		t.Errorf("%d rows still hold a withdrawn response's company (%v)", left, err)
	}
	again := f.submitFrom(solo, false)
	newGroup := group(again)
	if newGroup == soloGroup || !groupID.MatchString(newGroup) {
		t.Errorf("the company named again is in %q; the withdrawn response's group was %q", newGroup, soloGroup)
	}
	// A company's only response, respelt under the same key, keeps its
	// group: there is no other response to take it from, and it must not
	// draw a new one.
	soloName, soloKey, _ := pmworkflow.CheckCompany(solo + ", Inc.")
	if err := r.PMWSetCompany(ctx, again, soloName, soloKey, "", f.adminID); err != nil {
		t.Fatal(err)
	}
	if g := group(again); g != newGroup {
		t.Errorf("respelling a company's only response moved it from %s to %s", newGroup, g)
	}

	// The same correction again changes nothing and is refused, so the
	// history never holds a change that was not one.
	if err := r.PMWSetCompany(ctx, d, name, key, "", f.adminID); !errors.Is(err, ErrNoChange) {
		t.Errorf("a correction that changes nothing: %v, want ErrNoChange", err)
	}
	if det, _ := r.PMWGet(ctx, d); len(det.History) != 2 {
		t.Errorf("a refused correction left a history row: %d rows", len(det.History))
	}
	if err := r.PMWSetCompany(ctx, "pmw_zzzzzzzzzzzz", name, key, "", f.adminID); !errors.Is(err, ErrNotFound) {
		t.Errorf("a correction to a response that does not exist: %v, want ErrNotFound", err)
	}

	// A response to a form version before the question existed has no
	// company; a correction gives it one and the history says it had none.
	old, err := pmworkflow.NewPublicID()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := r.pool.Exec(ctx, `
		INSERT INTO pmw_respondents (public_id, form_version, consent_version, consented_at)
		SELECT $2, form_version, consent_version, now() FROM pmw_respondents WHERE public_id = $1`, a, old); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = r.pool.Exec(ctx, `DELETE FROM pmw_respondents WHERE public_id = $1`, old) })
	if s, _ := r.PMWSummaryByID(ctx, old); s.Company != "" || s.CompanyKey != "" || group(old) != "" {
		t.Fatalf("a response stored without a company reads (%q, %q) in the group %q", s.Company, s.CompanyKey, group(old))
	}
	if err := r.PMWSetCompany(ctx, old, name, key, "", f.adminID); err != nil {
		t.Fatal(err)
	}
	if det, _ := r.PMWGet(ctx, old); len(det.History) != 1 || !strings.Contains(det.History[0].Note, "from no company to") {
		t.Errorf("the history of a first company: %+v", det.History)
	}
	if g := group(old); g != harlowGroup {
		t.Errorf("given a company, the response is in %q, want %s", g, harlowGroup)
	}

	// The database holds the shape whoever writes: a key that is not
	// lower-case words joined by hyphens, a name without a key, and a
	// name with stray spacing are all refused.
	for what, q := range map[string]string{
		"a malformed key":      `UPDATE pmw_respondents SET company_key = 'Harlow Contracting' WHERE public_id = $1`,
		"a name without a key": `UPDATE pmw_respondents SET company_key = '' WHERE public_id = $1`,
		"a key without a name": `UPDATE pmw_respondents SET company = '' WHERE public_id = $1`,
		"an untrimmed name":    `UPDATE pmw_respondents SET company = ' Harlow' WHERE public_id = $1`,
		"a name over 80":       `UPDATE pmw_respondents SET company = repeat('a', 81) WHERE public_id = $1`,
	} {
		if _, err := r.pool.Exec(ctx, q, a); err == nil {
			t.Errorf("the table accepted %s", what)
		}
	}
	// A group cannot be set by hand: the trigger answers with its own.
	if _, err := r.pool.Exec(ctx, `UPDATE pmw_respondents SET company_group = $2 WHERE public_id = $1`, a, pruittGroup); err != nil {
		t.Fatal(err)
	}
	if g := group(a); g != harlowGroup {
		t.Errorf("a direct write moved the response to %s", g)
	}
}
