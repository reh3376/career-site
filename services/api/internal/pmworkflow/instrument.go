// Package pmworkflow holds the PM workflow review instrument
// (docs/fsd-pm-workflow.md): the draft tasks, tools, time split and open
// questions a respondent marks up, and the consent text they agree to.
//
// The instrument is data in Go rather than copy in the page so the api
// is the one authority on what a valid answer is, and so a stored
// response can name the exact version it answered. The wording follows
// the owner's PM Workflow Review worksheet, with every company and
// person name removed for a public audience.
//
// Changing anything a respondent sees (a task's wording, an option, the
// consent text) means bumping FormVersion or ConsentVersion. A task
// whose meaning changes gets a new id; ids are never reused.
package pmworkflow

import (
	"fmt"
	"strings"
)

// The versions every response is stamped with, and the key of the
// instrument row that records what they served. Any change to Current
// needs a new FormVersion, and a change to the consent text a new
// ConsentVersion too: instrument_version_test.go fails until both are
// right. The .2 revisions dropped the owner's email address from the
// form and the consent text (owner's decision, 2026-12-15). The .3
// revisions are the consent text the owner approved for launch on
// 2026-12-15, which names AI assistants among the tools that may read
// raw responses. The .4 revisions add the required company question
// (owner's decision, 2026-12-16), and with it the consent text stops
// calling the survey anonymous and says what the company name is for.
const (
	FormVersion    = "pmw-2026-12-16.4"
	ConsentVersion = "pmw-consent-2026-12-16.4"
)

// Section is one workflow section.
type Section struct {
	ID        string
	Title     string
	Intro     string
	HoursUnit string
	Groups    []Group
	// AddedSlots is how many "add a task" rows the form offers.
	AddedSlots int
}

// Group is a labelled run of tasks inside a section.
type Group struct {
	Label string
	Tasks []Task
}

// Task is one draft task.
type Task struct {
	ID   string
	Text string
}

// Tool is one row of the tools table.
type Tool struct {
	ID          string
	Name        string
	AsksProduct bool
}

// Row is an id and a label: a time split row or an open question.
type Row struct {
	ID   string
	Text string
}

// Instrument is everything the form renders.
type Instrument struct {
	FormVersion       string
	ConsentVersion    string
	ConsentParagraphs []string
	Sections          []Section
	Tools             []Tool
	TimeSplits        []Row
	Questions         []Row
	Roles             []string
	FirmSizes         []string
	YearsPM           []string
	JobSizes          []string
	// Company is the one question that must be answered (company.go).
	Company CompanyQuestion
}

// TaskRef is a task with where it sits, for validation and storage.
type TaskRef struct {
	Task
	SectionID string
	Group     string
	HoursUnit string
	Position  int
}

func tasks(prefix string, start int, texts ...string) []Task {
	out := make([]Task, len(texts))
	for i, t := range texts {
		out[i] = Task{ID: fmt.Sprintf("%s%02d", prefix, start+i), Text: t}
	}
	return out
}

