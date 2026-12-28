#!/usr/bin/env bash
# hop-backup v0: satu arsip untuk seluruh keluarga HOP di VPS ini.
#
# Isi: dump MariaDB (dipakai bersama hub, LinkHop dan BioHop), berkas unggahan ketiganya, salinan SQLite PixelHop + gambar,
# salinan SQLite NoteHop, FileHop, PayHop dan Imperium (butuh sudo), semua .env (dienkripsi), vhost nginx, unit systemd,
# crontab, daftar paket, dan MANIFEST.json (versi, commit, checksum).
# Opsional: snapshot restic ke R2 (memakai ~/.config/hop/backup.env).
#
# Pemakaian:  hop-backup.sh [--out DIR] [--no-images] [--no-remote]
# Deploy hop-backup-latest.py sebagai sibling skrip ini di checkout yang sama.
# Helper membutuhkan Python 3.10+; tidak ada dependency tambahan.
# Rahasia tidak pernah dicetak. Jalankan sebagai user carawin.
# Tidak ikut arsip: sertifikat, program (biner dan kode aplikasi; versi dan commit-nya tercatat), dan pengaturan cloudflared.
# Kode keluar: 0 lengkap, 3 selesai tetapi ada yang kurang, selain itu berhenti di tengah.
set -euo pipefail

OUT_ROOT="${HOP_BACKUP_DIR:-$HOME/backups/hop}"
WITH_IMAGES=1; WITH_REMOTE=1
while [ $# -gt 0 ]; do
  case "$1" in
    --out) OUT_ROOT="$2"; shift 2;;
    --no-images) WITH_IMAGES=0; shift;;
    --no-remote) WITH_REMOTE=0; shift;;
    *) echo "argumen tidak dikenal: $1"; exit 2;;
  esac
done
umask 077
mkdir -p "$OUT_ROOT"
exec 9>"$OUT_ROOT/.lock"
flock -n 9 || { echo "hop-backup lain sedang berjalan di $OUT_ROOT; tidak ada yang dikerjakan"; exit 1; }

# Cek sudo credential cache bila tersedia
sudo -v 2>/dev/null || true

if [ -d "/var/www/helink/linkhop" ]; then
  HELINK=/var/www/helink/linkhop
elif [ -d "/var/www/helink/hub" ]; then
  HELINK=/var/www/helink/hub
else
  HELINK=/var/www/helink/shortlink-app
fi
PIXELHOP=/home/carawin/apps/pixelhop
NOTEHOP_DB=/var/lib/notehop/notehop.db
NOTEHOP_ENV=/etc/notehop/notehop.env
FILEHOP_DB=/var/lib/filehop/filehop.db
FILEHOP_ENV=/etc/filehop/filehop.env
PAYHOP_DB=/var/lib/payhop/payhop.db
PAYHOP_ENV=/etc/payhop/payhop.env
IMPERIUM_DB=/var/lib/imperium/imperium.db
IMPERIUM_ENV=/etc/imperium/imperium.env
PASS_FILE="$HOME/.config/hop/backup-passphrase"
KEEP_DAYS="${HOP_BACKUP_KEEP_DAYS:-14}"

