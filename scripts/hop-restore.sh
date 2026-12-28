#!/usr/bin/env bash
# hop-restore v0: memeriksa dan memulihkan arsip hop-backup.
#
#   hop-restore.sh verify <dir-arsip>          # cek checksum + integritas DB, tanpa menyentuh apa pun
#   hop-restore.sh apply  <dir-arsip>          # pulihkan ke server INI (butuh root); untuk migrasi ke server baru
#
# "apply" mengasumsikan paket dasar sudah terpasang (nginx, php8.3-fpm, mariadb,
# redis) dan aplikasi sudah di-clone/di-install di path yang sama dengan server
# lama. Itu dicek dulu; selama masih ada yang kurang, tidak ada yang dihentikan atau diubah.
# Bagian yang gagal tidak menghentikan bagian lain. Yang ditimpa disalin dulu ke /root/hop-sebelum-pulih-<waktu>.
# Menjalankannya lagi dengan arsip yang sama aman.
# Di akhir setiap aplikasi diberi waktu 180 detik untuk menjawab; HOP_RESTORE_WAIT=<detik> menggantinya.
# Kode keluar: 0 semuanya pulih, 1 ada yang gagal atau berhenti di tengah, 3 isi arsip pulih tetapi masih ada yang perlu dikerjakan.
set -euo pipefail
MODE="${1:-}"; SRC="${2:-}"
[ -n "$MODE" ] && [ -d "$SRC" ] || { sed -n 2,8p "$0"; exit 2; }
SRC=$(cd "$SRC" && pwd); SELF=$(cd "$(dirname "$0")" && pwd)/$(basename "$0")
PASS_FILE="${HOP_PASSPHRASE_FILE:-$HOME/.config/hop/backup-passphrase}"
[ -s "$PASS_FILE" ] || [ ! -s /home/carawin/.config/hop/backup-passphrase ] || PASS_FILE=/home/carawin/.config/hop/backup-passphrase # sudo tanpa -E
TMP=$(mktemp -d); SAFE=""; STAGE=cek; STEP=""
say() { printf '%s %s\n' "$(date +%H:%M:%S)" "$*"; [ -z "$SAFE" ] || printf '%s %s\n' "$(date +%H:%M:%S)" "$*" >> "$SAFE/pulih.log"; }
fail() { say "GAGAL: $*"; printf '%s\n' "$*" >> "$TMP/gagal"; }   # lewat berkas: bagian-bagian berjalan di subshell
need() { say "PERLU: $*"; printf '%s\n' "$*" >> "$TMP/perlu"; }
fails() { wc -l < "$TMP/gagal"; }
trap 'rc=$?; trap - EXIT; set +e; [ "$STAGE" != ubah ] || { say "BERHENTI di langkah \"$STEP\" (kode $rc)"; closing; rc=1; }; rm -rf "$TMP"; exit "$rc"' EXIT
trap 'exit 129' HUP; trap 'exit 130' INT; trap 'exit 143' TERM
for f in pulih gagal perlu rusak tahan enable mulai absen; do : > "$TMP/$f"; done

say "Arsip: $SRC"
[ -f "$SRC/MANIFEST.json" ] || { say "MANIFEST.json tidak ada: backup ini berhenti di tengah, jadi tidak lengkap. Pakai arsip lain."; exit 1; }

# ---------- 1. checksum ----------
say "Checksum semua file"
python3 -I - "$SRC" "$TMP" <<'EOF' || fail "checksum: ada file yang hilang atau rusak (daftar di atas)"
import hashlib, json, os, sys
d = sys.argv[1]; m = json.load(open(os.path.join(d, "MANIFEST.json"))); bad = 0
for rel, info in m["files"].items():
    p = os.path.join(d, rel)
    if os.path.islink(p): print("  hanya tautan, isinya tidak ada di arsip lama ini:", rel); continue
    if not os.path.exists(p): print("  hilang:", rel); bad += 1; continue
    h = hashlib.sha256()
    with open(p, "rb") as f:
        for chunk in iter(lambda: f.read(1 << 20), b""): h.update(chunk)
    if h.hexdigest() != info["sha256"]: print("  rusak:", rel); bad += 1
open(os.path.join(sys.argv[2], "absen"), "w").write("".join(x + "\n" for x in m.get("not_installed", [])))
for x in m.get("problems", []): print("  peringatan saat backup:", x)
print(f"  {len(m['files'])} file, {bad} bermasalah"); sys.exit(1 if bad else 0)
EOF

# ---------- 2. integritas isi ----------
if [ -f "$SRC/linkhop/db.sql.gz" ]; then
  say "LinkHop: gzip + struktur dump"
  gunzip -t "$SRC/linkhop/db.sql.gz" || fail "db.sql.gz rusak"
  say "  $(gunzip -c "$SRC/linkhop/db.sql.gz" | grep -c '^CREATE TABLE') tabel di dump"
  [ ! -f "$SRC/linkhop/storage-public.tar.gz" ] || tar -tzf "$SRC/linkhop/storage-public.tar.gz" >/dev/null || fail "storage-public.tar.gz rusak"
