#!/usr/bin/env bash
# Imperium: uninstall. Run it in the folder where Imperium is installed. --help lists the options.
APP='Imperium'; SLUG='imperium'; HOP_SLUG='imperium'; HUB_KEY='HOP_URL'; REPO='Imperium'; PORT_DEFAULT=8090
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
# HOP family: take this app off the hub it was added to (php artisan hop:app-remove there: the registry row is
# switched off, the hub's .env says disabled, family.list and so start-all.sh drop it). Without the hub on this
# computer, say what to do there.
hop_leave_hub() {
  local hd c php="${PHP_BIN:-php}"
  hd="$(get_env .env HOP_HUB_DIR 2>/dev/null || true)"
  if [ -z "$hd" ]; then
    for c in "$(dirname "$SELF_DIR")/hel-hub" "$(dirname "$SELF_DIR")/hub"; do
      if [ -f "$c/family.list" ] && grep -qE "^$HOP_SLUG [0-9]+ $SELF_DIR\$" "$c/family.list"; then hd="$c"; break; fi
    done
  fi
  if [ -n "$hd" ] && [ -f "$hd/artisan" ]; then
    if [ "$DRY" = 1 ]; then say "   (dry run) cd $hd && $php artisan hop:app-remove $HOP_SLUG"
    elif (cd "$hd" && "$php" artisan hop:app-remove "$HOP_SLUG" >/dev/null 2>&1); then ok "Taken off the hub in $hd: its launcher and start-all.sh no longer list $APP"
    else warn "Could not take $APP off the hub in $hd. There, run:  php artisan hop:app-remove $HOP_SLUG"; fi
  elif grep -qE "^$HUB_KEY=.+" .env 2>/dev/null; then
    say "  At the hub ($(get_env .env "$HUB_KEY")), take $APP off the list: Admin → Apps → Turn off, or there:  php artisan hop:app-remove $HOP_SLUG"
  fi
}
main() {
# ---------------------------------------------------------------------------
# Uninstall Imperium (Go). By default only the built program and the start script go, and Imperium is taken off
# the hub. Its database (audit log, notes) goes only with --purge.
# ---------------------------------------------------------------------------
PURGE=0
while [ $# -gt 0 ]; do
  case "$1" in
    -y|--yes) YES=1 ;; --dry-run) DRY=1 ;; --purge) PURGE=1 ;;
    -h|--help) say "Usage: ./uninstall.sh [--purge] [--yes] [--dry-run]"; say "  --purge  also delete .env, the database and backups/ (asks you to type IMPERIUM)"; exit 0 ;;
    *) bad "Unknown option: $1"; exit 2 ;;
  esac; shift
done
SELF_DIR="$(cd "$(dirname "${BASH_SOURCE[0]:-$0}")" && pwd)"
cd "$SELF_DIR"
[ -f go.mod ] && [ -f cmd/imperium/main.go ] || die "Run this from the Imperium folder (cmd/imperium not found here)."
hdr "Uninstalling Imperium from $SELF_DIR"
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
find_db "$SELF_DIR"; DBF="$FOUND_DB"
# A path that may belong to a container is never deleted here, and a database that is not found is named.
if [ "$DB_UNSURE" = 1 ] || [ ! -f "$DBF" ]; then DB_LEFT="$DBF"; DBF=""; else DB_LEFT=""; fi
say "  Will remove:     bin/  start.sh   and take Imperium off the hub (admins can no longer sign in to it)"
if [ "$PURGE" = 1 ]; then say "  ${R}Will also delete:${Z}  .env  backups/  ${DBF:-(no database found at $DB_LEFT)}"; else say "  Will keep:       .env  ${DBF:-$DB_LEFT}  backups/   (run with --purge to remove them too)"; fi
proceed "Continue?" || { say "Nothing was changed."; exit 0; }
if [ "$PURGE" = 1 ] && [ "$YES" = 0 ]; then
  ask CONFIRM_NAME "Type IMPERIUM to confirm deleting its data" ""
  [ "$CONFIRM_NAME" = IMPERIUM ] || die "Not confirmed: nothing was changed."
fi
hop_leave_hub
rm_() { for p in "$@"; do if [ -e "$p" ] || [ -L "$p" ]; then if [ "$DRY" = 1 ]; then say "   (dry run) rm -rf $p"; else rm -rf "$p" && ok "Removed $p"; fi; fi; done; }
rm_ bin start.sh
if [ "$PURGE" = 1 ]; then rm_ .env backups; [ -n "$DBF" ] && rm_ "$DBF" "$DBF-wal" "$DBF-shm"; fi
hdr "Done"
if [ "$PURGE" = 1 ] && [ -n "$DB_LEFT" ]; then warn "No database was deleted: .env says it is $DB_LEFT, and it was not found there for certain. If you still have one, delete it yourself."; fi
if [ "$DRY" = 1 ]; then ok "Dry run finished: nothing was removed"; else ok "Imperium was removed from this folder."; fi
say "  The folder itself ($SELF_DIR) is still here: delete it yourself when you are sure:  rm -rf $SELF_DIR"

}
main "$@"; exit $?
