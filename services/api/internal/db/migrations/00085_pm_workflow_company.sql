-- +goose Up
-- +goose StatementBegin

-- The company question (FSD FR-PMW-20 and 21, FR-PMD-17; owner's decisions
-- of 2026-12-16).
--
-- Every respondent names the company they work for, so responses can be
-- told apart and grouped by company. The name is kept twice: company is
-- what was given, cleaned of stray spacing and typographic marks, and
-- company_key is the grouping key the api works out by one fixed rule
-- (pmworkflow.CompanyKey): lower-case words of letters and digits joined
-- by hyphens, with accents, a leading "the" and trailing legal forms
-- removed. "Northfield Builders Co., Inc." and "northfield builders" are
-- one key.
--
-- Both are empty on a response to a form version before the question
-- existed, and only together. The api is what requires an answer, since
-- a rule about form versions does not belong in a CHECK; what is checked
-- here is the shape, so nothing that reads company_key has to wonder
-- what it might contain.
ALTER TABLE pmw_respondents
  ADD COLUMN IF NOT EXISTS company     text NOT NULL DEFAULT '',
  ADD COLUMN IF NOT EXISTS company_key text NOT NULL DEFAULT '';

ALTER TABLE pmw_respondents
  DROP CONSTRAINT IF EXISTS pmw_respondents_company_ck,
  DROP CONSTRAINT IF EXISTS pmw_respondents_company_key_ck,
  DROP CONSTRAINT IF EXISTS pmw_respondents_company_pair_ck;
ALTER TABLE pmw_respondents
  ADD CONSTRAINT pmw_respondents_company_ck
    CHECK (char_length(company) <= 80 AND company = btrim(company)),
  ADD CONSTRAINT pmw_respondents_company_key_ck
    CHECK (company_key ~ '^([a-z0-9]+(-[a-z0-9]+)*)?$' AND char_length(company_key) <= 200),
  ADD CONSTRAINT pmw_respondents_company_pair_ck
    CHECK ((company = '') = (company_key = ''));

CREATE INDEX IF NOT EXISTS idx_pmw_respondents_company_key
  ON pmw_respondents (company_key) WHERE company_key <> '';

COMMENT ON COLUMN pmw_respondents.company IS
  'The company the respondent works for, as given and cleaned. Empty before form version pmw-2026-12-16.4.';
COMMENT ON COLUMN pmw_respondents.company_key IS
  'Grouping key for company, worked out by the api (pmworkflow.CompanyKey). Group and filter by this, not by company.';

-- The owner can correct a company in the console, to join two spellings
-- the rule keeps apart or to fix a typo. The change is kept in the
-- response's history like a judgement or a test mark; status and reason
-- on such a row are the verdict the response already had.
ALTER TABLE pmw_review_events DROP CONSTRAINT IF EXISTS pmw_review_events_kind_ck;
ALTER TABLE pmw_review_events
  ADD CONSTRAINT pmw_review_events_kind_ck CHECK (kind IN ('review', 'test', 'real', 'company'));

COMMENT ON COLUMN pmw_review_events.kind IS
  'review: a curation judgement. test or real: the response was marked as a test run, or as a real response. company: its company was corrected.';


-- The company group: an id for "the same firm" that is not the firm
-- (FR-PMD-17, ADR 0035). The owner's decision of 2026-12-16: a program
-- reading the data may group respondents by company and may not learn
-- which company, unless its token holds pmw.read.company. So every
-- response with a company carries an id its company's other responses
-- share. Three rules keep the id from saying more than that.
--
-- It is random, not a hash of the key: a hash of a firm's name can be
-- worked out by anyone who guesses the name.
--
-- Test runs have groups of their own. Anyone with the test link can
-- submit a test run under any company name; if it shared a group with
-- the real responses, a holder of the test scope could name a company,
-- read its group and find the real respondents in it.
--
-- It lives on the response and nowhere else. A table of keys and ids
-- would keep a company's key after its last response was withdrawn,
-- and a sole trader's company is their own name. Here the id goes when
-- the last response naming the company goes; if the company is named
-- again it gets a new one.
ALTER TABLE pmw_respondents
  ADD COLUMN IF NOT EXISTS company_group text;

COMMENT ON COLUMN pmw_respondents.company_group IS
  'Opaque id shared by the responses of one company_key, real and test apart (FR-PMD-17). Set by trigger; random, never worked out from the key. NULL exactly when company_key is empty.';

