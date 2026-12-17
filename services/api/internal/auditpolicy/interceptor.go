package auditpolicy

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"sync"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
)

// Entry is one row to append. The interceptor builds it; the Writer
// persists it. Keeping the two apart means this package never imports
// the repository, and the repository never learns about Connect.
type Entry struct {
	ActorUserID *int64
	// ActorServiceToken is the public id of the service token that made
	// the call, for a SERVICE procedure (ADR 0034). A row has a person
	// or a token as its actor, never both.
	ActorServiceToken string
	Action            string
	TargetType        string
	TargetID          string
	Payload           map[string]any
	IPHash            []byte
}

// Writer persists an audit entry. internal/users.Repo satisfies this
// through a small adapter in main.
type Writer interface {
	WriteAudit(ctx context.Context, e Entry) error
}

// ActorFunc resolves the acting admin from the request context. The auth
// interceptor has already put the caller there by the time this runs;
// this is a function rather than a direct call so that auditpolicy does
// not import internal/handlers, which would be a cycle.
//
// Returning ok=false records the action with a null actor rather than
// dropping it. An admin action whose actor we failed to resolve is still
// an admin action, and a missing row would be the worse outcome.
type ActorFunc func(ctx context.Context) (userID int64, ok bool)

// ServiceActorFunc resolves the service token that made the call, from
// the context the auth interceptor populated. ok is false for a call a
// person made.
type ServiceActorFunc func(ctx context.Context) (tokenID string, ok bool)

// IPHashFunc hashes the client address with whatever salt and truncation
// the rest of the service uses, so audit_log.ip_hash is comparable with
// events.ip_hash rather than being a second incompatible scheme.
type IPHashFunc func(addr string) []byte

// Interceptor writes one audit_log row per call to a procedure declared
// AUDIT_LEVEL_RECORDED.
//
// Three choices worth stating, because each is a trade and not an
// oversight:
//
//  1. **The row is written after the handler returns**, carrying the
//     outcome. An attempt that was refused is part of an audit trail;
//     a row written beforehand would assert a change that may not have
//     happened.
//  2. **A failed write does not fail the request.** The action has
//     already happened by then, so returning an error would tell the
//     admin their change did not land when it did, and invite a retry
//     that does it twice. The cost is that a database problem loses
//     rows, so the failure is logged at ERROR naming the action.
//  3. **The row is written on the request's own context.** A cancelled
//     request therefore may not record, which is the lesser evil
//     against holding a background goroutine per admin call. Admin
//     mutations are short and the console does not cancel them.
type Interceptor struct {
	policy       Map
	writer       Writer
	actor        ActorFunc
	serviceActor ServiceActorFunc
	hashIP       IPHashFunc
	log          *slog.Logger
}

// RecordServiceActorsWith wires the reader for the service token on a
// request's context. Without one, a SERVICE call is recorded with no
// actor, which is a row that says less than it should and is still
// better than no row.
func (i *Interceptor) RecordServiceActorsWith(f ServiceActorFunc) { i.serviceActor = f }

func NewInterceptor(policy Map, w Writer, actor ActorFunc, hashIP IPHashFunc, log *slog.Logger) *Interceptor {
	return &Interceptor{policy: policy, writer: w, actor: actor, hashIP: hashIP, log: log}
}

var _ connect.Interceptor = (*Interceptor)(nil)

func (i *Interceptor) WrapUnary(next connect.UnaryFunc) connect.UnaryFunc {
	return func(ctx context.Context, req connect.AnyRequest) (connect.AnyResponse, error) {
		if !i.policy.Recorded(req.Spec().Procedure) {
			return next(ctx, req)
		}
		n := &notes{}
		resp, err := next(context.WithValue(ctx, notesKey{}, n), req)
		i.record(ctx, req, resp, err, n)
		return resp, err
	}
}

