#!/usr/bin/env bash
# Imperium: one-command installer for the HOP admin panel. Run it from a clone, or straight from GitHub:
#   curl -fsSL https://raw.githubusercontent.com/navi-crwn/Imperium/main/install.sh | bash
# Add --yes to take every default. --help lists the options.
APP='Imperium'; HOP_SLUG='imperium'; SHARES_DB=0; HUB_KEY=''; SLUG='imperium'; REPO='Imperium'; PORT_DEFAULT=8090
JOIN_NOTE=''
# ---------------------------------------------------------------------------
# Shared helpers (the same in every HOP installer). Plain bash 3.2+, no extras.
# ---------------------------------------------------------------------------
set -eu
set -o pipefail

if [ -t 1 ]; then
  B=$'\033[1m'; D=$'\033[2m'; R=$'\033[31m'; G=$'\033[32m'; Y=$'\033[33m'; C=$'\033[36m'; Z=$'\033[0m'
else
  B=''; D=''; R=''; G=''; Y=''; C=''; Z=''
fi
say()  { printf '%s\n' "$*"; }
hdr()  { printf '\n%s== %s ==%s\n' "$B" "$*" "$Z"; }
ok()   { printf ' %s✓%s %s\n' "$G" "$Z" "$*"; }
warn() { printf ' %s!%s %s\n' "$Y" "$Z" "$*" >&2; }
bad()  { printf ' %s✗%s %s\n' "$R" "$Z" "$*" >&2; }
die()  { bad "$*"; exit 1; }
have() { command -v "$1" >/dev/null 2>&1; }
q()    { printf '%q' "$1"; }   # a path or address inside a command that is printed to be copied
# PHP_BIN: the PHP that runs the hub's artisan, chosen as the hub installer does: PHP_BIN from the
# environment, else php8.3 when it is installed, else php.
if [ -z "${PHP_BIN:-}" ]; then if have php8.3; then PHP_BIN=php8.3; else PHP_BIN=php; fi; fi

YES=0; DRY=0; STAR=ask; INTERACTIVE=0
[ -t 0 ] && INTERACTIVE=1
# Run through "curl ... | bash": stdin is the script, so ask on the terminal instead.
claim_tty() {
  [ "$INTERACTIVE" = 1 ] && return 0
  case " $* " in *" --yes "*|*" -y "*) return 0 ;; esac
  if (: </dev/tty) 2>/dev/null; then exec </dev/tty; INTERACTIVE=1; fi
}

# ask VAR "Question" "default": skips the question when VAR is already set
# (by a flag or the environment), and takes the default with --yes.
ask() {
  local var="$1" q="$2" def="${3-}" cur reply
  eval "cur=\${$var-}"
  [ -n "$cur" ] && return 0
  if [ "$YES" = 1 ] || [ "$INTERACTIVE" = 0 ]; then eval "$var=\$def"; return 0; fi
  if [ -n "$def" ]; then printf ' %s?%s %s %s[%s]%s ' "$C" "$Z" "$q" "$D" "$def" "$Z"; else printf ' %s?%s %s ' "$C" "$Z" "$q"; fi
  IFS= read -r reply || reply=''
  eval "$var=\${reply:-\$def}"
}
# ask_secret VAR "Question": no echo; empty means "generate" or "skip" for the caller.
ask_secret() {
  local var="$1" q="$2" cur reply
  eval "cur=\${$var-}"
  [ -n "$cur" ] && return 0
  if [ "$YES" = 1 ] || [ "$INTERACTIVE" = 0 ]; then eval "$var=''"; return 0; fi
  printf ' %s?%s %s ' "$C" "$Z" "$q"
  IFS= read -rs reply || reply=''; printf '\n'
  eval "$var=\$reply"
}
# choose VAR "Question" default opt...: the answer is one of the options.
choose() {
  local var="$1" q="$2" def="$3" cur a ok_=0; shift 3
  eval "cur=\${$var-}"
  if [ -n "$cur" ]; then for a in "$@"; do [ "$a" = "$cur" ] && ok_=1; done; [ $ok_ = 1 ] && return 0; die "--$var: '$cur' is not one of: $*"; fi
  if [ "$YES" = 1 ] || [ "$INTERACTIVE" = 0 ]; then eval "$var=\$def"; return 0; fi
  while :; do
    ask _pick "$q ($*)" "$def"; a="$_pick"; _pick=''
    for ok_ in "$@"; do [ "$ok_" = "$a" ] && { eval "$var=\$a"; return 0; }; done
    warn "Please type one of: $*"
  done
}
# confirm "Question" y|n: true when the answer is yes.
confirm() {
  local q="$1" def="${2:-y}" reply hint='[Y/n]'
  [ "$def" = n ] && hint='[y/N]'
  if [ "$YES" = 1 ] || [ "$INTERACTIVE" = 0 ]; then [ "$def" = y ]; return; fi
  printf ' %s?%s %s %s%s%s ' "$C" "$Z" "$q" "$D" "$hint" "$Z"
  IFS= read -r reply || reply=''
  case "${reply:-$def}" in y|Y|yes|YES|Yes) return 0 ;; *) return 1 ;; esac
}
# proceed "Question": like confirm (default no), but --yes means yes. For steps the person asked for by name.
proceed() { [ "$YES" = 1 ] && return 0; confirm "$1" n; }
rand_hex() { if have openssl; then openssl rand -hex "$1"; else od -An -N"$1" -tx1 /dev/urandom | tr -d ' \n'; fi; }

