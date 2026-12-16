-- +goose Up
-- +goose StatementBegin

-- Scoped service tokens and what the PM data API reads (FSD §5.18,
-- ADR 0034).
--
-- A service token is how a program with no browser reads the PM
-- workflow review's data: it cannot solve a bot check, receive email or
-- hold a session, and it should not hold the admin role to read five
-- datasets. A token is `cst_<id>_<secret>`. The id is public and is
-- this table's key; the secret is 32 random bytes and only its SHA-256
-- is kept, which is enough because the secret has full entropy.
--
-- Rows are never deleted. A token is revoked, so every audit row it
-- left keeps its actor.

CREATE TABLE IF NOT EXISTS service_tokens (
  id                text        PRIMARY KEY,
  tenant_id         bigint      NOT NULL DEFAULT 1 REFERENCES tenants(id),
  secret_hash       bytea       NOT NULL,
  name              text        NOT NULL,
  -- Closed vocabulary, the same list as internal/servicetoken. A token
  -- without the curated scope could call nothing, so it is required.
  scopes            text[]      NOT NULL,
  -- Why it was made, in the owner's words.
  create_reason     text        NOT NULL DEFAULT '',
  created_by        bigint      REFERENCES users(id) ON DELETE SET NULL,
  created_at        timestamptz NOT NULL DEFAULT now(),
  expires_at        timestamptz NOT NULL,
  last_used_at      timestamptz,
  -- Hashed as audit_log.ip_hash is.
  last_used_ip_hash bytea,
  use_count         bigint      NOT NULL DEFAULT 0,
  revoked_at        timestamptz,
  revoked_by        bigint      REFERENCES users(id) ON DELETE SET NULL,
  revoke_reason     text        NOT NULL DEFAULT '',

  CONSTRAINT service_tokens_id_ck CHECK (id ~ '^[a-z2-7]{12}$'),
  CONSTRAINT service_tokens_hash_ck CHECK (octet_length(secret_hash) = 32),
  CONSTRAINT service_tokens_name_ck CHECK (name <> '' AND char_length(name) <= 80),
  CONSTRAINT service_tokens_scopes_ck CHECK (
    scopes @> ARRAY['pmw.read.curated']
    AND scopes <@ ARRAY['pmw.read.curated', 'pmw.read.usable', 'pmw.read.test']
  ),
  -- At most a year, with a day's slack for the clock between the
  -- handler's now() and this row's.
  CONSTRAINT service_tokens_expiry_ck CHECK (
    expires_at > created_at AND expires_at <= created_at + interval '366 days'
  )
);

CREATE INDEX IF NOT EXISTS idx_service_tokens_created
  ON service_tokens (tenant_id, created_at DESC);

COMMENT ON TABLE service_tokens IS
  'Scoped bearer tokens for programs that read the PM data API. Only the SHA-256 of the secret is stored. Revoked, never deleted.';

-- The actor of an audit row is a person or a token, never both.
ALTER TABLE audit_log
  ADD COLUMN IF NOT EXISTS actor_service_token text REFERENCES service_tokens(id) ON DELETE SET NULL;

CREATE INDEX IF NOT EXISTS audit_log_service_token_idx
  ON audit_log (actor_service_token, occurred_at DESC)
  WHERE actor_service_token IS NOT NULL;

-- When a response last changed. A judgement and a move between the real
-- and test lanes both move pmw_respondents.updated_at (its trigger), and
-- nothing else about a stored response ever changes, so this one column
-- is what a caller pages on and asks "what changed since" with. Added
-- at the end, which is the only place CREATE OR REPLACE VIEW allows and
-- leaves the five views built on this one untouched.
CREATE OR REPLACE VIEW v_pmw_respondents AS
SELECT
  r.public_id                         AS user_id,
  r.submitted_at,
  r.form_version,
  r.consent_version,
  r.seconds_to_complete,
  r.is_synthetic,
  r.review_status,
  r.review_reason,
  r.reviewed_at,
  (NOT r.is_synthetic AND r.review_status <> 'excluded')                AS usable,
  (NOT r.is_synthetic AND r.review_status = 'accepted')                 AS curated,
  CASE WHEN r.role = 'Other' AND r.role_other <> ''
       THEN 'Other: ' || r.role_other ELSE r.role END                   AS role,
  r.firm_size,
  r.years_pm,
  r.active_jobs,
  r.job_size,
  r.job_types,
  r.support,
  r.time_split_other,
  r.notes,
  (SELECT count(*) FROM pmw_task_answers t WHERE t.respondent_id = r.id)  AS answered_tasks,
  (SELECT count(*) FROM pmw_task_answers t WHERE t.respondent_id = r.id AND t.is_added) AS added_tasks,
  (SELECT count(*) FROM pmw_tool_answers t WHERE t.respondent_id = r.id AND t.uses = 'yes') AS tools_used,
  (SELECT coalesce(sum(s.percent), 0) FROM pmw_time_split s WHERE s.respondent_id = r.id) AS time_split_total,
  r.updated_at
