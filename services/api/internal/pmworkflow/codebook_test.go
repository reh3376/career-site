package pmworkflow

import (
	"encoding/json"
	"os"
	"slices"
	"strings"
	"testing"
)

type ledgerEntry struct {
	Kind      string   `json:"kind"`
	Text      string   `json:"text"`
	Options   []string `json:"options,omitempty"`
	RetiredIn string   `json:"retired_in,omitempty"`
}

type ledger struct {
	IDs     map[string]ledgerEntry `json:"ids"`
	Retired map[string]ledgerEntry `json:"retired"`
}

func readLedger(t *testing.T) ledger {
	t.Helper()
	b, err := os.ReadFile("testdata/instrument_ids.json")
	if err != nil {
		t.Fatal(err)
	}
	var l ledger
	if err := json.Unmarshal(b, &l); err != nil {
		t.Fatal(err)
	}
	return l
}

// An id is canonical: it means one thing in every form version, and is
// never given to something else. The ledger is where each id's meaning
// is written down, so any change to what the form asks is a decision
// someone makes in a diff, not an accident.
func TestEveryIDIsInTheLedger(t *testing.T) {
	l := readLedger(t)
	served := map[string]bool{}
	for _, it := range Current.Codebook() {
		id := it.CanonicalID()
		served[id] = true
		if r, ok := l.Retired[id]; ok {
			t.Errorf("%s was retired in %s and cannot be used again: give this %s a new id", id, r.RetiredIn, it.Kind)
			continue
		}
		e, ok := l.IDs[id]
		switch {
		case !ok:
			t.Errorf("%s (%q) is not in testdata/instrument_ids.json: add it", id, it.Text)
		case e.Kind != it.Kind:
			t.Errorf("%s is a %s in the ledger and a %s in the form: an id keeps its kind", id, e.Kind, it.Kind)
		case e.Text != it.Text || !slices.Equal(e.Options, it.Options):
			t.Errorf("%s now reads %q (options %v); the ledger has %q (options %v). Same meaning: update the ledger, "+
				"and the API will report it reworded. Different meaning: give it a new id and retire %s",
				id, it.Text, it.Options, e.Text, e.Options, id)
		}
	}
	for id := range l.IDs {
		if !served[id] {
			t.Errorf("%s is in the ledger but the form no longer asks it: move it to retired, with the form version that dropped it", id)
		}
		if _, ok := l.Retired[id]; ok {
			t.Errorf("%s is both live and retired in the ledger", id)
		}
	}
	for id, r := range l.Retired {
		if r.RetiredIn == "" {
			t.Errorf("retired %s does not say which form version dropped it", id)
		}
	}
}

// The ids are unique within a version, whatever their kind: a dataset
// keys rows on them.
func TestCodebookIDsAreUnique(t *testing.T) {
	seen := map[string]string{}
	for _, it := range Current.Codebook() {
		if k, ok := seen[it.ID]; ok {
			t.Errorf("%s is both a %s and a %s", it.ID, k, it.Kind)
		}
		seen[it.ID] = it.Kind
		if want := it.Kind + "." + it.ID; it.CanonicalID() != want {
			t.Errorf("canonical id of %s = %s, want %s", it.ID, it.CanonicalID(), want)
		}
	}
	if len(seen) != len(Current.Codebook()) || len(seen) < Current.TaskCount() {
		t.Errorf("%d ids for %d items", len(seen), len(Current.Codebook()))
	}
}

