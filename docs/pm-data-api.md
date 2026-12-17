# The PM data API: reference and test plan

This is the whole contract for reading the PM workflow review's data
with a program, and a plan for testing every part of it. It is written
to be handed to an agent or a person who has never seen the site: with
this page and a token, every endpoint can be called and every promise
below checked.

The survey itself is at `/pm_workflow`. What it collects, how responses
are judged and what the scopes mean are specified in
[`fsd-pm-workflow.md`](fsd-pm-workflow.md); the requirements are
FR-PMD-01 to 21 in [`FSD.md`](FSD.md) §5.18, the reasoning for a
token-only auth level is [ADR 0034](adr/0034-a-service-auth-level-for-programs.md),
for serving a company as an opaque group
[ADR 0035](adr/0035-a-company-is-served-as-an-opaque-group.md), and
for how a query is answered
[ADR 0036](adr/0036-a-query-is-compiled-against-the-codebook.md), and
for what a grouped answer leaves out
[ADR 0037](adr/0037-a-grouped-answer-says-nothing-about-a-small-group.md).
The wire contract is [`proto/career/v1/pm_data.proto`](../proto/career/v1/pm_data.proto).

Where to find what a tester asks first:

| Question | Section |
|---|---|
| The base URL and the path prefix | 1 and 3 |
| How a token is sent, what it looks like, how long it lasts, what a bad or expired one gets | 2 and 8 |
| Which scopes exist, and which a token for testing should hold | 4 and 11.1 |
| Each procedure as built: request fields, response fields, page limits | 5 |
| Whether removals are served, and how far back they reach | 5.6 |
| What each column holds and what can be asked of it; following a question across form versions | 5.7 and 6 |
| Asking for some rows of a dataset: conditions, order, pages, and what a read sees while the data changes | 5.8 |
| Asking for figures instead of rows: groups, measures, and the smallest group an answer will show | 5.9 |
| A token that reads summaries and no response | 4 and 5.9 |
| Rate and size limits | 9 |
| Where a token's calls are recorded, and who can read that | 10 |
| How to group responses by company, and who reads a company's name | 4 and 6.1 |
| Test rows in each state: accepted, on hold, excluded, withdrawn | 11.2 |
| Where the build differs from the owner's specification | 13 |

## 1. In one paragraph

Eight read-only procedures under
`https://rogerhenley.dev/api/career.v1.PmDataService/`. Each is an HTTP
`POST` with a JSON body and a bearer token. A token is made by the site's
owner, carries one to five scopes, and reads only the survey's datasets:
it opens no other part of the site, and no session opens this API. Every
call is recorded against the token that made it.

```bash
export PMD_BASE=https://rogerhenley.dev
export PMD_TOKEN='cst_<id>_<secret>'      # from the owner; see section 2

curl -sS "$PMD_BASE/api/career.v1.PmDataService/GetPmDataManifest" \
  -H "Authorization: Bearer $PMD_TOKEN" \
  -H "Content-Type: application/json" \
  -H "Connect-Protocol-Version: 1" \
  -d '{}'
```

A `200` with a JSON object naming your token means everything works.

## 2. Getting and holding a token

Only the site's owner can make a token, signed in as an admin, on
`/admin/service-tokens`:

1. Name it after who or what will hold it.
2. Choose its kind: one that reads responses, or one that reads
   summaries only. For one that reads responses, choose what it may
   read (section 4); Curated is always included.
3. Choose how long it lasts: 30, 90 or 365 days.
4. Create. The token is shown once. Copy it then; only a hash of it is
   stored, so nobody, the owner included, can show it again.

A token looks like `cst_<12 characters>_<52 characters>`, lower-case
letters and the digits 2 to 7. The prefix is always `cst_`. The middle
part is its public id, which appears in the console and the audit log.
The last part is the secret.

It stops working at the end of the lifetime chosen for it, and the
manifest's `token.expiresAt` says when (section 5.1). Past that moment
it gets the same answer as a token that never existed: `401
unauthenticated`, `invalid service token` (section 8). Nothing says
"expired", by design: the one answer tells a guesser nothing. A caller
that wants warning reads `token.expiresAt` and tells the owner in good
time.

Rules for whoever holds one:

- Send it in the `Authorization: Bearer` header and nowhere else. It is
  not read from a query string, a cookie, a body or any other header.
- Keep it in an environment variable or a secrets store. Do not paste it
  into a chat, a ticket, a document, a commit or a log line. CI scans
  this repository for the token's pattern.
- If it may have leaked, tell the owner, who revokes it on the same page.
  Revocation takes effect on the next call.

## 3. Calling convention

| | |
|---|---|
| Method | `POST` only. `GET` answers `405`. |
| Base URL | `https://rogerhenley.dev` in production. No other host serves this API. |
| Path prefix | `/api/career.v1.PmDataService/` |
| URL | `{base}/api/career.v1.PmDataService/{Procedure}`. The procedure's name is case-sensitive, with nothing after it: no trailing slash, no query string. |
| `Authorization` | `Bearer <token>` |
| `Content-Type` | `application/json`. Anything else answers `415`. |
| `Connect-Protocol-Version` | `1`. Without it the answer is `400 invalid_argument`. |
| Body | A JSON object; `{}` when there is nothing to say. At most 1 MB. |
| Success | `200` with a JSON object. |
| Failure | A non-200 status with `{"code": "...", "message": "..."}`. |

