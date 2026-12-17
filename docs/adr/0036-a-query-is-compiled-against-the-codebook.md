# 0036. A query is compiled against the codebook; nothing a caller sends becomes SQL

Status: Accepted 2026-12-16

## Context

The data API (ADR 0034) served the PM workflow review's datasets whole:
a list of respondents, one respondent, or an export of a dataset. A
program that wanted "the tasks rated 4 or 5 by people at firms of 51 to
200" had to export every task and every respondent and work it out
itself.

That is at odds with a rule the owner set for the consumer on
2026-12-15: it keeps no raw responses between sessions and refetches
each time. A consumer that must fetch everything to answer anything
holds far more raw data, far more often, than its question needs.

The owner's query specification of 2026-12-16 settles the direction:
one query procedure on the same service now, built in steps, with a
thin GraphQL layer over the same engine later if it is still wanted.
The codebook (`GetPmCodebook`, FR-PMD-16) was step one: it says, for
every column, its type, its allowed values and their order, and which
operators it takes. This record is about step two: filters, sorts and
pages over one dataset.

A procedure that takes column names, operators and values from a
caller and turns them into a statement is the classic way to let a
caller write the statement. The data behind it includes text
respondents typed, companies they named, and rows no scope may read.
So the questions to settle were how a request becomes a statement, and
what a multi-page read means while the data changes under it.

## Decision

**One procedure, `QueryPm`, at the `SERVICE` level.** It takes a
dataset, a scope, the columns to return, a condition tree, an order and
a page size, and answers with rows. It is read by the same interceptor,
the same token and the same scopes as the rest of the service, and it
is recorded like them.

**A request is compiled against the codebook, and nothing it carries is
ever SQL text.** `internal/pmquery` holds the engine, and it knows
nothing of the survey: it is handed a schema built from the codebook's
own column table.

- A column a request names is looked up in the schema. What goes into
  the statement is the schema's spelling of it, quoted, and the schema
  refuses to exist if any of its names is not a plain identifier. The
  request's spelling reaches an error message and nothing else.
- An operator, a direction and a null placement are each matched
  against a fixed list.
- Every value is a bound parameter, typed by its column. Text search
  uses `position()` and `starts_with()`, not `LIKE`, so a `%` typed by
  a caller is a character to find.
- The only relations a statement names are the six `v_pmw_*` views.
  The scope's row filter is the same text every other procedure uses
  (`pmworkflow.DataScopeFilter`), applied to the dataset and, for a
  child dataset, to the respondent it is joined to.

A test sends one marker as every text a request can carry and asserts
it is bound and never written; another asserts every statement reads
only the views.

**The database refuses what the engine should never ask.** A query
runs in one transaction that is read-only and repeatable-read, with a
statement timeout of two seconds. Read-only is the second lock on the
door: whatever a statement turned out to be, it cannot write.
Repeatable-read makes the page, its total and the snapshot's counts
describe one state. A statement the timeout stops is `429`, "query too
expensive; narrow it", not a fault.

**A condition is true or false, never unknown.** In SQL, `NOT (pain >=
4)` silently drops every row with no pain given. Here every leaf is
written so that a missing value makes it false, which makes `not`, `ne`
and `nin` plain complements: "not rated 4 or more" includes the tasks
with no rating. A caller who wants only rated tasks says so with
`not_null`. This is the behaviour a person reading the request would
expect, and it means a condition and its negation always split a
dataset in two with nothing lost between them.

**A time is a time to the second, as rows show it.** The datasets
serve times to the second and store them to the microsecond. A
condition that compared the stored value would make `eq` with a time
copied from a row match nothing, and `gt` with it match the row
itself; an order by the stored value could not be worked out from the
rows. No caller could check either from what it was served. So a
query drops any fraction of a second first, from the column and from
the value, in conditions and in the order alike. Rows within one
second tie and fall to the next key, and the page token carries the
second. The moment a query reads as of is the one place the stored
time is used whole.

**An ordered answer is compared and sorted by its place, not its
spelling.** Firm size, years as a PM and job size are ranges whose
options do not sort alphabetically ("11 to 50" before "2 to 10"). The
engine ranks a value by its position among the options of the form
served today. A value with no place, an answer not given or an option
only an older form offered, has no rank: it sorts with the nulls and
matches no ordered comparison. Comparing against a value that is not
an option is refused, because the caller has misread the codebook.

**Text sorts the same on every server.** By code point, after
`lower()`, in the `C` collation, on the first 256 characters. A
server's own collation would make the order depend on where the
database was built, and a page token made on one would mean something
else on another. The cut bounds a page token; two texts alike for 256
characters tie and fall to the next key.

**Pages are keyset pages over a total order.** After the caller's keys
the engine appends the row's own identity (the respondent, the row's
place in the form, its item id), so no two rows compare equal and a
page boundary never falls between twins. The next page is "rows after
this key", written per key according to its direction and where its
nulls go. There is no offset: an offset re-reads what it skips and
shifts when a row arrives.

