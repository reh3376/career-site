package handlers

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"connectrpc.com/connect"

	"github.com/reh3376/career-site/services/api/gen/career/v1/careerv1connect"
	"github.com/reh3376/career-site/services/api/internal/authpolicy"
	"github.com/reh3376/career-site/services/api/internal/events"
	"github.com/reh3376/career-site/services/api/internal/ratelimit"
	"github.com/reh3376/career-site/services/api/internal/servicetoken"
	"github.com/reh3376/career-site/services/api/internal/users"
)

// Service-token authentication (ADR 0034, FR-PMD-03 to 06): who a
// bearer token is, whether it may still be used, and how often.
//
// What it may read is not decided here. The method's declared scope is
// checked by authpolicy.ServiceGate, and the scope of the data asked
// for by the PM data handlers.

// ServiceCaller is an authenticated service token on a request.
type ServiceCaller struct {
	// ID is the token's public id.
	ID string
	// Name is the owner's name for it.
	Name string
	// Scopes are the scopes it holds.
	Scopes []string
	// ExpiresAt is when it stops working.
	ExpiresAt time.Time
}

type serviceCallerKey struct{}

// WithServiceCaller returns a context carrying the token.
func WithServiceCaller(ctx context.Context, c *ServiceCaller) context.Context {
	if c == nil {
		return ctx
	}
	return context.WithValue(ctx, serviceCallerKey{}, c)
}

// ServiceCallerFromContext returns the token the auth interceptor
// resolved, or nil for a call a person made.
func ServiceCallerFromContext(ctx context.Context) *ServiceCaller {
	c, _ := ctx.Value(serviceCallerKey{}).(*ServiceCaller)
	return c
}

// errServiceToken is the one answer to a token that cannot be used.
// Missing, malformed, unknown, wrong secret, expired and revoked all
// get these words and this code, so a caller guessing learns nothing
// about which it was. The reason goes to the event stream, for the
// owner.
func errServiceToken() error {
	return connect.NewError(connect.CodeUnauthenticated, errors.New("invalid service token"))
}

// ServiceAuthConfig sets the PM data API's switch and budgets.
type ServiceAuthConfig struct {
	// Enabled is PMD_API_ENABLED. False refuses every call.
	Enabled bool
	// PerMinute is calls a token may make in a minute (PMD_RATE_PER_MIN).
	PerMinute int
	// ExportsPerMinute is ExportPmDataset calls a token may make in a
	// minute, within PerMinute (PMD_EXPORT_PER_MIN).
	ExportsPerMinute int
	// Burst is how many calls a token may make at once before the
	// per-minute rate applies. Zero is the default, ten; it is never
	// more than PerMinute. Not an environment setting: the tests that
	// make hundreds of calls in a second raise it.
	Burst int
	// MinGroupSize is the fewest respondents a group may hold before a
	// grouped query hides its figures (PMD_MIN_GROUP_SIZE). Zero is the
	// default, five (owner's decision, 2026-12-16); it is never below
	// three, whatever is set.
	MinGroupSize int
	// QueryTimeout is the longest one statement of a QueryPm call may
	// run. Zero is the default, two seconds. Not an environment
	// setting: the test of the limit lowers it.
	QueryTimeout time.Duration
}

// The smallest group a grouped query shows by default, and the floor no
// setting goes below: a group of one or two is a person.
const (
	defaultMinGroupSize = 5
	floorMinGroupSize   = 3
)

// The budgets that are not configurable.
const (
	// serviceBurst is the default for ServiceAuthConfig.Burst.
	serviceBurst = 10
	// serviceAuthFailures and serviceAuthWindow: this many failed
	// attempts from one address, refilling over this long, and after
	// that the address is turned away before any lookup.
	serviceAuthFailures = 10
	serviceAuthWindow   = 15 * time.Minute
)

// ServiceAuth authenticates service tokens and holds their limits.
type ServiceAuth struct {
	log    *slog.Logger
	users  *users.Repo
	events *events.Writer
	cfg    ServiceAuthConfig

	// failures counts failed authentications per client address. It is
	// asked before the database is, so guessing ids costs the server
	// nothing once an address has failed too often.
	failures *ratelimit.Limiter
	calls    *ratelimit.Limiter
	exports  *ratelimit.Limiter

	// usage carries "this token was just used" to one goroutine that
	// writes it, so authentication does not wait on an UPDATE. Nil
	// writes inline, which is what tests use.
	usage chan tokenUse
	now   func() time.Time
}

type tokenUse struct {
	id     string
	at     time.Time
	ipHash []byte
}

// NewServiceAuth builds the authenticator. Budgets of zero or less fall
// back to the documented defaults rather than to "unlimited".
func NewServiceAuth(log *slog.Logger, repo *users.Repo, cfg ServiceAuthConfig) *ServiceAuth {
	if cfg.PerMinute <= 0 {
		cfg.PerMinute = 60
	}
	if cfg.ExportsPerMinute <= 0 {
		cfg.ExportsPerMinute = 10
	}
	if cfg.Burst <= 0 {
		cfg.Burst = serviceBurst
	}
	cfg.Burst = min(cfg.Burst, cfg.PerMinute)
	if cfg.MinGroupSize <= 0 {
		cfg.MinGroupSize = defaultMinGroupSize
	}
	cfg.MinGroupSize = max(cfg.MinGroupSize, floorMinGroupSize)
	burst := float64(cfg.Burst)
	return &ServiceAuth{
		log:      log,
		users:    repo,
		cfg:      cfg,
		failures: ratelimit.New(serviceAuthFailures, serviceAuthFailures/serviceAuthWindow.Seconds()),
		calls:    ratelimit.New(burst, float64(cfg.PerMinute)/60),
		exports:  ratelimit.New(float64(cfg.ExportsPerMinute), float64(cfg.ExportsPerMinute)/60),
		now:      time.Now,
	}
}

