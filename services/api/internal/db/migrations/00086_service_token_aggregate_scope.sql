-- +goose Up
-- +goose StatementBegin

-- pmw.read.aggregate (FSD §5.18, FR-PMD-21, ADR 0037): the scope that
-- reads summaries of the PM workflow review and never a row. It is the
-- one scope a token may hold without pmw.read.curated, so the rule the
-- table holds changes shape: until now every token held curated; from
-- here a token holds curated, with whatever widens it, or aggregate and
-- nothing else. internal/servicetoken.Grantable is the same rule in the
-- handler, where it can give its reason.
--
-- Aggregate beside curated is allowed and adds nothing: a token that
-- reads rows can already ask for a summary of them.
ALTER TABLE service_tokens DROP CONSTRAINT IF EXISTS service_tokens_scopes_ck;
ALTER TABLE service_tokens
  ADD CONSTRAINT service_tokens_scopes_ck CHECK (
    scopes <@ ARRAY['pmw.read.curated', 'pmw.read.usable', 'pmw.read.test', 'pmw.read.company', 'pmw.read.aggregate']
    AND (
      scopes @> ARRAY['pmw.read.curated']
      OR scopes = ARRAY['pmw.read.aggregate']
    )
  );

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin

-- A token that reads summaries only has no place under the older rule,
-- which wants curated on every token. Handing it curated would hand it
-- rows it was made not to read. So it is revoked first, and only then
-- given the scope the older constraint insists on: a revoked token
-- reads nothing, whatever its row says.
UPDATE service_tokens
   SET revoke_reason = CASE WHEN revoked_at IS NULL
                            THEN 'migration 00086 undone: the summaries-only scope no longer exists'
                            ELSE revoke_reason END,
       revoked_at = COALESCE(revoked_at, now()),
       scopes = ARRAY['pmw.read.curated']
 WHERE NOT scopes @> ARRAY['pmw.read.curated'];
UPDATE service_tokens SET scopes = array_remove(scopes, 'pmw.read.aggregate')
 WHERE scopes @> ARRAY['pmw.read.aggregate'];
ALTER TABLE service_tokens DROP CONSTRAINT IF EXISTS service_tokens_scopes_ck;
ALTER TABLE service_tokens
  ADD CONSTRAINT service_tokens_scopes_ck CHECK (
    scopes @> ARRAY['pmw.read.curated']
    AND scopes <@ ARRAY['pmw.read.curated', 'pmw.read.usable', 'pmw.read.test', 'pmw.read.company']
  );

-- +goose StatementEnd