// A stored definition read back gives the codebook of the instrument
// it was made from. The JSON here is what protojson writes for the
// survey's form reply, cut down, with a field an older version had.
func TestCodebookFromDefinitionReadsWhatWasServed(t *testing.T) {
	def := []byte(`{
	  "formVersion": "v1", "consentVersion": "c1", "contactEmail": "an older field",
	  "consentParagraphs": ["text"],
	  "sections": [{"id": "daily", "title": "Every day", "hoursUnit": "hours per week", "addedTaskSlots": 2,
	    "groups": [{"tasks": [{"id": "D01", "text": "Inbox"}, {"id": "D02", "text": "Calls"}]}]},
	    {"id": "weekly", "title": "Every week", "hoursUnit": "hours per week",
	    "groups": [{"label": "Monday", "tasks": [{"id": "W01", "text": "Plan"}]}]}],
	  "tools": [{"id": "T01", "name": "Email"}, {"id": "T04", "name": "Scheduling", "asksProduct": true}],
	  "timeSplits": [{"id": "S1", "name": "Email"}],
	  "questions": [{"id": "Q1", "text": "Which three?"}],
	  "profileOptions": {"roles": ["PM", "Other"], "firmSizes": ["1-10"]}
	}`)
	got, err := CodebookFromDefinition(def)
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, it := range got {
		ids = append(ids, it.Kind+":"+it.ID)
	}
	want := "task:D01 task:D02 task:W01 tool:T01 tool:T04 time_split:S1 question:Q1 profile:role profile:firm_size " +
		"profile:years_pm profile:job_size profile:active_jobs profile:job_types profile:support profile:time_split_other profile:notes"
	if strings.Join(ids, " ") != want {
		t.Fatalf("codebook = %s\nwant       %s", strings.Join(ids, " "), want)
	}
	w := got[2]
	if w.SectionID != "weekly" || w.SectionTitle != "Every week" || w.Group != "Monday" || w.HoursUnit != "hours per week" || w.Text != "Plan" {
		t.Errorf("W01 = %+v", w)
	}
	if !got[4].AsksProduct || got[3].AsksProduct {
		t.Errorf("asks product: T01 %v, T04 %v", got[3].AsksProduct, got[4].AsksProduct)
	}
	if got[7].Text != "Your role" || !slices.Equal(got[7].Options, []string{"PM", "Other"}) || got[8].Options[0] != "1-10" {
		t.Errorf("role = %+v, firm size = %+v", got[7], got[8])
	}
	if len(got[9].Options) != 0 || len(got[11].Options) != 0 || got[15].Text != "Anything else?" {
		t.Errorf("years_pm = %+v, active_jobs = %+v, notes = %+v", got[9], got[11], got[15])
	}

	// A version that asks for the company has it as the first profile
	// item, under the column that holds what was typed; the version
	// above, which did not ask, has no such item.
	asked, err := CodebookFromDefinition([]byte(`{
	  "sections": [{"id": "daily", "title": "Every day", "groups": [{"tasks": [{"id": "D01", "text": "Inbox"}]}]}],
	  "companyQuestion": {"label": "Company", "help": "By its usual full name.", "minLength": 2, "maxLength": 80}
	}`))
	if err != nil || len(asked) != 11 {
		t.Fatalf("a definition with a company question: %d items, %v", len(asked), err)
	}
	if c := asked[1]; c.CanonicalID() != "profile.company_name" || c.Text != "Company" || asked[2].ID != "role" {
		t.Errorf("the company item = %+v, then %+v", c, asked[2])
	}
	if ch := CompareCodebooks(got, asked); ch.Change["profile.company_name"] != ChangeAdded {
		t.Errorf("the company question against a version without it: %q, want added", ch.Change["profile.company_name"])
	}
	for _, it := range got {
		if it.ID == CompanyItemID {
			t.Errorf("a version that asked for no company has the item %+v", it)
		}
	}

	// A definition with no sections is not a form: an empty codebook.
	if got, err := CodebookFromDefinition([]byte(`{"formVersion": "x", "marker": "y"}`)); err != nil || len(got) != 0 {
		t.Errorf("a bare definition: %v, %v", got, err)
	}
	if _, err := CodebookFromDefinition([]byte(`not json`)); err == nil {
		t.Error("a definition that is not JSON was read")
	}
}

// Current's codebook survives the trip through a definition: what the
// API serves for a stored version is what the form asked.
func TestCurrentCodebookIsWhatTheDefinitionHolds(t *testing.T) {
	def := map[string]any{}
	var sections []any
	for _, s := range Current.Sections {
		var groups []any
		for _, g := range s.Groups {
			var tasks []any
			for _, tk := range g.Tasks {
				tasks = append(tasks, map[string]any{"id": tk.ID, "text": tk.Text})
			}
			groups = append(groups, map[string]any{"label": g.Label, "tasks": tasks})
		}
		sections = append(sections, map[string]any{"id": s.ID, "title": s.Title, "hoursUnit": s.HoursUnit, "groups": groups})
	}
	def["sections"] = sections
	var tools, splits, questions []any
	for _, tl := range Current.Tools {
		tools = append(tools, map[string]any{"id": tl.ID, "name": tl.Name, "asksProduct": tl.AsksProduct})
	}
	for _, r := range Current.TimeSplits {
		splits = append(splits, map[string]any{"id": r.ID, "name": r.Text})
	}
	for _, q := range Current.Questions {
		questions = append(questions, map[string]any{"id": q.ID, "text": q.Text})
	}
	def["tools"], def["timeSplits"], def["questions"] = tools, splits, questions
	def["profileOptions"] = map[string]any{"roles": Current.Roles, "firmSizes": Current.FirmSizes,
		"yearsPm": Current.YearsPM, "jobSizes": Current.JobSizes}
	def["companyQuestion"] = map[string]any{"label": Current.Company.Label, "help": Current.Company.Help,
		"minLength": Current.Company.MinLength, "maxLength": Current.Company.MaxLength}
	b, _ := json.Marshal(def)
	got, err := CodebookFromDefinition(b)
	if err != nil {
		t.Fatal(err)
	}
	want := Current.Codebook()
	if len(got) != len(want) {
		t.Fatalf("%d items read back, %d served", len(got), len(want))
	}
	for i := range want {
		if !got[i].same(want[i]) || got[i].ID != want[i].ID {
			t.Errorf("item %d: read back %+v, served %+v", i, got[i], want[i])
		}
	}
}

