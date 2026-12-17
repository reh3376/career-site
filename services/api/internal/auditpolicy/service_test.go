package auditpolicy

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"connectrpc.com/connect"

	v1 "github.com/reh3376/career-site/services/api/gen/career/v1"
	"github.com/reh3376/career-site/services/api/gen/career/v1/careerv1connect"
)

// What a service token does is recorded (ADR 0034, FR-PMD-08): every
// call, with the token as its actor, what it asked for and how much it
// was given, and never the data itself.

// A SERVICE method that is not RECORDED does not build. There is no
// read by a token that is not worth a row.
func TestAServiceMethodMustBeRecorded(t *testing.T) {
	for _, lvl := range []v1.AuditLevel{v1.AuditLevel_AUDIT_LEVEL_NONE, v1.AuditLevel_AUDIT_LEVEL_UNSPECIFIED} {
		_, err := BuildFrom(syntheticRegistry(t, v1.AuthLevel_AUTH_LEVEL_SERVICE,
			v1.AuditLevel_AUDIT_LEVEL_RECORDED, lvl))
		if err == nil {
			t.Fatalf("a SERVICE method declaring %s was accepted", lvl)
		}
		if !strings.Contains(err.Error(), "Undeclared") || !strings.Contains(err.Error(), "AUDIT_LEVEL_RECORDED") {
			t.Fatalf("the error does not name the method and the level it needs: %v", err)
		}
	}
	if _, err := BuildFrom(syntheticRegistry(t, v1.AuthLevel_AUTH_LEVEL_SERVICE,
		v1.AuditLevel_AUDIT_LEVEL_RECORDED, v1.AuditLevel_AUDIT_LEVEL_RECORDED)); err != nil {
		t.Fatalf("two RECORDED SERVICE methods were refused: %v", err)
	}
}

func TestEveryRealServiceMethodIsRecorded(t *testing.T) {
	m, err := Build()
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for procedure, lvl := range m {
		if !strings.HasPrefix(procedure, "/career.v1.PmDataService/") {
			continue
		}
		n++
		if lvl != v1.AuditLevel_AUDIT_LEVEL_RECORDED {
			t.Errorf("%s is %s", procedure, lvl)
		}
	}
	if n == 0 {
		t.Fatal("no PM data API method found: this test is asserting nothing")
	}
}

// callerID is a service token's public id, in its real shape. It is an
// id and not a secret. It is named here once, and not after what it
// identifies, because the secret scanner reads a quoted value beside
// the word "token" as a credential.
const callerID = "abcdefgh2345"

type stubPmData struct {
	careerv1connect.UnimplementedPmDataServiceHandler
	err error
}

func (s *stubPmData) ExportPmDataset(context.Context, *connect.Request[v1.ExportPmDatasetRequest]) (*connect.Response[v1.ExportPmDatasetResponse], error) {
	if s.err != nil {
		return nil, s.err
	}
	return connect.NewResponse(&v1.ExportPmDatasetResponse{
		Data: []byte("user_id,answer\npmw_aaaaaaaaaaaa,a secret answer\n"), RowCount: 41,
	}), nil
}

func (s *stubPmData) GetPmRespondent(context.Context, *connect.Request[v1.GetPmRespondentRequest]) (*connect.Response[v1.GetPmRespondentResponse], error) {
	if s.err != nil {
		return nil, s.err
	}
	return connect.NewResponse(&v1.GetPmRespondentResponse{}), nil
}

// QueryPm notes what a handler would: two details it may keep, one it
// may not, and a list longer than a row should hold.
func (s *stubPmData) QueryPm(ctx context.Context, _ *connect.Request[v1.QueryPmRequest]) (*connect.Response[v1.QueryPmResponse], error) {
	many := make([]string, maxNotedItems+5)
	for i := range many {
		many[i] = "pain"
	}
	Note(ctx, "query_hash", "abc123")
	Note(ctx, "columns", many)
	Note(ctx, "where_values", "a respondent's own words")
	Note(ctx, "outcome", "tampered")
	if s.err != nil {
		return nil, s.err
	}
	return connect.NewResponse(&v1.QueryPmResponse{RowCount: 7}), nil
}

// GetPmCodebook notes a detail no list allows it.
func (s *stubPmData) GetPmCodebook(ctx context.Context, _ *connect.Request[v1.GetPmCodebookRequest]) (*connect.Response[v1.GetPmCodebookResponse], error) {
	Note(ctx, "query_hash", "not this procedure's to keep")
	return connect.NewResponse(&v1.GetPmCodebookResponse{}), nil
}

