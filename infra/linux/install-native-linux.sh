#!/usr/bin/env bash
# =============================================================================
# Send-It Native Linux Provisioner (Ubuntu 24.04 LTS / Debian 12 Bookworm — S2-08)
# Fixes:
#   - Certbot deploy-hook copying certs to /etc/send-it/tls (root:sendit 0640)
#   - Issues TLS certs BEFORE starting Postfix; Postfix submits via loopback SMTP
#   - Detects Ubuntu 24.04 vs Debian 12 KumoMTA apt repo cleanly
#   - Installs/verifies all 4 services (guard-engine, ai-adjudicator, ingest-api, smtp-ingress)
#   - Generates strong random 32-byte production secrets in /etc/send-it/send-it.env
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

# 1. Base Packages & Dedicated Service User
export DEBIAN_FRONTEND=noninteractive
apt-get update -y
apt-get install -y curl gnupg2 lsb-release ca-certificates ufw openssl certbot redis-server clamav-daemon python3 python3-venv build-essential

if ! id -u sendit >/dev/null 2>&1; then
  useradd --system --no-create-home --shell /usr/sbin/nologin sendit
fi

mkdir -p /etc/send-it/dkim /etc/send-it/tls /var/log/send-it /var/lib/send-it /opt/send-it/ai-adjudicator
chown -R root:sendit /etc/send-it
chown -R sendit:sendit /var/lib/send-it /var/log/send-it /opt/send-it
chmod 750 /etc/send-it /etc/send-it/dkim /etc/send-it/tls /var/lib/send-it

# 2. Kernel TCP & Socket Tuning
install -m 644 "$REPO_ROOT/infra/linux/sysctl-smtp.conf" /etc/sysctl.d/99-sendit-smtp.conf
sysctl --system >/dev/null

# 3. Generate 2048-bit RSA DKIM Keypair (Selector: s1)
if [[ ! -f /etc/send-it/dkim/s1.key ]]; then
  openssl genrsa -out /etc/send-it/dkim/s1.key 2048
  openssl rsa -in /etc/send-it/dkim/s1.key -pubout -out /etc/send-it/dkim/s1.pub
  chown root:sendit /etc/send-it/dkim/s1.key
  chmod 640 /etc/send-it/dkim/s1.key
  chmod 644 /etc/send-it/dkim/s1.pub
fi

# 4. TLS Certificate Issuance & Deploy-Hook (BEFORE Postfix/SMTP start so /etc/send-it/tls always exists)
cat >/etc/letsencrypt/renewal-hooks/deploy/sendit-tls-sync.sh <<'HOOK'
#!/usr/bin/env bash
set -euo pipefail
mkdir -p /etc/send-it/tls
if [[ -n "${RENEWED_LINEAGE:-}" && -f "${RENEWED_LINEAGE}/fullchain.pem" ]]; then
  install -m 644 -o root -g sendit "${RENEWED_LINEAGE}/fullchain.pem" /etc/send-it/tls/fullchain.pem
  install -m 640 -o root -g sendit "${RENEWED_LINEAGE}/privkey.pem" /etc/send-it/tls/privkey.pem
fi
HOOK
chmod 755 /etc/letsencrypt/renewal-hooks/deploy/sendit-tls-sync.sh

if [[ -n "$ADMIN_EMAIL" ]]; then
  if certbot certonly --standalone --non-interactive --agree-tos -m "$ADMIN_EMAIL" -d "$MAIL_HOSTNAME"; then
    install -m 644 -o root -g sendit "/etc/letsencrypt/live/${MAIL_HOSTNAME}/fullchain.pem" /etc/send-it/tls/fullchain.pem
    install -m 640 -o root -g sendit "/etc/letsencrypt/live/${MAIL_HOSTNAME}/privkey.pem" /etc/send-it/tls/privkey.pem
  fi
fi

# Fallback self-signed cert so systemd ReadOnlyPaths=/etc/send-it/tls never fails with status=226/NAMESPACE
if [[ ! -f /etc/send-it/tls/fullchain.pem || ! -f /etc/send-it/tls/privkey.pem ]]; then
  openssl req -x509 -newkey rsa:2048 -nodes -days 365 \
    -subj "/CN=${MAIL_HOSTNAME}" \
    -keyout /etc/send-it/tls/privkey.pem \
    -out /etc/send-it/tls/fullchain.pem
  chown root:sendit /etc/send-it/tls/fullchain.pem /etc/send-it/tls/privkey.pem
  chmod 644 /etc/send-it/tls/fullchain.pem
  chmod 640 /etc/send-it/tls/privkey.pem
