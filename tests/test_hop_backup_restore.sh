#!/usr/bin/env bash
# A full backup and restore of invented data for every app, in a container laid out like the server: the script runs as
# carawin with exactly the sudo rules of scripts/tahap0-sudo.sh, the data is taken away, and hop-restore.sh brings it back.
# Also restores an archive from before the hub, BioHop and Imperium were in it, and checks who is told when a run fails.
set -euo pipefail
repo=$(cd "$(dirname "$0")/.." && pwd)
if [ "${1:-}" != inside ]; then
  exec docker run --rm --name "${TEST_CONTAINER:-hop-backup-restore-test}" -v "$repo:/repo:ro" "${TEST_IMAGE:-ubuntu:24.04}" bash /repo/tests/test_hop_backup_restore.sh inside
fi

[ -f /.dockerenv ] || { echo "only runs in its container"; exit 1; }
fail() { echo "FAIL: $1"; [ ! -f /tmp/log ] || tail -40 /tmp/log; exit 1; }
export DEBIAN_FRONTEND=noninteractive
command -v mariadbd-safe >/dev/null || { apt-get update && apt-get install -y --no-install-recommends mariadb-server sqlite3 gnupg sudo curl python3 git ca-certificates; } >/tmp/apt.log 2>&1 || { tail /tmp/apt.log; fail "packages"; }
for c in systemctl nginx php crontab; do printf '#!/bin/sh\nexit 0\n' > "/usr/local/bin/$c"; done
chmod +x /usr/local/bin/*
useradd -m -s /bin/bash carawin; usermod -aG www-data carawin
mkdir -p /run/mysqld && chown mysql /run/mysqld; (mariadbd-safe >/dev/null 2>&1 &)
for _ in $(seq 60); do mysqladmin ping >/dev/null 2>&1 && break; sleep 0.5; done

W=/var/www/helink
fill() {
  for app in hub linkhop biohop; do
    mkdir -p $W/$app/storage/app/public/files $W/$app/storage/app/private $W/$app/bootstrap/cache
    echo "public file of $app" > $W/$app/storage/app/public/files/a.txt
    echo "private file of $app" > $W/$app/storage/app/private/shot.png
    printf 'APP_KEY=base64:key-of-%s\nDB_HOST=127.0.0.1\nDB_PORT=3306\nDB_DATABASE=helink_db\nDB_USERNAME=u_%s\nDB_PASSWORD="pw-%s"\n' $app $app $app > $W/$app/.env
    chown -R www-data:www-data $W/$app; chmod 640 $W/$app/.env; chmod 700 $W/$app/storage/app/private
  done
  mysql -e "CREATE DATABASE helink_db; CREATE TABLE helink_db.links (slug TEXT); INSERT INTO helink_db.links VALUES ('kept');
    CREATE USER 'u_linkhop'@'localhost' IDENTIFIED BY 'pw-linkhop'; GRANT ALL ON helink_db.* TO 'u_linkhop'@'localhost';"
  P=/home/carawin/apps/pixelhop; mkdir -p $P/data/images
  sqlite3 $P/data/pixelhop.db "create table t(v); insert into t values('pixelhop')"; echo img > $P/data/images/1; echo SECRET_PX=px > $P/pixelhop.env
  chown -R carawin:carawin /home/carawin
  for app in notehop filehop payhop imperium; do
    id $app >/dev/null 2>&1 || useradd -r $app
    mkdir -p /var/lib/$app /etc/$app; sqlite3 /var/lib/$app/$app.db "create table t(v); insert into t values('$app')"
    printf 'KEY_OF=%s-key\n' $app > /etc/$app/$app.env
    chown -R $app:$app /var/lib/$app; chmod 750 /var/lib/$app; chown root:$app /etc/$app/$app.env; chmod 640 /etc/$app/$app.env
    printf '#!/bin/sh\n[ "$1" = backup ] && exec sqlite3 "$3" ".backup $4"\necho %s 1.0\n' $app > /usr/local/bin/$app; chmod +x /usr/local/bin/$app
  done
  printf 'IMPERIUM_TELEGRAM_TOKEN=tg-token\nIMPERIUM_TELEGRAM_CHAT=42\nIMPERIUM_TELEGRAM_THREAD=7\nIMPERIUM_TELEGRAM_API=http://127.0.0.1:8999\n' >> /etc/imperium/imperium.env
  mkdir -p /etc/nginx/sites-enabled /etc/nginx/sites-available; echo "# vhost" > /etc/nginx/sites-available/hel.ink.conf; ln -s /etc/nginx/sites-available/hel.ink.conf /etc/nginx/sites-enabled/
}
# The new server: folders and users are there, data and settings are not. The old ones move aside, nothing is removed.
wipe() {
  local app away; away=$(mktemp -d /tmp/away.XXXXXX)
  mysql -e "DROP DATABASE helink_db; DROP USER IF EXISTS 'u_linkhop'@'localhost'; DROP USER IF EXISTS 'u_hub'@'localhost'; DROP USER IF EXISTS 'u_biohop'@'localhost';"
  mv /etc/nginx "$away/nginx"; mkdir -p /etc/nginx/sites-{available,enabled}
  mv /var/www/helink "$away/www"; mv /home/carawin/apps/pixelhop "$away/pixelhop"
  for app in hub linkhop biohop; do mkdir -p $W/$app/storage/app $W/$app/bootstrap/cache; done
  for app in notehop filehop payhop imperium; do
    [ ! -d /var/lib/$app ] || mv /var/lib/$app "$away/lib-$app"
    [ ! -d /etc/$app ] || mv /etc/$app "$away/etc-$app"
  done
}
row() { [ "$(sqlite3 "$1" 'select v from t')" = "$2" ] || fail "$1 does not hold its row"; }
common_is_back() {
  [ "$(mysql -h127.0.0.1 -uu_linkhop -ppw-linkhop -N -e 'select slug from helink_db.links')" = kept ] || fail "the shared database is not back"
  grep -q "public file of linkhop" $W/linkhop/storage/app/public/files/a.txt || fail "LinkHop's file is not back"
  row /home/carawin/apps/pixelhop/data/pixelhop.db pixelhop
  for app in notehop filehop payhop; do row /var/lib/$app/$app.db $app; grep -q "$app-key" /etc/$app/$app.env || fail "$app env"; done
}
backup() { sleep 1; rc=0; sudo -u carawin -H HOP_BACKUP_DIR=/home/carawin/backups/hop bash /repo/scripts/hop-backup.sh "$@" >/tmp/log 2>&1 || rc=$?; A=$(ls -d /home/carawin/backups/hop/hop-2* | tail -1); }
restore() { echo pulihkan | HOP_PASSPHRASE_FILE=/home/carawin/.config/hop/backup-passphrase bash /repo/scripts/hop-restore.sh apply "$1" >/tmp/log 2>&1; }

fill
mkdir -p /home/carawin/.config/hop; echo "long passphrase" > /home/carawin/.config/hop/backup-passphrase; chown -R carawin /home/carawin/.config
cat > /tmp/tg.py <<'P'
from http.server import *
class H(BaseHTTPRequestHandler):
    def do_POST(s):
        print(s.path, s.rfile.read(int(s.headers['content-length'])).decode(), flush=True); s.send_response(200); s.end_headers()
HTTPServer(('127.0.0.1',8999),H).serve_forever()
P
python3 /tmp/tg.py > /tmp/tg.log 2>/dev/null &

# Without the sudo rules the run says what is missing and ends with 3.
backup --no-remote
[ "$rc" = 3 ] || fail "without sudo rules the run ends with $rc"
grep -q "PERINGATAN: hub: storage/app/private" /tmp/log && grep -q "PERINGATAN: imperium: database" /tmp/log || fail "missing parts are not named"

sed -n "/^  cat > \"\$SUDOERS_TMP\" <<'EOF'\$/,/^EOF\$/p" /repo/scripts/tahap0-sudo.sh | sed '1d;$d' > /etc/sudoers.d/hop-backup
chmod 440 /etc/sudoers.d/hop-backup; visudo -cf /etc/sudoers.d/hop-backup >/dev/null || fail "the sudo rules are not valid"
backup --no-remote
[ "$rc" = 0 ] || fail "a complete backup ends with $rc"
[ ! -s /tmp/tg.log ] || fail "a complete backup sent a message"
for f in linkhop/db.sql.gz {hub,linkhop,biohop}/storage-public.tar.gz {hub,biohop}/storage-private.tar.gz imperium/imperium.db; do
  grep -q "\"$f\"" "$A/MANIFEST.json" || fail "$f is not in the manifest"
done
! grep -rlE 'key-of-|(notehop|filehop|payhop|imperium)-key|SECRET_PX|tg-token|pw-(hub|linkhop|biohop)' "$A" || fail "a secret is readable in the archive"
sudo -u carawin -H bash /repo/scripts/hop-restore.sh verify "$A" >/tmp/log 2>&1 || fail "verify refuses the archive"
GOOD=$A; cp -r "$A" /tmp/old

wipe; restore "$GOOD" || fail "restore ended with $?"
common_is_back
for app in hub biohop; do
  grep -q "public file of $app" $W/$app/storage/app/public/files/a.txt || fail "$app: public file"
  grep -q "private file of $app" $W/$app/storage/app/private/shot.png || fail "$app: private file"
  grep -q "key-of-$app" $W/$app/.env || fail "$app: .env"
  [ "$(stat -c '%U %a' $W/$app/storage/app/private)" = "www-data 700" ] || fail "$app: the private folder is open"
  mysql -h127.0.0.1 -u"u_$app" -p"pw-$app" -e 'select 1 from helink_db.links' >/dev/null || fail "$app: database user"
done
[ "$(cat /etc/nginx/sites-enabled/hel.ink.conf)" = "# vhost" ] || fail "the nginx site is not back"
row /var/lib/imperium/imperium.db imperium; grep -q imperium-key /etc/imperium/imperium.env || fail "imperium env"
[ "$(stat -c '%U:%G %a' /etc/imperium/imperium.env)" = "root:imperium 640" ] || fail "imperium env mode"

# The same archive as an older script made it: no hub, BioHop or Imperium in it.
( cd /tmp/old; mkdir /tmp/aside; mv hub biohop imperium /tmp/aside/
  gpg --batch -q --passphrase-file /home/carawin/.config/hop/backup-passphrase -d secrets.tar.gz.gpg | tar -xz
  ln -sf /etc/nginx/sites-available/hel.ink.conf system/nginx-sites-enabled/hel.ink.conf # only the link, as it was
  mv secrets.tar.gz.gpg secrets/{hub,biohop,imperium}.env /tmp/aside/
  tar -cz secrets | gpg --batch --symmetric --passphrase-file /home/carawin/.config/hop/backup-passphrase -o secrets.tar.gz.gpg; mv secrets /tmp/aside/
  python3 -c '
import json,hashlib,os
m=json.load(open("MANIFEST.json")); m["files"]={k:v for k,v in m["files"].items() if os.path.exists(k)}
m["files"]["secrets.tar.gz.gpg"]["sha256"]=hashlib.sha256(open("secrets.tar.gz.gpg","rb").read()).hexdigest(); json.dump(m,open("MANIFEST.json","w"))' )
wipe; restore /tmp/old || fail "an older archive does not restore ($?)"
common_is_back
[ ! -e $W/hub/.env ] && [ ! -e /etc/imperium/imperium.env ] || fail "an older archive made something it does not hold"
grep -q "hub: tidak ada di arsip ini" /tmp/log || fail "the missing parts are not mentioned"

# Somebody is told: when the off-site copy fails (the local part is finished) and when the run stops halfway.
wipe; restore "$GOOD" || fail "second restore"
echo RESTIC_BIN=/bin/false > /home/carawin/.config/hop/backup.env
backup; [ "$rc" = 3 ] || fail "a failed off-site copy ends with $rc"
[ -f "$A/MANIFEST.json" ] || fail "the local part is not finished"
[ "$(wc -l < /tmp/tg.log)" = 1 ] && grep -q "^/bottg-token/sendMessage .*chat_id=42.*Off-site.*message_thread_id=7" /tmp/tg.log || { cat /tmp/tg.log; fail "no single message about the off-site copy"; }
! grep -q tg-token /tmp/log || fail "the bot token is in the log"
mysql -e "ALTER USER 'u_linkhop'@'localhost' IDENTIFIED BY 'changed'"
backup --no-remote; [ "$rc" != 0 ] && [ "$rc" != 3 ] || fail "a run without its database dump ends with $rc"
[ "$(wc -l < /tmp/tg.log)" = 2 ] || fail "nobody is told that the run stopped"
[ ! -e "$A/secrets" ] || fail "readable secrets are left behind"
echo ok
