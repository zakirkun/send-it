#!/usr/bin/env sh
echo "\" >$null; <# " >/dev/null
# =============================================================================
# Send-It Universal Cross-Platform Installer (Linux · macOS · Windows)
# One single script that executes natively in POSIX sh AND Windows PowerShell!
#
# Usage (Linux / macOS / WSL / Git Bash):
#   curl -fsSL https://raw.githubusercontent.com/zakirkun/send-it/main/install.sh | sh
#   curl -fsSL https://raw.githubusercontent.com/zakirkun/send-it/main/install.sh | sh -s -- --with-web
#   curl -fsSL https://raw.githubusercontent.com/zakirkun/send-it/main/install.sh | sudo sh -s -- --linux-native --driver=kumomta --hostname=mta01.yourdomain.com --domain=yourdomain.com --email=postmaster@yourdomain.com
#
# Usage (Windows PowerShell 5.1 / 7+):
#   irm https://raw.githubusercontent.com/zakirkun/send-it/main/install.sh | iex
#   $env:SENDIT_WITH_WEB="1"; irm https://raw.githubusercontent.com/zakirkun/send-it/main/install.sh | iex
#   $env:SENDIT_CHECK="1"; Get-Content -Raw .\install.sh | iex
# =============================================================================
set -eu

SENDIT_REPO="${SENDIT_REPO:-zakirkun/send-it}"
SENDIT_VERSION="${SENDIT_VERSION:-latest}"
SENDIT_DIR="${SENDIT_DIR:-}"
SENDIT_WITH_WEB="${SENDIT_WITH_WEB:-0}"
SENDIT_FROM_SOURCE="${SENDIT_FROM_SOURCE:-0}"
SENDIT_LINUX_NATIVE="${SENDIT_LINUX_NATIVE:-0}"
SENDIT_CHECK="${SENDIT_CHECK:-0}"
SENDIT_UNINSTALL="${SENDIT_UNINSTALL:-0}"
SENDIT_DRIVER="kumomta"
SENDIT_HOSTNAME=""
SENDIT_DOMAIN=""
SENDIT_EMAIL=""

log_info() { printf '[send-it] %s\n' "$1"; }
log_warn() { printf '[send-it][warn] %s\n' "$1" >&2; }
log_err()  { printf '[send-it][error] %s\n' "$1" >&2; }

print_help() {
  cat <<'EOF'
Send-It Universal Cross-Platform Installer

Options:
  --version <vX.Y.Z|latest>   Release version to install (default: latest)
  --dir <path>                Install directory (default: ~/.send-it or /opt/send-it when root)
  --repo <owner/name>         GitHub repository (default: zakirkun/send-it)
  --with-web                  Also download/install the standalone Next.js web console bundle
  --from-source               Build binaries locally from source instead of downloading a release
  --linux-native              Run full Native Linux MTA/Dovecot/Rspamd/systemd provisioner (root)
  --driver <kumomta|postfix|direct_mx>  Mail driver for --linux-native (default: kumomta)
  --hostname <fqdn>           Mail server hostname for --linux-native
  --domain <domain>           Primary sending domain for --linux-native
  --email <addr>              Admin email for Let's Encrypt TLS in --linux-native
  --check                     Dry-run: detect OS/arch, print resolved target & URLs, exit 0
  --uninstall                 Remove Send-It binaries from install directory
  -h, --help                  Show this help
EOF
}

while [ $# -gt 0 ]; do
  case "$1" in
    --version)        SENDIT_VERSION="$2"; shift 2 ;;
    --version=*)      SENDIT_VERSION="${1#*=}"; shift 1 ;;
    --dir)            SENDIT_DIR="$2"; shift 2 ;;
    --dir=*)          SENDIT_DIR="${1#*=}"; shift 1 ;;
    --repo)           SENDIT_REPO="$2"; shift 2 ;;
    --repo=*)         SENDIT_REPO="${1#*=}"; shift 1 ;;
    --with-web)       SENDIT_WITH_WEB="1"; shift 1 ;;
    --from-source)    SENDIT_FROM_SOURCE="1"; shift 1 ;;
    --linux-native)   SENDIT_LINUX_NATIVE="1"; shift 1 ;;
    --driver=*)       SENDIT_DRIVER="${1#*=}"; shift 1 ;;
    --hostname=*)     SENDIT_HOSTNAME="${1#*=}"; shift 1 ;;
    --domain=*)       SENDIT_DOMAIN="${1#*=}"; shift 1 ;;
    --email=*)        SENDIT_EMAIL="${1#*=}"; shift 1 ;;
    --check)          SENDIT_CHECK="1"; shift 1 ;;
    --uninstall)      SENDIT_UNINSTALL="1"; shift 1 ;;
    -h|--help)        print_help; exit 0 ;;
    *)                log_err "Unknown option: $1"; print_help; exit 1 ;;
  esac
done

detect_os() {
  raw_os="$(uname -s 2>/dev/null || echo unknown)"
  case "$raw_os" in
    Linux*)               echo "linux" ;;
    Darwin*)              echo "darwin" ;;
    MINGW*|MSYS*|CYGWIN*) echo "windows" ;;
    *)                    log_err "Unsupported OS: $raw_os"; exit 1 ;;
  esac
}

