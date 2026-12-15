# PM workflow review: specification

Status: built and tested in a branch, not deployed. FSD §5.17 (FR-PMW-01..14) is the requirement record; this file is the design behind it.

## What it is

A public survey at `https://rogerhenley.dev/pm_workflow`. It shows a draft of a construction project manager's typical day, week, month, job lifecycle and year (50 draft tasks), a tools table, a time split and eight open questions. Respondents mark the draft up to match how they really work. The owner recruits respondents through a LinkedIn post that links to the page.

The answers inform the direction of a project management product. The dataset is the deliverable, so the design follows the decision test's governance (FSD §5.14): versioned instrument, one definition of "usable", curation with history, exports from views.

The content comes from the owner's PM Workflow Review worksheet, with every company and person name removed and "this company" changed to "your company". `internal/pmworkflow/response_test.go` fails if a company name or an em dash appears in the instrument.

## Owner decisions

| Date | Decision |
|---|---|
| 2026-12-15 | Host the survey on the site at `/pm_workflow`, not in a LinkedIn post. |
| 2026-12-15 | Store each respondent's answers as governed data, available as curated datasets keyed by `user_id`. |
| 2026-12-15 | Ask for an optional follow-up email, stored apart from the answers and never exported (`PMW_COLLECT_CONTACT=1` in production). |
| Open | Final consent wording (`pmworkflow.Current.ConsentParagraphs`). |

## Respondent flow

1. The page loads the instrument from `GetPmWorkflowForm`.
2. The respondent reads how answers are used and ticks the consent box. Nothing is sent yet.
3. They fill in as much as they like. The draft is saved to `localStorage` under `pmw-draft:<form_version>` on every change, so a locked phone or a closed tab loses nothing. The time they first opened the form is saved with it.
4. Submit posts the whole response once to `SubmitPmWorkflow`, with a Turnstile token.
5. The thanks page shows their respondent id (`pmw_` and 12 base32 characters). Quoting it through `/contact` is how they ask for removal.

## Identity: user_id

The respondent id is the only identifier. It is random (60 bits from `crypto/rand`), issued at submit, stored as `pmw_respondents.public_id`, and appears as the `user_id` column in every dataset. In the proto it is `respondent_id`, because the audit interceptor already maps a `user_id` request field to a site member.

The bigserial primary key never leaves the database. No IP address, user agent or site account is stored with a response.

## Data model (migration 00080)

| Table | Holds |
|---|---|
| `pmw_instruments` | Each instrument version as served (`definition` jsonb) with the consent text. Written on the first submit under that version. Never updated. |
| `pmw_respondents` | One row per submission: versions, consent time, timing, the optional profile, notes, the current review verdict. |
| `pmw_task_answers` | One row per task answered. Draft tasks keep their id (D01, W03, ...); added tasks get X01, X02, ... Each row snapshots the task text, section, group and hours unit. |
| `pmw_tool_answers` | One row per tools-table row answered; added tools are TX1, TX2, ... |
| `pmw_time_split` | One row per non-zero time split. |
| `pmw_open_answers` | One row per answered open question, with the question text. |
| `pmw_contacts` | Optional follow-up email. No view reads this table. |
| `pmw_review_events` | Append-only history of every curation judgement. |
| `pmw_withdrawals` | Tombstones for responses deleted at the respondent's request. No answer data. |

CHECK constraints enforce the vocabularies (keep/change/remove, yes/no, pain 1 to 5, hours 0 to 200, review status and reason, "a reason goes with an exclusion and only with one") whoever writes to the table.

## Curation

| Status | Meaning |
|---|---|
| (empty) | Not reviewed yet. |
| `accepted` | The owner vouches for it. Accepted responses are the curated dataset. |
| `hold` | Something is odd and no decision is made yet. |
| `excluded` | Not fit to use. Needs a reason: `duplicate`, `spam`, `off_topic`, `identifying_content`, `other`. |

The two definitions live once, in `v_pmw_respondents`, and every other view inherits them through the join:

- `usable` = not synthetic and not excluded
- `curated` = not synthetic and accepted

Every judgement writes the current verdict to `pmw_respondents` and appends a row to `pmw_review_events` in one transaction. The admin detail page shows the history, newest first, with who made each judgement.

## Datasets and export

Five views, each keyed on `user_id`, are the datasets. `ExportPmWorkflowDataset` is `SELECT *` from one of them, so the file always matches the view.

| Dataset | View | Grain |
|---|---|---|
| `respondents` | `v_pmw_respondents` | one row per respondent |
| `tasks` | `v_pmw_tasks` | one row per respondent per task |
| `tools` | `v_pmw_tools` | one row per respondent per tool |
| `time_split` | `v_pmw_time_split` | one row per respondent per activity |
| `open_answers` | `v_pmw_open_answers` | one row per respondent per question |
| `all` | all five | JSON, one object per `user_id` with the four child datasets nested |

Scopes: `curated` (default, accepted only), `usable` (not excluded), `everything` (excluded too). Synthetic rows never leave. An optional list of respondent ids narrows any export to those respondents.

Never exported: `pmw_contacts`, `review_note`, the internal id. CSV cells that start with `= + - @` are prefixed with `'` so a spreadsheet does not run them as formulas.

## Abuse controls

- Turnstile on `SubmitPmWorkflow` (fail-open if Cloudflare is unreachable, like the decision test).
- Honeypot field `website`; a filled honeypot or a submission under 30 seconds gets a fake success and stores nothing.
- Bounds checked in Go (`pmworkflow.checkBounds`), because `buf.validate` is declared but not enforced at runtime (FSD D-17).
- A submission whose `form_version` or `consent_version` is not current is refused, so answers never pool across wordings. The draft survives the reload.
- `?synthetic=1` marks an agent's run: stored, flagged, excluded from every dataset, not challenged.

## Changing the instrument

Edit `services/api/internal/pmworkflow/instrument.go`. Any change a respondent can see means bumping `FormVersion`; any change to the consent paragraphs means bumping `ConsentVersion`. A task whose meaning changes gets a new id. Ids are never reused.

## Withdrawal

`WithdrawPmWorkflowResponse` (admin) deletes the respondent row, which cascades to every answer, the contact and the review history, and writes a tombstone with the id, form version, submit time, who withdrew it and how the request arrived.
