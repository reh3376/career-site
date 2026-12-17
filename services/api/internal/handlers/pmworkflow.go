package handlers

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/types/known/timestamppb"

	v1 "github.com/reh3376/career-site/services/api/gen/career/v1"
	"github.com/reh3376/career-site/services/api/gen/career/v1/careerv1connect"
	"github.com/reh3376/career-site/services/api/internal/events"
	"github.com/reh3376/career-site/services/api/internal/pmworkflow"
	"github.com/reh3376/career-site/services/api/internal/ratelimit"
	"github.com/reh3376/career-site/services/api/internal/turnstile"
	"github.com/reh3376/career-site/services/api/internal/users"
)

// PmWorkflow serves the PM workflow review (docs/fsd-pm-workflow.md):
// a public survey at /pm_workflow and its admin curation and export.
//
// The rules that shape it:
//
//   - Anonymous by default. A respondent is a random user_id; the only
//     personal data is an optional follow-up email, kept in its own
//     table and read only by GetPmWorkflowResponse.
//   - The api owns the instrument, so it can refuse an answer to a task
//     that does not exist and stamp every response with the version and
//     consent text it answered.
//   - Curation is append-only history plus a current verdict; datasets
//     are the v_pmw_* views, filtered by curation scope, keyed on user_id.
type PmWorkflow struct {
	careerv1connect.UnimplementedPmWorkflowServiceHandler

	log        *slog.Logger
	users      *users.Repo
	turnstile  turnstile.Verifier
	events     *events.Writer
	instrument *pmworkflow.Instrument
	// collectContact turns the optional follow-up email box on
	// (production default since the owner's decision of 2026-12-15).
	collectContact bool
	// synthetic caps unchallenged test runs per address; see
	// SubmitPmWorkflow.
	synthetic *ratelimit.Limiter
}

// NewPmWorkflow wires the handler with the current instrument.
func NewPmWorkflow(log *slog.Logger, repo *users.Repo) *PmWorkflow {
	in := pmworkflow.Current
	return &PmWorkflow{log: log, users: repo, turnstile: turnstile.Noop{}, instrument: &in,
		synthetic: ratelimit.New(pmwSyntheticPerHour, pmwSyntheticPerHour/3600.0)}
}

// SetTurnstile replaces the bot-challenge verifier.
func (h *PmWorkflow) SetTurnstile(v turnstile.Verifier) {
	if v != nil {
		h.turnstile = v
	}
}

// SetEvents wires the product event stream. Optional.
func (h *PmWorkflow) SetEvents(w *events.Writer) { h.events = w }

// SetCollectContact turns the follow-up email box on or off
// (config PMW_COLLECT_CONTACT).
func (h *PmWorkflow) SetCollectContact(v bool) { h.collectContact = v }

// minSeconds is the fastest a person can plausibly finish. The form is
// long; a submission faster than this is a script.
const pmwMinSeconds = 30

// pmwSyntheticPerHour is how many synthetic runs one address may store
// in an hour, as a burst that refills at the same rate. An agent's test
// pass stores a handful.
const pmwSyntheticPerHour = 20

// GetPmWorkflowForm serves the instrument.
func (h *PmWorkflow) GetPmWorkflowForm(
	_ context.Context, _ *connect.Request[v1.GetPmWorkflowFormRequest],
) (*connect.Response[v1.GetPmWorkflowFormResponse], error) {
	return connect.NewResponse(h.formProto()), nil
}

