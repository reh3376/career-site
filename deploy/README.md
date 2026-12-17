# Deploy

career-site deploys as a single-host Docker Compose stack behind Caddy (auto-TLS via Let's Encrypt). Target host today: one Hetzner Cloud CPX41 (8 vCPU / 16 GB) in Ashburn, VA, at `5.161.62.205`, deploy dir `/opt/career-site`. That box is the ceiling: there is no budget for a bigger one, so the workload (embeddings and the LLM included) is sized to fit it. Everything the deploy needs lives in this directory:

```
deploy/
├── README.md                    you are here
├── caddy/
│   ├── Caddyfile                dev (HTTP :80)
│   └── Caddyfile.prod           prod (auto-TLS on ${SITE_DOMAIN}, security headers)
├── postgres/init/               first-boot SQL (pgvector extension)
├── setup-server.sh              one-shot server provisioning
├── corpus-sync.sh               rsync the private corpus to the box (`make sync-corpus`)
├── corpus-manifest.example.txt  shape of the gitignored docs/personal/corpus-manifest.txt
├── private-pages.sh             a static page behind one username and password (see "Private pages")
├── private-pages/login.html     the sign-in box every private page shows until signed in
└── live-check.sh                functional check of a running deployment
```

## Docker publishes past UFW, so DOCKER-USER filters it

UFW on this box is correct and insufficient. Default deny inbound,
allowing only 22, 80 and 443 — but Docker inserts its own rules ahead
of UFW's chain for everything it publishes, so a published container
port is reachable from the internet whatever UFW reports.

Raised by a reviewer on 2026-10-08, and demonstrated rather than
argued. A throwaway container published on 9999 was served to the open
internet with UFW active and saying nothing:

```
with DOCKER-USER filtered :  curl http://<host>:9999  ->  no response
with the chain flushed    :  curl http://<host>:9999  ->  200
https throughout          :  200
```

`deploy/docker-user-firewall.sh` fills the chain: anything arriving on
the public interface towards a container is dropped except 80 and 443.
It is installed by `setup-server.sh` as a systemd unit ordered after
`docker.service`, because iptables rules do not survive a reboot and
Docker rebuilds its own chains on restart. Applied to both iptables and
ip6tables: the site has an AAAA record, so a v4-only rule would be a
half measure that reads as protection.

Nothing was exposed before this. Only Caddy publishes a port, and every
other service uses `ports: !override []` in the prod compose file. But
that was an argument from "we did not publish anything" rather than a
control, and it would have stopped being true the first time somebody
added a `ports:` line to debug something.

DOCKER-USER is traversed for forwarded packets only, so these rules
cannot affect SSH, which arrives on INPUT. You cannot lock yourself out
with this script.

## Checking auth after a deploy

Two scripts exist for this and neither is run by `rollout.sh`, because
both are slower than a deploy gate should be.

`deploy/auth-enforce-checks.sh` is the S4 exit criteria from
`docs/sprint-auth-interceptor.md`, executable. It confirms from the boot
log that the interceptor is installed, that the public surfaces stay
reachable, that an anonymous caller is refused on an admin and a member
procedure, and that an admin session still reaches the admin surface.
The admin half runs on the server over ssh so the password never leaves
`.env.prod`. It prints the two criteria it *cannot* establish — a member
session on an admin procedure, and `GetMe` on a non-active session —
rather than leaving them implied; both need an account that does not
exist and are covered by `TestEnforceModeDecisions`.

`deploy/exercise-admin.sh [passes]` calls every read-only admin and
member procedure. It was written to give the observe-mode comparison a
sample when the site had no traffic, and it is still the quickest way to
put real load across both auth gates after a change. Read-only by an
explicit allowlist, never a name pattern: a rule like "anything starting
with Get or List" would pick up a mutating procedure the day somebody
adds one, and this runs against production. One login covers the whole
run, because the login limiter counts successful logins and allows five
before refilling one every three minutes.

```
deploy/auth-enforce-checks.sh          # 14 checks, ~20s
deploy/exercise-admin.sh 20            # ~620 calls on one session
```

## Never deploy onto a live participant

`rollout.sh` recreates the api and web containers. Somebody part way
through the decision test loses the run, and there is no resume by
design, so the cost is fifteen unbroken minutes of a volunteer's
attention and one row out of a sample that currently has two
independent participants in it. Volunteers are the scarce resource on
this project. Server time is not, and neither is waiting an hour.

The script checks before it touches anything:

```
== checking the site is quiet
  decision tests in flight: 0
  events in the last 10 min: 7
  ok, quiet
```

It refuses if a non-synthetic run started in the last 25 minutes, or if
more than 20 events landed in the last 10. A session sitting at
`running` for hours is abandoned rather than active, which is why the
question is about recent starts and not about status alone. If the
database cannot be read the check fails closed, because "I could not
tell" and "nobody is there" are different answers.

`deploy/rollout.sh --force` skips it. That is for an outage, where
shipping the fix beats protecting a run, and for nothing else.

## Deploying one service

`deploy/rollout.sh --only web [sha]` deploys a single service and leaves
the others alone.

All three share `IMAGE_TAG`, so an ordinary rollout recreates the api
whatever changed, and the job runner keeps evaluations in memory: a
one-line front-end fix would otherwise wait five hours for a run to
finish. Use `--only web` for that case and the full rollout for
everything else.

It sets that service's own tag variable and leaves `IMAGE_TAG` alone,
so the file still names what the untouched services run. A full rollout
afterwards clears the override and puts the stack back on one tag.
`live-check.sh` reports all three, so a mixture is visible rather than
inferred.

## The v2c translator (/v2c)

The veterans' military-to-civilian translator is a separate app,
[reh3376/v2c-translator](https://github.com/reh3376/v2c-translator),
built and published to GHCR by that repository. It runs here as the
`v2c` service (prod overlay only) and caddy routes `/v2c` and `/v2c/*`
to it, with the site CSP scoped away from those paths so the
translator's own policy is the one the browser receives.

Its tag, `V2C_IMAGE_TAG`, moves independently of `IMAGE_TAG`.
`rollout.sh` never pulls it; `deploy/rollout-v2c.sh [sha]` does, and
recreates only the `v2c` container, so a translator release cannot
touch the api, an evaluation in flight or a decision-test run.
`deploy/rollout-v2c.sh --rollback` returns to the previous v2c tag.

First deploy, once:

1. Merge the career-site change (compose service, Caddyfile, this
   section) and run `deploy/rollout.sh` as usual. It pulls the checkout,
   restarts caddy because the Caddyfile changed, and `up -d` creates the
   `v2c` container on the `main` image.
2. Run `deploy/rollout-v2c.sh` to pin `V2C_IMAGE_TAG` to a sha and check
   `/v2c/api/healthz`, `/v2c/api/readyz` and that the page loads the
   Turnstile script.
3. Open https://rogerhenley.dev/v2c/ in a browser and confirm the
   robot-check box appears. Cloudflare's test keys used in the
   translator's CI draw no iframe, so this is the one thing only a live
   check proves.

Privacy model: uploads are read in a 256 MB tmpfs and deleted when the
report is written; the root filesystem is read-only; the container never
logs file names, contents or report data. See the "veterans' translator"
section of `/privacy`.

## Sequence

Do these in order. Each step is a hand-off between you and me.

### 1. Register the domain (you)

`rogerhenley.dev` — check availability + register at your registrar of choice (Cloudflare Registrar and Porkbun are both fine). Do **not** enable proxy / CDN yet — Caddy needs to see the ACME HTTP-01 challenge on port 80.

### 2. Provision the Hetzner server (you)

In the Hetzner Cloud console:

1. **Server**: Add server → Location: **Ashburn, VA (US East)** → Image: **Ubuntu 24.04** → Type: **CPX41** (8 vCPU / 16 GB). The site started on a CPX11, was rescaled to a CPX31 on 2026-09-21 when the LLM landed, and to a CPX41 on 2026-09-25 (Rescale → keep disk, needs a power-off in the console); a fresh install should go straight to the CPX41. Add a 2 GB swapfile as the OOM safety net.
2. **SSH key**: pick the ed25519 public key you added earlier (`macbook->macstudio-tb`).
3. **Networking**: IPv4 + IPv6 both on; firewall rules **inbound tcp/22, 80, 443** and nothing else.
4. **Backups**: enable (+$1/mo — worth it).
5. Create.

Note the public IPv4 address. Tell me it, plus the domain you registered.

### 3. Point DNS at the server (you)

At your registrar:
- `A     rogerhenley.dev.    → <server IP>    TTL 300`
- `AAAA  rogerhenley.dev.    → <server IPv6>  TTL 300` (optional but nice)

Wait ~5 minutes and confirm with `dig +short rogerhenley.dev`.

### 4. Bootstrap the server (I run — one command)

I SSH in as root (with your key), run `deploy/setup-server.sh`, which:
- Installs Docker + Docker Compose plugin
- Creates a non-root `career` user with sudo + docker access
- Clones `github.com/reh3376/career-site` into `/opt/career-site`
- Creates `/opt/career-site/.env.prod` with placeholder values
- Relies on Docker's `restart: unless-stopped` policy (and an enabled
  docker.service) to bring the whole stack back after a reboot; there is
  no separate systemd unit. Never `docker compose stop` before a planned
  reboot, or those containers stay down afterwards; a plain `poweroff`
  is the right move.

I do **not** paste secrets on the command line — you fill `.env.prod` in step 6.

### 5. Set up Resend (you)

1. Sign up at [resend.com](https://resend.com/) with your gmail. Free tier is 3k emails/month.
2. **Domains** → Add `rogerhenley.dev` → follow the DNS records they give (three CNAMEs for SPF/DKIM/DMARC). Add them at your registrar. Verify (~10 min).
3. **API Keys** → Create a key named `career-site-prod`, Full Access. Save it — you'll paste it in step 6.

### 6. Fill in `.env.prod` on the server (you)

SSH in:

```bash
ssh career@<server-ip>
cd /opt/career-site
sudo vi .env.prod
```

Fill in every blank in `.env.prod` per the template comments. Specifically:
- `POSTGRES_PASSWORD` — generate with `openssl rand -hex 24`
- `MINIO_ROOT_PASSWORD` — same
- `RESEND_API_KEY` — from Resend (starts `re_`)
- `MAIL_FROM` — `"career-site <noreply@rogerhenley.dev>"` (or however you want it to appear)
- `DECISION_TOKEN_SECRET` — generate with `openssl rand -hex 32`
- `ADMIN_USERNAME` — your own admin email (e.g. `rogerhenley345@gmail.com` or a dedicated `admin@rogerhenley.dev`)
- `CAREER_SITE_ADMIN_PW` — a strong password you'll remember (12+ chars)
- `DB_READONLY_PASSWORD`: `openssl rand -hex 24`, different from `POSTGRES_PASSWORD`; the api applies it to the `career_admin_readonly` role at boot
- `RESUME_PDF_OWNER_PASSWORD`: the fixed owner password that locks editing on generated résumé PDFs; empty skips PDF rendering
- `LINKEDIN_URL`, `GITHUB_URL`: outbound links, read at request time; empty hides the link
- `IMAGE_TAG`: the 12-char git SHA of a `main` build whose three images exist on GHCR; never `latest`
- The model settings for the box (these are what prod runs today):
  `SIDECAR_EMBED_PROVIDER=ollama`, `SIDECAR_LLM_PROVIDER=ollama`, `OLLAMA_LLM_URL=http://ollama:11434`, `OLLAMA_LLM_MODEL=qwen3:4b-q8_0`, `SIDECAR_LLM_NUM_CTX=8192`, `SIDECAR_LLM_TIMEOUT_SECONDS=3000`, `JD_PIPELINE_TIMEOUT_SECONDS=3600`, `JD_MATCH_THRESHOLD=0.70`, `OLLAMA_MEM_LIMIT=7g`, `OLLAMA_MAX_LOADED_MODELS=2`, `OLLAMA_FLASH_ATTENTION=1`, `OLLAMA_KV_CACHE_TYPE=q8_0`. The example file still carries the pre-cutover defaults for a few of these (timeouts, memory cap); the values above are the ones the box runs. See "Embeddings and the LLM" below.

### 7. First boot (I run)

```bash
cd /opt/career-site
docker compose --env-file .env.prod -f docker-compose.yml -f docker-compose.prod.yml pull
docker compose --env-file .env.prod -f docker-compose.yml -f docker-compose.prod.yml up -d
docker compose --env-file .env.prod -f docker-compose.yml -f docker-compose.prod.yml logs -f api
```

Compose only auto-loads `.env`; the extra `--env-file .env.prod` flag is
what tells it to read the prod overlay's variable references from your
prod secrets file. Alias it if you're going to run these a lot:

```bash
alias cs='docker compose --env-file .env.prod -f docker-compose.yml -f docker-compose.prod.yml'
# then just:  cs pull    cs up -d    cs logs -f api    cs down
```

Verify:
- `https://rogerhenley.dev/` → landing page
- `https://rogerhenley.dev/api/healthz` → `{"status":"ok"}`
- `https://rogerhenley.dev/api/readyz` → `{"status":"ok","checks":{"postgres":true,"sidecar":true}}`
- `https://rogerhenley.dev/login` → sign in as the admin you set

### 8. Verify Resend deliverability (you)

Register a fresh account from a mailbox that isn't in the whitelist. You should:
- Get the "Verify your email" mail in your real inbox (not spam).
- After verifying, receive nothing until you (as admin) approve.
- Sign in as admin, approve yourself (or approve via the email link that landed in `ADMIN_USERNAME`'s inbox).
- The applicant gets "Your access is approved" mail.

If any of those bounce or hit spam, Resend's dashboard flags why (usually a missing DNS record).

## Waiting for CI before a deploy

    deploy/ci-wait.sh               # newest ci run on the current branch
    deploy/ci-wait.sh main          # ... on a branch
    deploy/ci-wait.sh main 1234567  # ... a specific run

`rollout.sh` deploys an image tag, and that tag only exists once CI's
`images` job has pushed it. So the question "has CI finished" is a
precondition of every deploy, and the obvious way to ask it is wrong:

    until [ "$(gh run view "$R" --json status -q .status)" = completed ]; do sleep 30; done

On 2026-10-05 GitHub had an incident assigning hosted runners. A job sat
in `queued` for fifteen minutes having run no steps, so the run never
reached `completed` and a loop of that shape span indefinitely. The
symptom reads exactly like a hung test suite, and an hour went into
looking for a fault in this repository before anyone checked
githubstatus.com.

`ci-wait.sh` bounds the wait (25 minutes by default, `CI_WAIT_TIMEOUT`
to change it) and, on giving up, names the jobs still waiting and says
that a `queued` job cannot be caused by anything in the repository. Exit
codes separate the cases a caller needs to tell apart: `0` success, `1`
finished and not successful, `2` timed out with work still queued, `3`
no run found for the branch tip.

It also refuses to wait on a run whose head sha is not the branch tip.
`gh run list` served a stale page while this was being written and
returned a successful run from eighteen hours earlier; without the
check, a wait would have reported success for a commit CI had never
seen, which is a gate failing in the direction of proceeding.

**A `cancelled` run is not a test failure.** It means either a newer
commit superseded it, which is the concurrency group working as
intended, or a job was never given a runner. Check the head sha against
the tip before investigating anything else.

## Updating

`main` is protected (ruleset `protect-main`): changes land only through a PR with the api, web, sidecar, proto and gitleaks checks green; the auto-pr workflow opens the draft from `claude_dev*`, `feat/*` and `fix/*` branches and the owner merges. Every merge to `main` then builds and pushes images to `ghcr.io/reh3376/career-site-{api,sidecar,web}:{sha,latest}`. Before bumping, confirm the tag exists for **all three** images; prod compose has `build: !reset`, so a missing tag fails the `up` loudly instead of building on the box. To roll out a specific SHA:

```bash
cd /opt/career-site
deploy/live-check.sh https://rogerhenley.dev          # baseline, from your machine
git pull
sed -i "s/^IMAGE_TAG=.*/IMAGE_TAG=<12-char-sha>/" .env.prod
docker compose --env-file .env.prod -f docker-compose.yml -f docker-compose.prod.yml pull
docker compose --env-file .env.prod -f docker-compose.yml -f docker-compose.prod.yml up -d
deploy/live-check.sh https://rogerhenley.dev          # compare with the baseline
```

`git pull` matters: `apps/web/content` is bind-mounted into the api as the public corpus and the Caddyfile is read from the checkout. To roll back, re-run with the previous SHA. Postgres data volumes survive; migrations (goose) are additive and run on api boot. `deploy/live-check.sh`
prints the current version on every rollout, and
`select max(version_id) from goose_db_version` answers it directly. This
sentence used to name a specific migration number, which was 38 behind by
the time anyone read it, so it no longer names one. Pulling the sidecar image can take longer than the default compose timeout on a slow pull; if `pull` times out, run it again.

Every merge to `main` adds three images to the box, and they are never removed on their own. On 2026-09-22 that reached 159 stale deploy tags and 93 % disk, and one image layer failed to extract mid-deploy because of it. Finish each rollout by dropping the build cache (a pull-only box never reads it) and every career-site tag except the one running and the one before it, so a rollback is still a local `up`:

```bash
KEEP=" <current-sha> <previous-sha> latest "
for img in $(docker images --format '{{.Repository}}:{{.Tag}}' | grep '^ghcr.io/reh3376/career-site-'); do
  tag=${img##*:}
  case "$KEEP" in *" $tag "*) ;; *) docker rmi "$img" >/dev/null 2>&1 ;; esac
done
docker builder prune -af && docker image prune -f
df -h /
```

## Private corpus

The Ask Roger corpus has two mounts inside the api container:

| Mount | Host source | Visibility | How it gets there |
|---|---|---|---|
| `/corpus` | `/opt/career-site/apps/web/content` (repo checkout) | `public` | ships with every deploy |
| `/corpus-private` | `/opt/career-site-private/corpus` (outside the checkout) | `corpus_only` | `make sync-corpus` from the owner's machine |

`docs/personal` is gitignored and never reaches the server on its own. To feed
the private corpus, keep a manifest at `docs/personal/corpus-manifest.txt`
(gitignored; shape in `deploy/corpus-manifest.example.txt`) listing which
files or folders to sync and the `source_kind` each lands under, then:

```bash
make sync-corpus          # rsync .md/.txt sources to <host>:/opt/career-site-private/corpus/<kind>/
```

Then in the admin console: `/admin/corpus` → **Reindex private corpus**. The
reindex runs as a job with a progress readout; you can leave the page and
come back. Everything under the private mount is ingested as
`visibility=corpus_only`; front matter cannot loosen that, and corpus_only
text is never quoted on the site. The manifest kinds include `profile`, the
owner's career facts sheet that the JD judge reads first on every call. The
sync never deletes on the server.

## Private pages

A private page is a folder of static files that the site's web server
serves at an address of its own, to anyone who gives one username and
password. It is for something to hand to a few people: a briefing, a draft.
It has nothing to do with the site's accounts, its database or the api.

Nothing about a page is in this repository: not its address, not its files,
not its username. This repository holds the general part only, which is
`deploy/private-pages.sh`, the sign-in box, and two blocks in the
Caddyfiles. A page lives in the private repository, one folder each:

| In `docs/personal/private-pages/<name>/` | What it is |
|---|---|
| `site/` | The page's files, `index.html` first |
| `login.env` | `PAGE_USERNAME` and `PAGE_PASSWORD`. Never committed, never sent to the server |
| `page.caddy` | Built from the name and `login.env`. Holds a hash of the password. Never committed |

`<name>` is the address: the page answers at `/<name>/`.

```bash
deploy/private-pages.sh new <name> <folder>   # register a folder as a page
$EDITOR docs/personal/private-pages/<name>/login.env
deploy/private-pages.sh try <name>            # run it here, behind Caddyfile.prod, at http://localhost:8480/<name>/
deploy/private-pages.sh push <name>           # install it on the server
deploy/private-pages.sh remove <name>         # take it off the server
deploy/private-pages.sh selftest              # the checks below, on a made-up page
```

To change the username or password, edit `login.env` and `push` again. That
also signs out anyone who was signed in.

### How the check works

The web server makes the decision. The page's own script does not.

| Asked for | Answer |
|---|---|
| The sign-in call, with the right pair | A cookie, and nothing else |
| Any address under the page, with that cookie | The page's own files |
| Any address under the page, without it | The sign-in box, whatever was asked for |

So no file of a page is sent to someone who has not signed in. The box
sends what was typed to the web server, which compares it with the one
username and a bcrypt hash of the one password. A wrong pair is answered
401 with no cookie, and the box sends the visitor to the landing page.

The cookie is unreadable by a script, sent over https only, sent to that
page's address only, and gone when the browser closes. It is the same for
everyone who signs in, and each `push` makes a new one.

A page is sent with `X-Robots-Tag: noindex`, `Cache-Control: no-store`,
and a content policy of its own in place of the site's, because a
self-contained page carries its fonts and images inside its own files.

### Where it lives on the server

In the web server's data volume, `caddy_data`, under `/data/private-pages`:
`sites/<name>/` for the files, `caddy/<name>.caddy` for the snippet, and
`login.html`. Caddyfile.prod loads `caddy/*.caddy`, and on a server with no
page that pattern matches nothing.

`push` runs `selftest` first, then sends the page over ssh into the
running caddy container. There it checks that the web server would accept
its config with the new snippet, on a copy, before it changes anything.
Then it swaps the page in and reloads the web server without a restart. If
the reload fails it puts back what was there. A bad snippet left in place
would stop the whole site from starting the next time caddy restarts,
which is why it is checked first.

Nothing here needs a rollout once Caddyfile.prod loads private pages. The
volume is not in any backup, and does not need to be: the page is in the
private repository, and `push` puts it back.

### What `selftest` proves

It starts the real Caddyfile.prod in a throwaway container, with stand-ins
for the web app, the api and /v2c, and checks 43 things, among them:

- every file of the page is answered with the sign-in box until signed in,
  and byte for byte afterwards;
- a wrong pair, a missing pair, a wrong username with the right password
  and a cookie one character off are each refused, and none is answered
  with a cookie;
- the refusal carries no `WWW-Authenticate`, so the browser shows no
  prompt of its own;
- a 401 from the api keeps its own header and body, and every other
  address is answered with the site's own content policy, so the rest of
  the site is as it was;
- a page whose config the web server would refuse is not installed, and
  the web server still starts afterwards.

`push` checks the installed page from outside the same way, without the
pair. The pair is never sent from the owner's machine to the server: only
the owner signing in sends it.

### What it does not do

- It does not limit how often a pair can be tried. The address is not
  published and the password must be 12 characters or more, and that is
  the whole defence against guessing.
- It keeps no record of who signed in. There is one pair, shared by
  everyone who has it.
- It does not hide that an address exists: a private page answers with a
  sign-in box, where an address nobody has registered answers with the
  site's own 404.

## Embeddings and the LLM (Ollama)

The example env file ships with both providers on `stub`, which keeps every
interface exercised but produces meaningless vectors and refuses to assess
JDs (unless `LLM_ALLOW_STUB=1`, CI only). Prod has run real embeddings since
2026-09-21 and the real LLM since 2026-09-22, both on the box's own `ollama`
container, which pulls `nomic-embed-text` into a volume on first boot. The
LLM model is pulled by hand once:

```bash
cs exec ollama ollama pull qwen3:4b-q8_0     # cs = the compose alias from step 7
```

**Sizing on the CPX41.** `OLLAMA_MEM_LIMIT=7g` caps the container. The
value was chosen for the 8 GB CPX31 and deliberately left alone after
the 2026-09-25 rescale: Ollama holds 5.3 GB of its 7 GB, and the
roughly 8.9 GB now free is **reserved for Ask Roger** (owner,
2026-09-29), not spare capacity for the reviewer. Do not raise this
limit to give the JD pipeline a bigger model or a longer context; the
headroom is already spoken for. The
levers that make the 4b fit next to the embedder are
`OLLAMA_MAX_LOADED_MODELS=2` (raised from 1 on 2026-10-01; two resident models, so a chat question no longer evicts the embedder it just used. Previously the embedder reloaded in
seconds when needed), `OLLAMA_FLASH_ATTENTION=1` and
`OLLAMA_KV_CACHE_TYPE=q8_0`, with `SIDECAR_LLM_NUM_CTX=8192`. The first
attempt with both models resident and a full-precision KV cache OOM-killed
llama-server. Larger models are off the table: `qwen3:8b` OOM-killed the
box and `qwen3:14b` does not fit at all (the owner's decision is to stay on
the 4b rather than buy a bigger box). If a bigger model is ever wanted,
`OLLAMA_LLM_URL` can point the LLM at another Ollama host (a workstation
over a tailnet, or a hosted endpoint with `OLLAMA_API_KEY`) while
embeddings stay on the box.

**What to expect.** One JD pipeline runs at a time. Each requirement judge
call takes about 100 to 135 s and a résumé about 13 min, so a whole
submission is 15 to 30 min; `JD_PIPELINE_TIMEOUT_SECONDS=3600` and
`SIDECAR_LLM_TIMEOUT_SECONDS=3000` are sized for that. The submitter sees a
progress modal, and a failed assessment marks the row failed rather than
silently falling back to the retrieval score; **Re-score** on `/admin/jd`
runs it again.

**After a model or provider change.** Restart `ollama` and `sidecar`, then
`/admin/corpus` → **Embed sweep** (a job with progress; rerun until
`remaining` reads 0). The sweep re-embeds any chunk whose recorded embedder
differs from the live one, so nothing needs deleting. A new judge model also
needs recalibrating: the fit bands live in `app_settings` (edited on
`/admin/jd`; `JD_MATCH_THRESHOLD` only seeds them), and every calibration
run is recorded per model in
[`docs/llm-tuning-log.md`](../docs/llm-tuning-log.md). The original rollout
order is in [`docs/cutover-local-to-prod.md`](../docs/cutover-local-to-prod.md).

## Meeting scheduler: connecting Google Calendar

Booking is off until three variables are set and the owner presses
connect. Everything else about the scheduler works without them, and
every surface says "not switched on yet" rather than showing an empty
calendar that reads as "never free".

    GOOGLE_CLIENT_ID=...apps.googleusercontent.com
    GOOGLE_CLIENT_SECRET=...
    SECRETS_KEY=<openssl rand -base64 32>

Redirect URI registered with Google, character for character:
`https://rogerhenley.dev/admin/scheduler/callback`

**Full walkthrough: [`google-calendar-setup.md`](google-calendar-setup.md).**
Every click in the Google console, the `.env.prod` formatting rules that
have caught people out, how to verify without printing the secrets, and
six checks that prove it actually books rather than merely connects.

Two things from it worth knowing before you start. The consent screen
stays in **Testing**, which avoids Google's verification review but
expires refresh tokens after **seven days**; if booking stops about a
week after it starts, that is why, and Reconnect fixes it. And the
scopes are `calendar.events` plus `calendar.freebusy`, so the
application can manage its own events and see when you are busy, and
cannot read anything else on your calendar (FR-CNT-26).

## Backups (next)

Not in this deploy. Follow-ups:
- Nightly `pg_dump` to an off-site bucket (FSD §8.10).
- Object-storage snapshot for MinIO.
- Runbook for restore.

## Resizing the server

Everything that must survive is a Docker volume on the root disk:
`postgres_data`, `ollama_models`, `minio_data`, `caddy_data`,
`caddy_config`. Nothing else is stateful. A Hetzner rescale keeps the
disk and its volumes; the risk is not data loss, it is coming back up
in a state nobody checked.

**Decide the rescale type first, because one of them is one-way.**
Changing CPU and RAM only is reversible. Growing the disk is not: once
the disk is larger the server can never be scaled down again. At 69
percent of 38 GB, growing it is probably right, but it should be a
decision rather than a click.

**Do not stop the containers by hand.** They run `unless-stopped`,
which means "restart unless someone deliberately stopped you". A
`docker compose stop` or `down` before shutdown marks them stopped, and
they will not come back on boot. Shut the machine down and Docker
restarts them itself.

### Before

1. Check `/admin/ops`. If a job is running, wait. An evaluation is
   hours of work held only in the api process and a shutdown discards
   it, the same way a deploy does.
2. Take a fresh dump rather than trusting the nightly one:
   `sudo systemctl start career-backup.service`, then confirm a new
   file in `/opt/career-site-backups/`.
3. Pull it to the Mac with `deploy/backup/pull-backups.sh`, so a copy
   exists somewhere that is not the machine being altered.
4. Note the running tag from `/api/readyz`. That is what to roll back
   to if the new machine misbehaves.

### After

1. `df -h /` and confirm the filesystem actually grew. Hetzner images
   expand the partition on boot, but confirm rather than assume; a
   larger disk the filesystem has not claimed looks exactly like no
   resize at all.
2. `docker ps` and expect all seven containers. If any are missing,
   something stopped them deliberately at some point:
   `cd /opt/career-site && docker compose --env-file .env.prod -f
   docker-compose.yml -f docker-compose.prod.yml up -d`.
3. `curl -s https://rogerhenley.dev/api/readyz` and expect the same
   version as before, with postgres and sidecar both true.
4. Run `deploy/live-check.sh`. Twenty assertions, and it checks the
   things a restart breaks quietly.
5. Confirm the model is still resident: `docker exec career-site-ollama-1
   ollama list`. It lives in a volume and should be, but a missing model
   turns the first review into a multi-gigabyte download.
6. `systemctl list-timers | grep career` and confirm both backup timers
   are armed. A timer that did not come back is invisible until the day
   you need the dump it never took.

### What more resources do and do not buy

More CPU makes reviews faster, because prompt evaluation is the cost
and it runs at 12 to 13 tokens a second on the current box. More RAM
does not, by itself.

What RAM does buy is `OLLAMA_MAX_LOADED_MODELS=2`, so the embedding
model and the judge can be resident together. Today, at 1, embedding
evicts the judge and the next judge call pays a cold load. That is a
real win and it needs memory to be safe.

**Do not raise `OLLAMA_NUM_PARALLEL` above 1.** Parallel slots break
the prompt-prefix cache the judge depends on, and that cache is the
difference between 266 seconds and 128 for a single call. More
concurrency here would make every call slower.

Measure before changing either. The golden set is the instrument:
record the run time before the resize and after, on the same postings.

## Secrets rotation

- `DECISION_TOKEN_SECRET` — rotating invalidates every unclicked Accept/Decline email. Do it on suspected compromise; low-cost otherwise. It also keys the PM data API's page tokens (through a derived key, `docs/adr/0036-a-query-is-compiled-against-the-codebook.md`): a query that is part-way through its pages when the secret changes gets `400` on its next page and starts again, which is all a caller has to do. A second derived key names what a query read (`snapshotHash`, `docs/adr/0037-a-grouped-answer-says-nothing-about-a-small-group.md`): after a rotation the same state has a different name, which the same query started again takes in its stride.
- `POSTGRES_PASSWORD` — requires updating the `.env.prod` and restarting; migrations reconnect automatically.
- `RESEND_API_KEY` — rotate in Resend, update `.env.prod`, restart the api container.
- `CAREER_SITE_ADMIN_PW` — update `.env.prod` and restart; the API's admin-bootstrap re-hashes the password on next start.
- `DB_READONLY_PASSWORD`: update `.env.prod` and restart the api; it re-applies the role password at boot.
- `RESUME_PDF_OWNER_PASSWORD`: only PDFs rendered after the change use the new value; PDFs already stored on submission rows keep the password they were locked with.
