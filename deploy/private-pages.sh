#!/usr/bin/env bash
# Private pages: a folder of static files, served by the site's web server
# at an address of its own, to anyone who gives one username and password.
#
#   deploy/private-pages.sh new <name> <folder>   register a folder as a page
#   deploy/private-pages.sh try <name>            run it on this machine, behind
#                                                 the production web server config
#   deploy/private-pages.sh try-stop              stop that
#   deploy/private-pages.sh push <name>           install it on the server
#   deploy/private-pages.sh remove <name>         take it off the server
#   deploy/private-pages.sh selftest              prove the mechanism on a made-up page
#
# <name> is the page's address: the page answers at /<name>/.
#
# Nothing about a page is in this repository: not its address, not its
# files, not its username. This script and the sign-in box are the general
# part. A page itself lives in the private repository, one folder each:
#
#   docs/personal/private-pages/<name>/site/       the files, index.html first
#   docs/personal/private-pages/<name>/login.env   PAGE_USERNAME and PAGE_PASSWORD
#   docs/personal/private-pages/<name>/page.caddy  built from those two; holds a
#                                                  hash of the password, never it
#
# login.env stays on this machine. It is never sent to the server and never
# committed: the server is sent the hash. Change the pair by editing the file
# and running `push` again, which also signs out anyone who was signed in.
#
# How the check works, and why it is the web server's and not the page's, is
# in deploy/README.md under "Private pages".
set -euo pipefail

SERVER=${SERVER:-career@5.161.62.205}
REMOTE=${REMOTE:-/opt/career-site}
SITE=${SITE:-https://rogerhenley.dev}
REPO_DIR=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)
PAGES=${PRIVATE_PAGES_DIR:-$REPO_DIR/docs/personal/private-pages}
IMAGE=${CADDY_IMAGE:-caddy:2-alpine}
CS='docker compose --env-file .env.prod -f docker-compose.yml -f docker-compose.prod.yml'

# The local copy: the production Caddyfile, unchanged, on a port of its own.
TRY=${TRY_NAME:-career-private-pages-try}
TRY_PORT=${TRY_PORT:-8480}

# A page on the internet is not opened by a password shorter than this.
MIN_PASSWORD=12
# What the sign-in box page carries, so a test can tell it from a page's own files.
MARK='data-private-page="sign-in"'

say() { printf '\n\033[1m== %s\033[0m\n' "$*"; }
die() { printf '\nFAILED: %s\n' "$*" >&2; exit 1; }

check_name() {
  case "${1:-}" in
    ''|-*|*[!a-z0-9-]*) die "a page's name is its address: lower-case letters, digits and hyphens only" ;;
  esac
  [ "${#1}" -ge 3 ] && [ "${#1}" -le 63 ] || die "a page's name is 3 to 63 characters"
  # The site's own addresses. A page cannot take one of them over.
  case "$1" in
    api|v2c|_next|static|admin|login|register|account|assets|favicon|robots|sitemap)
      die "'$1' is an address the site already uses" ;;
  esac
}

# The value of one KEY=value line: everything after the first "=", as it is
# typed. No quotes are needed and none are removed. The file is read as text
# and never run, so a "$" or a space in a password is only that.
login_value() {
  sed -n "s/^$1=//p" "$2" | head -1 | tr -d '\r'
}

read_login() {
  local file="$PAGES/$1/login.env"
  [ -f "$file" ] || die "no $file: run 'deploy/private-pages.sh new $1 <folder>' first"
  USERNAME=$(login_value PAGE_USERNAME "$file")
  PASSWORD=$(login_value PAGE_PASSWORD "$file")
  [ -n "$USERNAME" ] || die "PAGE_USERNAME is empty in $file"
  [ -n "$PASSWORD" ] || die "PAGE_PASSWORD is empty in $file"
  # The username goes into the web server's config and into a Basic header,
  # where a colon ends it. The password is hashed first, so it may be anything.
  case "$USERNAME" in
    *[!A-Za-z0-9._@-]*) die "PAGE_USERNAME may hold letters, digits and . _ @ - only" ;;
  esac
  [ "${#USERNAME}" -le 64 ] || die "PAGE_USERNAME is longer than 64 characters"
}