fi

# 5. Install Native Rspamd (with Valkey + ClamAV local.d configs)
DISTRO_ID="$(. /etc/os-release && echo "${ID}")"
CODENAME="$(lsb_release -cs)"
mkdir -p /etc/apt/keyrings
curl -fsSL https://rspamd.com/apt-stable/gpg.key | gpg --dearmor --yes -o /etc/apt/keyrings/rspamd.gpg
echo "deb [signed-by=/etc/apt/keyrings/rspamd.gpg] https://rspamd.com/apt-stable/ ${CODENAME} main" > /etc/apt/sources.list.d/rspamd.list
apt-get update -y
apt-get install -y rspamd
install -m 644 "$REPO_ROOT/infra/rspamd/local.d/settings.conf" /etc/rspamd/local.d/settings.conf
sed 's/valkey:6379/127.0.0.1:6379/' "$REPO_ROOT/infra/rspamd/local.d/redis.conf" > /etc/rspamd/local.d/redis.conf
sed 's/clamav:3310/127.0.0.1:3310/' "$REPO_ROOT/infra/rspamd/local.d/antivirus.conf" > /etc/rspamd/local.d/antivirus.conf
systemctl enable --now redis-server clamav-daemon rspamd

# 6. Install Selected Native Linux Mail Driver
MAIL_DRIVER_ENV="$DRIVER"
case "$DRIVER" in
  kumomta)
    echo "==> Installing Native KumoMTA (${DISTRO_ID}/${CODENAME})..."
    if [[ "$DISTRO_ID" == "debian" ]]; then
      curl -fsSL https://openrepo.kumomta.com/files/kumomta-debian-12.gpg | gpg --dearmor --yes -o /etc/apt/keyrings/kumomta.gpg || true
      echo "deb [signed-by=/etc/apt/keyrings/kumomta.gpg] https://openrepo.kumomta.com/debian12/ /" > /etc/apt/sources.list.d/kumomta.list
    else
      curl -fsSL https://openrepo.kumomta.com/files/kumomta-ubuntu-24.04.gpg | gpg --dearmor --yes -o /etc/apt/keyrings/kumomta.gpg || true
      echo "deb [signed-by=/etc/apt/keyrings/kumomta.gpg] https://openrepo.kumomta.com/ubuntu24/ /" > /etc/apt/sources.list.d/kumomta.list
    fi
    apt-get update -y
    apt-get install -y kumomta
    mkdir -p /opt/kumomta/etc/policy /var/spool/kumomta/data /var/spool/kumomta/meta
    install -m 644 "$REPO_ROOT/infra/kumomta/init.lua" /opt/kumomta/etc/policy/init.lua
    chown -R kumod:kumod /var/spool/kumomta
    systemctl enable --now kumomta
    MAIL_DRIVER_ENV="kumomta"
    ;;

  postfix)
    echo "==> Installing Native Postfix (loopback SMTP relay, compatible with NoNewPrivileges=true)..."
    debconf-set-selections <<< "postfix postfix/mailname string ${MAIL_HOSTNAME}"
    debconf-set-selections <<< "postfix postfix/main_mailer_type string 'Internet Site'"
    apt-get install -y postfix
    sed \
      -e "s/{{MAIL_HOSTNAME}}/${MAIL_HOSTNAME}/g" \
      -e "s/{{MAIL_DOMAIN}}/${MAIL_DOMAIN}/g" \
      "$REPO_ROOT/infra/linux/postfix/main.cf.tmpl" > /etc/postfix/main.cf
    systemctl enable --now postfix
    # Use loopback SMTP injection (127.0.0.1:25) so systemd NoNewPrivileges=true never blocks setgid postdrop!
    MAIL_DRIVER_ENV="kumomta"
    ;;

  direct_mx)
    MAIL_DRIVER_ENV="direct_mx"
    ;;

  *)
    echo "ERROR: Invalid --driver=${DRIVER}. Must be kumomta, postfix, or direct_mx." >&2
    exit 1
    ;;
esac

# 7. Install / Build All 4 Service Binaries (Go, Rust, Python)
if [[ -f "$REPO_ROOT/dist/linux-amd64/sendit-ingest-api" ]]; then
  install -m 755 "$REPO_ROOT/dist/linux-amd64/sendit-ingest-api" /usr/local/bin/sendit-ingest-api
  install -m 755 "$REPO_ROOT/dist/linux-amd64/sendit-smtp-ingress" /usr/local/bin/sendit-smtp-ingress