detect_arch() {
  raw_arch="$(uname -m 2>/dev/null || echo unknown)"
  case "$raw_arch" in
    x86_64|amd64|AMD64)       echo "amd64" ;;
    aarch64|arm64|ARM64)      echo "arm64" ;;
    *)                        log_err "Unsupported CPU architecture: $raw_arch"; exit 1 ;;
  esac
}

http_get() {
  url="$1"
  out="$2"
  if command -v curl >/dev/null 2>&1; then
    curl -fsSL --retry 3 --retry-delay 2 "$url" -o "$out"
  elif command -v wget >/dev/null 2>&1; then
    wget -qO "$out" "$url"
  else
    log_err "Neither curl nor wget is installed."
    exit 1
  fi
}

http_text() {
  url="$1"
  if command -v curl >/dev/null 2>&1; then
    curl -fsSL "$url"
  elif command -v wget >/dev/null 2>&1; then
    wget -qO- "$url"
  else
    log_err "Neither curl nor wget is installed."
    exit 1
  fi
}

sha256_file() {
  f="$1"
  if command -v sha256sum >/dev/null 2>&1; then
    sha256sum "$f" | awk '{print $1}'
  elif command -v shasum >/dev/null 2>&1; then
    shasum -a 256 "$f" | awk '{print $1}'
  elif command -v openssl >/dev/null 2>&1; then
    openssl dgst -sha256 "$f" | awk '{print $NF}'
  else
    echo ""
  fi
}

gen_hex_secret() {
  if command -v openssl >/dev/null 2>&1; then
    openssl rand -hex 32
  elif [ -r /dev/urandom ]; then
    od -An -N32 -tx1 /dev/urandom | tr -d ' \n'
  else
    date +%s%N | sha256sum 2>/dev/null | awk '{print $1}' || echo "sendit_fallback_replace_me_32bytes_min"
  fi
}

verify_checksum() {
  file_path="$1"
  sums_path="$2"
  expected_name="$3"
  if [ ! -f "$sums_path" ]; then
    log_warn "SHA256SUMS.txt not found; skipping checksum verification."
    return 0
  fi
  expected="$(awk -v name="$expected_name" '$2 == name || $2 == ("*" name) {print $1; exit}' "$sums_path")"
  if [ -z "$expected" ]; then
    log_warn "No checksum entry for $expected_name in SHA256SUMS.txt."
    return 0
  fi
  actual="$(sha256_file "$file_path")"
  if [ -z "$actual" ]; then
    log_warn "No SHA-256 tool available to verify $expected_name."
    return 0
  fi
  if [ "$actual" != "$expected" ]; then
    log_err "Checksum verification FAILED for $expected_name!"
    log_err "  Expected: $expected"
    log_err "  Actual:   $actual"
    exit 1
  fi
  log_info "SHA-256 verified: $expected_name"
}

TARGET_OS="$(detect_os)"
TARGET_ARCH="$(detect_arch)"
ARCHIVE_EXT="tar.gz"
BIN_EXT=""
if [ "$TARGET_OS" = "windows" ]; then
  ARCHIVE_EXT="zip"
  BIN_EXT=".exe"
fi

if [ -z "$SENDIT_DIR" ]; then
  if [ "$TARGET_OS" = "linux" ] && [ "$(id -u)" -eq 0 ]; then
    SENDIT_DIR="/opt/send-it"
  else
    SENDIT_DIR="${HOME}/.send-it"
  fi
fi

if [ "$SENDIT_UNINSTALL" = "1" ]; then
  log_info "Removing Send-It installation at $SENDIT_DIR ..."
  rm -rf "$SENDIT_DIR"
  log_info "Uninstalled cleanly."
  exit 0
fi