STAMP=$(date +%Y%m%d-%H%M%S)
DEST="$OUT_ROOT/hop-$STAMP"
LOG="$DEST/backup.log"
say() { printf '%s %s\n' "$(date +%H:%M:%S)" "$*" | tee -a "$LOG"; }
warn() { say "PERINGATAN: $*"; WARNINGS=$((WARNINGS+1)); PROBLEMS+="- $*"$'\n'; }
WARNINGS=0; PROBLEMS=""; CNF=""; ABSENT=""
# Nilai dari .env seperti yang dibaca aplikasinya: tanpa kutip, dan \" \$ \\ di dalam kutip dua kembali jadi " $ \.
env_val() { sed -n "s/^$2=//p" "$1" 2>/dev/null | tail -1 | sed -E '/^".*"$/{s/^"//;s/"$//;s/\\(["\\$])/\1/g;b
};s/^'"'(.*)'"'$/\1/'; }
# Nilai untuk berkas pengaturan mysql: dalam kutip, supaya # dan spasi di sandi ikut terbaca.
cnf_val() { local v=${1//\\/\\\\}; case "$v" in *\"*) printf "'%s'" "$v";; *) printf '"%s"' "$v";; esac; }

# Satu pesan Telegram bila backup tidak lengkap atau berhenti, memakai bot dan chat yang sudah diatur untuk Imperium.
# Token diberikan ke curl lewat stdin supaya tidak terlihat di daftar proses. Tanpa pengaturan itu: diam.
tell() {
  local conf tok chat thr api
  conf=$(sudo -n /usr/bin/cat "$IMPERIUM_ENV" 2>/dev/null) || { say "Telegram: $IMPERIUM_ENV tidak terbaca, tidak ada pesan"; return 0; }
  conf_val() { printf '%s\n' "$conf" | grep -E "^IMPERIUM_TELEGRAM_$1=" | tail -1 | cut -d= -f2- | sed -e 's/^"//' -e 's/"$//' || true; }
  tok=$(conf_val TOKEN); chat=$(conf_val CHAT); thr=$(conf_val THREAD); api=$(conf_val API)
  [ -n "$tok" ] && [ -n "$chat" ] || { : > "$DEST/dilaporkan"; return 0; }
  printf 'url = "%s/bot%s/sendMessage"\n' "${api:-https://api.telegram.org}" "$tok" \
    | curl -sS -f -o /dev/null -m 20 -K - --data-urlencode "chat_id=$chat" --data-urlencode "text=$1" ${thr:+--data-urlencode "message_thread_id=$thr"} 2>/dev/null \
    && : > "$DEST/dilaporkan" || say "Telegram: pesan tidak terkirim"
}
finish() {
  local rc=$?
  trap - EXIT; set +e
  [ -z "$CNF" ] || rm -f "$CNF"
  if [ "$rc" != 0 ] && [ "$rc" != 3 ]; then
    # Berhenti di tengah (juga oleh sinyal, misalnya server dimatikan): jangan tinggalkan rahasia yang belum sempat dienkripsi.
    [ ! -s "$PASS_FILE" ] || rm -rf "${DEST:?}/secrets" "${DEST:?}/secrets.tar.gz"
    say "BERHENTI dengan kode $rc, arsip ini tidak lengkap"
    tell "🔴 Backup HOP berhenti sebelum selesai (kode $rc) di $(uname -n). Lihat $LOG dan cron.log"$'\n'"$PROBLEMS"
  elif [ "$rc" = 3 ]; then
    tell "🟠 Backup HOP selesai dengan $WARNINGS masalah di $(uname -n):"$'\n'"$PROBLEMS"
  fi
  exit "$rc"
}
trap finish EXIT
# Tanpa ini $? di finish berisi 0 setelah sinyal, jadi run yang dihentikan terlihat seperti run yang beres.
trap 'exit 129' HUP; trap 'exit 130' INT; trap 'exit 143' TERM
mkdir -p "$DEST"/{linkhop,hub,biohop,pixelhop,notehop,filehop,payhop,imperium,system,secrets}

say "hop-backup v0 -> $DEST"

# Run sebelumnya yang mati mendadak (listrik, kill -9) tidak sempat membereskan rahasianya atau memberi kabar.
for d in "$OUT_ROOT"/hop-2*/; do
  d=${d%/}; [ -d "$d" ] && [ "$d" != "$DEST" ] && [ ! -f "$d/MANIFEST.json" ] && [ ! -f "$d/dilaporkan" ] || continue
  age=$(stat -c %Y "$d")
  [ ! -s "$PASS_FILE" ] || rm -rf "$d/secrets" "$d/secrets.tar.gz"
  warn "$(basename "$d") berhenti di tengah tanpa sempat memberi kabar; arsip itu tidak lengkap"
  : > "$d/dilaporkan"; touch -d "@$age" "$d" # umurnya tetap, supaya retensi di bawah tidak menyimpannya lebih lama
done

# ---------- LinkHop (hel.ink): MariaDB + storage publik ----------
if [ -f "$HELINK/.env" ]; then
  say "LinkHop: dump MariaDB"
  CNF=$(mktemp)
  printf '[client]\nuser=%s\npassword=%s\nhost=%s\nport=%s\n' \
    "$(cnf_val "$(env_val "$HELINK/.env" DB_USERNAME)")" "$(cnf_val "$(env_val "$HELINK/.env" DB_PASSWORD)")" \
    "$(env_val "$HELINK/.env" DB_HOST)" "$(env_val "$HELINK/.env" DB_PORT)" > "$CNF"
  mysqldump --defaults-extra-file="$CNF" --single-transaction --quick --routines --triggers \
    --no-tablespaces "$(env_val "$HELINK/.env" DB_DATABASE)" | gzip > "$DEST/linkhop/db.sql.gz"
  say "LinkHop: storage/app/public"
  tar -czf "$DEST/linkhop/storage-public.tar.gz" -C "$HELINK/storage/app" public 2>/dev/null || warn "storage/app/public kosong"
  cp "$HELINK/.env" "$DEST/secrets/linkhop.env"
  git -C "$HELINK" rev-parse HEAD > "$DEST/linkhop/git-commit.txt" 2>/dev/null || true
else
  warn "LinkHop .env tidak ditemukan, dilewati"
fi

# ---------- hub dan BioHop: berkas unggahan + .env (databasenya bersama, sudah di dump di atas) ----------
# storage/app/private milik www-data (0700; isinya gambar masukan pengguna), jadi dibaca lewat sudo: perintah persis ini ada di sudoers.
# LinkHop tidak ikut bagian private: di sana hanya ada arsip backup lamanya sendiri.
backup_laravel() {  # slug
  local slug=$1 dir="/var/www/helink/$1"
  [ "$dir" != "$HELINK" ] || { backup_private "$slug" "$dir" linkhop; return 0; }
  [ "$HELINK" = /var/www/helink/linkhop ] || return 0 # susunan lama: satu aplikasi untuk semuanya
  [ -d "$dir" ] || { warn "$slug: folder $dir tidak ada, dilewati"; return 0; }
  say "$slug: .env dan storage/app"
  cp "$dir/.env" "$DEST/secrets/$slug.env" 2>/dev/null || { rm -f "$DEST/secrets/$slug.env"; warn "$slug: .env tidak terbaca"; }
  tar -czf "$DEST/$slug/storage-public.tar.gz" -C "$dir/storage/app" public 2>/dev/null \
    || warn "$slug: storage/app/public tidak terbaca lengkap"
  backup_private "$slug" "$dir" "$slug"
  git -C "$dir" rev-parse HEAD > "$DEST/$slug/git-commit.txt" 2>/dev/null || rm -f "$DEST/$slug/git-commit.txt"
}
backup_private() {  # slug folder-app folder-arsip
  local slug=$1 dir=$2 out="$DEST/$3/storage-private.tar.gz"
  [ -d "$dir/storage/app/private" ] || return 0
  sudo -n -u www-data /usr/bin/tar -czf - -C "$dir/storage/app" private > "$out" 2>/dev/null \
    || { [ -s "$out" ] || rm -f "$out"; warn "$slug: storage/app/private tidak tercadangkan (jalankan scripts/tahap0-sudo.sh langkah 1)"; }
}
backup_laravel hub
backup_laravel biohop

# ---------- PixelHop: SQLite + gambar ----------
if [ -f "$PIXELHOP/data/pixelhop.db" ]; then
  say "PixelHop: salinan SQLite (online backup)"
  python3 -I -c "import sqlite3,sys; sqlite3.connect(sys.argv[1]).backup(sqlite3.connect(sys.argv[2]))" \
    "$PIXELHOP/data/pixelhop.db" "$DEST/pixelhop/pixelhop.db"
  if [ "$WITH_IMAGES" = 1 ]; then
    say "PixelHop: gambar (tanpa varian cache)"
    tar -czf "$DEST/pixelhop/images.tar.gz" -C "$PIXELHOP/data" --exclude='images/variants' images
  fi
  cp "$PIXELHOP/pixelhop.env" "$DEST/secrets/pixelhop.env"
  cp "$PIXELHOP"/*.service "$DEST/system/" 2>/dev/null || true
  "$PIXELHOP/pixelhop" version > "$DEST/pixelhop/version.txt" 2>/dev/null || true
else
  warn "PixelHop DB tidak ditemukan, dilewati"
fi

# ---------- NoteHop: butuh sudo (user notehop memiliki /var/lib/notehop) ----------
# sudoers /etc/sudoers.d/hop-backup hanya mengizinkan perintah persis ini (tanpa password)
if sudo -n -u notehop /usr/local/bin/notehop backup -db "$NOTEHOP_DB" /tmp/hop-notehop-$STAMP.db 2>/dev/null; then
  say "NoteHop: salinan SQLite lewat notehop backup"
  sudo -n /usr/bin/mv /tmp/hop-notehop-$STAMP.db "$DEST/notehop/notehop.db" \
    && sudo -n /usr/bin/chown carawin "$DEST/notehop/notehop.db" || warn "NoteHop: memindahkan salinan gagal"
  sudo -n /usr/bin/cat "$NOTEHOP_ENV" > "$DEST/secrets/notehop.env" 2>/dev/null || warn "NoteHop env tidak terbaca"
  /usr/local/bin/notehop -version > "$DEST/notehop/version.txt" 2>&1 || true
else
  warn "NoteHop dilewati: sudoers belum terpasang (jalankan scripts/tahap0-sudo.sh langkah 1)"
fi

# ---------- FileHop, PayHop dan Imperium: SQLite milik user layanan, env, versi ----------
# Berkas FileHop tidak pernah sampai ke server; databasenya berisi akun HOP ID yang pernah masuk dan sesi.
# Database PayHop berisi akun, sesi, serta metode bayar dan riwayat tagihan yang dienkripsi dengan
# PAYHOP_PROFILE_KEY (ada di env, ikut arsip rahasia terenkripsi): tanpa kunci itu isinya tidak terbaca.
# Salinan dibuat dengan "sqlite3 .backup" sebagai user layanan ke berkas sementara di folder datanya,
# lalu dibaca (juga sebagai user layanan, supaya symlink di folder itu tidak membocorkan berkas root) dan dihapus; sudoers (tahap0-sudo.sh) hanya mengizinkan perintah persis ini.
backup_service() {  # slug db env
  local slug=$1 db=$2 env=$3 tmp="/var/lib/$1/hop-backup.db"
  [ -f "/usr/local/bin/$slug" ] || { ABSENT="$ABSENT $slug"; return 0; }
  if sudo -n -u "$slug" /usr/bin/sqlite3 "$db" ".backup $tmp" 2>/dev/null \
     && sudo -n -u "$slug" /usr/bin/cat "$tmp" > "$DEST/$slug/$slug.db" 2>/dev/null; then
    say "$slug: salinan SQLite (sqlite3 .backup)"
  else
    rm -f "$DEST/$slug/$slug.db"
    warn "$slug: database tidak tercadangkan (jalankan scripts/tahap0-sudo.sh langkah 1; paket sqlite3 harus terpasang)"
  fi
  sudo -n -u "$slug" /usr/bin/rm -f "$tmp" 2>/dev/null || true
  sudo -n /usr/bin/cat "$env" > "$DEST/secrets/$slug.env" 2>/dev/null || { rm -f "$DEST/secrets/$slug.env"; warn "$slug env tidak terbaca (jalankan scripts/tahap0-sudo.sh langkah 1)"; }
  "/usr/local/bin/$slug" -version > "$DEST/$slug/version.txt" 2>&1 || true
}
backup_service filehop "$FILEHOP_DB" "$FILEHOP_ENV"
backup_service payhop "$PAYHOP_DB" "$PAYHOP_ENV"
backup_service imperium "$IMPERIUM_DB" "$IMPERIUM_ENV"

# ---------- Sistem ----------
say "Sistem: nginx, systemd, cron, paket"
cp -rL /etc/nginx/sites-enabled "$DEST/system/nginx-sites-enabled" 2>/dev/null || warn "nginx sites tidak terbaca" # -L: isinya, bukan tautan ke sites-available
for part in conf.d snippets; do # dipakai vhost lewat include; tanpa ini nginx menolak vhost yang dipulihkan
  [ ! -d "/etc/nginx/$part" ] || cp -rL "/etc/nginx/$part" "$DEST/system/nginx-$part" 2>/dev/null || warn "nginx $part tidak terbaca lengkap"
done
# Unit yang dikenal, ditambah unit apa pun di server ini yang menjalankan salah satu aplikasi (misalnya timer penjadwal).
UNITS=(notehop.service filehop.service payhop.service imperium.service pixelhop.service pixelhop-ai.service pixelhop-rembg.service
  linkhop-queue.service hub-queue.service biohop-queue.service queue-worker.service hop-agent.service
  notehop-backup.service notehop-backup.timer hub-backup.service hub-backup.timer)
known() { [[ " ${UNITS[*]} " == *" $1 "* ]]; }
for f in /etc/systemd/system/*.service; do
  [ -f "$f" ] && ! known "$(basename "$f")" && grep -qE "^Exec.*(/var/www/helink/|$PIXELHOP/|/usr/local/(bin|lib)/(notehop|filehop|payhop|imperium))" "$f" 2>/dev/null || continue
  UNITS+=("$(basename "$f")")
done
for f in /etc/systemd/system/*.timer; do
  [ -f "$f" ] && ! known "$(basename "$f")" || continue
  t=$(sed -n 's/^Unit=//p' "$f" 2>/dev/null | tail -1); ! known "${t:-$(basename "$f" .timer).service}" || UNITS+=("$(basename "$f")")
done
for u in "${UNITS[@]}"; do
  f="$DEST/system/${u%.service}.unit"
  systemctl cat "$u" > "$f" 2>/dev/null && [ -s "$f" ] || { rm -f "$f"; continue; }
  printf '%s %s %s\n' "$u" "$(systemctl is-enabled "$u" 2>/dev/null || true)" "$(systemctl is-active "$u" 2>/dev/null || true)" >> "$DEST/system/units.txt"
done
[ ! -d /usr/local/lib/notehop ] || cp -r /usr/local/lib/notehop "$DEST/system/lib-notehop" 2>/dev/null || warn "/usr/local/lib/notehop tidak terbaca" # skrip milik notehop-backup.service
for f in /etc/cron.d/*; do
  grep -qE '/var/www/helink/|/home/carawin/(imperium|apps/pixelhop)/' "$f" 2>/dev/null || continue
  mkdir -p "$DEST/system/cron.d"; cp "$f" "$DEST/system/cron.d/"
done
crontab -l > "$DEST/system/crontab-$USER.txt" 2>/dev/null || rm -f "$DEST/system/crontab-$USER.txt"
for u in www-data root; do # penjadwal Laravel bisa ada di sini
  f="$DEST/system/crontab-$u.txt"
  err=$(LC_ALL=C sudo -n -u "$u" /usr/bin/crontab -l 2>&1 >"$f") && continue
  rm -f "$f"; case "$err" in *"no crontab for"*) ;; *) [ ! -x /usr/bin/crontab ] || warn "crontab $u tidak tercadangkan (jalankan scripts/tahap0-sudo.sh langkah 1)";; esac
done
dpkg --get-selections > "$DEST/system/dpkg-selections.txt" 2>/dev/null || true
{ php -v | head -1; node -v; mariadb --version 2>/dev/null || mysql --version; nginx -v 2>&1; /home/carawin/sdk/go/bin/go version 2>/dev/null; } > "$DEST/system/versions.txt" 2>&1 || true
cp /home/carawin/.config/pixelhop/backup.env "$DEST/secrets/pixelhop-restic.env" 2>/dev/null || true
cp "$HOME/.config/hop/backup.env" "$DEST/secrets/hop-restic.env" 2>/dev/null || true

# ---------- Rahasia: enkripsi ----------
if [ -s "$PASS_FILE" ]; then
  say "Rahasia: enkripsi dengan gpg (passphrase di $PASS_FILE)"
  tar -czf "$DEST/secrets.tar.gz" -C "$DEST" secrets
  gpg --batch --yes --symmetric --cipher-algo AES256 --passphrase-file "$PASS_FILE" -o "$DEST/secrets.tar.gz.gpg" "$DEST/secrets.tar.gz"
  rm -rf "$DEST/secrets" "$DEST/secrets.tar.gz"
else
  warn "Rahasia TIDAK dienkripsi: buat $PASS_FILE (chmod 600) berisi passphrase panjang, simpan salinannya di luar server"
fi

# ---------- Manifest ----------
say "MANIFEST.json"
python3 -I - "$DEST" "$ABSENT" "$PROBLEMS" <<'EOF'
import hashlib, json, os, sys, subprocess, datetime
d = sys.argv[1]; files = {}
for root, _, names in os.walk(d):
    for n in names:
        p = os.path.join(root, n)
        if n in ("MANIFEST.json", "backup.log"): continue
        h = hashlib.sha256()
        with open(p, "rb") as f:
            for chunk in iter(lambda: f.read(1 << 20), b""): h.update(chunk)
        files[os.path.relpath(p, d)] = {"sha256": h.hexdigest(), "bytes": os.path.getsize(p)}
def read(p):
    try: return open(os.path.join(d, p)).read().strip()
    except Exception: return None
m = {"format": "hop-backup/v0", "created": datetime.datetime.now(datetime.UTC).isoformat(),
     "host": os.uname().nodename,
     "apps": {"linkhop": {"commit": read("linkhop/git-commit.txt")},
              "hub": {"commit": read("hub/git-commit.txt")},
              "biohop": {"commit": read("biohop/git-commit.txt")},
              "imperium": {"version": read("imperium/version.txt")},
              "pixelhop": {"version": read("pixelhop/version.txt")},
              "notehop": {"version": read("notehop/version.txt")},
              "filehop": {"version": read("filehop/version.txt")},
              "payhop": {"version": read("payhop/version.txt")}},
     "not_installed": sys.argv[2].split(),
     "problems": [x[2:] for x in sys.argv[3].splitlines() if x.startswith("- ")],
     "files": files}
json.dump(m, open(os.path.join(d, "MANIFEST.json"), "w"), indent=1)
EOF

# ---------- Off-site (restic) ----------
REMOTE_ENV="$HOME/.config/hop/backup.env"
if [ "$WITH_REMOTE" = 1 ] && [ -f "$REMOTE_ENV" ]; then
  say "Off-site: restic"
  set -a; . "$REMOTE_ENV"; set +a
  R=${RESTIC_BIN:-/home/carawin/apps/pixelhop/bin/restic}
  # Kegagalan off-site hanya jadi peringatan (kode keluar 3), supaya retensi lokal di bawah tetap jalan dan disk tidak penuh.
  # --group-by host,tags: bawaannya host,paths, padahal tiap malam foldernya baru (hop-<stamp>), sehingga
  # setiap snapshot jadi kelompok sendiri dan tidak pernah ada yang dihapus.
  { "$R" snapshots >/dev/null 2>&1 || "$R" init; } \
    && "$R" backup --quiet --tag hop "$DEST" \
    && "$R" forget --quiet --tag hop --group-by host,tags --keep-daily 14 --keep-weekly 8 --keep-monthly 12 --prune \
    || warn "Off-site: restic gagal, salinan atau retensi off-site malam ini belum lengkap"
  if OFFSITE_SUMMARY=$("$R" snapshots --tag hop --json 2>/dev/null | python3 -I "$(dirname "$0")/hop-backup-latest.py"); then
    say "Off-site: $OFFSITE_SUMMARY"
  else
    warn "Off-site: ringkasan snapshot terbaru tidak tersedia"
  fi
elif [ "$WITH_REMOTE" = 1 ]; then
  warn "Off-site dilewati: buat $REMOTE_ENV (RESTIC_REPOSITORY, RESTIC_PASSWORD_FILE, AWS_*) seperti milik PixelHop tapi dengan path repo berbeda"
fi

# ---------- Retensi lokal ----------
find "$OUT_ROOT" -maxdepth 1 -name 'hop-2*' -type d -mtime +"$KEEP_DAYS" -exec rm -rf {} + || warn "Retensi lokal: ada folder lama di $OUT_ROOT yang tidak bisa dihapus"

say "Selesai. Ukuran: $(du -sh "$DEST" | cut -f1). Peringatan: $WARNINGS"
[ "$WARNINGS" = 0 ] || exit 3
