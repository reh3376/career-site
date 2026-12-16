package handlers

import (
	"context"
	"errors"
	"log/slog"
	"math"
	"slices"
	"strings"
	"time"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/types/known/timestamppb"

	v1 "github.com/reh3376/career-site/services/api/gen/career/v1"
	"github.com/reh3376/career-site/services/api/internal/servicetoken"
	"github.com/reh3376/career-site/services/api/internal/users"
)

// The service-token surface, /admin/service-tokens (FR-PMD-09 to 11,
// ADR 0034). Authentication with a token is in service_auth.go.

// The lifetimes a token may be given, in days. 90 is the default, and
// a year is the most the table allows.
var serviceTokenDays = []int32{30, 90, 365}

const serviceTokenDefaultDays = 90

// SetServiceAPIEnabled tells the admin page whether the PM data API
// answers on this server, so the page can say so beside the tokens.
func (a *Admin) SetServiceAPIEnabled(v bool) { a.serviceAPIEnabled = v }

// CreateServiceToken makes a token and returns it once.
func (a *Admin) CreateServiceToken(
	ctx context.Context,
	req *connect.Request[v1.CreateServiceTokenRequest],
) (*connect.Response[v1.CreateServiceTokenResponse], error) {
	caller, err := RequireCaller(ctx)
	if err != nil {
		return nil, err
	}
	m := req.Msg
	name := strings.TrimSpace(m.GetName())
	if name == "" || len([]rune(name)) > 80 {
		return nil, connect.NewError(connect.CodeInvalidArgument,
			errors.New("give the token a name of 1 to 80 characters"))
	}
	reason := strings.TrimSpace(m.GetReason())
	if len(reason) > 1000 {
		return nil, connect.NewError(connect.CodeInvalidArgument, errors.New("the reason is too long"))
	}
	days := m.GetExpiresInDays()
	if days == 0 {
		days = serviceTokenDefaultDays
	}
	if !slices.Contains(serviceTokenDays, days) {
		return nil, connect.NewError(connect.CodeInvalidArgument,
			errors.New("a token lasts 30, 90 or 365 days"))
	}
	// The vocabulary's own order, each scope once, whatever order and
	// however often the request named them.
	var scopes []string
	for _, s := range m.GetScopes() {
		if !servicetoken.ValidScope(s) {
			return nil, connect.NewError(connect.CodeInvalidArgument,
				errors.New("unknown scope: "+truncateForError(s)))
		}
	}
	for _, s := range servicetoken.Scopes {
		if slices.Contains(m.GetScopes(), s) {
			scopes = append(scopes, s)
		}
	}
	// Every method needs the curated scope, so a token without it could
	// call nothing. Refused here, with the reason, and by the table.
	if !slices.Contains(scopes, servicetoken.ScopeCurated) {
		return nil, connect.NewError(connect.CodeInvalidArgument,
			errors.New("a token needs the scope "+servicetoken.ScopeCurated+": no method can be called without it"))
	}

	id, plaintext, hash, err := servicetoken.New()
	if err != nil {
		a.log.Error("service token generation failed", slog.String("error", err.Error()))
		return nil, connect.NewError(connect.CodeInternal, errors.New("could not create a token"))
	}
	t, err := a.users.CreateServiceToken(ctx, id, hash, name, scopes, reason, caller.ID,
		time.Duration(days)*24*time.Hour)
	if err != nil {
		a.log.Error("CreateServiceToken failed", slog.String("error", err.Error()))
		return nil, connect.NewError(connect.CodeInternal, errors.New("could not create a token"))
	}
	a.events.Emit(ctx, requestEvent(req, "service_token.created", caller.ID, map[string]any{
		"token_id": t.ID, "scopes": strings.Join(scopes, " "), "expires_in_days": days,
	}))
	// The token is in the response and nowhere else: not in this log
	// line, and not in the audit row, which records the request, and
	// the request has no secret in it.
	a.log.Info("service token created", slog.String("token_id", t.ID), slog.Int64("by", caller.ID))
	return connect.NewResponse(&v1.CreateServiceTokenResponse{
		Token:     serviceTokenToProto(t, time.Now()),
		Plaintext: plaintext,
	}), nil
}

// ListServiceTokens returns every token by state.
func (a *Admin) ListServiceTokens(
	ctx context.Context,
	_ *connect.Request[v1.ListServiceTokensRequest],
) (*connect.Response[v1.ListServiceTokensResponse], error) {
	rows, err := a.users.ListServiceTokens(ctx)
	if err != nil {
		a.log.Error("ListServiceTokens failed", slog.String("error", err.Error()))
		return nil, connect.NewError(connect.CodeInternal, errors.New("list failed"))
	}
	now := time.Now()
	out := &v1.ListServiceTokensResponse{ApiEnabled: a.serviceAPIEnabled}
	for i := range rows {
		out.Tokens = append(out.Tokens, serviceTokenToProto(&rows[i], now))
	}
	return connect.NewResponse(out), nil
}