fi
for app in pixelhop notehop filehop payhop imperium; do
  if [ -f "$SRC/$app/$app.db" ]; then
    say "$app: PRAGMA integrity_check"
    python3 -I -c "import sqlite3,sys; c=sqlite3.connect('file:'+sys.argv[1]+'?mode=ro',uri=True); r=c.execute('pragma integrity_check').fetchone()[0]; print('  ',r); sys.exit(0 if r=='ok' else 1)" "$SRC/$app/$app.db" || fail "$app.db tidak sehat"
  fi
done
for app in hub biohop; do
  [ -f "$SRC/$app/storage-public.tar.gz" ] || say "$app: arsip ini belum memuat berkas unggahannya (dibuat sebelum bagian itu ada, atau foldernya tidak ada)"
done
for f in "$SRC"/{hub,biohop}/storage-public.tar.gz "$SRC"/{linkhop,hub,biohop}/storage-private.tar.gz "$SRC/pixelhop/images.tar.gz"; do
  [ -f "$f" ] || continue
  if tar -tzf "$f" > "$TMP/isi"; then say "${f#"$SRC"/}: $(wc -l < "$TMP/isi") entri"; else fail "${f#"$SRC"/} rusak"; fi
done

# ---------- 3. rahasia ----------
mkdir -p "$TMP/secrets"
if [ -f "$SRC/secrets.tar.gz.gpg" ]; then
  if [ -s "$PASS_FILE" ]; then
    say "Rahasia: dekripsi uji"
    if gpg --batch --quiet --passphrase-file "$PASS_FILE" -d "$SRC/secrets.tar.gz.gpg" > "$TMP/secrets.tar.gz" && tar -xzf "$TMP/secrets.tar.gz" -C "$TMP"; then ls "$TMP/secrets" | sed 's/^/  /'
    else fail "dekripsi rahasia gagal (passphrase salah?)"; fi
  else
    fail "secrets.tar.gz.gpg ada tapi passphrase tidak ditemukan di $PASS_FILE"
  fi
elif [ -d "$SRC/secrets" ]; then
  say "Rahasia: TIDAK terenkripsi di arsip ini"; cp -r "$SRC/secrets/." "$TMP/secrets/"
fi

# Apa yang ada di arsip ini: setiap aplikasi butuh .env, dan databasenya (LinkHop membawa database bersama).
has() { grep -qx "$1" "$TMP/ada"; }
: > "$TMP/ada"
if [ "$(fails)" = 0 ]; then
  for app in linkhop hub biohop pixelhop notehop filehop payhop imperium; do
    db="$SRC/$app/$app.db"; case "$app" in linkhop) db="$SRC/linkhop/db.sql.gz";; hub|biohop) db="$SRC/$app/storage-public.tar.gz";; esac
    if [ ! -f "$TMP/secrets/$app.env" ] && [ ! -f "$db" ]; then
      grep -qx "$app" "$TMP/absen" && say "$app: tidak terpasang di server lama" || need "$app: tidak ada di arsip ini, dilewati"
      continue
    fi
    [ -f "$TMP/secrets/$app.env" ] || need "$app: .env tidak ada di arsip; isi sendiri sebelum aplikasinya dipakai"
    [ -f "$db" ] || case "$app" in hub|biohop) need "$app: berkas unggahan tidak ada di arsip";; linkhop) need "database bersama hub, LinkHop dan BioHop tidak ada di arsip";; *) need "$app: arsip tanpa database; mulai dari database kosong";; esac
    echo "$app" >> "$TMP/ada"
  done
fi

say "Verifikasi selesai, masalah: $(fails)"
[ "$MODE" != verify ] || exit $(( $(fails) > 0 ? 1 : 0 ))
[ "$(fails)" = 0 ] || { say "Tidak melanjutkan apply karena ada masalah. Belum ada yang dihentikan atau diubah."; exit 1; }

# ---------- 4. apply (root) ----------
[ "$MODE" = apply ] || exit 2
AGAIN="sudo HOP_PASSPHRASE_FILE=$(printf %q "$PASS_FILE") bash $(printf %q "$SELF") apply $(printf %q "$SRC")"
[ "$(id -u)" = 0 ] || { say "apply butuh root: $AGAIN"; exit 1; }
WWW=/var/www/helink
if [ -d "$WWW/linkhop" ]; then HELINK=$WWW/linkhop
elif [ -d "$WWW/hub" ]; then HELINK=$WWW/hub
else HELINK=$WWW/shortlink-app; fi
PIXELHOP=/home/carawin/apps/pixelhop
PHP_BIN=${PHP_BIN:-$(command -v php8.3 || command -v php || true)}
STOPPED_LIST=/var/lib/hop-restore.berhenti # layanan yang dihentikan run ini atau run sebelumnya yang tidak selesai
FIRST_FILE=/var/lib/hop-restore.awal # folder salinan milik pemulihan pertama yang belum selesai: isinya keadaan sebelum semuanya diubah
IMPORT_FILE=/var/lib/hop-restore.impor # ada selama impor database belum selesai: salinan terakhir yang masih utuh, atau "kosong"
STAMP=$(date +%Y%m%d-%H%M%S)

