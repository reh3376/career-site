# PM workflow review: specification

Status: deployed. The survey has been live at `/pm_workflow` since 2026-12-15 and its data API since 2026-12-16. Its requirements stay at Built until the owner has tested collection, access, storage and backup end to end and reviewed the pages live. FSD §5.17 (FR-PMW-01..21) is the requirement record, and §5.18 (FR-PMD) the data API's; this file is the design behind them.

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
| 2026-12-15 | A section of its own: nothing on the survey links to the rest of the site and nothing on the site links to it. Its header carries the title, its mark, a Contact link and a LinkedIn link. |
| 2026-12-15 | No email address on any page of the survey. Questions and removal requests go through the survey's own contact page, quoting the `user_id` for removal; a LinkedIn message is offered beside it. (This replaced removal by email the same day.) |
| 2026-12-15 | `/privacy` is unchanged; the consent box is the survey's notice. |
| 2026-12-15 | The admin can see every respondent and their answers, and save a CSV of one respondent, a chosen set or everyone, including and excluding columns and rows. |
| 2026-12-15 | A link to the survey previews with its own icon and card, not the site's. |
| 2026-12-15 | Not complete until data collection, data access, storage and backup are tested end to end and the owner has reviewed it live. |
| 2026-12-15 | The consent text is approved for launch (`pmw-consent-2026-12-15.3`, served with `pmw-2026-12-15.3`). It says raw responses may be read by the people analysing them and the software tools they use, including AI assistants, because the read-only data API planned next lets an AI assistant in the owner's own project read them. |
| 2026-12-15 | Tests never mix with real data. A test link, `/pm_workflow?test=1`, stores a response as a test run, and the console can mark any response as a test run, or back. Test runs are listed apart and exported only under a scope of their own. |
| 2026-12-15 | The test link shows no bot check, so a test run goes end to end for a person or an agent; the bot-check widget follows the page's own mode (light unless the visitor chose the OT mode) rather than the device's dark setting; the test link and the survey's own link keep separate saved drafts; a picked answer shows at full strength at once, with no fade. |
| 2026-12-16 | A question sent from the survey's test link is labelled a test run too, as a message about a test run already was. |
| 2026-12-16 | Survey takers are told apart and grouped by company. The Company field is required, and its text is governed so that a program can group responses by company. |
| 2026-12-15 | The page opens in the owner's own words: the list is a general starting point and not exhaustive, he is asking so he can build better tools for project managers, and it takes about 30 to 45 minutes. The link preview and card say 30 to 45 minutes too. The questions and the consent are unchanged, so the versions stay at .3. |

## Respondent flow

1. The page loads the instrument from `GetPmWorkflowForm`.
2. The respondent reads how answers are used and ticks the consent box. Nothing is sent yet.
3. They fill in as much as they like. The draft is saved to `localStorage` under `pmw-draft:<form_version>` on every change, so a locked phone or a closed tab loses nothing. The time they first opened the form is saved with it.
4. Submit posts the whole response once to `SubmitPmWorkflow`, with a Turnstile token.
5. The thanks page shows their respondent id (`pmw_` and 12 base32 characters). To have their response removed they send that id through the survey's Contact page, which the thanks page links with the id filled in; the consent text says the same.

## A section of its own