// RevokeServiceToken cuts a token off from the next request on.
func (a *Admin) RevokeServiceToken(
	ctx context.Context,
	req *connect.Request[v1.RevokeServiceTokenRequest],
) (*connect.Response[v1.RevokeServiceTokenResponse], error) {
	caller, err := RequireCaller(ctx)
	if err != nil {
		return nil, err
	}
	id := strings.TrimSpace(req.Msg.GetTokenId())
	if !servicetoken.ValidID(id) {
		return nil, connect.NewError(connect.CodeInvalidArgument, errors.New("invalid token id"))
	}
	reason := strings.TrimSpace(req.Msg.GetReason())
	if len(reason) > 1000 {
		return nil, connect.NewError(connect.CodeInvalidArgument, errors.New("the reason is too long"))
	}
	t, err := a.users.RevokeServiceToken(ctx, id, caller.ID, reason)
	switch {
	case errors.Is(err, users.ErrNotFound):
		return nil, connect.NewError(connect.CodeNotFound, errors.New("no such token"))
	case errors.Is(err, users.ErrServiceTokenRevoked):
		return nil, connect.NewError(connect.CodeFailedPrecondition, errors.New("that token is already revoked"))
	case err != nil:
		a.log.Error("RevokeServiceToken failed", slog.String("error", err.Error()))
		return nil, connect.NewError(connect.CodeInternal, errors.New("revoke failed"))
	}
	a.events.Emit(ctx, requestEvent(req, "service_token.revoked", caller.ID, map[string]any{"token_id": t.ID}))
	a.log.Info("service token revoked", slog.String("token_id", t.ID), slog.Int64("by", caller.ID))
	return connect.NewResponse(&v1.RevokeServiceTokenResponse{Token: serviceTokenToProto(t, time.Now())}), nil
}

// GetServiceTokenUsage returns one token's last hundred calls.
func (a *Admin) GetServiceTokenUsage(
	ctx context.Context,
	req *connect.Request[v1.GetServiceTokenUsageRequest],
) (*connect.Response[v1.GetServiceTokenUsageResponse], error) {
	id := strings.TrimSpace(req.Msg.GetTokenId())
	if !servicetoken.ValidID(id) {
		return nil, connect.NewError(connect.CodeInvalidArgument, errors.New("invalid token id"))
	}
	t, err := a.users.ServiceTokenByID(ctx, id)
	if errors.Is(err, users.ErrNotFound) {
		return nil, connect.NewError(connect.CodeNotFound, errors.New("no such token"))
	}
	if err != nil {
		a.log.Error("GetServiceTokenUsage failed", slog.String("error", err.Error()))
		return nil, connect.NewError(connect.CodeInternal, errors.New("lookup failed"))
	}
	rows, _, err := a.users.ListAuditEntries(ctx, users.AuditQuery{ServiceTokenID: id, Limit: 100})
	if err != nil {
		a.log.Error("GetServiceTokenUsage audit read failed", slog.String("error", err.Error()))
		return nil, connect.NewError(connect.CodeInternal, errors.New("lookup failed"))
	}
	out := &v1.GetServiceTokenUsageResponse{Token: serviceTokenToProto(t, time.Now())}
	for _, r := range rows {
		out.Entries = append(out.Entries, auditEntryToProto(r))
	}
	return connect.NewResponse(out), nil
}

func serviceTokenToProto(t *users.ServiceToken, now time.Time) *v1.ServiceToken {
	out := &v1.ServiceToken{
		Id:           t.ID,
		Name:         t.Name,
		Scopes:       t.Scopes,
		State:        t.State(now),
		CreatedAt:    timestamppb.New(t.CreatedAt.UTC()),
		CreatedBy:    t.CreatedByName,
		CreateReason: t.CreateReason,
		ExpiresAt:    timestamppb.New(t.ExpiresAt.UTC()),
		UseCount:     int32(min(t.UseCount, math.MaxInt32)),
		RevokedBy:    t.RevokedByName,
		RevokeReason: t.RevokeReason,
	}
	if t.LastUsedAt != nil {
		out.LastUsedAt = timestamppb.New(t.LastUsedAt.UTC())
	}
	if t.RevokedAt != nil {
		out.RevokedAt = timestamppb.New(t.RevokedAt.UTC())
	}
	if out.State == "live" {
		// Whole days left, rounded up, so a token with an hour to go
		// reads as 1 and not as already gone.
		out.DaysToExpiry = int32(math.Ceil(t.ExpiresAt.Sub(now).Hours() / 24))
	}
	return out
}

// truncateForError keeps a caller's text in an error message short.
func truncateForError(s string) string {
	if len(s) > 64 {
		return s[:64] + "…"
	}
	return s
}