RESOLVED_VERSION="$SENDIT_VERSION"
if [ "$RESOLVED_VERSION" = "latest" ] && [ "$SENDIT_FROM_SOURCE" != "1" ]; then
  if [ "$SENDIT_CHECK" = "1" ]; then
    RESOLVED_VERSION="latest"
  else
    api_url="https://api.github.com/repos/${SENDIT_REPO}/releases/latest"
    tag="$(http_text "$api_url" 2>/dev/null | sed -n 's/.*"tag_name"[[:space:]]*:[[:space:]]*"\([^"]*\)".*/\1/p' | head -n 1 || true)"
    if [ -n "$tag" ]; then
      RESOLVED_VERSION="$tag"
    else
      log_warn "No published GitHub Release found yet for ${SENDIT_REPO}; falling back to local source build."
      SENDIT_FROM_SOURCE="1"
    fi
  fi
fi

ARCHIVE_NAME="send-it-${RESOLVED_VERSION}-${TARGET_OS}-${TARGET_ARCH}.${ARCHIVE_EXT}"
DOWNLOAD_BASE="https://github.com/${SENDIT_REPO}/releases/download/${RESOLVED_VERSION}"
ARCHIVE_URL="${DOWNLOAD_BASE}/${ARCHIVE_NAME}"
SUMS_URL="${DOWNLOAD_BASE}/SHA256SUMS.txt"

if [ "$SENDIT_CHECK" = "1" ]; then
  log_info "Runtime:     POSIX sh ($(uname -s 2>/dev/null || echo unknown))"
  log_info "Target:      ${TARGET_OS}/${TARGET_ARCH}"
  log_info "Install Dir: ${SENDIT_DIR}"
  log_info "Version:     ${RESOLVED_VERSION}"
  log_info "Archive URL: ${ARCHIVE_URL}"
  log_info "Checksums:   ${SUMS_URL}"
  log_info "With Web:    ${SENDIT_WITH_WEB}"
  log_info "Dry-run check passed."
  exit 0
fi

log_info "Installing Send-It (${TARGET_OS}/${TARGET_ARCH}) into ${SENDIT_DIR}"
mkdir -p "${SENDIT_DIR}/bin" "${SENDIT_DIR}/data" "${SENDIT_DIR}/logs"

TMP_DIR="$(mktemp -d 2>/dev/null || mktemp -d -t sendit)"
trap 'rm -rf "$TMP_DIR"' EXIT

if [ "$SENDIT_FROM_SOURCE" = "1" ]; then
  log_info "Building Send-It binaries from source..."
  SRC_DIR=""
  if [ -f "./services/go/go.mod" ]; then
    SRC_DIR="$(pwd)"
  else
    if ! command -v git >/dev/null 2>&1; then
      log_err "git is required for --from-source installation."
      exit 1
    fi
    SRC_DIR="${TMP_DIR}/src"
    git clone --depth 1 "https://github.com/${SENDIT_REPO}.git" "$SRC_DIR"
  fi

  if ! command -v go >/dev/null 2>&1; then
    log_err "Go toolchain not found. Install Go 1.25+ or use a published release."
    exit 1
  fi
  (cd "${SRC_DIR}/services/go" && CGO_ENABLED=0 GOOS="$TARGET_OS" GOARCH="$TARGET_ARCH" go build -trimpath -ldflags="-s -w" -o "${SENDIT_DIR}/bin/sendit-ingest-api${BIN_EXT}" ./cmd/ingest-api)
  (cd "${SRC_DIR}/services/go" && CGO_ENABLED=0 GOOS="$TARGET_OS" GOARCH="$TARGET_ARCH" go build -trimpath -ldflags="-s -w" -o "${SENDIT_DIR}/bin/sendit-smtp-ingress${BIN_EXT}" ./cmd/smtp-ingress)

  if command -v cargo >/dev/null 2>&1; then
    (cd "${SRC_DIR}/services/rust/guard-engine" && cargo build --release && cp "target/release/guard-engine${BIN_EXT}" "${SENDIT_DIR}/bin/sendit-guard-engine${BIN_EXT}")
  else
    log_warn "Rust cargo not found; skipping guard-engine build (Go in-process Hard Safety Floor remains active)."
  fi

  if [ -d "${SRC_DIR}/services/python/ai-adjudicator" ]; then
    mkdir -p "${SENDIT_DIR}/services/ai-adjudicator"
    cp -R "${SRC_DIR}/services/python/ai-adjudicator/." "${SENDIT_DIR}/services/ai-adjudicator/"
  fi
  if [ -d "${SRC_DIR}/infra" ]; then
    mkdir -p "${SENDIT_DIR}/infra"
    cp -R "${SRC_DIR}/infra/." "${SENDIT_DIR}/infra/"
  fi
  printf '%s\n' "source" > "${SENDIT_DIR}/VERSION"
else
  log_info "Downloading ${ARCHIVE_NAME} ..."
  http_get "$ARCHIVE_URL" "${TMP_DIR}/${ARCHIVE_NAME}"
  http_get "$SUMS_URL" "${TMP_DIR}/SHA256SUMS.txt" 2>/dev/null || true
  verify_checksum "${TMP_DIR}/${ARCHIVE_NAME}" "${TMP_DIR}/SHA256SUMS.txt" "$ARCHIVE_NAME"

  log_info "Extracting archive..."
  if [ "$ARCHIVE_EXT" = "tar.gz" ]; then
    tar -xzf "${TMP_DIR}/${ARCHIVE_NAME}" -C "$SENDIT_DIR"
  else
    unzip -qo "${TMP_DIR}/${ARCHIVE_NAME}" -d "$SENDIT_DIR"
  fi
  chmod +x "${SENDIT_DIR}/bin/"* 2>/dev/null || true

  if [ "$SENDIT_WITH_WEB" = "1" ]; then
    WEB_ARCHIVE="send-it-${RESOLVED_VERSION}-web-standalone.${ARCHIVE_EXT}"
    log_info "Downloading standalone Next.js Web Console (${WEB_ARCHIVE})..."
    if http_get "${DOWNLOAD_BASE}/${WEB_ARCHIVE}" "${TMP_DIR}/${WEB_ARCHIVE}" 2>/dev/null; then
      verify_checksum "${TMP_DIR}/${WEB_ARCHIVE}" "${TMP_DIR}/SHA256SUMS.txt" "$WEB_ARCHIVE"
      mkdir -p "${SENDIT_DIR}/web"
      if [ "$ARCHIVE_EXT" = "tar.gz" ]; then
        tar -xzf "${TMP_DIR}/${WEB_ARCHIVE}" -C "${SENDIT_DIR}/web"
      else
        unzip -qo "${TMP_DIR}/${WEB_ARCHIVE}" -d "${SENDIT_DIR}/web"
      fi
    else
      log_warn "Web standalone bundle not found on release ${RESOLVED_VERSION}; skipping."
    fi
  fi
fi

# Provision Python AI Adjudicator virtualenv when Python 3 is installed
if [ -f "${SENDIT_DIR}/services/ai-adjudicator/requirements.txt" ] && command -v python3 >/dev/null 2>&1; then
  log_info "Setting up Python AI Adjudicator virtual environment..."
  python3 -m venv "${SENDIT_DIR}/services/ai-adjudicator/.venv" 2>/dev/null || true
  if [ -x "${SENDIT_DIR}/services/ai-adjudicator/.venv/bin/pip" ]; then
    "${SENDIT_DIR}/services/ai-adjudicator/.venv/bin/pip" install --quiet -r "${SENDIT_DIR}/services/ai-adjudicator/requirements.txt" || log_warn "Could not install Python dependencies automatically."
  fi
fi

# Generate strong unique production/local secrets in .env (never overwrite existing .env)
ENV_FILE="${SENDIT_DIR}/.env"
if [ ! -f "$ENV_FILE" ]; then
  log_info "Generating cryptographic secrets in ${ENV_FILE} ..."
  cat > "$ENV_FILE" <<EOF
SENDIT_ENV=development
INGEST_API_ADDR=:8080
SMTP_INGRESS_ADDR=:2525
GUARD_ENGINE_URL=http://127.0.0.1:8081
AI_ADJUDICATOR_URL=http://127.0.0.1:8082
SENDIT_STATE_FILE=${SENDIT_DIR}/data/state.json
SENDIT_MAILDIR_ROOT=${SENDIT_DIR}/data/maildir
MAIL_DRIVER=noop
MAIL_HOSTNAME=localhost
SENDIT_KEY_SALT=$(gen_hex_secret)
ADMIN_SESSION_SECRET=$(gen_hex_secret)
USER_SESSION_SECRET=$(gen_hex_secret)
TRACKING_HMAC_SECRET=$(gen_hex_secret)
PREFERENCE_HMAC_SECRET=$(gen_hex_secret)
INTERNAL_GUARD_TOKEN=$(gen_hex_secret)
INTERNAL_ADJUDICATOR_TOKEN=$(gen_hex_secret)
EOF
  chmod 600 "$ENV_FILE" 2>/dev/null || true
fi

# Write unified cross-platform 'sendit' CLI launcher
cat > "${SENDIT_DIR}/bin/sendit" <<'CLI_EOF'
#!/usr/bin/env sh
set -eu
ROOT_DIR="$(cd "$(dirname "$0")/.." && pwd)"
PID_DIR="${ROOT_DIR}/data/pids"
LOG_DIR="${ROOT_DIR}/logs"
mkdir -p "$PID_DIR" "$LOG_DIR"

if [ -f "${ROOT_DIR}/.env" ]; then
  set -a
  # shellcheck disable=SC1091
  . "${ROOT_DIR}/.env"
  set +a
fi

start_proc() {
  name="$1"
  shift
  pid_file="${PID_DIR}/${name}.pid"
  if [ -f "$pid_file" ] && kill -0 "$(cat "$pid_file")" 2>/dev/null; then
    echo "[sendit] ${name} already running (PID $(cat "$pid_file"))"
    return 0
  fi
  "$@" >"${LOG_DIR}/${name}.log" 2>&1 &
  echo $! > "$pid_file"
  echo "[sendit] Started ${name} (PID $!)"
}

stop_proc() {
  name="$1"
  pid_file="${PID_DIR}/${name}.pid"
  if [ -f "$pid_file" ]; then
    pid="$(cat "$pid_file")"
    if kill -0 "$pid" 2>/dev/null; then
      kill "$pid" 2>/dev/null || true
      echo "[sendit] Stopped ${name} (PID ${pid})"
    fi
    rm -f "$pid_file"
  fi
}

case "${1:-status}" in
  start)
    [ -x "${ROOT_DIR}/bin/sendit-guard-engine" ] && start_proc guard-engine "${ROOT_DIR}/bin/sendit-guard-engine"
    if [ -x "${ROOT_DIR}/services/ai-adjudicator/.venv/bin/uvicorn" ]; then
      start_proc ai-adjudicator "${ROOT_DIR}/services/ai-adjudicator/.venv/bin/uvicorn" app:app --app-dir "${ROOT_DIR}/services/ai-adjudicator" --host 127.0.0.1 --port 8082
    fi
    start_proc ingest-api "${ROOT_DIR}/bin/sendit-ingest-api"
    start_proc smtp-ingress "${ROOT_DIR}/bin/sendit-smtp-ingress"
    if [ -f "${ROOT_DIR}/web/server.js" ] && command -v node >/dev/null 2>&1; then
      start_proc web node "${ROOT_DIR}/web/server.js"
    fi
    echo "[sendit] REST API:  http://127.0.0.1:8080/healthz"
    echo "[sendit] SMTP:      127.0.0.1:2525"
    [ -f "${ROOT_DIR}/web/server.js" ] && echo "[sendit] Web UI:    http://127.0.0.1:3000"
    ;;
  stop)
    stop_proc web
    stop_proc smtp-ingress
    stop_proc ingest-api
    stop_proc ai-adjudicator
    stop_proc guard-engine
    ;;
  status)
    for svc in guard-engine ai-adjudicator ingest-api smtp-ingress web; do
      pf="${PID_DIR}/${svc}.pid"
      if [ -f "$pf" ] && kill -0 "$(cat "$pf")" 2>/dev/null; then
        echo "[sendit] ${svc}: RUNNING (PID $(cat "$pf"))"
      else
        echo "[sendit] ${svc}: STOPPED"
      fi
    done
    ;;
  version)
    cat "${ROOT_DIR}/VERSION" 2>/dev/null || echo "dev"
    ;;
  *)
    echo "Usage: sendit {start|stop|status|version}"
    exit 1
    ;;