// SetEvents wires the product event stream, where a failed
// authentication is recorded.
func (s *ServiceAuth) SetEvents(w *events.Writer) { s.events = w }

// Config is the switch and budgets in force, defaults applied.
func (s *ServiceAuth) Config() ServiceAuthConfig { return s.cfg }

// Enabled is the kill switch, for the service gate.
func (s *ServiceAuth) Enabled() bool { return s.cfg.Enabled }

// Run writes token use in the background until ctx ends. Without it,
// use is written inline.
func (s *ServiceAuth) Run(ctx context.Context) {
	ch := make(chan tokenUse, 256)
	s.usage = ch
	go func() {
		for {
			select {
			case <-ctx.Done():
				return
			case u := <-ch:
				s.writeUse(u)
			}
		}
	}()
}

func (s *ServiceAuth) writeUse(u tokenUse) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := s.users.TouchServiceToken(ctx, u.id, u.at, u.ipHash); err != nil {
		s.log.Warn("service token: use not recorded",
			slog.String("token_id", u.id), slog.String("error", err.Error()))
	}
}

func (s *ServiceAuth) markUsed(u tokenUse) {
	if s.usage == nil {
		s.writeUse(u)
		return
	}
	select {
	case s.usage <- u:
	default:
		// The count is a convenience; the audit log is the record of
		// what a token did. Dropping one under a flood beats blocking
		// the call that is being counted.
		s.log.Warn("service token: use queue full, one use not counted",
			slog.String("token_id", u.id))
	}
}

// Caller reads the resolved token off a context, for the service gate.
func (s *ServiceAuth) Caller(ctx context.Context) (authpolicy.ServiceCaller, bool) {
	c := ServiceCallerFromContext(ctx)
	if c == nil {
		return authpolicy.ServiceCaller{}, false
	}
	return authpolicy.ServiceCaller{ID: c.ID, Scopes: c.Scopes}, true
}

// Allow spends one call from a token's budget, and one export as well
// when that is what the call is. For the service gate.
func (s *ServiceAuth) Allow(tokenID, procedure string) (bool, time.Duration) {
	if ok, retry := s.calls.Allow(tokenID); !ok {
		return false, retry
	}
	if procedure == careerv1connect.PmDataServiceExportPmDatasetProcedure {
		if ok, retry := s.exports.Allow(tokenID); !ok {
			return false, retry
		}
	}
	return true, 0
}

// Resolve authenticates the bearer token on a request. It is the auth
// interceptor's authpolicy.ServiceResolveFunc.
//
// The order is the specification's: read the header, look the id up,
// compare the secret's hash in constant time, then check revoked and
// expired. Every failure returns errServiceToken, and counts against
// the address it came from.
func (s *ServiceAuth) Resolve(ctx context.Context, header http.Header, peerAddr string) (context.Context, error) {
	addr := clientIPFromHeader(header, peerAddr)

	// Before anything else, and before any lookup.
	if out, retry := s.failures.Exhausted(addr); out {
		return ctx, connect.NewError(connect.CodeResourceExhausted, fmt.Errorf(
			"too many failed attempts from this address; try again in %d seconds",
			int(retry.Seconds())+1))
	}

	fail := func(tokenID, reason string) (context.Context, error) {
		s.failures.Allow(addr)
		if s.events != nil {
			s.events.Emit(ctx, events.Event{
				Name:       "pmd.auth_failed",
				Device:     events.DeviceClass(header.Get("User-Agent")),
				ClientAddr: addr,
				Props:      map[string]any{"token_id": tokenID, "reason": reason},
			})
		}
		return ctx, errServiceToken()
	}

	// The header is the only place a token is read from.
	raw, ok := servicetoken.FromAuthorization(header.Get("Authorization"))
	if !ok {
		return fail("", "missing")
	}
	id, secret, ok := servicetoken.Parse(raw)
	if !ok {
		return fail("", "malformed")
	}

	t, err := s.users.ServiceTokenByID(ctx, id)
	if errors.Is(err, users.ErrNotFound) {
		// Compare against something anyway, so an unknown id and a wrong
		// secret take the same time.
		servicetoken.Equal(secret, servicetoken.Hash(id))
		return fail(id, "unknown")
	}
	if err != nil {
		s.log.Error("service token lookup failed", slog.String("error", err.Error()))
		return ctx, connect.NewError(connect.CodeInternal, errors.New("token lookup failed"))
	}
	if !servicetoken.Equal(secret, t.SecretHash) {
		return fail(id, "wrong_secret")
	}
	now := s.now()
	switch t.State(now) {
	case "revoked":
		return fail(id, "revoked")
	case "expired":
		return fail(id, "expired")
	}

	s.markUsed(tokenUse{id: t.ID, at: now, ipHash: HashClientIP(addr)})
	return WithServiceCaller(ctx, &ServiceCaller{
		ID: t.ID, Name: t.Name, Scopes: t.Scopes, ExpiresAt: t.ExpiresAt,
	}), nil
}

// clientIPFromHeader is ClientIP for a caller that has headers and a
// peer address but no connect request: the auth interceptor, which
// resolves a token on both the unary and the streaming path.
func clientIPFromHeader(header http.Header, peerAddr string) string {
	if xri := strings.TrimSpace(header.Get("X-Real-IP")); xri != "" {
		return xri
	}
	if xff := header.Get("X-Forwarded-For"); xff != "" {
		if i := strings.Index(xff, ","); i > 0 {
			return strings.TrimSpace(xff[:i])
		}
		return strings.TrimSpace(xff)
	}
	if host, _, err := splitHostPort(peerAddr); err == nil {
		return host
	}
	return peerAddr
}