# A weak pair is fine on this machine and refused for the server.
strong_enough() {
  [ "${#PASSWORD}" -ge "$MIN_PASSWORD" ] && [ "$PASSWORD" != "$USERNAME" ]
}

cmd_new() {
  local name=$1 from=${2:-}
  check_name "$name"
  [ -n "$from" ] && [ -f "$from/index.html" ] || die "give the folder that holds the page's index.html"
  local dir="$PAGES/$name"
  [ -e "$dir/site" ] && die "$dir/site exists already: replace its files there, or remove it first"
  mkdir -p "$dir"
  cp -R "$from" "$dir/site"
  find "$dir/site" \( -name '.DS_Store' -o -name '._*' \) -delete
  if [ ! -f "$dir/login.env" ]; then
    ( umask 077
      cat > "$dir/login.env" <<'EOF'
# The one username and password that open this page.
#
# Type each value after the "=", exactly as it should be typed in the sign-in
# box. No quotes. Everything to the end of the line is the value.
#
# The username may hold letters, digits and . _ @ - only.
# The password must be 12 characters or more to go on the server.
#
# This file stays on this machine. It is not committed and not sent anywhere:
# the server gets a hash of the password. After changing it, run
#   deploy/private-pages.sh push <name>
PAGE_USERNAME=
PAGE_PASSWORD=
EOF
    )
  fi
  say "registered"
  echo "  files     $dir/site"
  echo "  the pair  $dir/login.env"
}