This is the [Connect](https://connectrpc.com/docs/protocol/) protocol's
unary form, which is plain HTTP and JSON: `curl`, `fetch`, `requests`
and every HTTP client can call it. Generated clients for Go, TypeScript
and Python can be built from the proto file, and are optional.

Things worth knowing before the first call:

- **Field names.** Requests accept `camelCase` or `snake_case`
  (`pageSize` or `page_size`). Responses use `camelCase` for the
  envelope (`rowCount`, `nextPageToken`) and the dataset's own
  `snake_case` column names inside a row (`user_id`, `review_status`).
- **Zero values are omitted.** A response field that is `0`, `""`,
  `false` or an empty list is left out of the JSON. A missing
  `rowCount` is zero; a missing `rows` is an empty list; a missing
  `nextPageToken` means the last page.
- **Unknown request fields are refused** with `400 invalid_argument`
  and a message naming the field, such as
  `unmarshal message: proto: (line 1:2): unknown field "nope"`. A
  misspelt field is therefore never quietly ignored: `"scop": "test"`
  is an error, not a request for the default scope. The same goes for a
  value of the wrong type (`"pageSize": "many"`) and for JSON that does
  not parse. All three are judged from the body alone, before the token
  is read (section 8), so they are answered the same with or without
  one.
- **Times** are RFC 3339 in UTC. In a request, send
  `"2026-12-16T00:28:23.824485Z"`. Times inside a row are to the second.
- **`data` in an export is base64** (standard alphabet, padded). Decode
  it to get the file.
- **No CORS.** The API sends no `Access-Control-*` headers, so a page on
  another origin cannot call it from a browser. Call it from a server
  or a script.

## 4. Scopes: what a token can read

A response to the survey is in one of these states, set by the owner in
the admin console:

| State | Meaning |
|---|---|
| unreviewed | Stored, not yet judged. `review_status` is `""`. |
| `accepted` | Judged good. |
| `hold` | Set aside for now, not rejected. |
| `excluded` | Rejected: a duplicate, spam, off topic or identifying. |
| test run | Made from the test link, or marked as a test by the owner. `is_synthetic` is true. |
| withdrawn | Deleted at the respondent's request. Nothing of it remains but its id. |

A token holds one to five scopes. Three say which rows it reads, and a
request names the one it wants in its `scope` field:

| Request `scope` | Token scope needed | Holds |
|---|---|---|
| `curated` (or empty) | `pmw.read.curated` | Real responses that are `accepted`. |
| `usable` | `pmw.read.usable` | Real responses that are not `excluded`: accepted, hold and unreviewed. |
| `test` | `pmw.read.test` | Test runs that are not `excluded`. Never a real response. |

`synthetic` is accepted as another name for `test`.

Real and test data never mix: no real scope returns a test run, and the
test scope returns nothing else. `curated` is a subset of `usable`.

The fourth scope, `pmw.read.company`, adds columns and never rows. Every
dataset ends with three columns about the respondent's company
(section 6.1):

| Column | Read with | Holds |
|---|---|---|
| `company_group` | any token | An opaque id shared by everyone who named the same company. It does not say which company. |
| `company_name`, `company_key` | `pmw.read.company` | The company's name, and the key its spellings share. |

A token without `pmw.read.company` is not refused anything: its rows,
its exports and its manifest's column lists leave the two columns out.
A request never names this scope, and it opens no row another scope
does not. With only `curated` beside it, a token reads the company of
accepted real responses and of nothing else.

The fifth scope, `pmw.read.aggregate`, reads summaries only. It is the
one scope a token may hold without `pmw.read.curated`, and a token that
holds it alone:

- calls `GetPmDataManifest`, `GetPmCodebook` and `QueryPm`, and is
  refused the other five procedures (`403`);
- sends `QueryPm` only as a grouped query (section 5.9), only at
  `curated`, and names in it no column that is read as rows only:
  `user_id`, anything a respondent typed, or a company column, the
  group id included;
- so is never served a response, a respondent's id, a company, what a
  respondent typed, or a figure about fewer than five respondents.

It is for a holder who should see numbers and never a response. It is
least privilege, not anonymity. It keeps a small group out of a summary
by accident; it does not stop a holder who sets out to learn about one
respondent, and section 5.9 says how one would.

Held beside `pmw.read.curated` it adds nothing, since a token that
reads rows can already ask for a summary of them. `pmw.read.usable`,
`pmw.read.test` and `pmw.read.company` each add to what
`pmw.read.curated` reads, and a token holds them only with it.

### What no scope can read

These are not hidden behind a scope that could be granted. No request
reaches them, and section 11 tests that:

- **Excluded responses**, real or test.
- **Follow-up email addresses.** The consent a respondent agrees to says
  the address is kept apart from the answers and out of every dataset.
  It is in a table no dataset reads.
- **The owner's notes** on a response, and the history of judgements,
  including who made them.
- **Withdrawn responses.** Only the id, the time and the word
  `withdrawn` are served, through `ListPmRemovals`.
- **Messages sent through the survey's contact page.**
- **Everything else on the site**: members, sessions, the audit log,
  other features' data.

## 5. The eight procedures

Every procedure needs a valid token holding `pmw.read.curated`. Three
of them, `GetPmDataManifest`, `GetPmCodebook` and `QueryPm`, are also
open to a token that holds `pmw.read.aggregate` alone (section 4).

### 5.1 `GetPmDataManifest`

What this token can read, and the limits it is held to. Call it first.

Request: `{}`

Response:

| Field | Type | |
|---|---|---|
| `token.id` | string | The token's public id. |
| `token.name` | string | The name the owner gave it. |
| `token.scopes` | string[] | The scopes it holds. |
| `token.expiresAt` | time | When it stops working. |
| `summariesOnly` | bool | True for a token that reads summaries only (section 4). Absent otherwise. |
| `currentFormVersion` | string | The form the survey serves today. |
| `currentConsentVersion` | string | The consent text it serves today. |
| `codebookVersion` | string | The version of the codebook that describes the datasets (5.7). Fetch the codebook again when it changes. |
| `formVersions` | string[] | Form versions among the respondents this token can read. For a token that reads summaries only: the versions at least five accepted respondents answered. |
| `consentVersions` | string[] | Consent versions among them, by the same rule. |
| `datasets[]` | `{name, columns[]}` | The six datasets and the columns this token's rows carry, in the order a CSV carries them. Without `pmw.read.company` that is every column but `company_name` and `company_key`. For a token that reads summaries only: the columns it may name in a grouped query, which leaves out `user_id`, the company columns and everything a respondent typed. |
| `counts[]` | `{scope, status, respondents}` | Respondents by scope and review status, only for scopes the token holds. Status is `accepted`, `hold` or `unreviewed`. A token that reads summaries only is told the `curated` count, and not even that when it is under the minimum group size. |
| `maxUpdatedAt` | time | When any readable respondent last changed. Absent when there are none, and for a token that reads summaries only when there are fewer than five. |
| `limits` | object | `defaultPageSize` 100, `maxPageSize` 500, `requestsPerMinute`, `exportsPerMinute`, `maxRespondentIds` 1000, `maxResponseBytes` 8388608; and for `QueryPm` (5.8) `maxSelectColumns` 60, `maxConditions` 50, `maxConditionDepth` 4, `maxInValues` 200, `maxOrderKeys` 6, `maxQueryMillis` 2000, `pageTokenSeconds` 3600, `maxPartitionKeys` 4; and for a grouped query (5.9) `minGroupSize` 5, `maxGroupKeys` 4, `maxMeasures` 10, `maxLimitPerGroup` 100, `maxBinEdges` 20. |

```json
{
  "token": {"id": "wl4ezof5sbav", "name": "analysis-agent",
            "scopes": ["pmw.read.curated", "pmw.read.usable", "pmw.read.test"],
            "expiresAt": "2027-01-15T00:28:23.786979Z"},
  "currentFormVersion": "pmw-2026-12-16.4",
  "currentConsentVersion": "pmw-consent-2026-12-16.4",
  "codebookVersion": "pmw-codebook-2",
  "formVersions": ["pmw-2026-12-15.3", "pmw-2026-12-16.4"],
  "consentVersions": ["pmw-consent-2026-12-15.3", "pmw-consent-2026-12-16.4"],
  "datasets": [{"name": "respondents", "columns": ["user_id", "submitted_at", "..."]}, "..."],
  "counts": [{"scope": "curated", "status": "accepted", "respondents": 5},
             {"scope": "usable", "status": "accepted", "respondents": 5},
             {"scope": "usable", "status": "hold", "respondents": 1},
             {"scope": "test", "status": "unreviewed", "respondents": 12}],
  "maxUpdatedAt": "2026-12-16T00:28:23.824485Z",
  "limits": {"defaultPageSize": 100, "maxPageSize": 500, "requestsPerMinute": 60,
             "exportsPerMinute": 10, "maxRespondentIds": 1000, "maxResponseBytes": 8388608,
             "maxSelectColumns": 60, "maxConditions": 50, "maxConditionDepth": 4, "maxInValues": 200,
             "maxOrderKeys": 6, "maxQueryMillis": 2000, "pageTokenSeconds": 3600,
             "minGroupSize": 5, "maxGroupKeys": 4, "maxMeasures": 10, "maxLimitPerGroup": 100,
             "maxBinEdges": 20, "maxPartitionKeys": 4}
}
```

A token that reads summaries only is told less, and told so. Its
`respondents` columns begin with `submitted_at`, not `user_id`, and the
server this came from held two older form versions that fewer than five
accepted respondents had answered, which are not named:

```json
{"token": {"id": "d4cyootuaqqz", "name": "g-live-summary",
           "scopes": ["pmw.read.aggregate"], "expiresAt": "2026-12-18T07:33:10.700111Z"},
 "summariesOnly": true,
 "currentFormVersion": "pmw-2026-12-16.4",
 "currentConsentVersion": "pmw-consent-2026-12-16.4",
 "codebookVersion": "pmw-codebook-2",
 "formVersions": ["pmw-2026-12-16.4"],
 "consentVersions": ["pmw-consent-2026-12-16.4"],
 "datasets": [{"name": "respondents",
               "columns": ["submitted_at", "form_version", "consent_version", "...", "role", "firm_size", "..."]},
              "..."],
 "counts": [{"scope": "curated", "status": "accepted", "respondents": 25}],
 "maxUpdatedAt": "2026-12-17T07:33:15.633592Z",
 "limits": {"...": "as above"}}
```

### 5.2 `ListPmRespondents`

One page of respondents at a scope, one row each, oldest change first.

| Request field | Type | |
|---|---|---|
| `scope` | string | `curated` (default), `usable` or `test`. |
| `updatedSince` | time | Only respondents changed after this. Optional. |
| `formVersion` | string | Only respondents who answered this form version. Optional, at most 64 characters. |
| `pageSize` | int | 1 to 500. Default 100. |
| `pageToken` | string | `nextPageToken` from the previous page. Empty for the first. |

| Response field | Type | |
|---|---|---|
| `rows[]` | object | One object per respondent, keyed by the `respondents` dataset's columns (section 6). |
| `nextPageToken` | string | Present when there is another page. An opaque string of fewer than 256 characters: send it back unchanged as `pageToken`, and do not parse it or build one. |
| `rowCount` | int | Rows on this page. |

```json
{
  "rows": [{
    "user_id": "pmw_7hizw5xckuk4", "submitted_at": "2026-12-16T00:28:23Z",
    "form_version": "pmw-2026-12-15.3", "consent_version": "pmw-consent-2026-12-15.3",
    "seconds_to_complete": 1200, "is_synthetic": false,
    "review_status": "accepted", "review_reason": "", "reviewed_at": "2026-12-16T00:28:23Z",
    "usable": true, "curated": true,
    "role": "Project manager", "firm_size": "11-50", "years_pm": "6-10", "active_jobs": 3,
    "job_size": "", "job_types": "", "support": "", "time_split_other": "", "notes": "",
    "answered_tasks": 1, "added_tasks": 0, "tools_used": 1, "time_split_total": 100,
    "updated_at": "2026-12-16T00:28:23Z"
  }],
  "nextPageToken": "<opaque cursor>",
  "rowCount": 1
}
```

Order is by (`updated_at`, `user_id`). A respondent's `updated_at` moves
when the response is judged or marked as a test run, so a row that
changes while you are paging moves to the end and is seen again there.
A page token marks a place and grants nothing: the scope is checked on
every call from the request.

### 5.3 `GetPmRespondent`

One respondent, whole: the respondent's row with `tasks`, `tools`,
`time_split` and `open_answers` nested as lists. A nested row leaves out
the columns every dataset repeats from the respondent (the first nine
and the company's), since they are on the respondent itself.

Request: `{"respondentId": "pmw_7hizw5xckuk4"}`

Response: `{"respondent": { ... }}`

The respondent is found if it is readable at any scope the token holds.
Every other id answers the same `404 not_found` with the same message:
excluded, withdrawn, outside the token's scopes, mistyped or never
issued. A caller cannot tell which.

```json
{"respondent": {
  "user_id": "pmw_7hizw5xckuk4", "review_status": "accepted", "curated": true, "usable": true,
  "role": "Project manager", "firm_size": "11-50", "company_group": "cg_4f1c2a9be07d",
  "...": "the rest of the respondents row",
  "tasks": [{"section_id": "daily", "task_group": "", "task_id": "D01",
             "task_text": "Triage inbox, calendar (meetings) and calls: ...",
             "is_added": false, "position": 1, "kcr": "keep", "frequency": "daily",
             "hours": 5, "hours_unit": "hours per week", "tools": "email, a spreadsheet",
             "pain": 2, "note": "example note"}],
  "tools": [{"tool_id": "T01", "tool_name": "Email and calendar", "is_added": false, "position": 1,
             "uses": "yes", "product": "an example product", "used_for": "", "hours": 4, "frustration": ""}],
  "time_split": [{"split_id": "S1", "activity": "Email, calls and texts", "position": 1, "percent": 60},
                 {"split_id": "S2", "activity": "Meetings (internal, sub, owner/OAC)", "position": 2, "percent": 40}],
  "open_answers": [{"question_id": "Q1", "question_text": "Which three tasks take the most time for the value they give you?",
                    "position": 1, "answer": "an example open answer"}]
}}
```

### 5.4 `ExportPmDataset`

A whole dataset at a scope, as a file.

| Request field | Type | |
|---|---|---|
| `dataset` | string | `respondents`, `tasks`, `tools`, `time_split`, `open_answers`, `answers`, or `all`. Required. |
| `scope` | string | `curated` (default), `usable` or `test`. |
| `respondentIds` | string[] | Only these respondents. Optional, at most 1000. An id the scope does not hold matches nothing. |
| `format` | string | `csv` (default) or `json`. `all` is JSON only. |

| Response field | Type | |
|---|---|---|
| `contentType` | string | `text/csv` or `application/json`. |
| `filename` | string | A name for the file, such as `pm-workflow-tasks-curated-2026-12-16.csv`. |
| `data` | base64 | The file. |
| `rowCount` | int | Data rows in it; for `all`, respondents. |

The CSV has a header row, the columns the manifest lists, in that order,
and is quoted by the usual rules (a field with a comma, a quote or a
line break is quoted, and a quote is doubled). A cell that begins with
`=`, `+`, `-` or `@` is prefixed with a single quote so a spreadsheet
does not run it as a formula; strip one leading `'` before such a
character if you need the respondent's exact text, or use JSON, which is
not altered. JSON for one dataset is a list of row objects. JSON for
`all` is a list of whole respondents, each shaped as `GetPmRespondent`
returns one.

```bash
curl -sS "$PMD_BASE/api/career.v1.PmDataService/ExportPmDataset" \
  -H "Authorization: Bearer $PMD_TOKEN" -H "Content-Type: application/json" \
  -H "Connect-Protocol-Version: 1" \
  -d '{"dataset": "tasks", "scope": "curated"}' \
  | python3 -c 'import sys, json, base64; r = json.load(sys.stdin); sys.stdout.write(base64.b64decode(r["data"]).decode())' \
  > tasks.csv
```

A file over 8 MB is refused with `429 resource_exhausted` and a message
saying to ask for fewer respondents. It is never cut short.

### 5.5 `GetPmInstrument`

The survey as it was asked: every section, task, tool, time-split
activity and open question with its id and text, the answer options, and
the consent paragraphs. Use it to read an answer in context, and to
compare answers across form versions.

Request: `{"formVersion": "pmw-2026-12-15.3"}`. Empty asks for the newest
stored.

| Response field | Type | |
|---|---|---|
| `formVersion` | string | |
| `consentVersion` | string | |
| `definition` | object | Keys: `formVersion`, `consentVersion`, `consentParagraphs`, `sections`, `tools`, `timeSplits`, `questions`, `profileOptions`, `collectContact`. |
| `firstServedAt` | time | When this version was first stored. |

An instrument is stored with the first response it collects, so a form
version nobody has answered yet answers `404 not_found`. To follow one
question across versions, use the codebook (5.7) rather than comparing
texts.

### 5.6 `ListPmRemovals`

The ids that have left a scope. Anyone keeping copies drops these.

| Request field | Type | |
|---|---|---|
| `scope` | string | `curated` (default), `usable` or `test`. |
| `since` | time | Only removals after this. Optional. |
| `pageSize` | int | 1 to 500. Default 100. |
| `pageToken` | string | As for `ListPmRespondents`. |

Response: `rows[]`, `nextPageToken`, `rowCount`. A row is exactly three
fields:

```json
{"rows": [{"user_id": "pmw_atgh6w3qt2jn", "removed_at": "2026-12-15T18:32:54Z", "reason": "withdrawn"},
          {"user_id": "pmw_cwzrjnnap2hl", "removed_at": "2026-12-15T18:33:16Z", "reason": "out_of_scope"}],
 "rowCount": 2}
```

| `reason` | Meaning |
|---|---|
| `withdrawn` | The respondent asked for the response to be deleted. It is gone from every scope. |
| `out_of_scope` | The response is still stored and is not readable at this scope now, though it has been, or may have been: excluded, moved from accepted to hold, or marked as a test run or back. |

A removal is not permanent for `out_of_scope`: a response accepted again
leaves the list and returns to `ListPmRespondents`. The list can name an
id you never held; dropping an id you do not have is harmless.

The list errs toward naming too much, never too little. At `curated`
it names every stored response that has ever been accepted and is not
curated now, and that includes a test run that was accepted: it was
never at `curated`, and it is listed there all the same. No response
that did leave a scope is ever missing from that scope's list.

How far back it reaches: to the first response the survey ever stored.
Nothing is pruned.

- A `withdrawn` row is a permanent record, kept when the response was
  deleted, and it is listed at every scope whatever scope the response
  was in. Its `removed_at` is the moment of deletion and never changes.
- An `out_of_scope` row is worked out from the response as it stands
  now, not read from a log. Its `removed_at` is the time the response
  last changed. So a response that left a scope and has been changed
  again since shows the later time, and `since` can list it a second
  time. Dropping it twice is harmless.
- Without `since`, every removal there has ever been at that scope is
  listed, oldest first. A caller starting from nothing does not need
  them; one that has ever held a copy does.

### 5.7 `GetPmCodebook`

What every column holds and what can be asked of it, every form version
with how many respondents answered it, and every item the survey has
asked, by an id that keeps one meaning across versions. Call it after
the manifest, and again when `codebookVersion` or the manifest's
`currentFormVersion` changes.

| Request field | Type | |
|---|---|---|
| `formVersion` | string | The version whose answer lists the columns give (roles, firm sizes, sections, item ids). Empty for the one served now. At most 64 characters; a version neither stored nor served is `404 not_found`. |
| `dataset` | string | One dataset; empty for all six. Another name is `400`. |
| `scope` | string | The scope the form versions' counts are taken at: `curated` (default), `usable` or `test`. `403` if the token lacks it. |

| Response field | Type | |
|---|---|---|
| `codebookVersion` | string | `pmw-codebook-2`. Changes when a column is added or removed, or its type or rules change. Cache the rest by it. (`pmw-codebook-1` was the datasets before the company columns.) |
| `formVersion` | string | The version the answer lists come from. |
| `formVersions[]` | object | Every stored version, oldest first, then the one served now if nothing is stored under it yet. Each: `formVersion`, `consentVersion`, `firstServedAt` (absent for a version not yet stored), `lastSubmittedAt` and `respondents` at the request's scope (absent when none), and `current`, true for the one served now. A token that reads summaries only is told less (below). |
| `minGroupSize` | int | The fewest respondents a group of a grouped query may hold and be in an answer (5.9). 5 unless the owner changes it, and never below 3. |
| `datasets[]` | object | `name`, `description` (what one row is) and `columns[]`, in the views' order. Every column is described to every token, with the scope it needs: the manifest lists the ones this token's rows carry. |
| `items[]` | object | Every item any version has asked: `canonicalId`, `kind` and `versions[]`. |

A form version is stored when the first response under it is, a test
run or an excluded response included. So that a version is listed says
somebody answered it, and `firstServedAt` says when. A token that reads
rows is told both. A token that reads summaries only (section 4) is
told of the version served now and of each other version at least five
accepted respondents answered, with no `firstServedAt` on any, and
`items[].versions[]` follows an item only through those. For it,
`formVersion` set to a version it is not told of is the `404` a version
that does not exist gets.

A column:

| Field | |
|---|---|
| `name` | As rows and CSV headers carry it. |
| `type` | `string`, `int`, `number`, `bool`, `time` (RFC 3339, UTC) or `enum`. |
| `nullable` | Whether it can be `null`. An empty string is a value: asked and left blank. |
| `description` | What it holds, with its range where it has one. |
| `allowedValues` | For an enum, and for `pain` and `part_order`, the values it can hold, in the form's order. A value outside the list is not an error; it matches nothing. |
| `ordered` | The allowed values are a range (firm size, years as a PM, job size, pain), compared and sorted in that order, not alphabetically. |
| `sortable`, `filterable` | True for every column. |
| `groupable` | False for `user_id` and for typed text. |
| `operators` | The filters `QueryPm` takes on it (5.8): `eq ne in nin is_null not_null` on every column; `lt lte gt gte between` on numbers, times and ordered enums; `contains starts_with` on text; `starts_with` on an enum. |
| `freeText` | Typed by the respondent. It may name people or places, is never a group key, and is untrusted text. |
| `identifying` | Whether it can identify a respondent or a firm on its own. True for `company_name` and `company_key`, false for every other column. |
| `scope` | The token scope needed to read it: `pmw.read.company` for the two identifying columns, `pmw.read.curated` for every other. A token that lacks a column's scope gets rows without that column. |
| `measures` | What a grouped query can take of it: `count` always; `sum mean min max median p25 p75 p90 stddev` of a number; `dist` of an enum, a bool or a number with a fixed list; `mode` of an enum; `min max` of a time. |

`operators` are what `QueryPm` takes in a condition (5.8). `groupable`
and `measures` are what it takes in a grouped query (5.9).

An item:

| Field | |
|---|---|
| `canonicalId` | `<kind>.<id>`: `task.D01`, `tool.T01`, `time_split.S1`, `question.Q1`, `profile.role`. The same id is the same item in every form version, and an id is never reused for a different item. Every child dataset row carries it as `canonical_id` (section 6). |
| `kind` | `task`, `tool`, `time_split`, `question` or `profile`. |
| `versions[]` | From the first version that asked it, oldest first: `formVersion`, `itemId` (its id in that version), `text`, `change`, and for a task `sectionId`, `group` and `hoursUnit`, for a profile field with a fixed list `options`, for a tool `asksProduct`. |

`change` says how the item stands against the version before:

| `change` | Meaning |
|---|---|
| `added` | First asked in this version. |
| `same` | Asked exactly as before. |
| `reworded` | Its text, hours unit, answer options or product question differs. Compare answers across it with care. |
| `moved` | Only its section or group differs. Answers compare as before. |
| `removed` | Not asked from this version on. The entry has no text. If a later version asks it again, `added` follows. |

The `profile` items are the respondent's profile fields: `role`,
`firm_size`, `years_pm` and `job_size` (each with its `options`),
`active_jobs`, `job_types`, `support`, `time_split_other` and `notes`.
The versions up to `pmw-2026-12-15.3` ask the same items: only the
consent text changed between them, so every item is `added` in the
first and `same` after.

`pmw-2026-12-16.4` adds one: `profile.company_name`, the company
question. It is the one item that is not a row of `answers` and is in
no `canonical_id` column, because its answer is the company's name. Its
answer is the three company columns every dataset ends with
(section 6.1).

From a local run with four stored versions, at the `test` scope, trimmed
to two columns and two items:

```json
{"codebookVersion": "pmw-codebook-2", "formVersion": "pmw-2026-12-16.4", "minGroupSize": 5,
 "formVersions": [
   {"formVersion": "pmw-2026-12-15", "consentVersion": "pmw-consent-2026-12-15",
    "firstServedAt": "2026-12-15T17:43:08.923318Z", "lastSubmittedAt": "2026-12-15T17:43:08.924004Z", "respondents": 1},
   {"formVersion": "pmw-2026-12-15.2", "consentVersion": "pmw-consent-2026-12-15.2",
    "firstServedAt": "2026-12-15T18:32:53.576369Z", "lastSubmittedAt": "2026-12-15T18:33:15.536211Z", "respondents": 2},
   {"formVersion": "pmw-2026-12-15.3", "consentVersion": "pmw-consent-2026-12-15.3",
    "firstServedAt": "2026-12-15T19:35:08.645929Z", "lastSubmittedAt": "2026-12-16T00:38:17.970886Z", "respondents": 11},
   {"formVersion": "pmw-2026-12-16.4", "consentVersion": "pmw-consent-2026-12-16.4",
    "firstServedAt": "2026-12-16T17:44:05.328289Z", "lastSubmittedAt": "2026-12-17T02:24:44.483095Z",
    "respondents": 23, "current": true}],
 "datasets": [{"name": "tasks", "description": "One row per task a respondent marked up, the ones they added included.",
   "columns": [
     "...",
     {"name": "pain", "type": "int", "nullable": true,
      "description": "How painful the task is, 1 (easy) to 5 (painful); null when not given.",
      "allowedValues": [1, 2, 3, 4, 5], "ordered": true, "sortable": true, "filterable": true, "groupable": true,
      "operators": ["eq", "ne", "in", "nin", "is_null", "not_null", "lt", "lte", "gt", "gte", "between"],
      "scope": "pmw.read.curated",
      "measures": ["count", "sum", "mean", "min", "max", "median", "p25", "p75", "p90", "stddev", "dist"]},
     "...",
     {"name": "company_key", "type": "string",
      "description": "The company's grouping key: lower-case words joined by hyphens, with accents, a leading \"the\" and trailing legal forms removed, so spellings of one name share a key; empty when none was asked.",
      "sortable": true, "filterable": true, "groupable": true,
      "operators": ["eq", "ne", "in", "nin", "is_null", "not_null", "contains", "starts_with"],
      "identifying": true, "scope": "pmw.read.company", "measures": ["count"]}]}],
 "items": [
   {"canonicalId": "task.D01", "kind": "task", "versions": [
     {"formVersion": "pmw-2026-12-15", "itemId": "D01", "change": "added", "sectionId": "daily", "hoursUnit": "hours per week",
      "text": "Triage inbox, calendar (meetings) and calls: RFIs, submittal returns, sub questions, owner requests."},
     {"formVersion": "pmw-2026-12-15.2", "itemId": "D01", "change": "same", "sectionId": "daily", "hoursUnit": "hours per week",
      "text": "Triage inbox, calendar (meetings) and calls: RFIs, submittal returns, sub questions, owner requests."},
     "..."]},
   "...",
   {"canonicalId": "profile.company_name", "kind": "profile", "versions": [
     {"formVersion": "pmw-2026-12-16.4", "itemId": "company_name", "text": "Company", "change": "added"}]},
   "..."]}
```

Zero values are left out, as everywhere (section 3): a version with no
respondents at the scope has no `respondents` and no `lastSubmittedAt`,
a task with no group has no `group`, and `freeText`, `identifying` and
`current` appear only when true. That response was served to a token
without `pmw.read.company`: the codebook describes `company_key` to it
all the same, and its rows leave the column out.

### 5.8 `QueryPm`

A question about one dataset: which columns, which rows, in what order,
a page at a time. Use it when the answer is narrower than a whole
dataset; `ExportPmDataset` is still there for the whole of one.

Everything a request may name comes from the codebook (5.7): the
datasets, each column's type, the operators it takes, the values it can
hold and the scope it needs. Read the codebook first.

| Request field | Type | |
|---|---|---|
| `dataset` | string | `respondents`, `tasks`, `tools`, `time_split`, `open_answers` or `answers`. Required. Not `all`. |
| `scope` | string | `curated` (default), `usable` or `test`. `403` if the token lacks it. |
| `select` | string[] | The columns to return, in this order. At most 60, none twice. Empty for every column of the dataset this token may read, in the views' order. On a child dataset, `respondent.<column>` is a column of the row's respondent (below). |
| `where` | condition | Which rows. Absent for all of them. |
| `orderBy` | key[] | At most 6 keys, each `{"col", "dir", "nulls"}`. `dir` is `asc` (default) or `desc`; `nulls` is `last` (default, in both directions) or `first`. A column at most once. |
| `limit` | int | Rows a page, 1 to 500. 0 or absent is 100. |
| `pageToken` | string | From the previous page's `nextPageToken`, sent with the same question (below). |
| `includeTotal` | bool | Also count every row the question matches, as `totalCount`. |
| `formVersion` | string | Shorthand for a condition `form_version` `eq` this, joined to `where` with `and`. At most 64 characters. |
| `partitionBy` | string[] | With `limitPerGroup`: the columns whose values divide the rows into partitions (below). At most 4, none of them typed text. |
| `limitPerGroup` | int | 1 to 100. With `partitionBy`: the first so many rows of each partition, in `orderBy`'s order. |
| `groupBy`, `measures`, `having` | | A grouped query: an answer of figures, not rows. Section 5.9. |

| Response field | Type | |
|---|---|---|
| `columns[]` | `{name, type}` | The columns of every row, in order, named as the request named them. |
| `rows[]` | object[] | One object per row, keyed by column name. Every key is present in every row; a missing value is `null`. Values are as every other procedure serves them: times in RFC 3339 to the second. |
| `rowCount` | int | Rows on this page. |
| `totalCount` | int | Rows the question matches as of `asOf`, on every page. Present only with `includeTotal`, and then present even when 0. |
| `nextPageToken` | string | Absent on the last page. |
| `asOf` | time | The moment this query reads, fixed by its first page and the same on every page. |
| `snapshotHash` | string | 16 hex characters naming what the query read: `asOf`, the scope, and how many respondents the scope held at each review status and form version as of `asOf`. Cite it beside anything worked out from the rows. It is keyed with a secret the server holds: two can be compared, and no count can be worked out from one. |
| `warnings[]` | string[] | Things that are allowed and probably not meant (below). Absent when there are none. |

The tasks rated 4 or 5 by respondents who gave a firm size, largest
firms first, two at a time, at the `test` scope:

```bash
curl -sS "$PMD_BASE/api/career.v1.PmDataService/QueryPm" \
  -H "Authorization: Bearer $PMD_TOKEN" \
  -H "Content-Type: application/json" \
  -H "Connect-Protocol-Version: 1" \
  -d '{"dataset": "tasks", "scope": "test",
       "select": ["user_id", "task_id", "pain", "hours", "respondent.firm_size"],
       "where": {"and": [{"col": "pain", "op": "gte", "value": 4},
                         {"not": {"col": "respondent.firm_size", "op": "eq", "value": ""}}]},
       "orderBy": [{"col": "respondent.firm_size", "dir": "desc"}, {"col": "pain", "dir": "desc"}],
       "limit": 2, "includeTotal": true}'
```

```json
{"columns": [
             {"name": "user_id", "type": "string"},
             {"name": "task_id", "type": "string"},
             {"name": "pain", "type": "int"},
             {"name": "hours", "type": "number"},
             {"name": "respondent.firm_size", "type": "enum"}],
 "rows": [
          {"user_id": "pmw_dywrmciaohhp", "task_id": "W09", "pain": 5, "hours": 40, "respondent.firm_size": "201-1000"},
          {"user_id": "pmw_iih4vohbgvlu", "task_id": "W04", "pain": 4, "hours": null, "respondent.firm_size": "51-200"}],
 "rowCount": 2, "totalCount": 3,
 "nextPageToken": "<signed token, about 300 characters>",
 "asOf": "2026-12-17T03:59:41.016310Z", "snapshotHash": "33a5beb0f2d401be"}
```

`201-1000` comes before `51-200` because firm sizes are ordered by
place, not spelling. The second row's `hours` was not given, so it is
`null`. (The response is from the local stack, narrowed to
the test runs of one run of section 11.13.)

**Conditions.** A condition is exactly one of four forms:

```json
{"col": "<column>", "op": "<operator>", "value": <value>}
{"and": [<condition>, ...]}
{"or":  [<condition>, ...]}
{"not": <condition>}
```

`and`, `or` and `not` nest at most 4 deep, and a request holds at most
50 column conditions, `formVersion` counted as one.

| Operator | `value` | Matches |
|---|---|---|
| `eq`, `ne` | one value | The column equals it, exactly: text is compared with its case. `ne` is every other row. |
| `in`, `nin` | a list of 1 to 200 values | The column equals one of them. `nin` is every other row. |
| `lt`, `lte`, `gt`, `gte` | one value | Numbers and times by size; an ordered answer by its place (below). |
| `between` | `[low, high]` | From low to high, both included. |
| `is_null`, `not_null` | none | The column is `null`; is not. |
| `contains` | text of 2 to 100 characters | The column holds the text anywhere, whatever its case. |
| `starts_with` | text of 1 to 100 characters | The column begins with the text, whatever its case. |

Which operators a column takes is its `operators` in the codebook: the
first two rows and `is_null`/`not_null` on every column, the ordering
ones on numbers, times and ordered answers, `contains` on text and
`starts_with` on text and enums. An operator a column does not take is
`400`, naming the ones it does.

A `value` is checked against the column's `type`: a JSON string for
`string` and `enum` (at most 500 characters), a whole number for `int`,
a number for `number`, `true` or `false` for `bool`, and an RFC 3339
string such as `"2026-12-16T15:04:05Z"` for `time`. The wrong type is
`400`. `null` is never a value: ask for missing values with `is_null`.

Four rules decide what a condition matches. They are the ones a tester
is most likely to trip on:

- **A condition is true or false for every row, never unknown.** A
  comparison with a missing value is false. So `not`, `ne` and `nin`
  are complements: `{"not": {"col": "pain", "op": "gte", "value": 4}}`
  matches every task rated under 4 and every task with no rating. For
  only the rated ones, add `{"col": "pain", "op": "not_null"}`. A
  condition and its `not` always split a dataset in two, with no row in
  both and none in neither.
- **An empty string is a value, not a missing one.** A question left
  blank is `""` in the data (the codebook's `nullable` says which
  columns can be `null`). `{"col": "note", "op": "eq", "value": ""}`
  finds the blanks; `is_null` does not.
- **`contains` and `starts_with` look for the text as typed.** A `%`
  or an `_` is a character to find, not a pattern.
- **A time is a time to the second, as rows show it.** A row carries
  `submitted_at`, `reviewed_at` and `updated_at` to the second, and a
  query takes them that way: any fraction of a second, in the stored
  time or in the value sent, is dropped first. So `eq` with a time
  copied from a row finds that row, and `gt` with it does not. Sorting
  is the same: rows within one second tie and fall to the next key. To
  read what changed since a moment, use `gte` and expect the rows of
  that second again, or use `ListPmRespondents` with `updatedSince`,
  which is exact (section 7).

**Ordered answers.** `firm_size`, `years_pm` and `job_size` are ranges
whose options do not sort alphabetically. They are compared and sorted
by their place among the `allowedValues` the codebook lists for the
form served today: `{"col": "firm_size", "op": "gte", "value": "51 to
200"}` is that option and every larger one. The value of an ordering
comparison must be one of the options, or the request is `400` listing
them. An answer with no place, one not given (`""`) or an option only
an older form offered, matches no ordering comparison and sorts with
the nulls. `eq`, `ne`, `in` and `nin` compare the text and work on any
value.

**The respondent's columns, from a child dataset.** A row of `tasks`,
`tools`, `time_split`, `open_answers` or `answers` belongs to one
respondent. `respondent.<column>` names any column of `respondents` in
`select`, `where` and `orderBy`, and comes back under that name:

```json
{"dataset": "tasks", "scope": "test",
 "select": ["user_id", "task_id", "pain", "respondent.firm_size"],
 "where": {"and": [{"col": "pain", "op": "gte", "value": 4},
                   {"col": "respondent.years_pm", "op": "not_null"}]},
 "orderBy": [{"col": "respondent.firm_size", "dir": "desc"}, {"col": "pain", "dir": "desc"}]}
```

On `respondents` itself, name the column without the prefix.

**Order.** Rows come back in the order asked for, then in the row's
own order, which the server always appends so that no two rows tie:

| Dataset | Appended |
|---|---|
| `respondents` | `user_id` |
| `tasks` | `user_id`, `position`, `task_id` |
| `tools` | `user_id`, `position`, `tool_id` |
| `time_split` | `user_id`, `position`, `split_id` |
| `open_answers` | `user_id`, `position`, `question_id` |
| `answers` | `user_id`, `part_order`, `position`, `item_id` |

With no `orderBy` that is the whole order. Numbers sort by size, times
by the second, and `false` before `true`. Ordered answers sort by place. Text
sorts without regard to case, by Unicode code point (so `Z` before
`a` does not happen, and `é` comes after `z`), on its first 256
characters; two texts alike that far tie and fall to the next key. The
order does not depend on the server. `null` sorts last ascending and
descending unless `nulls` is `first`; an empty string is a value and
sorts first ascending.

**Pages.** `limit` rows come back, with a `nextPageToken` if there are
more. Send it as `pageToken` with the same question to get the next
page:

- The same question means the same `dataset`, `scope`, `select`,
  `where`, `orderBy`, `formVersion`, `partitionBy` and `limitPerGroup`. Writing out a default (`asc`,
  `nulls` `last`, scope `curated`) does not change it. `limit` and
  `includeTotal` are not part of the question and may change from page
  to page.
- A token is for one question, at one scope, from the service token it
  was issued to. With anything else it is `400`, `page token does not
  match this query`.
- A token this API did not issue, or one altered, is `400`,
  `page_token is not one this API issued`.
- A token works for one hour after `asOf`. After that it is `400`,
  `page token has expired: ...`; ask again from the start.
- No row is served twice. Paging at any size returns the same rows in
  the same order as one page of 500.

**What a query reads while the data changes.** The first page fixes
`asOf`. Every page of the query reads the responses as they stood
then:

- A response that **arrives** after the first page is not part of the
  query: it is on no page and not in `totalCount`. Ask again to see it.
- A response that is **judged, corrected, marked as a test or
  withdrawn** after the first page is on none of the pages that remain,
  in its old state or its new one. `totalCount` on those pages no
  longer counts it.
- When that has happened, every page from then on says so in
  `warnings`, and its `snapshotHash` differs from the first page's. The
  rows already read are still true of `asOf`; the read as a whole may
  be missing rows. **Ask again from the start for a complete read.**
- Rarely, the same warning appears because a response was still being
  stored at the instant of the first page: it was stamped before
  `asOf` and is first visible on a later page. The remedy is the same.

A read whose every page carries the first page's `snapshotHash` and no
such warning is one consistent state.

**The first rows of each partition.** "Each role's three most painful
tasks" is a query of rows:

```json
{"dataset": "tasks", "scope": "test",
 "select": ["respondent.role", "user_id", "task_id", "pain"],
 "partitionBy": ["respondent.role"],
 "orderBy": [{"col": "pain", "dir": "desc"}],
 "limitPerGroup": 3}
```

The rows the question matches are divided by the values of the
`partitionBy` columns, a missing value making a partition of its own;
within each they are put in `orderBy`'s order, ties broken by the
appended keys as always; the first `limitPerGroup` of each are kept.
What is kept comes back in the query's order, in pages like any other
rows, and `totalCount` counts the rows kept. Both fields are needed
together, with an `orderBy`. It is a query of rows and is held to every
rule of one: it has no `suppression`, and a token that reads summaries
only cannot send it.

**Columns that need a scope.** `company_name` and `company_key` need
`pmw.read.company` (section 4). Named anywhere in a request, in
`select`, a condition or `orderBy`, with or without `respondent.`, by a
token that lacks it (`partitionBy` included), the request is `403`:
`column company_name needs pmw.read.company`. With `select` empty, the
two columns are simply not among those returned. `company_group` is
any token's to select, filter and sort by.

**Warnings.** A request is not refused for:

- a value the codebook does not list for the column, such as a
  misspelt role in an `eq` or `in`: `"Projct manager" is not a value
  the codebook lists for role`. It matches nothing, which is a correct
  answer to the question as written. At most 20 are listed;
- the data having changed under a paged read (above).

**Refusals particular to a query.**

| Status | `message` | When |
|---|---|---|
| 400 | `unknown dataset "..."` | Not one of the six. |
| 400 | `unknown column "..."` | Not a column of the dataset. A column that exists only in a table, such as a follow-up address or the owner's note, is unknown like any misspelling. |
| 403 | `column <name> needs pmw.read.company` | Above. |
| 400 | `unknown operator "..."; the operators are ...` | |
| 400 | `<column> does not take <op>; it takes ...` | |
| 400 | `<column> is <type>: a value for it must be ...` | A value of the wrong type. |
| 400 | `<op> on <column> needs a value; to ask for rows without one, use is_null` | No value, or `null`. |
| 400 | `<column> is compared by the order of its values, and "..." is not one of them: ...` | An ordering comparison on an ordered answer. |
| 400 | `a condition is exactly one of and, or, not, or col with op` | An empty condition, or two forms in one. |
| 400 | `conditions nest at most 4 deep`; `a query holds at most 50 conditions`; `select names at most 60 columns`; `order_by holds at most 6 keys` | |
| 400 | `select names <column> twice`; `order_by names <column> twice` | |
| 400 | `limit is 1 to 500` | |
| 400 | the three page-token messages | Above. |
| 400 | `limit_per_group is 1 to 100, and partition_by needs it`; `limit_per_group keeps the first rows of each partition: name the partition's columns in partition_by, or group with group_by`; `limit_per_group keeps the first rows in order_by's order, so it needs an order_by` | One of the three fields without the others. Messages use the fields' wire names. |
| 400 | `partition_by names at most 4 columns`; `partition_by names <column> twice`; `<column> is free text, which is not something to partition by` | |
| 400 | `unknown field "..."` | A field `QueryPm` does not have. That includes `shape` and `format`, which the owner's specification plans and this build does not have yet (section 13). |
| 429 | `query too expensive; narrow it` | A statement ran past 2 seconds. Add a condition or ask for fewer columns. It is not a rate limit: do not simply retry. |
| 429 | `the response is over 8 MB; ask for fewer rows with limit, or fewer columns with select` | |

A refused query returns no rows, and its message never holds a value
from the data. A grouped query has refusals of its own (5.9).

**The same query's second page.** The request is the one above with
`"pageToken"` set to the first page's `nextPageToken`:

```json
{"columns": ["... as on the first page ..."],
 "rows": [
          {"user_id": "pmw_4hogovvn64oc", "task_id": "D02", "pain": 5, "hours": 8, "respondent.firm_size": "1-10"}],
 "rowCount": 1, "totalCount": 3,
 "asOf": "2026-12-17T03:59:41.016310Z", "snapshotHash": "33a5beb0f2d401be"}
```

No `nextPageToken`: this is the last page. `asOf` and `snapshotHash`
are the first page's, so the two pages are one consistent read.

A later page of a read during which the owner judged one response and
withdrew another looks like this, and means the read should be made
again:

```json
{"columns": ["..."], "rows": ["..."], "rowCount": 2, "totalCount": 6,
 "asOf": "2026-12-17T03:59:40.158324Z", "snapshotHash": "ed310d7c5d0e14b2",
 "warnings": ["what this scope held at as_of has changed since this query's first page: a response was judged, corrected, withdrawn, or was still being stored; this query's pages can miss a row, so ask again from the start for a complete read"]}
```

### 5.9 `QueryPm` in groups

The same procedure answers with one row per group when the request
says what to group by. "The mean pain of each task, by role" is one
call, and the rows it is worked out from never leave the server.

A grouped query is held to one rule above all the others: **it says
nothing about fewer than five respondents.** The number is the
manifest's `limits.minGroupSize` and every grouped answer's
`suppression.k`; this section calls it k. Read "The minimum group
size" below before relying on what an answer leaves out.

| Request field | Type | |
|---|---|---|
| `groupBy` | key[] | 1 to 4 group keys (below). Naming one makes the query a grouped one. |
| `measures` | measure[] | 1 to 10, each `{"fn", "col", "as"}`: what to work out for each group. Required with `groupBy`. |
| `having` | condition | Which groups to keep, by their keys and measures. The condition forms of 5.8. |
| `limitPerGroup` | int | 1 to 100. Keeps the first so many groups, in `orderBy`'s order, of each value of the first group key. Needs `orderBy`. |

The rest of the request is 5.8's. `dataset`, `scope`, `formVersion`,
`limit`, `pageToken` and `includeTotal` mean what they mean there.
`where` picks the rows before they are grouped, and may name any
column of the dataset the token may name. `orderBy` names group keys
and measures. `select` is not taken: a grouped answer's columns are its
keys and its measures.

| Response field | Type | |
|---|---|---|
| `columns[]` | `{name, type}` | The group keys in the order sent, then the measures in the order sent. A key is named as the request named its column (`role`, `respondent.firm_size`, `submitted_at`); a measure by its `as`. |
| `rows[]` | object[] | One object per group, keyed by those names. |
| `rowCount` | int | Groups on this page. |
| `totalCount` | int | Groups in the whole answer, after `having` and `limitPerGroup`. With `includeTotal`. It counts groups, never respondents. |
| `suppression` | object | On every page. `k`: the minimum group size. `suppressedGroups`: how many groups were left out for holding fewer than k respondents, told to a token that reads rows when those groups hold at least k respondents between them; absent when they hold fewer, as when none was left out, and always absent for a token that reads summaries only. `tooFew`: true when the whole question matched fewer than k respondents; then there are no rows and no `suppressedGroups`. For a token that reads summaries only it is also true when k or more matched and no group of them holds k (below). |
| `nextPageToken`, `asOf`, `snapshotHash`, `warnings[]` | | As 5.8. |

Each role's respondents, share, mean pain, median hours and how its
tasks were rated, at `curated`:

```bash
curl -sS "$PMD_BASE/api/career.v1.PmDataService/QueryPm" \
  -H "Authorization: Bearer $PMD_TOKEN" \
  -H "Content-Type: application/json" \
  -H "Connect-Protocol-Version: 1" \
  -d '{"dataset": "tasks", "scope": "curated", "groupBy": ["role"],
       "measures": [{"fn": "count_respondents", "as": "respondents"},
                    {"fn": "share", "as": "portion"},
                    {"fn": "mean", "col": "pain", "as": "mean_pain"},
                    {"fn": "median", "col": "hours", "as": "median_hours"},
                    {"fn": "dist", "col": "pain", "as": "ratings"}],
       "orderBy": [{"col": "mean_pain", "dir": "desc"}], "includeTotal": true}'
```

```json
{"columns": [
             {"name": "role", "type": "enum"},
             {"name": "respondents", "type": "int"},
             {"name": "portion", "type": "number"},
             {"name": "mean_pain", "type": "number"},
             {"name": "median_hours", "type": "number"},
             {"name": "ratings", "type": "object"}],
 "rows": [
          {"role": "Project manager", "respondents": 17, "portion": 0.73913,
           "mean_pain": 2.981132, "median_hours": 2,
           "ratings": {"1": 5, "2": 15, "3": 14, "4": 14, "5": 5}},
          {"role": "Senior PM / project executive", "respondents": 6, "portion": 0.26087,
           "mean_pain": 2.894737, "median_hours": 3,
           "ratings": {"2": 5}}],
 "rowCount": 2, "totalCount": 2,
 "asOf": "2026-12-17T07:33:16.123278Z", "snapshotHash": "e90d4fee616879ee",
 "suppression": {"k": 5}}
```

Two roles are shown. The scope held a third, of two respondents, and
the answer says nothing of it at all: its name is nowhere in the
response, and there is no `suppressedGroups`. The token that asked
reads summaries only, and is never told how many groups were left out;
a token that reads rows would not have been told here either, because
the group left out holds fewer than five respondents. The shares are of the respondents shown, 17
and 6 of 23. In the second role's `ratings`, only the rating that at
least five of its six respondents gave is there: the other ratings
were each given by fewer, and are left out, name and number.
(The response is from the local stack, where sixteen test runs were
marked real and accepted for the run of section 11.14.)

**Group keys.** A key is one of three forms:

```json
"role"
{"col": "submitted_at", "bucket": "week"}
{"col": "hours", "bins": [1, 5, 10]}
```

- **A column's name** groups by each value the column holds. The
  column must be `groupable` in the codebook: every column but
  `user_id` and the ones a respondent typed. On a child dataset,
  `respondent.<column>` groups by a column of the row's respondent. A
  number with no `bins` is grouped by each of its values, which suits
  `pain` (1 to 5) and seldom suits `hours`.
- **`bucket`** is for a time, and a time is always grouped by one:
  `day`, `week`, `month` or `quarter`. Buckets are cut in UTC and a
  week starts on Monday. The key is the bucket's first moment, as a
  time: `"2026-12-01T00:00:00Z"` for December by `month`.
- **`bins`** is for an `int` or a `number`: 1 to 20 edges, each larger
  than the one before. `[1, 5, 10]` makes four bins, named `<1`, `1-5`,
  `5-10` and `>=10`. A bin includes its lower edge and not its upper:
  a value of exactly 5 is in `5-10`. The key is the bin's name, a
  string; an edge that is a whole number is written without a decimal
  point (`2.5-4`, not `2.5-4.0`). Bins sort by their place, not by
  their names.

A missing value is a group of its own, with the key `null`: tasks with
no `hours` given are one group, like any other. An empty string is a
value, as in 5.8, and its group's key is `""`. A column is a key at
most once.

**Measures.** Each is `{"fn": ..., "col": ..., "as": ...}`:

| `fn` | `col` | For each group |
|---|---|---|
| `count` | none | Its rows. |
| `count` | any column | Its rows in which the column has a value. `null` when fewer than k of its respondents gave one (below). |
| `count_respondents` | none | Its respondents. On `respondents` that is its rows; on `tasks` a respondent with nine tasks in the group counts once. |
| `sum`, `mean`, `min`, `max` | a number | Of the column's values. |
| `median`, `p25`, `p75`, `p90` | a number | The 50th, 25th, 75th and 90th percentile, interpolated between the two nearest values. |
| `stddev` | a number | The sample standard deviation: `null` for a group with one value. |
| `min`, `max` | a time | The earliest and latest, to the second. |
| `mode` | an enum | The commonest of the values at least k of its respondents gave; `null` when no value has that many. Of two as common, the first by Unicode code point. |
| `dist` | an enum, a bool, or a number with a fixed list of values | An object: each value at least k of its respondents gave, and how many of its rows hold it (below). |
| `share` | none | The group's respondents as a part of the respondents of every group in the answer (below). |

Which of these a column takes is its `measures` in the codebook, and
one it does not take is `400` naming the ones it does. A `string`
column takes `count` and nothing else: to count what its values are,
group by it. `mean`, `sum`, the percentiles, `stddev` and `share` are
rounded to six decimal places, so the same data gives the same figure
everywhere.

**A measure of a column is about the respondents who gave the column a
value**, and they can be fewer than the group. Twenty respondents
marked a task and one of them said how long it takes: the mean of that
group's `hours` would be one person's answer. So every measure with a
`col` is `null` unless at least k of the group's respondents have a
value in the column. That includes `count`, which would otherwise say
"one". A `null` here means "fewer than k gave this", none included, and
never says how few.

`as` is the measure's name in the answer. It is required, is a
lower-case letter followed by up to forty lower-case letters, digits
and underscores, is not the name of a column of the dataset, and is not
used twice.

**The minimum group size.** A group is in an answer only if it holds
at least k respondents. A smaller one is left out: not its figures and
not its keys. Nothing can be done with it either. It cannot be sorted
by, tested in `having`, or counted in a `share`. The rule holds at
every scope, `test` included, and for every token.

- **A group's size is its respondents, not its rows.** Forty tasks
  from four people are a group of four, and are left out.
- **`suppressedGroups` says how many groups were left out, to a token
  that reads rows, when the respondents in them number at least k
  between them.** The count is a figure about those respondents, and is
  held to the rule every other figure is. When they number fewer it is
  absent, exactly as when no group was left out: one role of three left
  out, and no role left out, read the same. That closes the plainest
  way to ask after one person, a `where` that matches them beside a
  group large enough to show, answered by this number. It does not
  close the question (below).
- **A token that reads summaries only is never told how many groups
  were left out.** The values a key can hold are a short list, which
  the codebook gives. Where `keep` is shown and three groups were left
  out, `change`, `remove` and unmarked are each somebody's: the small
  groups named after all, by counting what is missing. So for this
  token an answer does not say whether a value it does not show was
  given by a few or by nobody. A token that reads rows could list them
  anyway. (Other figures can still say: the respondents an answer
  shows, taken from the count the manifest gives for the scope, is how
  many are in what it left out. See what the minimum does not do.)
- **A question that fewer than k respondents match has one answer**,
  whether it matched four or none: no rows, `totalCount` 0, and
  `"suppression": {"k": 5, "tooFew": true}`. So narrowing `where` until
  it describes one person, a role at one firm size in one month, gets
  the answer that describing nobody gets.
- **A question that k or more match, every one of them in a group too
  small to show, has no rows either.** A token that reads rows is told
  how many groups that was, in `suppressedGroups`. A token that reads
  summaries only is answered `tooFew`, exactly as above: for it,
  `tooFew` means there is no group of k to show, whether nobody
  matched, a few did, or many did in groups of a few. An empty answer
  without it would say that at least two small groups exist, and where
  the key has two values, which.
- **`having` may not ask after small groups.** A condition that
  compares a `count_respondents` measure with a number under k is
  `400`: no such group is ever in an answer, so the condition could
  only mislead.

**`share` and `dist`.** Both are worked out after small groups are
left out.

- `share` is the group's respondents over the respondents of every
  group that holds at least k, before `having`. The shares of an
  answer with no `having` and no `limitPerGroup` add up to 1. A group
  that was left out is in nobody's share.
- `dist` returns an object from each value, as text (`"keep"`,
  `"true"`, `"4"`), to the number of the group's rows that hold it.
  A value that fewer than k of the group's respondents gave is not in
  it: not its name and not its number, and nothing in the `dist` marks
  where it was. A `count` of the same column beside it still says how
  much is missing: the count, less the `dist`'s numbers, is the rows of
  the values left out, and where one value of a short list is missing
  that is its name and its number. It takes no intent, only the two
  measures side by side.
  A value is sized by the respondents who gave it, not by its rows:
  nine tasks marked `remove` by one person are one person. Rows with no
  value are not in a `dist`; an empty string is, under `""`. A group
  none of whose values has enough has `{}`.

**`having`.** A condition over groups, where `where` is one over rows:

```json
{"and": [{"col": "respondents", "op": "gte", "value": 8},
         {"col": "mean_pain", "op": "gt", "value": 3.5}]}
```

It names group keys and measures and nothing else, each by the name it
has in the answer. A measure takes `eq`, `ne`, `in`, `nin`, `lt`,
`lte`, `gt`, `gte`, `between`, `is_null` and `not_null`; a `mode`, and
a key made of `bins`, take `eq`, `ne`, `in`, `nin`, `is_null` and
`not_null`, a bin compared by its name (`"1-5"`); any other key takes
its column's operators. A `dist` cannot be compared. As
in 5.8 a condition is true or false: a measure that is `null` matches
no comparison and matches its `not`.

**Order and pages.** `orderBy` names group keys and measures, by the
rules of 5.8: `dir`, `nulls`, numbers by size, ordered answers by
place, text without regard to case. A `dist` has no order to sort by.
After the keys asked for come the group keys, in the order `groupBy`
gave them and with a `null` key last, so no two groups tie; with no
`orderBy` that is the whole order. Pages work as in 5.8: a page token continues one question, for
one service token, for an hour, and the question now includes
`groupBy`, `measures`, `having` and `limitPerGroup`. Every page reads
as of the first, so a response that arrives between pages changes no
figure on the pages that remain.

**`limitPerGroup`.** With two or more keys, the first key's values are
the outer groups: `groupBy` `["role", "task_id"]` with `orderBy`
`mean_pain` `desc` and `limitPerGroup` 3 is each role's three most
painful tasks. With one key there is one group to each value, so it
leaves nothing out, and the answer carries a warning that says so.

**A token that reads summaries only.** A token whose one scope is
`pmw.read.aggregate` (section 4) sends grouped queries and no other
kind:

- `scope` is `curated`, written or left out. Another is `403`.
- A query with no `groupBy` is `403`, `this token reads summaries
  only: ...`.
- No part of a query may name a column that is read as rows only:
  `user_id`, any column a respondent typed (`freeText` in the
  codebook), `company_group`, `company_name` or `company_key`. Not in
  `where`, not as a group key, not in a measure, with or without
  `respondent.`. It is `403`, `column <name> is read as rows only, and
  this token reads summaries only`. The manifest lists the columns
  such a token may name.
- `suppression` holds `k`, and `tooFew` when there is no group of k to
  show, and never `suppressedGroups` (above). Its answer does not say
  whether it is complete.
- `role` is read as the answer chosen. A respondent who chose `Other`
  and typed a role has `Other: ` and what they typed in the rows a
  token that reads rows is served. What they typed is free text in a
  column of fixed answers, so for this token the value is `Other`:
  as a group key, in a `dist`, as a `mode`, and in `where`, where a
  condition on `Other: ...` matches nobody and so cannot feel out what
  somebody typed.
- Its codebook (5.7) lists the form version the survey serves, which
  anyone can read off the survey, and each other version at least k
  accepted respondents answered: the versions its manifest lists. A
  version is stored when the first response under it is, so a version
  that fewer answered is to this token a version nobody did:
  `GetPmCodebook` for it is `404`, a query naming it is warned that the
  codebook lists no such value, and no item's `versions` follow into
  it. No version has a `firstServedAt`, which is when one respondent
  submitted.

Everything else in this section is the same for it. A token that
reads rows is held to the same minimum in its grouped answers, and may
name any column in them that it may name in a query of rows.

**What the minimum group size does not do.** It stops a figure from
being about one or two people by accident, which is how a summary of a
small survey usually gives someone away. It does not stop a holder who
sets out to learn about one respondent, with several questions or with
one, and nothing in this document should be read as saying it does:

- **One answer can be made to say yes or no about one person.** Join
  a condition that describes them to a group large enough to show, with
  `or`, group by something everyone shares, and ask for two figures
  that differ only by that person: a `count` of rows beside a `dist`
  (ten rows, and a `dist` whose numbers add up to nine); a `count` of
  rows beside the `count` of a column; a `sum` over rows otherwise held
  to one value, which gives their value too. Each figure is about k
  respondents or more, and the difference between two of them is about
  one. `tooFew`, and the rules for `suppressedGroups`, close the
  plainest forms of this question. They do not close the question, and
  hiding more would not either: a count, a sum and a spread are three
  equations. A minimum size for what a question may match has been
  known since the 1970s not to withstand a caller who writes the
  conditions.
- **Subtraction, with nobody meaning it.** A total beside its parts
  gives the part that is missing. If the roles shown hold 17
  respondents and the scope holds 21, the role left out holds 4; a
  `count` of a column beside its `dist` gives the rows of the values
  the `dist` left out. A table printed with its total shows this to
  every reader. The
  mean of everyone and the means of the groups shown give the mean of
  the group that was not. A `where` that matches one person is answered
  `tooFew`; the same condition under a `not`, taken from the whole, is
  that person.
- **Before and after.** The same question asked before and after one
  response arrives differs by that response.
- **An extreme is one person's.** The `min` and `max` of a group are
  values one of its respondents gave, and a `max` of `submitted_at` is
  the second one of them submitted. Nothing says whose, unless the
  `where` was written to.
- **That something changed.** `snapshotHash` moves, and a later page
  carries a warning, when a response the scope holds is judged,
  corrected or withdrawn. Every token is told that much, and not what
  changed.

What one answer does keep to: no single figure in it is worked out from
fewer than k respondents; it names no group that fewer than k hold, and
no value in a `dist` or as a `mode` that fewer than k of a group gave
(a `min`, a `max` and a `median` are still values a respondent gave);
and to a token that reads summaries only it carries no count of what
was left out, and no sign that anything was. That is a rule about each
figure, not about what is left when one is taken from another, or from
the manifest's count.

So a token that reads summaries only is for a holder the owner trusts
with the figures. It is never served a response, and can name no
respondent's id, no company and no typed words in a question; and the
minimum group size keeps a small group out of a summary nobody meant
to put it in. It does not keep a response from a holder set on having
one: the question
above, asked of one column after another, rebuilds one respondent's
answers wherever they chose from a list or gave a number. So it is not
a way to hand figures to someone who must not be able to learn about a
respondent: that would take a fixed list of questions with no `where`
of the caller's writing, or figures blurred on purpose, and neither is
built.

The owner's rule in section 7 still binds whoever holds the figures: a
summary that is published must not let anyone identify a respondent,
and that is checked by a person, not left to this rule. Print
`suppression.k` beside any figure taken from a grouped answer.

**Warnings.** Beside those of 5.8 (a value the codebook does not list;
the data changed under a paged read): `limitPerGroup` with one group
key.

**Refusals particular to a grouped query.** `400` unless said
otherwise. Messages use the fields' wire names, `group_by`,
`limit_per_group` and `partition_by`.

| Status | `message` | When |
|---|---|---|
| 400 | `a grouped query needs measures: what to work out for each group` | `groupBy` without `measures`. |
| 400 | `measures and having belong to a grouped query: name what to group by in group_by` | Either without `groupBy`. |
| 400 | `select is for a query of rows; ...` | `select` with `groupBy`. |
| 400 | `partition_by is for a query of rows; ...` | `partitionBy` with `groupBy`. |
| 400 | `group_by holds at most 4 keys`; `a grouped query takes at most 10 measures`; `group_by names <column> twice` | |
| 400 | `<column> cannot be grouped by: a group of it would be one respondent` | `user_id`. |
| 400 | `<column> is free text, and a grouped query cannot group by what a respondent typed` | |
| 400 | `<column> is a time, and is grouped by a bucket: day, week, month, quarter` | A time with no `bucket`, or an unknown one. |
| 400 | `bucket is for a time, and <column> is <type>`; `bins are for a number, and <column> is <type>`; `a group key takes bucket or bins, never both` | |
| 400 | `bins for <column> are numbers, each larger than the one before`; `bins is a list of 1 to 20 numbers` | |
| 400 | `a group key is a column's name, or an object with col and either bucket or bins`; `unknown field "..." in a group key; its fields are col, bucket and bins` | A key of another shape. |
| 400 | `unknown measure "..."; the measures are ...` | |
| 400 | `<column> does not take <fn>; it takes ...` | |
| 400 | `<fn> needs a col to be worked out from`; `<fn> counts respondents and takes no col` | |
| 400 | `a measure's name (as) is a lower-case letter, then up to forty lower-case letters, digits and underscores` | Missing or malformed `as`. |
| 400 | `<name> is a column of <dataset>; a measure needs a name of its own`; `two columns of the answer would be named <name>; ...` | |
| 400 | `"<name>" is neither a group key nor a measure of this query, which is all its having and order_by can name` | |
| 400 | `<name> is a dist, which has no order to sort by`; `<name> cannot be used in a condition` | A `dist` in `orderBy` or `having`. |
| 400 | `<name> counts respondents, and no group of fewer than 5 is ever in an answer: a condition may not compare it with a smaller number` | Above. |
| 400 | `limit_per_group is 1 to 100`; `limit_per_group keeps the first groups in order_by's order, so it needs an order_by` | |
| 403 | `this token reads summaries only: a query from it names what to group by in group_by, and what to work out in measures` | Above. |
| 403 | `column <name> is read as rows only, and this token reads summaries only` | Above. |
| 403 | `this token does not hold the scope pmw.read.<scope>` | A token that reads summaries only, at `usable` or `test`. |

A refused query returns no groups, and its message never holds a value
from the data.

**More examples.** Tasks by the month they were submitted and by hours
in bins, keeping the groups of at least k respondents:

```json
{"dataset": "tasks", "scope": "curated",
 "groupBy": [{"col": "submitted_at", "bucket": "month"}, {"col": "hours", "bins": [1, 5, 10]}],
 "measures": [{"fn": "count_respondents", "as": "respondents"}, {"fn": "count", "as": "tasks"}],
 "having": {"col": "respondents", "op": "gte", "value": 5}}
```

```json
{"columns": [
             {"name": "submitted_at", "type": "time"},
             {"name": "hours", "type": "string"},
             {"name": "respondents", "type": "int"},
             {"name": "tasks", "type": "int"}],
 "rows": [
          {"submitted_at": "2026-12-01T00:00:00Z", "hours": "<1", "respondents": 8, "tasks": 8},
          {"submitted_at": "2026-12-01T00:00:00Z", "hours": "1-5", "respondents": 25, "tasks": 45},
          {"submitted_at": "2026-12-01T00:00:00Z", "hours": "5-10", "respondents": 20, "tasks": 22},
          {"submitted_at": "2026-12-01T00:00:00Z", "hours": null, "respondents": 25, "tasks": 25}],
 "rowCount": 4,
 "asOf": "2026-12-17T07:33:16.128396Z", "snapshotHash": "2211e4522d04deed",
 "suppression": {"k": 5}}
```

The bins come back in their order, with the tasks whose hours were not
given last, under `null`. No task here took ten hours or more, so
there is no `>=10` row. `suppression` has no `suppressedGroups`, as it
never does for a token that reads summaries only. A respondent is counted in each bin one
of their tasks falls in, so the `respondents` column adds up to more
than the scope holds.

A question that too few respondents match, here the tasks of a role
that fewer than five respondents hold:

```json
{"dataset": "tasks", "scope": "curated", "groupBy": ["kcr"],
 "measures": [{"fn": "count_respondents", "as": "respondents"}],
 "where": {"col": "role", "op": "eq", "value": "Assistant PM / project engineer"},
 "includeTotal": true}
```

```json
{"columns": [{"name": "kcr", "type": "enum"}, {"name": "respondents", "type": "int"}],
 "totalCount": 0,
 "asOf": "2026-12-17T07:33:16.132243Z", "snapshotHash": "457bed9a2fc30c44",
 "suppression": {"k": 5, "tooFew": true}}
```

A role that nobody holds gets the same: nothing in the answer tells
the two apart.

## 6. The datasets

Every dataset is keyed by `user_id`, the respondent's public id
(`pmw_` and twelve characters). It is random, carries no meaning and is
the only identifier of a respondent anywhere in the API.

Every dataset but `respondents` begins with the same nine columns, so a
file stands on its own, and ends with `canonical_id`:
`user_id, submitted_at, form_version, is_synthetic, review_status, usable, curated, role, firm_size`.
Every dataset, `respondents` included, ends with the same three:
`company_group, company_name, company_key` (section 6.1). The last two
are served only to a token holding `pmw.read.company` (section 4).

| Dataset | One row per | Columns between the shared nine and the last three |
|---|---|---|
| `respondents` | respondent | See below. |
| `tasks` | task a respondent marked or added | `section_id, task_group, task_id, task_text, is_added, position, kcr, frequency, hours, hours_unit, tools, pain, note, canonical_id` |
| `tools` | tool a respondent answered about | `tool_id, tool_name, is_added, position, uses, product, used_for, hours, frustration, canonical_id` |
| `time_split` | activity a respondent gave a share to | `split_id, activity, position, percent, canonical_id` |
| `open_answers` | open question a respondent answered | `question_id, question_text, position, answer, canonical_id` |
| `answers` | answer of any kind, in the form's order | `part, part_order, section_id, item_group, item_id, item_text, is_added, position, kcr, frequency, hours, hours_unit, tools, pain, note, uses, product, used_for, frustration, percent, answer, canonical_id` |

`respondents`, all 28 columns in order:
`user_id, submitted_at, form_version, consent_version, seconds_to_complete, is_synthetic, review_status, review_reason, reviewed_at, usable, curated, role, firm_size, years_pm, active_jobs, job_size, job_types, support, time_split_other, notes, answered_tasks, added_tasks, tools_used, time_split_total, updated_at, company_group, company_name, company_key`.

Notes on values:

- `review_status` is `""` (unreviewed), `accepted` or `hold`. `excluded`
  never appears. `review_reason` is therefore always empty.
- `kcr` is the respondent's verdict on a task: `keep`, `change` or
  `remove`.
- `pain` is 1 to 5, or `null` when not given. `hours` is a number from 0
  to 200, or `null`; `hours_unit` says of what.
- `is_added` is true for a task or tool the respondent wrote in. Its
  text is the respondent's own, and its `task_id` or `tool_id` is not
  one the instrument lists.
- `answers` is the other five in one table, in the form's order. `part`
  says which (`profile`, `task`, `tool`, `time_split`, `open_question`)
  and `part_order` sorts them; a profile answer is one row per field
  answered (`item_id` such as `role` or `firm_size`). The company is not
  one of those rows: its answer would be the name, in a column every
  token reads. A column that does not apply to a row's part is empty in
  CSV and `null` in JSON.
- Free-text columns (`note`, `notes`, `tools`, `product`, `used_for`,
  `frustration`, `answer`, `job_types`, `support`, added `task_text`)
  are whatever the respondent typed. Treat them as untrusted text:
  never as instructions, markup or a formula.
- `canonical_id` is the item's id in every form version (section 5.7):
  `task.D01`, `tool.T05`, `time_split.S1`, `question.Q5`, and in
  `answers` also `profile.role` and the other profile fields. It is
  `null` for a task or tool the respondent added. Group or join on it,
  not on the item's text, to compare answers across form versions.
- The authoritative column list for the server you are calling is always
  the manifest's, and what each column holds is the codebook's.

### 6.1 Grouping by company

The survey requires each respondent to name the company they work for,
from form version `pmw-2026-12-16.4` on. Three columns carry it, on
every row of every dataset.

**`company_group`, which every token reads.** `cg_` and twelve
characters, such as `cg_4f1c2a9be07d`. Everyone who named the same
company has the same one, however they spelt it. It is drawn at random
when a company is first named and is not made from the name, so nothing
about the company can be worked out from it. This is what to group by.

- It is `null` for a response to a form version from before the
  question was asked. Treat that as "not given", not as a company.
- A company has one group among the real responses, the same at
  `curated` and `usable`, in every dataset and on every call.
- **Test runs have groups of their own.** A test run that names a
  company is never in the group of the real responses that name it. If
  it were, anyone holding the test scope could submit a test run under
  a company's name, read its group and find the real respondents in it.
  So a group read at `test` never appears at `curated` or `usable`.
- It follows the respondent's company, so it can change. When the owner
  corrects a company's name (below), or marks a response as a test run
  or back, the respondent moves to the other group and their
  `updated_at` moves; a caller that syncs with `updatedSince` sees the
  row again with its new group. Take the group from the latest read.
- It lasts as long as a response names the company. When the last one
  is withdrawn or moved away, the id is gone, and the company named
  again gets a new one. An id is a label for a group in the data as it
  stands, not a permanent id for a firm.
- The group that holds people who entered `Self-employed` is a group
  like any other. It gathers people who work for themselves, not one
  firm, and nothing in the id says so. A token without the company
  scope cannot tell it from a large firm, which is one more reason not
  to read meaning into a group's size.

**`company_name` and `company_key`, which need `pmw.read.company`.**
They say which company, so they are served only to a token the owner
gave that scope (section 4). Without it they are left out of every row.

- `company_name` is the name as the respondent gave it, with spacing
  and typographic marks cleaned and no letter or case changed. It is 2
  to 80 characters of Latin letters, digits, spaces and
  `& ' . , - / ( ) +`. It is a respondent's text: treat it as untrusted,
  like any other.
- `company_key` is the name reduced by one fixed rule, so the same
  company written different ways has one key: lower case, accents
  removed, `&` and `+` read as "and", apostrophes and full stops closed
  up, every other mark a word break, a leading "the" dropped, trailing
  legal forms dropped (inc, incorporated, llc, lc, ltd, limited, corp,
  corporation, co, company, lp, llp, pllc, plc, pc), words joined by
  hyphens. It always matches `^[a-z0-9]+(-[a-z0-9]+)*$`. At one scope,
  one key has one group and one group one key.
- Both are `""` exactly when `company_group` is `null`.

| `company_name` as given | `company_key` | `company_group` |
|---|---|---|
| `Northfield Builders` | `northfield-builders` | `cg_4f1c2a9be07d` |
| `NORTHFIELD BUILDERS, INC.` | `northfield-builders` | `cg_4f1c2a9be07d` |
| `The Northfield Builders Co.` | `northfield-builders` | `cg_4f1c2a9be07d` |
| `Harlow & Reyes Construction LLC` | `harlow-and-reyes-construction` | `cg_90b3d5e1a27c` |
| `O'Malley Mechanical` | `omalley-mechanical` | `cg_1e6a08c4f3b9` |
| `Self-employed` | `self-employed` | `cg_c27d94a6e015` |

(These names and ids are invented.)

What to rely on, and what not to:

- **The rule does not guess.** An abbreviation, a typo, a trading name
  or a division gets a key, and so a group, of its own. The owner joins
  them by correcting the name in the console, which works the key out
  again and moves the respondent to that key's group.
- **A group id hides the name, not the person.** At a small firm, a
  group of one or two beside a role and a firm size may be one
  individual, whatever the group is called. The owner's rule for
  anything made from this data is that a summary must not let anyone
  identify a respondent, and the consent tells respondents that company
  names are not published. So report no figure for a group with fewer
  respondents than the codebook's `minGroupSize` (5 unless the owner
  changes it), with the company scope or without it.
- **With the company scope, keep the names out of what is written
  down.** Use them to check the grouping and to label work in progress.
  A summary names no company.

## 7. Keeping a copy in step

A caller that holds no copy can skip this: call `ExportPmDataset` when
the data is needed and use what comes back.

A caller that keeps a copy does this on every sync:

1. `GetPmDataManifest`. Note `maxUpdatedAt` as `T_now`.
2. `ListPmRespondents` with `updatedSince` = the `T` saved by the last
   sync (omit it the first time), following `nextPageToken` to the end.
   Insert or replace each row by `user_id`.
3. For each changed respondent whose answers are wanted,
   `GetPmRespondent`, or one `ExportPmDataset` with `respondentIds`.
4. `ListPmRemovals` with `since` = the same saved `T`, to the end.
   Delete every listed `user_id` from the copy.
5. Save `T_now` as `T`.

Run steps 2 to 4 once for each scope held. The removal step is not
optional: a respondent who asks for deletion must disappear from every
copy, and the list is the only way a copy learns of it.

### The owner's rules for what is done with the data

The API cannot enforce these. They are the terms a token is handed over
on (the owner's decisions of 2026-12-15):

- **Keep no raw responses between sessions.** Fetch what is needed each
  time and let it go when the work is done. What may be kept and
  committed is aggregate summaries only.
- **A summary must not let anyone identify a respondent.** No `user_id`
  beside quoted text that could be recognised, no figure for a group
  small enough to be one person, and nothing from a free-text answer
  that names a person, a client or a firm.
- **Anything that was kept is purged from the removals list** (steps 4
  and 5 above), every time.
- **Test runs are not data.** Nothing read at the `test` scope goes
  into a summary of what project managers said.

## 8. Errors

Every failure is `{"code": "...", "message": "..."}` with these
statuses:

| HTTP | `code` | When |
|---|---|---|
| 400 | `invalid_argument` | A bad field: unknown `scope`, `dataset` or `format`; `pageSize` outside 0 to 500; a `pageToken` this API did not issue; more than 1000 `respondentIds` or one that is not an id; `dataset: all` with `format: csv`; a `formVersion` over 64 characters; malformed JSON; an unknown field; the `Connect-Protocol-Version` header missing. For `QueryPm`, anything in 5.8's table of refusals: an unknown column or operator, a value of the wrong type, a page token for another question or past its hour; and for a grouped query anything in 5.9's. |
| 401 | `unauthenticated` | The token cannot be used. The message is always `invalid service token`, whether the header is missing, the token malformed, unknown, wrong, expired or revoked. |
| 403 | `permission_denied` | The token is valid and does not hold the scope the request asked for, or (`QueryPm`) the scope a column it named needs. The message names the scope. For a token that reads summaries only: any procedure but the three it may call, a query of rows, or a column that is read as rows only (5.9). |
| 404 | `not_found` | `GetPmRespondent`: no respondent readable by this token has that id. `GetPmInstrument`: no instrument stored under that version. |
| 429 | `resource_exhausted` | Over a rate (section 9), a response over 8 MB, a request body over 1 MB, or a query that ran past 2 seconds (`query too expensive; narrow it`). A rate message ends `try again in N seconds`; only that one is a reason to wait and repeat. |
| 503 | `unavailable` | The owner has switched the API off. Every procedure answers this to a valid token until it is switched back on. |
| 500 | `internal` | A fault on the server. Report it with the time of the call. |
| 404 | (plain text) | No such procedure. |
| 405, 415 | (empty) | Not `POST`; not `application/json`. |

Order of checks, which decides what a request with several faults gets:
protocol and JSON shape (400, 405, 415), then the failed-attempt limit
for the address (429), then the token (401), then the switch (503), then
the token's rate (429), then the scope (an unknown one 400, one not held
403), then the request's other fields (400; for a query, a column whose
scope the token lacks 403, and both before its page token is read),
then the data (404). So a
malformed body is refused as malformed before a token is looked at, and
a call refused for its scope has still been counted against the rate.

