# 0034. A fourth auth level for programs: a scoped service token, checked by the same interceptor

Status: Accepted 2026-12-15

## Context

The PM workflow review (FSD §5.17) collects data to guide a product. The
owner reads it in the admin console and exports it as CSV by hand. On
2026-12-15 he asked for the same data to be readable by a program: an
analysis agent that pulls the datasets, keeps no raw copy between runs
and commits only summaries.

A program cannot use what the site already has. Every non-public
procedure is `MEMBER` or `ADMIN` (ADR 0031), both of which mean a
session cookie minted by a person signing in past a bot check. A
program cannot solve the bot check, and should not be handed an admin's
session to read six datasets: that session can delete members, change
access and read everything else the console can.

Three facts decide the shape.

**The interceptor is where levels are enforced, and it fails closed.**
ADR 0031's rule is that a declared control is an enforced one: the level
is an option on the method, a boot check refuses a method without one,
and one interceptor decides before any handler runs. Anything that
authenticates another way must go through the same door, or it becomes
the hand-written check that rule replaced.

**The survey's consent is specific.** A respondent is told the follow-up
address is "kept apart from your answers and out of every dataset", and
that raw responses are read by the people analysing them and their
software tools. A program reading the answers is inside that promise. A
program reading the address is outside it.

**The data already has one definition of what may leave.** The six
`v_pmw_*` views define `usable` and `curated` once, and no view reads
the contact table, a curator's note or the review history.

## Decision

Add `AUTH_LEVEL_SERVICE` and a method option `service_scope`, enforced
by the existing auth interceptor, and one service at that level:
`PmDataService`, six read-only procedures.

1. **A level, not a role.** A `SERVICE` method is satisfied by a valid
   service token and by nothing else: the session resolver is never
   called for it, so no cookie opens it however privileged its account.
   A token satisfies no other level: on `MEMBER` and `ADMIN` methods the
   `Authorization` header is not read. The two kinds of caller cannot
   reach each other's procedures, and both directions are tested over
   every procedure the server mounts.

2. **A token is `cst_<id>_<secret>`**: a 12-character public id and a
   32-byte random secret, base32. The table keeps the id and the
   SHA-256 of the secret. A fast hash is right here because the secret
   has full entropy; there is no password to stretch. The plaintext is
   returned once, by `CreateServiceToken`, and exists nowhere after.

3. **Scopes are a closed vocabulary**: `pmw.read.curated`,
   `pmw.read.usable`, `pmw.read.test`. Every method declares
   `pmw.read.curated`, which every token must hold, and the request's
   own `scope` field is checked against the token in the handler. The
   boot check refuses a `SERVICE` method without a scope from the
   vocabulary, and a scope on any other level.

4. **A token is read from the `Authorization` header only.** Not a query
   string, a cookie or a body: each of those ends up in a log, a history
   or a cache.

5. **One answer for every unusable token.** Missing, malformed, unknown,
   wrong, expired and revoked all get `unauthenticated` with the same
   message. The reason goes to the event stream, for the owner.

6. **Three limits, in this order.** Failed authentications per address
   (ten in fifteen minutes, checked before any lookup, so guessing ids
   costs the database nothing); then calls per token (60 a minute,
   bursts of ten); then exports per token (ten a minute). No address
   allowlist: the callers are agents whose addresses change.

7. **Every call is recorded.** The audit policy refuses to build if a
   `SERVICE` method is not `RECORDED`. The row names the token, the
   outcome and what was asked for, with counts in place of ids and
   never the data. A service gate inside the audit interceptor makes
   the kill switch, the rate and the declared scope refusals that are
   recorded against the token refused.

8. **A kill switch.** `PMD_API_ENABLED=0` makes every procedure answer
   `unavailable`, without touching a token.

9. **The handlers read the views and the instrument table only**, with
   one filter per scope, and the `test` filter also drops excluded
   rows, so no scope reaches an excluded response. Removals are served
   as an id, a time and a reason (`v_pmw_removals`), so a holder of
   copies can purge them (owner's decision B, 2026-12-15).

## Consequences

- A program reads the survey's data with a credential that can do
  nothing else, that the owner can cut off alone or all at once, and
  whose every use is on the audit page beside the admins' own actions.
- The auth interceptor now has two resolvers. The cost is one branch and
  a second function type; the benefit is that there is still exactly one
  place a call is allowed or refused. The interceptors are wired to each
  other in `server.NewGuards`, which the end-to-end tests call, so the
  wiring production runs is the wiring that is tested. That mattered
  once already: the first end-to-end run found the audit adapter
  dropping the token id, which no unit test of either side could see.
- `service_scope` is a second place a method's access is declared. A new
  `SERVICE` method on another dataset needs a new scope in the
  vocabulary, which is a reviewed change to three files, and a test
  fails if a `SERVICE` method appears outside `PmDataService` without
  that decision being recorded.
- Tokens are bearer credentials. Whoever holds one can read what it
  reads until it expires or is revoked. The mitigations are the ones
  above: a year at most, shown once, hashed at rest, scanned for in CI
  (`.gitleaks.toml`), and a usage page that makes an unexpected caller
  visible.
- The failed-attempt limit is per address and applies to a valid token
  too. A caller that tests bad tokens from its own address locks itself
  out for minutes. `docs/pm-data-api.md` says so, and the deploy's live
  check makes two probes, not six, for the same reason.
- What the API does not serve stays unserved by construction, not by a
  scope that could be granted: follow-up addresses, excluded responses,
  curator notes, the review history and the survey's contact messages.
  Opening any of them is a new decision, and for the address a new
  consent text.
- Rejected: an API key that is an admin session by another name (too
  much authority, and invisible in the audit log as a program);
  per-token IP allowlists (the callers move); OAuth client credentials
  (an authorisation server for one owner and a handful of tokens);
  GraphQL or a REST gateway beside Connect (a second contract to keep
  in step, when Connect's unary protocol is already plain HTTP and
  JSON).
