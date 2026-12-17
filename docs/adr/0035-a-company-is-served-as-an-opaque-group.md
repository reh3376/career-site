# 0035. A respondent's company is served as an opaque group; its name needs a scope of its own

Status: Accepted 2026-12-16

## Context

From form version `pmw-2026-12-16.4` the PM workflow review requires
each respondent to name the company they work for (FSD FR-PMW-20), so
that responses can be told apart and grouped by company. The name is
stored as given and as a key that spellings of one name share
(`docs/fsd-pm-workflow.md`, Company).

The data API (ADR 0034) serves the survey's datasets to programs:
analysis agents whose transcripts, caches and summaries are outside the
server's control. The first build of the company question put the name
and the key on every row, for every token.

Three things the owner had already decided bear on that.

**A summary must not let anyone identify a respondent** (2026-12-15).
At a small firm, a company's name beside a role and a firm size is one
person.

**The consent text says company names are not published.** It is the
promise the respondent agreed to when they typed the name.

**On 2026-12-16 the owner chose how rows carry a company**: an id that
is the same for everyone at one firm and is never the name. Names and
keys stay in the admin console and its CSV. The owner's query
specification of the same day gives identifying columns a scope of
their own, `pmw.read.company`.

## Decision

Every dataset ends with three columns: `company_group`, `company_name`
and `company_key`. The data API serves the first to every token and
the other two only to a token holding a new scope.

1. **The group is random, not derived.** `cg_` and twelve hex digits,
   drawn when a company is first named. A hash of the key was rejected:
   a firm's name is a short, guessable string, and anyone can hash a
   list of contractors and match. A keyed hash was rejected too: its
   secret would have to live as long as the data, and one leak would
   undo every id at once. A random id can be reversed only by reading
   the row it sits on.

2. **Test runs have groups of their own.** Anyone with the test link
   can submit a test run under any company name. If that run shared a
   group with the real responses, a holder of the test scope, which is
   what an analysis agent is given, could name a company, read its
   group and find the real respondents in it. So the group is per
   company on each side of real and test, and a response marked as a
   test run, or back, changes group.

3. **The group lives on the response and nowhere else.** It is a column
   of `pmw_respondents`, set by a trigger from the other responses of
   the same tenant, side and key, under an advisory lock so two first
   responses from one company take turns. A table of keys and ids was
   built first and dropped: it would keep a company's key after its
   last response was withdrawn, and a sole trader's company is their
   own name. As a column, the id goes when the last response naming the
   company goes, and the company named again gets a new one.

4. **`pmw.read.company` adds columns, never rows.** It is the fourth
   scope of the closed vocabulary (ADR 0034 point 3). Like the others
   it is held with `pmw.read.curated`; unlike them no request names it.
   With it a token's rows carry `company_name` and `company_key`;
   without it they do not. It opens no row another scope does not.

5. **Without the scope the columns are absent, not refused.** The
   manifest lists the columns a token's rows carry, a list page, a
   respondent and every export leave the two out, and nothing answers
   `403`. A token that never asked for a company should not lose its
   export over one. The specified `403` for naming such a column
   belongs to the query procedure, where a request can name a column.

6. **The codebook says what each column needs.** `identifying` and
   `scope` on every column, to every token, and the list of withheld
   columns is worked out from that same table, so what the codebook
   says and what the API serves cannot disagree. The columns are
   dropped in the one function every export reads through.

7. **The company is not a row of the `answers` dataset.** Its answer
   would be the name, in a column every token reads. The question is
   an item in the codebook (`profile.company_name`, added in
   `pmw-2026-12-16.4`), and its answer is the three columns.

8. **The audit log does not keep a corrected name.** A correction is
   recorded as made, on which response and by whom. What it was changed
   from and to is in the response's history, which is deleted with the
   response. The audit log outlives a withdrawal; a name must not.

## Consequences

- An agent with the usual token groups and compares by company and
  cannot say which company any group is, and neither can anything it
  writes down.
- A group id is a label for a group in the data as it stands. It
  changes when the owner corrects a company or moves a response between
  real and test, and it ends with its last response. A caller keeps no
  raw rows between sessions (the owner's rule), so it has nothing to
  reconcile; `updated_at` moves on every such change for one that
  syncs.
- A group id hides the name, not the person. A group of one beside a
  role and a firm size may still be one individual. The minimum group
  size (5, `PMD_MIN_GROUP_SIZE`) is what protects that, and it is the
  holder's rule to keep until the grouped query enforces it.
- "Same company, same group" is kept by a trigger, not by a constraint.
  The table constraints hold the shape (an id exactly when there is a
  key); the tests hold the rest, including two responses arriving at
  once.
- The lock relies on READ COMMITTED, which is the database's default
  and what the api uses. A writer at a stricter level could give two
  first responses two ids. Nothing writes this table at one.
- Rolling the migration back takes the scope off every token that holds
  it, since the older constraint refuses it. The token goes on reading
  what it read before.
- A fourth scope is a fourth box on the token page, and the only one
  that reads something the consent says is not published. The page says
  so, and `docs/pm-data-api.md` section 12 tells the owner when to
  tick it.
- Rejected: serving the key and withholding only the name (the key is
  the name, lower-cased); a size bucket in place of a group (it cannot
  compare two firms of one size); leaving company out of the API until
  the grouped query exists (the owner wants the grouping now).