esac
CLI_EOF
chmod +x "${SENDIT_DIR}/bin/sendit"

# Optional Native Linux Production MTA/Dovecot/systemd provisioning
if [ "$SENDIT_LINUX_NATIVE" = "1" ]; then
  if [ "$TARGET_OS" != "linux" ]; then
    log_err "--linux-native is only supported on Linux hosts."
    exit 1
  fi
  if [ -f "${SENDIT_DIR}/infra/linux/install-native-linux.sh" ]; then
    log_info "Handing off to Native Linux MTA provisioner (driver=${SENDIT_DRIVER})..."
    sh_args="--driver=${SENDIT_DRIVER}"
    [ -n "$SENDIT_HOSTNAME" ] && sh_args="${sh_args} --hostname=${SENDIT_HOSTNAME}"
    [ -n "$SENDIT_DOMAIN" ] && sh_args="${sh_args} --domain=${SENDIT_DOMAIN}"
    [ -n "$SENDIT_EMAIL" ] && sh_args="${sh_args} --email=${SENDIT_EMAIL}"
    # shellcheck disable=SC2086
    bash "${SENDIT_DIR}/infra/linux/install-native-linux.sh" $sh_args
  else
    log_warn "Native Linux provisioner script not bundled in ${SENDIT_DIR}/infra/linux."
  fi
