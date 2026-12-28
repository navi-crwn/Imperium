#!/usr/bin/env bash
# A full backup and restore of invented data for every app, in a container laid out like the server: the script runs as
# carawin with exactly the sudo rules of scripts/tahap0-sudo.sh, the data is taken away, and hop-restore.sh brings it back.
# systemctl, crontab, nginx and the programs are stand-ins that keep state and refuse what the real ones refuse (a unit
# that is not there). Also: an archive from an older script, a restore that is refused, fails or is stopped half way, and
# who is told when a backup fails or is stopped by a signal.
set -euo pipefail
repo=$(cd "$(dirname "$0")/.." && pwd)
if [ "${1:-}" != inside ]; then
  exec docker run --rm --name "${TEST_CONTAINER:-hop-backup-restore-test}" -v "$repo:/repo:ro" "${TEST_IMAGE:-ubuntu:24.04}" bash /repo/tests/test_hop_backup_restore.sh inside
fi

[ -f /.dockerenv ] || { echo "only runs in its container"; exit 1; }
fail() { echo "FAIL: $1"; [ ! -f /tmp/log ] || tail -60 /tmp/log; exit 1; }
export DEBIAN_FRONTEND=noninteractive
command -v mariadbd-safe >/dev/null || { apt-get update && apt-get install -y --no-install-recommends mariadb-server sqlite3 gnupg sudo curl python3 git ca-certificates procps; } >/tmp/apt.log 2>&1 || { tail /tmp/apt.log; fail "packages"; }

# ---------- stand-ins ----------
cat > /usr/local/bin/systemctl <<'C'
#!/bin/bash
D=/run/fake-systemd; mkdir -p $D/enabled $D/active; cmd=$1; shift; [ "${1:-}" != --quiet ] || { shift; exec >/dev/null; }; rc=0
case "$cmd" in daemon-reload|reload|restart) exit 0;; esac
for u in "$@"; do
  case "$u" in *.service|*.timer) ;; *) u=$u.service;; esac
  f=/etc/systemd/system/$u
  case "$cmd" in
    cat) [ -f "$f" ] || exit 1; echo "# $f"; cat "$f"; for x in "$f".d/*.conf; do [ ! -f "$x" ] || { echo; echo "# $x"; cat "$x"; }; done;;
    is-enabled) [ -e "$D/enabled/$u" ] && echo enabled || { echo disabled; rc=1; };;
    is-active) [ -e "$D/active/$u" ] && echo active || { echo inactive; rc=3; };;
    enable) [ -f "$f" ] && : > "$D/enabled/$u" || { echo "Failed to enable unit: Unit file $u does not exist." >&2; rc=1; };;
    start) echo "start $u" >> $D/log; prog=$(sed -n 's/^ExecStart=\([^ ]*\).*/\1/p' "$f" 2>/dev/null)
      if [ ! -f "$f" ]; then echo "Failed to start $u: Unit $u not found." >&2; rc=5
      elif [ -n "$prog" ] && [ ! -x "$prog" ]; then rc=1; else : > "$D/active/$u"; fi;;
    stop) echo "stop $u" >> $D/log; rm -f "$D/active/$u";;
  esac
