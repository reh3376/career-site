# 0037. A grouped answer says nothing about fewer than k respondents, and one scope reads summaries only

Status: Proposed 2026-12-17. Built as written. One point departs from the
owner's specification (a small group's keys are left out, where the
specification keeps them) and waits on the owner's decision.

## Context

`QueryPm` (ADR 0036) answers a question about one dataset with rows. A
program that wants a figure, "the mean pain of each task, by role", had
to read every row the figure is made of and work it out itself. That is
the same problem ADR 0036 set out to shrink, one step on: the consumer
holds raw responses only because the server cannot add up.

The owner's query specification of 2026-12-16 makes grouping its third
step: `groupBy`, `measures`, `having`, a limit to each group, and a
token scope, `pmw.read.aggregate`, for a holder that should see figures
and never a response. It also sets the rule that makes a figure safe to
hand out: a minimum group size, `k`, five unless the server is set
otherwise and never below three. The owner's rule for what is done with
the data, set on 2026-12-15, is the reason for all of it: summaries
must not let anyone identify an individual respondent.

The survey is small. A few dozen respondents, split by role and firm
size and what they said of one task, is groups of two and one almost at
once. So the questions were what a small group's row should look like,
what a caller may learn about how much was left out, and what a token
that reads no rows may name.

## Decision

**A grouped query is the same procedure with `group_by`.** `QueryPm`
with `group_by` and `measures` returns one row per group: its keys, and
what was worked out for it. With neither it is the query of rows it
was. `select` is not taken with `group_by`; a grouped answer's columns
are its keys and its measures.

**A group key is a column, a time cut to a bucket, or a number sorted
into bins.** At most four. A column can be a key when the codebook says
it is `groupable`: never `user_id`, and never text a respondent typed.
A time is always bucketed (day, week, month, quarter; in UTC, a week
from Monday), and its key is the bucket's first moment. Bins are
half-open ranges named `<a`, `a-b` and `>=b`.

**Fourteen measures, each under a name the caller gives.** `count`,
`count_respondents`, `sum`, `mean`, `min`, `max`, `median`, `p25`,
`p75`, `p90`, `stddev`, `share`, `dist` and `mode`. The codebook says
which each column takes. A name is lower-case letters, digits and
underscores, is not a column's, and is never part of a statement: the
statement calls the measures `m1`, `m2` and so on, and the name is put
on the answer afterwards. Worked-out figures are rounded to six decimal
places, so two servers give the same number.

**A group of fewer than k respondents is not in the answer at all.**
Not its figures and not its keys. The specification had a suppressed
group keep its keys, with every measure null and `suppressed: true`.
This build leaves the row out, for this reason: a key is an answer.
"Role X, firm size Y, marked this task remove" is a fact about a person
with every number beside it blanked, and with four keys a listing of
the small groups' keys is close to a listing of rows. A token that
"reads no row" would be reading them. One rule for every token is also
one rule to test.

It is done in the statement and not after it:

```
b  the rows the question matches, as of its moment
g  b grouped: each group's keys, its respondents, its aggregates
s  the groups of g holding at least k respondents
h  the groups of s the having keeps
```

Everything a caller can see or steer reads from `s` or later. So a
small group has no row, nothing sorts by it, no `having` can test it,
and it is in no share's total. There is no step in which a small
group's figures exist and wait to be removed. A group's size is its
respondents, not its rows: nine tasks from one person are one person.

**The answer says how many groups it left out, unless that is itself
an answer.** `suppression` carries `k` and `suppressedGroups`. When the
whole question matches fewer than k respondents, none included, the
answer has no rows and says `tooFew: true` and nothing else: not how
many groups there were, and not a `totalCount` other than 0. Otherwise
"one group left out" against "none" would tell a caller whether
anybody at all matched a condition, which is how one person is found:
narrow the `where` to them and ask.

**A share is of the groups shown.** `share` is a group's respondents
over the respondents of every group in the answer before `having`. A
group left out is not in the total, so a share cannot be turned back
into the size of what was hidden.

**A dist hides a count held by few.** `dist` returns the rows holding
each value. A value that fewer than k of the group's respondents gave
is in it with `"<k"` for its count: that somebody in a group of k or
more gave an answer is not a secret, and how few did is.

**A having cannot ask after small groups.** A condition that compares
a `count_respondents` measure with a number under k is refused. It
could only ever be true of a group that is never shown, and allowing
it would invite the reading that an empty answer means there are none.

**The handler checks the rule once more.** Each group's row comes back
from the database with its respondent count on the end, which is not
part of the answer. Before anything is served the handler checks every
one is at least k, and that there are no rows when the question matched
fewer than k. A failure is a 500 and nothing is served. The statement
is what keeps the rule; this is a second piece of code that would have
to be wrong in the same way.

**`pmw.read.aggregate` reads summaries only.** A token holding it
without `pmw.read.curated`:

- calls `GetPmDataManifest`, `GetPmCodebook` and `QueryPm`, and no
  other procedure;
- must group: a query of rows is refused, `403`;
- reads the curated scope and no other;
- may not name, in any part of a query, a column that is read as rows
  only: `user_id`, anything a respondent typed, and the company
  columns, the opaque group id included. Not in `where`, not as a key,
  not in a measure. A `where` on a respondent's id is how one person is
  subtracted from a total; a group key of a company's group says which
  responses are one firm's;
- is told nothing by the manifest or the codebook about fewer than k
  respondents: no count under k, no form version fewer than k
  answered, and no time of a last submission or change among fewer
  than k. Those are answers too, and the procedures that describe the
  data are the first thing such a token calls.