fi

# Add ~/.send-it/bin to user shell profiles idempotently
BIN_DIR="${SENDIT_DIR}/bin"
if [ "$(id -u)" -eq 0 ] && [ -d /usr/local/bin ]; then
  ln -sf "${BIN_DIR}/sendit" /usr/local/bin/sendit 2>/dev/null || true
else
  for rc in "${HOME}/.profile" "${HOME}/.bashrc" "${HOME}/.zshrc"; do
    if [ -f "$rc" ] && ! grep -q "$BIN_DIR" "$rc" 2>/dev/null; then
      printf '\nexport PATH="%s:$PATH"\n' "$BIN_DIR" >> "$rc"
    fi
  done
fi

log_info "Installation complete!"
log_info "  Install directory: ${SENDIT_DIR}"
log_info "  Start services:    ${BIN_DIR}/sendit start"
log_info "  Check status:      ${BIN_DIR}/sendit status"
exit 0
: <<'__SENDIT_PS1_END__'
#>
# =============================================================================
# Windows PowerShell 5.1 & 7+ Native Installer Section
# =============================================================================
$ErrorActionPreference = "Stop"

$SendItRepo       = if ($env:SENDIT_REPO) { $env:SENDIT_REPO } else { "zakirkun/send-it" }
$SendItVersion    = if ($env:SENDIT_VERSION) { $env:SENDIT_VERSION } else { "latest" }
$SendItDir        = if ($env:SENDIT_DIR) { $env:SENDIT_DIR } else { Join-Path $env:LOCALAPPDATA "Send-It" }
$SendItWithWeb    = ($env:SENDIT_WITH_WEB -eq "1" -or $env:SENDIT_WITH_WEB -eq "true")
$SendItFromSource = ($env:SENDIT_FROM_SOURCE -eq "1" -or $env:SENDIT_FROM_SOURCE -eq "true")
$SendItCheck      = ($env:SENDIT_CHECK -eq "1" -or $env:SENDIT_CHECK -eq "true")
$SendItUninstall  = ($env:SENDIT_UNINSTALL -eq "1" -or $env:SENDIT_UNINSTALL -eq "true")

# Parse optional CLI arguments when invoked via scriptblock or pwsh 7+
for ($i = 0; $i -lt $args.Count; $i++) {
  $a = "$($args[$i])"
  switch -Regex ($a) {
    '^(-Version|--version)$'       { $i++; $SendItVersion = "$($args[$i])" }
    '^(-Dir|--dir)$'               { $i++; $SendItDir = "$($args[$i])" }
    '^(-Repo|--repo)$'             { $i++; $SendItRepo = "$($args[$i])" }
    '^(-WithWeb|--with-web)$'      { $SendItWithWeb = $true }
    '^(-FromSource|--from-source)$'{ $SendItFromSource = $true }
    '^(-Check|--check)$'           { $SendItCheck = $true }
    '^(-Uninstall|--uninstall)$'   { $SendItUninstall = $true }
    '^(-h|-Help|--help)$' {
      Write-Host "Send-It Universal Installer (Windows PowerShell)"
      Write-Host "  irm https://raw.githubusercontent.com/zakirkun/send-it/main/install.sh | iex"
      Write-Host "  Options: -Version <vX.Y.Z|latest> -Dir <path> -WithWeb -FromSource -Check -Uninstall"
      exit 0
    }
  }
}