// Current is the instrument served today.
var Current = Instrument{
	FormVersion:    FormVersion,
	ConsentVersion: ConsentVersion,
	ConsentParagraphs: []string{
		// The survey asked for no company until the .4 revision and called
		// itself anonymous. It now requires one (owner's decision,
		// 2026-12-16), and a company's name beside a role and a firm size
		// can point at a person, so the word is gone and the paragraph says
		// what is asked and why.
		"This survey does not ask for your name, and your IP address is not stored with your answers. It does ask for the name of the company you work for, so that responses can be grouped by company. An email address is optional, only for follow-up, and is kept apart from your answers and out of every dataset.",
		"Your answers are saved under a random id (your user_id) and used, on their own and combined with other responses, to understand how construction project managers spend their time and to guide the design of project management software.",
		// The read-only data API planned next lets an AI assistant in the
		// owner's own project read raw responses, so the consent says so
		// from the first real response (owner's approval, 2026-12-15).
		// "Company names are not published" follows from the owner's
		// decision of 2026-12-15 that no summary may let anyone identify a
		// respondent: at a small firm the company's name does.
		"Summaries and short anonymous quotes may be published. Company names are not published. Raw responses are not sold or shared outside the people analysing them and the software tools they use, including AI assistants.",
		"Apart from the company question, please leave names of people, clients and companies out of your answers. Answers that identify someone may be excluded.",
		// Removal goes through the survey's own contact page (owner's
		// decision, 2026-12-15): no page of the survey shows an email
		// address, and the site's /contact would lead out of the section
		// and attach a signed-in member's account to the request.
		"Taking part is voluntary and you can skip any question. To have your response removed later, use the Contact link at the top of the page and give your user_id, which is shown after you submit.",
	},
	Sections: []Section{
		{
			ID: "daily", Title: "Every day", HoursUnit: "hours per week", AddedSlots: 2,
			Intro: "Things that happen most days, regardless of the day of the week.",
			Groups: []Group{{Tasks: tasks("D", 1,
				"Triage inbox, calendar (meetings) and calls: RFIs, submittal returns, sub questions, owner requests.",
				"Check the team's and managers' daily reports (manpower, weather, work done, delays, safety, photos).",
				"Review open items and focus on what's past due: RFIs, submittals, change pricing, material deliveries.",
				"Approve or route small decisions (field questions, minor purchases) to a manager, teammate, contractor or other.",
			)}},
		},
		{
			ID: "weekly", Title: "Every week", HoursUnit: "hours per week", AddedSlots: 3,
			Intro: "The draft groups weekly work by day. If it happens on a different day for you, say so under how often. Projects A, B and C stand for your active jobs; note what changes when you carry 2 jobs versus 4.",
			Groups: []Group{
				{Label: "Monday: plan the week", Tasks: tasks("W", 1,
					"Review Project A's 3-week look-ahead schedule with the super and update as needed.",
					"Review open RFI, submittal and change order logs; review, modify or add priorities.",
					"Determine upcoming material deliveries, inspections and sub crews for the week.",
					"Internal ops / PM meeting on all jobs: staffing, risks, cash.",
				)},
				{Label: "Tuesday: coordination", Tasks: tasks("W", 5,
					"Subcontractor coordination meeting for Projects A, B and C (scope conflicts, sequencing, site logistics).",
					"Design coordination with in-house engineers and outside consultants: drawing revisions, model issues.",
					"Issue revised drawings and transmittals; log what went to whom.",
				)},
				{Label: "Wednesday: the owner", Tasks: tasks("W", 8,
					"OAC meeting (owner, architect/engineer, contractor), then write and send minutes with action items.",
					"Present pending change orders and get decisions.",
					"Site walk with the super: progress, quality, safety, photos.",
				)},
				{Label: "Thursday: money", Tasks: tasks("W", 11,
					"Review cost to date vs budget by cost code; update cost to complete and forecast.",
					"Price potential change orders, get sub quotes, write change requests.",
					"Review sub and vendor invoices for AP; check against committed costs and lien waivers.",
					"Buyout: issue subcontracts and POs for upcoming scopes.",
				)},
				{Label: "Friday: report and look ahead", Tasks: tasks("W", 15,
					"Weekly owner progress report (percent complete, photos, schedule, open issues, changes).",
					"Update the schedule; flag slips.",
					"Close out the week's open items and set next week's priorities.",
				)},
				{Label: "Through the week: new work and design-build", Tasks: tasks("W", 18,
					"Meet new or prospective customers; follow up on leads and early project conversations.",
					"Put together and review bid packages: scopes, drawings, sub invitations, bid leveling.",
					"Design-build commitments: design review meetings, check design against the owner's scope and budget.",
				)},
			},
		},
		{
			ID: "monthly", Title: "Every month", HoursUnit: "hours per month", AddedSlots: 2,
			Intro: "Monthly billing, cost and reporting cycles.",
			Groups: []Group{{Tasks: tasks("M", 1,
				"Pay application to the owner (schedule of values, percent complete, retention, stored materials).",
				"Collect and review sub pay applications and lien waivers that feed the owner pay app.",
				"Monthly cost and forecast review with leadership; WIP report.",
				"Schedule update submitted to the owner.",
				"Check sub insurance certificates and other compliance documents for expirations.",
			)}},
		},
		{
			ID: "lifecycle", Title: "Over the life of a job", HoursUnit: "hours per job", AddedSlots: 2,
			Intro: "Work tied to where a job is, from pursuit to warranty. Under how often, write per job or how many times a year.",
			Groups: []Group{
				{Label: "Pursuit and bidding", Tasks: tasks("L", 1,
					"Support estimating: review drawings and scope, constructability, sub and vendor pricing.",
					"Go / no-go input, proposal or GMP review, qualifications and exclusions.",
				)},
				{Label: "Job startup", Tasks: tasks("L", 3,
					"Review the contract: scope, schedule, insurance and bonding requirements, retention, notice terms.",
					"Set up the budget by cost code, schedule of values and baseline schedule.",
					"Set up job files, logs and distribution lists; hold the internal turnover and owner kickoff meetings.",
					"Plan the buyout; permits and utility applications; site logistics and safety plan.",
				)},
				{Label: "Milestones during the job", Tasks: tasks("L", 7,
					"Permits and inspections; special inspections and testing.",
					"Punch lists, commissioning and startup of equipment, owner training.",
				)},
				{Label: "Closeout and warranty", Tasks: tasks("L", 9,
					"Closeout documents: O&M manuals, warranties, as-builts, final lien waivers.",
					"Final pay application and release of retention; close subcontracts and POs.",
					"Final cost review and lessons learned with the team.",
					"Warranty period: callbacks, 11-month walk.",
				)},
			},
		},
		{
			ID: "annual", Title: "Once a year or periodically", HoursUnit: "hours each time", AddedSlots: 2,
			Intro: "Company-level and career work that doesn't follow the job calendar.",
			Groups: []Group{{Tasks: tasks("A", 1,
				"Annual budget or forecast input: backlog, revenue and margin for your jobs, staffing needs.",
				"Insurance renewal support: job data, payroll and revenue figures, claims history.",
				"Bonding: job and WIP information for the surety; bond requests for new work.",
				"Safety training and certifications (OSHA 10/30, first aid/CPR, site-specific training).",
				"Licensing and continuing education (contractor license, PE or other credits).",
				"Annual performance reviews: your own, and for supers, project engineers or assistants.",
				"Subcontractor and vendor prequalification and performance reviews.",
				"Year-end close: final WIP, cost cleanup, support for the accountant or audit.",
				"Update company templates, standard forms, checklists and lessons learned.",
			)}},
		},
	},
	Tools: []Tool{
		{ID: "T01", Name: "Email and calendar"},
		{ID: "T02", Name: "Contact management (phone, texts, photos, email, contacts)"},
		{ID: "T03", Name: "Excel or other spreadsheet logs"},
		{ID: "T04", Name: "Scheduling (MS Project, P6, other)", AsksProduct: true},
		{ID: "T05", Name: "Accounting system / ERP", AsksProduct: true},
		{ID: "T06", Name: "File share (OneDrive, other)", AsksProduct: true},
		{ID: "T07", Name: "BIM / model platform", AsksProduct: true},
		{ID: "T08", Name: "Project management platform", AsksProduct: true},
		{ID: "T09", Name: "Estimating software", AsksProduct: true},
		{ID: "T10", Name: "Paper, notebook or whiteboard"},
	},
	TimeSplits: []Row{
		{ID: "S1", Text: "Email, calls and texts"},
		{ID: "S2", Text: "Meetings (internal, sub, owner/OAC)"},
		{ID: "S3", Text: "In the field / site walks"},
		{ID: "S4", Text: "Cost, billing, change orders and buyout"},
		{ID: "S5", Text: "Documents: RFIs, submittals, drawings, logs"},
		{ID: "S6", Text: "Reports and schedule updates"},
		{ID: "S7", Text: "Estimating and new work"},
		{ID: "S8", Text: "Other"},
	},
	Questions: []Row{
		{ID: "Q1", Text: "Which three tasks take the most time for the value they give you?"},
		{ID: "Q2", Text: "If you could hand off any work tomorrow, what would it be, and to whom (super, project engineer, admin, accounting)?"},
		{ID: "Q3", Text: "What tends to slip or get done late when you're busy?"},
		{ID: "Q4", Text: "What information do you re-type or copy from one place to another? Between which tools?"},
		{ID: "Q5", Text: "What do you wish you could see at a glance first thing each morning?"},
		{ID: "Q6", Text: "What does leadership or the owner ask for that takes the longest to pull together?"},
		{ID: "Q7", Text: "Is there anything about how your company runs jobs that this draft misses completely?"},
		{ID: "Q8", Text: "What would help streamline your workflows? Is there software you'd like to have that you don't, software you use that feels unnecessary, or software you'd recommend?"},
	},
	Roles: []string{
		"Project manager", "Senior PM / project executive", "Assistant PM / project engineer",
		"Superintendent", "Owner / principal", "Other",
	},
	FirmSizes: []string{"1-10", "11-50", "51-200", "201-1000", "1000+"},
	YearsPM:   []string{"Under 2", "2-5", "6-10", "11-20", "20+"},
	JobSizes:  []string{"Under $1M", "$1M-$5M", "$5M-$25M", "$25M-$100M", "$100M+"},
	Company: CompanyQuestion{
		Label:     "Company",
		Help:      "The company you work for, by its usual full name. It is used to group responses by company and is not published. If you work for yourself, enter your business name or Self-employed.",
		MinLength: CompanyMinLength,
		MaxLength: CompanyMaxLength,
	},
}

// ConsentText is the consent paragraphs as one stored string.
func (in *Instrument) ConsentText() string { return strings.Join(in.ConsentParagraphs, "\n\n") }

// TaskIndex maps every task id to where it sits, in form order.
func (in *Instrument) TaskIndex() map[string]TaskRef {
	out := map[string]TaskRef{}
	pos := 0
	for _, s := range in.Sections {
		for _, g := range s.Groups {
			for _, t := range g.Tasks {
				pos++
				out[t.ID] = TaskRef{Task: t, SectionID: s.ID, Group: g.Label, HoursUnit: s.HoursUnit, Position: pos}
			}
		}
	}
	return out
}

// Section returns a section by id.
func (in *Instrument) Section(id string) (Section, bool) {
	for _, s := range in.Sections {
		if s.ID == id {
			return s, true
		}
	}
	return Section{}, false
}

// TaskCount is the number of draft tasks.
func (in *Instrument) TaskCount() int { return len(in.TaskIndex()) }
