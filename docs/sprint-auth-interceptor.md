# Sprint plan: the auth interceptor

**No code written.** This is the plan; the steps below say what gets
built and in what order.

The backlog entry: *an auth interceptor, so the proto's `AUTH_LEVEL_*`
becomes enforcement rather than documentation.*

It is the same shape as the Docker/UFW gap found on 2026-10-08. A
control exists, it is written down, it reads as protection, and nothing
is actually applying it. There the firewall described a rule it was not
enforcing; here the contract describes an interceptor that does not
exist.

---

## What is true today, checked rather than assumed

**Every method declares a level.** 201 of them, and none missing:

| level | methods |
|---|---|
| `AUTH_LEVEL_ADMIN` | 121 |
| `AUTH_LEVEL_MEMBER` | 53 |
| `AUTH_LEVEL_PUBLIC` | 19 |
| `AUTH_LEVEL_SERVICE` | 8 |

(44 and 16 until 2026-10-09, when `Logout` was moved to PUBLIC. See S1.
109 and 17 until 2026-12-15, when the PM workflow review added six admin
and two public methods, and its test runs a seventh admin method. 116
admin and no fourth level until later the same day, when the PM data API
added the `SERVICE` level with six methods and four admin methods for
its tokens: ADR 0034. A `SERVICE` method is satisfied by a scoped
service token and by no session. 120 admin until 2026-12-16, when the
survey's company correction added one, and six `SERVICE` methods until
the same day, when the data API's codebook, `GetPmCodebook`, added a
seventh, and its query procedure, `QueryPm`, an eighth: ADR 0036. On
2026-12-17 a second method option, `service_scope_or`, was added beside
`service_scope`: the other scopes that open the same `SERVICE` method.
Three methods carry `pmw.read.aggregate` in it, which is how a token
that reads summaries only reaches the manifest, the codebook and
`QueryPm` and nothing else: ADR 0037. The policy table refuses at boot
one that names a scope outside the vocabulary, repeats the method's
own, or sits on a method with no `service_scope`. No method was added.
Of the 201, 193 are served.)

**Nothing reads those declarations.** There are no Connect interceptors
in the codebase at all. Enforcement is hand-written, one call per handler
that remembered. Measured by S1's test across the 105 handlers that exist
and are reachable:

| gate | handlers |
|---|---|
| `requireAdmin` | 69 |
| `requireMember` | 16 |
| `requireChatAdmin` | 2 |
| a bare `LookupSessionUser` used to deny | 3 |
| nothing | 15 |

The 71 admin-enforcing handlers are exactly the 81 declared ADMIN methods
minus the 10 AdminService methods nobody has written yet, and all 15
ungated handlers are the implemented PUBLIC methods. `Logout` was the
sixteenth until it was declared PUBLIC on 2026-10-09; see S1.

**Three of the four options are enforced nowhere:**

| option | declared on | enforced |
|---|---|---|
| `auth` | 179 methods | **by the interceptor since 2026-10-11**, and still by hand in each handler until S5 |
| `mfa_fresh` | ~~79 methods~~ **0, removed 2026-10-09** | never, and now declared nowhere |
| `rate_limit_per_minute` | ~~35 methods~~ **0, removed 2026-10-09** | never from the contract; real limits are hand-wired |
| `allow_unverified` | ~~3 methods~~ **2, enforced 2026-10-11** | by the interceptor |

**Four documents described the interceptor as if it existed.**
`options.proto` said *"The Go server reads these options from the method
descriptor in a Connect interceptor and enforces them uniformly, so no
handler carries its own auth check"*; `proto/README.md` said the server
refuses to start without an auth level; ADR 0017 and FSD D-17 both said
a Connect interceptor enforces the policy before handlers run. Every one
of those was false. All four were corrected on 2026-10-09, before any of
the work below, because they were the kind of claim a security review
takes at face value.

**There is no second factor, and there will not be one.** `mfa_fresh`
was declared on 79 methods with no TOTP implementation anywhere in the
service: the `sessions` table has no verification timestamp and nothing
issues or checks a code. It was unenforceable rather than unenforced.
The owner settled it on 2026-10-09 by deciding not to build a second
factor, so all 79 usages were removed and the option is deprecated.
`buf breaking` will not allow deleting a published extension, so the
field remains in `options.proto`, declared on nothing and marked.

**Nothing stopped a new method shipping without a level.** The enum's
comment claimed *"Lint fails any method that leaves the level
unspecified"* and no such lint rule or test existed; that none were
missing was care, not a control. **Fixed by S2 on 2026-10-09:** the
server now builds the policy at boot and refuses to start, naming any
method that declares no level. The enum comment was corrected to describe
that instead.

---

## Design decisions

### D1. Scope is the auth level. Not MFA, not rate limiting.

`mfa_fresh` is gone rather than out of scope. It would have needed TOTP
enrolment, a verification timestamp on the session and a recovery path
before it could be enforced at all, and enforcing it before that would
have denied 79 admin methods to the only admin. The owner decided on
2026-10-09 not to build a second factor, so the option was removed from
every method instead of being carried as a control that did not exist.

`rate_limit_per_minute` is out because it needs a counter store and has
entirely different failure modes. A shared counter that is unreachable
must fail *open* or the site goes down; an auth check that is uncertain
must fail *closed*. Putting two opposite failure policies in one
interceptor is how one of them ends up wrong.

**`rate_limit_per_minute` was then removed outright on 2026-10-09**, the
same day and for the same reason as `mfa_fresh`: 35 methods declared a
budget, nothing read any of them, and a declared control that is not
applied is worse than an absent one. The extension field survives at
50002, deprecated and declared on nothing, because `career.v1` is
additive-only and `buf breaking` refuses to delete a published
extension.

Rate limiting itself is real and unaffected: it is hand-wired in
`internal/ratelimit` on the surfaces that actually get hammered. The
login limiter is `ratelimit.New(5, 5.0/(15*60))` keyed on (ip, email),
five attempts then one token every three minutes, and it counts
successful logins as well as failures, which is how
`deploy/exercise-admin.sh` ran into it. If budgets are ever driven from
the contract again, the field comment says to take a new number and make
one interceptor the only thing that applies them.

### D2. Fail closed, and refuse to start rather than guess

A procedure with no policy must be **denied**, not allowed. The whole
value of this change is removing the possibility that something is
unprotected by omission, and a default-allow interceptor reintroduces it
in one line.

Stronger still: the policy map is built once at startup from the
registered file descriptors, and **the server refuses to start** if any
registered method lacks a level. That turns the enum comment's claim
into something real. A missing level becomes a boot failure on a deploy,
which is loud, immediate and happens before any traffic, rather than a
method quietly serving the public.

### D3. The interceptor authenticates; handlers stop deciding

`requireAdmin` does two jobs: it decides, and it returns the
`*users.User` the handler then uses. Only the first moves.

