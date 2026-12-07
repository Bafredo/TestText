# DevSMS Real-SIM Gateway

This repository is a starter implementation of a programmable SMS platform backed by physical SIM cards on ESP32 nodes.

## Layout

- `backend/`: Go API, dispatcher, MQTT bridge, PostgreSQL schema, wallet billing, OTP auth, and M-Pesa refill workflow.
- `frontend/`: React + Vite operator console for auth, apps, billing, balances, API keys, and admin monitoring.
- `firmware/`: PlatformIO project for `ESP32 + SIM800C` nodes.
- `mosquitto/`: Mosquitto config for local MQTT.
- `docker-compose.yml`: Local stack for PostgreSQL, Mosquitto, and the Go API.

## What is implemented

- OTP-based email verification during registration, then JWT login.
- App ownership and app members.
- Invitation emails with public invitation landing pages and in-app acceptance.
- Per-app wallets with independent balances.
- Wallet-funded API key creation and renewal at `100 KES`.
- M-Pesa wallet refills.
- `MPESA_MOCK_MODE=true` for local development without Daraja credentials.
- Tiered SMS wallet charging: `1.0 KES` when wallet is `0-100`, `0.9 KES` for `101-300`, `0.8 KES` above `300`.
- SMS send via REST using `X-API-Key`.
- SMS send via MQTT using app topics.
- Device heartbeats, device pool selection, queued dispatch, inbound SMS persistence, and device delivery result handling.
- A frontend console for registration, OTP verification, login, invitation acceptance, app creation, refill flows, API key creation/renewal, member management, and admin finance/SMS monitoring.

## Backend endpoints

### Auth and account

- `POST /v1/auth/register`
- `POST /v1/auth/register/verify`
- `POST /v1/auth/login`
- `POST /v1/auth/password/forgot`
- `POST /v1/auth/password/reset`
- `POST /v1/auth/password/change`
- `GET /v1/me`
- `GET /v1/invitations/{token}`
- `GET /v1/invitations/mine`

### App management

- `GET /v1/apps`
- `POST /v1/apps`
- `GET /v1/apps/{appID}`
- `POST /v1/apps/{appID}/invite`
- `POST /v1/invitations/{token}/accept`
- `DELETE /v1/apps/{appID}/members/{accountID}`

### API keys and billing

- `GET /v1/apps/{appID}/api-keys`
- `POST /v1/apps/{appID}/api-keys`
- `POST /v1/apps/{appID}/api-keys/{keyID}/renew`
- `DELETE /v1/apps/{appID}/api-keys/{keyID}`
- `GET /v1/apps/{appID}/payments`
- `POST /v1/payments/mpesa/callback`

### SMS

- `POST /v1/sms/send`
- `GET /v1/messages`
- `GET /v1/apps/{appID}/messages`
- `POST /v1/internal/devices/heartbeat`
- `POST /v1/internal/sms/receive`

## MQTT topics

### App-facing topics

- Publish outbound SMS requests to `apps/{appID}/sms/send`
- Receive events on `apps/{appID}/sms/events`

App publish payload:

```json
{
  "api_key": "dsk_live_xxx",
  "to": "+254712345678",
  "message": "Hello from MQTT",
  "correlation_id": "order-123"
}
```

### Device-facing topics

- Backend publishes outbound work to `sms/send/{deviceId}`
- Device publishes inbound SMS to `sms/receive/{deviceId}`
- Device publishes delivery results to `sms/result/{deviceId}`
- Device publishes heartbeats to `device/status/{deviceId}`

## Running locally

1. Start the stack:

```bash
docker compose up --build
```

The frontend will be available at `http://localhost:5173` and talks to the API at `http://localhost:8080`.

## VM deployment with HTTPS

- The VM stack in `docker-compose.vm.yml` terminates TLS directly in the frontend nginx container on port `443`.
- Port `80` is intentionally left unused by the app so `certbot --standalone` can complete HTTP challenges for certificate issuance and renewal.
- Set `DEPLOY_APP_DOMAIN` and either:
  - `DEPLOY_TLS_CERT_PATH` plus `DEPLOY_TLS_KEY_PATH` to use an existing certificate, or
  - `DEPLOY_CERTBOT_EMAIL` to let deployment provision a Let's Encrypt certificate automatically.
- Once the repo is on the server, the certificate helper can also be run directly there:

```bash
APP_DOMAIN=app.example.com CERTBOT_EMAIL=ops@example.com ./scripts/provision_tls.sh
```

2. Start registration:

