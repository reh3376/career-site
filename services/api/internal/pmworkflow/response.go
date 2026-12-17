package pmworkflow

import (
	"crypto/rand"
	"encoding/base32"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
)

// Response is one submission, checked against the instrument and ready
// to store. Every answer row carries the text it answered, so the
// stored data reads correctly without the instrument beside it.
type Response struct {
	Consent        bool
	FormVersion    string
	ConsentVersion string
	StartedAt      time.Time // zero when the client sent nothing usable
	Synthetic      bool

	Profile        Profile
	Tasks          []TaskAnswer
	Tools          []ToolAnswer
	TimeSplit      []SplitAnswer
	TimeSplitOther string
	Open           []OpenAnswer
	Notes          string

	ContactEmail  string
	WantsFollowup bool
}

// Profile is the "about you" block. Company is required (company.go);
// every other field is optional, and empty means not given.
type Profile struct {
	// Company is the name as given, cleaned. CompanyKey is what it
	// groups under. Check fills both from what was typed; a caller
	// never supplies the key.
	Company, CompanyKey                                            string
	Role, RoleOther, FirmSize, YearsPM, JobSize, JobTypes, Support string
	ActiveJobs                                                     *int
}

// TaskAnswer is the mark-up of one draft or added task.
type TaskAnswer struct {
	TaskID, SectionID, Group, Text, HoursUnit string
	Added                                     bool
	Position                                  int
	KCR, Frequency, Tools, Note               string
	Hours                                     *float64
	Pain                                      *int
}

// ToolAnswer is one tools-table row.
type ToolAnswer struct {
	ToolID, Name                        string
	Added                               bool
	Position                            int
	Uses, Product, UsedFor, Frustration string
	Hours                               *float64
}

// SplitAnswer is one time split row.
type SplitAnswer struct {
	SplitID, Activity string
	Position, Percent int
}

// OpenAnswer is one open question's answer.
type OpenAnswer struct {
	QuestionID, Question, Answer string
	Position                     int
}

// ErrInvalid wraps every validation failure, so the handler can answer
// InvalidArgument with the message and log nothing.
var ErrInvalid = errors.New("invalid response")

func invalid(format string, a ...any) error {
	return fmt.Errorf("%w: %s", ErrInvalid, fmt.Sprintf(format, a...))
}

// Empty reports whether a task answer carries nothing, so untouched
// rows are not stored as if they were answers.
func (t TaskAnswer) Empty() bool {
	return t.KCR == "" && t.Frequency == "" && t.Tools == "" && t.Note == "" && t.Hours == nil && t.Pain == nil
}

// Empty reports whether a tool row carries nothing.
func (t ToolAnswer) Empty() bool {
	return t.Uses == "" && t.Product == "" && t.UsedFor == "" && t.Frustration == "" && t.Hours == nil
}