func (h *PmWorkflow) formProto() *v1.GetPmWorkflowFormResponse {
	in := h.instrument
	out := &v1.GetPmWorkflowFormResponse{
		FormVersion:       in.FormVersion,
		ConsentVersion:    in.ConsentVersion,
		ConsentParagraphs: in.ConsentParagraphs,
		CollectContact:    h.collectContact,
		ProfileOptions: &v1.PmwProfileOptions{
			Roles: in.Roles, FirmSizes: in.FirmSizes, YearsPm: in.YearsPM, JobSizes: in.JobSizes,
		},
		CompanyQuestion: &v1.PmwCompanyQuestion{
			Label: in.Company.Label, Help: in.Company.Help,
			MinLength: int32(in.Company.MinLength), MaxLength: int32(in.Company.MaxLength),
		},
	}
	for _, s := range in.Sections {
		ps := &v1.PmwSection{Id: s.ID, Title: s.Title, Intro: s.Intro, HoursUnit: s.HoursUnit,
			AddedTaskSlots: int32(s.AddedSlots)}
		for _, g := range s.Groups {
			pg := &v1.PmwTaskGroup{Label: g.Label}
			for _, t := range g.Tasks {
				pg.Tasks = append(pg.Tasks, &v1.PmwTask{Id: t.ID, Text: t.Text})
			}
			ps.Groups = append(ps.Groups, pg)
		}
		out.Sections = append(out.Sections, ps)
	}
	for _, t := range in.Tools {
		out.Tools = append(out.Tools, &v1.PmwTool{Id: t.ID, Name: t.Name, AsksProduct: t.AsksProduct})
	}
	for _, s := range in.TimeSplits {
		out.TimeSplits = append(out.TimeSplits, &v1.PmwTimeSplitRow{Id: s.ID, Name: s.Text})
	}
	for _, q := range in.Questions {
		out.Questions = append(out.Questions, &v1.PmwQuestion{Id: q.ID, Text: q.Text})
	}
	return out
}

// SubmitPmWorkflow stores one response.
func (h *PmWorkflow) SubmitPmWorkflow(
	ctx context.Context, req *connect.Request[v1.SubmitPmWorkflowRequest],
) (*connect.Response[v1.SubmitPmWorkflowResponse], error) {
	m := req.Msg

	// The survey's test link shows no bot check and sends no token
	// (FR-PMW-14, owner's decision of 2026-12-15: a test run goes end to
	// end for a person or an agent, which cannot pass the check). So a
	// test run without a token is not challenged, and without this cap
	// nothing would stop a script from storing test rows as fast as it
	// can post. One that does carry a token is verified like any
	// response: the flag never excuses a failed check. Test rows never
	// reach a real dataset, but they fill the database and every backup.
	// Real respondents are challenged instead and never counted here, so
	// an office answering from one shared address is never refused. The
	// address is a key in this process's memory only; it is stored with
	// nothing.
	if m.GetSynthetic() && m.GetTurnstileToken() == "" {
		if ok, retry := h.synthetic.Allow("pmw-synthetic:" + ClientIP(req)); !ok {
			return nil, connect.NewError(connect.CodeResourceExhausted,
				fmt.Errorf("too many test runs from this address; try again in %s", retry.Round(time.Second)))
		}
	} else {
		if verdict, err := (turnstile.FailOpen{Inner: h.turnstile}).
			Verify(ctx, m.GetTurnstileToken(), ClientIP(req)); err != nil {
			h.log.Error("turnstile unreachable; admitting pm workflow response unverified",
				slog.String("error", err.Error()))
		} else if !verdict.OK {
			return nil, connect.NewError(connect.CodeFailedPrecondition,
				errors.New("bot check failed; reload the page and try again (your answers are kept)"))
		}
	}
	if h.users == nil {
		return nil, connect.NewError(connect.CodeUnavailable, errors.New("the survey is not configured"))
	}

	resp := responseFromProto(m)
	if !h.collectContact {
		resp.ContactEmail, resp.WantsFollowup = "", false
	}

	// A bot that fills the honeypot or posts instantly is told it
	// succeeded and stored nothing, so it learns nothing to adapt to.
	if !m.GetSynthetic() && (m.GetWebsite() != "" ||
		(!resp.StartedAt.IsZero() && time.Since(resp.StartedAt) < pmwMinSeconds*time.Second)) {
		h.log.Info("pm workflow: automated submission dropped")
		id, _ := pmworkflow.NewPublicID()
		return connect.NewResponse(&v1.SubmitPmWorkflowResponse{RespondentId: id}), nil
	}

	if err := h.instrument.Check(&resp); err != nil {
		if errors.Is(err, pmworkflow.ErrInvalid) {
			return nil, connect.NewError(connect.CodeInvalidArgument, err)
		}
		return nil, connect.NewError(connect.CodeInternal, errors.New("could not check the response"))
	}

	definition, err := protojson.Marshal(h.formProto())
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, errors.New("could not record the instrument"))
	}
	id, err := h.users.PMWInsert(ctx, h.instrument, definition, &resp)
	if err != nil {
		h.log.Error("pm workflow: insert", slog.String("error", err.Error()))
		return nil, connect.NewError(connect.CodeInternal, errors.New("could not save your response; please try again"))
	}

	h.log.Info("pm workflow response stored", slog.String("user_id", id), slog.Bool("synthetic", resp.Synthetic))
	// Built by hand rather than with requestEvent, which would attach the
	// visitor's first-party id and a hash of their address. The survey
	// asks for no name and promises the address is not stored with the
	// answers, and an event carrying either, at the moment a response is
	// stored, would join that response to the visitor's other events and,
	// for a member, to their account. A count needs neither; the device
	// class says nothing about who answered. The company is an answer
	// and stays in pmw_respondents: it is in no event.
	h.events.Emit(ctx, events.Event{Name: "pmw.submitted", Device: events.DeviceClass(req.Header().Get("User-Agent")), Props: map[string]any{
		"form_version":  resp.FormVersion,
		"tasks":         len(resp.Tasks),
		"open_answers":  len(resp.Open),
		"gave_contact":  resp.ContactEmail != "",
		"synthetic":     resp.Synthetic,
		"profile_given": resp.Profile.Role != "" || resp.Profile.FirmSize != "",
	}})
	return connect.NewResponse(&v1.SubmitPmWorkflowResponse{RespondentId: id}), nil
}

