import { API_DOCS_BASE_URL } from "../lib/api";
import { getApiKeyBillingPlans } from "../lib/apiKeyPlans";
import type { AppOverview } from "../types";
import { SdkExampleTabsCard, SdkGuidesCard } from "./SdkDocs";

type AppSmsDocsProps = {
  overview: AppOverview;
};

export function AppSmsDocs({ overview }: AppSmsDocsProps) {
  const smsUnitCost =
    overview.wallet.balance_kes <= 100
      ? "1.00 KES"
      : overview.wallet.balance_kes <= 300
        ? "0.90 KES"
        : "0.80 KES";
  const apiOrigin = API_DOCS_BASE_URL;
  const apiKeyPlans = getApiKeyBillingPlans(overview.api_key_plans);

  const restExample = `curl -X POST ${apiOrigin}${overview.app.topics.rest_send} \\
  -H "Content-Type: application/json" \\
  -H "X-API-Key: <YOUR_APP_API_KEY>" \\
  -d '{
    "to": "+254712345678",
    "message": "Hello from ${overview.app.name}",
    "correlation_id": "order-1001"
  }'`;

  const mqttExample = `Topic: ${overview.app.topics.mqtt_publish}

{
  "api_key": "<YOUR_APP_API_KEY>",
  "to": "+254712345678",
  "message": "Hello from MQTT",
  "correlation_id": "msg-42"
}`;

  const eventsExample = `Topic: ${overview.app.topics.mqtt_events}

{
  "event": "message.sent",
  "app_id": "${overview.app.id}",
  "occurred_at": "2026-03-24T09:15:00Z",
  "payload": {
    "message_id": "<UUID>",
    "device_id": "node-1",
    "reference": "<provider-reference>"
  }
}`;

  return (
    <article className="panel panel--wide">
      <div className="panel-header">
        <div>
          <span className="eyebrow">SMS docs</span>
          <h3>Detailed sending guide for developers</h3>
        </div>
      </div>
      <div className="docs-stack">
        <div className="docs-card">
          <strong>1. Authentication and billing</strong>
          <p>
            Generate an app API key from this workspace, then send it in the{" "}
            <code>X-API-Key</code> header for REST or in the MQTT payload as{" "}
            <code>api_key</code>. SMS debits the app wallet immediately at the
            current tier: <code>1.00 KES</code> when the wallet is between{" "}
            <code>0-100</code>, <code>0.90 KES</code> for <code>101-300</code>,
            and <code>0.80 KES</code> above
            <code>300</code>. API key terms currently available for this app are{" "}
            {apiKeyPlans
              .map((plan) => `${plan.label} (${plan.price_kes} KES)`)
              .join(", ")}
            .
          </p>
        </div>

        <div className="docs-card">
          <strong>2. REST send endpoint</strong>
          <p>
            Use <code>{overview.app.topics.rest_send}</code> to queue outbound
            SMS. A successful request returns the queued message record
            immediately, then delivery status progresses asynchronously over
            device dispatch and MQTT app events.
          </p>
          <pre className="code-block">
            <code>{restExample}</code>
          </pre>
        </div>

        <SdkGuidesCard
          intro={`These are the published SDKs for ${overview.app.name} integrations right now. They cover API key initialization plus send, while message state still comes from recent message polling or MQTT events.`}
          title="3. Published SDK guides"
        />

        <SdkExampleTabsCard
          exampleContext={{
            apiKeyPlaceholder: "<YOUR_APP_API_KEY>",
            sampleRecipient: "+254712345678",
            sampleMessage: `Hello from ${overview.app.name}`,
            correlationId: "order-1001",
          }}
          intro="Switch languages and copy a ready-to-run send example for your current workspace integration."
          title="4. SDK send examples"
        />

        <div className="docs-card">
          <strong>5. MQTT publish flow</strong>
          <p>
            If you prefer broker-based sending, publish to the app topic below.
            The backend validates the API key, charges the wallet, enqueues the
            message, then publishes lifecycle events to the events topic.
          </p>
          <pre className="code-block">
            <code>{mqttExample}</code>
          </pre>
        </div>

        <div className="docs-card">
          <strong>6. Events you should consume</strong>
          <p>
            Subscribe to delivery and wallet events on{" "}
            <code>{overview.app.topics.mqtt_events}</code>. Common events are{" "}
            <code>message.queued</code>,<code>message.dispatched</code>,{" "}
            <code>message.sent</code>, <code>message.failed</code>,{" "}
            <code>message.received</code>, and <code>wallet.refilled</code>.
          </p>
          <pre className="code-block">
            <code>{eventsExample}</code>
          </pre>
        </div>

        <div className="docs-card">
          <strong>7. Operational notes</strong>
          <p>
            Device-facing commands are dispatched internally through{" "}
            <code>{overview.app.topics.device_commands}</code>. Your app does
            not publish there directly. Keep message bodies concise, always
            supply E.164 phone numbers, and use <code>correlation_id</code>
            whenever you need to map delivery outcomes back to your own jobs.
          </p>
        </div>

        <div className="docs-card">
          <strong>8. Current pricing snapshot</strong>
          <p>
            This workspace is currently sending at <code>{smsUnitCost}</code>{" "}
            per SMS based on the active wallet balance tier. Refill the app
            wallet from the workspace tab whenever you need to restore balance
            or keep API-key renewals funded.
          </p>
        </div>
      </div>
    </article>
  );
}
