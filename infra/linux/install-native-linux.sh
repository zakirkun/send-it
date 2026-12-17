#!/usr/bin/env bash
# =============================================================================
# Send-It Native Linux Provisioner (Ubuntu 24.04 LTS / Debian 12 Bookworm)
# Installs Send-It natively on Linux WITHOUT Docker:
#   - Choice of Native Mail Driver: kumomta | postfix | direct_mx
#   - Native Rspamd (Outbound Guard), Valkey/Redis, ClamAV, Certbot TLS
#   - 2048-bit RSA DKIM keypair + DNS TXT helper
#   - Hardened systemd units + UFW firewall + TCP sysctl tuning
#
# Usage:
#   sudo ./infra/linux/install-native-linux.sh \
#     --driver=kumomta \
#     --hostname=mta01.yourdomain.com \
#     --domain=yourdomain.com \
#     --email=postmaster@yourdomain.com
# =============================================================================
set -euo pipefail

DRIVER="kumomta"
MAIL_HOSTNAME="$(hostname -f)"
MAIL_DOMAIN=""
ADMIN_EMAIL=""
REPO_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"

for arg in "$@"; do
  case "$arg" in
    --driver=*)   DRIVER="${arg#*=}" ;;
    --hostname=*) MAIL_HOSTNAME="${arg#*=}" ;;
    --domain=*)   MAIL_DOMAIN="${arg#*=}" ;;
    --email=*)    ADMIN_EMAIL="${arg#*=}" ;;
    *) echo "Unknown argument: $arg"; exit 1 ;;
  esac
done

if [[ $EUID -ne 0 ]]; then
  echo "ERROR: Please run as root (sudo)." >&2
  exit 1
fi

if [[ -z "$MAIL_DOMAIN" ]]; then
  MAIL_DOMAIN="${MAIL_HOSTNAME#*.}"
fi

echo "==> Installing Send-It Native Linux Stack"
echo "    Driver:   $DRIVER"
echo "    Hostname: $MAIL_HOSTNAME"
echo "    Domain:   $MAIL_DOMAIN"

# 1. Base Packages & Dedicated Service User
export DEBIAN_FRONTEND=noninteractive
apt-get update -y
apt-get install -y curl gnupg2 lsb-release ca-certificates ufw openssl certbot redis-server clamav-daemon build-essential

if ! id -u sendit >/dev/null 2>&1; then
  useradd --system --no-create-home --shell /usr/sbin/nologin sendit
fi

mkdir -p /etc/send-it/dkim /var/log/send-it /var/lib/send-it
chown -R root:sendit /etc/send-it
chown -R sendit:sendit /var/lib/send-it /var/log/send-it
chmod 750 /etc/send-it /etc/send-it/dkim /var/lib/send-it

# 2. Kernel TCP & Socket Tuning for High-Throughput SMTP
install -m 644 "$REPO_ROOT/infra/linux/sysctl-smtp.conf" /etc/sysctl.d/99-sendit-smtp.conf
sysctl --system >/dev/null

# 3. Generate 2048-bit RSA DKIM Keypair (Selector: s1) if not present
if [[ ! -f /etc/send-it/dkim/s1.key ]]; then
  openssl genrsa -out /etc/send-it/dkim/s1.key 2048
  openssl rsa -in /etc/send-it/dkim/s1.key -pubout -out /etc/send-it/dkim/s1.pub
  chown root:sendit /etc/send-it/dkim/s1.key
  chmod 640 /etc/send-it/dkim/s1.key
  chmod 644 /etc/send-it/dkim/s1.pub
fi

# 4. Install Native Rspamd (Layer 3 Outbound Spam Scanner)
CODENAME="$(lsb_release -cs)"
mkdir -p /etc/apt/keyrings
curl -fsSL https://rspamd.com/apt-stable/gpg.key | gpg --dearmor --yes -o /etc/apt/keyrings/rspamd.gpg
echo "deb [signed-by=/etc/apt/keyrings/rspamd.gpg] https://rspamd.com/apt-stable/ ${CODENAME} main" > /etc/apt/sources.list.d/rspamd.list
apt-get update -y
apt-get install -y rspamd
install -m 644 "$REPO_ROOT/infra/rspamd/local.d/settings.conf" /etc/rspamd/local.d/settings.conf
systemctl enable --now rspamd

# 5. Install Selected Native Linux Mail Driver
MAIL_DRIVER_ENV="$DRIVER"
case "$DRIVER" in
  kumomta)
    echo "==> Installing Native KumoMTA..."
    curl -fsSL https://openrepo.kumomta.com/files/kumomta-ubuntu-24.04.gpg | gpg --dearmor --yes -o /etc/apt/keyrings/kumomta.gpg || true
    echo "deb [signed-by=/etc/apt/keyrings/kumomta.gpg] https://openrepo.kumomta.com/ubuntu24/ /" > /etc/apt/sources.list.d/kumomta.list
    apt-get update -y
    apt-get install -y kumomta
    mkdir -p /opt/kumomta/etc/policy /var/spool/kumomta/data /var/spool/kumomta/meta
    install -m 644 "$REPO_ROOT/infra/kumomta/init.lua" /opt/kumomta/etc/policy/init.lua
    # Disable DEV_SINK_HOST in production so KumoMTA delivers directly to internet MX / AWS SES
    chown -R kumod:kumod /var/spool/kumomta
    systemctl enable --now kumomta
    MAIL_DRIVER_ENV="kumomta"
    ;;

  postfix)
    echo "==> Installing Native Postfix + OpenDKIM..."
    debconf-set-selections <<< "postfix postfix/mailname string ${MAIL_HOSTNAME}"
    debconf-set-selections <<< "postfix postfix/main_mailer_type string 'Internet Site'"
    apt-get install -y postfix opendkim opendkim-tools
    sed \
      -e "s/{{MAIL_HOSTNAME}}/${MAIL_HOSTNAME}/g" \
      -e "s/{{MAIL_DOMAIN}}/${MAIL_DOMAIN}/g" \
      "$REPO_ROOT/infra/linux/postfix/main.cf.tmpl" > /etc/postfix/main.cf
    systemctl enable --now opendkim postfix
    MAIL_DRIVER_ENV="sendmail"
    ;;

  direct_mx)
    echo "==> Configuring Pure-Go Native Direct-MX Mode (no external MTA daemon required)..."
    MAIL_DRIVER_ENV="direct_mx"
    ;;

  *)
    echo "ERROR: Invalid --driver=${DRIVER}. Must be kumomta, postfix, or direct_mx." >&2
    exit 1
    ;;