// Streaming handlers are not recorded. No procedure declared
// AUDIT_LEVEL_RECORDED is streaming today, and a stream has no single
// request message to take a target or a reason from, so recording one
// would mean a row that says only "a stream happened". If an admin
// mutation is ever added as a stream, this is where it goes, and the
// test in policy_test.go that asserts every RECORDED procedure is unary
// is what will fail first.
func (i *Interceptor) WrapStreamingHandler(next connect.StreamingHandlerFunc) connect.StreamingHandlerFunc {
	return next
}

func (i *Interceptor) WrapStreamingClient(next connect.StreamingClientFunc) connect.StreamingClientFunc {
	return next
}

func (i *Interceptor) record(ctx context.Context, req connect.AnyRequest, resp connect.AnyResponse, callErr error, n *notes) {
	e := Entry{
		Action:  req.Spec().Procedure,
		Payload: map[string]any{"outcome": outcomeOf(callErr)},
	}
	if id, ok := i.actor(ctx); ok {
		e.ActorUserID = &id
	}
	if i.serviceActor != nil {
		if id, ok := i.serviceActor(ctx); ok {
			e.ActorServiceToken = id
		}
	}
	// How much left the server, where the response says. Only the
	// count: an audit row is not a second copy of the data.
	if callErr == nil && resp != nil {
		if n, ok := rowCountOf(resp.Any()); ok {
			e.Payload["row_count"] = n
		}
	}
	if i.hashIP != nil {
		e.IPHash = i.hashIP(clientAddr(req))
	}

	if msg, ok := req.Any().(proto.Message); ok && msg != nil {
		t, id := targetOf(msg)
		e.TargetType, e.TargetID = t, id
		for k, v := range extrasOf(req.Spec().Procedure, msg) {
			e.Payload[k] = v
		}
	}
	for k, v := range n.listed(req.Spec().Procedure) {
		e.Payload[k] = v
	}

	if err := i.writer.WriteAudit(ctx, e); err != nil {
		// Loud, and naming the action, because this is the one failure
		// mode that silently reproduces the state this package exists
		// to end: an empty audit_log that everything claims is full.
		i.log.Error("audit row lost",
			slog.String("action", e.Action),
			slog.String("error", err.Error()))
	}
}

// rowCountOf reads a response's `row_count` field, if it has one.
func rowCountOf(v any) (int64, bool) {
	msg, ok := v.(proto.Message)
	if !ok || msg == nil {
		return 0, false
	}
	refl := msg.ProtoReflect()
	fd := refl.Descriptor().Fields().ByName("row_count")
	if fd == nil || fd.IsList() {
		return 0, false
	}
	switch fd.Kind() {
	case protoreflect.Int32Kind, protoreflect.Int64Kind:
		return refl.Get(fd).Int(), true
	}
	return 0, false
}

func outcomeOf(err error) string {
	if err == nil {
		return "ok"
	}
	return connect.CodeOf(err).String()
}

func clientAddr(req connect.AnyRequest) string {
	if xff := req.Header().Get("X-Forwarded-For"); xff != "" {
		if i := strings.Index(xff, ","); i > 0 {
			return strings.TrimSpace(xff[:i])
		}
		return strings.TrimSpace(xff)
	}
	if xri := req.Header().Get("X-Real-IP"); xri != "" {
		return xri
	}
	return req.Peer().Addr
}