# set_env FILE KEY VALUE: replace "KEY=" in place, else "#KEY=", else append. A shell, systemd and Docker all read the file,
# so anything but plain characters goes in quotes. The new text is made next to FILE and moved over it: FILE is never half written.
_ENV_TMP=''
cleanup_env_tmp() { [ -z "$_ENV_TMP" ] || rm -f "$_ENV_TMP"; _ENV_TMP=''; }
set_env() {
  local f="$1" k="$2" v="$3" p
  case "$v" in ''|*[!A-Za-z0-9_./:@%+,=-]*) v="\"$(printf '%s' "$v" | sed 's/[\\"$`]/\\&/g')\"" ;; esac
  if [ -L "$f" ]; then f="$(readlink -f "$f")" || return 1; fi   # the file a link points to, not the link
  _ENV_TMP="$(umask 077; mktemp "$f.XXXXXX")" || return 1
  if [ -f "$f" ]; then cp -p "$f" "$_ENV_TMP" 2>/dev/null || chmod 600 "$_ENV_TMP"; fi   # same owner, group and mode
  # a line in use comes before one behind a #, which may be a sentence about the setting
  p="^$k="; grep -q "$p" "$f" 2>/dev/null || p="^#[ \t]*$k="
  # through the environment: awk -v would eat the backslashes
  { cat "$f" 2>/dev/null || true; } | ENV_K="$k" ENV_V="$v" ENV_P="$p" awk '
    !d && $0 ~ ENVIRON["ENV_P"] { print ENVIRON["ENV_K"] "=" ENVIRON["ENV_V"]; d = 1; next } { print }
    END { if (!d) print ENVIRON["ENV_K"] "=" ENVIRON["ENV_V"] }' >"$_ENV_TMP" || { cleanup_env_tmp; return 1; }
  mv -f "$_ENV_TMP" "$f" || { cleanup_env_tmp; return 1; }
  _ENV_TMP=''
}
# get_env FILE KEY: the reverse of set_env. No file or no key gives nothing, and never an error: under "set -e" and
# "pipefail" that would end the script without a word.
get_env() {
  [ -f "$1" ] || return 0
  sed -n "s/^$2=//p" "$1" 2>/dev/null | sed -e '1!d; /^"/!b' -e 's/^"//; s/"$//; s/\\\(["$`\\]\)/\1/g'
}

# Knock first: lsof does not show a port that a program of another user (Docker) has. In a pipe every reader reads to the
# end: "grep -q" or "head" that stops early makes the writer fail, and with "pipefail" the whole line.
port_free() {
  (exec 3<>"/dev/tcp/127.0.0.1/$1") 2>/dev/null && return 1
  if have lsof; then ! lsof -nP -iTCP:"$1" -sTCP:LISTEN >/dev/null 2>&1
  elif have ss; then ! ss -ltn "sport = :$1" 2>/dev/null | grep LISTEN >/dev/null; fi
}
free_port() { local p="$1"; while ! port_free "$p"; do p=$((p + 1)); done; echo "$p"; }
disk_free_mb() { df -Pm "${1:-.}" 2>/dev/null | awk 'NR==2{print $4}'; }
version_ge() { [ "$(printf '%s\n%s\n' "$2" "$1" | sort -V | sed -n 1p)" = "$2" ]; }  # version_ge HAVE NEED
open_url() { if have open; then open "$1" >/dev/null 2>&1 || true; elif have xdg-open; then xdg-open "$1" >/dev/null 2>&1 || true; else say "   $1"; fi; }

# old_version ADDR: the version of the Imperium that answers there, nothing when none does. ADDR is IMPERIUM_ADDR.
answer_at() { case "${1%:*}" in ''|0.0.0.0|'[::]') echo "127.0.0.1:${1##*:}" ;; *) echo "$1" ;; esac; }
old_version() {
  local a; have curl || return 0
  a="$(curl -fsS -m 3 "http://$(answer_at "$1")/healthz" 2>/dev/null)" || return 0
  case "$a" in *'"app":"imperium"'*'"version":"'*) a="${a#*\"version\":\"}"; printf '%s' "${a%%\"*}" ;; esac
}

# After a good install: one question, never silent, never repeated, nothing sent anywhere.
star_prompt() {
  local url="https://github.com/navi-crwn/$REPO"
  [ "$STAR" = no ] && { say "   ${D}If you like $APP: $url${Z}"; return 0; }
  if [ "$STAR" = yes ] || confirm "Open the GitHub page of $APP so you can star it?" y; then
    if have gh && gh auth status >/dev/null 2>&1 && confirm "Star it right now with your GitHub login (gh)?" n; then
      gh api -X PUT "user/starred/navi-crwn/$REPO" >/dev/null 2>&1 && ok "Starred. Thank you!" || { warn "Could not star it; opening the page instead."; open_url "$url"; }
    else
      open_url "$url"
    fi
  fi
  say "   ${D}GitHub: $url${Z}"
}

# Run a step, show it, stop with a clear message when it fails.
step() { local msg="$1"; shift; printf ' %s…%s %s\n' "$D" "$Z" "$msg"; if [ "$DRY" = 1 ]; then say "   (dry run) $*"; return 0; fi; "$@" || die "Step failed: $msg"; }

