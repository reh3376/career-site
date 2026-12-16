# Product event stream

One append-only table, `events`, holds every product event the site
records: anonymous page views on the landing page, member actions, JD
reviews finishing, admin decisions. It replaced the member-only
`activity_events` table on 2026-09-22 (migration `00023_events.sql`
copied the old rows in, tagged `backfilled_from: activity_events`).

Why one stream: the questions worth answering cross the anonymous and
member boundary. "How many landing visitors request access, verify,
get approved, sign in, submit a JD, and open the result" is one query
when everything is in one table with one visitor id, and five joins
when it is not.

## Where events come from

| Source | How | Identity attached |
| --- | --- | --- |
| Browser | `apps/web/src/lib/events-client.ts` queues, `components/event-beacon.tsx` emits; batches POST to the public `EventService.Record` RPC, `sendBeacon` on page hide | api reads the session cookie and the `career_anon` cookie; the client never sends identity |
| api | `events.Writer.Emit` at the success point of a handler (`handlers/events_wire.go` lists the handlers) | the user id the handler already resolved |
| Scheduler | expiry and auto-decline jobs, and the nightly `events-anonymize` job | user id from the row |

The web proxy (`apps/web/src/proxy.ts`) sets `career_anon` on the
first page load: a random UUID, HttpOnly, SameSite=Lax, 400 days. It is
never read by script and never sent anywhere but this site.

## Row shape

| Column | Meaning |
| --- | --- |
| `tenant_id` | Which site the row belongs to. Always 1, the owner's site, until there is another. See ADR 0029; it is attribution, not isolation. |
| `event_id` | UUID. Client-minted for browser events so a retried batch de-duplicates; server-minted otherwise. |
| `name` | Registry name below. Unknown names are dropped at the edge. |
| `occurred_at` | Server clock at receipt. `client_ts` keeps the browser's clock for skew analysis only. |
| `anon_id` | The `career_anon` cookie, when present. |
| `user_id`, `session_id` | Member identity when known. |
| `ui_mode` | `it` or `ot`, from the mode cookie. |
| `path` | Page path, query string stripped (utm_* parameters are kept in `utm`). |
| `referrer_host` | Host of `document.referrer`, nothing more. |
| `device` | `phone`, `tablet`, `desktop` from the user agent. The user agent itself is not stored. |
| `ip_hash` | First 8 bytes of SHA-256(`EVENT_IP_SALT` + address), hex. |
| `app_commit` | Build commit, so a metric shift can be lined up with a deploy. |
| `props` | JSON object; only keys the registry allows for the name survive, and the whole object is capped at 2 KB. |

## Registry

The registry lives in code, `services/api/internal/events/events.go`,
and this table mirrors it. Add a name in both places in the same PR.
"Browser" means the beacon may send it; everything else is api-only.

