#!/usr/bin/env bash
# Live functional check of a running career-site deployment.
#
# Read-only except for one clearly-labelled JD submission when --submit
# is given. Prints a compact report; run it before a maintenance
# window and again after, then diff the two outputs.
#
# Usage:
#   deploy/live-check.sh [--submit] [https://rogerhenley.dev] [user@host]
#
# The public checks run from wherever the script is invoked. The admin
# checks run ON the server over ssh so the admin password never leaves
# /opt/career-site/.env.prod.
set -uo pipefail

SUBMIT=0
if [[ "${1:-}" == "--submit" ]]; then SUBMIT=1; shift; fi
# This script is run from the repo root by rollout.sh and by hand from
# anywhere, so the root is derived from the script rather than assumed.
REPO_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
BASE="${1:-https://rogerhenley.dev}"
HOST="${2:-career@5.161.62.205}"
pass=0; fail=0
ok()   { pass=$((pass+1)); printf '  ok    %s\n' "$1"; }
bad()  { fail=$((fail+1)); printf '  FAIL  %s\n' "$1"; }
check(){ if eval "$2"; then ok "$1"; else bad "$1"; fi; }

echo "== live check: $BASE  ($(date -u +%Y-%m-%dT%H:%M:%SZ)) =="

# The access policy, asserted from outside. It lives in
# apps/web/src/lib/public-routes.ts; if a route moves across the line
# there, it moves here too, and a mismatch means the site is not
# enforcing what we think it is.
echo "-- access policy (evidence is public, the reviewer is not)"
for path in / /login /contact /register /articles /gallery /privacy /terms; do
  code=$(curl -s -o /dev/null -w '%{http_code}' --max-time 20 "$BASE$path")
  check "GET $path (anonymous) -> $code" "[ '$code' = '200' ]"
done
for path in /jd-upload /home /settings /admin; do
  code=$(curl -s -o /dev/null -w '%{http_code}' --max-time 20 "$BASE$path")
  check "GET $path (anonymous) -> $code, redirected" "[ '$code' = '307' ] || [ '$code' = '302' ]"
done
# The v2c translator at /v2c is a separate container behind caddy. Its
# health, its readiness (CLI + O*NET index present), its hosted copy and
# its own CSP (which must allow Turnstile) are what a bad deploy breaks
# silently.
echo "-- v2c translator (/v2c)"
code=$(curl -s -o /dev/null -w '%{http_code}' --max-time 20 "$BASE/v2c/api/healthz")
check "GET /v2c/api/healthz -> $code" "[ '$code' = '200' ]"
code=$(curl -s -o /dev/null -w '%{http_code}' --max-time 20 "$BASE/v2c/api/readyz")
check "GET /v2c/api/readyz -> $code" "[ '$code' = '200' ]"
# -L on both: the translator answers /v2c/ with a 308 to /v2c, and the
# page and its policy are on the response after the redirect. Without
# it these two read an empty body and no header, and fail on a working
# deploy (the first rollout, 2026-11-27).
v2cpage=$(curl -sL --max-time 20 "$BASE/v2c/")
v2c_hosted=no; echo "$v2cpage" | grep -q 'sent over HTTPS to this server' && v2c_hosted=yes
check "/v2c/ shows the hosted privacy copy -> $v2c_hosted" "[ '$v2c_hosted' = yes ]"
v2ccsp=$(curl -sIL --max-time 20 "$BASE/v2c/" | grep -i '^content-security-policy' | tail -1 | tr -d '\r')
v2c_own=no
if echo "$v2ccsp" | grep -q 'challenges.cloudflare.com' && ! echo "$v2ccsp" | grep -q 'api.pwnedpasswords.com'; then v2c_own=yes; fi
check "/v2c/ carries the translator's own CSP, not the site's -> $v2c_own" "[ '$v2c_own' = yes ]"