```bash
curl -X POST http://localhost:8080/v1/auth/register \
  -H 'Content-Type: application/json' \
  -d '{"email":"owner@example.com","password":"secret123","full_name":"Owner"}'
```

3. Verify the OTP code that was emailed or logged by the API:

```bash
curl -X POST http://localhost:8080/v1/auth/register/verify \
  -H 'Content-Type: application/json' \
  -d '{"email":"owner@example.com","otp":"123456"}'
```

4. Use the returned bearer token to create an app:

```bash
curl -X POST http://localhost:8080/v1/apps \
  -H "Authorization: Bearer $TOKEN" \
  -H 'Content-Type: application/json' \
  -d '{"name":"Sandbox App"}'
```

5. Refill the app wallet:

```bash
curl -X POST http://localhost:8080/v1/apps/$APP_ID/balance/refill \
  -H "Authorization: Bearer $TOKEN" \
  -H 'Content-Type: application/json' \
  -d '{"phone_number":"254712345678","amount_kes":500}'
```

6. Create an API key for that app. API keys now debit the app wallet directly:

```bash
curl -X POST http://localhost:8080/v1/apps/$APP_ID/api-keys \
  -H "Authorization: Bearer $TOKEN" \
  -H 'Content-Type: application/json' \
  -d '{"name":"Primary Key"}'
```

7. Send SMS over REST:

```bash
curl -X POST http://localhost:8080/v1/sms/send \
  -H "X-API-Key: $API_KEY" \
  -H 'Content-Type: application/json' \
  -d '{"to":"+254712345678","message":"Hello from DevSMS"}'
```

8. Or send SMS over MQTT:

```bash
mosquitto_pub -h localhost -t "apps/$APP_ID/sms/send" -m "{\"api_key\":\"$API_KEY\",\"to\":\"+254712345678\",\"message\":\"Hello from MQTT\"}"
```

## Frontend workflow

The web app in `frontend/` gives you:

- Account registration, login, forgot-password, and password change flows.
- Dashboard metrics for app count, wallet float, recent payments, and recent SMS.
- Per-app workspaces with balance refill, wallet-funded API key creation, key renewal, and member invite/remove actions.
- Invitation landing pages that guide existing users to sign in and new users to register first.
- Admin monitoring views for revenue, refill activity, SMS utilization, and device heartbeat health.

## Firmware notes

- The firmware now supports both `Wemos LOLIN32 Lite` and `ESP32-WROOM DevKit` boards.
- Build with `pio run -e lolin32-lite` or `pio run -e esp32-wroom-devkit`.
- The default SIM800C wiring for both targets is `TX=17`, `RX=16`, `PWRKEY=4`.
- Stable external power is mandatory because SIM modules draw burst current.
- Update `firmware/include/device_config.h` with Wi-Fi, broker, and device values before flashing.

## M-Pesa integration

The backend includes Daraja token generation, STK push initiation, and callback handling for wallet refills. For local dev, `MPESA_MOCK_MODE=true` auto-completes the refill. For real payments, set:

- `MPESA_MOCK_MODE=false`
- `MPESA_CONSUMER_KEY`
- `MPESA_CONSUMER_SECRET`
- `MPESA_SHORTCODE`
- `MPESA_PASSKEY`
- `MPESA_CALLBACK_URL`
- `ALLOWED_ORIGIN`
- `ADMIN_EMAILS`
- `FRONTEND_BASE_URL`
- `REGISTRATION_OTP_VALIDITY`
- `PASSWORD_RESET_VALIDITY`
- `SMTP_HOST`
- `SMTP_PORT`
- `SMTP_USERNAME`
- `SMTP_PASSWORD`
- `SMTP_FROM`
- `SMTP_FROM_EMAIL`
- `SMTP_FALLBACK_TO_LOG`
- `EMAIL_PROVIDER`
- `SENDGRID_BASE_URL`
- `SENDGRID_API_KEY`

`SMTP_FROM` can be a sender name such as `DevSMS Notifications`, while `SMTP_FROM_EMAIL` should be the actual mailbox address used as the SMTP envelope sender and SendGrid sender email.

The code uses the current Daraja OAuth and STK push paths:

- `/oauth/v1/generate?grant_type=client_credentials`
- `/mpesa/stkpush/v1/processrequest`

## Production hardening to add next

- Mosquitto username/password and TLS.
- Per-app broker credentials and topic ACLs.
- Stronger internal auth on `/v1/internal/*`.
- Device ACK timeout and retry reassignment logic.
- Dedicated migrations tool and background job runner.
