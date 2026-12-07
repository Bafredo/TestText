#!/usr/bin/env bash
set -euo pipefail

: "${APP_DOMAIN:?APP_DOMAIN is required}"
: "${CERTBOT_EMAIL:?CERTBOT_EMAIL is required}"

DEPLOY_HOOK_CONTAINER="${DEPLOY_HOOK_CONTAINER:-devsms-frontend}"
CERTBOT_STAGING="${CERTBOT_STAGING:-false}"

if [[ "${EUID:-$(id -u)}" -ne 0 ]]; then
  echo "Run this script as root." >&2
  exit 1
fi

if ! command -v certbot >/dev/null 2>&1; then
  export DEBIAN_FRONTEND=noninteractive
  apt-get update
  apt-get install -y certbot
fi

if command -v systemctl >/dev/null 2>&1; then
  systemctl enable certbot.timer >/dev/null 2>&1 || true
  systemctl restart certbot.timer >/dev/null 2>&1 || true
fi

certbot_args=(
  certonly
  --standalone
  --non-interactive
  --agree-tos
  --email "$CERTBOT_EMAIL"
  --preferred-challenges http
  --keep-until-expiring
  -d "$APP_DOMAIN"
)

if [[ "$CERTBOT_STAGING" == "true" ]]; then
  certbot_args+=(--staging)
fi

certbot "${certbot_args[@]}"

install -d /etc/letsencrypt/renewal-hooks/deploy
cat >/etc/letsencrypt/renewal-hooks/deploy/devsms-frontend-reload.sh <<EOF
#!/usr/bin/env bash
docker restart '$DEPLOY_HOOK_CONTAINER' >/dev/null 2>&1 || true
EOF
chmod +x /etc/letsencrypt/renewal-hooks/deploy/devsms-frontend-reload.sh

echo "TLS certificate ready for $APP_DOMAIN"
echo "Certificate: /etc/letsencrypt/live/$APP_DOMAIN/fullchain.pem"
echo "Private key: /etc/letsencrypt/live/$APP_DOMAIN/privkey.pem"
