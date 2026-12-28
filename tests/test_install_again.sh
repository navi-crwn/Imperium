#!/usr/bin/env bash
# install.sh run again over an Imperium that is already there: hub, port, address, database and secret stay unless a flag
# says otherwise, and the hub must hear the port and address the program uses.
# Runs in a scratch folder with a stand-in go, hub and program; nothing is downloaded. Needs python3 and curl.
set -euo pipefail
repo=$(cd "$(dirname "$0")/.." && pwd)
P=${TEST_PORT:-18190}; Q=$((P + 1))
T=$(mktemp -d); PID=""; trap '[ -z "$PID" ] || kill "$PID" 2>/dev/null || true; rm -rf "${T:?}"' EXIT
fail() { echo "FAIL: $1"; cat "$T/log"; echo "-- .env"; cat "$T/app/.env"; echo "-- hub"; cat "$T/hub.log"; exit 1; }
mkdir -p "$T/app/cmd/imperium" "$T/hub" "$T/bin"; : > "$T/hub.log"
cp "$repo/install.sh" "$repo/go.mod" "$T/app/"; : > "$T/app/cmd/imperium/main.go"
printf 'APP_URL=http://localhost:%s\n' $((P + 2)) > "$T/hub/.env"; : > "$T/hub/artisan"

# the program: a web server on the port of IMPERIUM_ADDR, which makes its database as the real one does
cat > "$T/program" <<'PY'
#!/usr/bin/env python3
import http.server, os
host, port = os.environ["IMPERIUM_ADDR"].rsplit(":", 1)
class H(http.server.BaseHTTPRequestHandler):
    def do_GET(self): self.send_response(200); self.end_headers(); self.wfile.write(b"ok")
    def log_message(self, *a): pass
http.server.HTTPServer((host, int(port)), H).serve_forever()
PY
cat > "$T/bin/go" <<'GO'
#!/bin/sh
case "$1" in env) echo go1.99.0 ;; build) mkdir -p bin; cp "$TEST_PROGRAM" bin/imperium; chmod +x bin/imperium ;; esac
GO
cat > "$T/bin/php" <<'PHP'
#!/bin/sh
case "$*" in *"list --raw"*) echo "hop:app-add  adds an app" ;; *hop:app-add*) echo "$*" >> "$TEST_HUB_LOG"; echo 0123456789abcdef0123456789abcdef0123 ;; esac
PHP
chmod +x "$T/bin/"*
export HOP_GIT_BASE=/nowhere TEST_PROGRAM="$T/program" TEST_HUB_LOG="$T/hub.log" PHP_BIN="$T/bin/php" PATH="$T/bin:$PATH"
inst() { rc=0; : > "$T/hub.log"; ( cd "$T/app" && bash ./install.sh --yes --no-star --hub existing --hub-dir "$T/hub" "$@" ) > "$T/log" 2>&1 < /dev/null || rc=$?; [ "$rc" = 0 ] || fail "install.sh $*: exit $rc"; }
is() {  # port url
  grep -q -- "--url $2 .*--port $1 " "$T/hub.log" || fail "$3: the hub did not hear port $1 and $2"
  grep -q "^IMPERIUM_ADDR=127.0.0.1:$1\$" "$T/app/.env" && grep -q "^IMPERIUM_BASE_URL=$2\$" "$T/app/.env" || fail "$3: .env says something else"
}
inst --port "$P" --lang de; is "$P" "http://localhost:$P" "first install"
[ "$(stat -c %a "$T/app/data" 2>/dev/null || stat -f %Lp "$T/app/data")" = 700 ] || fail "the data folder is open to other accounts"
inst; is "$P" "http://localhost:$P" "again without --port"
# Without any flag: the same hub, no second one.
plain() { rc=0; : > "$T/hub.log"; ( cd "$T/app" && bash ./install.sh --yes --no-star "$@" ) > "$T/log" 2>&1 < /dev/null || rc=$?; }
cp "$T/app/.env" "$T/env"; plain; [ "$rc" = 0 ] || fail "again without a flag: exit $rc"
is "$P" "http://localhost:$P" "again without a flag"; cmp -s "$T/env" "$T/app/.env" || fail "again without a flag: .env changed"
# The database stays where it is, also in a folder of its own; an empty one next to it is never started unasked.
mkdir "$T/other"; echo rows > "$T/other/admin.db"; sed -i.bak "s#^IMPERIUM_DB=.*#IMPERIUM_DB=$T/other/admin.db#" "$T/app/.env"
plain; [ "$rc" = 0 ] && grep -q "^IMPERIUM_DB=$T/other/admin.db\$" "$T/app/.env" && grep -q "Data  *$T/other/admin.db" "$T/log" || fail "the database in another folder is not kept"
cp "$T/app/.env" "$T/env"; plain --data "$T/app/fresh"
[ "$rc" != 0 ] && grep -q "Nothing was changed. To move the database" "$T/log" && [ ! -e "$T/app/fresh" ] && [ ! -s "$T/hub.log" ] && cmp -s "$T/env" "$T/app/.env" || fail "an empty database is started next to the old one"
mkdir "$T/app/fresh"; mv "$T/other/admin.db" "$T/app/fresh/imperium.db"; plain --data fresh   # moved by hand first, as it says
[ "$rc" = 0 ] && grep -q "^IMPERIUM_DB=$T/app/fresh/imperium.db\$" "$T/app/.env" || fail "--data with the moved database is not used"
grep -q "Language    de" "$T/log" || fail "the summary does not show the language that is kept"
inst --port "$Q"; is "$Q" "http://localhost:$Q" "again with another port"
inst --url https://panel.example.test; is "$Q" "https://panel.example.test" "again with another address"
grep -q "^IMPERIUM_TRUST_PROXY=1" "$T/app/.env" || fail "an https:// address needs IMPERIUM_TRUST_PROXY"
inst --lang fr; is "$Q" "https://panel.example.test" "again with another language"; grep -q "^IMPERIUM_LANG=fr" "$T/app/.env" || fail "--lang is not used"
inst; is "$Q" "https://panel.example.test" "again, address kept"
( cd "$T/app"; set -a; . ./.env; set +a; exec ./bin/imperium ) & PID=$!
for _ in 1 2 3 4 5 6 7 8 9 10; do curl -fs "http://127.0.0.1:$Q/" >/dev/null && break; sleep 0.3; done
inst; is "$Q" "https://panel.example.test" "again while it runs"
grep -q "Port $Q is in use" "$T/log" || fail "a running Imperium is taken for the new program"
# A hub on another computer: address and secret stay, whatever characters the secret has, and the shell that starts the
# program reads the same secret.
secret='0123456789abcdef "q" $HOME `id` \ & ; end'
read_back() { ( set -a; . "$T/app/.env"; set +a; printf '%s' "$HOP_SSO_SECRET" ); }
plain --hub existing --hub-url https://hub.example.test --hub-secret "$secret"
[ "$rc" = 0 ] && [ "$(read_back)" = "$secret" ] || fail "the secret is written in another form"
for i in 1 2; do plain; [ "$rc" = 0 ] && [ "$(read_back)" = "$secret" ] && grep -q '^HOP_URL=https://hub.example.test$' "$T/app/.env" && [ ! -s "$T/hub.log" ] || fail "run $i after that: the other hub or its secret is not kept"; done
[ "$(stat -c %a "$T/app/.env" 2>/dev/null || stat -f %Lp "$T/app/.env")" = 600 ] && [ -z "$(ls "$T"/app/.env.?????? 2>/dev/null)" ] || fail ".env is open to others or a half one is left"
echo ok