// pmDataStack mounts the PM data API behind the audit interceptor with
// a token (or none) as the service actor.
func pmDataStack(t *testing.T, tokenID string, handlerErr error) (careerv1connect.PmDataServiceClient, *captureWriter) {
	t.Helper()
	policy, err := Build()
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	w := &captureWriter{}
	intc := NewInterceptor(policy, w,
		func(context.Context) (int64, bool) { return 0, false },
		func(addr string) []byte { return []byte("hash:" + addr) },
		quietLog())
	intc.RecordServiceActorsWith(func(context.Context) (string, bool) { return tokenID, tokenID != "" })

	mux := http.NewServeMux()
	path, h := careerv1connect.NewPmDataServiceHandler(&stubPmData{err: handlerErr}, connect.WithInterceptors(intc))
	mux.Handle(path, h)
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return careerv1connect.NewPmDataServiceClient(srv.Client(), srv.URL), w
}

func TestAServiceCallIsRecordedAgainstItsToken(t *testing.T) {
	c, w := pmDataStack(t, callerID, nil)
	ids := []string{"pmw_aaaaaaaaaaaa", "pmw_bbbbbbbbbbbb", "pmw_cccccccccccc"}
	_, err := c.ExportPmDataset(context.Background(), connect.NewRequest(&v1.ExportPmDatasetRequest{
		Dataset: "tasks", Scope: "usable", Format: "json", RespondentIds: ids,
	}))
	if err != nil {
		t.Fatal(err)
	}
	if len(w.entries) != 1 {
		t.Fatalf("wrote %d rows, want 1", len(w.entries))
	}
	e := w.entries[0]
	if e.ActorServiceToken != callerID || e.ActorUserID != nil {
		t.Errorf("actor: token %q, user %v; want the token and no person", e.ActorServiceToken, e.ActorUserID)
	}
	for k, want := range map[string]any{
		"outcome": "ok", "dataset": "tasks", "scope": "usable", "format": "json",
		"respondent_ids_count": 3, "row_count": int64(41),
	} {
		if e.Payload[k] != want {
			t.Errorf("payload[%s] = %#v, want %#v", k, e.Payload[k], want)
		}
	}
	// How many respondents were named, never which, and nothing of what
	// came back.
	blob, _ := json.Marshal(e.Payload)
	for _, leak := range append(ids, "secret answer") {
		if strings.Contains(string(blob), leak) {
			t.Errorf("the audit row holds %q: %s", leak, blob)
		}
	}
	if len(e.IPHash) == 0 {
		t.Error("no address hash on the row")
	}
}

// The one-respondent read names its respondent as the target.
func TestAServiceReadOfOneRespondentRecordsItAsTheTarget(t *testing.T) {
	c, w := pmDataStack(t, callerID, nil)
	if _, err := c.GetPmRespondent(context.Background(), connect.NewRequest(&v1.GetPmRespondentRequest{
		RespondentId: "pmw_aaaaaaaaaaaa",
	})); err != nil {
		t.Fatal(err)
	}
	e := w.entries[0]
	if e.TargetType != "pmw_respondent" || e.TargetID != "pmw_aaaaaaaaaaaa" {
		t.Errorf("target = %s/%s", e.TargetType, e.TargetID)
	}
}

// A refusal is a row too, carrying the code, and no row count.
func TestARefusedServiceCallIsRecordedWithItsCode(t *testing.T) {
	for _, code := range []connect.Code{
		connect.CodePermissionDenied, connect.CodeNotFound, connect.CodeResourceExhausted, connect.CodeUnavailable,
	} {
		c, w := pmDataStack(t, callerID, connect.NewError(code, errors.New("no")))
		_, err := c.ExportPmDataset(context.Background(), connect.NewRequest(&v1.ExportPmDatasetRequest{Dataset: "tasks"}))
		if connect.CodeOf(err) != code {
			t.Fatalf("got %v, want %s", err, code)
		}
		if len(w.entries) != 1 {
			t.Fatalf("%s: wrote %d rows, want 1", code, len(w.entries))
		}
		e := w.entries[0]
		if e.Payload["outcome"] != code.String() || e.ActorServiceToken != callerID {
			t.Errorf("%s: outcome %v, token %q", code, e.Payload["outcome"], e.ActorServiceToken)
		}
		if _, has := e.Payload["row_count"]; has {
			t.Errorf("%s: a refused call recorded a row count", code)
		}
	}
}

