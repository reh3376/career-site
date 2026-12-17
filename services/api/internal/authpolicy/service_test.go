package authpolicy

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protodesc"
	"google.golang.org/protobuf/reflect/protoregistry"
	"google.golang.org/protobuf/types/descriptorpb"

	v1 "github.com/reh3376/career-site/services/api/gen/career/v1"
	"github.com/reh3376/career-site/services/api/internal/servicetoken"
)

// The SERVICE level (ADR 0034): a scoped token, and nothing else. These
// pin the contract's boot checks, then the two halves of "nothing
// else", then the gate.

const (
	manifestProc = "/career.v1.PmDataService/GetPmDataManifest"
	adminProc    = "/career.v1.AdminService/ListMembers"
	memberProc   = "/career.v1.MemberService/GetHistory"
	publicProc   = "/career.v1.SystemService/GetVersion"
)

// registryWithService builds a one-method registry at a level, with a
// service_scope when scope is not empty.
func registryWithService(t *testing.T, level v1.AuthLevel, scope string) *protoregistry.Files {
	t.Helper()
	return registryWithScopes(t, level, scope, nil)
}

// registryWithScopes is registryWithService with a service_scope_or
// when also is not empty.
func registryWithScopes(t *testing.T, level v1.AuthLevel, scope string, also []string) *protoregistry.Files {
	t.Helper()
	opts := &descriptorpb.MethodOptions{}
	proto.SetExtension(opts, v1.E_Auth, level)
	if scope != "" {
		proto.SetExtension(opts, v1.E_ServiceScope, scope)
	}
	if len(also) > 0 {
		proto.SetExtension(opts, v1.E_ServiceScopeOr, also)
	}
	fdp := &descriptorpb.FileDescriptorProto{
		Name:    proto.String("career/v1/synthetic_service_for_test.proto"),
		Package: proto.String("career.v1"),
		Syntax:  proto.String("proto3"),
		MessageType: []*descriptorpb.DescriptorProto{
			{Name: proto.String("ScopedRequest")},
			{Name: proto.String("ScopedResponse")},
		},
		Service: []*descriptorpb.ServiceDescriptorProto{{
			Name: proto.String("SyntheticService"),
			Method: []*descriptorpb.MethodDescriptorProto{{
				Name:       proto.String("Scoped"),
				InputType:  proto.String(".career.v1.ScopedRequest"),
				OutputType: proto.String(".career.v1.ScopedResponse"),
				Options:    opts,
			}},
		}},
	}
	fd, err := protodesc.NewFile(fdp, nil)
	if err != nil {
		t.Fatalf("build the synthetic file descriptor: %v", err)
	}
	files := &protoregistry.Files{}
	if err := files.RegisterFile(fd); err != nil {
		t.Fatalf("register the synthetic file: %v", err)
	}
	// Guard the guard: if the option stops round-tripping, a scoped
	// method reads as unscoped and the cases below pass or fail for the
	// wrong reason.
	if got := declaredServiceScope(fd.Services().Get(0).Methods().Get(0)); got != scope {
		t.Fatalf("the synthetic method's service_scope reads %q, want %q", got, scope)
	}
	if got := declaredServiceScopeOr(fd.Services().Get(0).Methods().Get(0)); !slices.Equal(got, also) {
		t.Fatalf("the synthetic method's service_scope_or reads %v, want %v", got, also)
	}
	return files
}

func TestBuildRefusesAServiceMethodWithoutAVocabularyScope(t *testing.T) {
	for name, scope := range map[string]string{
		"no scope":          "",
		"a scope not known": "pmw.read.everything",
		"a wildcard":        "*",
	} {
		_, err := BuildFrom(registryWithService(t, v1.AuthLevel_AUTH_LEVEL_SERVICE, scope))
		if err == nil {
			t.Errorf("%s: a SERVICE method was accepted", name)
			continue
		}
		if !strings.Contains(err.Error(), "SyntheticService/Scoped") || !strings.Contains(err.Error(), "service_scope") {
			t.Errorf("%s: the error does not name the method and the option: %v", name, err)
		}
	}
}

