package users

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/reh3376/career-site/services/api/internal/tenant"
)

// Scoped service tokens (migration 00083, ADR 0034). The shape of a
// token and the scope vocabulary are in internal/servicetoken; this is
// only where the rows live.
//
// There is no delete. A token is revoked, so the audit rows it left
// keep their actor.

// ErrServiceTokenRevoked is returned when revoking a token that already
// is, so the first revocation's reason and time are never overwritten.
var ErrServiceTokenRevoked = errors.New("service token is already revoked")

// ServiceToken is one row, with the names of the admins who made and
// revoked it joined in.
type ServiceToken struct {
	ID string
	// SecretHash is the SHA-256 of the secret. It never leaves the
	// server: the handler that authenticates reads it, nothing else.
	SecretHash    []byte
	Name          string
	Scopes        []string
	CreateReason  string
	CreatedByName string
	CreatedAt     time.Time
	ExpiresAt     time.Time
	LastUsedAt    *time.Time
	UseCount      int64
	RevokedAt     *time.Time
	RevokedByName string
	RevokeReason  string
}

// State is live, expired or revoked. Revoked wins: a revoked token that
// has also run out is still one the owner cut off.
func (t *ServiceToken) State(now time.Time) string {
	switch {
	case t.RevokedAt != nil:
		return "revoked"
	case !t.ExpiresAt.After(now):
		return "expired"
	}
	return "live"
}

// Live reports whether the token may still be used.
func (t *ServiceToken) Live(now time.Time) bool { return t.State(now) == "live" }

const serviceTokenCols = `
  st.id, st.secret_hash, st.name, st.scopes, st.create_reason,
  COALESCE(cu.name, ''), st.created_at, st.expires_at, st.last_used_at, st.use_count,
  st.revoked_at, COALESCE(ru.name, ''), st.revoke_reason`

const serviceTokenFrom = `
  FROM service_tokens st
  LEFT JOIN users cu ON cu.id = st.created_by
  LEFT JOIN users ru ON ru.id = st.revoked_by`

func scanServiceToken(row pgx.Row) (*ServiceToken, error) {
	var t ServiceToken
	if err := row.Scan(&t.ID, &t.SecretHash, &t.Name, &t.Scopes, &t.CreateReason,
		&t.CreatedByName, &t.CreatedAt, &t.ExpiresAt, &t.LastUsedAt, &t.UseCount,
		&t.RevokedAt, &t.RevokedByName, &t.RevokeReason); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("scan service token: %w", err)
	}
	return &t, nil
}

// CreateServiceToken stores a new token. The caller made the id and the
// hash (servicetoken.New) and has the only copy of the secret.
func (r *Repo) CreateServiceToken(
	ctx context.Context,
	id string, secretHash []byte,
	name string, scopes []string, reason string,
	createdBy int64, ttl time.Duration,
) (*ServiceToken, error) {
	if _, err := r.pool.Exec(ctx, `
    INSERT INTO service_tokens (id, tenant_id, secret_hash, name, scopes, create_reason, created_by, expires_at)
    VALUES ($1, $2, $3, $4, $5, $6, $7, now() + $8::interval)`,
		id, tenant.FromContext(ctx).Int64(), secretHash, name, scopes, reason, createdBy, ttl.String()); err != nil {
		return nil, fmt.Errorf("create service token: %w", err)
	}
	return r.ServiceTokenByID(ctx, id)
}

// ServiceTokenByID reads one token, or ErrNotFound.
func (r *Repo) ServiceTokenByID(ctx context.Context, id string) (*ServiceToken, error) {
	return scanServiceToken(r.pool.QueryRow(ctx,
		`SELECT `+serviceTokenCols+serviceTokenFrom+` WHERE st.id = $1`, id))
}

// ListServiceTokens returns every token, newest first.
func (r *Repo) ListServiceTokens(ctx context.Context) ([]ServiceToken, error) {
	rows, err := r.pool.Query(ctx,
		`SELECT `+serviceTokenCols+serviceTokenFrom+`
     WHERE st.tenant_id = $1 ORDER BY st.created_at DESC, st.id`, tenant.FromContext(ctx).Int64())
	if err != nil {
		return nil, fmt.Errorf("list service tokens: %w", err)
	}
	defer rows.Close()
	var out []ServiceToken
	for rows.Next() {
		t, err := scanServiceToken(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *t)
	}
	return out, rows.Err()
}

// RevokeServiceToken cuts a token off. It takes effect on the next
// request: nothing caches a token, every call reads this row.
func (r *Repo) RevokeServiceToken(ctx context.Context, id string, by int64, reason string) (*ServiceToken, error) {
	tag, err := r.pool.Exec(ctx, `
    UPDATE service_tokens
       SET revoked_at = now(), revoked_by = $2, revoke_reason = $3
     WHERE id = $1 AND revoked_at IS NULL`, id, by, reason)
	if err != nil {
		return nil, fmt.Errorf("revoke service token: %w", err)
	}
	t, err := r.ServiceTokenByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if tag.RowsAffected() == 0 {
		return t, ErrServiceTokenRevoked
	}
	return t, nil
}

// TouchServiceToken records that a token was used: when, from where
// (hashed), and once more.
func (r *Repo) TouchServiceToken(ctx context.Context, id string, at time.Time, ipHash []byte) error {
	if _, err := r.pool.Exec(ctx, `
    UPDATE service_tokens
       SET last_used_at = GREATEST(COALESCE(last_used_at, $2), $2),
           last_used_ip_hash = $3,
           use_count = use_count + 1
     WHERE id = $1`, id, at, ipHash); err != nil {
		return fmt.Errorf("touch service token: %w", err)
	}
	return nil
}