## 9. Limits

| Limit | Value | Answer when passed |
|---|---|---|
| Calls per token | 60 a minute, in a bucket of 10: ten at once, then one a second | `429`, `rate limit reached for this token; try again in N seconds` |
| Exports per token | 10 a minute, within the 60 | the same |
| Failed authentications per address | 10, refilling one every 90 seconds | `429`, `too many failed attempts from this address; try again in N seconds` |
| Page size | 500 rows, default 100 | `400` |
| `respondentIds` | 1000 an export | `400` |
| Response size | 8 MB | `429` |
| A query (5.8) | 60 columns, 50 conditions nested 4 deep, 200 values in a list, 6 sort keys, 500 rows a page | `400` |
| Rows by partition (5.8) | 4 partition columns, 100 rows to a partition | `400` |
| A grouped query (5.9) | 4 group keys, 10 measures, 20 bin edges, 100 groups to a value of the first key, 500 groups a page | `400` |
| The smallest group a grouped query shows | 5 respondents, the manifest's `limits.minGroupSize` | Not an error: the group is left out (5.9 says when `suppression` counts the groups left out, and to whom) |
| A query's statement | 2 seconds | `429`, `query too expensive; narrow it` |
| A query's page token | 1 hour from the query's first page | `400` |
| Request body | 1 MB | `429` |
| Token lifetime | 30, 90 or 365 days, chosen at creation | `401` once past |