env_val() { sed -n "s/^$2=//p" "$1" 2>/dev/null | tail -1 | sed -E '/^".*"$/{s/^"//;s/"$//;s/\\(["\\$])/\1/g;b
};s/^'"'(.*)'"'$/\1/'; }
cnf_val() { local v=${1//\\/\\\\}; case "$v" in *\"*) printf "'%s'" "$v";; *) printf '"%s"' "$v";; esac; }
sql_str() { local v=${1//\\/\\\\}; printf "'%s'" "${v//\'/\'\'}"; }
app_dir() { [ "$1" = linkhop ] && echo "$HELINK" || echo "$WWW/$1"; }
# Salinan dari apa yang akan ditimpa.
keep() { local f; for f in "$@"; do [ ! -e "$f" ] || cp -a --parents "$f" "$SAFE/"; done; }

# ---------- 4a. Cek dulu, sebelum ada yang dihentikan ----------
say "Cek server ini"
for c in systemctl curl; do command -v "$c" >/dev/null || fail "perintah $c tidak ada"; done
for u in carawin www-data; do id "$u" >/dev/null 2>&1 || fail "user $u belum ada"; done
if has linkhop || has hub || has biohop; then
  if ! command -v mysql >/dev/null || ! command -v mysqldump >/dev/null; then fail "mariadb belum terpasang (perintah mysql dan mysqldump)"
  elif ! mysql -e 'select 1' >/dev/null 2>"$TMP/err"; then fail "mariadb tidak bisa dibuka sebagai root: $(head -1 "$TMP/err")"; fi
  [ -n "$PHP_BIN" ] || fail "php belum terpasang"
fi
for app in linkhop hub biohop; do
  has "$app" || continue
  dir=$(app_dir "$app"); repo=$app; case "$app" in linkhop) repo=LinkHop;; hub) repo=HEL.ink;; biohop) repo=BioHop;; esac
  commit=$(cat "$SRC/$app/git-commit.txt" 2>/dev/null || true)
  if [ ! -f "$dir/artisan" ]; then fail "$app: kodenya belum ada di $dir. git clone https://github.com/navi-crwn/$repo $dir${commit:+ && git -C $dir checkout $commit}, lalu composer install --no-dev di sana"
  elif [ ! -f "$dir/vendor/autoload.php" ]; then fail "$app: jalankan composer install --no-dev di $dir"; fi
done
if [ "$(fails)" != 0 ]; then
  say "Belum ada yang dihentikan atau diubah. Bereskan baris GAGAL di atas, lalu ketik lagi:"; say "  $AGAIN"; exit 1
fi
room=$(df -Pk / | awk 'NR==2{print $4}'); size=$(du -sk "$SRC" | cut -f1)
[ "$room" -gt $((size * 3)) ] || say "PERINGATAN: ruang kosong $((room / 1024)) MB, arsip $((size / 1024)) MB. Setelah dibuka isinya bisa beberapa kali lebih besar."

read -r -p "Ini akan MENIMPA database dan file di server ini. Ketik 'pulihkan' untuk lanjut: " ans || true
[ "${ans:-}" = pulihkan ] || { say "Dibatalkan. Belum ada yang dihentikan atau diubah."; exit 1; }
SAFE=/root/hop-sebelum-pulih-$STAMP; (umask 077; mkdir -p "$SAFE")
# Setiap run menyimpan salinannya sendiri, tetapi salinan dari run kedua bisa berisi hasil setengah jadi dari run pertama.
FIRST=$(cat "$FIRST_FILE" 2>/dev/null || true); [ -d "$FIRST" ] || { FIRST=$SAFE; echo "$SAFE" > "$FIRST_FILE"; }
[ "$FIRST" = "$SAFE" ] || say "Pemulihan sebelumnya belum selesai. Keadaan sebelum pemulihan itu tetap ada di $FIRST"

# ---------- 4b. Layanan ----------
unit_name() { local n; n=$(basename "$1" .unit); case "$n" in *.service|*.timer) echo "$n";; *) echo "$n.service";; esac; }
UNITS=(imperium.service pixelhop.service notehop.service filehop.service payhop.service linkhop-queue.service hub-queue.service biohop-queue.service
  queue-worker.service pixelhop-ai.service pixelhop-rembg.service notehop-backup.timer hub-backup.timer hop-agent.service)