func TestCompareCodebooks(t *testing.T) {
	prev := []CodebookItem{
		{ID: "D01", Kind: KindTask, SectionID: "daily", Text: "Inbox", HoursUnit: "hours per week"},
		{ID: "D02", Kind: KindTask, SectionID: "daily", Text: "Calls", HoursUnit: "hours per week"},
		{ID: "D03", Kind: KindTask, SectionID: "daily", Text: "Walk", HoursUnit: "hours per week"},
		{ID: "W01", Kind: KindTask, SectionID: "weekly", Group: "Monday", Text: "Plan", HoursUnit: "hours per week"},
		{ID: "T04", Kind: KindTool, Text: "Scheduling"},
		{ID: "role", Kind: KindProfile, Text: "Your role", Options: []string{"PM", "Other"}},
		{ID: "S1", Kind: KindTimeSplit, Text: "Email"},
	}
	cur := []CodebookItem{
		{ID: "D01", Kind: KindTask, SectionID: "daily", Text: "Inbox", HoursUnit: "hours per week"},
		{ID: "D02", Kind: KindTask, SectionID: "daily", Text: "Phone calls", HoursUnit: "hours per week"},
		{ID: "W01", Kind: KindTask, SectionID: "weekly", Group: "Tuesday", Text: "Plan", HoursUnit: "hours per week"},
		{ID: "T04", Kind: KindTool, Text: "Scheduling", AsksProduct: true},
		{ID: "role", Kind: KindProfile, Text: "Your role", Options: []string{"PM", "Senior PM", "Other"}},
		{ID: "S1", Kind: KindTimeSplit, Text: "Email"},
		{ID: "D04", Kind: KindTask, SectionID: "daily", Text: "Lunch", HoursUnit: "hours per week"},
	}
	c := CompareCodebooks(prev, cur)
	want := map[string]string{
		"task.D01": ChangeSame, "task.D02": ChangeReworded, "task.W01": ChangeMoved, "tool.T04": ChangeReworded,
		"profile.role": ChangeReworded, "time_split.S1": ChangeSame, "task.D04": ChangeAdded,
	}
	for id, w := range want {
		if c.Change[id] != w {
			t.Errorf("%s: %q, want %q", id, c.Change[id], w)
		}
	}
	if len(c.Change) != len(cur) || len(c.Removed) != 1 || c.Removed[0].CanonicalID() != "task.D03" {
		t.Errorf("changes = %+v", c)
	}
	// The hours unit is part of what an hour means: reworded, not moved.
	unit := CompareCodebooks(cur[:1], []CodebookItem{{ID: "D01", Kind: KindTask, SectionID: "daily", Text: "Inbox", HoursUnit: "hours per month"}})
	if unit.Change["task.D01"] != ChangeReworded {
		t.Errorf("a new hours unit: %+v", unit)
	}
	// Reworded and moved at once is reworded: the text matters more.
	both := CompareCodebooks(cur[:1], []CodebookItem{{ID: "D01", Kind: KindTask, SectionID: "weekly", Text: "Email inbox", HoursUnit: "hours per week"}})
	if both.Change["task.D01"] != ChangeReworded {
		t.Errorf("reworded and moved: %+v", both)
	}
	// Ids of different kinds never collide: Q1 the question and a
	// task that happened to be called Q1 are two items.
	kinds := CompareCodebooks([]CodebookItem{{ID: "Q1", Kind: KindQuestion, Text: "a"}}, []CodebookItem{{ID: "Q1", Kind: KindTask, Text: "a"}})
	if kinds.Change["task.Q1"] != ChangeAdded || len(kinds.Removed) != 1 {
		t.Errorf("two kinds, one id: %+v", kinds)
	}
	// The first version: everything is added, nothing removed.
	first := CompareCodebooks(nil, cur)
	for _, it := range cur {
		if first.Change[it.CanonicalID()] != ChangeAdded {
			t.Errorf("first version: %s is %q", it.CanonicalID(), first.Change[it.CanonicalID()])
		}
	}
	if len(first.Removed) != 0 {
		t.Errorf("first version removed %v", first.Removed)
	}
}
