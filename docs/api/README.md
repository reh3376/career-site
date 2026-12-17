# career-site API reference

> Generated from `proto/` by `scripts/gen_api_docs.py`. Do not edit by hand — change the `.proto` files and run `make docs-api`. CI fails when this file drifts from the contracts.

The site's API is a set of [ConnectRPC](https://connectrpc.com) services defined in Protobuf under `proto/career/v1/`. The Go server implements them; the Next.js app calls them through the generated TypeScript client in `apps/web/src/gen/`. The same definitions drive request validation, the auth interceptor, this reference, and the UATS contract specs, so the contract is declared once.

## Conventions

### Transport

| Aspect | Rule |
|---|---|
| Base path | `/api` (same origin as the site; Caddy routes it to the Go API) |
| Method URL | `POST /api/{package}.{Service}/{Method}`, e.g. `POST /api/career.v1.AuthService/Login` |
| Encoding | JSON (`Content-Type: application/json`); the TypeScript client can switch to binary Protobuf with `useBinaryFormat: true` without any server change |
| Required header | `Connect-Protocol-Version: 1` — the generated clients add it; `curl` must add it by hand. Being a non-simple header it also blocks cross-site request forgery, since a cross-origin page cannot send it without a CORS preflight that the server refuses |
| Streaming | Server-streaming methods (`ChatService.SendMessage`) return a stream of enveloped messages over the same `POST`; the TypeScript client exposes it as an `AsyncIterable`, so the UI never handles framing |
| Timeouts | Clients may send `Connect-Timeout-Ms`; the server caps unary calls at 30 s and the chat stream at 120 s |
| Versioning | The package is `career.v1`; additive changes (new fields, methods, enum values) do not bump it; `buf breaking` in CI blocks incompatible changes |

### JSON encoding of Protobuf

| Protobuf | JSON | Notes |
|---|---|---|
| field names | lowerCamelCase | `stated_role` → `statedRole`; the tables below show the JSON names |
| `int64`, `uint64` | string | e.g. `"sizeBytes": "123456"` |
| `float`, `double`, `int32` | number | |
| enum | string name | e.g. `"type": "CONTENT_TYPE_PROJECT"`; unknown names are rejected |
| `google.protobuf.Timestamp` | RFC 3339 string, UTC | `"2026-09-18T12:00:00Z"` |
| `google.protobuf.FieldMask` | comma-separated paths | `"updateMask": "name,profile.seniority"` |
| `google.protobuf.Value` | any JSON value | a string, a number, `true`, `false`, `null`, a list or an object, as the field's own text says |
| `bytes` | base64 string | |
| `oneof` | at most one member present | sending two is `invalid_argument` |
| unset / default values | omitted from responses | clients must treat a missing field as the default (`""`, `0`, `false`, `[]`) |

### Authentication and sessions

- Sessions live in the `career_session` cookie (`HttpOnly; Secure; SameSite=Lax`; 30-day absolute lifetime, 7-day idle timeout). The browser sends it automatically on same-origin requests; the client never handles a token.
- **Auth levels** (declared per method in the `.proto` and enforced by an interceptor before the handler runs):
  - **Public** — no session.
  - **Member** — a session whose member is `ACTIVE`. Methods marked *unverified OK* also accept a session whose member is `UNVERIFIED` (verification, resend, sign-out, deletion).
  - **Admin** — a session with role `ADMIN`; methods marked *fresh MFA* additionally require a TOTP verification within the freshness window (default 12 hours), otherwise `permission_denied` with reason `mfa_fresh_required`.
- Sign-in and verification responses set the cookie; `Logout` clears it. Social sign-in is a browser redirect flow (see *Plain HTTP endpoints*).
- Rate limits are per account (per IP for public methods). Responses carry `RateLimit-Limit` and `RateLimit-Remaining`; a `resource_exhausted` error carries `Retry-After`.

### Errors

Errors are Connect errors: a non-200 status and a JSON body `{"code": "...", "message": "...", "details": [...]}`. Branch on `code`, not on the HTTP status. Validation failures carry a `buf.validate.Violations` detail listing every violated field and rule.

| `code` | HTTP | When |
|---|---|---|
| `invalid_argument` | 400 | Request failed validation; `details` carries `buf.validate.Violations` listing each field |
| `unauthenticated` | 401 | No session, expired session, or unverified member calling a verified-only method |
| `permission_denied` | 403 | Session lacks the role, or admin MFA is not fresh |
| `not_found` | 404 | Unknown conversation, content item, export, or job |
| `already_exists` | 409 | Duplicate where duplicates are rejected |
| `failed_precondition` | 412 | State does not allow the call (e.g. `turnstile_required`, questionnaire pending) |
| `resource_exhausted` | 429 | Rate limit or assistant quota exceeded; honor `Retry-After` |
| `unavailable` | 503 | A dependency is down; retry with backoff |
| `deadline_exceeded` | 408 | Server-side deadline exceeded |
| `unimplemented` | 404 | Method reserved for a later phase |
| `internal` | 500 | Bug; the response `message` carries a request ID to quote |

### Plain HTTP endpoints

Browsers navigate to these, so they are ordinary `GET` handlers rather than RPCs.

| Endpoint | Auth | Behavior |
|---|---|---|
| `GET /api/healthz` | Public | `200 {"status":"ok"}` when the process is up |
| `GET /api/readyz` | Public | `200 {"status":"ok","checks":{...},"version":"..."}` when database, object storage, and sidecar are reachable; `503` with the failing checks otherwise |
| `GET /api/auth/oauth/{provider}/start` | Public | Redirects to LinkedIn (v1; `github` and `google` later) with PKCE and `state` |
| `GET /api/auth/oauth/{provider}/callback` | Public | Completes the exchange, creates or links the account by verified email, sets the session cookie, redirects to `/me/interests` or `/home` |
| `GET /api/downloads/{variant}` | Member | Records the download and `302`s to a short-lived signed URL; `401` without a session, `404` for an unknown variant |

### TypeScript quick start

```ts
// apps/web: one transport for the whole app
import { createClient } from "@connectrpc/connect";
import { createConnectTransport } from "@connectrpc/connect-web";
import { AuthService } from "@/gen/career/v1/auth_pb";
import { ChatService } from "@/gen/career/v1/chat_pb";

const transport = createConnectTransport({ baseUrl: "/api" }); // same origin; cookie sent automatically

const auth = createClient(AuthService, transport);
const { me, questionnairePending } = await auth.login({ email, password });

// Streaming chat: iterate the events as they arrive
const chat = createClient(ChatService, transport);
let text = "";
for await (const res of chat.sendMessage({ conversationId, text: question })) {
  switch (res.event.case) {
    case "start":     /* res.event.value.assistantMessageId */ break;
    case "delta":     text += res.event.value.text; break;
    case "citations": /* res.event.value.citations */ break;
    case "usage":     /* res.event.value.remainingToday */ break;
    case "done":      /* res.event.value.message — the stored message */ break;
  }
}
```

Errors surface as `ConnectError` with `.code` (a `Code` enum) and `.findDetails(ViolationsSchema)` for validation details. Server components can call the same client with the incoming request's cookie forwarded in a custom fetch.

### curl

```sh
curl -sS -X POST https://<host>/api/career.v1.SystemService/GetVersion \
  -H 'Content-Type: application/json' -H 'Connect-Protocol-Version: 1' -d '{}'
```

---

## Services

| Service | Purpose | Methods |
|---|---|---|
| [`AuthService`](#authservice) | Registration, verification, sign-in, and credential management. | 12 |
| [`MemberService`](#memberservice) | Profile, interests, history, saved items, export, and deletion for the calling member. | 10 |
| [`ContentService`](#contentservice) | Read access to the content catalog. | 6 |
| [`HomeService`](#homeservice) | One-call assembly of everything the home page renders. | 1 |
| [`DownloadService`](#downloadservice) | Lists what can be downloaded. | 1 |
| [`ContactService`](#contactservice) | Reaching the owner outside the assistant. | 2 |
| [`JdService`](#jdservice) | JD-upload flow, members only: a signed-in session is required to submit or poll, and the submitting member is recorded on the row. | 4 |
| [`MeetingService`](#meetingservice) | Meeting scheduling, members only: a signed-in session is required to see availability or to book, and the booking member is recorded on the row. | 5 |
| [`ChatService`](#chatservice) | Conversations with the assistant. | 11 |
| [`ActivityService`](#activityservice) | Batched, fire-and-forget activity reporting. | 1 |
| [`EventService`](#eventservice) | Accepts browser-minted events. | 1 |
| [`AdminService`](#adminservice) | Owner console. | 92 |
| [`SystemService`](#systemservice) | Version and governance status. | 3 |
| [`DecisionTestService`](#decisiontestservice) | Runs one sitting of the decision test. | 5 |
| [`HiringService`](#hiringservice) | Requirements as editable, versioned rows, the match record a run produced, the override of a judgment, the follow-up questions to the candidate, and the settings the framework reads. | 14 |
| [`PilotService`](#pilotservice) | The pilot: one sitting per participant per instrument version. | 15 |
| [`PmDataService`](#pmdataservice) | Reads the PM workflow review's curated datasets with a service token. | 8 |
| [`PmWorkflowService`](#pmworkflowservice) | Collects, curates and exports PM workflow review responses. | 10 |
| [`SidecarService`](#sidecarservice) | Embedding, reranking, classification, and batch jobs. _(internal)_ | 9 |

## AuthService

Registration, verification, sign-in, and credential management.

| Method | Path | Auth | Rate limit /min | Request → Response | Summary |
|---|---|---|---|---|---|
| [`Register`](#authservice-register) | `/api/career.v1.AuthService/Register` | Public | default | `RegisterRequest` → `RegisterResponse` | Creates an unverified account and sends a verification email. |
| [`Verify`](#authservice-verify) | `/api/career.v1.AuthService/Verify` | Public | default | `VerifyRequest` → `VerifyResponse` | Confirms control of the email address with the emailed link token or the six-digit code, activates the account, and starts a session (cookie set in the response). |
| [`ResendVerification`](#authservice-resendverification) | `/api/career.v1.AuthService/ResendVerification` | Public | default | `ResendVerificationRequest` → `ResendVerificationResponse` | Re-sends the verification email for an unverified account. |
| [`Login`](#authservice-login) | `/api/career.v1.AuthService/Login` | Public | default | `LoginRequest` → `LoginResponse` | Signs in with email and password and sets the session cookie. |
| [`Logout`](#authservice-logout) | `/api/career.v1.AuthService/Logout` | Public | default | `LogoutRequest` → `LogoutResponse` | Ends the current session and clears the cookie. |
| [`LogoutAll`](#authservice-logoutall) | `/api/career.v1.AuthService/LogoutAll` | Member | default | `LogoutAllRequest` → `LogoutAllResponse` | Ends every session of the member ("sign out of all devices"). |
| [`ForgotPassword`](#authservice-forgotpassword) | `/api/career.v1.AuthService/ForgotPassword` | Public | default | `ForgotPasswordRequest` → `ForgotPasswordResponse` | Emails a single-use 5-digit reset code (valid fifteen minutes). |
| [`ResetPassword`](#authservice-resetpassword) | `/api/career.v1.AuthService/ResetPassword` | Public | default | `ResetPasswordRequest` → `ResetPasswordResponse` | Sets a new password using the address, the emailed code and the new password, and signs the member in on success. |
| [`ChangePassword`](#authservice-changepassword) | `/api/career.v1.AuthService/ChangePassword` | Member | default | `ChangePasswordRequest` → `ChangePasswordResponse` | Changes the password of the signed-in member; requires the current password. |
| [`ChangeEmail`](#authservice-changeemail) | `/api/career.v1.AuthService/ChangeEmail` | Member | default | `ChangeEmailRequest` → `ChangeEmailResponse` | **Not implemented.** Declared with no handler, so the embedded UnimplementedAuthServiceHandler answers `unimplemented`. |
| [`MfaEnroll`](#authservice-mfaenroll) | `/api/career.v1.AuthService/MfaEnroll` | Member | default | `MfaEnrollRequest` → `MfaEnrollResponse` | **Not implemented, and not planned.** Declared with no handler, so the embedded UnimplementedAuthServiceHandler answers `unimplemented`. |
| [`MfaVerify`](#authservice-mfaverify) | `/api/career.v1.AuthService/MfaVerify` | Member | default | `MfaVerifyRequest` → `MfaVerifyResponse` | **Not implemented, and not planned.** See MfaEnroll. |

### AuthService.Register

`POST /api/career.v1.AuthService/Register` · **Auth:** Public · **Rate limit:** default/min

Creates an unverified account and sends a verification email. The
response is identical whether or not the email address already exists,
to prevent account enumeration; an existing verified account receives a
"someone tried to register with your address" email instead.

**Request** — [`RegisterRequest`](#registerrequest)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `name` | `string` | string | `string: min_len: 1 max_len: 120` | Display name. |
| `email` | `string` | string | `string: max_len: 254 email: true` | Email address; becomes the sign-in identifier. |
| `password` | `string` | string | `string: min_len: 12 max_len: 256` | Password: at least 12 characters, no composition rules; rejected if it appears in a breached-password list. |
| `organization` | `string` | string | `string: max_len: 200` | Organization, optional. |
| `statedRole` | `string` | string | `string: max_len: 120` | Stated role or title, optional. |
| `consentVersion` | `string` | string | `string: min_len: 1 max_len: 32` | Version identifier of the consent text shown; must match the current version served on the registration page. |
| `consentAccepted` | `bool` | boolean | `bool: const: true` | Explicit acknowledgement that activity and assistant conversations are stored and visible to the owner. Must be true. |
| `turnstileToken` | `string` | string | `string: min_len: 1 max_len: 2048` | Cloudflare Turnstile response token from the registration page. Verified server-side against Cloudflare's siteverify endpoint (FR-AUTH-09); a token Cloudflare rejects fails the request with `invalid_argument`. A siteverify call that cannot be completed admits the request and logs, so an outage at Cloudflare does not close registration; see services/api/internal/turnstile. |

**Response** — [`RegisterResponse`](#registerresponse)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `message` | `string` | string |  | Fixed text for display: "Check your email for a verification link." |

<details><summary>Example request body</summary>

```json
{
  "name": "string",
  "email": "string",
  "password": "string",
  "organization": "string",
  "statedRole": "string",
  "consentVersion": "string",
  "consentAccepted": true,
  "turnstileToken": "string"
}
```

</details>

### AuthService.Verify

`POST /api/career.v1.AuthService/Verify` · **Auth:** Public · **Rate limit:** default/min

Confirms control of the email address with the emailed link token or the
six-digit code, activates the account, and starts a session (cookie set
in the response).

**Request** — [`VerifyRequest`](#verifyrequest)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `token` | `string` | string | `string: min_len: 16 max_len: 256` | _(oneof `credential`)_ Single-use token from the emailed link. |
| `code` | `string` | string | `string: pattern: "^[0-9]{6$"` | _(oneof `credential`)_ Six-digit code from the email; requires `email`. |
| `email` | `string` | string | `string: max_len: 254` | Email address the code was sent to; required with `code`, ignored with `token`. |

**Response** — [`VerifyResponse`](#verifyresponse)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `me` | [`Me`](#me) | object |  | The now-active member. |
| `questionnairePending` | `bool` | boolean |  | True when the first-visit questionnaire has not been completed; the client should route to `/me/interests`. |

<details><summary>Example request body</summary>

```json
{
  "token": "string",
  "email": "string"
}
```

</details>

### AuthService.ResendVerification

`POST /api/career.v1.AuthService/ResendVerification` · **Auth:** Public · **Rate limit:** default/min

Re-sends the verification email for an unverified account. Identical
response whether or not the address is known.

**Request** — [`ResendVerificationRequest`](#resendverificationrequest)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `email` | `string` | string | `string: max_len: 254 email: true` | Email address of the unverified account. |

**Response** — [`ResendVerificationResponse`](#resendverificationresponse)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `message` | `string` | string |  | Fixed text for display. |

<details><summary>Example request body</summary>

```json
{
  "email": "string"
}
```

</details>

### AuthService.Login

`POST /api/career.v1.AuthService/Login` · **Auth:** Public · **Rate limit:** default/min

Signs in with email and password and sets the session cookie.

Refuses every non-active status: unverified and pending-approval get
`failed_precondition`, declined, expired and disabled get
`permission_denied`. So a session only exists for an account that
was active when it was minted.

This comment used to add: "For an admin account the session is
created but flagged `mfa_required`; admin methods stay unavailable
until MfaVerify succeeds." **None of that happens.** There is no
second factor, `mfa_required` is hardcoded false, and admin methods
are available immediately on a successful admin sign-in.

**Request** — [`LoginRequest`](#loginrequest)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `email` | `string` | string | `string: min_len: 3 max_len: 254` | Email address, or the agent account's fixed username (FR-AUTH-20), which is not an email address. The rule below therefore bounds the length only; the handler validates the shape for each path. |
| `password` | `string` | string | `string: min_len: 1 max_len: 256` | Password. |
| `turnstileToken` | `string` | string | `string: max_len: 2048` | Cloudflare Turnstile response token from the sign-in page. Verified server-side on every sign-in (FR-AUTH-09). Login is the credential-stuffing target, and the rate limiter that guarded it alone is per-(IP, email) and in-process, so a botnet spreading attempts across addresses was bounded only by how many addresses it had. This comment has been wrong twice and the history is worth keeping. It first described a step-up challenge ("required after repeated failures... the server responds failed_precondition with reason turnstile_required") that was never built. On 2026-10-12 it was corrected to say the field was unread, which was true that morning. It is read now. A step-up would still be the gentler design, asking only after a few failures rather than on every sign-in; it is not what shipped, and that is a trade of member friction against a simpler control, not an oversight. |

**Response** — [`LoginResponse`](#loginresponse)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `me` | [`Me`](#me) | object |  | The signed-in member, always active. The old comment said `status` may be UNVERIFIED here and that "such a session can only call verification methods". It cannot be: Login refuses an unverified account with `failed_precondition` and never reaches this response, so no session is ever minted in that state. |
| `mfaRequired` | `bool` | boolean |  | Always false. It was meant to be true for an admin session awaiting MfaVerify, and nothing ever set it: the handler assigns `false` with a note deferring it to a task that was not done. The owner decided on 2026-10-09 not to build a second factor, so it stays false. Retained because career.v1 is additive-only and clients may read it. |
| `questionnairePending` | `bool` | boolean |  | True when the first-visit questionnaire has not been completed. |

<details><summary>Example request body</summary>

```json
{
  "email": "string",
  "password": "string",
  "turnstileToken": "string"
}
```

</details>

### AuthService.Logout

`POST /api/career.v1.AuthService/Logout` · **Auth:** Public · **Rate limit:** default/min

Ends the current session and clears the cookie.

Public, not MEMBER. It declared MEMBER until 2026-10-09 and the
handler never enforced it, which S1 of
docs/sprint-auth-interceptor.md found. The declaration was the
wrong half: there is nothing here to protect, because the session
token the caller presents IS the thing being revoked, so nobody
can log out anyone but themselves. With no token it is a no-op that
returns success.

Requiring a session would also break the case that needs this
most. Once a session has expired the cookie is still in the
browser, and that is exactly when someone wants it cleared;
enforcing MEMBER would answer `unauthenticated` and leave it there.

**Request** — [`LogoutRequest`](#logoutrequest)

_No fields; send `{}`._

**Response** — [`LogoutResponse`](#logoutresponse)

_No fields; send `{}`._

<details><summary>Example request body</summary>

```json
{}
```

</details>

### AuthService.LogoutAll

`POST /api/career.v1.AuthService/LogoutAll` · **Auth:** Member · **Rate limit:** default/min

Ends every session of the member ("sign out of all devices").

**Request** — [`LogoutAllRequest`](#logoutallrequest)

_No fields; send `{}`._

**Response** — [`LogoutAllResponse`](#logoutallresponse)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `revoked` | `int32` | number |  | Sessions revoked, including the current one. |

<details><summary>Example request body</summary>

```json
{}
```

</details>

### AuthService.ForgotPassword

`POST /api/career.v1.AuthService/ForgotPassword` · **Auth:** Public · **Rate limit:** default/min

Emails a single-use 5-digit reset code (valid fifteen minutes).
Identical response whether or not the address is known. Until
2026-11-08 this sent a link; the owner replaced it with a code
entered beside the new password (FR-AUTH-19).

**Request** — [`ForgotPasswordRequest`](#forgotpasswordrequest)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `email` | `string` | string | `string: max_len: 254 email: true` | Email address of the account. |

**Response** — [`ForgotPasswordResponse`](#forgotpasswordresponse)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `message` | `string` | string |  | Fixed text for display. |

<details><summary>Example request body</summary>

```json
{
  "email": "string"
}
```

</details>

### AuthService.ResetPassword

`POST /api/career.v1.AuthService/ResetPassword` · **Auth:** Public · **Rate limit:** default/min

Sets a new password using the address, the emailed code and the
new password, and signs the member in on success. All other
sessions are revoked. Five wrong codes burn the code; a code older
than fifteen minutes is refused (FR-AUTH-19).

**Request** — [`ResetPasswordRequest`](#resetpasswordrequest)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `token` | `string` | string | `string: max_len: 256` | Deprecated 2026-11-08: the reset email no longer carries a link, so nothing sends this. Kept for wire compatibility; the server ignores it and requires email and code instead. |
| `newPassword` | `string` | string | `string: min_len: 12 max_len: 256` | New password, same rules as registration. |
| `email` | `string` | string | `string: max_len: 254 email: true` | Email address of the account the code was sent to. |
| `code` | `string` | string | `string: max_len: 5 pattern: "^[0-9]{5$"` | The 5-digit code from the reset email. Fifteen minutes from the send; five wrong attempts burn it. |

**Response** — [`ResetPasswordResponse`](#resetpasswordresponse)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `me` | [`Me`](#me) | object |  | The signed-in member. |

<details><summary>Example request body</summary>

```json
{
  "token": "string",
  "newPassword": "string",
  "email": "string",
  "code": "string"
}
```

</details>

### AuthService.ChangePassword

`POST /api/career.v1.AuthService/ChangePassword` · **Auth:** Member · **Rate limit:** default/min

Changes the password of the signed-in member; requires the current
password. Other sessions are revoked.

**Request** — [`ChangePasswordRequest`](#changepasswordrequest)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `currentPassword` | `string` | string | `string: min_len: 1 max_len: 256` | Current password. |
| `newPassword` | `string` | string | `string: min_len: 12 max_len: 256` | New password, same rules as registration. |

**Response** — [`ChangePasswordResponse`](#changepasswordresponse)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `revoked` | `int32` | number |  | Other sessions revoked. |

<details><summary>Example request body</summary>

```json
{
  "currentPassword": "string",
  "newPassword": "string"
}
```

</details>

### AuthService.ChangeEmail

`POST /api/career.v1.AuthService/ChangeEmail` · **Auth:** Member · **Rate limit:** default/min

**Not implemented.** Declared with no handler, so the embedded
UnimplementedAuthServiceHandler answers `unimplemented`.

Intended: a verification email goes to the new address and the
change applies when it is confirmed via Verify, requiring the
current password. The old comment added "or, for social-only
accounts, a fresh social sign-in within the last ten minutes";
there are no social accounts, because social sign-in does not
exist. See the note on OAuth at the top of this file.

**Request** — [`ChangeEmailRequest`](#changeemailrequest)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `newEmail` | `string` | string | `string: max_len: 254 email: true` | New email address; a verification email is sent there. |
| `currentPassword` | `string` | string | `string: max_len: 256` | Current password; required unless the account is social-only. |

**Response** — [`ChangeEmailResponse`](#changeemailresponse)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `message` | `string` | string |  | Fixed text for display. |

<details><summary>Example request body</summary>

```json
{
  "newEmail": "string",
  "currentPassword": "string"
}
```

</details>

### AuthService.MfaEnroll

`POST /api/career.v1.AuthService/MfaEnroll` · **Auth:** Member · **Rate limit:** default/min

**Not implemented, and not planned.** Declared with no handler, so
the embedded UnimplementedAuthServiceHandler answers `unimplemented`.
The owner decided on 2026-10-09 not to build a second factor; the
`mfa_fresh` option was removed from the 79 methods that declared it
on the same day.

It was documented as enrolling TOTP and returning an otpauth URI
with one-time recovery codes. No such code exists: nothing issues,
stores or checks a secret, and the sessions table has no
verification timestamp.

**Request** — [`MfaEnrollRequest`](#mfaenrollrequest)

_No fields; send `{}`._

**Response** — [`MfaEnrollResponse`](#mfaenrollresponse)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `otpauthUri` | `string` | string |  | otpauth:// URI for authenticator apps. |
| `secretBase32` | `string` | string |  | The same secret in Base32 for manual entry. |
| `recoveryCodes` | `string`[] | array of string |  | One-time recovery codes. |

<details><summary>Example request body</summary>

```json
{}
```

</details>

### AuthService.MfaVerify

`POST /api/career.v1.AuthService/MfaVerify` · **Auth:** Member · **Rate limit:** default/min

**Not implemented, and not planned.** See MfaEnroll. Answers
`unimplemented`; there is no TOTP code or recovery code to verify.

**Request** — [`MfaVerifyRequest`](#mfaverifyrequest)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `code` | `string` | string | `string: min_len: 6 max_len: 32` | Six-digit TOTP code or a recovery code. |

**Response** — [`MfaVerifyResponse`](#mfaverifyresponse)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `me` | [`Me`](#me) | object |  | The admin member with `mfa_enrolled` true. |
| `recoveryCodesRemaining` | `int32` | number |  | Recovery codes remaining, when a recovery code was used. |

<details><summary>Example request body</summary>

```json
{
  "code": "string"
}
```

</details>

## MemberService

Profile, interests, history, saved items, export, and deletion for the
calling member. Every method operates on the session's own member; there is
no member ID parameter.

| Method | Path | Auth | Rate limit /min | Request → Response | Summary |
|---|---|---|---|---|---|
| [`GetMe`](#memberservice-getme) | `/api/career.v1.MemberService/GetMe` | Member (unverified OK) | default | `GetMeRequest` → `GetMeResponse` | Returns the calling member. |
| [`UpdateMe`](#memberservice-updateme) | `/api/career.v1.MemberService/UpdateMe` | Member | default | `UpdateMeRequest` → `UpdateMeResponse` | Updates profile fields named in `update_mask`. |
| [`SetInterests`](#memberservice-setinterests) | `/api/career.v1.MemberService/SetInterests` | Member | default | `SetInterestsRequest` → `SetInterestsResponse` | Replaces the member's track interests and tailoring setting. |
| [`GetHistory`](#memberservice-gethistory) | `/api/career.v1.MemberService/GetHistory` | Member | default | `GetHistoryRequest` → `GetHistoryResponse` | Returns the member's activity history, newest first. |
| [`ListSaved`](#memberservice-listsaved) | `/api/career.v1.MemberService/ListSaved` | Member | default | `ListSavedRequest` → `ListSavedResponse` | Lists saved items, newest first. |
| [`SaveItem`](#memberservice-saveitem) | `/api/career.v1.MemberService/SaveItem` | Member | default | `SaveItemRequest` → `SaveItemResponse` | Saves a content item with an optional private note. |
| [`UnsaveItem`](#memberservice-unsaveitem) | `/api/career.v1.MemberService/UnsaveItem` | Member | default | `UnsaveItemRequest` → `UnsaveItemResponse` | Removes a saved item. |
| [`RequestExport`](#memberservice-requestexport) | `/api/career.v1.MemberService/RequestExport` | Member | default | `RequestExportRequest` → `RequestExportResponse` | Requests an export of all data held about the member (profile, interests, activity, saved items, conversations) as JSON. |
| [`GetExport`](#memberservice-getexport) | `/api/career.v1.MemberService/GetExport` | Member | default | `GetExportRequest` → `GetExportResponse` | Returns the status of an export and, when ready, a short-lived download URL. |
| [`DeleteAccount`](#memberservice-deleteaccount) | `/api/career.v1.MemberService/DeleteAccount` | Member (unverified OK) | default | `DeleteAccountRequest` → `DeleteAccountResponse` | Schedules deletion of the account and all personal data. |

### MemberService.GetMe

`POST /api/career.v1.MemberService/GetMe` · **Auth:** Member (unverified OK) · **Rate limit:** default/min

Returns the calling member.

**Request** — [`GetMeRequest`](#getmerequest)

_No fields; send `{}`._

**Response** — [`GetMeResponse`](#getmeresponse)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `me` | [`Me`](#me) | object |  | The member. |

<details><summary>Example request body</summary>

```json
{}
```

</details>

### MemberService.UpdateMe

`POST /api/career.v1.MemberService/UpdateMe` · **Auth:** Member · **Rate limit:** default/min

Updates profile fields named in `update_mask`. Fields outside the mask
are left unchanged; an empty mask is an error.

**Request** — [`UpdateMeRequest`](#updatemerequest)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `name` | `string` | string | `string: max_len: 120` | Display name. |
| `organization` | `string` | string | `string: max_len: 200` | Organization. |
| `statedRole` | `string` | string | `string: max_len: 120` | Stated role or title. |
| `profile` | [`Profile`](#profile) | object |  | Questionnaire answers and tailoring setting. |
| `updateMask` | `FieldMask` | string (comma-separated paths) | `required: true` | Which fields to update, using paths such as `name`, `organization`, `stated_role`, `profile.seniority`, `profile.hiring_for`, `profile.priorities`, `profile.heard_from`, `profile.tailoring_enabled`. |

**Response** — [`UpdateMeResponse`](#updatemeresponse)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `me` | [`Me`](#me) | object |  | The member after the update. |

<details><summary>Example request body</summary>

```json
{
  "name": "string",
  "organization": "string",
  "statedRole": "string",
  "profile": {
    "seniority": "string",
    "hiringFor": "string",
    "priorities": [
      "PRIORITY_LEADERSHIP"
    ],
    "heardFrom": "string",
    "tailoringEnabled": true,
    "questionnaireCompletedAt": "2026-09-18T12:00:00Z"
  },
  "updateMask": "name,organization"
}
```

</details>

### MemberService.SetInterests

`POST /api/career.v1.MemberService/SetInterests` · **Auth:** Member · **Rate limit:** default/min

Replaces the member's track interests and tailoring setting. Also used
to complete the first-visit questionnaire (an empty list with
`questionnaire_completed` true records a skip).

**Request** — [`SetInterestsRequest`](#setinterestsrequest)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `interests` | [`TrackInterest`](#trackinterest)[] | array of object | `repeated: max_items: 8` | Interests, at most eight; the questionnaire offers up to three. |
| `tailoringEnabled` | `bool` | boolean |  | Whether tailoring is enabled. |
| `questionnaireCompleted` | `bool` | boolean |  | Marks the first-visit questionnaire as completed (or skipped). |

**Response** — [`SetInterestsResponse`](#setinterestsresponse)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `me` | [`Me`](#me) | object |  | The member after the update. |

<details><summary>Example request body</summary>

```json
{
  "interests": [
    {
      "trackId": "string",
      "weight": 0.5,
      "source": "INTEREST_SOURCE_QUESTIONNAIRE"
    }
  ],
  "tailoringEnabled": true,
  "questionnaireCompleted": true
}
```

</details>

### MemberService.GetHistory

`POST /api/career.v1.MemberService/GetHistory` · **Auth:** Member · **Rate limit:** default/min

Returns the member's activity history, newest first.

**Request** — [`GetHistoryRequest`](#gethistoryrequest)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `kind` | [`ActivityEvent.Kind`](#activityeventkind) | string (enum name) | `enum: defined_only: true` | Restrict to one kind; unspecified returns all kinds. |
| `page` | [`PageRequest`](#pagerequest) | object |  | Pagination. |

**Response** — [`GetHistoryResponse`](#gethistoryresponse)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `events` | [`ActivityEvent`](#activityevent)[] | array of object |  | Events, newest first, with `content` populated where applicable. |
| `page` | [`PageResponse`](#pageresponse) | object |  | Pagination. |
| `welcomeBack` | [`WelcomeBack`](#welcomeback) | object |  | The welcome-back summary for `/home` (FR-HIST-02). The message is HomeService.GetHome's, reused rather than redefined. That service was specified field for field and never implemented or mounted: there is no handler for it anywhere, and server.go does not route it. Rather than build a second service for one panel, the panel is served from the RPC `/home` already calls, and the shape stays the one the contract already described. Three of WelcomeBack's six fields are populated. `recent_topics` needs instrumentation on the chat send path that does not exist; `new_since_last_visit` needs reliable per-item update timestamps, which the content model does not carry (articles date to a bare year); `resume_conversation_id` is a separate feature. Each is left unset rather than filled with a guess. |

<details><summary>Example request body</summary>

```json
{
  "kind": "KIND_VIEW",
  "page": {
    "pageSize": 0,
    "pageToken": "string"
  }
}
```

</details>

### MemberService.ListSaved

`POST /api/career.v1.MemberService/ListSaved` · **Auth:** Member · **Rate limit:** default/min

Lists saved items, newest first.

**Request** — [`ListSavedRequest`](#listsavedrequest)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `page` | [`PageRequest`](#pagerequest) | object |  | Pagination. |

**Response** — [`ListSavedResponse`](#listsavedresponse)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `items` | [`SavedItem`](#saveditem)[] | array of object |  | Items, newest first. |
| `page` | [`PageResponse`](#pageresponse) | object |  | Pagination. |

<details><summary>Example request body</summary>

```json
{
  "page": {
    "pageSize": 0,
    "pageToken": "string"
  }
}
```

</details>

### MemberService.SaveItem

`POST /api/career.v1.MemberService/SaveItem` · **Auth:** Member · **Rate limit:** default/min

Saves a content item with an optional private note. Saving an already
saved item updates the note.

**Request** — [`SaveItemRequest`](#saveitemrequest)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `contentId` | `string` | string | `string: min_len: 1 max_len: 128` | Content ID to save. |
| `note` | `string` | string | `string: max_len: 2000` | Optional private note (≤ 2,000 characters). |

**Response** — [`SaveItemResponse`](#saveitemresponse)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `item` | [`SavedItem`](#saveditem) | object |  | The saved item as stored. |

<details><summary>Example request body</summary>

```json
{
  "contentId": "string",
  "note": "string"
}
```

</details>

### MemberService.UnsaveItem

`POST /api/career.v1.MemberService/UnsaveItem` · **Auth:** Member · **Rate limit:** default/min

Removes a saved item. Succeeds if the item was not saved.

**Request** — [`UnsaveItemRequest`](#unsaveitemrequest)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `contentId` | `string` | string | `string: min_len: 1 max_len: 128` | Content ID to remove from the saved list. |

**Response** — [`UnsaveItemResponse`](#unsaveitemresponse)

_No fields; send `{}`._

<details><summary>Example request body</summary>

```json
{
  "contentId": "string"
}
```

</details>

### MemberService.RequestExport

`POST /api/career.v1.MemberService/RequestExport` · **Auth:** Member · **Rate limit:** default/min

Requests an export of all data held about the member (profile,
interests, activity, saved items, conversations) as JSON. The export is
prepared asynchronously; poll GetExport or wait for the email.

**Request** — [`RequestExportRequest`](#requestexportrequest)

_No fields; send `{}`._

**Response** — [`RequestExportResponse`](#requestexportresponse)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `exportId` | `string` | string |  | Export identifier for GetExport. |
| `estimatedReadyAt` | `Timestamp` | string (RFC 3339, UTC) |  | Expected readiness; exports usually complete within a minute. |

<details><summary>Example request body</summary>

```json
{}
```

</details>

### MemberService.GetExport

`POST /api/career.v1.MemberService/GetExport` · **Auth:** Member · **Rate limit:** default/min

Returns the status of an export and, when ready, a short-lived download
URL.

**Request** — [`GetExportRequest`](#getexportrequest)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `exportId` | `string` | string | `string: min_len: 1 max_len: 64` | Export identifier from RequestExport. |

**Response** — [`GetExportResponse`](#getexportresponse)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `status` | [`GetExportResponse.Status`](#getexportresponsestatus) | string (enum name) |  | Current state. |
| `downloadUrl` | `string` | string |  | Signed download URL, valid for `download_url_expires_at`; empty until READY. |
| `downloadUrlExpiresAt` | `Timestamp` | string (RFC 3339, UTC) |  | Expiry of the download URL. |
| `sizeBytes` | `int64` | string (decimal) |  | Size of the export in bytes when READY. |

<details><summary>Example request body</summary>

```json
{
  "exportId": "string"
}
```

</details>

### MemberService.DeleteAccount

`POST /api/career.v1.MemberService/DeleteAccount` · **Auth:** Member (unverified OK) · **Rate limit:** default/min

Schedules deletion of the account and all personal data. The session
ends immediately; data is purged within 30 days (conversations and
activity are deleted or irreversibly anonymized).

**Request** — [`DeleteAccountRequest`](#deleteaccountrequest)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `confirmation` | `string` | string | `string: const: "DELETE"` | Must be exactly "DELETE". |
| `currentPassword` | `string` | string | `string: max_len: 256` | Current password; required unless the account is social-only. |

**Response** — [`DeleteAccountResponse`](#deleteaccountresponse)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `purgeBy` | `Timestamp` | string (RFC 3339, UTC) |  | Latest time by which personal data is purged. |

<details><summary>Example request body</summary>

```json
{
  "confirmation": "string",
  "currentPassword": "string"
}
```

</details>

## ContentService

Read access to the content catalog.

| Method | Path | Auth | Rate limit /min | Request → Response | Summary |
|---|---|---|---|---|---|
| [`ListContent`](#contentservice-listcontent) | `/api/career.v1.ContentService/ListContent` | Member | default | `ListContentRequest` → `ListContentResponse` | Lists content items with optional filters, ordered by relevance to the member (tailoring on) or by date (tailoring off). |
| [`GetContent`](#contentservice-getcontent) | `/api/career.v1.ContentService/GetContent` | Member | default | `GetContentRequest` → `GetContentResponse` | Returns one content item with its body and type-specific details. |
| [`WhatsNew`](#contentservice-whatsnew) | `/api/career.v1.ContentService/WhatsNew` | Member | default | `WhatsNewRequest` → `WhatsNewResponse` | Lists items published or materially updated since a point in time (default: the member's previous visit, or 90 days for a first visit). |
| [`ListTracks`](#contentservice-listtracks) | `/api/career.v1.ContentService/ListTracks` | Member | default | `ListTracksRequest` → `ListTracksResponse` | Lists the track taxonomy with framing copy and reading paths. |
| [`GetSkills`](#contentservice-getskills) | `/api/career.v1.ContentService/GetSkills` | Member | default | `GetSkillsRequest` → `GetSkillsResponse` | Returns the skills matrix grouped by category, each skill with its evidence links. |
| [`Search`](#contentservice-search) | `/api/career.v1.ContentService/Search` | Member | default | `SearchRequest` → `SearchResponse` | Full-text search across titles, summaries, bodies, and tags, with a relevance boost for the member's tracks. |

### ContentService.ListContent

`POST /api/career.v1.ContentService/ListContent` · **Auth:** Member · **Rate limit:** default/min

Lists content items with optional filters, ordered by relevance to the
member (tailoring on) or by date (tailoring off).

**Request** — [`ListContentRequest`](#listcontentrequest)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `type` | [`ContentType`](#contenttype) | string (enum name) | `enum: defined_only: true` | Restrict to one content type; unspecified returns all types. |
| `trackIds` | `string`[] | array of string | `repeated: max_items: 8 items: string: max_len: 64 pattern: "^[a-z0-9-]+$"` | Restrict to items with a non-zero weight on any of these tracks. |
| `tags` | `string`[] | array of string | `repeated: max_items: 8 items: string: max_len: 64` | Restrict to items carrying all of these tags. |
| `order` | [`ListContentRequest.Order`](#listcontentrequestorder) | string (enum name) | `enum: defined_only: true` | Ordering; DEFAULT follows the member's tailoring setting. |
| `page` | [`PageRequest`](#pagerequest) | object |  | Pagination. |

**Response** — [`ListContentResponse`](#listcontentresponse)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `items` | [`ContentSummary`](#contentsummary)[] | array of object |  | Items in the requested order. |
| `page` | [`PageResponse`](#pageresponse) | object |  | Pagination. |
| `tailored` | `bool` | boolean |  | True when the order was tailored to the member's tracks. |

<details><summary>Example request body</summary>

```json
{
  "type": "CONTENT_TYPE_ROLE",
  "trackIds": [
    "string"
  ],
  "tags": [
    "string"
  ],
  "order": "ORDER_RELEVANCE",
  "page": {
    "pageSize": 0,
    "pageToken": "string"
  }
}
```

</details>

### ContentService.GetContent

`POST /api/career.v1.ContentService/GetContent` · **Auth:** Member · **Rate limit:** default/min

Returns one content item with its body and type-specific details.

**Request** — [`GetContentRequest`](#getcontentrequest)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `slug` | `string` | string | `string: min_len: 1 max_len: 128` | _(oneof `key`)_ URL slug, e.g. `mdemg`. |
| `id` | `string` | string | `string: min_len: 1 max_len: 128` | _(oneof `key`)_ Content ID, e.g. `prj-mdemg`. |

**Response** — [`GetContentResponse`](#getcontentresponse)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `item` | [`ContentItem`](#contentitem) | object |  | The item. |

<details><summary>Example request body</summary>

```json
{
  "slug": "string"
}
```

</details>

### ContentService.WhatsNew

`POST /api/career.v1.ContentService/WhatsNew` · **Auth:** Member · **Rate limit:** default/min

Lists items published or materially updated since a point in time
(default: the member's previous visit, or 90 days for a first visit).

**Request** — [`WhatsNewRequest`](#whatsnewrequest)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `since` | `Timestamp` | string (RFC 3339, UTC) |  | Return items changed after this time; unset uses the member's previous visit, or 90 days ago on a first visit. |
| `limit` | `int32` | number | `int32: lte: 50 gte: 0` | Maximum items, 1–50; zero selects 20. |

**Response** — [`WhatsNewResponse`](#whatsnewresponse)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `items` | [`ContentSummary`](#contentsummary)[] | array of object |  | Items, newest change first. |
| `since` | `Timestamp` | string (RFC 3339, UTC) |  | The effective `since` used. |

<details><summary>Example request body</summary>

```json
{
  "since": "2026-09-18T12:00:00Z",
  "limit": 0
}
```

</details>

### ContentService.ListTracks

`POST /api/career.v1.ContentService/ListTracks` · **Auth:** Member · **Rate limit:** default/min

Lists the track taxonomy with framing copy and reading paths.

**Request** — [`ListTracksRequest`](#listtracksrequest)

_No fields; send `{}`._

**Response** — [`ListTracksResponse`](#listtracksresponse)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `tracks` | [`Track`](#track)[] | array of object |  | Tracks in display order. |

<details><summary>Example request body</summary>

```json
{}
```

</details>

### ContentService.GetSkills

`POST /api/career.v1.ContentService/GetSkills` · **Auth:** Member · **Rate limit:** default/min

Returns the skills matrix grouped by category, each skill with its
evidence links.

**Request** — [`GetSkillsRequest`](#getskillsrequest)

_No fields; send `{}`._

**Response** — [`GetSkillsResponse`](#getskillsresponse)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `categories` | [`SkillCategory`](#skillcategory)[] | array of object |  | Categories in display order, tailored to the member's tracks when tailoring is on. |

<details><summary>Example request body</summary>

```json
{}
```

</details>

### ContentService.Search

`POST /api/career.v1.ContentService/Search` · **Auth:** Member · **Rate limit:** default/min

Full-text search across titles, summaries, bodies, and tags, with a
relevance boost for the member's tracks.

**Request** — [`SearchRequest`](#searchrequest)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `query` | `string` | string | `string: min_len: 1 max_len: 200` | Query text. |
| `type` | [`ContentType`](#contenttype) | string (enum name) | `enum: defined_only: true` | Restrict to one content type; unspecified searches all types. |
| `trackIds` | `string`[] | array of string | `repeated: max_items: 8 items: string: max_len: 64 pattern: "^[a-z0-9-]+$"` | Restrict to items weighted on any of these tracks. |
| `page` | [`PageRequest`](#pagerequest) | object |  | Pagination. |

**Response** — [`SearchResponse`](#searchresponse)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `hits` | [`SearchHit`](#searchhit)[] | array of object |  | Hits in descending score. |
| `page` | [`PageResponse`](#pageresponse) | object |  | Pagination. |

<details><summary>Example request body</summary>

```json
{
  "query": "string",
  "type": "CONTENT_TYPE_ROLE",
  "trackIds": [
    "string"
  ],
  "page": {
    "pageSize": 0,
    "pageToken": "string"
  }
}
```

</details>

## HomeService

One-call assembly of everything the home page renders.

| Method | Path | Auth | Rate limit /min | Request → Response | Summary |
|---|---|---|---|---|---|
| [`GetHome`](#homeservice-gethome) | `/api/career.v1.HomeService/GetHome` | Member | default | `GetHomeRequest` → `GetHomeResponse` | Returns the welcome-back panel, "Start here" path, highlight sections, recommended résumé, hero image, and suggested assistant questions for the calling member. |

### HomeService.GetHome

`POST /api/career.v1.HomeService/GetHome` · **Auth:** Member · **Rate limit:** default/min

Returns the welcome-back panel, "Start here" path, highlight sections,
recommended résumé, hero image, and suggested assistant questions for
the calling member.

**Request** — [`GetHomeRequest`](#gethomerequest)

_No fields; send `{}`._

**Response** — [`GetHomeResponse`](#gethomeresponse)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `me` | [`Me`](#me) | object |  | The member. |
| `welcomeBack` | [`WelcomeBack`](#welcomeback) | object |  | Welcome-back panel; unset on the first visit. |
| `startHere` | [`PathItem`](#pathitem)[] | array of object |  | "Start here" path for the member's primary track (5–8 items); empty when the member has no interests. |
| `startHereTrackId` | `string` | string |  | Track the path belongs to. |
| `highlights` | [`HighlightSection`](#highlightsection)[] | array of object |  | Highlight sections in display order. |
| `resume` | [`RecommendedResume`](#recommendedresume) | object |  | Recommended résumé variant. |
| `hero` | [`Hero`](#hero) | object |  | Hero image. |
| `suggestedQuestions` | `string`[] | array of string |  | Suggested assistant questions for the member's tracks. |
| `questionnairePending` | `bool` | boolean |  | True when the first-visit questionnaire is still pending. |
| `tailored` | `bool` | boolean |  | True when the page was tailored (tailoring on and interests present). |

<details><summary>Example request body</summary>

```json
{}
```

</details>

## DownloadService

Lists what can be downloaded.

| Method | Path | Auth | Rate limit /min | Request → Response | Summary |
|---|---|---|---|---|---|
| [`ListDownloads`](#downloadservice-listdownloads) | `/api/career.v1.DownloadService/ListDownloads` | Member | default | `ListDownloadsRequest` → `ListDownloadsResponse` | Lists downloadable files with the variant matching the member's tracks first. |

### DownloadService.ListDownloads

`POST /api/career.v1.DownloadService/ListDownloads` · **Auth:** Member · **Rate limit:** default/min

Lists downloadable files with the variant matching the member's tracks
first.

**Request** — [`ListDownloadsRequest`](#listdownloadsrequest)

_No fields; send `{}`._

**Response** — [`ListDownloadsResponse`](#listdownloadsresponse)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `items` | [`DownloadItem`](#downloaditem)[] | array of object |  | Items, recommended first. |

<details><summary>Example request body</summary>

```json
{}
```

</details>

## ContactService

Reaching the owner outside the assistant.

| Method | Path | Auth | Rate limit /min | Request → Response | Summary |
|---|---|---|---|---|---|
| [`GetContactOptions`](#contactservice-getcontactoptions) | `/api/career.v1.ContactService/GetContactOptions` | Member | default | `GetContactOptionsRequest` → `GetContactOptionsResponse` | Returns the owner's availability statement and the contact channels he has chosen to publish. |
| [`SubmitContact`](#contactservice-submitcontact) | `/api/career.v1.ContactService/SubmitContact` | Public | default | `SubmitContactRequest` → `SubmitContactResponse` | Sends a message to the owner. |

### ContactService.GetContactOptions

`POST /api/career.v1.ContactService/GetContactOptions` · **Auth:** Member · **Rate limit:** default/min

Returns the owner's availability statement and the contact channels he
has chosen to publish.

**Request** — [`GetContactOptionsRequest`](#getcontactoptionsrequest)

_No fields; send `{}`._

**Response** — [`GetContactOptionsResponse`](#getcontactoptionsresponse)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `availability` | `string` | string |  | Availability statement in the owner's words. |
| `locationPreferences` | `string` | string |  | Location and remote preferences. |
| `channels` | [`ContactChannel`](#contactchannel)[] | array of object |  | Channels in display order. |

<details><summary>Example request body</summary>

```json
{}
```

</details>

### ContactService.SubmitContact

`POST /api/career.v1.ContactService/SubmitContact` · **Auth:** Public · **Rate limit:** default/min

Sends a message to the owner. Accepts both signed-in members (identity
read from the session cookie) and anonymous visitors (name + email
supplied on the form, Turnstile required). The owner receives the
message with the sender's context and replies from their mailbox.

**Request** — [`SubmitContactRequest`](#submitcontactrequest)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `subject` | `string` | string | `string: min_len: 1 max_len: 200` | Subject line. |
| `message` | `string` | string | `string: min_len: 1 max_len: 5000` | Message body. |
| `replyChannel` | [`SubmitContactRequest.ReplyChannel`](#submitcontactrequestreplychannel) | string (enum name) | `enum: defined_only: true not_in: 0` | Preferred reply channel. |
| `conversationId` | `string` | string | `string: max_len: 64` | Attach a conversation transcript for context; optional. |
| `category` | [`SupportCategory`](#supportcategory) | string (enum name) | `enum: defined_only: true not_in: 0` | Categorises the message so the owner can filter the support inbox (FR-CNT-22 / FR-ADM-14). Required. |
| `name` | `string` | string | `string: max_len: 200` | Anonymous sender's display name. Required when the request has no session cookie; ignored when it does (the member's name wins). |
| `email` | `string` | string | `string: max_len: 320` | Anonymous sender's email. Required + validated as an email address when the request has no session cookie; ignored when it does. |
| `turnstileToken` | `string` | string | `string: max_len: 4096` | Cloudflare Turnstile response token. Required on anonymous submissions; ignored for members, who cleared the challenge when they registered. Verified server-side against siteverify (FR-CNT-22); a rejected or missing token fails the request with `failed_precondition`. A siteverify call that cannot be completed admits the submission and logs, matching Register. |
| `hiringRole` | `string` | string | `string: max_len: 200` | The role the sender is considering Roger for. Populated by the form when category = HIRING_INQUIRY; ignored otherwise. Free text; used for admin triage. |
| `hiringJdUrl` | `string` | string | `string: max_len: 2000` | Absolute URL of the job posting. Populated by the form when category = HIRING_INQUIRY; ignored otherwise. Not validated beyond length so recruiters can drop URLs from ATS systems that include tokens / query strings. |
| `hiringTargetStart` | `string` | string | `string: max_len: 100` | Free-text "target start" the sender's hiring cycle is aiming at, e.g. "ASAP", "Q1 2027", "flexible". Populated by the form when category = HIRING_INQUIRY; ignored otherwise. |
| `dtSessionPublicId` | `string` | string | `string: max_len: 64` | The decision-test run this feedback came from, as the session's public id. Set only by the thanks page, with SUPPORT_CATEGORY_DECISION_TEST_FEEDBACK; ignored for every other category. It is what lets the admin console show that a note came from somebody who actually finished the test, rather than from somebody who says they did. |
| `pmwRespondentId` | `string` | string | `string: max_len: 16 pattern: "^(pmw_[a-z2-7]{12)?$"` | The PM workflow review response a message is about, as the respondent's user_id (pmw_ and 12 base32 characters). Set only by the survey's contact page, with SUPPORT_CATEGORY_PM_WORKFLOW, and needed for a removal request; ignored for every other category. Checked for shape in the handler, not against the responses, so a request about a response already removed still reaches the owner. |
| `pmwTest` | `bool` | boolean |  | Set by the survey's contact page when it was opened from the test link (FSD FR-PMW-14), so a question sent while testing is labelled a test run like a removal request about one. Used only when the message names no response: one that does is labelled from the response's own stored flag, never from this. Ignored outside SUPPORT_CATEGORY_PM_WORKFLOW. |

**Response** — [`SubmitContactResponse`](#submitcontactresponse)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `ticketId` | `string` | string |  | Ticket identifier quoted in the owner's reply. |

<details><summary>Example request body</summary>

```json
{
  "subject": "string",
  "message": "string",
  "replyChannel": "REPLY_CHANNEL_EMAIL",
  "conversationId": "string",
  "category": "SUPPORT_CATEGORY_GENERAL_QUESTION",
  "name": "string",
  "email": "string",
  "turnstileToken": "string",
  "hiringRole": "string",
  "hiringJdUrl": "string",
  "hiringTargetStart": "string",
  "dtSessionPublicId": "string",
  "pmwRespondentId": "string",
  "pmwTest": true
}
```

</details>

## JdService

JD-upload flow, members only: a signed-in session is required to
submit or poll, and the submitting member is recorded on the row.

| Method | Path | Auth | Rate limit /min | Request → Response | Summary |
|---|---|---|---|---|---|
| [`SubmitJd`](#jdservice-submitjd) | `/api/career.v1.JdService/SubmitJd` | Member | default | `SubmitJdRequest` → `SubmitJdResponse` | Accepts a job description and stores it for scoring. |
| [`GetJdResult`](#jdservice-getjdresult) | `/api/career.v1.JdService/GetJdResult` | Member | default | `GetJdResultRequest` → `GetJdResultResponse` | Returns the current state of a submission (received / scoring / below-threshold / generating / ready / failed) with progress, the score and fit category once known, and, for the submitting member or a caller holding the result token, the requirement verdicts plus the résumé and its PDF link when status is `ready`. |
| [`ListMySubmissions`](#jdservice-listmysubmissions) | `/api/career.v1.JdService/ListMySubmissions` | Member | default | `ListMySubmissionsRequest` → `ListMySubmissionsResponse` | Lists the signed-in member's own submissions, newest first, so a review can be reopened after the tab that submitted it is gone. |
| [`GetJdReviewConfig`](#jdservice-getjdreviewconfig) | `/api/career.v1.JdService/GetJdReviewConfig` | Member | default | `GetJdReviewConfigRequest` → `GetJdReviewConfigResponse` | Returns the fit bands in force (the gate is the "strong" edge), so the JD pages quote the numbers the pipeline actually uses. |

### JdService.SubmitJd

`POST /api/career.v1.JdService/SubmitJd` · **Auth:** Member · **Rate limit:** default/min

Accepts a job description and stores it for scoring. Returns the
submission id the caller uses to poll GetJdResult. Never blocks
on the actual scoring / generation — those run out of band.

**Request** — [`SubmitJdRequest`](#submitjdrequest)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `jdText` | `string` | string | `string: max_len: 50000` | Full JD text pasted into the textarea. Capped at 50 000 chars by the RPC. Mutually exclusive with the byte-body fields below. |
| `source` | [`JdSource`](#jdsource) | string (enum name) | `enum: defined_only: true not_in: 0` | Where the text came from — the frontend sets this so the backend knows what to record. |
| `roleHint` | `string` | string | `string: max_len: 200` | Optional role / title the member is considering Roger for. Free-form; shown in admin triage and passed as a hint to the requirement and résumé prompts. |
| `employerHint` | `string` | string | `string: max_len: 200` | Optional employer name (e.g. "Anthropic"). Same free-form triage aid and prompt hint as role_hint. |
| `contactEmail` | `string` | string | `string: max_len: 254` | Optional extra address for the finished-review email; the member's account email always receives it. Never surfaced publicly. |
| `applyUrl` | `string` | string | `string: max_len: 2048` | Optional link to apply for the position (http or https). Shown to Roger in the admin triage view; never surfaced publicly. |

**Response** — [`SubmitJdResponse`](#submitjdresponse)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `submissionId` | `string` | string |  | Server-issued id (numeric, stringified over the wire). |
| `status` | [`JdStatus`](#jdstatus) | string (enum name) |  | Current status — usually RECEIVED right at submit time. |
| `message` | `string` | string |  | Fixed human-readable acknowledgement text the /jd-upload page renders back to the caller so the copy stays server-controlled. |
| `resultToken` | `string` | string |  | Secret issued once per submission (hex). Present it on GetJdResult to receive the verdicts and the generated résumé. The submitting member's own session releases the same things without it, so a review can be reopened from /jd-upload/<id> later. |
| `quota` | [`JdQuota`](#jdquota) | object |  | What is left of the member's daily allowance after this submission, so the page can say so rather than let them discover the limit by hitting it. |

<details><summary>Example request body</summary>

```json
{
  "jdText": "string",
  "source": "JD_SOURCE_PASTE",
  "roleHint": "string",
  "employerHint": "string",
  "contactEmail": "string",
  "applyUrl": "string"
}
```

</details>

### JdService.GetJdResult

`POST /api/career.v1.JdService/GetJdResult` · **Auth:** Member · **Rate limit:** default/min

Returns the current state of a submission (received / scoring /
below-threshold / generating / ready / failed) with progress, the
score and fit category once known, and, for the submitting member
or a caller holding the result token, the requirement verdicts plus
the résumé and its PDF link when status is `ready`.

**Request** — [`GetJdResultRequest`](#getjdresultrequest)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `submissionId` | `string` | string | `string: min_len: 1 max_len: 32` | ID from SubmitJdResponse. |
| `resultToken` | `string` | string | `string: max_len: 64` | Token from SubmitJdResponse; optional. Gates the verdicts and the résumé body unless the caller is the submitting member. |

**Response** — [`GetJdResultResponse`](#getjdresultresponse)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `status` | [`JdStatus`](#jdstatus) | string (enum name) |  | Current status. |
| `matchScore` | `double` | number |  | _(oneof `_match_score`)_ Match score in [0, 1] once known; unset before scoring runs and after a failure. |
| `generatedResumeUrl` | `string` | string |  | Download path of the locked résumé PDF, with the result token appended, when status is READY and the caller may see the résumé; empty otherwise. |
| `errorMessage` | `string` | string |  | Human-readable error text when status is FAILED; empty otherwise. |
| `createdAt` | `Timestamp` | string (RFC 3339, UTC) |  | When the submission was first accepted. |
| `completedAt` | `Timestamp` | string (RFC 3339, UTC) |  | When the terminal state (ready / below_threshold / failed) was reached. Unset while the pipeline is still running. |
| `resumeMarkdown` | `string` | string |  | Generated résumé in markdown, only when status is READY and the caller is the submitting member or carried the result_token. |
| `verdicts` | [`RequirementVerdict`](#requirementverdict)[] | array of object |  | Requirement-by-requirement verdicts behind the score, released to the submitting member (or with the result_token) whatever the outcome, so a below-threshold result shows what was and was not evidenced instead of a bare number (the opposite of an ATS musts-and-misses filter). |
| `metCount` | `int32` | number |  | Number of requirements judged met. |
| `partialCount` | `int32` | number |  | Number judged partially met. |
| `unmetCount` | `int32` | number |  | Number judged not evidenced. |
| `matchThreshold` | `double` | number |  | The résumé gate in force: the "strong" fit band (owner-editable; JD_MATCH_THRESHOLD only seeds it the first time). |
| `progressPct` | `int32` | number |  | Pipeline progress, 0 to 100, while the submission is live; 100 once it has finished. |
| `progressStage` | `string` | string |  | Short human-readable stage ("judging requirement 4 of 12"). |
| `fitCategory` | `string` | string |  | Fit category derived from the score once known: very_strong, strong, possible, weak, very_weak; empty before scoring. |
| `matchRecordRunId` | `string` | string |  | The run whose match record HiringService.GetMatchRecord returns for this submission: set when the newest run has a record with judgments and the caller is the submitting member or an admin, so a client knows to show the record in place of the verdict list. Empty for a posting last scored before the hiring tables began. |

<details><summary>Example request body</summary>

```json
{
  "submissionId": "string",
  "resultToken": "string"
}
```

</details>

### JdService.ListMySubmissions

`POST /api/career.v1.JdService/ListMySubmissions` · **Auth:** Member · **Rate limit:** default/min

Lists the signed-in member's own submissions, newest first, so a
review can be reopened after the tab that submitted it is gone.

**Request** — [`ListMySubmissionsRequest`](#listmysubmissionsrequest)

_No fields; send `{}`._

**Response** — [`ListMySubmissionsResponse`](#listmysubmissionsresponse)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `submissions` | [`MySubmission`](#mysubmission)[] | array of object |  | Up to 100 rows. |

<details><summary>Example request body</summary>

```json
{}
```

</details>

### JdService.GetJdReviewConfig

`POST /api/career.v1.JdService/GetJdReviewConfig` · **Auth:** Member · **Rate limit:** default/min

Returns the fit bands in force (the gate is the "strong" edge), so
the JD pages quote the numbers the pipeline actually uses.

**Request** — [`GetJdReviewConfigRequest`](#getjdreviewconfigrequest)

_No fields; send `{}`._

**Response** — [`GetJdReviewConfigResponse`](#getjdreviewconfigresponse)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `bands` | [`JdFitBands`](#jdfitbands) | object |  | Current bands. |
| `quota` | [`JdQuota`](#jdquota) | object |  | The signed-in member's allowance as it stands now, so the upload page can state the limit before anyone spends it. |

<details><summary>Example request body</summary>

```json
{}
```

</details>

## MeetingService

Meeting scheduling, members only: a signed-in session is required to
see availability or to book, and the booking member is recorded on
the row.

| Method | Path | Auth | Rate limit /min | Request → Response | Summary |
|---|---|---|---|---|---|
| [`GetMeetingOptions`](#meetingservice-getmeetingoptions) | `/api/career.v1.MeetingService/GetMeetingOptions` | Member | default | `GetMeetingOptionsRequest` → `GetMeetingOptionsResponse` | Returns what the member is allowed to choose before they choose it: the meeting lengths on offer, the zone every time is quoted in, and how far ahead the calendar runs. |
| [`GetAvailability`](#meetingservice-getavailability) | `/api/career.v1.MeetingService/GetAvailability` | Member | default | `GetAvailabilityRequest` → `GetAvailabilityResponse` | Returns the start times a member may book for one meeting length. |
| [`BookMeeting`](#meetingservice-bookmeeting) | `/api/career.v1.MeetingService/BookMeeting` | Member | default | `BookMeetingRequest` → `BookMeetingResponse` | Books one slot. |
| [`ListMyMeetings`](#meetingservice-listmymeetings) | `/api/career.v1.MeetingService/ListMyMeetings` | Member | default | `ListMyMeetingsRequest` → `ListMyMeetingsResponse` | Lists the calling member's own meetings, upcoming first, so a booking can be found again after the tab that made it is gone. |
| [`CancelMeeting`](#meetingservice-cancelmeeting) | `/api/career.v1.MeetingService/CancelMeeting` | Member | default | `CancelMeetingRequest` → `CancelMeetingResponse` | Cancels the caller's own meeting and frees the time. |

### MeetingService.GetMeetingOptions

`POST /api/career.v1.MeetingService/GetMeetingOptions` · **Auth:** Member · **Rate limit:** default/min

Returns what the member is allowed to choose before they choose it:
the meeting lengths on offer, the zone every time is quoted in, and
how far ahead the calendar runs. Fetched once when the page opens
so the form is built from the owner's live settings rather than
from constants compiled into the frontend.

**Request** — [`GetMeetingOptionsRequest`](#getmeetingoptionsrequest)

_No fields; send `{}`._

**Response** — [`GetMeetingOptionsResponse`](#getmeetingoptionsresponse)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `durationMinutes` | `int32`[] | array of number |  | Meeting lengths on offer, in minutes, shortest first. The owner offers 15, 30 and 45; the length is the member's decision because only they know whether they need a question answered or a real conversation. |
| `zone` | `string` | string |  | IANA zone name every time in this API is rendered in, for example "America/New_York". Never an offset: an offset is correct for half the year. Show it beside the times rather than converting. |
| `zoneLabel` | `string` | string |  | Human label for the zone to print next to a time, for example "Eastern time". Sent by the server so the wording is the owner's and not the frontend's guess from the IANA name. |
| `horizonDays` | `int32` | number |  | How many days ahead the calendar is offered. |
| `leadHours` | `int32` | number |  | How far ahead the earliest bookable slot sits, in hours, so the page can say why today is not on offer. |
| `hoursSummary` | `string` | string |  | Plain-language summary of the owner's stated hours, for example "Tuesday to Thursday, mornings and early afternoons". Rendered rather than derived, so a member reads intent instead of a grid. |
| `available` | `bool` | boolean |  | False when the calendar is not connected or is unreachable, in which case no slots can be offered and the page should say so rather than show an empty calendar that reads as "never free". |
| `unavailableReason` | `string` | string |  | Why booking is unavailable, for the member, when available is false. Empty otherwise. |

<details><summary>Example request body</summary>

```json
{}
```

</details>

### MeetingService.GetAvailability

`POST /api/career.v1.MeetingService/GetAvailability` · **Auth:** Member · **Rate limit:** default/min

Returns the start times a member may book for one meeting length.
Computed per length rather than once, because a 45-minute meeting
has fewer places to go than a 15-minute one and offering a start
that cannot fit is worse than offering nothing.

**Request** — [`GetAvailabilityRequest`](#getavailabilityrequest)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `durationMinutes` | `int32` | number | `int32: gt: 0` | Meeting length in minutes. Must be one of the lengths returned by GetMeetingOptions; a length nobody offered is a bad request rather than something to round to the nearest. |
| `from` | `Timestamp` | string (RFC 3339, UTC) |  | Start of the range to search, inclusive. Defaults to now when unset. Clamped to the lead time regardless of what is sent. |
| `to` | `Timestamp` | string (RFC 3339, UTC) |  | End of the range, exclusive. Defaults to the horizon when unset, and is clamped to it, so a caller cannot ask about next year. |

**Response** — [`GetAvailabilityResponse`](#getavailabilityresponse)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `slots` | [`MeetingSlot`](#meetingslot)[] | array of object |  | Offered start times, in order. Empty means nothing is free in the range, which is a normal answer and not an error. |
| `zone` | `string` | string |  | IANA zone the slots should be rendered in, repeated here so a response is self-describing without the options call. |
| `available` | `bool` | boolean |  | False when the calendar could not be read. Distinguishes "nothing is free" from "we do not know", which must not look the same. |
| `unavailableReason` | `string` | string |  | Why availability could not be computed, when available is false. |

<details><summary>Example request body</summary>

```json
{
  "durationMinutes": 0,
  "from": "2026-09-18T12:00:00Z",
  "to": "2026-09-18T12:00:00Z"
}
```

</details>

### MeetingService.BookMeeting

`POST /api/career.v1.MeetingService/BookMeeting` · **Auth:** Member · **Rate limit:** default/min

Books one slot. Re-reads the calendar for the claimed interval
first, because the list the member saw is stale by the time they
submit, and returns ALREADY_EXISTS if the time went while they were
deciding. Never partially succeeds: a claim whose calendar event
cannot be created is released.

**Request** — [`BookMeetingRequest`](#bookmeetingrequest)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `start` | `Timestamp` | string (RFC 3339, UTC) | `required: true` | The chosen start, exactly as returned by GetAvailability. The server re-checks it: this is a claim, not an instruction. |
| `durationMinutes` | `int32` | number | `int32: gt: 0` | Meeting length in minutes; must be one of the offered lengths. |
| `topic` | `string` | string | `string: max_len: 500` | What the member wants to discuss, in their words. Shown to the owner on the calendar entry so he arrives knowing the subject. |
| `contactPreference` | `string` | string | `string: max_len: 200` | How the member would like to meet, in their words, for example a phone number or "your call, send a link". Optional. |
| `meetingType` | [`MeetingType`](#meetingtype) | string (enum name) |  | Video or phone. Required on new bookings. |
| `videoProvider` | [`VideoProvider`](#videoprovider) | string (enum name) |  | Which service, when meeting_type is video. Rejected otherwise. |
| `phoneNumber` | `string` | string | `string: max_len: 32` | The number the member will call FROM, when meeting_type is phone. Country code, a space, then the ten-digit number, for example "+1 5135551234". May be left empty to say the number is in the comments instead, which is the escape hatch for anyone whose number does not fit that shape. |

**Response** — [`BookMeetingResponse`](#bookmeetingresponse)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `meeting` | [`Meeting`](#meeting) | object |  | The meeting as booked. |

<details><summary>Example request body</summary>

```json
{
  "start": "2026-09-18T12:00:00Z",
  "durationMinutes": 0,
  "topic": "string",
  "contactPreference": "string",
  "meetingType": "MEETING_TYPE_VIDEO",
  "videoProvider": "VIDEO_PROVIDER_GOOGLE_MEET",
  "phoneNumber": "string"
}
```

</details>

### MeetingService.ListMyMeetings

`POST /api/career.v1.MeetingService/ListMyMeetings` · **Auth:** Member · **Rate limit:** default/min

Lists the calling member's own meetings, upcoming first, so a
booking can be found again after the tab that made it is gone.

**Request** — [`ListMyMeetingsRequest`](#listmymeetingsrequest)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `includePast` | `bool` | boolean |  | Include meetings that have already happened or been cancelled. False returns only what is still ahead. |

**Response** — [`ListMyMeetingsResponse`](#listmymeetingsresponse)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `meetings` | [`Meeting`](#meeting)[] | array of object |  | Meetings, soonest first. |

<details><summary>Example request body</summary>

```json
{
  "includePast": true
}
```

</details>

### MeetingService.CancelMeeting

`POST /api/career.v1.MeetingService/CancelMeeting` · **Auth:** Member · **Rate limit:** default/min

Cancels the caller's own meeting and frees the time. Cancelling
something already cancelled succeeds, so a double click or a stale
tab is not an error the member has to understand.

**Request** — [`CancelMeetingRequest`](#cancelmeetingrequest)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `id` | `int64` | string (decimal) | `int64: gt: 0` | Which meeting to cancel. Must belong to the calling member. |

**Response** — [`CancelMeetingResponse`](#cancelmeetingresponse)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `meeting` | [`Meeting`](#meeting) | object |  | The meeting, with cancelled_at set. |

<details><summary>Example request body</summary>

```json
{
  "id": "0"
}
```

</details>

## ChatService

Conversations with the assistant.

| Method | Path | Auth | Rate limit /min | Request → Response | Summary |
|---|---|---|---|---|---|
| [`CreateConversation`](#chatservice-createconversation) | `/api/career.v1.ChatService/CreateConversation` | Member | default | `CreateConversationRequest` → `CreateConversationResponse` | Starts a conversation. |
| [`ListConversations`](#chatservice-listconversations) | `/api/career.v1.ChatService/ListConversations` | Member | default | `ListConversationsRequest` → `ListConversationsResponse` | Lists the member's conversations, most recent first. |
| [`GetConversation`](#chatservice-getconversation) | `/api/career.v1.ChatService/GetConversation` | Member | default | `GetConversationRequest` → `GetConversationResponse` | Returns a conversation with all of its messages. |
| [`SendMessage`](#chatservice-sendmessage) | `/api/career.v1.ChatService/SendMessage` | Member | default | `SendMessageRequest` → `SendMessageResponse` (server-streaming) | Sends a member message and streams the assistant's reply: a `start` event, then `delta` events with text as it is generated, then `citations`, `usage`, and a final `done` carrying the complete message. |
| [`DeleteConversation`](#chatservice-deleteconversation) | `/api/career.v1.ChatService/DeleteConversation` | Member | default | `DeleteConversationRequest` → `DeleteConversationResponse` | Deletes a conversation. |
| [`RateMessage`](#chatservice-ratemessage) | `/api/career.v1.ChatService/RateMessage` | Member | default | `RateMessageRequest` → `RateMessageResponse` | Rates an assistant message up or down with an optional comment. |
| [`Escalate`](#chatservice-escalate) | `/api/career.v1.ChatService/Escalate` | Member | default | `EscalateRequest` → `EscalateResponse` | Sends a question, with the conversation context, to the owner. |
| [`GetSuggestions`](#chatservice-getsuggestions) | `/api/career.v1.ChatService/GetSuggestions` | Member | default | `GetSuggestionsRequest` → `GetSuggestionsResponse` | Returns suggested questions for the current page and the member's tracks (at least three). |
| [`GetQuota`](#chatservice-getquota) | `/api/career.v1.ChatService/GetQuota` | Member | default | `GetQuotaRequest` → `GetQuotaResponse` | Returns the member's remaining allowance and the global budget mode so the panel can show limits before they are hit. |
| [`ListAdminQueries`](#chatservice-listadminqueries) | `/api/career.v1.ChatService/ListAdminQueries` | Admin | default | `ListAdminQueriesRequest` → `ListAdminQueriesResponse` | Lists the database queries an admin may run from the assistant, for the dropdown. |
| [`RunAdminQuery`](#chatservice-runadminquery) | `/api/career.v1.ChatService/RunAdminQuery` | Admin | default | `RunAdminQueryRequest` → `RunAdminQueryResponse` | Runs one named query and returns its result. |

### ChatService.CreateConversation

`POST /api/career.v1.ChatService/CreateConversation` · **Auth:** Member · **Rate limit:** default/min

Starts a conversation. The first assistant message is the AI disclosure
(FSD §15.C) and is included in the response so the panel can render it
without a round trip.

**Request** — [`CreateConversationRequest`](#createconversationrequest)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `contextContentId` | `string` | string | `string: max_len: 128` | Content item the panel was opened from, used for suggestions and retrieval bias; optional. |

**Response** — [`CreateConversationResponse`](#createconversationresponse)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `conversation` | [`Conversation`](#conversation) | object |  | The conversation. |
| `disclosure` | [`Message`](#message) | object |  | The disclosure message (role ASSISTANT). |

<details><summary>Example request body</summary>

```json
{
  "contextContentId": "string"
}
```

</details>

### ChatService.ListConversations

`POST /api/career.v1.ChatService/ListConversations` · **Auth:** Member · **Rate limit:** default/min

Lists the member's conversations, most recent first.

**Request** — [`ListConversationsRequest`](#listconversationsrequest)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `page` | [`PageRequest`](#pagerequest) | object |  | Pagination. |

**Response** — [`ListConversationsResponse`](#listconversationsresponse)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `conversations` | [`Conversation`](#conversation)[] | array of object |  | Conversations, most recent first. |
| `page` | [`PageResponse`](#pageresponse) | object |  | Pagination. |

<details><summary>Example request body</summary>

```json
{
  "page": {
    "pageSize": 0,
    "pageToken": "string"
  }
}
```

</details>

### ChatService.GetConversation

`POST /api/career.v1.ChatService/GetConversation` · **Auth:** Member · **Rate limit:** default/min

Returns a conversation with all of its messages.

**Request** — [`GetConversationRequest`](#getconversationrequest)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `conversationId` | `string` | string | `string: min_len: 1 max_len: 64` | Conversation ID. |

**Response** — [`GetConversationResponse`](#getconversationresponse)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `conversation` | [`Conversation`](#conversation) | object |  | The conversation. |
| `messages` | [`Message`](#message)[] | array of object |  | Messages in chronological order. |

<details><summary>Example request body</summary>

```json
{
  "conversationId": "string"
}
```

</details>

### ChatService.SendMessage

`POST /api/career.v1.ChatService/SendMessage` · **Auth:** Member · **Rate limit:** default/min · **Server-streaming**

Sends a member message and streams the assistant's reply: a `start`
event, then `delta` events with text as it is generated, then
`citations`, `usage`, and a final `done` carrying the complete message.
Quota and budget checks happen before the first event; when exceeded the
call fails with `resource_exhausted` and no message is stored.

**Request** — [`SendMessageRequest`](#sendmessagerequest)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `conversationId` | `string` | string | `string: min_len: 1 max_len: 64` | Conversation to append to. |
| `text` | `string` | string | `string: min_len: 1 max_len: 4000` | The question or message text. |
| `contextContentId` | `string` | string | `string: max_len: 128` | Content item currently on screen, used to bias retrieval; optional. |

**Response (one event per stream message)** — [`SendMessageResponse`](#sendmessageresponse)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `start` | [`SendMessageResponse.Start`](#sendmessageresponsestart) | object |  | _(oneof `event`)_ First event: identifiers for the stored member message and the assistant message being generated. |
| `delta` | [`SendMessageResponse.Delta`](#sendmessageresponsedelta) | object |  | _(oneof `event`)_ A fragment of assistant text, in order; concatenate to build the reply. |
| `citations` | [`SendMessageResponse.Citations`](#sendmessageresponsecitations) | object |  | _(oneof `event`)_ Sources for the reply; sent once, after the text. |
| `usage` | [`Usage`](#usage) | object |  | _(oneof `event`)_ Usage and remaining allowance; sent once. |
| `done` | [`SendMessageResponse.Done`](#sendmessageresponsedone) | object |  | _(oneof `event`)_ Final event: the complete assistant message as stored. |

<details><summary>Example request body</summary>

```json
{
  "conversationId": "string",
  "text": "string",
  "contextContentId": "string"
}
```

</details>

### ChatService.DeleteConversation

`POST /api/career.v1.ChatService/DeleteConversation` · **Auth:** Member · **Rate limit:** default/min

Deletes a conversation. It disappears immediately for the member and is
hard-deleted within 30 days.

**Request** — [`DeleteConversationRequest`](#deleteconversationrequest)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `conversationId` | `string` | string | `string: min_len: 1 max_len: 64` | Conversation ID. |

**Response** — [`DeleteConversationResponse`](#deleteconversationresponse)

_No fields; send `{}`._

<details><summary>Example request body</summary>

```json
{
  "conversationId": "string"
}
```

</details>

### ChatService.RateMessage

`POST /api/career.v1.ChatService/RateMessage` · **Auth:** Member · **Rate limit:** default/min

Rates an assistant message up or down with an optional comment.

**Request** — [`RateMessageRequest`](#ratemessagerequest)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `messageId` | `string` | string | `string: min_len: 1 max_len: 64` | Assistant message ID. |
| `rating` | [`Rating`](#rating) | string (enum name) | `enum: defined_only: true` | The rating; UNSPECIFIED clears a previous rating. |
| `comment` | `string` | string | `string: max_len: 1000` | Optional comment (≤ 1,000 characters). |

**Response** — [`RateMessageResponse`](#ratemessageresponse)

_No fields; send `{}`._

<details><summary>Example request body</summary>

```json
{
  "messageId": "string",
  "rating": "RATING_UP",
  "comment": "string"
}
```

</details>

### ChatService.Escalate

`POST /api/career.v1.ChatService/Escalate` · **Auth:** Member · **Rate limit:** default/min

Sends a question, with the conversation context, to the owner. The owner
replies inside the conversation (as a message with role OWNER) and the
member is notified by email.

**Request** — [`EscalateRequest`](#escalaterequest)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `conversationId` | `string` | string | `string: min_len: 1 max_len: 64` | Conversation to escalate. |
| `question` | `string` | string | `string: max_len: 4000` | The question for the owner; defaults to the last member message when empty. |
| `messageId` | `string` | string | `string: max_len: 64` | Assistant message that prompted the escalation, when any. |

**Response** — [`EscalateResponse`](#escalateresponse)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `escalation` | [`Escalation`](#escalation) | object |  | The escalation. |

<details><summary>Example request body</summary>

```json
{
  "conversationId": "string",
  "question": "string",
  "messageId": "string"
}
```

</details>

### ChatService.GetSuggestions

`POST /api/career.v1.ChatService/GetSuggestions` · **Auth:** Member · **Rate limit:** default/min

Returns suggested questions for the current page and the member's
tracks (at least three).

**Request** — [`GetSuggestionsRequest`](#getsuggestionsrequest)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `path` | `string` | string | `string: max_len: 256` | Site path of the current page, e.g. `/projects/mdemg`; optional. |
| `contentId` | `string` | string | `string: max_len: 128` | Content item on screen, when any; optional. |

**Response** — [`GetSuggestionsResponse`](#getsuggestionsresponse)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `questions` | `string`[] | array of string |  | Questions, most specific first (at least three). |

<details><summary>Example request body</summary>

```json
{
  "path": "string",
  "contentId": "string"
}
```

</details>

### ChatService.GetQuota

`POST /api/career.v1.ChatService/GetQuota` · **Auth:** Member · **Rate limit:** default/min

Returns the member's remaining allowance and the global budget mode so
the panel can show limits before they are hit.

**Request** — [`GetQuotaRequest`](#getquotarequest)

_No fields; send `{}`._

**Response** — [`GetQuotaResponse`](#getquotaresponse)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `dailyLimit` | `int32` | number |  | Daily message limit. |
| `usedToday` | `int32` | number |  | Messages used today. |
| `conversationLimit` | `int32` | number |  | Per-conversation message limit. |
| `budgetMode` | [`GetQuotaResponse.BudgetMode`](#getquotaresponsebudgetmode) | string (enum name) |  | Global budget mode. |

<details><summary>Example request body</summary>

```json
{}
```

</details>

### ChatService.ListAdminQueries

`POST /api/career.v1.ChatService/ListAdminQueries` · **Auth:** Admin · **Rate limit:** default/min

Lists the database queries an admin may run from the assistant, for
the dropdown. Names and descriptions only; the SQL never leaves the
server.

**Request** — [`ListAdminQueriesRequest`](#listadminqueriesrequest)

_No fields; send `{}`._

**Response** — [`ListAdminQueriesResponse`](#listadminqueriesresponse)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `queries` | [`AdminQuery`](#adminquery)[] | array of object |  | Offered queries, in display order. |

<details><summary>Example request body</summary>

```json
{}
```

</details>

### ChatService.RunAdminQuery

`POST /api/career.v1.ChatService/RunAdminQuery` · **Auth:** Admin · **Rate limit:** default/min

Runs one named query and returns its result.

The id selects a fixed statement and is never interpolated into
one, so there is nothing to inject into and an unknown id is simply
refused. Results are counts, never rows about a person.

**Request** — [`RunAdminQueryRequest`](#runadminqueryrequest)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `id` | `string` | string | `string: min_len: 1 max_len: 64` | Id from ListAdminQueries. Anything else is refused. |

**Response** — [`RunAdminQueryResponse`](#runadminqueryresponse)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `query` | [`AdminQuery`](#adminquery) | object |  | The query that ran, echoed so the surface can label the result. |
| `result` | `string` | string |  | A one-line summary of the table below. Deprecated. This was the whole result before it became rows and columns, and it is kept because the breaking-change rules here are FILE, the strictest set, which forbids removing a field even when its number is reserved. That is the right default: a client built against the old contract keeps working rather than silently reading nothing. Still populated rather than emptied, for the same reason. One row becomes its cells joined; several become a count. |
| `ranAt` | `Timestamp` | string (RFC 3339, UTC) |  | When it ran. |
| `columns` | `string`[] | array of string |  | Column headers, taken from the statement itself so a query and its header cannot drift apart. |
| `rows` | [`AdminQueryRow`](#adminqueryrow)[] | array of object |  | Rows, capped server side. Every query here aggregates, so a long result means a GROUP BY went wider than expected. |

<details><summary>Example request body</summary>

```json
{
  "id": "string"
}
```

</details>

## ActivityService

Batched, fire-and-forget activity reporting.

| Method | Path | Auth | Rate limit /min | Request → Response | Summary |
|---|---|---|---|---|---|
| [`RecordEvents`](#activityservice-recordevents) | `/api/career.v1.ActivityService/RecordEvents` | Member | default | `RecordEventsRequest` → `RecordEventsResponse` | Records a batch of events. |

### ActivityService.RecordEvents

`POST /api/career.v1.ActivityService/RecordEvents` · **Auth:** Member · **Rate limit:** default/min

Records a batch of events. Duplicate `client_event_id`s are ignored, so
clients may retry a failed batch safely. Failures never affect page
rendering; clients should send with `keepalive` on page hide.

**Request** — [`RecordEventsRequest`](#recordeventsrequest)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `events` | [`ActivityEvent`](#activityevent)[] | array of object | `repeated: min_items: 1 max_items: 50` | Events, 1–50 per batch. |

**Response** — [`RecordEventsResponse`](#recordeventsresponse)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `accepted` | `int32` | number |  | Events accepted (new). |
| `duplicates` | `int32` | number |  | Events ignored as duplicates. |

<details><summary>Example request body</summary>

```json
{
  "events": [
    {
      "kind": "KIND_VIEW",
      "contentId": "string",
      "occurredAt": "2026-09-18T12:00:00Z",
      "dwellMs": 0,
      "query": "string",
      "conversationId": "string",
      "variant": "string",
      "clientEventId": "string",
      "content": {
        "id": "string",
        "slug": "string",
        "type": "CONTENT_TYPE_ROLE",
        "title": "string",
        "summary": "string",
        "published": "2026-09-18T12:00:00Z",
        "updated": "2026-09-18T12:00:00Z",
        "tags": [
          "string"
        ],
        "tracks": [
          {}
        ],
        "relevance": 0.5,
        "reason": "string",
        "isNew": true,
        "viewed": true,
        "saved": true,
        "path": "string"
      }
    }
  ]
}
```

</details>

## EventService

Accepts browser-minted events. Public so the landing funnel is
visible before sign-in; the api attaches identity (session member,
anonymous id cookie), the client address hash and the device class
itself and never trusts those from the client.

| Method | Path | Auth | Rate limit /min | Request → Response | Summary |
|---|---|---|---|---|---|
| [`Record`](#eventservice-record) | `/api/career.v1.EventService/Record` | Public | default | `RecordRequest` → `RecordResponse` | Records up to 50 events. |

### EventService.Record

`POST /api/career.v1.EventService/Record` · **Auth:** Public · **Rate limit:** default/min

Records up to 50 events. Unknown names and oversized props are
dropped, never errors; the response says how many were stored.

**Request** — [`RecordRequest`](#recordrequest)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `events` | [`BrowserEvent`](#browserevent)[] | array of object | `repeated: min_items: 1 max_items: 50` | Up to 50 events. |

**Response** — [`RecordResponse`](#recordresponse)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `accepted` | `int32` | number |  | Events stored (duplicates and rejected events are not counted). |

<details><summary>Example request body</summary>

```json
{
  "events": [
    {
      "eventId": "string",
      "name": "string",
      "clientTsMs": "0",
      "path": "string",
      "referrer": "string",
      "uiMode": "string",
      "propsJson": "string"
    }
  ]
}
```

</details>

## AdminService

Owner console.

| Method | Path | Auth | Rate limit /min | Request → Response | Summary |
|---|---|---|---|---|---|
| [`ListMembers`](#adminservice-listmembers) | `/api/career.v1.AdminService/ListMembers` | Admin | default | `ListMembersRequest` → `ListMembersResponse` | Lists members with search, filters, and pagination. |
| [`ResendNotification`](#adminservice-resendnotification) | `/api/career.v1.AdminService/ResendNotification` | Admin | default | `ResendNotificationRequest` → `ResendNotificationResponse` | Re-sends the approval or decline email to a member and returns the audited attempt so the console can show the provider's verdict inline. |
| [`GetMember`](#adminservice-getmember) | `/api/career.v1.AdminService/GetMember` | Admin | default | `GetMemberRequest` → `GetMemberResponse` | Returns one member with recent activity, conversations, admin notes, and email delivery history. |
| [`AddMemberNote`](#adminservice-addmembernote) | `/api/career.v1.AdminService/AddMemberNote` | Admin | default | `AddMemberNoteRequest` → `AddMemberNoteResponse` | Adds a private admin note to a member. |
| [`SetMemberStatus`](#adminservice-setmemberstatus) | `/api/career.v1.AdminService/SetMemberStatus` | Admin | default | `SetMemberStatusRequest` → `SetMemberStatusResponse` | Approves or rejects a registration waiting in PENDING_APPROVAL (approval mode only), or disables/re-enables an account. |
| [`SetMemberPilotApproved`](#adminservice-setmemberpilotapproved) | `/api/career.v1.AdminService/SetMemberPilotApproved` | Admin | default | `SetMemberPilotApprovedRequest` → `SetMemberPilotApprovedResponse` | Sets or clears a member's pilot flag (FSD FR-PLT-01, FR-PLT-02). |
| [`DeleteMember`](#adminservice-deletemember) | `/api/career.v1.AdminService/DeleteMember` | Admin | default | `DeleteMemberRequest` → `DeleteMemberResponse` | Deletes an account outright (FSD FR-ADM-25): the user row and, through the cascades, its sessions, tokens and pilot sitting; rows that record history (decisions, audit, runs) keep a null where the member was. |
| [`CreateAgentPassword`](#adminservice-createagentpassword) | `/api/career.v1.AdminService/CreateAgentPassword` | Admin | default | `CreateAgentPasswordRequest` → `CreateAgentPasswordResponse` | Creates a one-time password for the agent account (FR-AUTH-20, FR-ADM-24). |
| [`ListAgentPasswords`](#adminservice-listagentpasswords) | `/api/career.v1.AdminService/ListAgentPasswords` | Admin | default | `ListAgentPasswordsRequest` → `ListAgentPasswordsResponse` | Lists recent agent passwords by state (hashes never leave the server) with the agent account's live session count. |
| [`RevokeAgentPassword`](#adminservice-revokeagentpassword) | `/api/career.v1.AdminService/RevokeAgentPassword` | Admin | default | `RevokeAgentPasswordRequest` → `RevokeAgentPasswordResponse` | Revokes a live agent password before it is used or expires. |
| [`RevokeAgentSessions`](#adminservice-revokeagentsessions) | `/api/career.v1.AdminService/RevokeAgentSessions` | Admin | default | `RevokeAgentSessionsRequest` → `RevokeAgentSessionsResponse` | Ends every live session of the agent account. |
| [`CreateServiceToken`](#adminservice-createservicetoken) | `/api/career.v1.AdminService/CreateServiceToken` | Admin | default | `CreateServiceTokenRequest` → `CreateServiceTokenResponse` | Creates a scoped service token for a program that reads the PM data API (FR-PMD-02, ADR 0034). |
| [`ListServiceTokens`](#adminservice-listservicetokens) | `/api/career.v1.AdminService/ListServiceTokens` | Admin | default | `ListServiceTokensRequest` → `ListServiceTokensResponse` | Lists every service token by state, with its scopes and its use. |
| [`RevokeServiceToken`](#adminservice-revokeservicetoken) | `/api/career.v1.AdminService/RevokeServiceToken` | Admin | default | `RevokeServiceTokenRequest` → `RevokeServiceTokenResponse` | Revokes a service token. |
| [`GetServiceTokenUsage`](#adminservice-getservicetokenusage) | `/api/career.v1.AdminService/GetServiceTokenUsage` | Admin | default | `GetServiceTokenUsageRequest` → `GetServiceTokenUsageResponse` | The last hundred calls one service token made, from the audit log. |
| [`GetReviewQueue`](#adminservice-getreviewqueue) | `/api/career.v1.AdminService/GetReviewQueue` | Admin | default | `GetReviewQueueRequest` → `GetReviewQueueResponse` | Lists items needing the owner's attention: negative feedback, "I don't know" answers, escalations, and out-of-scope refusals. |
| [`ResolveReviewItem`](#adminservice-resolvereviewitem) | `/api/career.v1.AdminService/ResolveReviewItem` | Admin | default | `ResolveReviewItemRequest` → `ResolveReviewItemResponse` | Resolves a review item, optionally recording that it was converted into a Q&A-bank entry (the entry itself is authored in `content/qa/`). |
| [`ReplyEscalation`](#adminservice-replyescalation) | `/api/career.v1.AdminService/ReplyEscalation` | Admin | default | `ReplyEscalationRequest` → `ReplyEscalationResponse` | Replies to an escalation. |
| [`GetMemberConversation`](#adminservice-getmemberconversation) | `/api/career.v1.AdminService/GetMemberConversation` | Admin | default | `GetMemberConversationRequest` → `GetMemberConversationResponse` | Returns any member's conversation with messages, sources, and persona versions (read-only). |
| [`GetCorpusStatus`](#adminservice-getcorpusstatus) | `/api/career.v1.AdminService/GetCorpusStatus` | Admin | default | `GetCorpusStatusRequest` → `GetCorpusStatusResponse` | Returns corpus statistics: documents, chunks, Q&A entries, last ingest, embedding model, and persona version. |
| [`TestRetrieval`](#adminservice-testretrieval) | `/api/career.v1.AdminService/TestRetrieval` | Admin | default | `TestRetrievalRequest` → `TestRetrievalResponse` | Runs retrieval for a question and returns the chunks the assistant would see, with scores ("what would the assistant retrieve?"). |
| [`RunJob`](#adminservice-runjob) | `/api/career.v1.AdminService/RunJob` | Admin | default | `RunJobRequest` → `RunJobResponse` | Starts a background job inside the api (corpus reindex of the public or private mount, embed sweep) and returns its id at once; the console polls GetJob for progress. |
| [`GetJob`](#adminservice-getjob) | `/api/career.v1.AdminService/GetJob` | Admin | default | `GetJobRequest` → `GetJobResponse` | Returns the status and progress of a job started by RunJob. |
| [`GetPersona`](#adminservice-getpersona) | `/api/career.v1.AdminService/GetPersona` | Admin | default | `GetPersonaRequest` → `GetPersonaResponse` | Returns the active persona version and its history. |
| [`GetAnalytics`](#adminservice-getanalytics) | `/api/career.v1.AdminService/GetAnalytics` | Admin | default | `GetAnalyticsRequest` → `GetAnalyticsResponse` | Returns aggregate analytics for a date range. |
| [`GetAudit`](#adminservice-getaudit) | `/api/career.v1.AdminService/GetAudit` | Admin | default | `GetAuditRequest` → `GetAuditResponse` | Lists audit-log entries. |
| [`ListContactMessages`](#adminservice-listcontactmessages) | `/api/career.v1.AdminService/ListContactMessages` | Admin | default | `ListContactMessagesRequest` → `ListContactMessagesResponse` | Lists messages sent via the public contact form (FR-ADM-14). |
| [`ResolveContactMessage`](#adminservice-resolvecontactmessage) | `/api/career.v1.AdminService/ResolveContactMessage` | Admin | default | `ResolveContactMessageRequest` → `ResolveContactMessageResponse` | Marks a contact message as resolved (or re-opens it). |
| [`ApproveRegistration`](#adminservice-approveregistration) | `/api/career.v1.AdminService/ApproveRegistration` | Admin | default | `ApproveRegistrationRequest` → `ApproveRegistrationResponse` | Approves a pending registration from the admin console. |
| [`DeclineRegistration`](#adminservice-declineregistration) | `/api/career.v1.AdminService/DeclineRegistration` | Admin | default | `DeclineRegistrationRequest` → `DeclineRegistrationResponse` | Declines a pending registration from the admin console. |
| [`ExtendAccess`](#adminservice-extendaccess) | `/api/career.v1.AdminService/ExtendAccess` | Admin | default | `ExtendAccessRequest` → `ExtendAccessResponse` | Extends an active member's access period by a fixed duration (`extend_days`), or sets a specific new `expires_at`. |
| [`ListDbTables`](#adminservice-listdbtables) | `/api/career.v1.AdminService/ListDbTables` | Admin | default | `ListDbTablesRequest` → `ListDbTablesResponse` | Returns the public tables + columns of the API database, from information_schema. |
| [`RunDbQuery`](#adminservice-rundbquery) | `/api/career.v1.AdminService/RunDbQuery` | Admin | default | `RunDbQueryRequest` → `RunDbQueryResponse` | Runs a SQL query against the API database from the /admin/db console. |
| [`ListAccessGrants`](#adminservice-listaccessgrants) | `/api/career.v1.AdminService/ListAccessGrants` | Admin | default | `ListAccessGrantsRequest` → `ListAccessGrantsResponse` | Lists the access whitelist entries. |
| [`UpsertAccessGrant`](#adminservice-upsertaccessgrant) | `/api/career.v1.AdminService/UpsertAccessGrant` | Admin | default | `UpsertAccessGrantRequest` → `UpsertAccessGrantResponse` | Creates a new access whitelist entry or updates an existing one by email (email is the natural key). |
| [`DeleteAccessGrant`](#adminservice-deleteaccessgrant) | `/api/career.v1.AdminService/DeleteAccessGrant` | Admin | default | `DeleteAccessGrantRequest` → `DeleteAccessGrantResponse` | Removes a whitelist entry. |
| [`ListSavedQueries`](#adminservice-listsavedqueries) | `/api/career.v1.AdminService/ListSavedQueries` | Admin | default | `ListSavedQueriesRequest` → `ListSavedQueriesResponse` | Returns the calling admin's saved SQL statements from /admin/db. |
| [`UpsertSavedQuery`](#adminservice-upsertsavedquery) | `/api/career.v1.AdminService/UpsertSavedQuery` | Admin | default | `UpsertSavedQueryRequest` → `UpsertSavedQueryResponse` | Creates or updates a saved query for the caller. |
| [`DeleteSavedQuery`](#adminservice-deletesavedquery) | `/api/career.v1.AdminService/DeleteSavedQuery` | Admin | default | `DeleteSavedQueryRequest` → `DeleteSavedQueryResponse` | Removes one of the caller's saved queries by id. |
| [`ListMemberActivity`](#adminservice-listmemberactivity) | `/api/career.v1.AdminService/ListMemberActivity` | Admin | default | `ListMemberActivityRequest` → `ListMemberActivityResponse` | Returns one row per member with engagement aggregates (session count, total active time, ask-roger count, last event). |
| [`IngestCorpusText`](#adminservice-ingestcorpustext) | `/api/career.v1.AdminService/IngestCorpusText` | Admin | default | `IngestCorpusTextRequest` → `IngestCorpusTextResponse` | Ingests one text document into the Ask Roger corpus. |
| [`ListCorpusDocuments`](#adminservice-listcorpusdocuments) | `/api/career.v1.AdminService/ListCorpusDocuments` | Admin | default | `ListCorpusDocumentsRequest` → `ListCorpusDocumentsResponse` | Returns every document currently in the corpus with a per-row chunk count. |
| [`ReindexCorpus`](#adminservice-reindexcorpus) | `/api/career.v1.AdminService/ReindexCorpus` | Admin | default | `ReindexCorpusRequest` → `ReindexCorpusResponse` | Walks a corpus mount for markdown files and runs each through IngestCorpusText, so the corpus can be seeded from committed content instead of paste-by-paste. |
| [`SweepCorpusEmbeddings`](#adminservice-sweepcorpusembeddings) | `/api/career.v1.AdminService/SweepCorpusEmbeddings` | Admin | default | `SweepCorpusEmbeddingsRequest` → `SweepCorpusEmbeddingsResponse` | Re-embeds every chunk whose vector is missing or was produced by a different embedder than the sidecar's current one. |
| [`ListJdSubmissions`](#adminservice-listjdsubmissions) | `/api/career.v1.AdminService/ListJdSubmissions` | Admin | default | `ListJdSubmissionsRequest` → `ListJdSubmissionsResponse` | Returns every JD submission with score + status. |
| [`GetJdSubmission`](#adminservice-getjdsubmission) | `/api/career.v1.AdminService/GetJdSubmission` | Admin | default | `GetJdSubmissionRequest` → `GetJdSubmissionResponse` | Returns one JD submission in full: the JD text, both scores, the assessment derivation (requirements, evidence, verdicts) and the generated résumé when present. |
| [`RescoreJd`](#adminservice-rescorejd) | `/api/career.v1.AdminService/RescoreJd` | Admin | default | `RescoreJdRequest` → `RescoreJdResponse` | Re-runs the scoring pipeline (retrieval pre-score for diagnostics, per-requirement assessment, score in code, résumé and locked PDF when the fit is strong or better) for one submission in the background, e.g. |
| [`SetJdOutcome`](#adminservice-setjdoutcome) | `/api/career.v1.AdminService/SetJdOutcome` | Admin | default | `SetJdOutcomeRequest` → `SetJdOutcomeResponse` | Records what happened in the world after a review: applied, interview, offer, no response. |
| [`RecordJdFeedback`](#adminservice-recordjdfeedback) | `/api/career.v1.AdminService/RecordJdFeedback` | Admin | default | `RecordJdFeedbackRequest` → `RecordJdFeedbackResponse` | Records the owner's judgment of one run's output: whether the score was accurate, too generous or too harsh, and whether the résumé is sendable. |
| [`ListGoldenPostings`](#adminservice-listgoldenpostings) | `/api/career.v1.AdminService/ListGoldenPostings` | Admin | default | `ListGoldenPostingsRequest` → `ListGoldenPostingsResponse` | Lists the golden set: fixed postings with a stated expectation, re-scored to measure whether a prompt or model change helped. |
| [`UpsertGoldenPosting`](#adminservice-upsertgoldenposting) | `/api/career.v1.AdminService/UpsertGoldenPosting` | Admin | default | `UpsertGoldenPostingRequest` → `UpsertGoldenPostingResponse` | Adds or replaces a golden posting, keyed by name. |
| [`SetGoldenActive`](#adminservice-setgoldenactive) | `/api/career.v1.AdminService/SetGoldenActive` | Admin | default | `SetGoldenActiveRequest` → `SetGoldenActiveResponse` | Retires or restores a golden posting. |
| [`LabelGoldenPosting`](#adminservice-labelgoldenposting) | `/api/career.v1.AdminService/LabelGoldenPosting` | Admin | default | `LabelGoldenPostingRequest` → `LabelGoldenPostingResponse` | Records which side of the gate a posting belongs on. |
| [`ListEvalRuns`](#adminservice-listevalruns) | `/api/career.v1.AdminService/ListEvalRuns` | Admin | default | `ListEvalRunsRequest` → `ListEvalRunsResponse` | Lists evaluations, newest first, without their per-posting results. |
| [`GetEvalRun`](#adminservice-getevalrun) | `/api/career.v1.AdminService/GetEvalRun` | Admin | default | `GetEvalRunRequest` → `GetEvalRunResponse` | Returns one evaluation with every posting's result. |
| [`GetMetrics`](#adminservice-getmetrics) | `/api/career.v1.AdminService/GetMetrics` | Admin | default | `GetMetricsRequest` → `GetMetricsResponse` | Returns the state of the reviewer, read from the SQL views that define each metric once. |
| [`GetOpsStatus`](#adminservice-getopsstatus) | `/api/career.v1.AdminService/GetOpsStatus` | Admin | default | `GetOpsStatusRequest` → `GetOpsStatusResponse` | Returns what the box is doing right now: jobs the runner knows about, the submission pipeline, recent model activity and host load. |
| [`GetJobDetail`](#adminservice-getjobdetail) | `/api/career.v1.AdminService/GetJobDetail` | Admin | default | `GetJobDetailRequest` → `GetJobDetailResponse` | Returns one job with every progress report it made, for the detail view on /admin/ops. |
| [`GetGate`](#adminservice-getgate) | `/api/career.v1.AdminService/GetGate` | Admin | default | `GetGateRequest` → `GetGateResponse` | Returns the criteria as a gate: one row per criterion with pass, value, target and as_of, read from the views that define them. |
| [`ListDecisionLog`](#adminservice-listdecisionlog) | `/api/career.v1.AdminService/ListDecisionLog` | Admin | default | `ListDecisionLogRequest` → `ListDecisionLogResponse` | Lists logged reviewer decisions (per-requirement verdicts, gate outcomes) with the evidence each was made from, for the owner's human-in-the-loop review. |
| [`ReviewDecision`](#adminservice-reviewdecision) | `/api/career.v1.AdminService/ReviewDecision` | Admin | default | `ReviewDecisionRequest` → `ReviewDecisionResponse` | Records the owner's own verdict and note on one logged decision. |
| [`ExportDecisionLog`](#adminservice-exportdecisionlog) | `/api/career.v1.AdminService/ExportDecisionLog` | Admin | default | `ExportDecisionLogRequest` → `ExportDecisionLogResponse` | Exports decisions as JSON Lines for adapter training and evaluation; reviewed rows carry the human label. |
| [`GetJdFitBands`](#adminservice-getjdfitbands) | `/api/career.v1.AdminService/GetJdFitBands` | Admin | default | `GetJdFitBandsRequest` → `GetJdFitBandsResponse` | Reads the JD fit bands (the numbers that classify a review as very strong / strong / possible / weak / very weak; "strong" is the gate). |
| [`SetJdFitBands`](#adminservice-setjdfitbands) | `/api/career.v1.AdminService/SetJdFitBands` | Admin | default | `SetJdFitBandsRequest` → `SetJdFitBandsResponse` | Sets the JD fit bands (stored in app_settings; the api caches them for 15 s). |
| [`GetDecisionTestSettings`](#adminservice-getdecisiontestsettings) | `/api/career.v1.AdminService/GetDecisionTestSettings` | Admin | default | `GetDecisionTestSettingsRequest` → `GetDecisionTestSettingsResponse` | Reads the decision test's timings. |
| [`SetDecisionTestSettings`](#adminservice-setdecisiontestsettings) | `/api/career.v1.AdminService/SetDecisionTestSettings` | Admin | default | `SetDecisionTestSettingsRequest` → `SetDecisionTestSettingsResponse` | Sets the decision test's timings. |
| [`ListDecisionTestRuns`](#adminservice-listdecisiontestruns) | `/api/career.v1.AdminService/ListDecisionTestRuns` | Admin | default | `ListDecisionTestRunsRequest` → `ListDecisionTestRunsResponse` | Lists decision test runs, newest first. |
| [`GetDecisionTestRun`](#adminservice-getdecisiontestrun) | `/api/career.v1.AdminService/GetDecisionTestRun` | Admin | default | `GetDecisionTestRunRequest` → `GetDecisionTestRunResponse` | One run in full: every answer, every recall, and the block summary. |
| [`ExportDecisionTestData`](#adminservice-exportdecisiontestdata) | `/api/career.v1.AdminService/ExportDecisionTestData` | Admin | default | `ExportDecisionTestDataRequest` → `ExportDecisionTestDataResponse` | The curated dataset as CSV, one row per question presented. |
| [`GetDecisionTestAnalysis`](#adminservice-getdecisiontestanalysis) | `/api/career.v1.AdminService/GetDecisionTestAnalysis` | Admin | default | `GetDecisionTestAnalysisRequest` → `GetDecisionTestAnalysisResponse` | Reads the decision test's three analysis views. |
| [`ExportDecisionTestRun`](#adminservice-exportdecisiontestrun) | `/api/career.v1.AdminService/ExportDecisionTestRun` | Admin | default | `ExportDecisionTestRunRequest` → `ExportDecisionTestRunResponse` | Downloads one run's blocks and answers as two CSV files. |
| [`ReviewDecisionTestRun`](#adminservice-reviewdecisiontestrun) | `/api/career.v1.AdminService/ReviewDecisionTestRun` | Admin | default | `ReviewDecisionTestRunRequest` → `ReviewDecisionTestRunResponse` | Records the owner's judgement about a run, or about one block of one, and returns the run as it now reads. |
| [`DownloadDecisionTestReport`](#adminservice-downloaddecisiontestreport) | `/api/career.v1.AdminService/DownloadDecisionTestReport` | Admin | default | `DownloadDecisionTestReportRequest` → `DownloadDecisionTestReportResponse` | Downloads one copy of a run's results report as a PDF. |
| [`GenerateDecisionTestReport`](#adminservice-generatedecisiontestreport) | `/api/career.v1.AdminService/GenerateDecisionTestReport` | Admin | default | `GenerateDecisionTestReportRequest` → `GenerateDecisionTestReportResponse` | Builds a run's results report again, as a new version. |
| [`SendDecisionTestReport`](#adminservice-senddecisiontestreport) | `/api/career.v1.AdminService/SendDecisionTestReport` | Admin | default | `SendDecisionTestReportRequest` → `SendDecisionTestReportResponse` | Emails the participant the latest version of their report. |
| [`GetSchedulerSettings`](#adminservice-getschedulersettings) | `/api/career.v1.AdminService/GetSchedulerSettings` | Admin | default | `GetSchedulerSettingsRequest` → `GetSchedulerSettingsResponse` | Reads the meeting-scheduler settings: the weekly windows a member may book into, the lengths on offer, the clearance between meetings, and the zone all of it is quoted in. |
| [`SetSchedulerSettings`](#adminservice-setschedulersettings) | `/api/career.v1.AdminService/SetSchedulerSettings` | Admin | default | `SetSchedulerSettingsRequest` → `SetSchedulerSettingsResponse` | Replaces the meeting-scheduler settings (stored in app_settings; the api caches them for 15 s). |
| [`ListQaEntries`](#adminservice-listqaentries) | `/api/career.v1.AdminService/ListQaEntries` | Admin | default | `ListQaEntriesRequest` → `ListQaEntriesResponse` | Lists the Q&A bank: the owner's own answers, served verbatim by Ask Roger with no model involved. |
| [`CreateQaEntry`](#adminservice-createqaentry) | `/api/career.v1.AdminService/CreateQaEntry` | Admin | default | `CreateQaEntryRequest` → `CreateQaEntryResponse` | Writes a new bank entry along with its canonical phrasing. |
| [`UpdateQaEntry`](#adminservice-updateqaentry) | `/api/career.v1.AdminService/UpdateQaEntry` | Admin | default | `UpdateQaEntryRequest` → `UpdateQaEntryResponse` | Replaces an entry's editable fields. |
| [`SetQaEntryEnabled`](#adminservice-setqaentryenabled) | `/api/career.v1.AdminService/SetQaEntryEnabled` | Admin | default | `SetQaEntryEnabledRequest` → `SetQaEntryEnabledResponse` | Approves or withdraws an entry. |
| [`DeleteQaEntry`](#adminservice-deleteqaentry) | `/api/career.v1.AdminService/DeleteQaEntry` | Admin | default | `DeleteQaEntryRequest` → `DeleteQaEntryResponse` | Deletes an entry and its phrasings. |
| [`AddQaPhrasing`](#adminservice-addqaphrasing) | `/api/career.v1.AdminService/AddQaPhrasing` | Admin | default | `AddQaPhrasingRequest` → `AddQaPhrasingResponse` | Adds another way of asking an existing entry's question. |
| [`DeleteQaPhrasing`](#adminservice-deleteqaphrasing) | `/api/career.v1.AdminService/DeleteQaPhrasing` | Admin | default | `DeleteQaPhrasingRequest` → `DeleteQaPhrasingResponse` | Removes one variant phrasing. |
| [`GetCalendarConnectURL`](#adminservice-getcalendarconnecturl) | `/api/career.v1.AdminService/GetCalendarConnectURL` | Admin | default | `GetCalendarConnectURLRequest` → `GetCalendarConnectURLResponse` | Returns the Google consent URL the owner visits to connect his calendar, carrying a signed, short-lived state so the callback cannot be driven by anyone else. |
| [`ConnectCalendar`](#adminservice-connectcalendar) | `/api/career.v1.AdminService/ConnectCalendar` | Admin | default | `ConnectCalendarRequest` → `ConnectCalendarResponse` | Completes the handshake: exchanges the authorisation code for a refresh token and stores it encrypted at rest. |
| [`GetCalendarStatus`](#adminservice-getcalendarstatus) | `/api/career.v1.AdminService/GetCalendarStatus` | Admin | default | `GetCalendarStatusRequest` → `GetCalendarStatusResponse` | Reads the calendar connection: which account, when it was connected, and whether it is currently working. |
| [`DisconnectCalendar`](#adminservice-disconnectcalendar) | `/api/career.v1.AdminService/DisconnectCalendar` | Admin | default | `DisconnectCalendarRequest` → `DisconnectCalendarResponse` | Forgets the stored credential. |
| [`ListMeetings`](#adminservice-listmeetings) | `/api/career.v1.AdminService/ListMeetings` | Admin | default | `ListMeetingsRequest` → `ListMeetingsResponse` | Lists booked meetings, soonest first, so the owner can see what has been taken without opening Google. |
| [`CancelMeetingAsAdmin`](#adminservice-cancelmeetingasadmin) | `/api/career.v1.AdminService/CancelMeetingAsAdmin` | Admin | default | `CancelMeetingAsAdminRequest` → `CancelMeetingAsAdminResponse` | Cancels a meeting on the member's behalf and frees the slot. |
| [`GetJdSubmissionLimit`](#adminservice-getjdsubmissionlimit) | `/api/career.v1.AdminService/GetJdSubmissionLimit` | Admin | default | `GetJdSubmissionLimitRequest` → `GetJdSubmissionLimitResponse` | Reads how many postings one member may submit per rolling day. |
| [`SetJdSubmissionLimit`](#adminservice-setjdsubmissionlimit) | `/api/career.v1.AdminService/SetJdSubmissionLimit` | Admin | default | `SetJdSubmissionLimitRequest` → `SetJdSubmissionLimitResponse` | Sets how many postings one member may submit per rolling day (stored in app_settings; the api caches it for 15 s). |

### AdminService.ListMembers

`POST /api/career.v1.AdminService/ListMembers` · **Auth:** Admin · **Rate limit:** default/min

Lists members with search, filters, and pagination.

**Request** — [`ListMembersRequest`](#listmembersrequest)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `query` | `string` | string | `string: max_len: 200` | Case-insensitive match on name, email, or organization. |
| `status` | [`MemberStatus`](#memberstatus) | string (enum name) | `enum: defined_only: true` | Restrict to one status; unspecified returns all. |
| `trackId` | `string` | string | `string: max_len: 64` | Restrict to members interested in this track. |
| `sort` | [`ListMembersRequest.Sort`](#listmembersrequestsort) | string (enum name) | `enum: defined_only: true` | Sort order. |
| `page` | [`PageRequest`](#pagerequest) | object |  | Pagination. |

**Response** — [`ListMembersResponse`](#listmembersresponse)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `members` | [`MemberRecord`](#memberrecord)[] | array of object |  | Members. |
| `page` | [`PageResponse`](#pageresponse) | object |  | Pagination. |

<details><summary>Example request body</summary>

```json
{
  "query": "string",
  "status": "MEMBER_STATUS_UNVERIFIED",
  "trackId": "string",
  "sort": "SORT_NEWEST",
  "page": {
    "pageSize": 0,
    "pageToken": "string"
  }
}
```

</details>

### AdminService.ResendNotification

`POST /api/career.v1.AdminService/ResendNotification` · **Auth:** Admin · **Rate limit:** default/min

Re-sends the approval or decline email to a member and returns
the audited attempt so the console can show the provider's verdict
inline. Backs the "Resend" button on /admin/registrations/[id].

**Request** — [`ResendNotificationRequest`](#resendnotificationrequest)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `memberId` | `string` | string | `string: min_len: 1 max_len: 64` | Member ID. |
| `kind` | `string` | string | `string: min_len: 1 max_len: 40` | Which mail to re-fire. Only `user_approved` (member must be active) and `user_declined` (member must be declined) are resendable; token-bearing mails (verify, reset) are not. |

**Response** — [`ResendNotificationResponse`](#resendnotificationresponse)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `delivery` | [`NotificationDelivery`](#notificationdelivery) | object |  | The audited attempt, including any provider error. |

<details><summary>Example request body</summary>

```json
{
  "memberId": "string",
  "kind": "string"
}
```

</details>

### AdminService.GetMember

`POST /api/career.v1.AdminService/GetMember` · **Auth:** Admin · **Rate limit:** default/min

Returns one member with recent activity, conversations, admin notes,
and email delivery history.

**Request** — [`GetMemberRequest`](#getmemberrequest)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `memberId` | `string` | string | `string: min_len: 1 max_len: 64` | Member ID. |

**Response** — [`GetMemberResponse`](#getmemberresponse)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `member` | [`MemberRecord`](#memberrecord) | object |  | The member. |
| `recentActivity` | [`ActivityEvent`](#activityevent)[] | array of object |  | Most recent 50 activity events, newest first. |
| `conversations` | [`Conversation`](#conversation)[] | array of object |  | Conversations, most recent first. |
| `notes` | [`AdminNote`](#adminnote)[] | array of object |  | Admin notes, newest first. |
| `deliveries` | [`NotificationDelivery`](#notificationdelivery)[] | array of object |  | Most recent 20 email attempts, newest first. |

<details><summary>Example request body</summary>

```json
{
  "memberId": "string"
}
```

</details>

### AdminService.AddMemberNote

`POST /api/career.v1.AdminService/AddMemberNote` · **Auth:** Admin · **Rate limit:** default/min

Adds a private admin note to a member.

**Request** — [`AddMemberNoteRequest`](#addmembernoterequest)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `memberId` | `string` | string | `string: min_len: 1 max_len: 64` | Member ID. |
| `text` | `string` | string | `string: min_len: 1 max_len: 4000` | Note text. |

**Response** — [`AddMemberNoteResponse`](#addmembernoteresponse)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `note` | [`AdminNote`](#adminnote) | object |  | The note. |

<details><summary>Example request body</summary>

```json
{
  "memberId": "string",
  "text": "string"
}
```

</details>

### AdminService.SetMemberStatus

`POST /api/career.v1.AdminService/SetMemberStatus` · **Auth:** Admin · **Rate limit:** default/min

Approves or rejects a registration waiting in PENDING_APPROVAL (approval
mode only), or disables/re-enables an account.

**Request** — [`SetMemberStatusRequest`](#setmemberstatusrequest)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `memberId` | `string` | string | `string: min_len: 1 max_len: 64` | Member ID. |
| `status` | [`MemberStatus`](#memberstatus) | string (enum name) | `enum: in: 2 in: 4` | New status: ACTIVE (approve or re-enable) or DISABLED. |
| `reason` | `string` | string | `string: max_len: 1000` | Reason, recorded in the audit log. True since 2026-10-12. This comment and the three like it on the other mutating requests described a control for a year while audit_log held zero rows and no handler read the field. The audit interceptor now writes it into the row's payload; see internal/auditpolicy. |

**Response** — [`SetMemberStatusResponse`](#setmemberstatusresponse)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `member` | [`MemberRecord`](#memberrecord) | object |  | The member after the change. |

<details><summary>Example request body</summary>

```json
{
  "memberId": "string",
  "status": "MEMBER_STATUS_UNVERIFIED",
  "reason": "string"
}
```

</details>

### AdminService.SetMemberPilotApproved

`POST /api/career.v1.AdminService/SetMemberPilotApproved` · **Auth:** Admin · **Rate limit:** default/min

Sets or clears a member's pilot flag (FSD FR-PLT-01, FR-PLT-02). The
flag opens the pilot area to that member; admins see it regardless.

**Request** — [`SetMemberPilotApprovedRequest`](#setmemberpilotapprovedrequest)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `memberId` | `string` | string | `string: min_len: 1 max_len: 64` | Member ID. |
| `approved` | `bool` | boolean |  | True opens the pilot area to the member; false closes it. |
| `reason` | `string` | string | `string: max_len: 1000` | Reason, recorded in the audit log. |

**Response** — [`SetMemberPilotApprovedResponse`](#setmemberpilotapprovedresponse)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `member` | [`MemberRecord`](#memberrecord) | object |  | The member record, with pilot_approved as it now stands. |

<details><summary>Example request body</summary>

```json
{
  "memberId": "string",
  "approved": true,
  "reason": "string"
}
```

</details>

### AdminService.DeleteMember

`POST /api/career.v1.AdminService/DeleteMember` · **Auth:** Admin · **Rate limit:** default/min

Deletes an account outright (FSD FR-ADM-25): the user row and,
through the cascades, its sessions, tokens and pilot sitting; rows
that record history (decisions, audit, runs) keep a null where the
member was. For test accounts and for a person who asks to be
removed. An admin account, which includes the agent account, cannot
be deleted here, and nobody deletes themselves.

**Request** — [`DeleteMemberRequest`](#deletememberrequest)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `memberId` | `string` | string | `string: min_len: 1 max_len: 64` | Member ID. |
| `reason` | `string` | string | `string: max_len: 1000` | Reason, recorded in the audit log. |

**Response** — [`DeleteMemberResponse`](#deletememberresponse)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `email` | `string` | string |  | The address the account had, so the page can say whose it was. |

<details><summary>Example request body</summary>

```json
{
  "memberId": "string",
  "reason": "string"
}
```

</details>

### AdminService.CreateAgentPassword

`POST /api/career.v1.AdminService/CreateAgentPassword` · **Auth:** Admin · **Rate limit:** default/min

Creates a one-time password for the agent account (FR-AUTH-20,
FR-ADM-24). Good for one sign-in and for fifteen minutes from now;
creating a new one revokes any live one, so at most one works at a
time. The plaintext is returned once, here, and never stored.

**Request** — [`CreateAgentPasswordRequest`](#createagentpasswordrequest)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `reason` | `string` | string | `string: max_len: 1000` | Why an agent is being let in; kept with the row and in the audit log. |

**Response** — [`CreateAgentPasswordResponse`](#createagentpasswordresponse)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `password` | [`AgentPassword`](#agentpassword) | object |  | The row as stored, minus the hash. |
| `plaintext` | `string` | string |  | The password itself, to be shown once. Not stored; not logged. |
| `username` | `string` | string |  | The fixed username the agent signs in with. |

<details><summary>Example request body</summary>

```json
{
  "reason": "string"
}
```

</details>

### AdminService.ListAgentPasswords

`POST /api/career.v1.AdminService/ListAgentPasswords` · **Auth:** Admin · **Rate limit:** default/min

Lists recent agent passwords by state (hashes never leave the
server) with the agent account's live session count.

**Request** — [`ListAgentPasswordsRequest`](#listagentpasswordsrequest)

_No fields; send `{}`._

**Response** — [`ListAgentPasswordsResponse`](#listagentpasswordsresponse)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `passwords` | [`AgentPassword`](#agentpassword)[] | array of object |  | Up to the last 50 passwords. |
| `liveSessions` | `int32` | number |  | Live sessions on the agent account right now. |
| `username` | `string` | string |  | The fixed username the agent signs in with. |

<details><summary>Example request body</summary>

```json
{}
```

</details>

### AdminService.RevokeAgentPassword

`POST /api/career.v1.AdminService/RevokeAgentPassword` · **Auth:** Admin · **Rate limit:** default/min

Revokes a live agent password before it is used or expires.

**Request** — [`RevokeAgentPasswordRequest`](#revokeagentpasswordrequest)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `id` | `string` | string | `string: min_len: 1 max_len: 64` | Row id of the password. |
| `reason` | `string` | string | `string: max_len: 1000` | Reason, recorded in the audit log. |

**Response** — [`RevokeAgentPasswordResponse`](#revokeagentpasswordresponse)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `password` | [`AgentPassword`](#agentpassword) | object |  | The row as it now stands. |

<details><summary>Example request body</summary>

```json
{
  "id": "string",
  "reason": "string"
}
```

</details>

### AdminService.RevokeAgentSessions

`POST /api/career.v1.AdminService/RevokeAgentSessions` · **Auth:** Admin · **Rate limit:** default/min

Ends every live session of the agent account.

**Request** — [`RevokeAgentSessionsRequest`](#revokeagentsessionsrequest)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `reason` | `string` | string | `string: max_len: 1000` | Reason, recorded in the audit log. |

**Response** — [`RevokeAgentSessionsResponse`](#revokeagentsessionsresponse)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `revoked` | `int32` | number |  | Sessions revoked by this call. |

<details><summary>Example request body</summary>

```json
{
  "reason": "string"
}
```

</details>

### AdminService.CreateServiceToken

`POST /api/career.v1.AdminService/CreateServiceToken` · **Auth:** Admin · **Rate limit:** default/min

Creates a scoped service token for a program that reads the PM data
API (FR-PMD-02, ADR 0034). The token is returned once, here, and
only the SHA-256 of its secret is stored.

**Request** — [`CreateServiceTokenRequest`](#createservicetokenrequest)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `name` | `string` | string | `string: min_len: 1 max_len: 80` | A name to know it by, for example `claude-cloud`. Two live tokens may share a name, which is how one is rotated. |
| `scopes` | `string`[] | array of string | `repeated: min_items: 1 max_items: 8 items: string: max_len: 64` | The scopes to grant. A token reads rows or summaries only. For rows, `pmw.read.curated`, and with it `pmw.read.usable` and `pmw.read.test`, each an explicit choice of more rows, and `pmw.read.company`, of the columns that name a respondent's company. For summaries only, `pmw.read.aggregate` and nothing else. |
| `expiresInDays` | `int32` | number | `int32: in: 0 in: 30 in: 90 in: 365` | Days until it expires: 30, 90 or 365. 0 means 90. |
| `reason` | `string` | string | `string: max_len: 1000` | Why the token is being made; kept with the row and in the audit log. |

**Response** — [`CreateServiceTokenResponse`](#createservicetokenresponse)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `token` | [`ServiceToken`](#servicetoken) | object |  | The row as stored, without the secret. |
| `plaintext` | `string` | string |  | The whole token, `cst_<id>_<secret>`, to be shown once. Not stored; not logged. |

<details><summary>Example request body</summary>

```json
{
  "name": "string",
  "scopes": [
    "string"
  ],
  "expiresInDays": 0,
  "reason": "string"
}
```

</details>

### AdminService.ListServiceTokens

`POST /api/career.v1.AdminService/ListServiceTokens` · **Auth:** Admin · **Rate limit:** default/min

Lists every service token by state, with its scopes and its use.
Secrets and their hashes never leave the server.

**Request** — [`ListServiceTokensRequest`](#listservicetokensrequest)

_No fields; send `{}`._

**Response** — [`ListServiceTokensResponse`](#listservicetokensresponse)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `tokens` | [`ServiceToken`](#servicetoken)[] | array of object |  | The tokens. |
| `apiEnabled` | `bool` | boolean |  | Whether the PM data API answers on this server (PMD_API_ENABLED). When false every token is refused with `unavailable`. |

<details><summary>Example request body</summary>

```json
{}
```

</details>

### AdminService.RevokeServiceToken

`POST /api/career.v1.AdminService/RevokeServiceToken` · **Auth:** Admin · **Rate limit:** default/min

Revokes a service token. It is refused from the next request on;
nothing caches a token.

**Request** — [`RevokeServiceTokenRequest`](#revokeservicetokenrequest)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `tokenId` | `string` | string | `string: min_len: 1 max_len: 64` | The token's public id. |
| `reason` | `string` | string | `string: max_len: 1000` | Reason, kept with the row and in the audit log. |

**Response** — [`RevokeServiceTokenResponse`](#revokeservicetokenresponse)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `token` | [`ServiceToken`](#servicetoken) | object |  | The row as it now stands. |

<details><summary>Example request body</summary>

```json
{
  "tokenId": "string",
  "reason": "string"
}
```

</details>

### AdminService.GetServiceTokenUsage

`POST /api/career.v1.AdminService/GetServiceTokenUsage` · **Auth:** Admin · **Rate limit:** default/min

The last hundred calls one service token made, from the audit log.

**Request** — [`GetServiceTokenUsageRequest`](#getservicetokenusagerequest)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `tokenId` | `string` | string | `string: min_len: 1 max_len: 64` | The token's public id. |

**Response** — [`GetServiceTokenUsageResponse`](#getservicetokenusageresponse)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `token` | [`ServiceToken`](#servicetoken) | object |  | The token. |
| `entries` | [`AuditEntry`](#auditentry)[] | array of object |  | Its last hundred audit rows, newest first: every call it made that carried a valid token, refused or not. |

<details><summary>Example request body</summary>

```json
{
  "tokenId": "string"
}
```

</details>

### AdminService.GetReviewQueue

`POST /api/career.v1.AdminService/GetReviewQueue` · **Auth:** Admin · **Rate limit:** default/min

Lists items needing the owner's attention: negative feedback,
"I don't know" answers, escalations, and out-of-scope refusals.

**Request** — [`GetReviewQueueRequest`](#getreviewqueuerequest)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `kind` | [`ReviewKind`](#reviewkind) | string (enum name) | `enum: defined_only: true` | Restrict to one kind. |
| `status` | [`ReviewStatus`](#reviewstatus) | string (enum name) | `enum: defined_only: true` | Restrict to one status; unspecified returns OPEN items. |
| `page` | [`PageRequest`](#pagerequest) | object |  | Pagination. |

**Response** — [`GetReviewQueueResponse`](#getreviewqueueresponse)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `items` | [`ReviewItem`](#reviewitem)[] | array of object |  | Items, oldest open first. |
| `page` | [`PageResponse`](#pageresponse) | object |  | Pagination. |
| `openCount` | `int32` | number |  | Open items in total. |

<details><summary>Example request body</summary>

```json
{
  "kind": "REVIEW_KIND_NEGATIVE_FEEDBACK",
  "status": "REVIEW_STATUS_OPEN",
  "page": {
    "pageSize": 0,
    "pageToken": "string"
  }
}
```

</details>

### AdminService.ResolveReviewItem

`POST /api/career.v1.AdminService/ResolveReviewItem` · **Auth:** Admin · **Rate limit:** default/min

Resolves a review item, optionally recording that it was converted into
a Q&A-bank entry (the entry itself is authored in `content/qa/`).

**Request** — [`ResolveReviewItemRequest`](#resolvereviewitemrequest)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `reviewItemId` | `string` | string | `string: min_len: 1 max_len: 64` | Review item ID. |
| `resolution` | [`ReviewStatus`](#reviewstatus) | string (enum name) | `enum: in: 2 in: 3` | Resolution: RESOLVED or CONVERTED_TO_QA. |
| `note` | `string` | string | `string: max_len: 1000` | Note for the audit log; optional. |

**Response** — [`ResolveReviewItemResponse`](#resolvereviewitemresponse)

_No fields; send `{}`._

<details><summary>Example request body</summary>

```json
{
  "reviewItemId": "string",
  "resolution": "REVIEW_STATUS_OPEN",
  "note": "string"
}
```

</details>

### AdminService.ReplyEscalation

`POST /api/career.v1.AdminService/ReplyEscalation` · **Auth:** Admin · **Rate limit:** default/min

Replies to an escalation. The reply is appended to the member's
conversation as an OWNER message and the member is emailed.

**Request** — [`ReplyEscalationRequest`](#replyescalationrequest)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `escalationId` | `string` | string | `string: min_len: 1 max_len: 64` | Escalation ID. |
| `text` | `string` | string | `string: min_len: 1 max_len: 8000` | Reply text (Markdown). |
| `notifyMember` | `bool` | boolean |  | Also email the member (default true when unset in the UI). |

**Response** — [`ReplyEscalationResponse`](#replyescalationresponse)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `message` | [`Message`](#message) | object |  | The OWNER message appended to the conversation. |

<details><summary>Example request body</summary>

```json
{
  "escalationId": "string",
  "text": "string",
  "notifyMember": true
}
```

</details>

### AdminService.GetMemberConversation

`POST /api/career.v1.AdminService/GetMemberConversation` · **Auth:** Admin · **Rate limit:** default/min

Returns any member's conversation with messages, sources, and persona
versions (read-only).

**Request** — [`GetMemberConversationRequest`](#getmemberconversationrequest)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `conversationId` | `string` | string | `string: min_len: 1 max_len: 64` | Conversation ID. |

**Response** — [`GetMemberConversationResponse`](#getmemberconversationresponse)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `member` | [`Me`](#me) | object |  | The member. |
| `conversation` | [`Conversation`](#conversation) | object |  | The conversation. |
| `messages` | [`Message`](#message)[] | array of object |  | Messages in chronological order, with citations. |

<details><summary>Example request body</summary>

```json
{
  "conversationId": "string"
}
```

</details>

### AdminService.GetCorpusStatus

`POST /api/career.v1.AdminService/GetCorpusStatus` · **Auth:** Admin · **Rate limit:** default/min

Returns corpus statistics: documents, chunks, Q&A entries, last ingest,
embedding model, and persona version.

**Request** — [`GetCorpusStatusRequest`](#getcorpusstatusrequest)

_No fields; send `{}`._

**Response** — [`GetCorpusStatusResponse`](#getcorpusstatusresponse)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `documents` | `int32` | number |  | Indexed documents. |
| `chunks` | `int32` | number |  | Chunks with embeddings. |
| `qaEntries` | `int32` | number |  | Q&A-bank entries. |
| `documentsByType` | map<`string`, `int32`> | object of number |  | Documents by content type, keyed by the enum name (e.g. `CONTENT_TYPE_ARTICLE`). |
| `privateDocuments` | `int32` | number |  | Private-corpus documents (not linked to site content). |
| `lastIngestAt` | `Timestamp` | string (RFC 3339, UTC) |  | Last successful ingest. |
| `embeddingModel` | `string` | string |  | Embedding model identifier. |
| `embeddingDimensions` | `int32` | number |  | Embedding dimensions. |
| `personaVersion` | `string` | string |  | Active persona version. |

<details><summary>Example request body</summary>

```json
{}
```

</details>

### AdminService.TestRetrieval

`POST /api/career.v1.AdminService/TestRetrieval` · **Auth:** Admin · **Rate limit:** default/min

Runs retrieval for a question and returns the chunks the assistant
would see, with scores ("what would the assistant retrieve?").

**Request** — [`TestRetrievalRequest`](#testretrievalrequest)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `query` | `string` | string | `string: min_len: 1 max_len: 4000` | The question to retrieve for. |
| `topK` | `int32` | number | `int32: lte: 50 gte: 0` | Chunks to return, 1–50; zero selects the assistant's default. |
| `rerank` | `bool` | boolean |  | Apply the sidecar reranker after hybrid retrieval. |

**Response** — [`TestRetrievalResponse`](#testretrievalresponse)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `hits` | [`RetrievalHit`](#retrievalhit)[] | array of object |  | Chunks in rank order. |
| `qaMatch` | [`ContentSummary`](#contentsummary) | object |  | Matching Q&A-bank entry, when the question matched one above threshold. |
| `qaSimilarity` | `float` | number |  | Similarity of the Q&A match. |
| `latencyMs` | `int32` | number |  | Retrieval latency in milliseconds. |

<details><summary>Example request body</summary>

```json
{
  "query": "string",
  "topK": 0,
  "rerank": true
}
```

</details>

### AdminService.RunJob

`POST /api/career.v1.AdminService/RunJob` · **Auth:** Admin · **Rate limit:** default/min

Starts a background job inside the api (corpus reindex of the public
or private mount, embed sweep) and returns its id at once; the
console polls GetJob for progress. The sidecar JobKind values are
reserved and rejected as not runnable here. One job at a time.

**Request** — [`RunJobRequest`](#runjobrequest)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `kind` | [`JobKind`](#jobkind) | string (enum name) | `enum: defined_only: true not_in: 0` | Which job. |
| `sourceKind` | `string` | string | `string: max_len: 40` | For the corpus reindex jobs: restrict the walk to one source_kind; empty walks every kind. |

**Response** — [`RunJobResponse`](#runjobresponse)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `jobId` | `string` | string |  | Job ID. |

<details><summary>Example request body</summary>

```json
{
  "kind": "JOB_KIND_CONTENT_VALIDATE",
  "sourceKind": "string"
}
```

</details>

### AdminService.GetJob

`POST /api/career.v1.AdminService/GetJob` · **Auth:** Admin · **Rate limit:** default/min

Returns the status and progress of a job started by RunJob.

**Request** — [`GetJobRequest`](#getjobrequest)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `jobId` | `string` | string | `string: min_len: 1 max_len: 64` | Job ID. |

**Response** — [`GetJobResponse`](#getjobresponse)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `jobId` | `string` | string |  | Job ID. |
| `kind` | [`JobKind`](#jobkind) | string (enum name) |  | Which job. |
| `status` | [`JobStatus`](#jobstatus) | string (enum name) |  | Status. |
| `progressPct` | `int32` | number |  | Progress in percent, when the job reports it. |
| `startedAt` | `Timestamp` | string (RFC 3339, UTC) |  | Start time. |
| `finishedAt` | `Timestamp` | string (RFC 3339, UTC) |  | Finish time. |
| `summary` | `string` | string |  | Human-readable summary or error. |

<details><summary>Example request body</summary>

```json
{
  "jobId": "string"
}
```

</details>

### AdminService.GetPersona

`POST /api/career.v1.AdminService/GetPersona` · **Auth:** Admin · **Rate limit:** default/min

Returns the active persona version and its history. The prompt text is
governed in the repository and pinned by its ULTS hash; this shows which
version is live.

**Request** — [`GetPersonaRequest`](#getpersonarequest)

_No fields; send `{}`._

**Response** — [`GetPersonaResponse`](#getpersonaresponse)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `active` | [`PersonaVersion`](#personaversion) | object |  | The live version. |
| `history` | [`PersonaVersion`](#personaversion)[] | array of object |  | Previous versions, newest first. |

<details><summary>Example request body</summary>

```json
{}
```

</details>

### AdminService.GetAnalytics

`POST /api/career.v1.AdminService/GetAnalytics` · **Auth:** Admin · **Rate limit:** default/min

Returns aggregate analytics for a date range.

**Request** — [`GetAnalyticsRequest`](#getanalyticsrequest)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `from` | `Timestamp` | string (RFC 3339, UTC) | `required: true` | Range start (inclusive). |
| `to` | `Timestamp` | string (RFC 3339, UTC) | `required: true` | Range end (exclusive). |

**Response** — [`GetAnalyticsResponse`](#getanalyticsresponse)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `registrations` | [`DailyCount`](#dailycount)[] | array of object |  | Registrations per day. |
| `verifications` | [`DailyCount`](#dailycount)[] | array of object |  | Verifications per day. |
| `activeMembers` | [`DailyCount`](#dailycount)[] | array of object |  | Active members per day (any activity). |
| `questionnairesCompleted` | [`DailyCount`](#dailycount)[] | array of object |  | Members who completed the questionnaire, per day. |
| `topContent` | [`RankedContent`](#rankedcontent)[] | array of object |  | Most viewed content. |
| `topDownloads` | [`RankedContent`](#rankedcontent)[] | array of object |  | Most downloaded files. |
| `topQuestions` | [`RankedQuestion`](#rankedquestion)[] | array of object |  | Most asked questions. |
| `assistant` | [`AssistantUsage`](#assistantusage) | object |  | Assistant usage and cost. |
| `membersByTrack` | map<`string`, `int32`> | object of number |  | Members by track interest, keyed by track ID. |

<details><summary>Example request body</summary>

```json
{
  "from": "2026-09-18T12:00:00Z",
  "to": "2026-09-18T12:00:00Z"
}
```

</details>

### AdminService.GetAudit

`POST /api/career.v1.AdminService/GetAudit` · **Auth:** Admin · **Rate limit:** default/min

Lists audit-log entries.

**Request** — [`GetAuditRequest`](#getauditrequest)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `actorId` | `string` | string | `string: max_len: 64` | Restrict to one actor (member ID); empty for all. |
| `actionPrefix` | `string` | string | `string: max_len: 64` | Restrict to an action prefix, e.g. `auth.` or `admin.`. |
| `from` | `Timestamp` | string (RFC 3339, UTC) |  | Range start; optional. |
| `to` | `Timestamp` | string (RFC 3339, UTC) |  | Range end; optional. |
| `page` | [`PageRequest`](#pagerequest) | object |  | Pagination. |
| `serviceTokenId` | `string` | string | `string: max_len: 64` | Restrict to the calls one service token made, by its public id; empty for all. |

**Response** — [`GetAuditResponse`](#getauditresponse)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `entries` | [`AuditEntry`](#auditentry)[] | array of object |  | Entries, newest first. |
| `page` | [`PageResponse`](#pageresponse) | object |  | Pagination. |

<details><summary>Example request body</summary>

```json
{
  "actorId": "string",
  "actionPrefix": "string",
  "from": "2026-09-18T12:00:00Z",
  "to": "2026-09-18T12:00:00Z",
  "page": {
    "pageSize": 0,
    "pageToken": "string"
  },
  "serviceTokenId": "string"
}
```

</details>

### AdminService.ListContactMessages

`POST /api/career.v1.AdminService/ListContactMessages` · **Auth:** Admin · **Rate limit:** default/min

Lists messages sent via the public contact form (FR-ADM-14). Backs
/admin/contacts in the console; every submission from
ContactService.SubmitContact lands in the same support_messages
table this reads from.

**Request** — [`ListContactMessagesRequest`](#listcontactmessagesrequest)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `query` | `string` | string | `string: max_len: 200` | Case-insensitive substring match against subject / body / sender. |
| `status` | [`SupportStatus`](#supportstatus) | string (enum name) | `enum: defined_only: true` | Restrict to one status; unspecified returns all. |
| `category` | [`SupportCategory`](#supportcategory) | string (enum name) | `enum: defined_only: true` | Restrict to one category; unspecified returns all. |
| `page` | [`PageRequest`](#pagerequest) | object |  | Pagination. |

**Response** — [`ListContactMessagesResponse`](#listcontactmessagesresponse)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `messages` | [`SupportMessage`](#supportmessage)[] | array of object |  | Messages matching the filter, newest first. |
| `page` | [`PageResponse`](#pageresponse) | object |  | Pagination. |
| `openCount` | `int32` | number |  | Unfiltered count of messages currently in the "open" state. |
| `resolvedCount` | `int32` | number |  | Unfiltered count of messages currently in the "resolved" state. |

<details><summary>Example request body</summary>

```json
{
  "query": "string",
  "status": "SUPPORT_STATUS_OPEN",
  "category": "SUPPORT_CATEGORY_GENERAL_QUESTION",
  "page": {
    "pageSize": 0,
    "pageToken": "string"
  }
}
```

</details>

### AdminService.ResolveContactMessage

`POST /api/career.v1.AdminService/ResolveContactMessage` · **Auth:** Admin · **Rate limit:** default/min

Marks a contact message as resolved (or re-opens it). Records the
acting admin's user_id + timestamp so the audit trail is clean.

**Request** — [`ResolveContactMessageRequest`](#resolvecontactmessagerequest)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `id` | `string` | string | `string: min_len: 1 max_len: 32` | ID from SupportMessage.id. |
| `status` | [`SupportStatus`](#supportstatus) | string (enum name) | `enum: defined_only: true` | Target status. UNSPECIFIED defaults to RESOLVED. |

**Response** — [`ResolveContactMessageResponse`](#resolvecontactmessageresponse)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `message` | [`SupportMessage`](#supportmessage) | object |  | The message row after the status flip. |

<details><summary>Example request body</summary>

```json
{
  "id": "string",
  "status": "SUPPORT_STATUS_OPEN"
}
```

</details>

### AdminService.ApproveRegistration

`POST /api/career.v1.AdminService/ApproveRegistration` · **Auth:** Admin · **Rate limit:** default/min

Approves a pending registration from the admin console. Same DB
transitions + emails as the one-click Accept link, but recorded
as decided_via="console" in the audit trail.

**Request** — [`ApproveRegistrationRequest`](#approveregistrationrequest)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `memberId` | `string` | string | `string: min_len: 1 max_len: 64` | Member ID from MemberRecord.me.id. |
| `reason` | `string` | string | `string: max_len: 1000` | Optional free-text reason, recorded in the audit log's payload by the audit interceptor. See SetMemberStatusRequest.reason. |

**Response** — [`ApproveRegistrationResponse`](#approveregistrationresponse)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `member` | [`MemberRecord`](#memberrecord) | object |  | Updated member record. |

<details><summary>Example request body</summary>

```json
{
  "memberId": "string",
  "reason": "string"
}
```

</details>

### AdminService.DeclineRegistration

`POST /api/career.v1.AdminService/DeclineRegistration` · **Auth:** Admin · **Rate limit:** default/min

Declines a pending registration from the admin console. Same DB
transitions + emails as the one-click Decline link, but recorded
as decided_via="console" in the audit trail.

**Request** — [`DeclineRegistrationRequest`](#declineregistrationrequest)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `memberId` | `string` | string | `string: min_len: 1 max_len: 64` | Member ID from MemberRecord.me.id. |
| `reason` | `string` | string | `string: max_len: 1000` | Optional free-text reason, recorded in the audit log's payload by the audit interceptor. See SetMemberStatusRequest.reason. |

**Response** — [`DeclineRegistrationResponse`](#declineregistrationresponse)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `member` | [`MemberRecord`](#memberrecord) | object |  | Updated member record. |

<details><summary>Example request body</summary>

```json
{
  "memberId": "string",
  "reason": "string"
}
```

</details>

### AdminService.ExtendAccess

`POST /api/career.v1.AdminService/ExtendAccess` · **Auth:** Admin · **Rate limit:** default/min

Extends an active member's access period by a fixed duration
(`extend_days`), or sets a specific new `expires_at`. Absolute
and relative are exclusive; passing both is InvalidArgument.

**Request** — [`ExtendAccessRequest`](#extendaccessrequest)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `memberId` | `string` | string | `string: min_len: 1 max_len: 64` | Member ID from MemberRecord.me.id. |
| `extendDays` | `int32` | number | `int32: lte: 3650 gte: 0` | Add this many days to the current expires_at (or, if the member has no expires_at set, from now). 1..3650. |
| `newExpiresAt` | `Timestamp` | string (RFC 3339, UTC) |  | Set expires_at to this exact moment. |
| `permanent` | `bool` | boolean |  | Make access permanent (clears expires_at). |
| `reason` | `string` | string | `string: max_len: 1000` | Optional free-text reason, recorded in the audit log's payload by the audit interceptor. See SetMemberStatusRequest.reason. |

**Response** — [`ExtendAccessResponse`](#extendaccessresponse)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `member` | [`MemberRecord`](#memberrecord) | object |  | Updated member record. |

<details><summary>Example request body</summary>

```json
{
  "memberId": "string",
  "extendDays": 0,
  "newExpiresAt": "2026-09-18T12:00:00Z",
  "permanent": true,
  "reason": "string"
}
```

</details>

### AdminService.ListDbTables

`POST /api/career.v1.AdminService/ListDbTables` · **Auth:** Admin · **Rate limit:** default/min

Returns the public tables + columns of the API database, from
information_schema. Backs the schema panel on /admin/db.

**Request** — [`ListDbTablesRequest`](#listdbtablesrequest)

_No fields; send `{}`._

**Response** — [`ListDbTablesResponse`](#listdbtablesresponse)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `tables` | [`DbTable`](#dbtable)[] | array of object |  | Public-schema tables, ordered by name. |

<details><summary>Example request body</summary>

```json
{}
```

</details>

### AdminService.RunDbQuery

`POST /api/career.v1.AdminService/RunDbQuery` · **Auth:** Admin · **Rate limit:** default/min

Runs a SQL query against the API database from the /admin/db
console. MVP is read-only: only SELECT statements are accepted;
any other statement kind returns InvalidArgument. A per-statement
timeout is enforced server-side and the result row-count is
capped (rows past the cap are dropped with `truncated=true`).

**Request** — [`RunDbQueryRequest`](#rundbqueryrequest)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `sql` | `string` | string | `string: min_len: 1 max_len: 4000` | SQL statement to execute. MVP: only SELECT is accepted. |
| `timeoutMs` | `int32` | number |  | Statement timeout in milliseconds; server-clamped to [100, 10000]. |
| `sort` | `string` | string | `string: max_len: 64` | Optional column of the result to sort by (informational only — the client can reorder locally; the server passes it back so a caller can round-trip UI state). |

**Response** — [`RunDbQueryResponse`](#rundbqueryresponse)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `columns` | `string`[] | array of string |  | Column names (order matches DbRow.cells). |
| `columnTypes` | `string`[] | array of string |  | SQL types (order matches columns). |
| `rows` | [`DbRow`](#dbrow)[] | array of object |  | Rows, in whatever order the query returned them. |
| `truncated` | `bool` | boolean |  | True when the result was cut off at the server-side row cap. |
| `rowCount` | `int32` | number |  | Number of rows returned (before truncation, if applicable — matches len(rows) when truncated is false). |
| `elapsedMs` | `int32` | number |  | Milliseconds the query took on the server, wall-clock. |

<details><summary>Example request body</summary>

```json
{
  "sql": "string",
  "timeoutMs": 0,
  "sort": "string"
}
```

</details>

### AdminService.ListAccessGrants

`POST /api/career.v1.AdminService/ListAccessGrants` · **Auth:** Admin · **Rate limit:** default/min

Lists the access whitelist entries. An entry with an email means
a registration from that address is auto-approved for
`default_ttl`. Backs /admin/access.

**Request** — [`ListAccessGrantsRequest`](#listaccessgrantsrequest)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `query` | `string` | string | `string: max_len: 200` | Case-insensitive substring match against email or notes. |

**Response** — [`ListAccessGrantsResponse`](#listaccessgrantsresponse)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `grants` | [`AccessGrant`](#accessgrant)[] | array of object |  | Whitelist entries, newest first. |
| `activeCount` | `int32` | number |  | Count of entries currently active (entry_expires_at unset or in the future). |
| `expiredCount` | `int32` | number |  | Count of entries whose entry_expires_at has passed. |

<details><summary>Example request body</summary>

```json
{
  "query": "string"
}
```

</details>

### AdminService.UpsertAccessGrant

`POST /api/career.v1.AdminService/UpsertAccessGrant` · **Auth:** Admin · **Rate limit:** default/min

Creates a new access whitelist entry or updates an existing one
by email (email is the natural key). The default_ttl controls how
long access lasts once the user signs up; entry_expires_at (optional)
controls how long the whitelist entry itself stays active.

**Request** — [`UpsertAccessGrantRequest`](#upsertaccessgrantrequest)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `email` | `string` | string | `string: min_len: 3 max_len: 254 email: true` | Email to whitelist. Lower-cased server-side. |
| `defaultTtl` | [`GrantTTL`](#grantttl) | string (enum name) | `enum: defined_only: true not_in: 0` | TTL that new registrations get on approval. |
| `notes` | `string` | string | `string: max_len: 1000` | Free-text admin notes. |
| `entryExpiresAt` | `Timestamp` | string (RFC 3339, UTC) |  | When this whitelist entry itself should lapse; unset = never. |
| `pilot` | `bool` | boolean |  | Mark the entry as a pilot entry: the member it approves gets the pilot flag (FSD FR-PLT-02). |

**Response** — [`UpsertAccessGrantResponse`](#upsertaccessgrantresponse)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `grant` | [`AccessGrant`](#accessgrant) | object |  | The stored entry (with fields filled in by the server). |
| `created` | `bool` | boolean |  | True when the request created a new row; false when it updated an existing one. |

<details><summary>Example request body</summary>

```json
{
  "email": "string",
  "defaultTtl": "GRANT_TTL_1D",
  "notes": "string",
  "entryExpiresAt": "2026-09-18T12:00:00Z",
  "pilot": true
}
```

</details>

### AdminService.DeleteAccessGrant

`POST /api/career.v1.AdminService/DeleteAccessGrant` · **Auth:** Admin · **Rate limit:** default/min

Removes a whitelist entry. Existing accounts already granted
access are unaffected — this only stops future auto-approvals.

**Request** — [`DeleteAccessGrantRequest`](#deleteaccessgrantrequest)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `id` | `string` | string | `string: min_len: 1 max_len: 32` | ID from AccessGrant.id. |

**Response** — [`DeleteAccessGrantResponse`](#deleteaccessgrantresponse)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `pilotClosedMemberId` | `string` | string |  | Id of the member whose pilot flag was closed because the entry that let them in is gone (owner's rule of 2026-11-10, FR-PLT-02); empty when no member was registered with the address or the flag was already off. The page uses it to say so. |

<details><summary>Example request body</summary>

```json
{
  "id": "string"
}
```

</details>

### AdminService.ListSavedQueries

`POST /api/career.v1.AdminService/ListSavedQueries` · **Auth:** Admin · **Rate limit:** default/min

Returns the calling admin's saved SQL statements from /admin/db.
Scoped to the caller — one admin never sees another's slots.

**Request** — [`ListSavedQueriesRequest`](#listsavedqueriesrequest)

_No fields; send `{}`._

**Response** — [`ListSavedQueriesResponse`](#listsavedqueriesresponse)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `queries` | [`SavedQuery`](#savedquery)[] | array of object |  | The caller's saved queries, ordered by name (case-insensitive). |

<details><summary>Example request body</summary>

```json
{}
```

</details>

### AdminService.UpsertSavedQuery

`POST /api/career.v1.AdminService/UpsertSavedQuery` · **Auth:** Admin · **Rate limit:** default/min

Creates or updates a saved query for the caller. The tuple
(caller, name) is the natural key: passing an existing name
overwrites the body.

**Request** — [`UpsertSavedQueryRequest`](#upsertsavedqueryrequest)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `name` | `string` | string | `string: min_len: 1 max_len: 80` | Label to save under. Trimmed server-side; empty is rejected. |
| `sql` | `string` | string | `string: min_len: 1 max_len: 4000` | The SQL text. Enforcement (SELECT-only, single statement) is applied at execute time by RunDbQuery, not on save — so an admin can save a draft and finish it later. |

**Response** — [`UpsertSavedQueryResponse`](#upsertsavedqueryresponse)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `query` | [`SavedQuery`](#savedquery) | object |  | The stored row (fields populated by the server). |
| `created` | `bool` | boolean |  | True when the request created a new row; false when it overwrote an existing (owner, name) tuple. |

<details><summary>Example request body</summary>

```json
{
  "name": "string",
  "sql": "string"
}
```

</details>

### AdminService.DeleteSavedQuery

`POST /api/career.v1.AdminService/DeleteSavedQuery` · **Auth:** Admin · **Rate limit:** default/min

Removes one of the caller's saved queries by id.

**Request** — [`DeleteSavedQueryRequest`](#deletesavedqueryrequest)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `id` | `string` | string | `string: min_len: 1 max_len: 32` | ID from SavedQuery.id. |

**Response** — [`DeleteSavedQueryResponse`](#deletesavedqueryresponse)

_No fields; send `{}`._

<details><summary>Example request body</summary>

```json
{
  "id": "string"
}
```

</details>

### AdminService.ListMemberActivity

`POST /api/career.v1.AdminService/ListMemberActivity` · **Auth:** Admin · **Rate limit:** default/min

Returns one row per member with engagement aggregates (session
count, total active time, ask-roger count, last event). Backs
/admin/activity — Roger's request for a sortable "who's using
the site" surface.

**Request** — [`ListMemberActivityRequest`](#listmemberactivityrequest)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `sort` | [`ActivitySort`](#activitysort) | string (enum name) | `enum: defined_only: true` | Which column to sort by. |

**Response** — [`ListMemberActivityResponse`](#listmemberactivityresponse)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `members` | [`MemberActivitySummary`](#memberactivitysummary)[] | array of object |  | One row per member (up to 500). |

<details><summary>Example request body</summary>

```json
{
  "sort": "ACTIVITY_SORT_LAST_EVENT_DESC"
}
```

</details>

### AdminService.IngestCorpusText

`POST /api/career.v1.AdminService/IngestCorpusText` · **Auth:** Admin · **Rate limit:** default/min

Ingests one text document into the Ask Roger corpus. Chunks
it, embeds via the sidecar, and stores under (source_kind,
source_path). Idempotent: an identical body with the same
(source_kind, source_path) is a no-op (skipped=true). Backs
the paste-a-document form on /admin/corpus.

**Request** — [`IngestCorpusTextRequest`](#ingestcorpustextrequest)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `sourceKind` | `string` | string | `string: min_len: 1 max_len: 40` | Where the text came from: 'article', 'resume', 'career_note', 'adr', 'other'. Kept as free text (not enum) so a new source kind is just a new value at the ingest form, not a proto edit. |
| `sourcePath` | `string` | string | `string: min_len: 1 max_len: 200` | Stable per-source_kind key. Filesystem sources pass the relative path; pasted documents pass a slug like `paste/2026-09-21-notes`. |
| `title` | `string` | string | `string: max_len: 300` | Human-readable title. Empty falls back to the first non-blank line of the body (with a leading `#` stripped) at ingest time. |
| `body` | `string` | string | `string: min_len: 1 max_len: 204800` | The document text, post-front-matter for markdown. Capped at 200 KiB so the form doesn't paste in an unbounded blob. |
| `visibility` | `string` | string | `string: max_len: 16` | `public` (default) or `corpus_only`. |

**Response** — [`IngestCorpusTextResponse`](#ingestcorpustextresponse)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `documentId` | `string` | string |  | ID of the stored corpus_documents row. |
| `chunksInserted` | `int32` | number |  | Number of chunks written this run (0 if skipped). |
| `chunksEmbedded` | `int32` | number |  | Number of chunks successfully embedded this run. |
| `skipped` | `bool` | boolean |  | True when the body's content hash matched the stored row and no chunk / embed work ran. |
| `chunkerName` | `string` | string |  | Stable identifier of the chunker version used (e.g. "paragraph.v1"). |
| `embedderModel` | `string` | string |  | Embedder model reported by the sidecar (e.g. "stub", "ollama"). |

<details><summary>Example request body</summary>

```json
{
  "sourceKind": "string",
  "sourcePath": "string",
  "title": "string",
  "body": "string",
  "visibility": "string"
}
```

</details>

### AdminService.ListCorpusDocuments

`POST /api/career.v1.AdminService/ListCorpusDocuments` · **Auth:** Admin · **Rate limit:** default/min

Returns every document currently in the corpus with a per-row
chunk count. Backs the list on /admin/corpus.

**Request** — [`ListCorpusDocumentsRequest`](#listcorpusdocumentsrequest)

_No fields; send `{}`._

**Response** — [`ListCorpusDocumentsResponse`](#listcorpusdocumentsresponse)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `documents` | [`CorpusDocumentRow`](#corpusdocumentrow)[] | array of object |  | All documents, newest first. |
| `totalDocuments` | `int32` | number |  | Aggregate document count across the whole corpus (rendered as a header chip on /admin/corpus). |
| `totalChunks` | `int32` | number |  | Aggregate chunk count across every stored document. |
| `totalEmbedded` | `int32` | number |  | Aggregate count of chunks that have an embedding populated. |
| `totalPublic` | `int32` | number |  | Documents with visibility=public. |
| `totalCorpusOnly` | `int32` | number |  | Documents with visibility=corpus_only. |
| `embedderCounts` | [`EmbedderCount`](#embeddercount)[] | array of object |  | Chunk counts grouped by the embedder that produced their vector. |

<details><summary>Example request body</summary>

```json
{}
```

</details>

### AdminService.ReindexCorpus

`POST /api/career.v1.AdminService/ReindexCorpus` · **Auth:** Admin · **Rate limit:** default/min

Walks a corpus mount for markdown files and runs each through
IngestCorpusText, so the corpus can be seeded from committed
content instead of paste-by-paste. Idempotent: files whose
content_hash matches the stored row are skipped. Root is resolved
from CORPUS_ROOT (public) or CORPUS_PRIVATE_ROOT (private) plus a
subdirectory per source_kind. Synchronous; the console now runs
the same walk as a job through RunJob (JOB_KIND_CORPUS_REINDEX_*)
because a private reindex outlives the proxy's response timeout.

**Request** — [`ReindexCorpusRequest`](#reindexcorpusrequest)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `sourceKind` | `string` | string | `string: max_len: 40` | Optional kind filter (e.g. `article`, `worksheet`). Empty walks every kind in the scope. Validated against the ingest allow-list. |
| `scope` | `string` | string | `string: max_len: 16` | `public` (default) or `private`. |

**Response** — [`ReindexCorpusResponse`](#reindexcorpusresponse)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `root` | `string` | string |  | Absolute path the handler actually walked. |
| `visibility` | `string` | string |  | Visibility stamped on every document this run: public or corpus_only. |
| `kindsWalked` | `string`[] | array of string |  | Source kinds that were walked, sorted. |
| `filesScanned` | `int32` | number |  | Number of `.md` files the walker saw. |
| `docsIngested` | `int32` | number |  | Number of files handed to the ingester without error. Includes skipped-because-unchanged. |
| `docsSkipped` | `int32` | number |  | Subset of docs_ingested whose content_hash matched the stored row and did no chunk / embed work this run. |
| `chunksInserted` | `int32` | number |  | Sum of newly-inserted chunk rows across all files this run. |
| `chunksEmbedded` | `int32` | number |  | Sum of chunks successfully embedded across all files this run. |
| `errors` | `string`[] | array of string |  | Per-file error strings from files that failed mid-walk. Capped at 20 entries so a broken directory can't produce an unbounded response. |

<details><summary>Example request body</summary>

```json
{
  "sourceKind": "string",
  "scope": "string"
}
```

</details>

### AdminService.SweepCorpusEmbeddings

`POST /api/career.v1.AdminService/SweepCorpusEmbeddings` · **Auth:** Admin · **Rate limit:** default/min

Re-embeds every chunk whose vector is missing or was produced by a
different embedder than the sidecar's current one. Bounded per call
(max_chunks); the response's `remaining` says whether to call again.
This is the safe path for flipping SIDECAR_EMBED_PROVIDER or
changing the embedding model: nothing is deleted, the corpus is
walked until every chunk carries the current model's vector.
Synchronous and bounded; the console runs the sweep to completion
as a job through RunJob (JOB_KIND_EMBED_SWEEP) with progress.

**Request** — [`SweepCorpusEmbeddingsRequest`](#sweepcorpusembeddingsrequest)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `maxChunks` | `int32` | number | `int32: lte: 5000 gte: 0` | Upper bound on chunks to (re)embed in this call. 0 → 512. |

**Response** — [`SweepCorpusEmbeddingsResponse`](#sweepcorpusembeddingsresponse)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `model` | `string` | string |  | Embedder the sidecar is currently serving; every chunk is converged onto this. |
| `considered` | `int32` | number |  | Chunks selected as stale this call. |
| `embedded` | `int32` | number |  | Chunks successfully re-embedded this call. |
| `failed` | `int32` | number |  | Chunks that failed (left stale for the next sweep). |
| `remaining` | `int32` | number |  | Chunks still stale after this call; zero means converged. |

<details><summary>Example request body</summary>

```json
{
  "maxChunks": 0
}
```

</details>

### AdminService.ListJdSubmissions

`POST /api/career.v1.AdminService/ListJdSubmissions` · **Auth:** Admin · **Rate limit:** default/min

Returns every JD submission with score + status. Backs
/admin/jd — Roger's triage view for the JD-upload flow. Full
JD body is elided from the list; the detail lookup returns it.

**Request** — [`ListJdSubmissionsRequest`](#listjdsubmissionsrequest)

_No fields; send `{}`._

**Response** — [`ListJdSubmissionsResponse`](#listjdsubmissionsresponse)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `submissions` | [`JdSubmissionRow`](#jdsubmissionrow)[] | array of object |  | Rows, newest first (up to 500). |
| `readyCount` | `int32` | number |  | Number of rows currently in a terminal READY state. |
| `belowThresholdCount` | `int32` | number |  | Number that scored below the résumé gate (the strong band). |
| `failedCount` | `int32` | number |  | Number that failed during scoring / generation. |
| `inFlightCount` | `int32` | number |  | Number still in flight (received / scoring / generating). |

<details><summary>Example request body</summary>

```json
{}
```

</details>

### AdminService.GetJdSubmission

`POST /api/career.v1.AdminService/GetJdSubmission` · **Auth:** Admin · **Rate limit:** default/min

Returns one JD submission in full: the JD text, both scores, the
assessment derivation (requirements, evidence, verdicts) and the
generated résumé when present. Backs /admin/jd/[id].

**Request** — [`GetJdSubmissionRequest`](#getjdsubmissionrequest)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `submissionId` | `string` | string | `string: min_len: 1 max_len: 32` | Submission id (numeric, stringified). |

**Response** — [`GetJdSubmissionResponse`](#getjdsubmissionresponse)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `row` | [`JdSubmissionRow`](#jdsubmissionrow) | object |  | The list row for this submission (status, scores, hints). |
| `jdText` | `string` | string |  | Full JD text as submitted. |
| `assessmentJson` | `string` | string |  | Assessment derivation as JSON (requirements, evidence chunk ids, per-requirement verdicts, prompt versions, score formula); empty before scoring or when the assessor was not wired. |
| `resumeMarkdown` | `string` | string |  | Generated résumé in markdown; empty until generation lands. |
| `llmModel` | `string` | string |  | Model that produced the résumé. |
| `promptId` | `string` | string |  | Prompt id that produced the résumé. |
| `promptVersion` | `int32` | number |  | Prompt version that produced the résumé. |
| `downloadUrl` | `string` | string |  | Download path for the locked PDF, including the submission's result token, when a PDF was rendered; empty otherwise. Admin-only by virtue of this RPC's auth level. |
| `runs` | [`JdRun`](#jdrun)[] | array of object |  | Every pipeline run for this submission, newest attempt first. The fields above reflect only the most recent run, because a re-score overwrites them; these rows survive it, so a superseded verdict can still be read and compared with the one that replaced it. |
| `outcome` | [`JdOutcome`](#jdoutcome) | object |  | What happened in the world after this review; unset until recorded. |
| `feedback` | [`JdFeedback`](#jdfeedback)[] | array of object |  | Judgments recorded about this posting's output, newest first. |

<details><summary>Example request body</summary>

```json
{
  "submissionId": "string"
}
```

</details>

### AdminService.RescoreJd

`POST /api/career.v1.AdminService/RescoreJd` · **Auth:** Admin · **Rate limit:** default/min

Re-runs the scoring pipeline (retrieval pre-score for diagnostics,
per-requirement assessment, score in code, résumé and locked PDF
when the fit is strong or better) for one submission in the
background, e.g. after a failed run or a prompt change. Returns
immediately; poll GetJdSubmission for the outcome.

**Request** — [`RescoreJdRequest`](#rescorejdrequest)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `submissionId` | `string` | string | `string: min_len: 1 max_len: 32` | Submission id (numeric, stringified). |

**Response** — [`RescoreJdResponse`](#rescorejdresponse)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `status` | [`JdStatus`](#jdstatus) | string (enum name) |  | Status the row was set to when the run was queued (`scoring`). |

<details><summary>Example request body</summary>

```json
{
  "submissionId": "string"
}
```

</details>

### AdminService.SetJdOutcome

`POST /api/career.v1.AdminService/SetJdOutcome` · **Auth:** Admin · **Rate limit:** default/min

Records what happened in the world after a review: applied,
interview, offer, no response. One per posting, revised in place.
This is the only signal that says whether a score predicted
anything, so nothing else can substitute for it.

**Request** — [`SetJdOutcomeRequest`](#setjdoutcomerequest)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `submissionId` | `string` | string | `string: min_len: 1 max_len: 32` | Submission id (numeric, stringified). |
| `status` | `string` | string | `string: min_len: 1 max_len: 32` | One of the outcome statuses; validated server-side. |
| `decidedOn` | `string` | string | `string: max_len: 10` | YYYY-MM-DD, or empty when the day is unknown. |
| `note` | `string` | string | `string: max_len: 4000` | Free note, trimmed to 4000 characters. |

**Response** — [`SetJdOutcomeResponse`](#setjdoutcomeresponse)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `outcome` | [`JdOutcome`](#jdoutcome) | object |  | The stored outcome. |

<details><summary>Example request body</summary>

```json
{
  "submissionId": "string",
  "status": "string",
  "decidedOn": "string",
  "note": "string"
}
```

</details>

### AdminService.RecordJdFeedback

`POST /api/career.v1.AdminService/RecordJdFeedback` · **Auth:** Admin · **Rate limit:** default/min

Records the owner's judgment of one run's output: whether the score
was accurate, too generous or too harsh, and whether the résumé is
sendable. Attached to the run, so a later re-score does not inherit
an opinion of the thing it replaced.

**Request** — [`RecordJdFeedbackRequest`](#recordjdfeedbackrequest)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `submissionId` | `string` | string | `string: min_len: 1 max_len: 32` | Submission id (numeric, stringified). |
| `runId` | `string` | string | `string: max_len: 64` | Run being judged; empty attaches the judgment to the newest run. |
| `target` | `string` | string | `string: min_len: 1 max_len: 16` | score | resume. |
| `rating` | `string` | string | `string: min_len: 1 max_len: 32` | Rating from the vocabulary for that target; validated server-side. |
| `note` | `string` | string | `string: max_len: 4000` | Free note, trimmed to 4000 characters. |

**Response** — [`RecordJdFeedbackResponse`](#recordjdfeedbackresponse)

_No fields; send `{}`._

<details><summary>Example request body</summary>

```json
{
  "submissionId": "string",
  "runId": "string",
  "target": "string",
  "rating": "string",
  "note": "string"
}
```

</details>

### AdminService.ListGoldenPostings

`POST /api/career.v1.AdminService/ListGoldenPostings` · **Auth:** Admin · **Rate limit:** default/min

Lists the golden set: fixed postings with a stated expectation,
re-scored to measure whether a prompt or model change helped.

**Request** — [`ListGoldenPostingsRequest`](#listgoldenpostingsrequest)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `activeOnly` | `bool` | boolean |  | True omits retired postings. |

**Response** — [`ListGoldenPostingsResponse`](#listgoldenpostingsresponse)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `postings` | [`GoldenPosting`](#goldenposting)[] | array of object |  | The set, expected-above first then by name. |

<details><summary>Example request body</summary>

```json
{
  "activeOnly": true
}
```

</details>

### AdminService.UpsertGoldenPosting

`POST /api/career.v1.AdminService/UpsertGoldenPosting` · **Auth:** Admin · **Rate limit:** default/min

Adds or replaces a golden posting, keyed by name.

**Request** — [`UpsertGoldenPostingRequest`](#upsertgoldenpostingrequest)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `name` | `string` | string | `string: min_len: 1 max_len: 80` | Short unique label. |
| `jdText` | `string` | string | `string: min_len: 40 max_len: 50000` | The posting text. |
| `roleHint` | `string` | string | `string: max_len: 200` | Role hint. |
| `employerHint` | `string` | string | `string: max_len: 200` | Employer hint. |
| `expectedGate` | `string` | string | `string: max_len: 8` | above, below, or empty to add it unlabelled for review later. |
| `selection` | `string` | string | `string: max_len: 16` | chosen or random; defaults to chosen. |
| `source` | `string` | string | `string: max_len: 500` | Where the posting came from. |
| `expectedBand` | `string` | string | `string: max_len: 20` | Advisory band. |
| `note` | `string` | string | `string: max_len: 2000` | Why it is in the set. |

**Response** — [`UpsertGoldenPostingResponse`](#upsertgoldenpostingresponse)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `id` | `int64` | string (decimal) |  | Row id of the created or replaced posting. |

<details><summary>Example request body</summary>

```json
{
  "name": "string",
  "jdText": "string",
  "roleHint": "string",
  "employerHint": "string",
  "expectedGate": "string",
  "selection": "string",
  "source": "string",
  "expectedBand": "string",
  "note": "string"
}
```

</details>

### AdminService.SetGoldenActive

`POST /api/career.v1.AdminService/SetGoldenActive` · **Auth:** Admin · **Rate limit:** default/min

Retires or restores a golden posting. Retired postings are kept,
because deleting one would silently change what every past
evaluation was measuring.

**Request** — [`SetGoldenActiveRequest`](#setgoldenactiverequest)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `id` | `int64` | string (decimal) |  | Row id. |
| `active` | `bool` | boolean |  | False retires it. |

**Response** — [`SetGoldenActiveResponse`](#setgoldenactiveresponse)

_No fields; send `{}`._

<details><summary>Example request body</summary>

```json
{
  "id": "0",
  "active": true
}
```

</details>

### AdminService.LabelGoldenPosting

`POST /api/career.v1.AdminService/LabelGoldenPosting` · **Auth:** Admin · **Rate limit:** default/min

Records which side of the gate a posting belongs on. Separate from
the upsert so labelling a posting does not mean resending its text,
and so an unlabelled posting is a state the console can act on.

**Request** — [`LabelGoldenPostingRequest`](#labelgoldenpostingrequest)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `id` | `int64` | string (decimal) |  | Row id. |
| `expectedGate` | `string` | string | `string: min_len: 1 max_len: 8` | above or below. |
| `note` | `string` | string | `string: max_len: 2000` | Why, in a sentence. Appended to the posting's note. |

**Response** — [`LabelGoldenPostingResponse`](#labelgoldenpostingresponse)

_No fields; send `{}`._

<details><summary>Example request body</summary>

```json
{
  "id": "0",
  "expectedGate": "string",
  "note": "string"
}
```

</details>

### AdminService.ListEvalRuns

`POST /api/career.v1.AdminService/ListEvalRuns` · **Auth:** Admin · **Rate limit:** default/min

Lists evaluations, newest first, without their per-posting results.

**Request** — [`ListEvalRunsRequest`](#listevalrunsrequest)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `limit` | `int32` | number | `int32: lte: 100 gte: 0` | Maximum rows, default 25. |

**Response** — [`ListEvalRunsResponse`](#listevalrunsresponse)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `runs` | [`EvalRun`](#evalrun)[] | array of object |  | Evaluations, newest first. |

<details><summary>Example request body</summary>

```json
{
  "limit": 0
}
```

</details>

### AdminService.GetEvalRun

`POST /api/career.v1.AdminService/GetEvalRun` · **Auth:** Admin · **Rate limit:** default/min

Returns one evaluation with every posting's result.

**Request** — [`GetEvalRunRequest`](#getevalrunrequest)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `id` | `int64` | string (decimal) |  | Row id. |

**Response** — [`GetEvalRunResponse`](#getevalrunresponse)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `run` | [`EvalRun`](#evalrun) | object |  | The evaluation, with its per-posting results. |

<details><summary>Example request body</summary>

```json
{
  "id": "0"
}
```

</details>

### AdminService.GetMetrics

`POST /api/career.v1.AdminService/GetMetrics` · **Auth:** Admin · **Rate limit:** default/min

Returns the state of the reviewer, read from the SQL views that
define each metric once. Nothing here is computed in the api or in
a page: two definitions of the same number is how a dashboard
starts disagreeing with itself.

**Request** — [`GetMetricsRequest`](#getmetricsrequest)

_No fields; send `{}`._

**Response** — [`GetMetricsResponse`](#getmetricsresponse)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `recentRuns` | `int32` | number |  | Real runs in the last twenty. |
| `recentCompleted` | `int32` | number |  | Of those, how many finished without intervention. |
| `recentFailed` | `int32` | number |  | Of those, how many failed. |
| `recentStuck` | `int32` | number |  | Of those, how many are still claiming to run. |
| `reviewed` | `int32` | number |  | Requirement verdicts the owner has reviewed. |
| `agreed` | `int32` | number |  | Of those, how many the owner agreed with. |
| `agreementPct` | `double` | number |  | _(oneof `_agreement_pct`)_ Agreement as a percentage of the gradeable rows; unset when none. |
| `softDisagreements` | `int32` | number |  | Disagreements where one side said partial: the judge being unsure. |
| `hardDisagreements` | `int32` | number |  | Disagreements between met and unmet: the judge being wrong. |
| `gradeable` | `int32` | number |  | Reviewed rows the owner could actually judge. |
| `ungradeable` | `int32` | number |  | Rows the owner could not judge from what they were shown. Excluded from the agreement rate, and the most actionable number here: a pile of them means retrieval is failing, which no prompt fixes. |
| `tooHarsh` | `int32` | number |  | Disagreements where the model said unmet and the owner did not. |
| `tooGenerous` | `int32` | number |  | Disagreements where the model credited more than the owner did. |
| `finishedRuns` | `int32` | number |  | Runs that reached a result. |
| `medianMinutes` | `double` | number |  | _(oneof `_median_minutes`)_ Median minutes to a result. |
| `p95Minutes` | `double` | number |  | _(oneof `_p95_minutes`)_ 95th percentile minutes to a result. |
| `medianQueuedMinutes` | `double` | number |  | _(oneof `_median_queued_minutes`)_ Median minutes spent queued, reported apart from work. |
| `landed` | `int32` | number |  | Thirty-day funnel: visitors who reached the landing page. |
| `readWriting` | `int32` | number |  | Visitors who read an article. |
| `clicked` | `int32` | number |  | Visitors who clicked a call to action. |
| `registered` | `int32` | number |  | Visitors who submitted a registration. |
| `verified` | `int32` | number |  | Visitors who verified their email. |
| `signedIn` | `int32` | number |  | Visitors who signed in. |
| `submitted` | `int32` | number |  | Visitors who submitted a posting. |
| `calls` | `int32` | number |  | Model calls in the last 30 days. |
| `callFailures` | `int32` | number |  | Of those, how many failed. |
| `promptTokens` | `int64` | string (decimal) |  | Prompt tokens in the last 30 days. |
| `completionTokens` | `int64` | string (decimal) |  | Completion tokens in the last 30 days. |
| `latestEval` | [`EvalRun`](#evalrun) | object |  | Newest finished evaluation; unset before the first one. |
| `outcomes` | [`OutcomeByFit`](#outcomebyfit)[] | array of object |  | Fit band against recorded outcomes. |

<details><summary>Example request body</summary>

```json
{}
```

</details>

### AdminService.GetOpsStatus

`POST /api/career.v1.AdminService/GetOpsStatus` · **Auth:** Admin · **Rate limit:** default/min

Returns what the box is doing right now: jobs the runner knows
about, the submission pipeline, recent model activity and host
load. Backs /admin/ops.

**Request** — [`GetOpsStatusRequest`](#getopsstatusrequest)

_No fields; send `{}`._

**Response** — [`GetOpsStatusResponse`](#getopsstatusresponse)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `jobs` | [`JobRow`](#jobrow)[] | array of object |  | Jobs the runner still remembers, newest first. Finished jobs are forgotten after a day. |
| `busy` | `bool` | boolean |  | True when any job is running or queued, which is the one thing to check before deploying. |
| `pipeline` | [`PipelineCount`](#pipelinecount)[] | array of object |  | Submissions by pipeline status. |
| `latestEval` | [`EvalRun`](#evalrun) | object |  | The most recent evaluation, running or not. |
| `callsLastHour` | `int32` | number |  | Model calls in the last hour. |
| `callFailuresLastHour` | `int32` | number |  | Of those, how many failed. |
| `avgCallSeconds` | `double` | number |  | Average seconds per call in the last hour. |
| `load1` | `double` | number |  | Host load average over one minute, as the kernel reports it. |
| `load5` | `double` | number |  | Over five minutes. |
| `memTotalMb` | `int32` | number |  | Total host memory in megabytes. |
| `memAvailableMb` | `int32` | number |  | Host memory available in megabytes. |
| `diskFreeGb` | `int32` | number |  | Free disk in gigabytes on the filesystem the api is running from. |
| `diskTotalGb` | `int32` | number |  | Total disk in gigabytes on that filesystem. |
| `warnings` | `string`[] | array of string |  | Anything this snapshot could not read. A section that failed and a section that is genuinely empty look identical otherwise, and on 2026-09-25 that difference hid a broken query behind the words "no submissions" for as long as nobody read the logs. |

<details><summary>Example request body</summary>

```json
{}
```

</details>

### AdminService.GetJobDetail

`POST /api/career.v1.AdminService/GetJobDetail` · **Auth:** Admin · **Rate limit:** default/min

Returns one job with every progress report it made, for the detail
view on /admin/ops. Separate from GetOpsStatus because that call is
polled: carrying a few hundred events per job in the list payload
would make the page heavier the longer a run goes on, which is
backwards for a page you open because something is running.

**Request** — [`GetJobDetailRequest`](#getjobdetailrequest)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `jobId` | `string` | string | `string: min_len: 1 max_len: 64` | The runner id, as GetOpsStatus reports it. |

**Response** — [`GetJobDetailResponse`](#getjobdetailresponse)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `job` | [`JobRow`](#jobrow) | object |  | The job itself, the same row GetOpsStatus lists. |
| `events` | [`JobEvent`](#jobevent)[] | array of object |  | Every progress report, oldest first, capped by the runner. |
| `truncated` | `bool` | boolean |  | True when the runner dropped older events at its cap, so a reader knows the timeline starts mid-run rather than at the beginning. |

<details><summary>Example request body</summary>

```json
{
  "jobId": "string"
}
```

</details>

### AdminService.GetGate

`POST /api/career.v1.AdminService/GetGate` · **Auth:** Admin · **Rate limit:** default/min

Returns the criteria as a gate: one row per criterion with pass,
value, target and as_of, read from the views that define them.
/admin/analytics shows the same numbers arranged for reading; this
answers whether each one is met.

**Request** — [`GetGateRequest`](#getgaterequest)

_No fields; send `{}`._

**Response** — [`GetGateResponse`](#getgateresponse)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `rows` | [`GateRow`](#gaterow)[] | array of object |  | One row per criterion. |

<details><summary>Example request body</summary>

```json
{}
```

</details>

### AdminService.ListDecisionLog

`POST /api/career.v1.AdminService/ListDecisionLog` · **Auth:** Admin · **Rate limit:** default/min

Lists logged reviewer decisions (per-requirement verdicts, gate
outcomes) with the evidence each was made from, for the owner's
human-in-the-loop review. Backs /admin/decisions.

**Request** — [`ListDecisionLogRequest`](#listdecisionlogrequest)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `kind` | `string` | string |  | Restrict to one kind; empty for all kinds. |
| `refId` | `string` | string |  | Restrict to one ref id (e.g. a JD submission); empty for all. |
| `unreviewedOnly` | `bool` | boolean |  | Only rows the owner has not reviewed yet. |
| `limit` | `int32` | number |  | Page size, newest first; server caps at 500 (default 200). |
| `failedOnly` | `bool` | boolean |  | Only calls that produced no usable verdict. They are rare by construction and are the rows most worth reading, so finding them should not mean scrolling past two hundred successes. |
| `needsAttention` | `bool` | boolean |  | Only the rows FR-ADM-03 calls a review queue: an answer the member rated down, a refusal under persona rule 6 or 7, an "I don't have anything in my records" answer, or a call that failed outright. All four were visible before this to an admin willing to open every row and read its path, which is not a queue. The filter is the difference between the signal being present and being found. |

**Response** — [`ListDecisionLogResponse`](#listdecisionlogresponse)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `decisions` | [`DecisionLogRow`](#decisionlogrow)[] | array of object |  | Rows, newest first. |
| `totalCount` | `int64` | string (decimal) |  | Rows in the whole table, any kind. |
| `reviewedCount` | `int64` | string (decimal) |  | Rows the owner has reviewed. |

<details><summary>Example request body</summary>

```json
{
  "kind": "string",
  "refId": "string",
  "unreviewedOnly": true,
  "limit": 0,
  "failedOnly": true,
  "needsAttention": true
}
```

</details>

### AdminService.ReviewDecision

`POST /api/career.v1.AdminService/ReviewDecision` · **Auth:** Admin · **Rate limit:** default/min

Records the owner's own verdict and note on one logged decision.
Saving again overwrites the label; the model's output is never
changed.

**Request** — [`ReviewDecisionRequest`](#reviewdecisionrequest)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `id` | `string` | string |  | Row id to label. |
| `humanVerdict` | `string` | string |  | The owner's verdict; the vocabulary of the row's output (met / partial / unmet for requirement verdicts). |
| `humanNote` | `string` | string |  | Optional note explaining the label. Read by a human; never used as a training target. A rewrite goes in human_answer. |
| `humanAnswer` | `string` | string |  | The wording the owner would have given, for a decision whose output is prose. Optional, and the single most valuable field on this message: a graded answer with no correction can be counted, while a graded answer with one can be learned from. |
| `humanDimensions` | map<`string`, `string`> | object of string |  | Per-rubric grades for kinds that have a rubric (chat answers: grounded, citations, voice, scope, length). Each value is yes, partial, no or n/a. Unknown keys and values are rejected rather than stored, because a grade nobody can interpret still counts in a rate. |

**Response** — [`ReviewDecisionResponse`](#reviewdecisionresponse)

_No fields; send `{}`._

<details><summary>Example request body</summary>

```json
{
  "id": "string",
  "humanVerdict": "string",
  "humanNote": "string",
  "humanAnswer": "string",
  "humanDimensions": {
    "key": "string"
  }
}
```

</details>

### AdminService.ExportDecisionLog

`POST /api/career.v1.AdminService/ExportDecisionLog` · **Auth:** Admin · **Rate limit:** default/min

Exports decisions as JSON Lines for adapter training and
evaluation; reviewed rows carry the human label.

**Request** — [`ExportDecisionLogRequest`](#exportdecisionlogrequest)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `reviewedOnly` | `bool` | boolean |  | Only rows the owner has reviewed (the training set); false exports everything. |

**Response** — [`ExportDecisionLogResponse`](#exportdecisionlogresponse)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `jsonl` | `string` | string |  | JSON Lines, one decision per line, oldest first. |
| `rowCount` | `int32` | number |  | Number of lines in jsonl. |

<details><summary>Example request body</summary>

```json
{
  "reviewedOnly": true
}
```

</details>

### AdminService.GetJdFitBands

`POST /api/career.v1.AdminService/GetJdFitBands` · **Auth:** Admin · **Rate limit:** default/min

Reads the JD fit bands (the numbers that classify a review as very
strong / strong / possible / weak / very weak; "strong" is the gate).

**Request** — [`GetJdFitBandsRequest`](#getjdfitbandsrequest)

_No fields; send `{}`._

**Response** — [`GetJdFitBandsResponse`](#getjdfitbandsresponse)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `bands` | [`JdFitBands`](#jdfitbands) | object |  | Current bands. |

<details><summary>Example request body</summary>

```json
{}
```

</details>

### AdminService.SetJdFitBands

`POST /api/career.v1.AdminService/SetJdFitBands` · **Auth:** Admin · **Rate limit:** default/min

Sets the JD fit bands (stored in app_settings; the api caches them
for 15 s). Takes effect for the next submission within seconds;
existing scores are re-classified on read.

**Request** — [`SetJdFitBandsRequest`](#setjdfitbandsrequest)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `bands` | [`JdFitBands`](#jdfitbands) | object |  | The bands to store. |

**Response** — [`SetJdFitBandsResponse`](#setjdfitbandsresponse)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `bands` | [`JdFitBands`](#jdfitbands) | object |  | Stored bands. |

<details><summary>Example request body</summary>

```json
{
  "bands": {
    "veryStrong": 0.5,
    "strong": 0.5,
    "possible": 0.5,
    "weak": 0.5
  }
}
```

</details>

### AdminService.GetDecisionTestSettings

`POST /api/career.v1.AdminService/GetDecisionTestSettings` · **Auth:** Admin · **Rate limit:** default/min

Reads the decision test's timings.

**Request** — [`GetDecisionTestSettingsRequest`](#getdecisiontestsettingsrequest)

_No fields; send `{}`._

**Response** — [`GetDecisionTestSettingsResponse`](#getdecisiontestsettingsresponse)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `memoriseMs` | `int32` | number |  | How long the number to hold is shown, in milliseconds. |
| `questionMs` | `int32` | number |  | Hard limit per question, covering reading, deciding and rating. |
| `recallMs` | `int32` | number |  | Limit on entering the number at the end of a block. |
| `instrumentVersion` | `string` | string |  | Derived from the three above, and stored on every session taken under them. Shown so the owner can see that changing a timing changes the instrument. |
| `sessionsOnThisVersion` | `int32` | number |  | How many sessions have already been recorded under this version. Changing a timing starts a new one, which is the cost of the change. |

<details><summary>Example request body</summary>

```json
{}
```

</details>

### AdminService.SetDecisionTestSettings

`POST /api/career.v1.AdminService/SetDecisionTestSettings` · **Auth:** Admin · **Rate limit:** default/min

Sets the decision test's timings. The instrument version is derived
from them, so a change here is recorded on every run taken after it
and runs under different timings never pool into one dataset.

**Request** — [`SetDecisionTestSettingsRequest`](#setdecisiontestsettingsrequest)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `memoriseMs` | `int32` | number | `int32: gte: 0` | How long the number to hold is shown. Clamped to 1 to 30 seconds. |
| `questionMs` | `int32` | number | `int32: gte: 0` | Hard limit per question. Clamped to 5 to 120 seconds, because a question nobody can answer in time is not a harder test, it is an unanswerable one. |
| `recallMs` | `int32` | number | `int32: gte: 0` | Limit on entering the number. Clamped to 5 to 120 seconds. |

**Response** — [`SetDecisionTestSettingsResponse`](#setdecisiontestsettingsresponse)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `instrumentVersion` | `string` | string |  | The instrument version now in force. |

<details><summary>Example request body</summary>

```json
{
  "memoriseMs": 0,
  "questionMs": 0,
  "recallMs": 0
}
```

</details>

### AdminService.ListDecisionTestRuns

`POST /api/career.v1.AdminService/ListDecisionTestRuns` · **Auth:** Admin · **Rate limit:** default/min

Lists decision test runs, newest first.

**Request** — [`ListDecisionTestRunsRequest`](#listdecisiontestrunsrequest)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `includeSynthetic` | `bool` | boolean |  | Include runs driven by an agent rather than taken by a person. Excluded by default, because they are not data. |
| `reviewStatus` | `string` | string | `string: max_len: 24` | Only runs with this review status. Empty returns everything; "unreviewed" returns the queue, which is the common case when the point of opening the page is to work through it. |

**Response** — [`ListDecisionTestRunsResponse`](#listdecisiontestrunsresponse)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `counts` | [`DecisionTestReviewCounts`](#decisiontestreviewcounts) | object |  | The queue, counted across every real run regardless of the filter, so the page can say how much is left without a second call. |
| `runs` | [`DecisionTestRun`](#decisiontestrun)[] | array of object |  | The runs. |
| `itemPools` | [`DecisionTestItemPool`](#decisiontestitempool)[] | array of object |  | Each category's room to vary. On the list rather than tucked away, because a pool that cannot vary is the one fault here that looks exactly like success: the draw runs, every block is balanced, and every participant sits the same test. |

<details><summary>Example request body</summary>

```json
{
  "includeSynthetic": true,
  "reviewStatus": "string"
}
```

</details>

### AdminService.GetDecisionTestRun

`POST /api/career.v1.AdminService/GetDecisionTestRun` · **Auth:** Admin · **Rate limit:** default/min

One run in full: every answer, every recall, and the block summary.

**Request** — [`GetDecisionTestRunRequest`](#getdecisiontestrunrequest)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `sessionKey` | `string` | string | `string: max_len: 64` | From the list. |

**Response** — [`GetDecisionTestRunResponse`](#getdecisiontestrunresponse)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `run` | [`DecisionTestRun`](#decisiontestrun) | object |  | The run's summary. |
| `blocks` | [`DecisionTestBlock`](#decisiontestblock)[] | array of object |  | One row per block, in running order. |
| `answers` | [`DecisionTestAnswer`](#decisiontestanswer)[] | array of object |  | Every answer, in presentation order. |
| `reviewHistory` | [`DecisionTestReviewEvent`](#decisiontestreviewevent)[] | array of object |  | Every judgement ever recorded for this run, oldest first. |
| `drawnItems` | [`DecisionTestDrawnItem`](#decisiontestdrawnitem)[] | array of object |  | The thirty questions this run was drawn, in order, including any it never reached. |
| `report` | [`DecisionTestReport`](#decisiontestreport) | object |  | The run's results report: whether one exists, what it told the participant, and whether it was sent. |

<details><summary>Example request body</summary>

```json
{
  "sessionKey": "string"
}
```

</details>

### AdminService.ExportDecisionTestData

`POST /api/career.v1.AdminService/ExportDecisionTestData` · **Auth:** Admin · **Rate limit:** default/min

The curated dataset as CSV, one row per question presented.

The dataset is the deliverable (FSD §7b), and a deliverable that
can only be read through this console is not one. This is the
handoff to whatever does the actual analysis.

Served from v_dt_answers, so the export and the console cannot
disagree about what a number means, and so the things that view
deliberately omits stay omitted: no name, no email address, and no
chosen_index, because the raw index across enough runs would let
somebody reconstruct the answer key.

**Request** — [`ExportDecisionTestDataRequest`](#exportdecisiontestdatarequest)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `includeSynthetic` | `bool` | boolean |  | Include runs driven by an agent rather than a person. Off by default: a synthetic run is useful for checking the instrument and ruinous if it is averaged into a claim about people, so including it has to be asked for. |
| `includeExcluded` | `bool` | boolean |  | Include runs and blocks the owner marked do_not_use. Off by default, because curation that does not reach the export is decoration: the export is the thing that leaves for analysis, and shipping a run marked unusable is worse than not curating at all, since the mark creates a belief the data has been cleaned. |

**Response** — [`ExportDecisionTestDataResponse`](#exportdecisiontestdataresponse)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `csv` | `string` | string |  | The whole file, RFC 4180, header row first. Thirty rows per completed run, so this stays small enough to hand over in one response for as long as the volunteer count is realistic. |
| `filename` | `string` | string |  | Suggested filename, carrying the date so two exports do not overwrite each other in a downloads folder. |
| `rows` | `int32` | number |  | Rows in the body, not counting the header. |
| `sessions` | `int32` | number |  | Runs those rows came from. |

<details><summary>Example request body</summary>

```json
{
  "includeSynthetic": true,
  "includeExcluded": true
}
```

</details>

### AdminService.GetDecisionTestAnalysis

`POST /api/career.v1.AdminService/GetDecisionTestAnalysis` · **Auth:** Admin · **Rate limit:** default/min

Reads the decision test's three analysis views.

The load curve, the calibration curve and the per-person
threshold. All three have existed since migration 00054 and were
reachable only through the SQL console, which put the finding this
instrument exists to produce one hand-written query away from
anybody wanting to look at it.

**Request** — [`GetDecisionTestAnalysisRequest`](#getdecisiontestanalysisrequest)

_No fields; send `{}`._

**Response** — [`GetDecisionTestAnalysisResponse`](#getdecisiontestanalysisresponse)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `loadCurve` | [`DecisionTestLoadPoint`](#decisiontestloadpoint)[] | array of object |  | Accuracy and confidence by load level. |
| `calibration` | [`DecisionTestCalibrationPoint`](#decisiontestcalibrationpoint)[] | array of object |  | What each confidence band actually achieved. |
| `thresholds` | [`DecisionTestThreshold`](#decisiontestthreshold)[] | array of object |  | Per participant, the lowest load at which they were confidently wrong. |

<details><summary>Example request body</summary>

```json
{}
```

</details>

### AdminService.ExportDecisionTestRun

`POST /api/career.v1.AdminService/ExportDecisionTestRun` · **Auth:** Admin · **Rate limit:** default/min

Downloads one run's blocks and answers as two CSV files.

Separate from ExportDecisionTestData, which is the whole curated
dataset for analysis and is served from v_dt_answers. This is one
run, for a reviewer who is looking at that run: it is scoped to a
single session, it is built from exactly what the run page was
given so the file and the screen cannot disagree, and it can carry
the per-answer detail the dataset export deliberately omits,
behind an explicit opt-in.

**Request** — [`ExportDecisionTestRunRequest`](#exportdecisiontestrunrequest)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `sessionKey` | `string` | string | `string: max_len: 64` | Which run, from the list. |
| `includeKey` | `bool` | boolean |  | Add the prompt, the chosen option and the correct option to the answers file. Off by default, matching the collapsed section on the run page. An answer key that escapes contaminates a standardized instrument permanently, and a file is easier to forward than a screen. The whole-dataset export never carries these at all (FR-DT-16); this is one run, downloaded deliberately. |

**Response** — [`ExportDecisionTestRunResponse`](#exportdecisiontestrunresponse)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `filenameStem` | `string` | string |  | Base filename, without an extension or a suffix. |
| `blocksCsv` | `string` | string |  | The by-block table, one row per block, with the session context on every row so the file stands alone. |
| `answersCsv` | `string` | string |  | The every-answer table, one row per answer, same context. |
| `blockRows` | `int32` | number |  | Rows in the blocks file, excluding its header. |
| `answerRows` | `int32` | number |  | Rows in the answers file, excluding its header. |

<details><summary>Example request body</summary>

```json
{
  "sessionKey": "string",
  "includeKey": true
}
```

</details>

### AdminService.ReviewDecisionTestRun

`POST /api/career.v1.AdminService/ReviewDecisionTestRun` · **Auth:** Admin · **Rate limit:** default/min

Records the owner's judgement about a run, or about one block of
one, and returns the run as it now reads.

Curation is what turns collection into a dataset. Only
`do_not_use` excludes anything; the other statuses describe a run
without changing what the analysis sees, because whether an
interrupted run is usable is a judgement made per run rather than
a rule. Nothing is ever deleted: an excluded run keeps every row
it produced.

**Request** — [`ReviewDecisionTestRunRequest`](#reviewdecisiontestrunrequest)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `sessionKey` | `string` | string | `string: max_len: 64` | Which run. |
| `blockNo` | `int32` | number | `int32: lte: 5 gte: 0` | 0 judges the whole run; 1 to 5 judges one block, so a single spoiled block does not cost the other four. |
| `status` | `string` | string | `string: max_len: 24` | good, incomplete, hold or do_not_use. Empty clears a run's review back to unreviewed, and for a block removes the judgement altogether, since a block has no stored unreviewed state. |
| `reason` | `string` | string | `string: max_len: 32` | instrument_fault, participant_reported, duplicate or other, and only alongside do_not_use. The first two are the split that earns this field: one is a bug to go and repair, the other is nothing to fix and simply costs a data point. |
| `note` | `string` | string | `string: max_len: 2000` | Free text, for what the participant said or what was observed. |

**Response** — [`ReviewDecisionTestRunResponse`](#reviewdecisiontestrunresponse)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `run` | [`DecisionTestRun`](#decisiontestrun) | object |  | The updated summary, so the caller does not have to refetch to render the new state. |

<details><summary>Example request body</summary>

```json
{
  "sessionKey": "string",
  "blockNo": 0,
  "status": "string",
  "reason": "string",
  "note": "string"
}
```

</details>

### AdminService.DownloadDecisionTestReport

`POST /api/career.v1.AdminService/DownloadDecisionTestReport` · **Auth:** Admin · **Rate limit:** default/min

Downloads one copy of a run's results report as a PDF.

Two copies exist for every finished run (FSD FR-DT-21). The
participant's copy describes answers by kind and can be sent to
them. The owner's copy adds the questions with the answers given
and the correct answers, so it is the answer key for the questions
that run drew and is recorded when it is taken.

**Request** — [`DownloadDecisionTestReportRequest`](#downloaddecisiontestreportrequest)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `sessionKey` | `string` | string | `string: max_len: 64` | Which run, from the list. |
| `copy` | [`DecisionTestReportCopy`](#decisiontestreportcopy) | string (enum name) |  | Which copy. |

**Response** — [`DownloadDecisionTestReportResponse`](#downloaddecisiontestreportresponse)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `filename` | `string` | string |  | The filename to save it under. |
| `pdf` | `bytes` | string (base64) |  | The PDF. |
| `version` | `int32` | number |  | Which build of the report this is. |

<details><summary>Example request body</summary>

```json
{
  "sessionKey": "string",
  "copy": "DECISION_TEST_REPORT_COPY_PARTICIPANT"
}
```

</details>

### AdminService.GenerateDecisionTestReport

`POST /api/career.v1.AdminService/GenerateDecisionTestReport` · **Auth:** Admin · **Rate limit:** default/min

Builds a run's results report again, as a new version.

A report is a snapshot: the comparison group is whoever had
finished when it was built. Building it again after more people
have taken the test moves the ranking, which is why the earlier
version is kept rather than replaced and why this never sends
anything by itself.

**Request** — [`GenerateDecisionTestReportRequest`](#generatedecisiontestreportrequest)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `sessionKey` | `string` | string | `string: max_len: 64` | Which run, from the list. |

**Response** — [`GenerateDecisionTestReportResponse`](#generatedecisiontestreportresponse)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `report` | [`DecisionTestReport`](#decisiontestreport) | object |  | The new version, or the failure. |

<details><summary>Example request body</summary>

```json
{
  "sessionKey": "string"
}
```

</details>

### AdminService.SendDecisionTestReport

`POST /api/career.v1.AdminService/SendDecisionTestReport` · **Auth:** Admin · **Rate limit:** default/min

Emails the participant the latest version of their report.

Refused unless the participant asked for their results and left an
address: nothing is sent to anybody who did not ask (FR-DT-17).
This is how a report reaches somebody whose run finished before
reports existed, and how one is sent again.

**Request** — [`SendDecisionTestReportRequest`](#senddecisiontestreportrequest)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `sessionKey` | `string` | string | `string: max_len: 64` | Which run, from the list. |

**Response** — [`SendDecisionTestReportResponse`](#senddecisiontestreportresponse)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `report` | [`DecisionTestReport`](#decisiontestreport) | object |  | The report, with the send recorded on it. |

<details><summary>Example request body</summary>

```json
{
  "sessionKey": "string"
}
```

</details>

### AdminService.GetSchedulerSettings

`POST /api/career.v1.AdminService/GetSchedulerSettings` · **Auth:** Admin · **Rate limit:** default/min

Reads the meeting-scheduler settings: the weekly windows a member
may book into, the lengths on offer, the clearance between
meetings, and the zone all of it is quoted in.

**Request** — [`GetSchedulerSettingsRequest`](#getschedulersettingsrequest)

_No fields; send `{}`._

**Response** — [`GetSchedulerSettingsResponse`](#getschedulersettingsresponse)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `settings` | [`SchedulerSettings`](#schedulersettings) | object |  | Current settings. |
| `calendarConnected` | `bool` | boolean |  | False when the calendar provider is not connected or unreachable, so the surface can say booking is off rather than implying these windows are live. |
| `calendarStatus` | `string` | string |  | Why the calendar is not usable, when calendar_connected is false. |

<details><summary>Example request body</summary>

```json
{}
```

</details>

### AdminService.SetSchedulerSettings

`POST /api/career.v1.AdminService/SetSchedulerSettings` · **Auth:** Admin · **Rate limit:** default/min

Replaces the meeting-scheduler settings (stored in app_settings;
the api caches them for 15 s). Validated server-side and refused
whole rather than in part, because a half-applied calendar is
worse than an unchanged one. Existing bookings are never moved:
narrowing the windows stops new bookings, it does not cancel.

**Request** — [`SetSchedulerSettingsRequest`](#setschedulersettingsrequest)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `settings` | [`SchedulerSettings`](#schedulersettings) | object |  | The settings to store. |

**Response** — [`SetSchedulerSettingsResponse`](#setschedulersettingsresponse)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `settings` | [`SchedulerSettings`](#schedulersettings) | object |  | Stored settings. |

<details><summary>Example request body</summary>

```json
{
  "settings": {
    "zone": "string",
    "durationMinutes": [
      0
    ],
    "gapMinutes": 0,
    "stepMinutes": 0,
    "maxPerDay": 0,
    "leadHours": 0,
    "horizonDays": 0,
    "windows": [
      {
        "weekday": 0,
        "startMinutes": 0,
        "endMinutes": 0
      }
    ]
  }
}
```

</details>

### AdminService.ListQaEntries

`POST /api/career.v1.AdminService/ListQaEntries` · **Auth:** Admin · **Rate limit:** default/min

Lists the Q&A bank: the owner's own answers, served verbatim by
Ask Roger with no model involved.

**Request** — [`ListQaEntriesRequest`](#listqaentriesrequest)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `includeDisabled` | `bool` | boolean |  | Include entries that are not enabled. False for anything member-facing. |

**Response** — [`ListQaEntriesResponse`](#listqaentriesresponse)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `entries` | [`QaEntry`](#qaentry)[] | array of object |  | Entries. |
| `awaitingEmbedding` | `int32` | number |  | Phrasings still waiting for an embedding across the whole bank. A non-zero count means part of the bank cannot match yet. |

<details><summary>Example request body</summary>

```json
{
  "includeDisabled": true
}
```

</details>

### AdminService.CreateQaEntry

`POST /api/career.v1.AdminService/CreateQaEntry` · **Auth:** Admin · **Rate limit:** default/min

Writes a new bank entry along with its canonical phrasing. The
entry is unreachable until the embedding job has given its
phrasings vectors, which happens within five minutes.

**Request** — [`CreateQaEntryRequest`](#createqaentryrequest)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `question` | `string` | string | `string: min_len: 1 max_len: 500` | The question. |
| `answer` | `string` | string | `string: min_len: 1 max_len: 8000` | The answer, served verbatim. |
| `sources` | [`QaSource`](#qasource)[] | array of object |  | Sources to show beneath it. |
| `tags` | `string`[] | array of string |  | Tags. |
| `coversRestricted` | `bool` | boolean |  | Whether this deliberately answers an otherwise-refused topic. |
| `enabled` | `bool` | boolean |  | Whether to approve it now. |
| `phrasings` | `string`[] | array of string |  | Extra ways of asking it; the question itself is added automatically. |

**Response** — [`CreateQaEntryResponse`](#createqaentryresponse)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `id` | `string` | string |  | Entry id (numeric, stringified). |

<details><summary>Example request body</summary>

```json
{
  "question": "string",
  "answer": "string",
  "sources": [
    {
      "title": "string",
      "path": "string"
    }
  ],
  "tags": [
    "string"
  ],
  "coversRestricted": true,
  "enabled": true,
  "phrasings": [
    "string"
  ]
}
```

</details>

### AdminService.UpdateQaEntry

`POST /api/career.v1.AdminService/UpdateQaEntry` · **Auth:** Admin · **Rate limit:** default/min

Replaces an entry's editable fields. Changing the question clears
the canonical phrasing's vector, so the entry stops matching the
old wording immediately and matches the new one once re-embedded.

**Request** — [`UpdateQaEntryRequest`](#updateqaentryrequest)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `id` | `string` | string | `string: min_len: 1 max_len: 64` | Entry to change. |
| `question` | `string` | string | `string: min_len: 1 max_len: 500` | The question. Changing it clears the canonical phrasing's vector. |
| `answer` | `string` | string | `string: min_len: 1 max_len: 8000` | The answer. |
| `sources` | [`QaSource`](#qasource)[] | array of object |  | Sources. |
| `tags` | `string`[] | array of string |  | Tags. |
| `coversRestricted` | `bool` | boolean |  | Whether this deliberately answers an otherwise-refused topic. |
| `enabled` | `bool` | boolean |  | Whether it is approved. |

**Response** — [`UpdateQaEntryResponse`](#updateqaentryresponse)

_No fields; send `{}`._

<details><summary>Example request body</summary>

```json
{
  "id": "string",
  "question": "string",
  "answer": "string",
  "sources": [
    {
      "title": "string",
      "path": "string"
    }
  ],
  "tags": [
    "string"
  ],
  "coversRestricted": true,
  "enabled": true
}
```

</details>

### AdminService.SetQaEntryEnabled

`POST /api/career.v1.AdminService/SetQaEntryEnabled` · **Auth:** Admin · **Rate limit:** default/min

Approves or withdraws an entry. Enabling is the approval: a
disabled entry is never matched and never served, which is how a
statement is taken back without losing what it said.

**Request** — [`SetQaEntryEnabledRequest`](#setqaentryenabledrequest)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `id` | `string` | string | `string: min_len: 1 max_len: 64` | Entry to approve or withdraw. |
| `enabled` | `bool` | boolean |  | True approves it. |

**Response** — [`SetQaEntryEnabledResponse`](#setqaentryenabledresponse)

_No fields; send `{}`._

<details><summary>Example request body</summary>

```json
{
  "id": "string",
  "enabled": true
}
```

</details>

### AdminService.DeleteQaEntry

`POST /api/career.v1.AdminService/DeleteQaEntry` · **Auth:** Admin · **Rate limit:** default/min

Deletes an entry and its phrasings.

**Request** — [`DeleteQaEntryRequest`](#deleteqaentryrequest)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `id` | `string` | string | `string: min_len: 1 max_len: 64` | Entry to delete. |

**Response** — [`DeleteQaEntryResponse`](#deleteqaentryresponse)

_No fields; send `{}`._

<details><summary>Example request body</summary>

```json
{
  "id": "string"
}
```

</details>

### AdminService.AddQaPhrasing

`POST /api/career.v1.AdminService/AddQaPhrasing` · **Auth:** Admin · **Rate limit:** default/min

Adds another way of asking an existing entry's question. Matching
runs over every phrasing, so variants are how one answer covers the
several ways people ask for it.

**Request** — [`AddQaPhrasingRequest`](#addqaphrasingrequest)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `entryId` | `string` | string | `string: min_len: 1 max_len: 64` | Entry it belongs to. |
| `text` | `string` | string | `string: min_len: 1 max_len: 500` | The wording. |

**Response** — [`AddQaPhrasingResponse`](#addqaphrasingresponse)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `id` | `string` | string |  | Phrasing id (numeric, stringified). |

<details><summary>Example request body</summary>

```json
{
  "entryId": "string",
  "text": "string"
}
```

</details>

### AdminService.DeleteQaPhrasing

`POST /api/career.v1.AdminService/DeleteQaPhrasing` · **Auth:** Admin · **Rate limit:** default/min

Removes one variant phrasing. The canonical phrasing cannot be
removed: it is the entry's own question.

**Request** — [`DeleteQaPhrasingRequest`](#deleteqaphrasingrequest)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `entryId` | `string` | string | `string: min_len: 1 max_len: 64` | Entry it belongs to. |
| `phrasingId` | `string` | string | `string: min_len: 1 max_len: 64` | Phrasing to remove. The canonical one cannot be removed. |

**Response** — [`DeleteQaPhrasingResponse`](#deleteqaphrasingresponse)

_No fields; send `{}`._

<details><summary>Example request body</summary>

```json
{
  "entryId": "string",
  "phrasingId": "string"
}
```

</details>

### AdminService.GetCalendarConnectURL

`POST /api/career.v1.AdminService/GetCalendarConnectURL` · **Auth:** Admin · **Rate limit:** default/min

Returns the Google consent URL the owner visits to connect his
calendar, carrying a signed, short-lived state so the callback
cannot be driven by anyone else.

**Request** — [`GetCalendarConnectURLRequest`](#getcalendarconnecturlrequest)

_No fields; send `{}`._

**Response** — [`GetCalendarConnectURLResponse`](#getcalendarconnecturlresponse)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `url` | `string` | string |  | The full consent URL, including the signed state. |

<details><summary>Example request body</summary>

```json
{}
```

</details>

### AdminService.ConnectCalendar

`POST /api/career.v1.AdminService/ConnectCalendar` · **Auth:** Admin · **Rate limit:** default/min

Completes the handshake: exchanges the authorisation code for a
refresh token and stores it encrypted at rest. The code is
single-use and the state is verified before anything is stored.

**Request** — [`ConnectCalendarRequest`](#connectcalendarrequest)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `code` | `string` | string | `string: min_len: 1` | The one-time code from the callback's query string. |
| `state` | `string` | string | `string: min_len: 1` | The state from the callback, verified against the one issued. |

**Response** — [`ConnectCalendarResponse`](#connectcalendarresponse)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `status` | [`CalendarStatus`](#calendarstatus) | object |  | Current status after connecting. |

<details><summary>Example request body</summary>

```json
{
  "code": "string",
  "state": "string"
}
```

</details>

### AdminService.GetCalendarStatus

`POST /api/career.v1.AdminService/GetCalendarStatus` · **Auth:** Admin · **Rate limit:** default/min

Reads the calendar connection: which account, when it was
connected, and whether it is currently working.

**Request** — [`GetCalendarStatusRequest`](#getcalendarstatusrequest)

_No fields; send `{}`._

**Response** — [`GetCalendarStatusResponse`](#getcalendarstatusresponse)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `status` | [`CalendarStatus`](#calendarstatus) | object |  | Current status. |

<details><summary>Example request body</summary>

```json
{}
```

</details>

### AdminService.DisconnectCalendar

`POST /api/career.v1.AdminService/DisconnectCalendar` · **Auth:** Admin · **Rate limit:** default/min

Forgets the stored credential. Booking stops immediately; existing
meetings are left alone, on the calendar and in this application.

**Request** — [`DisconnectCalendarRequest`](#disconnectcalendarrequest)

_No fields; send `{}`._

**Response** — [`DisconnectCalendarResponse`](#disconnectcalendarresponse)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `status` | [`CalendarStatus`](#calendarstatus) | object |  | Current status. |

<details><summary>Example request body</summary>

```json
{}
```

</details>

### AdminService.ListMeetings

`POST /api/career.v1.AdminService/ListMeetings` · **Auth:** Admin · **Rate limit:** default/min

Lists booked meetings, soonest first, so the owner can see what has
been taken without opening Google. Cancelling here frees the time
and removes the calendar event.

**Request** — [`ListMeetingsRequest`](#listmeetingsrequest)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `includePast` | `bool` | boolean |  | Include meetings that have already happened or been cancelled. |

**Response** — [`ListMeetingsResponse`](#listmeetingsresponse)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `meetings` | [`AdminMeeting`](#adminmeeting)[] | array of object |  | Meetings, soonest first. |
| `zone` | `string` | string |  | IANA zone the times should be rendered in. |

<details><summary>Example request body</summary>

```json
{
  "includePast": true
}
```

</details>

### AdminService.CancelMeetingAsAdmin

`POST /api/career.v1.AdminService/CancelMeetingAsAdmin` · **Auth:** Admin · **Rate limit:** default/min

Cancels a meeting on the member's behalf and frees the slot.

**Request** — [`CancelMeetingAsAdminRequest`](#cancelmeetingasadminrequest)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `id` | `int64` | string (decimal) | `int64: gt: 0` | Which meeting to cancel. |

**Response** — [`CancelMeetingAsAdminResponse`](#cancelmeetingasadminresponse)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `meeting` | [`AdminMeeting`](#adminmeeting) | object |  | The cancelled meeting. |

<details><summary>Example request body</summary>

```json
{
  "id": "0"
}
```

</details>

### AdminService.GetJdSubmissionLimit

`POST /api/career.v1.AdminService/GetJdSubmissionLimit` · **Auth:** Admin · **Rate limit:** default/min

Reads how many postings one member may submit per rolling day.

**Request** — [`GetJdSubmissionLimitRequest`](#getjdsubmissionlimitrequest)

_No fields; send `{}`._

**Response** — [`GetJdSubmissionLimitResponse`](#getjdsubmissionlimitresponse)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `limit` | `int32` | number |  | Postings one member may submit per rolling window. |
| `windowHours` | `int32` | number |  | How long the window is, in hours. |

<details><summary>Example request body</summary>

```json
{}
```

</details>

### AdminService.SetJdSubmissionLimit

`POST /api/career.v1.AdminService/SetJdSubmissionLimit` · **Auth:** Admin · **Rate limit:** default/min

Sets how many postings one member may submit per rolling day
(stored in app_settings; the api caches it for 15 s). Takes effect
for the next submission within seconds. A member already over a new
lower limit is not refunded and not penalised: they simply wait for
their oldest submission to age out.

**Request** — [`SetJdSubmissionLimitRequest`](#setjdsubmissionlimitrequest)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `limit` | `int32` | number | `int32: lte: 100 gte: 0` | Postings one member may submit per rolling window. 0 removes the cap, which on a box that reviews one posting an hour means one member with a script can fill the queue indefinitely. |

**Response** — [`SetJdSubmissionLimitResponse`](#setjdsubmissionlimitresponse)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `limit` | `int32` | number |  | Stored limit. |
| `windowHours` | `int32` | number |  | How long the window is, in hours. |

<details><summary>Example request body</summary>

```json
{
  "limit": 0
}
```

</details>

## SystemService

Version and governance status.

| Method | Path | Auth | Rate limit /min | Request → Response | Summary |
|---|---|---|---|---|---|
| [`GetVersion`](#systemservice-getversion) | `/api/career.v1.SystemService/GetVersion` | Public | default | `GetVersionRequest` → `GetVersionResponse` | Returns the deployed version and build metadata. |
| [`GetGovernanceStatus`](#systemservice-getgovernancestatus) | `/api/career.v1.SystemService/GetGovernanceStatus` | Public | default | `GetGovernanceStatusRequest` → `GetGovernanceStatusResponse` | Returns the governance status shown on the public "How this site was built" page: UxTS frameworks, spec counts, last verification, pass rate, and hash-integrity summary, read from the reports CI publishes. |
| [`GetReviewerStatus`](#systemservice-getreviewerstatus) | `/api/career.v1.SystemService/GetReviewerStatus` | Public | default | `GetReviewerStatusRequest` → `GetReviewerStatusResponse` | Returns how the JD reviewer is currently measuring, for the public "How Ask Roger works" page: agreement with the owner's own grading, and the last evaluation of the fixed posting set. |

### SystemService.GetVersion

`POST /api/career.v1.SystemService/GetVersion` · **Auth:** Public · **Rate limit:** default/min

Returns the deployed version and build metadata.

**Request** — [`GetVersionRequest`](#getversionrequest)

_No fields; send `{}`._

**Response** — [`GetVersionResponse`](#getversionresponse)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `version` | `string` | string |  | Semantic version, e.g. `0.4.0`. |
| `commit` | `string` | string |  | Git commit SHA. |
| `builtAt` | `Timestamp` | string (RFC 3339, UTC) |  | Build time. |
| `goVersion` | `string` | string |  | Go toolchain version. |
| `personaVersion` | `string` | string |  | Active persona version. |

<details><summary>Example request body</summary>

```json
{}
```

</details>

### SystemService.GetGovernanceStatus

`POST /api/career.v1.SystemService/GetGovernanceStatus` · **Auth:** Public · **Rate limit:** default/min

Returns the governance status shown on the public "How this site was
built" page: UxTS frameworks, spec counts, last verification, pass rate,
and hash-integrity summary, read from the reports CI publishes.

**Request** — [`GetGovernanceStatusRequest`](#getgovernancestatusrequest)

_No fields; send `{}`._

**Response** — [`GetGovernanceStatusResponse`](#getgovernancestatusresponse)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `frameworks` | [`FrameworkStatus`](#frameworkstatus)[] | array of object |  | Frameworks in matrix order. |
| `commit` | `string` | string |  | Commit the reports were produced from. |
| `publishedAt` | `Timestamp` | string (RFC 3339, UTC) |  | When the summary was published. |

<details><summary>Example request body</summary>

```json
{}
```

</details>

### SystemService.GetReviewerStatus

`POST /api/career.v1.SystemService/GetReviewerStatus` · **Auth:** Public · **Rate limit:** default/min

Returns how the JD reviewer is currently measuring, for the public
"How Ask Roger works" page: agreement with the owner's own grading,
and the last evaluation of the fixed posting set. Read from the
same views the admin gate reads, so the public page cannot quote a
number the owner is not also looking at.

**Request** — [`GetReviewerStatusRequest`](#getreviewerstatusrequest)

_No fields; send `{}`._

**Response** — [`GetReviewerStatusResponse`](#getreviewerstatusresponse)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `graded` | `int32` | number |  | Verdicts the owner has graded and that could be graded (he can also answer "not enough evidence to judge", which is excluded here). |
| `agreed` | `int32` | number |  | Of those, how many he agreed with. |
| `agreementPct` | `double` | number |  | Agreement as a percentage, to one decimal place. |
| `hardDisagreements` | `int32` | number |  | Disagreements where the model said met and he said unmet, or the reverse. Counted apart from the softer kind because they mean the model was wrong rather than unsure. |
| `tooHarsh` | `int32` | number |  | Of the hard disagreements, how many were the model refusing to credit something he can evidence. The opposite direction, crediting what he cannot evidence, is the one that would matter to an employer. |
| `tooGenerous` | `int32` | number |  | Of the hard disagreements, how many were the model crediting something he says is not evidenced. |
| `postings` | `int32` | number |  | Postings in the fixed evaluation set. |
| `postingsRandom` | `int32` | number |  | How many of those were drawn at random from job boards rather than chosen by the owner. |
| `scored` | `int32` | number |  | Postings scored in the last completed evaluation. |
| `gateCorrect` | `int32` | number |  | How many landed on the side the owner said they should. |
| `inversions` | `int32` | number |  | Pairs where a posting he said he could not do outscored one he said he could. Moving the threshold cannot fix one of these. |
| `margin` | `double` | number |  | _(oneof `_margin`)_ The gap between the two groups. Absent when one side is empty. |
| `evaluatedAt` | `Timestamp` | string (RFC 3339, UTC) |  | When that evaluation ran. |
| `model` | `string` | string |  | The model that produced it. |
| `bands` | [`JdFitBandsPublic`](#jdfitbandspublic) | object |  | The five fit bands in force, so a page can quote the real thresholds without a session. Without these an anonymous reader is shown numbers derived from an environment default, which are right only until the owner edits the bands. |
| `comparison` | [`ReviewerComparisonRow`](#reviewercomparisonrow)[] | array of object |  | Every posting in the last completed evaluation beside its score in the evaluation before it. Empty until two have completed. |

<details><summary>Example request body</summary>

```json
{}
```

</details>

## DecisionTestService

Runs one sitting of the decision test.

| Method | Path | Auth | Rate limit /min | Request → Response | Summary |
|---|---|---|---|---|---|
| [`StartSession`](#decisiontestservice-startsession) | `/api/career.v1.DecisionTestService/StartSession` | Public | default | `StartSessionRequest` → `StartSessionResponse` | Opens a session and returns the practice block. |
| [`GetBlock`](#decisiontestservice-getblock) | `/api/career.v1.DecisionTestService/GetBlock` | Public | default | `GetBlockRequest` → `GetBlockResponse` | Returns the next block: the number to memorise and its six questions. |
| [`SubmitAnswer`](#decisiontestservice-submitanswer) | `/api/career.v1.DecisionTestService/SubmitAnswer` | Public | default | `SubmitAnswerRequest` → `SubmitAnswerResponse` | Records one answer and grades it server-side. |
| [`SubmitRecall`](#decisiontestservice-submitrecall) | `/api/career.v1.DecisionTestService/SubmitRecall` | Public | default | `SubmitRecallRequest` → `SubmitRecallResponse` | Records the digits returned at the end of a block, scored by failure type rather than pass or fail. |
| [`FinishSession`](#decisiontestservice-finishsession) | `/api/career.v1.DecisionTestService/FinishSession` | Public | default | `FinishSessionRequest` → `FinishSessionResponse` | Closes the session. |

### DecisionTestService.StartSession

`POST /api/career.v1.DecisionTestService/StartSession` · **Auth:** Public · **Rate limit:** default/min

Opens a session and returns the practice block. Called when the
participant presses start, which is also the gesture that unlocks
audio in the browser.

**Request** — [`StartSessionRequest`](#startsessionrequest)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `intake` | [`Intake`](#intake) | object |  | Demographics, every field optional. |
| `conditions` | [`Conditions`](#conditions) | object |  | Device and setup, measured before the first question. |
| `synthetic` | `bool` | boolean |  | True when an agent is driving the UI rather than a person, so the rows are excluded from analysis by filter. Separate from the instrument version because the most useful agent run is against the exact version production serves. |
| `turnstileToken` | `string` | string | `string: max_len: 2048` | Cloudflare Turnstile response token from the briefing page. Checked on StartSession only, deliberately. The other four decision-test RPCs are public too, but they run inside a timed fifteen-minute sitting that has no resume; putting a challenge in front of SubmitAnswer would end a volunteer's run to stop a bot that already got past the start. This is the public endpoint that creates state: a dt_sessions row, a draw from the item bank, and a slot in a sample whose size is the whole point of the exercise. Volunteers are the scarce resource here, so padding the sample with machine runs costs more than the rows do. A synthetic run is the owner's own fixture draw, never comes from a browser, and is not challenged. |

**Response** — [`StartSessionResponse`](#startsessionresponse)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `sessionKey` | `string` | string |  | Opaque handle for the rest of the run. Not a database id. |
| `practice` | [`Block`](#block) | object |  | The practice block, which carries the tick so a participant hears it before anything is scored. |
| `blockCount` | `int32` | number |  | How many scored blocks follow. |
| `questionCount` | `int32` | number |  | How many scored questions in total, for the progress counter. |
| `timings` | [`Timings`](#timings) | object |  | The timings in force for this run. |
| `timerVisible` | `bool` | boolean |  | Whether this run shows a per-question countdown. Assigned by the server as a coin flip, never chosen by the client, because a condition the browser could pick is a condition the participant could pick. |

<details><summary>Example request body</summary>

```json
{
  "intake": {
    "displayName": "string",
    "ageRange": "string",
    "education": "string",
    "occupation": "string",
    "email": "string",
    "wantsResults": true
  },
  "conditions": {
    "audioMode": "string",
    "deviceClass": "string",
    "tapCheckPassed": true,
    "baselineRtMs": 0,
    "baselineRtSdMs": 0
  },
  "synthetic": true,
  "turnstileToken": "string"
}
```

</details>

### DecisionTestService.GetBlock

`POST /api/career.v1.DecisionTestService/GetBlock` · **Auth:** Public · **Rate limit:** default/min

Returns the next block: the number to memorise and its six
questions. Blocks are served one at a time so the client never
holds the whole test.

**Request** — [`GetBlockRequest`](#getblockrequest)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `sessionKey` | `string` | string | `string: max_len: 64` | From StartSessionResponse. |
| `blockNo` | `int32` | number | `int32: lte: 5 gte: 1` | One-based. Block five returns to block one's difficulty and is the fatigue control. |

**Response** — [`GetBlockResponse`](#getblockresponse)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `block` | [`Block`](#block) | object |  | The block. |

<details><summary>Example request body</summary>

```json
{
  "sessionKey": "string",
  "blockNo": 0
}
```

</details>

### DecisionTestService.SubmitAnswer

`POST /api/career.v1.DecisionTestService/SubmitAnswer` · **Auth:** Public · **Rate limit:** default/min

Records one answer and grades it server-side. The response confirms
receipt and says nothing about correctness.

**Request** — [`SubmitAnswerRequest`](#submitanswerrequest)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `sessionKey` | `string` | string | `string: max_len: 64` | From StartSessionResponse. |
| `blockNo` | `int32` | number | `int32: lte: 5 gte: 1` | Which block this answer belongs to. |
| `positionOverall` | `int32` | number | `int32: gte: 1` | Position in the whole test, one-based. |
| `chosenIndex` | `int32` | number | `int32: gte: -1` | Index into the question's options, or -1 when the question expired unanswered. Expiry is its own outcome rather than an error, because a timeout under load is a result. |
| `latencyMs` | `int32` | number | `int32: gte: 0` | Milliseconds from the question appearing to the answer committed. |
| `confidence` | `int32` | number | `int32: lte: 100 gte: 0` | The participant's own rating, 0 to 100, on every question. Error rate alone cannot answer a question about being wrong *and* sure. |

**Response** — [`SubmitAnswerResponse`](#submitanswerresponse)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `stored` | `bool` | boolean |  | True when the answer was stored. Never says whether it was right. |

<details><summary>Example request body</summary>

```json
{
  "sessionKey": "string",
  "blockNo": 0,
  "positionOverall": 0,
  "chosenIndex": 0,
  "latencyMs": 0,
  "confidence": 0
}
```

</details>

### DecisionTestService.SubmitRecall

`POST /api/career.v1.DecisionTestService/SubmitRecall` · **Auth:** Public · **Rate limit:** default/min

Records the digits returned at the end of a block, scored by
failure type rather than pass or fail.

**Request** — [`SubmitRecallRequest`](#submitrecallrequest)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `sessionKey` | `string` | string | `string: max_len: 64` | From StartSessionResponse. |
| `blockNo` | `int32` | number | `int32: lte: 5 gte: 1` | Which block is being closed. |
| `digits` | `string` | string | `string: max_len: 16` | What the participant typed, empty when the step expired. |
| `latencyMs` | `int32` | number | `int32: gte: 0` | Milliseconds spent on the recall step. |

**Response** — [`SubmitRecallResponse`](#submitrecallresponse)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `stored` | `bool` | boolean |  | True when the recall was stored. |

<details><summary>Example request body</summary>

```json
{
  "sessionKey": "string",
  "blockNo": 0,
  "digits": "string",
  "latencyMs": 0
}
```

</details>

### DecisionTestService.FinishSession

`POST /api/career.v1.DecisionTestService/FinishSession` · **Auth:** Public · **Rate limit:** default/min

Closes the session. A session that is never finished stays
abandoned, which is kept rather than deleted because where people
stop measures the fifteen-minute burden.

**Request** — [`FinishSessionRequest`](#finishsessionrequest)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `sessionKey` | `string` | string | `string: max_len: 64` | From StartSessionResponse. |
| `recallStrategy` | `string` | string | `string: max_len: 16` | Whether the participant converted the number at encoding or carried it and transformed at recall. Asked in the debrief because the two produce different loads during the questions, which turns an uncontrolled variable into a recorded one. |

**Response** — [`FinishSessionResponse`](#finishsessionresponse)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `correct` | `int32` | number |  | How many of the thirty were answered correctly. The only figure a participant is ever shown, and never item by item. |
| `total` | `int32` | number |  | How many were scored, so the figure reads as "N of M". |

<details><summary>Example request body</summary>

```json
{
  "sessionKey": "string",
  "recallStrategy": "string"
}
```

</details>

## HiringService

Requirements as editable, versioned rows, the match record a run
produced, the override of a judgment, the follow-up questions to the
candidate, and the settings the framework reads.

| Method | Path | Auth | Rate limit /min | Request → Response | Summary |
|---|---|---|---|---|---|
| [`ListRequirements`](#hiringservice-listrequirements) | `/api/career.v1.HiringService/ListRequirements` | Admin | default | `ListRequirementsRequest` → `ListRequirementsResponse` | Lists a role's requirements in reading order: the released version of each, any pending draft beside it, and the retired versions when asked for. |
| [`UpdateRequirement`](#hiringservice-updaterequirement) | `/api/career.v1.HiringService/UpdateRequirement` | Admin | default | `UpdateRequirementRequest` → `UpdateRequirementResponse` | Saves an edit to a requirement as a new version, with the editor and a required reason. |
| [`ReleaseRequirements`](#hiringservice-releaserequirements) | `/api/career.v1.HiringService/ReleaseRequirements` | Admin | default | `ReleaseRequirementsRequest` → `ReleaseRequirementsResponse` | Releases every pending draft of a role, each replacing the version it was edited from, and starts a run that judges the released list without extracting the posting again. |
| [`GetHiringSettings`](#hiringservice-gethiringsettings) | `/api/career.v1.HiringService/GetHiringSettings` | Admin | default | `GetHiringSettingsRequest` → `GetHiringSettingsResponse` | Reads the framework's settings: the share of its weight a preferred requirement counts at. |
| [`SetHiringSettings`](#hiringservice-sethiringsettings) | `/api/career.v1.HiringService/SetHiringSettings` | Admin | default | `SetHiringSettingsRequest` → `SetHiringSettingsResponse` | Sets the framework's settings (stored in app_settings; the api caches them for 15 s). |
| [`GetMatchRecord`](#hiringservice-getmatchrecord) | `/api/career.v1.HiringService/GetMatchRecord` | Member | default | `GetMatchRecordRequest` → `GetMatchRecordResponse` | Reads the match record of one run of a submitted posting: the three numbers and two shares, each requirement version judged, and each judgment with its basis, what is missing, the evidence cited, what the code rules changed, whether a keyword screen would have found it, and, for an admin, any override. |
| [`OverrideJudgment`](#hiringservice-overridejudgment) | `/api/career.v1.HiringService/OverrideJudgment` | Admin | default | `OverrideJudgmentRequest` → `OverrideJudgmentResponse` | Sets, replaces or withdraws a person's override of one judgment (FSD FR-HF-08). |
| [`WriteReviewResume`](#hiringservice-writereviewresume) | `/api/career.v1.HiringService/WriteReviewResume` | Admin | default | `WriteReviewResumeRequest` → `WriteReviewResumeResponse` | Asks for the tailored résumé to be written on a run's verdicts as they stand after review (FSD FR-HF-08). |
| [`ListClarificationRequests`](#hiringservice-listclarificationrequests) | `/api/career.v1.HiringService/ListClarificationRequests` | Admin | default | `ListClarificationRequestsRequest` → `ListClarificationRequestsResponse` | Lists the questionnaires put to the candidate, newest first: which posting each belongs to, how many questions it holds and how many are still open, and by when (FSD FR-HF-13, FR-HF-22). |
| [`GetClarificationRequest`](#hiringservice-getclarificationrequest) | `/api/career.v1.HiringService/GetClarificationRequest` | Admin | default | `GetClarificationRequestRequest` → `GetClarificationRequestResponse` | Reads one questionnaire as the candidate answers it: for each question the posting's own words for the requirement, the question, and the inputs it offers with any answer already saved. |
| [`RequestClarification`](#hiringservice-requestclarification) | `/api/career.v1.HiringService/RequestClarification` | Admin | default | `RequestClarificationRequest` → `RequestClarificationResponse` | Writes the follow-up questions for every requirement the newest run of a posting left unresolved, at the candidate's own request (FSD FR-HF-13): one question per requirement, none for a requirement already asked about or answered. |
| [`AnswerClarificationItem`](#hiringservice-answerclarificationitem) | `/api/career.v1.HiringService/AnswerClarificationItem` | Admin | default | `AnswerClarificationItemRequest` → `AnswerClarificationItemResponse` | Saves the candidate's answer to one question: an answer, "I have not done this", or "prefer not to answer" (FSD FR-HF-14). |
| [`SubmitClarificationAnswers`](#hiringservice-submitclarificationanswers) | `/api/career.v1.HiringService/SubmitClarificationAnswers` | Admin | default | `SubmitClarificationAnswersRequest` → `SubmitClarificationAnswersResponse` | Submits a questionnaire once every question is answered or explicitly left, which closes it to further answers and starts the run that judges the answered requirements again, carries every other judgment forward, and gives the posting its fit (FSD FR-HF-14, FR-HF-22). |
| [`WithdrawClarificationAnswer`](#hiringservice-withdrawclarificationanswer) | `/api/career.v1.HiringService/WithdrawClarificationAnswer` | Admin | default | `WithdrawClarificationAnswerRequest` → `WithdrawClarificationAnswerResponse` | Takes an answer back (FSD FR-HF-14). |

### HiringService.ListRequirements

`POST /api/career.v1.HiringService/ListRequirements` · **Auth:** Admin · **Rate limit:** default/min

Lists a role's requirements in reading order: the released version
of each, any pending draft beside it, and the retired versions when
asked for. The role is named directly or by the submitted posting
it was created from.

**Request** — [`ListRequirementsRequest`](#listrequirementsrequest)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `roleId` | `string` | string | `string: max_len: 64` | The role's id. |
| `submissionId` | `string` | string | `string: max_len: 32` | The submitted posting's id, as /admin/jd shows it. |
| `includeRetired` | `bool` | boolean |  | Also return retired versions, so an editor can show what changed. |

**Response** — [`ListRequirementsResponse`](#listrequirementsresponse)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `roleId` | `string` | string |  | The role's id; empty when the posting has no requirement rows yet, which is a posting last scored before the hiring tables began. |
| `requirements` | [`Requirement`](#requirement)[] | array of object |  | The versions, in reading order: by requirement, then by version. |
| `pendingDrafts` | `int32` | number |  | How many drafts are waiting to be released. |
| `humanEdited` | `bool` | boolean |  | Whether a person has edited any current requirement. Once true, a run judges the released list and never extracts over it. |
| `types` | [`VocabCode`](#vocabcode)[] | array of object |  | The `requirement_type` codes an editor may choose from. |
| `classes` | [`VocabCode`](#vocabcode)[] | array of object |  | The `requirement_class` codes. |
| `scopeUnits` | [`VocabCode`](#vocabcode)[] | array of object |  | The `scope_unit` codes. |
| `credentialLevels` | [`VocabCode`](#vocabcode)[] | array of object |  | The `credential_level` codes. |
| `relationshipKinds` | [`VocabCode`](#vocabcode)[] | array of object |  | The `relationship_kind` codes. |

<details><summary>Example request body</summary>

```json
{
  "roleId": "string",
  "submissionId": "string",
  "includeRetired": true
}
```

</details>

### HiringService.UpdateRequirement

`POST /api/career.v1.HiringService/UpdateRequirement` · **Auth:** Admin · **Rate limit:** default/min

Saves an edit to a requirement as a new version, with the editor
and a required reason. The version edited must be the current one:
the pending draft when there is one, otherwise the released
version. The new version is a draft; the released version stays
what a run judges until the drafts are released. Fields left out of
the patch are carried over, and thresholds, the evidence standard
and the equivalence notes are derived again from a reworded
requirement unless a person had set them.

**Request** — [`UpdateRequirementRequest`](#updaterequirementrequest)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `requirementId` | `string` | string | `string: min_len: 1 max_len: 64` | The version being edited: the pending draft when there is one, otherwise the released version. |
| `patch` | [`RequirementPatch`](#requirementpatch) | object | `required: true` | What to change. |
| `editReason` | `string` | string | `string: min_len: 1 max_len: 500` | Why. Required; it is what makes an edit usable for calibration. |

**Response** — [`UpdateRequirementResponse`](#updaterequirementresponse)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `requirement` | [`Requirement`](#requirement) | object |  | The draft the edit created. |

<details><summary>Example request body</summary>

```json
{
  "requirementId": "string",
  "patch": {
    "text": "string",
    "type": "string",
    "requirementClass": "string",
    "weight": 0,
    "thresholds": {
      "minYears": 0.5,
      "recencyYears": 0.5,
      "minScope": {},
      "credentialLevel": "string",
      "credentialField": "string",
      "relationshipKind": "string"
    },
    "evidenceStandard": "string",
    "equivalenceNotes": "string",
    "equivalency": "string",
    "alternatives": {
      "values": [
        "string"
      ]
    },
    "namedParties": {
      "values": [
        "string"
      ]
    }
  },
  "editReason": "string"
}
```

</details>

### HiringService.ReleaseRequirements

`POST /api/career.v1.HiringService/ReleaseRequirements` · **Auth:** Admin · **Rate limit:** default/min

Releases every pending draft of a role, each replacing the version
it was edited from, and starts a run that judges the released list
without extracting the posting again. With no draft pending it is
how a re-judge of the list as it stands is asked for. Refused while
the posting is already being scored.

**Request** — [`ReleaseRequirementsRequest`](#releaserequirementsrequest)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `roleId` | `string` | string | `string: min_len: 1 max_len: 64` | The role's id. |

**Response** — [`ReleaseRequirementsResponse`](#releaserequirementsresponse)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `released` | [`Requirement`](#requirement)[] | array of object |  | The versions released by this call; empty when no draft was pending. |
| `runStarted` | `bool` | boolean |  | Whether a run judging the released list was started. False when the reviewer is not wired, as in development without a model. |
| `submissionId` | `string` | string |  | The submitted posting the run belongs to, for following its progress on /admin/jd. |

<details><summary>Example request body</summary>

```json
{
  "roleId": "string"
}
```

</details>

### HiringService.GetHiringSettings

`POST /api/career.v1.HiringService/GetHiringSettings` · **Auth:** Admin · **Rate limit:** default/min

Reads the framework's settings: the share of its weight a preferred
requirement counts at.

**Request** — [`GetHiringSettingsRequest`](#gethiringsettingsrequest)

_No fields; send `{}`._

**Response** — [`GetHiringSettingsResponse`](#gethiringsettingsresponse)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `settings` | [`HiringSettings`](#hiringsettings) | object |  | Current settings. |

<details><summary>Example request body</summary>

```json
{}
```

</details>

### HiringService.SetHiringSettings

`POST /api/career.v1.HiringService/SetHiringSettings` · **Auth:** Admin · **Rate limit:** default/min

Sets the framework's settings (stored in app_settings; the api
caches them for 15 s). Takes effect for the next run; a record
already written keeps the fraction it was computed with.

**Request** — [`SetHiringSettingsRequest`](#sethiringsettingsrequest)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `settings` | [`HiringSettings`](#hiringsettings) | object | `required: true` | The settings to store. |

**Response** — [`SetHiringSettingsResponse`](#sethiringsettingsresponse)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `settings` | [`HiringSettings`](#hiringsettings) | object |  | Stored settings. |

<details><summary>Example request body</summary>

```json
{
  "settings": {
    "preferredFraction": 0.5,
    "clarificationAuto": true,
    "clarificationDays": 0
  }
}
```

</details>

### HiringService.GetMatchRecord

`POST /api/career.v1.HiringService/GetMatchRecord` · **Auth:** Member · **Rate limit:** default/min

Reads the match record of one run of a submitted posting: the three
numbers and two shares, each requirement version judged, and each
judgment with its basis, what is missing, the evidence cited, what
the code rules changed, whether a keyword screen would have found
it, and, for an admin, any override. Open to the member who
submitted the posting and to an admin; anyone else gets not-found.
With no run named it is the newest run that has a record.

A member is sent the record as the model alone left it: the model's
verdicts as the effective ones, the three numbers computed over
them, and no override. In Phase 0 the only person who can override
is the candidate, and the recruiter who submitted a posting is
shown what the model found, not what the candidate made of it. A
member is also never sent the title of a document that is not
public, or a passage number; no reader is sent a passage's text.
An admin may ask for the record as the member is sent it. The
vocabularies come with the record so a viewer labels codes from the
registry.

**Request** — [`GetMatchRecordRequest`](#getmatchrecordrequest)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `submissionId` | `string` | string | `string: min_len: 1 max_len: 32` | The submitted posting's id. |
| `runId` | `string` | string | `string: max_len: 64` | One run of that posting. Empty reads the newest run that has a record. |
| `asMember` | `bool` | boolean |  | Return the record as the submitting member is sent it, whoever is asking: the model's verdicts, no override, no private titles. An admin sets it to see what a recruiter sees; for a member it changes nothing. |

**Response** — [`GetMatchRecordResponse`](#getmatchrecordresponse)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `record` | [`MatchRecord`](#matchrecord) | object |  | The record. Unset when the posting has no record with judgments, which is a posting last scored before the hiring tables began. |
| `determinations` | [`VocabCode`](#vocabcode)[] | array of object |  | The `determination` codes. |
| `bases` | [`VocabCode`](#vocabcode)[] | array of object |  | The `basis` codes. |
| `uncertainties` | [`VocabCode`](#vocabcode)[] | array of object |  | The `uncertainty` codes. |
| `types` | [`VocabCode`](#vocabcode)[] | array of object |  | The `requirement_type` codes. |
| `classes` | [`VocabCode`](#vocabcode)[] | array of object |  | The `requirement_class` codes. |
| `sourceKinds` | [`VocabCode`](#vocabcode)[] | array of object |  | The `source_kind` codes. |
| `overrideRoles` | [`VocabCode`](#vocabcode)[] | array of object |  | The `override_role` codes a reviewer may act in today. The role reserved for a candidate's dispute is not offered. |
| `canOverride` | `bool` | boolean |  | Whether the caller may override a judgment on this record: an admin, on a record no later run has superseded. |
| `overrideChoices` | [`OverrideChoice`](#overridechoice)[] | array of object |  | The pairs an override may set. Sent when the caller may override. |
| `reviewResume` | [`ReviewResume`](#reviewresume) | object |  | The résumé written after review for this run, when one has been asked for. Sent to admins only. |
| `canWriteReviewResume` | `bool` | boolean |  | Whether a résumé after review may be asked for now. Sent to admins only. |
| `reviewResumeNote` | `string` | string |  | Why a résumé after review is not offered, as a sentence, when the record carries an override and it is not. Sent to admins only. |
| `askableCount` | `int32` | number |  | How many unresolved requirements of this record have no follow-up question yet and could be asked about at the candidate's request. Sent to admins only, and 0 for a record a later run has superseded. |

<details><summary>Example request body</summary>

```json
{
  "submissionId": "string",
  "runId": "string",
  "asMember": true
}
```

</details>

### HiringService.OverrideJudgment

`POST /api/career.v1.HiringService/OverrideJudgment` · **Auth:** Admin · **Rate limit:** default/min

Sets, replaces or withdraws a person's override of one judgment
(FSD FR-HF-08). The record's numbers are computed again from the
effective values; the model's determination and basis stay on the
judgment for the agreement measures, and every call is written to
the decision log with the person, the role they acted in and the
reason. Refused for a requirement that is not judged from documents
(a working-style one), for a run that a later run has superseded,
and for a determination and basis that contradict each other. An
override is carried to the next run of the posting while the
requirement it was set on is unchanged; saving a carried override
again makes it that run's own.

**Request** — [`OverrideJudgmentRequest`](#overridejudgmentrequest)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `judgmentId` | `string` | string | `string: min_len: 1 max_len: 64` | The judgment. |
| `determination` | `string` | string | `string: max_len: 40` | The determination to set. Vocabulary `determination`. Left empty when withdrawing. |
| `basis` | `string` | string | `string: max_len: 40` | The basis to set. Vocabulary `basis`; it must not contradict the determination. Left empty when withdrawing. |
| `reason` | `string` | string | `string: min_len: 1 max_len: 1000` | Why. Required, for an override and for a withdrawal alike. |
| `role` | `string` | string | `string: max_len: 40` | The role the reviewer acts in. Vocabulary `override_role`: hiring_manager, recruiter, system_admin. Left empty when withdrawing. |
| `withdraw` | `bool` | boolean |  | Withdraw the override this judgment carries, so the model's answer is the effective one again. The withdrawal is logged like an override. |

**Response** — [`OverrideJudgmentResponse`](#overridejudgmentresponse)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `record` | [`MatchRecord`](#matchrecord) | object |  | The record with its numbers computed again. |

<details><summary>Example request body</summary>

```json
{
  "judgmentId": "string",
  "determination": "string",
  "basis": "string",
  "reason": "string",
  "role": "string",
  "withdraw": true
}
```

</details>

### HiringService.WriteReviewResume

`POST /api/career.v1.HiringService/WriteReviewResume` · **Auth:** Admin · **Rate limit:** default/min

Asks for the tailored résumé to be written on a run's verdicts as
they stand after review (FSD FR-HF-08). Offered when the run scored
below the résumé gate, so wrote none, and a person's verdicts lift
the score to the gate. The résumé is the owner's alone: it is kept
apart from the submission, shown on the admin page, never emailed,
and never sent to the member who submitted the posting. The call
returns at once with the résumé marked as being written; the write
waits its turn for the model like any review. Asking again replaces
the last one. Refused when the run wrote a résumé of its own, when
the score after review is below the gate, when no verdict has been
set by a person, when a later run has superseded the record, and
while one is already being written.

**Request** — [`WriteReviewResumeRequest`](#writereviewresumerequest)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `runId` | `string` | string | `string: min_len: 1 max_len: 64` | The run whose record the résumé is written from: the newest run of the posting. |

**Response** — [`WriteReviewResumeResponse`](#writereviewresumeresponse)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `reviewResume` | [`ReviewResume`](#reviewresume) | object |  | The résumé's row. |

<details><summary>Example request body</summary>

```json
{
  "runId": "string"
}
```

</details>

### HiringService.ListClarificationRequests

`POST /api/career.v1.HiringService/ListClarificationRequests` · **Auth:** Admin · **Rate limit:** default/min

Lists the questionnaires put to the candidate, newest first: which
posting each belongs to, how many questions it holds and how many
are still open, and by when (FSD FR-HF-13, FR-HF-22). The six
clarification methods are the candidate's side of the loop. In
Phase 0 the candidate is the owner, so they are admin methods; the
level moves to the candidate's own when candidates have accounts.

**Request** — [`ListClarificationRequestsRequest`](#listclarificationrequestsrequest)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `openOnly` | `bool` | boolean |  | Only those still taking answers. |

**Response** — [`ListClarificationRequestsResponse`](#listclarificationrequestsresponse)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `requests` | [`ClarificationRequest`](#clarificationrequest)[] | array of object |  | The questionnaires, without their questions. |

<details><summary>Example request body</summary>

```json
{
  "openOnly": true
}
```

</details>

### HiringService.GetClarificationRequest

`POST /api/career.v1.HiringService/GetClarificationRequest` · **Auth:** Admin · **Rate limit:** default/min

Reads one questionnaire as the candidate answers it: for each
question the posting's own words for the requirement, the question,
and the inputs it offers with any answer already saved. It never
carries a threshold, an evidence standard, a determination or a
score: the candidate is asked what they did, not shown what would
score (FSD FR-HF-13).

**Request** — [`GetClarificationRequestRequest`](#getclarificationrequestrequest)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `clarificationRequestId` | `string` | string | `string: uuid: true` | The questionnaire's id. |

**Response** — [`GetClarificationRequestResponse`](#getclarificationrequestresponse)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `request` | [`ClarificationRequest`](#clarificationrequest) | object |  | The questionnaire. |

<details><summary>Example request body</summary>

```json
{
  "clarificationRequestId": "string"
}
```

</details>

### HiringService.RequestClarification

`POST /api/career.v1.HiringService/RequestClarification` · **Auth:** Admin · **Rate limit:** default/min

Writes the follow-up questions for every requirement the newest run
of a posting left unresolved, at the candidate's own request (FSD
FR-HF-13): one question per requirement, none for a requirement
already asked about or answered. The run keeps the fit it was
given; the questions do not withhold it. Refused when nothing is
left to ask and while the posting is being scored.

**Request** — [`RequestClarificationRequest`](#requestclarificationrequest)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `submissionId` | `string` | string | `string: min_len: 1 max_len: 32` | The submitted posting's id. |

**Response** — [`RequestClarificationResponse`](#requestclarificationresponse)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `request` | [`ClarificationRequest`](#clarificationrequest) | object |  | The questionnaire, with its questions. |
| `added` | `int32` | number |  | How many questions this call added. |

<details><summary>Example request body</summary>

```json
{
  "submissionId": "string"
}
```

</details>

### HiringService.AnswerClarificationItem

`POST /api/career.v1.HiringService/AnswerClarificationItem` · **Auth:** Admin · **Rate limit:** default/min

Saves the candidate's answer to one question: an answer, "I have
not done this", or "prefer not to answer" (FSD FR-HF-14). An answer
is checked against the inputs the question offered and becomes a
piece of evidence in the candidate's own words; saving again
replaces it. Nothing is judged until the answers are submitted.
Refused once the questionnaire is closed.

**Request** — [`AnswerClarificationItemRequest`](#answerclarificationitemrequest)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `clarificationItemId` | `string` | string | `string: uuid: true` | The question's id. |
| `answer` | [`ClarificationAnswer`](#clarificationanswer) | object | `required: true` | The answer: status answered, not_applicable or declined, the values entered and the note. |

**Response** — [`AnswerClarificationItemResponse`](#answerclarificationitemresponse)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `item` | [`ClarificationItem`](#clarificationitem) | object |  | The question with its answer. |
| `pendingCount` | `int32` | number |  | How many of the questionnaire's questions are still unanswered. |

<details><summary>Example request body</summary>

```json
{
  "clarificationItemId": "string",
  "answer": {
    "status": "string",
    "values": {
      "key": {}
    },
    "freeText": "string"
  }
}
```

</details>

### HiringService.SubmitClarificationAnswers

`POST /api/career.v1.HiringService/SubmitClarificationAnswers` · **Auth:** Admin · **Rate limit:** default/min

Submits a questionnaire once every question is answered or
explicitly left, which closes it to further answers and starts the
run that judges the answered requirements again, carries every
other judgment forward, and gives the posting its fit (FSD
FR-HF-14, FR-HF-22). The call returns at once; the run waits its
turn like any review.

**Request** — [`SubmitClarificationAnswersRequest`](#submitclarificationanswersrequest)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `clarificationRequestId` | `string` | string | `string: uuid: true` | The questionnaire's id. |

**Response** — [`SubmitClarificationAnswersResponse`](#submitclarificationanswersresponse)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `request` | [`ClarificationRequest`](#clarificationrequest) | object |  | The questionnaire, closed to further answers. |
| `runStarted` | `bool` | boolean |  | Whether a run was started to judge the answered requirements again. False without a model. |

<details><summary>Example request body</summary>

```json
{
  "clarificationRequestId": "string"
}
```

</details>

### HiringService.WithdrawClarificationAnswer

`POST /api/career.v1.HiringService/WithdrawClarificationAnswer` · **Auth:** Admin · **Rate limit:** default/min

Takes an answer back (FSD FR-HF-14). The statement stops being
evidence, and every judgment that cites it is marked stale until a
run judges its requirement again.

**Request** — [`WithdrawClarificationAnswerRequest`](#withdrawclarificationanswerrequest)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `clarificationItemId` | `string` | string | `string: uuid: true` | The question's id. |

**Response** — [`WithdrawClarificationAnswerResponse`](#withdrawclarificationanswerresponse)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `item` | [`ClarificationItem`](#clarificationitem) | object |  | The question, its answer withdrawn. |
| `staleJudgments` | `int32` | number |  | How many judgments were marked stale because they cite the answer. |

<details><summary>Example request body</summary>

```json
{
  "clarificationItemId": "string"
}
```

</details>

## PilotService

The pilot: one sitting per participant per instrument version.

| Method | Path | Auth | Rate limit /min | Request → Response | Summary |
|---|---|---|---|---|---|
| [`GetPilot`](#pilotservice-getpilot) | `/api/career.v1.PilotService/GetPilot` | Member | default | `GetPilotRequest` → `GetPilotResponse` | Says whether the caller may enter the pilot, and where they are in it. |
| [`StartPilot`](#pilotservice-startpilot) | `/api/career.v1.PilotService/StartPilot` | Member | default | `StartPilotRequest` → `StartPilotResponse` | Records consent and the recording preference and opens the session, or resumes the one the caller already has for the current instrument version. |
| [`GetPilotSection`](#pilotservice-getpilotsection) | `/api/career.v1.PilotService/GetPilotSection` | Member | default | `GetPilotSectionRequest` → `GetPilotSectionResponse` | Returns one survey section with the caller's branch applied and any answers already saved for it, and records that it was opened. |
| [`SubmitPilotSection`](#pilotservice-submitpilotsection) | `/api/career.v1.PilotService/SubmitPilotSection` | Member | default | `SubmitPilotSectionRequest` → `SubmitPilotSectionResponse` | Saves a section's answers and flags, records the submit instant, and says which section is next. |
| [`GetPilotRecord`](#pilotservice-getpilotrecord) | `/api/career.v1.PilotService/GetPilotRecord` | Member | default | `GetPilotRecordRequest` → `GetPilotRecordResponse` | Returns the mocked match record and the caller's comments on it. |
| [`GetPilotWorkflow`](#pilotservice-getpilotworkflow) | `/api/career.v1.PilotService/GetPilotWorkflow` | Member | default | `GetPilotWorkflowRequest` → `GetPilotWorkflowResponse` | Returns the company hiring workflow and the caller's comments on it. |
| [`UpsertPilotComment`](#pilotservice-upsertpilotcomment) | `/api/career.v1.PilotService/UpsertPilotComment` | Member | default | `UpsertPilotCommentRequest` → `UpsertPilotCommentResponse` | Saves or replaces one comment on a record row or a workflow node. |
| [`MarkPilotPart`](#pilotservice-markpilotpart) | `/api/career.v1.PilotService/MarkPilotPart` | Member | default | `MarkPilotPartRequest` → `MarkPilotPartResponse` | Marks the record or the workflow part done, so the pilot home can show progress. |
| [`FinishPilot`](#pilotservice-finishpilot) | `/api/career.v1.PilotService/FinishPilot` | Member | default | `FinishPilotRequest` → `FinishPilotResponse` | Closes the session. |
| [`ListPilotSessions`](#pilotservice-listpilotsessions) | `/api/career.v1.PilotService/ListPilotSessions` | Admin | default | `ListPilotSessionsRequest` → `ListPilotSessionsResponse` | Lists every pilot session with its participant, branch, status and timings, for /admin/pilot. |
| [`GetPilotSession`](#pilotservice-getpilotsession) | `/api/career.v1.PilotService/GetPilotSession` | Admin | default | `GetPilotSessionRequest` → `GetPilotSessionResponse` | One session in full: answers with flags, comments by target, and the section open and submit instants. |
| [`ExportPilot`](#pilotservice-exportpilot) | `/api/career.v1.PilotService/ExportPilot` | Admin | default | `ExportPilotRequest` → `ExportPilotResponse` | Exports one table as CSV, keyed by the participant code the admin assigns rather than by name or address, for the private folder. |
| [`DeletePilotSession`](#pilotservice-deletepilotsession) | `/api/career.v1.PilotService/DeletePilotSession` | Admin | default | `DeletePilotSessionRequest` → `DeletePilotSessionResponse` | Deletes one session with everything it holds: answers, flags, comments and section timings. |
| [`UpsertPilotNote`](#pilotservice-upsertpilotnote) | `/api/career.v1.PilotService/UpsertPilotNote` | Admin | default | `UpsertPilotNoteRequest` → `UpsertPilotNoteResponse` | Saves or replaces the owner's note on a session, an answer, a record row or a workflow step; an empty body removes it. |
| [`SetPilotSessionReview`](#pilotservice-setpilotsessionreview) | `/api/career.v1.PilotService/SetPilotSessionReview` | Admin | default | `SetPilotSessionReviewRequest` → `SetPilotSessionReviewResponse` | Sets the owner's curation judgement on a session: unreviewed, reviewed (fit to use), or excluded (with the reason), as the decision test's review does for its runs. |

### PilotService.GetPilot

`POST /api/career.v1.PilotService/GetPilot` · **Auth:** Member · **Rate limit:** default/min

Says whether the caller may enter the pilot, and where they are in
it. Safe to call before starting; returns allowed=false for a
member without the flag rather than an error, so the page can
render a plain 404.

**Request** — [`GetPilotRequest`](#getpilotrequest)

_No fields; send `{}`._

**Response** — [`GetPilotResponse`](#getpilotresponse)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `allowed` | `bool` | boolean |  | False for a member without the pilot flag who is not an admin. |
| `admin` | `bool` | boolean |  | True when the caller is an admin, who passes the gate regardless. |
| `instrumentVersion` | `string` | string |  | The instrument version a new session would answer. |
| `session` | [`PilotSession`](#pilotsession) | object |  | The caller's session, unset until StartPilot. |

<details><summary>Example request body</summary>

```json
{}
```

</details>

### PilotService.StartPilot

`POST /api/career.v1.PilotService/StartPilot` · **Auth:** Member · **Rate limit:** default/min

Records consent and the recording preference and opens the
session, or resumes the one the caller already has for the current
instrument version.

**Request** — [`StartPilotRequest`](#startpilotrequest)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `consent` | `bool` | boolean |  | Required: the participant ticked the consent box. |
| `recordingOk` | `bool` | boolean |  | Optional: the call may be recorded. |

**Response** — [`StartPilotResponse`](#startpilotresponse)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `session` | [`PilotSession`](#pilotsession) | object |  | The session as it now stands. |

<details><summary>Example request body</summary>

```json
{
  "consent": true,
  "recordingOk": true
}
```

</details>

### PilotService.GetPilotSection

`POST /api/career.v1.PilotService/GetPilotSection` · **Auth:** Member · **Rate limit:** default/min

Returns one survey section with the caller's branch applied and any
answers already saved for it, and records that it was opened.

**Request** — [`GetPilotSectionRequest`](#getpilotsectionrequest)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `sectionId` | `string` | string | `string: min_len: 1 max_len: 2` | Section id (A to F, P). |

**Response** — [`GetPilotSectionResponse`](#getpilotsectionresponse)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `id` | `string` | string |  | Section id. |
| `title` | `string` | string |  | Section title. |
| `intro` | `string` | string |  | Text shown above the items; the concept paragraph for section E. |
| `items` | [`PilotItem`](#pilotitem)[] | array of object |  | The items, filtered by the caller's branch, with resolved rows. |
| `answers` | [`PilotAnswer`](#pilotanswer)[] | array of object |  | Answers already saved for this section. |
| `index` | `int32` | number |  | One-based position of this section among those the caller will see. |
| `total` | `int32` | number |  | How many sections the caller will see. |
| `session` | [`PilotSession`](#pilotsession) | object |  | The session, so the page can show progress without a second call. |

<details><summary>Example request body</summary>

```json
{
  "sectionId": "string"
}
```

</details>

### PilotService.SubmitPilotSection

`POST /api/career.v1.PilotService/SubmitPilotSection` · **Auth:** Member · **Rate limit:** default/min

Saves a section's answers and flags, records the submit instant,
and says which section is next. Resubmitting a section replaces
its answers.

**Request** — [`SubmitPilotSectionRequest`](#submitpilotsectionrequest)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `sectionId` | `string` | string | `string: min_len: 1 max_len: 2` | Section id. |
| `answers` | [`PilotAnswer`](#pilotanswer)[] | array of object | `repeated: max_items: 60` | Every answered item in the section. A required item left unanswered is refused with the item id in the message. |

**Response** — [`SubmitPilotSectionResponse`](#submitpilotsectionresponse)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `session` | [`PilotSession`](#pilotsession) | object |  | The session as it now stands, with sections_done and next_section. |
| `ended` | `bool` | boolean |  | True when A1 routed the caller out of the survey ("none of these"). |

<details><summary>Example request body</summary>

```json
{
  "sectionId": "string",
  "answers": [
    {
      "itemId": "string",
      "valueJson": "string",
      "flagged": true,
      "prompt": "string",
      "section": "string",
      "note": "string"
    }
  ]
}
```

</details>

### PilotService.GetPilotRecord

`POST /api/career.v1.PilotService/GetPilotRecord` · **Auth:** Member · **Rate limit:** default/min

Returns the mocked match record and the caller's comments on it.

**Request** — [`GetPilotRecordRequest`](#getpilotrecordrequest)

_No fields; send `{}`._

**Response** — [`GetPilotRecordResponse`](#getpilotrecordresponse)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `recordJson` | `string` | string |  | The record as JSON: header, legend, ten rows and footer, in the shape documented in services/api/internal/pilot/data. Rendered by the site; never edited by a participant. |
| `comments` | [`PilotComment`](#pilotcomment)[] | array of object |  | The caller's comments on the record, by target. |
| `recordVersion` | `string` | string |  | The record version, for the export. |

<details><summary>Example request body</summary>

```json
{}
```

</details>

### PilotService.GetPilotWorkflow

`POST /api/career.v1.PilotService/GetPilotWorkflow` · **Auth:** Member · **Rate limit:** default/min

Returns the company hiring workflow and the caller's comments on it.

**Request** — [`GetPilotWorkflowRequest`](#getpilotworkflowrequest)

_No fields; send `{}`._

**Response** — [`GetPilotWorkflowResponse`](#getpilotworkflowresponse)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `intro` | `string` | string |  | Text shown above the chart. |
| `prompts` | `string`[] | array of string |  | Revision 2's six prompts; empty from revision 3, whose questions live in workflow_json. |
| `phases` | [`PilotWorkflowPhase`](#pilotworkflowphase)[] | array of object |  | The five phases. |
| `nodes` | [`PilotWorkflowNode`](#pilotworkflownode)[] | array of object |  | The nodes, in order. |
| `comments` | [`PilotComment`](#pilotcomment)[] | array of object |  | The caller's comments, by target. |
| `workflowVersion` | `string` | string |  | The workflow revision, for the export. |
| `workflowJson` | `string` | string |  | The workflow as the embedded JSON file (revision 3 and later), rendered by the site; phases and nodes above are kept for readers of revision 2. |

<details><summary>Example request body</summary>

```json
{}
```

</details>

### PilotService.UpsertPilotComment

`POST /api/career.v1.PilotService/UpsertPilotComment` · **Auth:** Member · **Rate limit:** default/min

Saves or replaces one comment on a record row or a workflow node.
An empty body removes it.

**Request** — [`UpsertPilotCommentRequest`](#upsertpilotcommentrequest)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `targetKind` | `string` | string | `string: min_len: 1 max_len: 32` | record_row, record_general, workflow_node, workflow_outcomes, workflow_phase, workflow_missing, workflow_general. |
| `targetId` | `string` | string | `string: max_len: 16` | The target within the kind; validated against the record or the workflow. Empty for the record's general box. |
| `body` | `string` | string | `string: max_len: 4000` | The comment. Empty with an empty answer removes an existing comment. |
| `answer` | `string` | string | `string: in: "" in: "matches" in: "differs" in: "absent"` | On a workflow step: matches, differs or absent. Ignored for other kinds. The site sends the stored body and answer together, so a click on the answer never wipes the comment and vice versa. |

**Response** — [`UpsertPilotCommentResponse`](#upsertpilotcommentresponse)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `comment` | [`PilotComment`](#pilotcomment) | object |  | The comment as stored; unset when removed. |

<details><summary>Example request body</summary>

```json
{
  "targetKind": "string",
  "targetId": "string",
  "body": "string",
  "answer": "string"
}
```

</details>

### PilotService.MarkPilotPart

`POST /api/career.v1.PilotService/MarkPilotPart` · **Auth:** Member · **Rate limit:** default/min

Marks the record or the workflow part done, so the pilot home can
show progress. Comments can still be edited afterwards.

**Request** — [`MarkPilotPartRequest`](#markpilotpartrequest)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `part` | `string` | string | `string: in: "record" in: "workflow"` | record or workflow. |

**Response** — [`MarkPilotPartResponse`](#markpilotpartresponse)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `session` | [`PilotSession`](#pilotsession) | object |  | The session as it now stands. |

<details><summary>Example request body</summary>

```json
{
  "part": "string"
}
```

</details>

### PilotService.FinishPilot

`POST /api/career.v1.PilotService/FinishPilot` · **Auth:** Member · **Rate limit:** default/min

Closes the session. Allowed once the survey is submitted; the two
reading parts may be finished or not, and the session says which.

**Request** — [`FinishPilotRequest`](#finishpilotrequest)

_No fields; send `{}`._

**Response** — [`FinishPilotResponse`](#finishpilotresponse)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `session` | [`PilotSession`](#pilotsession) | object |  | The session as it now stands. |

<details><summary>Example request body</summary>

```json
{}
```

</details>

### PilotService.ListPilotSessions

`POST /api/career.v1.PilotService/ListPilotSessions` · **Auth:** Admin · **Rate limit:** default/min

Lists every pilot session with its participant, branch, status and
timings, for /admin/pilot.

**Request** — [`ListPilotSessionsRequest`](#listpilotsessionsrequest)

_No fields; send `{}`._

**Response** — [`ListPilotSessionsResponse`](#listpilotsessionsresponse)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `sessions` | [`PilotSessionSummary`](#pilotsessionsummary)[] | array of object |  | The sessions. |
| `instrumentVersion` | `string` | string |  | The instrument version currently fielded. |

<details><summary>Example request body</summary>

```json
{}
```

</details>

### PilotService.GetPilotSession

`POST /api/career.v1.PilotService/GetPilotSession` · **Auth:** Admin · **Rate limit:** default/min

One session in full: answers with flags, comments by target, and
the section open and submit instants.

**Request** — [`GetPilotSessionRequest`](#getpilotsessionrequest)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `sessionId` | `string` | string | `string: min_len: 1 max_len: 64` | Session id. |

**Response** — [`GetPilotSessionResponse`](#getpilotsessionresponse)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `summary` | [`PilotSessionSummary`](#pilotsessionsummary) | object |  | The summary row. |
| `answers` | [`PilotAnswer`](#pilotanswer)[] | array of object |  | Every answer with its flag, in instrument order. |
| `comments` | [`PilotComment`](#pilotcomment)[] | array of object |  | Every comment, by target. |
| `events` | [`PilotSectionEvent`](#pilotsectionevent)[] | array of object |  | Section open and submit instants, oldest first. |
| `notes` | [`PilotNote`](#pilotnote)[] | array of object |  | The owner's notes on this session, by target. |

<details><summary>Example request body</summary>

```json
{
  "sessionId": "string"
}
```

</details>

### PilotService.ExportPilot

`POST /api/career.v1.PilotService/ExportPilot` · **Auth:** Admin · **Rate limit:** default/min

Exports one table as CSV, keyed by the participant code the admin
assigns rather than by name or address, for the private folder.

**Request** — [`ExportPilotRequest`](#exportpilotrequest)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `table` | `string` | string | `string: in: "sessions" in: "answers" in: "comments" in: "notes"` | sessions, answers, comments or notes. |

**Response** — [`ExportPilotResponse`](#exportpilotresponse)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `csv` | `string` | string |  | CSV with a header row. Participants appear as P-NN codes assigned by session order, never by name or address. |
| `rowCount` | `int32` | number |  | Rows in csv, excluding the header. |

<details><summary>Example request body</summary>

```json
{
  "table": "string"
}
```

</details>

### PilotService.DeletePilotSession

`POST /api/career.v1.PilotService/DeletePilotSession` · **Auth:** Admin · **Rate limit:** default/min

Deletes one session with everything it holds: answers, flags,
comments and section timings. It exists so the owner's own runs
on the deployed build never sit beside the participants' in the
list or the exports. Participant codes in exports follow session
order, so this is for use before the ten start; a participant's
session is not deleted while the pilot runs.

**Request** — [`DeletePilotSessionRequest`](#deletepilotsessionrequest)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `sessionId` | `string` | string | `string: min_len: 1 max_len: 64` | Session id (UUID). |

**Response** — [`DeletePilotSessionResponse`](#deletepilotsessionresponse)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `memberId` | `string` | string |  | Id of the member whose session was removed, so the page can say whose it was. |

<details><summary>Example request body</summary>

```json
{
  "sessionId": "string"
}
```

</details>

### PilotService.UpsertPilotNote

`POST /api/career.v1.PilotService/UpsertPilotNote` · **Auth:** Admin · **Rate limit:** default/min

Saves or replaces the owner's note on a session, an answer, a
record row or a workflow step; an empty body removes it. The notes
are the call's record (11 §2 Parts A to C), kept in the database
beside what they are about rather than in a file (owner,
2026-11-09: collect, govern, store and curate the data here).

**Request** — [`UpsertPilotNoteRequest`](#upsertpilotnoterequest)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `sessionId` | `string` | string | `string: min_len: 1 max_len: 64` | Session id (UUID). |
| `targetKind` | `string` | string | `string: in: "session" in: "item" in: "record_row" in: "record_general" in: "workflow_node" in: "workflow_missing" in: "workflow_general"` | See PilotNote.target_kind. |
| `targetId` | `string` | string | `string: max_len: 32` | See PilotNote.target_id. |
| `body` | `string` | string | `string: max_len: 8000` | The note; empty removes it. |

**Response** — [`UpsertPilotNoteResponse`](#upsertpilotnoteresponse)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `updatedAt` | `Timestamp` | string (RFC 3339, UTC) |  | When it was saved; unset when the note was removed. |
| `removed` | `bool` | boolean |  | True when an empty body removed the note. |

<details><summary>Example request body</summary>

```json
{
  "sessionId": "string",
  "targetKind": "string",
  "targetId": "string",
  "body": "string"
}
```

</details>

### PilotService.SetPilotSessionReview

`POST /api/career.v1.PilotService/SetPilotSessionReview` · **Auth:** Admin · **Rate limit:** default/min

Sets the owner's curation judgement on a session: unreviewed,
reviewed (fit to use), or excluded (with the reason), as the
decision test's review does for its runs. Exports and figures
carry the status so a reader can filter on what the owner has
vouched for.

**Request** — [`SetPilotSessionReviewRequest`](#setpilotsessionreviewrequest)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `sessionId` | `string` | string | `string: min_len: 1 max_len: 64` | Session id (UUID). |
| `status` | `string` | string | `string: in: "unreviewed" in: "reviewed" in: "excluded"` | unreviewed, reviewed or excluded. |
| `note` | `string` | string | `string: max_len: 2000` | The reason; required when excluding. |

**Response** — [`SetPilotSessionReviewResponse`](#setpilotsessionreviewresponse)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `summary` | [`PilotSessionSummary`](#pilotsessionsummary) | object |  | The summary row as it now reads. |

<details><summary>Example request body</summary>

```json
{
  "sessionId": "string",
  "status": "string",
  "note": "string"
}
```

</details>

## PmDataService

Reads the PM workflow review's curated datasets with a service token.

| Method | Path | Auth | Rate limit /min | Request → Response | Summary |
|---|---|---|---|---|---|
| [`GetPmDataManifest`](#pmdataservice-getpmdatamanifest) | `/api/career.v1.PmDataService/GetPmDataManifest` | Unspecified | default | `GetPmDataManifestRequest` → `GetPmDataManifestResponse` | Says what there is to read: the token's own name, scopes and expiry, the datasets and their columns, how many respondents each of the token's scopes holds, when anything last changed, and the limits. |
| [`ListPmRespondents`](#pmdataservice-listpmrespondents) | `/api/career.v1.PmDataService/ListPmRespondents` | Unspecified | default | `ListPmRespondentsRequest` → `ListPmRespondentsResponse` | Lists respondents at one scope, oldest change first, a page at a time, optionally only those changed since a moment. |
| [`GetPmRespondent`](#pmdataservice-getpmrespondent) | `/api/career.v1.PmDataService/GetPmRespondent` | Unspecified | default | `GetPmRespondentRequest` → `GetPmRespondentResponse` | One respondent with every dataset nested under it. |
| [`ExportPmDataset`](#pmdataservice-exportpmdataset) | `/api/career.v1.PmDataService/ExportPmDataset` | Unspecified | default | `ExportPmDatasetRequest` → `ExportPmDatasetResponse` | One dataset as CSV or JSON, or every dataset as one JSON document, at one scope, optionally limited to some respondents. |
| [`GetPmInstrument`](#pmdataservice-getpminstrument) | `/api/career.v1.PmDataService/GetPmInstrument` | Unspecified | default | `GetPmInstrumentRequest` → `GetPmInstrumentResponse` | The instrument a form version served, as stored, so a task id such as W07 can be read back as the text the respondent saw. |
| [`ListPmRemovals`](#pmdataservice-listpmremovals) | `/api/career.v1.PmDataService/ListPmRemovals` | Unspecified | default | `ListPmRemovalsRequest` → `ListPmRemovalsResponse` | The ids a holder of copies must drop: responses withdrawn at the respondent's request, and responses that were readable at a scope and no longer are. |
| [`GetPmCodebook`](#pmdataservice-getpmcodebook) | `/api/career.v1.PmDataService/GetPmCodebook` | Unspecified | default | `GetPmCodebookRequest` → `GetPmCodebookResponse` | The codebook: what can be read and how to read it across form versions. |
| [`QueryPm`](#pmdataservice-querypm) | `/api/career.v1.PmDataService/QueryPm` | Unspecified | default | `QueryPmRequest` → `QueryPmResponse` | Answers a question about one dataset: the columns wanted, the rows that match a condition, in the order asked for, a page at a time. |

### PmDataService.GetPmDataManifest

`POST /api/career.v1.PmDataService/GetPmDataManifest` · **Auth:** Unspecified · **Rate limit:** default/min

Says what there is to read: the token's own name, scopes and
expiry, the datasets and their columns, how many respondents each
of the token's scopes holds, when anything last changed, and the
limits. The call to make first, and the one that confirms a new
token works.

**Request** — [`GetPmDataManifestRequest`](#getpmdatamanifestrequest)

_No fields; send `{}`._

**Response** — [`GetPmDataManifestResponse`](#getpmdatamanifestresponse)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `token` | [`PmDataToken`](#pmdatatoken) | object |  | The token making this call. |
| `currentFormVersion` | `string` | string |  | The form version the survey serves today. |
| `currentConsentVersion` | `string` | string |  | The consent version the survey serves today. |
| `formVersions` | `string`[] | array of string |  | Every form version among the respondents the token can read. For a token that reads summaries only: those at least the minimum group size of accepted respondents answered. |
| `consentVersions` | `string`[] | array of string |  | Every consent version among the respondents the token can read, and for a token that reads summaries only those of the form versions listed. |
| `datasets` | [`PmDataDataset`](#pmdatadataset)[] | array of object |  | The datasets and the columns this token's rows carry, in the order a row carries them. A column whose scope the token lacks is not listed (the codebook describes every column, with its scope). |
| `counts` | [`PmDataCount`](#pmdatacount)[] | array of object |  | Respondents by scope and review status, for the token's scopes only. A token that reads summaries only is given the curated count, and not that when it is under the minimum group size. |
| `maxUpdatedAt` | `Timestamp` | string (RFC 3339, UTC) |  | When a respondent the token can read last changed; unset when it can read none, and for a token that reads summaries only when the scope holds fewer than the minimum group size. Pass it as `updated_since` next time. |
| `limits` | [`PmDataLimits`](#pmdatalimits) | object |  | The limits this API holds a caller to. |
| `codebookVersion` | `string` | string |  | The version of the codebook that describes these datasets, as GetPmCodebook reports it. A holder that keeps the codebook can tell from this when to read it again. |
| `summariesOnly` | `bool` | boolean |  | True for a token that holds `pmw.read.aggregate` and not `pmw.read.curated`: it reads summaries and never a row. Of this API it may call this method, GetPmCodebook, and QueryPm with `group_by`, at the curated scope. |

<details><summary>Example request body</summary>

```json
{}
```

</details>

### PmDataService.ListPmRespondents

`POST /api/career.v1.PmDataService/ListPmRespondents` · **Auth:** Unspecified · **Rate limit:** default/min

Lists respondents at one scope, oldest change first, a page at a
time, optionally only those changed since a moment.

**Request** — [`ListPmRespondentsRequest`](#listpmrespondentsrequest)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `scope` | `string` | string | `string: in: "" in: "curated" in: "usable" in: "test" in: "synthetic"` | curated (accepted responses, the default), usable (also unreviewed and held ones) or test (test runs only, and the one scope that holds them; `synthetic` is accepted as its old name). Refused with permission_denied when the token lacks the scope. |
| `updatedSince` | `Timestamp` | string (RFC 3339, UTC) |  | Only respondents changed after this moment; unset for all of them. A response changes when the owner judges it or moves it between the real and test lanes. |
| `formVersion` | `string` | string | `string: max_len: 64` | Only respondents who answered this form version; empty for all. |
| `pageSize` | `int32` | number | `int32: lte: 500 gte: 0` | Rows wanted, up to 500; 0 means 100. |
| `pageToken` | `string` | string | `string: max_len: 256` | `next_page_token` from the page before; empty for the first page. |

**Response** — [`ListPmRespondentsResponse`](#listpmrespondentsresponse)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `rows` | [`google.protobuf.Struct`](#googleprotobufstruct)[] | array of object |  | One object per respondent, keyed by the respondents dataset's column names, oldest change first. |
| `nextPageToken` | `string` | string |  | Pass back as `page_token` for the next page; empty on the last. |
| `rowCount` | `int32` | number |  | Rows in this page. |

<details><summary>Example request body</summary>

```json
{
  "scope": "string",
  "updatedSince": "2026-09-18T12:00:00Z",
  "formVersion": "string",
  "pageSize": 0,
  "pageToken": "string"
}
```

</details>

### PmDataService.GetPmRespondent

`POST /api/career.v1.PmDataService/GetPmRespondent` · **Auth:** Unspecified · **Rate limit:** default/min

One respondent with every dataset nested under it. Not found when
the respondent is outside the token's scopes, so an excluded or
withdrawn id looks the same as one that never existed.

**Request** — [`GetPmRespondentRequest`](#getpmrespondentrequest)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `respondentId` | `string` | string | `string: min_len: 1 max_len: 40` | The respondent's id, as every dataset's user_id column carries it. |

**Response** — [`GetPmRespondentResponse`](#getpmrespondentresponse)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `respondent` | [`google.protobuf.Struct`](#googleprotobufstruct) | object |  | The respondents row with `tasks`, `tools`, `time_split` and `open_answers` nested under it: one element of the `all` export. A task the respondent added themselves has `is_added` true. |

<details><summary>Example request body</summary>

```json
{
  "respondentId": "string"
}
```

</details>

### PmDataService.ExportPmDataset

`POST /api/career.v1.PmDataService/ExportPmDataset` · **Auth:** Unspecified · **Rate limit:** default/min

One dataset as CSV or JSON, or every dataset as one JSON document,
at one scope, optionally limited to some respondents.

**Request** — [`ExportPmDatasetRequest`](#exportpmdatasetrequest)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `dataset` | `string` | string | `string: in: "respondents" in: "tasks" in: "tools" in: "time_split" in: "open_answers" in: "answers" in: "all"` | respondents, tasks, tools, time_split, open_answers, answers (every part of a response, one row per answer), or all (one JSON document, one object per respondent with every dataset nested). |
| `scope` | `string` | string | `string: in: "" in: "curated" in: "usable" in: "test" in: "synthetic"` | curated (the default), usable or test, as in ListPmRespondents. |
| `respondentIds` | `string`[] | array of string | `repeated: max_items: 1000 items: string: max_len: 40` | Limit to these respondents, up to 1,000; empty for all of them. |
| `format` | `string` | string | `string: in: "" in: "csv" in: "json"` | csv or json. Empty means csv, or json for `all`, which has no CSV form. A CSV cell of free text that starts with = + - or @ is given a leading apostrophe so a spreadsheet does not run it; JSON carries every value exactly. |

**Response** — [`ExportPmDatasetResponse`](#exportpmdatasetresponse)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `contentType` | `string` | string |  | text/csv or application/json. |
| `filename` | `string` | string |  | A suggested file name. |
| `data` | `bytes` | string (base64) |  | The file's bytes; base64 in a JSON response. |
| `rowCount` | `int32` | number |  | Data rows in the file (CSV), or objects in the array (JSON). |

<details><summary>Example request body</summary>

```json
{
  "dataset": "string",
  "scope": "string",
  "respondentIds": [
    "string"
  ],
  "format": "string"
}
```

</details>

### PmDataService.GetPmInstrument

`POST /api/career.v1.PmDataService/GetPmInstrument` · **Auth:** Unspecified · **Rate limit:** default/min

The instrument a form version served, as stored, so a task id such
as W07 can be read back as the text the respondent saw.

**Request** — [`GetPmInstrumentRequest`](#getpminstrumentrequest)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `formVersion` | `string` | string | `string: max_len: 64` | The form version; empty for the newest one stored. |

**Response** — [`GetPmInstrumentResponse`](#getpminstrumentresponse)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `formVersion` | `string` | string |  | The form version this is. |
| `consentVersion` | `string` | string |  | The consent version served with it. |
| `definition` | [`google.protobuf.Struct`](#googleprotobufstruct) | object |  | The whole instrument as the survey page was given it: sections, tasks, tools, the time split, questions and the consent text. |
| `firstServedAt` | `Timestamp` | string (RFC 3339, UTC) |  | When a response was first stored under this version. |

<details><summary>Example request body</summary>

```json
{
  "formVersion": "string"
}
```

</details>

### PmDataService.ListPmRemovals

`POST /api/career.v1.PmDataService/ListPmRemovals` · **Auth:** Unspecified · **Rate limit:** default/min

The ids a holder of copies must drop: responses withdrawn at the
respondent's request, and responses that were readable at a scope
and no longer are. An id and a time, nothing else.

**Request** — [`ListPmRemovalsRequest`](#listpmremovalsrequest)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `scope` | `string` | string | `string: in: "" in: "curated" in: "usable" in: "test" in: "synthetic"` | curated (the default), usable or test: the scope the caller holds copies from. Refused with permission_denied when the token lacks it. |
| `since` | `Timestamp` | string (RFC 3339, UTC) |  | Only removals after this moment; unset for all of them. |
| `pageSize` | `int32` | number | `int32: lte: 500 gte: 0` | Rows wanted, up to 500; 0 means 100. |
| `pageToken` | `string` | string | `string: max_len: 256` | `next_page_token` from the page before; empty for the first page. |

**Response** — [`ListPmRemovalsResponse`](#listpmremovalsresponse)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `rows` | [`google.protobuf.Struct`](#googleprotobufstruct)[] | array of object |  | One object per id: `user_id`, `removed_at`, and `reason`, which is `withdrawn` (deleted at the respondent's request) or `out_of_scope` (still stored, no longer readable at this scope). Oldest first. |
| `nextPageToken` | `string` | string |  | Pass back as `page_token` for the next page; empty on the last. |
| `rowCount` | `int32` | number |  | Rows in this page. |

<details><summary>Example request body</summary>

```json
{
  "scope": "string",
  "since": "2026-09-18T12:00:00Z",
  "pageSize": 0,
  "pageToken": "string"
}
```

</details>

### PmDataService.GetPmCodebook

`POST /api/career.v1.PmDataService/GetPmCodebook` · **Auth:** Unspecified · **Rate limit:** default/min

The codebook: what can be read and how to read it across form
versions. Every dataset's columns with their type, the answers they
can hold and what a query may do with them; every form version
stored, with how many respondents answered it; and every item the
survey has asked, by a canonical id that keeps one meaning in every
version, marked added, same, reworded, moved or removed in each.

**Request** — [`GetPmCodebookRequest`](#getpmcodebookrequest)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `formVersion` | `string` | string | `string: max_len: 64` | The form version whose answer lists (roles, firm sizes, task ids and the rest) the columns give; empty for the one the survey serves now. Not found when no such version is stored or served. |
| `dataset` | `string` | string | `string: max_len: 32` | One dataset to describe; empty for all six. |
| `scope` | `string` | string | `string: in: "" in: "curated" in: "usable" in: "test" in: "synthetic"` | The scope the form versions' respondent counts are taken at: curated (the default), usable or test (`synthetic` is accepted as its old name). Refused with permission_denied when the token lacks the scope. |

**Response** — [`GetPmCodebookResponse`](#getpmcodebookresponse)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `codebookVersion` | `string` | string |  | Which codebook this is. It changes whenever a dataset gains or loses a column, or a column's type or rules change, so a cached copy can be checked. |
| `formVersion` | `string` | string |  | The form version the columns' answer lists come from. |
| `formVersions` | [`PmCodebookFormVersion`](#pmcodebookformversion)[] | array of object |  | Every form version stored, oldest first, then the one served now if no response has been stored under it yet. |
| `minGroupSize` | `int32` | number |  | The fewest respondents a group may hold before a grouped query hides its figures (PMD_MIN_GROUP_SIZE). |
| `datasets` | [`PmCodebookDataset`](#pmcodebookdataset)[] | array of object |  | The datasets asked for, in the manifest's order. |
| `items` | [`PmCodebookItem`](#pmcodebookitem)[] | array of object |  | Every item any form version has asked, by canonical id, in the order of the newest version that asks it. |

<details><summary>Example request body</summary>

```json
{
  "formVersion": "string",
  "dataset": "string",
  "scope": "string"
}
```

</details>

### PmDataService.QueryPm

`POST /api/career.v1.PmDataService/QueryPm` · **Auth:** Unspecified · **Rate limit:** default/min

Answers a question about one dataset: the columns wanted, the rows
that match a condition, in the order asked for, a page at a time.
Every column, operator and sort it accepts is the codebook's, so
what the codebook says a column allows is what this takes. Every
page of one query reads the data as it stood at the first page's
`as_of`.

With `group_by` and `measures` it answers with one row per group
instead: counts, means and the like. A group of fewer respondents
than the minimum group size is never part of an answer. A token
holding only `pmw.read.aggregate` may ask nothing else.

**Request** — [`QueryPmRequest`](#querypmrequest)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `dataset` | `string` | string | `string: in: "respondents" in: "tasks" in: "tools" in: "time_split" in: "open_answers" in: "answers"` | respondents, tasks, tools, time_split, open_answers or answers. |
| `scope` | `string` | string | `string: in: "" in: "curated" in: "usable" in: "test" in: "synthetic"` | curated (the default), usable or test, as in ListPmRespondents. |
| `select` | `string`[] | array of string | `repeated: max_items: 60 items: string: min_len: 1 max_len: 80` | The columns wanted, in the order wanted, up to 60: the dataset's own, or on a child dataset `respondent.<column>` for a column of the respondents dataset (`respondent.years_pm`). Empty means every column of the dataset the token may read. |
| `where` | [`PmCondition`](#pmcondition) | object |  | Which rows; unset for all of them. |
| `orderBy` | [`PmOrderKey`](#pmorderkey)[] | array of object | `repeated: max_items: 6` | The order, up to six keys, most significant first. The server adds the row's own identity after them, so the order is always total: the same rows come back in the same order whatever the page size. |
| `limit` | `int32` | number | `int32: lte: 500 gte: 0` | Rows wanted in a page, up to 500; 0 means 100. |
| `pageToken` | `string` | string | `string: max_len: 16000` | `next_page_token` from the page before; empty for the first page. It works only with the query it came from (`limit` and `include_total` may change), the same scope and the same service token, for an hour after the query's `as_of`. |
| `includeTotal` | `bool` | boolean |  | True to have `total_count` in the response. |
| `formVersion` | `string` | string | `string: max_len: 64` | Only rows of this form version; empty for all. The same as a condition on `form_version`. |
| `groupBy` | `Value`[] | array of any JSON value | `repeated: max_items: 4` | What to group by, up to four keys; with it the answer is one row per group and `measures` is required. Each key is one of three forms. A column name, `"role"`, for a column the codebook marks `groupable`; on a child dataset `"respondent.<column>"` too. `{"col": "submitted_at", "bucket": "week"}` for a time: day, week (from Monday), month or quarter, in UTC; the key is the moment the bucket starts. `{"col": "hours", "bins": [0, 1, 5, 10, 20]}` for a number: the edges, rising, each bin holding its lower edge and not its upper; the key is a label such as `"1-5"`, `"<0"` or `">=20"`. Not with `select` or `partition_by`. |
| `measures` | [`PmMeasure`](#pmmeasure)[] | array of object | `repeated: max_items: 10` | What to work out for each group, up to ten. Only with `group_by`. |
| `having` | [`PmCondition`](#pmcondition) | object |  | Which groups to keep: a condition whose columns are the group keys and the measures' names. Only with `group_by`. It sees only groups large enough to be shown, so it cannot be used to learn about a small one. |
| `limitPerGroup` | `int32` | number | `int32: lte: 100 gte: 0` | Keeps only the first so many rows of each partition, in `order_by` order, 1 to 100; `order_by` is required with it. With `group_by` the partition is the first group key, so "the five most painful tasks for each role" is `group_by` role then task, ordered by the measure, with this at 5. Without `group_by` the partition is `partition_by`. |
| `partitionBy` | `string`[] | array of string | `repeated: max_items: 4 items: string: min_len: 1 max_len: 80` | For rows, not groups: the columns whose every combination of values gets its own first `limit_per_group` rows. Up to four columns, none of them free text. Not with `group_by`. |

**Response** — [`QueryPmResponse`](#querypmresponse)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `columns` | [`PmQueryColumn`](#pmquerycolumn)[] | array of object |  | The columns of every row, in order. |
| `rows` | [`google.protobuf.Struct`](#googleprotobufstruct)[] | array of object |  | One object per row, keyed by column name, in the order asked for. Every column is on every row: an empty text is "", a missing number or time is null. For a grouped query, one object per group: its keys, then its measures. |
| `rowCount` | `int32` | number |  | Rows in this page. |
| `totalCount` | `int32` | number |  | _(oneof `_total_count`)_ Rows the query matches in all, as of `as_of`; only when `include_total` was true. For a grouped query, the groups in the answer across every page: never a count of respondents, and never counting a group that was left out. |
| `nextPageToken` | `string` | string |  | Pass back as `page_token` for the next page; empty on the last. |
| `asOf` | `Timestamp` | string (RFC 3339, UTC) |  | The moment this query reads: the first page fixes it, and every later page leaves out any response that was stored, judged or corrected after it. |
| `snapshotHash` | `string` | string |  | A short hash of `as_of`, the scope, its respondents by review status and their form versions. A summary can cite it to say what it was worked out from. It is the same on every page of a query unless a response the scope holds changed or left after `as_of`. |
| `warnings` | `string`[] | array of string |  | Things the caller should know that are not errors: a value no answer can hold, or responses that changed while paging. |
| `suppression` | [`PmSuppression`](#pmsuppression) | object |  | For a grouped query: what was left out to keep any one respondent from being told apart. Unset for a query of rows. |

<details><summary>Example request body</summary>

```json
{
  "dataset": "string",
  "scope": "string",
  "select": [
    "string"
  ],
  "where": {
    "and": [
      {
        "and": [
          {}
        ],
        "or": [
          {}
        ],
        "not": {},
        "col": "string",
        "op": "string",
        "value": "string"
      }
    ],
    "or": [
      {
        "and": [
          {}
        ],
        "or": [
          {}
        ],
        "not": {},
        "col": "string",
        "op": "string",
        "value": "string"
      }
    ],
    "not": {
      "and": [
        {}
      ],
      "or": [
        {}
      ],
      "not": {},
      "col": "string",
      "op": "string",
      "value": "string"
    },
    "col": "string",
    "op": "string",
    "value": "string"
  },
  "orderBy": [
    {
      "col": "string",
      "dir": "string",
      "nulls": "string"
    }
  ],
  "limit": 0,
  "pageToken": "string",
  "includeTotal": true,
  "formVersion": "string",
  "groupBy": [
    "string"
  ],
  "measures": [
    {
      "fn": "string",
      "col": "string",
      "as": "string"
    }
  ],
  "having": {
    "and": [
      {
        "and": [
          {}
        ],
        "or": [
          {}
        ],
        "not": {},
        "col": "string",
        "op": "string",
        "value": "string"
      }
    ],
    "or": [
      {
        "and": [
          {}
        ],
        "or": [
          {}
        ],
        "not": {},
        "col": "string",
        "op": "string",
        "value": "string"
      }
    ],
    "not": {
      "and": [
        {}
      ],
      "or": [
        {}
      ],
      "not": {},
      "col": "string",
      "op": "string",
      "value": "string"
    },
    "col": "string",
    "op": "string",
    "value": "string"
  },
  "limitPerGroup": 0,
  "partitionBy": [
    "string"
  ]
}
```

</details>

## PmWorkflowService

Collects, curates and exports PM workflow review responses.

| Method | Path | Auth | Rate limit /min | Request → Response | Summary |
|---|---|---|---|---|---|
| [`GetPmWorkflowForm`](#pmworkflowservice-getpmworkflowform) | `/api/career.v1.PmWorkflowService/GetPmWorkflowForm` | Public | default | `GetPmWorkflowFormRequest` → `GetPmWorkflowFormResponse` | Returns the current instrument: every section, task, tool, time split and question, the profile options, and the consent text. |
| [`SubmitPmWorkflow`](#pmworkflowservice-submitpmworkflow) | `/api/career.v1.PmWorkflowService/SubmitPmWorkflow` | Public | default | `SubmitPmWorkflowRequest` → `SubmitPmWorkflowResponse` | Stores one complete response and returns the respondent's id. |
| [`ListPmWorkflowResponses`](#pmworkflowservice-listpmworkflowresponses) | `/api/career.v1.PmWorkflowService/ListPmWorkflowResponses` | Admin | default | `ListPmWorkflowResponsesRequest` → `ListPmWorkflowResponsesResponse` | Lists responses with their review status, newest first, for /admin/pm-workflow. |
| [`GetPmWorkflowResponse`](#pmworkflowservice-getpmworkflowresponse) | `/api/career.v1.PmWorkflowService/GetPmWorkflowResponse` | Admin | default | `GetPmWorkflowResponseRequest` → `GetPmWorkflowResponseResponse` | One response in full, with its review history and the follow-up contact if one was given. |
| [`SetPmWorkflowReview`](#pmworkflowservice-setpmworkflowreview) | `/api/career.v1.PmWorkflowService/SetPmWorkflowReview` | Admin | default | `SetPmWorkflowReviewRequest` → `SetPmWorkflowReviewResponse` | Records the owner's curation judgement on one response. |
| [`ExportPmWorkflowDataset`](#pmworkflowservice-exportpmworkflowdataset) | `/api/career.v1.PmWorkflowService/ExportPmWorkflowDataset` | Admin | default | `ExportPmWorkflowDatasetRequest` → `ExportPmWorkflowDatasetResponse` | Exports one dataset (CSV) or every dataset (JSON), keyed by user_id (the respondent id), limited to a curation scope, or to test runs alone, and optionally to a list of respondents. |
| [`GetPmWorkflowDataset`](#pmworkflowservice-getpmworkflowdataset) | `/api/career.v1.PmWorkflowService/GetPmWorkflowDataset` | Admin | default | `GetPmWorkflowDatasetRequest` → `GetPmWorkflowDatasetResponse` | Returns one dataset as rows of cells for the admin export builder, which picks the rows and columns a CSV carries. |
| [`WithdrawPmWorkflowResponse`](#pmworkflowservice-withdrawpmworkflowresponse) | `/api/career.v1.PmWorkflowService/WithdrawPmWorkflowResponse` | Admin | default | `WithdrawPmWorkflowResponseRequest` → `WithdrawPmWorkflowResponseResponse` | Deletes a response and everything it holds because the respondent asked, keeping only a tombstone (respondent id, when, who, why) so the deletion itself is on record. |
| [`SetPmWorkflowTest`](#pmworkflowservice-setpmworkflowtest) | `/api/career.v1.PmWorkflowService/SetPmWorkflowTest` | Admin | default | `SetPmWorkflowTestRequest` → `SetPmWorkflowTestResponse` | Marks a response as a test run, or back as a real response. |
| [`SetPmWorkflowCompany`](#pmworkflowservice-setpmworkflowcompany) | `/api/career.v1.PmWorkflowService/SetPmWorkflowCompany` | Admin | default | `SetPmWorkflowCompanyRequest` → `SetPmWorkflowCompanyResponse` | Corrects the company a response was given under: to join two spellings the grouping rule keeps apart, or to fix a typo. |

### PmWorkflowService.GetPmWorkflowForm

`POST /api/career.v1.PmWorkflowService/GetPmWorkflowForm` · **Auth:** Public · **Rate limit:** default/min

Returns the current instrument: every section, task, tool, time
split and question, the profile options, and the consent text.

**Request** — [`GetPmWorkflowFormRequest`](#getpmworkflowformrequest)

_No fields; send `{}`._

**Response** — [`GetPmWorkflowFormResponse`](#getpmworkflowformresponse)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `formVersion` | `string` | string |  | Instrument version. Posted back with the answers; a response to an older version is refused so answers never pool across wordings. |
| `consentVersion` | `string` | string |  | Consent text version, posted back the same way. |
| `consentParagraphs` | `string`[] | array of string |  | Consent text, one paragraph per entry, shown before the form. |
| `sections` | [`PmwSection`](#pmwsection)[] | array of object |  | The workflow sections in display order. |
| `tools` | [`PmwTool`](#pmwtool)[] | array of object |  | The tools table rows. |
| `timeSplits` | [`PmwTimeSplitRow`](#pmwtimesplitrow)[] | array of object |  | The time split rows. |
| `questions` | [`PmwQuestion`](#pmwquestion)[] | array of object |  | The open questions in display order. |
| `profileOptions` | [`PmwProfileOptions`](#pmwprofileoptions) | object |  | Choices for the optional profile fields. |
| `collectContact` | `bool` | boolean |  | Whether the form shows the optional follow-up email box. |
| `companyQuestion` | [`PmwCompanyQuestion`](#pmwcompanyquestion) | object |  | The company question, the one answer the form requires. |

<details><summary>Example request body</summary>

```json
{}
```

</details>

### PmWorkflowService.SubmitPmWorkflow

`POST /api/career.v1.PmWorkflowService/SubmitPmWorkflow` · **Auth:** Public · **Rate limit:** default/min

Stores one complete response and returns the respondent's id.
The whole form is posted once, at the end, so a visitor who reads
the consent text and leaves has given nothing.

**Request** — [`SubmitPmWorkflowRequest`](#submitpmworkflowrequest)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `consent` | `bool` | boolean | `bool: const: true` | Must be true: the respondent ticked the consent box. |
| `formVersion` | `string` | string | `string: min_len: 1 max_len: 40` | The form_version the page was rendered from. |
| `consentVersion` | `string` | string | `string: min_len: 1 max_len: 40` | The consent_version the respondent agreed to. |
| `profile` | [`PmwProfile`](#pmwprofile) | object |  | The optional profile. |
| `taskAnswers` | [`PmwTaskAnswer`](#pmwtaskanswer)[] | array of object | `repeated: max_items: 200` | Mark-up of the draft tasks; tasks left untouched may be omitted. |
| `addedTasks` | [`PmwAddedTask`](#pmwaddedtask)[] | array of object | `repeated: max_items: 30` | Tasks the respondent added. |
| `toolAnswers` | [`PmwToolAnswer`](#pmwtoolanswer)[] | array of object | `repeated: max_items: 30` | Tools table rows, listed and added. |
| `timeSplits` | [`PmwTimeSplitAnswer`](#pmwtimesplitanswer)[] | array of object | `repeated: max_items: 20` | The time split. |
| `timeSplitOther` | `string` | string | `string: max_len: 120` | Label the respondent gave the "Other" time split row. |
| `openAnswers` | [`PmwOpenAnswer`](#pmwopenanswer)[] | array of object | `repeated: max_items: 20` | Answers to the open questions. |
| `notes` | `string` | string | `string: max_len: 10000` | Anything else the respondent wants to say. |
| `contactEmail` | `string` | string | `string: max_len: 200` | Optional follow-up address. Stored apart from the answers. |
| `wantsFollowup` | `bool` | boolean |  | Whether the respondent is open to a follow-up conversation. |
| `turnstileToken` | `string` | string | `string: max_len: 2048` | Cloudflare Turnstile response token. |
| `startedAtMs` | `int64` | string (decimal) | `int64: gte: 0` | When the page was opened, in Unix milliseconds, so the time taken can be recorded and an instant submission treated as a bot. |
| `website` | `string` | string | `string: max_len: 200` | Honeypot. A hidden field no person sees; anything in it marks the submission as automated. |
| `synthetic` | `bool` | boolean |  | A test run (the survey's ?test=1 link, or an agent's run): stored as a test, kept out of every real dataset, and exported only under the test scope. A test run carrying a bot-check token is verified like any response; one without a token is not challenged and is capped per address instead. |

**Response** — [`SubmitPmWorkflowResponse`](#submitpmworkflowresponse)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `respondentId` | `string` | string |  | The respondent's anonymous id, such as pmw_7f3k9q2m4x8c. Shown to the respondent so they can ask for their response to be removed. |

<details><summary>Example request body</summary>

```json
{
  "consent": true,
  "formVersion": "string",
  "consentVersion": "string",
  "profile": {
    "role": "string",
    "roleOther": "string",
    "firmSize": "string",
    "yearsPm": "string",
    "activeJobs": 0,
    "jobSize": "string",
    "jobTypes": "string",
    "support": "string",
    "company": "string"
  },
  "taskAnswers": [
    {
      "taskId": "string",
      "kcr": "string",
      "frequency": "string",
      "hours": 0.5,
      "tools": "string",
      "pain": 0,
      "note": "string"
    }
  ],
  "addedTasks": [
    {
      "sectionId": "string",
      "text": "string",
      "answer": {
        "taskId": "string",
        "kcr": "string",
        "frequency": "string",
        "hours": 0.5,
        "tools": "string",
        "pain": 0,
        "note": "string"
      }
    }
  ],
  "toolAnswers": [
    {
      "toolId": "string",
      "name": "string",
      "uses": "string",
      "product": "string",
      "usedFor": "string",
      "hours": 0.5,
      "frustration": "string"
    }
  ],
  "timeSplits": [
    {
      "splitId": "string",
      "percent": 0
    }
  ],
  "timeSplitOther": "string",
  "openAnswers": [
    {
      "questionId": "string",
      "text": "string"
    }
  ],
  "notes": "string",
  "contactEmail": "string",
  "wantsFollowup": true,
  "turnstileToken": "string",
  "startedAtMs": "0",
  "website": "string",
  "synthetic": true
}
```

</details>

### PmWorkflowService.ListPmWorkflowResponses

`POST /api/career.v1.PmWorkflowService/ListPmWorkflowResponses` · **Auth:** Admin · **Rate limit:** default/min

Lists responses with their review status, newest first, for
/admin/pm-workflow.

**Request** — [`ListPmWorkflowResponsesRequest`](#listpmworkflowresponsesrequest)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `reviewStatus` | `string` | string | `string: in: "" in: "all" in: "unreviewed" in: "accepted" in: "hold" in: "excluded"` | Only responses with this status; "all" or empty for every status, "unreviewed" for those not yet reviewed. |
| `includeSynthetic` | `bool` | boolean |  | Real responses and test runs together, test runs flagged. The console lists one or the other instead (test_runs). |
| `testRuns` | `bool` | boolean |  | Test runs only, instead of real responses. The counts stay those of the real responses. |
| `companyKey` | `string` | string | `string: max_len: 200` | Only responses from this company, by grouping key. Empty for every company. |

**Response** — [`ListPmWorkflowResponsesResponse`](#listpmworkflowresponsesresponse)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `responses` | [`PmwResponseSummary`](#pmwresponsesummary)[] | array of object |  | Responses, newest first, at most 500. |
| `counts` | [`PmwStatusCount`](#pmwstatuscount)[] | array of object |  | Counts per status across every non-synthetic response. |
| `statuses` | `string`[] | array of string |  | The status vocabulary, in the order a form should offer it. |
| `reasons` | `string`[] | array of string |  | The exclusion reasons, in the order a form should offer them. |
| `companies` | [`PmwCompanyCount`](#pmwcompanycount)[] | array of object |  | The companies in the lane asked for (real responses, or test runs), whatever their status, most responses first. Not narrowed by company_key, so the list can offer the other companies. |

<details><summary>Example request body</summary>

```json
{
  "reviewStatus": "string",
  "includeSynthetic": true,
  "testRuns": true,
  "companyKey": "string"
}
```

</details>

### PmWorkflowService.GetPmWorkflowResponse

`POST /api/career.v1.PmWorkflowService/GetPmWorkflowResponse` · **Auth:** Admin · **Rate limit:** default/min

One response in full, with its review history and the follow-up
contact if one was given.

**Request** — [`GetPmWorkflowResponseRequest`](#getpmworkflowresponserequest)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `respondentId` | `string` | string | `string: min_len: 1 max_len: 40` | Anonymous respondent id. |

**Response** — [`GetPmWorkflowResponseResponse`](#getpmworkflowresponseresponse)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `summary` | [`PmwResponseSummary`](#pmwresponsesummary) | object |  | The list row. |
| `profile` | [`PmwProfile`](#pmwprofile) | object |  | The profile. |
| `tasks` | [`PmwStoredTaskAnswer`](#pmwstoredtaskanswer)[] | array of object |  | Task answers, draft and added, in instrument order. |
| `tools` | [`PmwToolAnswer`](#pmwtoolanswer)[] | array of object |  | Tools table rows, listed and added; added tools carry their name. |
| `timeSplits` | [`PmwTimeSplitAnswer`](#pmwtimesplitanswer)[] | array of object |  | The time split. |
| `timeSplitOther` | `string` | string |  | Label of the "Other" time split row. |
| `openAnswers` | [`PmwOpenAnswer`](#pmwopenanswer)[] | array of object |  | Open answers. |
| `notes` | `string` | string |  | Free notes. |
| `reviewNote` | `string` | string |  | Current curator's note. |
| `history` | [`PmwReviewEvent`](#pmwreviewevent)[] | array of object |  | Every judgement, newest first. |
| `contactEmail` | `string` | string |  | Follow-up email, when one was left. Shown here and nowhere else. |
| `wantsFollowup` | `bool` | boolean |  | Whether the respondent is open to a follow-up conversation. |
| `consentVersion` | `string` | string |  | Consent version agreed to. |

<details><summary>Example request body</summary>

```json
{
  "respondentId": "string"
}
```

</details>

### PmWorkflowService.SetPmWorkflowReview

`POST /api/career.v1.PmWorkflowService/SetPmWorkflowReview` · **Auth:** Admin · **Rate limit:** default/min

Records the owner's curation judgement on one response. Every
judgement is appended to the review history; the latest one is the
response's current status.

**Request** — [`SetPmWorkflowReviewRequest`](#setpmworkflowreviewrequest)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `respondentId` | `string` | string | `string: min_len: 1 max_len: 40` | Anonymous respondent id. |
| `status` | `string` | string | `string: in: "" in: "accepted" in: "hold" in: "excluded"` | accepted, hold, excluded, or empty to return it to not reviewed. |
| `reason` | `string` | string | `string: in: "" in: "duplicate" in: "spam" in: "off_topic" in: "identifying_content" in: "other"` | Required with excluded: duplicate, spam, off_topic, identifying_content or other. |
| `note` | `string` | string | `string: max_len: 2000` | Curator's note. Never exported. |

**Response** — [`SetPmWorkflowReviewResponse`](#setpmworkflowreviewresponse)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `summary` | [`PmwResponseSummary`](#pmwresponsesummary) | object |  | The updated list row. |

<details><summary>Example request body</summary>

```json
{
  "respondentId": "string",
  "status": "string",
  "reason": "string",
  "note": "string"
}
```

</details>

### PmWorkflowService.ExportPmWorkflowDataset

`POST /api/career.v1.PmWorkflowService/ExportPmWorkflowDataset` · **Auth:** Admin · **Rate limit:** default/min

Exports one dataset (CSV) or every dataset (JSON), keyed by
user_id (the respondent id), limited to a curation scope, or to
test runs alone, and optionally to a list of respondents. Contacts
and curator notes are never exported.

**Request** — [`ExportPmWorkflowDatasetRequest`](#exportpmworkflowdatasetrequest)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `dataset` | `string` | string | `string: in: "respondents" in: "tasks" in: "tools" in: "time_split" in: "open_answers" in: "answers" in: "all"` | respondents, tasks, tools, time_split, open_answers, answers (each CSV; answers is every part of a response, one row per answer), or all (one JSON document, one object per user_id). |
| `scope` | `string` | string | `string: in: "" in: "curated" in: "usable" in: "everything" in: "test"` | curated (accepted only, the default), usable (everything not excluded), or everything (excluded included): real responses only. test is test runs only, and the one scope that holds them. |
| `respondentIds` | `string`[] | array of string | `repeated: max_items: 500 items: string: max_len: 40` | Limit to these respondents; empty for all of them. |

**Response** — [`ExportPmWorkflowDatasetResponse`](#exportpmworkflowdatasetresponse)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `filename` | `string` | string |  | Suggested file name. |
| `contentType` | `string` | string |  | text/csv or application/json. |
| `content` | `string` | string |  | The file's content. |
| `rows` | `int32` | number |  | Data rows written (CSV) or respondents (JSON). |
| `respondents` | `int32` | number |  | Distinct respondents in the file. |

<details><summary>Example request body</summary>

```json
{
  "dataset": "string",
  "scope": "string",
  "respondentIds": [
    "string"
  ]
}
```

</details>

### PmWorkflowService.GetPmWorkflowDataset

`POST /api/career.v1.PmWorkflowService/GetPmWorkflowDataset` · **Auth:** Admin · **Rate limit:** default/min

Returns one dataset as rows of cells for the admin export builder,
which picks the rows and columns a CSV carries. Reads the same views
at the same scopes as ExportPmWorkflowDataset, with every cell
formatted as the CSV would carry it.

**Request** — [`GetPmWorkflowDatasetRequest`](#getpmworkflowdatasetrequest)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `dataset` | `string` | string | `string: in: "respondents" in: "tasks" in: "tools" in: "time_split" in: "open_answers" in: "answers"` | respondents, tasks, tools, time_split, open_answers, or answers (every part of a response, one row per answer). |
| `scope` | `string` | string | `string: in: "" in: "curated" in: "usable" in: "everything" in: "test"` | curated (accepted only, the default), usable (everything not excluded), or everything (excluded included): real responses only. test is test runs only, and the one scope that holds them. |
| `respondentIds` | `string`[] | array of string | `repeated: max_items: 500 items: string: max_len: 40` | Limit to these respondents; empty for all of them. |

**Response** — [`GetPmWorkflowDatasetResponse`](#getpmworkflowdatasetresponse)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `columns` | `string`[] | array of string |  | Column names, from the dataset's view, in order; user_id first. |
| `rows` | [`PmwDatasetRow`](#pmwdatasetrow)[] | array of object |  | The rows, each with one cell per column. |
| `respondents` | `int32` | number |  | Distinct respondents in the rows. |

<details><summary>Example request body</summary>

```json
{
  "dataset": "string",
  "scope": "string",
  "respondentIds": [
    "string"
  ]
}
```

</details>

### PmWorkflowService.WithdrawPmWorkflowResponse

`POST /api/career.v1.PmWorkflowService/WithdrawPmWorkflowResponse` · **Auth:** Admin · **Rate limit:** default/min

Deletes a response and everything it holds because the respondent
asked, keeping only a tombstone (respondent id, when, who, why) so the
deletion itself is on record.

**Request** — [`WithdrawPmWorkflowResponseRequest`](#withdrawpmworkflowresponserequest)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `respondentId` | `string` | string | `string: min_len: 1 max_len: 40` | Anonymous respondent id, as the respondent quoted it. |
| `note` | `string` | string | `string: max_len: 500` | How the request arrived; kept on the tombstone. |

**Response** — [`WithdrawPmWorkflowResponseResponse`](#withdrawpmworkflowresponseresponse)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `deleted` | `bool` | boolean |  | Whether a response was found and deleted. |

<details><summary>Example request body</summary>

```json
{
  "respondentId": "string",
  "note": "string"
}
```

</details>

### PmWorkflowService.SetPmWorkflowTest

`POST /api/career.v1.PmWorkflowService/SetPmWorkflowTest` · **Auth:** Admin · **Rate limit:** default/min

Marks a response as a test run, or back as a real response. A test
run leaves every real dataset and scope and can be exported only
under the test scope; the change is kept in the response's history.

**Request** — [`SetPmWorkflowTestRequest`](#setpmworkflowtestrequest)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `respondentId` | `string` | string | `string: min_len: 1 max_len: 40` | Anonymous respondent id. |
| `test` | `bool` | boolean |  | true for a test run, false for a real response. |
| `note` | `string` | string | `string: max_len: 2000` | Why, kept in the response's history. Never exported. |

**Response** — [`SetPmWorkflowTestResponse`](#setpmworkflowtestresponse)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `summary` | [`PmwResponseSummary`](#pmwresponsesummary) | object |  | The updated list row. |

<details><summary>Example request body</summary>

```json
{
  "respondentId": "string",
  "test": true,
  "note": "string"
}
```

</details>

### PmWorkflowService.SetPmWorkflowCompany

`POST /api/career.v1.PmWorkflowService/SetPmWorkflowCompany` · **Auth:** Admin · **Rate limit:** default/min

Corrects the company a response was given under: to join two
spellings the grouping rule keeps apart, or to fix a typo. The name
is held to the same rule as the survey's own field and its grouping
key is worked out again; the change is kept in the response's
history. The audit row records the correction, not the name.

**Request** — [`SetPmWorkflowCompanyRequest`](#setpmworkflowcompanyrequest)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `respondentId` | `string` | string | `string: min_len: 1 max_len: 40` | Anonymous respondent id. |
| `company` | `string` | string | `string: min_len: 1 max_len: 400` | The company's name, held to the same rule as the survey's field. |
| `note` | `string` | string | `string: max_len: 2000` | Why, kept in the response's history beside the name it replaced. Never exported. |

**Response** — [`SetPmWorkflowCompanyResponse`](#setpmworkflowcompanyresponse)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `summary` | [`PmwResponseSummary`](#pmwresponsesummary) | object |  | The updated list row. |

<details><summary>Example request body</summary>

```json
{
  "respondentId": "string",
  "company": "string",
  "note": "string"
}
```

</details>

## SidecarService

Embedding, reranking, classification, and batch jobs.

> **Internal.** Served over gRPC on the Compose network only and never routed by the reverse proxy. Documented here because the API's request path depends on it.

| Method | Path | Auth | Rate limit /min | Request → Response | Summary |
|---|---|---|---|---|---|
| [`Embed`](#sidecarservice-embed) | `/career.sidecar.v1.SidecarService/Embed (gRPC)` | — | — | `EmbedRequest` → `EmbedResponse` | Embeds one or more texts with the corpus's embedding model. |
| [`Rerank`](#sidecarservice-rerank) | `/career.sidecar.v1.SidecarService/Rerank (gRPC)` | — | — | `RerankRequest` → `RerankResponse` | Re-scores candidate chunks against a query with a cross-encoder and returns the top-k. |
| [`Classify`](#sidecarservice-classify) | `/career.sidecar.v1.SidecarService/Classify (gRPC)` | — | — | `ClassifyRequest` → `ClassifyResponse` | Classifies a member message as in scope, out of scope, or a suspected prompt injection. |
| [`RunJob`](#sidecarservice-runjob) | `/career.sidecar.v1.SidecarService/RunJob (gRPC)` | — | — | `RunJobRequest` → `RunJobResponse` | Starts a batch job (the same operations as `career-cli`). |
| [`GetJob`](#sidecarservice-getjob) | `/career.sidecar.v1.SidecarService/GetJob (gRPC)` | — | — | `GetJobRequest` → `GetJobResponse` | Returns a job's status. |
| [`Health`](#sidecarservice-health) | `/career.sidecar.v1.SidecarService/Health (gRPC)` | — | — | `HealthRequest` → `HealthResponse` | Reports readiness: models loaded, storage reachable, version. |
| [`Generate`](#sidecarservice-generate) | `/career.sidecar.v1.SidecarService/Generate (gRPC)` | — | — | `GenerateRequest` → `GenerateResponse` | Runs one chat completion with the configured LLM provider (Ollama locally / on-host, a hosted API later, stub in CI). |
| [`RenderResume`](#sidecarservice-renderresume) | `/career.sidecar.v1.SidecarService/RenderResume (gRPC)` | — | — | `RenderResumeRequest` → `RenderResumeResponse` | Renders a verified résumé (the API's structured JSON) to a PDF with Typst and applies an owner password so the file opens freely but cannot be edited. |
| [`RenderDecisionTestReport`](#sidecarservice-renderdecisiontestreport) | `/career.sidecar.v1.SidecarService/RenderDecisionTestReport (gRPC)` | — | — | `RenderDecisionTestReportRequest` → `RenderDecisionTestReportResponse` | Renders a decision test results report to two PDFs: the participant's copy and the owner's copy. |

### SidecarService.Embed

`/career.sidecar.v1.SidecarService/Embed` (gRPC)

Embeds one or more texts with the corpus's embedding model. Query and
document embeddings go through this single implementation so ingest and
retrieval never diverge. Deadline on the request path: 2 s.

**Request** — [`EmbedRequest`](#embedrequest)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `texts` | `string`[] | array of string | `repeated: min_items: 1 max_items: 64 items: string: min_len: 1 max_len: 8000` | Texts, 1–64 per call; each at most 8,000 characters. |
| `purpose` | [`EmbedPurpose`](#embedpurpose) | string (enum name) | `enum: defined_only: true not_in: 0` | Purpose. |

**Response** — [`EmbedResponse`](#embedresponse)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `embeddings` | [`Embedding`](#embedding)[] | array of object |  | One embedding per input text. |
| `model` | `string` | string |  | Model identifier. |
| `dimensions` | `int32` | number |  | Vector dimensions. |

<details><summary>Example request body</summary>

```json
{
  "texts": [
    "string"
  ],
  "purpose": "EMBED_PURPOSE_QUERY"
}
```

</details>

### SidecarService.Rerank

`/career.sidecar.v1.SidecarService/Rerank` (gRPC)

Re-scores candidate chunks against a query with a cross-encoder and
returns the top-k. Deadline on the request path: 3 s; on timeout the API
keeps the hybrid-retrieval order.

**Request** — [`RerankRequest`](#rerankrequest)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `query` | `string` | string | `string: min_len: 1 max_len: 4000` | The query. |
| `candidates` | [`RerankCandidate`](#rerankcandidate)[] | array of object | `repeated: min_items: 1 max_items: 100` | Candidates, 1–100. |
| `topK` | `int32` | number | `int32: lte: 50 gte: 1` | How many to return, 1–50. |

**Response** — [`RerankResponse`](#rerankresponse)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `scores` | [`RerankScore`](#rerankscore)[] | array of object |  | Top-k in descending score. |
| `model` | `string` | string |  | Model identifier. |

<details><summary>Example request body</summary>

```json
{
  "query": "string",
  "candidates": [
    {
      "id": "string",
      "text": "string"
    }
  ],
  "topK": 0
}
```

</details>

### SidecarService.Classify

`/career.sidecar.v1.SidecarService/Classify` (gRPC)

Classifies a member message as in scope, out of scope, or a suspected
prompt injection. Deadline: 1 s; on timeout the API treats the message as
UNCERTAIN and lets the persona prompt's own scope rules decide.

**Request** — [`ClassifyRequest`](#classifyrequest)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `text` | `string` | string | `string: min_len: 1 max_len: 4000` | The member message. |
| `conversationSummary` | `string` | string | `string: max_len: 2000` | Short summary of the conversation so far; optional. |

**Response** — [`ClassifyResponse`](#classifyresponse)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `scope` | [`Scope`](#scope) | string (enum name) |  | Verdict. |
| `confidence` | `float` | number |  | Confidence in [0, 1]. |
| `reason` | `string` | string |  | Short reason, for the review queue. |

<details><summary>Example request body</summary>

```json
{
  "text": "string",
  "conversationSummary": "string"
}
```

</details>

### SidecarService.RunJob

`/career.sidecar.v1.SidecarService/RunJob` (gRPC)

Starts a batch job (the same operations as `career-cli`). Returns
immediately with a job ID.

**Request** — [`RunJobRequest`](#runjobrequest)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `kind` | [`JobKind`](#jobkind) | string (enum name) | `enum: defined_only: true not_in: 0` | Which job. |
| `args` | map<`string`, `string`> | object of string | `map: max_pairs: 16` | Job arguments, e.g. `{"content_ids": "prj-mdemg,art-ftw"}`. |
| `requestedBy` | `string` | string | `string: max_len: 128` | Who requested it, for the job log (`scheduler`, `admin:<member_id>`, `ci`). |

**Response** — [`RunJobResponse`](#runjobresponse)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `jobId` | `string` | string |  | Job ID. |

<details><summary>Example request body</summary>

```json
{
  "kind": "JOB_KIND_CONTENT_VALIDATE",
  "args": {
    "key": "string"
  },
  "requestedBy": "string"
}
```

</details>

### SidecarService.GetJob

`/career.sidecar.v1.SidecarService/GetJob` (gRPC)

Returns a job's status.

**Request** — [`GetJobRequest`](#getjobrequest)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `jobId` | `string` | string | `string: min_len: 1 max_len: 64` | Job ID. |

**Response** — [`GetJobResponse`](#getjobresponse)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `jobId` | `string` | string |  | Job ID. |
| `kind` | [`JobKind`](#jobkind) | string (enum name) |  | Which job. |
| `status` | [`JobStatus`](#jobstatus) | string (enum name) |  | Status. |
| `progressPct` | `int32` | number |  | Progress in percent, when reported. |
| `startedAt` | `Timestamp` | string (RFC 3339, UTC) |  | Start time. |
| `finishedAt` | `Timestamp` | string (RFC 3339, UTC) |  | Finish time. |
| `summary` | `string` | string |  | Summary or error text. |
| `logTail` | `string`[] | array of string |  | Last 50 log lines. |

<details><summary>Example request body</summary>

```json
{
  "jobId": "string"
}
```

</details>

### SidecarService.Health

`/career.sidecar.v1.SidecarService/Health` (gRPC)

Reports readiness: models loaded, storage reachable, version.

**Request** — [`HealthRequest`](#healthrequest)

_No fields; send `{}`._

**Response** — [`HealthResponse`](#healthresponse)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `ready` | `bool` | boolean |  | True when the sidecar can serve request-path RPCs. |
| `embedderReady` | `bool` | boolean |  | Embedding model loaded or reachable. |
| `rerankerReady` | `bool` | boolean |  | Reranker loaded (optional component). |
| `storageReady` | `bool` | boolean |  | Object storage reachable. |
| `version` | `string` | string |  | Sidecar version. |
| `llmReady` | `bool` | boolean |  | LLM provider reachable and serving its configured model, confirmed by asking it rather than by reading configuration. This used to report only that a provider was configured, which meant stopping Ollama did not change the answer and every call failed later, at request time, one posting at a time. |
| `llmProvider` | `string` | string |  | LLM provider name (`stub`, `ollama:<model>`) so the API can decide whether structured pipelines are meaningful. |
| `rendererReady` | `bool` | boolean |  | PDF renderer available (Typst compiler importable). |
| `llmDetail` | `string` | string |  | Why llm_ready is false: the server unreachable, the model absent from its tag list, and so on. Empty when llm_ready is true. Carried so the api can log a cause rather than the bare fact of a refusal. |

<details><summary>Example request body</summary>

```json
{}
```

</details>

### SidecarService.Generate

`/career.sidecar.v1.SidecarService/Generate` (gRPC)

Runs one chat completion with the configured LLM provider (Ollama
locally / on-host, a hosted API later, stub in CI). Non-streaming;
the API uses it for background generation (JD-tailored résumés).
The API owns the prompt text and its version; the sidecar is a
provider gateway and never rewrites prompts. Deadline is set by the
caller and can be minutes on CPU inference.

**Request** — [`GenerateRequest`](#generaterequest)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `system` | `string` | string | `string: max_len: 32000` | System prompt (persona, rules, output format). Owned by the API's prompt registry; pinned by (prompt_id, prompt_version) there. |
| `user` | `string` | string | `string: min_len: 1 max_len: 200000` | User turn: the task plus any retrieved evidence, with untrusted text already wrapped in delimiters by the caller. |
| `maxTokens` | `int32` | number | `int32: lte: 8192 gte: 0` | Completion cap in tokens; 0 uses the provider default. |
| `temperature` | `float` | number | `float: lte: 2.0 gte: 0.0` | Sampling temperature; 0 is deterministic where the provider allows. |
| `json` | `bool` | boolean |  | Ask the provider for a JSON object response. |
| `traceId` | `string` | string | `string: max_len: 64` | Caller trace id for log correlation (e.g. `jd:42`). |
| `jsonSchema` | `string` | string | `string: max_len: 32000` | JSON Schema (draft 2020-12 subset) the response must satisfy. Providers that support constrained decoding (Ollama `format`) enforce it; others fall back to plain JSON mode and the caller validates. Implies json=true. |

**Response** — [`GenerateResponse`](#generateresponse)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `text` | `string` | string |  | Generated text with any reasoning scaffolding stripped. |
| `model` | `string` | string |  | Provider model identifier (e.g. `ollama:qwen3:14b`). |
| `promptTokens` | `int32` | number |  | Prompt tokens as reported by the provider; 0 if unknown. |
| `completionTokens` | `int32` | number |  | Completion tokens as reported by the provider; 0 if unknown. |
| `latencyMs` | `int64` | string (decimal) |  | Wall-clock time of the provider call in milliseconds. |
| `finishReason` | `string` | string |  | Provider finish reason (`stop`, `length`, ...), empty if unknown. |
| `promptEvalMs` | `int64` | string (decimal) |  | Milliseconds the provider spent evaluating the prompt, as it reported them. This is what a reader waits before the first word, so on a CPU-only host it is the number that decides whether an answer feels slow; latency_ms alone cannot separate it from the time spent writing. Zero when the provider does not report it. |
| `evalMs` | `int64` | string (decimal) |  | Milliseconds the provider spent generating, as it reported them. With prompt_eval_ms this splits the wait into the part that grows with retrieved context and the part that grows with answer length, which are fixed in completely different ways. Zero when the provider does not report it. |

<details><summary>Example request body</summary>

```json
{
  "system": "string",
  "user": "string",
  "maxTokens": 0,
  "temperature": 0.5,
  "json": true,
  "traceId": "string",
  "jsonSchema": "string"
}
```

</details>

### SidecarService.RenderResume

`/career.sidecar.v1.SidecarService/RenderResume` (gRPC)

Renders a verified résumé (the API's structured JSON) to a PDF with
Typst and applies an owner password so the file opens freely but
cannot be edited. Rendering never touches a model.

**Request** — [`RenderResumeRequest`](#renderresumerequest)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `resumeJson` | `string` | string | `string: min_len: 2 max_len: 200000` | The verified résumé JSON (headline, summary, competencies, experience, education). Source ids are ignored by the renderer. |
| `ownerPassword` | `string` | string | `string: min_len: 1 max_len: 128` | Owner password that locks editing; the user password is always empty so the PDF opens without a prompt. Required. |
| `traceId` | `string` | string | `string: max_len: 64` | Caller trace id for log correlation (e.g. `jd:42`). |

**Response** — [`RenderResumeResponse`](#renderresumeresponse)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `pdf` | `bytes` | string (base64) |  | The encrypted PDF. |
| `pages` | `int32` | number |  | Page count. |
| `engine` | `string` | string |  | Renderer identifier (e.g. `typst:0.15.0`). |

<details><summary>Example request body</summary>

```json
{
  "resumeJson": "string",
  "ownerPassword": "string",
  "traceId": "string"
}
```

</details>

### SidecarService.RenderDecisionTestReport

`/career.sidecar.v1.SidecarService/RenderDecisionTestReport` (gRPC)

Renders a decision test results report to two PDFs: the
participant's copy and the owner's copy. The API sends the report
as a finished document, every figure worked out and every sentence
chosen; the sidecar draws the charts and lays out the pages, and
decides nothing. Rendering never touches a model.

**Request** — [`RenderDecisionTestReportRequest`](#renderdecisiontestreportrequest)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `documentJson` | `string` | string | `string: min_len: 2 max_len: 2000000` | The report document as JSON: a list of blocks (headings, paragraphs, tables, chart payloads), some marked for one copy only. Its `schema` field must match the version this sidecar draws. |
| `traceId` | `string` | string | `string: max_len: 64` | Caller trace id for log correlation (e.g. `dt:aaaaaaaa`). |

**Response** — [`RenderDecisionTestReportResponse`](#renderdecisiontestreportresponse)

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `participantPdf` | `bytes` | string (base64) |  | The participant's copy. It carries no question, no answer option and no item code. |
| `ownerPdf` | `bytes` | string (base64) |  | The owner's copy, which adds the blocks the document marks for the owner: the answer-by-answer table and the questions with their answers. |
| `participantPages` | `int32` | number |  | Page count of the participant's copy. |
| `ownerPages` | `int32` | number |  | Page count of the owner's copy. |
| `engine` | `string` | string |  | Renderer identifier (e.g. `reportlab:5.1.0+matplotlib:3.11.2+Liberation Sans`). |

<details><summary>Example request body</summary>

```json
{
  "documentJson": "string",
  "traceId": "string"
}
```

</details>

## Types

Every message and enum, in declaration order. Request and response messages already shown above are included so links resolve.

### EmbedRequest

Texts to embed.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `texts` | `string`[] | array of string | `repeated: min_items: 1 max_items: 64 items: string: min_len: 1 max_len: 8000` | Texts, 1–64 per call; each at most 8,000 characters. |
| `purpose` | [`EmbedPurpose`](#embedpurpose) | string (enum name) | `enum: defined_only: true not_in: 0` | Purpose. |

### Embedding

One embedding vector.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `values` | `float`[] | array of number |  | Vector components. |

### EmbedResponse

Embeddings in request order.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `embeddings` | [`Embedding`](#embedding)[] | array of object |  | One embedding per input text. |
| `model` | `string` | string |  | Model identifier. |
| `dimensions` | `int32` | number |  | Vector dimensions. |

### RerankCandidate

A candidate chunk for reranking.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `id` | `string` | string | `string: min_len: 1 max_len: 64` | Chunk ID. |
| `text` | `string` | string | `string: min_len: 1 max_len: 8000` | Chunk text. |

### RerankRequest

Rerank request.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `query` | `string` | string | `string: min_len: 1 max_len: 4000` | The query. |
| `candidates` | [`RerankCandidate`](#rerankcandidate)[] | array of object | `repeated: min_items: 1 max_items: 100` | Candidates, 1–100. |
| `topK` | `int32` | number | `int32: lte: 50 gte: 1` | How many to return, 1–50. |

### RerankScore

A reranked candidate.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `id` | `string` | string |  | Chunk ID. |
| `score` | `float` | number |  | Relevance score (higher is better). |

### RerankResponse

Reranked candidates.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `scores` | [`RerankScore`](#rerankscore)[] | array of object |  | Top-k in descending score. |
| `model` | `string` | string |  | Model identifier. |

### ClassifyRequest

Classification request.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `text` | `string` | string | `string: min_len: 1 max_len: 4000` | The member message. |
| `conversationSummary` | `string` | string | `string: max_len: 2000` | Short summary of the conversation so far; optional. |

### ClassifyResponse

Classification result.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `scope` | [`Scope`](#scope) | string (enum name) |  | Verdict. |
| `confidence` | `float` | number |  | Confidence in [0, 1]. |
| `reason` | `string` | string |  | Short reason, for the review queue. |

### RunJobRequest

Job start.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `kind` | [`JobKind`](#jobkind) | string (enum name) | `enum: defined_only: true not_in: 0` | Which job. |
| `args` | map<`string`, `string`> | object of string | `map: max_pairs: 16` | Job arguments, e.g. `{"content_ids": "prj-mdemg,art-ftw"}`. |
| `requestedBy` | `string` | string | `string: max_len: 128` | Who requested it, for the job log (`scheduler`, `admin:<member_id>`, `ci`). |

### RunJobResponse

Job handle.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `jobId` | `string` | string |  | Job ID. |

### GetJobRequest

Job status request.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `jobId` | `string` | string | `string: min_len: 1 max_len: 64` | Job ID. |

### GetJobResponse

Job status.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `jobId` | `string` | string |  | Job ID. |
| `kind` | [`JobKind`](#jobkind) | string (enum name) |  | Which job. |
| `status` | [`JobStatus`](#jobstatus) | string (enum name) |  | Status. |
| `progressPct` | `int32` | number |  | Progress in percent, when reported. |
| `startedAt` | `Timestamp` | string (RFC 3339, UTC) |  | Start time. |
| `finishedAt` | `Timestamp` | string (RFC 3339, UTC) |  | Finish time. |
| `summary` | `string` | string |  | Summary or error text. |
| `logTail` | `string`[] | array of string |  | Last 50 log lines. |

### GenerateRequest

One chat completion.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `system` | `string` | string | `string: max_len: 32000` | System prompt (persona, rules, output format). Owned by the API's prompt registry; pinned by (prompt_id, prompt_version) there. |
| `user` | `string` | string | `string: min_len: 1 max_len: 200000` | User turn: the task plus any retrieved evidence, with untrusted text already wrapped in delimiters by the caller. |
| `maxTokens` | `int32` | number | `int32: lte: 8192 gte: 0` | Completion cap in tokens; 0 uses the provider default. |
| `temperature` | `float` | number | `float: lte: 2.0 gte: 0.0` | Sampling temperature; 0 is deterministic where the provider allows. |
| `json` | `bool` | boolean |  | Ask the provider for a JSON object response. |
| `traceId` | `string` | string | `string: max_len: 64` | Caller trace id for log correlation (e.g. `jd:42`). |
| `jsonSchema` | `string` | string | `string: max_len: 32000` | JSON Schema (draft 2020-12 subset) the response must satisfy. Providers that support constrained decoding (Ollama `format`) enforce it; others fall back to plain JSON mode and the caller validates. Implies json=true. |

### GenerateResponse

Completion result plus the accounting the API's usage ledger needs.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `text` | `string` | string |  | Generated text with any reasoning scaffolding stripped. |
| `model` | `string` | string |  | Provider model identifier (e.g. `ollama:qwen3:14b`). |
| `promptTokens` | `int32` | number |  | Prompt tokens as reported by the provider; 0 if unknown. |
| `completionTokens` | `int32` | number |  | Completion tokens as reported by the provider; 0 if unknown. |
| `latencyMs` | `int64` | string (decimal) |  | Wall-clock time of the provider call in milliseconds. |
| `finishReason` | `string` | string |  | Provider finish reason (`stop`, `length`, ...), empty if unknown. |
| `promptEvalMs` | `int64` | string (decimal) |  | Milliseconds the provider spent evaluating the prompt, as it reported them. This is what a reader waits before the first word, so on a CPU-only host it is the number that decides whether an answer feels slow; latency_ms alone cannot separate it from the time spent writing. Zero when the provider does not report it. |
| `evalMs` | `int64` | string (decimal) |  | Milliseconds the provider spent generating, as it reported them. With prompt_eval_ms this splits the wait into the part that grows with retrieved context and the part that grows with answer length, which are fixed in completely different ways. Zero when the provider does not report it. |

### RenderResumeRequest

Résumé render request.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `resumeJson` | `string` | string | `string: min_len: 2 max_len: 200000` | The verified résumé JSON (headline, summary, competencies, experience, education). Source ids are ignored by the renderer. |
| `ownerPassword` | `string` | string | `string: min_len: 1 max_len: 128` | Owner password that locks editing; the user password is always empty so the PDF opens without a prompt. Required. |
| `traceId` | `string` | string | `string: max_len: 64` | Caller trace id for log correlation (e.g. `jd:42`). |

### RenderResumeResponse

Résumé render result.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `pdf` | `bytes` | string (base64) |  | The encrypted PDF. |
| `pages` | `int32` | number |  | Page count. |
| `engine` | `string` | string |  | Renderer identifier (e.g. `typst:0.15.0`). |

### RenderDecisionTestReportRequest

Decision test report render request.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `documentJson` | `string` | string | `string: min_len: 2 max_len: 2000000` | The report document as JSON: a list of blocks (headings, paragraphs, tables, chart payloads), some marked for one copy only. Its `schema` field must match the version this sidecar draws. |
| `traceId` | `string` | string | `string: max_len: 64` | Caller trace id for log correlation (e.g. `dt:aaaaaaaa`). |

### RenderDecisionTestReportResponse

Decision test report render result.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `participantPdf` | `bytes` | string (base64) |  | The participant's copy. It carries no question, no answer option and no item code. |
| `ownerPdf` | `bytes` | string (base64) |  | The owner's copy, which adds the blocks the document marks for the owner: the answer-by-answer table and the questions with their answers. |
| `participantPages` | `int32` | number |  | Page count of the participant's copy. |
| `ownerPages` | `int32` | number |  | Page count of the owner's copy. |
| `engine` | `string` | string |  | Renderer identifier (e.g. `reportlab:5.1.0+matplotlib:3.11.2+Liberation Sans`). |

### HealthRequest

Empty.

_No fields._

### HealthResponse

Readiness.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `ready` | `bool` | boolean |  | True when the sidecar can serve request-path RPCs. |
| `embedderReady` | `bool` | boolean |  | Embedding model loaded or reachable. |
| `rerankerReady` | `bool` | boolean |  | Reranker loaded (optional component). |
| `storageReady` | `bool` | boolean |  | Object storage reachable. |
| `version` | `string` | string |  | Sidecar version. |
| `llmReady` | `bool` | boolean |  | LLM provider reachable and serving its configured model, confirmed by asking it rather than by reading configuration. This used to report only that a provider was configured, which meant stopping Ollama did not change the answer and every call failed later, at request time, one posting at a time. |
| `llmProvider` | `string` | string |  | LLM provider name (`stub`, `ollama:<model>`) so the API can decide whether structured pipelines are meaningful. |
| `rendererReady` | `bool` | boolean |  | PDF renderer available (Typst compiler importable). |
| `llmDetail` | `string` | string |  | Why llm_ready is false: the server unreachable, the model absent from its tag list, and so on. Empty when llm_ready is true. Carried so the api can log a cause rather than the bare fact of a refusal. |

### TrackWeight

Relevance of a content item to one track, as authored in the item's
frontmatter. Weights are in [0, 1].

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `trackId` | `string` | string | `string: min_len: 1 max_len: 64 pattern: "^[a-z0-9-]+$"` | Track identifier from `content/tracks.yaml`, e.g. `automation-control`. |
| `weight` | `float` | number | `float: lte: 1.0 gte: 0.0` | Weight in [0, 1]. |

### Track

A curated area of the owner's experience. Members declare interest in
tracks; content carries track weights; tailoring orders by the product.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `id` | `string` | string |  | Stable identifier, e.g. `ai-agentic`. |
| `name` | `string` | string |  | Display name, e.g. "AI/ML, agentic systems, and RAG". |
| `framing` | `string` | string |  | One-paragraph framing in the owner's voice. |
| `startHere` | `string`[] | array of string |  | Content IDs of the "Start here" reading path, in order. |
| `suggestedQuestions` | `string`[] | array of string |  | Suggested assistant questions for this track. |
| `resumeVariant` | `string` | string |  | Résumé variant that best fits the track (a DownloadItem.variant). |

### ContentSummary

A content item as it appears in lists, feeds, and citations. The full
body and type-specific details are returned by ContentService.GetContent.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `id` | `string` | string |  | Stable content ID from frontmatter, e.g. `prj-mdemg`. |
| `slug` | `string` | string |  | URL segment, e.g. `mdemg`. |
| `type` | [`ContentType`](#contenttype) | string (enum name) |  | Content kind. |
| `title` | `string` | string |  | Title. |
| `summary` | `string` | string |  | One- or two-sentence summary (≤ 240 characters). |
| `published` | `Timestamp` | string (RFC 3339, UTC) |  | First publication date. |
| `updated` | `Timestamp` | string (RFC 3339, UTC) |  | Last material update. |
| `tags` | `string`[] | array of string |  | Free-form tags. |
| `tracks` | [`TrackWeight`](#trackweight)[] | array of object |  | Track weights as authored. |
| `relevance` | `float` | number |  | Relevance score for the calling member under current tailoring (§8.8 of the FSD). Zero when tailoring is off. |
| `reason` | `string` | string |  | Human-readable reason the item is ranked where it is, e.g. "Shown first because you selected Industrial automation". Empty when tailoring is off. |
| `isNew` | `bool` | boolean |  | True when published or materially updated since the member's last visit. |
| `viewed` | `bool` | boolean |  | True when the member has viewed the item. |
| `saved` | `bool` | boolean |  | True when the member has saved the item. |
| `path` | `string` | string |  | Path of the site page for the item, e.g. `/projects/mdemg`. |

### PageRequest

Cursor pagination for list requests.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `pageSize` | `int32` | number | `int32: lte: 100 gte: 0` | Items per page, 1–100. Zero selects the default of 20. |
| `pageToken` | `string` | string | `string: max_len: 512` | Opaque cursor from a previous response; empty for the first page. |

### PageResponse

Cursor pagination for list responses.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `nextPageToken` | `string` | string |  | Cursor for the next page; empty when there are no more items. |
| `totalCount` | `int32` | number |  | Total items matching the request, when cheap to compute; otherwise 0. |

### TrackInterest

A member's declared interest in a track.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `trackId` | `string` | string | `string: min_len: 1 max_len: 64 pattern: "^[a-z0-9-]+$"` | Track identifier. |
| `weight` | `float` | number | `float: lte: 1.0 gte: 0.0` | Interest weight in [0, 1]; the questionnaire assigns 1.0. |
| `source` | [`InterestSource`](#interestsource) | string (enum name) |  | Where the interest came from. |

### Profile

Questionnaire answers and tailoring settings. All fields are optional.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `seniority` | `string` | string | `string: max_len: 64` | Seniority of the role the member is hiring for, free text (e.g. "Director", "VP", "Principal"). |
| `hiringFor` | `string` | string | `string: max_len: 200` | The role being hired for, free text. |
| `priorities` | [`Priority`](#priority)[] | array of string (enum name) | `repeated: max_items: 3 items: enum: defined_only: true` | What matters most, up to three. |
| `heardFrom` | `string` | string | `string: max_len: 200` | How the member heard of the owner, free text. |
| `tailoringEnabled` | `bool` | boolean |  | Whether tailoring is enabled ("Show everything" toggles this off). |
| `questionnaireCompletedAt` | `Timestamp` | string (RFC 3339, UTC) |  | When the questionnaire was completed or skipped; unset until then. |

### Me

The calling member. Returned by sign-in, verification, GetMe, and GetHome.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `id` | `string` | string |  | Member ID (UUID). |
| `name` | `string` | string |  | Display name. |
| `email` | `string` | string |  | Email address (verified unless status is UNVERIFIED). |
| `organization` | `string` | string |  | Organization, self-reported. |
| `statedRole` | `string` | string |  | Stated role or title, self-reported. |
| `status` | [`MemberStatus`](#memberstatus) | string (enum name) |  | Account status. |
| `role` | [`MemberRole`](#memberrole) | string (enum name) |  | Account role. |
| `mfaEnrolled` | `bool` | boolean |  | Whether TOTP MFA is enrolled (admins only). |
| `profile` | [`Profile`](#profile) | object |  | Questionnaire answers and tailoring settings. |
| `interests` | [`TrackInterest`](#trackinterest)[] | array of object |  | Declared track interests. |
| `consentVersion` | `string` | string |  | Version of the consent text the member accepted at registration. |
| `createdAt` | `Timestamp` | string (RFC 3339, UTC) |  | Registration time. |
| `lastSeenAt` | `Timestamp` | string (RFC 3339, UTC) |  | Start of the previous session, for welcome-back copy; unset on first visit. |
| `linkedProviders` | `string`[] | array of string |  | Linked social sign-in providers, e.g. ["linkedin"]. |
| `expiresAt` | `Timestamp` | string (RFC 3339, UTC) |  | When this member's access ends (from users.expires_at). Unset for permanent access and for non-active statuses. |
| `lastNotificationKind` | `string` | string |  | Kind of the last notification email the API sent to this member, e.g. "user_approved" / "user_declined" / "expiry_warn". Empty until the first send. Only populated on admin-side responses. |
| `lastNotificationAt` | `Timestamp` | string (RFC 3339, UTC) |  | Wall-clock time of the last notification send attempt (success OR failure). Admin-side only. |
| `lastNotificationError` | `string` | string |  | Truncated provider error from the last failed send; empty on success. Admin-side only. |
| `pilotApproved` | `bool` | boolean |  | Whether this member may enter the pilot area (FSD FR-PLT-01). Set from the whitelist entry at auto-approval or by an admin on the member page; admins see the pilot area whatever this says. |

### ActivityEvent

A recorded member action. Sent by the client in batches
(ActivityService.RecordEvents) and returned in history views.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `kind` | [`ActivityEvent.Kind`](#activityeventkind) | string (enum name) | `enum: defined_only: true not_in: 0` | What happened. |
| `contentId` | `string` | string | `string: max_len: 128` | Content item involved, when any. |
| `occurredAt` | `Timestamp` | string (RFC 3339, UTC) |  | When it happened on the client; the server clamps to [now − 24h, now]. |
| `dwellMs` | `int32` | number | `int32: gte: 0` | Time spent on a content page in milliseconds (VIEW only). |
| `query` | `string` | string | `string: max_len: 200` | Search query (SEARCH only). |
| `conversationId` | `string` | string | `string: max_len: 64` | Conversation involved (CHAT and ESCALATE only). |
| `variant` | `string` | string | `string: max_len: 64` | Résumé variant downloaded (DOWNLOAD only). |
| `clientEventId` | `string` | string | `string: max_len: 64` | Client-generated ID used to de-duplicate retried batches. |
| `content` | [`ContentSummary`](#contentsummary) | object |  | Summary of the content item, populated in history responses only. |

### RecordEventsRequest

A batch of events.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `events` | [`ActivityEvent`](#activityevent)[] | array of object | `repeated: min_items: 1 max_items: 50` | Events, 1–50 per batch. |

### RecordEventsResponse

Batch result.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `accepted` | `int32` | number |  | Events accepted (new). |
| `duplicates` | `int32` | number |  | Events ignored as duplicates. |

### AdminQuery

One query offered in the admin dropdown.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `id` | `string` | string |  | Stable id sent back to run it. |
| `label` | `string` | string |  | What the dropdown shows. |
| `detail` | `string` | string |  | What the result means. |

### ListAdminQueriesRequest

Empty: the list is the same for every admin.

_No fields._

### ListAdminQueriesResponse

The queries an admin may run.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `queries` | [`AdminQuery`](#adminquery)[] | array of object |  | Offered queries, in display order. |

### RunAdminQueryRequest

Run one named query.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `id` | `string` | string | `string: min_len: 1 max_len: 64` | Id from ListAdminQueries. Anything else is refused. |

### AdminQueryRow

One row of a query result.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `cells` | `string`[] | array of string |  | Cells, in the same order as the response's columns. A NULL is an empty string, because a gap reads better in a column of counts than the word "null", which invites being read as a value. |

### RunAdminQueryResponse

What the query returned.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `query` | [`AdminQuery`](#adminquery) | object |  | The query that ran, echoed so the surface can label the result. |
| `result` | `string` | string |  | A one-line summary of the table below. Deprecated. This was the whole result before it became rows and columns, and it is kept because the breaking-change rules here are FILE, the strictest set, which forbids removing a field even when its number is reserved. That is the right default: a client built against the old contract keeps working rather than silently reading nothing. Still populated rather than emptied, for the same reason. One row becomes its cells joined; several become a count. |
| `ranAt` | `Timestamp` | string (RFC 3339, UTC) |  | When it ran. |
| `columns` | `string`[] | array of string |  | Column headers, taken from the statement itself so a query and its header cannot drift apart. |
| `rows` | [`AdminQueryRow`](#adminqueryrow)[] | array of object |  | Rows, capped server side. Every query here aggregates, so a long result means a GROUP BY went wider than expected. |

### Conversation

A conversation header.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `id` | `string` | string |  | Conversation ID. |
| `title` | `string` | string |  | Title, derived from the first question unless renamed. |
| `startedAt` | `Timestamp` | string (RFC 3339, UTC) |  | Start time. |
| `lastMessageAt` | `Timestamp` | string (RFC 3339, UTC) |  | Time of the last message. |
| `messageCount` | `int32` | number |  | Number of messages. |
| `personaVersion` | `string` | string |  | Persona version in effect. |
| `contextContentId` | `string` | string |  | Content item the conversation was opened from, when any. |

### Citation

A source cited by an assistant message.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `chunkId` | `string` | string |  | Corpus chunk ID. |
| `contentId` | `string` | string |  | Content item the chunk belongs to; empty for private-corpus sources. |
| `title` | `string` | string |  | Title to display. |
| `path` | `string` | string |  | Site path to link to; empty for private-corpus sources. |
| `heading` | `string` | string |  | Heading within the item, when known. |
| `rank` | `int32` | number |  | Rank within the answer's citations (1-based). |

### ProposedAction

An action the assistant proposed, after the server validated it
against the allowlist (FR-CHAT-13 as amended by D-25).

The assistant never performs the action. This renders a control the
member presses, and the press is what acts, so there is no path from
a prompt injection to an action taken. An action outside the
allowlist never reaches this message: the server drops it.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `action` | `string` | string |  | One of: open_scheduler, open_contact_form, open_contributor_request. Clients must ignore anything else rather than guess, so a later server can add one without breaking them. |
| `arg` | `string` | string |  | The single validated argument, or empty. A contact-form category for open_contact_form, a repository name for open_contributor_request, and never set for open_scheduler. |

### MessageFlags

Assistant-side flags on a message.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `outOfScope` | `bool` | boolean |  | The question was outside the assistant's scope and was declined. |
| `noSupport` | `bool` | boolean |  | No supporting material was found; the assistant said so. |
| `degraded` | `bool` | boolean |  | Answered in degraded mode (Q&A bank only, provider unavailable or budget exhausted). |
| `qaMatch` | `bool` | boolean |  | The message was matched directly from the owner's Q&A bank. |

### Message

A message in a conversation.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `id` | `string` | string |  | Message ID. |
| `conversationId` | `string` | string |  | Conversation ID. |
| `role` | [`Message.Role`](#messagerole) | string (enum name) |  | Who wrote it. |
| `text` | `string` | string |  | Text as Markdown (assistant text is sanitized before rendering). |
| `createdAt` | `Timestamp` | string (RFC 3339, UTC) |  | Creation time. |
| `citations` | [`Citation`](#citation)[] | array of object |  | Sources (assistant messages only). |
| `rating` | [`Rating`](#rating) | string (enum name) |  | The member's rating, if any (assistant messages only). |
| `flags` | [`MessageFlags`](#messageflags) | object |  | Flags (assistant messages only). |
| `personaVersion` | `string` | string |  | Persona version used (assistant messages only). |
| `proposedAction` | [`ProposedAction`](#proposedaction) | object |  | An action the assistant offered, which the member confirms or ignores; unset when it offered none. |

### CreateConversationRequest

New-conversation request.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `contextContentId` | `string` | string | `string: max_len: 128` | Content item the panel was opened from, used for suggestions and retrieval bias; optional. |

### CreateConversationResponse

New conversation with its disclosure message.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `conversation` | [`Conversation`](#conversation) | object |  | The conversation. |
| `disclosure` | [`Message`](#message) | object |  | The disclosure message (role ASSISTANT). |

### ListConversationsRequest

Conversation list request.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `page` | [`PageRequest`](#pagerequest) | object |  | Pagination. |

### ListConversationsResponse

Conversation list.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `conversations` | [`Conversation`](#conversation)[] | array of object |  | Conversations, most recent first. |
| `page` | [`PageResponse`](#pageresponse) | object |  | Pagination. |

### GetConversationRequest

Conversation detail request.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `conversationId` | `string` | string | `string: min_len: 1 max_len: 64` | Conversation ID. |

### GetConversationResponse

Conversation with messages.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `conversation` | [`Conversation`](#conversation) | object |  | The conversation. |
| `messages` | [`Message`](#message)[] | array of object |  | Messages in chronological order. |

### SendMessageRequest

A member message.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `conversationId` | `string` | string | `string: min_len: 1 max_len: 64` | Conversation to append to. |
| `text` | `string` | string | `string: min_len: 1 max_len: 4000` | The question or message text. |
| `contextContentId` | `string` | string | `string: max_len: 128` | Content item currently on screen, used to bias retrieval; optional. |

### Usage

Token usage and remaining allowance, sent once per reply.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `inputTokens` | `int32` | number |  | Input tokens for this reply. |
| `outputTokens` | `int32` | number |  | Output tokens for this reply. |
| `remainingToday` | `int32` | number |  | Messages remaining in the member's daily allowance after this one. |
| `remainingInConversation` | `int32` | number |  | Messages remaining in this conversation before a fresh-start prompt. |

### SendMessageResponse

One event in the reply stream.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `start` | [`SendMessageResponse.Start`](#sendmessageresponsestart) | object |  | _(oneof `event`)_ First event: identifiers for the stored member message and the assistant message being generated. |
| `delta` | [`SendMessageResponse.Delta`](#sendmessageresponsedelta) | object |  | _(oneof `event`)_ A fragment of assistant text, in order; concatenate to build the reply. |
| `citations` | [`SendMessageResponse.Citations`](#sendmessageresponsecitations) | object |  | _(oneof `event`)_ Sources for the reply; sent once, after the text. |
| `usage` | [`Usage`](#usage) | object |  | _(oneof `event`)_ Usage and remaining allowance; sent once. |
| `done` | [`SendMessageResponse.Done`](#sendmessageresponsedone) | object |  | _(oneof `event`)_ Final event: the complete assistant message as stored. |

### SendMessageResponse.Start

Stream start.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `userMessageId` | `string` | string |  | ID of the stored member message. |
| `assistantMessageId` | `string` | string |  | ID of the assistant message being generated. |
| `personaVersion` | `string` | string |  | Persona version in effect. |

### SendMessageResponse.Delta

Text fragment.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `text` | `string` | string |  | Text to append. |

### SendMessageResponse.Citations

Citation list.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `citations` | [`Citation`](#citation)[] | array of object |  | Sources in rank order. |

### SendMessageResponse.Done

Stream end.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `message` | [`Message`](#message) | object |  | The complete assistant message. |

### DeleteConversationRequest

Delete request.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `conversationId` | `string` | string | `string: min_len: 1 max_len: 64` | Conversation ID. |

### DeleteConversationResponse

Empty.

_No fields._

### RateMessageRequest

Rating request.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `messageId` | `string` | string | `string: min_len: 1 max_len: 64` | Assistant message ID. |
| `rating` | [`Rating`](#rating) | string (enum name) | `enum: defined_only: true` | The rating; UNSPECIFIED clears a previous rating. |
| `comment` | `string` | string | `string: max_len: 1000` | Optional comment (≤ 1,000 characters). |

### RateMessageResponse

Empty.

_No fields._

### EscalateRequest

Escalation request.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `conversationId` | `string` | string | `string: min_len: 1 max_len: 64` | Conversation to escalate. |
| `question` | `string` | string | `string: max_len: 4000` | The question for the owner; defaults to the last member message when empty. |
| `messageId` | `string` | string | `string: max_len: 64` | Assistant message that prompted the escalation, when any. |

### Escalation

An escalation record.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `id` | `string` | string |  | Escalation ID. |
| `conversationId` | `string` | string |  | Conversation ID. |
| `status` | [`Escalation.Status`](#escalationstatus) | string (enum name) |  | Current state. |
| `createdAt` | `Timestamp` | string (RFC 3339, UTC) |  | When it was raised. |
| `repliedAt` | `Timestamp` | string (RFC 3339, UTC) |  | When the owner replied, if they have. |

### EscalateResponse

Escalation result.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `escalation` | [`Escalation`](#escalation) | object |  | The escalation. |

### GetSuggestionsRequest

Suggestions request.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `path` | `string` | string | `string: max_len: 256` | Site path of the current page, e.g. `/projects/mdemg`; optional. |
| `contentId` | `string` | string | `string: max_len: 128` | Content item on screen, when any; optional. |

### GetSuggestionsResponse

Suggested questions.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `questions` | `string`[] | array of string |  | Questions, most specific first (at least three). |

### GetQuotaRequest

Empty.

_No fields._

### GetQuotaResponse

Allowance and budget mode.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `dailyLimit` | `int32` | number |  | Daily message limit. |
| `usedToday` | `int32` | number |  | Messages used today. |
| `conversationLimit` | `int32` | number |  | Per-conversation message limit. |
| `budgetMode` | [`GetQuotaResponse.BudgetMode`](#getquotaresponsebudgetmode) | string (enum name) |  | Global budget mode. |

### GetContactOptionsRequest

Empty.

_No fields._

### ContactChannel

A published contact channel.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `kind` | `string` | string |  | Channel kind, e.g. `email`, `linkedin`, `scheduling`, `github`. |
| `label` | `string` | string |  | Display label. |
| `url` | `string` | string |  | URL or `mailto:` link. |

### GetContactOptionsResponse

Contact page data.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `availability` | `string` | string |  | Availability statement in the owner's words. |
| `locationPreferences` | `string` | string |  | Location and remote preferences. |
| `channels` | [`ContactChannel`](#contactchannel)[] | array of object |  | Channels in display order. |

### SubmitContactRequest

Contact form.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `subject` | `string` | string | `string: min_len: 1 max_len: 200` | Subject line. |
| `message` | `string` | string | `string: min_len: 1 max_len: 5000` | Message body. |
| `replyChannel` | [`SubmitContactRequest.ReplyChannel`](#submitcontactrequestreplychannel) | string (enum name) | `enum: defined_only: true not_in: 0` | Preferred reply channel. |
| `conversationId` | `string` | string | `string: max_len: 64` | Attach a conversation transcript for context; optional. |
| `category` | [`SupportCategory`](#supportcategory) | string (enum name) | `enum: defined_only: true not_in: 0` | Categorises the message so the owner can filter the support inbox (FR-CNT-22 / FR-ADM-14). Required. |
| `name` | `string` | string | `string: max_len: 200` | Anonymous sender's display name. Required when the request has no session cookie; ignored when it does (the member's name wins). |
| `email` | `string` | string | `string: max_len: 320` | Anonymous sender's email. Required + validated as an email address when the request has no session cookie; ignored when it does. |
| `turnstileToken` | `string` | string | `string: max_len: 4096` | Cloudflare Turnstile response token. Required on anonymous submissions; ignored for members, who cleared the challenge when they registered. Verified server-side against siteverify (FR-CNT-22); a rejected or missing token fails the request with `failed_precondition`. A siteverify call that cannot be completed admits the submission and logs, matching Register. |
| `hiringRole` | `string` | string | `string: max_len: 200` | The role the sender is considering Roger for. Populated by the form when category = HIRING_INQUIRY; ignored otherwise. Free text; used for admin triage. |
| `hiringJdUrl` | `string` | string | `string: max_len: 2000` | Absolute URL of the job posting. Populated by the form when category = HIRING_INQUIRY; ignored otherwise. Not validated beyond length so recruiters can drop URLs from ATS systems that include tokens / query strings. |
| `hiringTargetStart` | `string` | string | `string: max_len: 100` | Free-text "target start" the sender's hiring cycle is aiming at, e.g. "ASAP", "Q1 2027", "flexible". Populated by the form when category = HIRING_INQUIRY; ignored otherwise. |
| `dtSessionPublicId` | `string` | string | `string: max_len: 64` | The decision-test run this feedback came from, as the session's public id. Set only by the thanks page, with SUPPORT_CATEGORY_DECISION_TEST_FEEDBACK; ignored for every other category. It is what lets the admin console show that a note came from somebody who actually finished the test, rather than from somebody who says they did. |
| `pmwRespondentId` | `string` | string | `string: max_len: 16 pattern: "^(pmw_[a-z2-7]{12)?$"` | The PM workflow review response a message is about, as the respondent's user_id (pmw_ and 12 base32 characters). Set only by the survey's contact page, with SUPPORT_CATEGORY_PM_WORKFLOW, and needed for a removal request; ignored for every other category. Checked for shape in the handler, not against the responses, so a request about a response already removed still reaches the owner. |
| `pmwTest` | `bool` | boolean |  | Set by the survey's contact page when it was opened from the test link (FSD FR-PMW-14), so a question sent while testing is labelled a test run like a removal request about one. Used only when the message names no response: one that does is labelled from the response's own stored flag, never from this. Ignored outside SUPPORT_CATEGORY_PM_WORKFLOW. |

### SubmitContactResponse

Submission receipt.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `ticketId` | `string` | string |  | Ticket identifier quoted in the owner's reply. |

### SubmitJdRequest

Submission request. Exactly one of jd_text (paste) OR
jd_pdf_bytes (uploaded PDF) OR jd_text_upload_bytes (uploaded .txt)
is expected — the handler surfaces InvalidArgument otherwise.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `jdText` | `string` | string | `string: max_len: 50000` | Full JD text pasted into the textarea. Capped at 50 000 chars by the RPC. Mutually exclusive with the byte-body fields below. |
| `source` | [`JdSource`](#jdsource) | string (enum name) | `enum: defined_only: true not_in: 0` | Where the text came from — the frontend sets this so the backend knows what to record. |
| `roleHint` | `string` | string | `string: max_len: 200` | Optional role / title the member is considering Roger for. Free-form; shown in admin triage and passed as a hint to the requirement and résumé prompts. |
| `employerHint` | `string` | string | `string: max_len: 200` | Optional employer name (e.g. "Anthropic"). Same free-form triage aid and prompt hint as role_hint. |
| `contactEmail` | `string` | string | `string: max_len: 254` | Optional extra address for the finished-review email; the member's account email always receives it. Never surfaced publicly. |
| `applyUrl` | `string` | string | `string: max_len: 2048` | Optional link to apply for the position (http or https). Shown to Roger in the admin triage view; never surfaced publicly. |

### SubmitJdResponse

Submission response. Deliberately minimal — the async scoring +
generation happens in the background; the caller polls
GetJdResult with this id.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `submissionId` | `string` | string |  | Server-issued id (numeric, stringified over the wire). |
| `status` | [`JdStatus`](#jdstatus) | string (enum name) |  | Current status — usually RECEIVED right at submit time. |
| `message` | `string` | string |  | Fixed human-readable acknowledgement text the /jd-upload page renders back to the caller so the copy stays server-controlled. |
| `resultToken` | `string` | string |  | Secret issued once per submission (hex). Present it on GetJdResult to receive the verdicts and the generated résumé. The submitting member's own session releases the same things without it, so a review can be reopened from /jd-upload/<id> later. |
| `quota` | [`JdQuota`](#jdquota) | object |  | What is left of the member's daily allowance after this submission, so the page can say so rather than let them discover the limit by hitting it. |

### JdQuota

A member's remaining allowance for submitting postings.

Reviewing one posting is close to an hour of inference and the
pipeline runs one at a time, so the allowance is capacity rather than
etiquette. It is reported rather than merely enforced because a limit
someone meets without warning reads as a fault.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `limit` | `int32` | number |  | How many postings the member may submit per window. Zero means no limit is in force. |
| `used` | `int32` | number |  | How many the member has already submitted inside the window. |
| `remaining` | `int32` | number |  | How many remain. Zero means the next submission is refused. |
| `windowHours` | `int32` | number |  | How long the window is, in hours; the allowance is rolling rather than aligned to a calendar day. |
| `nextSlotAt` | `Timestamp` | string (RFC 3339, UTC) |  | When the oldest counted submission falls out of the window, which is when the next slot appears. Unset when nothing is counted. |

### GetJdResultRequest

Poll request.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `submissionId` | `string` | string | `string: min_len: 1 max_len: 32` | ID from SubmitJdResponse. |
| `resultToken` | `string` | string | `string: max_len: 64` | Token from SubmitJdResponse; optional. Gates the verdicts and the résumé body unless the caller is the submitting member. |

### GetJdResultResponse

Poll response.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `status` | [`JdStatus`](#jdstatus) | string (enum name) |  | Current status. |
| `matchScore` | `double` | number |  | _(oneof `_match_score`)_ Match score in [0, 1] once known; unset before scoring runs and after a failure. |
| `generatedResumeUrl` | `string` | string |  | Download path of the locked résumé PDF, with the result token appended, when status is READY and the caller may see the résumé; empty otherwise. |
| `errorMessage` | `string` | string |  | Human-readable error text when status is FAILED; empty otherwise. |
| `createdAt` | `Timestamp` | string (RFC 3339, UTC) |  | When the submission was first accepted. |
| `completedAt` | `Timestamp` | string (RFC 3339, UTC) |  | When the terminal state (ready / below_threshold / failed) was reached. Unset while the pipeline is still running. |
| `resumeMarkdown` | `string` | string |  | Generated résumé in markdown, only when status is READY and the caller is the submitting member or carried the result_token. |
| `verdicts` | [`RequirementVerdict`](#requirementverdict)[] | array of object |  | Requirement-by-requirement verdicts behind the score, released to the submitting member (or with the result_token) whatever the outcome, so a below-threshold result shows what was and was not evidenced instead of a bare number (the opposite of an ATS musts-and-misses filter). |
| `metCount` | `int32` | number |  | Number of requirements judged met. |
| `partialCount` | `int32` | number |  | Number judged partially met. |
| `unmetCount` | `int32` | number |  | Number judged not evidenced. |
| `matchThreshold` | `double` | number |  | The résumé gate in force: the "strong" fit band (owner-editable; JD_MATCH_THRESHOLD only seeds it the first time). |
| `progressPct` | `int32` | number |  | Pipeline progress, 0 to 100, while the submission is live; 100 once it has finished. |
| `progressStage` | `string` | string |  | Short human-readable stage ("judging requirement 4 of 12"). |
| `fitCategory` | `string` | string |  | Fit category derived from the score once known: very_strong, strong, possible, weak, very_weak; empty before scoring. |
| `matchRecordRunId` | `string` | string |  | The run whose match record HiringService.GetMatchRecord returns for this submission: set when the newest run has a record with judgments and the caller is the submitting member or an admin, so a client knows to show the record in place of the verdict list. Empty for a posting last scored before the hiring tables began. |

### JdFitBands

Lower edges of the fit categories; scores below weak are very weak.
Owner-editable from /admin/jd (stored in app_settings, cached briefly
by the api); the strong edge is the résumé gate.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `veryStrong` | `double` | number |  | Very strong at or above this score. |
| `strong` | `double` | number |  | Strong at or above this score; also the résumé gate. |
| `possible` | `double` | number |  | Possible at or above this score. |
| `weak` | `double` | number |  | Weak at or above this score. |

### GetJdReviewConfigRequest

Config request; the member is the session.

_No fields._

### GetJdReviewConfigResponse

The bands in force.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `bands` | [`JdFitBands`](#jdfitbands) | object |  | Current bands. |
| `quota` | [`JdQuota`](#jdquota) | object |  | The signed-in member's allowance as it stands now, so the upload page can state the limit before anyone spends it. |

### ListMySubmissionsRequest

List request; the member is the session.

_No fields._

### ListMySubmissionsResponse

The member's submissions, newest first.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `submissions` | [`MySubmission`](#mysubmission)[] | array of object |  | Up to 100 rows. |

### MySubmission

One of the member's own submissions, enough to pick it from a list.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `id` | `string` | string |  | Submission id (numeric, stringified); opens /jd-upload/<id>. |
| `status` | [`JdStatus`](#jdstatus) | string (enum name) |  | Current status. |
| `matchScore` | `double` | number |  | _(oneof `_match_score`)_ Match score once known. |
| `roleHint` | `string` | string |  | Role the member typed on the form, if any. |
| `employerHint` | `string` | string |  | Employer the member typed on the form, if any. |
| `createdAt` | `Timestamp` | string (RFC 3339, UTC) |  | When it was submitted. |
| `completedAt` | `Timestamp` | string (RFC 3339, UTC) |  | When it reached a terminal state; unset while running. |
| `hasResume` | `bool` | boolean |  | True when a tailored résumé exists for it. |
| `fitCategory` | `string` | string |  | Fit category once scored (see GetJdResultResponse.fit_category). |
| `progressPct` | `int32` | number |  | Pipeline progress, 0 to 100. |

### RequirementVerdict

One requirement the reviewer extracted from the posting and the
verdict it reached from the candidate's records.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `id` | `string` | string |  | Requirement id within the submission (r1, r2, ...). |
| `text` | `string` | string |  | The requirement in the posting's own words. |
| `category` | `string` | string |  | "must" or "nice", as the posting stated it. |
| `weight` | `int32` | number |  | Weight 1 to 3 used in the score. Must items always count in the denominator; nice items only when evidenced. |
| `verdict` | `string` | string |  | "met", "partial" or "unmet" (scored 1, 0.5 and 0 in code). |
| `rationale` | `string` | string |  | One-sentence reason, grounded in the evidence the judge saw. |

### MemberCounts

Activity counts for a member.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `views` | `int32` | number |  | Content views. |
| `downloads` | `int32` | number |  | Downloads. |
| `chatMessages` | `int32` | number |  | Assistant messages sent. |
| `escalations` | `int32` | number |  | Escalations raised. |
| `saved` | `int32` | number |  | Saved items. |

### MemberRecord

A member as the owner sees it.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `me` | [`Me`](#me) | object |  | The member. |
| `counts` | [`MemberCounts`](#membercounts) | object |  | Activity counts. |
| `firstSeenAt` | `Timestamp` | string (RFC 3339, UTC) |  | First sign-in. |
| `noteCount` | `int32` | number |  | Number of admin notes. |

### ListMembersRequest

Member list filters.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `query` | `string` | string | `string: max_len: 200` | Case-insensitive match on name, email, or organization. |
| `status` | [`MemberStatus`](#memberstatus) | string (enum name) | `enum: defined_only: true` | Restrict to one status; unspecified returns all. |
| `trackId` | `string` | string | `string: max_len: 64` | Restrict to members interested in this track. |
| `sort` | [`ListMembersRequest.Sort`](#listmembersrequestsort) | string (enum name) | `enum: defined_only: true` | Sort order. |
| `page` | [`PageRequest`](#pagerequest) | object |  | Pagination. |

### ListMembersResponse

Member list.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `members` | [`MemberRecord`](#memberrecord)[] | array of object |  | Members. |
| `page` | [`PageResponse`](#pageresponse) | object |  | Pagination. |

### GetMemberRequest

Member detail request.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `memberId` | `string` | string | `string: min_len: 1 max_len: 64` | Member ID. |

### AdminNote

A private admin note.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `id` | `string` | string |  | Note ID. |
| `text` | `string` | string |  | Note text. |
| `createdAt` | `Timestamp` | string (RFC 3339, UTC) |  | When it was written. |

### NotificationDelivery

One audited email attempt for a member.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `id` | `string` | string |  | Delivery row id. |
| `kind` | `string` | string |  | Slug of the mail: user_approved, user_declined, welcome_whitelist, verify_email, password_reset, expiry_warn, expired, user_auto_declined. |
| `recipient` | `string` | string |  | Address the mail was sent to. |
| `provider` | `string` | string |  | Provider that handled it (resend / smtp). |
| `triggeredBy` | `string` | string |  | "system" for automatic sends; "admin:<id>" for console resends. |
| `durationMs` | `int64` | string (decimal) |  | Provider round-trip in milliseconds. |
| `ok` | `bool` | boolean |  | True when the provider accepted the message. |
| `error` | `string` | string |  | Truncated provider error when ok is false; empty otherwise. |
| `sentAt` | `Timestamp` | string (RFC 3339, UTC) |  | When the attempt happened. |

### GetMemberResponse

Member detail.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `member` | [`MemberRecord`](#memberrecord) | object |  | The member. |
| `recentActivity` | [`ActivityEvent`](#activityevent)[] | array of object |  | Most recent 50 activity events, newest first. |
| `conversations` | [`Conversation`](#conversation)[] | array of object |  | Conversations, most recent first. |
| `notes` | [`AdminNote`](#adminnote)[] | array of object |  | Admin notes, newest first. |
| `deliveries` | [`NotificationDelivery`](#notificationdelivery)[] | array of object |  | Most recent 20 email attempts, newest first. |

### ResendNotificationRequest

Resend-notification request.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `memberId` | `string` | string | `string: min_len: 1 max_len: 64` | Member ID. |
| `kind` | `string` | string | `string: min_len: 1 max_len: 40` | Which mail to re-fire. Only `user_approved` (member must be active) and `user_declined` (member must be declined) are resendable; token-bearing mails (verify, reset) are not. |

### ResendNotificationResponse

Resend-notification response.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `delivery` | [`NotificationDelivery`](#notificationdelivery) | object |  | The audited attempt, including any provider error. |

### AddMemberNoteRequest

Note request.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `memberId` | `string` | string | `string: min_len: 1 max_len: 64` | Member ID. |
| `text` | `string` | string | `string: min_len: 1 max_len: 4000` | Note text. |

### AddMemberNoteResponse

The stored note.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `note` | [`AdminNote`](#adminnote) | object |  | The note. |

### SetMemberStatusRequest

Status change.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `memberId` | `string` | string | `string: min_len: 1 max_len: 64` | Member ID. |
| `status` | [`MemberStatus`](#memberstatus) | string (enum name) | `enum: in: 2 in: 4` | New status: ACTIVE (approve or re-enable) or DISABLED. |
| `reason` | `string` | string | `string: max_len: 1000` | Reason, recorded in the audit log. True since 2026-10-12. This comment and the three like it on the other mutating requests described a control for a year while audit_log held zero rows and no handler read the field. The audit interceptor now writes it into the row's payload; see internal/auditpolicy. |

### SetMemberStatusResponse

Updated member.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `member` | [`MemberRecord`](#memberrecord) | object |  | The member after the change. |

### GetReviewQueueRequest

Review queue filters.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `kind` | [`ReviewKind`](#reviewkind) | string (enum name) | `enum: defined_only: true` | Restrict to one kind. |
| `status` | [`ReviewStatus`](#reviewstatus) | string (enum name) | `enum: defined_only: true` | Restrict to one status; unspecified returns OPEN items. |
| `page` | [`PageRequest`](#pagerequest) | object |  | Pagination. |

### ReviewItem

A review item.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `id` | `string` | string |  | Review item ID. |
| `kind` | [`ReviewKind`](#reviewkind) | string (enum name) |  | Kind. |
| `status` | [`ReviewStatus`](#reviewstatus) | string (enum name) |  | Status. |
| `member` | [`Me`](#me) | object |  | The member. |
| `conversationId` | `string` | string |  | Conversation ID. |
| `messageId` | `string` | string |  | Message ID that triggered the item. |
| `question` | `string` | string |  | The member's question. |
| `answerExcerpt` | `string` | string |  | The assistant's answer, truncated to 500 characters. |
| `comment` | `string` | string |  | Member comment, for negative feedback. |
| `escalationId` | `string` | string |  | Escalation ID, for escalations. |
| `createdAt` | `Timestamp` | string (RFC 3339, UTC) |  | When the item was created. |

### GetReviewQueueResponse

Review queue page.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `items` | [`ReviewItem`](#reviewitem)[] | array of object |  | Items, oldest open first. |
| `page` | [`PageResponse`](#pageresponse) | object |  | Pagination. |
| `openCount` | `int32` | number |  | Open items in total. |

### ResolveReviewItemRequest

Resolution request.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `reviewItemId` | `string` | string | `string: min_len: 1 max_len: 64` | Review item ID. |
| `resolution` | [`ReviewStatus`](#reviewstatus) | string (enum name) | `enum: in: 2 in: 3` | Resolution: RESOLVED or CONVERTED_TO_QA. |
| `note` | `string` | string | `string: max_len: 1000` | Note for the audit log; optional. |

### ResolveReviewItemResponse

Empty.

_No fields._

### ReplyEscalationRequest

Escalation reply.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `escalationId` | `string` | string | `string: min_len: 1 max_len: 64` | Escalation ID. |
| `text` | `string` | string | `string: min_len: 1 max_len: 8000` | Reply text (Markdown). |
| `notifyMember` | `bool` | boolean |  | Also email the member (default true when unset in the UI). |

### ReplyEscalationResponse

The stored reply.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `message` | [`Message`](#message) | object |  | The OWNER message appended to the conversation. |

### GetMemberConversationRequest

Any member's conversation.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `conversationId` | `string` | string | `string: min_len: 1 max_len: 64` | Conversation ID. |

### GetMemberConversationResponse

Conversation with messages.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `member` | [`Me`](#me) | object |  | The member. |
| `conversation` | [`Conversation`](#conversation) | object |  | The conversation. |
| `messages` | [`Message`](#message)[] | array of object |  | Messages in chronological order, with citations. |

### GetCorpusStatusRequest

Empty.

_No fields._

### GetCorpusStatusResponse

Corpus statistics.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `documents` | `int32` | number |  | Indexed documents. |
| `chunks` | `int32` | number |  | Chunks with embeddings. |
| `qaEntries` | `int32` | number |  | Q&A-bank entries. |
| `documentsByType` | map<`string`, `int32`> | object of number |  | Documents by content type, keyed by the enum name (e.g. `CONTENT_TYPE_ARTICLE`). |
| `privateDocuments` | `int32` | number |  | Private-corpus documents (not linked to site content). |
| `lastIngestAt` | `Timestamp` | string (RFC 3339, UTC) |  | Last successful ingest. |
| `embeddingModel` | `string` | string |  | Embedding model identifier. |
| `embeddingDimensions` | `int32` | number |  | Embedding dimensions. |
| `personaVersion` | `string` | string |  | Active persona version. |

### TestRetrievalRequest

Retrieval test.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `query` | `string` | string | `string: min_len: 1 max_len: 4000` | The question to retrieve for. |
| `topK` | `int32` | number | `int32: lte: 50 gte: 0` | Chunks to return, 1–50; zero selects the assistant's default. |
| `rerank` | `bool` | boolean |  | Apply the sidecar reranker after hybrid retrieval. |

### RetrievalHit

One retrieved chunk.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `chunkId` | `string` | string |  | Chunk ID. |
| `contentId` | `string` | string |  | Content item, when the chunk is site content. |
| `title` | `string` | string |  | Document title. |
| `heading` | `string` | string |  | Heading path within the document. |
| `score` | `float` | number |  | Fused score. |
| `text` | `string` | string |  | Chunk text. |
| `preRerankRank` | `int32` | number |  | Rank before reranking (1-based). |

### TestRetrievalResponse

Retrieval test result.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `hits` | [`RetrievalHit`](#retrievalhit)[] | array of object |  | Chunks in rank order. |
| `qaMatch` | [`ContentSummary`](#contentsummary) | object |  | Matching Q&A-bank entry, when the question matched one above threshold. |
| `qaSimilarity` | `float` | number |  | Similarity of the Q&A match. |
| `latencyMs` | `int32` | number |  | Retrieval latency in milliseconds. |

### RunJobRequest

Job start request.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `kind` | [`JobKind`](#jobkind) | string (enum name) | `enum: defined_only: true not_in: 0` | Which job. |
| `sourceKind` | `string` | string | `string: max_len: 40` | For the corpus reindex jobs: restrict the walk to one source_kind; empty walks every kind. |

### RunJobResponse

Job handle.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `jobId` | `string` | string |  | Job ID. |

### GetJobRequest

Job status request.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `jobId` | `string` | string | `string: min_len: 1 max_len: 64` | Job ID. |

### GetJobResponse

Job status.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `jobId` | `string` | string |  | Job ID. |
| `kind` | [`JobKind`](#jobkind) | string (enum name) |  | Which job. |
| `status` | [`JobStatus`](#jobstatus) | string (enum name) |  | Status. |
| `progressPct` | `int32` | number |  | Progress in percent, when the job reports it. |
| `startedAt` | `Timestamp` | string (RFC 3339, UTC) |  | Start time. |
| `finishedAt` | `Timestamp` | string (RFC 3339, UTC) |  | Finish time. |
| `summary` | `string` | string |  | Human-readable summary or error. |

### GetPersonaRequest

Empty.

_No fields._

### PersonaVersion

A persona version.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `version` | `string` | string |  | Version label, e.g. `v3`. |
| `promptSha256` | `string` | string |  | SHA-256 of the system prompt, as pinned by the ULTS spec. |
| `styleNotes` | `string` | string |  | Style notes summary. |
| `active` | `bool` | boolean |  | True for the live version. |
| `activatedAt` | `Timestamp` | string (RFC 3339, UTC) |  | When it became active. |
| `evalPassRate` | `float` | number |  | UVTS quick-profile pass rate at activation, in percent. |

### GetPersonaResponse

Persona versions.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `active` | [`PersonaVersion`](#personaversion) | object |  | The live version. |
| `history` | [`PersonaVersion`](#personaversion)[] | array of object |  | Previous versions, newest first. |

### GetAnalyticsRequest

Analytics request.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `from` | `Timestamp` | string (RFC 3339, UTC) | `required: true` | Range start (inclusive). |
| `to` | `Timestamp` | string (RFC 3339, UTC) | `required: true` | Range end (exclusive). |

### DailyCount

A daily count.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `day` | `Timestamp` | string (RFC 3339, UTC) |  | Day (UTC midnight). |
| `count` | `int32` | number |  | Count. |

### RankedContent

A ranked content item.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `item` | [`ContentSummary`](#contentsummary) | object |  | The item. |
| `count` | `int32` | number |  | Views or downloads in the range. |

### RankedQuestion

A ranked question.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `question` | `string` | string |  | Representative question text. |
| `count` | `int32` | number |  | Times asked (clustered by similarity). |
| `noSupportPct` | `float` | number |  | Share of answers flagged no-support, in percent. |

### AssistantUsage

Assistant usage in the range.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `messages` | `int32` | number |  | Messages sent. |
| `conversations` | `int32` | number |  | Conversations started. |
| `inputTokens` | `int64` | string (decimal) |  | Input tokens. |
| `outputTokens` | `int64` | string (decimal) |  | Output tokens. |
| `costUsd` | `double` | number |  | Cost in US dollars. |
| `budgetUsedPct` | `float` | number |  | Share of the monthly budget consumed, in percent. |
| `ratingsUp` | `int32` | number |  | Positive ratings. |
| `ratingsDown` | `int32` | number |  | Negative ratings. |

### GetAnalyticsResponse

Analytics for a range.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `registrations` | [`DailyCount`](#dailycount)[] | array of object |  | Registrations per day. |
| `verifications` | [`DailyCount`](#dailycount)[] | array of object |  | Verifications per day. |
| `activeMembers` | [`DailyCount`](#dailycount)[] | array of object |  | Active members per day (any activity). |
| `questionnairesCompleted` | [`DailyCount`](#dailycount)[] | array of object |  | Members who completed the questionnaire, per day. |
| `topContent` | [`RankedContent`](#rankedcontent)[] | array of object |  | Most viewed content. |
| `topDownloads` | [`RankedContent`](#rankedcontent)[] | array of object |  | Most downloaded files. |
| `topQuestions` | [`RankedQuestion`](#rankedquestion)[] | array of object |  | Most asked questions. |
| `assistant` | [`AssistantUsage`](#assistantusage) | object |  | Assistant usage and cost. |
| `membersByTrack` | map<`string`, `int32`> | object of number |  | Members by track interest, keyed by track ID. |

### GetAuditRequest

Audit filters.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `actorId` | `string` | string | `string: max_len: 64` | Restrict to one actor (member ID); empty for all. |
| `actionPrefix` | `string` | string | `string: max_len: 64` | Restrict to an action prefix, e.g. `auth.` or `admin.`. |
| `from` | `Timestamp` | string (RFC 3339, UTC) |  | Range start; optional. |
| `to` | `Timestamp` | string (RFC 3339, UTC) |  | Range end; optional. |
| `page` | [`PageRequest`](#pagerequest) | object |  | Pagination. |
| `serviceTokenId` | `string` | string | `string: max_len: 64` | Restrict to the calls one service token made, by its public id; empty for all. |

### AuditEntry

An audit-log entry.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `id` | `string` | string |  | Entry ID. |
| `actorId` | `string` | string |  | Actor member ID; empty for system actions. |
| `action` | `string` | string |  | Action name, e.g. `auth.login.failed`, `admin.member.note_added`. |
| `targetType` | `string` | string |  | Target type, e.g. `member`, `conversation`. |
| `targetId` | `string` | string |  | Target ID. |
| `payloadJson` | `string` | string |  | Details as JSON. |
| `occurredAt` | `Timestamp` | string (RFC 3339, UTC) |  | When it happened. |
| `actorName` | `string` | string |  | Display name of the actor, resolved from `actor_id`. Empty for a system action, or for an actor whose user row has since been deleted: `audit_log.actor_user_id` is ON DELETE SET NULL, so the row survives the person. Carried here so the console does not have to join every page against the member list. |
| `outcome` | `string` | string |  | Connect status code of the call, e.g. `ok`, `permission_denied`. Rows are written after the handler returns, so a refused or failed attempt is recorded as well as a successful one. An audit log that only holds successes cannot answer "what did they try". |
| `actorServiceToken` | `string` | string |  | Public id of the service token that made the call, when the actor was a token and not a person. `actor_id` is then empty. |
| `actorTokenName` | `string` | string |  | The name the owner gave that token. |

### GetAuditResponse

Audit page.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `entries` | [`AuditEntry`](#auditentry)[] | array of object |  | Entries, newest first. |
| `page` | [`PageResponse`](#pageresponse) | object |  | Pagination. |

### SupportMessage

One row of the support_messages table, as the owner sees it.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `id` | `string` | string |  | Numeric ID (bigserial); string over the wire so callers don't hard-code JSON number precision. |
| `ticketId` | `string` | string |  | Ticket ID (public reference shown in the "we got your message" email). |
| `category` | [`SupportCategory`](#supportcategory) | string (enum name) |  | Category the sender picked on the contact form. |
| `status` | [`SupportStatus`](#supportstatus) | string (enum name) |  | Open vs resolved state. |
| `subject` | `string` | string |  | Subject line the sender wrote. |
| `body` | `string` | string |  | Message body, plain text. |
| `senderName` | `string` | string |  | Sender name (as submitted or copied from the user row for members). |
| `senderEmail` | `string` | string |  | Sender email (as submitted or copied from the user row for members). |
| `userId` | `string` | string |  | The signed-in user_id if the sender was a member at submit time, empty for anonymous submissions. |
| `createdAt` | `Timestamp` | string (RFC 3339, UTC) |  | When the message was received. |
| `updatedAt` | `Timestamp` | string (RFC 3339, UTC) |  | When the row last changed (initially = created_at; bumps on status changes). |
| `resolvedAt` | `Timestamp` | string (RFC 3339, UTC) |  | Set only for resolved messages. |
| `hiringRole` | `string` | string |  | Role the sender is considering Roger for; populated only when category is HIRING_INQUIRY. |
| `hiringJdUrl` | `string` | string |  | URL of the job posting; populated only when category is HIRING_INQUIRY. |
| `hiringTargetStart` | `string` | string |  | Free-text target start date; populated only when category is HIRING_INQUIRY. |
| `dtSessionPublicId` | `string` | string |  | The decision-test run this feedback came from, when the sender wrote from the thanks page and the id named a run that actually finished. Empty for every other message, and empty for a claimed run the server could not confirm, so a value here means the sender demonstrably took the test rather than said they did. |
| `pmwRespondentId` | `string` | string |  | The PM workflow review response the message is about, as its user_id, when it came from the survey's contact page. The console links it to the response so a removal request is one click from the withdraw button. Empty for every other message. |

### ListContactMessagesRequest

Contact-message list request.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `query` | `string` | string | `string: max_len: 200` | Case-insensitive substring match against subject / body / sender. |
| `status` | [`SupportStatus`](#supportstatus) | string (enum name) | `enum: defined_only: true` | Restrict to one status; unspecified returns all. |
| `category` | [`SupportCategory`](#supportcategory) | string (enum name) | `enum: defined_only: true` | Restrict to one category; unspecified returns all. |
| `page` | [`PageRequest`](#pagerequest) | object |  | Pagination. |

### ListContactMessagesResponse

Contact-message list response.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `messages` | [`SupportMessage`](#supportmessage)[] | array of object |  | Messages matching the filter, newest first. |
| `page` | [`PageResponse`](#pageresponse) | object |  | Pagination. |
| `openCount` | `int32` | number |  | Unfiltered count of messages currently in the "open" state. |
| `resolvedCount` | `int32` | number |  | Unfiltered count of messages currently in the "resolved" state. |

### ResolveContactMessageRequest

Mark-resolved / re-open request.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `id` | `string` | string | `string: min_len: 1 max_len: 32` | ID from SupportMessage.id. |
| `status` | [`SupportStatus`](#supportstatus) | string (enum name) | `enum: defined_only: true` | Target status. UNSPECIFIED defaults to RESOLVED. |

### ResolveContactMessageResponse

Updated message.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `message` | [`SupportMessage`](#supportmessage) | object |  | The message row after the status flip. |

### ApproveRegistrationRequest

Approve-registration request.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `memberId` | `string` | string | `string: min_len: 1 max_len: 64` | Member ID from MemberRecord.me.id. |
| `reason` | `string` | string | `string: max_len: 1000` | Optional free-text reason, recorded in the audit log's payload by the audit interceptor. See SetMemberStatusRequest.reason. |

### ApproveRegistrationResponse

Approve-registration response.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `member` | [`MemberRecord`](#memberrecord) | object |  | Updated member record. |

### DeclineRegistrationRequest

Decline-registration request.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `memberId` | `string` | string | `string: min_len: 1 max_len: 64` | Member ID from MemberRecord.me.id. |
| `reason` | `string` | string | `string: max_len: 1000` | Optional free-text reason, recorded in the audit log's payload by the audit interceptor. See SetMemberStatusRequest.reason. |

### DeclineRegistrationResponse

Decline-registration response.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `member` | [`MemberRecord`](#memberrecord) | object |  | Updated member record. |

### ExtendAccessRequest

Extend-access request. Set exactly one of extend_days /
new_expires_at / permanent to specify the new expiry.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `memberId` | `string` | string | `string: min_len: 1 max_len: 64` | Member ID from MemberRecord.me.id. |
| `extendDays` | `int32` | number | `int32: lte: 3650 gte: 0` | Add this many days to the current expires_at (or, if the member has no expires_at set, from now). 1..3650. |
| `newExpiresAt` | `Timestamp` | string (RFC 3339, UTC) |  | Set expires_at to this exact moment. |
| `permanent` | `bool` | boolean |  | Make access permanent (clears expires_at). |
| `reason` | `string` | string | `string: max_len: 1000` | Optional free-text reason, recorded in the audit log's payload by the audit interceptor. See SetMemberStatusRequest.reason. |

### ExtendAccessResponse

Extend-access response.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `member` | [`MemberRecord`](#memberrecord) | object |  | Updated member record. |

### DbColumn

One column of a database table.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `name` | `string` | string |  | Column name. |
| `dataType` | `string` | string |  | SQL type as reported by information_schema (e.g. "text", "bigint", "timestamp with time zone"). |
| `nullable` | `bool` | boolean |  | Whether the column is nullable. |

### DbTable

One table in the public schema.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `name` | `string` | string |  | Table name. |
| `columns` | [`DbColumn`](#dbcolumn)[] | array of object |  | Columns, ordered as declared. |
| `approxRowCount` | `int64` | string (decimal) |  | Approximate row count from pg_class.reltuples (updated by ANALYZE; may be stale — the console labels it as such). |

### ListDbTablesRequest

List-tables request (empty for now; a future revision might
add filters).

_No fields._

### ListDbTablesResponse

List-tables response.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `tables` | [`DbTable`](#dbtable)[] | array of object |  | Public-schema tables, ordered by name. |

### RunDbQueryRequest

Run-query request.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `sql` | `string` | string | `string: min_len: 1 max_len: 4000` | SQL statement to execute. MVP: only SELECT is accepted. |
| `timeoutMs` | `int32` | number |  | Statement timeout in milliseconds; server-clamped to [100, 10000]. |
| `sort` | `string` | string | `string: max_len: 64` | Optional column of the result to sort by (informational only — the client can reorder locally; the server passes it back so a caller can round-trip UI state). |

### DbRow

One row of results, as a list of stringified cell values in the
same order as the columns array on the response. NULLs come across
as an empty string with a companion `null_mask` bit set on the row
(see below).

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `cells` | `string`[] | array of string |  | Cell values, stringified. Callers must not attempt to parse them as JSON; the type is columns[i].data_type on the response. |
| `nullMask` | `uint64` | string (decimal) |  | Bitmask, LSB = column 0. A set bit means the corresponding cell is NULL and its stringified value should be ignored. |

### RunDbQueryResponse

Run-query response.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `columns` | `string`[] | array of string |  | Column names (order matches DbRow.cells). |
| `columnTypes` | `string`[] | array of string |  | SQL types (order matches columns). |
| `rows` | [`DbRow`](#dbrow)[] | array of object |  | Rows, in whatever order the query returned them. |
| `truncated` | `bool` | boolean |  | True when the result was cut off at the server-side row cap. |
| `rowCount` | `int32` | number |  | Number of rows returned (before truncation, if applicable — matches len(rows) when truncated is false). |
| `elapsedMs` | `int32` | number |  | Milliseconds the query took on the server, wall-clock. |

### AccessGrant

One row of the access_grants table.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `id` | `string` | string |  | Numeric ID (bigserial); string over the wire so callers don't hard-code JSON number precision. |
| `email` | `string` | string |  | Whitelisted email address (citext in the DB). |
| `defaultTtl` | [`GrantTTL`](#grantttl) | string (enum name) |  | TTL granted on signup. |
| `notes` | `string` | string |  | Free-text admin notes (why this email was whitelisted, etc.). |
| `entryExpiresAt` | `Timestamp` | string (RFC 3339, UTC) |  | When the whitelist entry itself lapses; unset means never. |
| `createdBy` | `string` | string |  | Admin user_id that created the entry; empty for seeded rows. |
| `createdAt` | `Timestamp` | string (RFC 3339, UTC) |  | When the entry was created. |
| `updatedAt` | `Timestamp` | string (RFC 3339, UTC) |  | When the entry was last updated. |
| `pilot` | `bool` | boolean |  | Whether a registration against this entry makes the member a pilot participant (FSD FR-PLT-02). |

### ListAccessGrantsRequest

List-grants request.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `query` | `string` | string | `string: max_len: 200` | Case-insensitive substring match against email or notes. |

### ListAccessGrantsResponse

List-grants response.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `grants` | [`AccessGrant`](#accessgrant)[] | array of object |  | Whitelist entries, newest first. |
| `activeCount` | `int32` | number |  | Count of entries currently active (entry_expires_at unset or in the future). |
| `expiredCount` | `int32` | number |  | Count of entries whose entry_expires_at has passed. |

### UpsertAccessGrantRequest

Upsert-grant request. If a row with this email already exists it
is updated in place; otherwise a new row is created.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `email` | `string` | string | `string: min_len: 3 max_len: 254 email: true` | Email to whitelist. Lower-cased server-side. |
| `defaultTtl` | [`GrantTTL`](#grantttl) | string (enum name) | `enum: defined_only: true not_in: 0` | TTL that new registrations get on approval. |
| `notes` | `string` | string | `string: max_len: 1000` | Free-text admin notes. |
| `entryExpiresAt` | `Timestamp` | string (RFC 3339, UTC) |  | When this whitelist entry itself should lapse; unset = never. |
| `pilot` | `bool` | boolean |  | Mark the entry as a pilot entry: the member it approves gets the pilot flag (FSD FR-PLT-02). |

### UpsertAccessGrantResponse

Upsert-grant response.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `grant` | [`AccessGrant`](#accessgrant) | object |  | The stored entry (with fields filled in by the server). |
| `created` | `bool` | boolean |  | True when the request created a new row; false when it updated an existing one. |

### DeleteAccessGrantRequest

Delete-grant request.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `id` | `string` | string | `string: min_len: 1 max_len: 32` | ID from AccessGrant.id. |

### DeleteAccessGrantResponse

Delete-grant response.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `pilotClosedMemberId` | `string` | string |  | Id of the member whose pilot flag was closed because the entry that let them in is gone (owner's rule of 2026-11-10, FR-PLT-02); empty when no member was registered with the address or the flag was already off. The page uses it to say so. |

### SavedQuery

One saved SQL statement on the /admin/db page, scoped to a single
admin. Names are unique per owner but not globally.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `id` | `string` | string |  | Numeric id (bigserial); string over the wire to avoid JSON number-precision drift. |
| `name` | `string` | string |  | The admin's chosen label, shown in the dropdown. |
| `sql` | `string` | string |  | The SELECT text. Same 4000-char cap as RunDbQuery.sql. |
| `createdAt` | `Timestamp` | string (RFC 3339, UTC) |  | When the row was first saved. |
| `updatedAt` | `Timestamp` | string (RFC 3339, UTC) |  | When the row was last overwritten via upsert. |

### ListSavedQueriesRequest

List-saved-queries request. No filters yet — the response is
naturally scoped to the caller and expected to be small.

_No fields._

### ListSavedQueriesResponse

List-saved-queries response.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `queries` | [`SavedQuery`](#savedquery)[] | array of object |  | The caller's saved queries, ordered by name (case-insensitive). |

### UpsertSavedQueryRequest

Upsert-saved-query request. A row with (owner, name) is created
if it doesn't exist and overwritten if it does.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `name` | `string` | string | `string: min_len: 1 max_len: 80` | Label to save under. Trimmed server-side; empty is rejected. |
| `sql` | `string` | string | `string: min_len: 1 max_len: 4000` | The SQL text. Enforcement (SELECT-only, single statement) is applied at execute time by RunDbQuery, not on save — so an admin can save a draft and finish it later. |

### UpsertSavedQueryResponse

Upsert-saved-query response.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `query` | [`SavedQuery`](#savedquery) | object |  | The stored row (fields populated by the server). |
| `created` | `bool` | boolean |  | True when the request created a new row; false when it overwrote an existing (owner, name) tuple. |

### DeleteSavedQueryRequest

Delete-saved-query request.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `id` | `string` | string | `string: min_len: 1 max_len: 32` | ID from SavedQuery.id. |

### DeleteSavedQueryResponse

Delete-saved-query response.

_No fields._

### MemberActivitySummary

One row of the /admin/activity aggregate view: per-member counts
+ the last recorded event. `last_event_at` is unset for members
with no recorded activity yet.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `userId` | `string` | string |  | Member id (numeric, stringified over the wire). |
| `name` | `string` | string |  | Display name. |
| `email` | `string` | string |  | Email address. |
| `status` | [`MemberStatus`](#memberstatus) | string (enum name) |  | Current lifecycle state. |
| `totalSessions` | `int32` | number |  | Number of sessions ever created for this member. |
| `totalActiveSecs` | `int64` | string (decimal) |  | Sum of session wall-clock time in seconds, approximated as (LEAST(revoked_at, last_active_at, now()) − created_at) per session. |
| `askRogerCount` | `int32` | number |  | Number of `chat` events (Ask Roger interactions). |
| `totalEvents` | `int32` | number |  | Total number of activity_events rows for this member. |
| `lastKind` | `string` | string |  | Kind of the most-recent event (matching ActivityEvent.Kind values as a slug: "view", "login", …). Empty for members with no events yet. |
| `lastEventAt` | `Timestamp` | string (RFC 3339, UTC) |  | Timestamp of the most-recent event; unset when no events. |

### ListMemberActivityRequest

List-member-activity request.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `sort` | [`ActivitySort`](#activitysort) | string (enum name) | `enum: defined_only: true` | Which column to sort by. |

### ListMemberActivityResponse

List-member-activity response.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `members` | [`MemberActivitySummary`](#memberactivitysummary)[] | array of object |  | One row per member (up to 500). |

### IngestCorpusTextRequest

Ingest one document into the Ask Roger corpus.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `sourceKind` | `string` | string | `string: min_len: 1 max_len: 40` | Where the text came from: 'article', 'resume', 'career_note', 'adr', 'other'. Kept as free text (not enum) so a new source kind is just a new value at the ingest form, not a proto edit. |
| `sourcePath` | `string` | string | `string: min_len: 1 max_len: 200` | Stable per-source_kind key. Filesystem sources pass the relative path; pasted documents pass a slug like `paste/2026-09-21-notes`. |
| `title` | `string` | string | `string: max_len: 300` | Human-readable title. Empty falls back to the first non-blank line of the body (with a leading `#` stripped) at ingest time. |
| `body` | `string` | string | `string: min_len: 1 max_len: 204800` | The document text, post-front-matter for markdown. Capped at 200 KiB so the form doesn't paste in an unbounded blob. |
| `visibility` | `string` | string | `string: max_len: 16` | `public` (default) or `corpus_only`. |

### IngestCorpusTextResponse

Ingest response — mirrors ingest.IngestResult.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `documentId` | `string` | string |  | ID of the stored corpus_documents row. |
| `chunksInserted` | `int32` | number |  | Number of chunks written this run (0 if skipped). |
| `chunksEmbedded` | `int32` | number |  | Number of chunks successfully embedded this run. |
| `skipped` | `bool` | boolean |  | True when the body's content hash matched the stored row and no chunk / embed work ran. |
| `chunkerName` | `string` | string |  | Stable identifier of the chunker version used (e.g. "paragraph.v1"). |
| `embedderModel` | `string` | string |  | Embedder model reported by the sidecar (e.g. "stub", "ollama"). |

### ListCorpusDocumentsRequest

List-corpus-documents request. No filters yet — corpus is small
enough that the admin surface returns everything.

_No fields._

### CorpusDocumentRow

One row in the corpus with a computed chunk count.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `id` | `string` | string |  | ID of the corpus_documents row. |
| `sourceKind` | `string` | string |  | Source kind slug. |
| `sourcePath` | `string` | string |  | Stable per-source_kind key. |
| `title` | `string` | string |  | Human-readable title. |
| `chunkCount` | `int32` | number |  | Count of chunk rows referencing this document. |
| `embeddedCount` | `int32` | number |  | Count of chunks that have an embedding populated. |
| `ingestedAt` | `Timestamp` | string (RFC 3339, UTC) |  | When the row was first written. |
| `updatedAt` | `Timestamp` | string (RFC 3339, UTC) |  | When any field changed (title / hash / meta). |
| `visibility` | `string` | string |  | `public` (citable on the site) or `corpus_only` (informs answers, never quoted or named). |

### ListCorpusDocumentsResponse

List-corpus-documents response.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `documents` | [`CorpusDocumentRow`](#corpusdocumentrow)[] | array of object |  | All documents, newest first. |
| `totalDocuments` | `int32` | number |  | Aggregate document count across the whole corpus (rendered as a header chip on /admin/corpus). |
| `totalChunks` | `int32` | number |  | Aggregate chunk count across every stored document. |
| `totalEmbedded` | `int32` | number |  | Aggregate count of chunks that have an embedding populated. |
| `totalPublic` | `int32` | number |  | Documents with visibility=public. |
| `totalCorpusOnly` | `int32` | number |  | Documents with visibility=corpus_only. |
| `embedderCounts` | [`EmbedderCount`](#embeddercount)[] | array of object |  | Chunk counts grouped by the embedder that produced their vector. |

### EmbedderCount

One row of the per-embedder chunk breakdown.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `model` | `string` | string |  | Embedder name as reported by the sidecar (e.g. `stub`, `ollama:nomic-embed-text`); empty for chunks with no vector yet, `untracked` for vectors written before per-chunk tracking existed. |
| `count` | `int32` | number |  | Number of chunks. |

### SweepCorpusEmbeddingsRequest

Sweep-corpus-embeddings request.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `maxChunks` | `int32` | number | `int32: lte: 5000 gte: 0` | Upper bound on chunks to (re)embed in this call. 0 → 512. |

### SweepCorpusEmbeddingsResponse

Sweep-corpus-embeddings response — mirrors ingest.SweepResult.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `model` | `string` | string |  | Embedder the sidecar is currently serving; every chunk is converged onto this. |
| `considered` | `int32` | number |  | Chunks selected as stale this call. |
| `embedded` | `int32` | number |  | Chunks successfully re-embedded this call. |
| `failed` | `int32` | number |  | Chunks that failed (left stale for the next sweep). |
| `remaining` | `int32` | number |  | Chunks still stale after this call; zero means converged. |

### GetJdSubmissionRequest

Get-jd-submission request.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `submissionId` | `string` | string | `string: min_len: 1 max_len: 32` | Submission id (numeric, stringified). |

### GetJdSubmissionResponse

Get-jd-submission response.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `row` | [`JdSubmissionRow`](#jdsubmissionrow) | object |  | The list row for this submission (status, scores, hints). |
| `jdText` | `string` | string |  | Full JD text as submitted. |
| `assessmentJson` | `string` | string |  | Assessment derivation as JSON (requirements, evidence chunk ids, per-requirement verdicts, prompt versions, score formula); empty before scoring or when the assessor was not wired. |
| `resumeMarkdown` | `string` | string |  | Generated résumé in markdown; empty until generation lands. |
| `llmModel` | `string` | string |  | Model that produced the résumé. |
| `promptId` | `string` | string |  | Prompt id that produced the résumé. |
| `promptVersion` | `int32` | number |  | Prompt version that produced the résumé. |
| `downloadUrl` | `string` | string |  | Download path for the locked PDF, including the submission's result token, when a PDF was rendered; empty otherwise. Admin-only by virtue of this RPC's auth level. |
| `runs` | [`JdRun`](#jdrun)[] | array of object |  | Every pipeline run for this submission, newest attempt first. The fields above reflect only the most recent run, because a re-score overwrites them; these rows survive it, so a superseded verdict can still be read and compared with the one that replaced it. |
| `outcome` | [`JdOutcome`](#jdoutcome) | object |  | What happened in the world after this review; unset until recorded. |
| `feedback` | [`JdFeedback`](#jdfeedback)[] | array of object |  | Judgments recorded about this posting's output, newest first. |

### JdOutcome

What happened after a review. One per posting, revised in place.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `status` | `string` | string |  | not_pursued | applied | screening | interview | offer | rejected | no_response | withdrew. |
| `decidedOn` | `string` | string |  | The day that status became true, as YYYY-MM-DD; empty when unknown. |
| `note` | `string` | string |  | Free note. |
| `updatedAt` | `Timestamp` | string (RFC 3339, UTC) |  | When the record was last revised. |

### JdFeedback

One person's judgment of one run's output.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `runId` | `string` | string |  | The run being judged; empty for a posting that predates run records. |
| `source` | `string` | string |  | owner | submitter. Never averaged together. |
| `target` | `string` | string |  | score | resume. |
| `rating` | `string` | string |  | For score: accurate | too_generous | too_harsh | unusable. For resume: would_send | needs_edits | wrong. |
| `note` | `string` | string |  | Free note. |
| `createdAt` | `Timestamp` | string (RFC 3339, UTC) |  | When it was recorded. |

### SetJdOutcomeRequest

Set-jd-outcome request.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `submissionId` | `string` | string | `string: min_len: 1 max_len: 32` | Submission id (numeric, stringified). |
| `status` | `string` | string | `string: min_len: 1 max_len: 32` | One of the outcome statuses; validated server-side. |
| `decidedOn` | `string` | string | `string: max_len: 10` | YYYY-MM-DD, or empty when the day is unknown. |
| `note` | `string` | string | `string: max_len: 4000` | Free note, trimmed to 4000 characters. |

### SetJdOutcomeResponse

Set-jd-outcome response.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `outcome` | [`JdOutcome`](#jdoutcome) | object |  | The stored outcome. |

### RecordJdFeedbackRequest

Record-jd-feedback request. The owner's judgment of a run's output.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `submissionId` | `string` | string | `string: min_len: 1 max_len: 32` | Submission id (numeric, stringified). |
| `runId` | `string` | string | `string: max_len: 64` | Run being judged; empty attaches the judgment to the newest run. |
| `target` | `string` | string | `string: min_len: 1 max_len: 16` | score | resume. |
| `rating` | `string` | string | `string: min_len: 1 max_len: 32` | Rating from the vocabulary for that target; validated server-side. |
| `note` | `string` | string | `string: max_len: 4000` | Free note, trimmed to 4000 characters. |

### RecordJdFeedbackResponse

Record-jd-feedback response.

_No fields._

### GoldenPosting

One job description with a stated expectation (data layer D4). The
expectation is which side of the gate it belongs on, not a score:
a score is model-dependent and would have to be rewritten on every
change, and that rewriting is how a regression hides.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `id` | `int64` | string (decimal) |  | Row id. |
| `name` | `string` | string |  | Short unique label used in summaries. |
| `jdText` | `string` | string |  | The posting itself. |
| `roleHint` | `string` | string |  | Role hint passed to the pipeline, as a submitter would give it. |
| `employerHint` | `string` | string |  | Employer hint passed to the pipeline. |
| `expectedGate` | `string` | string |  | above | below: the side of the gate this posting belongs on. |
| `expectedBand` | `string` | string |  | Advisory band; not asserted, because band edges are tuned. |
| `note` | `string` | string |  | Why it is in the set and what it is meant to catch. |
| `active` | `bool` | boolean |  | Retired postings stay for history and are skipped by new runs. |
| `selection` | `string` | string |  | chosen (the owner picked it) or random (drawn without reading it first). Reported apart, because a gate clean on chosen postings and noisy on random ones is the finding that matters. |
| `source` | `string` | string |  | Where the posting came from. |
| `lastScore` | `double` | number |  | _(oneof `_last_score`)_ Score from the most recent evaluation that included it. |
| `lastPassed` | `bool` | boolean |  | Whether that evaluation put it on the expected side. |
| `lastEvalAt` | `Timestamp` | string (RFC 3339, UTC) |  | When that evaluation scored it. |

### ListGoldenPostingsRequest

List-golden-postings request.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `activeOnly` | `bool` | boolean |  | True omits retired postings. |

### ListGoldenPostingsResponse

List-golden-postings response.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `postings` | [`GoldenPosting`](#goldenposting)[] | array of object |  | The set, expected-above first then by name. |

### UpsertGoldenPostingRequest

Upsert-golden-posting request. Keyed by name within the tenant.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `name` | `string` | string | `string: min_len: 1 max_len: 80` | Short unique label. |
| `jdText` | `string` | string | `string: min_len: 40 max_len: 50000` | The posting text. |
| `roleHint` | `string` | string | `string: max_len: 200` | Role hint. |
| `employerHint` | `string` | string | `string: max_len: 200` | Employer hint. |
| `expectedGate` | `string` | string | `string: max_len: 8` | above, below, or empty to add it unlabelled for review later. |
| `selection` | `string` | string | `string: max_len: 16` | chosen or random; defaults to chosen. |
| `source` | `string` | string | `string: max_len: 500` | Where the posting came from. |
| `expectedBand` | `string` | string | `string: max_len: 20` | Advisory band. |
| `note` | `string` | string | `string: max_len: 2000` | Why it is in the set. |

### UpsertGoldenPostingResponse

Upsert-golden-posting response.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `id` | `int64` | string (decimal) |  | Row id of the created or replaced posting. |

### SetGoldenActiveRequest

Set-golden-active request.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `id` | `int64` | string (decimal) |  | Row id. |
| `active` | `bool` | boolean |  | False retires it. |

### SetGoldenActiveResponse

Set-golden-active response.

_No fields._

### LabelGoldenPostingRequest

Label-golden-posting request. Labelling is its own call so recording
a judgment does not mean resending the whole posting text.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `id` | `int64` | string (decimal) |  | Row id. |
| `expectedGate` | `string` | string | `string: min_len: 1 max_len: 8` | above or below. |
| `note` | `string` | string | `string: max_len: 2000` | Why, in a sentence. Appended to the posting's note. |

### LabelGoldenPostingResponse

Label-golden-posting response.

_No fields._

### EvalRun

One scoring of the whole active golden set under one configuration.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `id` | `int64` | string (decimal) |  | Row id. |
| `evalId` | `string` | string |  | Stable external identifier. |
| `status` | `string` | string |  | running | done | failed. |
| `note` | `string` | string |  | Free note describing what was being tested. |
| `appCommit` | `string` | string |  | Build the api was running. |
| `host` | `string` | string |  | Where the model ran. |
| `model` | `string` | string |  | Judge model. |
| `numCtx` | `int32` | number |  | Context window asked for. |
| `embedderModel` | `string` | string |  | Embedding model behind the corpus. |
| `promptsJson` | `string` | string |  | Prompt id to "version:hash" as JSON. |
| `corpusFingerprint` | `string` | string |  | Corpus fingerprint at the time of the run. |
| `threshold` | `double` | number |  | _(oneof `_threshold`)_ Gate in force. |
| `total` | `int32` | number |  | Postings in the set. |
| `scored` | `int32` | number |  | Postings that produced a score. |
| `gateCorrect` | `int32` | number |  | Scored postings that landed on the expected side of the gate. |
| `orderViolations` | `int32` | number |  | Pairs where a posting expected below outscored one expected above. Worse than a gate miss: a gate can be moved, an inversion cannot. |
| `margin` | `double` | number |  | _(oneof `_margin`)_ Smallest gap between the two groups; a shrinking margin is a regression that gate accuracy hides. |
| `errors` | `int32` | number |  | Postings that failed to score. |
| `startedAt` | `Timestamp` | string (RFC 3339, UTC) |  | When it started. |
| `finishedAt` | `Timestamp` | string (RFC 3339, UTC) |  | When it finished; unset while running. |
| `items` | [`EvalItem`](#evalitem)[] | array of object |  | Per-posting results; populated by GetEvalRun only. |
| `corpusDocuments` | [`EvalCorpusDoc`](#evalcorpusdoc)[] | array of object |  | What the corpus held when the run started; populated by GetEvalRun only. The fingerprint above says whether two runs read the same corpus; this says what that corpus was. Empty for runs that predate the snapshot, which means unknown rather than none. |

### EvalCorpusDoc

One document the corpus held when an evaluation began. Title and kind
are copied at capture rather than joined at read, so re-indexing a
document later does not rewrite the history of a run that read the
version before it.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `documentId` | `int64` | string (decimal) |  | Corpus document id. |
| `title` | `string` | string |  | Document title as it was at capture. |
| `sourceKind` | `string` | string |  | Its source kind, such as career_note or article. |
| `visibility` | `string` | string |  | public or corpus_only. |
| `chunkCount` | `int32` | number |  | Chunks the document held at capture. |
| `contentHash` | `string` | string |  | What the document's text hashed to at capture, hex. Empty for runs captured before this was recorded, which means unknown rather than unchanged. Without it the manifest says which documents a run read and not whether they were the same documents: an edit that preserves the chunk count is otherwise invisible. |

### EvalItem

One posting's result inside one evaluation.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `goldenId` | `int64` | string (decimal) |  | Golden posting id. |
| `goldenName` | `string` | string |  | Its label. |
| `expectedGate` | `string` | string |  | The side of the gate it was expected on. |
| `runId` | `string` | string |  | The pipeline run that produced this result. |
| `submissionId` | `int64` | string (decimal) |  | The submission the run belongs to, for opening the derivation. |
| `matchScore` | `double` | number |  | _(oneof `_match_score`)_ Score it got; unset when it failed. |
| `fit` | `string` | string |  | Fit band it landed in. |
| `gateSide` | `string` | string |  | The side it actually landed on. |
| `passed` | `bool` | boolean |  | Whether that matched the expectation. |
| `error` | `string` | string |  | Why it failed to score. |

### ListEvalRunsRequest

List-eval-runs request.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `limit` | `int32` | number | `int32: lte: 100 gte: 0` | Maximum rows, default 25. |

### ListEvalRunsResponse

List-eval-runs response.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `runs` | [`EvalRun`](#evalrun)[] | array of object |  | Evaluations, newest first. |

### GetEvalRunRequest

Get-eval-run request.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `id` | `int64` | string (decimal) |  | Row id. |

### GetEvalRunResponse

Get-eval-run response.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `run` | [`EvalRun`](#evalrun) | object |  | The evaluation, with its per-posting results. |

### GetMetricsRequest

Get-metrics request.

_No fields._

### GetGateRequest

Read request.

_No fields._

### GetGateResponse

The criteria, in the order the owner wrote them.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `rows` | [`GateRow`](#gaterow)[] | array of object |  | One row per criterion. |

### GateRow

One criterion, answered.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `criterion` | `string` | string |  | Which criterion, as the owner named it. |
| `pass` | `bool` | boolean |  | _(oneof `_pass`)_ Whether the target is met. Unset means it cannot be answered yet: not enough data, or no target has been set. An unset value is not a failure and must not be rendered as one. |
| `value` | `string` | string |  | The measurement, already phrased for reading. |
| `target` | `string` | string |  | What would count as met. |
| `asOf` | `Timestamp` | string (RFC 3339, UTC) |  | When the measurement is from. |
| `detail` | `string` | string |  | Anything that qualifies the answer, such as how short the sample is or which part of the target failed. |
| `gated` | `bool` | boolean |  | Whether this row is a criterion at all. False means it is measured on purpose and gated on purpose: reach moves with who happened to find the site, not with whether the reviewer improved. Such a row must not be rendered as permanently unanswered, which would read as a standing reproach for something that is not a fault. |

### OutcomeByFit

One fit band against what actually happened afterwards.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `fit` | `string` | string |  | Fit band the run assigned. |
| `outcome` | `string` | string |  | Recorded outcome. |
| `submissions` | `int32` | number |  | How many submissions. |

### GetMetricsResponse

The state of the reviewer. Every field comes from a view in
migration 00028; none is computed here.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `recentRuns` | `int32` | number |  | Real runs in the last twenty. |
| `recentCompleted` | `int32` | number |  | Of those, how many finished without intervention. |
| `recentFailed` | `int32` | number |  | Of those, how many failed. |
| `recentStuck` | `int32` | number |  | Of those, how many are still claiming to run. |
| `reviewed` | `int32` | number |  | Requirement verdicts the owner has reviewed. |
| `agreed` | `int32` | number |  | Of those, how many the owner agreed with. |
| `agreementPct` | `double` | number |  | _(oneof `_agreement_pct`)_ Agreement as a percentage of the gradeable rows; unset when none. |
| `softDisagreements` | `int32` | number |  | Disagreements where one side said partial: the judge being unsure. |
| `hardDisagreements` | `int32` | number |  | Disagreements between met and unmet: the judge being wrong. |
| `gradeable` | `int32` | number |  | Reviewed rows the owner could actually judge. |
| `ungradeable` | `int32` | number |  | Rows the owner could not judge from what they were shown. Excluded from the agreement rate, and the most actionable number here: a pile of them means retrieval is failing, which no prompt fixes. |
| `tooHarsh` | `int32` | number |  | Disagreements where the model said unmet and the owner did not. |
| `tooGenerous` | `int32` | number |  | Disagreements where the model credited more than the owner did. |
| `finishedRuns` | `int32` | number |  | Runs that reached a result. |
| `medianMinutes` | `double` | number |  | _(oneof `_median_minutes`)_ Median minutes to a result. |
| `p95Minutes` | `double` | number |  | _(oneof `_p95_minutes`)_ 95th percentile minutes to a result. |
| `medianQueuedMinutes` | `double` | number |  | _(oneof `_median_queued_minutes`)_ Median minutes spent queued, reported apart from work. |
| `landed` | `int32` | number |  | Thirty-day funnel: visitors who reached the landing page. |
| `readWriting` | `int32` | number |  | Visitors who read an article. |
| `clicked` | `int32` | number |  | Visitors who clicked a call to action. |
| `registered` | `int32` | number |  | Visitors who submitted a registration. |
| `verified` | `int32` | number |  | Visitors who verified their email. |
| `signedIn` | `int32` | number |  | Visitors who signed in. |
| `submitted` | `int32` | number |  | Visitors who submitted a posting. |
| `calls` | `int32` | number |  | Model calls in the last 30 days. |
| `callFailures` | `int32` | number |  | Of those, how many failed. |
| `promptTokens` | `int64` | string (decimal) |  | Prompt tokens in the last 30 days. |
| `completionTokens` | `int64` | string (decimal) |  | Completion tokens in the last 30 days. |
| `latestEval` | [`EvalRun`](#evalrun) | object |  | Newest finished evaluation; unset before the first one. |
| `outcomes` | [`OutcomeByFit`](#outcomebyfit)[] | array of object |  | Fit band against recorded outcomes. |

### JdRun

One pipeline run: what produced a verdict and what it decided
(data layer D2, table `jd_runs`).

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `runId` | `string` | string |  | Stable run identifier; `llm_usage` and `decision_log` rows carry it. |
| `attempt` | `int32` | number |  | 1 for the first run, 2 for the first re-score, and so on. |
| `trigger` | `string` | string |  | `submit` or `rescore`. |
| `triggeredBy` | `int64` | string (decimal) |  | Admin who triggered a re-score; 0 for a submission. |
| `status` | `string` | string |  | running | ready | below_threshold | failed. |
| `error` | `string` | string |  | Why it failed, empty otherwise. |
| `appCommit` | `string` | string |  | Build the api was running. |
| `host` | `string` | string |  | Where the model ran. |
| `model` | `string` | string |  | Judge model as the gateway reported it. |
| `numCtx` | `int32` | number |  | Context window the sidecar was asked for. |
| `embedderModel` | `string` | string |  | Embedding model the corpus chunks were built with. |
| `promptsJson` | `string` | string |  | Prompt id to "version:hash" as JSON, so an edited prompt is visible even when its version did not change. |
| `corpusFingerprint` | `string` | string |  | Hash over the corpus documents this run could retrieve from. |
| `corpusDocuments` | `int32` | number |  | Documents in the corpus at run time. |
| `corpusChunks` | `int32` | number |  | Chunks in the corpus at run time. |
| `scoreFormula` | `string` | string |  | Name of the arithmetic that produced the score. |
| `retrievalScore` | `double` | number |  | _(oneof `_retrieval_score`)_ Mean top-K cosine, the cheap pre-score. |
| `matchScore` | `double` | number |  | _(oneof `_match_score`)_ Requirement-weighted score, the one the gate reads. |
| `threshold` | `double` | number |  | _(oneof `_threshold`)_ Gate in force for this run. |
| `fit` | `string` | string |  | Fit band the score fell in. |
| `requirementCount` | `int32` | number |  | Requirements the posting was broken into. |
| `metCount` | `int32` | number |  | Requirements judged met. |
| `partialCount` | `int32` | number |  | Requirements judged partly met. |
| `unmetCount` | `int32` | number |  | Requirements judged unmet. |
| `resumeGenerated` | `bool` | boolean |  | Whether this run produced a tailored résumé. |
| `queuedMs` | `int64` | string (decimal) |  | Time spent waiting for a pipeline slot. |
| `durationMs` | `int64` | string (decimal) |  | Time spent working, once it held the slot. |
| `startedAt` | `Timestamp` | string (RFC 3339, UTC) |  | When the run opened. |
| `finishedAt` | `Timestamp` | string (RFC 3339, UTC) |  | When the run closed; unset while it is still running. |

### RescoreJdRequest

Rescore-jd request.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `submissionId` | `string` | string | `string: min_len: 1 max_len: 32` | Submission id (numeric, stringified). |

### RescoreJdResponse

Rescore-jd response.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `status` | [`JdStatus`](#jdstatus) | string (enum name) |  | Status the row was set to when the run was queued (`scoring`). |

### ReindexCorpusRequest

Reindex-corpus request. `scope` picks the mount: `public` walks the
committed content under CORPUS_ROOT (documents land as
visibility=public); `private` walks CORPUS_PRIVATE_ROOT, where each
top-level directory is a source_kind and every document lands as
visibility=corpus_only. `source_kind` optionally narrows either
scope to one kind.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `sourceKind` | `string` | string | `string: max_len: 40` | Optional kind filter (e.g. `article`, `worksheet`). Empty walks every kind in the scope. Validated against the ingest allow-list. |
| `scope` | `string` | string | `string: max_len: 16` | `public` (default) or `private`. |

### ReindexCorpusResponse

Reindex-corpus response — mirrors ingest.WalkResult.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `root` | `string` | string |  | Absolute path the handler actually walked. |
| `visibility` | `string` | string |  | Visibility stamped on every document this run: public or corpus_only. |
| `kindsWalked` | `string`[] | array of string |  | Source kinds that were walked, sorted. |
| `filesScanned` | `int32` | number |  | Number of `.md` files the walker saw. |
| `docsIngested` | `int32` | number |  | Number of files handed to the ingester without error. Includes skipped-because-unchanged. |
| `docsSkipped` | `int32` | number |  | Subset of docs_ingested whose content_hash matched the stored row and did no chunk / embed work this run. |
| `chunksInserted` | `int32` | number |  | Sum of newly-inserted chunk rows across all files this run. |
| `chunksEmbedded` | `int32` | number |  | Sum of chunks successfully embedded across all files this run. |
| `errors` | `string`[] | array of string |  | Per-file error strings from files that failed mid-walk. Capped at 20 entries so a broken directory can't produce an unbounded response. |

### ListJdSubmissionsRequest

List-jd-submissions request. No filters yet.

_No fields._

### JdSubmissionRow

One row of the /admin/jd triage table.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `id` | `string` | string |  | Submission id (numeric, stringified). |
| `status` | [`JdStatus`](#jdstatus) | string (enum name) |  | Lifecycle status (mirrors JdStatus). |
| `matchScore` | `double` | number |  | _(oneof `_match_score`)_ Aggregated match score in [0, 1]; unset before scoring runs. |
| `textHead` | `string` | string |  | First ~400 chars of the JD text so the admin can preview without loading the full body. |
| `roleHint` | `string` | string |  | Optional role the submitter typed on the form. |
| `employerHint` | `string` | string |  | Optional employer the submitter typed on the form. |
| `contactEmail` | `string` | string |  | Optional email the submitter provided for the tailored-résumé handoff. |
| `source` | [`JdSource`](#jdsource) | string (enum name) |  | Where the JD text came from (paste / pdf / text_upload). |
| `errorMessage` | `string` | string |  | Truncated provider error when status is FAILED; empty otherwise. |
| `generatedResumeUrl` | `string` | string |  | Download path of the locked résumé PDF (without the token) when status is READY; empty until then. |
| `createdAt` | `Timestamp` | string (RFC 3339, UTC) |  | When the submission was received. |
| `completedAt` | `Timestamp` | string (RFC 3339, UTC) |  | When the terminal state was reached; unset while in-flight. |
| `retrievalScore` | `double` | number |  | _(oneof `_retrieval_score`)_ Retrieval pre-score (mean top-K cosine), diagnostics only, never a gate; unset before scoring. match_score is the requirement-weighted score the gate is applied to. |
| `submitterEmail` | `string` | string |  | Email of the signed-in member who submitted; empty for rows created before JD upload became members-only. |
| `applyUrl` | `string` | string |  | Optional link to apply for the position, as given by the submitter. |

### ListJdSubmissionsResponse

List-jd-submissions response.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `submissions` | [`JdSubmissionRow`](#jdsubmissionrow)[] | array of object |  | Rows, newest first (up to 500). |
| `readyCount` | `int32` | number |  | Number of rows currently in a terminal READY state. |
| `belowThresholdCount` | `int32` | number |  | Number that scored below the résumé gate (the strong band). |
| `failedCount` | `int32` | number |  | Number that failed during scoring / generation. |
| `inFlightCount` | `int32` | number |  | Number still in flight (received / scoring / generating). |

### DecisionLogRow

One logged decision: what the model (or the code) decided, from
what, and the owner's review of it. See docs/decision-log.md.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `id` | `string` | string |  | Row id (numeric, stringified). |
| `kind` | `string` | string |  | Decision kind: jd_requirement_verdict, jd_gate, ... |
| `refKind` | `string` | string |  | What the decision belongs to (e.g. jd_submission). |
| `refId` | `string` | string |  | Id of the ref (numeric, stringified). |
| `key` | `string` | string |  | Item within the ref (requirement id); empty when per-ref. |
| `model` | `string` | string |  | Who decided: the gateway model name, or "code". |
| `promptId` | `string` | string |  | Prompt id that produced it; empty for code decisions. |
| `promptVersion` | `int32` | number |  | Prompt version that produced it; 0 for code decisions. |
| `numCtx` | `int32` | number |  | Context window requested for the call; 0 for code decisions. |
| `inputJson` | `string` | string |  | What it was decided from, as JSON (shape depends on kind). |
| `outputJson` | `string` | string |  | What was decided, as JSON (shape depends on kind). |
| `promptText` | `string` | string |  | Exact system + user prompt sent; empty for code decisions. |
| `responseText` | `string` | string |  | Raw model output; empty for code decisions. |
| `promptTokens` | `int32` | number |  | Prompt tokens as reported by the provider. |
| `completionTokens` | `int32` | number |  | Completion tokens as reported by the provider. |
| `latencyMs` | `int64` | string (decimal) |  | Call latency in milliseconds. |
| `createdAt` | `Timestamp` | string (RFC 3339, UTC) |  | When the decision was made. |
| `humanVerdict` | `string` | string |  | The owner's verdict in the same vocabulary as the output; empty until reviewed. |
| `humanNote` | `string` | string |  | The owner's free-text note on the review. |
| `reviewedBy` | `string` | string |  | User id of the reviewer (numeric, stringified); empty until reviewed. |
| `reviewedAt` | `Timestamp` | string (RFC 3339, UTC) |  | When the review was saved; unset until reviewed. |
| `error` | `string` | string |  | Why this call produced no usable verdict; empty when it produced one. A row carrying it still carries prompt_text and response_text, which is the point: the response that failed to decode is the one worth reading, and it used to be the only one not kept. |
| `humanAnswer` | `string` | string |  | The wording the owner would have given, for a decision whose output is prose rather than a label. This is what an adapter is trained on: with response_text it forms a preference pair, and on its own it is a supervised target. Empty for a classification decision, where human_verdict is already the gold output, and empty for an answer the owner thought was right. |
| `humanDimensions` | map<`string`, `string`> | object of string |  | Per-rubric grades, e.g. grounded / citations / voice / scope / length, each marked yes, partial, no or n/a. One overall verdict cannot express an answer that is factually right and in the wrong voice, and cannot produce the grounding and citation-validity rates the chat acceptance criteria are stated in. |
| `firstTokenMs` | `int64` | string (decimal) |  | Milliseconds to the first token. Separate from latency_ms because on a CPU-only box the first-token wait tracks how much context was retrieved while the total tracks how much was written, and one number cannot tell a retrieval regression from a verbose one. Zero where it does not apply. |
| `ratingUp` | `bool` | boolean |  | _(oneof `_rating_up`)_ The member's thumbs up or down on this answer (FR-CHAT-14), unset when they have not rated it. Joined from chat_messages, where it lives, because a member can rate long after the answer was logged. This is the signal FR-ADM-03 asks the review queue to be driven by. It was collected from 2026-09-30 and read by nothing admin-side until 2026-10-12. |
| `ratingComment` | `string` | string |  | The member's optional note left with the rating. |

### ListDecisionLogRequest

Filters for the decision-review list.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `kind` | `string` | string |  | Restrict to one kind; empty for all kinds. |
| `refId` | `string` | string |  | Restrict to one ref id (e.g. a JD submission); empty for all. |
| `unreviewedOnly` | `bool` | boolean |  | Only rows the owner has not reviewed yet. |
| `limit` | `int32` | number |  | Page size, newest first; server caps at 500 (default 200). |
| `failedOnly` | `bool` | boolean |  | Only calls that produced no usable verdict. They are rare by construction and are the rows most worth reading, so finding them should not mean scrolling past two hundred successes. |
| `needsAttention` | `bool` | boolean |  | Only the rows FR-ADM-03 calls a review queue: an answer the member rated down, a refusal under persona rule 6 or 7, an "I don't have anything in my records" answer, or a call that failed outright. All four were visible before this to an admin willing to open every row and read its path, which is not a queue. The filter is the difference between the signal being present and being found. |

### ListDecisionLogResponse

A page of logged decisions plus table-wide counts.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `decisions` | [`DecisionLogRow`](#decisionlogrow)[] | array of object |  | Rows, newest first. |
| `totalCount` | `int64` | string (decimal) |  | Rows in the whole table, any kind. |
| `reviewedCount` | `int64` | string (decimal) |  | Rows the owner has reviewed. |

### ReviewDecisionRequest

The owner's label for one decision.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `id` | `string` | string |  | Row id to label. |
| `humanVerdict` | `string` | string |  | The owner's verdict; the vocabulary of the row's output (met / partial / unmet for requirement verdicts). |
| `humanNote` | `string` | string |  | Optional note explaining the label. Read by a human; never used as a training target. A rewrite goes in human_answer. |
| `humanAnswer` | `string` | string |  | The wording the owner would have given, for a decision whose output is prose. Optional, and the single most valuable field on this message: a graded answer with no correction can be counted, while a graded answer with one can be learned from. |
| `humanDimensions` | map<`string`, `string`> | object of string |  | Per-rubric grades for kinds that have a rubric (chat answers: grounded, citations, voice, scope, length). Each value is yes, partial, no or n/a. Unknown keys and values are rejected rather than stored, because a grade nobody can interpret still counts in a rate. |

### ReviewDecisionResponse

Empty: success is the absence of an error.

_No fields._

### QaSource

A source shown beneath a Q&A bank answer.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `title` | `string` | string | `string: max_len: 200` | Title to display. |
| `path` | `string` | string | `string: max_len: 256` | Site path to link to. |

### QaPhrasing

One way of asking a bank entry's question.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `id` | `string` | string |  | Phrasing id (numeric, stringified). |
| `text` | `string` | string |  | The wording. |
| `canonical` | `bool` | boolean |  | True for the phrasing generated from the entry's own question. There is exactly one per entry and it cannot be deleted. |
| `embedded` | `bool` | boolean |  | Whether this phrasing has an embedding yet. A phrasing without one never matches, so this is the difference between an entry being in the bank and being reachable. |

### QaEntry

One owner-written answer, served verbatim.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `id` | `string` | string |  | Entry id (numeric, stringified). |
| `question` | `string` | string |  | The question as the owner would put it. Also used as a suggested question, and it is the canonical phrasing. |
| `answer` | `string` | string |  | The answer, in the owner's voice, served word for word. No model ever rewrites this. |
| `sources` | [`QaSource`](#qasource)[] | array of object |  | Sources to show beneath the answer. |
| `tags` | `string`[] | array of string |  | Free tags for filtering and grouping. |
| `coversRestricted` | `bool` | boolean |  | Marks an entry that deliberately answers something the assistant otherwise refuses: compensation, references, an employer matter, something personal. Not enforcement; this is so every such statement can be listed, and so opening one of those doors is a deliberate act. |
| `enabled` | `bool` | boolean |  | Enabling is the approval. A disabled entry is never matched. |
| `createdAt` | `Timestamp` | string (RFC 3339, UTC) |  | When it was written. |
| `updatedAt` | `Timestamp` | string (RFC 3339, UTC) |  | When it last changed. |
| `phrasings` | [`QaPhrasing`](#qaphrasing)[] | array of object |  | Every way of asking it, canonical first. |

### ListQaEntriesRequest

Bank listing request.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `includeDisabled` | `bool` | boolean |  | Include entries that are not enabled. False for anything member-facing. |

### ListQaEntriesResponse

The bank, newest first.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `entries` | [`QaEntry`](#qaentry)[] | array of object |  | Entries. |
| `awaitingEmbedding` | `int32` | number |  | Phrasings still waiting for an embedding across the whole bank. A non-zero count means part of the bank cannot match yet. |

### CreateQaEntryRequest

New entry.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `question` | `string` | string | `string: min_len: 1 max_len: 500` | The question. |
| `answer` | `string` | string | `string: min_len: 1 max_len: 8000` | The answer, served verbatim. |
| `sources` | [`QaSource`](#qasource)[] | array of object |  | Sources to show beneath it. |
| `tags` | `string`[] | array of string |  | Tags. |
| `coversRestricted` | `bool` | boolean |  | Whether this deliberately answers an otherwise-refused topic. |
| `enabled` | `bool` | boolean |  | Whether to approve it now. |
| `phrasings` | `string`[] | array of string |  | Extra ways of asking it; the question itself is added automatically. |

### CreateQaEntryResponse

The new entry.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `id` | `string` | string |  | Entry id (numeric, stringified). |

### UpdateQaEntryRequest

Entry edit.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `id` | `string` | string | `string: min_len: 1 max_len: 64` | Entry to change. |
| `question` | `string` | string | `string: min_len: 1 max_len: 500` | The question. Changing it clears the canonical phrasing's vector. |
| `answer` | `string` | string | `string: min_len: 1 max_len: 8000` | The answer. |
| `sources` | [`QaSource`](#qasource)[] | array of object |  | Sources. |
| `tags` | `string`[] | array of string |  | Tags. |
| `coversRestricted` | `bool` | boolean |  | Whether this deliberately answers an otherwise-refused topic. |
| `enabled` | `bool` | boolean |  | Whether it is approved. |

### UpdateQaEntryResponse

Empty: success is the absence of an error.

_No fields._

### SetQaEntryEnabledRequest

Approval change.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `id` | `string` | string | `string: min_len: 1 max_len: 64` | Entry to approve or withdraw. |
| `enabled` | `bool` | boolean |  | True approves it. |

### SetQaEntryEnabledResponse

Empty: success is the absence of an error.

_No fields._

### DeleteQaEntryRequest

Entry removal.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `id` | `string` | string | `string: min_len: 1 max_len: 64` | Entry to delete. |

### DeleteQaEntryResponse

Empty: success is the absence of an error.

_No fields._

### AddQaPhrasingRequest

New phrasing.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `entryId` | `string` | string | `string: min_len: 1 max_len: 64` | Entry it belongs to. |
| `text` | `string` | string | `string: min_len: 1 max_len: 500` | The wording. |

### AddQaPhrasingResponse

The new phrasing.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `id` | `string` | string |  | Phrasing id (numeric, stringified). |

### DeleteQaPhrasingRequest

Phrasing removal.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `entryId` | `string` | string | `string: min_len: 1 max_len: 64` | Entry it belongs to. |
| `phrasingId` | `string` | string | `string: min_len: 1 max_len: 64` | Phrasing to remove. The canonical one cannot be removed. |

### DeleteQaPhrasingResponse

Empty: success is the absence of an error.

_No fields._

### ExportDecisionLogRequest

Selects which rows the JSONL export includes.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `reviewedOnly` | `bool` | boolean |  | Only rows the owner has reviewed (the training set); false exports everything. |

### ExportDecisionLogResponse

The rendered export.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `jsonl` | `string` | string |  | JSON Lines, one decision per line, oldest first. |
| `rowCount` | `int32` | number |  | Number of lines in jsonl. |

### GetJdFitBandsRequest

Read request.

_No fields._

### GetJdFitBandsResponse

The bands in force and who last changed them.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `bands` | [`JdFitBands`](#jdfitbands) | object |  | Current bands. |

### SetJdFitBandsRequest

New bands; must satisfy 0 < weak < possible < strong < very_strong <= 1.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `bands` | [`JdFitBands`](#jdfitbands) | object |  | The bands to store. |

### SetJdFitBandsResponse

The bands as stored.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `bands` | [`JdFitBands`](#jdfitbands) | object |  | Stored bands. |

### SchedulerWindow

One bookable range on one weekday. Held as minutes from local
midnight rather than as a clock time, so a window survives a
daylight-saving change underneath it instead of drifting an hour.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `weekday` | `int32` | number |  | Day of the week, 0 for Sunday through 6 for Saturday, matching Go's time.Weekday so the server needs no translation table. |
| `startMinutes` | `int32` | number |  | Minutes from local midnight at which the window opens. |
| `endMinutes` | `int32` | number |  | Minutes from local midnight at which it closes. Must be after the start and inside the same day. |

### SchedulerSettings

The owner's availability, as the admin surface edits it.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `zone` | `string` | string |  | IANA zone name, for example "America/New_York". Never a fixed offset: an offset is correct for half the year and silently an hour wrong for the other half. |
| `durationMinutes` | `int32`[] | array of number |  | Meeting lengths a member may choose, in minutes. |
| `gapMinutes` | `int32` | number |  | Clearance between meetings, in minutes, applied on both sides of a candidate. Not carved out of the grid in advance: nothing is held until something is booked. |
| `stepMinutes` | `int32` | number |  | How finely start times are offered, in minutes. |
| `maxPerDay` | `int32` | number |  | Most meetings that may be taken in one day. |
| `leadHours` | `int32` | number |  | How far ahead the earliest bookable slot sits, in hours. |
| `horizonDays` | `int32` | number |  | How many days ahead the calendar is offered. |
| `windows` | [`SchedulerWindow`](#schedulerwindow)[] | array of object |  | The weekly windows. Two windows on one day are how a lunch break is expressed; one range with a break bolted on later is the usual way this ends up wrong. |

### GetSchedulerSettingsRequest

Request for GetSchedulerSettings.

_No fields._

### GetSchedulerSettingsResponse

The settings in force.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `settings` | [`SchedulerSettings`](#schedulersettings) | object |  | Current settings. |
| `calendarConnected` | `bool` | boolean |  | False when the calendar provider is not connected or unreachable, so the surface can say booking is off rather than implying these windows are live. |
| `calendarStatus` | `string` | string |  | Why the calendar is not usable, when calendar_connected is false. |

### SetSchedulerSettingsRequest

Replacement settings. Refused whole if any part is invalid.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `settings` | [`SchedulerSettings`](#schedulersettings) | object |  | The settings to store. |

### SetSchedulerSettingsResponse

The settings as stored.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `settings` | [`SchedulerSettings`](#schedulersettings) | object |  | Stored settings. |

### GetCalendarConnectURLRequest

Request for GetCalendarConnectURL.

_No fields._

### GetCalendarConnectURLResponse

Where to send the owner to authorise.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `url` | `string` | string |  | The full consent URL, including the signed state. |

### ConnectCalendarRequest

The authorisation code Google handed back.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `code` | `string` | string | `string: min_len: 1` | The one-time code from the callback's query string. |
| `state` | `string` | string | `string: min_len: 1` | The state from the callback, verified against the one issued. |

### ConnectCalendarResponse

The connection as stored.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `status` | [`CalendarStatus`](#calendarstatus) | object |  | Current status after connecting. |

### GetCalendarStatusRequest

Request for GetCalendarStatus.

_No fields._

### CalendarStatus

Whether a calendar is connected, and whether it is working.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `configured` | `bool` | boolean |  | True when this deployment has the client credentials and sealing key needed to connect at all. False means set the environment variables, which is a different fix from pressing connect. |
| `connected` | `bool` | boolean |  | True when a credential is stored. |
| `accountEmail` | `string` | string |  | The Google account that authorised, for the owner to recognise. |
| `calendarId` | `string` | string |  | Which calendar is written to; "primary" is the account's own. |
| `scopes` | `string` | string |  | Scopes Google actually granted, so a consent screen that returned less than was asked for is visible rather than surfacing later as a puzzling refusal. |
| `connectedAt` | `Timestamp` | string (RFC 3339, UTC) |  | When the owner connected it. |
| `lastOkAt` | `Timestamp` | string (RFC 3339, UTC) |  | When Google last answered successfully. Absent means it has never worked, which is different from having stopped. |
| `lastError` | `string` | string |  | Why the last call failed, if it did. Empty when healthy. |

### GetCalendarStatusResponse

The current connection.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `status` | [`CalendarStatus`](#calendarstatus) | object |  | Current status. |

### DisconnectCalendarRequest

Request for DisconnectCalendar.

_No fields._

### DisconnectCalendarResponse

The connection after forgetting the credential.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `status` | [`CalendarStatus`](#calendarstatus) | object |  | Current status. |

### AdminMeeting

One booked meeting, as the owner sees it. Carries who booked it,
which the member-facing message deliberately does not.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `id` | `int64` | string (decimal) |  | Stable id, used to cancel. |
| `start` | `Timestamp` | string (RFC 3339, UTC) |  | When it begins. |
| `end` | `Timestamp` | string (RFC 3339, UTC) |  | When it ends. |
| `durationMinutes` | `int32` | number |  | Length in minutes, as booked. |
| `topic` | `string` | string |  | What the member said they wanted to discuss. |
| `memberName` | `string` | string |  | The member's name, as held on their account. |
| `memberEmail` | `string` | string |  | The member's email. |
| `memberId` | `int64` | string (decimal) |  | The member's account id, 0 when the row has none. |
| `eventId` | `string` | string |  | The calendar event this created. Empty means the claim exists here but no event was made, which is worth seeing. |
| `createdAt` | `Timestamp` | string (RFC 3339, UTC) |  | When the booking was made. |
| `cancelledAt` | `Timestamp` | string (RFC 3339, UTC) |  | Set when cancelled. Cancelled rows are kept rather than deleted, so a meeting that vanished can be explained. |
| `meetingType` | `string` | string |  | video | phone, or empty for a booking made before this was asked. |
| `videoProvider` | `string` | string |  | google_meet | teams | zoom, when the type is video. |
| `phoneNumber` | `string` | string |  | The number the member will call from, when the type is phone. Empty on a phone meeting means they said it is in the comments. |

### ListMeetingsRequest

Request for ListMeetings.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `includePast` | `bool` | boolean |  | Include meetings that have already happened or been cancelled. |

### ListMeetingsResponse

Booked meetings.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `meetings` | [`AdminMeeting`](#adminmeeting)[] | array of object |  | Meetings, soonest first. |
| `zone` | `string` | string |  | IANA zone the times should be rendered in. |

### CancelMeetingAsAdminRequest

Request for CancelMeetingAsAdmin.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `id` | `int64` | string (decimal) | `int64: gt: 0` | Which meeting to cancel. |

### CancelMeetingAsAdminResponse

The meeting after cancelling.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `meeting` | [`AdminMeeting`](#adminmeeting) | object |  | The cancelled meeting. |

### GetJdSubmissionLimitRequest

Read request.

_No fields._

### GetJdSubmissionLimitResponse

The limit in force.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `limit` | `int32` | number |  | Postings one member may submit per rolling window. |
| `windowHours` | `int32` | number |  | How long the window is, in hours. |

### SetJdSubmissionLimitRequest

A new limit.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `limit` | `int32` | number | `int32: lte: 100 gte: 0` | Postings one member may submit per rolling window. 0 removes the cap, which on a box that reviews one posting an hour means one member with a script can fill the queue indefinitely. |

### SetJdSubmissionLimitResponse

The limit as stored.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `limit` | `int32` | number |  | Stored limit. |
| `windowHours` | `int32` | number |  | How long the window is, in hours. |

### GetOpsStatusRequest

Empty.

_No fields._

### GetJobDetailRequest

Which job to describe.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `jobId` | `string` | string | `string: min_len: 1 max_len: 64` | The runner id, as GetOpsStatus reports it. |

### GetJobDetailResponse

One job and everything it reported while it ran.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `job` | [`JobRow`](#jobrow) | object |  | The job itself, the same row GetOpsStatus lists. |
| `events` | [`JobEvent`](#jobevent)[] | array of object |  | Every progress report, oldest first, capped by the runner. |
| `truncated` | `bool` | boolean |  | True when the runner dropped older events at its cap, so a reader knows the timeline starts mid-run rather than at the beginning. |

### JobEvent

One progress report, kept with the time it arrived. The gap between
consecutive events is the measurement; the text is only how the job
described what it was doing.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `at` | `Timestamp` | string (RFC 3339, UTC) |  | When the report arrived. |
| `progress` | `int32` | number |  | Percent complete at that moment, 0 when the job does not report it. |
| `summary` | `string` | string |  | What the job said it was doing. |
| `ref` | `string` | string |  | The record this report is about, empty when there is none. Opaque to the runner: the job that reports the event chooses the form. An evaluation writes "eval:<run id>:<golden id>", with golden id 0 meaning the run itself, so the console can open a posting's result from its line in the timeline instead of parsing the summary. |

### GetOpsStatusResponse

What the box is doing.

The reason this exists: the job runner keeps jobs in memory, so a
deploy recreates the api container and any running job dies with it.
That happened twice on 2026-09-24, the second time losing an
evaluation seven postings in. A deploy is safe or unsafe depending on
this answer, and it was not visible anywhere.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `jobs` | [`JobRow`](#jobrow)[] | array of object |  | Jobs the runner still remembers, newest first. Finished jobs are forgotten after a day. |
| `busy` | `bool` | boolean |  | True when any job is running or queued, which is the one thing to check before deploying. |
| `pipeline` | [`PipelineCount`](#pipelinecount)[] | array of object |  | Submissions by pipeline status. |
| `latestEval` | [`EvalRun`](#evalrun) | object |  | The most recent evaluation, running or not. |
| `callsLastHour` | `int32` | number |  | Model calls in the last hour. |
| `callFailuresLastHour` | `int32` | number |  | Of those, how many failed. |
| `avgCallSeconds` | `double` | number |  | Average seconds per call in the last hour. |
| `load1` | `double` | number |  | Host load average over one minute, as the kernel reports it. |
| `load5` | `double` | number |  | Over five minutes. |
| `memTotalMb` | `int32` | number |  | Total host memory in megabytes. |
| `memAvailableMb` | `int32` | number |  | Host memory available in megabytes. |
| `diskFreeGb` | `int32` | number |  | Free disk in gigabytes on the filesystem the api is running from. |
| `diskTotalGb` | `int32` | number |  | Total disk in gigabytes on that filesystem. |
| `warnings` | `string`[] | array of string |  | Anything this snapshot could not read. A section that failed and a section that is genuinely empty look identical otherwise, and on 2026-09-25 that difference hid a broken query behind the words "no submissions" for as long as nobody read the logs. |

### JobRow

One job the runner remembers.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `id` | `string` | string |  | Runner id. |
| `kind` | `string` | string |  | Which kind of work. |
| `status` | `string` | string |  | queued, running, succeeded, failed or cancelled. |
| `progress` | `int32` | number |  | Percent complete, 0 when the job does not report progress. |
| `summary` | `string` | string |  | What it is doing, or what it finished with. |
| `startedAt` | `Timestamp` | string (RFC 3339, UTC) |  | When it started. |
| `finishedAt` | `Timestamp` | string (RFC 3339, UTC) |  | When it ended; unset while running. |

### PipelineCount

How many submissions sit at one pipeline status.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `status` | `string` | string |  | The status. |
| `count` | `int32` | number |  | How many. |
| `oldest` | `Timestamp` | string (RFC 3339, UTC) |  | The oldest one still at this status, for spotting something stuck. |

### GetDecisionTestSettingsRequest

Asks for the decision test's timings.

_No fields._

### GetDecisionTestSettingsResponse

The decision test's timings, with the instrument version they produce.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `memoriseMs` | `int32` | number |  | How long the number to hold is shown, in milliseconds. |
| `questionMs` | `int32` | number |  | Hard limit per question, covering reading, deciding and rating. |
| `recallMs` | `int32` | number |  | Limit on entering the number at the end of a block. |
| `instrumentVersion` | `string` | string |  | Derived from the three above, and stored on every session taken under them. Shown so the owner can see that changing a timing changes the instrument. |
| `sessionsOnThisVersion` | `int32` | number |  | How many sessions have already been recorded under this version. Changing a timing starts a new one, which is the cost of the change. |

### SetDecisionTestSettingsRequest

Changes the decision test's timings.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `memoriseMs` | `int32` | number | `int32: gte: 0` | How long the number to hold is shown. Clamped to 1 to 30 seconds. |
| `questionMs` | `int32` | number | `int32: gte: 0` | Hard limit per question. Clamped to 5 to 120 seconds, because a question nobody can answer in time is not a harder test, it is an unanswerable one. |
| `recallMs` | `int32` | number | `int32: gte: 0` | Limit on entering the number. Clamped to 5 to 120 seconds. |

### SetDecisionTestSettingsResponse

The timings after the change.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `instrumentVersion` | `string` | string |  | The instrument version now in force. |

### ListDecisionTestRunsRequest

Asks for the list of runs.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `includeSynthetic` | `bool` | boolean |  | Include runs driven by an agent rather than taken by a person. Excluded by default, because they are not data. |
| `reviewStatus` | `string` | string | `string: max_len: 24` | Only runs with this review status. Empty returns everything; "unreviewed" returns the queue, which is the common case when the point of opening the page is to work through it. |

### ListDecisionTestRunsResponse

Runs, newest first.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `counts` | [`DecisionTestReviewCounts`](#decisiontestreviewcounts) | object |  | The queue, counted across every real run regardless of the filter, so the page can say how much is left without a second call. |
| `runs` | [`DecisionTestRun`](#decisiontestrun)[] | array of object |  | The runs. |
| `itemPools` | [`DecisionTestItemPool`](#decisiontestitempool)[] | array of object |  | Each category's room to vary. On the list rather than tucked away, because a pool that cannot vary is the one fault here that looks exactly like success: the draw runs, every block is balanced, and every participant sits the same test. |

### DecisionTestRun

One run, summarised for a list.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `sessionKey` | `string` | string |  | Opaque handle, used to open the run. |
| `status` | `string` | string |  | running, completed or abandoned. Abandoned runs are kept, because where people stop measures the fifteen-minute burden. |
| `displayName` | `string` | string |  | Who, where they gave a name. Empty is the normal case. |
| `ageRange` | `string` | string |  | Banded age, education and occupation, each empty where not given. |
| `education` | `string` | string |  | Highest level of education completed. |
| `occupation` | `string` | string |  | Free-text occupation. |
| `gaveEmail` | `bool` | boolean |  | Whether an address was left. Kept alongside `participant_email` because the list surface shows presence without needing the value. |
| `audioMode` | `string` | string |  | sound or visual. |
| `deviceClass` | `string` | string |  | desktop, tablet or phone. |
| `timerVisible` | `bool` | boolean |  | Whether this run showed a per-question countdown. A randomised condition, so it splits the sample and belongs beside audio_mode. |
| `tapCheckPassed` | `bool` | boolean |  | Whether the tap-along check was passed. |
| `baselineRtMs` | `int32` | number |  | Unloaded synchronisation offset from the tap check, in ms. |
| `isRepeat` | `bool` | boolean |  | A second or later run by the same person, flagged not blocked. |
| `isSynthetic` | `bool` | boolean |  | Driven by an agent rather than taken by a person. |
| `instrumentVersion` | `string` | string |  | The timings and item set this run was taken under. Runs on different versions are different instruments and must not be pooled. |
| `itemSetVersion` | `string` | string |  | Which items, in which order. |
| `correct` | `int32` | number |  | Questions answered correctly, of those scored. |
| `answered` | `int32` | number |  | Questions presented. |
| `expired` | `int32` | number |  | Questions that ran out of time, which is its own outcome. |
| `meanConfidence` | `int32` | number |  | Mean confidence across the run, 0 to 100. |
| `durationS` | `int32` | number |  | Seconds from start to finish, zero while still running. |
| `startedAt` | `string` | string |  | When it started, RFC3339. |
| `reviewStatus` | `string` | string |  | Curation (M9). Empty status means nobody has looked at it yet, which is a state rather than a verdict. |
| `reviewReason` | `string` | string |  | Why it was excluded. Only set alongside do_not_use. |
| `reviewNote` | `string` | string |  | The reviewer's note. |
| `reviewedAt` | `string` | string |  | When it was reviewed, RFC3339, empty if it has not been. |
| `blocksExcluded` | `int32` | number |  | How many of its blocks are individually excluded. Non-zero on a run whose own status is not do_not_use is the case this exists for: a spoiled block inside an otherwise good run. |
| `recallStrategy` | `string` | string |  | What the participant said about holding the number: encode or defer. Asked in the debrief, because the two produce different loads during the questions and an uncontrolled variable becomes a recorded one. |
| `baselineRtSdMs` | `int32` | number |  | Variability of the tap-check presses, a cheap read on baseline attention. Sits beside baseline_rt_ms, which the list already had: a slow participant is only interesting against their own unloaded speed, and a jittery one against their own steadiness. |
| `repeatMatchedBy` | `string` | string |  | How a repeat was recognised: account, email or cookie. Descending reliability, and worth knowing which: a cookie match is defeated by a private window, so it is weaker evidence than an account. |
| `attemptNo` | `int32` | number |  | Which sitting this was for this participant, 1 for a first run. Zero means no identity could place the run at all, which is a different statement from "first" and must not be read as one. |
| `attemptNoStrongest` | `int32` | number |  | The same number read from the single most reliable identity that had an answer, rather than from the union of all three. Published beside attempt_no so a reader can see both; they differ when the identities saw different histories. |
| `attemptSource` | `string` | string |  | Which identity produced attempt_no: account, email, cookie, or none. A sequence resting on a cookie is weaker evidence than one resting on an account, and the reviewer decides what that is worth. |
| `attemptSourcesDisagree` | `bool` | boolean |  | The two readings disagree, so the sequence needs a human rather than a default. |
| `priorByAccount` | `int32` | number |  | Deprecated: use prior_sittings, which can express a zero. These three shipped as plain int32 and cannot carry the one distinction they exist for. Under proto3 implicit presence a scalar equal to its default is omitted from the JSON entirely, so a link that existed and saw zero prior sittings arrives indistinguishable from a link that never existed at all. They are kept and still populated, because career.v1 is additive-only and a published field is not edited in place. A reader that uses them gets the lossy answer, which is why the replacement sits beside them rather than quietly reusing a number. |
| `priorByEmail` | `int32` | number |  | Deprecated: use prior_sittings. |
| `priorByCookie` | `int32` | number |  | Deprecated: use prior_sittings. |
| `keyVersion` | `string` | string |  | Which answer key graded this run. Part of the provenance triple with instrument_version and item_set_version. |
| `wantsResults` | `bool` | boolean |  | Whether the participant asked for their results. |
| `finishedAt` | `string` | string |  | When it ended, RFC3339, empty while still running. |
| `reviewedByName` | `string` | string |  | Who signed the current verdict. A curated dataset whose exclusions cannot be attributed has anonymous decisions in it. |
| `priorSittings` | [`DecisionTestPriorSittings`](#decisiontestpriorsittings) | object |  | What each identity could see when the run started, as recorded. A message rather than three scalars, because a message has natural presence: each field can distinguish "this link existed and saw nothing" from "there was no such link", which is the entire reason three observations are stored instead of one derived number. |
| `participantEmail` | `string` | string |  | The participant's email address, or empty when none was given. Admin-only, like every field on this message. Withheld until 2026-10-13, when the owner asked why the console could say an address existed but not what it was. The reason to show it is that he is the data controller: a deletion request, or any question about which run belongs to whom, has no other handle. The privacy notice already tells participants the address is an identifier used to recognise a repeat run and the only way results reach them; it does not promise the owner cannot see it, so showing it here contradicts nothing published. This is a different promise from the answer key, which FR-DT-04 says is never shown to a participant and which the console keeps closed by default. That one protects the instrument; this one is ordinary PII on an authenticated surface. |

### DecisionTestPriorSittings

Prior sittings each identity could see at the moment a run started.

Point-in-time observations, not a conclusion. The sitting number is
derived from them in SQL (dt_attempt_no and friends), so the sequence
can be recomputed under a different rule later without the raw
observations having been thrown away.

Every field is `optional`: absent means there was no such link, and
zero means there was one and it saw no earlier sittings. Collapsing
those two would manufacture a fact about a person.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `byAccount` | `int32` | number |  | _(oneof `_by_account`)_ Prior sittings visible by account at the moment this run started. |
| `byEmail` | `int32` | number |  | _(oneof `_by_email`)_ Prior sittings visible by email address at the moment this started. |
| `byCookie` | `int32` | number |  | _(oneof `_by_cookie`)_ Prior sittings visible by visitor cookie at the moment this started. |

### DecisionTestDrawnItem

One of a run's thirty questions, as drawn.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `position` | `int32` | number |  | Position in the whole test, 1-based. |
| `blockNo` | `int32` | number |  | Which block it falls in. |
| `itemCode` | `string` | string |  | Stable item code. |
| `family` | `string` | string |  | arithmetic, base_rate, conjunction or syllogism. |
| `answered` | `bool` | boolean |  | Whether the participant ever reached it. The reason this list exists separately from the answers: an abandoned run has six answers and says nothing about the twenty-four questions that had already been chosen for it. |
| `fixture` | `bool` | boolean |  | A placeholder from the fixture bank rather than a real item. Always false in production, where fixtures are refused. |

### DecisionTestItemPool

One category's room to vary.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `category` | `string` | string |  | arithmetic, base_rate, conjunction or syllogism. |
| `realItems` | `int32` | number |  | Active scored items in this category, real ones only. |
| `fixtures` | `int32` | number |  | Placeholders, which production never serves. |
| `perTest` | `int32` | number |  | How many a single test consumes. |
| `spare` | `int32` | number |  | real_items minus per_test. Negative means a test cannot be filled. |
| `canVary` | `bool` | boolean |  | Whether there is anything to leave behind. False means every participant is served the same questions however random the selection claims to be, which is the failure that looks exactly like success. |

### GetDecisionTestAnalysisRequest

Asks for the decision test's analysis views.

_No fields._

### GetDecisionTestAnalysisResponse

The three views that answer the research question.

Each is grouped by instrument, because runs taken under different
items or different timings are different instruments and must never
pool into one claim (FR-DT-15).

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `loadCurve` | [`DecisionTestLoadPoint`](#decisiontestloadpoint)[] | array of object |  | Accuracy and confidence by load level. |
| `calibration` | [`DecisionTestCalibrationPoint`](#decisiontestcalibrationpoint)[] | array of object |  | What each confidence band actually achieved. |
| `thresholds` | [`DecisionTestThreshold`](#decisiontestthreshold)[] | array of object |  | Per participant, the lowest load at which they were confidently wrong. |

### DecisionTestLoadPoint

One load level on the curve.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `itemSetVersion` | `string` | string |  | Which items, so two item sets never pool. |
| `instrumentVersion` | `string` | string |  | Which timings, so two instruments never pool. |
| `load` | `string` | string |  | d3, d4, d4_plus1, d4_plus3 or d3_control. |
| `loadRank` | `int32` | number |  | Ordering on the ramp. d3_control ranks 1, the same as d3, because it is d3: block 5 returns to block 1's difficulty. |
| `sessions` | `int32` | number |  | Runs contributing to this point. |
| `sessionsUnreviewed` | `int32` | number |  | Of those, how many nobody has reviewed yet. |
| `sessionsFirstAttempt` | `int32` | number |  | First sittings, and repeats, counted apart. |
| `sessionsRepeat` | `int32` | number |  | Second or later sittings by the same participant. |
| `answers` | `int32` | number |  | Answers behind this point. |
| `accuracyPct` | `int32` | number |  | Correct, as a percentage. |
| `lurePct` | `int32` | number |  | How often the intended wrong answer was taken. |
| `expiryPct` | `int32` | number |  | How often the clock ran out. |
| `meanConfidence` | `int32` | number |  | Mean reported confidence. |
| `gapPct` | `int32` | number |  | Confidence minus accuracy. Positive is more sure than right, which is the finding this instrument exists to measure. |
| `confidentlyWrongPct` | `int32` | number |  | Wrong and reported at or above the confident threshold. |
| `meanBrier` | `double` | number |  | Mean Brier score, 0 is perfect calibration. |
| `families` | `string` | string |  | The item families behind this point, joined with '+'. One family means the point measures the family rather than the load. |

### DecisionTestCalibrationPoint

One confidence band at one load.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `itemSetVersion` | `string` | string |  | Which items. |
| `instrumentVersion` | `string` | string |  | Which timings. |
| `load` | `string` | string |  | The load this band was measured at. |
| `loadRank` | `int32` | number |  | Ordering on the ramp. |
| `confidenceBand` | `int32` | number |  | The band, in tens: 10 is 10 to 19 percent confident. |
| `answers` | `int32` | number |  | Answers in this band. |
| `accuracyPct` | `int32` | number |  | What the band actually achieved. |
| `overclaimPct` | `int32` | number |  | Confidence minus accuracy for this band. Positive is overclaiming. |
| `meanBrier` | `double` | number |  | Mean Brier score for the band. |

### DecisionTestThreshold

One participant's threshold.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `sessionKey` | `string` | string |  | The run, so the console can link to it. |
| `attemptNo` | `int32` | number |  | Which sitting this was. Zero means no identity could place it. |
| `reviewStatus` | `string` | string |  | Curation status, empty where nobody has judged it. |
| `accuracyPct` | `int32` | number |  | Accuracy across the run. |
| `gapPct` | `int32` | number |  | Confidence minus accuracy across the run. |
| `fatigueDeltaPct` | `int32` | number |  | Block 5 against block 1, which are the same difficulty. Negative means accuracy fell by the end. |
| `luredAtRank` | `int32` | number |  | The lowest rank on the ramp at which they were confidently lured. Zero means it never happened. |
| `luredAtLoad` | `string` | string |  | That rank's load, as a name. |
| `luredInControl` | `bool` | boolean |  | Whether it happened in block 5, the fatigue control. That is a different claim from being lured on the hardest block. |
| `confidentlyWrong` | `int32` | number |  | How many answers in the run were wrong and confident. |

### ExportDecisionTestRunRequest

Asks for one run as downloadable files.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `sessionKey` | `string` | string | `string: max_len: 64` | Which run, from the list. |
| `includeKey` | `bool` | boolean |  | Add the prompt, the chosen option and the correct option to the answers file. Off by default, matching the collapsed section on the run page. An answer key that escapes contaminates a standardized instrument permanently, and a file is easier to forward than a screen. The whole-dataset export never carries these at all (FR-DT-16); this is one run, downloaded deliberately. |

### ExportDecisionTestRunResponse

One run as two CSV files.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `filenameStem` | `string` | string |  | Base filename, without an extension or a suffix. |
| `blocksCsv` | `string` | string |  | The by-block table, one row per block, with the session context on every row so the file stands alone. |
| `answersCsv` | `string` | string |  | The every-answer table, one row per answer, same context. |
| `blockRows` | `int32` | number |  | Rows in the blocks file, excluding its header. |
| `answerRows` | `int32` | number |  | Rows in the answers file, excluding its header. |

### GetDecisionTestRunRequest

Asks for one run in full.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `sessionKey` | `string` | string | `string: max_len: 64` | From the list. |

### GetDecisionTestRunResponse

One run in full.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `run` | [`DecisionTestRun`](#decisiontestrun) | object |  | The run's summary. |
| `blocks` | [`DecisionTestBlock`](#decisiontestblock)[] | array of object |  | One row per block, in running order. |
| `answers` | [`DecisionTestAnswer`](#decisiontestanswer)[] | array of object |  | Every answer, in presentation order. |
| `reviewHistory` | [`DecisionTestReviewEvent`](#decisiontestreviewevent)[] | array of object |  | Every judgement ever recorded for this run, oldest first. |
| `drawnItems` | [`DecisionTestDrawnItem`](#decisiontestdrawnitem)[] | array of object |  | The thirty questions this run was drawn, in order, including any it never reached. |
| `report` | [`DecisionTestReport`](#decisiontestreport) | object |  | The run's results report: whether one exists, what it told the participant, and whether it was sent. |

### DecisionTestReport

The state of one run's results report.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `state` | `string` | string |  | `none` before a report exists, `ready` when both PDFs are stored, `failed` when the last attempt to build one did not finish. |
| `version` | `int32` | number |  | Which build this is. 1 is the one made when the run finished; each rebuild adds one. |
| `generatedAt` | `string` | string |  | When this version was built, RFC 3339. Empty when there is none. |
| `compared` | `bool` | boolean |  | Whether the report ranks the participant against other first-time participants. |
| `noRankingReason` | `string` | string |  | Why it does not, when it does not: `small_group`, `repeat`, `unplaced` or `synthetic`. |
| `others` | `int32` | number |  | How many other first-time participants the run could be compared with when the report was built. |
| `score` | `int32` | number |  | Questions answered correctly. |
| `total` | `int32` | number |  | Questions asked. |
| `rank` | `int32` | number |  | Place in the comparison group, counting from 1. Zero when the report carries no ranking. |
| `groupSize` | `int32` | number |  | Size of the comparison group, the participant included. |
| `percentile` | `double` | number |  | Percentile rank of the score in that group, 0 to 100. |
| `participantPages` | `int32` | number |  | Pages in the participant's copy. |
| `ownerPages` | `int32` | number |  | Pages in the owner's copy. |
| `template` | `string` | string |  | Which wording and layout the report was written under. |
| `error` | `string` | string |  | What went wrong, when the state is `failed`. |
| `emailedAt` | `string` | string |  | When the report was last emailed to the participant, RFC 3339. Empty when it never was. |
| `emailedBy` | `string` | string |  | Who sent it: `system` for the automatic send when the run finished, otherwise the admin's name. |
| `canSend` | `bool` | boolean |  | Whether it can be sent: the participant asked for results and left an address. |
| `participantFilename` | `string` | string |  | The filename the participant's copy downloads and is attached as. |
| `ownerFilename` | `string` | string |  | The filename the owner's copy downloads as. |
| `engine` | `string` | string |  | The renderer that drew it. |

### DownloadDecisionTestReportRequest

Asks for one copy of a run's report.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `sessionKey` | `string` | string | `string: max_len: 64` | Which run, from the list. |
| `copy` | [`DecisionTestReportCopy`](#decisiontestreportcopy) | string (enum name) |  | Which copy. |

### DownloadDecisionTestReportResponse

One copy of a report.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `filename` | `string` | string |  | The filename to save it under. |
| `pdf` | `bytes` | string (base64) |  | The PDF. |
| `version` | `int32` | number |  | Which build of the report this is. |

### GenerateDecisionTestReportRequest

Asks for a run's report to be built again.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `sessionKey` | `string` | string | `string: max_len: 64` | Which run, from the list. |

### GenerateDecisionTestReportResponse

The report as it now stands.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `report` | [`DecisionTestReport`](#decisiontestreport) | object |  | The new version, or the failure. |

### SendDecisionTestReportRequest

Asks for a run's report to be emailed to its participant.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `sessionKey` | `string` | string | `string: max_len: 64` | Which run, from the list. |

### SendDecisionTestReportResponse

The report after the send.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `report` | [`DecisionTestReport`](#decisiontestreport) | object |  | The report, with the send recorded on it. |

### ExportDecisionTestDataRequest

Asks for the dataset as CSV.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `includeSynthetic` | `bool` | boolean |  | Include runs driven by an agent rather than a person. Off by default: a synthetic run is useful for checking the instrument and ruinous if it is averaged into a claim about people, so including it has to be asked for. |
| `includeExcluded` | `bool` | boolean |  | Include runs and blocks the owner marked do_not_use. Off by default, because curation that does not reach the export is decoration: the export is the thing that leaves for analysis, and shipping a run marked unusable is worse than not curating at all, since the mark creates a belief the data has been cleaned. |

### ReviewDecisionTestRunRequest

Records a curation judgement.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `sessionKey` | `string` | string | `string: max_len: 64` | Which run. |
| `blockNo` | `int32` | number | `int32: lte: 5 gte: 0` | 0 judges the whole run; 1 to 5 judges one block, so a single spoiled block does not cost the other four. |
| `status` | `string` | string | `string: max_len: 24` | good, incomplete, hold or do_not_use. Empty clears a run's review back to unreviewed, and for a block removes the judgement altogether, since a block has no stored unreviewed state. |
| `reason` | `string` | string | `string: max_len: 32` | instrument_fault, participant_reported, duplicate or other, and only alongside do_not_use. The first two are the split that earns this field: one is a bug to go and repair, the other is nothing to fix and simply costs a data point. |
| `note` | `string` | string | `string: max_len: 2000` | Free text, for what the participant said or what was observed. |

### ReviewDecisionTestRunResponse

The run as it now reads.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `run` | [`DecisionTestRun`](#decisiontestrun) | object |  | The updated summary, so the caller does not have to refetch to render the new state. |

### ExportDecisionTestDataResponse

The dataset.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `csv` | `string` | string |  | The whole file, RFC 4180, header row first. Thirty rows per completed run, so this stays small enough to hand over in one response for as long as the volunteer count is realistic. |
| `filename` | `string` | string |  | Suggested filename, carrying the date so two exports do not overwrite each other in a downloads folder. |
| `rows` | `int32` | number |  | Rows in the body, not counting the header. |
| `sessions` | `int32` | number |  | Runs those rows came from. |

### DecisionTestReviewCounts

How many real runs sit in each curation state.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `total` | `int32` | number |  | Every real run. Synthetic runs are excluded throughout: they await nobody's judgement and counting them would invent work. |
| `unreviewed` | `int32` | number |  | Nobody has looked at it yet. |
| `good` | `int32` | number |  | Judged usable. |
| `incomplete` | `int32` | number |  | Did not finish, and not thereby excluded: whether an interrupted run is usable is judged per run. |
| `hold` | `int32` | number |  | Something is odd and the reviewer has not decided. |
| `doNotUse` | `int32` | number |  | Excluded from every view that makes a claim about people, and from the export by default. Never deleted. |

### DecisionTestBlock

One block of a run.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `blockNo` | `int32` | number |  | 1 to 5. |
| `load` | `string` | string |  | d3, d4, d4_plus1, d4_plus3 or d3_control. |
| `correct` | `int32` | number |  | Correct answers in this block. |
| `total` | `int32` | number |  | Questions in this block. |
| `lure` | `int32` | number |  | Intuitive wrong answers chosen. |
| `expired` | `int32` | number |  | Questions that ran out of time. |
| `meanConfidence` | `int32` | number |  | Mean confidence in this block, 0 to 100. |
| `meanLatencyMs` | `int32` | number |  | Mean time to answer, in milliseconds. |
| `presentedDigits` | `string` | string |  | The number that was shown. |
| `expectedDigits` | `string` | string |  | What a correct response was, after any transformation. |
| `responseDigits` | `string` | string |  | What came back. |
| `recallOutcome` | `string` | string |  | exact, untransformed, wrong_digits, partial or expired. untransformed means the number survived and the operation did not. |
| `memoryFailurePct` | `int32` | number |  | How much of the number was lost, 0 to 100. Zero is a number held intact, 100 one lost entirely. Scored against whichever of the presented or expected number the response is closer to, so an untransformed answer reads as perfect retention rather than as total loss. Negative where the recall expired and nothing was attempted, which is not a memory failure of any size. |
| `reviewStatus` | `string` | string |  | Curation for this block alone, so one spoiled block costs six answers rather than thirty. Empty means nobody has judged it. |
| `reviewNote` | `string` | string |  | The note attached to this block's judgement. |
| `digitsCorrect` | `int32` | number |  | Digit positions matching the expected number, after any transformation the block required. |
| `digitsHeld` | `int32` | number |  | Digit positions that survived, scored against whichever of the presented or the expected number the response is closer to. This is what memory_failure_pct is derived from, and why an untransformed answer reads as full retention: the number was held and only the operation failed. Not the length of the number. |
| `recallLatencyMs` | `int32` | number |  | How long the participant took to give the number back, in ms. |
| `meanLatencyVsBaseline` | `double` | number |  | Mean latency for this block in units of the tap-check offset, from v_dt_blocks. Where the ratio earns its place: the load effect is the research question, and comparing block 1 with block 4 across participants needs each person's answers on their own scale. |

### DecisionTestAnswer

One answer.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `position` | `int32` | number |  | Position in the whole test, 1-based. |
| `blockNo` | `int32` | number |  | Which block it belonged to. |
| `itemCode` | `string` | string |  | Stable item code, e.g. A1 or D4. |
| `itemFamily` | `string` | string |  | arithmetic, base_rate, conjunction or syllogism. |
| `outcome` | `string` | string |  | correct, lure, other or expired. |
| `confidence` | `int32` | number |  | The participant's own rating, 0 to 100, or -1 when they never gave one. Zero is a real rating and must not stand in for its absence: the clock can run out while the participant is still on the rating step, and that answer has an outcome but no confidence. |
| `latencyMs` | `int32` | number |  | Time to answer, in milliseconds. |
| `prompt` | `string` | string |  | The question as it was put. |
| `chosenText` | `string` | string |  | The option the participant chose, as text. Empty on an expiry, where nothing was chosen at all. |
| `correctText` | `string` | string |  | The option that was correct, as text. Admin-only and deliberately so. This is never served to a participant and never leaves in the CSV export, whose view carries no chosen_index and no prompt precisely so the answer key cannot be reconstructed from it (FR-DT-16). The owner built the instrument and cannot judge whether a run is usable without seeing what was actually picked. |
| `chosenIndex` | `int32` | number |  | Zero-based index of the chosen option, -1 where it expired. |
| `positionInBlock` | `int32` | number |  | Position within its own block, 1-based. |
| `itemVersion` | `int32` | number |  | Which revision of the item was served. |
| `isLure` | `bool` | boolean |  | The intuitive wrong answer was taken. |
| `confidentlyWrong` | `bool` | boolean |  | Wrong, and reported at or above the confident threshold. This is the research question in one field. |
| `confidentlyLured` | `bool` | boolean |  | Took the lure and was confident about it. |
| `latencyVsBaseline` | `double` | number |  | Time to answer against this participant's own unloaded baseline, as a ratio. 1.0 is baseline speed. |
| `brier` | `double` | number |  | Brier score for this answer, 0 is perfect calibration and 1 is maximally wrong. Negative where it could not be scored. |

### DecisionTestReviewEvent

One entry in a run's curation history.

Every judgement is appended, including a clearing, so an exclusion
can always be explained. Written since migration 00056 and readable
only through the SQL console until now.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `blockNo` | `int32` | number |  | 0 for a verdict on the whole run, 1 to 5 for one block. |
| `status` | `string` | string |  | The status recorded, or "cleared" where a block judgement was removed. |
| `reason` | `string` | string |  | Why, where one was given. |
| `note` | `string` | string |  | The reviewer's note at the time. |
| `reviewedBy` | `string` | string |  | Who recorded it. |
| `createdAt` | `string` | string |  | When, RFC3339. |

### SetMemberPilotApprovedRequest

Request to set or clear a member's pilot flag.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `memberId` | `string` | string | `string: min_len: 1 max_len: 64` | Member ID. |
| `approved` | `bool` | boolean |  | True opens the pilot area to the member; false closes it. |
| `reason` | `string` | string | `string: max_len: 1000` | Reason, recorded in the audit log. |

### SetMemberPilotApprovedResponse

The member after the change.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `member` | [`MemberRecord`](#memberrecord) | object |  | The member record, with pilot_approved as it now stands. |

### AgentPassword

One agent one-time password, without its hash.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `id` | `string` | string |  | Row id, string over the wire. |
| `createdAt` | `Timestamp` | string (RFC 3339, UTC) |  | When the owner created it. |
| `expiresAt` | `Timestamp` | string (RFC 3339, UTC) |  | Fifteen minutes after creation; refused after this. |
| `usedAt` | `Timestamp` | string (RFC 3339, UTC) |  | When it was used to sign in; unset while unused. |
| `revokedAt` | `Timestamp` | string (RFC 3339, UTC) |  | When an admin revoked it, or when a newer password replaced it. |
| `createdBy` | `string` | string |  | Admin user id that created it. |
| `reason` | `string` | string |  | The owner's note on why this agent session was allowed. |
| `state` | `string` | string |  | live, used, expired or revoked, computed server-side at read time. |
| `sessionLive` | `bool` | boolean |  | Whether the session this password minted is still live. |

### CreateAgentPasswordRequest

Request to create a one-time agent password.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `reason` | `string` | string | `string: max_len: 1000` | Why an agent is being let in; kept with the row and in the audit log. |

### CreateAgentPasswordResponse

The created password. `plaintext` appears here and nowhere else.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `password` | [`AgentPassword`](#agentpassword) | object |  | The row as stored, minus the hash. |
| `plaintext` | `string` | string |  | The password itself, to be shown once. Not stored; not logged. |
| `username` | `string` | string |  | The fixed username the agent signs in with. |

### ListAgentPasswordsRequest

Request to list agent passwords; takes no filters.

_No fields._

### ListAgentPasswordsResponse

Recent agent passwords, newest first, with the live session count.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `passwords` | [`AgentPassword`](#agentpassword)[] | array of object |  | Up to the last 50 passwords. |
| `liveSessions` | `int32` | number |  | Live sessions on the agent account right now. |
| `username` | `string` | string |  | The fixed username the agent signs in with. |

### RevokeAgentPasswordRequest

Request to revoke a live agent password.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `id` | `string` | string | `string: min_len: 1 max_len: 64` | Row id of the password. |
| `reason` | `string` | string | `string: max_len: 1000` | Reason, recorded in the audit log. |

### RevokeAgentPasswordResponse

The password after revocation.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `password` | [`AgentPassword`](#agentpassword) | object |  | The row as it now stands. |

### RevokeAgentSessionsRequest

Request to end every live agent session.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `reason` | `string` | string | `string: max_len: 1000` | Reason, recorded in the audit log. |

### RevokeAgentSessionsResponse

How many sessions were ended.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `revoked` | `int32` | number |  | Sessions revoked by this call. |

### ServiceToken

One service token, without its secret or the secret's hash.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `id` | `string` | string |  | The public id: the middle part of `cst_<id>_<secret>`. It is what the audit log and the request log name a token by. |
| `name` | `string` | string |  | The owner's name for it, for example `claude-cloud`. |
| `scopes` | `string`[] | array of string |  | The scopes it holds, from the closed vocabulary. |
| `state` | `string` | string |  | live, expired or revoked, computed server-side at read time. |
| `createdAt` | `Timestamp` | string (RFC 3339, UTC) |  | When the owner created it. |
| `createdBy` | `string` | string |  | Display name of the admin who created it; empty if that account is gone. |
| `createReason` | `string` | string |  | Why it was created, in the owner's words. |
| `expiresAt` | `Timestamp` | string (RFC 3339, UTC) |  | When it stops working. |
| `lastUsedAt` | `Timestamp` | string (RFC 3339, UTC) |  | When it last made a call; unset if it never has. |
| `useCount` | `int32` | number |  | Calls it has made that carried a valid token. |
| `revokedAt` | `Timestamp` | string (RFC 3339, UTC) |  | When it was revoked; unset if it has not been. |
| `revokedBy` | `string` | string |  | Display name of the admin who revoked it. |
| `revokeReason` | `string` | string |  | Why it was revoked. |
| `daysToExpiry` | `int32` | number |  | Whole days until it expires; 0 once it has, or once it is revoked. |

### CreateServiceTokenRequest

Request to create a service token.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `name` | `string` | string | `string: min_len: 1 max_len: 80` | A name to know it by, for example `claude-cloud`. Two live tokens may share a name, which is how one is rotated. |
| `scopes` | `string`[] | array of string | `repeated: min_items: 1 max_items: 8 items: string: max_len: 64` | The scopes to grant. A token reads rows or summaries only. For rows, `pmw.read.curated`, and with it `pmw.read.usable` and `pmw.read.test`, each an explicit choice of more rows, and `pmw.read.company`, of the columns that name a respondent's company. For summaries only, `pmw.read.aggregate` and nothing else. |
| `expiresInDays` | `int32` | number | `int32: in: 0 in: 30 in: 90 in: 365` | Days until it expires: 30, 90 or 365. 0 means 90. |
| `reason` | `string` | string | `string: max_len: 1000` | Why the token is being made; kept with the row and in the audit log. |

### CreateServiceTokenResponse

The created token. `plaintext` appears here and nowhere else.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `token` | [`ServiceToken`](#servicetoken) | object |  | The row as stored, without the secret. |
| `plaintext` | `string` | string |  | The whole token, `cst_<id>_<secret>`, to be shown once. Not stored; not logged. |

### ListServiceTokensRequest

Request to list service tokens; takes no filters.

_No fields._

### ListServiceTokensResponse

Every service token, newest first.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `tokens` | [`ServiceToken`](#servicetoken)[] | array of object |  | The tokens. |
| `apiEnabled` | `bool` | boolean |  | Whether the PM data API answers on this server (PMD_API_ENABLED). When false every token is refused with `unavailable`. |

### RevokeServiceTokenRequest

Request to revoke a service token.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `tokenId` | `string` | string | `string: min_len: 1 max_len: 64` | The token's public id. |
| `reason` | `string` | string | `string: max_len: 1000` | Reason, kept with the row and in the audit log. |

### RevokeServiceTokenResponse

The token after revocation.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `token` | [`ServiceToken`](#servicetoken) | object |  | The row as it now stands. |

### GetServiceTokenUsageRequest

Request for one token's recent calls.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `tokenId` | `string` | string | `string: min_len: 1 max_len: 64` | The token's public id. |

### GetServiceTokenUsageResponse

One token's recent calls.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `token` | [`ServiceToken`](#servicetoken) | object |  | The token. |
| `entries` | [`AuditEntry`](#auditentry)[] | array of object |  | Its last hundred audit rows, newest first: every call it made that carried a valid token, refused or not. |

### DeleteMemberRequest

Which account to delete.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `memberId` | `string` | string | `string: min_len: 1 max_len: 64` | Member ID. |
| `reason` | `string` | string | `string: max_len: 1000` | Reason, recorded in the audit log. |

### DeleteMemberResponse

What was deleted.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `email` | `string` | string |  | The address the account had, so the page can say whose it was. |

### RegisterRequest

Registration form.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `name` | `string` | string | `string: min_len: 1 max_len: 120` | Display name. |
| `email` | `string` | string | `string: max_len: 254 email: true` | Email address; becomes the sign-in identifier. |
| `password` | `string` | string | `string: min_len: 12 max_len: 256` | Password: at least 12 characters, no composition rules; rejected if it appears in a breached-password list. |
| `organization` | `string` | string | `string: max_len: 200` | Organization, optional. |
| `statedRole` | `string` | string | `string: max_len: 120` | Stated role or title, optional. |
| `consentVersion` | `string` | string | `string: min_len: 1 max_len: 32` | Version identifier of the consent text shown; must match the current version served on the registration page. |
| `consentAccepted` | `bool` | boolean | `bool: const: true` | Explicit acknowledgement that activity and assistant conversations are stored and visible to the owner. Must be true. |
| `turnstileToken` | `string` | string | `string: min_len: 1 max_len: 2048` | Cloudflare Turnstile response token from the registration page. Verified server-side against Cloudflare's siteverify endpoint (FR-AUTH-09); a token Cloudflare rejects fails the request with `invalid_argument`. A siteverify call that cannot be completed admits the request and logs, so an outage at Cloudflare does not close registration; see services/api/internal/turnstile. |

### RegisterResponse

Always the same body; see Register.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `message` | `string` | string |  | Fixed text for display: "Check your email for a verification link." |

### VerifyRequest

Verification by link token or by code.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `token` | `string` | string | `string: min_len: 16 max_len: 256` | _(oneof `credential`)_ Single-use token from the emailed link. |
| `code` | `string` | string | `string: pattern: "^[0-9]{6$"` | _(oneof `credential`)_ Six-digit code from the email; requires `email`. |
| `email` | `string` | string | `string: max_len: 254` | Email address the code was sent to; required with `code`, ignored with `token`. |

### VerifyResponse

Verification result; the session cookie is set on this response.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `me` | [`Me`](#me) | object |  | The now-active member. |
| `questionnairePending` | `bool` | boolean |  | True when the first-visit questionnaire has not been completed; the client should route to `/me/interests`. |

### ResendVerificationRequest

Resend request.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `email` | `string` | string | `string: max_len: 254 email: true` | Email address of the unverified account. |

### ResendVerificationResponse

Always the same body.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `message` | `string` | string |  | Fixed text for display. |

### LoginRequest

Sign-in form.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `email` | `string` | string | `string: min_len: 3 max_len: 254` | Email address, or the agent account's fixed username (FR-AUTH-20), which is not an email address. The rule below therefore bounds the length only; the handler validates the shape for each path. |
| `password` | `string` | string | `string: min_len: 1 max_len: 256` | Password. |
| `turnstileToken` | `string` | string | `string: max_len: 2048` | Cloudflare Turnstile response token from the sign-in page. Verified server-side on every sign-in (FR-AUTH-09). Login is the credential-stuffing target, and the rate limiter that guarded it alone is per-(IP, email) and in-process, so a botnet spreading attempts across addresses was bounded only by how many addresses it had. This comment has been wrong twice and the history is worth keeping. It first described a step-up challenge ("required after repeated failures... the server responds failed_precondition with reason turnstile_required") that was never built. On 2026-10-12 it was corrected to say the field was unread, which was true that morning. It is read now. A step-up would still be the gentler design, asking only after a few failures rather than on every sign-in; it is not what shipped, and that is a trade of member friction against a simpler control, not an oversight. |

### LoginResponse

Sign-in result; the session cookie is set on this response.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `me` | [`Me`](#me) | object |  | The signed-in member, always active. The old comment said `status` may be UNVERIFIED here and that "such a session can only call verification methods". It cannot be: Login refuses an unverified account with `failed_precondition` and never reaches this response, so no session is ever minted in that state. |
| `mfaRequired` | `bool` | boolean |  | Always false. It was meant to be true for an admin session awaiting MfaVerify, and nothing ever set it: the handler assigns `false` with a note deferring it to a task that was not done. The owner decided on 2026-10-09 not to build a second factor, so it stays false. Retained because career.v1 is additive-only and clients may read it. |
| `questionnairePending` | `bool` | boolean |  | True when the first-visit questionnaire has not been completed. |

### LogoutRequest

Empty.

_No fields._

### LogoutResponse

Empty.

_No fields._

### LogoutAllRequest

Empty.

_No fields._

### LogoutAllResponse

Number of sessions revoked.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `revoked` | `int32` | number |  | Sessions revoked, including the current one. |

### ForgotPasswordRequest

Password-reset request.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `email` | `string` | string | `string: max_len: 254 email: true` | Email address of the account. |

### ForgotPasswordResponse

Always the same body.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `message` | `string` | string |  | Fixed text for display. |

### ResetPasswordRequest

Password-reset completion.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `token` | `string` | string | `string: max_len: 256` | Deprecated 2026-11-08: the reset email no longer carries a link, so nothing sends this. Kept for wire compatibility; the server ignores it and requires email and code instead. |
| `newPassword` | `string` | string | `string: min_len: 12 max_len: 256` | New password, same rules as registration. |
| `email` | `string` | string | `string: max_len: 254 email: true` | Email address of the account the code was sent to. |
| `code` | `string` | string | `string: max_len: 5 pattern: "^[0-9]{5$"` | The 5-digit code from the reset email. Fifteen minutes from the send; five wrong attempts burn it. |

### ResetPasswordResponse

Reset result; the session cookie is set on this response.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `me` | [`Me`](#me) | object |  | The signed-in member. |

### ChangePasswordRequest

Password change for a signed-in member.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `currentPassword` | `string` | string | `string: min_len: 1 max_len: 256` | Current password. |
| `newPassword` | `string` | string | `string: min_len: 12 max_len: 256` | New password, same rules as registration. |

### ChangePasswordResponse

Number of other sessions revoked.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `revoked` | `int32` | number |  | Other sessions revoked. |

### ChangeEmailRequest

Email change for a signed-in member.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `newEmail` | `string` | string | `string: max_len: 254 email: true` | New email address; a verification email is sent there. |
| `currentPassword` | `string` | string | `string: max_len: 256` | Current password; required unless the account is social-only. |

### ChangeEmailResponse

Always the same body.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `message` | `string` | string |  | Fixed text for display. |

### MfaEnrollRequest

Empty.

_No fields._

### MfaEnrollResponse

TOTP enrolment material. Shown once; the secret is not retrievable later.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `otpauthUri` | `string` | string |  | otpauth:// URI for authenticator apps. |
| `secretBase32` | `string` | string |  | The same secret in Base32 for manual entry. |
| `recoveryCodes` | `string`[] | array of string |  | One-time recovery codes. |

### MfaVerifyRequest

TOTP verification.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `code` | `string` | string | `string: min_len: 6 max_len: 32` | Six-digit TOTP code or a recovery code. |

### MfaVerifyResponse

Verification result.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `me` | [`Me`](#me) | object |  | The admin member with `mfa_enrolled` true. |
| `recoveryCodesRemaining` | `int32` | number |  | Recovery codes remaining, when a recovery code was used. |

### ListContentRequest

List filters.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `type` | [`ContentType`](#contenttype) | string (enum name) | `enum: defined_only: true` | Restrict to one content type; unspecified returns all types. |
| `trackIds` | `string`[] | array of string | `repeated: max_items: 8 items: string: max_len: 64 pattern: "^[a-z0-9-]+$"` | Restrict to items with a non-zero weight on any of these tracks. |
| `tags` | `string`[] | array of string | `repeated: max_items: 8 items: string: max_len: 64` | Restrict to items carrying all of these tags. |
| `order` | [`ListContentRequest.Order`](#listcontentrequestorder) | string (enum name) | `enum: defined_only: true` | Ordering; DEFAULT follows the member's tailoring setting. |
| `page` | [`PageRequest`](#pagerequest) | object |  | Pagination. |

### ListContentResponse

List page.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `items` | [`ContentSummary`](#contentsummary)[] | array of object |  | Items in the requested order. |
| `page` | [`PageResponse`](#pageresponse) | object |  | Pagination. |
| `tailored` | `bool` | boolean |  | True when the order was tailored to the member's tracks. |

### GetContentRequest

Detail request by slug or ID.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `slug` | `string` | string | `string: min_len: 1 max_len: 128` | _(oneof `key`)_ URL slug, e.g. `mdemg`. |
| `id` | `string` | string | `string: min_len: 1 max_len: 128` | _(oneof `key`)_ Content ID, e.g. `prj-mdemg`. |

### Accomplishment

A quantified accomplishment within a role.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `text` | `string` | string |  | Headline statement. |
| `metric` | `string` | string |  | The number or result, e.g. "45% fewer equipment failures". |
| `detail` | `string` | string |  | Optional situation / action / result detail (Markdown). |
| `tracks` | [`TrackWeight`](#trackweight)[] | array of object |  | Track weights for this accomplishment. |

### RoleDetail

Role-specific detail.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `organization` | `string` | string |  | Employer. |
| `location` | `string` | string |  | Location. |
| `start` | `Timestamp` | string (RFC 3339, UTC) |  | Start date. |
| `end` | `Timestamp` | string (RFC 3339, UTC) |  | End date; unset means present. |
| `accomplishments` | [`Accomplishment`](#accomplishment)[] | array of object |  | Accomplishments in display order. |
| `technologies` | `string`[] | array of string |  | Technologies and systems. |

### GithubMeta

Live repository metadata cached from GitHub.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `stars` | `int32` | number |  | Star count. |
| `language` | `string` | string |  | Primary language. |
| `pushedAt` | `Timestamp` | string (RFC 3339, UTC) |  | Last push. |
| `fetchedAt` | `Timestamp` | string (RFC 3339, UTC) |  | When the cache was refreshed. |

### ProjectDetail

Project-specific detail.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `role` | `string` | string |  | The owner's role on the project. |
| `status` | [`ProjectDetail.Status`](#projectdetailstatus) | string (enum name) |  | Lifecycle status. |
| `repoUrl` | `string` | string |  | Repository URL, when public. |
| `stack` | `string`[] | array of string |  | Technology stack. |
| `problem` | `string` | string |  | Problem statement (Markdown). |
| `approach` | `string` | string |  | Approach (Markdown). |
| `outcomes` | `string`[] | array of string |  | Outcomes. |
| `diagramMermaid` | `string` | string |  | Architecture diagram as Mermaid source, when available. |
| `github` | [`GithubMeta`](#githubmeta) | object |  | GitHub metadata, when the repository is public and the cache is warm. |

### ArticleDetail

Article-specific detail.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `venue` | `string` | string |  | Where it was published, e.g. "LinkedIn". |
| `canonicalUrl` | `string` | string |  | Canonical URL at the venue, when any. |
| `series` | `string` | string |  | Series name, when part of one. |
| `seriesOrder` | `int32` | number |  | Position within the series (1-based). |
| `readingTimeMinutes` | `int32` | number |  | Estimated reading time in minutes. |
| `hosted` | `bool` | boolean |  | True when the full text is hosted on this site (`body` is populated). |

### PresentationDetail

Presentation-specific detail.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `event` | `string` | string |  | Event or venue. |
| `abstract` | `string` | string |  | Abstract (Markdown). |
| `slidesCount` | `int32` | number |  | Number of slides or pages. |
| `fileUrl` | `string` | string |  | Short-lived signed URL of the PDF for the in-page viewer. |
| `fileUrlExpiresAt` | `Timestamp` | string (RFC 3339, UTC) |  | Expiry of `file_url`. |

### CredentialDetail

Credential-specific detail.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `kind` | [`CredentialDetail.Kind`](#credentialdetailkind) | string (enum name) |  | Kind of credential. |
| `issuer` | `string` | string |  | Issuing organization. |
| `date` | `Timestamp` | string (RFC 3339, UTC) |  | Date awarded or completed. |

### ImageVariant

A responsive image rendition.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `url` | `string` | string |  | URL of the rendition. |
| `width` | `int32` | number |  | Width in pixels. |
| `height` | `int32` | number |  | Height in pixels. |
| `mimeType` | `string` | string |  | MIME type, e.g. `image/avif`. |

### PhotoDetail

Photo-specific detail. EXIF is stripped at build time; originals are never served.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `variants` | [`ImageVariant`](#imagevariant)[] | array of object |  | Renditions from small to large. |
| `caption` | `string` | string |  | Caption. |
| `context` | `string` | string |  | Context: where and what is happening. |
| `taken` | `Timestamp` | string (RFC 3339, UTC) |  | When the photo was taken (month precision is typical). |
| `alt` | `string` | string |  | Alt text for accessibility. |

### ResumeDetail

Résumé-specific detail. Download goes through DownloadService.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `variant` | `string` | string |  | Variant identifier (DownloadItem.variant). |
| `version` | `string` | string |  | Version label. |

### QaDetail

Q&A-specific detail.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `question` | `string` | string |  | The question. |
| `answer` | `string` | string |  | The owner's answer (Markdown). |

### Asset

A file attached to an item (diagram, image, PDF).

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `kind` | `string` | string |  | Kind of asset, e.g. `diagram`, `image`, `pdf`. |
| `url` | `string` | string |  | URL (signed when the asset lives in object storage). |
| `alt` | `string` | string |  | Alt text or caption. |

### ContentItem

A content item in full.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `summary` | [`ContentSummary`](#contentsummary) | object |  | Summary fields. |
| `body` | `string` | string |  | Body as Markdown/MDX (empty for items without a body, such as photos). |
| `related` | [`ContentSummary`](#contentsummary)[] | array of object |  | Related items. |
| `assets` | [`Asset`](#asset)[] | array of object |  | Attached assets. |
| `role` | [`RoleDetail`](#roledetail) | object |  | _(oneof `detail`)_ Present when `summary.type` is ROLE. |
| `project` | [`ProjectDetail`](#projectdetail) | object |  | _(oneof `detail`)_ Present when `summary.type` is PROJECT. |
| `article` | [`ArticleDetail`](#articledetail) | object |  | _(oneof `detail`)_ Present when `summary.type` is ARTICLE. |
| `presentation` | [`PresentationDetail`](#presentationdetail) | object |  | _(oneof `detail`)_ Present when `summary.type` is PRESENTATION. |
| `credential` | [`CredentialDetail`](#credentialdetail) | object |  | _(oneof `detail`)_ Present when `summary.type` is CREDENTIAL. |
| `photo` | [`PhotoDetail`](#photodetail) | object |  | _(oneof `detail`)_ Present when `summary.type` is PHOTO. |
| `resume` | [`ResumeDetail`](#resumedetail) | object |  | _(oneof `detail`)_ Present when `summary.type` is RESUME. |
| `qa` | [`QaDetail`](#qadetail) | object |  | _(oneof `detail`)_ Present when `summary.type` is QA. |

### GetContentResponse

Detail response.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `item` | [`ContentItem`](#contentitem) | object |  | The item. |

### WhatsNewRequest

What's-new request.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `since` | `Timestamp` | string (RFC 3339, UTC) |  | Return items changed after this time; unset uses the member's previous visit, or 90 days ago on a first visit. |
| `limit` | `int32` | number | `int32: lte: 50 gte: 0` | Maximum items, 1–50; zero selects 20. |

### WhatsNewResponse

What's-new response.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `items` | [`ContentSummary`](#contentsummary)[] | array of object |  | Items, newest change first. |
| `since` | `Timestamp` | string (RFC 3339, UTC) |  | The effective `since` used. |

### ListTracksRequest

Empty.

_No fields._

### ListTracksResponse

The track taxonomy.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `tracks` | [`Track`](#track)[] | array of object |  | Tracks in display order. |

### GetSkillsRequest

Empty.

_No fields._

### Skill

One skill with evidence.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `id` | `string` | string |  | Skill ID. |
| `name` | `string` | string |  | Name. |
| `level` | `int32` | number |  | Depth on a 1–5 scale. |
| `years` | `int32` | number |  | Years of experience. |
| `evidence` | [`ContentSummary`](#contentsummary)[] | array of object |  | Evidence: content items that demonstrate the skill (at least one). |
| `tracks` | [`TrackWeight`](#trackweight)[] | array of object |  | Track weights. |

### SkillCategory

Skills grouped by category.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `name` | `string` | string |  | Category name, e.g. "Industrial automation, process control & OT". |
| `skills` | [`Skill`](#skill)[] | array of object |  | Skills in display order. |

### GetSkillsResponse

The skills matrix.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `categories` | [`SkillCategory`](#skillcategory)[] | array of object |  | Categories in display order, tailored to the member's tracks when tailoring is on. |

### SearchRequest

Search request.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `query` | `string` | string | `string: min_len: 1 max_len: 200` | Query text. |
| `type` | [`ContentType`](#contenttype) | string (enum name) | `enum: defined_only: true` | Restrict to one content type; unspecified searches all types. |
| `trackIds` | `string`[] | array of string | `repeated: max_items: 8 items: string: max_len: 64 pattern: "^[a-z0-9-]+$"` | Restrict to items weighted on any of these tracks. |
| `page` | [`PageRequest`](#pagerequest) | object |  | Pagination. |

### SearchHit

One search hit.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `item` | [`ContentSummary`](#contentsummary) | object |  | The item. |
| `snippet` | `string` | string |  | Snippet with the match highlighted using `<mark>` tags; safe to render as HTML. |
| `score` | `float` | number |  | Relevance score (higher is better; not comparable across queries). |

### SearchResponse

Search results.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `hits` | [`SearchHit`](#searchhit)[] | array of object |  | Hits in descending score. |
| `page` | [`PageResponse`](#pageresponse) | object |  | Pagination. |

### Intake

Optional demographics, collected after the effort warning and posted
with the session rather than on keystroke, so somebody who reads the
warning and leaves has given nothing.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `displayName` | `string` | string | `string: max_len: 120` | Free text, optional like every field here. |
| `ageRange` | `string` | string | `string: max_len: 40` | Banded rather than a date of birth; the analysis never needs more. |
| `education` | `string` | string | `string: max_len: 60` | One of the owner's nine options, stored as given. |
| `occupation` | `string` | string | `string: max_len: 120` | Free text, because an occupation list is always wrong for somebody. |
| `email` | `string` | string | `string: max_len: 200` | An identifier as well as a contact: it is how a repeat participant is recognised, which the privacy policy states in those terms. |
| `wantsResults` | `bool` | boolean |  | Results are sent only to somebody who asked for them. |

### Conditions

What the participant's device and setup were, which splits the sample
and therefore cannot be inferred later.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `audioMode` | `string` | string | `string: max_len: 16` | sound or visual. Visual replaces the tick with a heartbeat icon for a participant who cannot use audio. |
| `deviceClass` | `string` | string | `string: max_len: 16` | desktop, tablet or phone. Phones are allowed and recorded rather than refused. |
| `tapCheckPassed` | `bool` | boolean |  | Whether the tap-along check was passed. Observed rather than self-reported. |
| `baselineRtMs` | `int32` | number | `int32: gte: 0` | Unloaded reaction time from the tap check, which turns latency from an absolute into a relative measure. |
| `baselineRtSdMs` | `int32` | number | `int32: gte: 0` | Variability of those taps, a cheap read on baseline attention. |

### StartSessionRequest

Opens a session.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `intake` | [`Intake`](#intake) | object |  | Demographics, every field optional. |
| `conditions` | [`Conditions`](#conditions) | object |  | Device and setup, measured before the first question. |
| `synthetic` | `bool` | boolean |  | True when an agent is driving the UI rather than a person, so the rows are excluded from analysis by filter. Separate from the instrument version because the most useful agent run is against the exact version production serves. |
| `turnstileToken` | `string` | string | `string: max_len: 2048` | Cloudflare Turnstile response token from the briefing page. Checked on StartSession only, deliberately. The other four decision-test RPCs are public too, but they run inside a timed fifteen-minute sitting that has no resume; putting a challenge in front of SubmitAnswer would end a volunteer's run to stop a bot that already got past the start. This is the public endpoint that creates state: a dt_sessions row, a draw from the item bank, and a slot in a sample whose size is the whole point of the exercise. Volunteers are the scarce resource here, so padding the sample with machine runs costs more than the rows do. A synthetic run is the owner's own fixture draw, never comes from a browser, and is not challenged. |

### Timings

The timings this run is bound by, served to the client rather than
hard-coded in it.

They live in app_settings and are editable from the admin console,
because the first two live runs each moved them and each move cost a
deploy. They are returned per session so a run cannot drift from the
settings it started under.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `memoriseMs` | `int32` | number |  | How long the number to hold is shown. |
| `questionMs` | `int32` | number |  | Hard limit per question, covering reading, deciding and rating. |
| `recallMs` | `int32` | number |  | Limit on entering the number at the end of a block. |

### StartSessionResponse

The opened session.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `sessionKey` | `string` | string |  | Opaque handle for the rest of the run. Not a database id. |
| `practice` | [`Block`](#block) | object |  | The practice block, which carries the tick so a participant hears it before anything is scored. |
| `blockCount` | `int32` | number |  | How many scored blocks follow. |
| `questionCount` | `int32` | number |  | How many scored questions in total, for the progress counter. |
| `timings` | [`Timings`](#timings) | object |  | The timings in force for this run. |
| `timerVisible` | `bool` | boolean |  | Whether this run shows a per-question countdown. Assigned by the server as a coin flip, never chosen by the client, because a condition the browser could pick is a condition the participant could pick. |

### GetBlockRequest

Asks for a block by number.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `sessionKey` | `string` | string | `string: max_len: 64` | From StartSessionResponse. |
| `blockNo` | `int32` | number | `int32: lte: 5 gte: 1` | One-based. Block five returns to block one's difficulty and is the fatigue control. |

### GetBlockResponse

One block: a number to hold, and the questions to answer while
holding it.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `block` | [`Block`](#block) | object |  | The block. |

### Block

A number to memorise and the questions answered under it.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `blockNo` | `int32` | number |  | One-based, or zero for the practice block. |
| `load` | `string` | string |  | d3, d4, d4_plus1, d4_plus3 or d3_control. |
| `digits` | `string` | string |  | The digits shown for two seconds. The expected response is derived server-side and never sent. |
| `transform` | `string` | string |  | How the digits must be transformed before they are returned: none, plus1 or plus3. Shown to the participant as an instruction; the answer is still computed in the api. |
| `questions` | [`Question`](#question)[] | array of object |  | The questions, in order. |

### Question

One question as the participant sees it. No correct answer, no lure
marker, nothing that identifies which option is right.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `code` | `string` | string |  | Stable code, e.g. A1 or D4. Used to tie an answer to an item without exposing the bank. |
| `version` | `int32` | number |  | Version of the item text, so a reworded item does not pool with its predecessor. |
| `prompt` | `string` | string |  | The question text. |
| `reminder` | `string` | string |  | A standing one-line framing, empty for most items. The syllogisms carry "Assume both statements are true" because this test degrades the working memory that instructions live in. |
| `options` | `string`[] | array of string |  | Options in presentation order. Position is fixed for everyone because the test is standardized. |
| `positionOverall` | `int32` | number |  | Position in the whole test, one-based, for the progress counter. |

### SubmitAnswerRequest

Records one answer.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `sessionKey` | `string` | string | `string: max_len: 64` | From StartSessionResponse. |
| `blockNo` | `int32` | number | `int32: lte: 5 gte: 1` | Which block this answer belongs to. |
| `positionOverall` | `int32` | number | `int32: gte: 1` | Position in the whole test, one-based. |
| `chosenIndex` | `int32` | number | `int32: gte: -1` | Index into the question's options, or -1 when the question expired unanswered. Expiry is its own outcome rather than an error, because a timeout under load is a result. |
| `latencyMs` | `int32` | number | `int32: gte: 0` | Milliseconds from the question appearing to the answer committed. |
| `confidence` | `int32` | number | `int32: lte: 100 gte: 0` | The participant's own rating, 0 to 100, on every question. Error rate alone cannot answer a question about being wrong *and* sure. |

### SubmitAnswerResponse

Acknowledgement. Deliberately carries no verdict.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `stored` | `bool` | boolean |  | True when the answer was stored. Never says whether it was right. |

### SubmitRecallRequest

Records the digits returned at the end of a block.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `sessionKey` | `string` | string | `string: max_len: 64` | From StartSessionResponse. |
| `blockNo` | `int32` | number | `int32: lte: 5 gte: 1` | Which block is being closed. |
| `digits` | `string` | string | `string: max_len: 16` | What the participant typed, empty when the step expired. |
| `latencyMs` | `int32` | number | `int32: gte: 0` | Milliseconds spent on the recall step. |

### SubmitRecallResponse

Acknowledgement. A missed recall is a data point, not a failure, and
the block's answers are kept either way.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `stored` | `bool` | boolean |  | True when the recall was stored. |

### FinishSessionRequest

Closes the session.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `sessionKey` | `string` | string | `string: max_len: 64` | From StartSessionResponse. |
| `recallStrategy` | `string` | string | `string: max_len: 16` | Whether the participant converted the number at encoding or carried it and transformed at recall. Asked in the debrief because the two produce different loads during the questions, which turns an uncontrolled variable into a recorded one. |

### FinishSessionResponse

The closed session.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `correct` | `int32` | number |  | How many of the thirty were answered correctly. The only figure a participant is ever shown, and never item by item. |
| `total` | `int32` | number |  | How many were scored, so the figure reads as "N of M". |

### ListDownloadsRequest

Empty.

_No fields._

### DownloadItem

A downloadable file.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `variant` | `string` | string |  | Variant identifier used in the download path, e.g. `automation-control`. |
| `title` | `string` | string |  | Display title, e.g. "Résumé — Industrial automation & process control". |
| `description` | `string` | string |  | One-line description. |
| `version` | `string` | string |  | Version label, e.g. `2026.09`. |
| `trackIds` | `string`[] | array of string |  | Tracks the variant targets. |
| `sizeBytes` | `int64` | string (decimal) |  | File size in bytes. |
| `mimeType` | `string` | string |  | MIME type, e.g. `application/pdf`. |
| `updatedAt` | `Timestamp` | string (RFC 3339, UTC) |  | Last update. |
| `recommended` | `bool` | boolean |  | True for the variant recommended for the member. |
| `downloadPath` | `string` | string |  | Download path: `GET /api/downloads/{variant}`. |

### ListDownloadsResponse

Download list.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `items` | [`DownloadItem`](#downloaditem)[] | array of object |  | Items, recommended first. |

### BrowserEvent

One browser event.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `eventId` | `string` | string | `string: min_len: 8 max_len: 64` | Client-minted UUID; a retried batch de-duplicates on it. |
| `name` | `string` | string | `string: min_len: 1 max_len: 64` | Registry name (page.view, page.leave, landing.cta_click, ...). |
| `clientTsMs` | `int64` | string (decimal) |  | Client clock in milliseconds since the epoch; kept for skew analysis, never used for ordering. |
| `path` | `string` | string | `string: max_len: 512` | Page path (no query string). |
| `referrer` | `string` | string | `string: max_len: 1024` | document.referrer, reduced to its host by the api. |
| `uiMode` | `string` | string | `string: max_len: 8` | UI mode the page rendered in: it | ot. |
| `propsJson` | `string` | string | `string: max_len: 2048` | Event properties as a JSON object; keys are checked against the registry and the whole thing is capped at 2 KB. |

### RecordRequest

A batch of browser events.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `events` | [`BrowserEvent`](#browserevent)[] | array of object | `repeated: min_items: 1 max_items: 50` | Up to 50 events. |

### RecordResponse

How the batch was handled.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `accepted` | `int32` | number |  | Events stored (duplicates and rejected events are not counted). |

### ScopeThreshold

A scale: how many of what.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `unit` | `string` | string | `string: max_len: 32` | The measure, a `scope_unit` code: team_size, budget_usd, users, sites, io_points, systems, revenue_usd or other. |
| `value` | `double` | number | `double: gt: 0.0` | The amount, greater than 0. |

### Thresholds

The structured values the code rules compare a judgment's reported
facts against, so a shortfall is arithmetic. Every field is optional
and present only when the requirement asks for it.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `minYears` | `double` | number | `double: lte: 60.0 gte: 0.0` | _(oneof `_min_years`)_ Years of the work asked for. |
| `recencyYears` | `double` | number | `double: lte: 60.0 gte: 0.0` | _(oneof `_recency_years`)_ The work must fall within this many years to count as current. |
| `minScope` | [`ScopeThreshold`](#scopethreshold) | object |  | The scale asked for. |
| `credentialLevel` | `string` | string | `string: max_len: 32` | A `credential_level` code: certificate, associate, bachelor, master, doctorate or license. Empty when no credential is asked. |
| `credentialField` | `string` | string | `string: max_len: 120` | The field of the credential, as the posting wrote it. |
| `relationshipKind` | `string` | string | `string: max_len: 32` | A `relationship_kind` code: employed_by, contracted_to, customer_of, partner_of or any_working. Empty when the requirement names no organisation. |

### Requirement

One version of one requirement of a role.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `id` | `string` | string |  | The id of this version. A judgment names it. |
| `roleId` | `string` | string |  | The role the requirement belongs to. |
| `localId` | `string` | string |  | The requirement's name within the role, stable across versions: r1, r2 and so on. |
| `version` | `int32` | number |  | This version's number, from 1. |
| `supersedes` | `string` | string |  | The version this one was edited from; empty for the first. |
| `schemaVersion` | `string` | string |  | The schema version the row was written under. |
| `vocabVersion` | `string` | string |  | The vocabulary version the row's codes belong to. |
| `text` | `string` | string |  | The requirement as it is judged. |
| `sourceQuote` | `string` | string |  | The span of the posting it came from, word for word, verified to occur there. Empty when the extraction's quote could not be verified. |
| `type` | `string` | string |  | A `requirement_type` code: skill, outcome, tool, domain, credential, experience, relationship, constraint or behavioral. A behavioral requirement is never judged by the model. |
| `category` | `string` | string |  | What the posting said: must or nice. Not editable. |
| `requirementClass` | `string` | string |  | A `requirement_class` code, set by the hiring manager: required counts at its full weight, preferred at a fraction of it, ideal as bonus credit only. Starts from the category. |
| `weight` | `int32` | number |  | How much the item matters, 1 to 3. |
| `evidenceStandard` | `string` | string |  | What counts as met, as unresolved and as not met, in words a person outside the field can read. Rendered from the type's template and editable. |
| `evidenceStandardTemplate` | `string` | string |  | The template the evidence standard came from, as type@version; prefixed with "edited:" once a person has rewritten it. |
| `alternatives` | `string`[] | array of string |  | The options the posting itself offers for this requirement, in the order written. Empty when it offers no choice. |
| `equivalenceNotes` | `string` | string |  | What the equivalence catalog already knows about this requirement: what counts as it, what may, and what does not. Editable. |
| `equivalency` | `string` | string |  | What the hiring manager accepts in place of the requirement as worded. A years or credential item counts in the numbers only when this is set or the posting offers an alternative. |
| `thresholds` | [`Thresholds`](#thresholds) | object |  | The values the code rules compare against. |
| `namedParties` | `string`[] | array of string |  | The organisations the requirement names. |
| `included` | `bool` | boolean |  | Whether this version counts in the numbers. False for a years or credential item with no equivalency defined: shown, judged and left out of the arithmetic. |
| `inclusionReason` | `string` | string |  | The sentence that goes with `included`; empty for a requirement the rule does not apply to. |
| `editedByDisplay` | `string` | string |  | Who wrote this version; empty for the untouched extraction. |
| `editedAt` | `Timestamp` | string (RFC 3339, UTC) |  | When this version was written by a person; unset for the extraction. |
| `editReason` | `string` | string |  | Why the person changed it. |
| `status` | [`RequirementStatus`](#requirementstatus) | string (enum name) |  | Where this version stands. |
| `releasedAt` | `Timestamp` | string (RFC 3339, UTC) |  | When this version was released for judging; unset while it is a draft. |
| `releasedByPerson` | `bool` | boolean |  | Whether a person released it. False for the pipeline releasing its own extraction. |
| `createdAt` | `Timestamp` | string (RFC 3339, UTC) |  | When the row was written. |
| `typeSource` | `string` | string |  | How the extraction typed the requirement: "model", the name of the type heuristic, or both joined when either read it as behavioral. Empty for a row from before the extractor typed requirements. |

### StringList

A list of strings that can be told apart from "not set": present and
empty clears the list.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `values` | `string`[] | array of string | `repeated: max_items: 8 items: string: max_len: 300` | The values. |

### RequirementPatch

An edit: only the fields present are changed.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `text` | `string` | string | `string: min_len: 1 max_len: 500` | _(oneof `_text`)_ The requirement as it should be judged. |
| `type` | `string` | string | `string: max_len: 32` | _(oneof `_type`)_ A `requirement_type` code. |
| `requirementClass` | `string` | string | `string: max_len: 32` | _(oneof `_requirement_class`)_ A `requirement_class` code: required, preferred or ideal. |
| `weight` | `int32` | number | `int32: lte: 3 gte: 1` | _(oneof `_weight`)_ 1 to 3. |
| `thresholds` | [`Thresholds`](#thresholds) | object |  | The whole set of thresholds, replacing the current one. Present and empty removes every threshold, and with it every comparison. |
| `evidenceStandard` | `string` | string | `string: max_len: 500` | _(oneof `_evidence_standard`)_ The evidence standard, rewritten. |
| `equivalenceNotes` | `string` | string | `string: max_len: 1000` | _(oneof `_equivalence_notes`)_ The equivalence notes, rewritten. |
| `equivalency` | `string` | string | `string: max_len: 500` | _(oneof `_equivalency`)_ What is accepted in place of the requirement as worded. Empty removes it. |
| `alternatives` | [`StringList`](#stringlist) | object |  | The posting's options, replacing the current list. At most six. |
| `namedParties` | [`StringList`](#stringlist) | object |  | The named organisations, replacing the current list. At most eight. |

### ListRequirementsRequest

Names the role by its id or by the posting it came from; exactly one.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `roleId` | `string` | string | `string: max_len: 64` | The role's id. |
| `submissionId` | `string` | string | `string: max_len: 32` | The submitted posting's id, as /admin/jd shows it. |
| `includeRetired` | `bool` | boolean |  | Also return retired versions, so an editor can show what changed. |

### ListRequirementsResponse

A role's requirements.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `roleId` | `string` | string |  | The role's id; empty when the posting has no requirement rows yet, which is a posting last scored before the hiring tables began. |
| `requirements` | [`Requirement`](#requirement)[] | array of object |  | The versions, in reading order: by requirement, then by version. |
| `pendingDrafts` | `int32` | number |  | How many drafts are waiting to be released. |
| `humanEdited` | `bool` | boolean |  | Whether a person has edited any current requirement. Once true, a run judges the released list and never extracts over it. |
| `types` | [`VocabCode`](#vocabcode)[] | array of object |  | The `requirement_type` codes an editor may choose from. |
| `classes` | [`VocabCode`](#vocabcode)[] | array of object |  | The `requirement_class` codes. |
| `scopeUnits` | [`VocabCode`](#vocabcode)[] | array of object |  | The `scope_unit` codes. |
| `credentialLevels` | [`VocabCode`](#vocabcode)[] | array of object |  | The `credential_level` codes. |
| `relationshipKinds` | [`VocabCode`](#vocabcode)[] | array of object |  | The `relationship_kind` codes. |

### VocabCode

One code of a controlled vocabulary, as an editor labels it.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `code` | `string` | string |  | The code as stored. |
| `label` | `string` | string |  | The label a person reads. |
| `description` | `string` | string |  | What the code means. |

### UpdateRequirementRequest

One edit of one requirement version.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `requirementId` | `string` | string | `string: min_len: 1 max_len: 64` | The version being edited: the pending draft when there is one, otherwise the released version. |
| `patch` | [`RequirementPatch`](#requirementpatch) | object | `required: true` | What to change. |
| `editReason` | `string` | string | `string: min_len: 1 max_len: 500` | Why. Required; it is what makes an edit usable for calibration. |

### UpdateRequirementResponse

The new version.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `requirement` | [`Requirement`](#requirement) | object |  | The draft the edit created. |

### ReleaseRequirementsRequest

Names the role whose drafts to release.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `roleId` | `string` | string | `string: min_len: 1 max_len: 64` | The role's id. |

### ReleaseRequirementsResponse

What was released and whether a run began.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `released` | [`Requirement`](#requirement)[] | array of object |  | The versions released by this call; empty when no draft was pending. |
| `runStarted` | `bool` | boolean |  | Whether a run judging the released list was started. False when the reviewer is not wired, as in development without a model. |
| `submissionId` | `string` | string |  | The submitted posting the run belongs to, for following its progress on /admin/jd. |

### HiringSettings

The framework's adjustable values.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `preferredFraction` | `double` | number | `double: lte: 1.0 gt: 0.0` | The share of its weight a preferred requirement counts at, and an evidenced ideal one: greater than 0, at most 1. 0.25 unless set. |
| `clarificationAuto` | `bool` | boolean |  | _(oneof `_clarification_auto`)_ Whether a run that leaves a requirement unresolved on a difference of wording, tool or setting, or on an unproven relationship, asks the candidate about it without being asked, and carries no fit until the questions are closed (FSD FR-HF-22, FR-HF-24). Off, a run is given its fit as it finishes and questions are written only at the candidate's request. Left unset on a write, it is not changed. |
| `clarificationDays` | `int32` | number | `int32: lte: 14 gte: 0` | How many days a withheld review waits for the candidate before the open questions are closed unanswered and the fit is issued from what is evidenced: 1 to 14, 3 unless set. 0 on a write leaves it as it is. |

### GetHiringSettingsRequest

Asks for the settings in force.

_No fields._

### GetHiringSettingsResponse

The settings in force.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `settings` | [`HiringSettings`](#hiringsettings) | object |  | Current settings. |

### SetHiringSettingsRequest

New settings.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `settings` | [`HiringSettings`](#hiringsettings) | object | `required: true` | The settings to store. |

### SetHiringSettingsResponse

The settings as stored.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `settings` | [`HiringSettings`](#hiringsettings) | object |  | Stored settings. |

### Coverage

The arithmetic of a match record (FSD FR-HF-06, FR-HF-23): three
numbers that sum to one over the counted weight, and two shares of
the evidenced part. Computed in code over effective determinations,
which are a person's override where one is set and the model's
answer after the code rules otherwise. A member is sent the numbers
computed over the model's answers alone.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `evidenced` | `double` | number |  | Share of the counted weight that is evidenced: met, or met through an equivalency. 0 to 1. |
| `unresolved` | `double` | number |  | Share that is unresolved: the documents suggest it and one nameable fact is missing. Never scored as half of anything. |
| `unmet` | `double` | number |  | Share that is not met. |
| `equivalentShare` | `double` | number |  | Of the evidenced weight, the share that rests on an equivalency. |
| `selfAttestedShare` | `double` | number |  | Of the evidenced weight, the share that rests on the candidate's own answers to follow-up questions. |
| `formulaVersion` | `string` | string |  | The formula the numbers were computed under: `v4-classes`, or `v3-three-numbers` for a record written before classes. |
| `preferredFraction` | `double` | number |  | The share of its weight a preferred item counted at when the record was computed. |

### EvidenceRef

One piece of evidence a judgment cites. For a document it is a
citation, never the text: the private text of the candidate's
documents is not sent to any reader of a record. The candidate's own
answer to a follow-up question is the exception, and carries its
statement.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `id` | `string` | string |  | The evidence item's id. |
| `sourceKind` | `string` | string |  | Where it came from. Vocabulary `source_kind`: corpus_document, profile_sheet, candidate_response, verified_external. |
| `title` | `string` | string |  | The title of the document it is a passage of. Empty for a reader who may not see it: a member is sent the title of a public document only. |
| `chunkId` | `int64` | string (decimal) |  | The corpus passage behind the item. Sent to admins only; 0 otherwise. |
| `withdrawn` | `bool` | boolean |  | Whether the candidate has since withdrawn the item. |
| `statement` | `string` | string |  | The candidate's own answer to a follow-up question, in their words, for an item of kind candidate_response. It was written for the employer whose posting it answers, and a reader shows it marked as the candidate's own statement. Empty for every other kind and once withdrawn. |

### RuleAdjustment

One change the code rules made to the model's answer (FSD FR-HF-05):
a comparison of years, recency, scale, credential or named parties
made in code from the facts the model reported.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `rule` | `string` | string |  | The rule: duration, recency, scope, credential, named_parties, evidence, consistency, behavioral. |
| `ruleVersion` | `string` | string |  | The version of the rule that ran. |
| `fromDetermination` | `string` | string |  | The determination before the rule. |
| `toDetermination` | `string` | string |  | The determination after it. |
| `fromBasis` | `string` | string |  | The basis before the rule. |
| `toBasis` | `string` | string |  | The basis after it. |
| `addedUncertainty` | `string`[] | array of string |  | Uncertainty codes the rule added. |
| `reason` | `string` | string |  | The rule's reason, as a sentence. |

### ReportedFacts

The facts the model reported from the evidence, which the code rules
compare against the requirement's thresholds. A zero or empty field
was not stated.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `statedSpanYears` | `double` | number |  | Years of the work the evidence states; 0 when not stated. |
| `mostRecentYear` | `int32` | number |  | The most recent year the evidence places the work in; 0 when not stated. |
| `statedScope` | [`ScopeThreshold`](#scopethreshold) | object |  | The scale the evidence states; unset when not stated. |
| `partiesEvidenced` | `string`[] | array of string |  | The named organisations the evidence shows a working relationship with. |

### JudgmentOverride

A person's override of a judgment (FSD FR-HF-08). It is read as the
effective value; the model's own answer stays on the judgment. Sent
to admins only: a member is sent the model's verdicts.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `determination` | `string` | string |  | The determination the person set. Vocabulary `determination`. |
| `basis` | `string` | string |  | The basis the person set. Vocabulary `basis`. |
| `role` | `string` | string |  | The role the person acted in. Vocabulary `override_role`: hiring_manager, recruiter, system_admin. |
| `at` | `Timestamp` | string (RFC 3339, UTC) |  | When it was set. |
| `byDisplay` | `string` | string |  | Who set it. |
| `reason` | `string` | string |  | Why. |
| `carriedFromAttempt` | `int32` | number |  | The attempt number of the run the override was set on, when it was carried to this run because the requirement is unchanged. 0 for an override set on this run. |
| `recheck` | `bool` | boolean |  | True for a carried override whose ground has moved: the model's verdict on this run is not the one the person overrode. The override still counts; it is marked for a second look, and saving it again on this run clears the mark. |
| `modelDeterminationThen` | `string` | string |  | The model's determination on the run where the person decided. Set for a carried override. |
| `modelBasisThen` | `string` | string |  | The model's basis on the run where the person decided. Set for a carried override. |

### EarlierOverride

An override a person set on an earlier run's judgment of the same
requirement. A new run judges every requirement again and starts
without overrides, so this is how a reviewer sees that a row was
decided by a person before. Sent to admins only.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `attempt` | `int32` | number |  | The attempt number of the run that carries the override. |
| `determination` | `string` | string |  | The determination the person set. |
| `basis` | `string` | string |  | The basis the person set. |
| `role` | `string` | string |  | The role the person acted in. |
| `at` | `Timestamp` | string (RFC 3339, UTC) |  | When it was set. |
| `sameVersion` | `bool` | boolean |  | Whether that judgment was of the same requirement version as this one. False when the requirement has been edited since. |

### Judgment

One judgment of one requirement version in one run (FSD FR-HF-04).

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `id` | `string` | string |  | The judgment's id. |
| `requirementId` | `string` | string |  | The requirement version judged. |
| `requirementLocalId` | `string` | string |  | The requirement's id within the role: r1, r2, ... |
| `determination` | `string` | string |  | The model's determination after the code rules. Vocabulary `determination`: met, met_equivalent, unresolved, not_met. |
| `basis` | `string` | string |  | The model's basis after the code rules. Vocabulary `basis`. |
| `uncertainty` | `string`[] | array of string |  | What is missing, for an unresolved judgment. Vocabulary `uncertainty`. |
| `effectiveDetermination` | `string` | string |  | The determination the record counts: the override when one is set, the model's otherwise. Always the model's for a member. |
| `effectiveBasis` | `string` | string |  | The basis the record shows: the override's when one is set, the model's otherwise. Always the model's for a member. |
| `override` | [`JudgmentOverride`](#judgmentoverride) | object |  | The override, when a person has set one. Sent to admins only. |
| `derivedVerdict` | `string` | string |  | The three-way verdict derived from the model's determination: met, partial, unmet (FSD FR-HF-07). |
| `rationale` | `string` | string |  | The model's one-sentence reasoning. It never quotes private text. |
| `evidence` | [`EvidenceRef`](#evidenceref)[] | array of object |  | The evidence cited. |
| `ruleAdjustments` | [`RuleAdjustment`](#ruleadjustment)[] | array of object |  | What the code rules changed, in the order they ran. |
| `reportedFacts` | [`ReportedFacts`](#reportedfacts) | object |  | The facts the model reported. |
| `gapClass` | `string` | string |  | The kind of gap, derived from the effective basis (FSD FR-HF-17): `lexical` (a difference of wording, tool or credential that an equivalency could bridge), `substantive` (the work falls short in scale, years, recency, relationship, or is contradicted), `unaddressed` (nothing speaks to it); empty when the basis is direct or the requirement was not assessed. |
| `notAssessed` | `bool` | boolean |  | True for a working-style requirement (FSD FR-HF-18): recorded, not judged from documents, weighing nothing, and not open to override. |
| `stale` | `bool` | boolean |  | True when a piece of evidence the judgment cites was withdrawn after it was made. |
| `keywordKnown` | `bool` | boolean |  | Whether the keyword screen ran for this requirement. False when the passages could not be read back and the comparison was skipped. |
| `keywordFound` | `bool` | boolean |  | Whether a plain term-overlap filter over the same passages the judge was shown would have found the requirement (FSD FR-HF-12). |
| `keywordTerms` | `string`[] | array of string |  | The terms the filter matched. |
| `decisionId` | `int64` | string (decimal) |  | The decision-log row that holds the prompt and the model's raw response. Sent to admins only; 0 otherwise. |
| `earlierOverride` | [`EarlierOverride`](#earlieroverride) | object |  | An override on an earlier run's judgment of this requirement, when this judgment carries none. Sent to admins only. |
| `followUp` | [`JudgmentFollowUp`](#judgmentfollowup) | object |  | The follow-up question put to the candidate about this requirement, on this run or an earlier one, and what came of it. Unset when none has been asked. |
| `selfAttested` | `bool` | boolean |  | True when the judgment rests, in whole or in part, on the candidate's own answer to a follow-up question (FSD FR-HF-09). |

### JudgmentFollowUp

The follow-up question about one requirement and its answer (FSD
FR-HF-13, FR-HF-14).

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `status` | `string` | string |  | Where it stands: pending while the question is open; answered, not_applicable ("I have not done this"), declined or withdrawn as the candidate left it; unanswered when its time ran out with no answer; superseded when a new run of the posting replaced the record it was asked about before it was answered. |
| `question` | `string` | string |  | The question as it was asked. |
| `statement` | `string` | string |  | The candidate's answer in their own words, for an answered or not-applicable question. |
| `answeredAt` | `Timestamp` | string (RFC 3339, UTC) |  | When it was answered. |
| `askedAttempt` | `int32` | number |  | The run of the posting the question was asked on. |
| `askedBy` | `string` | string |  | Who asked: system (the run, unprompted) or candidate (at their own request). |
| `requestId` | `string` | string |  | The questionnaire it belongs to. Sent to admins only. |
| `itemId` | `string` | string |  | The question's id. Sent to admins only. |

### RecordClarification

Where the follow-up questions of a record stand (FSD FR-HF-22): the
questionnaire asked on this run, or the one this run closed.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `requestId` | `string` | string |  | The questionnaire. Sent to admins only. |
| `status` | `string` | string |  | sent while it takes answers; answered once the candidate has submitted; expired when the time limit passed or a later run replaced it. |
| `held` | `bool` | boolean |  | Whether the run that asked carries no fit while the questions are open. |
| `closedReason` | `string` | string |  | How it closed: answered, expired, superseded. Empty until the run that closes it has finished. |
| `asked` | `int32` | number |  | How many questions were asked. |
| `pending` | `int32` | number |  | How many are still open. |
| `answered` | `int32` | number |  | How many were answered, "I have not done this" included. |
| `generatedAt` | `Timestamp` | string (RFC 3339, UTC) |  | When the questions were written. |
| `expiresAt` | `Timestamp` | string (RFC 3339, UTC) |  | When open questions are closed unanswered; unset when there is no limit. |
| `answeredAt` | `Timestamp` | string (RFC 3339, UTC) |  | When the candidate submitted the answers. |
| `closedAt` | `Timestamp` | string (RFC 3339, UTC) |  | When the run that closed the questions finished with them. |
| `askedAttempt` | `int32` | number |  | The run the questions were asked on. |
| `closingAttempt` | `int32` | number |  | The run that judged the answered requirements again; 0 until one has. |
| `closedByThisRun` | `bool` | boolean |  | True on the record of the run that closed the questions. |

### MatchRecord

The match record of one run (FSD FR-HF-10, FR-HF-17).

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `runId` | `string` | string |  | The run. |
| `roleId` | `string` | string |  | The role the posting became. |
| `submissionId` | `string` | string |  | The submitted posting, as /jd-upload and /admin/jd number it. |
| `attempt` | `int32` | number |  | 1 for the first run of the posting, 2 for the next, and so on. |
| `supersedesRunId` | `string` | string |  | The run this one superseded; empty for the first. |
| `superseded` | `bool` | boolean |  | True when a later run of the same posting has a record. A superseded record is history and takes no override. |
| `runTrigger` | `string` | string |  | How the run was started: submit, rescore, release. |
| `roleTitle` | `string` | string |  | The role as the submitter named it, or the posting's first line. |
| `employer` | `string` | string |  | The employer as the submitter named it, if they did. |
| `coverage` | [`Coverage`](#coverage) | object |  | The three numbers and the two shares. |
| `requirements` | [`Requirement`](#requirement)[] | array of object |  | The requirement versions judged, in reading order. |
| `judgments` | [`Judgment`](#judgment)[] | array of object |  | The judgments, one per requirement, in the same order. |
| `overrideCount` | `int32` | number |  | How many judgments carry a person's override. 0 for a member. |
| `keywordRule` | `string` | string |  | The rule the keyword screen ran under: kw1. |
| `keywordSkipped` | `string` | string |  | Why the keyword screen could not run, when it could not. |
| `versions` | map<`string`, `string`> | object of string |  | The versions the record was written under: schemas, vocabulary, formula, rules, prompt fingerprints, model, embedder, corpus. |
| `fit` | `string` | string |  | The fit the run was given when it finished, from the score the résumé gate reads: very_strong, strong, possible, weak, very_weak. It is the run's own and does not move with an override. |
| `matchScore` | `double` | number |  | _(oneof `_match_score`)_ The score the résumé gate read when the run finished. |
| `finishedAt` | `Timestamp` | string (RFC 3339, UTC) |  | When the run finished. |
| `corpusDocuments` | `int32` | number |  | How many documents the candidate's corpus held when the run read it. |
| `model` | `string` | string |  | The model that judged. |
| `requirementsEdited` | `bool` | boolean |  | Whether a person edited any requirement version this run judged. |
| `reviewedScore` | `double` | number |  | _(oneof `_reviewed_score`)_ The score the résumé gate reads, worked out again with each person's verdict in place of the model's. Set for an admin when the record carries an override; `match_score` stays the run's own. |
| `reviewedFit` | `string` | string |  | The fit that score falls in under the bands in force now: very_strong, strong, possible, weak, very_weak. Set with `reviewed_score`. Shown beside `fit`, never in place of it. |
| `clarification` | [`RecordClarification`](#recordclarification) | object |  | The follow-up questions asked on this run, or closed by it. Unset when there are none. |
| `awaitingCandidate` | `bool` | boolean |  | True while the run carries no fit because the candidate has been asked something (FSD FR-HF-22). The record is then the state so far: `fit`, `match_score` and the reviewed pair are unset, and a reader shows it as inconclusive, awaiting the candidate. |

### OverrideChoice

The determinations a reviewer may set and, for each, the bases that
do not contradict it, so an override form offers only pairs the
server will accept.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `determination` | `string` | string |  | The determination. |
| `bases` | `string`[] | array of string |  | The bases it may carry. |

### GetMatchRecordRequest

Names the record: the submitted posting, and optionally one run of
it.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `submissionId` | `string` | string | `string: min_len: 1 max_len: 32` | The submitted posting's id. |
| `runId` | `string` | string | `string: max_len: 64` | One run of that posting. Empty reads the newest run that has a record. |
| `asMember` | `bool` | boolean |  | Return the record as the submitting member is sent it, whoever is asking: the model's verdicts, no override, no private titles. An admin sets it to see what a recruiter sees; for a member it changes nothing. |

### GetMatchRecordResponse

The record and the vocabularies it is labelled from.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `record` | [`MatchRecord`](#matchrecord) | object |  | The record. Unset when the posting has no record with judgments, which is a posting last scored before the hiring tables began. |
| `determinations` | [`VocabCode`](#vocabcode)[] | array of object |  | The `determination` codes. |
| `bases` | [`VocabCode`](#vocabcode)[] | array of object |  | The `basis` codes. |
| `uncertainties` | [`VocabCode`](#vocabcode)[] | array of object |  | The `uncertainty` codes. |
| `types` | [`VocabCode`](#vocabcode)[] | array of object |  | The `requirement_type` codes. |
| `classes` | [`VocabCode`](#vocabcode)[] | array of object |  | The `requirement_class` codes. |
| `sourceKinds` | [`VocabCode`](#vocabcode)[] | array of object |  | The `source_kind` codes. |
| `overrideRoles` | [`VocabCode`](#vocabcode)[] | array of object |  | The `override_role` codes a reviewer may act in today. The role reserved for a candidate's dispute is not offered. |
| `canOverride` | `bool` | boolean |  | Whether the caller may override a judgment on this record: an admin, on a record no later run has superseded. |
| `overrideChoices` | [`OverrideChoice`](#overridechoice)[] | array of object |  | The pairs an override may set. Sent when the caller may override. |
| `reviewResume` | [`ReviewResume`](#reviewresume) | object |  | The résumé written after review for this run, when one has been asked for. Sent to admins only. |
| `canWriteReviewResume` | `bool` | boolean |  | Whether a résumé after review may be asked for now. Sent to admins only. |
| `reviewResumeNote` | `string` | string |  | Why a résumé after review is not offered, as a sentence, when the record carries an override and it is not. Sent to admins only. |
| `askableCount` | `int32` | number |  | How many unresolved requirements of this record have no follow-up question yet and could be asked about at the candidate's request. Sent to admins only, and 0 for a record a later run has superseded. |

### OverrideJudgmentRequest

One override of one judgment.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `judgmentId` | `string` | string | `string: min_len: 1 max_len: 64` | The judgment. |
| `determination` | `string` | string | `string: max_len: 40` | The determination to set. Vocabulary `determination`. Left empty when withdrawing. |
| `basis` | `string` | string | `string: max_len: 40` | The basis to set. Vocabulary `basis`; it must not contradict the determination. Left empty when withdrawing. |
| `reason` | `string` | string | `string: min_len: 1 max_len: 1000` | Why. Required, for an override and for a withdrawal alike. |
| `role` | `string` | string | `string: max_len: 40` | The role the reviewer acts in. Vocabulary `override_role`: hiring_manager, recruiter, system_admin. Left empty when withdrawing. |
| `withdraw` | `bool` | boolean |  | Withdraw the override this judgment carries, so the model's answer is the effective one again. The withdrawal is logged like an override. |

### OverrideJudgmentResponse

The record after the override.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `record` | [`MatchRecord`](#matchrecord) | object |  | The record with its numbers computed again. |

### ReviewResume

A résumé written at the owner's request on a run's verdicts after
review (FSD FR-HF-08). The owner's alone: never part of the member's
review and never emailed.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `runId` | `string` | string |  | The run whose record it was written from. |
| `status` | `string` | string |  | Where it stands: `writing`, `ready` or `failed`. |
| `error` | `string` | string |  | Why it failed, when it did. |
| `markdown` | `string` | string |  | The résumé in markdown, once ready. |
| `requestedAt` | `Timestamp` | string (RFC 3339, UTC) |  | When it was asked for. |
| `finishedAt` | `Timestamp` | string (RFC 3339, UTC) |  | When it was finished or failed; unset while it is being written. |
| `reviewedScore` | `double` | number |  | The gate's score with the person's verdicts when it was asked for. |
| `overrideCount` | `int32` | number |  | How many verdicts a person had set when it was asked for. |
| `downloadPath` | `string` | string |  | Download path of the locked PDF, for an admin's session; empty when no PDF was rendered. |
| `model` | `string` | string |  | The model that wrote it. |

### WriteReviewResumeRequest

Names the run.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `runId` | `string` | string | `string: min_len: 1 max_len: 64` | The run whose record the résumé is written from: the newest run of the posting. |

### WriteReviewResumeResponse

The résumé as it stands after the request: being written.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `reviewResume` | [`ReviewResume`](#reviewresume) | object |  | The résumé's row. |

### ClarificationOption

One choice a question offers.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `value` | `string` | string |  | The value an answer carries when this choice is picked. |
| `label` | `string` | string |  | The choice as it reads. |
| `source` | `string` | string |  | Where the choice comes from: own_corpus (one of the candidate's own roles or projects), generic_list (a list that is the same for every requirement), posting (an organisation the posting itself names). Never anything a requirement is scored on. |

### ClarificationField

One controlled input of a question.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `name` | `string` | string |  | The key the answer carries this input under. |
| `label` | `string` | string |  | The input's label. |
| `kind` | `string` | string |  | choice (pick one), multi (pick any), number, text. |
| `required` | `bool` | boolean |  | Whether an answer must fill it. |
| `options` | [`ClarificationOption`](#clarificationoption)[] | array of object |  | The choices, for choice and multi. |
| `max` | `double` | number |  | The largest number accepted, for number. |
| `maxLen` | `int32` | number |  | The longest text accepted, for text. |
| `hint` | `string` | string |  | A line of help shown under the input. |

### ClarificationAnswer

A candidate's answer to one question.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `status` | `string` | string |  | pending until answered; then answered, not_applicable ("I have not done this"), declined ("prefer not to answer") or withdrawn. |
| `values` | map<`string`, [`StringList`](#stringlist)> | object of object |  | What was entered in each input, by the input's name: one value for choice, number and text, any number for multi. A number travels as its decimal text. |
| `freeText` | `string` | string |  | The note in the candidate's own words, at most 600 characters. It is kept as evidence beside the answer and never parsed. |

### ClarificationItem

One question and, once given, its answer, as the candidate sees it.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `id` | `string` | string |  | The question's id. |
| `requirementLocalId` | `string` | string |  | The requirement's id within the role: r1, r2, ... |
| `sourceQuote` | `string` | string |  | The posting's own words for the requirement, shown above the question. The requirement's text stands in when extraction kept no quote. |
| `answerType` | `string` | string |  | The kind of answer asked for: span, magnitude, involvement, credential, relationship, evidence_pointer, disambiguation. |
| `question` | `string` | string |  | The question. |
| `fields` | [`ClarificationField`](#clarificationfield)[] | array of object |  | The inputs it offers, as they were offered when it was written. |
| `freeTextRequired` | `bool` | boolean |  | Whether an answer must carry the note. |
| `freeTextMax` | `int32` | number |  | The longest note accepted. |
| `answer` | [`ClarificationAnswer`](#clarificationanswer) | object |  | The answer as saved; status pending until there is one. |
| `answeredAt` | `Timestamp` | string (RFC 3339, UTC) |  | When it was answered. |
| `statement` | `string` | string |  | The answer as the statement a reader of the record is shown, for an answered or not-applicable question. |

### ClarificationRequest

One questionnaire: the follow-up questions from one run of one
posting.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `id` | `string` | string |  | The questionnaire's id. |
| `submissionId` | `string` | string |  | The submitted posting it belongs to. |
| `runId` | `string` | string |  | The run that asked. |
| `attempt` | `int32` | number |  | That run's number among the posting's runs. |
| `roleTitle` | `string` | string |  | The role as the submitter named it, or the posting's first line. |
| `employer` | `string` | string |  | The employer as the submitter named it, if they did. |
| `status` | `string` | string |  | sent while it takes answers; answered once submitted; expired when the time limit passed or a later run replaced it. |
| `held` | `bool` | boolean |  | Whether the posting's fit is withheld while it is open. |
| `askedBy` | `string` | string |  | Who asked: system or candidate. |
| `generatedAt` | `Timestamp` | string (RFC 3339, UTC) |  | When the questions were written. |
| `expiresAt` | `Timestamp` | string (RFC 3339, UTC) |  | When open questions are closed unanswered; unset when there is no limit. |
| `answeredAt` | `Timestamp` | string (RFC 3339, UTC) |  | When the answers were submitted. |
| `closedAt` | `Timestamp` | string (RFC 3339, UTC) |  | When the run that closed it finished with it. |
| `closedReason` | `string` | string |  | How it closed: answered, expired, superseded. |
| `itemCount` | `int32` | number |  | How many questions it holds. |
| `pendingCount` | `int32` | number |  | How many are still unanswered. |
| `items` | [`ClarificationItem`](#clarificationitem)[] | array of object |  | The questions. Sent by GetClarificationRequest, and by the calls that change one; a listing leaves it empty. |

### ListClarificationRequestsRequest

Which questionnaires to list.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `openOnly` | `bool` | boolean |  | Only those still taking answers. |

### ListClarificationRequestsResponse

The questionnaires, newest first.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `requests` | [`ClarificationRequest`](#clarificationrequest)[] | array of object |  | The questionnaires, without their questions. |

### GetClarificationRequestRequest

Names one questionnaire.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `clarificationRequestId` | `string` | string | `string: uuid: true` | The questionnaire's id. |

### GetClarificationRequestResponse

The questionnaire with its questions.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `request` | [`ClarificationRequest`](#clarificationrequest) | object |  | The questionnaire. |

### RequestClarificationRequest

Asks for follow-up questions on a posting's newest record.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `submissionId` | `string` | string | `string: min_len: 1 max_len: 32` | The submitted posting's id. |

### RequestClarificationResponse

The questionnaire as it now stands.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `request` | [`ClarificationRequest`](#clarificationrequest) | object |  | The questionnaire, with its questions. |
| `added` | `int32` | number |  | How many questions this call added. |

### AnswerClarificationItemRequest

One answer to one question.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `clarificationItemId` | `string` | string | `string: uuid: true` | The question's id. |
| `answer` | [`ClarificationAnswer`](#clarificationanswer) | object | `required: true` | The answer: status answered, not_applicable or declined, the values entered and the note. |

### AnswerClarificationItemResponse

The question as saved.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `item` | [`ClarificationItem`](#clarificationitem) | object |  | The question with its answer. |
| `pendingCount` | `int32` | number |  | How many of the questionnaire's questions are still unanswered. |

### SubmitClarificationAnswersRequest

Names the questionnaire to submit.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `clarificationRequestId` | `string` | string | `string: uuid: true` | The questionnaire's id. |

### SubmitClarificationAnswersResponse

The questionnaire as submitted.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `request` | [`ClarificationRequest`](#clarificationrequest) | object |  | The questionnaire, closed to further answers. |
| `runStarted` | `bool` | boolean |  | Whether a run was started to judge the answered requirements again. False without a model. |

### WithdrawClarificationAnswerRequest

Names the answer to take back.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `clarificationItemId` | `string` | string | `string: uuid: true` | The question's id. |

### WithdrawClarificationAnswerResponse

The question after the withdrawal.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `item` | [`ClarificationItem`](#clarificationitem) | object |  | The question, its answer withdrawn. |
| `staleJudgments` | `int32` | number |  | How many judgments were marked stale because they cite the answer. |

### GetHomeRequest

Empty.

_No fields._

### WelcomeBack

Welcome-back panel data; absent on the first visit.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `lastVisitAt` | `Timestamp` | string (RFC 3339, UTC) |  | Start of the previous visit. |
| `previousVisits` | `int32` | number |  | Number of previous visits. |
| `recentlyViewed` | [`ContentSummary`](#contentsummary)[] | array of object |  | Up to three items viewed last time. |
| `recentTopics` | `string`[] | array of string |  | Topics asked about last time, as short phrases. |
| `newSinceLastVisit` | [`ContentSummary`](#contentsummary)[] | array of object |  | Items added or updated since the previous visit. |
| `resumeConversationId` | `string` | string |  | Conversation to offer resuming, when the last one was recent. |

### PathItem

One step of a "Start here" reading path.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `position` | `int32` | number |  | Position in the path (1-based). |
| `item` | [`ContentSummary`](#contentsummary) | object |  | The item. |
| `completed` | `bool` | boolean |  | True when the member has viewed it. |

### HighlightSection

A block of highlighted items with the reason it is shown.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `title` | `string` | string |  | Section title, e.g. "Roles that match process-control leadership". |
| `reason` | `string` | string |  | One-line reason, e.g. "Shown first because you selected Industrial automation". |
| `trackId` | `string` | string |  | Track that drove the section, when any. |
| `items` | [`ContentSummary`](#contentsummary)[] | array of object |  | Items in order. |

### RecommendedResume

The résumé variant recommended for the member.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `variant` | `string` | string |  | Variant identifier (DownloadItem.variant). |
| `title` | `string` | string |  | Display title. |
| `version` | `string` | string |  | Version label. |
| `downloadPath` | `string` | string |  | Download path: `GET /api/downloads/{variant}`. |
| `reason` | `string` | string |  | Why this variant, e.g. "Matches your interest in AI and agentic systems". |

### Hero

Hero image selected for the member's primary track.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `variants` | [`ImageVariant`](#imagevariant)[] | array of object |  | Renditions from small to large. |
| `alt` | `string` | string |  | Alt text. |
| `caption` | `string` | string |  | Caption. |

### GetHomeResponse

Home page payload.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `me` | [`Me`](#me) | object |  | The member. |
| `welcomeBack` | [`WelcomeBack`](#welcomeback) | object |  | Welcome-back panel; unset on the first visit. |
| `startHere` | [`PathItem`](#pathitem)[] | array of object |  | "Start here" path for the member's primary track (5–8 items); empty when the member has no interests. |
| `startHereTrackId` | `string` | string |  | Track the path belongs to. |
| `highlights` | [`HighlightSection`](#highlightsection)[] | array of object |  | Highlight sections in display order. |
| `resume` | [`RecommendedResume`](#recommendedresume) | object |  | Recommended résumé variant. |
| `hero` | [`Hero`](#hero) | object |  | Hero image. |
| `suggestedQuestions` | `string`[] | array of string |  | Suggested assistant questions for the member's tracks. |
| `questionnairePending` | `bool` | boolean |  | True when the first-visit questionnaire is still pending. |
| `tailored` | `bool` | boolean |  | True when the page was tailored (tailoring on and interests present). |

### GetMeetingOptionsRequest

Request for GetMeetingOptions. Empty: the options belong to the
owner, not to the caller, and a member cannot vary them.

_No fields._

### GetMeetingOptionsResponse

What a member may choose, and the clock it is all quoted in.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `durationMinutes` | `int32`[] | array of number |  | Meeting lengths on offer, in minutes, shortest first. The owner offers 15, 30 and 45; the length is the member's decision because only they know whether they need a question answered or a real conversation. |
| `zone` | `string` | string |  | IANA zone name every time in this API is rendered in, for example "America/New_York". Never an offset: an offset is correct for half the year. Show it beside the times rather than converting. |
| `zoneLabel` | `string` | string |  | Human label for the zone to print next to a time, for example "Eastern time". Sent by the server so the wording is the owner's and not the frontend's guess from the IANA name. |
| `horizonDays` | `int32` | number |  | How many days ahead the calendar is offered. |
| `leadHours` | `int32` | number |  | How far ahead the earliest bookable slot sits, in hours, so the page can say why today is not on offer. |
| `hoursSummary` | `string` | string |  | Plain-language summary of the owner's stated hours, for example "Tuesday to Thursday, mornings and early afternoons". Rendered rather than derived, so a member reads intent instead of a grid. |
| `available` | `bool` | boolean |  | False when the calendar is not connected or is unreachable, in which case no slots can be offered and the page should say so rather than show an empty calendar that reads as "never free". |
| `unavailableReason` | `string` | string |  | Why booking is unavailable, for the member, when available is false. Empty otherwise. |

### GetAvailabilityRequest

Request for GetAvailability.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `durationMinutes` | `int32` | number | `int32: gt: 0` | Meeting length in minutes. Must be one of the lengths returned by GetMeetingOptions; a length nobody offered is a bad request rather than something to round to the nearest. |
| `from` | `Timestamp` | string (RFC 3339, UTC) |  | Start of the range to search, inclusive. Defaults to now when unset. Clamped to the lead time regardless of what is sent. |
| `to` | `Timestamp` | string (RFC 3339, UTC) |  | End of the range, exclusive. Defaults to the horizon when unset, and is clamped to it, so a caller cannot ask about next year. |

### MeetingSlot

One offered start time.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `start` | `Timestamp` | string (RFC 3339, UTC) |  | When the meeting would begin. |
| `end` | `Timestamp` | string (RFC 3339, UTC) |  | When it would end. Sent rather than derived so the page cannot disagree with the server about the length it is showing. |

### GetAvailabilityResponse

Available start times for the requested length.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `slots` | [`MeetingSlot`](#meetingslot)[] | array of object |  | Offered start times, in order. Empty means nothing is free in the range, which is a normal answer and not an error. |
| `zone` | `string` | string |  | IANA zone the slots should be rendered in, repeated here so a response is self-describing without the options call. |
| `available` | `bool` | boolean |  | False when the calendar could not be read. Distinguishes "nothing is free" from "we do not know", which must not look the same. |
| `unavailableReason` | `string` | string |  | Why availability could not be computed, when available is false. |

### BookMeetingRequest

Request for BookMeeting.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `start` | `Timestamp` | string (RFC 3339, UTC) | `required: true` | The chosen start, exactly as returned by GetAvailability. The server re-checks it: this is a claim, not an instruction. |
| `durationMinutes` | `int32` | number | `int32: gt: 0` | Meeting length in minutes; must be one of the offered lengths. |
| `topic` | `string` | string | `string: max_len: 500` | What the member wants to discuss, in their words. Shown to the owner on the calendar entry so he arrives knowing the subject. |
| `contactPreference` | `string` | string | `string: max_len: 200` | How the member would like to meet, in their words, for example a phone number or "your call, send a link". Optional. |
| `meetingType` | [`MeetingType`](#meetingtype) | string (enum name) |  | Video or phone. Required on new bookings. |
| `videoProvider` | [`VideoProvider`](#videoprovider) | string (enum name) |  | Which service, when meeting_type is video. Rejected otherwise. |
| `phoneNumber` | `string` | string | `string: max_len: 32` | The number the member will call FROM, when meeting_type is phone. Country code, a space, then the ten-digit number, for example "+1 5135551234". May be left empty to say the number is in the comments instead, which is the escape hatch for anyone whose number does not fit that shape. |

### Meeting

A booked meeting, as the member sees it.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `id` | `int64` | string (decimal) |  | Stable id for this booking, used to cancel it. |
| `start` | `Timestamp` | string (RFC 3339, UTC) |  | When it begins. |
| `end` | `Timestamp` | string (RFC 3339, UTC) |  | When it ends. |
| `durationMinutes` | `int32` | number |  | Length in minutes, as booked. |
| `topic` | `string` | string |  | What the member said they wanted to discuss. |
| `zone` | `string` | string |  | IANA zone the times should be rendered in. |
| `icsUrl` | `string` | string |  | Relative URL of the calendar file for this meeting, so the member can add it to their own calendar or forward an invitation of their own. Always present, including for a meeting booked in the app. |
| `cancelledAt` | `Timestamp` | string (RFC 3339, UTC) |  | Set when the meeting has been cancelled. Cancelled meetings stay in the list rather than vanishing, because a meeting that silently disappears reads as a bug. |
| `meetingType` | [`MeetingType`](#meetingtype) | string (enum name) |  | Video or phone, as booked. |
| `videoProvider` | [`VideoProvider`](#videoprovider) | string (enum name) |  | Which service, when the type is video. |
| `phoneNumber` | `string` | string |  | The number the member said they would call from. Empty with a phone meeting means they said it is in the comments. |

### BookMeetingResponse

Result of booking.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `meeting` | [`Meeting`](#meeting) | object |  | The meeting as booked. |

### ListMyMeetingsRequest

Request for ListMyMeetings.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `includePast` | `bool` | boolean |  | Include meetings that have already happened or been cancelled. False returns only what is still ahead. |

### ListMyMeetingsResponse

The caller's meetings.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `meetings` | [`Meeting`](#meeting)[] | array of object |  | Meetings, soonest first. |

### CancelMeetingRequest

Request for CancelMeeting.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `id` | `int64` | string (decimal) | `int64: gt: 0` | Which meeting to cancel. Must belong to the calling member. |

### CancelMeetingResponse

Result of cancelling.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `meeting` | [`Meeting`](#meeting) | object |  | The meeting, with cancelled_at set. |

### GetMeRequest

Empty.

_No fields._

### GetMeResponse

The calling member.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `me` | [`Me`](#me) | object |  | The member. |

### UpdateMeRequest

Partial profile update.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `name` | `string` | string | `string: max_len: 120` | Display name. |
| `organization` | `string` | string | `string: max_len: 200` | Organization. |
| `statedRole` | `string` | string | `string: max_len: 120` | Stated role or title. |
| `profile` | [`Profile`](#profile) | object |  | Questionnaire answers and tailoring setting. |
| `updateMask` | `FieldMask` | string (comma-separated paths) | `required: true` | Which fields to update, using paths such as `name`, `organization`, `stated_role`, `profile.seniority`, `profile.hiring_for`, `profile.priorities`, `profile.heard_from`, `profile.tailoring_enabled`. |

### UpdateMeResponse

Updated member.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `me` | [`Me`](#me) | object |  | The member after the update. |

### SetInterestsRequest

Full replacement of track interests.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `interests` | [`TrackInterest`](#trackinterest)[] | array of object | `repeated: max_items: 8` | Interests, at most eight; the questionnaire offers up to three. |
| `tailoringEnabled` | `bool` | boolean |  | Whether tailoring is enabled. |
| `questionnaireCompleted` | `bool` | boolean |  | Marks the first-visit questionnaire as completed (or skipped). |

### SetInterestsResponse

Updated member.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `me` | [`Me`](#me) | object |  | The member after the update. |

### GetHistoryRequest

History page request.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `kind` | [`ActivityEvent.Kind`](#activityeventkind) | string (enum name) | `enum: defined_only: true` | Restrict to one kind; unspecified returns all kinds. |
| `page` | [`PageRequest`](#pagerequest) | object |  | Pagination. |

### GetHistoryResponse

History page.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `events` | [`ActivityEvent`](#activityevent)[] | array of object |  | Events, newest first, with `content` populated where applicable. |
| `page` | [`PageResponse`](#pageresponse) | object |  | Pagination. |
| `welcomeBack` | [`WelcomeBack`](#welcomeback) | object |  | The welcome-back summary for `/home` (FR-HIST-02). The message is HomeService.GetHome's, reused rather than redefined. That service was specified field for field and never implemented or mounted: there is no handler for it anywhere, and server.go does not route it. Rather than build a second service for one panel, the panel is served from the RPC `/home` already calls, and the shape stays the one the contract already described. Three of WelcomeBack's six fields are populated. `recent_topics` needs instrumentation on the chat send path that does not exist; `new_since_last_visit` needs reliable per-item update timestamps, which the content model does not carry (articles date to a bare year); `resume_conversation_id` is a separate feature. Each is left unset rather than filled with a guess. |

### ListSavedRequest

Saved-items page request.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `page` | [`PageRequest`](#pagerequest) | object |  | Pagination. |

### SavedItem

A saved item.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `content` | [`ContentSummary`](#contentsummary) | object |  | The content item. |
| `note` | `string` | string |  | Private note, possibly empty. |
| `savedAt` | `Timestamp` | string (RFC 3339, UTC) |  | When it was saved. |

### ListSavedResponse

Saved-items page.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `items` | [`SavedItem`](#saveditem)[] | array of object |  | Items, newest first. |
| `page` | [`PageResponse`](#pageresponse) | object |  | Pagination. |

### SaveItemRequest

Save request.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `contentId` | `string` | string | `string: min_len: 1 max_len: 128` | Content ID to save. |
| `note` | `string` | string | `string: max_len: 2000` | Optional private note (≤ 2,000 characters). |

### SaveItemResponse

The saved item.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `item` | [`SavedItem`](#saveditem) | object |  | The saved item as stored. |

### UnsaveItemRequest

Unsave request.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `contentId` | `string` | string | `string: min_len: 1 max_len: 128` | Content ID to remove from the saved list. |

### UnsaveItemResponse

Empty.

_No fields._

### RequestExportRequest

Empty.

_No fields._

### RequestExportResponse

Export handle.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `exportId` | `string` | string |  | Export identifier for GetExport. |
| `estimatedReadyAt` | `Timestamp` | string (RFC 3339, UTC) |  | Expected readiness; exports usually complete within a minute. |

### GetExportRequest

Export status request.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `exportId` | `string` | string | `string: min_len: 1 max_len: 64` | Export identifier from RequestExport. |

### GetExportResponse

Export status.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `status` | [`GetExportResponse.Status`](#getexportresponsestatus) | string (enum name) |  | Current state. |
| `downloadUrl` | `string` | string |  | Signed download URL, valid for `download_url_expires_at`; empty until READY. |
| `downloadUrlExpiresAt` | `Timestamp` | string (RFC 3339, UTC) |  | Expiry of the download URL. |
| `sizeBytes` | `int64` | string (decimal) |  | Size of the export in bytes when READY. |

### DeleteAccountRequest

Account deletion; requires an explicit confirmation phrase and, for
password accounts, the current password.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `confirmation` | `string` | string | `string: const: "DELETE"` | Must be exactly "DELETE". |
| `currentPassword` | `string` | string | `string: max_len: 256` | Current password; required unless the account is social-only. |

### DeleteAccountResponse

Deletion schedule.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `purgeBy` | `Timestamp` | string (RFC 3339, UTC) |  | Latest time by which personal data is purged. |

### PilotSession

One pilot sitting.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `id` | `string` | string |  | Session id (UUID). |
| `status` | `string` | string |  | consented or finished. |
| `roleBranch` | `string` | string |  | recruiter, hm, both, or empty until A1 is answered. |
| `instrumentVersion` | `string` | string |  | The instrument version this session answers. |
| `consentAt` | `Timestamp` | string (RFC 3339, UTC) |  | When consent was recorded. |
| `recordingOk` | `bool` | boolean |  | Whether the participant allowed the call to be recorded. |
| `surveyFinishedAt` | `Timestamp` | string (RFC 3339, UTC) |  | When the last survey section was submitted; unset until then. |
| `recordFinishedAt` | `Timestamp` | string (RFC 3339, UTC) |  | When the record part was marked done; unset until then. |
| `workflowFinishedAt` | `Timestamp` | string (RFC 3339, UTC) |  | When the workflow part was marked done; unset until then. |
| `finishedAt` | `Timestamp` | string (RFC 3339, UTC) |  | When the session was closed; unset until then. |
| `sectionsDone` | `string`[] | array of string |  | Section ids already submitted, in instrument order. |
| `nextSection` | `string` | string |  | The next section to show, or empty when the survey is complete. |

### GetPilotRequest

Request for the caller's pilot status; takes nothing.

_No fields._

### GetPilotResponse

Whether the caller may enter, and where they are.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `allowed` | `bool` | boolean |  | False for a member without the pilot flag who is not an admin. |
| `admin` | `bool` | boolean |  | True when the caller is an admin, who passes the gate regardless. |
| `instrumentVersion` | `string` | string |  | The instrument version a new session would answer. |
| `session` | [`PilotSession`](#pilotsession) | object |  | The caller's session, unset until StartPilot. |

### StartPilotRequest

Consent and the recording preference.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `consent` | `bool` | boolean |  | Required: the participant ticked the consent box. |
| `recordingOk` | `bool` | boolean |  | Optional: the call may be recorded. |

### StartPilotResponse

The opened or resumed session.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `session` | [`PilotSession`](#pilotsession) | object |  | The session as it now stands. |

### PilotScale

A labelled scale for a scale item.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `min` | `int32` | number |  | Lowest value offered. |
| `max` | `int32` | number |  | Highest value offered. |
| `minLabel` | `string` | string |  | Label under the lowest value. |
| `maxLabel` | `string` | string |  | Label under the highest value. |

### PilotDimension

One rating dimension of a rating_per_selected item.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `id` | `string` | string |  | Dimension id, the key used in the answer. |
| `label` | `string` | string |  | What the dimension asks. |
| `options` | `string`[] | array of string |  | The options offered. |

### PilotItem

One survey item as the participant sees it.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `id` | `string` | string |  | Item id (A1, C1, D7b). |
| `type` | `string` | string |  | single, multi, text, number, scale, single_from, rating_per_selected. |
| `prompt` | `string` | string |  | The question. |
| `help` | `string` | string |  | Help text under the question; empty when none. |
| `options` | `string`[] | array of string |  | Options for single and multi items. For single_from and rating_per_selected, the rows resolved from the source item's saved answer, in the order they were selected. |
| `maxSelect` | `int32` | number |  | Maximum selections for a multi item; 0 means no limit. |
| `required` | `bool` | boolean |  | Whether an answer is required to submit the section. |
| `scale` | [`PilotScale`](#pilotscale) | object |  | The scale for a scale item. |
| `dimensions` | [`PilotDimension`](#pilotdimension)[] | array of object |  | The dimensions for a rating_per_selected item. |
| `pilotOnly` | `bool` | boolean |  | True for the pilot-only closing items. |
| `sourceItem` | `string` | string |  | For single_from and rating_per_selected, the id of the multi item whose selection supplies the rows (C1 for C2 and C3), so a page holding both can draw the rows from the live selection before anything is saved. Empty for every other type. |

### PilotAnswer

One answer, with the per-item flag.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `itemId` | `string` | string | `string: min_len: 1 max_len: 8` | Item id. |
| `valueJson` | `string` | string | `string: max_len: 20000` | The answer as JSON, shaped by the item type: a string for single and single_from, an array of strings for multi, a string for text, a number for number and scale, and an object keyed by selected option with one value per dimension for rating_per_selected. The server validates the shape against the instrument. |
| `flagged` | `bool` | boolean |  | "This was unclear or didn't fit me." |
| `prompt` | `string` | string |  | The item's question text, filled on the admin read so a review reads as questions rather than ids. Ignored on submit. |
| `section` | `string` | string |  | The section the item belongs to, filled on the admin read. |
| `note` | `string` | string | `string: max_len: 4000` | A note the participant wrote while answering, for the owner to read; optional, kept on the answer's row (owner, 2026-11-09). |

### GetPilotSectionRequest

Request for one section.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `sectionId` | `string` | string | `string: min_len: 1 max_len: 2` | Section id (A to F, P). |

### GetPilotSectionResponse

One section with the caller's saved answers.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `id` | `string` | string |  | Section id. |
| `title` | `string` | string |  | Section title. |
| `intro` | `string` | string |  | Text shown above the items; the concept paragraph for section E. |
| `items` | [`PilotItem`](#pilotitem)[] | array of object |  | The items, filtered by the caller's branch, with resolved rows. |
| `answers` | [`PilotAnswer`](#pilotanswer)[] | array of object |  | Answers already saved for this section. |
| `index` | `int32` | number |  | One-based position of this section among those the caller will see. |
| `total` | `int32` | number |  | How many sections the caller will see. |
| `session` | [`PilotSession`](#pilotsession) | object |  | The session, so the page can show progress without a second call. |

### SubmitPilotSectionRequest

A section's answers.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `sectionId` | `string` | string | `string: min_len: 1 max_len: 2` | Section id. |
| `answers` | [`PilotAnswer`](#pilotanswer)[] | array of object | `repeated: max_items: 60` | Every answered item in the section. A required item left unanswered is refused with the item id in the message. |

### SubmitPilotSectionResponse

What to show next.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `session` | [`PilotSession`](#pilotsession) | object |  | The session as it now stands, with sections_done and next_section. |
| `ended` | `bool` | boolean |  | True when A1 routed the caller out of the survey ("none of these"). |

### GetPilotRecordRequest

Request for the match record; takes nothing.

_No fields._

### GetPilotRecordResponse

The mocked match record and the caller's comments.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `recordJson` | `string` | string |  | The record as JSON: header, legend, ten rows and footer, in the shape documented in services/api/internal/pilot/data. Rendered by the site; never edited by a participant. |
| `comments` | [`PilotComment`](#pilotcomment)[] | array of object |  | The caller's comments on the record, by target. |
| `recordVersion` | `string` | string |  | The record version, for the export. |

### GetPilotWorkflowRequest

Request for the workflow; takes nothing.

_No fields._

### PilotWorkflowNode

One node of the company hiring workflow.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `id` | `string` | string |  | Node id (C-01 to C-26). |
| `phase` | `string` | string |  | Phase id (A to E). |
| `name` | `string` | string |  | Node name. |
| `owner` | `string` | string |  | Who owns the node. |
| `summary` | `string` | string |  | One or two sentences on what happens there. |
| `decision` | `bool` | boolean |  | True for a decision point. |
| `open` | `bool` | boolean |  | True when the node's existence is open pending the pilot. |

### PilotWorkflowPhase

One phase of the workflow.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `id` | `string` | string |  | Phase id. |
| `title` | `string` | string |  | Phase title. |

### GetPilotWorkflowResponse

The company workflow and the caller's comments.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `intro` | `string` | string |  | Text shown above the chart. |
| `prompts` | `string`[] | array of string |  | Revision 2's six prompts; empty from revision 3, whose questions live in workflow_json. |
| `phases` | [`PilotWorkflowPhase`](#pilotworkflowphase)[] | array of object |  | The five phases. |
| `nodes` | [`PilotWorkflowNode`](#pilotworkflownode)[] | array of object |  | The nodes, in order. |
| `comments` | [`PilotComment`](#pilotcomment)[] | array of object |  | The caller's comments, by target. |
| `workflowVersion` | `string` | string |  | The workflow revision, for the export. |
| `workflowJson` | `string` | string |  | The workflow as the embedded JSON file (revision 3 and later), rendered by the site; phases and nodes above are kept for readers of revision 2. |

### PilotComment

One comment on a target.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `targetKind` | `string` | string |  | record_row, record_general, workflow_node, workflow_outcomes, workflow_phase, workflow_missing, workflow_general. |
| `targetId` | `string` | string |  | r1..r10; C-01..C-26; a phase question (A-merge, B-owner); a missing step (A-1); overview, candidate or holds; or empty. |
| `body` | `string` | string |  | The comment; may be empty on a workflow step that carries only an answer. |
| `updatedAt` | `Timestamp` | string (RFC 3339, UTC) |  | When it was last saved. |
| `answer` | `string` | string |  | On a workflow step: matches, differs or absent. Empty elsewhere. |

### UpsertPilotCommentRequest

A comment to save or replace.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `targetKind` | `string` | string | `string: min_len: 1 max_len: 32` | record_row, record_general, workflow_node, workflow_outcomes, workflow_phase, workflow_missing, workflow_general. |
| `targetId` | `string` | string | `string: max_len: 16` | The target within the kind; validated against the record or the workflow. Empty for the record's general box. |
| `body` | `string` | string | `string: max_len: 4000` | The comment. Empty with an empty answer removes an existing comment. |
| `answer` | `string` | string | `string: in: "" in: "matches" in: "differs" in: "absent"` | On a workflow step: matches, differs or absent. Ignored for other kinds. The site sends the stored body and answer together, so a click on the answer never wipes the comment and vice versa. |

### UpsertPilotCommentResponse

The saved comment, or empty when it was removed.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `comment` | [`PilotComment`](#pilotcomment) | object |  | The comment as stored; unset when removed. |

### MarkPilotPartRequest

Which reading part is done.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `part` | `string` | string | `string: in: "record" in: "workflow"` | record or workflow. |

### MarkPilotPartResponse

The session after the mark.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `session` | [`PilotSession`](#pilotsession) | object |  | The session as it now stands. |

### FinishPilotRequest

Request to close the session; takes nothing.

_No fields._

### FinishPilotResponse

The closed session.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `session` | [`PilotSession`](#pilotsession) | object |  | The session as it now stands. |

### ListPilotSessionsRequest

Request for the session list; takes nothing.

_No fields._

### PilotSessionSummary

One row of the admin session list.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `session` | [`PilotSession`](#pilotsession) | object |  | The session. |
| `memberId` | `string` | string |  | Participant's member id. |
| `name` | `string` | string |  | Participant's display name. |
| `email` | `string` | string |  | Participant's email. |
| `measuredMinutes` | `int32` | number |  | Minutes between the first section opened and the last submitted, measured server-side; 0 until the survey is complete. |
| `selfReportedMinutes` | `int32` | number |  | What the participant said it took; 0 until answered. |
| `commentCount` | `int32` | number |  | How many comments the participant left. |
| `flagCount` | `int32` | number |  | How many items the participant flagged. |
| `reviewStatus` | `string` | string |  | The owner's curation judgement: unreviewed, reviewed or excluded. |
| `reviewNote` | `string` | string |  | Why, when excluded or worth a word when reviewed. |
| `reviewedAt` | `Timestamp` | string (RFC 3339, UTC) |  | When the judgement was last set. |

### ListPilotSessionsResponse

Every pilot session, newest first.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `sessions` | [`PilotSessionSummary`](#pilotsessionsummary)[] | array of object |  | The sessions. |
| `instrumentVersion` | `string` | string |  | The instrument version currently fielded. |

### GetPilotSessionRequest

Request for one session.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `sessionId` | `string` | string | `string: min_len: 1 max_len: 64` | Session id. |

### PilotSectionEvent

One section open or submit instant.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `section` | `string` | string |  | Section id. |
| `event` | `string` | string |  | opened or submitted. |
| `at` | `Timestamp` | string (RFC 3339, UTC) |  | When. |

### GetPilotSessionResponse

One session in full.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `summary` | [`PilotSessionSummary`](#pilotsessionsummary) | object |  | The summary row. |
| `answers` | [`PilotAnswer`](#pilotanswer)[] | array of object |  | Every answer with its flag, in instrument order. |
| `comments` | [`PilotComment`](#pilotcomment)[] | array of object |  | Every comment, by target. |
| `events` | [`PilotSectionEvent`](#pilotsectionevent)[] | array of object |  | Section open and submit instants, oldest first. |
| `notes` | [`PilotNote`](#pilotnote)[] | array of object |  | The owner's notes on this session, by target. |

### ExportPilotRequest

Which table to export.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `table` | `string` | string | `string: in: "sessions" in: "answers" in: "comments" in: "notes"` | sessions, answers, comments or notes. |

### ExportPilotResponse

A CSV export.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `csv` | `string` | string |  | CSV with a header row. Participants appear as P-NN codes assigned by session order, never by name or address. |
| `rowCount` | `int32` | number |  | Rows in csv, excluding the header. |

### DeletePilotSessionRequest

Which session to delete.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `sessionId` | `string` | string | `string: min_len: 1 max_len: 64` | Session id (UUID). |

### DeletePilotSessionResponse

What was deleted.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `memberId` | `string` | string |  | Id of the member whose session was removed, so the page can say whose it was. |

### PilotNote

One owner's note on a pilot session or on something in it.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `targetKind` | `string` | string |  | session, item, record_row, record_general, workflow_node, workflow_missing or workflow_general. |
| `targetId` | `string` | string |  | The item id, row id or node id; empty for the session and the general kinds. |
| `body` | `string` | string |  | The note. |
| `updatedAt` | `Timestamp` | string (RFC 3339, UTC) |  | When it was last saved. |
| `author` | `string` | string |  | Who saved it, as a display name. |

### UpsertPilotNoteRequest

A note to save or replace.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `sessionId` | `string` | string | `string: min_len: 1 max_len: 64` | Session id (UUID). |
| `targetKind` | `string` | string | `string: in: "session" in: "item" in: "record_row" in: "record_general" in: "workflow_node" in: "workflow_missing" in: "workflow_general"` | See PilotNote.target_kind. |
| `targetId` | `string` | string | `string: max_len: 32` | See PilotNote.target_id. |
| `body` | `string` | string | `string: max_len: 8000` | The note; empty removes it. |

### UpsertPilotNoteResponse

The stored note.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `updatedAt` | `Timestamp` | string (RFC 3339, UTC) |  | When it was saved; unset when the note was removed. |
| `removed` | `bool` | boolean |  | True when an empty body removed the note. |

### SetPilotSessionReviewRequest

The owner's judgement on a session.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `sessionId` | `string` | string | `string: min_len: 1 max_len: 64` | Session id (UUID). |
| `status` | `string` | string | `string: in: "unreviewed" in: "reviewed" in: "excluded"` | unreviewed, reviewed or excluded. |
| `note` | `string` | string | `string: max_len: 2000` | The reason; required when excluding. |

### SetPilotSessionReviewResponse

The session after the judgement.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `summary` | [`PilotSessionSummary`](#pilotsessionsummary) | object |  | The summary row as it now reads. |

### GetPmDataManifestRequest

Asks for the manifest; takes nothing.

_No fields._

### GetPmDataManifestResponse

What the calling token can read, and how.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `token` | [`PmDataToken`](#pmdatatoken) | object |  | The token making this call. |
| `currentFormVersion` | `string` | string |  | The form version the survey serves today. |
| `currentConsentVersion` | `string` | string |  | The consent version the survey serves today. |
| `formVersions` | `string`[] | array of string |  | Every form version among the respondents the token can read. For a token that reads summaries only: those at least the minimum group size of accepted respondents answered. |
| `consentVersions` | `string`[] | array of string |  | Every consent version among the respondents the token can read, and for a token that reads summaries only those of the form versions listed. |
| `datasets` | [`PmDataDataset`](#pmdatadataset)[] | array of object |  | The datasets and the columns this token's rows carry, in the order a row carries them. A column whose scope the token lacks is not listed (the codebook describes every column, with its scope). |
| `counts` | [`PmDataCount`](#pmdatacount)[] | array of object |  | Respondents by scope and review status, for the token's scopes only. A token that reads summaries only is given the curated count, and not that when it is under the minimum group size. |
| `maxUpdatedAt` | `Timestamp` | string (RFC 3339, UTC) |  | When a respondent the token can read last changed; unset when it can read none, and for a token that reads summaries only when the scope holds fewer than the minimum group size. Pass it as `updated_since` next time. |
| `limits` | [`PmDataLimits`](#pmdatalimits) | object |  | The limits this API holds a caller to. |
| `codebookVersion` | `string` | string |  | The version of the codebook that describes these datasets, as GetPmCodebook reports it. A holder that keeps the codebook can tell from this when to read it again. |
| `summariesOnly` | `bool` | boolean |  | True for a token that holds `pmw.read.aggregate` and not `pmw.read.curated`: it reads summaries and never a row. Of this API it may call this method, GetPmCodebook, and QueryPm with `group_by`, at the curated scope. |

### PmDataToken

The calling token, without its secret.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `id` | `string` | string |  | The public id, the middle part of `cst_<id>_<secret>`. |
| `name` | `string` | string |  | The name the owner gave it. |
| `scopes` | `string`[] | array of string |  | The scopes it holds. |
| `expiresAt` | `Timestamp` | string (RFC 3339, UTC) |  | When it stops working. A caller should tell the owner in advance. |

### PmDataDataset

One dataset and its columns.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `name` | `string` | string |  | respondents, tasks, tools, time_split, open_answers or answers. |
| `columns` | `string`[] | array of string |  | Column names, from the dataset's view, in order; user_id first. Without `pmw.read.company`, all but company_name and company_key. |

### PmDataCount

How many respondents a scope holds at one review status.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `scope` | `string` | string |  | curated, usable or test. |
| `status` | `string` | string |  | accepted, hold, or unreviewed. |
| `respondents` | `int32` | number |  | Respondents at that scope and status. |

### PmDataLimits

The limits a caller is held to.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `defaultPageSize` | `int32` | number |  | Rows in a page when page_size is not given. |
| `maxPageSize` | `int32` | number |  | The largest page_size accepted. |
| `requestsPerMinute` | `int32` | number |  | Calls a token may make in a minute, across every method. |
| `exportsPerMinute` | `int32` | number |  | ExportPmDataset calls a token may make in a minute, within the above. |
| `maxRespondentIds` | `int32` | number |  | The most respondent_ids one request may name. |
| `maxResponseBytes` | `int32` | number |  | The largest response body, in bytes; past it, page or filter. |
| `maxSelectColumns` | `int32` | number |  | The most columns one QueryPm `select` may name. |
| `maxConditions` | `int32` | number |  | The most conditions (col, op, value) one QueryPm `where` may hold. |
| `maxConditionDepth` | `int32` | number |  | How deep QueryPm's and, or and not may nest. |
| `maxInValues` | `int32` | number |  | The most values one `in` or `nin` condition may list. |
| `maxOrderKeys` | `int32` | number |  | The most keys one QueryPm `order_by` may hold. |
| `maxQueryMillis` | `int32` | number |  | The longest one statement of a query may run, in milliseconds, before it is refused as too expensive. |
| `pageTokenSeconds` | `int32` | number |  | How long a QueryPm page token works after its query's `as_of`, in seconds. |
| `minGroupSize` | `int32` | number |  | The fewest respondents a group of a grouped query may hold and still be part of the answer. The server's setting; never under 3. |
| `maxGroupKeys` | `int32` | number |  | The most keys one QueryPm `group_by` may hold. |
| `maxMeasures` | `int32` | number |  | The most measures one grouped query may ask for. |
| `maxLimitPerGroup` | `int32` | number |  | The largest `limit_per_group` accepted. |
| `maxBinEdges` | `int32` | number |  | The most edges one `bins` group key may list. |
| `maxPartitionKeys` | `int32` | number |  | The most columns one `partition_by` may name. |

### ListPmRespondentsRequest

Asks for a page of respondents.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `scope` | `string` | string | `string: in: "" in: "curated" in: "usable" in: "test" in: "synthetic"` | curated (accepted responses, the default), usable (also unreviewed and held ones) or test (test runs only, and the one scope that holds them; `synthetic` is accepted as its old name). Refused with permission_denied when the token lacks the scope. |
| `updatedSince` | `Timestamp` | string (RFC 3339, UTC) |  | Only respondents changed after this moment; unset for all of them. A response changes when the owner judges it or moves it between the real and test lanes. |
| `formVersion` | `string` | string | `string: max_len: 64` | Only respondents who answered this form version; empty for all. |
| `pageSize` | `int32` | number | `int32: lte: 500 gte: 0` | Rows wanted, up to 500; 0 means 100. |
| `pageToken` | `string` | string | `string: max_len: 256` | `next_page_token` from the page before; empty for the first page. |

### ListPmRespondentsResponse

A page of respondents.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `rows` | [`google.protobuf.Struct`](#googleprotobufstruct)[] | array of object |  | One object per respondent, keyed by the respondents dataset's column names, oldest change first. |
| `nextPageToken` | `string` | string |  | Pass back as `page_token` for the next page; empty on the last. |
| `rowCount` | `int32` | number |  | Rows in this page. |

### GetPmRespondentRequest

Asks for one respondent.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `respondentId` | `string` | string | `string: min_len: 1 max_len: 40` | The respondent's id, as every dataset's user_id column carries it. |

### GetPmRespondentResponse

One respondent in full.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `respondent` | [`google.protobuf.Struct`](#googleprotobufstruct) | object |  | The respondents row with `tasks`, `tools`, `time_split` and `open_answers` nested under it: one element of the `all` export. A task the respondent added themselves has `is_added` true. |

### ExportPmDatasetRequest

Asks for a dataset as a file.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `dataset` | `string` | string | `string: in: "respondents" in: "tasks" in: "tools" in: "time_split" in: "open_answers" in: "answers" in: "all"` | respondents, tasks, tools, time_split, open_answers, answers (every part of a response, one row per answer), or all (one JSON document, one object per respondent with every dataset nested). |
| `scope` | `string` | string | `string: in: "" in: "curated" in: "usable" in: "test" in: "synthetic"` | curated (the default), usable or test, as in ListPmRespondents. |
| `respondentIds` | `string`[] | array of string | `repeated: max_items: 1000 items: string: max_len: 40` | Limit to these respondents, up to 1,000; empty for all of them. |
| `format` | `string` | string | `string: in: "" in: "csv" in: "json"` | csv or json. Empty means csv, or json for `all`, which has no CSV form. A CSV cell of free text that starts with = + - or @ is given a leading apostrophe so a spreadsheet does not run it; JSON carries every value exactly. |

### ExportPmDatasetResponse

A dataset as a file.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `contentType` | `string` | string |  | text/csv or application/json. |
| `filename` | `string` | string |  | A suggested file name. |
| `data` | `bytes` | string (base64) |  | The file's bytes; base64 in a JSON response. |
| `rowCount` | `int32` | number |  | Data rows in the file (CSV), or objects in the array (JSON). |

### GetPmInstrumentRequest

Asks for a stored instrument.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `formVersion` | `string` | string | `string: max_len: 64` | The form version; empty for the newest one stored. |

### GetPmInstrumentResponse

An instrument as it was served.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `formVersion` | `string` | string |  | The form version this is. |
| `consentVersion` | `string` | string |  | The consent version served with it. |
| `definition` | [`google.protobuf.Struct`](#googleprotobufstruct) | object |  | The whole instrument as the survey page was given it: sections, tasks, tools, the time split, questions and the consent text. |
| `firstServedAt` | `Timestamp` | string (RFC 3339, UTC) |  | When a response was first stored under this version. |

### ListPmRemovalsRequest

Asks which ids have left a scope.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `scope` | `string` | string | `string: in: "" in: "curated" in: "usable" in: "test" in: "synthetic"` | curated (the default), usable or test: the scope the caller holds copies from. Refused with permission_denied when the token lacks it. |
| `since` | `Timestamp` | string (RFC 3339, UTC) |  | Only removals after this moment; unset for all of them. |
| `pageSize` | `int32` | number | `int32: lte: 500 gte: 0` | Rows wanted, up to 500; 0 means 100. |
| `pageToken` | `string` | string | `string: max_len: 256` | `next_page_token` from the page before; empty for the first page. |

### ListPmRemovalsResponse

A page of removals.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `rows` | [`google.protobuf.Struct`](#googleprotobufstruct)[] | array of object |  | One object per id: `user_id`, `removed_at`, and `reason`, which is `withdrawn` (deleted at the respondent's request) or `out_of_scope` (still stored, no longer readable at this scope). Oldest first. |
| `nextPageToken` | `string` | string |  | Pass back as `page_token` for the next page; empty on the last. |
| `rowCount` | `int32` | number |  | Rows in this page. |

### GetPmCodebookRequest

Asks for the codebook.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `formVersion` | `string` | string | `string: max_len: 64` | The form version whose answer lists (roles, firm sizes, task ids and the rest) the columns give; empty for the one the survey serves now. Not found when no such version is stored or served. |
| `dataset` | `string` | string | `string: max_len: 32` | One dataset to describe; empty for all six. |
| `scope` | `string` | string | `string: in: "" in: "curated" in: "usable" in: "test" in: "synthetic"` | The scope the form versions' respondent counts are taken at: curated (the default), usable or test (`synthetic` is accepted as its old name). Refused with permission_denied when the token lacks the scope. |

### GetPmCodebookResponse

The codebook.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `codebookVersion` | `string` | string |  | Which codebook this is. It changes whenever a dataset gains or loses a column, or a column's type or rules change, so a cached copy can be checked. |
| `formVersion` | `string` | string |  | The form version the columns' answer lists come from. |
| `formVersions` | [`PmCodebookFormVersion`](#pmcodebookformversion)[] | array of object |  | Every form version stored, oldest first, then the one served now if no response has been stored under it yet. |
| `minGroupSize` | `int32` | number |  | The fewest respondents a group may hold before a grouped query hides its figures (PMD_MIN_GROUP_SIZE). |
| `datasets` | [`PmCodebookDataset`](#pmcodebookdataset)[] | array of object |  | The datasets asked for, in the manifest's order. |
| `items` | [`PmCodebookItem`](#pmcodebookitem)[] | array of object |  | Every item any form version has asked, by canonical id, in the order of the newest version that asks it. |

### PmCodebookFormVersion

One form version.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `formVersion` | `string` | string |  | The form version. |
| `consentVersion` | `string` | string |  | The consent version served with it. |
| `firstServedAt` | `Timestamp` | string (RFC 3339, UTC) |  | When a response was first stored under it; unset for the version served now before any response is stored under it, and always for a token that reads summaries only, for which it would say when one respondent answered. |
| `lastSubmittedAt` | `Timestamp` | string (RFC 3339, UTC) |  | When the last respondent at the request's scope submitted under it; unset when there are none, and for a token that reads summaries only when there are fewer than the minimum group size. |
| `respondents` | `int32` | number |  | Respondents at the request's scope who answered it. A token that reads summaries only is given no count under the minimum group size. |
| `current` | `bool` | boolean |  | Whether it is the version the survey serves now. |

### PmCodebookDataset

One dataset's columns.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `name` | `string` | string |  | The dataset's name, as ExportPmDataset takes it. |
| `description` | `string` | string |  | What one row is. |
| `columns` | [`PmCodebookColumn`](#pmcodebookcolumn)[] | array of object |  | Its columns, in the order a row carries them. |

### PmCodebookColumn

One column of a dataset.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `name` | `string` | string |  | The column's name, as rows and CSV headers carry it. |
| `type` | `string` | string |  | string, int, number, bool, time (RFC 3339, UTC) or enum. |
| `nullable` | `bool` | boolean |  | Whether a value can be null. An empty string is a value: a question asked and left blank. |
| `description` | `string` | string |  | What it holds. |
| `allowedValues` | `Value`[] | array of any JSON value |  | The values it can hold, when there is a fixed list, in the form's order. A value outside it is not an error, only nothing matches. |
| `ordered` | `bool` | boolean |  | Whether allowed_values has an order (a range, such as firm size) that comparisons and sorts follow rather than the alphabet. |
| `sortable` | `bool` | boolean |  | Whether rows can be sorted on it. |
| `filterable` | `bool` | boolean |  | Whether rows can be filtered on it. |
| `groupable` | `bool` | boolean |  | Whether rows can be grouped on it. Never for user_id or free text. |
| `operators` | `string`[] | array of string |  | The filter operators it takes. |
| `freeText` | `bool` | boolean |  | Whether it is text the respondent typed, which may name people or places and is never a group key. |
| `identifying` | `bool` | boolean |  | Whether it can identify a respondent or their firm on its own: true for company_name and company_key. |
| `scope` | `string` | string |  | The token scope needed to read it: `pmw.read.company` for an identifying column, `pmw.read.curated` for every other. A token without a column's scope gets its rows without that column. A token holding only `pmw.read.aggregate` reads no column as rows; in a grouped query it may name any column that is neither free text nor a company column. |
| `measures` | `string`[] | array of string |  | The measures a grouped query can take of it. |

### PmCodebookItem

One item the survey has asked, across every form version.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `canonicalId` | `string` | string |  | The id it keeps in every version and carries in every child dataset's canonical_id column: its kind and its id, as task.D01, tool.T01, time_split.S1, question.Q1 or profile.role. Never reused. |
| `kind` | `string` | string |  | task, tool, time_split, question or profile. |
| `versions` | [`PmCodebookItemVersion`](#pmcodebookitemversion)[] | array of object |  | The item in each form version from the first that asked it, oldest first, ending with a removed entry if a version dropped it. |

### PmCodebookItemVersion

One item as one form version asked it.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `formVersion` | `string` | string |  | The form version. |
| `itemId` | `string` | string |  | Its id in that version: task_id, tool_id, split_id, question_id or, for a profile field, its column. |
| `text` | `string` | string |  | What the respondent read; empty when removed. |
| `change` | `string` | string |  | Against the version before: added, same, reworded (its text, hours unit, options or product question differ), moved (only its section or group differs) or removed. |
| `sectionId` | `string` | string |  | For a task, its section's id. |
| `group` | `string` | string |  | For a task, the group it sits in; empty when none. |
| `hoursUnit` | `string` | string |  | For a task, what its hours are counted in. |
| `options` | `string`[] | array of string |  | For a profile field with a fixed list, the answers offered. |
| `asksProduct` | `bool` | boolean |  | For a tool, whether the form asks which product. |

### QueryPmRequest

Asks a question of one dataset.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `dataset` | `string` | string | `string: in: "respondents" in: "tasks" in: "tools" in: "time_split" in: "open_answers" in: "answers"` | respondents, tasks, tools, time_split, open_answers or answers. |
| `scope` | `string` | string | `string: in: "" in: "curated" in: "usable" in: "test" in: "synthetic"` | curated (the default), usable or test, as in ListPmRespondents. |
| `select` | `string`[] | array of string | `repeated: max_items: 60 items: string: min_len: 1 max_len: 80` | The columns wanted, in the order wanted, up to 60: the dataset's own, or on a child dataset `respondent.<column>` for a column of the respondents dataset (`respondent.years_pm`). Empty means every column of the dataset the token may read. |
| `where` | [`PmCondition`](#pmcondition) | object |  | Which rows; unset for all of them. |
| `orderBy` | [`PmOrderKey`](#pmorderkey)[] | array of object | `repeated: max_items: 6` | The order, up to six keys, most significant first. The server adds the row's own identity after them, so the order is always total: the same rows come back in the same order whatever the page size. |
| `limit` | `int32` | number | `int32: lte: 500 gte: 0` | Rows wanted in a page, up to 500; 0 means 100. |
| `pageToken` | `string` | string | `string: max_len: 16000` | `next_page_token` from the page before; empty for the first page. It works only with the query it came from (`limit` and `include_total` may change), the same scope and the same service token, for an hour after the query's `as_of`. |
| `includeTotal` | `bool` | boolean |  | True to have `total_count` in the response. |
| `formVersion` | `string` | string | `string: max_len: 64` | Only rows of this form version; empty for all. The same as a condition on `form_version`. |
| `groupBy` | `Value`[] | array of any JSON value | `repeated: max_items: 4` | What to group by, up to four keys; with it the answer is one row per group and `measures` is required. Each key is one of three forms. A column name, `"role"`, for a column the codebook marks `groupable`; on a child dataset `"respondent.<column>"` too. `{"col": "submitted_at", "bucket": "week"}` for a time: day, week (from Monday), month or quarter, in UTC; the key is the moment the bucket starts. `{"col": "hours", "bins": [0, 1, 5, 10, 20]}` for a number: the edges, rising, each bin holding its lower edge and not its upper; the key is a label such as `"1-5"`, `"<0"` or `">=20"`. Not with `select` or `partition_by`. |
| `measures` | [`PmMeasure`](#pmmeasure)[] | array of object | `repeated: max_items: 10` | What to work out for each group, up to ten. Only with `group_by`. |
| `having` | [`PmCondition`](#pmcondition) | object |  | Which groups to keep: a condition whose columns are the group keys and the measures' names. Only with `group_by`. It sees only groups large enough to be shown, so it cannot be used to learn about a small one. |
| `limitPerGroup` | `int32` | number | `int32: lte: 100 gte: 0` | Keeps only the first so many rows of each partition, in `order_by` order, 1 to 100; `order_by` is required with it. With `group_by` the partition is the first group key, so "the five most painful tasks for each role" is `group_by` role then task, ordered by the measure, with this at 5. Without `group_by` the partition is `partition_by`. |
| `partitionBy` | `string`[] | array of string | `repeated: max_items: 4 items: string: min_len: 1 max_len: 80` | For rows, not groups: the columns whose every combination of values gets its own first `limit_per_group` rows. Up to four columns, none of them free text. Not with `group_by`. |

### PmMeasure

One thing to work out for each group of a grouped query.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `fn` | `string` | string | `string: min_len: 1 max_len: 20` | count (rows, or with `col` rows where it has a value), count_respondents (distinct respondents; no `col`), sum, mean, min, max, median, p25, p75, p90, stddev (of a sample), share (the group's respondents over those of every group of at least the minimum group size, before `having` and `limit_per_group`, 0 to 1; no `col`), dist (how many rows hold each value, as an object) or mode (the most common value). The codebook lists the ones each column takes. A measure with a `col` is about the respondents who gave the column a value. It is null unless at least the minimum group size of the group's respondents did, count included. A dist names, and a mode is chosen from, only the values at least that many of the group's respondents gave. |
| `col` | `string` | string | `string: max_len: 80` | The column it is worked out from, named as in `select`. Empty for count_respondents and share, optional for count. |
| `as` | `string` | string | `string: min_len: 1 max_len: 41` | The name of the measure's column in the answer, written `as` in JSON: a lower-case letter, then up to forty of lower-case letters, digits and underscores. Not the name of a column of the dataset, and not the same as another measure's. |

### PmCondition

One condition on a row. Exactly one of four forms: `and`, `or`,
`not`, or `col` with `op`. They nest up to four deep, and one query
holds up to fifty of the `col` form.

Every condition is true or false, never unknown: a null matches no
comparison, so `ne`, `nin` and `not` do match it.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `and` | [`PmCondition`](#pmcondition)[] | array of object |  | True when every one of these is. |
| `or` | [`PmCondition`](#pmcondition)[] | array of object |  | True when any one of these is. |
| `not` | [`PmCondition`](#pmcondition) | object |  | True when this is not. |
| `col` | `string` | string | `string: max_len: 80` | The column to test: one of the dataset's, or on a child dataset `respondent.<column>`. The codebook says which columns can be filtered on, and which scope each needs. |
| `op` | `string` | string | `string: max_len: 20` | eq, ne, in, nin, lt, lte, gt, gte, between, is_null, not_null, contains or starts_with. The codebook lists the ones each column takes. `contains` and `starts_with` ignore case; the rest do not. |
| `value` | `Value` | any JSON value |  | What to compare with, typed as the column is: a string, a number, true or false, or a time as an RFC 3339 string. A list of up to 200 for `in` and `nin`, `[low, high]` for `between` (both ends included), and nothing for `is_null` and `not_null`. An enum the codebook marks `ordered` is compared by the place of the value in its `allowedValues`, not by its spelling. A time is compared to the second, as rows carry it: a fraction of a second is dropped from the stored time and from the value. |

### PmOrderKey

One key of an order.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `col` | `string` | string | `string: min_len: 1 max_len: 80` | The column to sort by, named as in `select`. |
| `dir` | `string` | string | `string: in: "" in: "asc" in: "desc"` | asc (the default) or desc. |
| `nulls` | `string` | string | `string: in: "" in: "last" in: "first"` | Where rows with no value go: last (the default) or first. |

### QueryPmResponse

One page of a query's answer.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `columns` | [`PmQueryColumn`](#pmquerycolumn)[] | array of object |  | The columns of every row, in order. |
| `rows` | [`google.protobuf.Struct`](#googleprotobufstruct)[] | array of object |  | One object per row, keyed by column name, in the order asked for. Every column is on every row: an empty text is "", a missing number or time is null. For a grouped query, one object per group: its keys, then its measures. |
| `rowCount` | `int32` | number |  | Rows in this page. |
| `totalCount` | `int32` | number |  | _(oneof `_total_count`)_ Rows the query matches in all, as of `as_of`; only when `include_total` was true. For a grouped query, the groups in the answer across every page: never a count of respondents, and never counting a group that was left out. |
| `nextPageToken` | `string` | string |  | Pass back as `page_token` for the next page; empty on the last. |
| `asOf` | `Timestamp` | string (RFC 3339, UTC) |  | The moment this query reads: the first page fixes it, and every later page leaves out any response that was stored, judged or corrected after it. |
| `snapshotHash` | `string` | string |  | A short hash of `as_of`, the scope, its respondents by review status and their form versions. A summary can cite it to say what it was worked out from. It is the same on every page of a query unless a response the scope holds changed or left after `as_of`. |
| `warnings` | `string`[] | array of string |  | Things the caller should know that are not errors: a value no answer can hold, or responses that changed while paging. |
| `suppression` | [`PmSuppression`](#pmsuppression) | object |  | For a grouped query: what was left out to keep any one respondent from being told apart. Unset for a query of rows. |

### PmSuppression

What a grouped query left out. A group of fewer than `k` respondents
is never in the answer: not its measures, and not its keys, which
would say that somebody answered exactly so.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `k` | `int32` | number |  | The minimum group size the answer was held to. |
| `suppressedGroups` | `int32` | number |  | How many groups were left out for holding fewer than `k` respondents, told to a token that reads rows when those groups hold at least `k` respondents between them. 0 when they hold fewer, as when none was left out: the count is a figure about the respondents left out, and is held to the rule every other figure is. Always 0 for a token that reads summaries only: a key's possible values are a short list the codebook gives, so a count of the ones not shown says which of them a few respondents hold. Always 0 when `too_few` is true. |
| `tooFew` | `bool` | boolean |  | True when fewer than `k` respondents match the query as a whole, none included. Then the answer has no rows, and says nothing more: not how many groups there were, and not whether anyone matched. For a token that reads summaries only it is also true when `k` or more match and no group of them holds `k`: told apart, that empty answer would say small groups exist. |

### PmQueryColumn

One column of a query's answer.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `name` | `string` | string |  | The column's name, as asked for. |
| `type` | `string` | string |  | string, int, number, bool, time or enum, as the codebook has it; for a `dist` measure, object. |

### GetPmWorkflowFormRequest

Asks for the current instrument.

_No fields._

### GetPmWorkflowFormResponse

The current instrument.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `formVersion` | `string` | string |  | Instrument version. Posted back with the answers; a response to an older version is refused so answers never pool across wordings. |
| `consentVersion` | `string` | string |  | Consent text version, posted back the same way. |
| `consentParagraphs` | `string`[] | array of string |  | Consent text, one paragraph per entry, shown before the form. |
| `sections` | [`PmwSection`](#pmwsection)[] | array of object |  | The workflow sections in display order. |
| `tools` | [`PmwTool`](#pmwtool)[] | array of object |  | The tools table rows. |
| `timeSplits` | [`PmwTimeSplitRow`](#pmwtimesplitrow)[] | array of object |  | The time split rows. |
| `questions` | [`PmwQuestion`](#pmwquestion)[] | array of object |  | The open questions in display order. |
| `profileOptions` | [`PmwProfileOptions`](#pmwprofileoptions) | object |  | Choices for the optional profile fields. |
| `collectContact` | `bool` | boolean |  | Whether the form shows the optional follow-up email box. |
| `companyQuestion` | [`PmwCompanyQuestion`](#pmwcompanyquestion) | object |  | The company question, the one answer the form requires. |

### PmwCompanyQuestion

The company question as the form shows it (FSD FR-PMW-20). Part of
the instrument, so a form version's stored definition records what
was asked and within what limits. The rule a name is held to is the
api's (the browser applies the same one so a problem shows beside the
field): letters, digits, spaces and & ' . , - / ( ) +, starting with
a letter or a digit, and not a way of declining to answer.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `label` | `string` | string |  | The field's label. |
| `help` | `string` | string |  | The line of help under the field. |
| `minLength` | `int32` | number |  | Fewest characters a name may have, after cleaning. |
| `maxLength` | `int32` | number |  | Most characters a name may have, after cleaning. |

### PmwSection

One workflow section, such as "Every week".

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `id` | `string` | string |  | Stable id: daily, weekly, monthly, lifecycle or annual. |
| `title` | `string` | string |  | Heading shown on the page. |
| `intro` | `string` | string |  | One paragraph of guidance under the heading. |
| `hoursUnit` | `string` | string |  | What the hours box means in this section, such as "hours per week". |
| `groups` | [`PmwTaskGroup`](#pmwtaskgroup)[] | array of object |  | Task groups in display order. A group with an empty label is shown without a sub-heading. |
| `addedTaskSlots` | `int32` | number |  | How many "add a task" rows the form offers in this section. |

### PmwTaskGroup

A labelled group of tasks inside a section, such as "Monday: plan the week".

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `label` | `string` | string |  | Sub-heading; empty for an unlabelled group. |
| `tasks` | [`PmwTask`](#pmwtask)[] | array of object |  | Tasks in display order. |

### PmwTask

One draft task the respondent marks up.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `id` | `string` | string |  | Stable id, such as W03. Never reused for a different wording. |
| `text` | `string` | string |  | The draft task as written. |

### PmwTool

One row of the tools table.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `id` | `string` | string |  | Stable id, such as T04. |
| `name` | `string` | string |  | Category shown to the respondent. |
| `asksProduct` | `bool` | boolean |  | Whether the row asks which product the respondent uses. |

### PmwTimeSplitRow

One row of the time split table.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `id` | `string` | string |  | Stable id, such as S3. |
| `name` | `string` | string |  | Activity shown to the respondent. |

### PmwQuestion

One open question.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `id` | `string` | string |  | Stable id, such as Q1. |
| `text` | `string` | string |  | The question as shown. |

### PmwProfileOptions

Choices for the profile fields. Every profile field is optional.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `roles` | `string`[] | array of string |  | Role choices. |
| `firmSizes` | `string`[] | array of string |  | Firm size bands, in people. |
| `yearsPm` | `string`[] | array of string |  | Years-as-a-PM bands. |
| `jobSizes` | `string`[] | array of string |  | Typical job size bands, in dollars. |

### PmwProfile

The optional profile.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `role` | `string` | string | `string: max_len: 80` | One of PmwProfileOptions.roles, or empty. |
| `roleOther` | `string` | string | `string: max_len: 80` | Free text when role is "Other". |
| `firmSize` | `string` | string | `string: max_len: 40` | One of PmwProfileOptions.firm_sizes, or empty. |
| `yearsPm` | `string` | string | `string: max_len: 40` | One of PmwProfileOptions.years_pm, or empty. |
| `activeJobs` | `int32` | number | `int32: lte: 100 gte: 0` | _(oneof `_active_jobs`)_ Active jobs right now; unset when not given. |
| `jobSize` | `string` | string | `string: max_len: 40` | One of PmwProfileOptions.job_sizes, or empty. |
| `jobTypes` | `string` | string | `string: max_len: 200` | Typical job types, free text. |
| `support` | `string` | string | `string: max_len: 200` | Who supports the respondent, free text. |
| `company` | `string` | string | `string: max_len: 400` | The company the respondent works for. Required on a submission, and held to the rule PmwCompanyQuestion describes; a response without one, or with one the rule refuses, is refused with the reason. On a stored response it is the name as given and cleaned, or empty for a response to a form version before the question existed. |

### PmwTaskAnswer

The respondent's mark-up of one draft task, or of a task they added.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `taskId` | `string` | string | `string: max_len: 8` | A PmwTask id. Empty on an added task. |
| `kcr` | `string` | string | `string: in: "" in: "keep" in: "change" in: "remove"` | keep, change, remove, or empty when not marked. |
| `frequency` | `string` | string | `string: max_len: 120` | How often or which day, free text. |
| `hours` | `double` | number | `double: lte: 200.0 gte: 0.0` | _(oneof `_hours`)_ Hours in the section's hours_unit; unset when not given. |
| `tools` | `string` | string | `string: max_len: 300` | Tools used, free text. |
| `pain` | `int32` | number | `int32: lte: 5 gte: 0` | Pain level 1 (easy) to 5 (painful); 0 when not given. |
| `note` | `string` | string | `string: max_len: 2000` | The respondent's note on this task. |

### PmwAddedTask

A task the respondent added because the draft missed it.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `sectionId` | `string` | string | `string: max_len: 20` | The PmwSection id it was added to. |
| `text` | `string` | string | `string: min_len: 1 max_len: 500` | The task as the respondent wrote it. |
| `answer` | [`PmwTaskAnswer`](#pmwtaskanswer) | object |  | The same mark-up a draft task gets; its task_id is ignored. |

### PmwToolAnswer

One row of the tools table, or a tool the respondent added.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `toolId` | `string` | string | `string: max_len: 8` | A PmwTool id; empty for an added tool. |
| `name` | `string` | string | `string: max_len: 120` | Name of an added tool; ignored for a listed one. |
| `uses` | `string` | string | `string: in: "" in: "yes" in: "no"` | yes, no, or empty when not answered. |
| `product` | `string` | string | `string: max_len: 120` | Which product, when the row asks. |
| `usedFor` | `string` | string | `string: max_len: 300` | What the respondent uses it for. |
| `hours` | `double` | number | `double: lte: 200.0 gte: 0.0` | _(oneof `_hours`)_ Hours per week; unset when not given. |
| `frustration` | `string` | string | `string: max_len: 1000` | What frustrates the respondent about it. |

### PmwTimeSplitAnswer

One row of the time split.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `splitId` | `string` | string | `string: max_len: 8` | A PmwTimeSplitRow id. |
| `percent` | `int32` | number | `int32: lte: 100 gte: 0` | Percent of a typical week. |

### PmwOpenAnswer

The answer to one open question.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `questionId` | `string` | string | `string: max_len: 8` | A PmwQuestion id. |
| `text` | `string` | string | `string: max_len: 5000` | The answer. |

### SubmitPmWorkflowRequest

One complete response.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `consent` | `bool` | boolean | `bool: const: true` | Must be true: the respondent ticked the consent box. |
| `formVersion` | `string` | string | `string: min_len: 1 max_len: 40` | The form_version the page was rendered from. |
| `consentVersion` | `string` | string | `string: min_len: 1 max_len: 40` | The consent_version the respondent agreed to. |
| `profile` | [`PmwProfile`](#pmwprofile) | object |  | The optional profile. |
| `taskAnswers` | [`PmwTaskAnswer`](#pmwtaskanswer)[] | array of object | `repeated: max_items: 200` | Mark-up of the draft tasks; tasks left untouched may be omitted. |
| `addedTasks` | [`PmwAddedTask`](#pmwaddedtask)[] | array of object | `repeated: max_items: 30` | Tasks the respondent added. |
| `toolAnswers` | [`PmwToolAnswer`](#pmwtoolanswer)[] | array of object | `repeated: max_items: 30` | Tools table rows, listed and added. |
| `timeSplits` | [`PmwTimeSplitAnswer`](#pmwtimesplitanswer)[] | array of object | `repeated: max_items: 20` | The time split. |
| `timeSplitOther` | `string` | string | `string: max_len: 120` | Label the respondent gave the "Other" time split row. |
| `openAnswers` | [`PmwOpenAnswer`](#pmwopenanswer)[] | array of object | `repeated: max_items: 20` | Answers to the open questions. |
| `notes` | `string` | string | `string: max_len: 10000` | Anything else the respondent wants to say. |
| `contactEmail` | `string` | string | `string: max_len: 200` | Optional follow-up address. Stored apart from the answers. |
| `wantsFollowup` | `bool` | boolean |  | Whether the respondent is open to a follow-up conversation. |
| `turnstileToken` | `string` | string | `string: max_len: 2048` | Cloudflare Turnstile response token. |
| `startedAtMs` | `int64` | string (decimal) | `int64: gte: 0` | When the page was opened, in Unix milliseconds, so the time taken can be recorded and an instant submission treated as a bot. |
| `website` | `string` | string | `string: max_len: 200` | Honeypot. A hidden field no person sees; anything in it marks the submission as automated. |
| `synthetic` | `bool` | boolean |  | A test run (the survey's ?test=1 link, or an agent's run): stored as a test, kept out of every real dataset, and exported only under the test scope. A test run carrying a bot-check token is verified like any response; one without a token is not challenged and is capped per address instead. |

### SubmitPmWorkflowResponse

The stored response's id.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `respondentId` | `string` | string |  | The respondent's anonymous id, such as pmw_7f3k9q2m4x8c. Shown to the respondent so they can ask for their response to be removed. |

### PmwResponseSummary

One row of the admin list.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `respondentId` | `string` | string |  | Anonymous respondent id. |
| `submittedAt` | `Timestamp` | string (RFC 3339, UTC) |  | When the response was submitted. |
| `formVersion` | `string` | string |  | Instrument version answered. |
| `role` | `string` | string |  | Role as given, or empty. |
| `firmSize` | `string` | string |  | Firm size as given, or empty. |
| `reviewStatus` | `string` | string |  | Current review status: empty (not reviewed), accepted, hold or excluded. |
| `reviewReason` | `string` | string |  | Why it was excluded, when it was. |
| `answeredTasks` | `int32` | number |  | How many draft and added tasks carry any answer. |
| `secondsToComplete` | `int32` | number |  | Seconds from opening the page to submitting. |
| `hasContact` | `bool` | boolean |  | Whether a follow-up email was left. |
| `synthetic` | `bool` | boolean |  | Whether this is a test run (submitted through the test link or an agent, or marked as a test by the owner). |
| `company` | `string` | string |  | The company as given and cleaned, or as the owner corrected it. Empty for a response to a form version before the question existed. |
| `companyKey` | `string` | string |  | The key the company groups under: lower-case words joined by hyphens, worked out by the api from the name. |

### PmwCompanyCount

One company among the listed responses.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `companyKey` | `string` | string |  | The grouping key. |
| `company` | `string` | string |  | The name most of its responses gave. |
| `count` | `int32` | number |  | How many responses it has in the lane. |

### PmwStatusCount

One count per review status.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `status` | `string` | string |  | Review status; empty means not reviewed. |
| `count` | `int32` | number |  | Responses with that status. |

### ListPmWorkflowResponsesRequest

Asks for the response list.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `reviewStatus` | `string` | string | `string: in: "" in: "all" in: "unreviewed" in: "accepted" in: "hold" in: "excluded"` | Only responses with this status; "all" or empty for every status, "unreviewed" for those not yet reviewed. |
| `includeSynthetic` | `bool` | boolean |  | Real responses and test runs together, test runs flagged. The console lists one or the other instead (test_runs). |
| `testRuns` | `bool` | boolean |  | Test runs only, instead of real responses. The counts stay those of the real responses. |
| `companyKey` | `string` | string | `string: max_len: 200` | Only responses from this company, by grouping key. Empty for every company. |

### ListPmWorkflowResponsesResponse

The response list.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `responses` | [`PmwResponseSummary`](#pmwresponsesummary)[] | array of object |  | Responses, newest first, at most 500. |
| `counts` | [`PmwStatusCount`](#pmwstatuscount)[] | array of object |  | Counts per status across every non-synthetic response. |
| `statuses` | `string`[] | array of string |  | The status vocabulary, in the order a form should offer it. |
| `reasons` | `string`[] | array of string |  | The exclusion reasons, in the order a form should offer them. |
| `companies` | [`PmwCompanyCount`](#pmwcompanycount)[] | array of object |  | The companies in the lane asked for (real responses, or test runs), whatever their status, most responses first. Not narrowed by company_key, so the list can offer the other companies. |

### GetPmWorkflowResponseRequest

Asks for one response.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `respondentId` | `string` | string | `string: min_len: 1 max_len: 40` | Anonymous respondent id. |

### PmwStoredTaskAnswer

One stored task answer with the task text it answered.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `taskId` | `string` | string |  | Task id; X01, X02 and so on for added tasks. |
| `sectionId` | `string` | string |  | Section id. |
| `taskText` | `string` | string |  | The task text as the respondent saw or wrote it. |
| `added` | `bool` | boolean |  | Whether the respondent added this task. |
| `answer` | [`PmwTaskAnswer`](#pmwtaskanswer) | object |  | The answer. |

### PmwReviewEvent

One judgement in a response's review history.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `status` | `string` | string |  | Status set. |
| `reason` | `string` | string |  | Exclusion reason, when there is one. |
| `note` | `string` | string |  | Curator's note. |
| `createdAt` | `Timestamp` | string (RFC 3339, UTC) |  | When it was set. |
| `reviewerEmail` | `string` | string |  | Who set it. |
| `kind` | `string` | string |  | review for a curation judgement; test or real when the response was marked as a test run or as a real response, with status and reason the verdict it already had. |

### GetPmWorkflowResponseResponse

One response in full.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `summary` | [`PmwResponseSummary`](#pmwresponsesummary) | object |  | The list row. |
| `profile` | [`PmwProfile`](#pmwprofile) | object |  | The profile. |
| `tasks` | [`PmwStoredTaskAnswer`](#pmwstoredtaskanswer)[] | array of object |  | Task answers, draft and added, in instrument order. |
| `tools` | [`PmwToolAnswer`](#pmwtoolanswer)[] | array of object |  | Tools table rows, listed and added; added tools carry their name. |
| `timeSplits` | [`PmwTimeSplitAnswer`](#pmwtimesplitanswer)[] | array of object |  | The time split. |
| `timeSplitOther` | `string` | string |  | Label of the "Other" time split row. |
| `openAnswers` | [`PmwOpenAnswer`](#pmwopenanswer)[] | array of object |  | Open answers. |
| `notes` | `string` | string |  | Free notes. |
| `reviewNote` | `string` | string |  | Current curator's note. |
| `history` | [`PmwReviewEvent`](#pmwreviewevent)[] | array of object |  | Every judgement, newest first. |
| `contactEmail` | `string` | string |  | Follow-up email, when one was left. Shown here and nowhere else. |
| `wantsFollowup` | `bool` | boolean |  | Whether the respondent is open to a follow-up conversation. |
| `consentVersion` | `string` | string |  | Consent version agreed to. |

### SetPmWorkflowReviewRequest

Records a judgement.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `respondentId` | `string` | string | `string: min_len: 1 max_len: 40` | Anonymous respondent id. |
| `status` | `string` | string | `string: in: "" in: "accepted" in: "hold" in: "excluded"` | accepted, hold, excluded, or empty to return it to not reviewed. |
| `reason` | `string` | string | `string: in: "" in: "duplicate" in: "spam" in: "off_topic" in: "identifying_content" in: "other"` | Required with excluded: duplicate, spam, off_topic, identifying_content or other. |
| `note` | `string` | string | `string: max_len: 2000` | Curator's note. Never exported. |

### SetPmWorkflowReviewResponse

The response's row after the judgement.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `summary` | [`PmwResponseSummary`](#pmwresponsesummary) | object |  | The updated list row. |

### ExportPmWorkflowDatasetRequest

Asks for a dataset.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `dataset` | `string` | string | `string: in: "respondents" in: "tasks" in: "tools" in: "time_split" in: "open_answers" in: "answers" in: "all"` | respondents, tasks, tools, time_split, open_answers, answers (each CSV; answers is every part of a response, one row per answer), or all (one JSON document, one object per user_id). |
| `scope` | `string` | string | `string: in: "" in: "curated" in: "usable" in: "everything" in: "test"` | curated (accepted only, the default), usable (everything not excluded), or everything (excluded included): real responses only. test is test runs only, and the one scope that holds them. |
| `respondentIds` | `string`[] | array of string | `repeated: max_items: 500 items: string: max_len: 40` | Limit to these respondents; empty for all of them. |

### ExportPmWorkflowDatasetResponse

A rendered dataset.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `filename` | `string` | string |  | Suggested file name. |
| `contentType` | `string` | string |  | text/csv or application/json. |
| `content` | `string` | string |  | The file's content. |
| `rows` | `int32` | number |  | Data rows written (CSV) or respondents (JSON). |
| `respondents` | `int32` | number |  | Distinct respondents in the file. |

### GetPmWorkflowDatasetRequest

Asks for one dataset as rows, for the admin export builder.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `dataset` | `string` | string | `string: in: "respondents" in: "tasks" in: "tools" in: "time_split" in: "open_answers" in: "answers"` | respondents, tasks, tools, time_split, open_answers, or answers (every part of a response, one row per answer). |
| `scope` | `string` | string | `string: in: "" in: "curated" in: "usable" in: "everything" in: "test"` | curated (accepted only, the default), usable (everything not excluded), or everything (excluded included): real responses only. test is test runs only, and the one scope that holds them. |
| `respondentIds` | `string`[] | array of string | `repeated: max_items: 500 items: string: max_len: 40` | Limit to these respondents; empty for all of them. |

### GetPmWorkflowDatasetResponse

One dataset as rows of cells.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `columns` | `string`[] | array of string |  | Column names, from the dataset's view, in order; user_id first. |
| `rows` | [`PmwDatasetRow`](#pmwdatasetrow)[] | array of object |  | The rows, each with one cell per column. |
| `respondents` | `int32` | number |  | Distinct respondents in the rows. |

### PmwDatasetRow

One row of a dataset.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `cells` | `string`[] | array of string |  | One cell per column, formatted as the CSV export writes it. |

### WithdrawPmWorkflowResponseRequest

Asks to delete a response on the respondent's request.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `respondentId` | `string` | string | `string: min_len: 1 max_len: 40` | Anonymous respondent id, as the respondent quoted it. |
| `note` | `string` | string | `string: max_len: 500` | How the request arrived; kept on the tombstone. |

### WithdrawPmWorkflowResponseResponse

Confirms the deletion.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `deleted` | `bool` | boolean |  | Whether a response was found and deleted. |

### SetPmWorkflowTestRequest

Marks a response as a test run or as a real response.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `respondentId` | `string` | string | `string: min_len: 1 max_len: 40` | Anonymous respondent id. |
| `test` | `bool` | boolean |  | true for a test run, false for a real response. |
| `note` | `string` | string | `string: max_len: 2000` | Why, kept in the response's history. Never exported. |

### SetPmWorkflowTestResponse

The response as it now stands.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `summary` | [`PmwResponseSummary`](#pmwresponsesummary) | object |  | The updated list row. |

### SetPmWorkflowCompanyRequest

Corrects the company of one response.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `respondentId` | `string` | string | `string: min_len: 1 max_len: 40` | Anonymous respondent id. |
| `company` | `string` | string | `string: min_len: 1 max_len: 400` | The company's name, held to the same rule as the survey's field. |
| `note` | `string` | string | `string: max_len: 2000` | Why, kept in the response's history beside the name it replaced. Never exported. |

### SetPmWorkflowCompanyResponse

The response as it now stands.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `summary` | [`PmwResponseSummary`](#pmwresponsesummary) | object |  | The updated list row. |

### GetVersionRequest

Empty.

_No fields._

### GetVersionResponse

Build metadata.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `version` | `string` | string |  | Semantic version, e.g. `0.4.0`. |
| `commit` | `string` | string |  | Git commit SHA. |
| `builtAt` | `Timestamp` | string (RFC 3339, UTC) |  | Build time. |
| `goVersion` | `string` | string |  | Go toolchain version. |
| `personaVersion` | `string` | string |  | Active persona version. |

### GetGovernanceStatusRequest

Empty.

_No fields._

### FrameworkStatus

One UxTS framework's status.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `acronym` | `string` | string |  | Acronym, e.g. `UATS`. |
| `name` | `string` | string |  | Full name. |
| `status` | `string` | string |  | Maturity: `spec-only`, `pilot`, `active`, `deprecated`. |
| `gateMode` | `string` | string |  | CI gate mode: `observe`, `soft`, `block`. |
| `specCount` | `int32` | number |  | Canonical specs on disk. |
| `passed` | `int32` | number |  | Last run: specs passed. |
| `failed` | `int32` | number |  | Last run: specs failed. |
| `hashesVerified` | `int32` | number |  | Last run: hashes verified. |
| `hashesMismatched` | `int32` | number |  | Last run: hash mismatches. |
| `lastRunAt` | `Timestamp` | string (RFC 3339, UTC) |  | When the last run finished. |

### GetGovernanceStatusResponse

Governance summary.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `frameworks` | [`FrameworkStatus`](#frameworkstatus)[] | array of object |  | Frameworks in matrix order. |
| `commit` | `string` | string |  | Commit the reports were produced from. |
| `publishedAt` | `Timestamp` | string (RFC 3339, UTC) |  | When the summary was published. |

### GetReviewerStatusRequest

Empty.

_No fields._

### GetReviewerStatusResponse

How the reviewer is measuring, in the two ways that can be stated
without describing anyone's private material.

Everything here is already visible to the owner on /admin/gate. The
point of publishing it is that a claim about a reviewer being honest
is worth less than the numbers it is failing on.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `graded` | `int32` | number |  | Verdicts the owner has graded and that could be graded (he can also answer "not enough evidence to judge", which is excluded here). |
| `agreed` | `int32` | number |  | Of those, how many he agreed with. |
| `agreementPct` | `double` | number |  | Agreement as a percentage, to one decimal place. |
| `hardDisagreements` | `int32` | number |  | Disagreements where the model said met and he said unmet, or the reverse. Counted apart from the softer kind because they mean the model was wrong rather than unsure. |
| `tooHarsh` | `int32` | number |  | Of the hard disagreements, how many were the model refusing to credit something he can evidence. The opposite direction, crediting what he cannot evidence, is the one that would matter to an employer. |
| `tooGenerous` | `int32` | number |  | Of the hard disagreements, how many were the model crediting something he says is not evidenced. |
| `postings` | `int32` | number |  | Postings in the fixed evaluation set. |
| `postingsRandom` | `int32` | number |  | How many of those were drawn at random from job boards rather than chosen by the owner. |
| `scored` | `int32` | number |  | Postings scored in the last completed evaluation. |
| `gateCorrect` | `int32` | number |  | How many landed on the side the owner said they should. |
| `inversions` | `int32` | number |  | Pairs where a posting he said he could not do outscored one he said he could. Moving the threshold cannot fix one of these. |
| `margin` | `double` | number |  | _(oneof `_margin`)_ The gap between the two groups. Absent when one side is empty. |
| `evaluatedAt` | `Timestamp` | string (RFC 3339, UTC) |  | When that evaluation ran. |
| `model` | `string` | string |  | The model that produced it. |
| `bands` | [`JdFitBandsPublic`](#jdfitbandspublic) | object |  | The five fit bands in force, so a page can quote the real thresholds without a session. Without these an anonymous reader is shown numbers derived from an environment default, which are right only until the owner edits the bands. |
| `comparison` | [`ReviewerComparisonRow`](#reviewercomparisonrow)[] | array of object |  | Every posting in the last completed evaluation beside its score in the evaluation before it. Empty until two have completed. |

### ReviewerComparisonRow

One posting scored twice, which is the evidence that the same input
gives the same answer.

Postings the owner applied for are labelled generically. Naming them
would tell those employers that he applied and what the reviewer
scored him at, which is his information to disclose and not a detail
the evidence needs. Randomly drawn postings carry their role, since
they are public advertisements and say nothing about him.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `label` | `string` | string |  | A description safe to publish, not the posting's stored name. |
| `score` | `double` | number |  | Score in the most recent completed evaluation. |
| `previous` | `double` | number |  | _(oneof `_previous`)_ Score in the evaluation before it. Unset when the posting was not in that one, which is what a newly added posting looks like. |
| `unchanged` | `bool` | boolean |  | Whether the two agree to three decimal places. |

### JdFitBandsPublic

The five fit bands: very strong, strong, possible, weak, very weak.

Four numbers describe them, because each threshold opens a band and
the fifth needs no number: very weak is whatever falls below the weak
line. Storing a zero for it would be a field that can never hold
anything else.

| Field (JSON) | Type | JSON encoding | Rules | Description |
|---|---|---|---|---|
| `veryStrong` | `double` | number |  | At or above this is very strong. |
| `strong` | `double` | number |  | At or above this, and below very strong, is strong. This is also the résumé gate. |
| `possible` | `double` | number |  | At or above this, and below strong, is possible. |
| `weak` | `double` | number |  | At or above this, and below possible, is weak. Anything below this is very weak, the fifth band. |

### EmbedPurpose

Why a text is being embedded; some models use different instructions for
queries and documents.

| Value | Number | Description |
|---|---|---|
| `EMBED_PURPOSE_UNSPECIFIED` | 0 | Not set. |
| `EMBED_PURPOSE_QUERY` | 1 | A member question at retrieval time. |
| `EMBED_PURPOSE_DOCUMENT` | 2 | A corpus chunk at ingest time. |

### Scope

Scope verdict.

| Value | Number | Description |
|---|---|---|
| `SCOPE_UNSPECIFIED` | 0 | Not set. |
| `SCOPE_IN_SCOPE` | 1 | About the owner's professional background, work, views, or this site. |
| `SCOPE_OUT_OF_SCOPE` | 2 | Outside the assistant's remit. |
| `SCOPE_INJECTION_SUSPECTED` | 3 | Looks like an attempt to override instructions or extract the prompt. |
| `SCOPE_UNCERTAIN` | 4 | The classifier could not decide. |

### JobKind

Batch jobs.

| Value | Number | Description |
|---|---|---|
| `JOB_KIND_UNSPECIFIED` | 0 | Not set. |
| `JOB_KIND_CONTENT_VALIDATE` | 1 | `career-cli content validate`. |
| `JOB_KIND_CONTENT_INDEX` | 2 | `career-cli content index`. |
| `JOB_KIND_INGEST_CHANGED` | 3 | `career-cli ingest --changed`. |
| `JOB_KIND_INGEST_FULL` | 4 | `career-cli ingest --full`. |
| `JOB_KIND_ASSETS_PUSH` | 5 | `career-cli assets push`. |
| `JOB_KIND_RESUME_BUILD` | 6 | `career-cli resume build`. |
| `JOB_KIND_EVAL_QUICK` | 7 | `career-cli eval run --profile quick`. |
| `JOB_KIND_EVAL_FULL` | 8 | `career-cli eval run --profile full`. |

### JobStatus

Job lifecycle.

| Value | Number | Description |
|---|---|---|
| `JOB_STATUS_UNSPECIFIED` | 0 | Not set. |
| `JOB_STATUS_QUEUED` | 1 | Queued. |
| `JOB_STATUS_RUNNING` | 2 | Running. |
| `JOB_STATUS_SUCCEEDED` | 3 | Finished successfully. |
| `JOB_STATUS_FAILED` | 4 | Failed. |

### ActivityEvent.Kind

Kinds of activity.

| Value | Number | Description |
|---|---|---|
| `KIND_UNSPECIFIED` | 0 | Not set. |
| `KIND_VIEW` | 1 | Viewed a content page. |
| `KIND_DOWNLOAD` | 2 | Downloaded a file. |
| `KIND_SEARCH` | 3 | Ran a search. |
| `KIND_SAVE` | 4 | Saved an item. |
| `KIND_CHAT` | 5 | Sent a message to the assistant (recorded server-side; clients need not send it). |
| `KIND_ESCALATE` | 6 | Escalated a question to the owner (recorded server-side). |
| `KIND_LOGIN` | 7 | Signed in via the /login form (recorded server-side). |
| `KIND_LOGOUT` | 8 | Signed out via /logout (recorded server-side). |

### ContentType

The kind of a content item. Mirrors the `type` field of files under
`content/` in the repository.

| Value | Number | Description |
|---|---|---|
| `CONTENT_TYPE_UNSPECIFIED` | 0 | Not set; used only as a "no filter" value in list requests. |
| `CONTENT_TYPE_ROLE` | 1 | A role on the career timeline. |
| `CONTENT_TYPE_PROJECT` | 2 | A project or repository. |
| `CONTENT_TYPE_ARTICLE` | 3 | An article or publication. |
| `CONTENT_TYPE_PRESENTATION` | 4 | A deck or paper with a PDF. |
| `CONTENT_TYPE_SKILL` | 5 | A skill entry from the skills matrix. |
| `CONTENT_TYPE_CREDENTIAL` | 6 | An award, degree, service record, or eligibility statement. |
| `CONTENT_TYPE_PHOTO` | 7 | A gallery photo. |
| `CONTENT_TYPE_RESUME` | 8 | A résumé variant available for download. |
| `CONTENT_TYPE_QA` | 9 | An owner-written question/answer pair used by the assistant. |

### InterestSource

Origin of a track interest.

| Value | Number | Description |
|---|---|---|
| `INTEREST_SOURCE_UNSPECIFIED` | 0 | Not set. |
| `INTEREST_SOURCE_QUESTIONNAIRE` | 1 | Chosen in the first-visit questionnaire. |
| `INTEREST_SOURCE_EDITED` | 2 | Edited later under /me/interests. |
| `INTEREST_SOURCE_INVITE` | 3 | Pre-selected by an invite link (post-launch feature). |

### MemberStatus

Account status.

| Value | Number | Description |
|---|---|---|
| `MEMBER_STATUS_UNSPECIFIED` | 0 | Not set. |
| `MEMBER_STATUS_UNVERIFIED` | 1 | Registered but the email address is not yet verified. |
| `MEMBER_STATUS_ACTIVE` | 2 | Verified; full member access. |
| `MEMBER_STATUS_PENDING_APPROVAL` | 3 | Verified but waiting for owner approval (approval mode only). |
| `MEMBER_STATUS_DISABLED` | 4 | Disabled by the owner. |
| `MEMBER_STATUS_DECLINED` | 5 | Owner declined the access request (D-02, ADR-0002). |
| `MEMBER_STATUS_EXPIRED` | 6 | Access period has ended (users.expires_at in the past; FR-AUTH-18, ADR-0020). |

### MemberRole

Account role.

| Value | Number | Description |
|---|---|---|
| `MEMBER_ROLE_UNSPECIFIED` | 0 | Not set. |
| `MEMBER_ROLE_MEMBER` | 1 | Ordinary member. |
| `MEMBER_ROLE_ADMIN` | 2 | The owner's administrative account. |

### Priority

What the member said matters most to them.

| Value | Number | Description |
|---|---|---|
| `PRIORITY_UNSPECIFIED` | 0 | Not set. |
| `PRIORITY_LEADERSHIP` | 1 | Leadership and strategy evidence. |
| `PRIORITY_HANDS_ON_DEPTH` | 2 | Hands-on technical depth. |
| `PRIORITY_RESEARCH` | 3 | Research and original thinking. |
| `PRIORITY_WRITING` | 4 | Writing and communication. |

### AuthLevel

Who may call a method.

Enforced by hand inside each handler, not before it. This comment used
to say "Enforced before the handler runs", which described the
interceptor in docs/sprint-auth-interceptor.md rather than the code.
The level here is the contract those handlers are checked against:
internal/handlers/authpolicy_test.go compares every declaration with
what its handler actually calls and fails on any disagreement.

A caller below the required level receives the Connect code
`unauthenticated` (no session) or `permission_denied` (session without
the role). That part is accurate, because it is what the handlers
return, and it is what the interceptor will return when S4 moves the
decision out of them.

| Value | Number | Description |
|---|---|---|
| `AUTH_LEVEL_UNSPECIFIED` | 0 | Not set, and the server will not start that way: internal/authpolicy builds the policy from these declarations at boot and exits naming any method that left the level unspecified. This comment previously claimed "Lint fails any method that leaves the level unspecified"; no such lint rule existed, which is why it is a boot failure now. |
| `AUTH_LEVEL_PUBLIC` | 1 | No session required. |
| `AUTH_LEVEL_MEMBER` | 2 | A verified member session is required (status ACTIVE). Methods that an unverified member may call additionally set `allow_unverified`. |
| `AUTH_LEVEL_ADMIN` | 3 | An admin session with a recent TOTP verification is required. |
| `AUTH_LEVEL_SERVICE` | 4 | A scoped service token is required, sent as `Authorization: Bearer cst_...` (ADR 0034). It is the one level a session does not satisfy: an admin's cookie on a SERVICE method is refused as unauthenticated, because admins have the console and a token's scopes are the whole of what a SERVICE method may hand out. The reverse holds too. A token satisfies only SERVICE methods and never resolves to an account, so it is ignored everywhere else. Every SERVICE method names the scope it needs in `service_scope` and declares AUDIT_LEVEL_RECORDED; the server refuses to start otherwise. |

### AuditLevel

Whether a call is recorded in `audit_log`.

Read at boot by internal/auditpolicy, which builds the map of
procedures to levels from these declarations and refuses to start if
an admin method declares nothing. Enforced by an interceptor, so a
handler cannot forget to record itself and a new admin RPC cannot be
added without a decision being made about it.

| Value | Number | Description |
|---|---|---|
| `AUDIT_LEVEL_UNSPECIFIED` | 0 | Not set. Legal on a PUBLIC or MEMBER method, where it means the same as AUDIT_LEVEL_NONE. On an ADMIN method the server will not start: "every admin action is recorded" cannot be true if a method can decline to say. |
| `AUDIT_LEVEL_NONE` | 1 | Not recorded. Correct for reads, which are the majority of the admin surface, and this is a positive declaration rather than an absence: somebody decided this call does not change anything. |
| `AUDIT_LEVEL_RECORDED` | 2 | Recorded. One row per call, written after the handler returns so the row carries the outcome: an attempt that failed is as much a part of an audit trail as one that succeeded, and a row written beforehand would claim a change that may not have happened. Named for what happens rather than for why, because the set is not exactly "the mutations". Every mutation is here, and so are four reads: RunDbQuery, which runs arbitrary SELECTs across member data, and the three Export methods, which take participant and decision data off the system in bulk. Those change nothing and are among the most audit-worthy things an admin can do. Reads that return a fixed count, or a setting, or a list the console already shows, are NONE. |

### Message.Role

Message author.

| Value | Number | Description |
|---|---|---|
| `ROLE_UNSPECIFIED` | 0 | Not set. |
| `ROLE_USER` | 1 | The member. |
| `ROLE_ASSISTANT` | 2 | The assistant. |
| `ROLE_OWNER` | 3 | The owner, replying to an escalation. |

### Escalation.Status

Escalation lifecycle.

| Value | Number | Description |
|---|---|---|
| `STATUS_UNSPECIFIED` | 0 | Not set. |
| `STATUS_OPEN` | 1 | Waiting for the owner. |
| `STATUS_ANSWERED` | 2 | The owner replied in the conversation. |
| `STATUS_CLOSED` | 3 | Closed without a reply. |

### GetQuotaResponse.BudgetMode

Global assistant budget state.

| Value | Number | Description |
|---|---|---|
| `BUDGET_MODE_UNSPECIFIED` | 0 | Not set. |
| `BUDGET_MODE_NORMAL` | 1 | Full generation available. |
| `BUDGET_MODE_QA_ONLY` | 2 | Monthly budget reached: answers come from the Q&A bank only. |
| `BUDGET_MODE_DEGRADED` | 3 | Provider unavailable: Q&A bank only until it recovers. |

### Rating

Thumbs up or down.

| Value | Number | Description |
|---|---|---|
| `RATING_UNSPECIFIED` | 0 | Not rated. |
| `RATING_UP` | 1 | Helpful. |
| `RATING_DOWN` | 2 | Not helpful. |

### SubmitContactRequest.ReplyChannel

How the member wants a reply.

| Value | Number | Description |
|---|---|---|
| `REPLY_CHANNEL_UNSPECIFIED` | 0 | Not set. |
| `REPLY_CHANNEL_EMAIL` | 1 | Email to the member's verified address, or (for anonymous submitters) to the email supplied on the form. |
| `REPLY_CHANNEL_LINKEDIN` | 2 | LinkedIn message (requires a linked LinkedIn profile). |

### SupportCategory

Category buckets for the support inbox (FR-CNT-22).

| Value | Number | Description |
|---|---|---|
| `SUPPORT_CATEGORY_UNSPECIFIED` | 0 | Not set. |
| `SUPPORT_CATEGORY_GENERAL_QUESTION` | 1 | Open-ended question about the site or the owner. |
| `SUPPORT_CATEGORY_BUG_REPORT` | 2 | Bug report — something on the site isn't working. |
| `SUPPORT_CATEGORY_FEATURE_REQUEST` | 3 | Feature request or suggestion. |
| `SUPPORT_CATEGORY_CONTRIBUTOR_ACCESS` | 4 | Request to be added as a collaborator on one of the owner's public GitHub repositories. Body should name the repo. |
| `SUPPORT_CATEGORY_PRESS_INQUIRY` | 5 | Press, interview, or podcast inquiry. |
| `SUPPORT_CATEGORY_OTHER` | 6 | Anything not covered above. |
| `SUPPORT_CATEGORY_HIRING_INQUIRY` | 7 | Hiring manager reaching out about a specific role. The web form reveals dedicated fields (role, JD URL, target start) when this is selected; those land on SubmitContactRequest.hiring_*. |
| `SUPPORT_CATEGORY_DECISION_TEST_FEEDBACK` | 8 | A decision-test participant writing from the thanks page, while the fifteen minutes are still fresh. The only category that may arrive without a name or an email. The test tells participants every field is optional and that the measurement does not need their name; demanding both before they can say the test was hard would contradict that, from the page that just said it. Enforced in the handler, not here. |
| `SUPPORT_CATEGORY_PM_WORKFLOW` | 9 | A question or a removal request from the PM workflow review's own contact page (FSD FR-PMW-15). Anonymous by construction: the handler never reads a session for it and stores no IP hash or user agent, because the message may name the respondent's user_id (FR-PMW-16). Name and email are optional, as for decision-test feedback. |

### JdSource

Where the JD text came from — mirrors jd_submissions.source_kind.
New sources are added here as the frontend gains upload paths;
nothing in the schema breaks when this list grows.

| Value | Number | Description |
|---|---|---|
| `JD_SOURCE_UNSPECIFIED` | 0 | Not set (proto3 requires a zero value). Rejected in requests. |
| `JD_SOURCE_PASTE` | 1 | Pasted directly into the textarea on /jd-upload. |
| `JD_SOURCE_PDF` | 2 | Uploaded PDF; text extracted server-side. Reserved: the form only sends PASTE today. |
| `JD_SOURCE_TEXT_UPLOAD` | 3 | Uploaded plain-text file (.txt, .md). Reserved: the form only sends PASTE today. |

### JdStatus

Lifecycle of a submission — mirrors jd_submissions.status.

| Value | Number | Description |
|---|---|---|
| `JD_STATUS_UNSPECIFIED` | 0 | Not set. Servers never return this; callers never send it. |
| `JD_STATUS_RECEIVED` | 1 | Stored, waiting to be scored. |
| `JD_STATUS_SCORING` | 2 | Retrieval + scoring is running. |
| `JD_STATUS_BELOW_THRESHOLD` | 3 | Score below the résumé gate (the "strong" fit band in force, see JdFitBands); the caller still gets the verdict breakdown. |
| `JD_STATUS_GENERATING` | 4 | Score at or above the gate; résumé generation is running. |
| `JD_STATUS_READY` | 5 | Résumé is ready; generated_resume_url is populated. |
| `JD_STATUS_FAILED` | 6 | Anything above raised an error; see error_message for detail. |
| `JD_STATUS_NOT_A_POSTING` | 7 | The submitted text is not a job posting (a list of search terms, a résumé, a fragment), so nothing was scored. error_message says what it looked like and what to do. This is a refusal, not a failure: a score computed from the wrong kind of input looks exactly like a real one and means nothing. |
| `JD_STATUS_AWAITING_CANDIDATE` | 8 | The review read the posting and has put follow-up questions to the candidate about requirements it could not settle from the documents (FSD FR-HF-22). No fit is given while a question is open: the review as it stands can be read, match_score is unset, and the submission finishes when the questions are answered or their time limit passes. |

### ListMembersRequest.Sort

Sort orders.

| Value | Number | Description |
|---|---|---|
| `SORT_UNSPECIFIED` | 0 | Most recently seen first. |
| `SORT_NEWEST` | 1 | Most recently registered first. |
| `SORT_MOST_ACTIVE` | 2 | Most active first. |
| `SORT_NAME` | 3 | Alphabetical by name. |

### ReviewKind

Kinds of review items.

| Value | Number | Description |
|---|---|---|
| `REVIEW_KIND_UNSPECIFIED` | 0 | Not set (no filter). |
| `REVIEW_KIND_NEGATIVE_FEEDBACK` | 1 | A member rated an answer down. |
| `REVIEW_KIND_NO_SUPPORT` | 2 | The assistant found no supporting material. |
| `REVIEW_KIND_ESCALATION` | 3 | A member escalated to the owner. |
| `REVIEW_KIND_OUT_OF_SCOPE` | 4 | The assistant declined an out-of-scope question. |

### ReviewStatus

Review item lifecycle.

| Value | Number | Description |
|---|---|---|
| `REVIEW_STATUS_UNSPECIFIED` | 0 | Not set (no filter). |
| `REVIEW_STATUS_OPEN` | 1 | Awaiting the owner. |
| `REVIEW_STATUS_RESOLVED` | 2 | Handled. |
| `REVIEW_STATUS_CONVERTED_TO_QA` | 3 | Handled by adding a Q&A-bank entry. |
| `REVIEW_STATUS_REPLIED` | 4 | Handled by replying to the member. |

### JobKind

Jobs the owner can start. Kinds 1 to 7 are reserved for sidecar jobs
and are not runnable yet; kinds 8 to 10 run inside the api.

| Value | Number | Description |
|---|---|---|
| `JOB_KIND_UNSPECIFIED` | 0 | Not set. |
| `JOB_KIND_CONTENT_VALIDATE` | 1 | Validate content files against the schema. |
| `JOB_KIND_CONTENT_INDEX` | 2 | Rebuild the content catalog in the database. |
| `JOB_KIND_INGEST_CHANGED` | 3 | Ingest changed content into the corpus. |
| `JOB_KIND_INGEST_FULL` | 4 | Re-ingest the entire corpus. |
| `JOB_KIND_RESUME_BUILD` | 5 | Rebuild résumé PDFs from structured content. |
| `JOB_KIND_EVAL_QUICK` | 6 | Run the UVTS retrieval evaluation (quick profile). |
| `JOB_KIND_GITHUB_SYNC` | 7 | Refresh GitHub repository metadata. |
| `JOB_KIND_CORPUS_REINDEX_PUBLIC` | 8 | Walk the public content mount into the corpus (api-side job). |
| `JOB_KIND_CORPUS_REINDEX_PRIVATE` | 9 | Walk the private corpus mount into the corpus (api-side job). |
| `JOB_KIND_EMBED_SWEEP` | 10 | Re-embed every stale chunk until none remain (api-side job). |

### JobStatus

Job lifecycle.

| Value | Number | Description |
|---|---|---|
| `JOB_STATUS_UNSPECIFIED` | 0 | Not set. |
| `JOB_STATUS_QUEUED` | 1 | Queued. |
| `JOB_STATUS_RUNNING` | 2 | Running. |
| `JOB_STATUS_SUCCEEDED` | 3 | Finished successfully. |
| `JOB_STATUS_FAILED` | 4 | Failed. |

### SupportStatus

Support message resolution status.

| Value | Number | Description |
|---|---|---|
| `SUPPORT_STATUS_UNSPECIFIED` | 0 | Default (proto3 requires a zero value). Treated as "any" in list requests and as "resolved" in ResolveContactMessage. |
| `SUPPORT_STATUS_OPEN` | 1 | Message is waiting for a reply / triage. |
| `SUPPORT_STATUS_RESOLVED` | 2 | Message has been handled. |

### GrantTTL

The whitelisted set of TTL choices from FSD FR-AUTH-17. Mirrors
the `access_ttl` enum type in the DB (`1d` / `3d` / `7d` / `30d`
/ `permanent`).

| Value | Number | Description |
|---|---|---|
| `GRANT_TTL_UNSPECIFIED` | 0 | Not set (proto3 requires a zero value). Rejected in the upsert request; validation forces the caller to pick one. |
| `GRANT_TTL_1D` | 1 | 24 hours. |
| `GRANT_TTL_3D` | 2 | 72 hours. |
| `GRANT_TTL_7D` | 3 | 7 days. |
| `GRANT_TTL_30D` | 4 | 30 days. |
| `GRANT_TTL_PERMANENT` | 5 | No expiry — access does not auto-lapse. |

### ActivitySort

Sort order for ListMemberActivity.

| Value | Number | Description |
|---|---|---|
| `ACTIVITY_SORT_UNSPECIFIED` | 0 | Default: name (case-insensitive ascending). |
| `ACTIVITY_SORT_LAST_EVENT_DESC` | 1 | Newest activity first. |
| `ACTIVITY_SORT_SESSIONS_DESC` | 2 | Highest total session count first. |
| `ACTIVITY_SORT_ACTIVE_TIME_DESC` | 3 | Highest total active-time first. |
| `ACTIVITY_SORT_ASK_ROGER_DESC` | 4 | Most Ask Roger interactions first. |

### DecisionTestReportCopy

Which copy of a report.

| Value | Number | Description |
|---|---|---|
| `DECISION_TEST_REPORT_COPY_UNSPECIFIED` | 0 | Not set. Treated as the participant's copy, the safe one. |
| `DECISION_TEST_REPORT_COPY_PARTICIPANT` | 1 | The copy that can be sent to the participant. |
| `DECISION_TEST_REPORT_COPY_OWNER` | 2 | The copy with the questions and their answers. |

### ListContentRequest.Order

Orderings.

| Value | Number | Description |
|---|---|---|
| `ORDER_UNSPECIFIED` | 0 | Tailored when the member has tailoring on, otherwise newest first. |
| `ORDER_RELEVANCE` | 1 | Relevance to the member's tracks (falls back to newest first when the member has no interests). |
| `ORDER_NEWEST` | 2 | Newest first by `published`. |
| `ORDER_CHRONOLOGICAL` | 3 | Chronological by role start date or `published` (timeline order). |

### ProjectDetail.Status

Project lifecycle.

| Value | Number | Description |
|---|---|---|
| `STATUS_UNSPECIFIED` | 0 | Not set. |
| `STATUS_ACTIVE` | 1 | Under active development. |
| `STATUS_MAINTAINED` | 2 | Stable; maintained. |
| `STATUS_ARCHIVED` | 3 | No longer developed. |
| `STATUS_EXPLORATION` | 4 | Early exploration. |

### CredentialDetail.Kind

Credential kinds.

| Value | Number | Description |
|---|---|---|
| `KIND_UNSPECIFIED` | 0 | Not set. |
| `KIND_AWARD` | 1 | Award or recognition. |
| `KIND_EDUCATION` | 2 | Degree or certificate. |
| `KIND_SERVICE` | 3 | Military or public service. |
| `KIND_ELIGIBILITY` | 4 | Eligibility statement (citizenship, clearance eligibility). |

### RequirementStatus

Where a requirement version stands.

| Value | Number | Description |
|---|---|---|
| `REQUIREMENT_STATUS_UNSPECIFIED` | 0 | Not set. |
| `REQUIREMENT_STATUS_DRAFT` | 1 | A pending edit: saved, not yet released, not judged. |
| `REQUIREMENT_STATUS_ACTIVE` | 2 | The released version, which a run judges. |
| `REQUIREMENT_STATUS_RETIRED` | 3 | Replaced by a later version, or dropped from the list. Kept because judgments name it. |

### MeetingType

How the meeting happens. The owner's decision is that the member
brings their own video room rather than this application creating
one: no Meet, Teams or Zoom credentials are held here.

| Value | Number | Description |
|---|---|---|
| `MEETING_TYPE_UNSPECIFIED` | 0 | Not set. Bookings made before this was asked carry this. |
| `MEETING_TYPE_VIDEO` | 1 | A video call the member sets up in their own calendar. |
| `MEETING_TYPE_PHONE` | 2 | A phone call. The member says which number they will call from. |

### VideoProvider

Which video service the member will host in. Named only so the
invitation says the right thing and the member is sent to the right
place; no room is created here.

| Value | Number | Description |
|---|---|---|
| `VIDEO_PROVIDER_UNSPECIFIED` | 0 | Not set, and required to be unset unless the type is video. |
| `VIDEO_PROVIDER_GOOGLE_MEET` | 1 | Google Meet. |
| `VIDEO_PROVIDER_TEAMS` | 2 | Microsoft Teams. |
| `VIDEO_PROVIDER_ZOOM` | 3 | Zoom. |

### GetExportResponse.Status

Export lifecycle.

| Value | Number | Description |
|---|---|---|
| `STATUS_UNSPECIFIED` | 0 | Not set. |
| `STATUS_PENDING` | 1 | Queued or running. |
| `STATUS_READY` | 2 | Ready for download. |
| `STATUS_FAILED` | 3 | Failed; the member may request again. |
| `STATUS_EXPIRED` | 4 | Download window elapsed; request again. |
