package server

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"

	"github.com/reh3376/career-site/services/api/internal/auditpolicy"
	"github.com/reh3376/career-site/services/api/internal/authpolicy"
	"github.com/reh3376/career-site/services/api/internal/handlers"
	"github.com/reh3376/career-site/services/api/internal/users"
)

// Guards are the three interceptors that decide and record every call,
// wired to each other. They are built in one place, here and not in
// main, so that the test which drives real requests through them
// (pmdata_e2e_test.go) drives the wiring production runs, and a field
// dropped between two of them fails a test instead of shipping.
type Guards struct {
	// Auth enforces each procedure's declared level: a session for
	// MEMBER and ADMIN, a service token for SERVICE.
	Auth *authpolicy.Interceptor
	// Audit writes one audit_log row per RECORDED call.
	Audit *auditpolicy.Interceptor
	// Gate decides whether an authenticated service token may make the
	// call: the kill switch, its rate, the scope the method declares.
	Gate *authpolicy.ServiceGate
}

// NewGuards builds the interceptors. An error means the server must not
// start: something would be served with nothing enforcing its policy.
func NewGuards(
	log *slog.Logger,
	authPolicy authpolicy.Map,
	auditPolicy auditpolicy.Map,
	authHandler *handlers.Auth,
	repo *users.Repo,
	serviceAuth *handlers.ServiceAuth,
) (Guards, error) {
	// Maps a resolved session to the three questions the auth level
	// turns on. Active and Admin are read here, in the one place that
	// knows what a user record looks like, so internal/authpolicy stays
	// free of the users package.
	//
	// A session that resolves to nothing is an anonymous caller, not an
	// error: Login refuses every non-active status, so a session only
	// exists for an account that was active when it was minted, and the
	// Active check below is about suspension *after* that.
	// It also attaches the account to the context. The lookup has
	// already happened to answer the three questions below, and the
	// handler is about to want the same record; S5 has handlers read it
	// from the context instead of loading it a second time.
	resolveCaller := func(ctx context.Context, header http.Header) (authpolicy.Caller, context.Context, error) {
		u, err := authHandler.LookupSessionUserHeader(ctx, header)
		if err != nil {
			return authpolicy.Caller{}, ctx, err
		}
		if u == nil {
			return authpolicy.Caller{}, ctx, nil
		}
		return authpolicy.Caller{
			Authenticated: true,
			Active:        u.Status == users.StatusActive,
			Admin:         u.Role == users.RoleAdmin,
		}, handlers.WithCaller(ctx, u), nil
	}
	authIntc, err := authpolicy.NewInterceptor(authPolicy, resolveCaller, log)
	if err != nil {
		return Guards{}, fmt.Errorf("auth interceptor: %w", err)
	}

	// The audit interceptor. Its actor comes from the context the auth
	// interceptor just populated, which is why it is mounted inside that
	// one; see server.go. The IP hash deliberately reuses the handlers'
	// scheme so audit_log.ip_hash and events.ip_hash are comparable.
	auditIntc := auditpolicy.NewInterceptor(
		auditPolicy, auditSink{repo: repo},
		func(ctx context.Context) (int64, bool) {
			if u := handlers.CallerFromContext(ctx); u != nil {
				return u.ID, true
			}
			return 0, false
		},
		handlers.HashClientIP,
		log,
	)

	// Service tokens and the PM data API (FSD §5.18, ADR 0034). The
	// authenticator answers who a bearer token is; the gate, mounted
	// inside the audit interceptor, answers whether that token may make
	// this call, so a refusal is recorded against the token refused.
	authIntc.ResolveServiceTokensWith(serviceAuth.Resolve)
	auditIntc.RecordServiceActorsWith(func(ctx context.Context) (string, bool) {
		if c := handlers.ServiceCallerFromContext(ctx); c != nil {
			return c.ID, true
		}
		return "", false
	})
	gate, err := authpolicy.NewServiceGate(authPolicy, authpolicy.ServiceGateConfig{
		Caller:  serviceAuth.Caller,
		Enabled: serviceAuth.Enabled,
		Allow:   serviceAuth.Allow,
	})
	if err != nil {
		return Guards{}, fmt.Errorf("service gate: %w", err)
	}
	return Guards{Auth: authIntc, Audit: auditIntc, Gate: gate}, nil
}

// auditSink adapts the user repository to auditpolicy.Writer. The two
// packages are kept apart on purpose: auditpolicy knows about Connect
// and nothing about SQL, the repository knows about SQL and nothing
// about Connect, and this is the one place that knows both.
type auditSink struct{ repo *users.Repo }

func (a auditSink) WriteAudit(ctx context.Context, e auditpolicy.Entry) error {
	return a.repo.WriteAuditEntry(ctx, users.AuditEntry{
		ActorUserID:       e.ActorUserID,
		ActorServiceToken: e.ActorServiceToken,
		Action:            e.Action,
		TargetType:        e.TargetType,
		TargetID:          e.TargetID,
		Payload:           e.Payload,
		IPHash:            e.IPHash,
	})
}