CREATE INDEX IF NOT EXISTS idx_pmw_respondents_company_group
  ON pmw_respondents (company_group) WHERE company_group IS NOT NULL;
-- +goose StatementEnd

-- +goose StatementBegin
-- The group of a response, whichever path stores it: a submission, the
-- owner's correction of a company, or a response marked as a test run
-- or back. The id is the one its company's other responses carry, in
-- the same tenant and on the same side of real and test, or a new one.
--
-- The lock makes two first responses from one company take turns, so
-- they cannot each draw an id. It relies on READ COMMITTED, the
-- database's default and what the api uses: the second sees the first
-- once the first has committed.
CREATE OR REPLACE FUNCTION pmw_set_company_group() RETURNS trigger AS $$
DECLARE
  shared text;
BEGIN
  IF NEW.company_key = '' THEN
    NEW.company_group := NULL;
    RETURN NEW;
  END IF;
  -- Nothing that decides the group changed: it keeps the one it has.
  IF TG_OP = 'UPDATE' AND OLD.company_group IS NOT NULL
     AND OLD.tenant_id = NEW.tenant_id AND OLD.is_synthetic = NEW.is_synthetic
     AND OLD.company_key = NEW.company_key THEN
    NEW.company_group := OLD.company_group;
    RETURN NEW;
  END IF;

  PERFORM pg_advisory_xact_lock(hashtextextended(
    'pmw_company_group:' || NEW.tenant_id || ':' || NEW.is_synthetic || ':' || NEW.company_key, 0));

  SELECT r.company_group INTO shared
    FROM pmw_respondents r
   WHERE r.tenant_id = NEW.tenant_id AND r.is_synthetic = NEW.is_synthetic
     AND r.company_key = NEW.company_key AND r.id <> NEW.id
     AND r.company_group IS NOT NULL
   LIMIT 1;
  IF shared IS NULL THEN
    -- The first twelve hex digits of a random uuid are all random. An id
    -- already in use is drawn again.
    LOOP
      shared := 'cg_' || substr(replace(gen_random_uuid()::text, '-', ''), 1, 12);
      EXIT WHEN NOT EXISTS (SELECT 1 FROM pmw_respondents r WHERE r.company_group = shared);
    END LOOP;
  END IF;
  NEW.company_group := shared;
  RETURN NEW;
END;
$$ LANGUAGE plpgsql;
-- +goose StatementEnd

-- +goose StatementBegin
-- company_group is in the list so that a direct write to it is replaced
-- by the trigger's own answer: nothing sets a group by hand.
DROP TRIGGER IF EXISTS trg_pmw_respondents_company_group ON pmw_respondents;
CREATE TRIGGER trg_pmw_respondents_company_group
  BEFORE INSERT OR UPDATE OF company_key, is_synthetic, tenant_id, company_group ON pmw_respondents
  FOR EACH ROW EXECUTE FUNCTION pmw_set_company_group();

-- Responses that already have a key get their group now. Production
-- has none: the question is new with this migration.
UPDATE pmw_respondents SET company_key = company_key
 WHERE company_key <> '' AND company_group IS NULL;

ALTER TABLE pmw_respondents
  DROP CONSTRAINT IF EXISTS pmw_respondents_company_group_ck;
ALTER TABLE pmw_respondents
  ADD CONSTRAINT pmw_respondents_company_group_ck
    CHECK (
      (company_group IS NULL) = (company_key = '')
      AND (company_group IS NULL OR company_group ~ '^cg_[0-9a-f]{12}$')
    );

-- The scope that reads a company's name and key through the data API
-- (ADR 0035). It is granted with curated, never alone.
ALTER TABLE service_tokens DROP CONSTRAINT IF EXISTS service_tokens_scopes_ck;
ALTER TABLE service_tokens
  ADD CONSTRAINT service_tokens_scopes_ck CHECK (
    scopes @> ARRAY['pmw.read.curated']
    AND scopes <@ ARRAY['pmw.read.curated', 'pmw.read.usable', 'pmw.read.test', 'pmw.read.company']
  );