**A query reads as of its first page.** The first page fixes `as_of`
from the database's clock; every later page reads only rows whose
respondent was last changed at or before it. So:

- a response that arrives after the first page is not part of the
  query, on any page or in its total;
- a response that is judged, corrected, moved or withdrawn after the
  first page leaves the pages that remain. It is not served in its new
  state, because that state is not the one the first page described,
  and not in its old state, because that is gone. Withdrawal needs no
  special case: the row no longer exists;
- the response says so. `snapshot_hash` names the moment, the scope
  and how many respondents the scope held at each review status and
  form version as of `as_of`. The first page's hash travels in the
  page token; a later page whose own hash differs adds a warning
  telling the caller to ask again from the start for a complete read.

One case is not prevented, only detected. A row is stamped when the
transaction storing it begins and visible when it commits. A response
whose storing straddles the first page's instant is stamped before
`as_of` and was not there to read; a later page can serve it. The
window is the few milliseconds a submission takes, the count it
changes moves the hash, and the caller gets the same warning. Closing
it outright needs the first page's transaction snapshot to outlive the
request, or a transaction id on every row and in every view; neither
is worth carrying for a window this narrow that is reported when it
opens.

**A page token is signed and belongs to one question.** It carries a
hash of the question (dataset, scope, select, conditions with their
values, order, form version), the scope, the id of the service token
it was issued to, `as_of`, the first page's snapshot hash and the last
row's sort key, under an HMAC-SHA256 whose key is derived, with a
label of its own, from a secret the server already holds. A token
presented with another question, scope or service token is refused as
not matching; a forged or altered one as not issued here; one more
than an hour past `as_of` as expired. Without the signature a caller
could write their own cursor and their own `as_of`.

`limit` and `include_total` are not part of the question. A caller may
change the page size mid-read or ask for the total on a later page:
neither changes which rows the question matches or their order, and
refusing them would only make the last page awkward.

**A column that needs a scope is refused by name, and left out when
nobody named it.** Naming `company_name` or `company_key` anywhere in a
request, in `select`, a condition or the order, directly or as
`respondent.company_name`, without `pmw.read.company` is `403`, "column
company_name needs pmw.read.company". A request that names no columns
gets every column its token may read, which for most tokens is all but
those two. This is ADR 0035's rule carried through: a token is never
refused for columns it did not ask for.

**The audit row names the question and its columns, never its values.**
A condition's value can be a respondent's own words or a company's
name. The row keeps the dataset, the scope, the page size, a SHA-256
of the question and the list of columns it named. The handler adds the
last two through a small hook, `auditpolicy.Note`, which keeps a detail
only if the procedure's entry lists its key, so the rule that nothing
is recorded unless it is named holds for what a handler says as it
does for what a request carries.

## Alternatives considered

- **GraphQL now.** The owner's decision: the engine first, and a
  GraphQL layer over it later if still wanted. The hard parts (what may
  be asked, snapshots, pages, scopes, the audit) are the same either
  way and belong in one place.
- **A read-only database role and SQL from the caller.** The views
  alone are not the boundary: the scope filter, the company columns'
  scope and the audit are in the server. And a caller's SQL can always
  be made expensive.
- **A query-builder library.** The statements are few and fixed in
  shape; the checks are the point, and they are specific to the
  codebook.
- **Offset paging.** Simpler, and wrong whenever a row arrives or
  leaves between pages.
- **A new secret for page tokens.** One more setting to lose. The key
  is derived from an existing server secret under a label of its own,
  so a signature made for one purpose is never valid for another.
- **Three-valued conditions, as SQL has them.** Faithful to the
  database and a trap for a caller: the rows a negation drops are
  exactly the ones nobody thinks to look for.

## Consequences

- A consumer can ask for what it needs and hold only that. The
  exports stay for a consumer that does want a whole dataset.
- The codebook is now load-bearing: a column, its type, its operators
  and its scope are read from one table by the codebook, the manifest,
  the exports' withheld columns and the engine. A new column is
  queryable when it is listed, and not before.
- `updated_at` on a response is part of the read contract: anything
  that changes what a row says must move it. Every such change does
  today, through the table's trigger.
- Ordered comparisons follow the form served today. If a later form
  renames an option, answers given under the old name stop ranking
  until the codebook maps them; the codebook's item ledger is where
  that mapping would go.
- The later steps of the specification (grouping, measures and
  suppression of small groups; wide and columnar output) add to this
  engine. Their request fields do not exist yet, and a request that
  sends one is refused by name by the strict JSON codec (FR-PMD-15),
  not silently ignored.
- A query's cost is bounded by the statement timeout, the page size,
  the response cap and the token's rate, not by an estimate. At the
  survey's scale every query is far inside all four.