common_usage() {
cat <<USAGE
Options:
  -y, --yes             No questions: use the defaults and any flags below
      --dir DIR         Install into DIR (default: this folder, or ~/$SLUG when run from a download)
      --name NAME       Name of your site, shown in the pages
      --url URL         Public address (default http://localhost:PORT)
      --port N          Port for the built-in server (default $PORT_DEFAULT)
      --run MODE        $RUN_MODES
      --hub MODE        new (install the HOP hub with this app; default) | existing (join a hub you run)
      --hub-dir DIR     The hub's folder on this computer (existing: join it; new: install it there)
      --hub-url URL     The hub's address, when it is on another computer (with --hub existing)
      --hub-secret S    This app's secret at that hub (or set HOP_SSO_SECRET in the environment)
      --hub-port N      Port of a new hub (default: the first free one from 8000)
      --apps LIST       Afterwards also install these HOP apps (comma list, e.g. pixelhop,notehop; "all")
      --star / --no-star
      --dry-run         Show the steps without running them
  -h, --help
USAGE
}
# ---------------------------------------------------------------------------
# HOP family (the same in every app installer): every app installs together with the HOP hub (HEL.ink,
# HOP ID) and signs people in through it. Two choices: join a hub that runs already, or install the hub
# with this app (and, if you like, pick more apps). There is no "standalone" any more.
# Each installer sets HOP_SLUG (its name at the hub), SHARES_DB (1: keeps its data in the hub's database)
# and, for an app that used to run on its own, HUB_KEY (its .env key for the hub address) and JOIN_NOTE.
# ---------------------------------------------------------------------------
HOP_GIT="${HOP_GIT_BASE:-https://github.com/navi-crwn}"
hub_standalone_gone() {
  bad "--hub standalone is not supported any more."
  {
    say "  Every HOP app now installs together with the HOP hub (HEL.ink): one HOP ID account for every app,"
    say "  and one place to switch apps on and off. Choose one of these instead:"
    say "    --hub new        install the hub next to $APP (all on this computer; a minute more)"
    say "    --hub existing   join a hub you already run: --hub-dir DIR (same computer) or --hub-url URL --hub-secret S"
    say "  An $APP that already runs on its own keeps running: its ./update.sh updates it and offers to join a hub."
  } >&2
  exit 2
}
hub_secret_prompt() {
  if [ "$SHARES_DB" = 1 ] || [ "$HOP_SLUG" = pixelhop ]; then echo "The hub's shared secret (HOP_SSO_SECRET in the hub's .env, hidden)?"
  else echo "The secret of $APP at the hub (hidden; the hub's Admin → Apps page gives it when you add $APP)?"; fi
}
hub_questions() {
  [ "$HUB" = standalone ] && hub_standalone_gone
  # A hub folder given on the command line without --hub: join it when it is installed, else install it there.
  if [ -z "$HUB" ] && [ -n "$HUB_DIR" ]; then if [ -f "$HUB_DIR/.env" ]; then HUB=existing; else HUB=new; fi; fi
  say ""
  say "  ${B}Accounts (HOP ID).${Z} $APP signs people in with the HOP hub (HEL.ink): one account for every HOP app."
  say "    existing  = join a HOP hub I already run"
  say "    new       = install the HOP hub together with $APP now (you can pick more HOP apps after)"
  choose HUB "Which one?" new existing new
  case "$HUB" in
    existing)
      ask HUB_DIR "The hub's folder, if the hub is on this computer (press Enter if it is on another one)?" ""
      case "$HUB_DIR" in "~"*) HUB_DIR="$HOME${HUB_DIR#\~}" ;; esac
      if [ -n "$HUB_DIR" ]; then
        [ -f "$HUB_DIR/artisan" ] && [ -f "$HUB_DIR/.env" ] || die "No installed hub in $HUB_DIR (artisan and .env not both there)."
        HUB_DIR="$(cd "$HUB_DIR" && pwd)"
        HUB_URL="$(get_env "$HUB_DIR/.env" APP_URL)"; HUB_URL="${HUB_URL%/}"
        say "  ${D}Hub: $HUB_URL ($HUB_DIR). $APP adds itself there.${Z}"
      else
        [ "$SHARES_DB" = 1 ] && say "  ${D}$APP keeps its data in the hub's database: from another computer that is the hub's MySQL/MariaDB database (asked next).${Z}"
        ask HUB_URL "Address of the hub (e.g. https://hub.example.com)?" ""
        [ -n "$HUB_URL" ] || die "The hub's address is needed (--hub-url), or its folder on this computer (--hub-dir)."
        HUB_URL="${HUB_URL%/}"
        [ -n "$HUB_SECRET" ] || ask_secret HUB_SECRET "$(hub_secret_prompt)"
        if [ "${#HUB_SECRET}" -lt 32 ]; then
          bad "The secret must be at least 32 characters."
          say "  ${D}Get it at the hub: Admin → Apps → Add $APP (it shows the secret once), or on the hub's computer:${Z}" >&2
          say "    php artisan hop:app-add $HOP_SLUG --url $URL" >&2
          exit 1
        fi
      fi ;;
    new)
      ask HUB_DIR "Install the hub into which folder?" "$(dirname "$DIR")/hel-hub"
      case "$HUB_DIR" in "~"*) HUB_DIR="$HOME${HUB_DIR#\~}" ;; esac ;;
  esac
}
# Where the database of the Imperium in folder $1 is. A path under /data may be one inside a container; the file is
# then in the folder that compose.local.yml mounts there. When that is not known, /data/... is kept as it stands: it may
# be a real folder here, but when no database is in it, nobody can say that there is none.
find_db() {
  local mnt; DB_UNSURE=0
  FOUND_DB="$(get_env "$1/.env" IMPERIUM_DB)"; FOUND_DB="${FOUND_DB:-imperium.db}"   # the program's own default
  case "$FOUND_DB" in /data/*)
    mnt="$(sed -n 's#.*"\(.*\):/data".*#\1#p' "$1/compose.local.yml" 2>/dev/null | sed -n 1p)" || mnt=""
    if [ -n "$mnt" ]; then FOUND_DB="$mnt/${FOUND_DB#/data/}"; else DB_UNSURE=1; fi ;;
  esac
  case "$FOUND_DB" in /*) ;; *) FOUND_DB="$1/${FOUND_DB#./}" ;; esac
}
# Only a folder that can be looked into, and that is surely the right one, can show that there is no database yet.
no_db_yet() { [ "$DB_UNSURE" = 0 ] && [ -d "$(dirname "$1")" ] && [ -x "$(dirname "$1")" ]; }
# Before an app that ran on its own joins a hub: say what changes, keep a copy of its database.
hub_join_check() {
  [ -n "${HUB_KEY:-}" ] && [ -f "$DIR/.env" ] || return 0
  grep -qE "^${HUB_KEY}=.+" "$DIR/.env" 2>/dev/null && return 0
  say ""
  warn "This $APP runs on its own today. Joining a hub changes how people sign in:"
  printf '%s\n' "$JOIN_NOTE" | sed 's/^/     /' >&2
  confirm "Join the hub now?" y || { say "Nothing was changed."; exit 0; }
  JOINING=1
}
hub_join_backup() {
  [ "${JOINING:-0}" = 1 ] && [ -n "${JOIN_DB:-}" ] || return 0
  if [ "$DRY" = 1 ]; then say "   (dry run) copy $JOIN_DB to backups/"; return 0; fi
  if [ ! -f "$JOIN_DB" ]; then
    if no_db_yet "$JOIN_DB"; then say "   No database at $JOIN_DB yet, so there is nothing to copy."; return 0; fi
    die "The database $JOIN_DB cannot be found or reached from this account, so it cannot be copied first and $APP did not join the hub."
  fi
  mkdir -p backups && chmod 700 backups || die "The folder backups/ cannot be made or changed, so the database cannot be copied first."
  local out done=0; out="backups/$HOP_SLUG-before-hub-$(date +%Y%m%d-%H%M%S).db"
  # without a copy there is no way back, so a failed one stops here (the -wal file holds what was saved last)
  if have sqlite3; then
    if (umask 077; sqlite3 "$JOIN_DB" ".backup '$out'") && [ "$(sqlite3 "$out" 'PRAGMA integrity_check;' 2>/dev/null)" = ok ]; then done=1; fi
  elif (umask 077; cp "$JOIN_DB" "$out" && { [ ! -f "$JOIN_DB-wal" ] || cp "$JOIN_DB-wal" "$out-wal"; }); then done=1; fi
  if [ "$done" = 0 ]; then rm -f "$out" "$out-wal"; die "The database could not be copied (see above), so this app did not join the hub. Free some space or check the permissions of $JOIN_DB, then run this again."; fi
  ok "Database copied to $out before joining the hub"
}
# HUB=new: install the hub (or use the one that is there), without its own app checklist.
hub_install_new() {
  hdr "Installing the hub first (HEL.ink)"
  if [ -f "$HUB_DIR/.env" ] && [ -f "$HUB_DIR/artisan" ]; then
    HUB_URL="$(get_env "$HUB_DIR/.env" APP_URL)"; HUB_URL="${HUB_URL%/}"
    ok "A hub is already installed in $HUB_DIR ($HUB_URL): using it"
  else
    if [ -z "$HUB_PORT" ]; then HUB_PORT="$(free_port 8000)"; [ "$HUB_PORT" = "$PORT" ] && HUB_PORT="$(free_port $((PORT + 1)))"; fi
    HUB_URL="http://localhost:$HUB_PORT"
    [ -f "$HUB_DIR/artisan" ] || step "Downloading HEL.ink into $HUB_DIR" git clone --depth 1 "$HOP_GIT/HEL.ink.git" "$HUB_DIR"
    NO_FAMILY=1 step "Installing the hub (needs PHP, Composer and Node)" bash "$HUB_DIR/install.sh" --yes --no-star --dir "$HUB_DIR" --name "HOP" --url "$HUB_URL" --port "$HUB_PORT" --db sqlite ${ADMIN:+--admin "$ADMIN"}
  fi
  [ "$DRY" = 1 ] || HUB_DIR="$(cd "$HUB_DIR" && pwd)"
}
# With the hub on this computer: add this app there (php artisan hop:app-add: registry row, secret, the hub's
# .env, family.list) and take the secret it answers with. Replaces the tinker lines of older installers.
hub_register() {
  [ -n "$HUB_DIR" ] || return 0
  local here; here="$(pwd)"
  if [ "$DRY" = 1 ]; then say "   (dry run) cd $HUB_DIR && $PHP_BIN artisan hop:app-add $HOP_SLUG --url $URL --dir $here --port $PORT --print-secret"; return 0; fi
  have "$PHP_BIN" || die "PHP ($PHP_BIN) is needed to add $APP to the hub in $HUB_DIR."
  (cd "$HUB_DIR" && "$PHP_BIN" artisan list --raw 2>/dev/null | grep -q '^hop:app-add ') \
    || die "The hub in $HUB_DIR is too old to add apps by itself. Update it first:  cd $HUB_DIR && ./update.sh   (then run this again)"
  local s
  s="$(cd "$HUB_DIR" && "$PHP_BIN" artisan hop:app-add "$HOP_SLUG" --url "$URL" --dir "$here" --port "$PORT" --print-secret)" \
    || die "Could not add $APP to the hub in $HUB_DIR (see above)."
  s="$(printf '%s\n' "$s" | tail -n 1)"
  [ "${#s}" -ge 32 ] || die "The hub gave no usable secret for $APP."
  HUB_SECRET="$s"
  ok "Added $APP to the hub ($HUB_URL)"
}
# LinkHop and BioHop: the database settings of the hub, whose database they share.
hub_db_from_hub() {
  [ -n "$HUB_DIR" ] && [ -f "$HUB_DIR/.env" ] || return 0
  DB="$(get_env "$HUB_DIR/.env" DB_CONNECTION)"
  case "$DB" in
    sqlite) DB_PATH="$(get_env "$HUB_DIR/.env" DB_DATABASE)"; [ -n "$DB_PATH" ] || DB_PATH="$HUB_DIR/database/database.sqlite"
            case "$DB_PATH" in /*) ;; *) DB_PATH="$HUB_DIR/$DB_PATH" ;; esac ;;
    mysql|mariadb) DB=mysql; DB_HOST="$(get_env "$HUB_DIR/.env" DB_HOST)"; DB_PORT="$(get_env "$HUB_DIR/.env" DB_PORT)"; DB_NAME="$(get_env "$HUB_DIR/.env" DB_DATABASE)"
                   DB_USER="$(get_env "$HUB_DIR/.env" DB_USERNAME)"; DB_PASS="$(get_env "$HUB_DIR/.env" DB_PASSWORD)" ;;
    *) die "The hub in $HUB_DIR uses a database $APP does not know ('$DB')." ;;
  esac
}
# LinkHop and BioHop: after the migrations, the hub's tables must be there, or every page would be an error.
hub_db_check() {
  [ "$SHARES_DB" = 1 ] && [ "$DRY" = 0 ] || return 0
  local c f
  c="$(get_env .env DB_CONNECTION)"; f="$(get_env .env DB_DATABASE)"
  if [ "$c" = sqlite ]; then
    "$PHP_BIN" -r '$p = new PDO("sqlite:".$argv[1]); foreach (["users", "sessions", "apps"] as $t) { $p->query("select 1 from $t limit 1"); }' "$f" >/dev/null 2>&1 && return 0
  else
    P="$(get_env .env DB_PASSWORD)" "$PHP_BIN" -r '$p = new PDO("mysql:host=".$argv[1].";port=".$argv[2].";dbname=".$argv[3], $argv[4], getenv("P")); foreach (["users", "sessions", "apps"] as $t) { $p->query("select 1 from $t limit 1"); }' \
      "$(get_env .env DB_HOST)" "$(get_env .env DB_PORT)" "$f" "$(get_env .env DB_USERNAME)" >/dev/null 2>&1 && return 0
  fi
  bad "$APP is not installed: its database ($f) is not the hub's (no users, sessions or apps table in it)."
  say "  $APP keeps its data in the hub's database. Run this again with the hub's folder (same computer):" >&2
  say "    ./install.sh --hub existing --hub-dir /path/to/the/hub" >&2
  say "  or, from another computer, the hub's MySQL/MariaDB details (--db mysql --db-host … --db-name …)." >&2
  exit 1
}
# LinkHop and BioHop with the hub on this computer: the database keys of .env are the hub's, also in a kept .env.
hub_db_to_env() {
  [ "$SHARES_DB" = 1 ] && [ -n "$HUB_DIR" ] && [ "$DRY" = 0 ] || return 0
  set_env .env DB_CONNECTION "$DB"
  if [ "$DB" = sqlite ]; then set_env .env DB_DATABASE "$DB_PATH"
  else set_env .env DB_HOST "$DB_HOST"; set_env .env DB_PORT "$DB_PORT"; set_env .env DB_DATABASE "$DB_NAME"; set_env .env DB_USERNAME "$DB_USER"; set_env .env DB_PASSWORD "$DB_PASS"; fi
}
hub_closing() {
  if [ -n "$HUB_DIR" ]; then
    say "  ${B}Start the hub and every app:${Z}  $HUB_DIR/start-all.sh     (sign in at $HUB_URL${ADMIN:+ with $ADMIN}, then open $APP)"
  else
    say "  ${B}At the hub ($HUB_URL):${Z} $APP must be added there once, if that is not done yet: the hub's Admin → Apps page, or on the hub's computer:"
    say "    php artisan hop:app-add $HOP_SLUG --url $URL"
  fi
  say "  ${B}Admin tools:${Z} $APP is managed (users, reports, settings) in Imperium, the HOP admin panel."
  if [ -n "$HUB_DIR" ]; then say "    Install it with:  $HUB_DIR/install-family.sh --add imperium"; else say "    See https://github.com/navi-crwn/Imperium"; fi
}
# HUB=new (or --apps): offer the family checklist to install more HOP apps next to this one.
hub_offer_family() {
  [ -z "${NO_FAMILY:-}" ] && [ -n "$HUB_DIR" ] && [ -f "$HUB_DIR/install-family.sh" ] || return 0
  local f; f=(--hub-dir "$HUB_DIR" --dir "$(dirname "$(pwd)")" --no-star)
  [ "$YES" = 1 ] && f+=(--yes); [ "$DRY" = 1 ] && f+=(--dry-run)
  if [ "$APPS_SET" = 1 ]; then
    hdr "More HOP apps"
    bash "$HUB_DIR/install-family.sh" "${f[@]}" --apps "$APPS" || warn "Not every app was installed (see above): $HUB_DIR/install-family.sh --add APP"
  elif [ "$HUB" = new ] && [ "$YES" = 0 ] && [ "$INTERACTIVE" = 1 ]; then
    if confirm "Install other HOP apps next to $APP now? (you get a checklist)" n; then
      bash "$HUB_DIR/install-family.sh" "${f[@]}" || warn "Not every app was installed (see above): $HUB_DIR/install-family.sh --add APP"
    else
      say "  ${D}Later: $HUB_DIR/install-family.sh --add APP${Z}"
    fi
  fi
}

main() {
# ---------------------------------------------------------------------------
# Install Imperium (Go), the admin panel of the HOP family. It needs the hub (HEL.ink): it signs admins in with
# HOP ID and manages the apps registered there. Safe to run again: an existing .env is kept unless you say no.
# ---------------------------------------------------------------------------
trap cleanup_env_tmp EXIT; trap 'exit 130' INT; trap 'exit 143' TERM
claim_tty "$@"
SELF="${BASH_SOURCE[0]:-$0}"
SELF_DIR="$(cd "$(dirname "$SELF")" 2>/dev/null && pwd || pwd)"
DIR=''; NAME=''; URL=''; PORT=''; RUN=''; HUB=''; HUB_URL=''; HUB_SECRET="${HOP_SSO_SECRET:-}"; HUB_DIR=''; HUB_PORT=''; APPS=''; APPS_SET=0; JOINING=0; ADMIN=''; DATA=''; LANG_UI=''
RUN_MODES='foreground (default) | none (I will run bin/imperium myself, e.g. with deploy/imperium.service)'
HUB_NOTE=''
usage() { say "Usage: ./install.sh [options]"; say ""; common_usage; say "      --data DIR          Where Imperium's database lives (default <folder>/data)"; say "      --lang CODE         Language of the panel: en, id, de, es, fr, ja, pt-BR, ru, zh-CN (default en)"; }
while [ $# -gt 0 ]; do
  case "$1" in
    --dir|--name|--url|--port|--run|--hub|--hub-url|--hub-secret|--data|--hub-dir|--hub-port|--apps|--lang)
      case "${2:-}" in ''|--*) bad "$1 needs a value"; usage; exit 2 ;; esac ;;
  esac
  case "$1" in
    -y|--yes) YES=1 ;; --dry-run) DRY=1 ;; --star) STAR=yes ;; --no-star) STAR=no ;;
    --dir) DIR="$2"; shift ;; --name) NAME="$2"; shift ;; --url) URL="$2"; shift ;; --port) PORT="$2"; shift ;;
    --run) RUN="$2"; shift ;; --hub) HUB="$2"; shift ;; --hub-url) HUB_URL="$2"; shift ;; --hub-secret) HUB_SECRET="$2"; shift ;;
    --data) DATA="$2"; shift ;; --hub-dir) HUB_DIR="$2"; shift ;; --hub-port) HUB_PORT="$2"; shift ;; --apps) APPS="$2"; APPS_SET=1; shift ;; --lang) LANG_UI="$2"; shift ;;
    -h|--help) usage; exit 0 ;;
    *) bad "Unknown option: $1"; usage; exit 2 ;;
  esac; shift
done

say "${B}Imperium${Z} installer"
say "${D}The admin panel of the HOP family. Free and open source. Nothing is sent anywhere; this script only runs on your machine.${Z}"
[ "$(id -u)" = 0 ] && warn "You are running as root. Not needed: the program and its files work as a normal user."

# --- 1. Checks ---------------------------------------------------------------
hdr "Checking this computer"
PROBLEMS=0
need() { bad "$1"; say "     ${D}$2${Z}"; PROBLEMS=$((PROBLEMS + 1)); }
GOWANT="$(sed -n 's/^go \([0-9.]*\).*/\1/p' "$SELF_DIR/go.mod" 2>/dev/null | head -1 || true)"; GOWANT="${GOWANT:-1.27}"
if have go; then
  GOV="$(go env GOVERSION 2>/dev/null | sed 's/^go//')"
  if version_ge "${GOV:-0}" "$GOWANT"; then ok "Go $GOV"; else warn "Go $GOV is older than $GOWANT; Go can fetch the right version itself (GOTOOLCHAIN=auto, default) when it has internet."; fi
else
  need "Go is not installed" "https://go.dev/dl (macOS: brew install go)"
fi
have git && ok "git" || warn "git is not installed (only needed to download or update Imperium)"
have curl && ok "curl" || warn "curl is not installed (only used for the self-test at the end)"
[ "$PROBLEMS" -gt 0 ] && die "$PROBLEMS thing(s) to fix first (see above). Run this again when done; it is safe to repeat."

# --- 2. Questions ------------------------------------------------------------
hdr "A few questions (press Enter for the suggestion)"
if [ -f "$SELF_DIR/go.mod" ] && [ -f "$SELF_DIR/cmd/imperium/main.go" ] && [ -z "$DIR" ]; then DIR="$SELF_DIR"; fi
ask DIR "Install into which folder?" "$HOME/imperium"
case "$DIR" in "~"*) DIR="$HOME${DIR#\~}" ;; /*) ;; *) DIR="$(pwd)/${DIR#./}" ;; esac
# An Imperium that is already in this folder keeps its hub, port, address, database and language unless a flag or an answer
# says otherwise. A new hub or an empty database next to the old one would leave the admins without their accounts and notes.
OLD_ADDR=''; OLD_PORT=''; OLD_URL=''; OLD_LANG=''; OLD_DB=''; OLD_DB_SET=''
if [ -f "$DIR/.env" ]; then
  OLD_ADDR="$(get_env "$DIR/.env" IMPERIUM_ADDR)"; OLD_ADDR="${OLD_ADDR:-127.0.0.1:8100}"   # the program's own default
  OLD_PORT="${OLD_ADDR##*:}"; case "$OLD_PORT" in *[!0-9]*) OLD_PORT='' ;; esac
  OLD_URL="$(get_env "$DIR/.env" IMPERIUM_BASE_URL)"
  OLD_LANG="$(get_env "$DIR/.env" IMPERIUM_LANG)"; OLD_LANG="${OLD_LANG:-en}"; LANG_UI="${LANG_UI:-$OLD_LANG}"
  OLD_DB_SET="$(get_env "$DIR/.env" IMPERIUM_DB)"; find_db "$DIR"; OLD_DB="$FOUND_DB"
  OLD_HUB="$(get_env "$DIR/.env" HOP_URL)"; OLD_SECRET="$(get_env "$DIR/.env" HOP_SSO_SECRET)"
  if [ -n "$OLD_HUB" ] && [ "${#OLD_SECRET}" -ge 32 ] && [ -z "$HUB_DIR$HUB_URL" ] && { [ -z "$HUB" ] || [ "$HUB" = existing ]; }; then
    HUB=existing; HUB_DIR="$(get_env "$DIR/.env" HOP_HUB_DIR)"
    if [ -z "$HUB_DIR" ] || [ ! -f "$HUB_DIR/artisan" ] || [ ! -f "$HUB_DIR/.env" ]; then HUB_DIR=''; HUB_URL="$OLD_HUB"; HUB_SECRET="${HUB_SECRET:-$OLD_SECRET}"; fi
    say "  ${D}Keeping the hub from the existing .env: $OLD_HUB (--hub changes it)${Z}"
  fi
fi
if [ -n "$OLD_PORT" ]; then PORT_SUGGEST="$OLD_PORT"; else PORT_SUGGEST="$(free_port "$PORT_DEFAULT")"; fi
ask PORT "Port?" "$PORT_SUGGEST"
case "$PORT" in ''|*[!0-9]*) die "Port must be a number" ;; esac
if [ -z "$URL" ] && [ -n "$OLD_URL" ]; then
  URL="$OLD_URL"
  case "$URL" in "http://localhost:$OLD_PORT"|"http://127.0.0.1:$OLD_PORT") URL="${URL%:*}:$PORT" ;; esac   # it names the port
  say "  ${D}Keeping the address from the existing .env: $URL${Z}"
fi
ask URL "Address of Imperium (keep it private: a VPN or an access proxy, https:// on a server)?" "http://localhost:$PORT"
URL="${URL%/}"
if [ -n "$OLD_DB" ]; then ask DATA "Where should Imperium's database live?" "$(dirname "$OLD_DB")"; else ask DATA "Where should Imperium's database live?" "$DIR/data"; fi
case "$DATA" in "~"*) DATA="$HOME${DATA#\~}" ;; /*) ;; *) DATA="$DIR/${DATA#./}" ;; esac
DB_NEW="$DATA/imperium.db"   # what goes into .env: the database that is there keeps its place and name
if [ -n "$OLD_DB" ] && [ "${DATA%/}" = "$(dirname "$OLD_DB")" ]; then DB_NEW="${OLD_DB_SET:-$OLD_DB}"
elif [ -n "$OLD_DB" ] && [ ! -f "$DB_NEW" ] && ! { [ ! -f "$OLD_DB" ] && no_db_yet "$OLD_DB"; }; then
  warn "Imperium has a database here: $OLD_DB. There is none in $DATA."
  confirm "Start again with an empty database in $DATA?" n \
    || die "Nothing was changed. To move the database: stop Imperium, move $OLD_DB (with -wal and -shm, if they are there) to $DB_NEW, then run this again."
fi
# The settings name a database that is not there: its disk may not be connected. Without this a new, empty one would be made in its place.
if [ -n "$OLD_DB_SET" ] && [ ! -f "$OLD_DB" ] && [ "$DB_NEW" = "$OLD_DB_SET" ] && [ "$DB_UNSURE" = 0 ]; then
  warn "The .env says that Imperium's database is $OLD_DB, but it is not there. If it is on a disk or share, connect that first."
  confirm "Start with an empty database there?" n || die "Nothing was changed. If you do want an empty database, run this again without --yes and answer y."
fi
ask LANG_UI "Language of the panel (en, id, de, es, fr, ja, pt-BR, ru, zh-CN)?" "en"
hub_questions
choose RUN "How will it run?" foreground foreground none

# --- 3. Summary --------------------------------------------------------------
hdr "Summary"
say "  Folder      $DIR"
say "  Address     $URL   (port $PORT)"
say "  Data        $([ "$DB_NEW" = "$DATA/imperium.db" ] && echo "$DATA" || echo "${OLD_DB:-$DATA}")"
say "  Sign-in     $([ "$HUB" = new ] && echo "HOP ID from a new hub in $HUB_DIR" || echo "HOP ID from the hub ${HUB_URL:-in $HUB_DIR}"), admins only, with two-factor sign-in"
say "  Language    $LANG_UI"
confirm "Install now?" y || { say "Nothing was changed."; exit 0; }
[ "$DRY" = 1 ] && say "${Y}Dry run: nothing below is executed.${Z}"

# --- 4. Get the code (when run from a download) ---------------------------------
if [ ! -f "$DIR/go.mod" ]; then
  have git || die "git is needed to download Imperium"
  step "Downloading Imperium into $DIR" git clone --depth 1 "$HOP_GIT"/Imperium.git "$DIR"
fi
if ! cd "$DIR" 2>/dev/null; then
  if [ "$DRY" = 1 ]; then say "   (dry run) the steps below run in $DIR once it is downloaded"; else die "Cannot enter $DIR"; fi
fi

# --- 5. A copy of the database ------------------------------------------------------
# Run again over an Imperium that is already here, the self-test below starts the new version on its database, and
# that may change it. The copy comes first, so that a failed one leaves the hub and Imperium as they were.
JOINING=1
if [ -f .env ]; then find_db "$(pwd)"; JOIN_DB="$FOUND_DB"; hub_join_backup; fi
if [ -f "$DATA/imperium.db" ] && ! [ "$DATA/imperium.db" -ef "${JOIN_DB:-}" ]; then
  [ -z "${JOIN_DB:-}" ] || sleep 1   # the name of a copy holds the time to the second
  JOIN_DB="$DATA/imperium.db"; DB_UNSURE=0; hub_join_backup
fi

# --- 6. The hub ---------------------------------------------------------------------
if [ "$HUB" = new ]; then
  hub_install_new
  hdr "Back to Imperium"
fi
hub_register   # with the hub on this computer: add Imperium there (a hidden admin client) and take its secret

# --- 7. Install --------------------------------------------------------------------
hdr "Installing"
[ "$DRY" = 1 ] || { mkdir -p bin; [ -d "$DATA" ] || (umask 077; mkdir -p "$DATA"); }
VERSION="$(git describe --tags --always --dirty 2>/dev/null || echo dev)"
step "Building Imperium $VERSION" env CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -X main.version=$VERSION" -o bin/imperium ./cmd/imperium

if [ -f .env ] && [ "$DRY" = 0 ]; then
  if confirm ".env already exists. Keep it?" y; then KEEP_ENV=1; else (umask 077; cp .env ".env.backup-$(date +%Y%m%d%H%M%S)"); KEEP_ENV=0; ok "Old .env saved next to it"; fi
else KEEP_ENV=0; fi
if [ "$KEEP_ENV" = 0 ] && [ "$DRY" = 0 ]; then
  (umask 077; : >.env)
  set_env .env IMPERIUM_ADDR "127.0.0.1:$PORT"
  set_env .env IMPERIUM_DB "$DB_NEW"
  set_env .env IMPERIUM_BASE_URL "$URL"
  set_env .env IMPERIUM_LANG "$LANG_UI"
  set_env .env IMPERIUM_REQUIRE_MFA 1
  case "$URL" in https://*) set_env .env IMPERIUM_TRUST_PROXY 1 ;; *) set_env .env IMPERIUM_TRUST_PROXY 0 ;; esac
  set_env .env IMPERIUM_SESSION_HOURS 2
  chmod 600 .env
  ok "Wrote .env (private to you; never committed)"
fi
if [ "$KEEP_ENV" = 1 ]; then   # what the hub was told above is what the program must use
  if [ -n "$OLD_PORT" ] && [ "$PORT" != "$OLD_PORT" ]; then set_env .env IMPERIUM_ADDR "${OLD_ADDR%:*}:$PORT"; ok "Port changed from $OLD_PORT to $PORT in .env"; fi
  if [ "$URL" != "${OLD_URL%/}" ]; then set_env .env IMPERIUM_BASE_URL "$URL"; ok "Address changed to $URL in .env"
    case "$URL" in https://*) set_env .env IMPERIUM_TRUST_PROXY 1 ;; esac; fi
  if [ "$DB_NEW" != "${OLD_DB_SET:-$OLD_DB}" ]; then set_env .env IMPERIUM_DB "$DB_NEW"; ok "Database changed to $DB_NEW in .env"; fi
  if [ "$LANG_UI" != "$OLD_LANG" ]; then set_env .env IMPERIUM_LANG "$LANG_UI"; ok "Language changed to $LANG_UI in .env"; fi
fi
if [ "$DRY" = 0 ]; then
  set_env .env HOP_URL "$HUB_URL"; set_env .env HOP_SSO_CLIENT imperium; set_env .env HOP_SSO_SECRET "$HUB_SECRET"
  if [ -n "$HUB_DIR$(get_env .env HOP_HUB_DIR)" ]; then set_env .env HOP_HUB_DIR "$HUB_DIR"; fi   # for update.sh and uninstall.sh
  chmod 600 .env
  ok "Connected .env to the hub $HUB_URL"
fi

# --- 8. Run script and self-test -----------------------------------------------------------
if [ "$DRY" = 0 ]; then
  cat >start.sh <<'START'
#!/usr/bin/env bash
# Start Imperium. Stop with Ctrl+C.
cd "$(dirname "$0")"
set -a; . ./.env; set +a
exec ./bin/imperium
START
  chmod +x start.sh
fi
if [ "$DRY" = 0 ] && ! port_free "$PORT"; then
  hdr "Self-test"
  warn "Port $PORT is in use, most likely by the Imperium that is already running, so the new program was not tried. Stop that one and start it again with ./start.sh."
elif [ "$DRY" = 0 ] && have curl; then
  hdr "Self-test"
  ( set -a; . ./.env; set +a; exec ./bin/imperium ) >/tmp/imperium-selftest.log 2>&1 &
  TESTPID=$!
  UP=0; for i in 1 2 3 4 5 6 7 8 9 10 11 12 13 14 15; do
    if curl -fsS "http://127.0.0.1:$PORT/healthz" >/dev/null 2>&1; then UP=1; break; fi
    kill -0 "$TESTPID" 2>/dev/null || break
    sleep 1
  done
  kill "$TESTPID" 2>/dev/null || true; wait "$TESTPID" 2>/dev/null || true
  if [ "$UP" = 1 ]; then ok "Imperium started and answered on port $PORT"; else bad "It did not answer. Log: /tmp/imperium-selftest.log"; tail -5 /tmp/imperium-selftest.log >&2; exit 1; fi
fi

hdr "Done"
if [ "$DRY" = 1 ]; then ok "Dry run finished: nothing was installed"; else ok "Imperium is installed in $DIR"; fi
say ""
say "  ${B}Start it:${Z}   cd $DIR && ./start.sh"
say "  ${B}Open it:${Z}    $URL"
say "  ${B}Who gets in:${Z} accounts with an admin role at the hub (the owner first), with two-factor sign-in:"
say "              turn it on at the hub first (Settings → Two-factor authentication)."
if [ -n "$HUB_DIR" ]; then
  say "  ${B}Start the hub and every app:${Z}  $HUB_DIR/start-all.sh"
else
  say "  ${B}At the hub ($HUB_URL):${Z} Imperium must be added there once, if that is not done yet: Admin → Apps → Add Imperium, or there:"
  say "    php artisan hop:app-add imperium --url $URL"
fi
say "  ${B}On a server:${Z} keep Imperium off the open internet (a VPN or an access proxy) and use deploy/imperium.service."
say "  Update later with ./update.sh · remove with ./uninstall.sh"
say ""
if [ "$DRY" = 0 ]; then star_prompt; fi

}
main "$@"; exit $?