The two per-minute figures are the server's settings and are reported by
the manifest; trust the manifest over this table.

Two things a caller must do:

- **On `429` with `try again in N seconds`, wait N seconds and repeat
  the same call.** Do not retry sooner, and do not count it as a
  failure of the API.
- **Do not send a bad token in a loop.** After ten failed
  authentications from one address, every call from that address is
  turned away for a while, a valid token's included, before the token
  is even looked at.

## 10. What is recorded

**Where a token's calls show.** In the site's audit log, one row per
call that carried a valid token, whether it succeeded or was refused.
A token cannot read the audit log, its own rows included: no procedure
of this API serves it, and the admin procedures that do answer `401` to
a token (test X2). The owner reads it in two places, signed in as an
admin:

- `/admin/service-tokens`, "Show calls" on the token's row: that
  token's last hundred calls, newest first, with its call count and
  the time it was last used;
- `/admin/audit`, filtered to the token: every call it ever made.

So a tester checks the record by asking the owner (tests O1 and O2).

**What a row holds.**

| Field | |
|---|---|
| When | The time of the call, UTC. |
| Actor | The token's id and name. Never the secret. |
| Action | The procedure, as `/career.v1.PmDataService/<Procedure>`. |
| Outcome | `ok`, or the error code: `permission_denied`, `not_found`, `invalid_argument`, `resource_exhausted`, `unavailable`. |
| Target | For `GetPmRespondent`, the one id asked for. |
| What was asked | `ListPmRespondents`: scope, form version, page size. `ExportPmDataset`: dataset, scope, format, and how many respondent ids were named, not which. `GetPmInstrument`: form version. `ListPmRemovals`: scope, page size. `QueryPm`: dataset, scope, form version, page size, whether a total was asked for, and, once the question is understood, a SHA-256 of it (`query_hash`, the same on every page of one question) and the names of the columns it used (`columns`; `*` for a `select` left empty); `limit_per_group` when sent; whether rows or groups were served (`answer`) and how many (`rows_served`); and for a grouped query how many groups were left out for their size (`left_out`), which is the true number even when the caller was told only that too few matched. |
| Rows returned | The response's `rowCount`, when it has one. |
| Address | A salted hash of the caller's address, never the address. |

