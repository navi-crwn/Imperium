#!/usr/bin/env bash
# update.sh must not fetch or build anything when the copy of the database failed. Runs it in a scratch clone with a
# stand-in go and sqlite3; nothing is downloaded.
set -euo pipefail
repo=$(cd "$(dirname "$0")/.." && pwd)
T=$(mktemp -d); trap 'rm -rf "${T:?}"' EXIT
fail() { echo "FAIL: $1"; cat "$T/log"; exit 1; }
g() { git -c user.name=t -c user.email=t@example.test -c init.defaultBranch=main "$@"; }

mkdir "$T/up" "$T/bin"; cp "$repo/update.sh" "$T/up/"; echo "module x" > "$T/up/go.mod"; printf '.env\ndata\nbackups\n' > "$T/up/.gitignore"
( cd "$T/up"; g init -q; g add -A; g commit -qm one )
g clone -q "$T/up" "$T/app"
( cd "$T/up"; echo two > new-file; g add -A; g commit -qm two )
mkdir "$T/app/data"; echo main > "$T/app/data/i.db"; echo last-writes > "$T/app/data/i.db-wal"; echo "IMPERIUM_DB=data/i.db" > "$T/app/.env"
printf '#!/bin/sh\necho built >> "%s/built"\n' "$T" > "$T/bin/go"
# PATH without the machine's own sqlite3: only what the script needs
for c in bash env git sed awk grep head cat date mkdir chmod cp rm dirname mktemp sort uname tr; do ln -s "$(command -v $c)" "$T/bin/$c"; done
sqlite() { printf '#!/bin/sh\n%s\n' "$1" > "$T/bin/sqlite3"; }
chmod +x "$T/bin/go"
run() { rc=0; ( cd "$T/app" && PATH="$T/bin" bash update.sh "$@" ) > "$T/log" 2>&1 < /dev/null || rc=$?; }
untouched() { [ "$rc" != 0 ] || fail "$1: exit 0"; [ ! -e "$T/app/new-file" ] && [ ! -e "$T/built" ] || fail "$1: the update went on"; grep -q "nothing was changed" "$T/log" || fail "$1: does not say that nothing was changed"
  [ -z "$(ls "$T/app/backups" 2>/dev/null)" ] || fail "$1: a broken copy is left behind"; }

sqlite 'echo "Error: database or disk is full" >&2; exit 1'; chmod +x "$T/bin/sqlite3"
run --yes; untouched "failing sqlite3"
sqlite 'case "$2" in .backup*) echo x > "$(echo "$2" | sed "s/.*'\''\(.*\)'\''/\1/")";; *) echo "row 3 missing from index";; esac'
run --yes; untouched "a copy that is not whole"
rm "$T/bin/sqlite3"; mv "$T/app/data" "$T/app/kept"; mkdir "$T/app/data"; echo x > "$T/app/data/i.db"; chmod 000 "$T/app/data/i.db"
if [ "$(id -u)" != 0 ]; then run --yes; untouched "a database that cannot be read"; fi
rm -rf "${T:?}/app/data"; mv "$T/app/kept" "$T/app/data"

# --no-backup goes on by request; without sqlite3 the copy has the -wal file.
run --yes; [ "$rc" = 0 ] && [ -e "$T/app/new-file" ] && [ -e "$T/built" ] || fail "a good copy: the update did not run"
grep -q last-writes "$T"/app/backups/imperium-*.db-wal || fail "the -wal file is not in the copy"
sqlite 'exit 1'; chmod +x "$T/bin/sqlite3"; rm "$T/built"
run --yes --no-backup; [ "$rc" = 0 ] && [ -e "$T/built" ] || fail "--no-backup did not go on"
echo ok