It is the one scope a token may hold without `pmw.read.curated`. Beside
curated it adds nothing: a token that reads rows can already ask for a
summary of them. Usable, test and company each add to what curated
reads, so a token holds them only with curated. The rule is in
`servicetoken.Grantable`, where it can give its reason, and in the
table's CHECK (migration 00086), where nothing gets past it.

**The snapshot hash is keyed.** Every answer of `QueryPm` carries a
short hash of what the query read: its moment, its scope, and how many
respondents the scope held at each review status and form version (ADR
0036). As a plain SHA-256 that was harmless while every caller could
read the rows it counts. A token that reads summaries only is told the
moment and chooses the scope, and the rest is a few small numbers, so
it could try every count until one gave the hash and read off how many
respondents a scope holds, the very number the manifest withholds
when it is under k. The hash is now an HMAC under a key derived from
the server's secret, for every token. It still names a state and still
moves when the state does; nothing can be worked out from it.

**A method says which other scopes open it.** The contract's
`service_scope` names one scope. A new method option,
`service_scope_or`, lists others that open the same method, and the
three procedures above carry `pmw.read.aggregate` in it. The policy
table reads it at boot and refuses one that names a scope outside the
vocabulary, repeats the method's own, or sits on a method no token
calls. So which procedures a summaries-only token reaches is in the
contract, beside the level, and not in a handler.

**The first rows of each partition.** `limit_per_group` with
`group_by` keeps the first groups, in the query's order, of each value
of the first group key. Without `group_by`, with `partition_by`, it
keeps the first rows of each partition: "each role's three most painful
tasks". That is a query of rows and is held to every rule of one.

**The minimum is part of the question.** A grouped query's hash
includes k, so a page token made under one minimum is not honoured
under another.

**The audit row says what the caller was not told.** For a grouped
query: that the answer was groups, how many were served and how many
were left out, the true number even when the caller was told only "too
few". The audit log is the owner's. It holds no key, no value and no
measure's name.

## Alternatives considered

**Keep a suppressed group's keys, as the specification has it.** It is
the friendlier answer: a caller sees which groups exist and that their
figures are withheld. It was not built because of what the keys say at
this survey's size, above. It remains a one-line change in one place
(`s` would keep every group and blank the measures of the small ones),
and it is the owner's call: the difference is listed in the reference,
section 13.

**Suppress in the handler, after the statement.** Simpler SQL. But then
every sort, `having`, share and total has to be redone or re-checked in
Go for what it leaked before the groups were dropped: a `having` on a
small group's mean would still decide whether a row came back. Cutting
the groups before anything can read them makes those leaks impossible
to write.

**Add noise to the figures, or round them.** Differential privacy is
the principled answer to the limits below. It was not built: at a few
dozen respondents the noise needed to protect one person swamps the
figure, and a consumer that publishes numbers the owner cannot check by
hand is its own problem. Worth revisiting if the survey grows past a
few hundred.

**A separate procedure for summaries.** It would make the scope a
plain one-method scope. It would also be a second parser, a second set
of conditions and a second audit shape for the same question. One
procedure, with the scope deciding which forms of it a token may send,
is less to keep right.

**Let a summaries-only token filter on anything.** The spec says only
that it gets no row output. But a condition on a respondent's id, or on
text only one person typed, lets a holder ask for "everyone" and
"everyone but one" and subtract. The columns that pick out one person
by themselves are closed to it. Others still can in combination: see
the limits.

## Consequences

**What the minimum group size protects against, and what it does
not.** It stops a figure being about one or two people by accident,
which is the common way a summary of a small survey gives someone
away. It does not make the summaries anonymous, and nothing here should
be read as saying so:

- **Subtraction.** Two answers that differ by one small group give
  that group away. The roles shown add up to 17 respondents and the
  scope holds 21: the role left out has 4. A dist with one value hidden
  and a count of the rest beside it gives the hidden count. A mean over
  everyone, and the means of the groups shown, give the mean of the
  group that was not.
- **Before and after.** The same question asked before and after one
  response arrives differs by that response.
- **Narrowing.** Conditions on ordinary columns can still pick out one
  person in a small survey: one role, one firm size, one month. A
  question that matches them alone is answered "too few", but the same
  conditions, negated, subtract them from a total. The count of groups
  left out, taken with and without a condition, says the same of a
  small group's existence.
- **Extremes.** A group's `min` and `max` are values one respondent
  gave. The group is large enough that nothing says whose, and the
  value is still a person's.

So `pmw.read.aggregate` is the least a holder needs to see figures, and
it keeps a careless or curious holder from being handed a person. It is
not a guarantee against a holder who sets out to rebuild one. A token
of either kind goes only to a holder the owner would trust with the
rule "summaries must not identify a respondent", and what is published
from the figures is still checked against that rule by a person.

**A caller cannot list the groups that exist.** With the keys left
out, an answer does not say which roles had too few respondents, only
how many did. A consumer that needs the full list of possible values
reads it from the codebook.

**Raising k hides more, at once.** `PMD_MIN_GROUP_SIZE` is read at
start-up. A consumer reads the minimum from the manifest and from every
grouped answer, and should print it beside any figure it publishes.

**A summaries-only token is refused, not narrowed.** Naming a column
it may not read is a `403` that names the column, as for the company
scope in ADR 0035, and for the same reason: a query that quietly
dropped a condition would answer a different question with a `200`.

**Rolling migration 00086 back revokes summaries-only tokens.** The
older rule wants `pmw.read.curated` on every token. Handing a
summaries-only token that scope would hand it rows it was made not to
read, so the down migration revokes it first, with a reason, and only
then rewrites its scopes. A token that held both loses the summaries
scope and carries on.

**More to test, and it is tested from outside.** The end-to-end tests
work every grouped answer out a second way, from the export's rows, in
code that shares nothing with the engine, and check that no group under
k appears in any answer, by its figures or by its keys.