func responseFromProto(m *v1.SubmitPmWorkflowRequest) pmworkflow.Response {
	r := pmworkflow.Response{
		Consent:        m.GetConsent(),
		FormVersion:    m.GetFormVersion(),
		ConsentVersion: m.GetConsentVersion(),
		Synthetic:      m.GetSynthetic(),
		TimeSplitOther: m.GetTimeSplitOther(),
		Notes:          m.GetNotes(),
		ContactEmail:   m.GetContactEmail(),
		WantsFollowup:  m.GetWantsFollowup(),
	}
	if ms := m.GetStartedAtMs(); ms > 0 {
		r.StartedAt = time.UnixMilli(ms)
	}
	if p := m.GetProfile(); p != nil {
		r.Profile = pmworkflow.Profile{Role: p.GetRole(), RoleOther: p.GetRoleOther(), FirmSize: p.GetFirmSize(),
			YearsPM: p.GetYearsPm(), JobSize: p.GetJobSize(), JobTypes: p.GetJobTypes(), Support: p.GetSupport(),
			Company: p.GetCompany()}
		if p.ActiveJobs != nil {
			n := int(p.GetActiveJobs())
			r.Profile.ActiveJobs = &n
		}
	}
	for _, a := range m.GetTaskAnswers() {
		r.Tasks = append(r.Tasks, taskFromProto(a))
	}
	for _, a := range m.GetAddedTasks() {
		t := taskFromProto(a.GetAnswer())
		t.TaskID, t.Added, t.SectionID, t.Text = "", true, a.GetSectionId(), a.GetText()
		r.Tasks = append(r.Tasks, t)
	}
	for _, a := range m.GetToolAnswers() {
		t := pmworkflow.ToolAnswer{ToolID: a.GetToolId(), Name: a.GetName(), Uses: a.GetUses(),
			Product: a.GetProduct(), UsedFor: a.GetUsedFor(), Frustration: a.GetFrustration()}
		if a.Hours != nil {
			v := a.GetHours()
			t.Hours = &v
		}
		r.Tools = append(r.Tools, t)
	}
	for _, s := range m.GetTimeSplits() {
		r.TimeSplit = append(r.TimeSplit, pmworkflow.SplitAnswer{SplitID: s.GetSplitId(), Percent: int(s.GetPercent())})
	}
	for _, o := range m.GetOpenAnswers() {
		r.Open = append(r.Open, pmworkflow.OpenAnswer{QuestionID: o.GetQuestionId(), Answer: o.GetText()})
	}
	return r
}

