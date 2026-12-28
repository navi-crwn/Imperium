#!/usr/bin/env bash
# update.sh must not fetch or build anything when the copy of the database failed, and install.sh must not touch the
# hub. Runs them in a scratch clone with a stand-in go and sqlite3; nothing is downloaded.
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

# A database that cannot be found is not the same as "no database yet".
again() { ( cd "$T/app"; g reset -q --hard HEAD~1; rm -rf backups ); rm -f "$T/built"; }
good='case "$2" in .backup*) cat "$1" > "$(echo "$2" | sed "s/.*'\''\(.*\)'\''/\1/")";; *) echo ok;; esac'
sqlite "$good"
again; echo "IMPERIUM_DB=/nowhere-imperium-test/i.db" > "$T/app/.env"; run --yes; untouched "a folder that is not there"
if [ "$(id -u)" != 0 ]; then
  mkdir "$T/locked"; echo x > "$T/locked/i.db"; chmod 000 "$T/locked"; echo "IMPERIUM_DB=$T/locked/i.db" > "$T/app/.env"
  run --yes; chmod 700 "$T/locked"; untouched "a folder of somebody else"
fi
echo "IMPERIUM_DB=/data/imperium-test.db" > "$T/app/.env"; run --yes; untouched "a container path and no compose.local.yml"
! grep -q "nothing to copy" "$T/log" && grep -q " /data/imperium-test.db" "$T/log" || fail "a container path: the reason is not named"
echo compose.local.yml >> "$T/app/.git/info/exclude"
printf '    volumes:\n      - imperium-data:/data\n' > "$T/app/compose.local.yml"; run --yes; untouched "a volume that is no folder here"
printf '    volumes:\n      - "./data:/data"\n' > "$T/app/compose.local.yml"; echo mounted > "$T/app/data/imperium-test.db"; run --yes
[ "$rc" = 0 ] && grep -q mounted "$T"/app/backups/imperium-*.db || fail "the mounted folder of a container is not copied"
again; rm "$T/app/compose.local.yml" "$T/app/data/imperium-test.db"
echo "IMPERIUM_ADDR=x" > "$T/app/.env"; echo default > "$T/app/imperium.db"; echo imperium.db >> "$T/app/.git/info/exclude"
run --yes; [ "$rc" = 0 ] && grep -q default "$T"/app/backups/imperium-*.db || fail "without IMPERIUM_DB the default database is not copied"
again; rm "$T/app/imperium.db"; run --yes; [ "$rc" = 0 ] && [ -e "$T/built" ] && grep -q "nothing to copy" "$T/log" || fail "no database yet: the update did not run"

# install.sh over an Imperium that is already here: the part from "A copy of the database" up to the hub.
{ echo 'set -eu; have() { command -v "$1" >/dev/null 2>&1; }; ok() { echo "$*"; }; say() { echo "$*"; }; warn() { echo "$*"; }; die() { echo "$*"; exit 1; }'
  echo "APP=Imperium HOP_SLUG=imperium DRY=0 DATA=$T/app/data"
  sed -n '/^get_env() {/,/^}/p; /^find_db() {/,/^}/p; /^no_db_yet() .*/p; /^hub_join_backup() {/,/^}/p; /^# --- 5\. A copy/,/^# --- 6\./p' "$repo/install.sh"
  echo 'echo reached the hub'; } > "$T/copy.sh"
grep -q '^hub_join_backup() {' "$T/copy.sh" && grep -q '^JOINING=1' "$T/copy.sh" || fail "install.sh has no copy step"
inst() { rc=0; rm -rf "$T/app/backups"; ( cd "$T/app" && PATH="$T/bin" bash "$T/copy.sh" ) > "$T/log" 2>&1 || rc=$?; }
stopped() { [ "$rc" != 0 ] && ! grep -q "reached the hub" "$T/log" || fail "install.sh, $1: went on"; [ -z "$(ls "$T/app/backups" 2>/dev/null)" ] || fail "install.sh, $1: a broken copy is left behind"; }
copies() { [ "$rc" = 0 ] && grep -q "reached the hub" "$T/log" && [ "$(ls "$T/app/backups" 2>/dev/null | wc -l)" -eq "$2" ] || fail "install.sh, $1"; }
ln -sf "$(command -v sleep)" "$T/bin/sleep"
echo "IMPERIUM_DB=$T/app/data/i.db" > "$T/app/.env"
sqlite 'echo "Error: database or disk is full" >&2; exit 1'; inst; stopped "failing sqlite3"
sqlite 'case "$2" in .backup*) exit 0;; *) echo "row 3 missing from index";; esac'; inst; stopped "a copy that is not whole"
sqlite "$good"; inst; copies "one database" 1
echo other > "$T/app/data/imperium.db"; inst; copies "the database of .env and another one in the data folder" 2
echo "IMPERIUM_DB=/nowhere-imperium-test/i.db" > "$T/app/.env"; inst; stopped "a folder that is not there"
rm "$T/app/data/imperium.db"; echo "IMPERIUM_DB=/data/imperium-test.db" > "$T/app/.env"; inst; stopped "a container path"
echo default > "$T/app/imperium.db"; echo "IMPERIUM_ADDR=x" > "$T/app/.env"; inst; copies "no IMPERIUM_DB: the default database" 1; grep -q default "$T"/app/backups/*.db || fail "install.sh copied another file"
rm "$T/app/imperium.db"; inst; copies "never started" 0; grep -q "o database at" "$T/log" || fail "install.sh does not say that there is no database yet"
rm "$T/app/.env"; inst; copies "a first install" 0

# uninstall.sh --purge deletes the database the program uses, and never a path that may belong to a container.
un() { mkdir -p "$T/app/cmd/imperium"; : > "$T/app/cmd/imperium/main.go"; cp "$repo/uninstall.sh" "$T/app/"; ( cd "$T/app" && PATH="$T/bin" bash ./uninstall.sh --yes --purge "$@" ) > "$T/log" 2>&1 < /dev/null || fail "uninstall.sh: exit $?"; }
echo "IMPERIUM_ADDR=x" > "$T/app/.env"; echo default > "$T/app/imperium.db"; un; [ ! -e "$T/app/imperium.db" ] || fail "uninstall.sh leaves the default database"
echo "IMPERIUM_DB=/data/imperium-test.db" > "$T/app/.env"; un; grep -q "No database was deleted: .env says it is /data/imperium-test.db" "$T/log" || fail "uninstall.sh does not say that the database was not found"
awk '/^# --- 5\. A copy/{c=NR} /^  hub_install_new$/{n=NR} /^hub_register /{r=NR} END{exit !(c && c<n && c<r)}' "$repo/install.sh" || fail "install.sh touches the hub before the copy"
echo ok
