# Services

Every service that runs in this project, with type, address, port, and
credentials. **No literal secrets in this file**: credentials appear as
the env-var name that carries the value; the value itself lives in
`.env.prod` (prod, mode 0600, under `/opt/career-site`) or the repo-root
`.env` (dev, gitignored).

The dev DSNs use literal placeholder values (`career_dev_only`,
`minio_dev_only`); they are safe to commit because they are only used by
the dev compose file and never accepted by prod. See
[`docker-compose.yml`](docker-compose.yml) for the base and
[`docker-compose.prod.yml`](docker-compose.prod.yml) for the prod overlay.

Last verified against the running stack: 2026-10-05, 20 checks green on
`78812b3d3995`. Text audited the same day: the migration table ended at
`00036` and the version line still said 22, so nineteen migrations were
undocumented, among them every table behind Ask Roger's conversations,
the Q&A bank, the meeting scheduler and the whole decision test.

---

## Runtime services

| Service | Type / image | Internal address | Host port | Auth (env var) | Notes |
|---|---|---|---|---|---|
| **caddy** | `caddy:2-alpine` | in front of everything | prod: `80`, `443`; dev: `80` | Let's Encrypt via `LETSENCRYPT_EMAIL`, cert for `SITE_DOMAIN` | Routes `/api/*` to `api:8080` and everything else to `web:3000`; carries HSTS, CSP and the other security headers (`deploy/caddy/Caddyfile.prod`). Redirects plain HTTP to HTTPS, including `http://localhost` on the box. |
| **web** | Next.js 16 (App Router), standalone build; `ghcr.io/reh3376/career-site-web:<sha>` | `web:3000` | none | forwards the session cookie to api; `src/proxy.ts` redirects signed-out visitors to `/login` for every route outside the public allow-list | Public: `/`, `/timeline`, `/projects` (+ every project), `/skills`, `/credentials`, `/articles` (+ every article), `/gallery` (public subset), `/how-ask-roger-works`, `/decision-test` and `/decision-test/about`, the PM workflow review `/pm_workflow`, `/pm_workflow/thanks` and `/pm_workflow/contact` (a section of its own: its own header, no link into or out of the rest of the site, no first-party id and no page events; FSD FR-PMW-15, FR-PMW-16), `/contact`, `/register`, `/login`, `/privacy`, `/terms`, verify / reset / one-click approval. One list, `src/lib/public-routes.ts`, drives the proxy, `robots.txt` and the sitemap. Members: `/home`, `/ask`, `/jd-upload` (+ `/jd-upload/<id>` reopenable review), `/meetings`, `/settings`, and for members with the pilot flag or the admin role `/pilot` (+ `/pilot/survey/<section>`, `/pilot/record`, `/pilot/workflow`, `/pilot/done`; anyone else gets 404). A member with the flag and without the admin role is a pilot participant: they land in the pilot after sign-in, the pilot carries its own header, and every other member page sends them back to `/pilot` (FSD FR-PLT-18). Admin: `/admin/*` (Overview, Contacts, Registrations, Access & whitelist, Agent access, Activity, Analytics, Corpus, JD submissions, Evals, Gate, Ops, Q&A bank, Scheduler, Decision test, Decision review, Pilot, PM workflow, DB query, Audit log). A path that is neither public nor a known member route returns 404 rather than redirecting to sign-in. |
| **api** | Go 1.27 ConnectRPC; `ghcr.io/reh3376/career-site-api:<sha>` | `api:8080` | none (prod); via caddy in dev | session cookie (`career_site_session`) for members and admins; `ADMIN_USERNAME` + `CAREER_SITE_ADMIN_PW` bootstrap the admin row on boot | Health: `GET /api/healthz`, `GET /api/readyz` (checks postgres + sidecar). Runs goose migrations on boot. Plain-HTTP routes besides Connect: `POST /api/admin/decision` (one-click approval token), `GET /api/jd/resume/<id>.pdf?t=<token>` (member session + result token). `GET /api/hiring/review-resume/<run>.pdf` (admin session only: the résumé written after review). Distroless image: no shell inside the container. |
| **sidecar** | Python 3.14 gRPC; `ghcr.io/reh3376/career-site-sidecar:<sha>` | `sidecar:50051` | none | none (compose network only) | `Embed` (nomic prefixes `search_document:` / `search_query:`, purpose-aware; the same call serves JD retrieval, chat retrieval and Q&A phrasing vectors), `Generate` (LLM gateway, JSON-schema constrained for the JD judge, unconstrained prose for Ask Roger; sends `num_ctx` and refuses truncated results; single-shot, which is why chat streams one delta rather than token by token), `RenderResume` (Typst + pypdf, owner-password locked PDF), `RenderDecisionTestReport` (matplotlib charts and a reportlab layout, drawn from a document the api wrote: two PDFs out, a participant's copy and an owner's copy; no figure is computed and no sentence chosen here), `Health` reports `embedder_ready`, `llm_ready`, `llm_provider`, `renderer_ready`. Providers are env-selected (`stub` / `ollama`); the LLM can live on a different Ollama host than the embedder (`OLLAMA_LLM_URL`). |
| **ollama** | `ollama/ollama:latest` | `ollama:11434` | none | none | Embedding host (`nomic-embed-text`, ~275 MB, pulled on first boot into the `ollama_models` volume) and, since 2026-09-22, the LLM host (`qwen3:4b-q8_0`). **Two** models resident since 2026-10-01 (`OLLAMA_MAX_LOADED_MODELS=2`), so a chat question no longer evicts the embedder it just used. `OLLAMA_NUM_PARALLEL=1`, so there is one KV cache slot: the chat prompt prefix is held in it by a one-minute warmer, and a JD run takes the slot while it runs. `OLLAMA_KEEP_ALIVE=30m`, flash attention on, q8_0 KV cache. Always on in prod; dev opt-in via `docker compose --profile embed` (dev usually points the sidecar at the host's own Ollama instead). Memory-capped by `OLLAMA_MEM_LIMIT` (prod `7g`); `OLLAMA_KEEP_ALIVE` unloads idle models. |
| **postgres** | `pgvector/pgvector:pg16` | `postgres:5432` | dev: `5432`; prod: none | app role `career` / `POSTGRES_PASSWORD`; read-only role `career_admin_readonly` / `DB_READONLY_PASSWORD` for `/admin/db` (migration `00005`) | Data volume `postgres_data`. pgvector with `vector(768)` + HNSW cosine index on `corpus_chunks`. |
| **minio** | `quay.io/minio/minio:latest` | `minio:9000` (S3), `minio:9001` (console) | dev: `9000`, `9001`; prod: none | `MINIO_ROOT_USER` / `MINIO_ROOT_PASSWORD` | Provisioned for uploads and object storage; not yet used by the api (résumé PDFs are stored on the submission row for now). |
| **mailpit** | `axllent/mailpit:v1` (dev only) | `mailpit:1025` (SMTP), `mailpit:8025` (web UI) | dev: `1025`, `8025` | none | Prod uses Resend; the service is under the `disabled` profile in the prod overlay. |
| **v2c** | Next.js 16 + Python `dd214kw` + tesseract; `ghcr.io/reh3376/v2c-translator:<sha>`, built by [v2c-translator](https://github.com/reh3376/v2c-translator), not this repo | `v2c:3009` | none | none (public); Cloudflare Turnstile on every upload (`TURNSTILE_SITE_KEY` / `TURNSTILE_SECRET_KEY`, the api's pair) | The veterans' military-to-civilian translator, served by caddy at `/v2c` with its own CSP. `V2C_MODE=hosted`: refuses to boot without the Turnstile secret, rate-limits per `X-Real-IP`, runs at most `V2C_MAX_CONCURRENT` translations with a bounded queue. Uploads are read in a memory-only tmpfs (`/tmp/v2c`) and deleted when the report is written; read-only root FS; never logs file names or contents. Health: `GET /v2c/api/healthz`, `GET /v2c/api/readyz`. Tag in `V2C_IMAGE_TAG`, rolled by `deploy/rollout-v2c.sh`, never by `rollout.sh`. |

### Bind mounts into `api`

| Container path | Host source | Mode | Purpose |
|---|---|---|---|
| `/corpus` | `apps/web/content` (repo checkout) | ro | public corpus (`visibility=public`); `ReindexCorpus scope=public` |
| `/corpus-private` | prod: `/opt/career-site-private/corpus` (fed by `make sync-corpus`); dev: `./.corpus-private` (`make stage-corpus`) | ro | private corpus (`visibility=corpus_only`, never quoted on the site); `ReindexCorpus scope=private` |

### Hosts

| Host | Type | Access | Notes |
|---|---|---|---|
| `5.161.62.205` (rogerhenley.dev) | Hetzner **CPX41** (8 vCPU / 16 GB nominal, 15.2 GB usable / 40 GB disk, 2 GB swapfile), Ubuntu 24.04, Ashburn VA. Rescaled CPX11 to CPX31 on 2026-09-21, CPX31 to CPX41 on 2026-09-25. This box is the ceiling: no further server spend, fit the workload to it. | `ssh career@5.161.62.205` (key auth; `career` has sudo and docker) | Deploy dir `/opt/career-site` (git checkout of `main`); private corpus at `/opt/career-site-private`. The stack returns after a reboot on Docker's `restart: unless-stopped` policy; there is no systemd unit (see `deploy/README.md`). Never `compose stop` before a planned reboot. |
| owner's Mac | local dev | n/a | `docker compose up -d` with the sidecar pointed at the host's Ollama (`host.docker.internal:11434`); `qwen3:4b-q8_0` and `nomic-embed-text` pulled locally. The 14b was dropped (does not fit the box) and the 8b OOM-killed it; the 4b is the model in both places. |

---

## Environment variables (by service)

Every prod variable, with comments, is in [`.env.prod.example`](.env.prod.example). This table is the quick map.

### api

| Var | Purpose | Where set |
|---|---|---|
| `API_ADDR` / `API_ENV` | listen address / environment tag | prod `:8080` / `production` |
| `DATABASE_URL` | app pool DSN | built from `POSTGRES_PASSWORD` |
| `DATABASE_URL_READONLY`, `DB_READONLY_PASSWORD` | `/admin/db` read-only pool; password applied via `ALTER ROLE` on boot | `.env.prod` |
| `SIDECAR_ADDR` | sidecar gRPC target | `sidecar:50051` |
| `WEB_BASE_URL` | absolute URL in outbound email links | `https://${SITE_DOMAIN}` |
| `MAIL_FROM`, `OWNER_CONTACT_EMAIL`, `EMAIL_PROVIDER`, `RESEND_API_KEY` | transactional email (Resend in prod, mailpit in dev) | `.env.prod` |
| `DECISION_TOKEN_SECRET` | HMAC key for one-click Accept / Decline links | `.env.prod` (hex) |
| `COOKIE_SECURE`, `SESSION_TTL_HOURS`, `PWNED_CHECK_ENABLED` | session cookie flags, lifetime (default 30 d), HIBP check | prod `1`, default, `1` |
| `ADMIN_USERNAME`, `CAREER_SITE_ADMIN_PW` | admin bootstrap | `.env.prod`; dev `.env` |
| `CORPUS_ROOT`, `CORPUS_PRIVATE_ROOT` | corpus mounts (see above) | `/corpus`, `/corpus-private` |
| `JD_PIPELINE_TIMEOUT_SECONDS` | wall-clock budget for one JD run (score, assess, résumé, PDF), counted from the moment the run gets the single pipeline slot (one pipeline at a time) | prod `3600` (example file says `1200`; the 4b on 4 vCPU needs 15 to 30 min per JD) |
| `AGENT_LOGIN_USERNAME`, `AGENT_SESSION_TTL_HOURS` | the agent account's fixed sign-in name and the life of a session minted by a one-time password from `/admin/agent` (FSD FR-AUTH-20); the account row is created at boot with no standing password | default `agent@345` / `8`, passed through compose with those defaults |
| `JD_MATCH_THRESHOLD` | seeds the `jd_fit_bands` row in `app_settings` on first read (the "strong" band, which is the résumé gate); after that the bands are edited on `/admin/jd`, not here | prod `0.70` (code default `0.55`) |
| `LLM_NUM_CTX` | context window the api budgets prompts to; compose sets it from `SIDECAR_LLM_NUM_CTX` so the two never drift | prod `8192` |
| `LLM_MONTHLY_CALL_CAP` | LLM gateway calls per calendar month, 0 = unlimited | prod `2000` |
| `PMD_API_ENABLED` | `1` serves the PM data API (`PmDataService`, [`docs/pm-data-api.md`](docs/pm-data-api.md)); anything else makes every procedure answer `unavailable` to every service token, which is how all tokens are cut off at once. Both compose files default it to `1` | `0` |
| `PMD_RATE_PER_MIN` | calls one service token may make in a minute, in bursts of ten | `60` |
| `PMD_EXPORT_PER_MIN` | `ExportPmDataset` calls one service token may make in a minute, within the above | `10` |
| `PMD_MIN_GROUP_SIZE` | fewest respondents a group of a grouped PM data query (`QueryPm` with `group_by`) may hold and be in an answer; a smaller group is left out, keys and figures both, at every scope and for every token, and inside a group that is shown the same number is the fewest respondents a figure of a column, or a value in a distribution, may come from (ADR 0037). Read at start-up; a value under 3 is taken as 3. Reported by the manifest and by every grouped answer | `5` |
| `PMW_COLLECT_CONTACT` | show the optional follow-up email box on the PM workflow review (`/pm_workflow`); the address lives in `pmw_contacts` and never reaches an export. `docker-compose.prod.yml` defaults it to `1` (owner's decision, 2026-12-15) | `0` |
| `LLM_ALLOW_STUB` | let the structured assessor run against the stub provider (CI only) | `0` |
| `RESUME_PDF_OWNER_PASSWORD` | owner password locking edits on generated résumé PDFs; empty skips the PDF | `.env.prod`; dev `.env` (never committed) |

### web

| Var | Purpose | Where set |
|---|---|---|
| `PORT`, `HOSTNAME` | Next.js bind | `3000`, `0.0.0.0` |
| `API_URL` | server-side base URL for `callApi` | `http://api:8080` |
| `NEXT_PUBLIC_API_URL` | client-side base URL | `https://${SITE_DOMAIN}` |
| `LINKEDIN_URL`, `GITHUB_URL` | outbound links, read at request time by the server components (header icons, hero, OT strip, footer, hamburger); empty hides the link. `NEXT_PUBLIC_*` variants are accepted as fallbacks. | `.env.prod` |
| `JD_MATCH_THRESHOLD` | fallback for the gate quoted on the JD pages when the `GetJdReviewConfig` call fails; the live bands come from the api | same value as the api |

### sidecar

| Var | Purpose | Where set |
|---|---|---|
| `SIDECAR_ADDR`, `SIDECAR_MAX_WORKERS` | gRPC bind, thread pool | defaults |
| `SIDECAR_EMBED_PROVIDER` | `stub` or `ollama` | prod `ollama` (since 2026-09-21); dev `ollama` when the host Ollama is up |
| `OLLAMA_URL`, `OLLAMA_EMBED_MODEL`, `SIDECAR_EMBED_DIMENSIONS` | embedder target; dimension is locked to 768 by the schema | `http://ollama:11434`, `nomic-embed-text`, `768` |
| `SIDECAR_LLM_PROVIDER`, `OLLAMA_LLM_MODEL` | LLM gateway; live on prod since 2026-09-22 (`docs/cutover-local-to-prod.md`, `docs/llm-tuning-log.md`) | prod `ollama` / `qwen3:4b-q8_0`; dev the same against the host Ollama |
| `OLLAMA_LLM_URL`, `OLLAMA_API_KEY` | where the LLM runs: the box's ollama, or another Ollama host (e.g. a workstation over a tailnet); the key only for a hosted Ollama endpoint | prod `http://ollama:11434`, key empty |
| `SIDECAR_LLM_NUM_CTX` | context window requested per call; Ollama's default silently truncates, so the sidecar sends `num_ctx` and rejects truncated results | prod `8192` |
| `SIDECAR_LLM_TIMEOUT_SECONDS` | per-call LLM timeout; judge calls take ~100 to 135 s and a résumé ~13 min on the box | prod `3000` (example file says `900`) |

### ollama

| Var | Purpose | Where set |
|---|---|---|
| `OLLAMA_EMBED_MODEL` | model pulled at container start | `nomic-embed-text` |
| `OLLAMA_MEM_LIMIT`, `OLLAMA_KEEP_ALIVE`, `OLLAMA_NUM_PARALLEL` | container memory cap, idle unload, concurrency | prod `7g`, `30m` (read from the box's `.env.prod` 2026-09-22; overlay default `5m`), `1` |
| `OLLAMA_MAX_LOADED_MODELS`, `OLLAMA_FLASH_ATTENTION`, `OLLAMA_KV_CACHE_TYPE` | memory levers for running the LLM next to the embedder: one resident model, flash attention, 8-bit KV cache (about 1 GB off the peak; the first run with both models resident and a full-precision cache OOM-killed llama-server) | prod `1`, `1`, `q8_0` |

### v2c

| Var | Purpose | Where set |
|---|---|---|
| `V2C_IMAGE_TAG` | which v2c-translator build runs; moved only by `deploy/rollout-v2c.sh` | `.env.prod` (overlay default `main`) |
| `V2C_MODE` | `hosted` turns on Turnstile, rate limit, hosted privacy copy and `/v2c` base path | prod overlay: `hosted` |
| `TURNSTILE_SITE_KEY`, `TURNSTILE_SECRET_KEY` | robot check on uploads; the same pair the api uses, same hostname | `.env.prod` |
| `V2C_MEM_LIMIT`, `V2C_CPUS` | container caps; ~1.2 GB per concurrent scanned-PDF translation before the one-pass image, about half after | overlay `3g`, `2.0` (set `1536m` once the one-pass image is live) |
| `V2C_MAX_CONCURRENT`, `V2C_QUEUE_MAX` | translations at once / waiting before a 503 | overlay `2`, `8` |
| `V2C_RATE_LIMIT`, `V2C_RATE_WINDOW_MINUTES` | translations per visitor per window, keyed on caddy's `X-Real-IP` | overlay `10`, `10` |
| `V2C_MAX_BODY_MB`, `V2C_TMPDIR` | request size cap / where uploads are read (the tmpfs) | overlay `25`, `/tmp/v2c` |

### caddy

| Var | Purpose | Where set |
|---|---|---|
| `SITE_DOMAIN`, `LETSENCRYPT_EMAIL` | certificate name + ACME contact | `.env.prod` |

---

## Database schema

Migrations live in [`services/api/internal/db/migrations/`](services/api/internal/db/migrations/) and run automatically on api boot via goose. The head migration is whatever the directory's highest number is; this
line used to name one and fell six behind. `deploy/live-check.sh` prints
the version running in production on every rollout.

| # | File | Purpose |
|---|---|---|
| 00001 | `init.sql` | users, sessions, email_tokens, approval_decisions, audit_log |
| 00002 | `users_org_role.sql` | organization + stated_role fields |
| 00003 | `whitelist_and_expiry.sql` | access_grants, users.expires_at, `access_ttl` enum |
| 00004 | `support_messages.sql` | contact form storage |
| 00005 | `admin_readonly_role.sql` | `career_admin_readonly` role + grants |
| 00006 | `user_notification_status.sql` | `last_notification_{kind,at,error}` on users |
| 00007 | `admin_saved_queries.sql` | per-admin saved SQL for `/admin/db` |
| 00008 | `activity_events.sql` | member activity stream |
| 00009 | `jd_submissions.sql` | JD upload requests |
| 00010 | `support_hiring_fields.sql` | hiring-inquiry fields on contact messages |
| 00011 | `ask_roger_corpus.sql` | pgvector, `corpus_documents`, `corpus_chunks` (HNSW cosine) |
| 00012 | `notification_deliveries.sql` | one row per outbound email attempt |
| 00013 | `corpus_visibility.sql` | `corpus_documents.visibility` (public / corpus_only) |
| 00014 | `corpus_chunk_embedder.sql` | `corpus_chunks.embedder_model`, `embedded_at` (drives the embed sweep) |
| 00015 | `llm_usage_and_jd_assessment.sql` | `llm_usage` ledger; `jd_submissions.retrieval_score`, `assessment`, `result_token`, résumé columns |
| 00016 | `jd_resume_json.sql` | verified structured résumé with source chunk ids |
| 00017 | `jd_resume_pdf.sql` | locked PDF bytes + page count on the submission |
| 00018 | `jd_submitter.sql` | `jd_submissions.user_id` (JD upload is members-only) |
| 00019 | `decision_log.sql` | one row per model verdict with the evidence, prompt and response it saw; human verdict + note for `/admin/decisions` and the JSONL training export |
| 00020 | `jd_apply_url.sql` | `jd_submissions.apply_url` (application link the submitter gives; surfaced in the owner's outcome email) |
| 00021 | `jd_progress.sql` | `jd_submissions.progress_pct`, `progress_stage` (written by the pipeline, read by the submitter's progress modal) |
| 00022 | `app_settings.sql` | key/value settings table; holds `jd_fit_bands` (owner-editable on `/admin/jd`, cached 15 s) |
| 00023 | `events.sql` | `events` product-analytics stream (name, anon id, properties), indexed by name and time |
| 00024 | `tenants.sql` | the tenancy seam of ADR 0029: `tenants` plus tenant columns on `events` and `decision_log`, one row, no behaviour change |
| 00025 | `jd_runs.sql` | one immutable row per pipeline attempt: model, prompts, scores, timings. A re-score opens attempt two rather than overwriting attempt one |
| 00026 | `outcomes_feedback.sql` | `jd_outcomes` (what happened to an application) and `jd_feedback` (the submitter's view of the review) |
| 00027 | `golden_set.sql` | `golden_postings` with the owner's above/below-gate label, `eval_runs` and `eval_items`: the evaluation harness |
| 00028 | `metric_views.sql` | the analytics views behind `/admin/analytics`: `v_jd_runs`, `v_reliability`, `v_judge_agreement` |
| 00029 | `ungradeable.sql` | marks a judgment ungradeable so it leaves the agreement denominator instead of counting against the model |
| 00030 | `golden_selection.sql` | partial index for finding unlabelled golden postings |
| 00031 | `gate_views.sql` | `v_gate_reliability`, `v_gate_agreement`, `v_gate_latency` |
| 00032 | `agreement_scope.sql` | scopes `v_judge_agreement` so eval submissions do not pollute the human-graded numbers |
| 00033 | `reliability_scope.sql` | the same scoping for `v_reliability` |
| 00034 | `agreement_counts_evals.sql` | corrects the agreement counts across evaluation runs |
| 00035 | `expiry_warning_sent.sql` | `users.expiry_warning_sent_at`, which stopped the access-expiry reminder re-sending on every API restart |
| 00036 | `run_retrieval_scope.sql` | `jd_runs.retrieval_scope`, so every run records which corpus scope it actually read |
| 00037 | `eval_run_documents.sql` | what the corpus held when an evaluation started: document id, title, kind, visibility and chunk count, captured before anything is scored |
| 00038 | `gate_rows_survive_no_data.sql` | a gate criterion with no data says so rather than vanishing from `v_gate` |
| 00039 | `decision_log_failures.sql` | keeps the model's output when a call fails, not only when it succeeds |
| 00040 | `eval_manifest_content_hash.sql` | `content_hash` per document on the manifest, so an edit that preserves the chunk count is no longer invisible |
| 00041 | `meeting_bookings.sql` | meetings members have booked, with an exclusion constraint so two members cannot hold the same slot |
| 00042 | `jd_run_phases.sql` | `jd_runs.phase_ms`: where the time went inside a run, as distinct from how long it took |
| 00043 | `calendar_connection.sql` | one row holding the Google credential the booking flow needs, and nothing about what is on the calendar |
| 00044 | `meeting_contact.sql` | how a meeting actually happens (mode, location, contact), which a time on a calendar does not record |
| 00045 | `chat_conversations.sql` | Ask Roger's conversation store (FR-CHAT-08) |
| 00046 | `corpus_chatbot_include.sql` | whether the assistant may draw on a document at all; a different axis from visibility and deliberately not merged with it |
| 00047 | `qa_bank.sql` | the Q&A bank: the owner's own answers served verbatim, with phrasings |
| 00048 | `decision_log_training_targets.sql` | turns a graded decision into a usable training example |
| 00049 | `decision_test.sql` | the decision test (§5.14): `dt_items` with the answer key, `dt_participants` kept apart from the measurements, `dt_sessions`, `dt_answers` (the grain), `dt_recalls`, `v_dt_answers` |
| 00050 | `decision_test_synthetic.sql` | `is_synthetic`, marking a run no human took; kept separate from `instrument_version` on purpose |
| 00051 | `decision_test_items.sql` | thirty scored items and three practice ones, as data rather than code, with rotated option positions |
| 00052 | `decision_test_composition.sql` | `position`, and the block composition interleaved so every block carries the same family mix. Before this, families were blocked and load was confounded with item family |
| 00053 | `decision_test_memory_failure.sql` | `digits_held`: recall severity scored against what was retained rather than against what was correct |
| 00054 | `decision_test_metrics.sql` | the seven decision-test metric views (`docs/metrics.md`), plus `dt_confident_threshold()` and `dt_load_rank()` |
| 00055 | `decision_test_curve_by_version.sql` | the load and calibration curves grouped by item set and instrument version, so runs under different items or timings never pool into one claim |
| 00056 | `decision_test_review.sql` | the owner's curation judgement on whether a run, or one block of it, is fit to use; the dataset nobody has vouched for is not a dataset |
| 00057 | `decision_test_attempts.sql` | which sitting this is for a person, recorded as observations rather than as a conclusion, because people may take the test more than once |
| 00058 | `decision_test_attempt_rule.sql` | the attempt sequence derived in one place, after the per-row version disagreed with itself in production data |
| 00059 | `decision_test_item_pools.sql` | `dt_session_items` and the per-family quota: every run draws its own questions and no item repeats within a test |
| 00060 | `decision_test_private_bank.sql` | retires the published items and seeds the 90-item private bank, so the answer key is not readable in a public repo |
| 00061 | `decision_test_regrade_misaligned.sql` | re-grades answers scored against the wrong item after the draw landed and `SubmitAnswer` kept resolving by bank position |
| 00062 | `decision_test_feedback.sql` | adds `support_messages.dt_session_public_id` and the `decision_test_feedback` category, so a participant can write from the thanks page without a name and the note can be read beside its own run |
| 00071 | `pilot_answer_notes.sql` | `pilot_answers.note`, the participant's free note beside each survey answer, for the owner to read (FSD FR-PLT-05 amended) |
| 00072 | `pilot_comment_answer.sql` | `pilot_comments.answer`, the three-way answer on a workflow step (matches, differs, absent), counted across participants (FSD FR-PLT-09 amended) |
| 00079 | `decision_test_reports.sql` | The decision test's results report (FSD FR-DT-21 to 24): `dt_reports` (one row per build, both PDFs on the row, versions kept), `dt_report_jobs` (the retry ledger for a renderer that is down) and `dt_result_emails` (every results email, with a partial unique index that makes the automatic one happen once per run). Backfills a `settled` row for every run already finished, so the first sweep builds their reports and emails nobody |
| 00084 | `pm_data_codebook.sql` | `canonical_id` on the five child datasets (FSD FR-PMD-16): the id an instrument item keeps in every form version, its kind and its id (`task.D01`, `tool.T01`, `time_split.S1`, `question.Q1`, `profile.role`), as the data API's codebook names it; NULL for a task or tool the respondent added. Appended to `v_pmw_tasks`, `v_pmw_tools`, `v_pmw_time_split`, `v_pmw_open_answers` and `v_pmw_answers` with CREATE OR REPLACE VIEW; Down drops and rebuilds them as 00080 made them. |
| 00082 | `pm_workflow_test_runs.sql` | Test runs kept apart from real data (FSD FR-PMW-14): `pmw_review_events.kind` (`review`, `test`, `real`, CHECKed), so marking a response as a test run or back is kept in its history beside the curation judgements. A test run is a response with `is_synthetic` set; the views already keep it out of `usable`, `curated` and `everything`, and the export's `test` scope is the only one that holds it. |
| 00083 | `service_tokens.sql` | Scoped service tokens and what the PM data API reads (FSD §5.18, ADR 0034). `service_tokens`: a public id, the SHA-256 of the secret, a name, scopes from a closed vocabulary (CHECKed, and `pmw.read.curated` required), who made it and why, an expiry at most a year out, last use and a count, and revocation; rows are revoked, never deleted. `audit_log.actor_service_token`, so a call made with a token names it as its actor. `v_pmw_respondents` gains `updated_at` as its last column, which is what a caller syncs changes by (it also appears in the console's respondents export). `v_pmw_removals`: the ids that have left a scope, withdrawn or no longer readable there, as an id, a time and a reason. |
| 00085 | `pm_workflow_company.sql` | The survey's company question (FSD FR-PMW-20 and 21). `pmw_respondents.company`, the name as given and cleaned, and `company_key`, the key responses group under, worked out by the api. Both are `NOT NULL DEFAULT ''` and CHECKed: both empty or neither, the name trimmed and at most 80 characters, the key lower-case words joined by hyphens. A partial index on the key. `pmw_review_events.kind` admits `company`, for a correction made in the console. `pmw_respondents.company_group` (FR-PMD-17, ADR 0035): an opaque id the responses of one key share, real and test apart, set by the trigger `pmw_set_company_group` under an advisory lock, random and never worked out from the key, CHECKed to exist exactly when there is a key. `service_tokens_scopes_ck` admits `pmw.read.company`, which Down takes off every token that holds it. All six dataset views gain `company_group`, `company_name` and `company_key` as their last three columns (`CREATE OR REPLACE VIEW`, so no existing column moves); the data API serves the last two only to a token holding the scope. The company is not a row of `v_pmw_answers`. Responses from before the question have no group and an empty name and key. |
| 00086 | `service_token_aggregate_scope.sql` | The summaries-only scope (FSD FR-PMD-21, ADR 0037). Replaces `service_tokens_scopes_ck`: the vocabulary gains `pmw.read.aggregate`, and a token holds `pmw.read.curated` or is exactly `{pmw.read.aggregate}`, so the summaries scope is the one scope a token may hold without the scope that reads rows, and usable, test and company are held only with it. No column and no data change. Down revokes every live token that reads summaries only, with a reason (the older rule would otherwise have to hand it `pmw.read.curated`, and with it rows it was made not to read), takes the scope off every token, and restores the 00085 constraint |
| 00081 | `pm_workflow_contact.sql` | The PM workflow review's own contact page (FSD FR-PMW-13, 15): the `pm_workflow` value of `support_category`, and `support_messages.pmw_respondent_id`, the response a removal request names (shape-checked, not a foreign key, so the request outlives the response it removed). Rows in that category carry no `user_id`, `ip_hash` or `user_agent`. |
| 00080 | `pm_workflow.sql` | The PM workflow review (docs/fsd-pm-workflow.md): `pmw_instruments` (each instrument version with its consent text), `pmw_respondents` (one row per submission, anonymous `public_id` exported as `user_id`, current review verdict), narrow answer tables `pmw_task_answers`, `pmw_tool_answers`, `pmw_time_split`, `pmw_open_answers` (each row snapshots the text it answered), `pmw_contacts` (optional follow-up email, read by no view), `pmw_review_events` (append-only curation history) and `pmw_withdrawals` (tombstones). Six views `v_pmw_respondents`, `v_pmw_tasks`, `v_pmw_tools`, `v_pmw_time_split`, `v_pmw_open_answers` and `v_pmw_answers` (every answer in the form's order) are the curated datasets, each with `usable` and `curated` defined once |
| 00078 | `hiring_clarification_loop.sql` | The clarification loop (Phase 0 step 7, FSD FR-HF-13, 14, 22, 24): `clarification_requests` learns its posting, whether the fit is withheld while it is open, when the candidate was reminded and how and by which run it closed; one evidence item per answered question; vocabulary 1.2 (`activity_class`); `v_judgments_effective` gains the clarification items a judgment consumed and the judgment it supersedes; `v_clarification_open` and `v_clarification_outcomes` |
| 00077 | `hiring_review_resume.sql` | The résumé after review (FSD FR-HF-08): `review_resumes`, one row per run, the owner's alone and kept apart from `jd_submissions` so the member's review can never read it; `v_match_record` gains whether the run wrote a résumé of its own and the scope it read |
| 00076 | `hiring_override_carry.sql` | Carried overrides (the owner's decisions on step 6, FSD FR-HF-08): `judgments.override_carried_from`; `v_judgments_effective` gains where a carried override came from and a derived second-look mark; `v_determination_agreement` and `v_basis_agreement` count each decision once, leaving carried copies out |
| 00075 | `hiring_match_record_viewer.sql` | The match record as a person reads it (Phase 0 step 6, FSD FR-HF-08, 10, 17). No table changes: `v_match_record` gains the requirement versions judged in reading order, the run's trigger and the corpus document count; `v_judgments_effective` gains the evidence cited, the reported facts, the whole override and the decision-log row; a partial index on judgments that carry an override |
| 00074 | `hiring_requirement_editing.sql` | The requirement as an editable row (Phase 0 step 5, FSD FR-HF-01, 02, 03, 23): `requirements.class` (required, preferred, ideal), `equivalency`, `included`, `released_at` and `released_by`; one released version and one pending draft per requirement (two partial unique indexes); vocabulary 1.1 (`requirement_class`, `scope_unit`, `credential_level`, `relationship_kind`); `concepts.match_terms`, which is how a requirement finds its catalog entries; `v_dual_write_agreement` reads the class and formula v4; `v_judgments_effective` gains the class, inclusion and whether a person wrote the version; new `v_requirement_edits` |
| 00073 | `hiring_judgments_per_run.sql` | One judgment per requirement per run (unique index); `v_dual_write_agreement` recomputes the v2 score from the judgment rows for records under formula v3 (Phase 0 step 4, FSD FR-HF-04, FR-HF-07) |
| 00070 | `pilot_notes_and_review.sql` | the owner's side of the pilot in the database (FSD FR-PLT-16/17): `pilot_notes` (one note per target per session, cascade from the session) and the curation judgement on `pilot_sessions` (`review_status`, `review_note`, `reviewed_at`, `reviewed_by`) |
| 00069 | `hiring_views.sql` | the hiring views: `v_match_record`, `v_judgments_effective`, `v_catalog_counts`, `v_determination_agreement`, `v_basis_agreement`, `v_keyword_baseline` and `v_dual_write_agreement`, the production check that every run's match record agrees with `jd_runs` (docs/framework-research/14 §2.4, §4) |
| 00068 | `hiring_catalog.sql` | `concepts`, `equivalence_catalog` and `catalog_events` (FSD FR-HF-15/16), seeded with the 24 starter assertions of docs/framework-research/05 §1.4; confirmations and rejections derive from the events, never stored |
| 00067 | `hiring_clarification.sql` | `clarification_requests` and `clarification_items` (FSD FR-HF-13/14), tables only until Phase 0 step 7, and the `evidence_items` key that names an answer |
| 00066 | `hiring_core.sql` | the hiring framework's core (FSD §5.15, Phase 0 step 3): `roles`, `candidates` (the owner, fixed id) and `corpus_documents.candidate_id`, `vocab_codes` seeded with vocabulary 1.0, `requirements` (one row per version), `evidence_items`, `match_records` (keyed by `jd_runs.run_id`) and `judgments` (empty until step 4); the JD pipeline writes rows beside its jsonb assessment from this migration on |
| 00065 | `pilot.sql` | the employer-side pilot (FSD §5.16): `pilot_instruments` (the survey definition as fielded), `pilot_sessions` (one per participant per version, resumable), `pilot_answers` (with the per-item flag), `pilot_section_events` (open and submit instants) and `pilot_comments` (on the match-record rows and workflow nodes) |
| 00064 | `pilot_access.sql` | adds `users.pilot_approved` and `access_grants.pilot` (the pilot area gate and the whitelist flag that sets it, FSD FR-PLT-01/02), `email_tokens.attempts` (forgot-password by 5-digit code, FR-AUTH-19), and `agent_passwords` (one-time passwords for the agent account, FR-AUTH-20: fifteen minutes, single use, one live at a time) |
| 00063 | `decision_test_timer_condition.sql` | adds `dt_sessions.timer_visible`, the randomised per-question countdown condition, assigned server-side as a coin flip and recorded beside `audio_mode` and `device_class` because it splits the sample |

Roles: `career` (app owner, full DML), `career_admin_readonly` (SELECT-only; bounds the `/admin/db` blast radius).

---

## API surface

Generated reference: [`docs/api/README.md`](docs/api/README.md) (kept fresh by `make docs-api`; CI's `check-gen` step fails on drift).

Services shipped:

- **AuthService**: Register / Verify / Login / Logout / ForgotPassword / ResetPassword
- **MemberService**: GetMe / GetHistory (rest still stubbed)
- **ContactService**: SubmitContact (incl. hiring inquiry)
- **ActivityService**: RecordEvents (client beacon)
- **JdService** (members): SubmitJd / GetJdResult / ListMySubmissions / GetJdReviewConfig (the live fit bands); the owning member's session or the result token releases verdicts, résumé and PDF
- **AdminService**: contacts, registrations + member detail (with email delivery history + resend), access whitelist, activity, db console, corpus (ingest, reindex public/private and embed sweep as jobs via RunJob / GetJob with progress), JD submissions + detail + re-score + fit bands (GetJdFitBands / SetJdFitBands), decision log (ListDecisionLog / ReviewDecision / ExportDecisionLog), operations (GetOpsStatus: is the box busy, what the runner remembers, pipeline counts, host load; GetJobDetail: a job's full event timeline with the gap between reports), evaluations (ListGoldenPostings / UpsertGoldenPosting / SetGoldenActive / LabelGoldenPosting / ListEvalRuns / GetEvalRun, with RunJob(JOB_KIND_EVAL_QUICK) starting a run)
- **SystemService**: GetVersion (build info); GetGovernanceStatus is declared in the proto but has no api handler (Unimplemented)
- **Declared but unimplemented** (the proto is the contract, not the state): `AdminService.TestRetrieval` returns 501, so the retrieval tester of FR-ADM-06 has neither handler nor UI; `SystemService.GetGovernanceStatus` likewise; on the sidecar, `Rerank`, `Classify`, `RunJob` and `GetJob`
- **SidecarService** (internal gRPC): Embed / Generate / RenderResume / RenderDecisionTestReport / Health; Rerank, Classify, RunJob, GetJob are declared but return UNIMPLEMENTED (the admin jobs run inside the api, not the sidecar)

---

## Operations

- **Deploy**: [`deploy/README.md`](deploy/README.md). Sequence: wait for main CI to publish all three images (check the tag exists for web, api and sidecar) → `git pull` on the box → bump `IMAGE_TAG` → `compose pull` → `compose up -d`.
- **Verify**: `deploy/live-check.sh [--submit] https://rogerhenley.dev` before and after any maintenance. It follows the members-only policy: the JD submission runs as the admin member from the server.
- **Private corpus**: `make sync-corpus` (prod) / `make stage-corpus` (dev) from `docs/personal/corpus-manifest.txt`; then `/admin/corpus` → reindex + embed sweep. Both run as jobs with a progress readout; the page can be left and reopened.
- **Gallery**: `make photos` builds EXIF-stripped WebP derivatives from `docs/personal/images` per `apps/web/content/photos/*.md`.
- **Evaluations**: `/admin/evals` labels golden postings above or below the gate and starts a run as a job. A run scores every active posting through the real pipeline, about 4h50m for nine on the box, and records gate accuracy, ordering violations and margin. **Never deploy while one is running**: the runner keeps jobs in memory and recreating the api container kills them. `/admin/ops` answers whether anything is running. How to run and read one: [`docs/evaluation.md`](docs/evaluation.md). History and findings: [`docs/llm-tuning-log.md`](docs/llm-tuning-log.md).
- **Document conversion**: `.docx` and `.pdf` into corpus Markdown via `scripts/docx_to_md.py` and `scripts/extract_docs.py`; résumés via `scripts/resume_to_md.py` and `scripts/render_resume_pdf.py`. Checked by UCTS (`make ucts`, gated in CI): see [`docs/tests/ucts/README.md`](docs/tests/ucts/README.md).
- **Corpus undo**: `deploy/backup/corpus-snapshot.sh` (`status` / `snapshot` / `revert-since <id>` / `restore <dump>`). The API has no delete, so an ingest is otherwise permanent. Prefer `revert-since`: ingestion only inserts.
- **JD reviewer**: one pipeline at a time, 15 to 30 min per JD on the box. A failed assessment marks the row failed (it never falls back to the retrieval score); use Re-score on `/admin/jd`. Fit bands (very strong ≥ 0.85, strong ≥ 0.70 = the résumé gate, possible ≥ 0.55, weak ≥ 0.35) are edited on `/admin/jd`. Every verdict lands in `/admin/decisions` for human review. Calibration and history: [`docs/llm-tuning-log.md`](docs/llm-tuning-log.md); the member-facing flow: [`docs/jd-submitter-workflow.md`](docs/jd-submitter-workflow.md); the review surface: [`docs/decision-log.md`](docs/decision-log.md).
- **LLM cutover** (done 2026-09-22): [`docs/cutover-local-to-prod.md`](docs/cutover-local-to-prod.md).

---

## Where to look next

- **[README.md](README.md)**: high-level architecture + getting started
- **[docs/FSD.md](docs/FSD.md)**: functional spec
- **[docs/adr/](docs/adr/)**: architecture decision records
- **[deploy/README.md](deploy/README.md)**: prod deployment
- **[docs/llm-tuning-log.md](docs/llm-tuning-log.md)**: LLM experiments and calibration per model
- **[docs/decision-log.md](docs/decision-log.md)**: decision review and training export
- **[docs/jd-submitter-workflow.md](docs/jd-submitter-workflow.md)**: the submitter's flow
- **[.env.prod.example](.env.prod.example)**: every prod env var, with comments