for f in "$SRC"/system/*.unit; do
  [ -f "$f" ] || continue
  u=$(unit_name "$f"); [[ " ${UNITS[*]} " == *" $u "* ]] || UNITS+=("$u")
done
owner_of() { local a; for a in linkhop biohop pixelhop notehop filehop payhop imperium hub; do [[ "$1" != "$a"* ]] || { echo "$a"; return; }; done; [ "$1" != queue-worker.service ] || echo linkhop; }

closing() {  # apa yang pulih, apa yang belum, apa yang berhenti, dan apa yang diketik berikutnya
  local u down=() app
  say "Sudah pulih: $(paste -sd, "$TMP/pulih" | sed 's/,/, /g' | grep . || echo "belum ada")"
  if [ -s "$TMP/gagal" ]; then say "Belum pulih:"; while IFS= read -r u; do say "  - $u"; done < "$TMP/gagal"; fi
  if [ -s "$TMP/perlu" ]; then say "Masih perlu dikerjakan:"; while IFS= read -r u; do say "  - $u"; done < "$TMP/perlu"; fi
  if [ "$STAGE" = ubah ]; then
    for app in "${PARTS[@]}"; do grep -qx "$app" "$TMP/pulih" || grep -q "^$app: " "$TMP/gagal" 2>/dev/null || say "  - $app: belum dikerjakan atau berhenti di tengah"; done
  fi
  for u in $(cat "$STOPPED_LIST" "$TMP/mulai" 2>/dev/null | sort -u); do systemctl is-active --quiet "$u" || down+=("$u"); done
  [ ${#down[@]} = 0 ] || say "Layanan yang sekarang TIDAK jalan: ${down[*]}"
  if [ "$FIRST" = "$SAFE" ]; then say "Keadaan sebelum pemulihan (.env, database, unit) ada di $SAFE; hapus kalau semuanya sudah beres."
  else
    say "Keadaan sebelum pemulihan yang pertama (.env, database, unit) ada di $FIRST"
    say "Keadaan sebelum percobaan ini, mungkin setengah jadi, ada di $SAFE; hapus keduanya kalau semuanya sudah beres."
  fi
  if [ "$STAGE" = ubah ] || [ -s "$TMP/gagal" ]; then
    say "Berikutnya: bereskan yang belum pulih, lalu ketik lagi (aman diulang):"; say "  $AGAIN"
    [ ${#down[@]} = 0 ] || { say "Atau nyalakan layanan itu tanpa memulihkan lagi:"; say "  sudo systemctl start ${down[*]}"; }
  fi
}

# part <nama> <fungsi> [argumen]: satu bagian. Kegagalannya dicatat dan bagian berikutnya tetap jalan.
part() {
  local name=$1 rc before; shift; STEP=$name; before=$(fails)
  set +e; ( set -e; "$@" ); rc=$?; set -e
  [ "$rc" = 0 ] || [ "$(fails)" != "$before" ] || fail "$name: berhenti dengan kode $rc (pesannya di atas)"
  if [ "$(fails)" = "$before" ]; then echo "$name" >> "$TMP/pulih"; else echo "$name" >> "$TMP/rusak"; fi
}
broken() { grep -qx "$1" "$TMP/rusak" 2>/dev/null; }

PARTS=(); ! has linkhop || PARTS+=(database)
for app in linkhop hub biohop pixelhop notehop filehop payhop imperium; do ! has "$app" || PARTS+=("$app"); done
PARTS+=(nginx cron layanan halaman)

STAGE=ubah; STEP="hentikan layanan"
say "Hentikan layanan"
touch "$STOPPED_LIST"
for u in "${UNITS[@]}"; do
  systemctl is-active --quiet "$u" || continue
  echo "$u" >> "$STOPPED_LIST"; systemctl stop "$u" || fail "layanan: $u tidak mau berhenti"
done

# ---------- 4c. Database bersama ----------
way_back() {  # salinan-utuh salinan-run-ini nama-database
  if [ -s "$1" ]; then say "  Kembali ke isi sebelumnya: gunzip -c $1 | sudo mysql $3"
  elif [ "$1" = kosong ]; then say "  Sebelum pemulihan yang pertama, database $3 belum ada di server ini."
  else say "  Salinan isi sebelumnya sudah tidak ada: $1"; fi
  [ "$1" = "$2" ] || [ ! -s "$2" ] || say "  Isi tepat sebelum percobaan ini, mungkin setengah jadi: $2"
}
restore_db() {
  local env="$TMP/secrets/linkhop.env" name want got good=""
  [ -f "$SRC/linkhop/db.sql.gz" ] || { fail "database: tidak ada di arsip ini"; return 1; }
  [ -f "$env" ] || env="$HELINK/.env"
  name=$(env_val "$env" DB_DATABASE); [ -n "$name" ] || { fail "database: DB_DATABASE tidak ada di .env LinkHop"; return 1; }
  if [ -n "$(mysql -N -e "SELECT 1 FROM information_schema.schemata WHERE schema_name = $(sql_str "$name")")" ]; then
    say "  salinan database yang sekarang -> $SAFE/$name.sql.gz"
    mysqldump --single-transaction --quick --routines --triggers "$name" | gzip > "$SAFE/$name.sql.gz" \
      || { rm -f "$SAFE/$name.sql.gz"; fail "database: $name yang sekarang tidak bisa disalin, jadi tidak diubah"; return 1; }
  fi
  # Impor yang terhenti meninggalkan database setengah isi. Salinan yang utuh adalah yang dibuat sebelum impor itu, bukan yang barusan.
  if [ ! -s "$IMPORT_FILE" ]; then if [ -s "$SAFE/$name.sql.gz" ]; then echo "$SAFE/$name.sql.gz"; else echo kosong; fi > "$IMPORT_FILE"; fi
  good=$(cat "$IMPORT_FILE")
  # Mulai dari kosong: tabel yang tidak ada di dump (misalnya dari versi yang lebih baru) tidak boleh tertinggal.
  mysql -e "DROP DATABASE IF EXISTS \`$name\`; CREATE DATABASE \`$name\` CHARACTER SET utf8mb4"
  gunzip -c "$SRC/linkhop/db.sql.gz" | mysql "$name" || {
    fail "database: impor ke $name berhenti, isinya belum lengkap"
    way_back "$good" "$SAFE/$name.sql.gz" "$name"; return 1; }
  want=$(gunzip -c "$SRC/linkhop/db.sql.gz" | grep -c '^CREATE TABLE' || true)
  got=$(mysql -N -e "SELECT count(*) FROM information_schema.tables WHERE table_schema = $(sql_str "$name") AND table_type = 'BASE TABLE'")
  [ "$got" -ge "$want" ] || { fail "database: $got tabel di $name, di arsip $want"; way_back "$good" "$SAFE/$name.sql.gz" "$name"; return 1; }
  rm -f "$IMPORT_FILE"
}

# Pengguna database dari .env aplikasi, dengan sandi dari .env itu, juga kalau penggunanya sudah ada dengan sandi lain.
db_user() {  # aplikasi folder
  local slug=$1 env="$2/.env" user pass name host
  user=$(env_val "$env" DB_USERNAME); pass=$(env_val "$env" DB_PASSWORD); name=$(env_val "$env" DB_DATABASE)
  [ -n "$user" ] && [ -n "$name" ] || { fail "$slug: DB_USERNAME atau DB_DATABASE kosong di $env"; return 1; }
  if [ "$user" != root ]; then
    mysql <<<"CREATE USER IF NOT EXISTS $(sql_str "$user")@'localhost' IDENTIFIED BY $(sql_str "$pass"); GRANT ALL ON \`$name\`.* TO $(sql_str "$user")@'localhost';" \
      || { fail "$slug: user database $user tidak bisa dibuat"; return 1; }
    mysql -N -e "SELECT host FROM mysql.user WHERE user = $(sql_str "$user")" | while IFS= read -r host; do
      mysql <<<"ALTER USER $(sql_str "$user")@$(sql_str "$host") IDENTIFIED BY $(sql_str "$pass");"
    done || { fail "$slug: sandi user database $user tidak bisa disamakan dengan .env"; return 1; }
  fi
  (umask 077; printf '[client]\nuser=%s\npassword=%s\nhost=%s\nport=%s\n' "$(cnf_val "$user")" "$(cnf_val "$pass")" \
    "$(cnf_val "$(env_val "$env" DB_HOST | grep . || echo 127.0.0.1)")" "$(env_val "$env" DB_PORT | grep . || echo 3306)" > "$TMP/app.cnf")
  mysql --defaults-file="$TMP/app.cnf" -e 'select 1' "$name" >/dev/null 2>"$TMP/err" || { fail "$slug: aplikasinya tidak bisa membuka database: $(head -1 "$TMP/err")"; return 1; }
}

# LinkHop, hub, BioHop: .env, pengguna database, berkas unggahan.
restore_laravel() {  # aplikasi
  local slug=$1 dir part was now; dir=$(app_dir "$1")
  say "$slug: env, user database, berkas unggahan"
  keep "$dir/.env"
  [ ! -f "$TMP/secrets/$slug.env" ] || install -o www-data -g www-data -m 640 "$TMP/secrets/$slug.env" "$dir/.env"
  [ -f "$dir/.env" ] || { fail "$slug: tidak ada .env di arsip maupun di $dir"; return 1; }
  mkdir -p "$dir/storage/app" "$dir/bootstrap/cache"
  for part in public private; do
    [ ! -f "$SRC/$slug/storage-$part.tar.gz" ] || tar -xzf "$SRC/$slug/storage-$part.tar.gz" -C "$dir/storage/app"
  done
  chown -R www-data:www-data "$dir/storage" "$dir/bootstrap/cache"
  db_user "$slug" "$dir" || return 1
  sudo -u www-data "$PHP_BIN" "$dir/artisan" config:cache > "$TMP/err" 2>&1 || { tail -3 "$TMP/err"; fail "$slug: php artisan config:cache gagal di $dir"; return 1; }
  [ -e "$dir/public/storage" ] || sudo -u www-data "$PHP_BIN" "$dir/artisan" storage:link > "$TMP/err" 2>&1 || { tail -3 "$TMP/err"; fail "$slug: php artisan storage:link gagal di $dir"; return 1; }
  was=$(cat "$SRC/$slug/git-commit.txt" 2>/dev/null || true); now=$(git -c safe.directory='*' -C "$dir" rev-parse HEAD 2>/dev/null || true)
  [ -z "$was" ] || [ -z "$now" ] || [ "$was" = "$now" ] || need "$slug: kodenya di commit ${now:0:7}, saat backup ${was:0:7}. Kalau yang sekarang lebih baru: sudo -u www-data $PHP_BIN $dir/artisan migrate --force"
}

restore_pixelhop() {
  say "pixelhop: env, database, gambar"
  install -d -o carawin -g carawin "$(dirname "$PIXELHOP")" "$PIXELHOP" "$PIXELHOP/data"
  keep "$PIXELHOP/pixelhop.env" "$PIXELHOP/data"/pixelhop.db{,-wal,-shm}
  [ ! -f "$TMP/secrets/pixelhop.env" ] || install -o carawin -g carawin -m 600 "$TMP/secrets/pixelhop.env" "$PIXELHOP/pixelhop.env"
  [ ! -f "$SRC/pixelhop/pixelhop.db" ] || { install -o carawin -g carawin -m 600 "$SRC/pixelhop/pixelhop.db" "$PIXELHOP/data/pixelhop.db"; rm -f "$PIXELHOP/data/pixelhop.db-wal" "$PIXELHOP/data/pixelhop.db-shm"; }
  if [ -f "$SRC/pixelhop/images.tar.gz" ]; then tar -xzf "$SRC/pixelhop/images.tar.gz" -C "$PIXELHOP/data"; else need "pixelhop: gambar tidak ada di arsip (dibuat dengan --no-images)"; fi
  chown -R carawin:carawin "$PIXELHOP/data"
  [ -x "$PIXELHOP/pixelhop" ] || need_binary pixelhop "$PIXELHOP/pixelhop"
}
need_binary() { fail "$1: program $2 belum ada. Versi saat backup: $(head -1 "$SRC/$1/version.txt" 2>/dev/null || echo "tidak tercatat"); ambil dari halaman rilis di GitHub atau bangun dari reponya"; }

# NoteHop, FileHop, PayHop dan Imperium: env dan database (arsip lama tanpa database: mulai kosong).
# Untuk PayHop database berisi data yang dienkripsi dengan PAYHOP_PROFILE_KEY; env hasil restore membawa kunci itu.
restore_service() {  # aplikasi
  local slug=$1 lib="/var/lib/$1" f
  say "$slug: env, database"
  id "$slug" >/dev/null 2>&1 || useradd -r -s /usr/sbin/nologin -d "$lib" "$slug"
  mkdir -p "/etc/$slug" "$lib"
  keep "/etc/$slug/$slug.env" "$lib/$slug".db{,-wal,-shm}
  [ ! -f "$TMP/secrets/$slug.env" ] || install -o root -g "$slug" -m 640 "$TMP/secrets/$slug.env" "/etc/$slug/$slug.env"
  [ ! -f "$SRC/$slug/$slug.db" ] || { install -o "$slug" -g "$slug" -m 600 "$SRC/$slug/$slug.db" "$lib/$slug.db"; rm -f "$lib/$slug.db-wal" "$lib/$slug.db-shm"; }
  chown "$slug:$slug" "$lib" && chmod 750 "$lib"
  if [ "$slug" = notehop ] && [ -d "$SRC/system/lib-notehop" ]; then
    mkdir -p /usr/local/lib/notehop
    for f in "$SRC"/system/lib-notehop/*; do [ ! -f "$f" ] || [ -e "/usr/local/lib/notehop/$(basename "$f")" ] || install -m 755 "$f" /usr/local/lib/notehop/; done
  fi
  [ -x "/usr/local/bin/$slug" ] || need_binary "$slug" "/usr/local/bin/$slug"
}

restore_nginx() {
  local f to part name cert
  [ -d "$SRC/system/nginx-sites-enabled" ] || { fail "nginx: pengaturannya tidak ada di arsip"; return 1; }
  say "nginx: situs dan potongannya"
  mkdir -p /etc/nginx/{sites-available,sites-enabled,conf.d,snippets}
  for part in conf.d snippets; do
    [ -d "$SRC/system/nginx-$part" ] || continue
    while IFS= read -r f; do to="/etc/nginx/$part/$f"; [ -e "$to" ] || install -D -m 644 "$SRC/system/nginx-$part/$f" "$to"; done < <(cd "$SRC/system/nginx-$part" && find . -type f | sed 's|^\./||')
  done
  for f in "$SRC"/system/nginx-sites-enabled/*; do
    name=$(basename "$f"); to="/etc/nginx/sites-available/$name"
    if [ -L "$f" ]; then [ -e "$to" ] || need "nginx: $name hanya tautan di arsip lama ini; salin dari deploy/nginx di repo HEL.ink"; continue; fi
    [ -f "$f" ] || continue
    if [ ! -e "$to" ]; then install -m 644 "$f" "$to" # terbaca lagi oleh backup berikutnya
    elif ! cmp -s "$f" "$to"; then say "  $name di server ini berbeda dari arsip dan tidak diganti (di arsip: $f)"; fi
    ln -sf "$to" "/etc/nginx/sites-enabled/$name"
  done
  command -v nginx >/dev/null || { fail "nginx: belum terpasang"; return 1; }
  if ! nginx -t 2>"$TMP/err"; then
    tail -3 "$TMP/err"
    for cert in $(grep -hoE 'ssl_[a-z_]*certificate[a-z_]*[[:space:]]+/[^;[:space:]]+' /etc/nginx/sites-enabled/* 2>/dev/null | awk '{print $2}' | sort -u); do [ -e "$cert" ] || say "  sertifikat belum ada di server ini: $cert (tidak ikut backup)"; done
    fail "nginx: nginx -t menolak pengaturannya; setelah beres: sudo nginx -t && sudo systemctl reload nginx"; return 1
  fi
  systemctl reload nginx || systemctl restart nginx || { fail "nginx: tidak mau jalan (journalctl -u nginx -n 30)"; return 1; }
}

restore_cron() {
  local f u script home=/home/carawin
  say "cron dan pengaturan backup"
  for f in "$SRC"/system/crontab-*.txt; do
    [ -s "$f" ] || continue
    u=$(basename "$f" .txt); u=${u#crontab-}
    crontab -u "$u" -l > "$SAFE/crontab-$u.txt" 2>/dev/null || true
    crontab -u "$u" "$f" || { fail "cron: jadwal $u tidak bisa dipasang (crontab -u $u $f)"; continue; }
    for script in $(grep -v '^[[:space:]]*#' "$f" | grep -oE '/home/carawin/[^ ;>]+\.sh' | sort -u); do [ -e "$script" ] || need "cron: $script dipanggil oleh jadwal $u tetapi belum ada di server ini"; done
  done
  if [ -d "$SRC/system/cron.d" ]; then
    mkdir -p /etc/cron.d
    for f in "$SRC"/system/cron.d/*; do [ -e "/etc/cron.d/$(basename "$f")" ] || install -m 644 "$f" /etc/cron.d/; done
  fi
  for u in hop pixelhop; do # restic: salinan di luar server
    [ -f "$TMP/secrets/$u-restic.env" ] && [ ! -e "$home/.config/$u/backup.env" ] || continue
    install -d -o carawin -g carawin -m 700 "$home/.config" "$home/.config/$u"
    install -o carawin -g carawin -m 600 "$TMP/secrets/$u-restic.env" "$home/.config/$u/backup.env"
    script=$(env_val "$home/.config/$u/backup.env" RESTIC_PASSWORD_FILE); script=${script/#\~/$home}; script=${script/#\$HOME/$home}
    [ -z "$script" ] || [ -s "$script" ] || need "restic: kata sandi repositorinya belum ada di $script (tidak ikut backup)"
  done
  [ -f /etc/sudoers.d/hop-backup ] || need "backup malam: izinnya belum terpasang; sudo bash $(dirname "$SELF")/tahap0-sudo.sh langkah 1"
}

# Pasang setiap unit dari arsip, nyalakan yang menyala di server lama, dan periksa bahwa semuanya benar-benar jalan.
restore_units() {
  local f u to state active app
  say "Layanan: pasang unit, enable, start"
  for f in "$SRC"/system/*.unit; do
    [ -s "$f" ] || continue
    u=$(unit_name "$f"); to="/etc/systemd/system/$u"
    keep "$to"
    sed '1{/^# \//d}' "$f" > "$to" # baris pertama "systemctl cat" adalah path-nya; bagian dari <unit>.d ikut di bawahnya
    state=$(awk -v u="$u" '$1==u{print $2}' "$SRC/system/units.txt" 2>/dev/null || true); active=$(awk -v u="$u" '$1==u{print $3}' "$SRC/system/units.txt" 2>/dev/null || true)
    if [ -z "$state" ] && grep -q '^\[Install\]' "$f"; then state=enabled; active=active; fi # arsip lama tidak mencatatnya
    [ "$state" != enabled ] || echo "$u" >> "$TMP/enable"
    [ "$active" != active ] || echo "$u" >> "$TMP/mulai"
  done
  for f in "$SRC"/system/*.service; do # arsip lama: unit PixelHop dari foldernya
    [ -f "$f" ] && [ ! -f "$SRC/system/$(basename "$f" .service).unit" ] || continue
    keep "/etc/systemd/system/$(basename "$f")"; install -m 644 "$f" /etc/systemd/system/; basename "$f" | tee -a "$TMP/enable" >> "$TMP/mulai"
  done
  cat "$STOPPED_LIST" >> "$TMP/mulai"; sort -u -o "$TMP/mulai" "$TMP/mulai"
  systemctl daemon-reload || fail "layanan: systemctl daemon-reload gagal"
  for u in $(sort -u "$TMP/enable" 2>/dev/null); do systemctl enable "$u" 2>"$TMP/err" || fail "layanan: $u tidak bisa di-enable: $(head -1 "$TMP/err")"; done
  for u in $(cat "$TMP/mulai"); do
    app=$(owner_of "$u")
    if [ -n "$app" ] && { broken "$app" || { broken database && [[ " linkhop hub biohop " == *" $app "* ]]; }; }; then echo "$u" >> "$TMP/tahan"; continue; fi
    systemctl start "$u" 2>"$TMP/err" || true
  done
  sleep "${HOP_RESTORE_SETTLE:-5}" # program yang langsung mati lagi baru terlihat setelah beberapa detik
  for u in $(cat "$TMP/mulai"); do
    if grep -qx "$u" "$TMP/tahan" 2>/dev/null; then fail "layanan: $u sengaja tidak dinyalakan karena $(owner_of "$u") atau databasenya belum pulih"
    elif ! systemctl is-active --quiet "$u"; then fail "layanan: $u tidak jalan (lihat: journalctl -u $u -n 30)"; fi
  done
  for app in linkhop hub biohop pixelhop notehop filehop payhop imperium; do
    has "$app" || continue
    u=$app.service; case "$app" in linkhop|hub|biohop) u=$app-queue.service; [ "$HELINK" = "$WWW/linkhop" ] || continue;; esac
    [ -f "/etc/systemd/system/$u" ] || systemctl cat "$u" >/dev/null 2>&1 || fail "layanan: $u tidak ada di arsip maupun di server ini$(case "$u" in *-queue*) echo "; tanpa itu $app tidak mengirim email dan tidak menghapus akun";; esac)"
  done
}

# Setiap aplikasi menjawab di server INI, juga selama hel.ink masih menunjuk ke server lama.
check_pages() {
  local app url host port addr code end todo left wait=${HOP_RESTORE_WAIT:-180} next=0
  say "Cek halaman (paling lama $wait detik)"
  todo=()
  for app in linkhop hub biohop; do
    has "$app" && ! broken "$app" && ! broken database || continue
    url=$(env_val "$(app_dir "$app")/.env" APP_URL); url=${url%/}
    [ -n "$url" ] || { fail "halaman: APP_URL $app kosong"; continue; }
    todo+=("$app $url/up"); [ "$app" != linkhop ] || todo+=("antrean-linkhop $url/health/queue")
  done
  for app in pixelhop notehop filehop payhop imperium; do
    has "$app" && ! broken "$app" || continue
    f="/etc/$app/$app.env"; port=8080
    case "$app" in pixelhop) f="$PIXELHOP/pixelhop.env";; notehop) port=8090;; filehop) port=8095;; payhop) port=8105;; imperium) port=8100;; esac
    addr=$(env_val "$f" "$(tr a-z A-Z <<<"$app")_ADDR"); [ -z "$addr" ] || port=${addr##*:}
    host=${addr%:*}; case "$host" in ''|"$addr"|0.0.0.0|'[::]') host=127.0.0.1;; esac
    todo+=("$app http://$host:$port/healthz")
  done
  end=$((SECONDS + wait))
  while [ ${#todo[@]} -gt 0 ]; do
    left=()
    for f in "${todo[@]}"; do
      app=${f%% *}; url=${f#* }; host=${url#*://}; host=${host%%/*}; host=${host%%:*}
      code=$(curl -sk -o "$TMP/jawaban" -w '%{http_code}' -m 10 --resolve "$host:443:127.0.0.1" --resolve "$host:80:127.0.0.1" "$url" || true)
      # LinkHop yang lebih lama menjawab 200 juga saat antreannya diam; isinya yang mengatakan "stale".
      [ "$app" != antrean-linkhop ] || ! grep -q '"stale"' "$TMP/jawaban" 2>/dev/null || code=503
      if [ "$code" = 200 ]; then say "  $app: 200"; else left+=("$f"); last["${#left[@]}"]=$code; fi
    done
    todo=("${left[@]}"); [ ${#todo[@]} -gt 0 ] && [ $SECONDS -lt $end ] || break
    if [ $SECONDS -ge $next ]; then
      say "  masih menunggu (paling lama $((end - SECONDS)) detik lagi): $(printf '%s\n' "${todo[@]%% *}" | paste -sd' ')"
      case " ${todo[*]}" in *" antrean-linkhop "*) say "  antrean-linkhop baru menjawab 200 setelah tugas yang dijadwalkan tiap dua menit selesai dikerjakan";; esac
      next=$((SECONDS + 30))
    fi
    sleep 3
  done
  code=0; for f in "${todo[@]}"; do
    code=$((code + 1)); fail "halaman: ${f%% *} menjawab ${last[$code]:-000} di ${f#* } (000 = tidak menjawab)"
    [ "${f%% *}" != antrean-linkhop ] || say "  Yang dicek: jadwal www-data (sudo crontab -u www-data -l, harus ada schedule:run untuk LinkHop) dan linkhop-queue.service"
  done
}

! has linkhop || { say "Database bersama hub, LinkHop dan BioHop"; part database restore_db; }
for app in linkhop hub biohop; do ! has "$app" || part "$app" restore_laravel "$app"; done
! has pixelhop || part pixelhop restore_pixelhop
for app in notehop filehop payhop imperium; do ! has "$app" || part "$app" restore_service "$app"; done
part nginx restore_nginx
part cron restore_cron
declare -a last=()
part layanan restore_units
part halaman check_pages

STAGE=beres; closing
if [ "$(fails)" != 0 ]; then say "BELUM selesai: $(fails) hal gagal, lihat di atas."; exit 1; fi
rm -f "$STOPPED_LIST" "$FIRST_FILE"
if [ -s "$TMP/perlu" ]; then say "Isi arsip sudah pulih, tetapi masih ada yang perlu dikerjakan (daftar di atas)."; exit 3; fi
say "Selesai, semuanya pulih dan menjawab. Kalau ini server baru: ubah DNS (hel.ink, p.hel.ink, note.hel.ink) ke server ini."
