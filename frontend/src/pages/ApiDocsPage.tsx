import { useAuth } from "../auth";
import { ConsoleNavigation } from "../components/ConsoleNavigation";
import { CopyButton } from "../components/CopyButton";
import { SdkExampleTabsCard, SdkGuidesCard } from "../components/SdkDocs";
import { API_DOCS_BASE_URL } from "../lib/api";

const restSendExample = `POST /v1/sms/send
X-API-Key: <APP_API_KEY>
Content-Type: application/json

{
  "to": "+254712345678",
  "message": "Hello from DevSMS",
  "correlation_id": "order-1001"
}`;

const restResponseExample = `HTTP/1.1 202 Accepted

{
  "id": "<MESSAGE_ID>",
  "status": "queued",
  "direction": "outbound",
  "to_number": "+254712345678",
  "message": "Hello from DevSMS",
  "created_at": "2026-03-30T10:15:00Z"
}`;

const pollExample = `GET /v1/messages?limit=50
X-API-Key: <APP_API_KEY>

Response:
{
  "messages": [
    {
      "id": "<MESSAGE_ID>",
      "status": "sent",
      "provider_reference": "<PROVIDER_REFERENCE>",
      "updated_at": "2026-03-30T10:18:12Z"
    }
  ]
}`;

const mqttPublishExample = `Topic: apps/{appId}/sms/send

{
  "api_key": "<APP_API_KEY>",
  "to": "+254712345678",
  "message": "Hello from MQTT",
  "correlation_id": "msg-42"
}`;

const mqttEventsExample = `Topic: apps/{appId}/sms/events

{
  "event": "message.sent",
  "app_id": "{appId}",
  "occurred_at": "2026-03-30T10:17:00Z",
  "payload": {
    "message_id": "<MESSAGE_ID>",
    "reference": "<PROVIDER_REFERENCE>",
    "device_id": "node-1"
  }
}`;

