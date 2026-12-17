package server

import (
	"encoding/base64"
	"encoding/csv"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/reh3376/career-site/services/api/internal/pmworkflow"
	"github.com/reh3376/career-site/services/api/internal/servicetoken"
)

// The company question from the form to the data API (FSD FR-PMW-20),
// over real HTTP with the server wired as production wires it: the form
// asks it, a response without it is refused, what is stored is the
// cleaned name and its key, every dataset a token reads carries the
// company's opaque group and only a token holding pmw.read.company the
// name and key (FR-PMD-17), and the owner's correction is audited and
// seen by a sync.

const (
	pmwForm       = "/career.v1.PmWorkflowService/GetPmWorkflowForm"
	pmwSubmit     = "/career.v1.PmWorkflowService/SubmitPmWorkflow"
	pmwSetCompany = "/career.v1.PmWorkflowService/SetPmWorkflowCompany"
	pmwList       = "/career.v1.PmWorkflowService/ListPmWorkflowResponses"
	pmwGet        = "/career.v1.PmWorkflowService/GetPmWorkflowResponse"
)

// surveyRun posts a test run through the survey's own public method, as
// the test link does, and returns the answer. company is sent as given;
// nil leaves the profile out altogether.
func (w *pmdWorld) surveyRun(company *string) reply {
	w.t.Helper()
	msg := map[string]any{
		"consent": true, "synthetic": true,
		"formVersion": pmworkflow.Current.FormVersion, "consentVersion": pmworkflow.Current.ConsentVersion,
		"taskAnswers": []map[string]any{{"taskId": "M01", "kcr": "keep"}},
		"toolAnswers": []map[string]any{{"toolId": "T05", "uses": "yes"}},
		"timeSplits":  []map[string]any{{"splitId": "S1", "percent": 40}},
		"openAnswers": []map[string]any{{"questionId": "Q5", "text": "Cash position"}},
	}
	if company != nil {
		msg["profile"] = map[string]any{"company": *company, "role": "Project manager"}
	}
	r := w.call(pmwSubmit, msg)
	if id, _ := r.json["respondentId"].(string); r.status == http.StatusOK && id != "" {
		w.t.Cleanup(func() {
			_, _ = w.pool.Exec(w.ctx, `DELETE FROM pmw_respondents WHERE public_id = $1`, id)
			_, _ = w.pool.Exec(w.ctx, `DELETE FROM audit_log WHERE target_id = $1`, id)
			// The real version's instrument row, when nothing else needs it:
			// a later run with changed wording must be able to write its own.
			_, _ = w.pool.Exec(w.ctx, `DELETE FROM pmw_instruments i WHERE form_version = $1
				AND NOT EXISTS (SELECT 1 FROM pmw_respondents r WHERE r.form_version = i.form_version)`,
				pmworkflow.Current.FormVersion)
		})
	}
	return r
}