// Check validates r against the instrument, fills in the snapshot text
// and positions, drops empty rows, and trims every string. The proto's
// buf.validate rules already bound lengths and ranges; what is checked
// here is what only the instrument knows: which ids exist and which
// options are on offer.
func (in *Instrument) Check(r *Response) error {
	if err := checkBounds(r); err != nil {
		return err
	}
	if r.FormVersion != in.FormVersion {
		return invalid("this form was updated; reload the page and your answers will be kept")
	}
	if r.ConsentVersion != in.ConsentVersion {
		return invalid("the consent text was updated; reload the page")
	}

	p := &r.Profile
	// The one required answer. Checked before anything else about the
	// response, so a respondent who left it out is told that and not
	// something about a task further down.
	name, key, problem := CheckCompany(p.Company)
	if problem != CompanyOK {
		return invalid("%s", CompanyMessages[problem])
	}
	p.Company, p.CompanyKey = name, key
	for _, f := range []*string{&p.Role, &p.RoleOther, &p.FirmSize, &p.YearsPM, &p.JobSize, &p.JobTypes, &p.Support} {
		*f = strings.TrimSpace(*f)
	}
	for _, c := range []struct {
		name, val string
		opts      []string
	}{
		{"role", p.Role, in.Roles}, {"firm size", p.FirmSize, in.FirmSizes},
		{"years as a PM", p.YearsPM, in.YearsPM}, {"job size", p.JobSize, in.JobSizes},
	} {
		if c.val != "" && !slices.Contains(c.opts, c.val) {
			return invalid("%s %q is not one of the choices", c.name, c.val)
		}
	}
	if p.Role != "Other" {
		p.RoleOther = ""
	}

	index := in.TaskIndex()
	seen := map[string]bool{}
	var tasks []TaskAnswer
	added := 0
	for _, t := range r.Tasks {
		trimTask(&t)
		if t.Added {
			sec, ok := in.Section(t.SectionID)
			if !ok {
				return invalid("added task names unknown section %q", t.SectionID)
			}
			t.Text = strings.TrimSpace(t.Text)
			if t.Text == "" {
				continue
			}
			added++
			t.TaskID = fmt.Sprintf("X%02d", added)
			t.Group = ""
			t.HoursUnit = sec.HoursUnit
			t.Position = 1000 + added
		} else {
			ref, ok := index[t.TaskID]
			if !ok {
				return invalid("unknown task %q", t.TaskID)
			}
			if seen[t.TaskID] {
				return invalid("task %q answered twice", t.TaskID)
			}
			seen[t.TaskID] = true
			if t.Empty() {
				continue
			}
			t.SectionID, t.Group, t.Text, t.HoursUnit, t.Position = ref.SectionID, ref.Group, ref.Text, ref.HoursUnit, ref.Position
		}
		if t.Pain != nil && *t.Pain == 0 {
			t.Pain = nil
		}
		tasks = append(tasks, t)
	}
	slices.SortStableFunc(tasks, func(a, b TaskAnswer) int { return a.Position - b.Position })
	r.Tasks = tasks

	toolPos := map[string]int{}
	toolName := map[string]string{}
	for i, t := range in.Tools {
		toolPos[t.ID], toolName[t.ID] = i+1, t.Name
	}
	var tools []ToolAnswer
	addedTools := 0
	for _, t := range r.Tools {
		t.Name, t.Product, t.UsedFor, t.Frustration = strings.TrimSpace(t.Name), strings.TrimSpace(t.Product),
			strings.TrimSpace(t.UsedFor), strings.TrimSpace(t.Frustration)
		if t.ToolID == "" {
			if t.Name == "" {
				continue
			}
			addedTools++
			t.ToolID, t.Added, t.Position = fmt.Sprintf("TX%d", addedTools), true, 100+addedTools
		} else {
			pos, ok := toolPos[t.ToolID]
			if !ok {
				return invalid("unknown tool %q", t.ToolID)
			}
			if t.Empty() {
				continue
			}
			t.Name, t.Position = toolName[t.ToolID], pos
		}
		tools = append(tools, t)
	}
	r.Tools = tools

	splitPos := map[string]Row{}
	order := map[string]int{}
	for i, s := range in.TimeSplits {
		splitPos[s.ID], order[s.ID] = s, i+1
	}
	var splits []SplitAnswer
	total := 0
	for _, s := range r.TimeSplit {
		row, ok := splitPos[s.SplitID]
		if !ok {
			return invalid("unknown time split %q", s.SplitID)
		}
		if s.Percent == 0 {
			continue
		}
		total += s.Percent
		s.Activity, s.Position = row.Text, order[s.SplitID]
		splits = append(splits, s)
	}
	// Not forced to 100: a respondent's rough split is still data, and
	// the respondents view carries time_split_total so analysis can
	// decide. Past 100 by a wide margin is a typo worth refusing.
	if total > 150 {
		return invalid("the time split adds up to %d%%; it should be about 100%%", total)
	}
	r.TimeSplit = splits
	r.TimeSplitOther = strings.TrimSpace(r.TimeSplitOther)

	qs := map[string]Row{}
	qorder := map[string]int{}
	for i, q := range in.Questions {
		qs[q.ID], qorder[q.ID] = q, i+1
	}
	var open []OpenAnswer
	for _, a := range r.Open {
		q, ok := qs[a.QuestionID]
		if !ok {
			return invalid("unknown question %q", a.QuestionID)
		}
		a.Answer = strings.TrimSpace(a.Answer)
		if a.Answer == "" {
			continue
		}
		a.Question, a.Position = q.Text, qorder[a.QuestionID]
		open = append(open, a)
	}
	r.Open = open
	r.Notes = strings.TrimSpace(r.Notes)

	r.ContactEmail = strings.TrimSpace(r.ContactEmail)
	if r.ContactEmail != "" && (!strings.Contains(r.ContactEmail, "@") || strings.ContainsAny(r.ContactEmail, " \t\r\n")) {
		return invalid("the follow-up email does not look like an address")
	}
	if r.ContactEmail == "" {
		r.WantsFollowup = false
	}

	if len(r.Tasks) == 0 && len(r.Tools) == 0 && len(r.TimeSplit) == 0 && len(r.Open) == 0 && r.Notes == "" {
		return invalid("the form is empty; mark up at least one task or answer one question")
	}
	return nil
}