export function ApiDocsPage() {
  const { account, logout } = useAuth();
  const publicBaseURL = API_DOCS_BASE_URL;
  const publicBaseHost = publicBaseURL.replace(/^https?:\/\//, "");

  return (
    <main className="app-shell">
      <header className="topbar">
        <div>
          <div className="eyebrow">Integration documentation</div>
          <h1>SMS sending and follow-up integration reference.</h1>
          <ConsoleNavigation current="api-docs" />
        </div>
        <div className="topbar-actions">
          <div className="status-chip">
            {account?.is_admin ? "Admin operator" : "Workspace owner/member"}
          </div>
          <button className="ghost-button" onClick={logout}>
            Sign out
          </button>
        </div>
      </header>

      <section className="hero-banner">
        <div>
          <div className="eyebrow">Quick start</div>
          <h2>Use an app API key to send SMS, then consume delivery updates.</h2>
          <p>
            This tab now focuses only on customer-facing integration flows:
            queue outbound SMS, poll recent message records, and subscribe to
            app events for follow-up automation.
          </p>
          <div className="topic-card">
            <span>Base URL</span>
            <div className="secret-inline">
              <code>{publicBaseURL}</code>
              <CopyButton value={publicBaseURL} label="Copy URL" />
            </div>
          </div>
        </div>
        <div className="hero-banner-grid">
          <article className="metric-card metric-card--hero">
            <span>Base URL</span>
            <strong>{publicBaseHost}</strong>
          </article>
          <article className="metric-card metric-card--hero">
            <span>Auth</span>
            <strong>X-API-Key</strong>
          </article>
          <article className="metric-card metric-card--hero">
            <span>Primary send</span>
            <strong>REST + MQTT</strong>
          </article>
          <article className="metric-card metric-card--hero">
            <span>Follow-up</span>
            <strong>Polling + events</strong>
          </article>
        </div>
      </section>

      <section className="detail-grid">
        <article className="panel panel--wide">
          <div className="panel-header">
            <div>
              <span className="eyebrow">Integration map</span>
              <h3>Three things every client needs</h3>
            </div>
          </div>
          <div className="docs-stack">
            <div className="docs-card">
              <strong>1. App API key</strong>
              <p>
                Authenticate every send and follow-up request with the app API
                key in <code>X-API-Key</code>. The key is scoped to one app and
                bills that app's wallet only.
              </p>
            </div>
            <div className="docs-card">
              <strong>2. Send endpoint or MQTT publish topic</strong>
              <p>
                Use <code>/v1/sms/send</code> for REST integrations or the
                per-app MQTT publish topic from the app docs when you prefer
                broker-based workflows.
              </p>
            </div>
            <div className="docs-card">
              <strong>3. Follow-up channel</strong>
              <p>
                Consume status changes by polling <code>/v1/messages</code> or
                subscribing to the per-app MQTT events topic for queued,
                dispatched, sent, failed, and inbound message updates.
              </p>
            </div>
          </div>
        </article>

        <article className="panel panel--wide">
          <div className="panel-header">
            <div>
              <span className="eyebrow">Official SDKs</span>
              <h3>Start with the published clients before you write raw HTTP</h3>
            </div>
          </div>
          <SdkGuidesCard
            intro="The current SDK release line focuses on one thing only: initialize with your app API key and call send. Delivery-state follow-up still comes from polling recent messages or consuming MQTT app events."
            title="Published SDK guides"
          />
        </article>

        <article className="panel panel--wide">
          <div className="panel-header">
            <div>
              <span className="eyebrow">REST send flow</span>
              <h3>Queue outbound SMS over HTTP</h3>
            </div>
          </div>
          <div className="docs-stack">
            <div className="docs-card">
              <strong>Request</strong>
              <p>
                Send an E.164 phone number and the message body. You can also
                include a <code>correlation_id</code> in the request payload if
                your client already uses one for its own workflow tracking.
              </p>
              <pre className="code-block">
                <code>{restSendExample}</code>
              </pre>
            </div>
            <div className="docs-card">
              <strong>Queued response</strong>
              <p>
                A successful call returns the queued message record immediately.
                Final delivery continues asynchronously after that.
              </p>
              <pre className="code-block">
                <code>{restResponseExample}</code>
              </pre>
            </div>
            <SdkExampleTabsCard
              exampleContext={{
                apiKeyPlaceholder: "<APP_API_KEY>",
                sampleRecipient: "+254712345678",
                sampleMessage: "Shipment dispatched",
                correlationId: "shipment-2048",
              }}
              intro="Switch between the official language clients and copy the smallest possible send example for your stack."
              title="SDK send examples"
            />
          </div>
        </article>

        <article className="panel panel--wide">
          <div className="panel-header">
            <div>
              <span className="eyebrow">Follow-up integrations</span>
              <h3>Track what happened after queueing the message</h3>
            </div>
          </div>
          <div className="docs-stack">
            <div className="docs-card">
              <strong>Poll recent messages</strong>
              <p>
                Use <code>GET /v1/messages</code> with the same app API key when
                you want a simple pull-based status feed for dashboards,
                cronjobs, or reconciliation workers.
              </p>
              <pre className="code-block">
                <code>{pollExample}</code>
              </pre>
            </div>
            <div className="docs-card">
              <strong>Publish over MQTT</strong>
              <p>
                MQTT works well when your application already has a broker and
                wants send requests plus follow-up delivery updates on the same
                event fabric.
              </p>
              <pre className="code-block">
                <code>{mqttPublishExample}</code>
              </pre>
            </div>
            <div className="docs-card">
              <strong>Subscribe to app events</strong>
              <p>
                Listen on the app events topic for lifecycle notifications such
                as <code>message.queued</code>, <code>message.dispatched</code>,{" "}
                <code>message.sent</code>, <code>message.failed</code>, and{" "}
                <code>message.received</code>.
              </p>
              <pre className="code-block">
                <code>{mqttEventsExample}</code>
              </pre>
            </div>
          </div>
        </article>

        <article className="panel">
          <div className="panel-header">
            <div>
              <span className="eyebrow">Implementation notes</span>
              <h3>Reliable integration habits</h3>
            </div>
          </div>
          <div className="docs-stack">
            <div className="docs-card">
              <strong>Use correlation IDs</strong>
              <p>
                If your application already uses request-level IDs for jobs or
                notifications, include <code>correlation_id</code> in the send
                payload so your internal logs can keep the request traceable.
              </p>
            </div>
            <div className="docs-card">
              <strong>Prefer E.164 phone numbers</strong>
              <p>
                Normalize numbers before sending so your message routing and
                follow-up matching stay consistent across channels.
              </p>
            </div>
            <div className="docs-card">
              <strong>Open app-specific docs for exact topics</strong>
              <p>
                Each app has its own MQTT publish and events topics. Open that
                workspace's <strong>Docs</strong> tab whenever you need the
                precise topic names for a specific integration.
              </p>
            </div>
          </div>
        </article>
      </section>
    </main>
  );
}