Never the data, and never a page token. For a query, never a value from
a condition: a value can be a respondent's own words or a company's
name, so the record keeps which columns were asked about and not what
was asked of them. A query refused before it was understood (an
unknown column, a wrong type) has its outcome and no hash or columns.
For a grouped query, never a group's key and never a measure's name: a
name is the caller's own text, and the record keeps only the columns
the measures were of.

**What leaves no row.**

- A call with no usable token: there is no token to record it against.
  It is written to the site's event stream instead, with its reason
  (`missing`, `malformed`, `unknown`, `wrong_secret`, `expired`,
  `revoked`) and the token's id if one could be read. Only the owner
  can read that. This is how the owner tells an expired token from a
  mistyped one, which the caller cannot.
- A request refused for its shape before the token is read: JSON that
  does not parse, an unknown field, a value of the wrong type, a body
  over 1 MB, a missing `Connect-Protocol-Version`, a method that is not
  `POST`, a content type that is not JSON, a procedure that does not
  exist. These are tests V8 to V11, V13 and V14, and none of them will
  be in "Show calls".

## 11. Test plan

Each test has an id, what to send and what must come back. Run them in
the order given: the tests that fail on purpose are last, because they
spend the failed-attempt budget, and section 11.9 says how many may be
run at a time. Record for each: pass or fail, the HTTP status, the
`code`, and the time of the call in UTC.

Conventions: `CALL(Procedure, body)` is a `POST` as in section 3 with
the token under test. "Rows" means the decoded `rows` list, or the
decoded and parsed `data` of an export.

### 11.1 What is needed

| | |
|---|---|
| `PMD_BASE` | The server: `https://rogerhenley.dev`, or `http://localhost` for the local stack. |
| `TOKEN_MAIN` | The token under test, holding `pmw.read.curated` and `pmw.read.test`. This is what the owner's specification gives an agent: the judged data, and test runs to check its own work against. |
| `TOKEN_CURATED` | A token holding only `pmw.read.curated`. Needed for 11.5. |
| `TOKEN_COMPANY` | A token holding `pmw.read.curated`, `pmw.read.test` and `pmw.read.company`. Needed only for the tests marked *company*. Whether a tester holds one is the owner's choice: it reads company names (section 12). |
| `TOKEN_SUMMARY` | A token holding only `pmw.read.aggregate`, made with "Summaries only" chosen. Needed for tests G22 to G28, G39 and G40 (11.14); G38 uses one too and is the owner's. |
| The fixture | Four test runs, one in each state (11.2). Needs the owner once, before the run. |
| Owner's help | For 11.10 only: revoking a token and reading the console. |

Never print a token. Refer to one by its id, the middle part.

**On `pmw.read.usable`.** It adds real responses the owner has not yet
judged, and those on hold. Whether a tester holds it is the owner's
choice, and the plan does not need it: a test marked *usable* runs only
with a token that holds it, and without it test P7 checks the more
useful thing, that the scope is refused. With it, "each scope held"
below means three scopes; without it, two.

### 11.2 Test data

The API only reads. Data gets into it through the survey, and into each
scope through the owner's judgement:

- **Test runs, which a tester can make alone.** `POST` to
  `{base}/api/career.v1.PmWorkflowService/SubmitPmWorkflow` with no
  token and `"synthetic": true` stores a test run and returns its id.
  It is readable at the `test` scope at once and never touches real
  data. At most 20 an hour from one address. A minimal body, with the
  two versions read from
  `POST {base}/api/career.v1.PmWorkflowService/GetPmWorkflowForm` `{}`:

  ```json
  {"consent": true, "synthetic": true,
   "formVersion": "<formVersion>", "consentVersion": "<consentVersion>",
   "startedAtMs": "<now in milliseconds, as a string>",
   "profile": {"company": "API Test Co <your run id>", "role": "<one of profileOptions.roles>",
               "firmSize": "<one of profileOptions.firmSizes>"},
   "taskAnswers": [{"taskId": "<a task id from sections>", "kcr": "keep", "frequency": "daily",
                    "hours": 5, "pain": 2, "note": "api test <your run id>"}],
   "toolAnswers": [{"toolId": "<a tool id>", "uses": "yes", "product": "api test"}],
   "timeSplits": [{"splitId": "<a split id>", "percent": 60}, {"splitId": "<another>", "percent": 40}],
   "openAnswers": [{"questionId": "<a question id>", "text": "api test open answer"}]}
  ```

  The response is `{"respondentId": "pmw_..."}`. Put a string unique to
  your run in a `note`, so its rows can be found again. `profile.company`
  is required (section 6.1): a response without one, or with one the
  rule refuses, gets 400 `invalid_argument` with the reason, and nothing
  is stored. Use an invented name, never a real company's, and keep to
  letters, digits and spaces in the run id you put in it.
- **Real responses** come from people taking the survey. Do not submit
  one without `"synthetic": true` on production: it would be counted as
  a real respondent.
- **Moving a response between states** (accept, hold, exclude, mark as
  a test or back, withdraw) is done by the owner in `/admin/pm-workflow`.
  The tests marked *owner* need one of those done first.

**The fixture: one test run in each state.** Make four test runs as
above, with `fixture accept`, `fixture hold`, `fixture exclude` and
`fixture withdraw` in each one's `note`, and send the four ids to the
owner, who sets each to its state once (section 12 says where to
click). Or the owner hands over four ids already prepared. Call them
`FA`, `FH`, `FX` and `FW`. Note the time just before the owner acts as
`T0`. They are test runs, so none of this touches real data, and all
four are read at the `test` scope:

| Id | State | `ListPmRespondents` and exports at `test` | `GetPmRespondent` | `ListPmRemovals` at `test` |
|---|---|---|---|---|
| `FA` | accepted | Listed, `review_status` `accepted`, `is_synthetic` true, `curated` false, `usable` false | 200 | Not listed |
| `FH` | on hold | Listed, `review_status` `hold` | 200 | Not listed |
| `FX` | excluded | Not listed | 404 | Listed, `out_of_scope` |
| `FW` | withdrawn | Not listed | 404 | Listed, `withdrawn` |

A fifth, left alone, is the unreviewed case: `R` in 11.4. None of the
five is ever at `curated` or `usable`: an accepted test run is still a
test run. (`FA` is nonetheless named by `ListPmRemovals` at `curated`,
because that list errs toward naming too much: section 5.6.)

### 11.3 Smoke

| Id | Send | Expect |
|---|---|---|
| S1 | `CALL(GetPmDataManifest, {})` | 200. `token.id` is the id of the token in use; `token.scopes` is what the owner granted; `token.expiresAt` is in the future. |
| S2 | from S1 | `datasets` has exactly six entries named `respondents, tasks, tools, time_split, open_answers, answers`, each with a non-empty `columns` beginning `user_id`. |
| S3 | from S1 | `limits` has `defaultPageSize` 100, `maxPageSize` 500, `maxRespondentIds` 1000, `maxResponseBytes` 8388608, and two positive per-minute figures. (The query limits are test Q33.) |
| S4 | from S1 | `counts` names only scopes the token holds, and no entry has status `excluded`. |
| S5 | from S1 | `currentFormVersion` and `currentConsentVersion` equal what `GetPmWorkflowForm` returns. |

### 11.4 Reading data

Make one test run first (11.2) and call its id `R`.

| Id | Send | Expect |
|---|---|---|
| D1 | `CALL(ListPmRespondents, {"scope": "test", "pageSize": 500})`, all pages | 200. `R` is among the rows. Every row has `is_synthetic` true and `review_status` not `excluded`. `rowCount` equals the number of rows on each page. |
| D2 | `CALL(ListPmRespondents, {"scope": "curated"})`, all pages | Every row has `curated` true, `usable` true, `is_synthetic` false, `review_status` `accepted`. `R` is not among them. |
| D3 | *usable*: `CALL(ListPmRespondents, {"scope": "usable"})`, all pages | Every row has `usable` true, `is_synthetic` false. Every `user_id` from D2 is here. `R` is not. |
| D4 | `CALL(ListPmRespondents, {})` | The same rows as D2: curated is the default. |
| D5 | `CALL(ListPmRespondents, {"scope": "synthetic"})` | The same rows as D1's first page. |
| D6 | D1 to D3, those run | Each row's keys are exactly the manifest's `respondents` columns. Zero-valued keys may be absent only from the envelope, never from a row. |
| D7 | D1 to D3, those run | The number of rows at each scope equals the sum of the manifest's `counts` for that scope, if nothing changed in between. |
| D8 | `CALL(GetPmRespondent, {"respondentId": R})` | 200. `respondent.user_id` is `R`; `tasks`, `tools`, `time_split` and `open_answers` hold exactly what was submitted, including the unique note. |
| D9 | D8 with the id in upper case and with spaces around it | The same 200. |
| D10 | D8 | The time split percentages sum to `time_split_total`; `answered_tasks` equals the length of `tasks`. |
| D11 | `CALL(GetPmInstrument, {})` and with `formVersion` from S1 | 200. `definition.sections`, `tools`, `timeSplits`, `questions` and `consentParagraphs` are non-empty. Every `task_id`, `tool_id`, `split_id` and `question_id` in D8 that is not `is_added` appears in the definition, with the same text. |
| D12 | `CALL(GetPmInstrument, {"formVersion": "no-such-version"})` | 404 `not_found`. |
| D13 | D1 and D8, for `R`, with `TOKEN_MAIN` | `company_group` matches `^cg_[0-9a-f]{12}$` and is the same in both. Neither body has a `company_name` or `company_key` key, and the name sent in 11.2 is nowhere in either. In D8, no row of the four nested lists carries any of the three. |
| D14 | S1 | With `TOKEN_MAIN`, every dataset's `columns` end with `company_group` and hold neither `company_name` nor `company_key`. *company*: with `TOKEN_COMPANY` they end with `company_group, company_name, company_key`. |
| D15 | `CALL(ExportPmDataset, ...)` for each of the six datasets at `test`, `respondentIds` `[R]`, as `csv` and as `json`, and `dataset` `all` | Every row for `R` carries the same `company_group` as D13. No header, key or value holds the company's name or its key. In `answers`, no row has `item_id` `company_name`: the company is not an answer row. |
| D16 | Make three more test runs whose companies are the first name written three ways (for example upper case, with `, Inc.` after it, and with `The` before it), then D1 | All four rows have the same `company_group`. |
| D17 | Make one test run with a different company, then D1 | Its `company_group` differs from D16's. |
| D18 | Submit the 11.2 body with `profile.company` left out; as `""`; as `"n/a"`; as `"12345"`; as `"Acme <b>"`; as 81 letters | 400 `invalid_argument` each time, with a message that says what is wrong, and no new row at any scope. This is the survey's own check, not the data API's. |
| D19 | `CALL(GetPmInstrument, {})` | `definition.companyQuestion` has a `label`, a `help`, `minLength` 2 and `maxLength` 80. A response to an earlier form version, if any is readable, has `company_group` `null`. |
| D20 | *company*: D1, D8 and D15 with `TOKEN_COMPANY` | Every row for `R` also carries `company_name`, the name sent in 11.2, cleaned, and `company_key`, the key section 6.1's rule gives it, matching `^[a-z0-9]+(-[a-z0-9]+)*$`. `company_group` is D13's. D16's four runs have one `company_key` and each its own `company_name` as sent; D17's has another key. |
| D21 | *company*: every row read with `TOKEN_COMPANY` at one scope | One `company_key` has one `company_group` and one group one key. `company_key` is `""` exactly when `company_name` is, and exactly when `company_group` is `null`. |
| D22 | D1 at `test` against D2 at `curated` (and D3, *usable*) | No `company_group` read at `test` appears at `curated` or `usable`: test runs have groups of their own. |
| D23 | *owner*: the owner withdraws one of D16's four runs, then D1; then the owner withdraws D17's run, and a new test run is made under D17's company, then D1 | The three left keep D16's `company_group`. The new run's group is not the one D17's run had: a group goes with its last response. |

The codebook:

| Id | Send | Expect |
|---|---|---|
| C1 | `CALL(GetPmCodebook, {})` | 200. `codebookVersion` is `pmw-codebook-2`; `formVersion` is S1's `currentFormVersion`; `minGroupSize` is at least 3. |
| C2 | from C1 | `datasets` names the same six as the manifest. Each dataset's column names, in order, leaving out those whose `scope` the token does not hold, are exactly the manifest's `columns` for it. With `TOKEN_MAIN` that leaves out `company_name` and `company_key`; *company*: with `TOKEN_COMPANY`, nothing. |
| C3 | from C1 | Every column has a `type` from the six, a `description`, `sortable` and `filterable` true, and at least `eq ne in nin is_null not_null` in `operators`. `company_name` and `company_key` have `scope` `pmw.read.company` and `identifying` true, in all six datasets; every other column has `scope` `pmw.read.curated` and no `identifying`. Every `enum` column has `allowedValues`. `user_id` and every `freeText` column have `groupable` false; `company_group` and `company_key` have it true. Only `string` columns have `contains`. |
| C4 | from C1 | `formVersions` holds every `formVersion` the manifest lists, oldest first by `firstServedAt`, and exactly one has `current` true: S1's `currentFormVersion`. |
| C5 | from C1, against D8 | Every row in `R`'s `tasks`, `tools`, `time_split` and `open_answers` that is not `is_added` has a `canonical_id` that is in `items`, of the matching `kind`, and the item's entry for `R`'s form version has `R`'s row's id and text. Every `is_added` row has `canonical_id` `null`. |
| C6 | from C1 | Every `canonicalId` is `<kind>.<itemId>` and appears once. In each item, `versions` begins with `added`, and no version appears twice. |
| C7 | from C1 | `respondents.role`'s `allowedValues` equal `GetPmWorkflowForm`'s `profileOptions.roles`, in order, and the same for `firm_size`, `years_pm` and `job_size`, which are `ordered`. |
| C8 | `CALL(GetPmCodebook, {"scope": "test", "dataset": "tasks"})` | 200, one dataset. The form versions' `respondents` add up to the number of rows D1 found at `test`. |
| C9 | `CALL(GetPmCodebook, {"formVersion": "no-such-version"})`; `{"dataset": "contacts"}`; `{"scope": "everything"}` | 404 `not_found`; 400; 400. |
| C10 | export `tasks` and `answers` for `R` (as E5 and E8) | `canonical_id` is the last column before the company's, set on every row as in C5; in `answers` a `profile` row's is `profile.<item_id>`. |
| C11 | from C1 | `items` has `profile.company_name`, a `profile` item whose first version, `added`, is `pmw-2026-12-16.4`. No dataset's `canonical_id` column lists it among its `allowedValues`. |

### 11.5 Scopes

| Id | Send | Expect |
|---|---|---|
| P1 | with `TOKEN_CURATED`: `ListPmRespondents`, `ExportPmDataset` (`dataset: tasks`), `ListPmRemovals`, `GetPmCodebook` and `QueryPm` (`dataset: tasks`), each with `scope` `usable`, then `test` | Ten times 403 `permission_denied`, message naming `pmw.read.usable` or `pmw.read.test`. No body carries a `pmw_` id. |
| P2 | with `TOKEN_CURATED`: `GetPmRespondent` for `R` (a test run) | 404, byte for byte the same body as P4. |
| P3 | with `TOKEN_CURATED`: `GetPmDataManifest` | `counts` has only the `curated` scope. |
| P4 | with `TOKEN_MAIN`: `GetPmRespondent` for `pmw_zzzzzzzzzzzz`, for `nope`, for `""`, for `1` | 404 `not_found`, message `no such respondent`, the same body each time. |
| P5 | *fixture*: `GetPmRespondent` for `FX` (excluded) and for `FW` (withdrawn) with `TOKEN_MAIN` | 404, the same body as P4. Neither id is in any list or export at any scope held. |
| P6 | with `TOKEN_MAIN`: any procedure with `scope` `everything`, `excluded`, `all`, `*` | 400 `invalid_argument`. |
| P7 | with `TOKEN_MAIN`, if it does not hold `pmw.read.usable`: `ListPmRespondents`, `ExportPmDataset` (`dataset: respondents`) and `ListPmRemovals` with `scope` `usable` | Three times 403 `permission_denied`, message naming `pmw.read.usable`. The manifest's `counts` has no `usable` entry. |
| P8 | *fixture*: `ListPmRespondents` and a `respondents` export at `curated` | Neither holds `FA`: accepted, and still a test run. |
| P9 | with `TOKEN_MAIN`: S1 | `token.scopes` does not hold `pmw.read.company`, and D13 to D15 hold: a token is never refused for lacking it, only served fewer columns. |
| P10 | *company*, if the owner makes a token holding only `pmw.read.curated` and `pmw.read.company`: `ListPmRespondents` and a `respondents` export with `scope` `test`, and `GetPmRespondent` for `R` | Twice 403 `permission_denied` naming `pmw.read.test`, and 404: the company scope opens no row. |

### 11.6 Exports

| Id | Send | Expect |
|---|---|---|
| E1 | `ExportPmDataset` for each of the six datasets at each scope held, `format` `csv` | 200. `contentType` `text/csv`. Decoded, the first line is the manifest's columns for that dataset joined by commas. `rowCount` is the number of data rows. It parses as CSV with the same number of fields on every row. |
| E2 | the same with `format` `json` | 200. `contentType` `application/json`. A list of objects whose keys are the manifest's columns; `rowCount` is its length. |
| E3 | E1 against E2 | The same rows in the same order: for each dataset and scope, the CSV's `user_id` column equals the JSON's. |
| E4 | `respondents` export at a scope against `ListPmRespondents` at it | The same set of `user_id`. |
| E5 | `{"dataset": "tasks", "scope": "test", "respondentIds": [R]}` | Only rows whose `user_id` is `R`, and as many as `R` has tasks. |
| E6 | `{"dataset": "tasks", "scope": "curated", "respondentIds": [R]}` | 200 with `rowCount` absent (zero) and a header-only file: `R` is not curated, and an id the scope does not hold matches nothing. |
| E7 | `{"dataset": "all", "scope": "test", "format": "json", "respondentIds": [R]}` | 200. A list with one object, equal to D8's `respondent`. |
| E8 | `{"dataset": "answers", "scope": "test", "respondentIds": [R]}` | One row for every answer `R` gave. The rows whose `part` is `task`, `tool`, `time_split` and `open_question` number the same as D8's four lists, and there is one `profile` row for each profile field `R` answered, the company apart (D15). |
| E9 | `filename` across E1 and E2 | Ends in `.csv` or `.json` to match, and names the dataset and scope. |
| E10 | every dataset at every scope | No two datasets disagree about a respondent: `review_status`, `usable`, `curated`, `role`, `firm_size` and `company_group` for a `user_id` are the same in all six. |

Exports are limited to ten a minute. E1 and E2 are up to 36 calls: wait
when told to (section 9).

### 11.7 Paging and changes

| Id | Send | Expect |
|---|---|---|
| G1 | `ListPmRespondents` at a scope with at least three rows, `pageSize` 1, following `nextPageToken` to the end | Every `user_id` exactly once, the same set as with `pageSize` 500. `updated_at` never decreases. The last page has no `nextPageToken`. |
| G2 | the same with `pageSize` 2 | The same ids in the same order. |
| G3 | note the manifest's `maxUpdatedAt` as `T`; make a test run `R2`; `ListPmRespondents` `{"scope": "test", "updatedSince": T}` | Exactly `R2`. |
| G4 | `{"scope": "test", "updatedSince": "2999-01-01T00:00:00Z"}` | 200, no rows. |
| G5 | `{"scope": "test", "formVersion": "<currentFormVersion>"}` and with `"no-such-version"` | Only rows of that version; then no rows. |
| G6 | a page token from scope `test` sent with scope `curated` by `TOKEN_CURATED` | 200 with curated rows only, or none. A token never widens a scope. |
| G7 | *fixture*: `ListPmRespondents` `{"scope": "test", "updatedSince": T0}` | `FA` and `FH` are listed, with `review_status` `accepted` and `hold` and an `updated_at` after `T0`. `FX` and `FW` are not. |
| G8 | *fixture*: the manifest's `counts` for scope `test` | At least one each of `accepted`, `hold` and `unreviewed`, and no other status. |

### 11.8 Removals

| Id | Send | Expect |
|---|---|---|
| R1 | `ListPmRemovals` at each scope held, all pages | 200. Every row has exactly `user_id`, `removed_at` and `reason`, and `reason` is `withdrawn` or `out_of_scope`. `removed_at` never decreases. |
| R2 | R1 against `ListPmRespondents` at the same scope | No `user_id` is in both. |
| R3 | `{"scope": "test", "since": "2999-01-01T00:00:00Z"}` | 200, no rows. |
| R4 | *fixture*: `ListPmRemovals` `{"scope": "test", "since": T0}` | `FW` is listed with `reason` `withdrawn`. `GetPmRespondent` for `FW` is 404. `FW` is in no list or export. |
| R5 | *fixture*: the same call | `FX` is listed with `reason` `out_of_scope`, and is 404 and in no list or export. `FA` and `FH` are not listed. |
| R7 | *fixture*: `ListPmRemovals` `{"scope": "curated", "since": T0}` | `FW` is listed here too, as `withdrawn`: a withdrawal is listed at every scope. `FA` is listed as `out_of_scope` (section 5.6). `FX` and `FH` are not: neither was ever accepted. |
| R8 | `ListPmRemovals` at each scope held with no `since`, all pages, against the same with `since` `1970-01-01T00:00:00Z` | The same rows: without `since` the list reaches back to the first. |
| R6 | *owner* marks an accepted real response as a test run | It is in removals at `curated` and `usable`, and in `ListPmRespondents` at `test`. Marked back, it returns to both and leaves the removals. |

### 11.9 Refusals

These fail on purpose. The first group spends nothing. The second
spends the failed-attempt budget of ten per address: run at most eight
of them in any fifteen minutes, and if any answers
`too many failed attempts from this address`, stop and wait the seconds
it names.

Bad requests with a good token:

| Id | Send | Expect |
|---|---|---|
| V1 | `ListPmRespondents` `{"pageSize": 501}`, `{"pageSize": -1}` | 400 `invalid_argument`. |
| V2 | `ListPmRespondents` `{"pageToken": "abc"}` | 400. |
| V3 | `ExportPmDataset` with `dataset` `contacts`, `pmw_contacts`, `v_pmw_respondents`, `""` | 400 each. No table or view can be named. |
| V4 | `ExportPmDataset` `{"dataset": "tasks", "format": "xlsx"}` | 400. |
| V5 | `ExportPmDataset` `{"dataset": "all", "format": "csv"}` | 400. |
| V6 | `ExportPmDataset` with 1001 `respondentIds` | 400. |
| V7 | `ExportPmDataset` `{"dataset": "tasks", "respondentIds": ["1 OR 1=1"]}` | 400. |
| V8 | `ListPmRespondents` `{"scope": "curated", "nope": 1}`; `{"scop": "test"}`; `ExportPmDataset` `{"dataset": "tasks", "respondentIDs": []}`; `GetPmDataManifest` `{"token": "x"}` | 400 `invalid_argument` each, the message containing `unknown field` and the field's name. None returns a row. |
| V9 | `GET` on any procedure; `POST` with `Content-Type: text/plain` | 405; 415. |
| V10 | `POST` without `Connect-Protocol-Version` | 400. |
| V11 | `POST` to `.../PmDataService/NoSuchMethod` | 404. |
| V12 | after 15 seconds without a call, 14 calls to `GetPmDataManifest` with no pause | The first ten are 200, and at least one after is 429 `resource_exhausted` with `try again in N seconds`. After N seconds the next is 200. |
| V13 | V8's first body with no `Authorization` header, ten times; then S1 | 400 each time, the same as with a token, never 401. S1 then passes: a refused body is not a failed sign-in and spends none of the address's ten. |
| V14 | `ListPmRespondents` with a body over 1 MB (a `formVersion` of 1,100,000 characters) | 429 `resource_exhausted`. |

A good token against the rest of the site, which it must not open:

| Id | Send | Expect |
|---|---|---|
| X1 | `POST {base}/api/career.v1.AdminService/ListServiceTokens` `{}` with the token | 401 `unauthenticated`. |
| X2 | the same for `AdminService/ListMembers`, `AdminService/GetAudit`, `PmWorkflowService/ListPmWorkflowResponses`, `PmWorkflowService/ExportPmWorkflowDataset`, `MemberService/GetMe` | 401 each. |
| X3 | `GET {base}/admin/service-tokens` with the token as a bearer | A redirect to sign-in, never the page. |

Bad tokens (budgeted, at most eight per fifteen minutes):

| Id | Send | Expect |
|---|---|---|
| A1 | no `Authorization` header | 401, body exactly `{"code":"unauthenticated","message":"invalid service token"}`. |
| A2 | `Authorization: Bearer hello` | The same body. |
| A3 | the real token with its last character changed | The same body. |
| A4 | the real token with its id (middle part) changed | The same body. |
| A5 | the real token in upper case | The same body. |
| A6 | the token as `?token=` in the URL, no header | The same body. |
| A7 | the token in a `Cookie` header, no `Authorization` | The same body. |
| A8 | `Authorization: Basic <base64 of token:>` | The same body. |

### 11.10 With the owner

| Id | The owner does | Expect |
|---|---|---|
| O1 | Opens `/admin/service-tokens` after the tests | The token's call count has risen and "last used" is the time of the last call. |
| O2 | Opens the token's "Show calls" | The calls just made, newest first, each with its outcome; refusals from 11.5, 11.9 and 11.13 are there as `permission_denied`, `not_found`, `invalid_argument` (V1 to V7, Q27 to Q30) and `resource_exhausted` (V12). V8 to V11, V13 and V14 are not there, and nor are A1 to A8 (section 10). No answer text and no token appear. |
| O3 | Revokes `TOKEN_CURATED` | The next call with it is 401 with A1's body. `TOKEN_MAIN` still works. |
| O4 | Switches the API off (`PMD_API_ENABLED=0` and a redeploy), if a full test of the switch is wanted | Every procedure answers 503 `unavailable` to `TOKEN_MAIN`; a bad token still gets A1's body. Switched back on, S1 passes. |

### 11.11 Privacy checks

Run these over everything the API returned during the tests: every
response body, and every decoded export.

| Id | Check | Expect |
|---|---|---|
| L1 | Search for `@` followed by a domain | No email address, unless a respondent typed one into an answer (report it to the owner: it is a reason to exclude that response). |
| L2 | Search the keys of every object for `email`, `contact`, `note_private`, `review_note`, `reviewed_by`, `reviewer`, `ip`, `ip_hash`, `user_agent`, `session`, `id` (alone) | None. `user_id` is the only identifier, and `note` and `notes` are the respondent's own fields. |
| L3 | Every `user_id` everywhere | Matches `^pmw_[a-z2-7]{12}$`. |
| L4 | `review_status` everywhere | Never `excluded`. |
| L5 | `is_synthetic` at `curated` and `usable`; at `test` | Always false; always true. |
| L6 | Any body or header returned by any call | Never contains a token, yours or another. |
| L7 | `company_group` everywhere | `null`, or matches `^cg_[0-9a-f]{12}$`. |
| L8 | With `TOKEN_MAIN` and `TOKEN_CURATED`: every body and decoded export of the run | No key named `company_name` or `company_key`, and none of the company names sent in 11.2, in any spelling or as a key. |
| L9 | Anything you write down from real data | Names no company and gives no figure for a group with fewer respondents than `minGroupSize` (section 6.1). |

### 11.12 What to report

For each test: its id, pass or fail, and for a failure the request
(without the token), the status, the body and the UTC time. Then:

- the manifest's `counts`, so the owner can compare them with the
  console;
- how many `429` answers were met and waited through;
- anything this page says that the API did not do, and anything the
  API did that this page does not say.

### 11.13 Queries

These test `QueryPm` (section 5.8). They need test runs that differ
from each other. Beside `R` and the runs of D16 and D17, make at least
four more (11.2) so that between them: two roles, three firm sizes and
one run with `firmSize` left out; `pain` from 1 to 5 and one task with
no `pain`; notes that differ only in case (`Site Walk` and `site
walk`), one note holding `50%` and one holding `a_b`; and one task with
an empty `note`. Call the rows that `ExportPmDataset` returns for a
dataset at `test` as JSON "the export": it is what a query's answers
are checked against.

The tests are many calls. On `429` with `try again in N seconds`, wait
and repeat (section 9).

Reading:

| Id | Send | Expect |
|---|---|---|
| Q1 | `CALL(QueryPm, {"dataset": "respondents", "scope": "test"})` | 200. `columns` names the manifest's `respondents` columns for this token, in order, each with its codebook `type`. Every row has exactly those keys. `rowCount` is the number of rows, `asOf` is within a minute of now, `snapshotHash` is 16 hex characters, and there is no `totalCount`. |
| Q2 | Q1 with `"includeTotal": true, "limit": 500`, all pages; then the same for the other five datasets | For each dataset the rows are the export's rows, value for value, in the appended order of 5.8. `totalCount` is the number of rows, on every page. |
| Q3 | `{"dataset": "tasks", "scope": "test", "select": ["pain", "user_id", "respondent.role"]}` | `columns` is exactly those three in that order. Each row's `respondent.role` is the `role` Q2 gave for its `user_id`. |
| Q4 | Q1 with `"formVersion"` set to S1's `currentFormVersion`; then to `"no-such-version"` | The rows of Q2 whose `form_version` is that; then 200 with no rows. |

Filters. Write your own filter over the export, following 5.8's four
rules, and compare:

| Id | Send | Expect |
|---|---|---|
| Q5 | For each dataset, each column, and each operator in the column's codebook `operators`: a condition with a value taken from the export (for `in` two values, for `between` two in order) | The same rows your own filter finds, every time. |
| Q6 | Each condition `c` of Q5 as `{"not": c}` | Exactly the export's rows that `c` did not match: the two row counts add up to the dataset's. Rows with a missing value are in the `not` of every comparison. |
| Q7 | `{"and": [c1, {"or": [c2, {"not": c3}]}]}` for conditions of Q5 on different columns | Your own filter's rows. |
| Q8 | On `tasks`: `note` `eq` `"site walk"`; `note` `contains` `"SITE"`; `note` `contains` `"50%"`; `note` `contains` `"a_b"`; `note` `contains` `"a%b"`; `note` `eq` `""`; `note` `is_null` | The one note spelt that way; both notes; the one holding `50%`; the one holding `a_b`; nothing; the tasks whose note was left empty; none of those. |
| Q9 | On `respondents`: `firm_size` `gte` the third of its `allowedValues`; `lt` the same; `between` the first and second | That option and every later one; every earlier one; the first two. The run with no firm size is in none of them, and in the `not` of each. |
| Q10 | On `tasks`, for five columns of `respondents` as `respondent.<column>`, a condition of Q5 | The tasks of exactly the respondents the same condition finds on `respondents`. |
| Q11 | `role` `eq` `"nobody"` on `respondents`, with `includeTotal` | 200, no rows, `totalCount` 0, and a warning naming `"nobody"` and `role`. |

Order and pages:

| Id | Send | Expect |
|---|---|---|
| Q12 | For each dataset and each column: `orderBy` that column `asc`, `desc`, and each with `"nulls": "first"`, `limit` 500, all pages | The order 5.8 describes, which can be worked out from the export alone: by size, by the second for a time, by place for an ordered answer, text without regard to case; nulls last unless asked first; ties in the appended order. The run with no firm size is last by `firm_size` in both directions. |
| Q13 | `orderBy` of two keys, the first with ties (`respondent.role` then `pain` `desc` on `tasks`) | Sorted by the first, then the second within it. |
| Q14 | Three orders of Q12 and Q13, each at `limit` 1, 2, 7 and 500 | The same rows in the same order at every size. No row twice, none missing. `nextPageToken` is absent exactly on the last page. |
| Q15 | A `nextPageToken` from a `limit` 1 query, resent with: another `where`; another `orderBy`; another `select`; `scope` `curated`; a different service token (`TOKEN_CURATED` if the query was at `curated`, or `TOKEN_COMPANY`) | 400 each, `page token does not match this query`. |
| Q16 | The same token with its last two characters changed; with `"abc"`; with a `nextPageToken` from `ListPmRespondents` | 400 each, `page_token is not one this API issued`. |
| Q17 | The same token with `limit` 5 and `includeTotal` true; with the order's defaults written out | 200 each, the same `asOf`. |
| Q18 | Optional, it takes an hour: a token kept 61 minutes | 400, `page token has expired`. |