# The PM workflow review and its data API (docs/pm-data-api.md). The
# survey is public; the data API answers a service token and nothing
# else, so from outside, with no token, the only right answer is the
# one refusal every unusable token gets. A 404 here means the service
# is not mounted, and a 200 means it is open.
#
# Two probes and no more. Each is a failed authentication, and an
# address is allowed ten of those in fifteen minutes before the api
# turns it away, valid token or not: probing all six methods on two
# deploys in a row would lock the owner's own address out.
#
# Two answers pass. The usual one is 401, the refusal every unusable
# token gets. The other is 429 from that same limit, which an address
# gets when it has already failed too often, for instance when this
# check is run several times in a row or after a test of bad tokens. It
# is the service-token check refusing one step earlier, so it proves the
# same thing, and failing a deploy on it would be failing it for having
# been checked twice.
echo "-- PM workflow review and its data API"
code=$(curl -s -o /dev/null -w '%{http_code}' --max-time 20 "$BASE/pm_workflow")
check "GET /pm_workflow (anonymous) -> $code" "[ '$code' = '200' ]"
code=$(curl -s -o /dev/null -w '%{http_code}' --max-time 20 "$BASE/admin/service-tokens")
check "GET /admin/service-tokens (anonymous) -> $code, redirected" "[ '$code' = '307' ] || [ '$code' = '302' ]"
for method in GetPmDataManifest ExportPmDataset; do
  out=$(curl -s -w '\n%{http_code}' --max-time 20 -X POST \
    -H 'Content-Type: application/json' -H 'Connect-Protocol-Version: 1' -d '{}' \
    "$BASE/api/career.v1.PmDataService/$method")
  code=$(printf '%s' "$out" | tail -n1)
  refused=no; how="not refused"
  if [ "$code" = 401 ] && printf '%s' "$out" | grep -q '"invalid service token"'; then
    refused=yes; how="refused as an invalid token"
  elif [ "$code" = 429 ] && printf '%s' "$out" | grep -q 'too many failed attempts from this address'; then
    refused=yes; how="refused, this address has failed too often"
  fi
  check "PmDataService/$method with no token -> $code, $how" "[ '$refused' = yes ]"
done

# The gallery serves a subset anonymously; if the filter broke, every
# photo would be public. Counting the rendered derivatives is the
# cheapest way to notice from outside.
shown=$(curl -s --max-time 20 "$BASE/gallery" | grep -o 'images/gallery/[a-z0-9-]*-1600' | sort -u | wc -l | tr -d ' ')
check "gallery shows the public subset to anonymous -> $shown photos" "[ '$shown' -gt 0 ] && [ '$shown' -le 8 ]"
# Crawlers are invited to the public surface and kept off the rest.
robots=$(curl -s --max-time 10 "$BASE/robots.txt")
# The Turnstile widget has to actually reach the page. The api refuses
# a registration, an anonymous contact, a decision-test start, or a
# challenged sign-in whose token is missing, so a site key that does not
# make it into the HTML does not degrade the site, it closes it.
#
# The site key is asserted on all four, because that is the failure that
# closes a surface: TURNSTILE_SITE_KEY not reaching the web container.
#
# The loader script is asserted on the three that render the widget in
# the first paint. /decision-test is a multi-step client flow and the
# widget lives on its last step, so the script is not in the initial
# HTML and looking for it there would fail forever for the wrong reason.
#
# Counted with grep -c against curl directly rather than stashed in a
# variable and interpolated into the check command: an HTML document
# contains apostrophes, and embedding one inside a single-quoted shell
# string broke four of these on the 2026-10-13 rollout. The pages were
# fine; the check was not.
for page in login register contact decision-test; do
  key=$(curl -s --max-time 20 "$BASE/$page" | grep -cE '0x[A-Za-z0-9_-]{10,}' || true)
  check "/$page carries a Turnstile site key -> ${key:-0}" "[ \"${key:-0}\" -gt 0 ]"
done
for page in login register contact; do
  js=$(curl -s --max-time 20 "$BASE/$page" | grep -c 'challenges.cloudflare.com/turnstile' || true)
  check "/$page loads the Turnstile script -> ${js:-0}" "[ \"${js:-0}\" -gt 0 ]"
done