# Builds page.caddy from the page's name and its login.env. The password
# reaches the hashing program on its standard input, so it is never an
# argument that another program on this machine could list.
build() {
  local name=$1 dir="$PAGES/$1"
  check_name "$name"
  [ -f "$dir/site/index.html" ] || die "no $dir/site/index.html"
  read_login "$name"

  local hash token id
  hash=$(printf '%s\n' "$PASSWORD" | docker run --rm -i "$IMAGE" caddy hash-password --algorithm bcrypt --bcrypt-cost 12) \
    || die "the web server image could not hash the password"
  case "$hash" in
    '$2'*) ;;
    *) die "the web server image did not return a bcrypt hash" ;;
  esac
  # A new token on every build: installing a page again signs everyone out.
  token=$(openssl rand -hex 32)
  id=$(printf '%s' "$name" | tr '-' '_')

  ( umask 077
    # The hash holds "$" and "/", so the template is filled in with "|" as
    # the separator. Nothing substituted holds "|", "&" or "\".
    sed -e "s|@@NAME@@|$name|g" -e "s|@@ID@@|$id|g" -e "s|@@USER@@|$USERNAME|g" \
        -e "s|@@HASH@@|$hash|g" -e "s|@@TOKEN@@|$token|g" > "$dir/page.caddy" <<'EOF'
# Built by deploy/private-pages.sh. Do not edit: change login.env and build again.
#
# The one page at /@@NAME@@/. Three answers, and the web server chooses:
#
#   the sign-in call, with the right pair    a cookie, and nothing else
#   any address here, with that cookie       the page's own files
#   any address here, without it             the sign-in box, whatever was asked for
#
# So no file of the page is ever sent to someone who has not signed in.
@pp_@@ID@@ path /@@NAME@@ /@@NAME@@/*
handle @pp_@@ID@@ {
	header {
		# Out of search engines, and never kept by a browser or anything
		# between: the same address answers differently once signed in.
		X-Robots-Tag "noindex, nofollow, noarchive"
		Cache-Control "no-store"
		Vary "Cookie"
		# The page's own policy, in place of the site's: everything from
		# this origin, plus fonts and images carried inside its own files.
		Content-Security-Policy "default-src 'self'; script-src 'self' 'unsafe-inline'; style-src 'self' 'unsafe-inline'; font-src 'self' data:; img-src 'self' data: blob:; worker-src 'self' blob:; connect-src 'self'; frame-ancestors 'none'; base-uri 'self'; form-action 'self'"
	}

	@pp_@@ID@@_bare path /@@NAME@@
	redir @pp_@@ID@@_bare /@@NAME@@/ 308

	# The sign-in call. `route` keeps these in the order written, so the
	# cookie is set only after the pair has been checked. Written the other
	# way round, a wrong pair would be answered with the cookie.
	@pp_@@ID@@_enter path /@@NAME@@/_enter
	handle @pp_@@ID@@_enter {
		route {
			basic_auth {
				@@USER@@ @@HASH@@
			}
			header Set-Cookie "pp_@@ID@@=@@TOKEN@@; Path=/@@NAME@@; HttpOnly; Secure; SameSite=Lax"
			respond 204
		}
	}

	@pp_@@ID@@_in header_regexp Cookie "(^|; *)pp_@@ID@@=@@TOKEN@@(;|$)"
	handle @pp_@@ID@@_in {
		root * /data/private-pages/sites/@@NAME@@
		uri strip_prefix /@@NAME@@
		file_server
	}

	handle {
		root * /data/private-pages
		rewrite * /login.html
		file_server
	}
}
EOF
  )
  grep -q '@@' "$dir/page.caddy" && die "page.caddy was not filled in"
  return 0
}

# What runs inside the web server's container. It checks the web server
# would accept the page before it changes anything, and puts back what was
# there if the reload fails: a bad snippet left in place would stop the
# whole site from starting the next time the web server restarts.
installer() {
  cat <<'EOF'
#!/bin/sh
set -eu
action=$1
name=$2
base=/data/private-pages
in=$base/incoming
conf=/etc/caddy/Caddyfile

if ! grep -q "$base/caddy/" "$conf"; then
  echo "this web server's config does not load private pages yet: merge and roll out first" >&2
  rm -rf "$in"
  exit 3
fi
mkdir -p "$base/caddy" "$base/sites"

# Would the web server accept its config with the snippets in folder $1?
accepts() {
  sed "s#$base/caddy/#$1/#" "$conf" > /tmp/private-pages-check.Caddyfile
  if ! caddy validate --config /tmp/private-pages-check.Caddyfile --adapter caddyfile > /tmp/private-pages-check.log 2>&1; then
    tail -5 /tmp/private-pages-check.log >&2
    return 1
  fi
}
reload() {
  if ! caddy reload --config "$conf" --adapter caddyfile > /tmp/private-pages-reload.log 2>&1; then
    tail -5 /tmp/private-pages-reload.log >&2
    return 1
  fi
}

case "$action" in
install)
  find "$in" \( -name '._*' -o -name '.DS_Store' \) -exec rm -f {} +
  [ -f "$in/site/index.html" ] && [ -f "$in/page.caddy" ] && [ -f "$in/login.html" ] || {
    echo "the page arrived incomplete; nothing was changed" >&2
    rm -rf "$in"
    exit 4
  }

  rm -rf "$base/check"
  mkdir -p "$base/check"
  for f in "$base"/caddy/*.caddy; do
    if [ -e "$f" ] && [ "$(basename "$f")" != "$name.caddy" ]; then cp "$f" "$base/check/"; fi
  done
  cp "$in/page.caddy" "$base/check/$name.caddy"
  if ! accepts "$base/check"; then
    rm -rf "$base/check" "$in"
    echo "the web server refused the page's config; nothing was changed" >&2
    exit 4
  fi
  rm -rf "$base/check"

  rm -rf "$base/sites/$name.old" "$base/caddy/$name.caddy.old"
  if [ -d "$base/sites/$name" ]; then mv "$base/sites/$name" "$base/sites/$name.old"; fi
  if [ -f "$base/caddy/$name.caddy" ]; then mv "$base/caddy/$name.caddy" "$base/caddy/$name.caddy.old"; fi
  mv "$in/site" "$base/sites/$name"
  cp "$in/login.html" "$base/login.html"
  mv "$in/page.caddy" "$base/caddy/$name.caddy"
  chmod 600 "$base/caddy/$name.caddy"

  if reload; then
    rm -rf "$base/sites/$name.old" "$base/caddy/$name.caddy.old" "$in"
    echo "installed, $(find "$base/sites/$name" -type f | wc -l | tr -d ' ') files"
  else
    rm -rf "$base/sites/$name" "$base/caddy/$name.caddy"
    if [ -d "$base/sites/$name.old" ]; then mv "$base/sites/$name.old" "$base/sites/$name"; fi
    if [ -f "$base/caddy/$name.caddy.old" ]; then mv "$base/caddy/$name.caddy.old" "$base/caddy/$name.caddy"; fi
    reload || true
    rm -rf "$in"
    echo "the web server would not load the page; what was there before is back" >&2
    exit 5
  fi
  ;;
remove)
  rm -rf "$in"
  if [ ! -f "$base/caddy/$name.caddy" ] && [ ! -d "$base/sites/$name" ]; then
    echo "no such page on this web server"
    exit 0
  fi
  rm -f "$base/caddy/$name.caddy"
  reload
  rm -rf "$base/sites/$name"
  echo "removed"
  ;;
*)
  echo "unknown action" >&2
  exit 2
  ;;
esac
EOF
}

# Where the installer runs. Its input is a tar stream.
in_caddy() {
  local target=$1 action=$2 name=$3
  local run="rm -rf /data/private-pages/incoming && mkdir -p /data/private-pages/incoming && tar xzf - -C /data/private-pages/incoming && sh /data/private-pages/incoming/install.sh $action $name"
  case "$target" in
    server) ssh -o ConnectTimeout=20 -o ServerAliveInterval=15 "$SERVER" "cd $REMOTE && $CS exec -T caddy sh -c '$run'" ;;
    *)      docker exec -i "$target" sh -c "$run" ;;
  esac
}

# The page, its snippet, the sign-in box and the installer, as one stream.
# No extended attributes and no Finder files: on the other side each would
# become a file the web server could be asked for.
bundle() {
  local name=$1 action=$2 stage
  stage=$(mktemp -d)
  installer > "$stage/install.sh"
  if [ "$action" = install ]; then
    cp -R "$PAGES/$name/site" "$stage/site"
    cp "$PAGES/$name/page.caddy" "$stage/page.caddy"
    cp "$REPO_DIR/deploy/private-pages/login.html" "$stage/login.html"
    find "$stage" \( -name '.DS_Store' -o -name '._*' \) -delete
  fi
  COPYFILE_DISABLE=1 tar --no-xattrs -czf - -C "$stage" .
  rm -rf "$stage"
}

# ─── The local copy ──────────────────────────────────────────────────────

# Stands in for the web app, the api and /v2c, which the production
# Caddyfile forwards to. The api stand-in answers 401 with the header a
# private page's refusal has taken off, to show an upstream 401 keeps it.
STUB='{
	auto_https off
	admin off
}
:3000 {
	respond "stand-in landing page" 200
}
:8080 {
	header WWW-Authenticate "Basic realm=\"stand-in api\""
	respond "stand-in api says no" 401
}
:3009 {
	respond "stand-in v2c" 200
}
'

local_down() {
  local c=$1
  docker rm -f "$c" "$c-upstream" >/dev/null 2>&1 || true
  docker volume rm "$c-data" >/dev/null 2>&1 || true
  docker network rm "$c" >/dev/null 2>&1 || true
}

local_up() {
  local c=$1 port=$2
  local_down "$c"
  docker network create "$c" >/dev/null
  docker run -d --name "$c-upstream" --network "$c" \
    --network-alias web --network-alias api --network-alias v2c \
    -e STUB="$STUB" "$IMAGE" \
    sh -c 'printf "%s" "$STUB" > /tmp/Caddyfile && exec caddy run --config /tmp/Caddyfile --adapter caddyfile' >/dev/null
  docker run -d --name "$c" --network "$c" -p "127.0.0.1:$port:$port" \
    -e "SITE_DOMAIN=http://localhost:$port" -e LETSENCRYPT_EMAIL=dev@example.invalid \
    -v "$REPO_DIR/deploy/caddy/Caddyfile.prod:/etc/caddy/Caddyfile:ro" \
    -v "$c-data:/data" "$IMAGE" >/dev/null
  local code=000
  for _ in $(seq 1 40); do
    code=$(curl -s -o /dev/null -w '%{http_code}' "http://localhost:$port/" 2>/dev/null || true)
    [ "$code" = 200 ] && return 0
    sleep 0.5
  done
  docker logs "$c" 2>&1 | tail -15 >&2
  die "the local web server did not start (last answer $code)"
}

# ─── Checks ──────────────────────────────────────────────────────────────

FAILS=0
ok()  { printf '  ok    %s\n' "$1"; }
bad() { printf '  FAIL  %s\n' "$1"; FAILS=$((FAILS + 1)); }
expect() { if [ "$2" = "$3" ]; then ok "$1"; else bad "$1 (got '$2', want '$3')"; fi; }

sha() { shasum -a 256 "$1" | cut -d' ' -f1; }
# The value of one response header, lower-cased name, from a curl -D file.
header_of() { tr -d '\r' < "$1" | awk -F': ' -v h="$2" 'tolower($1) == h { sub(/^[^:]*: /, ""); print; exit }'; }

# A Basic header for a pair, through standard input so the pair is never an
# argument. Only ever given the pair from login.env on this machine.
basic_header() {
  printf 'Authorization: Basic %s\n' "$(printf '%s:%s' "$1" "$2" | base64 | tr -d '\n')"
}

# Asks for every file of the page and compares what comes back with the file
# and with the sign-in box. $4 is a Cookie header, or empty.
files_answer() {
  local base=$1 name=$2 want=$3 cookie=${4:-} tmp=$5
  local box wrong=0 n=0 file rel got
  box=$(sha "$REPO_DIR/deploy/private-pages/login.html")
  while IFS= read -r file; do
    rel=${file#"$PAGES/$name/site/"}
    n=$((n + 1))
    if [ -n "$cookie" ]; then
      curl -s -o "$tmp/body" -H "Cookie: $cookie" "$base/$name/$rel"
    else
      curl -s -o "$tmp/body" "$base/$name/$rel"
    fi
    got=$(sha "$tmp/body")
    case "$want" in
      box)  [ "$got" = "$box" ] || { wrong=$((wrong + 1)); echo "        $rel was not answered with the sign-in box"; } ;;
      file) [ "$got" = "$(sha "$file")" ] || { wrong=$((wrong + 1)); echo "        $rel did not come back as the file"; } ;;
    esac
  done < <(find "$PAGES/$name/site" -type f | sort)
  if [ "$want" = box ]; then
    expect "without signing in, all $n files of the page are answered with the sign-in box" "$wrong" 0
  else
    expect "signed in, all $n files come back byte for byte" "$wrong" 0
  fi
}

# What can be checked without the pair. This is all that is ever run
# against the server.
verify_closed() {
  local base=$1 name=$2 tmp=$3 code
  code=$(curl -s -o /dev/null -w '%{http_code}' "$base/")
  expect "the rest of the site still answers" "$code" 200

  code=$(curl -s -D "$tmp/h" -o "$tmp/body" -w '%{http_code}' "$base/$name/")
  expect "/$name/ answers" "$code" 200
  if grep -q "$MARK" "$tmp/body"; then ok "with the sign-in box"; else bad "/$name/ did not answer with the sign-in box"; fi
  expect "never kept by a browser" "$(header_of "$tmp/h" cache-control)" "no-store"
  case "$(header_of "$tmp/h" x-robots-tag)" in
    *noindex*) ok "kept out of search engines" ;;
    *) bad "no X-Robots-Tag: noindex" ;;
  esac

  files_answer "$base" "$name" box "" "$tmp"

  code=$(curl -s -o /dev/null -w '%{http_code} %{redirect_url}' "$base/$name")
  expect "/$name goes to /$name/" "$code" "308 $base/$name/"

  local upper
  upper=$(printf '%s' "$name" | tr '[:lower:]' '[:upper:]')
  curl -s -o "$tmp/body" "$base/$upper/index.html"
  expect "the same address in capitals gets the sign-in box too" "$(sha "$tmp/body")" "$(sha "$REPO_DIR/deploy/private-pages/login.html")"

  # A made-up pair, and no pair at all. Neither is anyone's real pair.
  for case in "a made-up pair" "no pair"; do
    if [ "$case" = "no pair" ]; then
      code=$(curl -s -D "$tmp/h" -o "$tmp/body" -w '%{http_code}' -X POST "$base/$name/_enter")
    else
      code=$(basic_header "nobody" "not-the-password-$RANDOM" | curl -s -D "$tmp/h" -o "$tmp/body" -w '%{http_code}' -X POST -H @- "$base/$name/_enter")
    fi
    expect "sign-in with $case is refused" "$code" 401
    expect "  and sets no cookie" "$(header_of "$tmp/h" set-cookie)" ""
    expect "  and starts no browser prompt" "$(header_of "$tmp/h" www-authenticate)" ""
  done

  local id zeros
  id=$(printf '%s' "$name" | tr '-' '_')
  zeros=$(printf '%064d' 0)
  curl -s -o "$tmp/body" -H "Cookie: pp_$id=$zeros" "$base/$name/index.html"
  expect "a made-up cookie gets the sign-in box" "$(sha "$tmp/body")" "$(sha "$REPO_DIR/deploy/private-pages/login.html")"
}

# What needs the pair. Run on this machine only, never against the server.
verify_open() {
  local base=$1 name=$2 tmp=$3 code cookie token id
  read_login "$name"
  id=$(printf '%s' "$name" | tr '-' '_')

  code=$(basic_header "$USERNAME" "$PASSWORD" | curl -s -D "$tmp/h" -o "$tmp/body" -w '%{http_code}' -X POST -H @- "$base/$name/_enter")
  expect "sign-in with the pair from login.env is accepted" "$code" 204
  cookie=$(header_of "$tmp/h" set-cookie)
  case "$cookie" in
    "pp_$id="*"; Path=/$name; HttpOnly; Secure; SameSite=Lax") ok "the cookie is for this page only, unreadable by a script, https only" ;;
    *) bad "the cookie's attributes are not what was built" ;;
  esac
  case "$cookie" in
    *Expires*|*Max-Age*) bad "the cookie has an end date" ;;
    *) ok "the cookie goes when the browser closes" ;;
  esac
  token=${cookie%%;*}

  files_answer "$base" "$name" file "$token" "$tmp"

  curl -s -D "$tmp/h" -o /dev/null -H "Cookie: $token" "$base/$name/"
  case "$(header_of "$tmp/h" content-security-policy)" in
    *"font-src 'self' data:"*) ok "the page is sent with its own content policy, not the site's" ;;
    *) bad "the page was sent with the site's content policy" ;;
  esac
  expect "the page itself is never kept by a browser" "$(header_of "$tmp/h" cache-control)" "no-store"

  code=$(curl -s -o "$tmp/body" -w '%{http_code}' -H "Cookie: $token" "$base/$name/no-such-file")
  expect "signed in, a file that does not exist is a plain 404" "$code" 404

  # Near misses. Each must be refused.
  code=$(basic_header "$USERNAME" "${PASSWORD}x" | curl -s -D "$tmp/h" -o /dev/null -w '%{http_code}' -X POST -H @- "$base/$name/_enter")
  expect "the right username with a wrong password is refused" "$code" 401
  expect "  and sets no cookie" "$(header_of "$tmp/h" set-cookie)" ""
  code=$(basic_header "${USERNAME}x" "$PASSWORD" | curl -s -D "$tmp/h" -o /dev/null -w '%{http_code}' -X POST -H @- "$base/$name/_enter")
  expect "a wrong username with the right password is refused" "$code" 401
  expect "  and sets no cookie" "$(header_of "$tmp/h" set-cookie)" ""

  local box near
  box=$(sha "$REPO_DIR/deploy/private-pages/login.html")
  for near in "${token}0" "${token%?}" "x$token" "pp_other=${token#*=}"; do
    curl -s -o "$tmp/body" -H "Cookie: $near" "$base/$name/index.html"
    [ "$(sha "$tmp/body")" = "$box" ] || { bad "a cookie one character off was accepted"; return; }
  done
  ok "a cookie one character off, or under another name, gets the sign-in box"
}

# ─── Commands ────────────────────────────────────────────────────────────

cmd_try() {
  local name=$1 tmp
  check_name "$name"
  say "building $name"
  build "$name"
  say "starting the production web server config on this machine"
  local_up "$TRY" "$TRY_PORT"
  bundle "$name" install | in_caddy "$TRY" install "$name"
  tmp=$(mktemp -d)
  say "checking it closed"
  verify_closed "http://localhost:$TRY_PORT" "$name" "$tmp"
  say "checking it open, with the pair in login.env"
  verify_open "http://localhost:$TRY_PORT" "$name" "$tmp"
  rm -rf "$tmp"
  [ "$FAILS" = 0 ] || die "$FAILS check(s) failed"
  say "running at http://localhost:$TRY_PORT/$name/"
  echo "  Use Chrome: it accepts an https-only cookie on localhost. Stop it with"
  echo "  deploy/private-pages.sh try-stop"
}

cmd_push() {
  local name=$1 tmp
  check_name "$name"
  read_login "$name"
  strong_enough || die "the password in login.env is too weak for a page on the internet: \
use $MIN_PASSWORD characters or more, and not the username"
  # The gate's own checks first, on a made-up page. A gate that fails
  # them is never put on the server.
  say "checking the mechanism (selftest)"
  "${BASH_SOURCE[0]}" selftest > /tmp/private-pages-selftest.log 2>&1 \
    || { grep FAIL /tmp/private-pages-selftest.log >&2 || tail -5 /tmp/private-pages-selftest.log >&2; die "the selftest failed; nothing was installed"; }
  echo "  passed"
  say "building $name"
  build "$name"
  say "installing on $SERVER"
  bundle "$name" install | in_caddy server install "$name"
  tmp=$(mktemp -d)
  say "checking it from outside, without the pair"
  verify_closed "$SITE" "$name" "$tmp"
  rm -rf "$tmp"
  [ "$FAILS" = 0 ] || die "$FAILS check(s) failed: take it down with 'deploy/private-pages.sh remove $name'"
  say "installed"
  echo "  $SITE/$name/"
  echo "  The pair was not sent from here. Sign in yourself to see the page open."
}

cmd_remove() {
  local name=$1
  check_name "$name"
  say "removing $name from $SERVER"
  bundle "$name" remove | in_caddy server remove "$name"
}

# The whole mechanism on a page made up for the purpose: closed, open, the
# near misses, and what must not change for the rest of the site.
cmd_selftest() {
  local c=career-private-pages-selftest port=${SELFTEST_PORT:-8481} name=selftest-page tmp code
  # Not local: the clean-up below runs when the script ends, after this
  # function's own variables are gone.
  SELFTEST_TMP=$(mktemp -d)
  tmp=$SELFTEST_TMP
  PAGES="$tmp/pages"
  trap 'local_down career-private-pages-selftest; rm -rf "$SELFTEST_TMP"' EXIT
  mkdir -p "$PAGES/$name/site/css" "$PAGES/$name/site/js/vendor"
  printf '<!doctype html><title>the private page</title><p>only for those who signed in</p>\n' > "$PAGES/$name/site/index.html"
  printf 'body{color:teal}\n' > "$PAGES/$name/site/css/page.css"
  printf 'console.log("private")\n' > "$PAGES/$name/site/js/vendor/lib.js"
  # A password with what a shell, a config file and a header each choke on.
  printf 'PAGE_USERNAME=self.test@example.test\nPAGE_PASSWORD=p4ss w0rd "$HOME" {$X} \\ é :: %s\n' "$(openssl rand -hex 6)" > "$PAGES/$name/login.env"

  say "the web server starts with no private page installed"
  local_up "$c" "$port"
  local base="http://localhost:$port"
  ok "it started, and the site answers"
  curl -s -o "$tmp/body" "$base/$name/"
  expect "an address no page has is the site's own business" "$(cat "$tmp/body")" "stand-in landing page"

  say "what a 401 from the api looks like before any page is installed"
  code=$(curl -s -D "$tmp/h" -o "$tmp/body" -w '%{http_code}' "$base/api/anything")
  expect "the api's 401 passes through" "$code" 401
  expect "  with its own WWW-Authenticate" "$(header_of "$tmp/h" www-authenticate)" 'Basic realm="stand-in api"'
  expect "  and its own body" "$(cat "$tmp/body")" "stand-in api says no"

  say "installing a made-up page"
  build "$name"
  bundle "$name" install | in_caddy "$c" install "$name"
  verify_closed "$base" "$name" "$tmp"
  verify_open "$base" "$name" "$tmp"

  say "the rest of the site with a page installed"
  code=$(curl -s -D "$tmp/h" -o "$tmp/body" -w '%{http_code}' "$base/api/anything")
  expect "the api's 401 still passes through" "$code" 401
  expect "  with its own WWW-Authenticate" "$(header_of "$tmp/h" www-authenticate)" 'Basic realm="stand-in api"'
  expect "  and its own body" "$(cat "$tmp/body")" "stand-in api says no"
  curl -s -D "$tmp/h" -o "$tmp/body" "$base/somewhere-else"
  expect "another address is still the site's" "$(cat "$tmp/body")" "stand-in landing page"
  case "$(header_of "$tmp/h" content-security-policy)" in
    *"fonts.gstatic.com"*) ok "and is sent with the site's content policy" ;;
    *) bad "the site's content policy changed" ;;
  esac
  curl -s -o "$tmp/body" "$base/${name}x/index.html"
  expect "an address that only starts like the page's is the site's" "$(cat "$tmp/body")" "stand-in landing page"

  say "a page whose config the web server would refuse"
  cp "$PAGES/$name/page.caddy" "$tmp/good.caddy"
  printf 'this is not a directive {\n' >> "$PAGES/$name/page.caddy"
  if bundle "$name" install | in_caddy "$c" install "$name" 2>/dev/null; then
    bad "a broken page was installed"
  else
    ok "is refused"
  fi
  cp "$tmp/good.caddy" "$PAGES/$name/page.caddy"
  code=$(curl -s -o /dev/null -w '%{http_code}' "$base/")
  expect "  and the site still answers" "$code" 200
  curl -s -o "$tmp/body" "$base/$name/"
  if grep -q "$MARK" "$tmp/body"; then ok "  and the page that was there is still there"; else bad "the page that was there is gone"; fi
  docker restart "$c" >/dev/null
  for _ in $(seq 1 40); do
    code=$(curl -s -o /dev/null -w '%{http_code}' "$base/" 2>/dev/null || true)
    [ "$code" = 200 ] && break
    sleep 0.5
  done
  expect "  and the web server starts again after it" "$code" 200

  say "removing the page"
  bundle "$name" remove | in_caddy "$c" remove "$name"
  curl -s -o "$tmp/body" "$base/$name/index.html"
  expect "its address is the site's again" "$(cat "$tmp/body")" "stand-in landing page"

  [ "$FAILS" = 0 ] || die "$FAILS check(s) failed"
  say "selftest passed"
}

case "${1:-}" in
  new)      [ $# -eq 3 ] || die "use: deploy/private-pages.sh new <name> <folder>"; cmd_new "$2" "$3" ;;
  try)      [ $# -eq 2 ] || die "use: deploy/private-pages.sh try <name>"; cmd_try "$2" ;;
  try-stop) local_down "$TRY"; echo "stopped" ;;
  push)     [ $# -eq 2 ] || die "use: deploy/private-pages.sh push <name>"; cmd_push "$2" ;;
  remove)   [ $# -eq 2 ] || die "use: deploy/private-pages.sh remove <name>"; cmd_remove "$2" ;;
  selftest) cmd_selftest ;;
  *)        sed -n '2,12p' "${BASH_SOURCE[0]}" | sed 's/^# \{0,1\}//'; exit 2 ;;
esac