FROM pmw_respondents r;

-- The ids a caller holding copies must drop (owner's decision B,
-- 2026-12-15): a response withdrawn at the respondent's request, and a
-- response that was once readable at a scope and no longer is, such as
-- one accepted and later excluded for identifying content.
--
-- It carries an id and a time and nothing else: no note, no person, no
-- answer. The three left_* columns say which scope the id left, so a
-- caller is told only about ids it could once have read.
--
-- A withdrawn response leaves every scope: its history goes with it, so
-- which scopes it was in is not known, and the tombstone is reported to
-- all. For a response still stored, "once readable" is read from its
-- history:
--   curated  it was accepted at some point
--   usable   it was a real response at some point (it is one now, or it
--            was marked as a test run, which only a real response is)
--   test     it was a test run at some point
CREATE VIEW v_pmw_removals AS
SELECT
  w.public_id    AS user_id,
  w.withdrawn_at AS removed_at,
  'withdrawn'::text AS reason,
  true AS left_curated,
  true AS left_usable,
  true AS left_test
FROM pmw_withdrawals w
UNION ALL
SELECT
  r.public_id,
  r.updated_at,
  'out_of_scope'::text,
  (EXISTS (SELECT 1 FROM pmw_review_events e WHERE e.respondent_id = r.id AND e.status = 'accepted')
     AND NOT (NOT r.is_synthetic AND r.review_status = 'accepted')),
  ((NOT r.is_synthetic OR EXISTS (SELECT 1 FROM pmw_review_events e WHERE e.respondent_id = r.id AND e.kind = 'test'))
     AND NOT (NOT r.is_synthetic AND r.review_status <> 'excluded')),
  ((r.is_synthetic OR EXISTS (SELECT 1 FROM pmw_review_events e WHERE e.respondent_id = r.id AND e.kind = 'real'))
     AND NOT (r.is_synthetic AND r.review_status <> 'excluded'))
FROM pmw_respondents r;

COMMENT ON VIEW v_pmw_removals IS
  'Ids a holder of copies must drop: withdrawn responses, and responses that left a scope they were once readable at. An id and a time only.';

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin

DROP VIEW IF EXISTS v_pmw_removals;

-- A column cannot be taken off a view in place, and five views are
-- built on this one, so they go and come back as 00080 made them.
DROP VIEW IF EXISTS v_pmw_answers;
DROP VIEW IF EXISTS v_pmw_open_answers;
DROP VIEW IF EXISTS v_pmw_time_split;
DROP VIEW IF EXISTS v_pmw_tools;
DROP VIEW IF EXISTS v_pmw_tasks;
DROP VIEW IF EXISTS v_pmw_respondents;

CREATE VIEW v_pmw_respondents AS
SELECT
  r.public_id                         AS user_id,
  r.submitted_at,
  r.form_version,
  r.consent_version,
  r.seconds_to_complete,
  r.is_synthetic,
  r.review_status,
  r.review_reason,
  r.reviewed_at,
  (NOT r.is_synthetic AND r.review_status <> 'excluded')                AS usable,
  (NOT r.is_synthetic AND r.review_status = 'accepted')                 AS curated,
  CASE WHEN r.role = 'Other' AND r.role_other <> ''
       THEN 'Other: ' || r.role_other ELSE r.role END                   AS role,
  r.firm_size,
  r.years_pm,
  r.active_jobs,
  r.job_size,
  r.job_types,
  r.support,
  r.time_split_other,
  r.notes,
  (SELECT count(*) FROM pmw_task_answers t WHERE t.respondent_id = r.id)  AS answered_tasks,
  (SELECT count(*) FROM pmw_task_answers t WHERE t.respondent_id = r.id AND t.is_added) AS added_tasks,
  (SELECT count(*) FROM pmw_tool_answers t WHERE t.respondent_id = r.id AND t.uses = 'yes') AS tools_used,
  (SELECT coalesce(sum(s.percent), 0) FROM pmw_time_split s WHERE s.respondent_id = r.id) AS time_split_total
FROM pmw_respondents r;

CREATE VIEW v_pmw_tasks AS
SELECT
  v.user_id, v.submitted_at, v.form_version, v.is_synthetic, v.review_status, v.usable, v.curated, v.role, v.firm_size,
  t.section_id, t.task_group, t.task_id, t.task_text, t.is_added, t.position,
  t.kcr, t.frequency, t.hours::float8 AS hours, t.hours_unit, t.tools, t.pain, t.note
FROM pmw_task_answers t
JOIN pmw_respondents r ON r.id = t.respondent_id
JOIN v_pmw_respondents v ON v.user_id = r.public_id;

CREATE VIEW v_pmw_tools AS
SELECT
  v.user_id, v.submitted_at, v.form_version, v.is_synthetic, v.review_status, v.usable, v.curated, v.role, v.firm_size,
  t.tool_id, t.tool_name, t.is_added, t.position, t.uses, t.product, t.used_for, t.hours::float8 AS hours, t.frustration
