#!/usr/bin/env bash
# Runs the whole of scripts/hop-backup.sh against a throwaway restic repository that already holds one snapshot a
# night, each from its own hop-<stamp> folder, and checks what the retention leaves. Then a run whose off-site copy
# fails must still clear old local folders. Uses restic from PATH, else the docker image.
set -euo pipefail
export TZ=UTC   # restic in the container counts days in UTC; shortly after midnight another zone gives another day
script=$(cd "$(dirname "$0")/.." && pwd)/scripts/hop-backup.sh
image=restic/restic:0.18.0
docker image inspect "$image" >/dev/null 2>&1 || ! docker image inspect restic/restic:latest >/dev/null 2>&1 || image=restic/restic:latest
fail() { echo "FAIL: $1"; exit 1; }
# The script reads the live apps when they are there; a test must never do that.
for d in /var/www/helink /home/carawin /var/lib/notehop /var/lib/filehop /var/lib/payhop; do
  [ ! -e "$d" ] || { echo "SKIP: $d exists, this looks like the server"; exit 0; }
done

T=$(mktemp -d); trap 'rm -rf "$T"' EXIT
export HOME="$T/home" HOP_BACKUP_DIR="$T/out" RESTIC_REPOSITORY="$T/repo" RESTIC_PASSWORD=test-only
mkdir -p "$HOME/.config/hop" "$T/out" "$T/bin"
for c in sudo crontab systemctl; do printf '#!/bin/sh\nexit 1\n' > "$T/bin/$c"; done
if command -v restic >/dev/null; then
  printf '#!/bin/sh\nexec "%s" --no-cache "$@"\n' "$(command -v restic)" > "$T/bin/restic"
else
  cat > "$T/bin/restic" <<W
#!/bin/sh
exec docker run --rm --network none --hostname test-host -u "$(id -u):$(id -g)" -v "$T:$T" -e RESTIC_REPOSITORY -e RESTIC_PASSWORD $image --no-cache "\$@"
W
fi
chmod +x "$T"/bin/*
export PATH="$T/bin:$PATH" USER="${USER:-test}"
echo "RESTIC_BIN=$T/bin/restic" > "$HOME/.config/hop/backup.env"
run() { bash "$script" --no-images > "$T/log" 2>&1 && rc=0 || rc=$?; [ "$rc" = 0 ] || [ "$rc" = 3 ] || { cat "$T/log"; fail "the script stopped with $rc"; }; }
count() { restic snapshots --json "$@" | python3 -I -c 'import json,sys; print(len(json.load(sys.stdin)))'; }

restic init >/dev/null
for i in $(seq 1 30); do
  d="$T/out/hop-$(date -d "$i days ago" +%Y%m%d-034500)"
  mkdir "$d"; echo "$i" > "$d/data"
  restic backup --quiet --tag hop --time "$(date -d "$i days ago" '+%Y-%m-%d 03:45:00')" "$d"
  touch -d "$i days ago" "$d"
done
restic backup --quiet --tag other --time "2020-01-01 00:00:00" "$T/bin"
restic backup --quiet --tag other --time "2020-01-02 00:00:00" "$T/home"

run
left=$(count --tag hop)
# 31 nights: 14 daily, then at most 8 weeks and 12 months, which overlap with the days.
[ "$left" -ge 14 ] && [ "$left" -le 22 ] || { cat "$T/log"; fail "$left of 31 snapshots are left"; }
restic snapshots --json --tag hop > "$T/snaps"
for i in $(seq 1 13); do
  grep -q "hop-$(date -d "$i days ago" +%Y%m%d)-" "$T/snaps" || fail "the snapshot of $i days ago is gone"
done
[ "$(count --tag other)" = 2 ] || fail "snapshots with another tag were touched"
[ ! -e "$T/out/hop-$(date -d '20 days ago' +%Y%m%d-034500)" ] || fail "a local folder of 20 days ago is still there"
[ -e "$T/out/hop-$(date -d '13 days ago' +%Y%m%d-034500)" ] || fail "a local folder of 13 days ago is gone"

old="$T/out/hop-20200101-034500"; mkdir "$old"; touch -d "40 days ago" "$old"
printf '#!/bin/sh\nexit 1\n' > "$T/bin/restic"
run
[ "$rc" = 3 ] || fail "a failed off-site copy ends with $rc instead of 3"
grep -q "PERINGATAN: Off-site" "$T/log" || fail "a failed off-site copy is not mentioned"
[ ! -e "$old" ] || fail "old local folders stay when the off-site copy fails"
echo ok