The interceptor resolves the session once, enforces the level, and puts
the user in the request context. Handlers that need the user read it
from there. Without this, removing the handler checks would mean
handlers losing access to the user and each doing its own lookup anyway,
which is the same duplication with none of the enforcement.

### D4. Both enforce before either is removed

The interceptor goes in while every handler check stays exactly where it
is. For a period both are live and must agree. Only once that has held
do the handler checks come out.

This is not caution for its own sake. Switching 141 methods from one
enforcement model to another in a single change has two failure modes
and they are not symmetric: breaking the admin console is obvious within
a minute, and quietly making an admin method public is not. The overlap
makes the second impossible during the transition.

### D5. The non-Connect endpoints are out of scope, and stay that way

Three routes bypass Connect entirely and so cannot be covered by a
Connect interceptor:

- `POST /api/admin/decision` — one-click approve/decline, where the
  token in the link is the authentication
- `GET /api/jd/resume/{file}` — the result token is the authentication
- `GET /api/meetings/{file}` — an ICS file a calendar client fetches

A fourth, added 2026-11-13, is not token-as-auth: `GET /api/hiring/review-resume/{file}`
serves the PDF of a résumé written after review and checks the session
itself, in the handler, for an active admin. It is a file download and
so cannot be a Connect method; every refusal is the same not-found.

Each is a deliberate token-as-auth design for something that has to work
from an email client or a calendar app with no session. They are named
here so that "all auth is in the interceptor" is never believed without
qualification.

---

## The steps

### S1. Prove the contract and the code already agree — **done 2026-10-09**

`services/api/internal/handlers/authpolicy_test.go`. It passes, and the
findings are below.

Before anything changes behaviour, a test that reads both sides and
compares them: every method's declared level against what its handler
actually enforces.

This is the step that makes the rest safe, and it is first because its
failure mode is the dangerous one. If some method declares
`AUTH_LEVEL_ADMIN` while its handler never calls `requireAdmin`, then
today it is an open method and turning on the interceptor **closes** it,
which looks like the interceptor breaking something. If the reverse,
turning on the interceptor **opens** it. Either way the disagreement has
to be found and resolved before enforcement moves, not after.

The existing `admin_authgate_test.go` already does a narrow version of
this for the 81 admin methods. This generalises it: parse the proto for
declared levels, parse the handlers for enforcement, and report every
method where the two disagree.

*Exit:* the comparison runs over all 141 methods and either passes or
produces a list, and every disagreement on that list is resolved before
S3. No behaviour change. **Met.**

#### What the comparison found

All 141 methods resolve, and they account for themselves exactly:

| | methods |
|---|---|
| declared | 141 (ADMIN 81, MEMBER 44, PUBLIC 16, unspecified 0) |
| on services `server.go` never mounts | 8 |
| declared, mounted, no handler written | 28 |
| handlers found and compared | 105 |

The 81/44/16 split matches the table at the top of this plan, which
matters because this count comes from the registered descriptors rather
than from reading the `.proto` files, so the two numbers are independent.

**Enforcement matches the declaration on all 105.** There is no method
that declares ADMIN and fails to enforce it, which was the outcome worth
checking first: it would have meant an admin method open today.

**One real disagreement, since resolved: `AuthService.Logout`.** It
declared MEMBER and gates nothing. It revokes whatever session token the caller presents and
clears their own cookie; with no token it is a no-op returning success.
That is defensible, because the token *is* the thing being revoked and
there is no way to log out anybody but yourself. But enforcing MEMBER on
it at S4 would make logout fail with `unauthenticated` exactly when a
session has already expired, which is when somebody most wants their
cookie cleared. **Decision needed before S4: declare it PUBLIC.** It is
**Settled 2026-10-09: declared PUBLIC.** That is what it always was, and
the declaration was the wrong half. `knownUngated` in the test is now
empty, which is the point: every declaration matches its handler with no
carve-outs, so S4 has nothing to special-case.

**The 8 unmounted methods are a trap worth naming.** `HomeService`,
`ContentService` and `DownloadService` are declared in the proto and have
generated code, and `server.go` registers none of them, so their routes
do not exist and the methods are unreachable. Unreachable is safe, so
this is not a hole. It is worth knowing because the day one of them is
mounted it arrives with no enforcement whatsoever, and because an
unmounted service otherwise shows up in this comparison as "declares
ADMIN, enforces nothing", which reads alarming and is not true.

**The 28 unwritten methods are pinned by name in the test**, not counted.
That bucket is where a broken matcher drains: a method the AST walk fails
to find is indistinguishable from a method nobody wrote, and a comparison
over nothing passes. Pinning the set makes that a failure. Among them are
`MfaEnroll` and `MfaVerify`, which is the same gap that removing
`mfa_fresh` from 79 methods addressed from the other end.

#### The gates do not agree on what a level means

Found while preparing S3, after the comparison above had already passed.
The first version of S1 matched a handler to a gate *by name*, which
answers "is this method gated at all" and nothing more. The gates
themselves check different things:

| gate | session | active status | admin role | handlers |
|---|---|---|---|---|
| `requireAdmin` | yes | **no** | yes | 69 |
| `requireChatAdmin` | yes | yes | yes | 2 |
| `requireMember` | yes | yes | no | 16 |
| a bare `LookupSessionUser` | yes | **no** | no | 3 |

`Login` refuses every non-active status, so a session only exists for an
account that was active when it was minted. The status checks are
therefore about what happens *afterwards*: an admin suspending,
declining or expiring a member mid-session. `requireMember` revokes
access on that member's next call. `requireAdmin` and the three bare
lookups do not.

Concretely, today: a suspended member can still read their own profile
(`GetMe`), read their history (`GetHistory`) and record activity events
(`RecordEvents`), and a suspended admin would keep all 69 admin methods.
The second is theoretical, since there is one admin and he is active.

**This means S4 cannot be behaviour-preserving on every method, whatever
it does.** One definition has to win:

- **MEMBER and ADMIN both require an active status** (recommended). Then
  the three bare-lookup methods and the 69 admin methods get *stricter*,
  which is the safe direction, and nothing is opened. It also makes S5
  safe: removing `requireMember` cannot loosen anything, because the
  interceptor already checks what it checked.
- **MEMBER means session only.** Then nothing changes at S4, because the
  handler checks are still in place, and S5 silently removes the status
  check from 16 methods. That is the dangerous direction, deferred to the
  step least likely to be scrutinised.

The recommendation costs one visible thing: a member whose access was
revoked mid-session currently sees their own `/settings` and `/home`
until they act, and would instead be routed to sign-in. That is arguably
what revoked access should do, and it is the same trade-off
`requireMember` already made for Ask Roger, the JD upload and meetings.

