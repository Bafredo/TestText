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
REMOTE_FRONTEND_ARCHIVE="/tmp/devsms-frontend-source.tar.gz"
REMOTE_DIST_ARCHIVE="/tmp/devsms-frontend-dist.tar.gz"
LOCAL_FRONTEND_ARCHIVE="$(mktemp /tmp/devsms-frontend-source.XXXXXX.tar.gz)"
LOCAL_DIST_ARCHIVE="$(mktemp /tmp/devsms-frontend-dist.XXXXXX.tar.gz)"

cleanup() {
  rm -f "$LOCAL_FRONTEND_ARCHIVE" "$LOCAL_DIST_ARCHIVE"
}
trap cleanup EXIT

if ! command -v sshpass >/dev/null 2>&1; then
  echo "sshpass is required for password-based deployment. Install it and rerun." >&2
  exit 1
fi

if ! command -v npm >/dev/null 2>&1; then
  echo "npm is required to build the frontend before hot deployment." >&2
  exit 1
fi

SSH_TARGET="${DEPLOY_SSH_USER}@${DEPLOY_SERVER_IP}"
SSH_BASE=(sshpass -p "$DEPLOY_SSH_PASSWORD" ssh -o StrictHostKeyChecking=no -p "$DEPLOY_SSH_PORT" "$SSH_TARGET")
SCP_BASE=(sshpass -p "$DEPLOY_SSH_PASSWORD" scp -O -P "$DEPLOY_SSH_PORT" -o StrictHostKeyChecking=no)

(
  cd "$ROOT_DIR/frontend"
  VITE_API_BASE_URL="" npm run build
)

tar \
  --exclude="node_modules" \
  --exclude="dist" \
  -czf "$LOCAL_FRONTEND_ARCHIVE" \
  -C "$ROOT_DIR" \
  frontend

tar \
  -czf "$LOCAL_DIST_ARCHIVE" \
  -C "$ROOT_DIR/frontend/dist" \
  .

"${SSH_BASE[@]}" "mkdir -p '$DEPLOY_TARGET_DIR'"

"${SCP_BASE[@]}" "$LOCAL_FRONTEND_ARCHIVE" "$SSH_TARGET:$REMOTE_FRONTEND_ARCHIVE"
"${SCP_BASE[@]}" "$LOCAL_DIST_ARCHIVE" "$SSH_TARGET:$REMOTE_DIST_ARCHIVE"

LC_ALL=C LANG=C "${SSH_BASE[@]}" bash -s <<EOF
set -euo pipefail
export LC_ALL=C
export LANG=C

DEPLOY_TARGET_DIR=$(printf '%q' "$DEPLOY_TARGET_DIR")
REMOTE_FRONTEND_ARCHIVE=$(printf '%q' "$REMOTE_FRONTEND_ARCHIVE")
REMOTE_DIST_ARCHIVE=$(printf '%q' "$REMOTE_DIST_ARCHIVE")

SOURCE_STAGE="\$(mktemp -d /tmp/devsms-frontend-source.XXXXXX)"
DIST_STAGE="\$(mktemp -d /tmp/devsms-frontend-dist.XXXXXX)"

cleanup_remote() {
  rm -f "\$REMOTE_FRONTEND_ARCHIVE" "\$REMOTE_DIST_ARCHIVE"
  rm -rf "\$SOURCE_STAGE" "\$DIST_STAGE"
}
trap cleanup_remote EXIT

mkdir -p "\$DEPLOY_TARGET_DIR/frontend"
tar -xzf "\$REMOTE_FRONTEND_ARCHIVE" -C "\$SOURCE_STAGE"
tar -xzf "\$REMOTE_DIST_ARCHIVE" -C "\$DIST_STAGE"

if command -v rsync >/dev/null 2>&1; then
  rsync -a --delete \
    --exclude "node_modules" \
    --exclude "dist" \
    "\$SOURCE_STAGE/frontend/" "\$DEPLOY_TARGET_DIR/frontend/"
else
  (cd "\$SOURCE_STAGE/frontend" && tar -cf - .) | (cd "\$DEPLOY_TARGET_DIR/frontend" && tar -xf -)
fi

if ! docker ps --format '{{.Names}}' | grep -qx 'devsms-frontend'; then
  echo "Running frontend container devsms-frontend was not found." >&2
  exit 1
fi

docker exec devsms-frontend sh -lc 'rm -rf /usr/share/nginx/html-next /usr/share/nginx/html-prev && mkdir -p /usr/share/nginx/html-next'
docker cp "\$DIST_STAGE"/. devsms-frontend:/usr/share/nginx/html-next
docker exec devsms-frontend sh -lc '
  set -eu
  mv /usr/share/nginx/html /usr/share/nginx/html-prev
  mv /usr/share/nginx/html-next /usr/share/nginx/html
  rm -rf /usr/share/nginx/html-prev
  test -f /usr/share/nginx/html/index.html
'
EOF

echo "Frontend hot deployment finished to $DEPLOY_SERVER_IP:$DEPLOY_TARGET_DIR"
