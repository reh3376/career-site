-- +goose Up
-- +goose StatementBegin

-- The PM workflow review (docs/fsd-pm-workflow.md): a public survey that
-- asks construction project managers to mark up a draft of a PM's
-- typical workload. The data informs the direction of a project
-- management product, so the dataset is the deliverable and it is
-- governed the way the decision test's is:
--
--   * One respondent row per submission, keyed for every outside use by
--     an anonymous public id (exported as user_id). The bigserial id
--     never leaves the database.
--   * Answers live in narrow tables, one row per respondent per task,
--     tool, time split or question, so each dataset is a plain SELECT.
--   * Every answer row snapshots the text it answered. A task reworded
--     in a later form version gets a new id, but the snapshot means a
--     reader never has to reconstruct what a respondent actually saw.
--   * The instrument each response answered is stored once per version
--     (pmw_instruments), with the consent text the respondent agreed to.
--   * Curation is the owner's judgement on each response: accepted,
--     hold, excluded (with a reason), or not yet reviewed. Every
--     judgement is appended to pmw_review_events, so "why is this
--     excluded, and since when" always has an answer.
--   * Contacts sit in their own table, which no view reads, so no
--     export can carry an address by accident.
--   * A respondent may ask for their response to be removed. That is
--     the one delete in this design, and it leaves a tombstone in
--     pmw_withdrawals with no answer data in it.

-- --------------------------------------------------------- instruments

CREATE TABLE IF NOT EXISTS pmw_instruments (
  form_version     text        PRIMARY KEY,
  consent_version  text        NOT NULL,
  -- The consent paragraphs as shown, joined with blank lines.
  consent_text     text        NOT NULL,
  -- The whole instrument as served by GetPmWorkflowForm.
  definition       jsonb       NOT NULL,
  first_served_at  timestamptz NOT NULL DEFAULT now()
);

COMMENT ON TABLE pmw_instruments IS
  'Each PM workflow instrument version as it was served, with its consent text. Written on first submit under that version and never updated.';

-- --------------------------------------------------------- respondents

CREATE TABLE IF NOT EXISTS pmw_respondents (
  id                  bigserial   PRIMARY KEY,
  tenant_id           bigint      NOT NULL DEFAULT 1 REFERENCES tenants(id),
  -- The anonymous id shown to the respondent and used as user_id in
  -- every dataset: "pmw_" and twelve base32 characters.
  public_id           text        NOT NULL UNIQUE,
  form_version        text        NOT NULL REFERENCES pmw_instruments(form_version) ON DELETE RESTRICT,
  consent_version     text        NOT NULL,
  consented_at        timestamptz NOT NULL,
  started_at          timestamptz,
  submitted_at        timestamptz NOT NULL DEFAULT now(),
  seconds_to_complete int,
  is_synthetic        boolean     NOT NULL DEFAULT false,

  -- Profile. Every field optional; empty string means not given.
  role                text        NOT NULL DEFAULT '',
  role_other          text        NOT NULL DEFAULT '',
  firm_size           text        NOT NULL DEFAULT '',
  years_pm            text        NOT NULL DEFAULT '',
  active_jobs         int,
  job_size            text        NOT NULL DEFAULT '',
  job_types           text        NOT NULL DEFAULT '',
  support             text        NOT NULL DEFAULT '',

  time_split_other    text        NOT NULL DEFAULT '',
  notes               text        NOT NULL DEFAULT '',

  -- Curation, current verdict. History is in pmw_review_events.
  review_status       text        NOT NULL DEFAULT '',
  review_reason       text        NOT NULL DEFAULT '',
  review_note         text        NOT NULL DEFAULT '',
  reviewed_at         timestamptz,
  reviewed_by         bigint      REFERENCES users(id) ON DELETE SET NULL,

  created_at          timestamptz NOT NULL DEFAULT now(),
  updated_at          timestamptz NOT NULL DEFAULT now(),

  CONSTRAINT pmw_respondents_public_id_ck CHECK (public_id ~ '^pmw_[a-z2-7]{12}$'),
  CONSTRAINT pmw_respondents_review_status_ck
    CHECK (review_status IN ('', 'accepted', 'hold', 'excluded')),
  CONSTRAINT pmw_respondents_review_reason_ck
    CHECK (review_reason IN ('', 'duplicate', 'spam', 'off_topic', 'identifying_content', 'other')),
  -- A reason belongs to an exclusion and an exclusion needs one.
  CONSTRAINT pmw_respondents_reason_pairs_ck
    CHECK ((review_status = 'excluded') = (review_reason <> '')),
  CONSTRAINT pmw_respondents_active_jobs_ck CHECK (active_jobs IS NULL OR active_jobs BETWEEN 0 AND 100)
);