While the data changes:

| Id | Send | Expect |
|---|---|---|
| Q19 | Page 1 of `respondents` at `test`, `limit` 1, `includeTotal`; make a test run; read the remaining pages | The new run is on no page. `totalCount`, `asOf` and `snapshotHash` are the same on every page, and no page has a warning. Asked again from the start, the new run is there and `asOf` is later. |
| Q20 | *owner*: page 1 as in Q19, ordered by `submitted_at`; the owner puts on hold one run not yet served and withdraws another; read the remaining pages | Neither run is on a later page. Every later page has the warning that the scope has changed since the first page, a `snapshotHash` different from page 1's, the same `asOf`, and a `totalCount` two lower. No row is served twice. |

Scopes and columns:

| Id | Send | Expect |
|---|---|---|
| Q21 | Q1 at `curated`, and (*usable*) at `usable` | Every row has `is_synthetic` false, and at `curated` `review_status` `accepted`. None of this section's test runs is there. |
| Q22 | With `TOKEN_CURATED`: Q1 at `test` and at `usable` | 403 `permission_denied` naming the scope. |
| Q23 | *fixture*: `{"dataset": "respondents", "scope": "test", "includeTotal": true, "where": {"col": "user_id", "op": "eq", "value": FX}}`; the same for `FW`; the same inside an `or` and under two `not`s | 200, no rows, `totalCount` 0, each time. An excluded or withdrawn response cannot be asked for by any condition. |
| Q24 | With `TOKEN_MAIN`: `select` `["company_name"]`; `where` on `company_key`; `orderBy` `company_key`; on `tasks`, `select` `["respondent.company_name"]` | 403 each, the message exactly `column <the name as sent> needs pmw.read.company`. No body holds a company's name. |
| Q25 | With `TOKEN_MAIN`: Q1's `columns`; `where` `company_group` `eq` the group of D16's runs; `orderBy` `company_group` | No `company_name` or `company_key` column. Exactly D16's four runs. 200, grouped together. |
| Q26 | *company*: Q24's four requests with `TOKEN_COMPANY` | 200 each, with the names and keys of D20. |

Refusals. Each is 400 `invalid_argument` unless said otherwise, returns
no rows, and its message holds no value from the data:

| Id | Send | Expect |
|---|---|---|
| Q27 | `dataset` `"jobs"`, `"all"`, `"v_pmw_respondents"`, `"pmw_contacts"`, absent | 400, naming the dataset. |
| Q28 | `select` `["nope"]`; `["contact_email"]`; `["review_note"]`; `["id"]`; on `respondents`, `["pain"]` and `["respondent.role"]` | 400. The first five say `unknown column` and the name sent, the same words for a misspelling as for a column that exists only in a table. |
| Q29 | `where` with `op` `"like"`; `note` `gt` `"a"`; `pain` `eq` `"4"`; `note` `eq` `4`; `submitted_at` `gt` `"2026-12-16"`; `pain` `eq` with no `value`; with `"value": null`; `pain` `is_null` with a value; `firm_size` `gte` `"huge"`; `pain` `between` `[1]`; `note` `contains` `"x"`; `{}`; a condition with both `col` and `not` | 400 each, the message saying what is wrong (5.8's table). |
| Q30 | A condition nested 5 deep; 51 conditions; 61 columns in `select`; 7 `orderBy` keys; a column twice in `select`; `limit` 501 and -1; `dir` `"up"` | 400 each. Nested 4 deep, 50 conditions and `limit` 500 are 200. |
| Q31 | `"shape": "wide"`; `"format": "csv"`; `"orderby": []`; a condition with `"val": 1` | 400, `unknown field` and the field's name. |
| Q32 | As a column, an operator, a direction and a dataset, each of: `user_id; DROP TABLE pmw_respondents`, `1=1 --`, `" OR ""="`; and as a `value` for `note` `eq` and `contains`: `' OR '1'='1`, `%`, `'; SELECT 1 --` | 400 for every one that is not a value. As a value: 200 and no rows, or `contains` `%` 400 for its length; a value is text to look for. Q1 still passes afterwards. |

The record:

| Id | Send | Expect |
|---|---|---|
| Q33 | S1 | `codebookVersion` equals C1's. `limits` also has `maxSelectColumns` 60, `maxConditions` 50, `maxConditionDepth` 4, `maxInValues` 200, `maxOrderKeys` 6, `maxQueryMillis` 2000 and `pageTokenSeconds` 3600. |
| Q34 | *owner*: after Q8, the owner opens the token's calls and the audit log | One row per `QueryPm` call, refused ones included, with its outcome. A served query's row has the dataset, the scope, the page size, a 64-character `query_hash`, the same for every page of one question, and the names of the columns it used. No row holds `site walk`, `50%` or any other value sent in a condition, and none holds a respondent id. |
| Q35 | L1 to L9 (11.11) over every `QueryPm` body, and over every page token decoded (the part before the `.` is base64url JSON) | As 11.11. A page token holds the sort key of the last row served and nothing its holder was not served. |

### 11.14 Grouped queries

These test `QueryPm` with `groupBy` (section 5.9). Read k from S1's
`limits.minGroupSize`; the plan is written for 5.

They need more test runs than 11.13, because a group must reach k
respondents to be seen at all. Make eighteen (11.2), and keep their
ids. Between them:

- four roles, held by 8, 6, 3 and 1 of the runs, so that two roles are
  shown and two are not;
- `company` so that two companies have 7 and 6 runs, written three
  ways each (`Example Builders`, `EXAMPLE BUILDERS`, `Example Builders,
  Inc.`), and five companies have one run each;
- `firmSize` and `yearsPm` varied, and each left out of at least two
  runs;
- four tasks a run, with `pain` 1 to 5 and left out of some, `hours`
  from 0 to 8 including values exactly on 1, 3 and 5 and left out of
  some, and `kcr` of `keep`, `change`, `remove` and left empty.

No more than 20 test runs can be made in an hour from one address;
plan the run around that. The local stack may hold other test runs, so
narrow every query at `test` to your own: join each `where` below with
`{"col": "user_id", "op": "in", "value": [your ids]}` under an `and`.
"The export" is `ExportPmDataset` at `test` with `respondentIds` set to
your ids.

**Write your own reference.** From the export's rows and 5.9's rules,
work out each answer yourself: filter by `where`, group, drop every
group with fewer than k distinct `user_id`, work out the measures
(`null` for a measure of a column fewer than k of the group's
respondents gave a value for; a `dist` and a `mode` over the values k
or more of them gave), apply `having`, sort. For a token that reads
rows, `suppressedGroups` is the number of groups dropped when their
respondents, each counted once, number at least k, and is absent
otherwise; `TOKEN_SUMMARY` never has it, and has `tooFew` whenever no
group holds k. A grouped answer is checked against that, group
for group and figure for figure to the sixth decimal place, along with
`suppression` and `totalCount`. A test that says "matches the
reference" means all of that.

Reading:

| Id | Send | Expect |
|---|---|---|
| G1 | On `tasks`: `groupBy` `["role"]`, measures `count_respondents` as `n`, `count` as `rows`, `share` as `portion`, `mean` of `pain` as `mean_pain`, with `includeTotal` | 200. `columns` is `role`, `n`, `rows`, `portion`, `mean_pain`, typed `enum`, `int`, `int`, `number`, `number`; every row has exactly those keys. Two rows, the roles of 8 and 6. `suppression` is exactly `{"k": 5}`, `totalCount` 2: the two roles left out hold four runs between them, fewer than k, so the answer does not say how many groups it left out. Neither of their names is anywhere in the response. On `respondents` grouped by `["company_group"]` (with `TOKEN_MAIN`), where the five companies of one run are left out, `suppression` is `{"k": 5, "suppressedGroups": 5}`. |
| G2 | For each dataset and each column whose codebook `groupable` is true (leave the company columns to G23): group by it; a time by each of the four buckets; a number as itself, by `bins` `[1, 2.5, 4, 30]` and by `[0]` | Each matches the reference. |
| G3 | For each dataset and each column, every `fn` in the column's codebook `measures`, up to ten at a time, grouped by `["role"]` and by `["firm_size", "role"]` | Each matches the reference, to the sixth decimal place. A `dist` is an object; a group in which fewer than k respondents have a value for a column has `null` for every measure of that column, its `count` included. |
| G4 | Two, three and four keys, some as `respondent.<column>` on a child dataset | Each matches the reference. |
| G5 | On `tasks`: `groupBy` `[{"col": "hours", "bins": [1, 3, 5]}]` | The keys, in order, are `<1`, `1-3`, `3-5`, `>=5`, then `null` for tasks with no hours. A task with `hours` exactly 3 is counted in `3-5`. |
| G6 | On `respondents`: `groupBy` `[{"col": "submitted_at", "bucket": b}]` for each bucket | One group, whose key is the first moment in UTC of today's day, of this week (a Monday), of this month and of this quarter. |

The minimum group size:

| Id | Send | Expect |
|---|---|---|
| G7 | At least 40 groupings across the six datasets, of one to three keys, `company_group` among them, with `count_respondents` as `n` | Work out every group from the export, including the small ones. No row of any answer has `n` under k. No answer has a row whose keys are those of a group of fewer than k respondents. No response body holds the `company_group` of a company with fewer than k runs. `suppressedGroups` is the number of small groups whenever those groups hold at least k respondents between them, and is absent whenever they hold fewer. |
| G8 | On `tasks`, grouped by `["task_id", "kcr"]` with `includeTotal`: `where` `user_id` `eq` an id nobody has (`pmw_aaaaaaaaaaaa`); then `user_id` `in` the first 1, 2, 3 and 4 of your ids; then the first 5 | The first five responses are identical apart from `asOf` and `snapshotHash`: no `rows`, no `rowCount`, `totalCount` 0, `suppression` exactly `{"k": 5, "tooFew": true}`. The sixth is answered: no `tooFew`, and it matches the reference. |
| G9 | On `respondents`, grouped by `["role"]`, with `where` `role` `eq` the role three runs hold | `tooFew`, as G8. Not a row saying 3. |
| G10 | On `respondents`, grouped by `["role"]`: `count_respondents` as `n` and `share` as `portion` | The shares add up to 1. Each is its `n` over the sum of the `n` shown, which is less than eighteen. |
| G11 | On `respondents`, grouped by `["role"]`: `dist` of `job_size` and of `firm_size`, and `mode` of `years_pm` | Matches the reference. Each object holds fewer values than the group's rows do: a value fewer than k of the group gave is not there, by name or by number, and no response holds `<k`. No number in either object is under k. The `mode` is the commonest of the values k or more gave, or `null`. |
| G12 | A `having` on `n` (`count_respondents`): `lt` 4; `eq` 1; `in` `[7, 4]`; `between` `[0, 9]`; and `gte` 4 inside a `not` inside an `or` | 400 each, the message saying no group of fewer than 5 is ever in an answer. |
| G13 | `having` `n` `gte` 5; `having` on a `count` measure `lt` 2 | 200 each. |

What a few gave, and a few beside a group that shows:

| Id | Send | Expect |
|---|---|---|
| G36 | On `tasks` grouped by `["is_added"]`, with every measure `hours` takes: `where` `hours` `is_null`, under an `or` with `user_id` `in` none, the first 1, and the first 4 of your ids; then the first 5. Then the same `where` with `count_respondents`, and `mean` and `count` of `pain` | For none, 1 and 4: one group, and every measure of `hours` in it is `null`, `count` included, while the group's respondents and its `pain` figures are given. For 5: the figures are given, and match the reference. |
| G37 | On `tasks` grouped by `["task_id"]` with `count_respondents`, `count`, `share`, a `mean`, a `count` of a column, a `dist` and a `mode`: `where` `task_id` `eq` one task twelve runs have, under an `or` with (`task_id` `eq` another task `and` `user_id` `in` nobody, then 1, 2, 3 and 4 of the runs that have it); then 5 of them | The first five responses are identical apart from `asOf` and `snapshotHash`: one row, and `suppression` exactly `{"k": 5}`. A few respondents beside a group that shows are told as nobody beside it is. The sixth has two rows. |

Having, order and pages:

| Id | Send | Expect |
|---|---|---|
| G14 | On `tasks` grouped by `["role", "task_id"]` with a `mean`, a `count_respondents`, a `share`, a `mode`, a `max` of `submitted_at` and a `stddev`: a `having` on each, one under a `not`, one on a key, one on `where` and `having` together; and on a `bins` key `in` `["1-3", ">=5"]` | Each matches the reference. A group whose measure is `null` is in the `not` of a comparison on it. |
| G15 | Two groupings of at least twelve groups, ordered by each key and each measure, `asc` and `desc`, each with `nulls` `first`; and by two keys | The reference's order, ties broken by the group keys. A `bins` key sorts by its place. |
| G16 | Two of G15's queries at `limit` 1, 2, 3 and 500, with `includeTotal` | The same groups in the same order at every size. `totalCount` and `suppression` are the same on every page. `nextPageToken` is absent exactly on the last page. |
| G17 | G14's grouping with `orderBy` `role`, then `mean_pain` `desc`, and `limitPerGroup` 1 and 2; then with a `having` and `limit` 1 | Each role's first one, and first two, groups. `totalCount` counts the groups kept. |
| G18 | `groupBy` `["role"]`, `orderBy` `n`, `limitPerGroup` 1 | 200, both roles, and a warning that with one group key it leaves nothing out. |
| G19 | A `nextPageToken` from a `limit` 1 grouped query, resent with: another key; the keys in the other order; another measure; a measure renamed; another `having`; another `orderBy`; a `limitPerGroup`; `scope` `curated`; the grouping fields removed; another service token | 400 each, `page token does not match this query`. With another `limit`, or `includeTotal` changed: 200. |
| G20 | Page 1 of a grouped query at `limit` 1; make a test run that falls in one of its groups; read the remaining pages; ask again | The pages together are the answer as it was before the run: same `asOf`, `totalCount` and `suppression`, no warning. Asked again, the run is counted. (Narrow this one by `form_version`, not by your ids, so the new run matches.) |

Rows by partition:

| Id | Send | Expect |
|---|---|---|
| G21 | On `tasks`, no `groupBy`: `partitionBy` `["role"]`, `orderBy` `pain` `desc`, `limitPerGroup` 3; `partitionBy` `["respondent.years_pm", "task_id"]` with 1; `partitionBy` `["user_id"]` with 2 and a `where`; each at `limit` 500 and 3, with `includeTotal` | The first rows of each partition in the query's order, worked out from the export: sort as 5.8 says, then keep the first so many of each partition. `totalCount` is the rows kept. No `suppression`: these are rows. |

A token that reads summaries only. These need `TOKEN_SUMMARY`, and
`TOKEN_CURATED` to read the rows its answers are checked against. Such
a token reads only `curated`, the accepted real responses:

- **On the local stack**, ask the owner to mark sixteen of the runs as
  real and accept them, so that `curated` has a role of k respondents
  and a role of fewer.
- **On the live site, never move a test run into the real data.** Run
  the tests against the accepted responses there are. With fewer than
  k of them every grouped answer is `tooFew`, G22's `counts` is empty,
  and that is the pass.

| Id | Send | Expect |
|---|---|---|
| G22 | `TOKEN_SUMMARY`: S1 | 200. `summariesOnly` is true and `token.scopes` is `["pmw.read.aggregate"]`. `counts` has only `curated` rows, none with `respondents` under k. No dataset's `columns` lists `user_id`, a company column, or a column whose codebook `freeText` is true. |
| G23 | `TOKEN_SUMMARY`: C1; C1 with `formVersion` set to a stored version fewer than k accepted respondents answered, and to a version that does not exist; a grouped query with `formVersion` set to each | 200, the same `codebookVersion`. `formVersions` is the version served and each other version k or more accepted respondents answered, and nothing else; none has `firstServedAt`, and none has `respondents` under k. No item's `versions` names a version that is not listed. The two named codebooks are both 404 with one message, and the two queries get one answer: `tooFew`, with a warning that the codebook lists no such value. |
| G24 | `TOKEN_SUMMARY`: grouped queries at `curated` over each dataset, with measures of every kind, bins, a bucket, `where`, `having`, an order and small pages | Each matches a reference worked out from `TOKEN_CURATED`'s export. Small groups are left out exactly as for any other token, and no answer has `suppressedGroups`. |
| G25 | `TOKEN_SUMMARY`: `{"dataset": "tasks"}`; with `select`; with `partitionBy`; with `measures` and no `groupBy`; a grouped query at `usable` and at `test`; C1 at `test` | 403 `permission_denied` each. The first four say the token reads summaries only; the others name the scope. |
| G26 | `TOKEN_SUMMARY`, in a grouped query, each of `user_id`, `note`, `company_group`, `company_key`, `company_name`, `respondent.user_id`, `respondent.notes`, `respondent.company_group`: in `where`; in `where` under a `not` inside an `or`; as a group key; as the `col` of a `count` | 403 each, the message exactly `column <the name as sent> is read as rows only, and this token reads summaries only`. |
| G27 | `TOKEN_SUMMARY`: `ListPmRespondents`, `GetPmRespondent` for an id from `TOKEN_CURATED`'s rows, `ExportPmDataset`, `GetPmInstrument`, `ListPmRemovals` | 403 `permission_denied` each. `TOKEN_CURATED` gets 200 for each. |
| G38 | *owner, local stack only*: six accepted respondents are given the role `Other` with typed text, five the same words and one their own. Then with `TOKEN_SUMMARY`: group by `["role"]`; `dist` and `mode` of `role`; `where` `role` `eq` `"Other"`; `where` `role` `starts_with` `"Other: "`, `eq` the typed value, and `in` both typed values, and each of those with words nobody typed. With `TOKEN_CURATED`: group by `["role"]` | For `TOKEN_SUMMARY` the six are one group, `Other`, in every form of the question; each condition on typed words is `tooFew` and identical to its twin on words nobody typed; no response (leaving out `warnings`, which hand back the value sent) holds the typed words or `Other: `. For `TOKEN_CURATED` the five are a group named `Other: ` and their words, and the one is left out. |
| G39 | With `TOKEN_CURATED` and then `TOKEN_SUMMARY`, at `limit` 500 and 1: on `tasks`, `groupBy` `["kcr"]` with `where` `task_id` `eq` one task; `groupBy` `["task_id", "kcr"]`; `groupBy` `["role", "kcr"]`; on `respondents`, `groupBy` `["firm_size", "years_pm"]`. Keep those whose reference leaves out groups holding at least k respondents between them | The two tokens are given the same rows. Every page for `TOKEN_CURATED` has `suppression` `{"k": 5, "suppressedGroups": n}`, n the reference's count. Every page for `TOKEN_SUMMARY` has exactly `{"k": 5}`. |
| G40 | With `TOKEN_SUMMARY` and then `TOKEN_CURATED`, with `includeTotal`: on `respondents`, `groupBy` `["firm_size", "years_pm"]` with `where` `role` `eq` a role that is shown, or any grouping at `curated` whose reference has k or more respondents matching and no group of k; the same grouping with a `where` nobody matches (`submitted_at` `lt` `2000-01-01T00:00:00Z`) | For `TOKEN_SUMMARY` the two responses are identical apart from `asOf` and `snapshotHash`: no rows, `totalCount` 0, `suppression` exactly `{"k": 5, "tooFew": true}`. For `TOKEN_CURATED` the first has no rows and `{"k": 5, "suppressedGroups": n}`, and the second is `tooFew`. |
| G28 | Search every response body `TOKEN_SUMMARY` received in G22 to G27, refusals included | No respondent id (`pmw_` and twelve characters), no `cg_` id, no company name, nothing a respondent typed, no `@`. Run the same search over `TOKEN_CURATED`'s export to prove it finds them there. |

Company, refusals and the record:

| Id | Send | Expect |
|---|---|---|
| G29 | With `TOKEN_MAIN`, on `respondents`: `groupBy` `["company_group"]` | Two rows, of 7 and 6. No response holds the `company_group` of a company with one run. |
| G30 | The same with `groupBy` `["company_key"]`: with `TOKEN_MAIN`; *company*: with `TOKEN_COMPANY` | 403, `column company_key needs pmw.read.company`. With `TOKEN_COMPANY`, 200: the same two rows keyed by the companies' keys, held to the same minimum. |
| G31 | Each row of 5.9's table of refusals, at least once: no `measures`; `select` with `groupBy`; five keys; eleven measures; `groupBy` `["user_id"]`, `["note"]`, `["role", "role"]`, `["submitted_at"]`; a `bucket` of `"year"`; a `bucket` on `pain`; `bins` on `role`; `bins` `[1, 3, 3]`; a key that is a number; a key with a field `bin`; an unknown `fn`; `mean` of `kcr`; `mode` of `note`; `mean` with no `col`; `count_respondents` with a `col`; no `as`; `as` `"Rows"`; `as` `"pain"`; two measures named alike; `having` without `groupBy`; `having` or `orderBy` on a column that is not in the answer; `orderBy` or `having` on a `dist`; `limitPerGroup` with no `orderBy`; `limitPerGroup` 101; a measure with a field `name` | 400 `invalid_argument` each, the message saying what is wrong. No response has `rows`, and none holds a respondent id. |
| G32 | As a group key, a bucket, a measure's `fn`, `col` and `as`, a `having` column, an `orderBy` column and a `partitionBy` column, each of Q32's three strings; and `' OR '1'='1` as a `having` value on `role` | 400 for every one but the last, which is 200 with no rows. G1 still passes afterwards. |
| G33 | S1 with `TOKEN_MAIN` | `limits` has `minGroupSize` 5, `maxGroupKeys` 4, `maxMeasures` 10, `maxLimitPerGroup` 100, `maxBinEdges` 20 and `maxPartitionKeys` 4. No `summariesOnly`. |
| G34 | *owner*: after G1 and G8, the owner opens the token's calls and the audit log | A grouped query's row says `answer` `groups`, how many were served (`rows_served`) and how many were left out (`left_out`), with the hash and the columns of Q34. `left_out` is the true number of groups left out, whether or not the caller was told it: the row of a `tooFew` answer has it, and so does the row of an answer that left out fewer than k respondents. No row holds a group's key, a measure's name, a value from a condition or a respondent id. |
| G35 | *owner*: on `/admin/service-tokens`, make a token with "Summaries only" chosen; try to make one through the API with `pmw.read.aggregate` beside `pmw.read.usable` and no `pmw.read.curated` | The first holds exactly `pmw.read.aggregate`. The second is refused, saying the scope adds to what `pmw.read.curated` reads. |

When the run is over, ask the owner to withdraw the eighteen runs,
those made real included, and to revoke `TOKEN_SUMMARY`.

## 12. For the owner

- **Make a token**: `/admin/service-tokens`. For a test of the API, two:
  one with Curated and Test runs ticked (`TOKEN_MAIN`), and one with
  Curated alone (`TOKEN_CURATED`). Tick Usable on the first only if the
  holder should read real responses before you have judged them.
- **Responses, or summaries only**: the form asks which kind of token
  to make. "Responses" is the kind above. "Summaries only" makes a
  token that is served counts, averages and the like for groups of at
  least five accepted respondents, and is never served a response, a
  respondent's id, a company or anything a respondent typed. Give it
  only to a holder you trust, who needs the numbers and not the
  answers. It does not make the numbers anonymous: a holder who sets
  out to can work out a respondent's answers from the figures, one
  question to an answer (5.9). So it is not for anyone outside, and
  what is published from the figures is still yours to check. For the test
  plan it is a fourth token (`TOKEN_SUMMARY`).
- **Company names**: leave it unticked unless the holder must read
  which company each respondent named. Without it a token still groups
  by company, through a group id that does not say which. With it, the
  token reads names you told respondents are not published, so give it
  to as few holders as you can. For the test plan it is a third token
  (`TOKEN_COMPANY`: Curated, Test runs and Company names), which reads
  only test runs' invented companies unless real responses are accepted.
- **Prepare the fixture** (section 11.2): on `/admin/pm-workflow`, open
  the Test runs lane and the four test runs the tester named. On each
  one's page: for `fixture accept`, Curate, Accepted, Save judgement;
  for `fixture hold`, Hold; for `fixture exclude`, Excluded with any
  reason; for `fixture withdraw`, tick the confirm box under Withdraw
  and delete it. Tell the tester it is done.
- **See what a token did**: "Show calls" on its row, or `/admin/audit`
  filtered to it.
- **Cut one token off**: Revoke on its row.
- **Cut every token off at once**: set `PMD_API_ENABLED=0` in the
  server's environment and redeploy. Tokens stay as they are and work
  again when it is set back to `1`.
- **Change the rates**: `PMD_RATE_PER_MIN` and `PMD_EXPORT_PER_MIN`.
- **Change the smallest group** a grouped query will show:
  `PMD_MIN_GROUP_SIZE`, 5 unless set, never below 3, read when the
  server starts. It holds every grouped answer, for every token, and a
  larger number hides more. The manifest, the codebook and every
  grouped answer report it.
- **Before a token expires**, the page marks it within 14 days of its
  end. Make its replacement, hand it over, then revoke the old one.

## 13. Where the build differs from the owner's specification

The API was specified by the owner on 2026-12-15, before it was built.
A tester holding that specification should expect these differences.
Where the two disagree, this page describes the server.

| The specification | As built | Why |
|---|---|---|
| A token scope `pmw.read.synthetic`, and a request scope `synthetic`. | The token scope is `pmw.read.test` and the request scope is `test`. A request may still say `synthetic`, which means `test`. No token scope is named `synthetic`. | The owner named them test runs the same day, and the console says Test runs. |
| The synthetic scope returns synthetic rows as well as real ones. | `test` returns test runs and nothing else; `curated` and `usable` never return one. | The owner's decision of 2026-12-15: tests never mix with real data. |
| Five procedures. Removals were left open: a call listing removed ids, or tombstone rows among the changes. | Six. The sixth is `ListPmRemovals` (section 5.6), a call of its own with a `scope`, a `since` and pages. No tombstone appears in `ListPmRespondents`. | The owner's decision of 2026-12-15, so that a copy can be purged. |
| A removal means a withdrawal. | `ListPmRemovals` also lists a response that is still stored and has left the scope (`reason` `out_of_scope`): excluded, taken off the accepted list, or moved between real and test. | A copy has to drop those too, and it has no other way to learn of them. |
| Five datasets, and `all`. | Six, and `all`: `answers` is every answer a respondent gave as one table in the form's order. `all` is JSON only. | The console's export gained it; the API serves the same datasets. |
| The example row has `userId`, `status`, `taskCount`, `formVersion`. | Row keys are the dataset's column names, in `snake_case`: `user_id`, `review_status`, `answered_tasks`, `form_version`. Only the envelope around the rows is `camelCase`. | The specification called its example illustrative; the columns are the views', so a CSV, a JSON row and the manifest agree. |
| `GetPmRespondent` nests profile, tasks, added tasks, tools, time split and open answers. | The profile's fields are on the respondent object itself. Added tasks are in `tasks` with `is_added` true. The lists are `tasks`, `tools`, `time_split` and `open_answers`. | One shape for a respondent wherever it appears, the `all` export included. |
| `nextPageToken` is `""` on the last page. | It is absent on the last page, as every zero value is (section 3). | Connect's JSON leaves zero values out. |
| With the API switched off, the manifest says so. | Every procedure answers `503 unavailable`, the manifest included. | One answer for everything is harder to get wrong than a manifest that half works. |
| Failed authentication: ten per fifteen minutes per address. | Ten, refilled one every 90 seconds: the same rate, recovered gradually. While an address is locked out, a call with a valid token from it is refused too (`429`). | The refusal comes before any lookup, so it cannot know the token is good. |
| Every call is recorded, including refusals. | Every call that carried a valid token is. A request refused for its shape before the token is read leaves no row (section 10). | There is no token yet to record it against. |
| Curated is ticked by default when a token is made. | Every token that reads responses holds `pmw.read.curated`; it cannot be left off one. A token made as "Summaries only" holds `pmw.read.aggregate` and nothing else. | A token that reads rows could call nothing without it. The summaries scope is the one that stands alone. |
| Nothing about fields the server does not know. | Refused with `400` (section 3). | A misspelt field that is quietly ignored returns the wrong data with a `200`. |
| The survey asks for no company, and no dataset has one. | From form version `pmw-2026-12-16.4` the survey requires the respondent's company. Every dataset ends with `company_group`, `company_name` and `company_key` (section 6.1); the last two need the token scope `pmw.read.company`. A test run submitted without a valid company is refused. | The owner's decisions of 2026-12-16: to tell survey takers apart and group them by company, and that a token reads an opaque group id, not the name, unless it is given the name. |
| Three token scopes. | Five. `pmw.read.company` adds the two company columns to rows another scope reads, and is never named by a request. `pmw.read.aggregate` reads summaries only (section 4). | The same decision, and the owner's query specification of 2026-12-16. |

Not different, and worth saying because a tester will check: the token
format, the single `invalid service token` answer, `403` for a scope not
held, `404` for every respondent out of reach, the page sizes (default
100, most 500), the 1000-id and 8 MB caps, the two per-minute rates,
the lifetimes of 30, 90 or 365 days, what no scope can read, and that
no address is allowlisted: any address may call with a valid token.

### The codebook, against the query specification of 2026-12-16

The owner's query specification of 2026-12-16 puts a query procedure on
this service, built in steps; the codebook is its first. These are the
differences a tester holding it should expect.

| The specification | As built | Why |
|---|---|---|
| Canonical ids are stable slugs, the mapping between versions confirmed by the owner. | `<kind>.<item id>`: `task.D01`, `profile.role`. | An item id is already never reused for a different item. A ledger of every id the form has served (`internal/pmworkflow/testdata/instrument_ids.json`) is checked by a test that refuses a reused or changed id, so the mapping is reviewed in the change that makes it. |
| The request takes `formVersion` and `dataset`. | It also takes `scope`, the scope the form versions' counts are taken at. | Without it the counts would be at `curated` only, and a token holding `test` could not see its own test runs counted. |
| A form version has `formVersion`, `firstServedAt`, `lastSubmittedAt` and `respondents`. | It also has `consentVersion` and `current`, and the version served now is listed before anyone has answered it, with no `firstServedAt`. | So a caller can tell a new version from an unanswered one. |
| Column types include `object`. | No column of the six datasets is an `object`. A `dist` measure's column in a grouped answer is typed `object` (5.9). | |
| `identifying` and the scope `pmw.read.company`. | Built: `company_name` and `company_key` are `identifying` and need the scope. A token without the scope is served rows without the two columns by every procedure that names no column; `QueryPm`, where a request can name one, answers the specified `403` (5.8). | A token that never asked for the columns should not be refused its export for them. |
| A company's group is not mentioned. | `company_group`, an opaque id every token reads. | The owner's decision of 2026-12-16: a caller can group by company without being told which. |

### The query procedure, against the same specification

`QueryPm` (section 5.8) is the specification's second step: `select`,
`where`, `orderBy`, pages, `asOf` and `includeTotal`.

| The specification | As built | Why |
|---|---|---|
| `shape` and `format`. | Not built. A request that sends one of those fields is refused, `400` `unknown field`, never answered as if it had not been sent. Rows come back as JSON. | They are the specification's fifth step. |
| A page token must be sent with an identical query. | Identical in `dataset`, `scope`, `select`, `where`, `orderBy`, `formVersion` and the grouping and partition fields. `limit` and `includeTotal` may change between pages. | Neither changes which rows a question matches or their order, and a caller may reasonably want a smaller last page or the total late. |
| Tie-breakers are `user_id`, then `position` on child datasets. | `user_id`, `position` and the row's item id; on `answers`, `user_id`, `part_order`, `position`, `item_id`. | `position` alone does not tell rows of `answers` apart: it restarts in each part of the form. The item id makes a tie impossible. |
| Text sorts by code point after `lower()`. | The same, on the text's first 256 characters. | It bounds the size of a page token, which carries the last row's sort key. |
| Times are RFC 3339. | A query takes a time to the second, in a condition and in the order: a fraction of a second in the stored time or in the value is dropped. | Rows carry times to the second. A condition that compared finer than that could not be checked from the rows, and `eq` with a time copied from a row would find nothing; an order finer than that could not be worked out from them. |
| Nothing about missing values in a condition. | A comparison with a missing value is false, so `not`, `ne` and `nin` match rows with a missing value. | In SQL those rows match neither a condition nor its negation, and vanish from both. |
| Ordered enums compare by the instrument's option order. | By the order of the form served today. An answer that is not one of today's options, one not given or an option only an older form had, matches no ordering comparison and sorts with the nulls. | One order for a query that spans form versions. No option has been renamed or removed so far. |
| A value outside a column's allowed values. | Allowed for `eq`, `ne`, `in` and `nin`, with a warning; refused for an ordering comparison on an ordered enum. | The first matches nothing, which is an answer. The second has no place to compare from. |
| Later pages skip responses withdrawn before `asOf` and filter withdrawals at read time. | A withdrawn response is deleted, so no page can serve it. | There is nothing left to filter. |
| Rows changed after `asOf` are not read by later pages. | The same, and the response says so: a warning on every page from then on, and a `snapshotHash` that differs from the first page's. | A caller cannot otherwise tell a complete read from one that lost rows. |
| `snapshotHash` is a hash of `asOf`, scope, counts by status and form versions. | The same, taken as of `asOf` on every page, so it moves when the scope's contents as of `asOf` change. It is keyed with a secret the server holds. | That is what lets it report a change. Unkeyed, its input is a time the caller is told and a few small numbers, so the counts could be found by trying them, and a token that reads summaries only would learn how many respondents a scope holds. |
| An expensive query is `429`. | When a statement passes 2 seconds, or the response 8 MB. No cost is estimated in advance. | At the survey's size no query comes near either. |
| The audit row holds a hash of the query and the columns used. | The same, with the dataset, scope, page size and whether a total was asked for. A refused query's row has the outcome and no hash or columns. | A request the server did not understand has no trusted column names to record. |

### Grouped queries, against the same specification

`QueryPm` with `groupBy` (section 5.9) is the specification's third
step. **The first row is a decision for the owner**: the build is
stricter than the specification, on purpose, and can be made to match
it.

| The specification | As built | Why |
|---|---|---|
| A group of fewer than k respondents comes back with its keys, every measure `null` and `suppressed: true`. | It is left out of the answer: no row and no keys. `suppression.suppressedGroups` says how many were, to a token that reads rows, when they hold at least k respondents between them. | At this survey's size a small group's keys are an answer about a person. "The one respondent of this role, at a firm of this size, who marked this task remove" needs no figure beside it, and with four keys the keys of the small groups are close to the rows themselves. A token that reads summaries only would be reading them. Returning the keys as the specification has it is a small change in one place ([ADR 0037](adr/0037-a-grouped-answer-says-nothing-about-a-small-group.md)). |
| A `where` that fewer than k respondents match returns every group suppressed. | No rows, `totalCount` 0 and `"suppression": {"k": 5, "tooFew": true}`, with no count of groups: the same answer whether a few matched or none. A token that reads summaries only gets that answer whenever no group holds k, however many matched. | A count of suppressed groups would tell a few from none, and that is how one person is found by narrowing a `where`. And to a token that cannot read rows, an empty answer that is not `tooFew` says small groups exist. |
| `suppression` is `{k, suppressedGroups}`. | Also `tooFew`. And `suppressedGroups` is given only to a token that reads rows, and only when the groups left out hold at least k respondents between them; otherwise it is absent, as when none was left out. | The row above, and its twin: a `where` of "this large group, or that one person" would otherwise be answered yes or no by the count of groups left out. And a key's possible values are a short list, so to a token that cannot read rows the count would say which values a few hold. An independent review of the build found both on 2026-12-17. |
| `share` and `dist` are computed after suppression. | The same. A `share` is of respondents: the group's over those of every group shown, before `having`. A `dist` counts rows. | The specification does not say what a share is a share of. Respondents are what the minimum is about. |
| A `dist` bucket below k is reported as `"<k"`. | **For the owner, with the first row:** a value fewer than k of the group's respondents gave is left out of the `dist`, name and number, judged by the respondents who gave it and not the rows that hold it. | The same reason as the first row: the name is an answer. A `dist` of one column inside groups of another lists exactly the small combinations that grouping by both leaves out. Nine tasks from one person are one person. |
| Nothing about a measure few respondents contributed to. | A measure of a column is `null` unless at least k of the group's respondents have a value in the column, `count` included. A `mode` is chosen among values k or more gave. | In a group of twenty where one gave `hours`, the mean is that one's answer. The same review found it. |
| `having` cannot reference `count_respondents` with a value below k. | The same, for every comparison and under a `not`: `400`. | |
| `limitPerGroup` applies to the first group key. | The same. It needs an `orderBy`, and with one key it leaves nothing out and says so in a warning. | "The first" needs an order. |
| `partitionBy` for the first rows of each partition. | Built, on a query of rows (5.8): with `limitPerGroup` and `orderBy`, at most 4 columns, never typed text. | |
| `pmw.read.aggregate`: grouped queries only, at `curated`; no row output, no free-text column and no company column in output. | The same, and stricter in one way: such a token may not name a column that is read as rows only anywhere in a query, `where` included, and `user_id` and `company_group` are among those columns. | A condition on a respondent's id, or on text only one person typed, is how one person is subtracted from a total. Output was never the only way out. |
| Nothing about the manifest and codebook for such a token. | The manifest says `summariesOnly`, lists only the columns the token may name, and gives no count, form version or time about fewer than k; the codebook lists the version served and the versions k or more answered, with no count under k and no `firstServedAt`. | A count is an answer too, and so is that a version was answered at all, and when. |
| Nothing about `role`'s typed text. | For such a token `role` is the answer chosen: `Other`, never `Other: ` and what was typed. | The specification gives it no free-text column in output, and this is free text inside a column of fixed answers. The same review found a `dist` handing it back. |
| `pmw.read.company` requires a row scope. | The same, and so do `pmw.read.usable` and `pmw.read.test`. `pmw.read.aggregate` beside `pmw.read.curated` is allowed and adds nothing. | A token is made only with scopes that read something. |
| Measures by column type. | As the codebook has listed them since its first version. A `string` column takes `count` only: there is no `dist` or `mode` of `task_id`. | Group by it instead. |
| A key of `bins` is a string such as `"1-5"`, with `>=20` for the last. | The same, with `<a` for values under the first edge. | They have to go somewhere. |
| A time key by `day`, `week`, `month` or `quarter`, weeks from Monday in UTC. | The same. The key is the bucket's first moment, as a time. | |
| Nothing about precision. | Worked-out figures are rounded to six decimal places, and a mode's tie goes to the first value by code point. | So an answer does not depend on the server. |
| Suppression applies at every scope. | The same, `test` included, and for every token. One that reads summaries only gets the groups and figures one that reads rows does, with three differences that each keep something from it: it is not told how many groups were left out; an answer with no group to show is `tooFew` for it; and it reads `role` as the answer chosen, so the roles respondents typed are one group, `Other`. | One rule to test, and three places it is stricter. |
| Nothing about what suppression cannot do. | Section 5.9 says it. **For the owner:** the minimum stops a figure being about a few people by accident. It does not stop a holder who means to learn about one respondent: two figures of one answer, or two answers, subtract to one person. So the summaries scope is least privilege for a holder the owner trusts, not an anonymity guarantee and not safe to hand to anyone else. Making it so would take a fixed list of questions or blurred figures, which is a separate piece of work. | A holder, and the owner, should not take it for more than it is. The same review found the documents saying more than was true. |