func taskFromProto(a *v1.PmwTaskAnswer) pmworkflow.TaskAnswer {
	if a == nil {
		return pmworkflow.TaskAnswer{}
	}
	t := pmworkflow.TaskAnswer{TaskID: a.GetTaskId(), KCR: a.GetKcr(), Frequency: a.GetFrequency(),
		Tools: a.GetTools(), Note: a.GetNote()}
	if a.Hours != nil {
		v := a.GetHours()
		t.Hours = &v
	}
	if p := int(a.GetPain()); p > 0 {
		t.Pain = &p
	}
	return t
}

func taskToProto(t pmworkflow.TaskAnswer) *v1.PmwTaskAnswer {
	out := &v1.PmwTaskAnswer{TaskId: t.TaskID, Kcr: t.KCR, Frequency: t.Frequency, Hours: t.Hours,
		Tools: t.Tools, Note: t.Note}
	if t.Pain != nil {
		out.Pain = int32(*t.Pain)
	}
	return out
}

func pmwSummaryProto(s users.PMWSummary) *v1.PmwResponseSummary {
	return &v1.PmwResponseSummary{
		RespondentId: s.PublicID, SubmittedAt: timestamppb.New(s.SubmittedAt), FormVersion: s.FormVersion,
		Role: s.Role, FirmSize: s.FirmSize, ReviewStatus: s.ReviewStatus, ReviewReason: s.ReviewReason,
		AnsweredTasks: int32(s.AnsweredTasks), SecondsToComplete: int32(s.SecondsToComplete),
		HasContact: s.HasContact, Synthetic: s.Synthetic,
		Company: s.Company, CompanyKey: s.CompanyKey,
	}
}

// ListPmWorkflowResponses backs /admin/pm-workflow.
func (h *PmWorkflow) ListPmWorkflowResponses(
	ctx context.Context, req *connect.Request[v1.ListPmWorkflowResponsesRequest],
) (*connect.Response[v1.ListPmWorkflowResponsesResponse], error) {
	companyKey := strings.TrimSpace(req.Msg.GetCompanyKey())
	if companyKey != "" && !pmworkflow.IsCompanyKey(companyKey) {
		return nil, connect.NewError(connect.CodeInvalidArgument,
			errors.New("company_key is lower-case words joined by hyphens, as the list's companies give it"))
	}
	list, counts, err := h.users.PMWList(ctx, req.Msg.GetReviewStatus(), req.Msg.GetIncludeSynthetic(),
		req.Msg.GetTestRuns(), companyKey)
	if err != nil {
		h.log.Error("pm workflow: list", slog.String("error", err.Error()))
		return nil, connect.NewError(connect.CodeInternal, errors.New("lookup failed"))
	}
	companies, err := h.users.PMWCompanies(ctx, req.Msg.GetTestRuns())
	if err != nil {
		h.log.Error("pm workflow: companies", slog.String("error", err.Error()))
		return nil, connect.NewError(connect.CodeInternal, errors.New("lookup failed"))
	}
	out := &v1.ListPmWorkflowResponsesResponse{
		Statuses: pmworkflow.ReviewStatuses, Reasons: pmworkflow.ReviewReasons,
	}
	for _, s := range list {
		out.Responses = append(out.Responses, pmwSummaryProto(s))
	}
	for _, st := range append([]string{""}, pmworkflow.ReviewStatuses...) {
		out.Counts = append(out.Counts, &v1.PmwStatusCount{Status: st, Count: int32(counts[st])})
	}
	for _, c := range companies {
		out.Companies = append(out.Companies, &v1.PmwCompanyCount{CompanyKey: c.Key, Company: c.Name, Count: int32(c.Count)})
	}
	return connect.NewResponse(out), nil
}

