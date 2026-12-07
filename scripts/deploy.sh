#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
ENV_FILE="${ENV_FILE:-$ROOT_DIR/.env}"
source "$ROOT_DIR/scripts/lib/env.sh"

load_env_file "$ENV_FILE"

: "${DEPLOY_SERVER_IP:?DEPLOY_SERVER_IP is required in $ENV_FILE}"
: "${DEPLOY_SSH_PASSWORD:?DEPLOY_SSH_PASSWORD is required in $ENV_FILE}"

DEPLOY_SSH_USER="${DEPLOY_SSH_USER:-root}"
DEPLOY_SSH_PORT="${DEPLOY_SSH_PORT:-22}"
DEPLOY_TARGET_DIR="${DEPLOY_TARGET_DIR:-/opt/devsms}"
REMOTE_ARCHIVE="/tmp/devsms-deploy.tar.gz"
LOCAL_ARCHIVE="$(mktemp /tmp/devsms-deploy.XXXXXX.tar.gz)"
DEPLOY_APP_DOMAIN="${DEPLOY_APP_DOMAIN:-${DEPLOY_SERVER_IP}.sslip.io}"
PUBLIC_BASE_URL="${DEPLOY_PUBLIC_BASE_URL:-https://${DEPLOY_APP_DOMAIN}}"
TLS_CERT_PATH="${DEPLOY_TLS_CERT_PATH:-/etc/letsencrypt/live/${DEPLOY_APP_DOMAIN}/fullchain.pem}"
TLS_KEY_PATH="${DEPLOY_TLS_KEY_PATH:-/etc/letsencrypt/live/${DEPLOY_APP_DOMAIN}/privkey.pem}"
DEPLOY_CERTBOT_EMAIL="${DEPLOY_CERTBOT_EMAIL:-}"

cleanup() {
  rm -f "$LOCAL_ARCHIVE"
}
trap cleanup EXIT

if ! command -v sshpass >/dev/null 2>&1; then
  echo "sshpass is required for password-based deployment. Install it and rerun." >&2
  exit 1
fi

SSH_TARGET="${DEPLOY_SSH_USER}@${DEPLOY_SERVER_IP}"
SSH_BASE=(sshpass -p "$DEPLOY_SSH_PASSWORD" ssh -o StrictHostKeyChecking=no -p "$DEPLOY_SSH_PORT" "$SSH_TARGET")
SCP_BASE=(sshpass -p "$DEPLOY_SSH_PASSWORD" scp -O -P "$DEPLOY_SSH_PORT" -o StrictHostKeyChecking=no)

tar \
  --exclude=".git" \
  --exclude="frontend/node_modules" \
  --exclude="frontend/dist" \
  --exclude="firmware/.pio" \
  --exclude="postgres-data" \
  --exclude="mosquitto/data" \
  --exclude="mosquitto/log" \
  --exclude="backend/api" \
  -czf "$LOCAL_ARCHIVE" \
  -C "$ROOT_DIR" \
  .

"${SSH_BASE[@]}" "mkdir -p '$DEPLOY_TARGET_DIR'"

"${SCP_BASE[@]}" "$LOCAL_ARCHIVE" "$SSH_TARGET:$REMOTE_ARCHIVE"

LC_ALL=C LANG=C "${SSH_BASE[@]}" bash -s <<EOF
set -euo pipefail
export LC_ALL=C
export LANG=C

DEPLOY_TARGET_DIR=$(printf '%q' "$DEPLOY_TARGET_DIR")
REMOTE_ARCHIVE=$(printf '%q' "$REMOTE_ARCHIVE")
DEPLOY_APP_DOMAIN=$(printf '%q' "$DEPLOY_APP_DOMAIN")
PUBLIC_BASE_URL=$(printf '%q' "$PUBLIC_BASE_URL")
TLS_CERT_PATH=$(printf '%q' "$TLS_CERT_PATH")
TLS_KEY_PATH=$(printf '%q' "$TLS_KEY_PATH")
DEPLOY_CERTBOT_EMAIL=$(printf '%q' "$DEPLOY_CERTBOT_EMAIL")