Two tests now pin this, in `authpolicy_test.go`: the per-gate semantics,
parsed from the AST rather than asserted from this table, and that all
**three** definitions of `requireMember` (chat.go, jd.go, meetings.go)
check the same things, which is the precondition for one interceptor
replacing all three. Dropping the status check from any one of them fails
both, naming the file.

#### On trusting this result

The check reads both sides from the real artefacts: declared levels from
the registered protobuf descriptors, enforcement from the Go AST. That is
not fastidiousness. The first four versions of it were wrong, each time
in the direction of a confident answer:

1. a regex that matched 0 of 141 handlers, reported as 141 mismatches
2. a regex that matched 89, then 105, each time reporting the rest as
   ungated
3. two admin methods reported as ungated; they call `requireChatAdmin`,
   a gate the pattern did not know about
4. four methods reported as "PUBLIC but enforces MEMBER", the dangerous
   direction; all four use `LookupSessionUser` to *attribute* an
   optional session, not to deny

The last one is why session lookups are now classified by shape rather
than by name. `u, err := Lookup(...)` followed by `if err != nil {
return }` denies; `if u, err := Lookup(...); err == nil && u != nil`
carries on without a user when there is none. Only the first is a gate,
and the second is how four public endpoints legitimately record who
submitted something.

Four deliberate mutations confirm it fails when it should, each checked
for failing with the *right* message and not incidentally: breaking the
AST walk, removing the gate from `Activity.RecordEvents`, mis-mapping a
receiver to the wrong service, and claiming an unwritten method is
written. The `RecordEvents` mutation initially "passed" the mutation test
by failing to compile, which proved nothing; it was redone so it
compiles.

### S2. The policy map, and a server that will not start without one — **done 2026-10-09**

`services/api/internal/authpolicy`, built in `cmd/api/main.go`.

- Build `procedure -> policy` once at startup by walking the registered
  file descriptors and reading the `career.v1.auth` extension.
- Refuse to start if any registered method has no level, naming the
  methods.
- Log the distribution at boot, so the counts above are visible rather
  than discovered by reading the proto.
- No interception yet.

*Exit:* the server starts, logs 81/44/16, and fails to start against a
deliberately unannotated method in a test. **Met.**

#### What it does

The map is keyed by `connect.Spec.Procedure`
(`/career.v1.AdminService/ListMembers`), so the S3 interceptor does one
lookup with no string surgery and cannot derive the key differently from
how it was built. `Level()` reports an unknown procedure as unknown
rather than as a level, which is what lets the interceptor fail closed
per D2.

It is built in `main` immediately after config load, before migrations
and before any connection is opened, so an incomplete policy is the
cheapest possible failure. It exits rather than warns: once S4 is live,
"no policy" has to mean denied, and a server that started anyway would
serve that method as a hole or a 500.

This also makes a claim in `options.proto` true for the first time. The
`AuthLevel` enum's comment said *"Lint fails any method that leaves the
level unspecified"* and no such lint rule ever existed. Now it is a boot
failure instead, which is a stronger control than a lint rule and runs in
the one place that matters.

The boot log, from the real descriptors:

```
auth policy loaded   policy="141 methods: admin=81 member=44 public=16"
auth policy coverage policy="141 methods: ..." mounted_services=11 procedures_served=133
declared services that are not mounted, so unreachable
                     services=career.v1.ContentService,career.v1.DownloadService,career.v1.HomeService
```

The third line is S1's unmounted-service finding turned into a runtime
signal rather than a note in this document. A mounted service with *no*
policy entries logs at **error**, because once S4 enforces, every
procedure on it would be denied and the cause should not have to be
inferred from a wall of `permission_denied`.

#### What is tested

Ten tests, and two of them exist because the alternative was asserting
behaviour by reading it:

- The exact distribution, 81/44/16, asserted rather than floored. "At
  least 141" would be satisfied by a map that had quietly gained a
  service.
- The key format, pinned against one real procedure per level, so a map
  that collapsed every method to one level fails.
- **Fail-to-start**, run against a synthetic registry holding a
  `career.v1` service with one annotated and one unannotated method,
  since every method in the real binary declares a level. The test also
  checks the error names the offending method and not the healthy one: an
  error that says "some method is missing a level" is useless on a
  141-method API at boot during a deploy. It guards itself too, by
  asserting the annotated method really does read as ADMIN, so the test
  cannot pass by having both methods read as unannotated.
- **An empty registry is an error, not a clean result.** If the
  descriptors were not linked in, the walk finds nothing, reports no
  missing levels, and looks exactly like success; enforcing on that map
  would deny every request for an invisible reason.
- The coverage log, asserted on its real output, including that a mounted
  service with no policy is reported at error level.
- The production shape, with all eleven services mounted, pinning
  `mounted_services=11` and `procedures_served=133` and that the
  unmounted set is exactly Content, Download and Home. 133 is the number
  of procedures the S4 interceptor will decide on, so it should not drift
  quietly.

### S3. The interceptor in observe mode — **done 2026-10-10**

`services/api/internal/authpolicy/interceptor.go`, installed on all
eleven mounted services in `routes()`.

Installed on every Connect handler, computing the decision and
**enforcing nothing**. When its decision would differ from what the
handler did, it logs at warn with the procedure and both answers.

A week of the admin console, the member surfaces and the public decision
test is enough to cover the real paths. S1 proves the static picture;
this proves the dynamic one, including the session edge cases a source
parse cannot see.

*Exit (original):* a period of real use with no disagreements logged. A
single disagreement stops the sprint and is investigated.