// GetPmWorkflowResponse backs /admin/pm-workflow/<user_id>.
func (h *PmWorkflow) GetPmWorkflowResponse(
	ctx context.Context, req *connect.Request[v1.GetPmWorkflowResponseRequest],
) (*connect.Response[v1.GetPmWorkflowResponseResponse], error) {
	d, err := h.users.PMWGet(ctx, strings.TrimSpace(req.Msg.GetRespondentId()))
	if errors.Is(err, users.ErrNotFound) {
		return nil, connect.NewError(connect.CodeNotFound, errors.New("no such response"))
	}
	if err != nil {
		h.log.Error("pm workflow: get", slog.String("error", err.Error()))
		return nil, connect.NewError(connect.CodeInternal, errors.New("lookup failed"))
	}
	r := d.Response
	p := r.Profile
	out := &v1.GetPmWorkflowResponseResponse{
		Summary: pmwSummaryProto(d.Summary),
		Profile: &v1.PmwProfile{Role: p.Role, RoleOther: p.RoleOther, FirmSize: p.FirmSize, YearsPm: p.YearsPM,
			JobSize: p.JobSize, JobTypes: p.JobTypes, Support: p.Support, Company: p.Company},
		TimeSplitOther: r.TimeSplitOther, Notes: r.Notes, ReviewNote: d.ReviewNote,
		ContactEmail: r.ContactEmail, WantsFollowup: r.WantsFollowup, ConsentVersion: d.ConsentVersion,
	}
	if p.ActiveJobs != nil {
		n := int32(*p.ActiveJobs)
		out.Profile.ActiveJobs = &n
	}
	for _, t := range r.Tasks {
		out.Tasks = append(out.Tasks, &v1.PmwStoredTaskAnswer{TaskId: t.TaskID, SectionId: t.SectionID,
			TaskText: t.Text, Added: t.Added, Answer: taskToProto(t)})
	}
	for _, t := range r.Tools {
		out.Tools = append(out.Tools, &v1.PmwToolAnswer{ToolId: t.ToolID, Name: t.Name, Uses: t.Uses,
			Product: t.Product, UsedFor: t.UsedFor, Hours: t.Hours, Frustration: t.Frustration})
	}
	for _, s := range r.TimeSplit {
		out.TimeSplits = append(out.TimeSplits, &v1.PmwTimeSplitAnswer{SplitId: s.SplitID, Percent: int32(s.Percent)})
	}
	for _, o := range r.Open {
		out.OpenAnswers = append(out.OpenAnswers, &v1.PmwOpenAnswer{QuestionId: o.QuestionID, Text: o.Answer})
	}
	for _, e := range d.History {
		out.History = append(out.History, &v1.PmwReviewEvent{Kind: e.Kind, Status: e.Status, Reason: e.Reason,
			Note: e.Note, CreatedAt: timestamppb.New(e.CreatedAt), ReviewerEmail: e.ReviewerEmail})
	}
	return connect.NewResponse(out), nil
}

// SetPmWorkflowReview records the owner's judgement.
func (h *PmWorkflow) SetPmWorkflowReview(
	ctx context.Context, req *connect.Request[v1.SetPmWorkflowReviewRequest],
) (*connect.Response[v1.SetPmWorkflowReviewResponse], error) {
	admin, err := RequireCaller(ctx)
	if err != nil {
		return nil, err
	}
	id := strings.TrimSpace(req.Msg.GetRespondentId())
	err = h.users.PMWSetReview(ctx, id, req.Msg.GetStatus(), req.Msg.GetReason(), req.Msg.GetNote(), admin.ID)
	switch {
	case errors.Is(err, users.ErrNotFound):
		return nil, connect.NewError(connect.CodeNotFound, errors.New("no such response"))
	case errors.Is(err, pmworkflow.ErrInvalid):
		return nil, connect.NewError(connect.CodeInvalidArgument, err)
	case err != nil:
		h.log.Error("pm workflow: review", slog.String("error", err.Error()))
		return nil, connect.NewError(connect.CodeInternal, errors.New("could not save the judgement"))
	}
	s, err := h.users.PMWSummaryByID(ctx, id)
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, errors.New("lookup failed"))
	}
	return connect.NewResponse(&v1.SetPmWorkflowReviewResponse{Summary: pmwSummaryProto(s)}), nil
}

