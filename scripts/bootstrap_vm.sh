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
SSH_TARGET="${DEPLOY_SSH_USER}@${DEPLOY_SERVER_IP}"

if ! command -v sshpass >/dev/null 2>&1; then
  echo "sshpass is required for password-based bootstrap. Install it and rerun." >&2
  exit 1
fi

LC_ALL=C LANG=C sshpass -p "$DEPLOY_SSH_PASSWORD" ssh -o StrictHostKeyChecking=no -p "$DEPLOY_SSH_PORT" "$SSH_TARGET" "DEPLOY_TARGET_DIR='$DEPLOY_TARGET_DIR' bash -s" <<'REMOTE'
set -euo pipefail

export DEBIAN_FRONTEND=noninteractive
export LC_ALL=C
export LANG=C

rm -f /etc/apt/sources.list.d/docker.list
apt-get update
apt-get install -y ca-certificates curl gnupg lsb-release tar apt-transport-https

install -m 0755 -d /etc/apt/keyrings

. /etc/os-release
DISTRO="${ID:-}"
CODENAME="${VERSION_CODENAME:-}"
if [[ "$DISTRO" != "ubuntu" && "$DISTRO" != "debian" ]]; then
  echo "Unsupported distro for automated Docker setup: ${DISTRO:-unknown}" >&2
  exit 1
fi
if [[ -z "$CODENAME" ]]; then
  echo "Unable to determine the OS codename for Docker repository setup." >&2
  exit 1
fi

ARCH="$(dpkg --print-architecture)"
curl -fsSL "https://download.docker.com/linux/$DISTRO/gpg" -o /etc/apt/keyrings/docker.asc
chmod a+r /etc/apt/keyrings/docker.asc
cat >/etc/apt/sources.list.d/docker.list <<EOF
deb [arch=$ARCH signed-by=/etc/apt/keyrings/docker.asc] https://download.docker.com/linux/$DISTRO $CODENAME stable
EOF

apt-get update
apt-get install -y docker-ce docker-ce-cli containerd.io docker-buildx-plugin docker-compose-plugin

systemctl enable docker
systemctl restart docker

mkdir -p "$DEPLOY_TARGET_DIR"

if command -v ufw >/dev/null 2>&1 && ufw status | grep -q "Status: active"; then
  ufw allow OpenSSH || true
  ufw allow 80/tcp || true
  ufw allow 443/tcp || true
  ufw allow 1883/tcp || true
  ufw allow 9001/tcp || true
fi

docker --version
docker compose version
REMOTE

echo "VM bootstrap finished for $DEPLOY_SERVER_IP"