function Write-SendItLog([string]$Msg) { Write-Host "[send-it] $Msg" }
function Write-SendItWarn([string]$Msg) { Write-Warning "[send-it] $Msg" }

function New-HexSecret {
  $bytes = New-Object byte[] 32
  $rng = [System.Security.Cryptography.RandomNumberGenerator]::Create()
  $rng.GetBytes($bytes)
  $rng.Dispose()
  return (-join ($bytes | ForEach-Object { $_.ToString("x2") }))
}

function Get-WindowsArch {
  $arch = $env:PROCESSOR_ARCHITECTURE
  if ($env:PROCESSOR_ARCHITEW6432) { $arch = $env:PROCESSOR_ARCHITEW6432 }
  switch -Regex ($arch) {
    'ARM64' { return "arm64" }
    'AMD64|x86_64' { return "amd64" }
    default { throw "Unsupported Windows CPU architecture: $arch" }
  }
}

function Test-Sha256Checksum([string]$FilePath, [string]$SumsPath, [string]$ExpectedName) {
  if (-not (Test-Path $SumsPath)) {
    Write-SendItWarn "SHA256SUMS.txt not found; skipping checksum verification."
    return
  }
  $expected = $null
  foreach ($line in (Get-Content -Path $SumsPath)) {
    $parts = ($line.Trim() -split '\s+')
    if ($parts.Count -ge 2) {
      $name = $parts[1].TrimStart('*')
      if ($name -eq $ExpectedName) { $expected = $parts[0].ToLowerInvariant(); break }
    }
  }
  if (-not $expected) {
    Write-SendItWarn "No checksum entry for $ExpectedName in SHA256SUMS.txt."
    return
  }
  $actual = (Get-FileHash -Path $FilePath -Algorithm SHA256).Hash.ToLowerInvariant()
  if ($actual -ne $expected) {
    throw "SHA-256 checksum mismatch for ${ExpectedName}! Expected=${expected} Actual=${actual}"
  }
  Write-SendItLog "SHA-256 verified: $ExpectedName"
}

$TargetOS = "windows"
$TargetArch = Get-WindowsArch

if ($SendItUninstall) {
  if (Test-Path $SendItDir) {
    Remove-Item -Path $SendItDir -Recurse -Force
    Write-SendItLog "Removed Send-It from $SendItDir"
  }
  exit 0
}

[Net.ServicePointManager]::SecurityProtocol = [Net.SecurityProtocolType]::Tls12

$ResolvedVersion = $SendItVersion
if ($ResolvedVersion -eq "latest" -and -not $SendItFromSource -and -not $SendItCheck) {
  try {
    $rel = Invoke-RestMethod -Uri "https://api.github.com/repos/$SendItRepo/releases/latest" -Headers @{ "User-Agent" = "send-it-installer" } -TimeoutSec 15
    if ($rel.tag_name) { $ResolvedVersion = "$($rel.tag_name)" }
  } catch {
    Write-SendItWarn "No published GitHub Release found yet for ${SendItRepo}; falling back to local source build."
    $SendItFromSource = $true
  }
}

$ArchiveName = "send-it-$ResolvedVersion-$TargetOS-$TargetArch.zip"
$DownloadBase = "https://github.com/$SendItRepo/releases/download/$ResolvedVersion"
$ArchiveUrl = "$DownloadBase/$ArchiveName"
$SumsUrl = "$DownloadBase/SHA256SUMS.txt"

if ($SendItCheck) {
  Write-SendItLog "Runtime:     Windows PowerShell ($($PSVersionTable.PSVersion))"
  Write-SendItLog "Target:      $TargetOS/$TargetArch"
  Write-SendItLog "Install Dir: $SendItDir"
  Write-SendItLog "Version:     $ResolvedVersion"
  Write-SendItLog "Archive URL: $ArchiveUrl"
  Write-SendItLog "Checksums:   $SumsUrl"
  Write-SendItLog "With Web:    $SendItWithWeb"
  Write-SendItLog "Dry-run check passed."
  exit 0
}

Write-SendItLog "Installing Send-It ($TargetOS/$TargetArch) into $SendItDir"
$BinDir  = Join-Path $SendItDir "bin"
$DataDir = Join-Path $SendItDir "data"
$LogsDir = Join-Path $SendItDir "logs"
New-Item -ItemType Directory -Force -Path $BinDir, $DataDir, $LogsDir | Out-Null

$TmpDir = Join-Path ([System.IO.Path]::GetTempPath()) ("sendit-install-" + [System.Guid]::NewGuid().ToString("N").Substring(0, 8))
New-Item -ItemType Directory -Force -Path $TmpDir | Out-Null

