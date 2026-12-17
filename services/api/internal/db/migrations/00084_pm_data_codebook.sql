-- +goose Up
-- +goose StatementBegin

-- canonical_id on every child dataset (FSD §5.18, FR-PMD-16): the id an
-- item of the instrument carries in every form version, as the data
-- API's codebook (GetPmCodebook) names it. It is the item's kind and
-- its id, task.D01, tool.T01, time_split.S1, question.Q1 or
-- profile.role, the same string pmworkflow.CanonicalID builds. An id is
-- never reused for something else (internal/pmworkflow/testdata/
-- instrument_ids.json and its test), so grouping on canonical_id puts
-- the same task side by side across versions. A task or tool the
-- respondent added is not an item of the instrument and has none.
--
-- Added at the end of each view, the only place CREATE OR REPLACE VIEW
-- allows, so every column a caller already reads keeps its place.

CREATE OR REPLACE VIEW v_pmw_tasks AS
SELECT
  v.user_id, v.submitted_at, v.form_version, v.is_synthetic, v.review_status, v.usable, v.curated, v.role, v.firm_size,
  t.section_id, t.task_group, t.task_id, t.task_text, t.is_added, t.position,
  t.kcr, t.frequency, t.hours::float8 AS hours, t.hours_unit, t.tools, t.pain, t.note,
  CASE WHEN t.is_added THEN NULL ELSE 'task.' || t.task_id END AS canonical_id
FROM pmw_task_answers t
JOIN pmw_respondents r ON r.id = t.respondent_id
JOIN v_pmw_respondents v ON v.user_id = r.public_id;

CREATE OR REPLACE VIEW v_pmw_tools AS
SELECT
  v.user_id, v.submitted_at, v.form_version, v.is_synthetic, v.review_status, v.usable, v.curated, v.role, v.firm_size,
  t.tool_id, t.tool_name, t.is_added, t.position, t.uses, t.product, t.used_for, t.hours::float8 AS hours, t.frustration,
  CASE WHEN t.is_added THEN NULL ELSE 'tool.' || t.tool_id END AS canonical_id
FROM pmw_tool_answers t
JOIN pmw_respondents r ON r.id = t.respondent_id
JOIN v_pmw_respondents v ON v.user_id = r.public_id;

CREATE OR REPLACE VIEW v_pmw_time_split AS
SELECT
  v.user_id, v.submitted_at, v.form_version, v.is_synthetic, v.review_status, v.usable, v.curated, v.role, v.firm_size,
  s.split_id, s.activity, s.position, s.percent,
  'time_split.' || s.split_id AS canonical_id
FROM pmw_time_split s
JOIN pmw_respondents r ON r.id = s.respondent_id
JOIN v_pmw_respondents v ON v.user_id = r.public_id;

CREATE OR REPLACE VIEW v_pmw_open_answers AS
SELECT
  v.user_id, v.submitted_at, v.form_version, v.is_synthetic, v.review_status, v.usable, v.curated, v.role, v.firm_size,
  o.question_id, o.question_text, o.position, o.answer,
  'question.' || o.question_id AS canonical_id
FROM pmw_open_answers o
JOIN pmw_respondents r ON r.id = o.respondent_id
JOIN v_pmw_respondents v ON v.user_id = r.public_id;

CREATE OR REPLACE VIEW v_pmw_answers AS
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

-- +goose Down
-- +goose StatementBegin

-- A column cannot be taken off a view in place, so the five child
-- views go and come back as 00080 made them. v_pmw_respondents and
-- v_pmw_removals are not built on them and stay.
DROP VIEW IF EXISTS v_pmw_answers;
DROP VIEW IF EXISTS v_pmw_open_answers;
DROP VIEW IF EXISTS v_pmw_time_split;
DROP VIEW IF EXISTS v_pmw_tools;
DROP VIEW IF EXISTS v_pmw_tasks;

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