// Limits, matching the buf.validate rules on pm_workflow.proto.
const (
	maxShort, maxMedium, maxLong, maxNote, maxAnswer, maxNotes = 120, 300, 1000, 2000, 5000, 10000
	maxTaskAnswers, maxAddedTasks, maxTools, maxRows           = 200, 30, 30, 20
	maxHours                                                   = 200
)

func checkBounds(r *Response) error {
	if !r.Consent {
		return invalid("consent is required")
	}
	added := 0
	for _, t := range r.Tasks {
		if t.Added {
			added++
		}
	}
	switch {
	case len(r.Tasks)-added > maxTaskAnswers, added > maxAddedTasks:
		return invalid("too many task answers")
	case len(r.Tools) > maxTools, len(r.TimeSplit) > maxRows, len(r.Open) > maxRows:
		return invalid("too many rows")
	}
	long := func(name, v string, limit int) error {
		if len([]rune(v)) > limit {
			return invalid("%s is longer than %d characters", name, limit)
		}
		return nil
	}
	hours := func(h *float64) error {
		if h != nil && (*h < 0 || *h > maxHours) {
			return invalid("hours must be between 0 and %d", maxHours)
		}
		return nil
	}
	p := r.Profile
	// Far past any name, before the rule normalises it: the rule's own
	// limit is on the cleaned name and says so in plainer words.
	if len(p.Company) > 400 {
		return invalid("%s", CompanyMessages[CompanyLength])
	}
	if p.ActiveJobs != nil && (*p.ActiveJobs < 0 || *p.ActiveJobs > 100) {
		return invalid("active jobs must be between 0 and 100")
	}
	for _, c := range []struct {
		n, v string
		l    int
	}{
		{"role", p.Role, 80}, {"role", p.RoleOther, 80}, {"firm size", p.FirmSize, 40}, {"years", p.YearsPM, 40},
		{"job size", p.JobSize, 40}, {"job types", p.JobTypes, 200}, {"support", p.Support, 200},
		{"time split label", r.TimeSplitOther, maxShort}, {"notes", r.Notes, maxNotes}, {"email", r.ContactEmail, 200},
	} {
		if err := long(c.n, c.v, c.l); err != nil {
			return err
		}
	}
	for _, t := range r.Tasks {
		if !slices.Contains([]string{"", "keep", "change", "remove"}, t.KCR) {
			return invalid("keep/change/remove has an unknown value")
		}
		if t.Pain != nil && (*t.Pain < 0 || *t.Pain > 5) {
			return invalid("pain must be 1 to 5")
		}
		if err := hours(t.Hours); err != nil {
			return err
		}
		for _, c := range []struct {
			n, v string
			l    int
		}{{"task", t.Text, 500}, {"how often", t.Frequency, maxShort}, {"tools", t.Tools, maxMedium}, {"note", t.Note, maxNote}} {
			if err := long(c.n, c.v, c.l); err != nil {
				return err
			}
		}
	}
	for _, t := range r.Tools {
		if !slices.Contains([]string{"", "yes", "no"}, t.Uses) {
			return invalid("uses must be yes or no")
		}
		if err := hours(t.Hours); err != nil {
			return err
		}
		for _, c := range []struct {
			n, v string
			l    int
		}{{"tool", t.Name, maxShort}, {"product", t.Product, maxShort}, {"used for", t.UsedFor, maxMedium}, {"frustration", t.Frustration, maxLong}} {
			if err := long(c.n, c.v, c.l); err != nil {
				return err
			}
		}
	}
	for _, s := range r.TimeSplit {
		if s.Percent < 0 || s.Percent > 100 {
			return invalid("a time split must be 0 to 100 percent")
		}
	}
	for _, o := range r.Open {
		if err := long("answer", o.Answer, maxAnswer); err != nil {
			return err
		}
	}
	return nil
}

func trimTask(t *TaskAnswer) {
	t.Frequency, t.Tools, t.Note = strings.TrimSpace(t.Frequency), strings.TrimSpace(t.Tools), strings.TrimSpace(t.Note)
}