try {
  if ($SendItFromSource) {
    Write-SendItLog "Building Send-It binaries from source..."
    $SrcDir = $null
    if (Test-Path ".\services\go\go.mod") {
      $SrcDir = (Get-Location).Path
    } else {
      $SrcDir = Join-Path $TmpDir "src"
      git clone --depth 1 "https://github.com/$SendItRepo.git" $SrcDir
      if ($LASTEXITCODE -ne 0) { throw "git clone failed." }
    }
    Push-Location (Join-Path $SrcDir "services\go")
    try {
      $env:CGO_ENABLED = "0"
      $env:GOOS = "windows"
      $env:GOARCH = $TargetArch
      go build -trimpath -ldflags="-s -w" -o (Join-Path $BinDir "sendit-ingest-api.exe") ./cmd/ingest-api
      if ($LASTEXITCODE -ne 0) { throw "Failed building sendit-ingest-api.exe" }
      go build -trimpath -ldflags="-s -w" -o (Join-Path $BinDir "sendit-smtp-ingress.exe") ./cmd/smtp-ingress
      if ($LASTEXITCODE -ne 0) { throw "Failed building sendit-smtp-ingress.exe" }
    } finally { Pop-Location }

    if (Get-Command cargo -ErrorAction SilentlyContinue) {
      Push-Location (Join-Path $SrcDir "services\rust\guard-engine")
      try {
        cargo build --release
        if ($LASTEXITCODE -eq 0) {
          Copy-Item -Path "target\release\guard-engine.exe" -Destination (Join-Path $BinDir "sendit-guard-engine.exe") -Force
        }
      } finally { Pop-Location }
    } else {
      Write-SendItWarn "Rust cargo not found; skipping guard-engine build (Go in-process Hard Safety Floor remains active)."
    }

    if (Test-Path (Join-Path $SrcDir "services\python\ai-adjudicator")) {
      $AdjDest = Join-Path $SendItDir "services\ai-adjudicator"
      New-Item -ItemType Directory -Force -Path $AdjDest | Out-Null
      Copy-Item -Path (Join-Path $SrcDir "services\python\ai-adjudicator\*") -Destination $AdjDest -Recurse -Force
    }
    Set-Content -Path (Join-Path $SendItDir "VERSION") -Value "source"
  } else {
    Write-SendItLog "Downloading $ArchiveName ..."
    $ArchivePath = Join-Path $TmpDir $ArchiveName
    $SumsPath = Join-Path $TmpDir "SHA256SUMS.txt"
    Invoke-WebRequest -Uri $ArchiveUrl -OutFile $ArchivePath -UseBasicParsing
    try { Invoke-WebRequest -Uri $SumsUrl -OutFile $SumsPath -UseBasicParsing } catch {}
    Test-Sha256Checksum -FilePath $ArchivePath -SumsPath $SumsPath -ExpectedName $ArchiveName

    Write-SendItLog "Extracting archive..."
    Expand-Archive -Path $ArchivePath -DestinationPath $SendItDir -Force

    if ($SendItWithWeb) {
      $WebArchive = "send-it-$ResolvedVersion-web-standalone.zip"
      $WebPath = Join-Path $TmpDir $WebArchive
      Write-SendItLog "Downloading standalone Next.js Web Console ($WebArchive)..."
      try {
        Invoke-WebRequest -Uri "$DownloadBase/$WebArchive" -OutFile $WebPath -UseBasicParsing
        Test-Sha256Checksum -FilePath $WebPath -SumsPath $SumsPath -ExpectedName $WebArchive
        $WebDir = Join-Path $SendItDir "web"
        New-Item -ItemType Directory -Force -Path $WebDir | Out-Null
        Expand-Archive -Path $WebPath -DestinationPath $WebDir -Force
      } catch {
        Write-SendItWarn "Web standalone bundle unavailable for $ResolvedVersion; skipping."
      }
    }
  }

  # Generate .env with strong cryptographic random secrets (preserve existing .env)
  $EnvFile = Join-Path $SendItDir ".env"
  if (-not (Test-Path $EnvFile)) {
    Write-SendItLog "Generating cryptographic secrets in $EnvFile ..."
    $StatePath = (Join-Path $DataDir "state.json")
    $MaildirPath = (Join-Path $DataDir "maildir")
    $envLines = @(
      "SENDIT_ENV=development",
      "INGEST_API_ADDR=:8080",
      "SMTP_INGRESS_ADDR=:2525",
      "GUARD_ENGINE_URL=http://127.0.0.1:8081",
      "AI_ADJUDICATOR_URL=http://127.0.0.1:8082",
      "SENDIT_STATE_FILE=$StatePath",
      "SENDIT_MAILDIR_ROOT=$MaildirPath",
      "MAIL_DRIVER=noop",
      "MAIL_HOSTNAME=localhost",
      "SENDIT_KEY_SALT=$(New-HexSecret)",
      "ADMIN_SESSION_SECRET=$(New-HexSecret)",
      "USER_SESSION_SECRET=$(New-HexSecret)",
      "TRACKING_HMAC_SECRET=$(New-HexSecret)",
      "PREFERENCE_HMAC_SECRET=$(New-HexSecret)",
      "INTERNAL_GUARD_TOKEN=$(New-HexSecret)",
      "INTERNAL_ADJUDICATOR_TOKEN=$(New-HexSecret)"
    )
    Set-Content -Path $EnvFile -Value $envLines -Encoding ASCII
  }

  # Create Windows sendit.ps1 + sendit.cmd CLI launcher
  $LauncherPs1 = Join-Path $BinDir "sendit.ps1"
  $LauncherCmd = Join-Path $BinDir "sendit.cmd"
  @'
param([string]$Action = "status")
$Root = Split-Path -Parent $PSScriptRoot
$PidDir = Join-Path $Root "data\pids"
$LogDir = Join-Path $Root "logs"
New-Item -ItemType Directory -Force -Path $PidDir, $LogDir | Out-Null
$EnvPath = Join-Path $Root ".env"
if (Test-Path $EnvPath) {
  Get-Content $EnvPath | ForEach-Object {
    if ($_ -match '^([^#=]+)=(.*)$') { [Environment]::SetEnvironmentVariable($matches[1].Trim(), $matches[2].Trim(), "Process") }
  }
}
function Start-Svc([string]$Name, [string]$Exe, [string[]]$ArgList) {
  $pf = Join-Path $PidDir "$Name.pid"
  if (Test-Path $pf) {
    $existing = Get-Process -Id (Get-Content $pf) -ErrorAction SilentlyContinue
    if ($existing) { Write-Host "[sendit] $Name already running (PID $($existing.Id))"; return }
  }
  $spParams = @{
    FilePath               = $Exe
    WindowStyle            = "Hidden"
    RedirectStandardOutput = (Join-Path $LogDir "$Name.log")
    RedirectStandardError  = (Join-Path $LogDir "$Name.err.log")
    PassThru               = $true
  }
  if ($ArgList -and $ArgList.Count -gt 0) { $spParams.ArgumentList = $ArgList }
  $p = Start-Process @spParams
  Set-Content -Path $pf -Value $p.Id
  Write-Host "[sendit] Started $Name (PID $($p.Id))"
}
function Stop-Svc([string]$Name) {
  $pf = Join-Path $PidDir "$Name.pid"
  if (Test-Path $pf) {
    Stop-Process -Id (Get-Content $pf) -Force -ErrorAction SilentlyContinue
    Remove-Item $pf -Force -ErrorAction SilentlyContinue
    Write-Host "[sendit] Stopped $Name"
  }
}
switch ($Action) {
  "start" {
    $g = Join-Path $Root "bin\sendit-guard-engine.exe"
    if (Test-Path $g) { Start-Svc "guard-engine" $g @() }
    Start-Svc "ingest-api" (Join-Path $Root "bin\sendit-ingest-api.exe") @()
    Start-Svc "smtp-ingress" (Join-Path $Root "bin\sendit-smtp-ingress.exe") @()
    $w = Join-Path $Root "web\server.js"
    if ((Test-Path $w) -and (Get-Command node -ErrorAction SilentlyContinue)) { Start-Svc "web" "node" @($w) }
    Write-Host "[sendit] REST API: http://127.0.0.1:8080/healthz | SMTP: 127.0.0.1:2525"
  }
  "stop" {
    foreach ($n in @("web", "smtp-ingress", "ingest-api", "guard-engine")) { Stop-Svc $n }
  }
  "status" {
    foreach ($n in @("guard-engine", "ingest-api", "smtp-ingress", "web")) {
      $pf = Join-Path $PidDir "$n.pid"
      $running = (Test-Path $pf) -and (Get-Process -Id (Get-Content $pf) -ErrorAction SilentlyContinue)
      Write-Host ("[sendit] {0}: {1}" -f $n, $(if ($running) { "RUNNING (PID $(Get-Content $pf))" } else { "STOPPED" }))
    }
  }
  "version" { Get-Content (Join-Path $Root "VERSION") -ErrorAction SilentlyContinue }
  default { Write-Host "Usage: sendit {start|stop|status|version}" }
}
'@ | Set-Content -Path $LauncherPs1 -Encoding ASCII

  "@echo off`r`npowershell -NoProfile -ExecutionPolicy Bypass -File `"%~dp0sendit.ps1`" %*" | Set-Content -Path $LauncherCmd -Encoding ASCII

  # Add %LOCALAPPDATA%\Send-It\bin to User PATH idempotently
  $UserPath = [Environment]::GetEnvironmentVariable("Path", "User")
  if ([string]::IsNullOrEmpty($UserPath)) {
    [Environment]::SetEnvironmentVariable("Path", $BinDir, "User")
    Write-SendItLog "Added $BinDir to User PATH (restart terminal to use 'sendit' directly)."
  } elseif ($UserPath -notlike "*$BinDir*") {
    [Environment]::SetEnvironmentVariable("Path", ($UserPath.TrimEnd(';') + ";" + $BinDir), "User")
    Write-SendItLog "Added $BinDir to User PATH (restart terminal to use 'sendit' directly)."
  }

  Write-SendItLog "Installation complete!"
  Write-SendItLog "  Install directory: $SendItDir"
  Write-SendItLog "  Start services:    $LauncherCmd start"
  Write-SendItLog "  Check status:      $LauncherCmd status"
} finally {
  Remove-Item -Path $TmpDir -Recurse -Force -ErrorAction SilentlyContinue
}
<#
__SENDIT_PS1_END__
#>