// A scope on a session-level method would read as a restriction and
// restrict nothing, so it is refused, not ignored.
func TestBuildRefusesAScopeOnAnyOtherLevel(t *testing.T) {
	for _, lvl := range []v1.AuthLevel{
		v1.AuthLevel_AUTH_LEVEL_PUBLIC, v1.AuthLevel_AUTH_LEVEL_MEMBER, v1.AuthLevel_AUTH_LEVEL_ADMIN,
	} {
		if _, err := BuildFrom(registryWithService(t, lvl, servicetoken.ScopeCurated)); err == nil {
			t.Errorf("%s: a service_scope was accepted on it", lvl)
		}
	}
}

func TestBuildAcceptsAServiceMethodWithAVocabularyScope(t *testing.T) {
	for _, scope := range servicetoken.Scopes {
		m, err := BuildFrom(registryWithService(t, v1.AuthLevel_AUTH_LEVEL_SERVICE, scope))
		if err != nil {
			t.Fatalf("%s: %v", scope, err)
		}
		p, ok := m.Lookup("/career.v1.SyntheticService/Scoped")
		if !ok || p.Level != v1.AuthLevel_AUTH_LEVEL_SERVICE || p.ServiceScope != scope {
			t.Errorf("%s: policy = %+v, ok=%v", scope, p, ok)
		}
	}
}

// The real contract: every SERVICE method carries a scope a token can
// hold, and no other method carries one.
func TestEveryRealServiceMethodDeclaresItsScope(t *testing.T) {
	m, err := Build()
	if err != nil {
		t.Fatal(err)
	}
	service := 0
	for procedure, p := range m {
		if p.Level == v1.AuthLevel_AUTH_LEVEL_SERVICE {
			service++
			if !servicetoken.ValidScope(p.ServiceScope) {
				t.Errorf("%s: service_scope %q", procedure, p.ServiceScope)
			}
			if !strings.HasPrefix(procedure, "/career.v1.PmDataService/") {
				t.Errorf("%s is SERVICE and is not on the PM data API: a new way in for tokens needs its own decision", procedure)
			}
		} else if p.ServiceScope != "" {
			t.Errorf("%s: carries service_scope %q at level %s", procedure, p.ServiceScope, p.Level)
		}
	}
	if service == 0 {
		t.Fatal("no SERVICE method found: this test is asserting nothing")
	}
}

// service_scope_or (ADR 0037): the other scopes that open a method. It
// is held to the same vocabulary, and to saying something: not on a
// method no token calls, not the scope the method already names, and
// not the same scope twice.
func TestBuildRefusesAServiceScopeOrThatSaysNothing(t *testing.T) {
	const svc = v1.AuthLevel_AUTH_LEVEL_SERVICE
	for name, c := range map[string]struct {
		level v1.AuthLevel
		scope string
		also  []string
		says  string
	}{
		"on a method no token calls": {v1.AuthLevel_AUTH_LEVEL_ADMIN, "", []string{servicetoken.ScopeAggregate}, "service_scope_or without service_scope"},
		"on a public method":         {v1.AuthLevel_AUTH_LEVEL_PUBLIC, "", []string{servicetoken.ScopeAggregate}, "service_scope_or without service_scope"},
		"a scope there is not":       {svc, servicetoken.ScopeCurated, []string{"pmw.read.everything"}, "is not in the vocabulary"},
		"an empty scope":             {svc, servicetoken.ScopeCurated, []string{""}, "is not in the vocabulary"},
		"the method's own scope":     {svc, servicetoken.ScopeCurated, []string{servicetoken.ScopeAggregate, servicetoken.ScopeCurated}, "repeats service_scope"},
		"the same scope twice":       {svc, servicetoken.ScopeCurated, []string{servicetoken.ScopeAggregate, servicetoken.ScopeAggregate}, "twice"},
	} {
		_, err := BuildFrom(registryWithScopes(t, c.level, c.scope, c.also))
		if err == nil || !strings.Contains(err.Error(), c.says) || !strings.Contains(err.Error(), "SyntheticService/Scoped") {
			t.Errorf("%s: %v, want a refusal naming the method and saying %q", name, err, c.says)
		}
	}
	m, err := BuildFrom(registryWithScopes(t, svc, servicetoken.ScopeCurated, []string{servicetoken.ScopeAggregate, servicetoken.ScopeTest}))
	if err != nil {
		t.Fatal(err)
	}
	p, _ := m.Lookup("/career.v1.SyntheticService/Scoped")
	if p.ServiceScope != servicetoken.ScopeCurated || !slices.Equal(p.ServiceScopeOr, []string{servicetoken.ScopeAggregate, servicetoken.ScopeTest}) {
		t.Errorf("policy = %+v", p)
	}
	for name, c := range map[string]struct {
		held []string
		want bool
	}{
		"the method's scope":       {[]string{servicetoken.ScopeCurated}, true},
		"one of the others":        {[]string{servicetoken.ScopeTest}, true},
		"another of the others":    {[]string{servicetoken.ScopeUsable, servicetoken.ScopeAggregate}, true},
		"a scope that is neither":  {[]string{servicetoken.ScopeUsable, servicetoken.ScopeCompany}, false},
		"no scope":                 {nil, false},
		"an empty scope":           {[]string{""}, false},
		"all of them and one more": {servicetoken.Scopes, true},
	} {
		if got := p.Opens(c.held); got != c.want {
			t.Errorf("%s: opens %t, want %t", name, got, c.want)
		}
	}
	// A method with no scope of its own opens to nothing, an empty
	// scope included.
	for _, held := range [][]string{{""}, nil, servicetoken.Scopes} {
		if (Policy{}).Opens(held) || (Policy{ServiceScopeOr: []string{servicetoken.ScopeAggregate}}).Opens(held) {
			t.Errorf("a policy with no scope opens to a token holding %q", held)
		}
	}
}

