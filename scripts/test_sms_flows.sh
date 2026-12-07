#!/usr/bin/env bash
set -euo pipefail

API_BASE_URL="${API_BASE_URL:-http://localhost:8080}"
MQTT_HOST="${MQTT_HOST:-localhost}"
MQTT_PORT="${MQTT_PORT:-1883}"
MQTT_CONTAINER="${MQTT_CONTAINER:-devsms-mqtt}"
ADMIN_EMAIL="${ADMIN_EMAIL:-randomwan10@gmail.com}"
ADMIN_PASSWORD="${ADMIN_PASSWORD:-}"
if [[ -z "$ADMIN_PASSWORD" ]]; then
  ADMIN_PASSWORD="Ang'ara@1907"
fi
WAIT_SECONDS="${WAIT_SECONDS:-2}"
REST_TO="${REST_TO:-+254700000001}"
MQTT_TO="${MQTT_TO:-+254700000002}"
REST_MESSAGE="${REST_MESSAGE:-REST smoke test $(date -u +%s)}"
MQTT_MESSAGE="${MQTT_MESSAGE:-MQTT smoke test $(date -u +%s)}"

if [[ -z "${APP_ID:-}" ]]; then
  echo "APP_ID is required." >&2
  exit 1
fi

if [[ -z "${PLAIN_API_KEY:-}" && -z "${API_KEY_ID:-}" ]]; then
  echo "Set either PLAIN_API_KEY or API_KEY_ID." >&2
  exit 1
fi

api_request() {
  local method="$1"
  local url="$2"
  local auth_header="${3:-}"
  local body="${4:-}"
  local tmp
  local status

  tmp="$(mktemp)"
  if [[ -n "$body" ]]; then
    if [[ -n "$auth_header" ]]; then
      status="$(curl -sS -o "$tmp" -w "%{http_code}" -X "$method" -H "Content-Type: application/json" -H "$auth_header" --data "$body" "$url")"
    else
      status="$(curl -sS -o "$tmp" -w "%{http_code}" -X "$method" -H "Content-Type: application/json" --data "$body" "$url")"
    fi
  else
    if [[ -n "$auth_header" ]]; then
      status="$(curl -sS -o "$tmp" -w "%{http_code}" -X "$method" -H "$auth_header" "$url")"
    else
      status="$(curl -sS -o "$tmp" -w "%{http_code}" -X "$method" "$url")"
    fi
  fi

  if (( status < 200 || status >= 300 )); then
    echo "Request failed: $method $url (HTTP $status)" >&2
    cat "$tmp" >&2
    rm -f "$tmp"
    exit 1
  fi

  cat "$tmp"
  rm -f "$tmp"
}

json_from_env() {
  local python_code="$1"
  python3 - <<PY
import json
import os
$python_code
PY
}

mqtt_publish() {
  local topic="$1"
  local payload="$2"

  if command -v mosquitto_pub >/dev/null 2>&1; then
    mosquitto_pub -h "$MQTT_HOST" -p "$MQTT_PORT" -t "$topic" -m "$payload"
    return
  fi

  if docker ps --format '{{.Names}}' | grep -qx "$MQTT_CONTAINER"; then
    docker exec "$MQTT_CONTAINER" mosquitto_pub -h localhost -p 1883 -t "$topic" -m "$payload"
    return
  fi

  echo "Unable to publish MQTT message. Install mosquitto_pub or run the $MQTT_CONTAINER container." >&2
  exit 1
}

if [[ -z "${PLAIN_API_KEY:-}" ]]; then
  export ADMIN_EMAIL ADMIN_PASSWORD
  login_payload=$(json_from_env 'print(json.dumps({"email": os.environ["ADMIN_EMAIL"], "password": os.environ["ADMIN_PASSWORD"]}))')
  login_response="$(api_request POST "$API_BASE_URL/v1/auth/login" "" "$login_payload")"
  export LOGIN_RESPONSE="$login_response"
  TOKEN=$(json_from_env 'print(json.loads(os.environ["LOGIN_RESPONSE"])["token"])')

  reveal_payload=$(json_from_env 'print(json.dumps({"password": os.environ["ADMIN_PASSWORD"]}))')
  reveal_response="$(api_request POST "$API_BASE_URL/v1/apps/$APP_ID/api-keys/$API_KEY_ID/reveal" "Authorization: Bearer $TOKEN" "$reveal_payload")"
  export REVEAL_RESPONSE="$reveal_response"
  PLAIN_API_KEY=$(json_from_env 'print(json.loads(os.environ["REVEAL_RESPONSE"])["api_key"]["plain_key"])')
fi

export REST_TO REST_MESSAGE
rest_payload=$(json_from_env 'print(json.dumps({"to": os.environ["REST_TO"], "message": os.environ["REST_MESSAGE"], "correlation_id": "rest-smoke"}))')
rest_response="$(api_request POST "$API_BASE_URL/v1/sms/send" "X-API-Key: $PLAIN_API_KEY" "$rest_payload")"

export APP_ID PLAIN_API_KEY MQTT_TO MQTT_MESSAGE
mqtt_payload=$(json_from_env 'print(json.dumps({"api_key": os.environ["PLAIN_API_KEY"], "to": os.environ["MQTT_TO"], "message": os.environ["MQTT_MESSAGE"], "correlation_id": "mqtt-smoke"}))')
mqtt_topic="apps/$APP_ID/sms/send"
mqtt_publish "$mqtt_topic" "$mqtt_payload"
mqtt_result=$(json_from_env 'print(json.dumps({"published": True, "topic": "apps/" + os.environ["APP_ID"] + "/sms/send"}))')

sleep "$WAIT_SECONDS"

messages_response="$(api_request GET "$API_BASE_URL/v1/messages?limit=10" "X-API-Key: $PLAIN_API_KEY")"

export REST_RESPONSE="$rest_response"
export MQTT_RESULT="$mqtt_result"
export MESSAGES_RESPONSE="$messages_response"

python3 - <<'PY'
import json
import os

rest_response = json.loads(os.environ["REST_RESPONSE"])
mqtt_result = json.loads(os.environ["MQTT_RESULT"])
messages_payload = json.loads(os.environ["MESSAGES_RESPONSE"])
messages = messages_payload.get("messages", [])

print("\nREST response:")
print(json.dumps(rest_response, indent=2))

print("\nMQTT publish result:")
print(json.dumps(mqtt_result, indent=2))

print("\nRecent messages:")
print(json.dumps(messages[:5], indent=2))

summary = {}
for message in messages:
    summary[message.get("status", "unknown")] = summary.get(message.get("status", "unknown"), 0) + 1

print("\nStatus summary:")
print(json.dumps(summary, indent=2))
PY