// NewPublicID returns an anonymous respondent id: "pmw_" and twelve
// lowercase base32 characters, about sixty bits, from crypto/rand.
func NewPublicID() (string, error) {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", fmt.Errorf("pm workflow: public id: %w", err)
	}
	s := strings.ToLower(base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(b[:]))
	return "pmw_" + s[:12], nil
}

// ValidPublicID reports whether s has the shape NewPublicID makes. It
// says nothing about whether a response with that id exists.
func ValidPublicID(s string) bool {
	if len(s) != 16 || !strings.HasPrefix(s, "pmw_") {
		return false
	}
	for _, c := range s[4:] {
		if (c < 'a' || c > 'z') && (c < '2' || c > '7') {
			return false
		}
	}
	return true
}

// Review vocabulary. The empty status means not yet reviewed and is a
// state, not a choice. Exactly one status, excluded, removes a response
// from the usable datasets; accepted is what makes it curated.
var (
	ReviewStatuses = []string{"accepted", "hold", "excluded"}
	ReviewReasons  = []string{"duplicate", "spam", "off_topic", "identifying_content", "other"}
)

// CheckReview validates a judgement. An exclusion needs a reason, and a
// reason belongs only to an exclusion; the table enforces the same.
func CheckReview(status, reason string) error {
	if status != "" && !slices.Contains(ReviewStatuses, status) {
		return invalid("unknown review status %q", status)
	}
	if reason != "" && !slices.Contains(ReviewReasons, reason) {
		return invalid("unknown exclusion reason %q", reason)
	}
	if (status == "excluded") != (reason != "") {
		if status == "excluded" {
			return invalid("say why the response is excluded")
		}
		return invalid("a reason goes with an exclusion only")
	}
	return nil
}

// Datasets are the exportable views, by request name. answers is every
// part of a response in one table, one row per answer.
var Datasets = map[string]string{
	"respondents":  "v_pmw_respondents",
	"tasks":        "v_pmw_tasks",
	"tools":        "v_pmw_tools",
	"time_split":   "v_pmw_time_split",
	"open_answers": "v_pmw_open_answers",
	"answers":      "v_pmw_answers",
}

// ScopeFilter turns an export scope into the view's own column, so the
// definitions of usable and curated stay in SQL. curated, usable and
// everything are real responses only; test is test runs only, and the
// one scope that holds them, so testing never mixes with real data.
func ScopeFilter(scope string) (string, error) {
	switch scope {
	case "", "curated":
		return "curated", nil
	case "usable":
		return "usable", nil
	case "everything":
		return "NOT is_synthetic", nil
	case "test":
		return "is_synthetic", nil
	}
	return "", invalid("unknown scope %q", scope)
}

// The PM data API's scopes (FSD §5.18). A program reads at these, never
// at "everything": an excluded response may hold identifying content,
// and no service token reaches one.
const (
	DataScopeCurated = "curated"
	DataScopeUsable  = "usable"
	DataScopeTest    = "test"
)

// DataScopes is every scope the PM data API reads at.
var DataScopes = []string{DataScopeCurated, DataScopeUsable, DataScopeTest}

// DataScopeFilter is ScopeFilter for the PM data API. It returns the
// scope by its one name with the view filter for it.
//
// curated and usable are ScopeFilter's own, so the admin export and the
// API cannot come to mean different things by them. test differs in
// one way: the admin sees every test run, and the API never sees an
// excluded row at any scope, a test run included. synthetic is test's
// old name, which callers were first told.
func DataScopeFilter(scope string) (name, filter string, err error) {
	switch scope {
	case "", DataScopeCurated:
		name = DataScopeCurated
	case DataScopeUsable:
		name = DataScopeUsable
	case DataScopeTest, "synthetic":
		filter, err = ScopeFilter(DataScopeTest)
		return DataScopeTest, filter + " AND review_status <> 'excluded'", err
	default:
		return "", "", invalid("unknown scope %q", scope)
	}
	filter, err = ScopeFilter(name)
	return name, filter, err
}

// RemovalColumn is the v_pmw_removals column that says an id has left a
// data scope.
func RemovalColumn(scope string) (string, error) {
	name, _, err := DataScopeFilter(scope)
	if err != nil {
		return "", err
	}
	return "left_" + name, nil
}