-- The datasets. Three columns go on every one, as role and firm_size
-- already are, so any dataset can be grouped by company without a join:
-- company_group, the opaque id; company_name, the name as given and
-- cleaned; company_key, the grouping key. They go at the end, after
-- canonical_id (00084), which is the only place CREATE OR REPLACE VIEW
-- allows and the only place that moves no column a reader already has.
-- The data API serves company_group to every token and the other two
-- only to a token holding pmw.read.company; the console reads all three.
-- The company is not a row of the answers dataset: its answer would be
-- the name, in a column every token reads.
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
  r.updated_at,
  r.company_group,
  r.company                           AS company_name,
  r.company_key
FROM pmw_respondents r;


CREATE OR REPLACE VIEW v_pmw_tasks AS
SELECT
  v.user_id, v.submitted_at, v.form_version, v.is_synthetic, v.review_status, v.usable, v.curated, v.role, v.firm_size,
  t.section_id, t.task_group, t.task_id, t.task_text, t.is_added, t.position,
  t.kcr, t.frequency, t.hours::float8 AS hours, t.hours_unit, t.tools, t.pain, t.note,
  CASE WHEN t.is_added THEN NULL ELSE 'task.' || t.task_id END AS canonical_id,
  v.company_group, v.company_name, v.company_key
FROM pmw_task_answers t
JOIN pmw_respondents r ON r.id = t.respondent_id
JOIN v_pmw_respondents v ON v.user_id = r.public_id;

CREATE OR REPLACE VIEW v_pmw_tools AS
SELECT
  v.user_id, v.submitted_at, v.form_version, v.is_synthetic, v.review_status, v.usable, v.curated, v.role, v.firm_size,
  t.tool_id, t.tool_name, t.is_added, t.position, t.uses, t.product, t.used_for, t.hours::float8 AS hours, t.frustration,
  CASE WHEN t.is_added THEN NULL ELSE 'tool.' || t.tool_id END AS canonical_id,
  v.company_group, v.company_name, v.company_key
FROM pmw_tool_answers t
JOIN pmw_respondents r ON r.id = t.respondent_id
JOIN v_pmw_respondents v ON v.user_id = r.public_id;

CREATE OR REPLACE VIEW v_pmw_time_split AS
SELECT
  v.user_id, v.submitted_at, v.form_version, v.is_synthetic, v.review_status, v.usable, v.curated, v.role, v.firm_size,
  s.split_id, s.activity, s.position, s.percent,
  'time_split.' || s.split_id AS canonical_id,
  v.company_group, v.company_name, v.company_key
FROM pmw_time_split s
JOIN pmw_respondents r ON r.id = s.respondent_id
JOIN v_pmw_respondents v ON v.user_id = r.public_id;

CREATE OR REPLACE VIEW v_pmw_open_answers AS
SELECT
  v.user_id, v.submitted_at, v.form_version, v.is_synthetic, v.review_status, v.usable, v.curated, v.role, v.firm_size,
  o.question_id, o.question_text, o.position, o.answer,
  'question.' || o.question_id AS canonical_id,
  v.company_group, v.company_name, v.company_key
FROM pmw_open_answers o
JOIN pmw_respondents r ON r.id = o.respondent_id
JOIN v_pmw_respondents v ON v.user_id = r.public_id;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE OR REPLACE VIEW v_pmw_answers AS
SELECT
  v.user_id, v.submitted_at, v.form_version, v.is_synthetic, v.review_status, v.usable, v.curated, v.role, v.firm_size,
  'profile'::text AS part, 0 AS part_order, NULL::text AS section_id, NULL::text AS item_group,
  p.item_id, p.item_text, false AS is_added, p.position,
  NULL::text AS kcr, NULL::text AS frequency, NULL::float8 AS hours, NULL::text AS hours_unit, NULL::text AS tools,
  NULL::smallint AS pain, NULL::text AS note,
  NULL::text AS uses, NULL::text AS product, NULL::text AS used_for, NULL::text AS frustration,
  NULL::int AS percent, p.answer,
  'profile.' || p.item_id AS canonical_id,
  v.company_group, v.company_name, v.company_key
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
  NULL, NULL, NULL, NULL, NULL, NULL, t.canonical_id,
  t.company_group, t.company_name, t.company_key