| Name | Browser | Props | Emitted when |
| --- | --- | --- | --- |
| `page.view` | yes | `title` | a route renders |
| `page.leave` | yes | `dwell_ms` | the route changes or the page hides |
| `landing.mode_switch` | yes | `from`, `to` | the IT/OT toggle is used |
| `landing.cta_click` | yes | `cta`, `href` | an internal link is clicked on `/`, or any link with `data-event` |
| `link.external` | yes | `host` | a link leaves the site |
| `register.submit` | | `user_id` | registration accepted and the verify email sent |
| `verify.success` | | `user_id` | a verify token consumed |
| `verify.already_used` | | | a verify token rejected as used or expired |
| `approval.requested` | | `user_id` | a verified user parked in pending_approval |
| `approval.decided` | | `user_id`, `decision`, `channel` | approve or decline, from `email_link`, `console` or `whitelist_auto` |
| `approval.auto_declined` | | `user_id` | the scheduler declined a stale request |
| `login.success` | | `user_id` | a session minted |
| `login.failed` | | `reason` | `bad_credentials` or the account status that blocked it |
| `logout` | | | a session revoked by the user |
| `access.expired` | | `user_id` | the expiry job cut access |
| `article.view` | yes | `slug` | reserved; not yet emitted |
| `gallery.view`, `gallery.photo_open` | yes | `id` | reserved; not yet emitted |
| `repo.click` | yes | `name` | reserved; not yet emitted |
| `jd.view` | yes | | reserved; `page.view` on `/jd-upload` covers it today |
| `jd.submitted` | | `submission_id`, `chars`, `has_apply_url` | a JD stored |
| `jd.finished` | | `submission_id`, `outcome`, `score`, `threshold`, `fit` | a pipeline run reached ready, below_threshold or failed |
| `jd.result_viewed` | yes | `submission_id`, `via` | a finished result rendered; `via` is `submit` or `reopen` |
| `jd.pdf_downloaded` | | `submission_id` | the résumé PDF served |
| `jd.questions_asked` | | `submission_id`, `questions`, `held` | a run wrote follow-up questions for the candidate and rests with no fit (FSD FR-HF-22, FR-HF-24); `held` is whether the fit is withheld |
| `jd.questions_closed` | | `submission_id`, `reason`, `judged_again` | the run that closed a questionnaire finished its judging; `reason` is `answered` or `expired`, `judged_again` how many requirements were not carried forward unchanged |
| `jd.poll_abandoned` | yes | `submission_id`, `waited_ms` | reserved; not yet emitted |
| `jd.quota_blocked` | | `submitted`, `limit` | a member turned away at the daily cap |
| `jd.outcome_recorded` | | `submission_id`, `status` | ground truth attached to a submission |
| `jd.feedback_recorded` | | `submission_id`, `target`, `rating` | the member rated a verdict |
| `chat.opened` | yes | `surface` | the assistant panel is opened |
| `chat.asked` | | `conversation_id`, `chars`, `turn` | a question is accepted, **before** the answer. Deliberate: a question that is never answered still leaves a row, and that is the one most worth having |
| `chat.answered` | | `conversation_id`, `path`, `total_ms`, `miss_reason`, `best_similarity` | an answer is produced. `path` is `qa_bank`, `model`, `degraded`, `out_of_scope`, `no_support` or `error`; the bank-miss fields travel with it so "which phrasings to add" is one ordered query |
| `chat.abandoned` | yes | `waited_ms`, `had_answer` | the reader leaves while an answer is being written |
| `chat.citation_click` | yes | `href`, `cta` | a source under an answer is followed |
| `meeting.view` | yes | | `/meetings` renders |
| `meeting.duration_picked` | yes | `minutes` | a length is chosen |
| `meeting.slot_picked` | yes | `minutes`, `lead_days` | a slot is chosen |
| `meeting.booked` | | `booking_id`, `minutes`, `mode`, `provider`, `lead_days` | a booking is written. `lead_days` is how far ahead they planned |
| `meeting.cancelled` | | `booking_id`, `by`, `lead_days` | a booking is cancelled. `lead_days` here is how much notice was given, which is the half that says whether the slot was recoverable |
| `meeting.abandoned` | yes | `step`, `elapsed_ms` | the booking page is left without booking |
| `contact.submitted` | | `category`, `has_jd` | a contact message stored. For `pm_workflow` (the PM workflow review's own contact page) it is built without the anonymous id, IP hash or UI mode, as `pmw.submitted` is |
| `admin.decision_reviewed` | | `decision_id`, `kind`, `verdict`, `corrected`, `dimensions` | a decision-log row graded. `corrected` matters: a graded row that gained a corrected answer is worth something a graded row without one is not |
| `admin.rescore` | | `submission_id` | a rescore queued |
| `admin.fit_bands_changed` | | | the fit bands saved |
| `admin.jd_limit_changed` | | `limit` | the daily JD cap changed |
| `admin.requirement_edited` | | `requirement_id`, `role_id`, `local_id`, `version`, `fields` | a requirement saved as a new draft version. `fields` names what the edit touched, so which parts of an extraction people correct can be read off the stream (FSD FR-HF-03) |
| `admin.requirements_released` | | `role_id`, `submission_id`, `released`, `run_started` | a role's drafts released for judging; `released` is how many, and `run_started` says whether a run on the released list began |
| `admin.judgment_overridden` | | `judgment_id`, `run_id`, `submission_id`, `local_id`, `action`, `role`, `model_determination`, `model_basis`, `determination`, `basis`, `agrees_with_model`, `override_count` | a person's verdict set, replaced or withdrawn on one judgment (`action` is `override` or `withdraw`). The model's values ride beside the person's so disagreement, and the basis it falls on, can be read off the stream; `agrees_with_model` marks a confirmation (FSD FR-HF-08) |
| `admin.review_resume_requested` | | `run_id`, `submission_id`, `reviewed_score`, `threshold`, `override_count`, `again` | the owner asked for the résumé after review to be written on a run's verdicts as they stand; `again` is true when it replaces an earlier one (FSD FR-HF-08) |
| `admin.review_resume_downloaded` | | `run_id`, `submission_id` | the PDF of a résumé after review was downloaded by an admin; it is never sent to anyone, so this is the only way it leaves the site |
| `admin.hiring_settings_changed` | | `preferred_fraction`, `clarification_auto`, `clarification_days` | the framework's settings were changed: the share of its weight a preferred requirement counts at (FSD FR-HF-23), whether a review asks the candidate by itself, and how many days a withheld review waits (FR-HF-22, FR-HF-24) |
| `clarification.requested` | | `submission_id`, `questions` | follow-up questions written at the candidate's own request (FSD FR-HF-13) |
| `clarification.answered` | | `submission_id`, `answer_type`, `status` | one question answered; `status` is `answered`, `not_applicable` or `declined`. What was answered is in the decision log, never here |
| `clarification.submitted` | | `submission_id`, `questions`, `answered`, `run_started` | a questionnaire submitted, which starts the run that judges the answered requirements again |
| `clarification.withdrawn` | | `submission_id`, `stale_judgments` | an answer taken back; `stale_judgments` is how many verdicts cited it |
| `admin.qa_entry_created` | | `entry_id`, `enabled`, `covers_restricted` | a Q&A bank entry added |
| `admin.qa_entry_updated` | | `entry_id`, `enabled`, `covers_restricted` | an entry edited |
| `admin.qa_entry_enabled` | | `entry_id`, `enabled` | an entry approved or withdrawn |
| `admin.qa_entry_deleted` | | `entry_id` | an entry removed |
| `member.deleted` | | `user_id` | an admin deleted an account outright; `user_id` is the deleted member's, the event's own user is the admin (FSD FR-ADM-25) |
| `pilot.flag_changed` | | `user_id`, `approved` | an admin opened or closed the pilot area to a member (FSD FR-PLT-02) |
| `agent.login` | | `user_id`, `password_id` | the agent account signed in with a one-time password (FR-AUTH-20); `login.success` fires too |
| `agent.password_created` | | `password_id` | an admin created a one-time agent password, revoking any live one |
| `agent.password_revoked` | | `password_id` | an admin revoked a live agent password by hand |
| `service_token.created` | | `token_id`, `scopes`, `expires_in_days` | an admin created a service token for the PM data API (FR-PMD-02). The token's public id only; the token itself is in no event, log or audit row |
| `service_token.revoked` | | `token_id` | an admin revoked a service token |
| `pmd.auth_failed` | | `token_id`, `reason` | a call to the PM data API carried no usable token. `reason` is `missing`, `malformed`, `unknown`, `wrong_secret`, `expired` or `revoked`; `token_id` is the public id when the token named one, else empty. The caller is told none of this (FR-PMD-04). At most ten per address in fifteen minutes, since the address is then turned away before this is reached |
| `agent.sessions_revoked` | | `count` | an admin ended every live agent session |
| `pilot.consent` | | `user_id` | a participant consented and a pilot session opened (FSD FR-PLT-03) |
| `pilot.section_submitted` | | `section` | a survey section was submitted |
| `pilot.comment` | | `target_kind` | a comment on the match record or the workflow was saved or removed |
| `pilot.part_done` | | `part` | the record or the workflow part was marked done |
| `pilot.finished` | | `user_id` | a pilot session was closed |
| `pilot.session_deleted` | | `user_id` | an admin deleted a pilot session with everything it held; `user_id` is the participant's, the event's own user is the admin (FSD FR-PLT-15) |
| `dtest.started` | | `device_class`, `audio_mode`, `tap_check_passed`, `is_repeat`, `synthetic` | a decision test run opened. The conditions are here as well as on the session row because they split the sample, and a funnel that cannot be split by them cannot say whether phones drop out more |
| `dtest.block_finished` | | `block_no`, `load`, `correct`, `expired`, `recall_outcome`, `digits_held` | one block closed, emitted when its number is handed back. The only trace an abandoned run leaves of how far it got: `dt_sessions.status` stays `running` and says nothing more |
| `dtest.finished` | | `correct`, `answered`, `expired`, `duration_s`, `wants_results` | a run completed. `duration_s` against the fifteen-minute design target is the burden measurement |
| `pmw.submitted` | | `form_version`, `tasks`, `open_answers`, `gave_contact`, `synthetic`, `profile_given` | a PM workflow review response was stored (docs/fsd-pm-workflow.md). Counts only; the answers stay in `pmw_*`. It carries no visitor identity, no anonymous id, IP hash or UI mode (FR-PMW-16), and the survey's pages send no page or click events at all |
| `activity.*` | | | backfill only, from the old `activity_events.kind` |

## Privacy rules

These are the commitments the privacy page makes; the code has to keep
them.

- No third-party analytics. The beacon talks to this site only.
- The user agent is reduced to a device class before storage. The
  address is stored as a salted hash (`EVENT_IP_SALT`, set in prod).
- Query strings are stripped from `path`; only `utm_*` survives.
- Identity columns (`user_id`, `session_id`, `anon_id`, `ip_hash`) are
  blanked by the daily `events-anonymize` job on rows older than
  `EVENT_IDENTITY_RETENTION_DAYS` (default 400). Counts survive.
- Deleting a user sets `user_id` to NULL on their rows (`ON DELETE SET
  NULL`); the anonymous row remains.

## Reading it

`/admin/analytics` renders the standing views. For anything else the
read-only query console under `/admin/db` takes SQL directly. Three
starting points:

```sql
-- Landing funnel for the last 30 days, by visitor.
WITH v AS (
  SELECT anon_id,
         bool_or(name = 'page.view' AND path = '/')   AS landed,
         bool_or(name = 'landing.cta_click')          AS clicked,
         bool_or(name = 'register.submit')            AS registered,
         bool_or(name = 'verify.success')             AS verified,
         bool_or(name = 'login.success')              AS signed_in,
         bool_or(name = 'jd.submitted')               AS submitted
  FROM events
  WHERE occurred_at > now() - interval '30 days' AND anon_id IS NOT NULL
  GROUP BY anon_id)
SELECT count(*) FILTER (WHERE landed)     AS landed,
       count(*) FILTER (WHERE clicked)    AS clicked,
       count(*) FILTER (WHERE registered) AS registered,
       count(*) FILTER (WHERE verified)   AS verified,
       count(*) FILTER (WHERE signed_in)  AS signed_in,
       count(*) FILTER (WHERE submitted)  AS submitted
FROM v;

-- JD outcomes by fit category and app commit.
SELECT app_commit, props->>'fit' AS fit, count(*)
FROM events WHERE name = 'jd.finished'
GROUP BY 1, 2 ORDER BY 1, 2;

-- Which Q&A phrasings to add next, ranked by how nearly they already
-- worked. A threshold miss wants a new phrasing; a margin miss wants
-- two entries pulled apart, which is why miss_reason is recorded.
SELECT props->>'miss_reason' AS why,
       round((props->>'best_similarity')::numeric, 4) AS best,
       count(*)
FROM events
WHERE name = 'chat.answered' AND props->>'path' = 'model'
GROUP BY 1, 2 ORDER BY 2 DESC;
```

## Rate limits and abuse

`EventService.Record` is public. It takes at most 50 events per call
and 120 events per minute per client address (token bucket in the
handler). Names outside the registry, props outside the registry, and
anything over 2 KB of props are dropped silently; the response only
says how many were stored. A hostile client can therefore inflate
counts for its own address hash, and nothing else.