# Outbound links, against the real internet, from the one script that
# already depends on it. scripts/check_links.py holds the deterministic
# half (does the route exist, is rel/noopener present) and deliberately
# does not do this: a CI job that fails because GitHub rate-limited a
# runner is a job people learn to re-run until it passes.
#
# Here a failure is actionable and nothing is blocked by it being slow.
# Checked with a real user agent because GitHub answers 403 to an
# unadorned curl, which would be a false alarm every time.
for url in $(grep -rhoE 'href="https?://[^"]+"' "$REPO_DIR"/apps/web/src --include='*.tsx' 2>/dev/null | sed 's/href="//; s/"$//' | sort -u); do
  code=$(curl -s -o /dev/null -w '%{http_code}' -L --max-time 20 \
    -A 'Mozilla/5.0 (compatible; career-site-linkcheck/1.0)' "$url" || echo 000)
  check "outbound $url -> ${code:-000}" "[ \"${code:-000}\" -lt 400 ]"
done

# Does the live site work for a visitor with JavaScript off? FR-PUB-05.
#
# scripts/check_nojs.py holds the assertions and CI runs it against its
# own build. Running the same script here is what proves it for real
# visitors rather than for a build artifact: production serves through
# Caddy, from an image, with the real cookie behaviour, and a build that
# passed in CI can still be the wrong build to be deployed.
if [ -x "$(command -v python3)" ]; then
  nojs=$(python3 "$REPO_DIR/scripts/check_nojs.py" "$BASE" 2>&1 || true)
  nojs_problems=$(printf '%s' "$nojs" | sed -n 's/.*, \([0-9][0-9]*\) problems$/\1/p' | tail -1)
  check "landing and legal pages work without javascript -> ${nojs_problems:-?} problems" \
    "[ \"${nojs_problems:-1}\" = '0' ]"
  [ "${nojs_problems:-1}" = "0" ] || printf '%s\n' "$nojs" | sed 's/^/      /'
fi

check "robots allows /articles" "echo '$robots' | grep -q 'Allow: /articles'"
check "robots disallows /jd-upload" "echo '$robots' | grep -q 'Disallow: /jd-upload'"
smap=$(curl -s -o /dev/null -w '%{http_code}' --max-time 10 "$BASE/sitemap.xml")
check "sitemap.xml -> $smap" "[ '$smap' = '200' ]"
hz=$(curl -s --max-time 10 "$BASE/api/healthz"); check "healthz: $hz" "echo '$hz' | grep -q '\"ok\"'"
rz=$(curl -s --max-time 10 "$BASE/api/readyz");  check "readyz: $rz"   "echo '$rz' | grep -q '\"postgres\":true' && echo '$rz' | grep -q '\"sidecar\":true'"
code=$(curl -s -o /dev/null -w '%{http_code}' --max-time 10 "$BASE/api/jd/resume/1.pdf"); check "pdf route refuses without a session -> $code" "[ '$code' = '401' ] || [ '$code' = '403' ] || [ '$code' = '404' ]"
code=$(curl -s -o /dev/null -w '%{http_code}' --max-time 10 -H 'Content-Type: application/json' -H 'Connect-Protocol-Version: 1' -X POST "$BASE/api/career.v1.JdService/SubmitJd" -d '{"jdText":"anonymous probe"}')
check "SubmitJd refuses anonymous callers -> $code" "[ '$code' = '401' ] || [ '$code' = '403' ]"

