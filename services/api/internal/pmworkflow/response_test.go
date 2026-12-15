package pmworkflow

import (
	"errors"
	"regexp"
	"strings"
	"testing"
)

func valid() Response {
	in := Current
	pain := 4
	return Response{
		Consent: true, FormVersion: in.FormVersion, ConsentVersion: in.ConsentVersion,
		Profile: Profile{Role: "Project manager", FirmSize: "11-50"},
		Tasks: []TaskAnswer{
			{TaskID: "W03", KCR: "change", Note: "  Thursdays for us  ", Pain: &pain},
			{TaskID: "D01"},
			{Added: true, SectionID: "weekly", Text: "Safety stand-down", KCR: "keep"},
		},
		Tools:     []ToolAnswer{{ToolID: "T04", Uses: "yes", Product: "P6"}, {Name: "Bluebeam", Uses: "yes"}, {ToolID: "T10"}},
		TimeSplit: []SplitAnswer{{SplitID: "S1", Percent: 40}, {SplitID: "S2", Percent: 0}},
		Open:      []OpenAnswer{{QuestionID: "Q1", Answer: "Pay apps"}, {QuestionID: "Q2", Answer: "  "}},
	}
}

func TestCheckSnapshotsTextOrdersAndDropsEmptyRows(t *testing.T) {
	in := Current
	r := valid()
	if err := in.Check(&r); err != nil {
		t.Fatal(err)
	}
	if len(r.Tasks) != 2 {
		t.Fatalf("want the empty D01 dropped, got %d tasks", len(r.Tasks))
	}
	w := r.Tasks[0]
	if w.TaskID != "W03" || w.SectionID != "weekly" || w.Group != "Monday: plan the week" ||
		!strings.HasPrefix(w.Text, "Determine upcoming") || w.Note != "Thursdays for us" || w.HoursUnit != "hours per week" {
		t.Fatalf("draft task not snapshotted: %+v", w)
	}
	if x := r.Tasks[1]; x.TaskID != "X01" || !x.Added || x.SectionID != "weekly" {
		t.Fatalf("added task: %+v", x)
	}
	if len(r.Tools) != 2 || r.Tools[1].ToolID != "TX1" || r.Tools[0].Name != "Scheduling (MS Project, P6, other)" {
		t.Fatalf("tools: %+v", r.Tools)
	}
	if len(r.TimeSplit) != 1 || len(r.Open) != 1 || r.Open[0].Question == "" {
		t.Fatalf("split %+v open %+v", r.TimeSplit, r.Open)
	}
}

func TestCheckRefuses(t *testing.T) {
	in := Current
	for name, mutate := range map[string]func(*Response){
		"old form":        func(r *Response) { r.FormVersion = "pmw-1999" },
		"unknown task":    func(r *Response) { r.Tasks[0].TaskID = "W99" },
		"task twice":      func(r *Response) { r.Tasks[1].TaskID = "W03"; r.Tasks[1].KCR = "keep" },
		"unknown section": func(r *Response) { r.Tasks[2].SectionID = "hourly" },
		"unknown tool":    func(r *Response) { r.Tools[0].ToolID = "T99" },
		"bad role":        func(r *Response) { r.Profile.Role = "Wizard" },
		"split over": func(r *Response) {
			r.TimeSplit = []SplitAnswer{{SplitID: "S1", Percent: 100}, {SplitID: "S2", Percent: 90}}
		},
		"bad email": func(r *Response) { r.ContactEmail = "not an address" },
		"empty": func(r *Response) {
			*r = Response{Consent: true, FormVersion: r.FormVersion, ConsentVersion: r.ConsentVersion}
		},
		"no consent": func(r *Response) { r.Consent = false },
		"bad kcr":    func(r *Response) { r.Tasks[0].KCR = "maybe" },
		"pain 9":     func(r *Response) { p := 9; r.Tasks[0].Pain = &p },
		"hours 500":  func(r *Response) { h := 500.0; r.Tools[0].Hours = &h },
		"long note":  func(r *Response) { r.Tasks[0].Note = strings.Repeat("x", 2001) },
	} {
		r := valid()
		mutate(&r)
		if err := in.Check(&r); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: want ErrInvalid, got %v", name, err)
		}
	}
}

