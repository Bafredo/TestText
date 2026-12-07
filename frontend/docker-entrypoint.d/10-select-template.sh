#!/bin/sh
set -eu

template_dir="/opt/devsms-nginx"
target="/etc/nginx/templates/default.conf.template"
mode="${NGINX_TLS_MODE:-http}"

mkdir -p /etc/nginx/templates

case "$mode" in
  http)
    cp "$template_dir/default.http.conf.template" "$target"
    ;;
  https)
    : "${NGINX_SSL_CERTIFICATE:?NGINX_SSL_CERTIFICATE is required when NGINX_TLS_MODE=https}"
    : "${NGINX_SSL_CERTIFICATE_KEY:?NGINX_SSL_CERTIFICATE_KEY is required when NGINX_TLS_MODE=https}"
    cp "$template_dir/default.https.conf.template" "$target"
    ;;
  *)
    echo "Unsupported NGINX_TLS_MODE: $mode" >&2
    exit 1
    ;;
esac