// The real contract: the summaries scope opens the three procedures a
// summary needs and no other. A fourth is a decision about what a
// token that reads no rows may see, and is made on purpose.
func TestTheSummariesScopeOpensThreeProcedures(t *testing.T) {
	m, err := Build()
	if err != nil {
		t.Fatal(err)
	}
	var open []string
	for procedure, p := range m {
		if len(p.ServiceScopeOr) == 0 {
			continue
		}
		if !slices.Equal(p.ServiceScopeOr, []string{servicetoken.ScopeAggregate}) || p.ServiceScope != servicetoken.ScopeCurated || p.Level != v1.AuthLevel_AUTH_LEVEL_SERVICE {
			t.Errorf("%s: %+v", procedure, p)
		}
		open = append(open, strings.TrimPrefix(procedure, "/career.v1.PmDataService/"))
	}
	slices.Sort(open)
	if want := []string{"GetPmCodebook", "GetPmDataManifest", "QueryPm"}; !slices.Equal(open, want) {
		t.Errorf("the summaries scope opens %v, want %v", open, want)
	}
	// And the gate reads it: a token holding the summaries scope alone
	// is let into those three and refused every other.
	only := &ServiceCaller{ID: "tok", Scopes: []string{servicetoken.ScopeAggregate}}
	service := 0
	for procedure, p := range m {
		if p.Level != v1.AuthLevel_AUTH_LEVEL_SERVICE {
			continue
		}
		service++
		w := &gateWorld{enabled: true, budget: 1, caller: only}
		err := w.gate(t).check(context.Background(), procedure)
		if in := slices.Contains(open, strings.TrimPrefix(procedure, "/career.v1.PmDataService/")); in != (err == nil) {
			t.Errorf("%s: a token that reads summaries only: %v", procedure, err)
		}
		if err != nil && (connect.CodeOf(err) != connect.CodePermissionDenied || !strings.Contains(err.Error(), servicetoken.ScopeCurated)) {
			t.Errorf("%s: refused as %v, want permission denied naming the scope that opens it", procedure, err)
		}
	}
	if service != 8 {
		t.Errorf("%d SERVICE procedures, want the eight of the PM data API", service)
	}
}

// resolvers that count their calls, so "was never consulted" can be
// asserted and not assumed.
type counted struct{ session, service int }

func (c *counted) sessionAs(caller Caller) ResolveFunc {
	return func(ctx context.Context, _ http.Header) (Caller, context.Context, error) {
		c.session++
		return caller, ctx, nil
	}
}

type tokenKey struct{}

// serviceAccepting authenticates exactly "Bearer good".
func (c *counted) serviceAccepting() ServiceResolveFunc {
	return func(ctx context.Context, h http.Header, _ string) (context.Context, error) {
		c.service++
		if h.Get("Authorization") != "Bearer good" {
			return ctx, connect.NewError(connect.CodeUnauthenticated, errors.New("invalid service token"))
		}
		return context.WithValue(ctx, tokenKey{}, "good"), nil
	}
}