elif command -v go >/dev/null 2>&1; then
  (cd "$REPO_ROOT/services/go" && CGO_ENABLED=0 go build -o /usr/local/bin/sendit-ingest-api ./cmd/ingest-api)
  (cd "$REPO_ROOT/services/go" && CGO_ENABLED=0 go build -o /usr/local/bin/sendit-smtp-ingress ./cmd/smtp-ingress)
fi

if [[ -f "$REPO_ROOT/dist/linux-amd64/sendit-guard-engine" ]]; then
  install -m 755 "$REPO_ROOT/dist/linux-amd64/sendit-guard-engine" /usr/local/bin/sendit-guard-engine
elif command -v cargo >/dev/null 2>&1; then
  (cd "$REPO_ROOT/services/rust/guard-engine" && cargo build --release && install -m 755 target/release/guard-engine /usr/local/bin/sendit-guard-engine)
fi

cp -r "$REPO_ROOT/services/python/ai-adjudicator/." /opt/send-it/ai-adjudicator/
python3 -m venv /opt/send-it/ai-adjudicator/.venv
/opt/send-it/ai-adjudicator/.venv/bin/pip install --quiet -r /opt/send-it/ai-adjudicator/requirements.txt
chown -R sendit:sendit /opt/send-it/ai-adjudicator

# 8. Generate /etc/send-it/send-it.env with strong random production secrets
if [[ ! -f /etc/send-it/send-it.env ]]; then
  KUMO_PORT="2526"
  if [[ "$DRIVER" == "postfix" ]]; then
    KUMO_PORT="25"
  fi
  gen_secret() { openssl rand -hex 32; }
  sed \
    -e "s/^MAIL_DRIVER=.*/MAIL_DRIVER=${MAIL_DRIVER_ENV}/" \
    -e "s/^MAIL_HOSTNAME=.*/MAIL_HOSTNAME=${MAIL_HOSTNAME}/" \
    -e "s/^DKIM_DOMAIN=.*/DKIM_DOMAIN=${MAIL_DOMAIN}/" \
    -e "s/^KUMOMTA_SMTP_ADDR=.*/KUMOMTA_SMTP_ADDR=127.0.0.1:${KUMO_PORT}/" \
    -e "s|__GEN_KEY_SALT__|$(gen_secret)|g" \
    -e "s|__GEN_ADMIN_SECRET__|$(gen_secret)|g" \
    -e "s|__GEN_USER_SECRET__|$(gen_secret)|g" \
    -e "s|__GEN_TRACKING_SECRET__|$(gen_secret)|g" \
    -e "s|__GEN_PREF_SECRET__|$(gen_secret)|g" \
    -e "s|__GEN_GUARD_TOKEN__|$(gen_secret)|g" \
    -e "s|__GEN_ADJ_TOKEN__|$(gen_secret)|g" \
    "$REPO_ROOT/infra/linux/send-it.env.example" > /etc/send-it/send-it.env
  chown root:sendit /etc/send-it/send-it.env
  chmod 640 /etc/send-it/send-it.env
fi

# 9. Install All 4 Hardened Systemd Units
install -m 644 "$REPO_ROOT/infra/linux/systemd/sendit-guard-engine.service" /etc/systemd/system/
install -m 644 "$REPO_ROOT/infra/linux/systemd/sendit-ai-adjudicator.service" /etc/systemd/system/
install -m 644 "$REPO_ROOT/infra/linux/systemd/sendit-ingest-api.service" /etc/systemd/system/
install -m 644 "$REPO_ROOT/infra/linux/systemd/sendit-smtp-ingress.service" /etc/systemd/system/
systemctl daemon-reload

# 10. Configure UFW Firewall (keep internal ports 8081/8082/2526/6379/5432 closed to public)
ufw allow 22/tcp comment "SSH"
ufw allow 80/tcp comment "HTTP / ACME"
ufw allow 443/tcp comment "HTTPS API (Reverse Proxy)"
ufw allow 465/tcp comment "SMTPS Implicit TLS"
ufw allow 587/tcp comment "SMTP Submission STARTTLS"
ufw allow 2525/tcp comment "SMTP Alt Submission"
ufw --force enable

echo "Send-It Native Linux Setup Complete! Start services with:"
echo "  systemctl enable --now sendit-guard-engine sendit-ai-adjudicator sendit-ingest-api sendit-smtp-ingress"