// ExportPmWorkflowDataset renders a dataset for download.
func (h *PmWorkflow) ExportPmWorkflowDataset(
	ctx context.Context, req *connect.Request[v1.ExportPmWorkflowDatasetRequest],
) (*connect.Response[v1.ExportPmWorkflowDatasetResponse], error) {
	var ids []string
	for _, id := range req.Msg.GetRespondentIds() {
		if id = strings.TrimSpace(id); id != "" {
			ids = append(ids, id)
		}
	}
	d, err := h.users.PMWExport(ctx, req.Msg.GetDataset(), req.Msg.GetScope(), ids)
	if errors.Is(err, pmworkflow.ErrInvalid) {
		return nil, connect.NewError(connect.CodeInvalidArgument, err)
	}
	if err != nil {
		h.log.Error("pm workflow: export", slog.String("error", err.Error()))
		return nil, connect.NewError(connect.CodeInternal, fmt.Errorf("export failed"))
	}
	return connect.NewResponse(&v1.ExportPmWorkflowDatasetResponse{
		Filename: d.Filename, ContentType: d.ContentType, Content: d.Content,
		Rows: int32(d.Rows), Respondents: int32(d.Respondents),
	}), nil
}

// GetPmWorkflowDataset returns one dataset as rows of cells, for the
// admin export builder, which lets the owner pick the rows and columns
// a file carries. Same views, scopes and cell format as the export, so
// what the builder writes is a projection of what the export would.
func (h *PmWorkflow) GetPmWorkflowDataset(
	ctx context.Context, req *connect.Request[v1.GetPmWorkflowDatasetRequest],
) (*connect.Response[v1.GetPmWorkflowDatasetResponse], error) {
	var ids []string
	for _, id := range req.Msg.GetRespondentIds() {
		if id = strings.TrimSpace(id); id != "" {
			ids = append(ids, id)
		}
	}
	t, err := h.users.PMWTable(ctx, req.Msg.GetDataset(), req.Msg.GetScope(), ids)
	if errors.Is(err, pmworkflow.ErrInvalid) {
		return nil, connect.NewError(connect.CodeInvalidArgument, err)
	}
	if err != nil {
		h.log.Error("pm workflow: dataset", slog.String("error", err.Error()))
		return nil, connect.NewError(connect.CodeInternal, fmt.Errorf("reading the dataset failed"))
	}
	out := &v1.GetPmWorkflowDatasetResponse{Columns: t.Columns, Respondents: int32(t.Respondents)}
	out.Rows = make([]*v1.PmwDatasetRow, 0, len(t.Rows))
	for _, row := range t.Rows {
		out.Rows = append(out.Rows, &v1.PmwDatasetRow{Cells: row})
	}
	return connect.NewResponse(out), nil
}

// WithdrawPmWorkflowResponse deletes a response on its respondent's request.
func (h *PmWorkflow) WithdrawPmWorkflowResponse(
	ctx context.Context, req *connect.Request[v1.WithdrawPmWorkflowResponseRequest],
) (*connect.Response[v1.WithdrawPmWorkflowResponseResponse], error) {
	admin, err := RequireCaller(ctx)
	if err != nil {
		return nil, err
	}
	ok, err := h.users.PMWWithdraw(ctx, strings.TrimSpace(req.Msg.GetRespondentId()), req.Msg.GetNote(), admin.ID)
	if err != nil {
		h.log.Error("pm workflow: withdraw", slog.String("error", err.Error()))
		return nil, connect.NewError(connect.CodeInternal, errors.New("could not withdraw the response"))
	}
	return connect.NewResponse(&v1.WithdrawPmWorkflowResponseResponse{Deleted: ok}), nil
}

