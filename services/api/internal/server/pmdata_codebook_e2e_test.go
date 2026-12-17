package server

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/reh3376/career-site/services/api/internal/pmworkflow"
	"github.com/reh3376/career-site/services/api/internal/servicetoken"
)

// The codebook (FSD FR-PMD-16) over the whole path: two form versions
// are stored with forms that differ in known ways, and the codebook
// must follow every item between them by its canonical id, count each
// version's respondents at the scope asked, and give the columns'
// answers from the version asked about.
//
// The two are stored as first served in 2199, after anything another
// test stores, so nothing comes between them in the codebook's order;
// what comes before them depends on the database, so only these items
// and these versions are judged.
func TestTheCodebookFollowsItemsThroughStoredVersions(t *testing.T) {
	w := newPmdWorld(t, generous)
	a, b := w.form+"-a", w.form+"-b"
	t.Cleanup(func() {
		for _, v := range []string{a, b} {
			_, _ = w.pool.Exec(w.ctx, `DELETE FROM pmw_respondents WHERE form_version = $1`, v)
			_, _ = w.pool.Exec(w.ctx, `DELETE FROM pmw_instruments WHERE form_version = $1`, v)
		}
	})
	// Version a: two tasks in one group, a tool, a time split row, a
	// question and two roles. Version b: the first task unchanged, the
	// second reworded, a third added in a new group, the tool dropped,
	// and a third role.
	form := func(task2, roles string, extraGroup, tool bool) string {
		groups := `{"label":"Inbox","tasks":[{"id":"Z91","text":"Sort the inbox"},{"id":"Z92","text":"` + task2 + `"}]}`
		if extraGroup {
			groups += `,{"label":"Field","tasks":[{"id":"Z93","text":"Walk the site"}]}`
		}
		tools := `[]`
		if tool {
			tools = `[{"id":"T91","name":"Scheduler","asksProduct":true}]`
		}
		return `{"sections":[{"id":"zone","title":"Zone","hoursUnit":"hours per week","groups":[` + groups + `]}],` +
			`"tools":` + tools + `,"timeSplits":[{"id":"S91","name":"Field time"}],"questions":[{"id":"Q91","text":"What breaks?"}],` +
			`"profileOptions":{"roles":[` + roles + `],"firmSizes":["1-10","11-50"],"yearsPm":["0-2"],"jobSizes":["Small"]}}`
	}
	for i, v := range []struct{ version, def string }{
		{a, form("Return calls", `"Alpha","Beta"`, false, true)},
		{b, form("Return phone calls", `"Alpha","Beta","Gamma"`, true, false)},
	} {
		if _, err := w.pool.Exec(w.ctx, `
      INSERT INTO pmw_instruments (form_version, consent_version, consent_text, definition, first_served_at)
      VALUES ($1, 'pmd-consent', 'consent', $2, timestamptz '2199-01-01T00:00:00Z' + make_interval(days => $3))`,
			v.version, v.def, i); err != nil {
			t.Fatal(err)
		}
	}
	submitAs := func(version string, test bool) string {
		t.Helper()
		in := pmworkflow.Current
		in.FormVersion = version
		resp := pmworkflow.Response{
			Consent: true, FormVersion: version, ConsentVersion: in.ConsentVersion,
			Profile: pmworkflow.Profile{Company: "Northfield Builders", Role: "Project manager"},
			Tasks:   []pmworkflow.TaskAnswer{{TaskID: "M01", KCR: "keep"}}, Synthetic: test,
		}
		if err := in.Check(&resp); err != nil {
			t.Fatal(err)
		}
		id, err := w.repo.PMWInsert(w.ctx, &in, []byte(`{}`), &resp)
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	w.judge(submitAs(a, false), "accepted")
	submitAs(a, false)
	submitAs(b, true)
	_, token := w.token(servicetoken.ScopeCurated, servicetoken.ScopeTest)

	r := w.call(pmdCodebook, map[string]any{"formVersion": a}, bearer(token)...)
	if r.status != http.StatusOK {
		t.Fatalf("codebook: %d %s", r.status, r.body)
	}
	if r.json["codebookVersion"] != "pmw-codebook-2" || r.json["formVersion"] != a || r.json["minGroupSize"] != float64(5) {
		t.Errorf("codebook head: version %v, form %v, min group %v", r.json["codebookVersion"], r.json["formVersion"], r.json["minGroupSize"])
	}

	// The versions: each stored one with its counts at curated, and the
	// one served now marked, once.
	versions := map[string]map[string]any{}
	current := 0
	for _, x := range r.json["formVersions"].([]any) {
		v := x.(map[string]any)
		versions[v["formVersion"].(string)] = v
		if v["current"] == true {
			current++
			if v["formVersion"] != pmworkflow.Current.FormVersion {
				t.Errorf("%v is marked current; the survey serves %s", v["formVersion"], pmworkflow.Current.FormVersion)
			}
		}
	}
	if current != 1 {
		t.Errorf("%d versions marked current, want 1", current)
	}
	if v := versions[a]; v == nil || v["respondents"] != float64(1) || v["lastSubmittedAt"] == nil ||
		v["firstServedAt"] != "2199-01-01T00:00:00Z" || v["consentVersion"] != "pmd-consent" {
		t.Errorf("version a at curated: %v (one accepted of two)", v)
	}
	if v := versions[b]; v == nil || v["respondents"] != nil || v["lastSubmittedAt"] != nil {
		t.Errorf("version b at curated: %v (only a test run, which curated never counts)", v)
	}

	// The datasets, every one, with answers from version a.
	datasets := r.json["datasets"].([]any)
	var names []string
	for _, d := range datasets {
		names = append(names, d.(map[string]any)["name"].(string))
	}
	if strings.Join(names, " ") != "respondents tasks tools time_split open_answers answers" {
		t.Errorf("datasets %v", names)
	}
	if got := allowed(r, "respondents", "role"); got != "Alpha Beta" {
		t.Errorf("respondents.role answers at version a: %q", got)
	}
	if got := allowed(r, "tasks", "task_group"); got != "Inbox" {
		t.Errorf("tasks.task_group answers at version a: %q", got)
	}
	if got := allowed(r, "respondents", "form_version"); !strings.Contains(got, a) || !strings.Contains(got, b) {
		t.Errorf("respondents.form_version answers %q lack the stored versions", got)
	}
	if got := allowed(r, "tasks", "canonical_id"); !strings.Contains(got, "task.Z92") || !strings.Contains(got, "profile.role") {
		t.Errorf("tasks.canonical_id answers at version a: %q", got)
	}
	if c := column(r, "tasks", "task_text"); c["freeText"] != true || c["groupable"] == true {
		t.Errorf("tasks.task_text is typed text and never a group key: %v", c)
	}
	if c := column(r, "respondents", "user_id"); c["groupable"] == true {
		t.Errorf("user_id is never a group key: %v", c)
	}

	// The items, followed from a to b.
	want := map[string]string{
		"task.Z91":        "added same",
		"task.Z92":        "added reworded",
		"task.Z93":        "added",
		"tool.T91":        "added removed",
		"time_split.S91":  "added same",
		"question.Q91":    "added same",
		"profile.role":    "reworded",
		"profile.support": "same",
	}
	got := map[string]string{}
	for _, x := range r.json["items"].([]any) {
		it := x.(map[string]any)
		var steps []string
		for _, y := range it["versions"].([]any) {
			v := y.(map[string]any)
			if v["formVersion"] == a || v["formVersion"] == b {
				steps = append(steps, fmt.Sprint(v["change"]))
			}
			if v["formVersion"] == b && it["canonicalId"] == "tool.T91" && (v["text"] != nil || v["itemId"] != "T91") {
				t.Errorf("the removed tool's entry: %v", v)
			}
		}
		got[it["canonicalId"].(string)] = strings.Join(steps, " ")
	}
	for id, steps := range want {
		g := got[id]
		// Profile fields exist in every version, so what a made of them
		// depends on what came before it; b against a does not.
		if strings.HasPrefix(id, "profile.") {
			if parts := strings.Fields(g); len(parts) == 0 || parts[len(parts)-1] != steps {
				t.Errorf("%s from a to b: %q, want b %s", id, g, steps)
			}
			continue
		}
		if g != steps {
			t.Errorf("%s from a to b: %q, want %q", id, g, steps)
		}
	}

	// One dataset, at version b, counted at test.
	r = w.call(pmdCodebook, map[string]any{"formVersion": b, "dataset": "tasks", "scope": "test"}, bearer(token)...)
	if r.status != http.StatusOK || len(r.json["datasets"].([]any)) != 1 {
		t.Fatalf("one dataset: %d %s", r.status, r.body)
	}
	if got := allowed(r, "tasks", "task_group"); got != "Inbox Field" {
		t.Errorf("tasks.task_group answers at version b: %q", got)
	}
	for _, x := range r.json["formVersions"].([]any) {
		if v := x.(map[string]any); v["formVersion"] == b && v["respondents"] != float64(1) {
			t.Errorf("version b at test: %v (one test run)", v)
		}
	}
	// With no version named, the one served now.
	if r := w.call(pmdCodebook, map[string]any{"dataset": "respondents"}, bearer(token)...); r.status != http.StatusOK ||
		r.json["formVersion"] != pmworkflow.Current.FormVersion || allowed(r, "respondents", "role") != strings.Join(pmworkflow.Current.Roles, " ") {
		t.Errorf("the served version's codebook: %d %v %q", r.status, r.json["formVersion"], allowed(r, "respondents", "role"))
	}

	// Refusals.
	for name, c := range map[string]struct {
		msg    map[string]any
		status int
		code   string
	}{
		"a version never stored":    {map[string]any{"formVersion": "no-such-version"}, http.StatusNotFound, "not_found"},
		"a version too long":        {map[string]any{"formVersion": strings.Repeat("v", 65)}, http.StatusBadRequest, "invalid_argument"},
		"a dataset there is not":    {map[string]any{"dataset": "contacts"}, http.StatusBadRequest, "invalid_argument"},
		"a scope there is not":      {map[string]any{"scope": "everything"}, http.StatusBadRequest, "invalid_argument"},
		"a scope the token lacks":   {map[string]any{"scope": "usable"}, http.StatusForbidden, "permission_denied"},
		"another procedure's field": {map[string]any{"respondentId": "pmw_aaaaaaaaaaaa"}, http.StatusBadRequest, "invalid_argument"},
	} {
		r := w.call(pmdCodebook, c.msg, bearer(token)...)
		if r.status != c.status || r.code != c.code {
			t.Errorf("%s: %d %s, want %d %s", name, r.status, r.body, c.status, c.code)
		}
	}
}

// Every child dataset row carries its item's canonical id, the same
// one the codebook names; a task or tool the respondent added has none.
func TestEveryChildRowCarriesItsCanonicalID(t *testing.T) {
	w := newPmdWorld(t, generous)
	id := w.submit(false)
	w.judge(id, "accepted")
	_, token := w.token(servicetoken.ScopeCurated)

	want := map[string][]string{
		"tasks":        {"task.M01", "<nil>"},
		"tools":        {"tool.T05"},
		"time_split":   {"time_split.S1", "time_split.S3"},
		"open_answers": {"question.Q5"},
	}
	for dataset, ids := range want {
		r := w.call(pmdExport, map[string]any{"dataset": dataset, "format": "json", "respondentIds": []string{id}}, bearer(token)...)
		if r.status != http.StatusOK {
			t.Fatalf("%s: %d %s", dataset, r.status, r.body)
		}
		var got []string
		for _, row := range exportRows(t, r) {
			got = append(got, fmt.Sprint(row["canonical_id"]))
		}
		slices.Sort(got)
		slices.Sort(ids)
		if !slices.Equal(got, ids) {
			t.Errorf("%s canonical ids %v, want %v", dataset, got, ids)
		}
	}
	// The long dataset: every part, the profile included.
	r := w.call(pmdExport, map[string]any{"dataset": "answers", "format": "json", "respondentIds": []string{id}}, bearer(token)...)
	if r.status != http.StatusOK {
		t.Fatalf("answers: %d %s", r.status, r.body)
	}
	byPart := map[string][]string{}
	for _, m := range exportRows(t, r) {
		byPart[m["part"].(string)] = append(byPart[m["part"].(string)], fmt.Sprint(m["canonical_id"]))
	}
	if !slices.Contains(byPart["profile"], "profile.role") || !slices.Contains(byPart["profile"], "profile.firm_size") ||
		!slices.Contains(byPart["task"], "task.M01") || !slices.Contains(byPart["task"], "<nil>") ||
		!slices.Contains(byPart["tool"], "tool.T05") || !slices.Contains(byPart["time_split"], "time_split.S1") ||
		!slices.Contains(byPart["open_question"], "question.Q5") {
		t.Errorf("answers' canonical ids by part: %v", byPart)
	}
	for part, got := range byPart {
		for _, c := range got {
			if c != "<nil>" && !strings.HasPrefix(c, strings.Replace(part, "open_question", "question", 1)+".") {
				t.Errorf("a %s row carries %s", part, c)
			}
		}
	}
}

// exportRows is a JSON export's rows: its data is base64 of a JSON array.
func exportRows(t *testing.T, r reply) []map[string]any {
	t.Helper()
	raw, _ := r.json["data"].(string)
	data, err := base64.StdEncoding.DecodeString(raw)
	if err != nil {
		t.Fatalf("export data is not base64: %v", err)
	}
	var rows []map[string]any
	if err := json.Unmarshal(data, &rows); err != nil {
		t.Fatalf("export data is not a JSON array of rows: %v: %.200s", err, data)
	}
	if len(rows) == 0 {
		t.Fatal("the export has no rows")
	}
	return rows
}

// column is one column of one dataset in a codebook reply.
func column(r reply, dataset, name string) map[string]any {
	for _, d := range r.json["datasets"].([]any) {
		ds := d.(map[string]any)
		if ds["name"] != dataset {
			continue
		}
		for _, c := range ds["columns"].([]any) {
			if col := c.(map[string]any); col["name"] == name {
				return col
			}
		}
	}
	return nil
}

// allowed is a column's allowed values, joined by spaces.
func allowed(r reply, dataset, name string) string {
	c := column(r, dataset, name)
	vals, _ := c["allowedValues"].([]any)
	out := make([]string, 0, len(vals))
	for _, v := range vals {
		out = append(out, fmt.Sprint(v))
	}
	return strings.Join(out, " ")
}
