# Backlog

Open work. Reviewed 2026-09-22 after the event stream (data layer D1)
landed, and again on 2026-10-05, when four entries turned out to
describe a system that no longer exists: the meeting scheduler was
listed as never built (it shipped 2026-09-29 and was serving real slots
when checked), the Google seven-day token expiry (the consent screen
moved to Production), and "26 of 297 chunks still carry `****`" (0 of
324 on production). Shipped items are dropped from this file; their
history is in `docs/llm-tuning-log.md`, `docs/decision-log.md` and the
PR list.

**A backlog that is wrong is worse than no backlog**, for the same
reason the admin overview was: it is read once, found to be false, and
then never trusted again. Each sweep now says what it checked.
Items are grouped, and ordered within a group by how much they unblock.
Nothing here names a member or carries a credential.

## 1. Owner decisions

Answered 2026-09-22 unless marked open. Each decided item is now work
in the sections below.

- **Postgres app role split. DECIDED: yes, as recommended.** Run the
  api as `career_api` holding only the grants it needs, keep
  `career_admin_readonly` for `/admin/db`. One migration and one
  `.env.prod` change.
- **Backups. DONE, verified running 2026-10-02.** Nightly `pg_dump` on
  a systemd timer with 14 daily / 8 weekly / 6 monthly kept, a launchd
  job on the Mac pulling over ssh, and a weekly automated restore into
  a scratch database that counts rows against live. Last verified run
  matched on all six tables plus 36 résumé PDFs. Runbook in
  `deploy/backup/README.md`. Nothing left here.
- **Admin second factor. DECIDED 2026-09-22: yes, with the admin
  choosing email or SMS per sign-in.** Open detail: email codes cost
  nothing and reuse the existing provider; SMS needs a paid number and
  a provider account, so the SMS path ships behind a flag and stays off
  until Roger funds it. Same phone column and provider then serve the
  SMS password reset already in section 4.
- **Registration friction. DECIDED: organization and stated role become
  optional.** Only name, email and password are required. The fields
  stay on the form because they are useful when they are filled in.
- **Anonymous access. DECIDED in principle: registration is still
  required for the reviewer, but more evidence is shown before the
  gate.** The shape is in section 6; the remaining call is how far to
  go, which Roger picks from the tiers written there.
- **OT mode contrast tokens.** Not a decision; treated as a fix and
  scheduled in section 6.
- **Résumé length. DECIDED: two pages is the maximum.** Shorter is
  fine. Anything that does not fit becomes a link to a page on
  rogerhenley.dev rather than a third page.
- **Facts sheet. DECIDED: the "robotics and vision" line stays.**
- **Gallery. DECIDED: the `reh-shot0x` portraits are real professional
  headshots, and any image under `docs/personal` may be published.**
  That covers the client photos as the owner's call; captions still
  need writing per photo.
- **Articles. DECIDED: public.** Most were posted publicly on LinkedIn
  already, so gating them buys nothing and costs discovery.

## minio is no longer anonymously pullable

`quay.io/minio/minio:latest` began returning 401 to anonymous pulls on
2026-09-30, mid-rollout. Verified that quay issues an anonymous token
and then still refuses the manifest, so this is a policy change rather
than a blip, and pinning a tag does not help.

Nothing is broken today: the running container keeps its cached image,
and `deploy/rollout.sh` now pulls only the three images this repository
publishes, so a release can no longer be broken by a third party.

**Still open:** the box cannot pull a *new* minio. That matters the
first time it has to be recreated on a fresh host, or when a
vulnerability needs patching. Options are a registry credential in
`.env.prod`, mirroring the image into ghcr next to ours, or replacing
minio with something else. Object storage is only used for the private
corpus, so the blast radius is small and the decision is not urgent.

## 1b. Direction, settled 2026-09-22

A go-to-market plan (`docs/personal/review/GTM.md`, gitignored) proposes
turning the reviewer into a multi-tenant product. The owner's reading of
it, which sets the order of everything below:

- **The platform is proof for a senior role first**, a product second.
  So the work is depth on one corpus and evidence that it works, not
  tenancy, billing or support. Timelines in that document are not
  commitments.
- **The one real user is the owner.** No beta cohort until the thing
  runs very well for him.
- **Funding comes before the platform.** The repository split, the
  private platform repo and anything with a monthly bill wait for it,
  so no answer yet on the spend ceiling.
- **Build so none of it has to be undone.** Where a long-term shape can
  be adopted for almost nothing today, adopt it. The first instance is
  the tenancy seam, ADR 0029, shipped the same day.

Open from that conversation: whether "dossier" is the right word to
build a brand on, and the fact that seeker documents would bring other
people's confidential material into the corpus. Neither blocks anything
while the only user is the owner.

## 1c. Enterprise readiness (opened 2026-11-10)

Opened the day the owner stated the end goal: a two-sided hiring
platform, built to be integrated into an enterprise and likely sold to
an ADP- or Workday-class buyer. `docs/roadmap.md` holds the goals, the
stages and the full readiness table with what exists today; this
section holds only the open work, grouped by the stage the roadmap
assigns it. Nothing here runs before the pilot (stage A) and Phase 0
(stage B) close, and the stage D items wait for funding (§1b).

**Before stage C, the first employer.**

- Decide where new framework code lives. The repository is MIT-licensed
  and public, so its code is not exclusive to a buyer; the private
  platform repository in §1b is the candidate home. Confirm with counsel
  the ownership position on AI-assisted code. Roadmap §6 row 12.
- A written threat model and an incident-response runbook. Row 5.
- Person-level data rights: consent to activity recording at
  registration (FR-AUTH-10), member self-service (FR-AUTH-11), export of
  held data (FR-HIST-05), the 24-month retention job (FR-HIST-06). Row 3.
- A lawful design for disparate-impact analysis over match records, and
  a legal review of the employment-AI rules that apply (New York City
  Local Law 144, the EU AI Act's high-risk rules as deferred, Colorado's
  SB 26-189, U.S. disparate-impact law). Row 8.
- The P5 decisions in `framework-research/00-todo.md`: confidential
  material in the corpus, the baseline design, the throughput path,
  K-04.

**Stage D, the platform (funded).**

- Row-level security keyed on `tenant_id`; retrofit `users`,
  `jd_submissions` and `corpus_documents`; tenant resolution from the
  host. Row 1.
- OIDC and SAML single sign-on; SCIM provisioning; roles that follow the
  hiring workflow; the second factor revisited for a multi-admin tenant.
  Row 2.
- Per-tenant retention settings; audit export to a customer's log
  system with a retention rule for audit rows. Rows 3 and 4.
- A software bill of materials, an external penetration test, a SOC 2
  readiness assessment. Row 5.
- A public API versioning policy; per-tenant service accounts and keys;
  webhooks for match-record and stage events. Row 6.
- Posting ingestion from applicant tracking and HR systems; candidate
  evidence import with consent; published JSON schemas for requirement
  and match record. Row 7.
- A model card per judge version; candidate-facing notice and
  explanation; a bias-audit procedure. Row 8.
- Monitoring and alerting, written service-level objectives, a second
  node or managed Postgres, a disaster-recovery runbook. Row 9.
- A hosted-model option behind the same contract; cross-candidate
  batching; a cheap first-pass judge with escalation. Row 10.
- A formal WCAG 2.1 AA audit before the first enterprise customer.
  Row 11.

## 2. Data layer (Roger's stated priority)

D1 shipped 2026-09-22 (`docs/events/README.md`). Remaining, in order:

- **D1 follow-ups.**
  - `EVENT_IP_SALT` was generated and set on the server during the
    2026-09-22 deploy. Done, listed here so the next environment knows
    it exists.
  - Retire `ActivityService.RecordEvents` and the `/home` activity
    beacon; they still write `activity_events` while the new beacon
    writes `events`, so `/home` views are recorded twice. The admin
    member page's activity counts should read from `events`.
  - Emit the reserved browser names once their surfaces exist:
    `article.view`, `gallery.view`, `gallery.photo_open`, `repo.click`,
    `jd.poll_abandoned`.
  - The daily anonymize job runs 24 hours from boot; move it to a fixed
    hour when the scheduler grows a cron form.
  - After the deploy, run the funnel query in the events README on
    prod and confirm rows arrive from a real phone (device class,
    referrer host, utm).
- **D2 `jd_runs`. SHIPPED 2026-09-22.** One immutable row per pipeline
  run: build, host, model, context size, prompt fingerprints (version
  plus a hash of the text, so an unversioned edit is still visible),
  corpus fingerprint with counts, queue and work time apart, and the
  outcome with its verdict counts. `run_id` rides the context onto every
  `llm_usage` and `decision_log` row. A re-score opens attempt two
  instead of overwriting attempt one, and records who asked. The admin
  JD page shows the history, so a superseded verdict can be compared
  with the one that replaced it.
  **Left over:** the old submissions have no runs, which the page says
  plainly rather than hiding. Chat will need its own run kind when it
  lands; the column is nullable for that reason.
- **D3 feedback and outcomes. SHIPPED 2026-09-22.** `jd_outcomes`, one
  revisable row per posting for what happened in the world (not
  pursued, applied, screening, interview, offer, rejected, no response,
  withdrew), and `jd_feedback`, one judgment per person per run per
  target. Ratings are a fixed vocabulary rather than thumbs, because
  "too generous" and "too harsh" point at opposite fixes and one bit
  cannot tell them apart. Feedback is tied to the run, so a re-score
  does not inherit an opinion of what it replaced, and re-rating
  replaces rather than stacks. Both are on `/admin/jd/[id]`, where the
  posting is in front of you.
  **Left over:** the submitter-facing rating on `/jd-upload` is not
  built; with one user it would only ever be the owner rating his own
  work through a second door. Build it when there is a second user.
- **D4 golden set and `eval_runs`. SHIPPED 2026-09-22.** `golden_postings`
  holds fixed postings, each asserting only which side of the gate it
  belongs on. That claim is about the world and survives a model change;
  a score would have to be rewritten on every change, and that rewriting
  is how a regression hides. An evaluation scores the whole active set
  through the real pipeline as a job, recording the same provenance a
  pipeline run does, and measures three things: gate accuracy,
  inversions (a posting expected below outscoring one expected above,
  which moving the gate cannot fix), and the margin between the two
  groups, which shrinks before anything visibly breaks. Evaluation
  submissions take the real path but are flagged, so they never reach
  the submission list or an email. `/admin/evals` runs them and reads
  the results; each row links to its derivation.
  **Left over:** the set needs Roger's real calibration postings added,
  which cannot be seeded from the repo because they live in the
  gitignored personal folder. Two placeholders exist locally only.
- **D5 views and `/admin/analytics`. SHIPPED 2026-09-22.** Ten SQL views
  (migration 00028, catalogued in `docs/metrics.md`) define every number
  once; the api selects from them and the page renders what it gets.
  Nothing recomputes a metric in Go or in a page, because two
  definitions of the same number is how a dashboard starts disagreeing
  with itself. The page is arranged by the criteria in the go-to-market
  response: reliability, agreement, time to a result, calibration,
  whether the score predicts anything, reach, model load. A criterion
  with no data says so rather than showing a zero that reads like a
  failure. The read-only console role picks up new views automatically,
  so `/admin/db` queries them directly.
- **Metrics for adapter training** (Roger opted in 2026-09-21). D2 to
  D4 cover the shape; still open are the nightly export of interactions
  and labels to object storage, and corpus lineage.

  **Corpus lineage is now half done, and the missing half is named.**
  `eval_run_documents` (migration 00037, 2026-09-29) captures what the
  corpus held when an evaluation started: document id, title, source
  kind, visibility and chunk count. That answers "which documents did
  this run read", which was previously unanswerable once the corpus
  moved on.

  It does not answer "and were they the same documents". Identity is
  captured, content is not. A document re-indexed with edited text
  keeps its id, and if the edit does not change the chunk count the
  manifest is byte-identical to the one before it. The run then looks
  reproducible when it is not, which is a worse failure than having no
  manifest, because it invites confidence.

  **CLOSED 2026-09-29**, migration 00040. `corpus_documents` already
  carried `content_hash` and already refreshed it on re-index, so
  nothing new had to be computed: it simply was not being copied into
  the manifest. Copied rather than joined, for the same reason the
  title is, so a later re-index cannot rewrite the history of a run
  that read the earlier version. Shown on `/admin/evals/<id>` beside
  the chunk count.

  **The gap proved itself the same day it was named.** The ontology
  article had 362 asterisk artifacts removed and came back from the
  re-index with exactly 26 chunks, the number it had before. Identity,
  title, kind, visibility and chunk count were all unchanged. Nothing
  in the manifest would have shown the text was different. Its hash
  is `cdf30bae...` and the previous one is gone, so runs 13 and 14
  cannot be compared on that document even now; runs from here can.

  Null for rows captured before this, which means unknown rather than
  unchanged.

## 3. JD reviewer

- **A deploy can cut off a résumé after review (2026-11-13).**
  `rollout.sh` refuses to deploy while a decision test or an evaluation
  is running; it does not look at `review_resumes`. A résumé being
  written when the api is recreated is lost, the row is closed as
  failed with the reason when the service starts, and the owner asks
  for it again. He is the only person who can start one, so he knows
  when one is in flight; if that stops being true, add the table to the
  quiet check.
- **The candidate's side of the clarification loop lives in the admin
  console (2026-11-15).** The six clarification methods are ADMIN and
  the pages are under `/admin/questions`, because in Phase 0 the
  candidate is the owner. When a candidate has an account of their own
  (D-33) the methods move to that session, the pages move out of the
  console, and the read of one questionnaire has to check that it is
  the caller's. What a candidate is sent is already the right shape:
  the posting's words, the question and the inputs, nothing scored.