// targetFields are the request field names that name what an action
// acted on, in priority order, each mapped to the target_type recorded
// alongside it.
//
// This is a fixed, reviewable list rather than a guess at runtime. The
// test TestEveryRecordedProcedureResolvesATarget walks every procedure
// declared RECORDED and fails if it finds neither one of these fields
// nor a place on the explicit no-target list, so a new admin RPC with an
// unfamiliar id field cannot quietly record rows with an empty target.
var targetFields = []struct {
	field      string
	targetType string
}{
	{"member_id", "member"},
	{"user_id", "member"},
	{"entry_id", "qa_entry"},
	{"submission_id", "jd_submission"},
	{"posting_id", "golden_posting"},
	{"message_id", "contact_message"},
	{"grant_id", "access_grant"},
	{"query_id", "saved_query"},
	{"meeting_id", "meeting"},
	{"run_id", "run"},
	{"job_id", "job"},
	{"review_item_id", "review_item"},
	{"escalation_id", "escalation"},
	{"session_key", "decision_test_session"},
	{"respondent_id", "pmw_respondent"},
	{"token_id", "service_token"},
	// Before item_id, which names a different thing: a follow-up
	// question to the candidate and the questionnaire it belongs to.
	{"clarification_item_id", "clarification_item"},
	{"clarification_request_id", "clarification_request"},
	{"item_id", "review_item"},
	{"decision_id", "decision"},
	{"phrasing_id", "qa_phrasing"},
	{"notification_id", "notification"},
	{"document_id", "corpus_document"},
	{"session_id", "pilot_session"},
	{"requirement_id", "requirement"},
	{"role_id", "role"},
	{"judgment_id", "judgment"},
	{"id", "id"},
}

func targetOf(msg proto.Message) (targetType, targetID string) {
	fields := msg.ProtoReflect().Descriptor().Fields()
	for _, cand := range targetFields {
		fd := fields.ByName(protoreflect.Name(cand.field))
		if fd == nil {
			continue
		}
		v := msg.ProtoReflect().Get(fd).String()
		if v == "" {
			continue
		}
		return cand.targetType, v
	}
	return "", ""
}

// extras are the per-procedure request fields worth keeping beyond the
// reason, named one by one.
//
// Copying the whole request would be easier and wrong: ConnectCalendar
// carries an OAuth code, and an audit log is the last place a credential
// should come to rest. Nothing is recorded here that is not listed.
var extras = map[string][]string{
	"/career.v1.AdminService/SetMemberStatus":       {"status"},
	"/career.v1.AdminService/ExtendAccess":          {"extend_days", "permanent"},
	"/career.v1.AdminService/RunDbQuery":            {"sql"},
	"/career.v1.AdminService/SetJdOutcome":          {"status"},
	"/career.v1.AdminService/RunJob":                {"kind", "source_kind"},
	"/career.v1.AdminService/CreateQaEntry":         {"question"},
	"/career.v1.AdminService/ReviewDecisionTestRun": {"status", "block_no"},
	"/career.v1.AdminService/ResolveReviewItem":     {"resolution"},
	// The PM workflow curation verdict is the action (docs/fsd-pm-workflow.md).
	"/career.v1.PmWorkflowService/SetPmWorkflowReview":     {"status", "reason"},
	"/career.v1.PmWorkflowService/ExportPmWorkflowDataset": {"dataset", "scope"},
	"/career.v1.PmWorkflowService/GetPmWorkflowDataset":    {"dataset", "scope"},
	// A company correction (FR-PMW-20) records that it happened, on which
	// response and by whom, and not the name: the audit log outlives a
	// withdrawal, and a company's name must not. What it was changed from
	// and to is in the response's own history, which goes with it.
	// The reason for an edit is the point of recording one (FR-HF-03).
	"/career.v1.HiringService/UpdateRequirement": {"edit_reason"},
	// What a service token was given is the point of the row (FR-PMD-09).
	// The scopes are a closed vocabulary and safe to keep whole.
	"/career.v1.AdminService/CreateServiceToken": {"name", "scopes", "expires_in_days"},
	// What a service token asked for: the scope, the dataset, the
	// format and the page size, and how many respondents it named,
	// never which. A request's ids are not a thing to copy into a log
	// row after row; the one-respondent call records its id as the
	// target, like every other.
	"/career.v1.PmDataService/ListPmRespondents": {"scope", "form_version", "page_size"},
	"/career.v1.PmDataService/ExportPmDataset":   {"dataset", "scope", "format", "respondent_ids#count"},
	"/career.v1.PmDataService/GetPmInstrument":   {"form_version"},
	"/career.v1.PmDataService/ListPmRemovals":    {"scope", "page_size"},
	"/career.v1.PmDataService/GetPmCodebook":     {"form_version", "dataset", "scope"},
	// A query's shape is its handler's to add (noted, below); these are
	// the plain fields. include_total is whether a count was asked for.
	"/career.v1.PmDataService/QueryPm": {"dataset", "scope", "form_version", "limit", "include_total", "limit_per_group"},
}