CREATE TRIGGER pmw_respondents_set_updated_at
BEFORE UPDATE ON pmw_respondents
FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE INDEX IF NOT EXISTS idx_pmw_respondents_submitted
  ON pmw_respondents (tenant_id, submitted_at DESC);

CREATE INDEX IF NOT EXISTS idx_pmw_respondents_unreviewed
  ON pmw_respondents (tenant_id, submitted_at DESC)
  WHERE review_status = '' AND NOT is_synthetic;

COMMENT ON TABLE pmw_respondents IS
  'One row per PM workflow review submission. public_id is the anonymous user_id every dataset is keyed on.';

-- ------------------------------------------------------------- answers

CREATE TABLE IF NOT EXISTS pmw_task_answers (
  respondent_id bigint  NOT NULL REFERENCES pmw_respondents(id) ON DELETE CASCADE,
  -- Instrument task id (D01, W03, ...) or X01, X02 ... for added tasks.
  task_id       text    NOT NULL,
  section_id    text    NOT NULL,
  task_group    text    NOT NULL DEFAULT '',
  task_text     text    NOT NULL,
  is_added      boolean NOT NULL DEFAULT false,
  -- Position in the instrument, so exports keep the form's order.
  position      int     NOT NULL,
  kcr           text    NOT NULL DEFAULT '',
  frequency     text    NOT NULL DEFAULT '',
  hours         numeric(6,2),
  hours_unit    text    NOT NULL DEFAULT '',
  tools         text    NOT NULL DEFAULT '',
  pain          smallint,
  note          text    NOT NULL DEFAULT '',
  PRIMARY KEY (respondent_id, task_id),
  CONSTRAINT pmw_task_answers_kcr_ck  CHECK (kcr IN ('', 'keep', 'change', 'remove')),
  CONSTRAINT pmw_task_answers_pain_ck CHECK (pain IS NULL OR pain BETWEEN 1 AND 5),
  CONSTRAINT pmw_task_answers_hours_ck CHECK (hours IS NULL OR hours BETWEEN 0 AND 200)
);

CREATE TABLE IF NOT EXISTS pmw_tool_answers (
  respondent_id bigint  NOT NULL REFERENCES pmw_respondents(id) ON DELETE CASCADE,
  -- Instrument tool id (T01 ...) or TX1, TX2 ... for added tools.
  tool_id       text    NOT NULL,
  tool_name     text    NOT NULL,
  is_added      boolean NOT NULL DEFAULT false,
  position      int     NOT NULL,
  uses          text    NOT NULL DEFAULT '',
  product       text    NOT NULL DEFAULT '',
  used_for      text    NOT NULL DEFAULT '',
  hours         numeric(6,2),
  frustration   text    NOT NULL DEFAULT '',
  PRIMARY KEY (respondent_id, tool_id),
  CONSTRAINT pmw_tool_answers_uses_ck CHECK (uses IN ('', 'yes', 'no')),
  CONSTRAINT pmw_tool_answers_hours_ck CHECK (hours IS NULL OR hours BETWEEN 0 AND 200)
);

CREATE TABLE IF NOT EXISTS pmw_time_split (
  respondent_id bigint NOT NULL REFERENCES pmw_respondents(id) ON DELETE CASCADE,
  split_id      text   NOT NULL,
  activity      text   NOT NULL,
  position      int    NOT NULL,
  percent       int    NOT NULL,
  PRIMARY KEY (respondent_id, split_id),
  CONSTRAINT pmw_time_split_percent_ck CHECK (percent BETWEEN 0 AND 100)
);

CREATE TABLE IF NOT EXISTS pmw_open_answers (
  respondent_id bigint NOT NULL REFERENCES pmw_respondents(id) ON DELETE CASCADE,
  question_id   text   NOT NULL,
  question_text text   NOT NULL,
  position      int    NOT NULL,
  answer        text   NOT NULL,
  PRIMARY KEY (respondent_id, question_id)
);