func TestTheCompanyQuestionFromTheFormToTheDataAPI(t *testing.T) {
	w := newPmdWorld(t, generous)
	tag := strings.TrimPrefix(w.form, "pmd-test-")

	// The form asks it, with the limits the api holds a name to.
	form := w.call(pmwForm, map[string]any{})
	q, _ := form.json["companyQuestion"].(map[string]any)
	if form.status != http.StatusOK || q["label"] != "Company" || q["help"] == "" || q["help"] == nil ||
		q["minLength"] != float64(pmworkflow.CompanyMinLength) || q["maxLength"] != float64(pmworkflow.CompanyMaxLength) {
		t.Fatalf("the form's company question: %d %v", form.status, form.json["companyQuestion"])
	}
	// And no longer calls the survey anonymous while asking for it.
	consent := strings.Join(strings.Fields(string(form.body)), " ")
	if strings.Contains(consent, "This survey is anonymous") || strings.Contains(consent, "or your company's name") {
		t.Error("the consent text still says the survey is anonymous and asks for no company")
	}
	if !strings.Contains(consent, "name of the company you work for") {
		t.Error("the consent text does not say a company name is asked for")
	}

	// A response without a company, or with one the rule refuses, is
	// refused with the reason, whoever sends it: this is the test link's
	// path, the least guarded one there is.
	str := func(s string) *string { return &s }
	for what, c := range map[string]struct {
		company *string
		problem pmworkflow.CompanyProblem
	}{
		"no profile at all":      {nil, pmworkflow.CompanyRequired},
		"an empty company":       {str(""), pmworkflow.CompanyRequired},
		"only spaces":            {str("   "), pmworkflow.CompanyRequired},
		"a way of not answering": {str("N/A"), pmworkflow.CompanyNonAnswer},
		"an address":             {str("someone@northfield.example"), pmworkflow.CompanyCharacters},
		"a formula":              {str("=SUM(A1)"), pmworkflow.CompanyCharacters},
		"a leading sign":         {str("+Northfield"), pmworkflow.CompanyStart},
		"one letter":             {str("N"), pmworkflow.CompanyLength},
		"eighty-one characters":  {str("N" + strings.Repeat("o", 80)), pmworkflow.CompanyLength},
		"far too long":           {str("N" + strings.Repeat("o", 5000)), pmworkflow.CompanyLength},
		"digits only":            {str("12345"), pmworkflow.CompanyLetter},
	} {
		r := w.surveyRun(c.company)
		if r.status != http.StatusBadRequest || r.code != "invalid_argument" || !strings.HasSuffix(r.message, pmworkflow.CompanyMessages[c.problem]) {
			t.Errorf("%s: %d %s %q, want 400 with %q", what, r.status, r.code, r.message, pmworkflow.CompanyMessages[c.problem])
		}
	}
	var stored int
	if err := w.pool.QueryRow(w.ctx, `SELECT count(*) FROM pmw_respondents WHERE company ILIKE '%' || $1 || '%'`, tag).Scan(&stored); err != nil {
		t.Fatal(err)
	}

	// Three people from one company, each writing it their own way, and
	// one from another.
	harlow := "Harlow " + tag + " Contracting"
	harlowKey, pruittKey := "harlow-"+tag+"-contracting", "pruitt-"+tag+"-mechanical"
	given := []string{"  " + harlow + "   Co., Inc. ", strings.ToUpper(harlow), "The " + harlow + " Company", "Pruitt " + tag + " Mechanical"}
	cleaned := []string{harlow + " Co., Inc.", strings.ToUpper(harlow), "The " + harlow + " Company", "Pruitt " + tag + " Mechanical"}
	var ids []string
	for _, name := range given {
		r := w.surveyRun(&name)
		id, _ := r.json["respondentId"].(string)
		if r.status != http.StatusOK || id == "" {
			t.Fatalf("a response from %q: %d %s", name, r.status, r.body)
		}
		ids = append(ids, id)
	}

	// What a token reads (FR-PMD-17). Every token reads the company
	// group: one opaque id for everyone at one firm. Only a token holding
	// pmw.read.company reads which firm: the cleaned name and the key.
	_, token := w.token(allScopes...)
	_, full := w.token(servicetoken.ScopeCurated, servicetoken.ScopeTest, servicetoken.ScopeCompany)
	groupID := regexp.MustCompile(`^cg_[0-9a-f]{12}$`)
	// Every name here carries the test's tag, and so does its key, so a
	// body that holds the tag holds a company.
	names := func(body []byte) bool { return strings.Contains(strings.ToLower(string(body)), strings.ToLower(tag)) }

	var groups []string
	for i, id := range ids {
		r := w.call(pmdGet, map[string]any{"respondentId": id}, bearer(token)...)
		doc, _ := r.json["respondent"].(map[string]any)
		g, _ := doc["company_group"].(string)
		if r.status != http.StatusOK || !groupID.MatchString(g) {
			t.Fatalf("GetPmRespondent %s without the company scope: %d group %q", id, r.status, g)
		}
		if _, ok := doc["company_name"]; ok || names(r.body) {
			t.Errorf("GetPmRespondent %s without the company scope carries the company: %.300s", id, r.body)
		}
		if _, ok := doc["company_key"]; ok {
			t.Errorf("GetPmRespondent %s without the company scope carries company_key", id)
		}
		// Nested, the respondent's columns are not repeated on each row.
		for _, list := range []string{"tasks", "tools", "time_split", "open_answers"} {
			for _, row := range doc[list].([]any) {
				if _, ok := row.(map[string]any)["company_group"]; ok {
					t.Errorf("GetPmRespondent %s: a nested %s row repeats the company group", id, list)
				}
			}
		}
		groups = append(groups, g)

		r = w.call(pmdGet, map[string]any{"respondentId": id}, bearer(full)...)
		doc, _ = r.json["respondent"].(map[string]any)
		wantKey := harlowKey
		if i == 3 {
			wantKey = pruittKey
		}
		if r.status != http.StatusOK || doc["company_name"] != cleaned[i] || doc["company_key"] != wantKey || doc["company_group"] != g {
			t.Errorf("GetPmRespondent %s with the company scope: %d name %q key %q group %q, want %q %q %q",
				id, r.status, doc["company_name"], doc["company_key"], doc["company_group"], cleaned[i], wantKey, g)
		}
	}
	// Three spellings of one company are one group; another company is another.
	if groups[0] != groups[1] || groups[1] != groups[2] || groups[3] == groups[0] {
		t.Fatalf("the groups: %v, want the first three the same and the fourth different", groups)
	}
	// The id is not made from the key: nothing of the name is in it.
	if strings.Contains(groups[0], tag[:4]) {
		t.Errorf("the group id %s holds part of the company's name", groups[0])
	}

	list := w.call(pmdList, map[string]any{"scope": "test", "formVersion": pmworkflow.Current.FormVersion, "pageSize": 500}, bearer(token)...)
	if list.status != http.StatusOK || names(list.body) {
		t.Fatalf("list without the company scope: %d, carries a company: %t", list.status, names(list.body))
	}
	byGroup := map[string]int{}
	for _, row := range list.json["rows"].([]any) {
		m := row.(map[string]any)
		if g, _ := m["company_group"].(string); g == groups[0] || g == groups[3] {
			byGroup[g]++
		}
		if _, ok := m["company_key"]; ok {
			t.Fatal("a list row without the company scope carries company_key")
		}
	}
	if byGroup[groups[0]] != 3 || byGroup[groups[3]] != 1 {
		t.Errorf("grouping the list by company_group: %v, want 3 and 1", byGroup)
	}

	for _, c := range []struct {
		what  string
		token string
		tail  []string
	}{
		{"without the company scope", token, []string{"company_group"}},
		{"with the company scope", full, []string{"company_group", "company_name", "company_key"}},
	} {
		manifest := w.call(pmdManifest, map[string]any{}, bearer(c.token)...)
		datasets, _ := manifest.json["datasets"].([]any)
		if len(datasets) != 6 {
			t.Fatalf("the manifest lists %d datasets", len(datasets))
		}
		book := w.call(pmdCodebook, map[string]any{}, bearer(c.token)...)
		if book.status != http.StatusOK || book.json["codebookVersion"] != "pmw-codebook-2" {
			t.Fatalf("the codebook %s: %d %v", c.what, book.status, book.json["codebookVersion"])
		}
		for _, d := range datasets {
			ds := d.(map[string]any)
			name, _ := ds["name"].(string)
			var cols []string
			for _, col := range ds["columns"].([]any) {
				cols = append(cols, col.(string))
			}
			n := len(cols)
			if n < 4 || !slices.Equal(cols[n-len(c.tail):], c.tail) || slices.Contains(cols[:n-len(c.tail)], "company_key") ||
				slices.Contains(cols[:n-len(c.tail)], "company_name") {
				t.Errorf("the manifest's %s columns %s end %v, want %v", name, c.what, cols[max(0, n-4):], c.tail)
			}
			// The codebook describes all three to every token and says what
			// each needs; the manifest is the ones this token's rows carry.
			var readable []string
			for _, x := range book.json["datasets"].([]any) {
				if bd := x.(map[string]any); bd["name"] == name {
					for _, y := range bd["columns"].([]any) {
						col := y.(map[string]any)
						cname := col["name"].(string)
						identifying := cname == "company_name" || cname == "company_key"
						if (col["identifying"] == true) != identifying || (col["scope"] == "pmw.read.company") != identifying {
							t.Errorf("the codebook's %s.%s: identifying %v, scope %v", name, cname, col["identifying"], col["scope"])
						}
						if !identifying || c.token == full {
							readable = append(readable, cname)
						}
					}
				}
			}
			if !slices.Equal(readable, cols) {
				t.Errorf("%s %s: the codebook's readable columns %v are not the manifest's %v", name, c.what, readable, cols)
			}

			e := w.call(pmdExport, map[string]any{"dataset": name, "scope": "test", "respondentIds": ids}, bearer(c.token)...)
			if e.status != http.StatusOK {
				t.Fatalf("export %s: %d %s", name, e.status, e.body)
			}
			raw, _ := base64.StdEncoding.DecodeString(e.json["data"].(string))
			recs, err := csv.NewReader(strings.NewReader(string(raw))).ReadAll()
			if err != nil || len(recs) < 2 {
				t.Fatalf("export %s is not a CSV with rows: %v", name, err)
			}
			if !slices.Equal(recs[0], cols) {
				t.Errorf("export %s header %s is not the manifest's columns: %v", name, c.what, recs[0])
			}
			gi := slices.Index(recs[0], "company_group")
			for _, rec := range recs[1:] {
				if rec[gi] != groups[0] && rec[gi] != groups[3] {
					t.Errorf("export %s row for %s has company_group %q", name, rec[0], rec[gi])
				}
				if c.token == full && rec[len(rec)-1] != harlowKey && rec[len(rec)-1] != pruittKey {
					t.Errorf("export %s row for %s has company_key %q", name, rec[0], rec[len(rec)-1])
				}
			}
			if c.token == token && names(raw) {
				t.Errorf("export %s without the company scope carries a company", name)
			}
			j := w.call(pmdExport, map[string]any{"dataset": name, "scope": "test", "format": "json", "respondentIds": ids}, bearer(c.token)...)
			rawJSON, _ := base64.StdEncoding.DecodeString(j.json["data"].(string))
			if j.status != http.StatusOK || names(rawJSON) != (c.token == full) {
				t.Errorf("export %s as JSON %s: %d, carries a company: %t", name, c.what, j.status, names(rawJSON))
			}
		}
		all := w.call(pmdExport, map[string]any{"dataset": "all", "scope": "test", "format": "json", "respondentIds": ids}, bearer(c.token)...)
		rawAll, _ := base64.StdEncoding.DecodeString(all.json["data"].(string))
		if all.status != http.StatusOK || names(rawAll) != (c.token == full) {
			t.Errorf("the all export %s: %d, carries a company: %t", c.what, all.status, names(rawAll))
		}
	}
	// The codebook has the question as an item from the version that
	// first asked it, under the column that holds what was typed. It is
	// in no canonical_id column: its answer is the company columns.
	book := w.call(pmdCodebook, map[string]any{"scope": "test"}, bearer(token)...)
	var asked map[string]any
	for _, x := range book.json["items"].([]any) {
		if it := x.(map[string]any); it["canonicalId"] == "profile.company_name" {
			asked = it
		}
	}
	if asked == nil || asked["kind"] != "profile" {
		t.Fatalf("the codebook has no profile.company_name item: %v", asked)
	}
	versions := asked["versions"].([]any)
	first, last := versions[0].(map[string]any), versions[len(versions)-1].(map[string]any)
	if first["change"] != "added" || last["formVersion"] != pmworkflow.Current.FormVersion || last["itemId"] != "company_name" || last["text"] != "Company" {
		t.Errorf("the company item's versions: %v", versions)
	}
	for _, x := range book.json["datasets"].([]any) {
		ds := x.(map[string]any)
		for _, y := range ds["columns"].([]any) {
			col := y.(map[string]any)
			if col["name"] != "canonical_id" {
				continue
			}
			values, _ := col["allowedValues"].([]any)
			if len(values) == 0 || slices.Contains(values, any("profile.company_name")) || !slices.Contains(values, any("profile.role")) {
				t.Errorf("%s.canonical_id allows %d values, with the company item among them: %t", ds["name"], len(values), slices.Contains(values, any("profile.company_name")))
			}
		}
	}

	// The company scope adds columns and never rows: with curated it
	// reads no test run and no unreviewed response.
	_, narrow := w.token(servicetoken.ScopeCurated, servicetoken.ScopeCompany)
	for _, scope := range []string{"test", "usable"} {
		for what, r := range map[string]reply{
			"list":   w.call(pmdList, map[string]any{"scope": scope}, bearer(narrow)...),
			"export": w.call(pmdExport, map[string]any{"dataset": "respondents", "scope": scope}, bearer(narrow)...),
		} {
			if r.status != http.StatusForbidden || r.code != "permission_denied" || names(r.body) {
				t.Errorf("%s at %s with curated and company: %d %s", what, scope, r.status, r.body)
			}
		}
	}
	if r := w.call(pmdGet, map[string]any{"respondentId": ids[0]}, bearer(narrow)...); r.status != http.StatusNotFound {
		t.Errorf("a test run read with curated and company: %d %s", r.status, r.body)
	}
	if m := w.call(pmdManifest, map[string]any{}, bearer(narrow)...); m.status == http.StatusOK {
		counts, _ := m.json["counts"].([]any)
		for _, c := range counts {
			if scope := c.(map[string]any)["scope"]; scope != "curated" {
				t.Errorf("a curated and company token's manifest counts the %v scope", scope)
			}
		}
	} else {
		t.Errorf("manifest with curated and company: %d %s", m.status, m.body)
	}

	// The company is not an answer row: its answer would be the name, in
	// a column every token reads.
	ans := w.call(pmdExport, map[string]any{"dataset": "answers", "scope": "test", "format": "json", "respondentIds": ids[:1]}, bearer(full)...)
	raw, _ := base64.StdEncoding.DecodeString(ans.json["data"].(string))
	if strings.Contains(string(raw), `"item_id": "company"`) || strings.Contains(string(raw), `"canonical_id": "profile.company"`) {
		t.Errorf("the answers dataset has the company as an answer: %.300s", raw)
	}

	// The console lists a lane's companies and narrows to one.
	admin := []string{"Cookie", w.adminCookie}
	lane := w.call(pmwList, map[string]any{"reviewStatus": "all", "testRuns": true, "companyKey": harlowKey}, admin...)
	if rows, _ := lane.json["responses"].([]any); lane.status != http.StatusOK || len(rows) != 3 {
		t.Errorf("the console's list for %s: %d, %d rows, want 3", harlowKey, lane.status, len(rows))
	}
	found := map[string]float64{}
	for _, c := range lane.json["companies"].([]any) {
		m := c.(map[string]any)
		found[m["companyKey"].(string)], _ = m["count"].(float64)
	}
	if found[harlowKey] != 3 || found[pruittKey] != 1 {
		t.Errorf("the console's companies: %v under %s, %v under %s; want 3 and 1", found[harlowKey], harlowKey, found[pruittKey], pruittKey)
	}

	// A key that could not be one is refused, not answered with an
	// empty list that reads as "this company has no responses". The
	// name as typed is the commonest mistake: the filter takes the key.
	for _, bad := range []string{"Harlow & Reyes", "HARLOW", "harlow reyes", "-harlow", "harlow--reyes", "harlow_reyes"} {
		r := w.call(pmwList, map[string]any{"reviewStatus": "all", "testRuns": true, "companyKey": bad}, admin...)
		if r.status != http.StatusBadRequest || r.code != "invalid_argument" {
			t.Errorf("the console's list with company_key %q: %d %s, want 400 invalid_argument", bad, r.status, r.code)
		}
	}
	// A well-formed key nobody gave is an empty list, which is true.
	none := w.call(pmwList, map[string]any{"reviewStatus": "all", "testRuns": true, "companyKey": "nobody-gave-this"}, admin...)
	if rows, _ := none.json["responses"].([]any); none.status != http.StatusOK || len(rows) != 0 {
		t.Errorf("the console's list for a key nobody gave: %d, %d rows, want 200 and none", none.status, len(rows))
	}

	// The owner's correction: the fourth was Harlow all along.
	var mark time.Time
	if err := w.pool.QueryRow(w.ctx, `SELECT clock_timestamp()`).Scan(&mark); err != nil {
		t.Fatal(err)
	}
	set := func(id, company, note string, headers ...string) reply {
		return w.call(pmwSetCompany, map[string]any{"respondentId": id, "company": company, "note": note}, headers...)
	}
	// Not without the owner's session, and never with a service token.
	if r := set(ids[3], harlow, ""); r.status != http.StatusUnauthorized {
		t.Errorf("a correction with no session: %d %s", r.status, r.body)
	}
	if r := set(ids[3], harlow, "", bearer(token)...); r.status != http.StatusUnauthorized {
		t.Errorf("a correction with a service token: %d %s", r.status, r.body)
	}
	// Held to the survey's own rule.
	if r := set(ids[3], "n/a", "", admin...); r.status != http.StatusBadRequest || !strings.HasSuffix(r.message, pmworkflow.CompanyMessages[pmworkflow.CompanyNonAnswer]) {
		t.Errorf("a correction to a non-answer: %d %q", r.status, r.message)
	}
	if r := set(ids[3], "<b>Harlow</b>", "", admin...); r.status != http.StatusBadRequest {
		t.Errorf("a correction with markup: %d %s", r.status, r.body)
	}
	ok := set(ids[3], "  "+harlow+"  ", "their mechanical arm", admin...)
	sum, _ := ok.json["summary"].(map[string]any)
	if ok.status != http.StatusOK || sum["company"] != harlow || sum["companyKey"] != harlowKey {
		t.Fatalf("the correction: %d %s", ok.status, ok.body)
	}
	if r := set(ids[3], harlow, "", admin...); r.status != http.StatusPreconditionFailed && r.code != "failed_precondition" {
		t.Errorf("the same correction again: %d %s %s", r.status, r.code, r.body)
	}
	if r := set("pmw_"+strings.Repeat("z", 12), harlow, "", admin...); r.status != http.StatusNotFound {
		t.Errorf("a correction to a response that is not there: %d %s", r.status, r.body)
	}

	// It is in the audit log against the owner, naming the response and
	// not the company (the log outlives a withdrawal), and the refused
	// ones are there as refusals.
	rows, err := w.pool.Query(w.ctx, `
		SELECT COALESCE(payload_json->>'outcome', ''), payload_json::text, target_type
		FROM audit_log WHERE action = $1 AND target_id = $2 AND actor_user_id = $3 ORDER BY id`,
		pmwSetCompany, ids[3], w.adminID)
	if err != nil {
		t.Fatal(err)
	}
	var outcomes, payloads []string
	for rows.Next() {
		var outcome, payload, target string
		if err := rows.Scan(&outcome, &payload, &target); err != nil {
			t.Fatal(err)
		}
		if target != "pmw_respondent" {
			t.Errorf("audit target type %q", target)
		}
		outcomes, payloads = append(outcomes, outcome), append(payloads, payload)
	}
	rows.Close()
	if got := strings.Join(outcomes, ","); got != "invalid_argument,invalid_argument,ok,failed_precondition" {
		t.Errorf("audit outcomes for the corrections: %s (%v)", got, payloads)
	}
	for _, payload := range payloads {
		if names([]byte(payload)) || strings.Contains(payload, `"company"`) {
			t.Errorf("an audit row for a correction holds the company: %s", payload)
		}
	}

	// A sync that asks what changed sees the corrected row, in its new
	// group, and the console shows the history with what was typed.
	since := w.call(pmdList, map[string]any{
		"scope": "test", "formVersion": pmworkflow.Current.FormVersion, "updatedSince": mark.UTC().Format(time.RFC3339Nano),
	}, bearer(token)...)
	var changed []map[string]any
	for _, row := range since.json["rows"].([]any) {
		if m := row.(map[string]any); m["user_id"] == ids[3] {
			changed = append(changed, m)
		}
	}
	// Without the company scope the change shows as the row moving to
	// the other group, which is all such a token can know of it.
	if len(changed) != 1 || changed[0]["company_group"] != groups[0] || changed[0]["company_key"] != nil {
		t.Errorf("updatedSince after the correction, without the company scope: %v", changed)
	}
	sinceFull := w.call(pmdList, map[string]any{
		"scope": "test", "formVersion": pmworkflow.Current.FormVersion, "updatedSince": mark.UTC().Format(time.RFC3339Nano),
	}, bearer(full)...)
	changed = changed[:0]
	for _, row := range sinceFull.json["rows"].([]any) {
		if m := row.(map[string]any); m["user_id"] == ids[3] {
			changed = append(changed, m)
		}
	}
	if len(changed) != 1 || changed[0]["company_name"] != harlow || changed[0]["company_key"] != harlowKey || changed[0]["company_group"] != groups[0] {
		t.Errorf("updatedSince after the correction, with the company scope: %v", changed)
	}
	det := w.call(pmwGet, map[string]any{"respondentId": ids[3]}, admin...)
	hist, _ := det.json["history"].([]any)
	if det.status != http.StatusOK || len(hist) != 1 {
		t.Fatalf("the response's history: %d %s", det.status, det.body)
	}
	entry := hist[0].(map[string]any)
	note, _ := entry["note"].(string)
	if entry["kind"] != "company" || !strings.Contains(note, "Pruitt "+tag+" Mechanical") || !strings.Contains(note, "their mechanical arm") {
		t.Errorf("the history entry: %v", entry)
	}
	// The history is the owner's record: no token reads it.
	for _, tok := range []string{token, full} {
		api := w.call(pmdGet, map[string]any{"respondentId": ids[3]}, bearer(tok)...)
		if strings.Contains(string(api.body), "their mechanical arm") || strings.Contains(string(api.body), "Pruitt "+tag) {
			t.Errorf("the data API returned the correction's note or the replaced name: %.300s", api.body)
		}
	}

	// Nothing the refused submissions sent was stored.
	var after int
	if err := w.pool.QueryRow(w.ctx, `SELECT count(*) FROM pmw_respondents WHERE company ILIKE '%' || $1 || '%'`, tag).Scan(&after); err != nil {
		t.Fatal(err)
	}
	if after != stored+4 {
		t.Errorf("%d responses stored for this test, want the 4 accepted ones", after-stored)
	}

	// The stored definition of this form version records the question.
	inst := w.call(pmdInstrument, map[string]any{"formVersion": pmworkflow.Current.FormVersion}, bearer(token)...)
	def, _ := inst.json["definition"].(map[string]any)
	cq, _ := def["companyQuestion"].(map[string]any)
	if inst.status != http.StatusOK || cq["label"] != "Company" || cq["maxLength"] != float64(pmworkflow.CompanyMaxLength) {
		t.Errorf("the stored instrument's company question: %d %v", inst.status, def["companyQuestion"])
	}
}