FROM pmw_tool_answers t
JOIN pmw_respondents r ON r.id = t.respondent_id
JOIN v_pmw_respondents v ON v.user_id = r.public_id;

CREATE VIEW v_pmw_time_split AS
SELECT
  v.user_id, v.submitted_at, v.form_version, v.is_synthetic, v.review_status, v.usable, v.curated, v.role, v.firm_size,
  s.split_id, s.activity, s.position, s.percent
FROM pmw_time_split s
JOIN pmw_respondents r ON r.id = s.respondent_id
JOIN v_pmw_respondents v ON v.user_id = r.public_id;

CREATE VIEW v_pmw_open_answers AS
SELECT
  v.user_id, v.submitted_at, v.form_version, v.is_synthetic, v.review_status, v.usable, v.curated, v.role, v.firm_size,
  o.question_id, o.question_text, o.position, o.answer
FROM pmw_open_answers o
JOIN pmw_respondents r ON r.id = o.respondent_id
JOIN v_pmw_respondents v ON v.user_id = r.public_id;

-- +goose StatementEnd
-- v_pmw_answers is long; it is recreated below from 00080, unchanged.
-- +goose StatementBegin
CREATE VIEW v_pmw_answers AS
SELECT
  v.user_id, v.submitted_at, v.form_version, v.is_synthetic, v.review_status, v.usable, v.curated, v.role, v.firm_size,
  'profile'::text AS part, 0 AS part_order, NULL::text AS section_id, NULL::text AS item_group,
  p.item_id, p.item_text, false AS is_added, p.position,
  NULL::text AS kcr, NULL::text AS frequency, NULL::float8 AS hours, NULL::text AS hours_unit, NULL::text AS tools,
  NULL::smallint AS pain, NULL::text AS note,
  NULL::text AS uses, NULL::text AS product, NULL::text AS used_for, NULL::text AS frustration,
  NULL::int AS percent, p.answer
FROM v_pmw_respondents v
CROSS JOIN LATERAL (VALUES
  ('role',             'Your role',               1, v.role),
  ('firm_size',        'Firm size (people)',      2, v.firm_size),
  ('years_pm',         'Years as a PM',           3, v.years_pm),
  ('job_size',         'Typical job size',        4, v.job_size),
  ('active_jobs',      'Active jobs right now',   5, coalesce(v.active_jobs::text, '')),
  ('job_types',        'Typical job types',       6, v.job_types),
  ('support',          'Who supports you',        7, v.support),
  ('time_split_other', 'Other time, described',   8, v.time_split_other),
  ('notes',            'Anything else?',          9, v.notes)
) AS p(item_id, item_text, position, answer)
WHERE p.answer <> ''
UNION ALL
SELECT
  t.user_id, t.submitted_at, t.form_version, t.is_synthetic, t.review_status, t.usable, t.curated, t.role, t.firm_size,
  'task', 1, t.section_id, t.task_group, t.task_id, t.task_text, t.is_added, t.position,
  t.kcr, t.frequency, t.hours, t.hours_unit, t.tools, t.pain, t.note,
  NULL, NULL, NULL, NULL, NULL, NULL
FROM v_pmw_tasks t
UNION ALL
SELECT
  t.user_id, t.submitted_at, t.form_version, t.is_synthetic, t.review_status, t.usable, t.curated, t.role, t.firm_size,
  'tool', 2, NULL, NULL, t.tool_id, t.tool_name, t.is_added, t.position,
  NULL, NULL, t.hours, NULL, NULL, NULL, NULL,
  t.uses, t.product, t.used_for, t.frustration, NULL, NULL
FROM v_pmw_tools t
UNION ALL
SELECT
  s.user_id, s.submitted_at, s.form_version, s.is_synthetic, s.review_status, s.usable, s.curated, s.role, s.firm_size,
  'time_split', 3, NULL, NULL, s.split_id, s.activity, false, s.position,
  NULL, NULL, NULL, NULL, NULL, NULL, NULL,
  NULL, NULL, NULL, NULL, s.percent, NULL
FROM v_pmw_time_split s
UNION ALL
SELECT
  o.user_id, o.submitted_at, o.form_version, o.is_synthetic, o.review_status, o.usable, o.curated, o.role, o.firm_size,
  'open_question', 4, NULL, NULL, o.question_id, o.question_text, false, o.position,
  NULL, NULL, NULL, NULL, NULL, NULL, NULL,
  NULL, NULL, NULL, NULL, NULL, o.answer
FROM v_pmw_open_answers o;
-- +goose StatementEnd

-- +goose StatementBegin

DROP INDEX IF EXISTS audit_log_service_token_idx;
ALTER TABLE audit_log DROP COLUMN IF EXISTS actor_service_token;
DROP TABLE IF EXISTS service_tokens;

-- +goose StatementEnd
