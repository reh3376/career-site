package authpolicy

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"connectrpc.com/connect"

	v1 "github.com/reh3376/career-site/services/api/gen/career/v1"
)

// ServiceCaller is a resolved service token, as far as the gate needs
// to know it.
type ServiceCaller struct {
	// ID is the token's public id.
	ID string
	// Scopes are the scopes it holds.
	Scopes []string
}

// ServiceGateConfig is what the gate asks of the rest of the server.
type ServiceGateConfig struct {
	// Caller reads the token the auth interceptor resolved off the
	// context.
	Caller func(ctx context.Context) (ServiceCaller, bool)
	// Enabled is the kill switch. False refuses every SERVICE call.
	Enabled func() bool
	// Allow spends one call from the token's budget for the procedure.
	// False means the budget is spent; retry says when to come back.
	Allow func(tokenID, procedure string) (ok bool, retry time.Duration)
}

// ServiceGate decides whether an authenticated service token may make
// this call (ADR 0034): that the API is switched on, that the token is
// within its rate, and that it holds the scope the method declares.
//
// It is a second interceptor, mounted inside the audit interceptor,
// and that placement is the reason it exists apart from the auth
// interceptor. The auth interceptor is outermost and answers who is
// calling; a call it refuses never had an actor and is not an audit
// row. Everything refused here was asked for by a known token, and "a
// token tried something it may not do" is exactly what an audit trail
// is for. So these refusals have to happen where the audit interceptor
// can see them.
//
// It is an interceptor and not a line at the top of each handler for
// the same reason the auth level is (ADR 0031): the scope is declared
// in the contract, and a new SERVICE method cannot forget to check it.
//
// Every other level passes straight through.
type ServiceGate struct {
	policy Map
	cfg    ServiceGateConfig
}

// NewServiceGate fails rather than returning a gate that would wave
// every call through.
func NewServiceGate(policy Map, cfg ServiceGateConfig) (*ServiceGate, error) {
	if len(policy) == 0 {
		return nil, errors.New("service gate needs a non-empty policy map")
	}
	if cfg.Caller == nil || cfg.Enabled == nil || cfg.Allow == nil {
		return nil, errors.New("service gate needs a caller reader, a kill switch and a rate limiter")
	}
	return &ServiceGate{policy: policy, cfg: cfg}, nil
}

var _ connect.Interceptor = (*ServiceGate)(nil)

// check is the gate's whole decision. The order is deliberate: a
// switched-off API says so before it spends anything, and the rate is
// charged before the scope is looked at, so asking for something a
// token may not have is not a free way to probe.
func (g *ServiceGate) check(ctx context.Context, procedure string) error {
	p, ok := g.policy.Lookup(procedure)
	if !ok || p.Level != v1.AuthLevel_AUTH_LEVEL_SERVICE {
		return nil
	}
	if !g.cfg.Enabled() {
		return connect.NewError(connect.CodeUnavailable,
			errors.New("this API is switched off"))
	}
	c, ok := g.cfg.Caller(ctx)
	if !ok {
		// Unreachable while the auth interceptor is mounted outside
		// this one. If it ever is reached, the call has no identity
		// and is refused in the same words a bad token gets.
		return connect.NewError(connect.CodeUnauthenticated, errInvalidServiceToken)
	}
	if ok, retry := g.cfg.Allow(c.ID, procedure); !ok {
		return connect.NewError(connect.CodeResourceExhausted, fmt.Errorf(
			"rate limit reached for this token; try again in %d seconds",
			int(retry.Seconds())+1))
	}
	if !slices.Contains(c.Scopes, p.ServiceScope) {
		return connect.NewError(connect.CodePermissionDenied,
			fmt.Errorf("this token does not hold the scope %s", p.ServiceScope))
	}
	return nil
}

func (g *ServiceGate) WrapUnary(next connect.UnaryFunc) connect.UnaryFunc {
	return func(ctx context.Context, req connect.AnyRequest) (connect.AnyResponse, error) {
		if err := g.check(ctx, req.Spec().Procedure); err != nil {
			return nil, err
		}
		return next(ctx, req)
	}
}

func (g *ServiceGate) WrapStreamingHandler(next connect.StreamingHandlerFunc) connect.StreamingHandlerFunc {
	return func(ctx context.Context, conn connect.StreamingHandlerConn) error {
		if err := g.check(ctx, conn.Spec().Procedure); err != nil {
			return err
		}
		return next(ctx, conn)
	}
}

func (g *ServiceGate) WrapStreamingClient(next connect.StreamingClientFunc) connect.StreamingClientFunc {
	return next
}