FROM v_pmw_tasks t
UNION ALL
SELECT
  t.user_id, t.submitted_at, t.form_version, t.is_synthetic, t.review_status, t.usable, t.curated, t.role, t.firm_size,
  'tool', 2, NULL, NULL, t.tool_id, t.tool_name, t.is_added, t.position,
  NULL, NULL, t.hours, NULL, NULL, NULL, NULL,
  t.uses, t.product, t.used_for, t.frustration, NULL, NULL, t.canonical_id,
  t.company_group, t.company_name, t.company_key
FROM v_pmw_tools t
UNION ALL
SELECT
  s.user_id, s.submitted_at, s.form_version, s.is_synthetic, s.review_status, s.usable, s.curated, s.role, s.firm_size,
  'time_split', 3, NULL, NULL, s.split_id, s.activity, false, s.position,
  NULL, NULL, NULL, NULL, NULL, NULL, NULL,
  NULL, NULL, NULL, NULL, s.percent, NULL, s.canonical_id,
  s.company_group, s.company_name, s.company_key
FROM v_pmw_time_split s
UNION ALL
SELECT
  o.user_id, o.submitted_at, o.form_version, o.is_synthetic, o.review_status, o.usable, o.curated, o.role, o.firm_size,
  'open_question', 4, NULL, NULL, o.question_id, o.question_text, false, o.position,
  NULL, NULL, NULL, NULL, NULL, NULL, NULL,
  NULL, NULL, NULL, NULL, NULL, o.answer, o.canonical_id,
  o.company_group, o.company_name, o.company_key
FROM v_pmw_open_answers o;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin

-- A column cannot be taken off a view in place, so the six go and come
-- back as 00083 and 00084 left them. v_pmw_removals reads the tables,
-- not these, and stays.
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
  (SELECT coalesce(sum(s.percent), 0) FROM pmw_time_split s WHERE s.respondent_id = r.id) AS time_split_total,
  r.updated_at
FROM pmw_respondents r;


CREATE VIEW v_pmw_tasks AS
SELECT
  v.user_id, v.submitted_at, v.form_version, v.is_synthetic, v.review_status, v.usable, v.curated, v.role, v.firm_size,
  t.section_id, t.task_group, t.task_id, t.task_text, t.is_added, t.position,
  t.kcr, t.frequency, t.hours::float8 AS hours, t.hours_unit, t.tools, t.pain, t.note,
  CASE WHEN t.is_added THEN NULL ELSE 'task.' || t.task_id END AS canonical_id
FROM pmw_task_answers t
JOIN pmw_respondents r ON r.id = t.respondent_id
JOIN v_pmw_respondents v ON v.user_id = r.public_id;

CREATE VIEW v_pmw_tools AS
SELECT
  v.user_id, v.submitted_at, v.form_version, v.is_synthetic, v.review_status, v.usable, v.curated, v.role, v.firm_size,
  t.tool_id, t.tool_name, t.is_added, t.position, t.uses, t.product, t.used_for, t.hours::float8 AS hours, t.frustration,
  CASE WHEN t.is_added THEN NULL ELSE 'tool.' || t.tool_id END AS canonical_id
FROM pmw_tool_answers t
JOIN pmw_respondents r ON r.id = t.respondent_id
JOIN v_pmw_respondents v ON v.user_id = r.public_id;

CREATE VIEW v_pmw_time_split AS
SELECT
  v.user_id, v.submitted_at, v.form_version, v.is_synthetic, v.review_status, v.usable, v.curated, v.role, v.firm_size,
  s.split_id, s.activity, s.position, s.percent,
  'time_split.' || s.split_id AS canonical_id
FROM pmw_time_split s
JOIN pmw_respondents r ON r.id = s.respondent_id
JOIN v_pmw_respondents v ON v.user_id = r.public_id;

CREATE VIEW v_pmw_open_answers AS
SELECT
  v.user_id, v.submitted_at, v.form_version, v.is_synthetic, v.review_status, v.usable, v.curated, v.role, v.firm_size,
  o.question_id, o.question_text, o.position, o.answer,
  'question.' || o.question_id AS canonical_id