-- ------------------------------------------------------------- contact

-- Its own table so that no view, and therefore no export, can reach it.
CREATE TABLE IF NOT EXISTS pmw_contacts (
  respondent_id  bigint      PRIMARY KEY REFERENCES pmw_respondents(id) ON DELETE CASCADE,
  email          text        NOT NULL,
  wants_followup boolean     NOT NULL DEFAULT false,
  created_at     timestamptz NOT NULL DEFAULT now()
);

COMMENT ON TABLE pmw_contacts IS
  'Optional follow-up address for a PM workflow respondent. Read only by the admin detail view; never joined into a v_pmw_* view.';

-- ------------------------------------------------------------- history

CREATE TABLE IF NOT EXISTS pmw_review_events (
  id            bigserial   PRIMARY KEY,
  respondent_id bigint      NOT NULL REFERENCES pmw_respondents(id) ON DELETE CASCADE,
  status        text        NOT NULL,
  reason        text        NOT NULL DEFAULT '',
  note          text        NOT NULL DEFAULT '',
  reviewed_by   bigint      REFERENCES users(id) ON DELETE SET NULL,
  created_at    timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_pmw_review_events_respondent
  ON pmw_review_events (respondent_id, created_at DESC);

COMMENT ON TABLE pmw_review_events IS
  'Append-only history of PM workflow curation decisions. The current verdict is on pmw_respondents.';

-- A withdrawn response leaves this and nothing else.
CREATE TABLE IF NOT EXISTS pmw_withdrawals (
  id           bigserial   PRIMARY KEY,
  public_id    text        NOT NULL,
  form_version text        NOT NULL,
  submitted_at timestamptz NOT NULL,
  withdrawn_at timestamptz NOT NULL DEFAULT now(),
  withdrawn_by bigint      REFERENCES users(id) ON DELETE SET NULL,
  note         text        NOT NULL DEFAULT ''
);

COMMENT ON TABLE pmw_withdrawals IS
  'Tombstones for PM workflow responses deleted at the respondent''s request. No answer data.';

-- +goose StatementEnd

-- +goose StatementBegin

-- ------------------------------------------------- the curated datasets
--
-- Five views, one per dataset, each keyed on user_id, and a sixth,
-- v_pmw_answers, that joins them into one row per answer. They are the
-- export: ExportPmWorkflowDataset and GetPmWorkflowDataset are SELECT *
-- from one of them, so a column added here reaches the file and a
-- column left out never does.
-- No view reads pmw_contacts or review_note.
--
-- Two definitions, written once in v_pmw_respondents and inherited by
-- the rest through the join:
--   usable  = not synthetic and not excluded
--   curated = usable and accepted by the owner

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

-- Every answer a respondent gave, one row per item, in the order the
-- form asked: the profile, then tasks, tools, the time split and the
-- open questions. It is the dataset for "everything one person said"
-- in a single CSV, which the five narrow views cannot be, and it is
-- built from them, so it inherits usable and curated rather than
-- defining them again.
--
-- part says which part of the form a row answers and part_order sorts
-- the parts. The answer columns are the union of the parts' own: a
-- column that does not apply to a part is NULL there, while an empty
-- string still means a question that applies and was left blank.
-- Profile fields appear only when given; item_text is the label the
-- respondent saw.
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

-- +goose Down
-- +goose StatementBegin
DROP VIEW IF EXISTS v_pmw_answers;
DROP VIEW IF EXISTS v_pmw_open_answers;
DROP VIEW IF EXISTS v_pmw_time_split;
DROP VIEW IF EXISTS v_pmw_tools;
DROP VIEW IF EXISTS v_pmw_tasks;
DROP VIEW IF EXISTS v_pmw_respondents;
DROP TABLE IF EXISTS pmw_withdrawals;
DROP TABLE IF EXISTS pmw_review_events;
DROP TABLE IF EXISTS pmw_contacts;
DROP TABLE IF EXISTS pmw_open_answers;
DROP TABLE IF EXISTS pmw_time_split;
DROP TABLE IF EXISTS pmw_tool_answers;
DROP TABLE IF EXISTS pmw_task_answers;
DROP TABLE IF EXISTS pmw_respondents;
DROP TABLE IF EXISTS pmw_instruments;
-- +goose StatementEnd
