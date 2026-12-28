#!/usr/bin/env bash
# scripts/tahap0-sudo.sh in a container, with stand-ins for the programs that reach outside: tailscale, systemctl, nginx,
# curl, certbot, apt-get and crontab. visudo is the real one. The deploy answers y, t, t, t, t, t, t to install only step 1.
set -euo pipefail
repo=$(cd "$(dirname "$0")/.." && pwd)
if [ "${1:-}" != inside ]; then
  exec docker run --rm --name "${TEST_CONTAINER:-tahap0-steps-test}" -v "$repo:/home/carawin/imperium:ro" "${TEST_IMAGE:-ubuntu:24.04}" bash /home/carawin/imperium/tests/test_tahap0_steps.sh inside
fi

[ -f /.dockerenv ] || { echo "only runs in its container"; exit 1; }
fail() { echo "FAIL: $1"; tail -40 /tmp/log 2>/dev/null; exit 1; }
export DEBIAN_FRONTEND=noninteractive
command -v visudo >/dev/null && command -v python3 >/dev/null || { apt-get update && apt-get install -y --no-install-recommends sudo python3; } >/tmp/apt.log 2>&1 || { tail /tmp/apt.log; fail "packages"; }
useradd -m carawin 2>/dev/null || true
for u in notehop filehop payhop imperium; do useradd -r $u; done
mkdir -p /etc/nginx/sites-{available,enabled} /etc/notehop
for c in systemctl nginx certbot apt-get crontab pkill; do printf '#!/bin/sh\necho "%s $*" >> /tmp/calls\n' $c > /usr/local/bin/$c; done
printf '#!/bin/sh\necho 100.64.1.2\n' > /usr/local/bin/tailscale
cat > /usr/local/bin/curl <<'C'
#!/bin/sh
echo "curl $*" >> /tmp/calls
case "$*" in *dns_records\?*) echo '{"result":[]}' ;; *zones\?*) echo '{"result":[{"id":"zone1"}]}' ;; esac
C
chmod +x /usr/local/bin/*
S=/home/carawin/imperium/scripts/tahap0-sudo.sh
run() { : > /tmp/calls; rc=0; printf "$1" | bash "$S" >/tmp/log 2>&1 || rc=$?; }

# Only step 1, answered as the deploy does, with and without the question about NOTEHOP_ADMINS.
for admins in "" somebody; do
  rm -f /etc/sudoers.d/hop-backup; echo "NOTEHOP_ADMINS=$admins" > /etc/notehop/notehop.env
  run 'y\nt\nt\nt\nt\nt\nt\n'
  [ "$rc" = 0 ] || fail "step 1 alone ends with $rc"
  grep -q "sudoers OK" /tmp/log && visudo -cf /etc/sudoers.d/hop-backup >/dev/null || fail "step 1 did not install the rules"
  grep -q "NOTEHOP_ADMINS=$admins" /etc/notehop/notehop.env || fail "step 2 ran"
  ! grep -qE "certbot|crontab|nginx|enable|restart" /tmp/calls || fail "another step ran: $(cat /tmp/calls)"
done
echo "NOTEHOP_ADMINS=" > /etc/notehop/notehop.env

# Step 1 does not need Tailscale.
mv /usr/local/bin/tailscale /tmp/tailscale; rm -f /etc/sudoers.d/hop-backup
run 'y\nt\nt\nt\nt\nt\nt\n'; [ "$rc" = 0 ] && [ -f /etc/sudoers.d/hop-backup ] || fail "step 1 stops without tailscale"
run 't\nt\ny\n'; [ "$rc" = 1 ] && [ ! -s /tmp/calls ] || fail "step 4 went on without an address"
mv /tmp/tailscale /usr/local/bin/tailscale

# Step 4 asks for the e-mail address, and changes nothing without one.
mkdir -p /root/.secrets; echo "dns_cloudflare_api_token = tok" > /root/.secrets/cloudflare.ini
run 't\nt\ny\n\n'; [ "$rc" = 1 ] && [ ! -s /tmp/calls ] && [ ! -e /etc/nginx/sites-available/imperium.hel.ink ] || fail "step 4 went on without an e-mail address"
check4() {
  [ "$rc" = 0 ] || fail "step 4 ends with $rc"
  grep -q "^certbot .*-m $1 " /tmp/calls || fail "certbot did not get $1"
  v=/etc/nginx/sites-available/imperium.hel.ink
  grep -q "listen 100.64.1.2:80;" $v && grep -q "listen 100.64.1.2:443 ssl" $v && ! grep -q __ $v || fail "the nginx file has no address"
  grep -q '"content":"100.64.1.2"' /tmp/calls || fail "DNS did not get the address"
}
run 't\nt\ny\ncert@example.test\nt\nt\n'; check4 cert@example.test
export CERT_EMAIL=env@example.test; run 't\nt\ny\nt\nt\n'; check4 env@example.test
echo "ok"
