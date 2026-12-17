# 0037. A grouped answer says nothing about fewer than k respondents, and one scope reads summaries only

Status: Proposed 2026-12-17. Built as written. One point departs from the
owner's specification (a small group's keys, and a value few gave in a
`dist`, are left out, where the specification keeps the first and marks
the second) and waits on the owner's decision.

An independent review of the build on 2026-12-17, before anything was
pushed, found four places where one answer said something about fewer
than k respondents. They are fixed and are part of the decision below:
a figure worked out from a column few respondents gave a value for, the
count of groups left out, a role's typed text, and the codebook's list
of form versions. A second read of the fixes found that the count of
groups left out still named small groups to a token that cannot read
rows, which is fixed, and that this record and the reference claimed
more for the rule than it does, which is corrected under Consequences:
the rule stops accidents, not a holder who means to find a person. A
third read found one corner of the same leak, an empty answer that was
not "too few", which is fixed, and nine sentences that still said too
much, which are corrected.

## Context

`QueryPm` (ADR 0036) answers a question about one dataset with rows. A
program that wants a figure, "the mean pain of each task, by role", had
to read every row the figure is made of and work it out itself. That is
the same problem ADR 0036 set out to shrink, one step on: the consumer
holds raw responses only because the server cannot add up.

The owner's query specification of 2026-12-16 makes grouping its third
step: `groupBy`, `measures`, `having`, a limit to each group, and a
token scope, `pmw.read.aggregate`, for a holder that should see figures
and never a response. It also sets the rule meant to keep a figure from
being about one or two people: a minimum group size, `k`, five unless
the server is set otherwise and never below three. The owner's rule for what is done with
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

**A figure worked out from a column needs k respondents who gave the
column a value.** A group is sized by its respondents, and a measure of
a column is worked out from the ones who answered it, who can be fewer.
Twenty marked a task and one said how long it takes: the mean of that
group's hours is one person's answer in a group that passes the
minimum. So in `g` every aggregate of a column is given only when at
least k of the group's respondents have a value in it, and is null
otherwise, the count of values included, which would say "one". A
count of rows reads no column and is given as it is.

**The answer says how many groups it left out when that is about k or
more respondents.** `suppression` carries `k` and `suppressedGroups`.
The count of groups left out is a figure about the respondents in them
and is held to the rule every other figure is: it is given when those
respondents, each counted once, number at least k, and is absent
otherwise, as it is when nothing was left out. When the whole question
matches fewer than k respondents, none included, the answer has no rows
and says `tooFew: true` and nothing else: not a `totalCount` other than
0. Without this, "one group left out" against "none" tells a caller
whether anybody at all matched a condition, which is how one person is
found: narrow the `where` to them and ask. The first build stopped that
only for the whole question. A `where` of "this large group, or that
one person" passed it, and the count of groups left out answered yes or
no about the person in one request.

**A token that reads summaries only is never told how many groups were
left out.** The values a key can hold are a short list, and the
codebook gives it. Where one value is shown and the count says three
were left out, each of the three others is somebody's: the keys of the
small groups, read off by counting what is missing. So that token's
answer carries `k`, and `tooFew`, and nothing else about what is not
there: the answer does not say whether a value it does not show was
given by a few or by nobody. A token that reads rows is told the
count, under the rule above, since it could list the groups itself.

**For that token an answer with no group to show is "too few",
however many matched.** A question that k or more respondents match,
all of them in groups of fewer than k, has no rows. Told apart from
"too few", that empty answer says at least two small groups exist, and
with a key of two values it names both: "of this role, somebody added
a task of their own, and fewer than five did". So a token that reads
summaries only is answered `tooFew` whenever no group holds k. A token
that reads rows is told how many groups there were.

The two kinds of token otherwise get the same groups and the same
figures. They differ in these two things and in how `role` is read
(below), each of which keeps something from the token that cannot
read rows.

**A share is of the groups shown.** `share` is a group's respondents
over the respondents of every group in the answer before `having`. A
group left out is not in the total, so a share by itself does not give
the size of what was hidden. Taken with other figures it does: a
group's respondents over its share is the respondents shown, and the
manifest's count for the scope, less that, is how many were not (see
Consequences).

**A dist and a mode name only values k or more gave.** `dist` returns
the rows holding each value at least k of the group's respondents
gave. A value fewer gave is left out, name and count. The
specification has it kept with `"<k"` for its count, and the first
build did that. It is left out for the reason a small group's keys
are: the name is an answer. A `dist` of years as a PM inside groups by
firm size lists exactly the small combinations that grouping by both
leaves out, and a `dist` of a column that can hold typed text hands the
text back. A `mode` is the commonest of the same values, and null when
there is none. This is the second half of the one departure from the
specification, and the owner's to decide with the first.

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
- reads `role` as the answer chosen. A respondent who chooses Other
  may type a role, and the views serve `Other: ` and the words. That is
  free text in a column of fixed answers, so for this token the engine
  reads the column as `Other` wherever a query names it: no key, dist
  or mode hands the words back, and no condition can feel along them;