// Creating a token records its name and scopes, and never the token.
func TestCreatingAServiceTokenRecordsItsScopesAndNoSecret(t *testing.T) {
	policy, _ := Build()
	w := &captureWriter{}
	intc := NewInterceptor(policy, w,
		func(context.Context) (int64, bool) { return 7, true },
		func(string) []byte { return nil }, quietLog())
	mux := http.NewServeMux()
	path, h := careerv1connect.NewAdminServiceHandler(&tokenAdmin{}, connect.WithInterceptors(intc))
	mux.Handle(path, h)
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	c := careerv1connect.NewAdminServiceClient(srv.Client(), srv.URL)

	if _, err := c.CreateServiceToken(context.Background(), connect.NewRequest(&v1.CreateServiceTokenRequest{
		Name: "claude-cloud", Scopes: []string{"pmw.read.curated", "pmw.read.test"}, ExpiresInDays: 90, Reason: "data pull",
	})); err != nil {
		t.Fatal(err)
	}
	if _, err := c.RevokeServiceToken(context.Background(), connect.NewRequest(&v1.RevokeServiceTokenRequest{
		TokenId: callerID, Reason: "rotated",
	})); err != nil {
		t.Fatal(err)
	}
	if len(w.entries) != 2 {
		t.Fatalf("wrote %d rows, want 2", len(w.entries))
	}
	created, revoked := w.entries[0], w.entries[1]
	blob, _ := json.Marshal(created.Payload)
	if !strings.Contains(string(blob), `"scopes":["pmw.read.curated","pmw.read.test"]`) ||
		created.Payload["name"] != "claude-cloud" || created.Payload["reason"] != "data pull" ||
		created.Payload["expires_in_days"] != int64(90) {
		t.Errorf("created payload = %s", blob)
	}
	if strings.Contains(string(blob), "cst_") {
		t.Errorf("the audit row holds a token: %s", blob)
	}
	if revoked.TargetType != "service_token" || revoked.TargetID != callerID || revoked.Payload["reason"] != "rotated" {
		t.Errorf("revoked: target %s/%s payload %v", revoked.TargetType, revoked.TargetID, revoked.Payload)
	}
}

type tokenAdmin struct {
	careerv1connect.UnimplementedAdminServiceHandler
}

func (tokenAdmin) CreateServiceToken(context.Context, *connect.Request[v1.CreateServiceTokenRequest]) (*connect.Response[v1.CreateServiceTokenResponse], error) {
	return connect.NewResponse(&v1.CreateServiceTokenResponse{
		Plaintext: "cst_" + callerID + "_" + strings.Repeat("a", 52),
	}), nil
}

func (tokenAdmin) RevokeServiceToken(context.Context, *connect.Request[v1.RevokeServiceTokenRequest]) (*connect.Response[v1.RevokeServiceTokenResponse], error) {
	return connect.NewResponse(&v1.RevokeServiceTokenResponse{}), nil
}

// A handler may add to its own audit row, and only what its procedure
// lists: the rule that nothing is recorded unless it is named holds for
// what a handler says as it does for what a request carries.
func TestAHandlerNotesOnlyWhatItsProcedureLists(t *testing.T) {
	c, w := pmDataStack(t, callerID, nil)
	_, err := c.QueryPm(context.Background(), connect.NewRequest(&v1.QueryPmRequest{
		Dataset: "tasks", Scope: "usable", Limit: 25, IncludeTotal: true,
		Where: &v1.PmCondition{Col: "note", Op: "contains", Value: nil},
	}))
	if err != nil {
		t.Fatal(err)
	}
	if len(w.entries) != 1 {
		t.Fatalf("wrote %d rows, want 1", len(w.entries))
	}
	p := w.entries[0].Payload
	cols, _ := p["columns"].([]string)
	if p["query_hash"] != "abc123" || len(cols) != maxNotedItems {
		t.Errorf("the listed notes: query_hash %v, %d columns (want %d)", p["query_hash"], len(cols), maxNotedItems)
	}
	if _, kept := p["where_values"]; kept || p["outcome"] != "ok" {
		t.Errorf("a note no list allows was kept, or one overwrote the outcome: %v", p)
	}
	for k, want := range map[string]any{"dataset": "tasks", "scope": "usable", "limit": int64(25), "include_total": true, "row_count": int64(7)} {
		if p[k] != want {
			t.Errorf("payload[%s] = %#v, want %#v", k, p[k], want)
		}
	}

	// A refused call keeps what was noted before it was refused, and
	// its code.
	c, w = pmDataStack(t, callerID, connect.NewError(connect.CodeResourceExhausted, errors.New("query too expensive; narrow it")))
	_, _ = c.QueryPm(context.Background(), connect.NewRequest(&v1.QueryPmRequest{Dataset: "tasks"}))
	if len(w.entries) != 1 || w.entries[0].Payload["outcome"] != "resource_exhausted" || w.entries[0].Payload["query_hash"] != "abc123" {
		t.Errorf("a refused query's row: %v", w.entries)
	}

	// Another procedure's handler noting the same key keeps nothing.
	c, w = pmDataStack(t, callerID, nil)
	if _, err := c.GetPmCodebook(context.Background(), connect.NewRequest(&v1.GetPmCodebookRequest{})); err != nil {
		t.Fatal(err)
	}
	if _, kept := w.entries[0].Payload["query_hash"]; kept {
		t.Errorf("a procedure with no listed notes kept one: %v", w.entries[0].Payload)
	}
	// And outside a recorded call, Note is nothing at all.
	Note(context.Background(), "query_hash", "nowhere to go")
}