The survey shares the site's domain and nothing else a respondent can see (FR-PMW-15). It lives in the route group `(pm-workflow)`, outside `(site)`, so none of the site's header, footer, navigation or Ask panel renders; its layout has its own header (the title and the lookahead-card mark, which lead back to the survey, a Contact link and the owner's LinkedIn profile) and footer. No page of the survey links anywhere but within `/pm_workflow`, except that LinkedIn profile; no page shows an email address; and no page of the site links to the survey. `isolation.test.ts` scans the source in both directions, allows a link held in a variable only by name, and refuses any email address or mail link. Unknown paths under `/pm_workflow` get the survey's own not-found page, and a failed load its own error page.

It also leaves no visitor identity (FR-PMW-16). The proxy sets no anonymous-visitor cookie on `/pm_workflow` paths and the event beacon sends no page or click events there, because the thanks page's address carries the respondent id and a page view beside a visitor id would join the two. The `pmw.submitted` event carries counts only: no anonymous id, IP hash or UI mode. The survey's browser client sends no cookies at all (`credentials: "omit"`), so a signed-in member's session never travels with an answer. Its pages also render without one: the proxy forwards survey requests without the session and anonymous-id cookies (`lib/anonymous-request.ts`). That covers parts of a page nobody sees: Next renders the root not-found into every page's payload, and it drew the site header, which resolved a signed-in member's session and wrote their email address into the survey's page source. On survey paths the root not-found now draws nothing of the site. The cost is that the survey has no page-view counts; submissions are counted from `pmw_respondents`.

## Contact and removal

The survey shows no email address. `/pm_workflow/contact` takes a question or comment, or a removal request with the respondent's `user_id` (the thanks page links it with the id filled in), and an optional reply address. It posts `SubmitContact` with `SUPPORT_CATEGORY_PM_WORKFLOW`, behind Turnstile like any anonymous message. For that category the api never reads the session, stores no IP hash and no user agent, and sends a `contact.submitted` event without visitor identity; the id is checked for shape only, so a request about a response already withdrawn still arrives (`support_messages.pmw_respondent_id`, migration 00081). The owner's notification and the admin inbox link the id to the response, where the withdraw button is. Removal stays a person's decision: nobody's response is deleted because somebody else typed its id. A LinkedIn message is offered beside the form, with a note that it shows who the sender is.

A shared link previews as the survey's own (FR-PMW-19): `icon.svg`, a generated Apple touch icon and a generated 1200x630 card in the survey's mark and colours, where the rest of the site shows its photograph.

## Company (migration 00085)

Responses are grouped by the company each respondent works for (owner's decision, 2026-12-16; FR-PMW-20 and 21). Company is the one answer the survey requires. Everything else stays optional.

**Three values are stored.** `company` is the name as the respondent gave it, cleaned. `company_key` is the name reduced by one fixed rule on the server, so spellings of one name share a key. `company_group` is an opaque id the responses of one key share, which is what a program outside the console groups by (below). Nothing a browser sends is trusted for the key or the group.

**What a name may be.** 2 to 80 characters after cleaning; Latin letters (accents allowed), digits, spaces and `& ' . , - / ( ) +`; it starts with a letter or a digit and has at least one letter. Non-answers are refused by name: n/a, none, unknown, private, confidential, "my company", tbd and the like, with or without a legal form after them. A respondent who works for themselves is asked for their business name or "Self-employed".

**Cleaning** changes no letter and no case: Unicode compatibility forms are folded (NFKC), typographic apostrophes and dashes are written plainly, runs of white space become one space, and the ends are trimmed.

**The key** is lower case with accents removed; `&` and `+` read as "and"; apostrophes and full stops close up; every other mark separates words; a leading "the" is dropped; trailing legal forms are dropped (inc, incorporated, llc, lc, ltd, limited, corp, corporation, co, company, lp, llp, pllc, plc, pc), and a trailing "and" with them; the words are joined by hyphens. Its shape is `^[a-z0-9]+(-[a-z0-9]+)*$`. So "Northfield Builders", "NORTHFIELD BUILDERS, INC." and "The Northfield Builders Co." all group under `northfield-builders`. (Every company name in the code, tests and documents is invented.)

**What the rule does not do** is guess. An abbreviation, a typo, a trading name or a division name gets a key of its own. Joining them is the owner's judgement, made on the response's page in the console: entering the name as it should read works the key out again (`SetPmWorkflowCompany`, admin, audited). The change is appended to the response's history with the name it replaced, and moves `updated_at`, so anything that syncs by time sees it.

**One rule, two places.** The api's rule is `internal/pmworkflow/company.go`; the browser's is `company.ts`, there so a respondent sees a problem beside the field and not after pressing Submit at the bottom of a long form. Both run the same cases, `internal/pmworkflow/testdata/company_vectors.json`, including the words each problem is told in, so one cannot drift from the other without a failing build.

**In the data.** `company_group`, `company_name` and `company_key` are the last three columns of all six datasets (appended, so no existing column moved). The company is not a row of `answers`: its answer would be the name, in a column every reader has. A response to a form version from before the question has the name and key empty and no group. The database holds them to their shape with CHECK constraints: name and key both empty or neither, the name trimmed and at most 80 characters, the key in its shape, a group exactly when there is a key.

**The group, and who reads the name** (owner's decision, 2026-12-16; FR-PMD-17; [ADR 0035](adr/0035-a-company-is-served-as-an-opaque-group.md)). A program reading through the data API may group respondents by company and may not learn which company unless its token is given that. So the API serves `company_group` to every token, and `company_name` and `company_key` only to a token holding `pmw.read.company`; without the scope the two columns are left out of every row, export and column list. The console and its CSV carry all three.

- The group is `cg_` and twelve hex digits, random. It is not a hash of the key: a firm's name can be guessed and hashed.
- Test runs have groups of their own. Anyone with the test link can submit a test run under any company name; were it in the real responses' group, a holder of the test scope could find the real respondents of a named company.
- The group is a column of `pmw_respondents`, set by a trigger (`pmw_set_company_group`) from the other responses of the same key on the same side of real and test, under an advisory lock so two first responses from one company take turns. There is no table of keys and ids: it would keep a company's key after its last response was withdrawn, and a sole trader's company is their own name.
- So a group changes when the owner corrects a company or marks a response as a test run or back (`updated_at` moves each time), and ends with the last response that names its company. A company named again gets a new id.

**In the console.** The list shows each response's company, the companies of the lane with a count each, and narrows to one by `?company=<key>`; a company's rows open in the export builder with the `company_key` column already filtered.

**What a company name is not.** It is in no event and no log line, and it is not in the audit row of a submission. The audit row of a correction records that it was made, on which response and by whom, and not the name: the audit log outlives a withdrawal, and the name must not. What a company was changed from and to is in the response's history, which is deleted with it.

**Consent.** A survey that requires a company name is no longer anonymous in the plain sense: at a small firm, a company beside a role points at a person. So the .4 consent text no longer uses the word. It says no name is asked, that the company is asked and why, and that company names are not published; the page description, the preview card and the footer stopped saying "anonymous" as well. That text was drafted with this change and approved by the owner on 2026-12-16.

## Identity: user_id

The respondent id is the only identifier. It is random (60 bits from `crypto/rand`), issued at submit, stored as `pmw_respondents.public_id`, and appears as the `user_id` column in every dataset. In the proto it is `respondent_id`, because the audit interceptor already maps a `user_id` request field to a site member.

The bigserial primary key never leaves the database. No IP address, user agent or site account is stored with a response.

## Data model (migration 00080)

| Table | Holds |
|---|---|
| `pmw_instruments` | Each instrument version as served (`definition` jsonb) with the consent text. Written on the first submit under that version. Never updated, so any change to the instrument takes a new `FormVersion`, and a change to the consent text a new `ConsentVersion` too; `instrument_version_test.go` pins each version to what it served. |
| `pmw_respondents` | One row per submission: versions, consent time, timing, the optional profile, notes, the current review verdict. |
| `pmw_task_answers` | One row per task answered. Draft tasks keep their id (D01, W03, ...); added tasks get X01, X02, ... Each row snapshots the task text, section, group and hours unit. |
| `pmw_tool_answers` | One row per tools-table row answered; added tools are TX1, TX2, ... |
| `pmw_time_split` | One row per non-zero time split. |
| `pmw_open_answers` | One row per answered open question, with the question text. |
| `pmw_contacts` | Optional follow-up email. No view reads this table. |
| `pmw_review_events` | Append-only history of every curation judgement, and of every time a response was marked as a test run or back (`kind`: `review`, `test`, `real`; migration 00082). |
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

- `usable` = not a test run and not excluded
- `curated` = not a test run and accepted

Every judgement writes the current verdict to `pmw_respondents` and appends a row to `pmw_review_events` in one transaction. The admin detail page shows the history, newest first, with who made each judgement.

## Datasets and export

Six views, each keyed on `user_id`, are the datasets. `ExportPmWorkflowDataset` is `SELECT *` from one of them, so the file always matches the view.

| Dataset | View | Grain |
|---|---|---|
| `respondents` | `v_pmw_respondents` | one row per respondent |
| `tasks` | `v_pmw_tasks` | one row per respondent per task |
| `tools` | `v_pmw_tools` | one row per respondent per tool |
| `time_split` | `v_pmw_time_split` | one row per respondent per activity |
| `open_answers` | `v_pmw_open_answers` | one row per respondent per question |
| `answers` | `v_pmw_answers` | one row per respondent per answer: the profile, tasks, tools, time split and open questions in the form's order. NULL where a column does not apply to the row, '' where the respondent left it blank |
| `all` | the five per-part views | JSON, one object per `user_id` with the four child datasets nested |

Scopes: `curated` (default, accepted only), `usable` (not excluded), `everything` (excluded too), all three real responses only; and `test`, test runs only. No file is part real and part test. An optional list of respondent ids narrows any export to those respondents.

The export builder at `/admin/pm-workflow/export` (FR-PMW-17) reads the same views through `GetPmWorkflowDataset`, which returns the rows as cells already in the form the CSV export writes them. The admin picks a dataset, a scope and either everyone or a list of ids (the list page's ticked rows, or one respondent's page), then ticks columns and rows, filtering by contains, exact, leave out, blank and not blank. The file is written in the browser with the quoting of Go's `encoding/csv`, so an unfiltered file is the server's file byte for byte. A respondent's page downloads their whole response, the `answers` dataset for their id. A list of ids with any malformed one loads nothing: skipping it could leave no ids, which means everyone.

Never exported: `pmw_contacts`, `review_note`, the internal id. CSV cells that start with `= + - @` are prefixed with `'` so a spreadsheet does not run them as formulas.

## Reading the data with a program (migrations 00083 and 00086)

The owner asked on 2026-12-15 for the same data to be readable by a program, since the purpose of the survey is the data. `PmDataService` (FSD §5.18, [ADR 0034](adr/0034-a-service-auth-level-for-programs.md)) is that: eight read-only procedures a scoped service token opens and no session does. The reference, with examples and a test plan for whoever is handed a token, is [`pm-data-api.md`](pm-data-api.md).

- **Tokens** are made on `/admin/service-tokens`: a name, the scopes, 30, 90 or 365 days. The token is shown once and only a hash of its secret is kept. The page lists each token's state, last use and call count, shows its last hundred calls, and revokes it.
- **Scopes** that read rows are `pmw.read.curated`, `pmw.read.usable` and `pmw.read.test`, and a request names `curated`, `usable` or `test`. A fourth, `pmw.read.company`, adds the company's name and key to the rows another scope reads and is named by no request (Company, above). A fifth, `pmw.read.aggregate`, reads summaries only (below) and is the one scope a token may hold without `pmw.read.curated`. The first two are the export's own filters, so the console and the API cannot come to mean different things by them. `test` differs in one way: the console shows every test run, and the API never serves an excluded response at any scope, a test run included. There is no `everything`.
- **What it reads** is the six views and `pmw_instruments.definition`, and nothing else. `v_pmw_respondents` gains `updated_at` as its last column, which is what a caller syncs changes by; it shows in the console's respondents export too.
- **Removals** (`v_pmw_removals`, `ListPmRemovals`): the ids that have left a scope, as an id, a time and a reason. `withdrawn` is a deleted response, gone from every scope. `out_of_scope` is a stored response that was once readable at the scope and no longer is, worked out from its history: once accepted and not curated now; once real and not usable now; once a test run and not one now. The owner's decision B: a holder of copies must be able to purge them.
- **Never served**, by construction and not by a scope that could be granted: `pmw_contacts` (the consent says the address is kept out of every dataset), `review_note`, the review history and who made it, excluded responses, withdrawn responses beyond their id, and the survey's contact messages.
- **A request it cannot take whole is refused** (FR-PMD-15): a field the procedure does not have, a value of the wrong type, JSON that does not parse. Connect discards unknown fields by default, which suits the site's pages and would let a misspelt `scope` read the default scope with a 200, so this one service takes a strict JSON codec (`internal/server/strictjson.go`). The refusal comes before the token is read and is not counted as a failed sign-in.
- **The codebook** (FR-PMD-16, `GetPmCodebook`, migration 00084): what every column holds and what a query may do with it, every form version with its respondents, and every item by a canonical id, `<kind>.<item id>` such as `task.D01` or `profile.role`, that means the same item in every version. Each child dataset row carries it as `canonical_id` (null for an item the respondent added), so answers can be compared across versions without matching on text. An item id is never reused for a different item: `internal/pmworkflow/testdata/instrument_ids.json` lists every id the form has served and a test refuses a change to one.
- **A question about one dataset** (FR-PMD-18, `QueryPm`, [ADR 0036](adr/0036-a-query-is-compiled-against-the-codebook.md)): the columns to return, a tree of conditions, an order and a page size. The request is compiled against the codebook's column table by `internal/pmquery`, and nothing in it becomes SQL text: columns are looked up, operators matched against a fixed list, values bound. It runs read-only, held to two seconds, over the same six views and the same scope filters. A condition is true or false and never unknown; an ordered answer is compared by its place among the form's options. A query reads as of its first page, so a response that arrives during a read is not in it and one that is judged or withdrawn leaves the pages that remain, with a warning. A page token is signed and belongs to one question, scope and service token for an hour. Naming a company column without `pmw.read.company` is refused by name.
- **A question answered in groups** (FR-PMD-19, `QueryPm` with `group_by` and `measures`, [ADR 0037](adr/0037-a-grouped-answer-says-nothing-about-a-small-group.md)): one row per group, with up to four keys (a column, a time cut to a day, week, month or quarter, a number sorted into bins) and up to ten measures under names the caller gives: counts of rows and respondents, sum, mean, min, max, median, p25, p75, p90, standard deviation, share, distribution, mode. `having` filters groups; they are ordered and paged as rows are. `limit_per_group` keeps the first groups of each value of the first key, and with `partition_by` the first rows of each partition. The codebook says which columns can be keys and which measures each takes; a respondent's id and typed text are never a key.
- **Nothing about a few** (FR-PMD-20; the owner's decision of 2026-12-16 set the minimum at 5). A group of fewer than `PMD_MIN_GROUP_SIZE` respondents is not in a grouped answer, by figure or by key, at any scope and for any token. The statement drops it before anything sorts by it, tests it or counts it in a share, and the handler checks once more before serving. A question fewer than five respondents match is answered exactly as one nobody matches. The same holds inside a group that is shown: a figure worked out from a column is given only when at least five of the group's respondents answered that column, and a distribution or a mode names only values at least five of them gave. The answer says the minimum, and to a token that reads rows how many groups it left out, when those groups hold five respondents between them. The owner's specification keeps a small group's keys with its figures blanked, and marks a small value in a distribution `<k`; this build leaves both out, and that difference is the owner's to decide (ADR 0037). The rule stops a figure being about a few people by accident. It does not stop a holder who means to learn about one respondent, since two answers, or two figures of one answer, subtract to a person, and it is not an anonymity guarantee: what is published from the figures is still checked by a person against decision B.
- **A token that reads summaries only** (FR-PMD-21, migration 00086). `pmw.read.aggregate` alone opens the manifest, the codebook and grouped queries of the curated scope, and nothing else: no rows, no export, no list, and no column read as rows only (a respondent's id, typed text, the company columns and the group id) anywhere in a query. A role somebody typed after choosing Other is read by such a token as Other, never as the words, and it is never told how many groups an answer left out, or that an answer with no group to show matched anyone. It is for a holder the owner trusts with the figures, not for anyone outside. Its manifest and codebook list no such column, and say nothing about fewer respondents than the minimum: no count, no form version a few answered, no time of a first or last submission. `/admin/service-tokens` asks, when a token is made, whether it reads responses or summaries only. Rolling 00086 back revokes summaries-only tokens, since the older rule would have to hand them the scope that reads rows.
- **Every call is audited** against the token, with what was asked for and how many rows came back, never which respondents and never the data. For a query that is a hash of the question and the columns it named, never a condition's value. For a grouped query it also says that groups were served, how many, and how many were left out, the true number even when the caller was told only that too few matched. `PMD_API_ENABLED=0` refuses every token at once.

## Abuse controls

- Turnstile on `SubmitPmWorkflow` (fail-open if Cloudflare is unreachable, like the decision test).
- Honeypot field `website`; a filled honeypot or a submission under 30 seconds gets a fake success and stores nothing.
- Bounds checked in Go (`pmworkflow.checkBounds`), because `buf.validate` is declared but not enforced at runtime (FSD D-17).
- A submission whose `form_version` or `consent_version` is not current is refused, so answers never pool across wordings. The draft survives the reload.
- A test run (below) sends no bot-check token from the test link, so it is not challenged; it is capped at 20 an hour per address, in the api's memory, so the unchallenged path cannot fill the database. A test run that does carry a token is verified like any response. Real respondents and verified test runs are never counted.

## Test runs (migration 00082)

Testing the survey never mixes with the real responses (owner's decision, 2026-12-15). A test run is a response with `is_synthetic` set.

- **The test link.** `/pm_workflow?test=1` stores the response as a test run (`?synthetic=1`, the name agents were given first, works too). The form and the thanks page say "Test run". The test link shows no bot check (owner's decision, 2026-12-15), so a test run goes end to end for a person or for an agent, which cannot pass the check; it is capped per address instead (Abuse controls). To test the bot check itself, answer through the survey's own link and mark the response as a test run afterwards. The test link keeps its own saved draft on the device, apart from the survey's own link, so answers typed while testing never turn up in a real response.
- **Marking afterwards.** A response's page in the console marks it as a test run, or back as a real response (`SetPmWorkflowTest`, admin, audited): for a test sent without the test link, or a real respondent who was given it. The change is appended to the response's history with a note and moves its `updated_at`, so anything that syncs changes by time sees it leave or join the real data. The review verdict stays as it was.
- **Kept apart.** The console lists test runs in a lane of their own, and the real counts leave them out. The `curated`, `usable` and `everything` scopes never hold a test run, and the `test` scope holds nothing else. A test run's own CSV comes from the test scope and is named `pm-workflow-test-<user_id>.csv`.
- **Contact.** A message from the survey's contact page about a test run gets " (test run)" added to its subject, in the inbox and the owner's mail. When the message names a response, the label comes from that response's stored flag and from nothing the page says. A question names no response, so one sent from the test link is labelled from the page (owner's decision, 2026-12-16): the test link is kept across the survey's own links (header, thanks page, contact page and back), the contact page says "Test run", and the form sends `pmw_test`. The flag only labels a subject. It is ignored outside the survey's category and decides nothing about any response.

## Changing the instrument

Edit `services/api/internal/pmworkflow/instrument.go`. Any change a respondent can see means bumping `FormVersion`; any change to the consent paragraphs means bumping `ConsentVersion`. A task whose meaning changes gets a new id. Ids are never reused.

## Withdrawal

`WithdrawPmWorkflowResponse` (admin) deletes the respondent row, which cascades to every answer, the contact and the review history, and writes a tombstone with the id, form version, submit time, who withdrew it and how the request arrived.