func TestTaskIDsAreUniqueAndStable(t *testing.T) {
	in := Current
	if n := in.TaskCount(); n != 50 {
		t.Fatalf("the worksheet has 50 draft tasks; the instrument has %d (bump FormVersion if this is deliberate)", n)
	}
	seen := map[string]bool{}
	for _, s := range in.Sections {
		for _, g := range s.Groups {
			for _, tk := range g.Tasks {
				if seen[tk.ID] {
					t.Fatalf("duplicate task id %s", tk.ID)
				}
				seen[tk.ID] = true
			}
		}
	}
}

// The survey goes to the public. No company or person names, ever. The
// one exception is the owner's contact address in the consent text,
// which is how a respondent asks for removal.
func TestInstrumentNamesNoCompany(t *testing.T) {
	in := Current
	var all []string
	all = append(all, in.ConsentParagraphs...)
	for _, s := range in.Sections {
		all = append(all, s.Title, s.Intro)
		for _, g := range s.Groups {
			all = append(all, g.Label)
			for _, tk := range g.Tasks {
				all = append(all, tk.Text)
			}
		}
	}
	for _, q := range in.Questions {
		all = append(all, q.Text)
	}
	banned := regexp.MustCompile(`(?i)henley|this company`)
	for _, s := range all {
		if banned.MatchString(s) {
			t.Errorf("instrument text names a company or person: %q", s)
		}
		if strings.Contains(s, "\u2014") {
			t.Errorf("em dash in user-visible copy: %q", s)
		}
	}
}

// The consent text is the respondent's standing record of how to leave,
// so it must say how: their user_id, through the survey's own Contact
// page. It must not do so by showing an address. The owner decided on
// 2026-12-15 that no page of the survey shows one, and an address in
// the instrument is exactly how one would come back.
func TestConsentSaysHowToBeRemoved(t *testing.T) {
	text := Current.ConsentText()
	if !strings.Contains(text, "user_id") || !strings.Contains(text, "Contact link") {
		t.Fatalf("consent must tell a respondent to send their user_id through the Contact link; got %q", text)
	}
	addr := regexp.MustCompile(`[A-Za-z0-9._%+-]+@[A-Za-z0-9.-]+\.[A-Za-z]{2,}`)
	for _, p := range Current.ConsentParagraphs {
		if a := addr.FindString(p); a != "" {
			t.Errorf("consent shows an email address (%s): %q", a, p)
		}
	}
}

func TestPublicIDShape(t *testing.T) {
	re := regexp.MustCompile(`^pmw_[a-z2-7]{12}$`)
	for range 50 {
		id, err := NewPublicID()
		if err != nil || !re.MatchString(id) || !ValidPublicID(id) {
			t.Fatalf("id %q err %v", id, err)
		}
	}
	for _, bad := range []string{"", "pmw_", "pmw_abcdefghijk", "pmw_abcdefghijklm", "PMW_abcdefghijkl",
		"pmw_ABCDEFGHIJKL", "pmw_abcdefghijk1", "pmw_abcdefghijk8", "xmw_abcdefghijkl", " pmw_abcdefghijk"} {
		if ValidPublicID(bad) {
			t.Errorf("ValidPublicID(%q) = true", bad)
		}
	}
}

func TestCheckReview(t *testing.T) {
	for _, c := range []struct {
		status, reason string
		ok             bool
	}{
		{"accepted", "", true}, {"", "", true}, {"hold", "", true}, {"excluded", "spam", true},
		{"excluded", "", false}, {"accepted", "spam", false}, {"great", "", false},
	} {
		if err := CheckReview(c.status, c.reason); (err == nil) != c.ok {
			t.Errorf("%q/%q: err %v", c.status, c.reason, err)
		}
	}
}