# The JD submission itself is a member action, so it runs on the server
# with the admin session (below), where the password already lives.
echo "-- server side (over ssh)"
REMOTE_OUT=$(mktemp)
ssh -o StrictHostKeyChecking=no -o ConnectTimeout=15 "$HOST" "BASE='$BASE' SUBMIT='$SUBMIT' bash -s" <<'REMOTE' | tee "$REMOTE_OUT"
cd /opt/career-site || exit 1
# Admin RPCs go through the public HTTPS origin: Caddy redirects plain
# http://localhost to HTTPS, and the api port is not published.
# stdin is this script; `compose exec -T` would consume it, hence </dev/null.
cs() { docker compose --env-file .env.prod -f docker-compose.yml -f docker-compose.prod.yml "$@" </dev/null; }
# What each service is actually running, not what IMAGE_TAG says. They
# can legitimately differ after a `rollout.sh --only`, and a check that
# reports one number for three services would hide exactly the state it
# exists to describe.
echo "  images running: $(docker ps --format '{{.Names}} {{.Image}}' | awk '/career-site-(api|web|sidecar)-1/ {split($2,a,":"); sub(/career-site-/,"",$1); sub(/-1$/,"",$1); printf "%s=%s ", $1, a[2]}')"
echo "  image tag: $(grep ^IMAGE_TAG .env.prod | cut -d= -f2)  embed=$(grep ^SIDECAR_EMBED_PROVIDER .env.prod | cut -d= -f2)  llm=$(grep ^SIDECAR_LLM_PROVIDER .env.prod | cut -d= -f2)  pdf_pw_set=$([ -n "$(grep ^RESUME_PDF_OWNER_PASSWORD .env.prod | cut -d= -f2)" ] && echo yes || echo no)"
echo "  containers:"; cs ps --format '    {{.Name}} {{.Status}}'
echo "  migration: $(cs exec -T postgres psql -U career -d career -At -c 'select max(version_id) from goose_db_version' 2>/dev/null)"
echo "  corpus: $(cs exec -T postgres psql -U career -d career -At -c "select count(*)||' docs, '||(select count(*) from corpus_chunks)||' chunks, '||(select count(*) from corpus_chunks where embedding is not null)||' embedded, '||coalesce((select string_agg(distinct coalesce(embedder_model,'none'),'+') from corpus_chunks),'-') from corpus_documents" 2>/dev/null)"
echo "  users: $(cs exec -T postgres psql -U career -d career -At -c "select count(*)||' total, '||count(*) filter (where status='active')||' active' from users" 2>/dev/null)"
echo "  jd: $(cs exec -T postgres psql -U career -d career -At -c "select count(*)||' submissions, last status '||coalesce((select status from jd_submissions order by id desc limit 1),'-') from jd_submissions" 2>/dev/null)"
echo "  deliveries: $(cs exec -T postgres psql -U career -d career -At -c "select count(*)||' total, '||count(*) filter (where error is not null)||' failed' from notification_deliveries" 2>/dev/null)"

# Every assistant answer should have a decision_log row. That row is the
# adapter's training label, and losing one is silent by design: the
# insert is best-effort so a failure cannot cost the member their
# answer.
#
# It has happened. On 2026-10-01 a run_id I added to chat answers was a
# foreign key to jd_runs, matched no row, and failed both the decision
# and usage inserts; the failure surfaced as a log line nobody was
# reading, and four answers were served unlogged over eleven hours
# before anyone noticed by eye (0e03dff). The fix raised those logs from
# WARN to ERROR, which helps only if somebody is watching the log.
#
# This is the same question asked where it gets answered every rollout.
#
# Scoped to answers served after that fix landed (0e03dff, 2026-10-01
# 12:51:34 UTC). The four answers lost before it cannot be recovered,
# and a check that fails every run for a reason nobody can fix is a
# check people learn to skip. The cutoff is a date rather than a rolling
# window for the same reason: a window would start passing on its own in
# a few weeks, which looks like the problem went away.
unlogged=$(cs exec -T postgres psql -U career -d career -At -c "select count(*) from chat_messages m left join decision_log d on d.ref_kind='chat_message' and d.ref_id=m.id where m.role='assistant' and d.id is null and m.created_at > timestamptz '2026-10-01 12:52:00+00'" 2>/dev/null)
echo "RESULT_UNLOGGED: ${unlogged:-?}"
U=$(grep ^ADMIN_USERNAME .env.prod | cut -d= -f2); P=$(grep ^CAREER_SITE_ADMIN_PW .env.prod | cut -d= -f2)
CJ=$(mktemp)
code=$(curl -s -o /dev/null -w '%{http_code}' -c "$CJ" -H 'Content-Type: application/json' -H 'Connect-Protocol-Version: 1' -X POST "$BASE/api/career.v1.AuthService/Login" -d "$(python3 -c "import json;print(json.dumps({'email':'$U','password':'$P'}))")")
echo "  admin login: http $code"
for rpc in ListMembers ListCorpusDocuments ListJdSubmissions ListMemberActivity; do
  c=$(curl -s -o /dev/null -w '%{http_code}' -b "$CJ" -H 'Content-Type: application/json' -H 'Connect-Protocol-Version: 1' -X POST "$BASE/api/career.v1.AdminService/$rpc" -d '{}')
  echo "  admin $rpc: http $c"