- is told nothing by the manifest or the codebook about fewer than k
  respondents: no count under k, no form version fewer than k
  answered, and no time of a last submission or change among fewer
  than k. Those are answers too, and the procedures that describe the
  data are the first thing such a token calls. A form version is stored
  with the first response under it, a test run or an excluded response
  included, so that a version is listed says somebody answered it and
  when it was first stored says when one respondent submitted. The
  codebook lists to such a token the version the survey serves, which
  is public, and each other version k or more accepted respondents
  answered, with no first-stored time; a version it is not told of is
  to it a version that does not exist.

Each procedure that serves rows also refuses such a token itself,
before it reads anything. The gate already does, from the contract;
this is a second place that would have to be wrong.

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

**Leave out one more group when the ones left out hold fewer than k
between them.** This is complementary suppression, the usual remedy
for subtraction from a total: if one role of four is left out, the
next smallest goes too, so the remainder is about k or more. The same
would apply to a dist's values. It would close the accidental case
(a table printed beside its total) and not the deliberate one. It was
not built: it hides groups that pass the minimum, which a consumer
will read as data missing; the totals it protects come from other
questions as easily as from this one; and what to leave out second is
a choice with no obvious answer at this size. It is a decision of its
own for the owner, and the manifest's count for the scope is not
withheld for the same reason: a question grouped by something everyone
shares gives the same total.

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
away. It does not stop a holder who sets out to learn about one
respondent, and it does not make the summaries anonymous. Nothing here
should be read as saying otherwise, and an earlier draft of this
record did:

- **One answer can be made to say yes or no about one person.** A
  `where` of "this large group, or that one person", grouped by
  something everyone shares, with two figures that differ only by the
  person: a count of rows beside a dist whose numbers add up to one
  fewer; a count of rows beside the count of a column; a sum over rows
  otherwise held to one value, which gives the person's value as well.
  Each figure is about k respondents or more. Their difference is
  about one. This is the question `tooFew` and the rule for the count
  of groups left out were written to refuse, asked through other
  fields, and it cannot be closed by hiding more: a count, a sum and a
  spread are three equations, and any exact count over conditions the
  caller writes is a test of whether someone is there. The literature
  on statistical databases has called this a tracker since Denning,
  Denning and Schwartz (1979), and its finding is that a minimum
  query-set size does not survive one.
- **Subtraction, with nobody meaning it.** A total beside its parts
  gives the part that is missing, in two answers or in one. The roles
  shown add up to 17 respondents and the scope holds 21: the role left
  out has 4. A count of a column beside its dist gives the rows of the
  values the dist left out, and where one value of a short list is
  missing, its name and number. A mean
  over everyone, and the means of the groups shown, give the mean of
  the group that was not.
- **Before and after.** The same question asked before and after one
  response arrives differs by that response.
- **Narrowing.** Conditions on ordinary columns can still pick out one
  person in a small survey: one role, one firm size, one month. A
  question that matches them alone is answered "too few", but the same
  conditions, negated, subtract them from a total, and one person added
  to a group that shows moves its count by one.
- **Extremes.** A group's `min` and `max` are values one respondent
  gave. The group is large enough that nothing says whose, unless the
  `where` was written so that it does.
- **That something changed.** The snapshot hash moves, and a later
  page warns, when a response the scope holds is judged, corrected or
  withdrawn. Every token is told that something did, and not what.

What one answer keeps to is narrower, and is what the tests hold it
to: no single figure in it is worked out from fewer than k respondents;
it names no group fewer than k hold, and no value in a dist or as a
mode that fewer than k of a group gave (a min, a max and a median are
still values a respondent gave); and to a token that reads summaries
only it carries no count of what was left out and no sign that
anything was. That is a rule about each figure, not about one figure
taken from another, or from the manifest's count.

So `pmw.read.aggregate` is the least a holder needs to see figures. Its
holder is never served a response and can name no respondent's id, no
company and no typed words in a question; and the minimum group size
keeps a careless or curious holder from being handed a person in a
summary nobody meant to put one in. It does not keep a response from a holder set on having
one: the one-answer question above, asked of one column after another,
rebuilds a respondent's coded answers. It is not a guarantee against a
holder who sets out to find one, and a token of either kind goes only
to a holder the owner would trust with the rule "summaries must not
identify a respondent". What is published from the figures is still
checked against that rule by a person.

**Giving figures to a holder who is not trusted is a different piece
of work.** It would take one of: a fixed list of questions the owner
has approved, with no `where` of the caller's writing; conditions kept
to a few coarse columns, with no `or` and no `not`, which narrows the
attack and does not end it; or figures rounded or blurred on purpose
(see the alternative on noise above). None is built. Until one is,
the scope is not for anyone outside.

**A caller cannot list the groups that exist, and is not always told
an answer is incomplete.** With the keys left out, an answer does not
say which roles had too few respondents. To a token that reads rows it
says how many did when they hold k respondents between them, so an
answer with no `suppressedGroups` covers everybody the question
matched or all but fewer than k of them. A token that reads summaries
only is not told, and cannot know from an answer whether it is
complete: a consumer on that scope should present its figures as "of
the groups of at least k". A consumer that needs the full list of possible values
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

**The tests did not find what a second reader did.** Every test and
every mutation passed on the first build, and the review still found
the four leaks above, because the reference the tests check against
had been written from the same understanding as the engine: both sized
a group and neither asked who had answered the column. The second read
then found the fix for one leak reopening another, and this record
overstating the rule. A new scope, or a new way to ask, gets a read by
someone who did not write it before it ships, and so do its fixes.