FROM pmw_open_answers o
JOIN pmw_respondents r ON r.id = o.respondent_id
JOIN v_pmw_respondents v ON v.user_id = r.public_id;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE VIEW v_pmw_answers AS
SELECT
  v.user_id, v.submitted_at, v.form_version, v.is_synthetic, v.review_status, v.usable, v.curated, v.role, v.firm_size,
  'profile'::text AS part, 0 AS part_order, NULL::text AS section_id, NULL::text AS item_group,
  p.item_id, p.item_text, false AS is_added, p.position,
  NULL::text AS kcr, NULL::text AS frequency, NULL::float8 AS hours, NULL::text AS hours_unit, NULL::text AS tools,
  NULL::smallint AS pain, NULL::text AS note,
  NULL::text AS uses, NULL::text AS product, NULL::text AS used_for, NULL::text AS frustration,
  NULL::int AS percent, p.answer,
  'profile.' || p.item_id AS canonical_id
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
  NULL, NULL, NULL, NULL, NULL, NULL, t.canonical_id
FROM v_pmw_tasks t
UNION ALL
SELECT
  t.user_id, t.submitted_at, t.form_version, t.is_synthetic, t.review_status, t.usable, t.curated, t.role, t.firm_size,
  'tool', 2, NULL, NULL, t.tool_id, t.tool_name, t.is_added, t.position,
  NULL, NULL, t.hours, NULL, NULL, NULL, NULL,
  t.uses, t.product, t.used_for, t.frustration, NULL, NULL, t.canonical_id
FROM v_pmw_tools t
UNION ALL
SELECT
  s.user_id, s.submitted_at, s.form_version, s.is_synthetic, s.review_status, s.usable, s.curated, s.role, s.firm_size,
  'time_split', 3, NULL, NULL, s.split_id, s.activity, false, s.position,
  NULL, NULL, NULL, NULL, NULL, NULL, NULL,
  NULL, NULL, NULL, NULL, s.percent, NULL, s.canonical_id
FROM v_pmw_time_split s
UNION ALL
SELECT
  o.user_id, o.submitted_at, o.form_version, o.is_synthetic, o.review_status, o.usable, o.curated, o.role, o.firm_size,
  'open_question', 4, NULL, NULL, o.question_id, o.question_text, false, o.position,
  NULL, NULL, NULL, NULL, NULL, NULL, NULL,
  NULL, NULL, NULL, NULL, NULL, o.answer, o.canonical_id
FROM v_pmw_open_answers o;
-- +goose StatementEnd

-- +goose StatementBegin
-- A token holding the company scope would break the older constraint,
-- so the scope comes off it: the token goes on reading what it read
-- before the scope existed.
UPDATE service_tokens SET scopes = array_remove(scopes, 'pmw.read.company')
 WHERE scopes @> ARRAY['pmw.read.company'];
ALTER TABLE service_tokens DROP CONSTRAINT IF EXISTS service_tokens_scopes_ck;
ALTER TABLE service_tokens
  ADD CONSTRAINT service_tokens_scopes_ck CHECK (
    scopes @> ARRAY['pmw.read.curated']
    AND scopes <@ ARRAY['pmw.read.curated', 'pmw.read.usable', 'pmw.read.test']
  );

DROP TRIGGER IF EXISTS trg_pmw_respondents_company_group ON pmw_respondents;
DROP FUNCTION IF EXISTS pmw_set_company_group();
DROP INDEX IF EXISTS idx_pmw_respondents_company_group;
ALTER TABLE pmw_respondents
  DROP CONSTRAINT IF EXISTS pmw_respondents_company_group_ck,
  DROP COLUMN IF EXISTS company_group;

-- A correction's history row has a kind the older constraint refuses.
DELETE FROM pmw_review_events WHERE kind = 'company';
ALTER TABLE pmw_review_events DROP CONSTRAINT IF EXISTS pmw_review_events_kind_ck;
ALTER TABLE pmw_review_events
  ADD CONSTRAINT pmw_review_events_kind_ck CHECK (kind IN ('review', 'test', 'real'));
COMMENT ON COLUMN pmw_review_events.kind IS
  'review: a curation judgement. test or real: the response was marked as a test run, or as a real response.';

DROP INDEX IF EXISTS idx_pmw_respondents_company_key;
ALTER TABLE pmw_respondents
  DROP CONSTRAINT IF EXISTS pmw_respondents_company_pair_ck,
  DROP CONSTRAINT IF EXISTS pmw_respondents_company_key_ck,
  DROP CONSTRAINT IF EXISTS pmw_respondents_company_ck,
  DROP COLUMN IF EXISTS company_key,
  DROP COLUMN IF EXISTS company;
-- +goose StatementEnd