done
if [ "$SUBMIT" = 1 ]; then
  echo "  -- JD submission (labelled LIVE TEST, as the admin member)"
  body='{"jdText":"LIVE TEST submission from deploy/live-check.sh. Principal Controls and Industrial AI Engineer for a distilled spirits producer: Rockwell ControlLogix and Ignition standards, OT network design, historian and MQTT Unified Namespace, hub-and-spoke data platform, model predictive control of the still, delivery pipelines with release gates, post-mortems, multi-year digital strategy. 15+ years process manufacturing automation.","source":"JD_SOURCE_PASTE","roleHint":"LIVE TEST","employerHint":"live-check"}'
  resp=$(curl -s --max-time 20 -b "$CJ" -H 'Content-Type: application/json' -H 'Connect-Protocol-Version: 1' -X POST "$BASE/api/career.v1.JdService/SubmitJd" -d "$body")
  id=$(echo "$resp" | python3 -c 'import json,sys; print(json.load(sys.stdin).get("submissionId",""))' 2>/dev/null)
  tok=$(echo "$resp" | python3 -c 'import json,sys; print(json.load(sys.stdin).get("resultToken",""))' 2>/dev/null)
  echo "  SubmitJd: id=${id:-none} token=${tok:0:6}..."
  # The LLM pipeline on the CPX31 CPU is one call per requirement plus
  # the résumé: allow up to 25 minutes before calling it stuck.
  status=""; t0=$(date +%s)
  for _ in $(seq 1 100); do
    sleep 15
    status=$(curl -s --max-time 10 -b "$CJ" -H 'Content-Type: application/json' -H 'Connect-Protocol-Version: 1' -X POST "$BASE/api/career.v1.JdService/GetJdResult" -d "{\"submissionId\":\"$id\",\"resultToken\":\"$tok\"}" | python3 -c 'import json,sys; d=json.load(sys.stdin); print(d.get("status",""), round(d.get("matchScore",0) or 0,3), "pdf" if d.get("generatedResumeUrl") else "no-pdf")' 2>/dev/null)
    case "$status" in JD_STATUS_RECEIVED*|JD_STATUS_SCORING*|JD_STATUS_GENERATING*|"") continue;; *) break;; esac
  done
  echo "  GetJdResult after $(( $(date +%s) - t0 )) s: ${status:-no answer}"
  echo "  llm calls for this JD:"
  cs exec -T postgres psql -U career -d career -At -c "select '    '||prompt_id||' ok='||ok||' prompt='||prompt_tokens||' out='||completion_tokens||' '||(latency_ms/1000)||'s '||coalesce(left(error,60),'') from llm_usage where ref_id=${id:-0} order by id" 2>/dev/null
  echo "  RESULT_JD: ${status:-none}"
fi
rm -f "$CJ"
echo "  host: $(free -m | awk '/Mem/{print $2" MB ram, "$7" MB avail"}'), swap $(free -m | awk '/Swap/{print $2}') MB, disk $(df -h / | awk 'NR==2{print $4" free"}'), up $(uptime -p)"
echo "  restart policy: $(docker inspect $(docker ps -q) --format '{{.HostConfig.RestartPolicy.Name}}' | sort -u | tr '\n' ' ')docker.service=$(systemctl is-enabled docker)"
REMOTE

if [[ $SUBMIT = 1 ]]; then
  jd=$(grep -o 'RESULT_JD: .*' "$REMOTE_OUT" | cut -d' ' -f2-)
  check "JD pipeline finished: ${jd:-no result}" "echo '$jd' | grep -qE 'READY|BELOW_THRESHOLD'"
fi

# The count comes from the remote block because it needs psql; the
# judgement is made here because `check` is a local function. Calling it
# inside the heredoc is what produced "check: command not found" on the
# 2026-10-13 rollout, which failed the live check without saying
# anything useful about the thing it was meant to measure.
unlogged=$(grep -o 'RESULT_UNLOGGED: .*' "$REMOTE_OUT" | cut -d' ' -f2-)
check "every recent assistant answer has a decision row -> ${unlogged:-?} unlogged" \
  "[ \"${unlogged:-1}\" = '0' ]"
rm -f "$REMOTE_OUT"

echo "== result: $pass ok, $fail failed =="
[ "$fail" = 0 ]