- **A verdict that rests only on the candidate's word reads as met
  (2026-11-15).** By the owner's decision 10 an answer counts in full
  in Phase 0, and the record marks the row and reports the share. The
  first local runs show what that means in practice: a requirement the
  documents left unresolved became "met, direct" on a two-line answer.
  Before a second candidate, decide whether some answer types need a
  document behind them (FSD FR-HF-09's `verified_external`), or count
  at less than full weight.
- **One round of questions, and no floor (2026-11-15).** A question
  whose time ran out is not asked again unless the candidate asks; a
  posting far below the gate is still asked about its lexical gaps
  when the setting is on. Both are D-35's open half and wait for what
  the pilot says about "questions outstanding".
- **A deploy can cut off a closing run (2026-11-15).** `rollout.sh`
  does not look at clarification requests. A run that is judging
  submitted answers when the api is recreated is failed like any run in
  flight and started again at boot, up to three times, so nothing is
  lost; the recruiter's finished mail is late by one run.
- **A real-run version of the pilot's sample, for a later wave
  (decided 2026-11-13).** This wave keeps the approved sample
  (stimulus v1.1). Alongside it, a version built from a real run of
  production posting #122, the posting the sample is modelled on: the
  owner scores it, corrects the front-end development requirement in
  the editor and releases, so the two-run story on the first row is
  real. `lib/match-record.ts` gives the display model in the sample's
  own shape; the candidate, employers and document titles are then
  made anonymous by hand, as the sample has them. The follow-up parts
  are real since step 7 (2026-11-15): with the setting on, the run
  writes its own questions. It goes in front of participants only in a
  later wave, after the owner approves it. Waits on the owner's run of
  #122.
- **An account that set an override cannot be deleted (found
  2026-11-13).** `judgments.override_by` is ON DELETE SET NULL, and the
  table's CHECK requires a person on every override, so the database
  refuses to delete a user whose override still stands. Only admins
  override and admin accounts are not deleted, so nothing is broken
  today; the day a hiring-side reviewer's account can be closed, the
  override has to keep a name without keeping the row (a display name
  column, or the CHECK relaxed for a departed reviewer).
- **What a member is shown of a reviewer who is not the candidate
  (opened 2026-11-13).** A member is sent the model's verdicts only,
  because today the one person who can override is the candidate. When
  an employer-side reviewer exists, their override is a different
  thing and the question of what the other side sees of it is asked
  again.
- **The audit link opens the posting's decisions, not the row's
  (2026-11-12).** Audit under a row of the admin record goes to
  `/admin/decisions?ref=<posting>&all=1`. The judgment knows its own
  decision-log id and the API sends it to admins; the decisions page
  has no way to open one row. A `?id=` filter there would make the
  link exact.
- **The run history offers a record for every finished run
  (2026-11-12).** A run scored before judgments were kept as rows has
  none, and the page says so when the link is followed. A `has_record`
  on the run listing would let the link be left out instead.

- **Hold a submission for review before its first judging (opened
  2026-11-10, owner's decision).** J8 in the FSD has the pipeline pause
  after extraction so the hiring manager confirms the requirement list
  before anything is judged. Step 5 built the editor without the pause:
  the pipeline releases its own extraction and judges at once, and a
  person edits afterwards and releases, which judges again. A pause is
  a small change now that extraction and judging are separate stages,
  but it means a member's review waits for a person, so it needs
  deciding first: whether it is a setting for the whole site or per
  posting, what the member is told while waiting, and whether the owner
  is emailed when a list is waiting. Evaluation runs must never hold.
- **The extractor rarely lists a posting's alternatives (measured
  2026-11-10).** `jd_requirements` v5 asks for the options a
  requirement offers, split out in order. On the golden set it returned
  a list for 1 of 112 requirements, where 19 texts contain an "or". The
  options are still in the requirement text, which is what the judge's
  rule 4a reads, and whether a years or credential item counts is
  decided in code from the wording, not from this list, so nothing
  depends on it today; a person can add the list in the editor. Worth
  one prompt iteration against a labelled set, or a conservative split
  in code for the plain cases ("a degree or equivalent experience"),
  measured before it is shown to the judge.
- **The extractor types most requirements as a skill (measured
  2026-11-10).** 86 of 112 on the golden set, against the heuristic's
  77; it agrees with the heuristic on every credential, behavioral and
  relationship line, and where they differ it is almost always skill
  for the heuristic's domain or tool. The types that change what
  happens to a requirement (behavioral, credential) are the ones it
  gets right, and both readings are stored on the row, so this is a
  note for the first pass over `v_requirement_edits`: if people keep
  retyping skill to tool or domain, the extractor's rule 9 is the
  thing to revise.
- **A role a person has edited is never extracted again (deliberate,
  2026-11-10).** Once any requirement of a posting has been edited,
  every run judges the released list, a plain re-score included, so an
  extraction cannot overwrite an edit. There is no way to ask for a
  fresh extraction of such a posting. If one is ever wanted (a new
  extractor version, a posting whose edits should be thrown away), it
  needs its own action with its own confirmation, and a rule for what
  happens to the edited versions.
- **The catalog's notes reach the judge as written (2026-11-10).**
  Twenty of 112 golden requirements drew a note from the 24 seed
  entries through `concepts.match_terms`. The seed was written as
  illustration and is expected to be wrong in places (`05` status); the
  match terms are plain phrases. The first review of real notes should
  look for an entry that turns a requirement naming specific tools into
  a generic one ("PyTorch or JAX" against "Python machine-learning
  stack counts as machine learning frameworks"). Step 8's write-back is
  what corrects the catalog; until then a wrong note is corrected by
  editing the requirement.

- **A LoRA adapter for résumé writing (owner, 2026-09-25).** Trained
  locally on his M5 Max with MLX, so no GPU spend and nothing leaves his
  machine. The training data is job descriptions paired with the
  résumés he wrote for them himself.

  The idea is sound and the data is the right data. What it needs is
  sequencing, because three things are true today:

  **There are four pairs, not a training set.** `docs/personal` holds
  tailored résumés for 4IR, AWS, Heaven Hill and OpenAI. A LoRA that
  teaches selection and phrasing wants tens to hundreds of examples; at
  four it memorises four postings. That is an argument about order, not
  about the idea.

  **Four pairs are an excellent evaluation set**, and there is currently
  no way at all to judge whether a change to the résumé writer helped.
  The same four become the gold standard immediately, with no training
  and no risk.

  **The set builds itself if we capture it.** Every posting the owner
  applies to produces another pair. The capture mechanism is worth more
  today than the adapter, and costs an afternoon.

  Order of work:

  1. **Capture pairs.** A place to store (posting, the résumé he
     actually sent) with enough provenance to be useful later: date,
     employer, whether it was submitted, and the generated résumé
     alongside his, so the delta is recorded rather than reconstructed.
  2. **Use them as the eval set**, which is step 4 of the tailoring
     roadmap and is blocking everything else.
  3. **Try the cheap fixes first** and measure them against that set:
     deduplication, removing the copied examples from rule 7, making
     coverage structural. If prompt and code changes close most of the
     gap, the adapter is a refinement rather than a rescue.
  4. **Then train**, when there are enough pairs to generalise rather
     than memorise.

  Details that are easy to discover late and expensive to discover
  then:

  - **Train against the full-precision base, not the quantised one.**
    Production serves `qwen3:4b-q8_0`; a LoRA is trained on `qwen3-4b`
    and the result is converted. Adapter and base must match or the
    weights are meaningless.
  - **Train as MDEMG already does, serve through Ollama** (owner,
    2026-09-25). Training stays `mlx_lm.lora` on the M5 Max, exactly as
    `mdemg/docs/features/` documents it. What career-site does not adopt
    is MDEMG's MLX serving and benchmarking path: this pipeline hands
    off at the GGUF boundary instead, because Ollama is llama.cpp
    underneath and loads a GGUF adapter from a Modelfile.

    The conversion is already solved and must not be rewritten:
    MLX safetensors → `scripts/mlx_adapter_to_peft.py` → PEFT directory
    → `scripts/vendor/llama_cpp/convert_lora_to_gguf.py` → GGUF LoRA.
    MDEMG's 14B adapter comes out at 257 MB f16.

    Whatever adapter is served must be recorded on `jd_runs` beside the
    model, for the reason 2026-09-25 established twice: a run that
    cannot say what it was configured with costs an hour the next time
    two scores disagree.

  - **Reuse MDEMG's failure record rather than rediscovering it.**
    `PHASE-E3-RETRAIN-BENCHMARK-001` failed at −0.153 aggregate against
    a promotion gate of −0.010, and the post-mortem names the causes.
    Two apply here directly:

    *Sequence length.* That run lost accuracy to `max_seq=4096` while
    real prompts reached 5,899 tokens. The résumé prompt on this project
    was measured at 4,845 input tokens, so it would be truncated by the
    same default. Set the training sequence length from the measured
    prompt, not from a default.

    *A dropped family dominating the result.* One task family stripped
    in an earlier phase drove most of the regression. The equivalent
    risk here is training only on postings that scored well, which would
    teach the writer to describe a candidate who always fits.

    MDEMG's shape is also worth copying: a held-out benchmark run twice,
    an aggregate weighted score, and a promotion gate with a number in
    it rather than a judgment.
  - **The adapter shapes selection and phrasing. It must never become a
    source of facts.** That is the owner's own rule, retrieve rather
    than memorise. The existing guards hold the line: every résumé line
    carries source ids and the entailment check verifies them against
    the corpus, so an adapter cannot smuggle in a claim the evidence
    does not support. It can only change what gets chosen and how it is
    worded, which is exactly the part that is currently wrong.
  - **Keep a held-out pair.** With a small set the temptation is to
    train on everything. One posting never trained on is the only way to
    tell generalisation from recall.

- **Résumé tailoring: roadmap, 2026-09-25.** Diagnosed rather than
  guessed. The writer already receives everything it needs: the full
  posting, every requirement with its verdict, and the evidence. So this
  is not plumbing, and the prompt already contains the instruction, as
  rule 4: "Lead with what the posting asks for, in the posting's
  vocabulary. Requirements judged met or partial tell you what to
  emphasise."

  It is ignored. Two pieces of evidence, both from the same generated
  résumé for a capital-projects posting:

  - The first two competencies were **"Rockwell ControlLogix and Ignition
    HMI standards"** and **"MQTT / Unified Namespace data architecture"**,
    which are the two examples given in rule 7 of the prompt, copied
    verbatim. The writer reached for the examples rather than the
    posting.
  - "AI/ML and data platforms for predictive maintenance and
    optimization" appeared **four times** in one list. Nothing
    deduplicates.

  This is the pattern already established twice in this project, with
  the duration rule and the relationship rule: instructing the model in
  prose changed nothing measurable, and moving the judgment into code
  changed the result. The roadmap follows that, cheapest and most
  certain first.

  **1. Deduplicate in code.** Identical or near-identical competencies
  and bullets collapse before the résumé is rendered. A model repeating
  itself is not a judgment call and needs no prompt change. Half an
  hour, no measurement required, and it removes an embarrassment that
  would reach an employer.

  **2. Take the examples out of rule 7.** They are being copied as
  content rather than read as shape. Replace with a description of the
  shape, or with examples generated from the posting's own vocabulary.
  This is a prompt version bump and must be measured, not assumed:
  the same change might simply remove the anchor without supplying a
  better one.

  **3. Make coverage structural.** Every competency should name the
  requirement id it serves, the same way every résumé line already names
  the chunk ids it came from. Then code can do what prose has failed to
  do: order competencies by the weight of the requirement they serve,
  and drop any that serve none. The writer already has the requirement
  ids in its prompt, so this is a schema change plus a check, not new
  information.

  **4. Build a way to measure any of this.** There is currently no
  instrument for résumé quality at all. The golden set measures scores
  and says nothing about what gets written. The cheapest honest proxy is
  code-checkable: the overlap between the résumé's competencies and the
  vocabulary of the requirements judged met. A résumé for a
  capital-projects posting that never says front-end loading, basis of
  design, project controls or commissioning scores badly on that measure
  without anyone reading it.

  **5. Compare against the owner's own version.**
  `docs/personal/reh-resume-HeavenHill.pdf` is the benchmark: the same
  facts, ordered by what the posting asked for, leading with the $135M
  build that the generated version omits entirely while that figure sits
  in the corpus. It is the target, not a rival.

  Do 1 immediately. Do 4 before 2 or 3, or there is no way to tell
  whether either helped.

- **The résumé writer does not tailor to the posting it just scored.**
  Found 2026-09-25 by comparing a generated résumé against one the owner
  wrote himself for the same job, a capital-projects role in distilled
  spirits that the reviewer scored 0.929.

  The scorer understood the posting. The writer did not. It produced a
  résumé headlined "Engineering Executive and Hands-On Platform
  Architect ... Industrial Automation, AI/ML, and Capital Project
  Delivery", with competencies led by MQTT and Unified Namespace, IOF
  and BFO modeling, DataOps and governance-as-code, and AI safety.
  **The posting asked for none of those.** It asked for front-end
  loading, stage-gate delivery, basis of design, total installed cost,
  CAR, project controls, construction management, commissioning and
  CQV, asset turnover and EEM, which is what the owner's own version
  leads with and which appears nowhere in the generated one.

  It also omitted the strongest evidence available to it. The $135M
  greenfield build is in the corpus and in the owner's résumé opening
  line; the generated one does not mention it. Nor the arc flash and
  NFPA 70E work, nor front-end development as a competency at all, on a
  posting that names it twice.

  The pattern is that the writer described the candidate the corpus
  talks about most, rather than the candidate this posting is looking
  for. That is a retrieval and prompt problem rather than a model
  quality one: it has the requirement verdicts in hand, thirteen of
  them met, and does not appear to use them to decide what to lead with.

  Worth fixing in this order:

  - Check whether the writer is actually given the verdicts and the
    requirement text, or only the retrieved chunks. If only the chunks,
    the fix is plumbing rather than prompting.
  - Bias the evidence selection toward the requirements the posting
    actually contains, rather than toward whatever the whole posting
    retrieves. A requirement judged met is a claim the résumé should be
    able to make, and it names its own evidence.
  - Only then change the prompt, and measure with the golden set rather
    than by reading one output and liking it more.

  The owner's version is at `docs/personal/reh-resume-HeavenHill.pdf`
  and is the benchmark worth aiming at: the same facts, ordered by what
  the posting asked for.

- **Requirement extraction drops the words that disambiguate a
  requirement, and the judge then guesses wrong.** Found 2026-09-25 on a
  capital-projects posting the owner rated a very strong match. It
  scored 0.929, thirteen requirements met and one unmet, and the unmet
  one was wrong for an instructive reason.

  The posting asked for "front-end development of future major
  investments, including scope definition, alternatives evaluation,
  preliminary engineering and basis of design, cost and schedule
  development, financial justification, and Early Equipment Management".
  The extractor reduced that to **"Develop front-end development for
  major investments"**, which is ambiguous on its own, and the judge
  read it in the software sense. Its rationale: "The documents focus on
  backend systems, controls, and software architecture rather than
  front-end development for major investments."

  In capital projects, front-end development means early-stage project
  definition. In software it means the user interface. The phrase is the
  same and the corpus is full of software, so the judge resolved the
  ambiguity toward what it had seen most of.

  **This is not a corpus gap and adding documents will not fix it.** It
  will recur on any posting whose industry vocabulary collides with
  software, which for this candidate is a large fraction of them: "the
  platform", "architecture", "deployment", "integration", "pipeline",
  "commissioning" all carry two meanings across his two fields.

  **FIXED 2026-09-25.** Of the two options set out here, the second was
  taken: the judge is shown the posting's own words as context separate
  from the evidence. Each requirement now carries `source_quote`, a
  span copied verbatim from the posting, rendered as `<posting_says>`
  beside the requirement, and rule 6a tells the judge the quote decides
  the meaning where it and the summary differ. Extraction rule 3b names
  the ambiguity class directly, with this posting's sentence as the
  worked example. `jd_requirements` v4, `requirement_judge` v8.

  A composed quote would be worse than none, since it looks like
  evidence and is not, so `validateRequirements` checks every quote
  against the posting text and drops any not found there, forgiving
  only whitespace and case. The requirement survives; only the quote
  goes. `internal/jd/quote_test.go` covers eight cases including the
  paraphrase that started this, which is rejected.

  **Still open, and it is the part that decides whether the fix
  worked.** Two things were skipped to get the fix in:

  - The prevalence measurement this entry originally called for. Every
    requirement and verdict is in `decision_log` with its evidence, and
    the rationales that name the wrong sense are findable by reading
    them. Worth doing now as an after measurement rather than a before
    one: it says how much of the problem the fix actually removed.
  - **Re-run the golden set.** The baseline is 8/8, 0 inversions,
    margin 0.143, and it describes a pipeline that no longer exists. A
    prompt change that improves one posting's reading can move others.
    The Heaven Hill posting belongs in the set permanently as the case
    that exposed the fault.

  **Do not let the corpus work absorb this.** The Whiskey House document
  is about to be ingested and this posting re-run. If the score rises to
  1.000, that will look like the document working, and it may instead be
  capital-project evidence masking an extraction bug that is still
  there. The two need opposite fixes and the distinction is worth
  protecting.

- **TOP PRIORITY. The startup probe confirms configuration, not
  capability.** On 2026-09-25, after a reboot, the judge was disabled by
  a failed health probe and the pipeline scored eight golden postings on
  retrieval similarity alone, with no verdicts behind any of them. That
  specific hole is closed: the probe retries, and if the sidecar reports
  no model the scorer is not built, so submissions stay at `received`
  and evaluations refuse to start.

  **The hole next to it is still open.** Verifying the fix showed
  something nobody had checked: stopping Ollama entirely did not change
  the answer. The sidecar reports the model it is *configured* to use,
  not one it has confirmed it can reach. So if Ollama is down, or the
  model was never pulled, or it was deleted, the api still logs "jd
  assessor enabled" and every call fails later, at request time, one
  posting at a time.

  What that failure looks like matters: a submission enters the
  pipeline, the judge call fails, and what the submitter sees depends on
  paths nobody has exercised. The gatekeeper fails open by design. The
  assessor's behaviour on a hard LLM failure has never been tested
  against a real submission, and the last time an untested degradation
  path ran, it produced eight plausible numbers from nothing.

  **FIXED 2026-09-25**, the first two items below. The sidecar's Health
  now calls `LLM.probe()`, which for Ollama asks `/api/tags` with a 5
  second timeout and looks for the configured model, resolving a bare
  name against its `:latest` tag as Ollama itself does. Tags were chosen
  over a one-token generation because they are cheap enough to run on
  every health call and still separate the three failures: server down,
  model never pulled, model deleted. A generation would also prove the
  model loads, but loading a 4b model on each health check would make
  the check the problem. `HealthResponse.llm_detail` carries the reason,
  so a refusal can be read rather than guessed at. The api's startup
  probe now requires `LlmReady` rather than a non-empty provider name,
  and logs the detail when it refuses. Seven cases in
  `services/sidecar/tests/test_llm_probe.py`, one per failure mode.

  The work:

  - ~~The sidecar's health should answer "can I serve this model", not
    "am I configured for one".~~ Done.
  - ~~The api should treat "configured but unreachable" the same way it
    now treats "no model".~~ Done.
  - A submission that cannot be judged must fail as a submission, with a
    message saying the reviewer is unavailable, and must never reach a
    score by another route.
  - `/admin/ops` should show whether the model is actually reachable,
    since it is the page built to answer "is it safe to proceed" and it
    currently cannot answer this.

  The principle is already settled everywhere else in this system and is
  simply not enforced here: when the model is absent the code declines,
  it does not substitute something cheaper that resembles the answer.

- **Verify the submitter workflow on prod** end to end with a real
  submission after the next deploy: access request, approval, sign in,
  submit with an apply link, progress modal, email by category with the
  PDF, reopen from the list. Record gaps in
  `docs/jd-submitter-workflow.md`.
- **Member data export and removal.** The privacy page promises both
  by email. Add an admin action that exports a member's rows as JSON
  and one that removes the account with the cascade rules written down
  (sessions end; reviews and events detach; reviews removed on request).
- **Upload a file instead of pasting (owner, 2026-09-24).** Today the
  only reliable path is pasting text, which asks a recruiter to open a
  PDF, select all, and paste, and quietly loses anyone who will not
  bother. Wanted: a browse-your-computer button accepting `.pdf`,
  `.txt` and the usual document formats, converted to plain text before
  anything else happens. Nothing downstream changes: the extractor, the
  gatekeeper, the judge and the scorer all keep taking a string, and
  the conversion is a step in front of them.

  The conversion belongs in the sidecar, which is already Python, is
  already the only thing that touches untrusted bytes, and already
  carries `pypdf` for locking the generated résumé. The same job serves
  the content-management work further down this section, which needs
  identical extraction for articles and documents.

  **This is the attack surface the owner was right to worry about.**
  Parsing a file someone else produced is a different risk from reading
  text they typed, so the work is not finished without:

  - a size ceiling enforced before anything is parsed, and a wall-clock
    timeout on extraction, since a malformed or deliberately hostile
    PDF is a denial-of-service before it is anything else;
  - type decided by sniffing the content, never by the filename, and an
    allow-list rather than a deny-list;
  - extraction that only ever reads: no embedded scripts, no external
    entity resolution, no following links inside the document;
  - the extracted text treated exactly as pasted text is treated now,
    which means the posting-check gatekeeper still decides whether it is
    a job description, and the daily quota still applies.

  **The failure worth designing for is a scanned PDF.** It has no text
  layer, extraction returns nothing or near nothing, and the gatekeeper
  would then refuse it as "not a posting", which is true but useless:
  the visitor uploaded a real job description and is told it is not one.
  That case has to be detected at extraction and answered in its own
  words, either by saying the file has no readable text and asking for
  a paste, or by adding OCR, which is a much larger piece of work and
  should not be assumed.
- **Phone-width check of the progress modal and result page** on a
  real device.

- **Meeting scheduler (`FR-CNT-23`, `FR-ADM-13`, decision `D-22`).
  SHIPPED 2026-09-29.** Booking, cancellation, the calendar write and
  both notification emails were exercised end to end on production, and
  `GetAvailability` was confirmed returning real slots on 2026-10-05.
  `MeetingService` plus `/meetings` and `/admin/scheduler`; migrations
  00041, 00043 and 00044.

  Everything below is the design as decided, kept because it records
  *why* the shipped thing has the shape it does, and because this entry
  described the scheduler as "never carried into this backlog, which is
  why it has sat untouched" for six days after it went live. Members
  only rather than public is the one decision that changed the design
  rather than a setting.

  **Availability, from the owner 2026-09-24:** Tuesday, Wednesday and
  Thursday only, 09:00 to 12:00 and 14:00 to 16:00. Three days, two
  windows a day, five hours a day.

  **Decided by the owner 2026-09-29, and one of them changes the
  design rather than a setting.**

  - **Members only, not public.** The FSD specified a public page. In
    his words: "If a user isn't interested enough to request access I
    do not want them spamming my schedule with fake meetings. A public
    facing calendar is asking for trouble." The reason it matters more
    than convenience: the target is his **main personal calendar**, so
    an unauthenticated visitor could block real time on it. Behind the
    gate every booking is attributable to an approved account.
  - **Read through `freebusy.query`, never `events.list`.** Free/busy
    returns intervals and nothing else: no titles, attendees,
    locations or descriptions. Listing events would pull the content
    of his private life into this application to answer a question
    that only needs "is this interval taken", and would make a leaked
    token far worse.
  - **One time zone, his, stated next to every time.** Not converted
    to the visitor's. A bare time with no zone is how somebody books
    the wrong hour.
  - **A downloadable `.ics` alongside the event**, so the member can
    use Outlook or Apple Calendar rather than depending on a Google
    invite email arriving and not being filtered.

  Details that decide whether this works or annoys people:

  - **The time zone has to be stated everywhere a time is shown.** The
    windows above have no zone attached yet and that must be settled
    before anything is built. A visitor in another zone reading bare
    times will book the wrong hour and blame the site.
  - **Two windows a day, not one range.** The lunch gap means the
    availability model is a list of ranges per weekday, not a start and
    an end. Building it as a single range and bolting on a break later
    is the usual way this ends up wrong.
  - **Outside the configured windows the page is unavailable whatever
    Google says.** A free Tuesday evening is still not bookable. The
    calendar subtracts from the windows, it does not add to them.
  - **A per-day cap**, so three days a week does not become five
    back-to-back conversations on a Wednesday, and a buffer between
    slots, which the FSD does not mention and which anyone who has
    taken consecutive calls will want.
  - **What happens when the token expires.** OAuth refresh tokens die,
    and the failure has to read as "unavailable" rather than as an
    empty calendar that looks like no availability at all.
  - Costs nothing to run: the Google Calendar API is free at this
    volume, so this does not touch the no-spend constraint.

  Worth doing sooner than its position here suggests. A recruiter who
  has read the reviewer's output and wants fifteen minutes currently
  has to use the contact form and wait for a reply.

## 4. Admin console

- **Access and whitelist surface** (`/admin/access`): whitelist CRUD,
  active grants with TTL bumps, still partly hand-driven.
- **Activity by user** (`/admin/activity`): sortable table (user, event,
  sessions, active time, JD activity) reading from `events`; a
  sessions tab on the member detail page.
- **Personalized member `/home`**: content preview, saved items, Ask
  Roger placeholder.
- **Content management UI** (`/admin/content`): upload articles,
  presentations and documents to MinIO plus a `content` row; the
  public articles reader then reads from the database instead of the
  filesystem allow-list. Text extraction for the corpus rides the same
  sidecar job as JD uploads.
- **Forgot password by SMS code.** The email reset exists; the SMS
  variant needs a verified phone column and a provider (Twilio or SNS,
  Roger to pick).

## 4b. Server operations

- **Nothing in this repository guards `userland-proxy: false` on the
  host.** Set 2026-10-13 in `/etc/docker/daemon.json` so containers see
  real client addresses; before it, Docker's userland proxy rewrote
  every visitor's source address to the bridge gateway and every
  "per-IP" control in the service was global. A rebuilt box, or a
  daemon.json lost to some other change, silently returns the service to
  that state: the rate limits keep running, the numbers keep being
  reported, and they apply to everyone at once. The app-side half is
  covered by a test; this half is a host setting the repo cannot see.
  Worth either a line in the server build notes or a check in
  live-check.sh that reads an address back out of the api log.

- **`quay.io/minio/minio:latest` is unpinned, and the registry refused
  us twice on 2026-09-30.** Both rollouts logged
  `401 Unauthorized` from `quay.io` on the MinIO manifest. Neither
  failed, because the container kept running on the image already on
  the box, which is exactly why it is worth fixing before it matters: a
  deploy onto a host without that image cached would stop. `:latest`
  also means nothing records which MinIO is actually running. Pin to a
  digest, the way the other images are.

- ~~**Google refresh tokens expire after seven days while the consent
  screen stays in Testing.**~~ **Closed 2026-10-05.** The owner moved
  the project from Testing to Production, which removes the seven-day
  ceiling on refresh tokens. Verified the same day: `GetAvailability`
  returned real slots, so the stored credential still refreshes. Kept
  as a line rather than deleted because a booking flow that stops a
  week after it starts working looks like a bug and is not one, and the
  next person to connect a Google project should know which setting
  decides it.


- **The evaluation run order is invisible in the UI.** `/admin/evals`
  and the progress line both follow `ORDER BY expected_gate DESC, name`
  from `ListGoldenPostings`, so a run goes below-gate postings first
  and then above-gate alphabetically. Nothing on the page says so, and
  on 2026-09-29 a reader counting positions expected a different number
  for the posting in flight. Either show the run position against each
  posting on `/admin/evals`, or say what the order is. Small, and it
  removes a class of "is this the right posting" doubt during a
  five-hour run.

- **One IMAGE_TAG for three services, so there is no such thing as a
  web-only deploy.** `docker-compose.prod.yml` interpolates the same
  `${IMAGE_TAG}` into `career-site-web`, `career-site-api` and
  `career-site-sidecar`, and `rollout.sh` bumps that single variable
  and runs `compose up -d` across the stack. A CSS-only change
  therefore gives the api container a new image reference and Compose
  recreates it.

  **Why that matters here rather than in general.** The job runner
  keeps jobs in memory, so recreating the api kills any evaluation in
  flight, and an evaluation is about five hours. On 2026-09-29 a
  one-line front-end fix (PR 176, removing duplicate LinkedIn and
  GitHub links from the OT command bar) had to wait on run 13 for that
  reason alone. It is the second time this has shaped a day's
  sequencing.

  **The improvised version is worse than waiting.** `compose up -d web`
  does recreate only that container, but it leaves `.env.prod` naming a
  tag the api and sidecar are not running, and both
  `rollout.sh --rollback` and `deploy/live-check.sh` read that variable
  as the truth about the whole stack. A partial deploy would quietly
  break the thing that makes a rollback safe.

  **The shape, when it is built.** Per-service tags,
  `WEB_IMAGE_TAG` / `API_IMAGE_TAG` / `SIDECAR_IMAGE_TAG`, defaulting
  to a shared `IMAGE_TAG` so the ordinary full rollout is unchanged and
  nothing has to be rewritten. `rollout.sh` grows a `--only web` that
  sets one of them and brings up one service, and `live-check.sh`
  reports all three rather than one. The version endpoint should report
  per service too, or the readiness check starts lying about what is
  running.

  **BUILT 2026-09-29**, the same day it was written, after it forced a
  fourth wait. `WEB_IMAGE_TAG` / `API_IMAGE_TAG` / `SIDECAR_IMAGE_TAG`
  each fall back to the shared `IMAGE_TAG`, so an ordinary rollout is
  unchanged. `rollout.sh --only web [sha]` sets one of them, waits for
  one image, and brings up one service.

  Three things had to follow from it rather than being left to drift:

  - A full rollout deletes any per-service override, so `.env.prod`
    cannot end up describing a mixture nobody intended.
  - The image prune now keeps every tag a running container is using,
    read from `docker ps`, rather than assuming the stack is on one or
    two. Otherwise a partial deploy could prune the image another
    service is running.
  - `live-check.sh` reports what each service is actually running, not
    what `IMAGE_TAG` says. A single number for three services would
    hide exactly the state this change makes possible.

  The readiness assertion also knows: `/api/readyz` reports the api's
  build, so after `--only web` it should still show the previous tag,
  and saying otherwise would be a false alarm every time.

- **Job detail on `/admin/ops`: a row should open, and the runner
  should stop discarding what a job reported.** Asked for 2026-09-25
  while an evaluation was running; deferred rather than built, because
  it needs proto, runner, handler and web changes, and recreating the
  api container kills an in-flight job. That is the failure `/admin/ops`
  was built to prevent, so building it carelessly would have caused it.

  **The finding, which is the reason to do this rather than a styling
  preference.** The runner's `Report(pct, summary)` overwrites `Summary`
  on every call, and `JobRow` carries only the latest. So a nine-posting
  evaluation shows "posting 4 of 9: scoring" and has already thrown away
  that the first three took 28, 31 and 26 minutes. The pace is what
  distinguishes a healthy run from one that is merely alive, and it is
  being discarded as it arrives. The modal is the surface; keeping the
  history is the fix.

  Shape, when it is built:

  - `jobs.Job` gains `Events []Event{At, Progress, Summary}`, appended
    by the existing `report` closure, bounded (500 is generous for an
    eight-hour job reporting on a coarse schedule; the cap exists so a
    job reporting in a tight loop cannot exhaust memory).
  - A separate `GetJobDetail(job_id)` RPC rather than widening `JobRow`.
    `/admin/ops` polls the list, and putting a few hundred events per
    job into that payload would make the page heavier the longer a run
    goes on, which is backwards.
  - Web: the row becomes a button opening a dialog with the timeline,
    elapsed time and the gaps between reports. Keyboard dismissable,
    focus trapped and restored.
  - For an evaluation the timeline is per posting, which also answers
    "how long will this take" from the run itself rather than from a
    remembered average.

  **Built 2026-09-27**, as described, and then extended the same day
  when the timeline proved it could not answer the next question.

  Reading "scoring random-xai-structural-data-centers (3 of 9)" and its
  27 minute gap immediately raises "and how did it do", which meant
  leaving `/admin/ops`, finding the run on `/admin/evals` and matching
  rows up by name. A timeline row now opens a second dialog over the
  first, showing that posting's score against the gate, which side it
  was expected on and which it landed on, its fit band, and links to
  the derivation and the run.

  Over the first dialog rather than replacing it, because the timeline
  is the context: the reader is comparing one posting against the pace
  of the others, and closing the list to read one row loses the thing
  being compared against.

  `jobs.Event` gained `Ref`, an opaque string naming the record the
  report is about, which the evaluator writes as
  `eval:<run id>:<golden id>`. The alternative was a regex over the
  summary, which does contain the posting name and would work until
  someone improved the wording. A progress line is prose for a person
  to read, and making it load-bearing means it can no longer be
  edited. `Report` became variadic so the jobs with nothing to point at
  are unchanged, and a row with no ref is not clickable rather than
  clickable and inert.

  The report is written when a posting starts scoring, not when it
  finishes, so opening the newest row mid-run finds no result yet. That
  is shown as pending, which is what it is.

- **`accent-strong` was never a defined token.** Found 2026-09-27 while
  building the above. Thirteen uses across eight admin surfaces, all
  `hover:text-accent-strong`, all compiling to no rule at all, so those
  links had no hover state. The real token is `--color-accent-hover`.
  This is the second instance of the same defect, after `bg-canvas` was
  referenced 28 times and never defined, which is what made the job
  modal unreadable. Both were invisible because Tailwind drops an
  unknown utility silently rather than failing the build. Worth a check
  that every `text-*`, `bg-*` and `border-*` class in `src/` resolves to
  a token defined in `globals.css`, run in CI, since the failure mode is
  a style that quietly does nothing and nobody notices for weeks.


- **Disk. Cleared 2026-09-22**, from 93 percent full to 68 percent
  (2.7 GB free to 12 GB), by dropping the build cache and 159 stale
  deploy image tags; the current and previous tags were kept so a
  rollback is still a local `up`, and all seven containers stayed up.
  The prune is now the last step of the rollout in `deploy/README.md`.
  Roger is also enlarging the Hetzner volume. Left to do: make the
  prune automatic rather than a step someone remembers, either in a
  deploy script or a weekly timer on the box.
- **Backups. Built 2026-09-22**, see `deploy/backup/README.md`. Nightly
  dump plus cluster roles, verified by reading the archive, pruned to 14
  daily, 8 weekly and 6 monthly; a weekly restore into a scratch
  database that compares row counts against live; a launchd pull to the
  Mac that also takes `.env.prod` and fails loudly if the newest dump
  goes stale. Proven end to end on the server and the Mac the same day:
  a 1.4 MB dump of 271 objects restored with every table matching.
  **Live since the 2026-09-22 evening deploy:** both timers are armed
  (dump 03:15 UTC daily, restore test Sunday 04:30 UTC), one of each has
  run green through systemd, and the Mac holds a copy. Nothing left to
  do here; re-run `deploy/backup/install-server.sh` after any deploy
  that changes the scripts or the schedule.
- **Corpus snapshot, added 2026-09-25.**
  `deploy/backup/corpus-snapshot.sh` gives the corpus tables an undo,
  which they had no other way to get: the API has
  `ListCorpusDocuments`, `IngestCorpusText`, `ReindexCorpus` and
  `SweepCorpusEmbeddings` and no delete at all, so a document ingested
  through `/admin/corpus` stays ingested. Four commands: `status`,
  `snapshot`, `revert-since <id>`, `restore <dump>`. Prefer
  `revert-since`: ingestion only inserts, so deleting what was added
  restores the prior state exactly without touching a pre-existing
  row. Proven on a scratch database (both paths returned a fingerprint
  covering the full 768-dimension vectors to an exact match) and then
  for real in production, reverting a mis-ingested document back to 27
  documents and 241 chunks. **Resolved 2026-09-29:** it lives in the
  server's checkout at `/opt/career-site/deploy/backup/`, which the
  rollout keeps current with `git pull`, so it survives a reboot
  without a separate install step. It needs no timer; it is run by hand
  before a risky ingest.
- **Consider a corpus delete path.** The absence of one is what made a
  wrong ingest a database operation rather than a click. A
  `DeleteCorpusDocument` RPC behind admin plus fresh MFA, or at least a
  documented runbook, would mean the snapshot script is a safety net
  rather than the only route.

## 4c. Test and analysis gaps (opened 2026-09-30)

Re-measured on 2026-10-01. `apps/web` is 147 hand-written files and 41
pages, Go is 47 test files against 144 source files, the sidecar is 5
against 9.

- **The web app has one test file.** Opened as "no tests at all, not a
  low number: zero", which was true on 2026-09-30 and is not now:
  `pnpm test` runs vitest in CI and `lib/public-routes.test.ts` covers
  the access policy. That was the right first target, because the same
  table drives the proxy, `robots.ts` and `sitemap.ts`, so a mistake
  either serves a members-only page to anyone or 404s a real one.

  The rest of the entry stands, and the three named surfaces are still
  unwritten: the booking flow's slot arithmetic and the clearance rule,
  the JD upload form's states, and the admin scheduler's
  save-whole-or-refuse behaviour. The admin console in general is where
  a mistake is visible only to Roger and only after it has happened.
  Vitest is in place; Playwright only if a real end-to-end case earns
  it.

- **CI runs `go vet` and nothing else for Go.** No `golangci-lint`, no
  `staticcheck`, no `gocyclo`. `go vet` catches a narrow, well-chosen
  set and misses most of what a linter would. These are single-binary
  additions with no service and no runtime cost. The reason to want
  them here specifically: `internal/handlers` imports twelve other
  internal packages and holds the only file over 800 lines, so it is
  where unused code and accidental complexity will accumulate first.

- **No TypeScript equivalent either.** `knip` or `ts-prune` would find
  dead exports across a 147-file app that has grown fast. Low value
  individually, but this is the cheapest way to stop the generated-code
  and hand-written surfaces drifting apart.

## 4d. Decision test (opened 2026-10-05)

**Closed 2026-10-08:** the retry queue's in-page wiring, verified on
production by failing one SubmitAnswer and watching the queue resend it
and the row land; the console pages for the load curve, the calibration
curve and the per-person threshold, now at `/admin/decision-test/analysis`;
the shared-item problem (every participant saw
the same thirty questions, so a repeat sitting measured recall) and the
loss of writes still queued when a tab closes. The first is fixed by
per-run draws from category pools of three times the per-test need, the
second by `navigator.sendBeacon` on `pagehide`. Both are deployed; the
item bank is now private and synced by `deploy/items-sync.sh`.


Shipped and deployed: the instrument, the participant screens, the
debrief, the admin surface, the results email, seven metric views, the
CSV export, the privacy section and the product events (migrations
00049 to 00055). Requirements are [`FSD.md`](FSD.md) §5.14; design is
[`fsd-decision-test.md`](fsd-decision-test.md); delivery is
[`roadmap-decision-test.md`](roadmap-decision-test.md). What is left:

- **A visible per-item countdown, as a randomised condition rather than
  a change to the test.** Proposed by Roger 2026-10-13: a prominent
  countdown showing seconds and milliseconds, reset at each question,
  on the reasoning that visible time pressure raises the effort a
  participant must spend and so raises the lure rate. Deferred after
  discussion, with the reasoning kept because the idea is a good one
  and the objection is specific.

  **Why not as a global change.** The instrument measures whether
  somebody notices they should check an answer that already feels
  right. A visible countdown gives them a legitimate reason not to
  check: a participant with three seconds left who takes the fluent
  answer is doing rational triage under a deadline, which is sensible
  and is a different phenomenon. Today a wrong answer is evidence of
  the bias; with a countdown it is ambiguous between the bias and sane
  time management, and nothing in the data separates them afterwards.

  Three further objections, in order. The finding is the *difference*
  between blocks 3 and 4 and blocks 1 and 5, and a countdown is
  constant across all five, so it adds an offset rather than
  interacting with load and compresses the gradient toward a floor.
  Watching a millisecond counter competes directly with rehearsing the
  digits, and the cheapest way for a participant to cope is to drop the
  number, which is the independent variable. And the limits are not
  tight (25 s per question, 20 s recall, 6 s memorise): this does not
  add time pressure, it makes an existing and fairly generous limit
  visible, which the design hides on purpose.

  **If it is built, build it as an experiment.** Show the countdown to
  a random half and record `timer_visible` on `dt_sessions` beside
  `audio_mode` and `device_class`, which is the idiom already there for
  conditions that split the sample. Then it answers whether visible
  time pressure raises lure rates and what it does to calibration,
  which is a finding. Done globally it is a guess that can never be
  checked.

  **Timing matters more than usual.** `dt_sessions.instrument_version`
  exists because, in its own words, the first reworded item turns one
  dataset into two wearing the same name. Added during collection this
  splits the sample into incomparable halves, and `InstrumentVersion()`
  is derived from the timings alone, so a visible-timer change would
  not even appear there without new plumbing. Before a recruitment
  round or not at all.

  Nothing is lost by waiting: per-question latency is already recorded,
  so what time pressure does to this sample can be asked of the runs
  being collected now without touching the instrument.

- **Two answers of one participant's run have no row at all, and the
  retry queue may not be the whole explanation.** Opened 2026-10-07. A
  participant on a phone reported answering eight questions; three had
  rows, all `expired`, and the rest had nothing. Two causes were found
  and fixed: the question budget spanned the confidence rating and
  destroyed answers that had been given, and a failed POST was caught
  and the row discarded permanently. The second is now retried in the
  background (`decision-test-retry.ts`). What is **not** established is
  that those two account for her count: three of her eight were the
  practice questions, which are never stored by design, which leaves
  five against three rows. The remaining gap is consistent with the
  phone freezing the page, but that has not been reproduced. Next step
  is to drive a run with the tab backgrounded on a real phone and see
  what survives; until then the cause is a hypothesis, not a finding.

- **Latency includes the time spent on the confidence rating**, for
  every answer except one recovered by a timeout. Opened 2026-10-07.
  `shownAt` is set when the question appears and the measurement is
  taken when the rating is submitted, so `latency_ms` is
  read + decide + rate rather than read + decide. The time of the
  choice is now captured (`chosenAt`) and used on the timeout path
  only, because changing it everywhere would silently redefine a column
  that already has data in it. Decide whether to redefine it, which
  needs an instrument version bump, or to publish both.

- **The tap-check thresholds are provisional** (FR-DT-20). The design
  document's starting figures were ten ticks, presses within 300 ms, at
  least seven of ten, and an offset standard deviation under 150 ms.
  The last of those is unreachable: the maximum standard deviation
  inside a 300 ms window *is* 150 ms, so the cut could never have
  refused anyone. It is 80 ms today, chosen against measured
  references (real tracking about 8 ms, uniform random about 96 ms),
  and it is still a guess until there are enough runs to see where the
  distribution sits. Set it from data, in
  `DTSettings`/`scoreTapCheck`, not in a document.

- **Where the data actually stands.** Re-counted 2026-10-17 by
  `deploy/dt-governance.sh`; the previous version of this entry said
  the usable sample was zero, which stopped being true on 2026-10-07.
  63 sessions, 37 of them synthetic, so 26 real:

  | Instrument | Item set | Completed | Abandoned | Excluded |
  |---|---|---|---|---|
  | v1 | items-2026-10-04 | 2 | 0 | 0 |
  | v2-m6000-q25000-r20000 | items-2026-10-05 | 3 | 1 | 1 |
  | v2-m6000-q25000-r20000 | pool-2026-10-07 | 12 | 6 | 1 |

  **The analysis-grade sample is the 12 completed runs on
  `pool-2026-10-07`.** The two v1 runs are the family-blocked ones
  described before, where item family swamped load and accuracy rose to
  100% at the hardest block; they stay queryable and
  `v_dt_load_curve` keeps every item set and instrument version apart,
  so nothing pools. The three on `items-2026-10-05` are sound but on a
  superseded set.

  Two things visible in that table are worth naming rather than
  averaging away:

  - **Abandonment is a third of starts** on the current set, 6 of 18,
    and it is concentrated on phones. One participant started three
    times in six minutes before a run stuck (`a84aa572`, `bb074310`,
    then `f9753e2f`).
  - **Phone and desktop differ, and the gap is shrinking.** Re-counted
    2026-10-22. This entry previously said about 9/30 against about
    14/30, which was true of the sample it was written from and is not
    true now:

    | Volunteers only | n | completion | mean score |
    |---|---|---|---|
    | 2026-10-18 | 5 desktop, 7 phone | 91% / 64% | 13.4 / 8.3 |
    | 2026-10-22 | 8 desktop, 8 phone | 80% / 67% | 11.6 / 8.2 |

    The score gap went 5.1 to 3.4, Mann-Whitney U from 3 to 13 against
    a critical value of 13, and Cohen's d from 1.61 to 0.90. It was
    comfortably significant and is now sitting on the p = 0.05 line.
    Direction unchanged; confidence much lower. The ordinary shape of
    an early result regressing as n grows, and the reason the LinkedIn
    update built on it is on hold.

    One run carries a lot of this: `176bc9a5`, desktop, 3/30 with 16 of
    30 expired, currently marked good. Excluding it moves the desktop
    mean to 12.9 and the gap back to 4.6. **It should be looked at on
    its merits, before and separately from any decision about what the
    device numbers say**, because deciding its status while watching
    what it does to a headline is how curation stops being curation.

    Device is recorded on every session either way, so nothing is lost
    by waiting for a larger sample.

- ~~Three runs have never been reviewed.~~ Closed 2026-10-22: every real
  run now carries a judgement (23 good, 4 incomplete, 4 do-not-use, 0
  unreviewed).

- **The block-level exclusion has never been used.** Zero blocks are
  marked `do_not_use` across the whole dataset. The control is wired and
  checked; either no block has warranted it or per-block judgement is
  not yet part of the review habit, and it is worth knowing which.

- **The graph projection**, deferred by
  [ADR 0030](adr/0030-relational-collection-graph-analysis.md) until
  there is data worth exploring and the cross-surface questions are
  real. The projection boundary is specified, so this is an export
  rather than a redesign.

- **Volunteers are the scarce resource, not engineering time.** Each
  one can be asked once. Anything wrong at the moment somebody sits
  down costs a data point that cannot be recovered, which is why the
  live pass gates everything and why a synthetic run precedes each
  change that touches the participant path.

## 5. Hardening (public repo)

Shipped so far: ruleset on `main` with required checks, gitleaks in
CI, rate limits on login and events, client IP behind Caddy, body
limits, security headers and CSP, noindex on member pages, HIBP fix.

**5c. Dependency PRs were never tested. FIXED 2026-09-29.** `ci.yml`
triggers on push rather than pull_request, deliberately, because
bot-authored pull requests sit at `action_required` until a human
approves each run. Its branch filter was `main`, `claude_dev*`,
`feat/*`, `fix/*`, and a dependabot branch matches none of them, so
every dependency PR since that change had been mergeable with no
workflow having run against it. The same filter had been copied into
`security.yml` (gitleaks, govulncheck, pip-audit, npm audit) and
`codeql.yml`, so fixing only the one that was pointed at moved seven
PRs from blocked on one missing workflow to blocked on two. All three
now match `dependabot/**`.

On their first real run the scans caught a genuine defect: dependabot
had raised `codeql-action/init` to v4.38.2 and left
`codeql-action/analyze` on v3.38.1, which fails with "Loaded a
configuration file for version 4.38.2, but running version 3.38.1".
They are one repository at one commit and move together. Untested,
that would have merged and broken code scanning on `main`.

**Branch filters inverted 2026-09-29.** The same allowlist that hid
dependabot also hid two branches pushed during ordinary work that day,
one named `docs/` and one with no prefix at all. A workflow that never
starts reports nothing, so each looked fine. `ci.yml`, `security.yml`
and `codeql.yml` now use `branches-ignore: [backup/**]`, so a new
prefix works the day someone invents it and the failure mode is a
wasted run rather than an untested merge. The repository is public, so
Actions minutes are free and there was never anything to ration.

`auto-pr.yml` keeps its allowlist deliberately: a branch with no CI can
be merged untested, while a branch with no pull request is merely
visible. A scratch or backup branch should not acquire a PR just by
being pushed.

**Version drift closed 2026-09-29** by
`scripts/check_runtime_versions.py`, run as `make versions` and gated in
CI as its own job, because nothing owned the relationship between a
Dockerfile's base image and the workflow `env:` that tests against it.
Dependabot edits one and never sees the other, which is how raising the
sidecar to python 3.14 and the api to golang 1.27 left CI testing,
linting and vulnerability-scanning 3.12 and 1.26 until someone noticed
by hand.

Python is the one that mattered: 3.13 and 3.14 removed standard library
modules, so sidecar code passing on 3.12 can fail inside the container,
and embedding and résumé rendering both live there. Go is milder,
because `go.mod` declares a language version and a newer toolchain
builds it forward, which is why the `go.mod` directive is deliberately
not compared.

The job needs no toolchain, fails in seconds, and was verified by
replaying the exact drift from that morning: it reports both
mismatches and names the file each version came from.

**5d. An undefined design token compiles to nothing. Second instance
2026-09-27.** `accent-strong` was used thirteen times across eight
admin surfaces as `hover:text-accent-strong` and was never defined;
the real token is `--color-accent-hover`, so those links had no hover
state. This is the same failure as `bg-canvas`, referenced 28 times
and never defined, which is what made the job modal unreadable.
Tailwind drops an unknown utility silently rather than failing the
build, so both were invisible for weeks. **CLOSED 2026-09-29** by
`scripts/check_design_tokens.py`, run as `make tokens` and gated in
CI's web job before the build, because the build cannot catch this.

It learns the palette from `globals.css` rather than knowing Tailwind's
utility list, so a new token needs no change to it and a framework
utility is never second-guessed: a class is judged only when its first
segment names a family the project defines. `text-sm` and `bg-[#fff]`
claim no family here and are left alone; `text-accent-strong` claims
`accent` and must resolve.

**It found a third instance on its first run**, in four places:
`bg-canvas-2`, which had no token and is now `bg-paper-2`, and
`bg-success-soft` in three admin surfaces, each paired with
`border-success`. There the usage was right and the token was missing:
`accent-soft` and `signal-soft` both existed and `success-soft` did
not, so it is now defined in both the default and OT palettes.

**5a. A submitted posting can no longer reach private material.
SHIPPED 2026-09-24.** Retrieval had no visibility predicate:
`SearchCorpus` selected across every embedded chunk, and production
holds 21 `corpus_only` documents against 5 public ones. The retrieved
text entered the judge's context and the résumé generator, and the only
thing between it and the submitter was a line in the judge prompt
asking the model not to quote private chunks. A submitted posting is
text the submitter wrote, aimed at that same model, so the prompt was
the wrong place for the control.

The scope now rides the context (`internal/corpusscope`) and the SQL
enforces it. It defaults to public, so code that forgets to widen it
retrieves too little, which someone notices, rather than too much,
which nobody notices. A member's submission is public-only: 52 chunks.
The owner's own submissions and evaluation runs are unrestricted: 239
chunks.

**The cost, stated plainly:** a member's review now draws on five
public documents. Their results will be thinner and less evidenced than
the owner's, and the golden-set numbers describe the owner's path only,
not what a recruiter sees. Closing that gap is a content decision, not
a code one: publish more of the corpus. Nothing should reopen the
retrieval path to do it.

**5a note: two paths are exempt from the corpus scope, on purpose.**
The judge's career facts sheet and the résumé writer's master résumé
are fetched by `ListChunksByKind`, which has no visibility predicate,
so a member's submission sees both although they are `corpus_only`.
Reviewed with the owner on 2026-09-24 and kept as it is. The scope
exists to stop a submitted posting steering retrieval across client and
NDA material; these two are about the candidate rather than a client,
are identical for every posting, and are fetched by kind rather than
retrieved, so nothing in a posting can steer them. Recorded because it
was originally an oversight rather than a decision, and an exemption
nobody wrote down is indistinguishable from a hole.

**5b. A member cannot queue unbounded work. SHIPPED 2026-09-24.** The
existing limiter is keyed on (member, jd_hash), so it stops the same
posting being resubmitted and nothing else: change a word and it is a
different key. One submission is roughly an hour of inference and the
pipeline runs one at a time, so a member pasting distinct postings in a
loop was a queue nobody else could get into. `JD_DAILY_LIMIT` (default
3) caps submissions per member per rolling 24 hours, counted from
`jd_submissions` rather than an in-memory bucket, because the api
container is recreated several times a day and anything counted in
memory is enforced only between deploys. Evaluation rows are excluded.
The admin is exempt. The check fails closed: if the count cannot be
read, the submission is refused. Three rather than five because the cap
has to bound the window it is measured over: five members at five each
is 25 reviews, which at the measured pace is more than a day of
continuous inference, so the queue would outrun the day it fits in.

The number is now an admin setting rather than an environment
variable. `/admin/jd` edits it next to the fit bands, it is stored in
`app_settings` and cached for 15 seconds, so a change is in force for
the next submission without a deploy. `JD_DAILY_LIMIT` seeds the row
the first time it is read and is not consulted again. What the limit
should be depends on how long a review currently takes, which changes
with the model, the corpus and the box, so it had no business being a
value that needs ssh and a restart to alter.

The allowance is also stated rather than merely enforced. The upload
page shows what is left before anyone spends it, every submission
returns the updated count, and running out names the hour the next slot
opens. A limit someone meets without warning reads as a fault, and the
reason for this one is worth saying: a review is close to an hour of
work on one machine.
Still open:

- **An auth interceptor, so the proto's AUTH_LEVEL_* becomes
  enforcement rather than documentation. Opened 2026-10-05 after it cost
  a live data exposure. SHIPPED 2026-10-11.**

  Plan and full record in
  [`sprint-auth-interceptor.md`](sprint-auth-interceptor.md). The
  declaration is now the enforcement: one interceptor reads
  `career.v1.auth` from the descriptors, the server refuses to start if
  any method omits a level, and no handler decides its own access. 87
  handler gates and five helpers were removed; both auth-gate tests
  inverted from "every admin method must call `requireAdmin`" to "none
  of them may".

  **Two things in the original entry turned out to be wrong, and the
  second mattered.**

  It said *"Keep the handler calls. Removing 66 call sites would be risk
  for no benefit, and `TestEveryAdminMethodGatesOnAdmin` stays as the net
  under the net."* That was sound when written, and it was reversed on
  the owner's instruction after D4's overlap had been proven: the
  interceptor and the handlers were run side by side for 1,205 compared
  calls with no disagreement, which is what made removal safe rather than
  risky. Two enforcement paths left in place indefinitely recreate the
  original problem in a new form, because the next person has to
  remember both.

  It also said the shape was *"a new file plus one option on each
  mount"*. The option on each mount was right. The rest was not: the
  level definitions disagreed with each other across the existing gates
  (`requireAdmin` checked role but not status, `requireMember` checked
  status but not role, three bare lookups checked neither), so S4 could
  not be behaviour-preserving on every method whatever it did, and the
  owner had to settle what MEMBER means. `allow_unverified` then had to
  be enforced before enforcement could land at all, because
  `ResetPassword` mints a session for a non-active account and `GetMe`
  has to answer it.

  Verified live on 2026-10-11: three *unimplemented* admin procedures,
  which have no handler and therefore no possible handler check, went
  from 501 to 401 when enforcement came on. That is the only evidence
  that distinguishes the interceptor working from it doing nothing.

- **Registration still has no progressive delay, and both limiters die
  with the process.** Left open deliberately when Turnstile shipped
  2026-10-12 (FR-AUTH-09, FR-CNT-22 both closed). `Register` now has a
  per-IP bucket, 5 an hour, and `Login` keeps its (IP, email) bucket, 5
  refilling over 15 minutes. Neither backs off progressively, and both
  are `internal/ratelimit`, which is in-process: a second api container
  would double every ceiling, and a restart clears them. FR-AUTH-09's
  text asks for "progressive delays after failed attempts", so the row
  is shipped on its Turnstile promise and thin on this one. Fixing it
  properly means Redis or a table, which is a bigger call than the row
  needs today.

- **The web app can believe a visitor is signed in when the API does
  not.** Found 2026-10-12 while testing the contact form: a session
  cookie was present, the page rendered the member view, and
  `MemberService/GetMe` answered `401 unauthenticated` for the same
  request. `getSessionCookie()` asks only whether the cookie exists;
  the API resolves it to a user. Any expired or revoked cookie puts the
  two out of step, and the visitor gets the member view of `/contact`
  with no name or email field while the API requires both, which is an
  error they cannot act on. The Turnstile widget was made unconditional
  so it does not add a second unrecoverable rejection, but that treats
  the symptom. The fix is for the page to ask whether the session
  resolves, not whether a cookie is present.

- **`buf.validate` rules are declared and not enforced at runtime.**
  Found 2026-10-12 while auditing the docs. There is no `protovalidate`
  interceptor and `protovalidate-go` is not a dependency; the only
  `protovalidate` entry in `services/api/go.mod` is the generated
  descriptor types, which exist because the protos import
  `buf/validate/validate.proto`. So every `min_len`, `max_len`, `email`
  and `defined_only` rule in the contract is documentation.

  `proto/README.md` told authors the opposite — "the interceptor rejects
  invalid requests with `invalid_argument` before handlers run, so
  handlers can assume well-formed input" — which is advice that gets a
  check skipped. Corrected 2026-10-12.

  The handlers do validate, and the rules that matter most are mirrored
  in code: `Register` checks `len(password) < auth.MinPasswordLen` and
  `HashPassword` checks it again. What is unknown is whether *every*
  declared rule has a counterpart, across 420 messages. Two ways out,
  and the second is cheaper than it sounds:

  **Decided 2026-10-12 (D-31 / ADR 0031): wire it.** `protovalidate-go`
  becomes an interceptor so the declaration is the enforcement, the way
  `career.v1.auth` now is. Declaring the rules documentation-only was
  rejected: 420 messages of constraints that may or may not have a
  hand-written counterpart is the drift this is about.

  It carries the same trap the auth interceptor hit, so it gets the same
  treatment: it will start rejecting requests that are accepted today,
  and "no caller sends an invalid request" is a belief until it has been
  measured. Observe first, then enforce.

- Pin third-party GitHub Actions by commit SHA.
- CodeQL `security-extended` on a daily schedule; Trivy on the images.
- `GITHUB_TOKEN` least privilege per workflow.
- Containers as non-root with `read_only` where nothing is written.
- Rotate the session cookie on role change; shorter admin session TTL.
- Move `.env.prod` secrets to a manager (Hetzner, Doppler, 1Password
  Connect) or at least document rotation for every secret.
- One `git log -p` scan for accidentally committed secrets (none known).
- `SECURITY.md` response time and contact.
- Ask Roger inputs: sanitize before persisting, prompt-injection rules
  (lands with Phase 4).

## 6. Site and content

- **Add the "Strictly From Nowhere" podcast episode to the podcasts
  section.** Roger asked on 2026-12-14. The episode is "Roger Henley |
  The Future of Human AI Symbiosis" on the Strictly From Nowhere
  Podcast (YouTube, https://youtu.be/6-FDbmx2Sag). The section
  (`apps/web/src/components/landing/podcasts.tsx`, both landing modes)
  is built around one show today, "Two Guys and a PLC", with that
  show's logo and name, so a second show needs each episode to carry
  its show; the newest-first order and link-out rule (no embed, nothing
  loaded from YouTube) stay. Roger wants a brief summary with it: it is
  drawn from the episode's own description or transcript, never written
  from inference, and Roger approves its words before it ships. The
  title and date come from the episode's page, as the existing entries'
  do. Done when Roger has approved it live.

- **`activity_events.session_id` is never written.** Found 2026-10-12
  while the welcome-back panel shipped and rendered nothing. The column
  has existed since the table did; all 272 production rows carry NULL.
  Nothing in the write path sets it. The panel was rebuilt to derive a
  visit from gaps in `occurred_at` instead, which needs no new data, so
  this is no longer blocking anything. It is still worth either
  populating the column or dropping it, because a column that looks like
  it carries the session and does not is a trap the next reader walks
  into, as this one did.

- **`decision_log` does not have a row for every assistant answer.**
  Found 2026-10-12 while verifying the review queue on production. On
  2026-10-01, 15 assistant messages produced only 11 `decision_log`
  rows. Two of the three down-rated answers are among the missing, so
  the review queue, which reads `decision_log`, can surface one of the
  three pieces of negative feedback that exist. The messages that are
  missing a row all carry the "I don't have anything in my records"
  text while their `no_support` column reads false, which suggests a
  path that returns that answer without going through the logging in
  `chat.finish`. Worth tracing, because `decision_log` is also the
  training and evaluation set for the Ask Roger adapter: a gap here is a
  gap in the labels, not only in the admin surface.

- **Photos are not ingested into the corpus, and that is currently a
  default rather than a decision.** Found 2026-10-12 while building the
  content schema. `publicCorpusSubdirs`
  (`services/api/internal/handlers/admin.go`) names `articles` and
  `other`; the public reindex walks that map rather than the directory
  listing, so `photos/` is never read. Each photo carries a `caption`
  and a `context` line, which is real prose about Roger's work that Ask
  Roger and the JD reviewer cannot currently see. Adding the entry is
  one line. It is left out of the content-schema change deliberately,
  because it changes what the assistant can retrieve, which is a
  behaviour change and should be chosen rather than slipped in
  alongside a validation pass. Three of the nine photos are
  `visibility: member`, so the corpus visibility mapping needs deciding
  with it.

- **The content schema covers 8 of FR-CNT-17's 11 fields.** Shipped
  2026-10-12. `tracks`, `related` and `summary` are deliberately not
  added: nothing reads them. `tracks` in particular waits on FR-PROF-03,
  which is the only requirement that would consume per-track weights and
  is not built, so adding the field now would mean guessing its shape
  (range, tie-breaking) with no consumer to check it against, and
  repeating the `hero_tracks` pattern of a field parsed and typed on
  every photo with nothing reading it. The FSD rows name all three as
  deferred rather than leaving the gap implied.

- **Anonymous access. SHIPPED 2026-09-22.** The policy is one list,
  `apps/web/src/lib/public-routes.ts`, shared by the proxy, robots.txt
  and the new sitemap so the three cannot drift. Public: the landing,
  the articles list and every article, six of the nine gallery photos,
  contact and the legal pages. Gated: the reviewer and its results, the
  résumé PDFs, the three personal gallery photos, `/home` and admin.
  The gallery serves both audiences from one URL and filters on
  `visibility` in each photo's front matter, so the split is content
  rather than code. Articles now prerender instead of running
  per-request, a sitemap lists them, and each public page ends by
  naming what an account buys.
  **Left over:** re-check the split once more photos land, and decide
  whether the footer should still offer "Request access" to people who
  are already signed in.
- **OT mode.** First pass shipped (PR 86); check on a real phone, and
  raise the body and muted text contrast to meet WCAG AA in the dark
  tokens (treated as a fix, no decision needed).
- **Gallery.** Every image under `docs/personal` is cleared for use
  (owner, 2026-09-22), including the portraits and the client photos.
  Work: re-add the two originals missing at build (ControlLogix editor
  screenshot, grain-tower install) with their front matter, write a
  caption and alt text per photo, pick the public subset for the tier
  above, then hero-by-track (FR-CNT-12).
- **Gallery captions.** Each photo needs its caption and alt text
  reviewed now that six of them are public and indexed.
- **Ask Roger (Phase 4).** Retrieval, persona, streaming chat with
  citations, guardrails, on the same gateway and decision log as the JD
  reviewer.

  **Shipped on the box, 2026-10-01. The 2026-09-24 decision was
  reversed by the hardware and by the design.**

  That entry said Ask Roger could not run on the web server: the CPX31
  was strained by the reviewer, Ollama held 5.2 GB of 7, and a chat
  sharing one inference lane with an hour-long JD review would be a
  form with a queue. Two things changed. The box is a CPX41 (8 vCPU,
  15.2 GB) since 2026-09-25, and the pipeline was built to avoid the
  model wherever it honestly can: a Q&A bank of the owner's own answers
  returns in about 0.1 s with no model call at all, and the prompt
  prefix is kept in Ollama's KV cache by a one-minute warmer, which
  took a cold 82.5 s prompt evaluation down to 0.8 s.

  What is left of the original concern is real and is now measured
  rather than predicted: a model-path answer averages 39.4 s, and chat
  does go slow while a JD review holds the cache slot. The warmer
  stands aside for a run rather than fighting it.

  The hours-of-operation, heartbeat and availability-banner items below
  were consequences of inference living somewhere other than the web
  server. It does not, so they do not apply.
  - A transport, if the model ends up off the box. A machine behind
    residential Starlink CGNAT takes no inbound connection; the backup
    design hit that and answered it by having the Mac pull, and an
    outbound tunnel held open from the machine is the shape that would
    fit here.
  - Authentication between the ends, and a rule for what the model is
    allowed to be asked for. `internal/corpusscope` already decides
    what a visitor's question may retrieve.
  - What happens to a conversation when the heartbeat drops mid-answer.

## 6a. What the reviewer answers, and what it does not

Settled 2026-09-23. The JD reviewer answers one question: **does the
candidate have the skill set to do this job.** Nothing else.

Whether a role suits the person, salary range, location, full-time
against contract, seniority, is a separate layer and a different kind
of problem. Those are constraints the candidate states once and a
posting either satisfies or does not. They are parameter filters. They
need no model, no evidence, and no judgment, and running them through
an LLM would be slower, dearer and less reliable than a WHERE clause.

Two consequences worth holding on to:

- A posting well below the candidate's level still scores high, because
  he can plainly do it. That is correct, not a bug. The seniority
  mismatch belongs to the filter layer.
- Golden-set labels answer the capability question only. A label that
  means "I would not take this job" would be measuring something the
  reviewer was never asked to judge.

**Not being built now.** The candidate-side constraint filter is
deferred deliberately. When it comes it is a form, a few columns and a
query, and it should stay that way.

## 6b. Evaluation roadmap

**Called good by the owner on 2026-09-30 after run 15.** The JD
analysis tools are treated as finished for now; what follows is here so
it can be picked up, not because it is queued.

**Current baseline: run 15, 2026-09-30.** 10 of 10 on the right side of
the gate, 0 ordering violations, 0 errors, margin 0.1786, 6h40m, on
`requirement_judge` v12 and corpus fingerprint `45302f207ba3`.

    run 15  10/10  0 inv   margin 0.1786   v12 bounded schema, cornerstone added
    run 14   ---           stopped at 5 of 9, blue-origin runaway
    run 13   ---           stopped at 5 of 9, blue-origin runaway
    run 12   9/9   0 inv   margin 0.1071   v11, corpus unchanged
    run 11   9/9   0 inv   margin 0.1071   five corpus documents added
    run 10   9/9   0 inv   margin 0.1786
    run  9   9/9   0 inv   margin 0.1071
    run  8   9/9   0 inv   margin 0.0714

Margins are only comparable within one corpus and one set size. Runs 8
to 12 were nine postings on earlier corpora; run 15 is ten on
`45302f207ba3`.

- **Run 16: the distillation study guide, ingested alone.** Not done.
  The document is converted and sitting in
  `docs/personal/corpus/us_spirits_distillation_column_study_guide.md`,
  already listed in `docs/personal/corpus-manifest.txt` as `article`,
  and **not synced**. The owner wrote it himself, which is why it was
  reframed from borrowed reference material to a work sample: it
  carries a provenance header saying so, and nine checklist stems were
  reworded from "I can X" to "Able to X", because a retrieved chunk
  reading `- [ ] I can identify a DP/flooding knee from historian data`
  is indistinguishable from him claiming it.

  What it involves: `make sync-corpus`, a reindex, wait for the **job**
  to report done rather than for the embedding backlog to reach zero
  (that reads early between documents), then a run. Roughly seven hours
  at ten postings.

  What it would answer: whether a document of genuine process depth,
  written by him and about a domain the golden set barely touches,
  moves anything. And the question run 15 left open, whether Blue
  Origin's LLM requirement stays met now it has a document behind it,
  given it has read partial, met, unmet, unmet, met across runs 9 to 15
  and one reading is not a trend.

  Ingest it alone. Adding it alongside anything else forfeits the only
  thing a seven-hour run buys.

**There is a noise floor of about one requirement per posting per run**,
at temperature 0, established by run 12 against run 11 with the corpus
unchanged. CAI scored 0.9286 in both runs with two different
requirements swapped underneath it; Orca's entire movement was one
requirement on HR partnering; profluent has gone 0.2500, 0.3571,
0.2500 across three runs with its evidence untouched. Three postings
held at exactly 1.0000 throughout, so this is marginal requirements
moving rather than general instability.

Two consequences, both of which retire earlier readings in this file
and in `docs/llm-tuning-log.md`:

- A single-posting delta below about 0.04 is not evidence of anything.
- Verdicts must be diffed by requirement **text**, not id. Requirements
  are re-extracted each run and the ids are not stable, and a score
  that does not move can still have two requirements swapped inside it.

**Margin is pinned at 0.1071 by one requirement.** Blue Origin's "2+
Years in building products that use or incorporate Large Language
Models" is unmet with an empty evidence list in both runs 11 and 12. It
is an evidence gap that no prompt rule reaches, so the LLM corpus
document in §6c is the only thing that moves the number.


- **~~TOP PRIORITY. Nothing measures whether a rationale is sound.~~
  SHIPPED 2026-09-26 to 2026-09-29**, as `checkRationale` with three
  arms: `span_mismatch`, `quote_unsupported` and `disjunction_ignored`.
  Reported on `/admin/decisions` for human grading, never applied, so
  the check cannot itself cost a verdict. Measured against 203 real
  judgments across runs 9 to 12 before and after shipping; it fires
  once, on the one genuine contradiction. The first version of the
  disjunction arm flagged 4 of 77 with 3 false, all the same shape: a
  rationale reciting a qualification the candidate does hold that
  shares a word with the requirement. Three guards fixed it, and all
  three false positives are pinned as tests. Original finding below.

  Found 2026-09-26 in evaluation run 9, by reading the judgments behind
  a 9 of 9 result. Two defects, both invisible to every metric the
  evaluation computes:

  - **A fabricated premise.** Blue Origin r9 asks for "Masters or
    equivalent experience in Computer Science, Physics, Statistics or
    other STEM degree". The judge answered met and justified it by
    saying the degree "satisfies the 'bachelor's degree in engineering
    or a related field' requirement". No such requirement exists in
    that posting; all fourteen were checked. The verdict is right and
    the second half of the rationale is sound, but it is arrived at
    partly through something the model made up.
  - **A verdict that contradicts its own reasoning.** Blue Origin r10
    asks for "10+ Years of Software and systems engineering in fast
    paced environments". Verdict: partial. Rationale: "over 30 years of
    engineering experience, including leadership roles in engineering
    teams at multiple companies, and has led development teams in
    fast-paced environments." That is a description of met. It cost
    0.036 on the posting that sets the margin.

  **Gate accuracy, inversions and margin cannot see either.** All three
  were computed correctly and all three passed. The rationale is the
  part a human reads and the part the site promises is traceable, and
  it is the only part nothing checks.

  Worth considering, in rough order of cost:

  - A code check that every requirement a rationale quotes actually
    exists in that posting's requirement list. The fabrication above is
    a quoted phrase that appears in no requirement, which is
    mechanically detectable in the way `entail.go` already checks
    résumé claims against the corpus.
  - A verdict/rationale agreement check, which is harder because it
    needs judgment. A second pass asking only "does this rationale
    support this verdict" is one option and doubles judge calls; a
    cheaper version flags the specific contradiction of a rationale
    that states a quantity exceeding what the requirement asks while
    the verdict is partial or unmet.
  - Either way it wants a place in the evaluation output, so a run
    reports unsound rationales alongside gate accuracy rather than
    leaving them to be found by reading.

- **Isolate the Orca r9 change.** Run 9 moved it from unmet to partial
  with a defensible rationale, but both the judge prompt and the corpus
  changed between runs 8 and 9, so the cause is unattributable. Not
  urgent, and worth knowing: it is the only movement in three runs that
  neither intended change explains.


From an external review of the go-to-market response
(`docs/personal/review/gtm-response-review01.md`, gitignored; its items
are tagged `RR-NN` and referenced here by that id). Ordered cheapest and
most informative first, which is not the order the review lists them in.

The theme: the reviewer's sharpest observation is that the measurements
built so far can confirm what the owner already believes but cannot
surprise him. Everything below either removes that limitation or makes
an existing claim honest.

**Already true**, noted so nobody builds them twice:

- `RR-19` host and model on every run. Shipped with D2.
- `RR-06` reproducibility fields. `decision_log` already carries model,
  prompt id and version, exact input and output, tokens, latency and
  `run_id`; a second assessor's rows slot into that shape unchanged.
- `RR-13` in part. Ten metric views exist and `/admin/analytics` is
  arranged by the seven criteria. What is missing is the pass/fail
  shape, below.

**1. Random postings in the golden set (`RR-11`, `RR-12`). SHIPPED
2026-09-24.** A posting records how it got into the set, chosen or
random, and where it came from; a random one arrives unlabelled, which
evaluations skip rather than guess at; and the console shows each
posting's full text with a label control, because a posting cannot be
judged without being read.

The set holds eight postings, two chosen and six random, five expected
above the gate and three below. The three on the low side were drawn
from adjacent fields where the requirement that decides it is a
credential: a BSEE and ETAP depth, a PE licence, a PhD with top-venue
publications. Run 2 scored 8 of 8 on the expected side with 0 ordering
violations and a margin of 0.143, in 6h13m45s. The groups did not
interleave: every posting expected above outscored every posting
expected below.

**That margin of 0.143, with 8 of 8 and zero inversions, is the
regression floor.** A later change to a prompt, a model or the corpus
that drops below it is a regression, and the numbers exist to say so.

Calibration reported separately for chosen and random shows no
difference: chosen scored 1.000 and 0.857, random-above scored 0.956,
0.865 and 0.786. The reviewer is not flattering the owner's own picks,
which was the specific worry the `selection` column was added to test.

**Left to do:** grow the set toward ten as real postings arrive, and
keep the low side growing with it, since three rows is thin. See also
`RR-18` on refreshing random postings so the set does not decay into
"postings the model already handles". Originally: the set
holds one posting. The owner chose it, and chose it because he applied
for the job, so its expected outcome is his application decision
restated rather than an independent judgment. A set like that cannot
fail informatively. Add ten postings drawn at random from job boards in
adjacent fields, labelled as usual, and record per posting how it was
selected. Report calibration separately for chosen and random: a gate
that is clean on chosen postings and noisy on random ones is the most
useful thing the set can tell us. Needs nobody else and costs nothing.

**2. Check that a source supports its bullet (`RR-09`). SHIPPED
2026-09-24.** A line is now compared against the text of the chunks it
cites and dropped when it asserts a quantity or a named organisation
that none of them carry. Checked in code rather than by a model call:
one call per line would add twenty minutes to a fifty-minute review,
and fabrication shows up first in the specifics, which is what code can
check. Tuned to miss rather than over-report, since a missed check
costs nothing and a false one costs a true line. `unsupported` and
`unsupported_claims` are recorded on the stored résumé, separately from
`dropped`, because a model citing nothing and a model citing something
that does not support the line need different fixes. **Left to do:** no
generated résumé has been through it yet, so the first real submission
is the evidence; and the counts are queryable through `/admin/db` but
have no place in the console. Originally: today
`jd/resume.go` confirms a cited chunk id was among those offered. It
never checks that the chunk's text supports the sentence. So "verified"
currently means "cites something real", not "is supported by what it
cites", and the honesty criterion is written against the weaker
meaning. An entailment check on each bullet closes the gap between what
the site implies and what it does.

**3. The gate as pass or fail (`RR-13`, `RR-14`). SHIPPED
2026-09-24.** One view per criterion returning `pass, value, target,
as_of, detail`, unioned as `v_gate` (migration 00031), rendered at
`/admin/gate`. `pass` has three states: met, not met, and unanswered,
the last covering both too little data and no target set. An unanswered
criterion is never drawn as a failure, because a young system rendering
as seven red rows is a page nobody opens twice.

On production at the time of writing: calibration passes (8 of 8, no
inversions, margin 0.143), time to a result fails (median 48.9 minutes
against a target of 20), and the other five are unanswerable, four for
sample size and two because no target exists.

**Time to a result: not met, and not being pursued (owner,
2026-09-24).** A run is about 50 minutes: 34 of them are fourteen judge
calls, each evaluating roughly 1,500 tokens of per-requirement evidence
at the 12 to 13 tokens a second this box manages. Prompt-prefix caching
is already working and already counted; the only remaining lever is
sending the judge less evidence, which trades verdict quality for
minutes. The owner's call: leave the pipeline alone, this is a resource
constraint rather than a defect, and further attempts risk the
effectiveness of something that currently works.

The criterion therefore reads red and will keep reading red. That is
truthful rather than a fault to fix, and it is the one row on the gate
whose target was invented before anything had been measured. Whether to
restate it against what the box actually does, so that it detects a
regression instead of restating a known limit, is open and is the
owner's to decide.

Both open questions were settled the same day:

- **Reach is measured, not gated.** Whether strangers find the site is
  demand, not quality; it moves with where a posting was shared and not
  with whether the reviewer improved, and a gate that cannot be moved
  by doing good work teaches nothing. The row says "measured" rather
  than sitting unanswered forever.
- **Model load is gated on the failure rate**, under 2 percent of
  calls. Currently 4 in 363, so it passes, and it turns red if the box
  starts struggling. Latency is deliberately not repeated there, since
  time to a result already gates it and one number gated twice reads as
  two problems.
- **Agreement counts only what the gatekeeper accepted** (migration
  00032). Seven of eleven reviewed verdicts came from a 365-character
  job-search worksheet whose extracted "requirements" were the
  fragments "Data Science" and "Machine Learning". There is no
  assertion in those to judge. Excluding them leaves 4 reviewed, 3
  agreed, and one real disagreement: Blue Origin's "2+ years building
  products that use Large Language Models", judged unmet against the
  owner's met. The hazard is named in the migration: dropping rows that
  make a number look bad is how metrics get gamed, so the gatekeeper
  decides rather than the verdict, and the rule is written in SQL
  rather than applied case by case.

Reliability counts only real attempts to review a posting (migration
00033). Two of the last eight runs were gatekeeper refusals, which
dropped the row to "6 of the last 8" for no fault: a refusal finishes
without anyone stepping in, which is what the criterion asks. Whether
the gatekeeper refuses the right things is a separate question that
belongs to agreement and the decision log, not hidden inside a
reliability number.

**Left to do.** ~~Rows do not link to the runs behind them, which
`RR-14` asks for.~~ **DONE 2026-09-29.** Each criterion now carries a
link to where its number can actually be read: reliability and latency
to `/admin/jd`, agreement to the graded verdicts, calibration to
`/admin/evals`, reach and model load to `/admin/analytics`. A gate that
states a verdict and offers no way to check it asks to be taken on
trust, which is the opposite of what a gate is for.

Keyed on the criterion text the view emits, so a criterion added later
without an entry renders without a link rather than breaking. Verified
that all seven emitted criteria have one and none is orphaned.

**~~And a criterion with no data vanishes instead of saying so.~~
FIXED 2026-09-29**, migration 00038, after building the empty database
the diagnosis said was missing. Seven rows now, each reading "not
enough data yet", where there was one. Verified twice: on a scratch
database built from 00001 to 00037 with no rows, and against a copy of
production, where the output is byte-identical before and after, so the
fix changes nothing that currently works. The original diagnosis
follows. `v_gate` is a `UNION ALL` of seven
sub-views, and six of them select straight from a view that groups by
tenant. An empty source table produces no group, so the sub-view
produces no row, so the criterion is absent from `v_gate` rather than
present with `pass = NULL`. On a database with no data the gate renders
one row instead of seven.

That is the opposite of what the view was designed to do. Its own
header comment says a null means "there is not enough data yet" and
that collapsing that into false "would make the gate read as broken
when it is merely young". A criterion that disappears does not even get
to be young.

**The fix is already written in the same file.** `v_gate_prediction`
selects `FROM tenants t` and left joins its source, so it always
produces a row per tenant and reads NULL when there is nothing to say.
The other six need the same shape:

    FROM tenants t LEFT JOIN v_reliability s ON s.tenant_id = t.id

with the expressions made null-safe, because `'a' || NULL` is NULL in
SQL and several of these build their `value` string by concatenation.
The six are reliability, agreement, latency, calibration, reach and
model load.

**On the reproduction.** Production shows all seven rows because
production has data, so the bug is invisible there. The database it
needed took ten minutes to build: create a scratch database, apply the
Up half of every migration in order, and query. That is also what made
the fix safe to ship, because the same method proved the output
unchanged against a copy of production.

One thing the fix corrected that the diagnosis had not spotted:
`v_gate_calibration` took `LIMIT 1` across all tenants rather than per
tenant, so with two tenants the second would have shown the first
one's evaluation. It is a lateral join per tenant now.

**Incident, 2026-09-24.** The first version of migration 00032 dropped
`v_judge_agreement` and its summary. goose runs 00031 first, so
`v_gate_agreement` already depended on the summary by then and Postgres
refused; the api crash-looped and the API was down until a rollback.
The second attempt replaced the view in place but was written from the
00028 definition, and 00029 had since added two columns, so Postgres
refused that too. Both mistakes were invisible in a diff and obvious on
a replay. CI now applies every migration to an empty database in order
and selects from every view.

**4. The second assessor (`RR-05`, `RR-07`, `RR-08`, `RR-10`).** A
stronger model checking every verdict, in two clearly separated modes:
does the cited evidence support this verdict, and separately, is the
verdict right given everything documented. Mixing them in one number
blurs both. The valuable output is the owner-versus-checker
disagreement, which splits into two actionable findings: the documents
understate work that was done, or a verdict leans on something known
but never written down. Calibrate the checker against 30 to 50
owner-labelled entailment judgments before quoting any of its numbers.
**Blocked** until the conflict in item 6 is resolved.

**5. Record the protocol as an ADR (`RR-15`).** Once items 1 to 4 have
settled into something that works, not before: an ADR written ahead of
the practice describes an intention rather than a decision.

**6. Resolve a contradiction in the review before item 4 (`RR-01`
against `RR-10`).** `RR-01` defines `corpus_only` material as never
exported, never used for training, and assigns client and NDA records
to it. `RR-10` then says sending that same material to a hosted model
is acceptable. Sending it to a hosted provider is an export. This needs
an owner decision, and it gates the second assessor: either the checker
sees only `public` material, or `corpus_only` gets a narrower rule that
says what a hosted assessor may read.

**Not a work item, a correction.** The review's draft post states that
a much larger model independently checks whether cited evidence
supports each verdict, and quotes an agreement percentage. Neither
exists: production holds the owner's labels and the small model's
verdicts and nothing else. That post cannot be published until item 4
ships, because it would be a claim the system cannot back, which is the
failure this product exists to prevent.

**Smaller, whenever convenient.** A structured finding log rather than
prose (`RR-17`), a refresh cadence for the random postings so the set
does not decay into "postings the model already handles" (`RR-18`), and
the three-way agreement chart on the public build page once the numbers
are stable (`RR-20`).

## 6c. Résumé archive and corpus (opened 2026-09-25)

**Corpus batch, held deliberately.** Three corpus changes are written
or planned and none is synced, because `career-facts.md` is the profile
document rendered into every judge prompt for every requirement, so
editing it perturbs all 126 judgments. A one-sentence edit on
2026-09-27 moved four of nine scores when one was predicted. At four and
a half hours a run, one broad perturbation measured once beats three
measured separately.

**Batch closed 2026-09-27, measured as run 11.** All five changes went
in together and the corpus went from 31 documents and 270 chunks to 35
and 297.

1. **Regulated manufacturing**, added to `docs/personal/career-facts.md`.
   States that distilled spirits production is federally regulated
   manufacturing under TTB (27 CFR), FDA and EPA, and that mining
   equipment manufacture is regulated under MSHA. It landed: run 11's
   rationale changed from "not in pharmaceutical or biotech sectors" to
   "distilleries and mining, which are regulated". The verdict did not
   change, because the failure was the judge refusing an alternative
   the posting offered rather than a missing fact. Fixed in
   `requirement_judge` v11 and confirmed in run 12, where the
   requirement flipped to met with cited evidence.
2. **Front-end and full-stack delivery**, written and ingested.
3. **Data centre buildout**, written and ingested as
   `telecom-and-data-center-infrastructure.md`, after Roger supplied
   the central-office detail the corpus lacked.
4. **Industrial cooling and heat exchange**, written and ingested.
5. **The data centre cooling white paper**, converted from PDF with its
   six tables rebuilt by hand, and ingested.

**What the batch cost, which is the finding.** Run 11 held 9 of 9 with
0 inversions and margin fell from 0.1786 to 0.1071. Blue Origin's LLM
requirement went from met on four chunks to unmet on none: the chunks
still exist, and 27 new ones displaced them. The requirement had been
resting on incidental mentions in an article and some interview-prep
notes. A capability the corpus only implies is a capability the corpus
will eventually lose, which is the rule the next document is written
under.

**Still open from this thread:**

- **An LLM and applied-AI document.** The fifth gap, found the same way
  as the other four. Roger dates the work to 2023; the public
  repositories start 2026-01-15 (`mdemg`), so the depth is evidenced
  and the span is not. Blocked on two answers: what the 2023 to 2025
  work consisted of, and which Whiskey House systems incorporate an LLM
  at runtime rather than having been built with AI assistance. The WHK
  repositories are the employer's IP and cannot be cited, so that
  strand is described as role and outcome, without artifacts.
- **The distillation study guide**, converted and not ingested pending
  a decision. It is reference material on how columns behave rather
  than evidence of what Roger has done, and retrieval does not
  distinguish the two: a requirement asking for distillation knowledge
  would match it and the judge would read it as his experience.
- ~~**26 of 297 chunks still carry `****`**, the split-bold-run
  artifact from the conversions that predate UCTS.~~ **Closed, verified
  2026-10-05: 0 of 324 chunks match.** The re-ingestions since cleared
  them. UCTS prevents new instances; the old ones are gone too.

0.1786.


- **The corpus cannot evidence data centre buildout, and the roles
  being targeted are data centre roles.** Found 2026-09-27 when Roger
  said, in passing, that he has "built out MDFs and server farms for
  intranet resources at multiple facilities" and that his telecom work
  is "very similar to data center build out". None of that is written
  down anywhere the reviewer can reach.

      corpus, 270 chunks     1 hit, in an interview prep document
      63 résumés             MDF 2 · data centre 3 · server farm 0
                             main distribution frame 0 · intranet 0
      master résumé          frames the Lucent and Bell Atlantic years
                             as DC power distribution, rectifier plants,
                             battery strings, UPS to 1 MW

  The master describes the part that reads as telecom rather than the
  part that reads as data centre infrastructure, so the strongest
  version of that decade is invisible.

  **Why it matters more than the other gaps.** The golden set already
  carries an xAI structural data centres posting. The archive holds
  OpenAI data-centre résumés. Both cooling papers are in the corpus, so
  the reviewer can evidence that Roger has *designed* data centre
  cooling and cannot evidence that he has *built* data centre
  infrastructure, which is the stronger claim.

  It also explains a disagreement worth recording: on run 10 the judge
  moved that posting's "structural design for mission-critical or
  hyperscale data center facilities" requirement from unmet to met,
  reasoning from telecom infrastructure and NEBS/Telcordia. I called it
  a wrong verdict; Roger disagreed and he is right, because NEBS and
  Telcordia GR-63 carry structural criteria (floor loading, seismic
  bracing, equipment framework) for exactly that class of facility. With
  the buildout work documented it would not be a judgment call at all.

  **What a document needs, and only Roger has it:** which facilities and
  roughly when; how many MDFs or IDFs and at what scale; what the server
  farms served, in what rooms, with what power and cooling; whether he
  specified racks, structured cabling, grounding and bonding, fire
  suppression, environmental monitoring; and where his scope ended.


- **~~TOP PRIORITY. The corpus cannot evidence capital project
  delivery.~~ CLOSED 2026-09-27.** `capital-project-delivery.md` was
  written and ingested, and Heaven Hill's r2 moved from unmet to met on
  it. Worth keeping the original entry because it is the template the
  next four gaps were found by: a requirement the reviewer refuses,
  correctly, because no document says the thing plainly. Front-end
  delivery, data centre buildout, industrial cooling and the open LLM
  document were all found this way. Original finding below.

  Found
  2026-09-26 by evaluation run 8, and only visible because the
  extraction fix made the requirement legible. A search across all 266
  chunks for "front-end loading", "basis of design", "capital
  authorization", "alternatives analysis", "total installed cost" and
  "risk register" returns **one hit**.

  The Heaven Hill requirement, "Lead front-end development of complex
  or strategically important capital opportunities, including problem
  definition, alternatives and Best Value Options Analysis,
  preliminary engineering and basis of design, EEM, constructability,
  cost estimate, integrated schedule, risk register, execution
  strategy, ROI/business case, Project Success Criteria and Capital
  Authorization Request", is marked unmet, and **correctly**: nothing
  retrievable shows the work.

  Roger's own Heaven Hill résumé answers it almost word for word:
  "Led front-end loading (FEL): problem definition, alternatives
  evaluation, preliminary engineering and basis of design,
  constructability review, total installed cost estimate, integrated
  schedule, risk register, execution strategy, and the business case
  that secured capital authorization." That text is in
  `docs/personal/resume/` and is not in the corpus; only the master
  résumé is, and the master does not describe the work in those terms.

  This is a document, not a prompt change. Every capital-projects
  posting will keep losing this requirement until one exists, and each
  time the reviewer will be right. It pairs with the front-end web
  development gap below: the same evaluation exposed both, in opposite
  directions.


Roger consolidated ~63 tailored résumés into `docs/personal/resume/`
(gitignored) and asked for them to be made consistent with the master,
converted to Markdown as the canonical form, and rendered to PDF. The
audit and the Markdown conversion are done; what follows is open.

**Owner decisions. Roger delegated these on 2026-09-25 ("you make the
final calls, you have full context"). Decided as follows; reverse any
of them freely, the reasoning is written down so it can be argued
with.**

- **The Aerospace Defense résumé: quarantined, not corrected, not
  deleted.** Moved to `docs/personal/quarantine/` with a README
  stating exactly what it claims and what every other document says.
  It is excluded from the render set, the corpus and the date audit.
  Not corrected, because altering a document that may already have
  been sent destroys the record of what was sent. Not deleted, for the
  same reason. The open question is whether it is Roger's at all and
  where it went; that one genuinely needs him.
- **The cooling papers: ingest as `corpus_only`.** The hold reads
  "Private. Publication hold. Scrub before any release." Ingestion at
  `corpus_only` is not release: `corpusscope` enforces it in SQL with
  `Public` as the fail-closed zero value, so a visitor's JD cannot
  retrieve the material at all. The readers are Ask Roger and Roger's
  own JD reviews. These are the strongest data-centre infrastructure
  evidence he has, and the job search is the thing the hold exists to
  protect, so withholding them from his own JD scoring serves nobody.
  **Guardrail, and it is load-bearing:** Ask Roger changes who can
  reach `corpus_only` material, because it paraphrases to visitors.
  Before Ask Roger ships, every `corpus_only` document carrying a
  publication hold must be re-reviewed against that new reader. Listed
  again in the Ask Roger work so it cannot be missed there.
- **The interview prep: scrubbed copy ingested, original untouched.**
  `reh-interview-prep-general.corpus.md` sits beside the original;
  the original is still the one to read when preparing for an
  interview. Four passages were flagged; **three were scrubbed and one
  was not**, on evidence rather than caution. Removed: the ownership
  structure ("privately funded by the founders plus one silent
  partner"), the procurement incident naming a department's conduct
  and the vendor approached, and the sentence saying a former
  employer's customers lost trust. **Kept: every budget and scale
  figure.** `$135M` appears in 21 of Roger's own résumés, `$5M+` in 49
  and in the master, `179 acres` in 8. Scrubbing figures from a
  private corpus while broadcasting them on résumés sent to strangers
  would be incoherent. "Silent partner" appears in zero résumés, which
  is what separates it from the rest. Every metric survives: 40%+ gas,
  $1.2M, 200% scale-up, 21 months, 3,275 tests, 0 to 95%, 7-8 months.

**Still genuinely open for Roger.**

- **`Resume Aerospace Defense` claims degrees that do not exist.** It
  lists "B.S. Electrical Engineering, West Virginia University, 2014"
  and "B.S. Applied Mathematics, West Virginia University, 2012". The
  master and all 62 other résumés have B.S. Applied Mathematics, West
  Virginia **State** University, **1996**, and no EE bachelor's at
  all. It also dates the EPA award 2022 rather than 2021, adds an
  unsupported "Discovery Award 2024", and spells Griffen as Griffin.
  Its filename does not follow the `reh-resume-*` convention and its
  section structure matches none of the others. Left byte-for-word as
  written, because altering a document that may already have been sent
  is not a call to make unasked. Roger needs to say whether it is his,
  and where it went. Degree verification is standard at defence
  contractors.
That is the only item in this section that needs Roger. The other two
former entries here, the cooling papers and the `MAINresumeV` files,
are decided above and below respectively.

- **`MAINresumeV` and `MAINresumeV 3`: quarantined as superseded.**
  They carry an entirely different job history (11/2007-07/2009,
  4/1999-11/2003, 9/1989-12/1995) that matches no other document, so
  they are a much older résumé rather than a variant of the current
  one. Left in `docs/personal/quarantine/` rather than deleted: they
  were copied from Google Drive, never moved, so the cloud originals
  are untouched either way, and an old résumé is a record of what was
  once claimed. Quarantining them keeps them out of the render set,
  where a PDF of a 1989 job history would look current.

**Work, once those are answered.**

- **Reindex the master into the corpus.** `reh-resume-Master.md` was
  ingested on 2026-09-21 carrying 57 `****` artifacts, Word's way of
  writing a bold run that closes and reopens around an ampersand
  ("Engineering Executive \*\*\*\*&\*\*\*\* Hands-On Platform
  Architect"). The file is repaired; the ingested chunks still have
  the noise, so retrieval is matching against text with asterisks in
  it. A reindex fixes it. Check the resulting `source_path` while
  doing it: the existing row reads `reh-resume-Master.md` and the
  manifest now says `resume/reh-resume-Master.md`, so a reindex may
  add a second document rather than replacing the first, and there is
  no delete to clean that up with.
- Render the canonical `.md` to PDF. **Done 2026-09-25**, 60 files in
  `docs/personal/resume-pdf/`, none longer than its original and 57 of
  60 inside the two-page rule; the three that exceed it are the master
  and two long-form variants, which are sources rather than
  submissions. Every PDF carries the contact block and none contains a
  stale date or a conversion artifact. Left to do: Roger looks at a
  few, then the originals can go. The template
  (`scripts/templates/resume-pandoc.typ`) carries the site renderer's
  typography with a density ladder on top: `render_resume_pdf.py` sets
  each document at the loosest of three levels that still fits two
  pages, rather than setting all 60 tight enough for the longest one.
  The ladder stops at 9pt deliberately; below that a résumé is not too
  loosely set, it is too long.
- Delete the `.docx` and `.pdf` originals **only** after Roger has seen
  rendered output he is happy with. `docs/personal/format-reference/`
  is exempt and says so in its README: one `.docx` and one `.pdf`
  specimen kept as layout references, both chosen because the date
  audit found nothing wrong with either.
- Scrub `reh-interview-prep-general.md` before ingesting: the ownership
  structure, the capital and operating budget figures, the Rockwell /
  Fiix procurement incident and the customer-trust sentence. Every
  metric that made it worth ingesting survives the scrub.
- Convert `us_spirits_distillation_column_study_guide.docx` and the
  `dc-cooling` white paper PDF to Markdown before ingesting; only
  `.md` and `.txt` sync. The white paper's tables come out of PDF
  extraction mangled and carry its headline numbers, so convert from
  the source document or repair the tables by hand.
- Do **not** ingest `US_Spirits_Structural_Decline_vs_Tobacco_Rev2`.
  Its `docProps/core.xml` gives `<dc:creator>Claude</dc:creator>` and
  its title page reads "Prepared for Roger Henley". Ingesting it would
  have the corpus attribute 2041 forecasts to Roger on a site whose
  premise is that every claim traces to a source. The companion he did
  write, "Not Yet 1965, Let Alone 1998", is the one to ingest if it
  exists as text.

**Build the conversions as a UxTS (Roger's instruction, 2026-09-25).**
`.md` to `.pdf`, `.pdf` to `.md`, `.md` to `.docx` and back are exactly
the repeatable transforms that should behave identically every time,
and today they are four ad-hoc scripts. Note the name: the framework
family is **UxTS**, "Universal-`x` Test Specification". There is no
FxTS; the term appears nowhere in `~/mdemg`. The letter **C is free**,
so `UCTS`. Four layers, per `docs/personal/dev-docs/UXTS_DEVELOPER_GUIDE.md`
§13.3: a JSON Schema, declarative specs carrying no code, a runner
that is the only layer with dependencies, and a Makefile CI gate, laid
out under `docs/tests/ucts/` as `schema/`, `specs/`, `drafts/`,
`fixtures/`, `runners/`. Spec shape is `<fw>_version` plus identity,
input, `expected`, `config` (which holds the SHA-256) and `metadata`.
Runner CLI is `validate`, `validate-all`, `add-hashes`,
`verify-hashes`. Parity is enforced as allow-sets per nesting level
with a hard fail on any unknown key, never a silent skip. Working
examples to copy: `~/mdemg/docs/tests/ubts/` and `uits/`.

What a conversion spec should assert is already known, because each of
these actually happened during the manual conversion: the contact
block survives (the site's own résumé template drops it, having no
field for one), no `****` artifacts from Word's split bold runs, dates
match the chronology, and the page count does not exceed the source's.

**Known residue in the archive, not defects to fix blindly.**

- `ExcelEngineering` reads "Lucent Technologies 1998 – 2006" with no
  qualifier, which puts Bell Atlantic's 1998-2000 under Lucent. Its own
  bullet reinforces it with "carrier-grade CLEC network (1998-2002)".
  Left as written.
- ~~AT&T appears as an employer in five résumés and in the master not
  at all.~~ **Resolved 2026-09-27, not an anomaly.** AT&T / CCG was a
  real role, Field Service Technician at Scott Depot WV from 11/2003 to
  10/2007, covering telecom physical plant: voice and data wiring in
  cat3, cat5+, coaxial and fibre, and design of telecom, power and
  grounding. The master simplifies the early career and drops it. Those
  five résumés are right and the master is the abbreviation.
- Lines condensing several employers under one span ("Lucent
  Technologies and earlier, 1996 - 2006") are deliberate summarisation
  and are correct as written. `scripts/audit_resume_dates.py` reports
  them separately for this reason.

**Tooling added, all reading `docs/personal/chronology.json` which
holds the canonical dates and is gitignored with the material it
describes.**

`scripts/extract_docs.py` (docx/pdf/md to text, no new dependencies),
`audit_resume_dates.py` (attributes date ranges to employers rather
than searching outward from them, which halved a false-positive rate
of 83 down to 21), `resume_to_md.py` (pandoc plus heading promotion
and bold-run repair), `apply_resume_corrections.py` (the adjudicated
corrections, every substitution counted and printed),
`docx_to_md.py` (prose and technical documents, below).

**Long-document conversion, added 2026-09-27.**

`scripts/docx_to_md.py` converts a prose or technical `.docx` for the
corpus. It is pandoc plus three repairs and a refusal, not a converter:
pandoc handles the document, including tables, and the script fixes only
what GFM cannot express and pandoc therefore emits as raw HTML.

- Word shades a single-cell table to draw a sidebar. The U.S. spirits
  study guide had 28 of them, and pandoc wrote every one as a `<table>`
  block. They become blockquotes.
- A `<figure>` wraps an `<img>` pointing into a `media/` directory that
  is never extracted, plus a `<figcaption>` that is real prose naming
  what the figure showed. The caption is kept as an italic line and the
  image reference dropped.
- Pandoc escapes brackets, so a citation reads `\[10\]` and a checklist
  box reads `\[ \]`. Citations are unescaped and checklist boxes become
  GFM task-list items.

A Word title is a paragraph style rather than a heading level, so a
document arrives with the title as bold body text and its sections as
peer H1s. The script gives the title the H1 and moves the headings down
a level, refusing if that would pass H6.

It exits non-zero rather than writing a file that still contains HTML.
The failure this area keeps producing is a conversion that reports
success, and both documents below read as plausible in a skim while
carrying tags the chunker would have embedded.

Covered by `docs/tests/ucts/specs/corpus_docx_callouts_are_repaired.ucts.json`
against a fixture built to carry all four artifacts, under a new
`corpus` conversion profile that calls the script rather than pandoc,
for the same reason the `resume` profile calls the real renderer.

**Converted and ready, not ingested.** Both are in
`docs/personal/corpus/` and neither has been synced, because run 11 was
in flight and a corpus change mid-run invalidates it.

- `us_spirits_distillation_column_study_guide.md`, 6,778 words.
  Thermodynamics, tray hydraulics, energy integration and advanced
  control for a continuous beer column plus doubler.
- `US_Spirits_Structural_Decline_vs_Tobacco_Rev2.md`, 7,958 words.

Decide before ingesting whether the study guide belongs in the corpus
at all. It is reference material on how distillation columns behave,
not evidence of what Roger has done, and the retrieval scope does not
distinguish the two. A requirement asking for distillation process
knowledge would match it and the judge would read it as Roger's
experience, which is the failure mode the grounded-résumé rule exists
to prevent.

## 7. Documentation

**The migration replay check was reading the wrong range. Fixed
2026-09-29.** CI extracts a migration's Up block with
`sed -n '/-- +goose Up/,/-- +goose StatementEnd/p'`, which assumes
every migration wraps its Up in a StatementBegin/End pair. goose does
not require that. On a file without one the range ran to end of file
and swept the Down block in with the Up, so the replay created a table
and then dropped it, and `DROP TABLE IF EXISTS` said nothing.

00037 was the only such file out of forty. It stayed silent for three
migrations and surfaced on 00040, which needed the table 00037 was
supposed to have left behind. The check exists precisely to catch a
migration that is wrong in the order goose runs it, and it was itself
wrong in a way that hid one.

The range now ends at the Down marker, and 00037 carries the
annotations the other thirty-nine have.

**Docs sweep, 2026-09-29.** `docs/FSD.md` to 0.3.9, `SERVICES.md`,
`README.md` and ADR 0004 reconciled to the system as shipped through
PR 172, sixty merges after the previous sync.

- ~~Five "(unverified)" markers in `docs/FSD.md`.~~ **All resolved
  against the code.** Three were overstatements rather than
  confirmations, and the requirement rows now say so: contact Reopen
  and Delete do not exist (only `ListContactMessages` and
  `ResolveContactMessage`), `TestRetrieval` has no UI, and neither
  Radix nor MDX is a dependency. Two of the four whitelist templates
  (auto-approved, digest) were never built.
- ~~`SERVICES.md` "last verified" date after each infra change.~~ Now
  2026-09-29 against build `7bccfa60532f`, and the migration table runs
  to 00036.

**Still open:**

- ~~Add the event stream and the privacy commitments to the FSD (a
  FR-DATA section) and the privacy page to the route table.~~
  **DONE 2026-09-29**, §5.12, FR-DATA-01..08: one append-only stream
  across the anonymous and member boundary, identity attached by the
  api and never sent by the browser, no address and no user agent
  stored, query strings stripped but for `utm_*`, identity expiring
  while counts survive, and a deleted user leaving an unattributable
  row. `/privacy` was already in the route table. FR-DATA-03 supersedes
  the hosted-analytics option FR-ANLT-01 left open, which is no longer
  the state of the system.
- ~~The FSD carries no section on the evaluation harness.~~
  **DONE 2026-09-29**, §5.13, FR-EVAL-01..07: the golden set and its
  one owner-supplied label, running the production pipeline rather than
  a copy, the three metrics read together and why margin is among them,
  the configuration a run records, the corpus manifest and its known
  limitation, the deploy hazard and what currently controls it, and the
  rationale check that reports without deciding.
- The sitemap was four admin routes behind: analytics, evals, gate and
  ops are now listed, and the §5.7 status line says twelve surfaces
  rather than nine.
- ~~`docs/decision-log.md`, `docs/cutover-local-to-prod.md` and
  `docs/jd-submitter-workflow.md` have not been re-read against the
  code.~~ **All four read through 2026-10-05**, `events/README.md`
  having been updated the same day with the decision test's events.
  "Not known to be wrong" turned out to be doing real work: five
  errors, and the one that matters is not a number.

  **`decision-log.md` claimed an instrument that does not exist.** It
  listed five review dimensions for `chat_answer` (`grounded`,
  `citations`, `voice`, `scope`, `length`) and justified them by citing
  FR-CHAT-03 grounding at 90 % and FR-CHAT-04 citation validity at
  95 %. `ReviewDimensions["chat_answer"]` holds two: `grounded` and
  `voice`. So citation validity has no instrument behind it at all, and
  the document asserted the measurement while the acceptance criterion
  sat unmeasurable. **Adding `citations`, `scope` and `length` is a
  one-line map change plus the admin form, and FR-CHAT-04 is ungradeable
  until it happens.** That is now the open item; the document no longer
  claims otherwise.

  It was also missing a whole kind, `jd_posting_check`, which has 115
  rows on production, and its row counts were stale (15 chat answers
  against 1,728 JD rows; actually 16 against 1,744).

  **`cutover-local-to-prod.md` named the right box and sized the wrong
  one.** The heading says CPX41 and the sizing paragraph underneath
  said "4 vCPU / 7.7 GB", which is the CPX31 replaced on 2026-09-25.
  Verified 8 vCPU and 15 GB on the box. Its capacity table also still
  said embeddings unload whenever the LLM runs
  (`OLLAMA_MAX_LOADED_MODELS=1`), which stopped being true when that
  went to 2 on 2026-10-01.

  **`jd-submitter-workflow.md` was the healthiest of the three.** The
  polling cadence, the one-hour budget, `FailStrandedRuns` and the
  fit-band defaults all matched the code exactly. One gap: production's
  `possible` and `weak` bands have been edited to 0.6 and 0.4 against
  documented defaults of 0.55 and 0.35, so a reader comparing a live
  score against the page would misread two bands out of four.

- **Docs sweep, 2026-10-05.** The 2026-10-02 sweep predated the
  decision test by a day, and the whole subsystem was missing from
  every hand-maintained document while being the only work happening.
  Corrected: `FSD.md` to 0.4.1 with a new §5.14 (FR-DT-01..20), the
  three services absent from §8.5 (`DecisionTestService`,
  `MeetingService`, `EventService`, two of which had shipped weeks
  earlier), the method count from "90 across 11 services" to 138 across
  14 counted from the descriptors, the admin surface count from twelve
  to fifteen in two places, and the four decision-test routes in §7.1.
  `SERVICES.md` gained migrations 00037 to 00055, nineteen of them, and
  its version line moved from 22 to 55. `in-flight.md` was three days
  and seven migrations behind. `README.md` had no mention of the test
  at all.

  **What this says about the method rather than the content.** Every
  one of those was a hand-maintained copy of something the code already
  knows. The generated reference, `docs/api/README.md`, was correct
  throughout, because `make docs-api` regenerates it and CI fails on
  drift. The hand-written tables are now marked as summaries that will
  lag, which is honest, but the real answer is to generate more of
  them: a migration table, a service table and a route table are all
  derivable, and a derived table cannot be six weeks stale.
- A convention for keeping a Dockerfile's base image and the workflow
  `env:` that tests it in step. Bumping python to 3.14 and go to 1.27
  left CI checking 3.12 and 1.26 until someone noticed by hand.

## Standing rules that shape all of the above

- No server spend beyond the CPX41; fit the workload to the box.
- **Never deploy while the site has traffic or a decision test is in
  flight.** A rollout recreates the containers and ends any run in
  progress, and there is no resume. `deploy/rollout.sh` checks and
  refuses; `--force` is for an outage only.
- Document every experiment and decision in the same PR
  (`docs/llm-tuning-log.md` for the reviewer, `docs/events/README.md`
  for events, `docs/decision-log.md` for the human-in-the-loop labels).
- No em dashes in user-visible text. Commits authored by Claude so
  Roger can approve his own PRs. `docs/personal` stays gitignored.