RELEASE_DIR="\$(mktemp -d /tmp/devsms-release.XXXXXX)"

cleanup_remote() {
  rm -f "\$REMOTE_ARCHIVE"
  rm -rf "\$RELEASE_DIR"
}
trap cleanup_remote EXIT

mkdir -p "\$DEPLOY_TARGET_DIR"
tar -xzf "\$REMOTE_ARCHIVE" -C "\$RELEASE_DIR"

if command -v rsync >/dev/null 2>&1; then
  rsync -a --delete \
    --exclude ".git" \
    --exclude "frontend/node_modules" \
    --exclude "frontend/dist" \
    --exclude "firmware/.pio" \
    --exclude "postgres-data" \
    --exclude "mosquitto/data" \
    --exclude "mosquitto/log" \
    --exclude "backend/api" \
    "\$RELEASE_DIR"/ "\$DEPLOY_TARGET_DIR"/
else
  (cd "\$RELEASE_DIR" && tar -cf - .) | (cd "\$DEPLOY_TARGET_DIR" && tar -xf -)
fi

cd "\$DEPLOY_TARGET_DIR"
export APP_DOMAIN="\$DEPLOY_APP_DOMAIN"
export PUBLIC_BASE_URL="\$PUBLIC_BASE_URL"
export TLS_CERT_PATH="\$TLS_CERT_PATH"
export TLS_KEY_PATH="\$TLS_KEY_PATH"
export VITE_API_BASE_URL=''

if [[ ! -f "\$TLS_CERT_PATH" || ! -f "\$TLS_KEY_PATH" ]]; then
  if [[ -z "\$DEPLOY_CERTBOT_EMAIL" ]]; then
    echo "TLS certificate files not found at \$TLS_CERT_PATH and \$TLS_KEY_PATH." >&2
    echo "Set DEPLOY_TLS_CERT_PATH and DEPLOY_TLS_KEY_PATH, or set DEPLOY_CERTBOT_EMAIL to provision a Let's Encrypt certificate automatically." >&2
    exit 1
  fi
  export CERTBOT_EMAIL="\$DEPLOY_CERTBOT_EMAIL"
  export DEPLOY_HOOK_CONTAINER='devsms-frontend'
  "\$DEPLOY_TARGET_DIR/scripts/provision_tls.sh"
fi

compose() {
  docker compose -f docker-compose.vm.yml "\$@"
}

wait_for_service_running() {
  local service="\$1"
  local attempts="\${2:-30}"
  local container_id=""
  local state=""

  while (( attempts > 0 )); do
    container_id="\$(compose ps -q "\$service" 2>/dev/null || true)"
    if [[ -n "\$container_id" ]]; then
      state="\$(docker inspect -f '{{.State.Status}}' "\$container_id" 2>/dev/null || true)"
      if [[ "\$state" == "running" ]]; then
        return 0
      fi
    fi
    sleep 2
    attempts=\$((attempts - 1))
  done

  echo "Service \$service did not reach running state in time." >&2
  compose ps >&2 || true
  return 1
}

wait_for_public_health() {
  local url="\$1"
  local attempts="\${2:-30}"

  while (( attempts > 0 )); do
    if curl -skf "\$url" >/dev/null 2>&1; then
      return 0
    fi
    sleep 2
    attempts=\$((attempts - 1))
  done

  echo "Health check failed for \$url" >&2
  return 1
}

rolling_update_service() {
  local service="\$1"
  local build_image="\${2:-true}"

  if [[ "\$build_image" == "true" ]]; then
    compose build "\$service"
  fi

  compose up -d --force-recreate --no-deps "\$service"
  wait_for_service_running "\$service"
}

compose up -d --no-deps mqtt
wait_for_service_running mqtt

rolling_update_service api true

rolling_update_service frontend true
wait_for_public_health "\$PUBLIC_BASE_URL/healthz"

compose ps
EOF

echo "Deployment finished to $DEPLOY_SERVER_IP:$DEPLOY_TARGET_DIR"