// SetPmWorkflowTest marks a response as a test run or back as a real
// response (FR-PMW-14): for a run someone submitted without the test
// link, or a real respondent who was given it.
func (h *PmWorkflow) SetPmWorkflowTest(
	ctx context.Context, req *connect.Request[v1.SetPmWorkflowTestRequest],
) (*connect.Response[v1.SetPmWorkflowTestResponse], error) {
	admin, err := RequireCaller(ctx)
	if err != nil {
		return nil, err
	}
	if len(req.Msg.GetNote()) > 2000 {
		return nil, connect.NewError(connect.CodeInvalidArgument, errors.New("the note is longer than 2000 characters"))
	}
	id := strings.TrimSpace(req.Msg.GetRespondentId())
	err = h.users.PMWSetTest(ctx, id, req.Msg.GetTest(), req.Msg.GetNote(), admin.ID)
	switch {
	case errors.Is(err, users.ErrNotFound):
		return nil, connect.NewError(connect.CodeNotFound, errors.New("no such response"))
	case err != nil:
		h.log.Error("pm workflow: mark test", slog.String("error", err.Error()))
		return nil, connect.NewError(connect.CodeInternal, errors.New("could not mark the response"))
	}
	s, err := h.users.PMWSummaryByID(ctx, id)
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, errors.New("lookup failed"))
	}
	return connect.NewResponse(&v1.SetPmWorkflowTestResponse{Summary: pmwSummaryProto(s)}), nil
}

// SetPmWorkflowCompany corrects the company of one response (FR-PMW-20):
// to join two spellings the grouping rule keeps apart, or to fix a typo.
// The name is held to the rule the survey's own field is, so the console
// cannot store what a respondent could not have, and the key is worked
// out here, never taken from the request.
func (h *PmWorkflow) SetPmWorkflowCompany(
	ctx context.Context, req *connect.Request[v1.SetPmWorkflowCompanyRequest],
) (*connect.Response[v1.SetPmWorkflowCompanyResponse], error) {
	admin, err := RequireCaller(ctx)
	if err != nil {
		return nil, err
	}
	if len(req.Msg.GetNote()) > 2000 {
		return nil, connect.NewError(connect.CodeInvalidArgument, errors.New("the note is longer than 2000 characters"))
	}
	if len(req.Msg.GetCompany()) > 400 {
		return nil, connect.NewError(connect.CodeInvalidArgument,
			errors.New(pmworkflow.CompanyMessages[pmworkflow.CompanyLength]))
	}
	name, key, problem := pmworkflow.CheckCompany(req.Msg.GetCompany())
	if problem != pmworkflow.CompanyOK {
		return nil, connect.NewError(connect.CodeInvalidArgument, errors.New(pmworkflow.CompanyMessages[problem]))
	}
	id := strings.TrimSpace(req.Msg.GetRespondentId())
	err = h.users.PMWSetCompany(ctx, id, name, key, req.Msg.GetNote(), admin.ID)
	switch {
	case errors.Is(err, users.ErrNotFound):
		return nil, connect.NewError(connect.CodeNotFound, errors.New("no such response"))
	case errors.Is(err, users.ErrNoChange):
		return nil, connect.NewError(connect.CodeFailedPrecondition, errors.New("that is already this response's company"))
	case err != nil:
		h.log.Error("pm workflow: set company", slog.String("error", err.Error()))
		return nil, connect.NewError(connect.CodeInternal, errors.New("could not change the company"))
	}
	s, err := h.users.PMWSummaryByID(ctx, id)
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, errors.New("lookup failed"))
	}
	return connect.NewResponse(&v1.SetPmWorkflowCompanyResponse{Summary: pmwSummaryProto(s)}), nil
}