func serviceInterceptor(t *testing.T, c *counted, session Caller) *Interceptor {
	t.Helper()
	policy, err := Build()
	if err != nil {
		t.Fatal(err)
	}
	i, err := NewInterceptor(policy, c.sessionAs(session), slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	i.ResolveServiceTokensWith(c.serviceAccepting())
	return i
}

var admin = Caller{Authenticated: true, Active: true, Admin: true}

// An admin's session does not open a SERVICE method, and is not even
// looked at: admins have the console.
func TestASessionDoesNotSatisfyAServiceMethod(t *testing.T) {
	c := &counted{}
	i := serviceInterceptor(t, c, admin)
	h := http.Header{}
	h.Set("Cookie", "career_site_session=an-admin")
	d, _ := i.decide(context.Background(), manifestProc, h, "198.51.100.7:1")
	if d.allow {
		t.Fatal("an admin session was let into a SERVICE method")
	}
	if got := connect.CodeOf(d.refusal()); got != connect.CodeUnauthenticated {
		t.Errorf("code = %s, want unauthenticated", got)
	}
	if !strings.Contains(d.refusal().Error(), "invalid service token") {
		t.Errorf("refusal = %v, want the token's own", d.refusal())
	}
	if c.session != 0 {
		t.Errorf("the session resolver ran %d times for a SERVICE method", c.session)
	}
}

func TestAValidTokenIsLetIntoAServiceMethodWithItsContext(t *testing.T) {
	c := &counted{}
	i := serviceInterceptor(t, c, Caller{})
	h := http.Header{}
	h.Set("Authorization", "Bearer good")
	d, ctx := i.decide(context.Background(), manifestProc, h, "198.51.100.7:1")
	if !d.allow {
		t.Fatalf("a valid token was refused: %v", d.refusal())
	}
	if ctx.Value(tokenKey{}) != "good" {
		t.Error("the resolver's context did not reach the handler")
	}
	if c.session != 0 {
		t.Errorf("the session resolver ran %d times", c.session)
	}
}

// A token opens nothing but SERVICE methods. On MEMBER and ADMIN it is
// not looked at, so the caller is simply not signed in; on PUBLIC
// nothing is resolved at all.
func TestATokenSatisfiesNothingButServiceMethods(t *testing.T) {
	c := &counted{}
	i := serviceInterceptor(t, c, Caller{})
	h := http.Header{}
	h.Set("Authorization", "Bearer good")

	for _, procedure := range []string{adminProc, memberProc} {
		d, _ := i.decide(context.Background(), procedure, h, "198.51.100.7:1")
		if d.allow {
			t.Fatalf("%s: a service token was let in", procedure)
		}
		if got := connect.CodeOf(d.refusal()); got != connect.CodeUnauthenticated {
			t.Errorf("%s: code = %s, want unauthenticated", procedure, got)
		}
	}
	d, _ := i.decide(context.Background(), publicProc, h, "198.51.100.7:1")
	if !d.allow {
		t.Fatal("a public method was refused because a token was sent")
	}
	if c.service != 0 {
		t.Errorf("the token resolver ran %d times off a SERVICE method", c.service)
	}
}

// With no resolver wired, a SERVICE method is closed, in the same words
// a bad token gets.
func TestAServiceMethodIsClosedWhenNoResolverIsWired(t *testing.T) {
	policy, _ := Build()
	c := &counted{}
	i, err := NewInterceptor(policy, c.sessionAs(admin), slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	h := http.Header{}
	h.Set("Authorization", "Bearer good")
	d, _ := i.decide(context.Background(), manifestProc, h, "")
	if d.allow || connect.CodeOf(d.refusal()) != connect.CodeUnauthenticated ||
		!strings.Contains(d.refusal().Error(), "invalid service token") {
		t.Fatalf("allow=%v refusal=%v", d.allow, d.refusal())
	}
}

// ---- the gate

type gateWorld struct {
	enabled bool
	caller  *ServiceCaller
	budget  int
	spent   []string
}

func (w *gateWorld) gate(t *testing.T) *ServiceGate {
	t.Helper()
	policy, err := Build()
	if err != nil {
		t.Fatal(err)
	}
	g, err := NewServiceGate(policy, ServiceGateConfig{
		Enabled: func() bool { return w.enabled },
		Caller: func(context.Context) (ServiceCaller, bool) {
			if w.caller == nil {
				return ServiceCaller{}, false
			}
			return *w.caller, true
		},
		Allow: func(id, procedure string) (bool, time.Duration) {
			if w.budget <= 0 {
				return false, 30 * time.Second
			}
			w.budget--
			w.spent = append(w.spent, id+" "+procedure)
			return true, 0
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	return g
}

func TestTheGateLetsAScopedTokenThrough(t *testing.T) {
	w := &gateWorld{enabled: true, budget: 1, caller: &ServiceCaller{ID: "tok", Scopes: []string{servicetoken.ScopeCurated}}}
	if err := w.gate(t).check(context.Background(), manifestProc); err != nil {
		t.Fatalf("refused: %v", err)
	}
	if len(w.spent) != 1 || w.spent[0] != "tok "+manifestProc {
		t.Errorf("spent = %v, want one call charged to the token for the procedure", w.spent)
	}
}

func TestTheGateRefuses(t *testing.T) {
	scoped := &ServiceCaller{ID: "tok", Scopes: []string{servicetoken.ScopeCurated}}
	for name, c := range map[string]struct {
		w    gateWorld
		want connect.Code
	}{
		"switched off":      {gateWorld{enabled: false, budget: 5, caller: scoped}, connect.CodeUnavailable},
		"over its rate":     {gateWorld{enabled: true, budget: 0, caller: scoped}, connect.CodeResourceExhausted},
		"without the scope": {gateWorld{enabled: true, budget: 5, caller: &ServiceCaller{ID: "tok", Scopes: []string{servicetoken.ScopeTest}}}, connect.CodePermissionDenied},
		"no token at all":   {gateWorld{enabled: true, budget: 5}, connect.CodeUnauthenticated},
	} {
		err := c.w.gate(t).check(context.Background(), manifestProc)
		if got := connect.CodeOf(err); err == nil || got != c.want {
			t.Errorf("%s: got %v, want %s", name, err, c.want)
		}
	}
}

// Switched off spends nothing; a token without the scope is still
// charged, so asking for what it may not have is not a free probe.
func TestTheGateChargesBeforeItChecksTheScope(t *testing.T) {
	off := &gateWorld{enabled: false, budget: 5, caller: &ServiceCaller{ID: "tok", Scopes: []string{servicetoken.ScopeCurated}}}
	_ = off.gate(t).check(context.Background(), manifestProc)
	if len(off.spent) != 0 {
		t.Errorf("a switched-off API charged %d calls", len(off.spent))
	}
	unscoped := &gateWorld{enabled: true, budget: 5, caller: &ServiceCaller{ID: "tok"}}
	_ = unscoped.gate(t).check(context.Background(), manifestProc)
	if len(unscoped.spent) != 1 {
		t.Errorf("a refused scope charged %d calls, want 1", len(unscoped.spent))
	}
}

// Every other level passes straight through, untouched and uncharged,
// whatever the switch says.
func TestTheGateLeavesEveryOtherLevelAlone(t *testing.T) {
	w := &gateWorld{enabled: false, budget: 0}
	g := w.gate(t)
	for _, procedure := range []string{adminProc, memberProc, publicProc, "/career.v1.Nope/Nope"} {
		if err := g.check(context.Background(), procedure); err != nil {
			t.Errorf("%s: the gate refused a call that is not its business: %v", procedure, err)
		}
	}
}

func TestNewServiceGateRefusesAnUnusableConfiguration(t *testing.T) {
	policy, _ := Build()
	full := ServiceGateConfig{
		Enabled: func() bool { return true },
		Caller:  func(context.Context) (ServiceCaller, bool) { return ServiceCaller{}, false },
		Allow:   func(string, string) (bool, time.Duration) { return true, 0 },
	}
	if _, err := NewServiceGate(nil, full); err == nil {
		t.Error("an empty policy was accepted")
	}
	for name, cfg := range map[string]ServiceGateConfig{
		"no switch":  {Caller: full.Caller, Allow: full.Allow},
		"no caller":  {Enabled: full.Enabled, Allow: full.Allow},
		"no limiter": {Enabled: full.Enabled, Caller: full.Caller},
	} {
		if _, err := NewServiceGate(policy, cfg); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}