*Exit (revised 2026-10-10, owner's decision):* **one exercise run that
meets every condition below.** A single disagreement still stops the
sprint and is investigated.

| condition | why |
|---|---|
| at least 1,000 comparisons | enough that a gate which disagreed would have had many chances to say so |
| `would_close`, `would_open` and `unknown_procedure` all zero | the two real disagreement kinds, plus a procedure served with no policy |
| all four gate types exercised | `requireAdmin`, `requireChatAdmin`, all three `requireMember` definitions, and both bare `LookupSessionUser` handlers |
| no 401 or 403 for the authenticated admin | the one outcome that must not happen while the handlers still gate |

**Why a week was dropped.** Three reasons, and the first is the one that
matters:

- **There is no organic traffic to observe.** From 02:02 to 12:23 on
  2026-10-10 the counters did not move at all. A week of that adds no
  information; what is actually being tested is the coverage of
  `deploy/exercise-admin.sh`, and that does not improve by waiting.
- **The gates are deterministic.** They read a session, a status and a
  role. The same caller on the same procedure decides the same way every
  time, so the hundredth identical comparison tells you nothing the first
  did not. Elapsed time would only help if there were callers in states
  the exerciser cannot produce, and the states it cannot produce are
  suspended and non-admin sessions, which no amount of waiting creates
  either.
- **The counters live in process memory and reset on deploy.** The
  deploy of `4f9925416f2a` shipped only a shell script and this document
  and still zeroed `compared` from 1,260. Persisting them was considered
  and rejected: it means a table and a write path to preserve evidence
  that regenerates in about two minutes.

**What the revised criterion does not establish**: 26 of 71
admin-enforcing procedures, because the other 45 are mutations that will
not be called against production. Dropping the week does not make that
gap wider, because a week of no traffic would not have closed it.

#### The qualifying run, on `4f9925416f2a`

Measured at 13:14:12 UTC on 2026-10-10, fifteen minutes after the api
started at 12:59:12:

```
auth policy observation  reason=periodic mode=observe compared=1205
    public_allowed=3 would_close=0 would_open=0 ambiguous=0
    unknown_procedure=0
```

| condition | result |
|---|---|
| ≥1,000 comparisons | **1,205** |
| `would_close`, `would_open`, `unknown_procedure` zero | **all zero** |
| all four gate types exercised | **yes** |
| no 401/403 for the authenticated admin | **zero, across 1,200 calls** |

**All four met.** S3 is satisfied.

The counters reconcile exactly, which is worth doing because it is the
only way to know the number means what it says. `public_allowed=3` is the
exerciser's login and logout plus the live check's login.
`compared=1205` is 1,200 from the exerciser, 4 admin RPCs from the live
check, and **one more that was not predicted**: `live-check.sh` probes
`JdService/SubmitJd` anonymously to confirm it refuses, and `SubmitJd` is
MEMBER-declared.

That one call is the most informative comparison of the whole run. It is
the only production comparison where the interceptor **denied** and the
handler denied too, and they agreed. Every other comparison was an
allow. So the deny path has been exercised once in production, against an
anonymous caller on a MEMBER procedure, with both sides reaching
`unauthenticated`.

It remains true that no *suspended* and no *non-admin-but-authenticated*
session has been observed, and those are where the interceptor is
stricter than the handlers. They are covered by the enforce-mode tests.
Producing them live would mean suspending a real account or creating a
second one, which is the owner's call and has not been made.

#### The levels, as settled

The owner settled the open question on 2026-10-09: **an active account is
required for both MEMBER and ADMIN.**

```
PUBLIC   no session
MEMBER   a session, on an active account
ADMIN    a session, on an active account, holding the admin role
```

Status is checked before the role, so a suspended admin is refused for
being suspended rather than for lacking a role. This is stricter than 72
of the 105 gated handlers are today, and strictness is the safe
direction: it only ever closes access, and it is what makes S5 safe,
because removing `requireMember` then cannot loosen anything.

#### Keeping the signal clean

Observe mode is worth nothing if its output is noise. Two things would
have made it noise:

**A handler error is not a handler denial.** It may be validating input
or reporting that the database is down. Only `unauthenticated` and
`permission_denied` count as the handler refusing access.

**A denial on a PUBLIC procedure is never about the auth level.** The
interceptor always allows those, so `Login` rejecting a declined account
with `permission_denied` would read as "the handler refused something the
policy allows" and would put a warning in the log on *every failed
sign-in*. PUBLIC procedures are therefore not compared at all, which S1
already justified statically: no PUBLIC handler gates on a session.

What is left is three outcomes, and they are not equally meaningful:

| kind | meaning | level |
|---|---|---|
| `would_close` | the handler served a request the interceptor would refuse | warn |
| `would_open` | the handler demanded a session the interceptor did not | warn |
| `handler_denied_permission` | the interceptor allowed, the handler refused with `permission_denied` | info |

The third is ambiguous on purpose. It may be authorisation the auth level
does not describe, such as "not your resource", so it is recorded without
burying the two that are unambiguous. `would_open` is the dangerous
direction and should never appear.

**One `would_close` is expected** and is the known `Logout` finding: a
logout with no valid session is served today and the interceptor would
refuse it. Seeing it in the log is confirmation that observe mode works
on real traffic, not a new problem.

#### Mode is configuration, not code

`AUTH_INTERCEPTOR_MODE` is `observe` (the default) or `enforce`. Anything
else is a **boot failure** rather than a default: a typo selecting
`enforce` would deny the admin console, and a typo selecting `observe`
would leave enforcement off while the deploy meant to turn it on reported
success. Neither is acceptable as a guess.

**It is two lines, not one, and finding that out cost a failed flip.**
This section said S4 was "a line in `.env.prod` and a redeploy". That was
wrong. The api service enumerates its environment in the compose files,
so a variable set in `.env.prod` and not listed there never reaches the
process. On 2026-10-11 the line was added and `compose up -d api` was
run; compose saw no change to the service definition, did not recreate
the container, and the boot log went on reporting `mode=observe`, which
was correct. The flip had not happened.

The failure mode is the one this sprint keeps meeting. The config field
existed, the code read it, every test passed, the deploy succeeded, and
the setting was inert. It is the UFW rule that filtered nothing and the
auth option declared and never enforced, in a third costume.

So `AUTH_INTERCEPTOR_MODE: ${AUTH_INTERCEPTOR_MODE:-observe}` is now in
the api service's environment in both compose files, defaulting to the
inert value, and `services/api/internal/config/compose_env_test.go`
fails if a setting `config.Load` reads is not passed by
**docker-compose.prod.yml**. Two exemption lists carry the reason for
each setting deliberately defaulted in production or deliberately
dev-only, so adding to either is a decision rather than a shrug.

It checks production specifically rather than accepting either compose
file, because "set in dev, missing in prod" is the same silent default
and is easier to introduce: the local stack works, so nothing looks
wrong. Verified by mutation in both shapes.

#### Judging a quiet week

Observe mode went live on `8928c45ef8ac` at 18:15 UTC on 2026-10-09. The
window closes **2026-10-16**.

Declaring `Logout` PUBLIC removed the one disagreement that was expected
to appear, which is the right outcome and creates a problem: **the
expected log for the week is now empty, and an empty log is also what an
interceptor installed on nothing produces.** That is the failure mode
this sprint keeps running into, from the Docker rule that filtered
nothing to the `make breaking` check that compared against a stale
baseline. "No disagreements logged" is not evidence unless something was
compared.

Checked on the first deploy: the rollout's live check makes five
authenticated admin calls, and the log recorded zero disagreements. True,
and it says nothing, because nothing in the log distinguishes five
comparisons from none.

So the interceptor counts what it did and the server logs a summary every
15 minutes, but only when the counters have moved, so an idle night stays
quiet:

```
auth policy observation  reason=periodic mode=observe compared=412
    public_allowed=1983 would_close=0 would_open=0 ambiguous=0
    unknown_procedure=0
```

`compared` is the number that matters: MEMBER and ADMIN calls where the
interceptor reached a decision and the handler then ran, so the two could
be compared. The summary is logged at **warn** when there is anything to
act on and at info otherwise, so the line worth seeing is not the same
severity as the routine one. A final summary is written at shutdown, so a
restart does not lose the window since the last tick.

**S4 is gated on `compared` being a real number with no disagreements,**
not on the date alone. If the week ends with `compared` near zero, the
answer is that the week proved nothing, and the observation continues or
the admin surfaces get exercised deliberately.

#### Building the sample deliberately, 2026-10-10

The first ten hours of observation produced **five** comparisons, all of
them from `deploy/live-check.sh` during the deploy itself. The heartbeat
correctly stayed silent for those ten hours, since the counters never
moved, which is both the feature working and a blunt measure of how
little organic traffic the site gets. A week of that would have proved
the mechanism runs and nothing about whether the gates agree.

So `deploy/exercise-admin.sh` calls the read-only admin and member
procedures directly. It is a better sample than clicking through the
console, which only reaches surfaces that have a UI, and it is
repeatable.

**Read-only by an explicit allowlist, not by a name pattern.** A rule
like "anything starting with `Get` or `List`" would silently pick up a
new procedure the day somebody adds `GetAndClearQueue`, and this runs
against production. `RunDbQuery`, `RunAdminQuery` and
`GetCalendarConnectURL` are excluded by name; so are `SubmitJd`, which
starts a 25-minute LLM pipeline, and every mutation. The calls run on the
server over ssh, so the admin password never leaves `.env.prod`.

After 1,255 calls: **`compared=1260`, zero disagreements**, and the
counter reconciles to the call (5 + 31 + 124 + 620 + 480).

**Four gate types are now covered live**, which matters more than the
volume:

| gate | covered by |
|---|---|
| `requireAdmin` | 25 AdminService procedures |
| `requireChatAdmin` | `ChatService/ListAdminQueries` |
| `requireMember` × 3 definitions | Chat, Jd and Meeting procedures, one each |
| a bare `LookupSessionUser` | `MemberService/GetMe`, `GetHistory` |

The MEMBER rows were added after reviewing the first 780 comparisons and
finding them almost entirely ADMIN. MEMBER is the level whose semantics
the 2026-10-09 decision actually changed, so it was the one most likely
to behave differently at S4 and the one that had barely been observed.
Volume on the admin path was hiding that.

**What this evidence does not cover**, stated so the numbers are not read
as more than they are:

- **26 of the 71 admin-enforcing procedures.** The other 45 are mutations
  that will not be called against production. They share the identical
  `requireAdmin` call and S1 established that statically for all 69, but
  they are not confirmed live.
- **Only an active admin calls.** No suspended and no non-admin session
  has been observed, so the paths that *deny* are covered by tests and
  not by production traffic. Those are exactly where the interceptor is
  now stricter than the handlers. Proving it live would mean suspending a
  real account, which needs the owner's say-so.

Two things the exercise itself found, neither of them about auth:

- **The login rate limiter counts successful logins, not just failures.**
  `ratelimit.New(5, 5.0/(15*60))` keyed on (ip, email): five attempts,
  then one token every three minutes. The first version of the script
  logged in once per pass and got `429` on the fifth. It now reuses one
  session per run, which is also closer to what it stands in for.
- **A 400 still means the gate ran.** Every gate is the first statement
  in its handler and there is no validation interceptor in front of them,
  so `MeetingService/GetAvailability` returning `invalid_argument` for an
  empty request had already passed `requireMember`. The script counted
  only 200s as meaningful at first, which understated the coverage; a
  `501` is the real negative, because it comes from the `Unimplemented`
  embed with no handler and no gate behind it.

#### Cost during S3 and S4

A MEMBER or ADMIN request now resolves the session **twice**: once in the
interceptor and once in the handler's own gate, which stays until S5.
That is one extra query on those paths and none on the public ones, since
the interceptor resolves nothing for a PUBLIC procedure. Deliberate, and
temporary: D4 requires both to be live before either is removed, and the
public decision test, which is the busiest surface, is unaffected.

#### What is tested

Seventeen test functions, in `internal/authpolicy/interceptor_test.go`
and `internal/server/authpolicy_wiring_test.go`, several table-driven so
the executed count is higher. The ones that carry weight:

- **The full decision table in enforce mode**, driven through a real
  Connect server over HTTP with the session arriving as a cookie, so
  `Spec().Procedure` and header propagation are real rather than
  stubbed. Includes both suspended cases, which are the behaviour change
  the owner approved, and the streaming path via
  `ChatService.SendMessage`.
- **That a denial never reaches the handler.** Every refused case asserts
  the stub handler ran zero times. Without it, the handler's own gate
  could be doing the denying and the test would prove nothing about
  enforcement.
- **That observe mode enforces nothing**: every case the enforce table
  refuses must succeed in observe mode, or S3 is not inert.
- **That the interceptor is attached to all eleven mounted services.**
  `routes()` applies it per mount, so there are eleven places to leave it
  off, and the next service added is the one that gets missed. This
  drives real HTTP at a non-public procedure on each, derived from the
  policy map rather than listed, and requires a 401. Several probes land
  on procedures no handler implements, which is the point: Connect would
  answer `unimplemented`, so a 401 proves the interceptor decided first.
  Dropping `opts...` from one mount fails it with `501 unimplemented`,
  naming the service.
- **That a public procedure costs no session lookup**, with a member call
  in the same test to show the resolver is reachable, so the zero means
  "skipped" rather than "never called".
- **The counters and the heartbeat.** `observeInterval` is a var so the
  goroutine is driven at 10ms rather than shipped unexercised, and the
  test waits for a real `reason=periodic` line instead of sleeping. It
  also asserts the summary is not a warning when there is nothing to act
  on, and that nothing starts in enforce mode. Writing it surfaced a
  data race in the test itself, reading the log buffer while the
  heartbeat wrote to it, which only `-race` reports.

Verified by mutation: making `decide` always allow, dropping the active
check, making observe mode enforce, and resolving a session on public
procedures each fail the test that should catch them.

### S4. Enforce — **done 2026-10-11**

Live on `b27fd6996f64`. `AUTH_INTERCEPTOR_MODE=enforce`, and the boot log
says so:

```
auth interceptor ready      mode=enforce
auth interceptor installed  mode=enforce
auth policy coverage        mounted_services=11 procedures_served=133
```

**The exit checks: 13 ok, 0 failed, identical to the observe baseline
taken minutes earlier.** That is the result D4 predicted. The
interceptor and the handlers agree, so moving the decision in front of
the handler changed nothing a caller can see.

Which is also the problem with those 13 checks as evidence. An anonymous
call to an admin procedure returns `unauthenticated` either way, because
`requireAdmin` returns the same code and the same "not signed in"
message. Behaviour-preserving by design means the checks cannot tell you
*which* layer refused.

**What does distinguish them: an unimplemented admin procedure.** There
is no handler behind `GetAnalytics`, `GetAudit` or `GetPersona`, so no
handler gate can refuse an anonymous caller. In observe mode the
interceptor acts on nothing and Connect's embedded
`Unimplemented*ServiceHandler` answers `501`. Under enforce the
interceptor has to deny first.

| anonymous call | observe (earlier today) | enforce (now) |
|---|---|---|
| `AdminService/GetAnalytics` | 501 | **401** |
| `AdminService/GetAudit` | 501 | **401** |
| `AdminService/GetPersona` | 501 | **401** |

Those three numbers are the whole proof that S4 happened. Everything else
is consistent with the interceptor doing nothing at all.

**Two exit criteria are not established live**, and the check script
prints them rather than leaving them implied: a member session calling an
admin procedure, expecting `permission_denied`, and `GetMe` on a
non-active session, the `allow_unverified` path. Both need an account
that does not exist, so producing them means registering or suspending
one in production. They stay covered by `TestEnforceModeDecisions`.

**Counters stop accruing under enforce.** `observe()` only runs in
observe mode, so the periodic summary goes quiet. That is correct: in
enforce mode the evidence is the denials themselves, not a comparison.

---

### S4 as originally planned

Flip observe mode off. The interceptor now denies, with
`unauthenticated` where there is no session and `permission_denied`
where the session lacks the role, which is what the enum already
promises.

Handler checks stay in place and become unreachable: they cannot fire,
because nothing that would trip them now reaches the handler.

*Exit:* the admin console, a member surface and the public decision test
all work on production; an unauthenticated call to an admin procedure
returns `unauthenticated`; a member session calling an admin procedure
returns `permission_denied`. Verified by actually making those calls,
not by reading the code.

### S5. Remove the handler checks — **done 2026-10-11**

Measured before starting, because it decides whether this is mechanical
or invasive. The 69 `requireAdmin` call sites are four shapes:

| shape | sites |
|---|---|
| `if _, err := requireAdmin(...)` | 45 |
| `admin, err := requireAdmin(...)` | 14 |
| `u, err := requireAdmin(...)` | 5 |
| `me, err := requireAdmin(...)` | 5 |

plus `requireMember` at 3 discarding the user and 14 using it. So 48
sites only need the gate deleted, and 38 need the account from somewhere
else. 87 gated handlers in total.

#### S5a: the caller travels on the request context

D3's reason for not simply deleting the gates: `requireAdmin` did two
jobs, deciding and returning the `*users.User` the handler then used.
Only the deciding moved to the interceptor in S4.

The resolver has already loaded the account to answer the interceptor's
three questions, and the handler is about to want the same record. So
`ResolveFunc` now returns a context as well, the resolver attaches the
account with `handlers.WithCaller`, and the interceptor hands that
context to the handler. `internal/authpolicy` still knows nothing about
the `users` package: it passes a context along without knowing what is
in it.

Handlers read it with `RequireCaller(ctx)`. **That is an invariant
check, not an authorisation decision** — the interceptor already refused
every caller below the declared level, so the error path is unreachable
in enforce mode. It exists because unreachable is not impossible: in
observe mode a request the interceptor would have refused still reaches
the handler, and a service mounted without the interceptor would resolve
nothing. It returns `internal` rather than `unauthenticated`, because by
that point the request has passed the policy and a missing caller means
the server is misconfigured, not that the caller should sign in.

**Converted first: the three bare-lookup handlers**, `MemberService.GetMe`,
`MemberService.GetHistory` and `ActivityService.RecordEvents`. They were
the simplest and they prove the mechanism end to end, each having
previously resolved the session itself and checked only that it existed.

#### The S1 test inverts per handler, not all at once

`migratedToInterceptor` lists the handlers that no longer gate. For
those, the comparison flips: a gate is now the failure. Two things are
asserted.

**No gate**, because the interceptor already refused everyone below the
level, so a handler check cannot fire and can only disagree with it.
**No session lookup of any shape**, not even an attribution one, because
the resolver already loaded the account; a second lookup is the same
query twice. PUBLIC handlers are not on the list and keep their
attribution lookups, since nothing is resolved for them.

The list shrinks the old comparison as it grows. When it covers all 87,
the two halves swap over completely and `gateFuncs` can go.

#### One test that nothing else would have caught

The interceptor takes `ctx` as a parameter and passes it to `next`. A
version that decided on the resolver's enriched context and then called
`next` with the *original* would pass every other test in the file:
every level, every code, every disagreement kind, unchanged. Handlers
would silently see an empty context.

So `TestTheResolvedCallerReachesTheHandler` drives a resolver that
attaches a marker and asserts the handler sees it, on the unary and the
streaming path, and asserts a public procedure sees nothing. Confirmed by
mutation: dropping the enriched context fails that test and **only** that
test.

#### S5b: all 87 converted, and the gates deleted

69 `requireAdmin` call sites, 15 `requireMember` and `requireChatAdmin`
sites using the account, 4 gate-only, and then the five helper
definitions: `requireAdmin`, `requireChatAdmin`, and the three separate
`requireMember` copies in chat.go, jd.go and meetings.go. The 48 sites
that only used their gate to refuse lost three lines each; the 38 that
used the account now read it with `RequireCaller(ctx)`.

**Both auth-gate tests inverted.** `admin_authgate_test.go` required all
69 admin methods to call `requireAdmin`; it now requires that none of
them do, and that none resolve a session either. The S1 comparison
likewise: for a MEMBER or ADMIN handler a gate is now the failure.
`TestTheGateHelpersAreGone` is separate, because a helper can exist while
being called from nowhere, and a dead gate invites someone to start
calling it again.

#### Removing observe mode was part of S5, not optional

Found while reviewing the diff, and it was nearly shipped as a hole.

S5 takes away D4's overlap: the interceptor becomes the only thing
enforcing. For the 48 handlers that only ever used their gate to refuse,
**nothing replaced it** — `ListMembers` now goes straight to the
database. And `AUTH_INTERCEPTOR_MODE` **defaulted to `observe`**, in
which the interceptor computes a decision and acts on nothing. One
missing line in `.env.prod` would have booted the server with 48 admin
methods completely open.

Observe mode existed to compare the interceptor against the handler
gates. With the gates gone it compares nothing, and its only remaining
effect is to disable the sole enforcement. That is not a mode, so it is
gone: `Mode`, `ParseMode`, the counters, `LogSummary`, the 15-minute
heartbeat, the config field and the compose variable. The interceptor
always enforces.

The observation machinery did its job first — 1,205 comparisons with no
disagreement is what justified S4 — and keeping it afterwards would have
left a switch whose only function was to turn protection off.

#### The test that matters most after S5

`TestImplementedAdminHandlersWithNoCheckAreStillRefused` probes six
real, implemented, now-check-free admin handlers anonymously and
requires 401. The generic wiring test picks `AddMemberNote`
alphabetically, which has no handler, so a 401 there only proves the
interceptor beat Connect's `Unimplemented` answer. These six would
return real data if reached.

`ExportDecisionTestData` is on that list deliberately. It is the handler
that shipped without a gate on 2026-10-05 and served 21,708 bytes of
participant data to anonymous callers for five hours. It has no gate
again now, by design, and this test is what stands in for the one it
lost. Its comment in `admin_decisiontest.go` was still telling readers
that "the auth interceptor has not landed and every method here gates
itself"; that is corrected.

### S5 as originally planned

81 `requireAdmin` calls and the member-side lookups come out, replaced
by reading the user from context where the handler needs it.

The auth-gate test inverts: it stops asserting that every admin method
calls `requireAdmin` and starts asserting that none of them do, because
after this a handler carrying its own check is a handler that might
disagree with the interceptor.

*Exit:* no handler decides its own access; the API reference and
`options.proto` describe what the code does.

### S3a. `allow_unverified`, enforced — **done 2026-10-11**

Not in the original plan. It became a prerequisite for S4 rather than
S6 cleanup, because the strict MEMBER rule would otherwise have closed a
working flow.

**The path that forced it.** `ResetPassword` mints a session and refuses
only `DISABLED` and `DECLINED`. It does not refuse `UNVERIFIED`,
`PENDING_APPROVAL` or `EXPIRED`. So this sequence is live today: register,
verify (which lands on `PENDING_APPROVAL` and mints no session), then use
forgot-password, and the member holds a session on a non-active account.
`GetMe` serves them through a bare `LookupSessionUser` with no status
check, which is how the "awaiting approval" state is shown at all. Under
S4's rule that MEMBER requires an active account, that becomes
`permission_denied`.

`allow_unverified` was declared on `GetMe` for exactly this reason and
enforced nowhere, so the declaration was already describing the behaviour
the handler had. Enforcing it makes the interceptor match that handler
instead of closing the flow, and turns one of the three
declared-but-unenforced options into a real control.

Checked rather than assumed, because the first reading was wrong: social
sign-in looked like another way to hold a non-active session, and it does
not exist. `auth.proto`'s header documents `GET /api/auth/oauth/{provider}/start`
and `/callback` for linkedin, github and google; no route, handler or
provider code exists anywhere in the service. The only OAuth in the
codebase is Google Calendar for the owner's own calendar. That is another
contract claim describing something unbuilt, and it belongs in S6.

**What it does.** A MEMBER method declaring `allow_unverified` needs a
session and not an active account. The role check is untouched, so it
cannot widen ADMIN.

**The option is now constrained as its own comment always claimed.** It is
only meaningful with MEMBER, so the server refuses to start if it appears
at any other level: PUBLIC resolves no session, so there is no status to
waive, and ADMIN waiving the active check would let a disabled admin keep
every admin method. `Logout` carried the option until this change and
lost it when it became PUBLIC, where it had stopped meaning anything.

Declared on two methods now, `GetMe` and `DeleteAccount`, both MEMBER,
and the set is pinned in a test: adding the option widens who can call a
method, which should not pass unnoticed.

**One real bug, found by the test for the new boot failure.** A method
rejected for a misplaced option is skipped rather than added, so a
registry containing only such a method leaves the map empty, and the
"no career.v1 methods found, the descriptors are not linked in" guard
fired first. A one-line contract mistake would have reported itself as a
build or linking problem. Precedence fixed: that guard now also requires
no misplaced options.

### S6. Make the contract honest about the rest — **done 2026-10-11**

`options.proto` and the API reference were corrected as the work landed:
which options are enforced, the `AuthLevel` enum's false lint claim, and
`rate_limit_per_minute`'s stale count. What remained was `auth.proto`,
and it turned out to hold more than the one known problem.

**Nine false claims, found by checking each one rather than only the one
that was flagged.** The OAuth routes were the known item; the rest came
out of verifying the sentences around it.

| claim | reality |
|---|---|
| `GET /api/auth/oauth/{provider}/start` and `/callback` for linkedin, github, google, with PKCE and account linking | no route, handler or provider code exists; social sign-in was never built |
| session cookie is `career_session` | it is `career_site_session` |
| "7-day idle timeout" | not enforced: `last_active_at` is written and read only for admin activity figures, and nothing sweeps idle rows |
| CSRF has "no same-origin path" because `Connect-Protocol-Version: 1` is required | the header is not required; `connect.WithRequireConnectProtocolHeader()` is not set, and a `Login` POST without it is processed |
| the service covers "admin MFA" | there is no second factor and will not be |
| Login flags admin sessions `mfa_required`; admin methods wait for MfaVerify | nothing sets it; admin methods work immediately |
| `mfa_required` field | hardcoded `false`, deferred to a task never done |
| MfaEnroll returns a TOTP otpauth URI and recovery codes | no handler; nothing issues, stores or checks a secret |
| ChangeEmail accepts "a fresh social sign-in" for social-only accounts | no social accounts exist, and ChangeEmail has no handler |
| LoginResponse.me may be UNVERIFIED, and "such a session can only call verification methods" | Login refuses unverified with `failed_precondition`, so that response never happens |

Each correction says what the old text claimed, not just what is true,
so a reader who saw the old version can tell what changed.

**One of these was worth more than a comment fix, and was done.** The
CSRF claim was false about the mechanism and right about the outcome:
these endpoints are protected from cross-site POSTs by `SameSite=Lax` on
the cookie, not by a required header.
`connect.WithRequireConnectProtocolHeader()` is now set, so the claim is
true, with one exception that was the whole difficulty.

**`navigator.sendBeacon` cannot set request headers at all.** The web app
beacons three procedures on `pagehide` so a closing tab does not lose
data: `EventService/Record`, and the decision test's `SubmitAnswer` and
`SubmitRecall` through `lib/decision-test-retry.ts`. Those exist
precisely to survive the page going away. Requiring a header they cannot
send would not have failed loudly; it would have discarded a
participant's answers silently, which is the one outcome the decision
test cannot absorb.

So the requirement is applied to nine services and not to those two. The
exemption costs nothing: all three beaconed procedures are PUBLIC, so
there is no session privilege for a forged request to borrow, which is
what this defends against.
`TestOnlyBeaconReachableServicesAreExempt` fails if a MEMBER or ADMIN
procedure ever appears behind the exemption, because then the exemption
would start costing something.

Callers updated: the three deploy scripts (18 curl call sites), and the
one raw `fetch` in `jd-upload/result.tsx` that polls `GetJdResult`
outside `lib/api-fetch.ts`, which is where every other web call picks the
header up. `api-fetch.ts` had been sending it all along.

Verified by mutation in both directions, and the second is the one that
matters: applying the requirement to the beacon services too fails with
"this procedure's writes would be silently lost when a tab closes
mid-run". Two existing wiring tests also had to be updated, because
without the header the strict services answer 400 for the protocol
rather than 401 for the session, and those tests would have been
measuring the wrong refusal.

*Exit:* nothing in the contract claims an enforcement that does not
exist. **Met.** The one claim that was true but credited to an absent
mechanism is now true of the mechanism it names.

### S6 as originally planned

`options.proto`'s doc comment is corrected to say which options are
enforced and which are declared only, and `docs/api/README.md` carries
the same distinction. `mfa_fresh` on 79 methods reading as a live
control when no second factor exists is the kind of thing that gets
believed in a security review.

*Exit:* nothing in the contract claims an enforcement that does not
exist.

---

## Order and risk

S1 gates everything; nothing else starts until its list is empty. S2 is
inert and can land any time after.

**S1 through S4 are done as of 2026-10-11. The proto's `AUTH_LEVEL_*` is
enforcement rather than documentation.** Only S5, removing the now-
redundant handler checks, and S6's remaining contract corrections are
left, and the system is correct without either.
S1's one finding, `Logout`, was settled by declaring it PUBLIC. S3's
qualifying run is recorded above. The observation period was originally a
week of calendar time; that was replaced by one run against explicit
conditions once it was clear the week would have measured waiting rather
than evidence.

S4 is the behaviour change. It is `AUTH_INTERCEPTOR_MODE=enforce` in
`.env.prod`, **and** the variable listed in the api service's compose
environment, or it never reaches the container: see "Mode is
configuration, not code" under S3 for the flip that silently did nothing
because only the first half was done. Reverting is the same edit
backwards. S5 is cleanup and is
optional in the sense that the system is correct without it, though
leaving two enforcement paths in place indefinitely recreates the
original problem in a new form.

**The risk that matters** is not breaking the admin console; that is
obvious and recoverable in one rollback. It is a method becoming more
open than it was, silently. D2's fail-closed default, S1's comparison
and S4's overlap with the existing checks each exist to make that
specific outcome impossible rather than unlikely.

**Second risk: locking the owner out.** There is one admin and no second
factor. Every step keeps the existing checks working until the new path
is proven, and `--rollback` restores the previous image in a single
command.

## Decisions that are the owner's

1. ~~**Is a week of observe mode right?**~~ **Settled twice.** First on
   2026-10-09: one week, closing 2026-10-16. Then revised on 2026-10-10,
   once it was clear the site has no organic traffic to observe and the
   counters reset on every deploy: **judge S4 on one exercise run against
   explicit conditions**, listed under S3. The week was measuring elapsed
   time rather than evidence.
2. ~~Is TOTP worth building?~~ **Settled 2026-10-09: no.** The option
   was removed from all 79 methods and deprecated in `options.proto`,
   which `buf breaking` will not let us delete outright. So D1's
   exclusion of `mfa_fresh` is now permanent rather than deferred, and
   the contract no longer describes a control that does not exist.
3. ~~**Does MEMBER require an active account?**~~ **Settled 2026-10-09:
   yes, for both MEMBER and ADMIN.** Implemented in S3's interceptor,
   where status is checked before the role. The original question and its
   reasoning: the gates disagree today:
   `requireMember` revokes access when a member is suspended mid-session,
   the three bare lookups and all 69 `requireAdmin` methods do not. S4
   has to pick one, and the recommendation is that both MEMBER and ADMIN
   require an active status, because it only ever closes access and it is
   what makes S5 safe. The visible cost is that a revoked member is
   routed to sign-in rather than seeing their own settings page. See
   "The gates do not agree on what a level means" under S1.
4. ~~**`Logout`: declare it PUBLIC?**~~ **Settled 2026-10-09: yes.** Done
   in the proto, `knownUngated` is now empty, and the declared split
   moved to 81/43/17.
2. 2026-11-08: 86/43/17 (146). Five ADMIN methods for the pilot flag
   and the agent account (`SetMemberPilotApproved`, `CreateAgentPassword`,
   `ListAgentPasswords`, `RevokeAgentPassword`, `RevokeAgentSessions`;
   FSD FR-PLT-02, FR-AUTH-20, FR-ADM-24).
3. 2026-11-08: 89/52/17 (158). `PilotService` (FSD §5.16): nine MEMBER
   methods gated on the pilot flag in the handler, three ADMIN methods.
4. 2026-11-09: 90/52/17 (159). `PilotService.DeletePilotSession`, ADMIN
   and audited (FSD FR-PLT-15), for the owner's own runs on the deployed
   build.
5. 2026-11-09: 92/52/17 (161). `PilotService.UpsertPilotNote` and
   `SetPilotSessionReview`, ADMIN and audited (FSD FR-PLT-16, 17): the
   owner's notes and curation judgement, in the database.
6. 2026-11-09: 93/52/17 (162). `AdminService.DeleteMember`, ADMIN and
   audited (FSD FR-ADM-25): an account deleted outright, for the test
   accounts the live review creates.
7. 2026-11-10: 98/52/17 (167). `HiringService` (FSD §5.15, Phase 0 step
   5): five ADMIN methods for the requirement editor and the framework's
   settings; `UpdateRequirement`, `ReleaseRequirements` and
   `SetHiringSettings` audited, the two reads not. Thirteen services
   mounted, 159 procedures served.
8. 2026-11-12: 99/53/17 (169). `HiringService.GetMatchRecord`, MEMBER
   (the handler narrows it to the member who submitted the posting, or
   an admin; anyone else gets not-found), and `OverrideJudgment`, ADMIN
   and audited with `judgment_id` as its target (FSD FR-HF-08, 17,
   Phase 0 step 6). 161 procedures served.
9. 2026-11-13: 100/53/17 (170). `HiringService.WriteReviewResume`,
   ADMIN and audited with `run_id` as its target: the résumé after
   review, the owner's alone (FSD FR-HF-08). 162 procedures served.
10. 2026-11-15: 106/53/17 (176). The clarification loop (FSD FR-HF-13,
    14 and 22, Phase 0 step 7): six `HiringService` methods, all ADMIN.
    They are the candidate's side of the loop, and 14 §3.3 gives them to
    the candidate's own session; in Phase 0 the candidate is the owner
    and there is no candidate account for them to belong to, so they
    are admin methods until there is. `ListClarificationRequests` and
    `GetClarificationRequest` read; `RequestClarification`,
    `AnswerClarificationItem`, `SubmitClarificationAnswers` and
    `WithdrawClarificationAnswer` are audited. 168 procedures served.
11. 2026-11-22: 109/53/17 (179). The decision test's results report
    (FSD FR-DT-21 to 24): three `AdminService` methods, all ADMIN and
    all audited with `session_key` as their target.
    `DownloadDecisionTestReport` is recorded because one of the two
    copies it serves is the answer key for the questions a run drew;
    `GenerateDecisionTestReport` builds a new version and
    `SendDecisionTestReport` emails the participant, which is the one
    console action here that reaches somebody outside. 171 procedures
    served.
5. **Does rate limiting matter yet?** 35 methods declare a budget. With
   the current traffic it is theoretical, and it needs a counter store;
   it may be right to drop the option rather than carry it unenforced.