done
exit $rc
C
cat > /usr/bin/crontab <<'C'
#!/bin/bash
D=/var/spool/fake-cron; u=$(id -un); [ "$1" != -u ] || { u=$2; shift 2; }
if [ "$1" = -l ]; then [ -f $D/$u ] && cat $D/$u || { echo "no crontab for $u" >&2; exit 1; }; else cp "$1" $D/$u && chmod 644 $D/$u; fi
C
mkdir -p /var/spool/fake-cron; chmod 1777 /var/spool/fake-cron
printf '#!/bin/sh\n[ ! -e /tmp/nginx-refuses ] || { echo "nginx: [emerg] no such file" >&2; exit 1; }\n' > /usr/local/bin/nginx
printf '#!/bin/sh\necho "$*" >> /tmp/php.log\n' > /usr/local/bin/php
printf '#!/bin/sh\n[ ! -e /tmp/slow ] || { [ -t 0 ] || case "$*" in helink_db) touch /tmp/importing; sleep 30;; esac; }\nexec /usr/bin/mysql "$@"\n' > /usr/local/bin/mysql
chmod +x /usr/local/bin/* /usr/bin/crontab; : > /tmp/php.log; chmod 666 /tmp/php.log
cat > /tmp/web.py <<'P'
# Every app's page; /tmp/down-<port> makes one answer 503. The page of LinkHop's queue has two ways to say that nothing
# has run yet: 503 (/tmp/queue-503), and in older versions 200 with "stale" (/tmp/queue-stale).
import os, threading
from http.server import *
class H(BaseHTTPRequestHandler):
    def do_GET(s):
        q = s.path == "/health/queue"
        s.send_response(503 if os.path.exists("/tmp/down-%d" % s.server.server_port) or q and os.path.exists("/tmp/queue-503") else 200); s.end_headers()
        if q: s.wfile.write(b'{"status":"stale"}' if os.path.exists("/tmp/queue-stale") else b'{"status":"ok"}')
    def log_message(*a): pass
for p in (80, 8080, 8090, 8095, 8106, 8100):
    threading.Thread(target=ThreadingHTTPServer(("127.0.0.1", p), H).serve_forever).start()
P
python3 /tmp/web.py >/dev/null 2>&1 &
useradd -m -s /bin/bash carawin; usermod -aG www-data carawin
mkdir -p /run/mysqld && chown mysql /run/mysqld; (mariadbd-safe >/dev/null 2>&1 &)
for _ in $(seq 60); do mysqladmin ping >/dev/null 2>&1 && break; sleep 0.5; done

W=/var/www/helink; SD=/run/fake-systemd; mkdir -p $SD/enabled $SD/active
PW='pw#lh "q$1\x'; PW_ENV='"pw#lh \"q\$1\\x"' # what set_env writes for it
unit() { printf '[Service]\nExecStart=%s\n%s' "$2" "${3-[Install]
WantedBy=multi-user.target
}" > /etc/systemd/system/$1; }
code() { for app in hub linkhop biohop; do mkdir -p $W/$app/storage/app $W/$app/bootstrap/cache $W/$app/vendor $W/$app/public; touch $W/$app/artisan $W/$app/vendor/autoload.php; done; }
fill() {
  code
  for app in hub linkhop biohop; do
    mkdir -p $W/$app/storage/app/public/files $W/$app/storage/app/private
    echo "public file of $app" > $W/$app/storage/app/public/files/a.txt
    echo "private file of $app" > $W/$app/storage/app/private/shot.png
    printf 'APP_KEY=base64:key-of-%s\nAPP_URL=http://%s.test\nDB_HOST=127.0.0.1\nDB_PORT=3306\nDB_DATABASE=helink_db\nDB_USERNAME=u_%s\nDB_PASSWORD=%s\n' $app $app $app "$([ $app = linkhop ] && echo "$PW_ENV" || echo "pw-$app")" > $W/$app/.env
    chown -R www-data:www-data $W/$app; chmod 640 $W/$app/.env; chmod 700 $W/$app/storage/app/private
    unit $app-queue.service /usr/local/bin/php
  done
  /usr/bin/mysql <<S
CREATE DATABASE helink_db; CREATE TABLE helink_db.links (slug TEXT); INSERT INTO helink_db.links VALUES ('kept');
CREATE USER 'u_linkhop'@'localhost' IDENTIFIED BY 'pw#lh "q\$1\\\\x'; GRANT ALL ON helink_db.* TO 'u_linkhop'@'localhost';
S
  P=/home/carawin/apps/pixelhop; mkdir -p $P/data/images
  sqlite3 $P/data/pixelhop.db "create table t(v); insert into t values('pixelhop')"; echo img > $P/data/images/1; echo SECRET_PX=px > $P/pixelhop.env
  printf '#!/bin/sh\necho 1.0\n' > $P/pixelhop; chmod +x $P/pixelhop
  chown -R carawin:carawin /home/carawin; unit pixelhop.service $P/pixelhop; unit pixelhop-ai.service /usr/local/bin/pixelhop-ai
  printf '#!/bin/sh\n' > /usr/local/bin/pixelhop-ai
  for app in notehop filehop payhop imperium; do
    id $app >/dev/null 2>&1 || useradd -r $app
    mkdir -p /var/lib/$app /etc/$app; sqlite3 /var/lib/$app/$app.db "create table t(v); insert into t values('$app')"
    printf 'KEY_OF=%s-key\n' $app > /etc/$app/$app.env
    chown -R $app:$app /var/lib/$app; chmod 750 /var/lib/$app; chown root:$app /etc/$app/$app.env; chmod 640 /etc/$app/$app.env
    printf '#!/bin/sh\n[ "$1" = backup ] && exec sqlite3 "$3" ".backup $4"\necho %s 1.0\n' $app > /usr/local/bin/$app
    unit $app.service /usr/local/bin/$app
  done
  chmod +x /usr/local/bin/*
  echo 'PAYHOP_ADDR=127.0.0.1:8106' >> /etc/payhop/payhop.env
  unit notehop-backup.service /usr/local/lib/notehop/backup.sh ""; unit notehop-backup.timer "" ; mkdir -p /usr/local/lib/notehop; echo "#!/bin/sh" > /usr/local/lib/notehop/backup.sh; chmod +x /usr/local/lib/notehop/backup.sh
  unit hub-schedule.service "/usr/local/bin/php $W/hub/artisan schedule:run" ""; unit hub-schedule.timer "" # a name no list knows
  unit unrelated.service /usr/bin/true
  mkdir -p /etc/systemd/system/imperium.service.d; printf '[Service]\nEnvironment=DROP=in\n' > /etc/systemd/system/imperium.service.d/x.conf
  systemctl enable {hub,linkhop,biohop}-queue pixelhop pixelhop-ai notehop filehop payhop imperium notehop-backup.timer hub-schedule.timer unrelated
  systemctl start {hub,linkhop,biohop}-queue pixelhop notehop filehop payhop imperium notehop-backup.timer hub-schedule.timer unrelated # pixelhop-ai is off
  echo "3 3 * * * /home/carawin/nightly.sh" > /var/spool/fake-cron/carawin; echo "* * * * * php artisan schedule:run" > /var/spool/fake-cron/www-data
  echo "#!/bin/sh" > /home/carawin/nightly.sh
  printf 'IMPERIUM_TELEGRAM_TOKEN=tg-token\nIMPERIUM_TELEGRAM_CHAT=42\nIMPERIUM_TELEGRAM_THREAD=7\nIMPERIUM_TELEGRAM_API=http://127.0.0.1:8999\n' >> /etc/imperium/imperium.env
  mkdir -p /etc/nginx/{sites-enabled,sites-available,snippets,conf.d}; echo "# vhost" > /etc/nginx/sites-available/hel.ink.conf; ln -s /etc/nginx/sites-available/hel.ink.conf /etc/nginx/sites-enabled/
  echo "# snippet" > /etc/nginx/snippets/hop-laravel.conf; echo "# zones" > /etc/nginx/conf.d/rate-limits.conf
}
# The new server: code, programs and users are there; data, settings and units are not. The old ones move aside, nothing is removed.
wipe() {
  local app away; away=$(mktemp -d /tmp/away.XXXXXX)
  /usr/bin/mysql -e "DROP DATABASE IF EXISTS helink_db; DROP USER IF EXISTS 'u_linkhop'@'localhost'; DROP USER IF EXISTS 'u_hub'@'localhost'; DROP USER IF EXISTS 'u_biohop'@'localhost';"
  mv /etc/nginx "$away/nginx"; mkdir -p /etc/nginx; mv /etc/systemd/system "$away/system"; mkdir -p /etc/systemd/system
  mv $SD "$away/state"; mkdir -p $SD/enabled $SD/active; mv /var/spool/fake-cron "$away/cron"; mkdir -m 1777 /var/spool/fake-cron
  mv /var/www/helink "$away/www"; mv /home/carawin/apps/pixelhop/data "$away/pixelhop"; mv /home/carawin/apps/pixelhop/pixelhop.env "$away/"
  [ ! -d /usr/local/lib/notehop ] || mv /usr/local/lib/notehop "$away/lib-notehop-scripts"
  code
  for app in notehop filehop payhop imperium; do
    [ ! -d /var/lib/$app ] || mv /var/lib/$app "$away/lib-$app"
    [ ! -d /etc/$app ] || mv /etc/$app "$away/etc-$app"
  done
}
row() { [ "$(sqlite3 "$1" 'select v from t')" = "$2" ] || fail "$1 does not hold its row"; }
db_as() { printf '[client]\nuser="u_%s"\npassword=%s\nhost=127.0.0.1\n' "$1" "$([ "$1" = linkhop ] && echo "'pw#lh \"q\$1\\\\x'" || echo "pw-$1")" > /tmp/as.cnf; /usr/bin/mysql --defaults-file=/tmp/as.cnf -N -e "$2"; }
common_is_back() {
  [ "$(db_as linkhop 'select slug from helink_db.links')" = kept ] || fail "the shared database is not back, or LinkHop cannot open it"
  grep -q "public file of linkhop" $W/linkhop/storage/app/public/files/a.txt || fail "LinkHop's file is not back"
  row /home/carawin/apps/pixelhop/data/pixelhop.db pixelhop
  for app in notehop filehop payhop; do row /var/lib/$app/$app.db $app; grep -q "$app-key" /etc/$app/$app.env || fail "$app env"; done
}
RUNNING="biohop-queue.service filehop.service hub-queue.service hub-schedule.timer imperium.service linkhop-queue.service notehop-backup.timer notehop.service payhop.service pixelhop.service"
active() { ls $SD/active | paste -sd' '; }
backup() { sleep 1; rc=0; sudo -u carawin -H HOP_BACKUP_DIR=/home/carawin/backups/hop bash /repo/scripts/hop-backup.sh "$@" >/tmp/log 2>&1 || rc=$?; A=$(ls -d /home/carawin/backups/hop/hop-2* | tail -1); }
restore() { rc=0; echo pulihkan | HOP_RESTORE_SETTLE=0 HOP_RESTORE_WAIT=${WAIT-6} bash /repo/scripts/hop-restore.sh apply "$1" >/tmp/log 2>&1 || rc=$?; }
said() { grep -qF -- "$1" /tmp/log || fail "it does not say: $1"; }
finished() { ! grep -q "Selesai" /tmp/log || fail "it says Selesai"; }
recheck() { python3 -c '
import json,hashlib,os,sys
m=json.load(open("MANIFEST.json")); m["files"]={k:dict(v,sha256=hashlib.sha256(open(k,"rb").read()).hexdigest()) for k,v in m["files"].items() if os.path.exists(k)}; json.dump(m,open("MANIFEST.json","w"))'; }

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
messages() { wc -l < /tmp/tg.log; }

# ---------- backup ----------
# Without the sudo rules the run says what is missing and ends with 3.
backup --no-remote
[ "$rc" = 3 ] || fail "without sudo rules the run ends with $rc"
said "PERINGATAN: hub: storage/app/private"; said "PERINGATAN: imperium: database"; said "PERINGATAN: crontab www-data"

sed -n "/^  cat > \"\$SUDOERS_TMP\" <<'EOF'\$/,/^EOF\$/p" /repo/scripts/tahap0-sudo.sh | sed '1d;$d' > /etc/sudoers.d/hop-backup
chmod 440 /etc/sudoers.d/hop-backup; visudo -cf /etc/sudoers.d/hop-backup >/dev/null || fail "the sudo rules are not valid"
backup --no-remote
[ "$rc" = 0 ] || fail "a complete backup ends with $rc"
[ "$(messages)" = 0 ] || fail "a complete backup sent a message"
for f in linkhop/db.sql.gz {hub,linkhop,biohop}/storage-public.tar.gz {hub,biohop}/storage-private.tar.gz imperium/imperium.db system/crontab-{carawin,www-data}.txt \
  system/{hub,linkhop,biohop}-queue.unit system/pixelhop-ai.unit system/notehop-backup.timer.unit system/hub-schedule.timer.unit system/nginx-snippets/hop-laravel.conf system/nginx-conf.d/rate-limits.conf system/lib-notehop/backup.sh; do
  grep -q "\"$f\"" "$A/MANIFEST.json" || fail "$f is not in the manifest"
done
[ ! -e "$A/system/unrelated.unit" ] || fail "a unit of something else is in the archive"
! grep -rlE 'key-of-|(notehop|filehop|payhop|imperium)-key|SECRET_PX|tg-token|pw-(hub|biohop)|pw#lh' "$A" || fail "a secret is readable in the archive"
sudo -u carawin -H bash /repo/scripts/hop-restore.sh verify "$A" >/tmp/log 2>&1 || fail "verify refuses the archive"
GOOD=$A; cp -r "$A" /tmp/old

# ---------- restore on a new server ----------
wipe; restore "$GOOD"; [ "$rc" = 0 ] || fail "restore ended with $rc"
said "Selesai, semuanya pulih"; common_is_back
for app in hub biohop; do
  grep -q "public file of $app" $W/$app/storage/app/public/files/a.txt || fail "$app: public file"
  grep -q "private file of $app" $W/$app/storage/app/private/shot.png || fail "$app: private file"
  grep -q "key-of-$app" $W/$app/.env || fail "$app: .env"
  [ "$(stat -c '%U %a' $W/$app/storage/app/private)" = "www-data 700" ] || fail "$app: the private folder is open"
  db_as $app 'select 1 from helink_db.links' >/dev/null || fail "$app: database user"
done
[ "$(cat /etc/nginx/sites-enabled/hel.ink.conf)" = "# vhost" ] || fail "the nginx site is not back"
[ -f /etc/nginx/snippets/hop-laravel.conf ] && [ -f /etc/nginx/conf.d/rate-limits.conf ] || fail "the parts the nginx site includes are not back"
row /var/lib/imperium/imperium.db imperium; grep -q imperium-key /etc/imperium/imperium.env || fail "imperium env"
[ "$(stat -c '%U:%G %a' /etc/imperium/imperium.env)" = "root:imperium 640" ] || fail "imperium env mode"
[ "$(active)" = "$RUNNING" ] || fail "running now: $(active)"
[ "$(ls $SD/enabled | paste -sd' ')" = "biohop-queue.service filehop.service hub-queue.service hub-schedule.timer imperium.service linkhop-queue.service notehop-backup.timer notehop.service payhop.service pixelhop-ai.service pixelhop.service" ] || fail "enabled now: $(ls $SD/enabled)"
grep -q DROP=in /etc/systemd/system/imperium.service && [ -x /usr/local/lib/notehop/backup.sh ] || fail "a unit's drop-in or script is not back"
grep -q schedule:run /var/spool/fake-cron/www-data && grep -q nightly /var/spool/fake-cron/carawin || fail "the crontabs are not back"
grep -q "biohop/artisan config:cache" /tmp/php.log || fail "the settings cache was not renewed"

# ---------- restore over a running server (back after a failed update) ----------
# A newer database password, a table and a row that the archive does not know, and a service of its own.
/usr/bin/mysql -e "ALTER USER 'u_linkhop'@'localhost' IDENTIFIED BY 'newer'; ALTER USER 'u_hub'@'localhost' IDENTIFIED BY 'newer'; CREATE TABLE helink_db.newer (x INT); INSERT INTO helink_db.links VALUES ('later')"
unit queue-worker.service /usr/local/bin/php; systemctl start queue-worker
restore "$GOOD"; [ "$rc" = 0 ] || fail "restore over a running server ended with $rc"
common_is_back; db_as hub 'select 1' >/dev/null || fail "the hub cannot open the database after its password changed"
[ -z "$(/usr/bin/mysql -N -e "SHOW TABLES IN helink_db LIKE 'newer'")" ] || fail "a table of the newer version is left"
SAFE=$(ls -d /root/hop-sebelum-pulih-* | tail -1)
gunzip -c "$SAFE/helink_db.sql.gz" | grep -q "'later'" && [ -f "$SAFE/var/lib/notehop/notehop.db" ] || fail "no copy of what was there before"
[ "$(stat -c %a "$SAFE")" = 700 ] || fail "that copy is open to others"
[ "$(active)" = "$RUNNING queue-worker.service" ] || fail "running now: $(active)"

# ---------- refused: nothing is stopped or changed ----------
rm $W/biohop/artisan; : > $SD/log; before=$(md5sum $W/hub/.env)
restore "$GOOD"; [ "$rc" = 1 ] || fail "a missing clone ends with $rc"
said "biohop: kodenya belum ada di $W/biohop. git clone https://github.com/navi-crwn/BioHop"; said "Belum ada yang dihentikan atau diubah"; said "hop-restore.sh apply $GOOD"; finished
[ ! -s $SD/log ] && [ "$before" = "$(md5sum $W/hub/.env)" ] || fail "something was stopped or changed"
touch $W/biohop/artisan

# ---------- a part fails: the rest goes on, and the end says what is missing ----------
cp -r "$GOOD" /tmp/bad; (cd /tmp/bad; { gunzip -c linkhop/db.sql.gz | head -20; echo "THIS IS NOT SQL;"; } | gzip > x; mv x linkhop/db.sql.gz; recheck)
/usr/bin/mysql -e "INSERT INTO helink_db.links VALUES ('mine')"
restore /tmp/bad; [ "$rc" = 1 ] || fail "a refused import ends with $rc"
finished; said "GAGAL: database: impor ke helink_db berhenti"; said "gunzip -c /root/hop-sebelum-pulih-"; said "layanan: hub-queue.service sengaja tidak dinyalakan"
said "Layanan yang sekarang TIDAK jalan: biohop-queue.service hub-queue.service hub-schedule.timer linkhop-queue.service queue-worker.service"; said "sudo systemctl start biohop-queue.service"; said "BELUM selesai"
[ "$(active)" = "filehop.service imperium.service notehop-backup.timer notehop.service payhop.service pixelhop.service" ] || fail "running now: $(active)"
# Refused a second time: the printed way back is the copy from before the first try, not the half database it left.
restore /tmp/bad; [ "$rc" = 1 ] || fail "a second refused import ends with $rc"
back=$(sed -n 's/.*Kembali ke isi sebelumnya: \(gunzip .*\) | sudo mysql helink_db$/\1/p' /tmp/log)
$back | grep -q "'mine'" || fail "the way back after a second refused import is not the good copy: $back"
said "Keadaan sebelum pemulihan yang pertama (.env, database, unit) ada di $(dirname "${back##* }")"; said "Isi tepat sebelum percobaan ini, mungkin setengah jadi"
restore "$GOOD"; [ "$rc" = 0 ] || fail "the same again with a good archive ends with $rc"
[ ! -e /var/lib/hop-restore.awal ] && [ ! -e /var/lib/hop-restore.impor ] && [ ! -e /var/lib/hop-restore.berhenti ] || fail "a finished restore leaves its notes behind"
common_is_back; [ "$(active)" = "$RUNNING queue-worker.service" ] || fail "running after the second try: $(active)"

# A program that is not there, a page that does not answer, nginx that refuses: each is named and the end is not 0.
mv /usr/local/bin/payhop /tmp/payhop.away; restore "$GOOD"; [ "$rc" = 1 ] || fail "a missing program ends with $rc"
finished; said "payhop: program /usr/local/bin/payhop belum ada. Versi saat backup: payhop 1.0"; mv /tmp/payhop.away /usr/local/bin/payhop
touch /tmp/down-8090; WAIT=1 restore "$GOOD"; [ "$rc" = 1 ] || fail "a page with an error ends with $rc"
finished; said "halaman: notehop menjawab 503"; rm /tmp/down-8090
# LinkHop's queue says 200 only after a job that runs every two minutes: that is waited for, and the wait is explained.
WAIT="" restore "$GOOD"; [ "$rc" = 0 ] || fail "restore with the usual wait ends with $rc"
said "paling lama 180 detik"
touch /tmp/queue-503; (sleep 12; rm /tmp/queue-503) & WAIT=60 restore "$GOOD"; [ "$rc" = 0 ] || fail "a queue that starts later ends with $rc"
said "masih menunggu"; said "antrean-linkhop baru menjawab 200 setelah"; said "Selesai, semuanya pulih"
touch /tmp/queue-stale; WAIT=1 restore "$GOOD"; [ "$rc" = 1 ] || fail "a queue that says stale ends with $rc"
finished; said "halaman: antrean-linkhop menjawab 503"; said "sudo crontab -u www-data -l"; rm /tmp/queue-stale
touch /tmp/nginx-refuses; restore "$GOOD"; [ "$rc" = 1 ] || fail "a refused nginx setup ends with $rc"
finished; said "nginx: nginx -t menolak"; rm /tmp/nginx-refuses

# ---------- stopped half way ----------
touch /tmp/slow; rm -f /tmp/importing /tmp/rc
(rc=0; echo pulihkan | HOP_RESTORE_SETTLE=0 bash /repo/scripts/hop-restore.sh apply "$GOOD" >/tmp/log 2>&1 || rc=$?; echo $rc > /tmp/rc) &
for _ in $(seq 100); do [ ! -e /tmp/importing ] || break; sleep 0.2; done
[ -z "$(active)" ] || fail "still running during the import: $(active)"
pkill -TERM -f 'hop-restore.sh apply'; pkill -TERM sleep || true
for _ in $(seq 50); do [ ! -s /tmp/rc ] || break; sleep 0.2; done
rm /tmp/slow; [ "$(cat /tmp/rc)" = 1 ] || fail "a stopped restore ends with $(cat /tmp/rc)"
finished; said 'BERHENTI di langkah "database"'; said "database: belum dikerjakan atau berhenti di tengah"; said "imperium: belum dikerjakan atau berhenti di tengah"
said "Layanan yang sekarang TIDAK jalan: biohop-queue.service filehop.service"; said "hop-restore.sh apply $GOOD"
restore "$GOOD"; [ "$rc" = 0 ] || fail "again after a stop ends with $rc"
common_is_back; [ "$(active)" = "$RUNNING queue-worker.service" ] || fail "running after a stop and a second try: $(active)"

# ---------- the same archive as an older script made it: no hub, BioHop or Imperium in it, no list of units ----------
( cd /tmp/old; mkdir /tmp/aside; mv hub biohop imperium system/units.txt system/nginx-snippets system/nginx-conf.d system/{hub,biohop}-*.unit system/imperium.unit /tmp/aside/
  gpg --batch -q --passphrase-file /home/carawin/.config/hop/backup-passphrase -d secrets.tar.gz.gpg | tar -xz
  ln -sf /etc/nginx/sites-available/hel.ink.conf system/nginx-sites-enabled/hel.ink.conf # only the link, as it was
  mv secrets.tar.gz.gpg secrets/{hub,biohop,imperium}.env /tmp/aside/
  tar -cz secrets | gpg --batch --symmetric --passphrase-file /home/carawin/.config/hop/backup-passphrase -o secrets.tar.gz.gpg; mv secrets /tmp/aside/; recheck )
wipe; restore /tmp/old; [ "$rc" = 3 ] || fail "an older archive ends with $rc"
finished; common_is_back
[ ! -e $W/hub/.env ] && [ ! -e /etc/imperium/imperium.env ] || fail "an older archive made something it does not hold"
said "hub: tidak ada di arsip ini"; said "imperium: tidak ada di arsip ini"; said "nginx: hel.ink.conf hanya tautan"
[ "$(active)" = "filehop.service linkhop-queue.service notehop-backup.timer notehop.service payhop.service pixelhop-ai.service pixelhop.service" ] || fail "running from an older archive: $(active)"

# ---------- somebody is told ----------
wipe; restore /tmp/bad; [ "$rc" = 1 ] || fail "a refused import on a new server ends with $rc"
! grep -q "Kembali ke isi sebelumnya" /tmp/log || fail "a way back to a database that never was there"
restore /tmp/bad; said "Sebelum pemulihan yang pertama, database helink_db belum ada di server ini."
! grep -q "Kembali ke isi sebelumnya" /tmp/log || fail "the half database of the first try is called the state before"
wipe; restore "$GOOD"; [ "$rc" = 0 ] || fail "last restore ends with $rc"
echo RESTIC_BIN=/bin/false > /home/carawin/.config/hop/backup.env
backup; [ "$rc" = 3 ] || fail "a failed off-site copy ends with $rc"
[ -f "$A/MANIFEST.json" ] || fail "the local part is not finished"
[ "$(messages)" = 1 ] && grep -q "^/bottg-token/sendMessage .*chat_id=42.*Off-site.*message_thread_id=7" /tmp/tg.log || { cat /tmp/tg.log; fail "no single message about the off-site copy"; }
! grep -q tg-token /tmp/log || fail "the bot token is in the log"
/usr/bin/mysql -e "ALTER USER 'u_linkhop'@'localhost' IDENTIFIED BY 'changed'"
backup --no-remote; [ "$rc" != 0 ] && [ "$rc" != 3 ] || fail "a run without its database dump ends with $rc"
[ "$(messages)" = 2 ] || fail "nobody is told that the run stopped"
[ ! -e "$A/secrets" ] || fail "readable secrets are left behind"
restore "$GOOD"; [ "$rc" = 0 ] || fail "restore before the signals ends with $rc"

# Stopped by a signal while the secrets are still readable (a tar that waits): told once, nothing readable left.
mv /usr/bin/sqlite3 /usr/bin/sqlite3.real
printf '#!/bin/sh\ncase "$*" in *payhop*) [ ! -e /tmp/hold ] || { touch /tmp/holding; sleep 20; };; esac\nexec /usr/bin/sqlite3.real "$@"\n' > /usr/bin/sqlite3; chmod +x /usr/bin/sqlite3
held() {  # signal ["child stays"]
  sleep 1; touch /tmp/hold; rm -f /tmp/holding /tmp/rc
  (rc=0; sudo -u carawin -H HOP_BACKUP_DIR=/home/carawin/backups/hop bash /repo/scripts/hop-backup.sh --no-remote >/tmp/log 2>&1 || rc=$?; echo $rc > /tmp/rc) &
  for _ in $(seq 100); do [ ! -e /tmp/holding ] || break; sleep 0.2; done
  A=$(ls -d /home/carawin/backups/hop/hop-2* | tail -1); [ -s "$A/secrets/hub.env" ] || fail "the run is not where the test wants it"
  pkill "-$1" -u carawin -f 'bash /repo/scripts/hop-backup.sh'; [ -n "${2:-}" ] || pkill -TERM sleep || true; rm /tmp/hold
  for _ in $(seq 50); do [ ! -s /tmp/rc ] || break; sleep 0.2; done
}
n=2
for s in TERM HUP; do
  held $s; n=$((n + 1)); [ "$(messages)" = $n ] || fail "nobody is told about a run stopped by $s"
  said "BERHENTI dengan kode"; [ ! -e "$A/secrets" ] || fail "$s leaves readable secrets behind"
done
# The child of the killed run is still working when the next one starts: it does not hold the lock.
held KILL "child stays"; [ "$(messages)" = $n ] || fail "a killed run cannot tell anything"
pgrep -u payhop sleep >/dev/null || fail "the child of the killed run is gone, so this tests nothing"
HALF=$A; backup --no-remote; [ "$rc" = 3 ] || fail "the run after a killed one ends with $rc"
[ "$(messages)" = $((n + 1)) ] && tail -1 /tmp/tg.log | grep -q "$(basename "$HALF")" || fail "the next run does not tell about the killed one"
[ ! -e "$HALF/secrets" ] || fail "the next run leaves the readable secrets of the killed one"
backup --no-remote; [ "$rc" = 0 ] || fail "the killed run is told about twice ($rc)"

# Off-site storage that never answers: each step has a time limit, the run goes on, says which step it was, and the next run starts.
cat > /tmp/restic <<'C'
#!/bin/sh
echo "$1" >> /tmp/restic.log
case "$1" in backup) [ ! -e /tmp/hang ] || { touch /tmp/hanging; sleep 60; };; snapshots) echo '[{"time":"2026-01-02T03:04:05Z","short_id":"abcd1234","tags":["hop"]}]';; esac
C
chmod 755 /tmp/restic; : > /tmp/restic.log; chmod 666 /tmp/restic.log; echo RESTIC_BIN=/tmp/restic > /home/carawin/.config/hop/backup.env
old=/home/carawin/backups/hop/hop-20200101-000000; sudo -u carawin sh -c "mkdir $old; touch $old/dilaporkan; touch -d '40 days ago' $old"
touch /tmp/hang; n=$(messages)
sleep 1; rc=0; t=$SECONDS; sudo -u carawin -H HOP_BACKUP_DIR=/home/carawin/backups/hop HOP_BACKUP_REMOTE_LIMIT=3s bash /repo/scripts/hop-backup.sh >/tmp/log 2>&1 || rc=$?
[ "$rc" = 3 ] && [ $((SECONDS - t)) -lt 40 ] || fail "off-site storage that hangs: $rc after $((SECONDS - t)) seconds"
said "Off-site: restic backup belum selesai setelah 3s dan dihentikan"; [ "$(messages)" = $((n + 1)) ] || fail "nobody is told about it"
[ ! -e "$old" ] || fail "old local folders stay when the off-site storage hangs"
grep -qx unlock /tmp/restic.log || fail "the lock of a dead restic is never removed"

# Killed in the off-site step, when the manifest is already there: the next run tells it, once.
sleep 1; rm -f /tmp/hanging; (sudo -u carawin -H HOP_BACKUP_DIR=/home/carawin/backups/hop bash /repo/scripts/hop-backup.sh >/tmp/log 2>&1 || true) &
for _ in $(seq 200); do [ ! -e /tmp/hanging ] || break; sleep 0.2; done
HALF=$(ls -d /home/carawin/backups/hop/hop-2* | tail -1); [ -f "$HALF/MANIFEST.json" ] || fail "the run is not in the off-site step"
pkill -KILL -u carawin -f 'bash /repo/scripts/hop-backup.sh'; rm /tmp/hang; n=$(messages)
backup; [ "$rc" = 3 ] || fail "the run after one killed in the off-site step ends with $rc"
said "$(basename "$HALF") berhenti tanpa sempat memberi kabar; arsip lokalnya lengkap"; [ "$(messages)" = $((n + 1)) ] || fail "no message about it"
backup; [ "$rc" = 0 ] || fail "it is told twice ($rc)"

# Two at the same time: the second one leaves and says so, also in Telegram.
n=$(messages)
( flock 9; rc=0; sudo -u carawin -H HOP_BACKUP_DIR=/home/carawin/backups/hop bash /repo/scripts/hop-backup.sh --no-remote >/tmp/log 2>&1 || rc=$?; [ "$rc" = 1 ] || fail "a second run at the same time ends with $rc" ) 9>/home/carawin/backups/hop/.lock
said "sedang berjalan"; [ "$(messages)" = $((n + 1)) ] && tail -1 /tmp/tg.log | grep -q "masih+berjalan\|masih%20berjalan" || fail "nobody is told that a run could not start"
rm -f /home/carawin/backups/hop/.lock; touch /home/carawin/backups/hop/.lock; chown root /home/carawin/backups/hop/.lock; chmod 600 /home/carawin/backups/hop/.lock
backup --no-remote; [ "$rc" = 1 ] || fail "a lock of root ends with $rc"
said "tidak bisa ditulis oleh carawin"; [ "$(messages)" = $((n + 2)) ] || fail "nobody is told about a lock of root"
echo ok