esac

# 6. Install / Build Native Linux Send-It Binaries
if [[ -f "$REPO_ROOT/dist/linux-amd64/sendit-ingest-api" ]]; then
  install -m 755 "$REPO_ROOT/dist/linux-amd64/sendit-ingest-api" /usr/local/bin/sendit-ingest-api
  install -m 755 "$REPO_ROOT/dist/linux-amd64/sendit-smtp-ingress" /usr/local/bin/sendit-smtp-ingress
elif command -v go >/dev/null 2>&1; then
  echo "==> Compiling Go binaries natively on Linux..."
  (cd "$REPO_ROOT/services/go" && CGO_ENABLED=0 go build -o /usr/local/bin/sendit-ingest-api ./cmd/ingest-api)
  (cd "$REPO_ROOT/services/go" && CGO_ENABLED=0 go build -o /usr/local/bin/sendit-smtp-ingress ./cmd/smtp-ingress)
fi

if command -v cargo >/dev/null 2>&1; then
  echo "==> Compiling Rust guard-engine natively on Linux..."
  (cd "$REPO_ROOT/services/rust/guard-engine" && cargo build --release && install -m 755 target/release/guard-engine /usr/local/bin/sendit-guard-engine)
fi

# 7. Write /etc/send-it/send-it.env (if absent)
if [[ ! -f /etc/send-it/send-it.env ]]; then
  sed \
    -e "s/^MAIL_DRIVER=.*/MAIL_DRIVER=${MAIL_DRIVER_ENV}/" \
    -e "s/^MAIL_HOSTNAME=.*/MAIL_HOSTNAME=${MAIL_HOSTNAME}/" \
    -e "s/^DKIM_DOMAIN=.*/DKIM_DOMAIN=${MAIL_DOMAIN}/" \
    -e "s|mta01.send-it.io|${MAIL_HOSTNAME}|g" \
    "$REPO_ROOT/infra/linux/send-it.env.example" > /etc/send-it/send-it.env
  chown root:sendit /etc/send-it/send-it.env
  chmod 640 /etc/send-it/send-it.env
fi

# 8. Install Hardened Systemd Units
install -m 644 "$REPO_ROOT/infra/linux/systemd/sendit-guard-engine.service" /etc/systemd/system/
install -m 644 "$REPO_ROOT/infra/linux/systemd/sendit-ingest-api.service" /etc/systemd/system/
install -m 644 "$REPO_ROOT/infra/linux/systemd/sendit-smtp-ingress.service" /etc/systemd/system/
systemctl daemon-reload

# 9. Configure UFW Firewall
ufw allow 22/tcp comment "SSH"
ufw allow 25/tcp comment "SMTP MX"
ufw allow 80/tcp comment "HTTP / ACME"
ufw allow 443/tcp comment "HTTPS API"
ufw allow 465/tcp comment "SMTPS Implicit TLS"
ufw allow 587/tcp comment "SMTP Submission STARTTLS"
ufw allow 2525/tcp comment "SMTP Alt Submission"
ufw --force enable

# 10. Optional Let's Encrypt TLS Issuance
if [[ -n "$ADMIN_EMAIL" ]]; then
  echo "==> Requesting Let's Encrypt TLS certificate for ${MAIL_HOSTNAME}..."
  certbot certonly --standalone --non-interactive --agree-tos -m "$ADMIN_EMAIL" -d "$MAIL_HOSTNAME" || \
    echo "WARN: Certbot failed (ensure A record points to this server). Re-run certbot manually."
fi

# Print DKIM Public DNS TXT Record
DKIM_PUB="$(grep -v '^-----' /etc/send-it/dkim/s1.pub | tr -d '\n')"
echo ""
echo "============================================================================="
echo "Send-It Native Linux Setup Complete!"
echo "============================================================================="
echo "1. Set Reverse DNS (PTR) at your VPS/IP provider: <SERVER_IP> -> ${MAIL_HOSTNAME}"
echo "2. Publish these DNS records for ${MAIL_DOMAIN}:"
echo "   TXT  s1._domainkey.${MAIL_DOMAIN}  \"v=DKIM1; k=rsa; p=${DKIM_PUB}\""
echo "   TXT  ${MAIL_DOMAIN}                \"v=spf1 ip4:<SERVER_IP> ~all\""
echo "   TXT  _dmarc.${MAIL_DOMAIN}         \"v=DMARC1; p=quarantine; rua=mailto:dmarc@${MAIL_DOMAIN}\""
echo "3. Edit /etc/send-it/send-it.env (set real API keys) and start services:"
echo "   systemctl enable --now sendit-guard-engine sendit-ingest-api sendit-smtp-ingress"
echo "============================================================================="