// noted are the details a handler may add to its own audit row with
// Note, named one by one for the reason extras are: nothing is recorded
// that is not listed here. They are for what the request alone does not
// say, such as which columns a query read once it was understood.
var noted = map[string][]string{
	// What a query asked, without what it asked for: a hash that is the
	// same for the same question, and the names of the columns it used.
	// Never a filter's value, which can be a respondent's own words.
	// answer is rows or groups; rows_served, and for groups left_out (how
	// many were under the minimum group size), are counts.
	"/career.v1.PmDataService/QueryPm": {"query_hash", "columns", "answer", "rows_served", "left_out"},
}

// maxNotedItems bounds a noted list.
const maxNotedItems = 100

type notesKey struct{}

// notes is what a handler has asked to have recorded about one call.
type notes struct {
	mu sync.Mutex
	m  map[string]any
}

// Note asks for a detail to be kept in the audit row of the call in
// progress. It is kept only if the procedure lists the key in noted;
// on a call that is not recorded it does nothing. A string or a list of
// strings; a list is cut to maxNotedItems.
func Note(ctx context.Context, key string, value any) {
	n, _ := ctx.Value(notesKey{}).(*notes)
	if n == nil {
		return
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.m == nil {
		n.m = map[string]any{}
	}
	n.m[key] = value
}

// listed is the notes a procedure is allowed to keep.
func (n *notes) listed(procedure string) map[string]any {
	out := map[string]any{}
	if n == nil {
		return out
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	for _, key := range noted[procedure] {
		switch v := n.m[key].(type) {
		case string:
			out[key] = truncate(v)
		case []string:
			if len(v) > maxNotedItems {
				v = v[:maxNotedItems]
			}
			vals := make([]string, len(v))
			for i, x := range v {
				vals[i] = truncate(x)
			}
			out[key] = vals
		}
	}
	return out
}

const maxExtraLen = 2000

func extrasOf(procedure string, msg proto.Message) map[string]any {
	out := map[string]any{}
	refl := msg.ProtoReflect()
	fields := refl.Descriptor().Fields()

	// `reason` is recorded for every procedure that has one. Four RPCs
	// have carried this field with a comment saying it is "recorded in
	// the audit log" since before there was an audit log to record it
	// in; this is the line that makes the comment true.
	if fd := fields.ByName("reason"); fd != nil {
		if v := strings.TrimSpace(refl.Get(fd).String()); v != "" {
			out["reason"] = truncate(v)
		}
	}
	for _, name := range extras[procedure] {
		// "field#count" keeps how many values a repeated field held and
		// none of them.
		name, countOnly := strings.CutSuffix(name, "#count")
		fd := fields.ByName(protoreflect.Name(name))
		if fd == nil {
			continue
		}
		v := refl.Get(fd)
		if fd.IsList() {
			list := v.List()
			if countOnly {
				out[name+"_count"] = list.Len()
				continue
			}
			vals := make([]string, 0, list.Len())
			for i := range list.Len() {
				vals = append(vals, truncate(list.Get(i).String()))
			}
			out[name] = vals
			continue
		}
		switch fd.Kind() {
		case protoreflect.Int32Kind, protoreflect.Int64Kind:
			out[name] = v.Int()
		case protoreflect.StringKind:
			if s := v.String(); s != "" {
				out[name] = truncate(s)
			}
		case protoreflect.BoolKind:
			out[name] = v.Bool()
		case protoreflect.EnumKind:
			out[name] = string(fd.Enum().Values().ByNumber(v.Enum()).Name())
		default:
			out[name] = fmt.Sprint(v.Interface())
		}
	}
	return out
}

func truncate(s string) string {
	if len(s) <= maxExtraLen {
		return s
	}
	return s[:maxExtraLen] + "…(truncated)"
}
