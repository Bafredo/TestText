import { useEffect, useMemo, useState } from "react";
import { Link, Navigate } from "react-router-dom";

import { useAuth } from "../auth";
import { CopyButton } from "../components/CopyButton";
import { MessageTracePanel } from "../components/MessageTracePanel";
import { API_DOCS_BASE_URL, apiRequest } from "../lib/api";
import { formatDate, formatKES } from "../lib/format";
import type {
  MessageSummary,
  MessageTraceSummary,
  OnboardingBootstrapResponse,
} from "../types";

function detailValue(
  trace: MessageTraceSummary | null,
  eventName: string,
  key: string,
) {
  if (!trace) {
    return null;
  }
  const event = [...trace.events]
    .reverse()
    .find((item) => item.event === eventName && item.detail);
  const value = event?.detail?.[key];
  return typeof value === "string" && value.trim() ? value.trim() : null;
}

function deliverySeconds(trace: MessageTraceSummary | null) {
  if (!trace) {
    return null;
  }
  const terminalEvent = [...trace.events]
    .reverse()
    .find((item) => item.status === "sent" || item.status === "failed");
  if (!terminalEvent) {
    return null;
  }

  const createdAt = new Date(trace.message.created_at).getTime();
  const terminalAt = new Date(terminalEvent.created_at).getTime();
  if (!Number.isFinite(createdAt) || !Number.isFinite(terminalAt)) {
    return null;
  }

  return Math.max(0, terminalAt - createdAt) / 1000;
}

function escapeForDoubleQuotedString(value: string) {
  return value
    .replace(/\\/g, "\\\\")
    .replace(/"/g, '\\"')
    .replace(/\n/g, "\\n");
}

export function OnboardingPage() {
  const { account, token, logout } = useAuth();
  const [onboarding, setOnboarding] = useState<OnboardingBootstrapResponse | null>(
    null,
  );
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [recipient, setRecipient] = useState("");
  const [message, setMessage] = useState("");
  const [sendError, setSendError] = useState<string | null>(null);
  const [sendFlash, setSendFlash] = useState<string | null>(null);
  const [sending, setSending] = useState(false);
  const [sentMessage, setSentMessage] = useState<MessageSummary | null>(null);
  const [trace, setTrace] = useState<MessageTraceSummary | null>(null);
  const [traceLoading, setTraceLoading] = useState(false);
  const [traceError, setTraceError] = useState<string | null>(null);
  const [activationComplete, setActivationComplete] = useState(false);

  async function loadOnboarding() {
    if (!token) {
      return;
    }
    setLoading(true);
    setError(null);
    try {
      const response = await apiRequest<OnboardingBootstrapResponse>(
        "/v1/onboarding",
        { token },
      );
      setOnboarding(response);
      setRecipient((current) => current || response.suggested_recipient || "");
      setMessage((current) => current || response.suggested_message || "");
    } catch (err) {
      setError(
        err instanceof Error ? err.message : "Unable to prepare onboarding",
      );
    } finally {
      setLoading(false);
    }
  }

  useEffect(() => {
    void loadOnboarding();
  }, [token]);

  useEffect(() => {
    const starterAppID = onboarding?.starter_app?.id;
    if (!token || !starterAppID || !sentMessage?.id) {
      setTrace(null);
      setTraceError(null);
      return;
    }

    let cancelled = false;
    let timer: number | null = null;
    let attempts = 0;

    const poll = async (initial = false) => {
      if (initial) {
        setTraceLoading(true);
      }

      try {
        const response = await apiRequest<MessageTraceSummary>(
          `/v1/apps/${starterAppID}/messages/${sentMessage.id}`,
          { token },
        );
        if (cancelled) {
          return;
        }

        setTrace(response);
        setTraceError(null);

        const terminal =
          response.message.status === "sent" ||
          response.message.status === "failed";
        attempts += 1;

        if (!terminal && attempts < 15) {
          timer = window.setTimeout(() => void poll(), 2000);
        } else {
          setTraceLoading(false);
        }
      } catch (err) {
        if (cancelled) {
          return;
        }
        setTraceLoading(false);
        setTraceError(
          err instanceof Error ? err.message : "Unable to load message trace",
        );
      }
    };

    void poll(true);

    return () => {
      cancelled = true;
      if (timer !== null) {
        window.clearTimeout(timer);
      }
    };
  }, [onboarding?.starter_app?.id, sentMessage?.id, token]);

  const deviceID =
    detailValue(trace, "delivery_result", "device_id") ||
    detailValue(trace, "dispatching", "device_id");
  const providerReference = detailValue(
    trace,
    "delivery_result",
    "provider_reference",
  );
  const durationSeconds = deliverySeconds(trace);
  const endpointURL = onboarding?.starter_app?.topics.rest_send
    ? `${API_DOCS_BASE_URL}${onboarding.starter_app.topics.rest_send}`
    : "";
  const payloadRecipient = recipient || onboarding?.suggested_recipient || "";
  const payloadMessage = message || onboarding?.suggested_message || "";
  const requestJSON = useMemo(
    () =>
      JSON.stringify(
        {
          to: payloadRecipient,
          message: payloadMessage,
        },
        null,
        2,
      ),
    [payloadMessage, payloadRecipient],
  );

  const curlExample = useMemo(() => {
    if (!endpointURL || !onboarding?.api_key) {
      return "";
    }

    return `curl -X POST ${endpointURL} \\
-H "X-API-Key: ${onboarding.api_key.plain_key}" \\
-H "Content-Type: application/json" \\
--d @- <<'JSON'
${requestJSON}
JSON`;
  }, [endpointURL, onboarding?.api_key, requestJSON]);

  const fetchExample = useMemo(() => {
    if (!endpointURL || !onboarding?.api_key) {
      return "";
    }

    return `const response = await fetch("${endpointURL}", {
  method: "POST",
  headers: {
    "Content-Type": "application/json",
    "X-API-Key": "${onboarding.api_key.plain_key}",
  },
  body: JSON.stringify({
    to: "${escapeForDoubleQuotedString(payloadRecipient)}",
    message: "${escapeForDoubleQuotedString(payloadMessage)}",
  }),
});

const result = await response.json();
console.log(result);`;
  }, [endpointURL, onboarding?.api_key, payloadMessage, payloadRecipient]);

  if (!account) {
    return null;
  }

  if (!loading && onboarding && !onboarding.needs_onboarding && !activationComplete) {
    return <Navigate to="/dashboard" replace />;
  }

  async function handleSendFirstSMS() {
    if (!onboarding?.api_key?.plain_key) {
      setSendError("Starter API key is not ready yet.");
      return;
    }

    setSending(true);
    setSendError(null);
    setSendFlash(null);
    setSentMessage(null);
    setTrace(null);
    setTraceError(null);

    try {
      const response = await apiRequest<MessageSummary>("/v1/sms/send", {
        method: "POST",
        apiKey: onboarding.api_key.plain_key,
        body: {
          to: recipient.trim(),
          message: message.trim(),
          correlation_id: `onboarding-${Date.now()}`,
        },
      });
      setSentMessage(response);
      setActivationComplete(true);
      setSendFlash("Your first SMS is queued. Live tracking is below.");
    } catch (err) {
      setSendError(
        err instanceof Error ? err.message : "Unable to send your first SMS",
      );
    } finally {
      setSending(false);
    }
  }

  return (
    <main className="app-shell onboarding-shell">
      <header className="topbar">
        <div>
          <div className="eyebrow">First-run activation</div>
          <h1>Send your first SMS in under a minute.</h1>
          <p className="section-copy onboarding-topbar-copy">
            One workspace, one key, one clear next step. Prove the system works,
            then move into the full console.
          </p>
        </div>
        <div className="topbar-actions">
          <div className="status-chip">
            {activationComplete ? "Activation complete" : "Waiting for first send"}
          </div>
          <button className="ghost-button" onClick={logout} type="button">
            Sign out
          </button>
        </div>
      </header>

      {loading ? (
        <section className="detail-grid">
          <article className="panel panel--wide">
            <div className="loading-stack">
              <div className="skeleton-line skeleton-line--title" />
              <div className="skeleton-line" />
              <div className="skeleton-line skeleton-line--short" />
              <div className="skeleton-card" />
            </div>
          </article>
        </section>
      ) : error || !onboarding ? (
        <section className="detail-grid">
          <article className="panel panel--wide">
            <div className="panel-header">
              <div>
                <span className="eyebrow">Onboarding unavailable</span>
                <h3>We could not prepare your first-send workspace.</h3>
              </div>
            </div>
            <div className="docs-stack">
              <div className="callout error">{error ?? "Unknown error."}</div>
              <div className="inline-form__actions">
                <button
                  className="primary-button"
                  onClick={() => void loadOnboarding()}
                  type="button"
                >
                  Retry
                </button>
                <Link className="ghost-button" to="/dashboard">
                  Open dashboard
                </Link>
              </div>
            </div>
          </article>
        </section>
      ) : (
        <>
          <section className="hero-banner onboarding-hero">
            <div>
              <div className="eyebrow">Welcome</div>
              <h2>Everything below is tuned for one job: your first successful test send.</h2>
              <p>
                {onboarding.starter_app
                  ? `${onboarding.starter_app.name} is ready with ${formatKES(onboarding.wallet?.balance_kes ?? 0)} available, enough for about ${onboarding.estimated_sms_allowance} starter SMS at the current rate.`
                  : "Your starter workspace is being prepared."}
              </p>
            </div>
            <div className="hero-banner-grid">
              <article className="metric-card metric-card--hero">
                <span>Starter balance</span>
                <strong>{formatKES(onboarding.wallet?.balance_kes ?? 0)}</strong>
              </article>
              <article className="metric-card metric-card--hero">
                <span>Free SMS</span>
                <strong>{onboarding.estimated_sms_allowance}</strong>
              </article>
              <article className="metric-card metric-card--hero">
                <span>Workspace</span>
                <strong>{onboarding.starter_app?.name ?? "Starter Workspace"}</strong>
              </article>
              <article className="metric-card metric-card--hero">
                <span>Starter key</span>
                <strong>{onboarding.api_key?.billing_label ?? "Ready"}</strong>
              </article>
            </div>
          </section>

          <section className="onboarding-grid">
            <article className="panel panel--wide onboarding-primary-card">
              <div className="panel-header">
                <div>
                  <span className="eyebrow">Step 1</span>
                  <h3>Send your first SMS</h3>
                </div>
              </div>
              <p className="section-copy">
                This is the only thing that matters right now. Once you see the
                message queue and trace light up, the rest of the product makes
                much more sense.
              </p>
              {sendFlash ? <div className="callout">{sendFlash}</div> : null}
              {sendError ? <div className="callout error">{sendError}</div> : null}
              <label>
                Phone number
                <input
                  inputMode="tel"
                  onChange={(event) => setRecipient(event.target.value)}
                  placeholder={onboarding.suggested_recipient}
                  value={recipient}
                />
              </label>
              <label>
                Message
                <textarea
                  onChange={(event) => setMessage(event.target.value)}
                  rows={6}
                  value={message}
                />
              </label>
              <div className="inline-form__actions">
                <button
                  className="primary-button"
                  disabled={sending || !recipient.trim() || !message.trim()}
                  onClick={() => void handleSendFirstSMS()}
                  type="button"
                >
                  {sending ? "Sending..." : "Send SMS"}
                </button>
                {activationComplete && onboarding.starter_app ? (
                  <Link
                    className="ghost-button"
                    to={`/apps/${onboarding.starter_app.id}`}
                  >
                    Open workspace
                  </Link>
                ) : null}
              </div>

              {sentMessage || trace ? (
                <>
                  <div className="onboarding-result-grid">
                    <article className="metric-card">
                      <span>Status</span>
                      <strong>{trace?.message.status ?? sentMessage?.status ?? "queued"}</strong>
                    </article>
                    <article className="metric-card">
                      <span>Node / device</span>
                      <strong>{deviceID ?? "Waiting for dispatch"}</strong>
                    </article>
                    <article className="metric-card">
                      <span>Delivery time</span>
                      <strong>
                        {durationSeconds !== null
                          ? `${durationSeconds.toFixed(1)}s`
                          : "Tracking..."}
                      </strong>
                    </article>
                  </div>

                  <div className="callout callout--accent">
                    <strong>
                      {trace?.message.status === "sent"
                        ? `Sent${deviceID ? ` via ${deviceID}` : ""}`
                        : trace?.message.status === "failed"
                          ? "The first send failed"
                          : trace?.message.status === "dispatching"
                            ? `Dispatched${deviceID ? ` to ${deviceID}` : ""}`
                            : "Queued and waiting for an available device"}
                    </strong>
                    <div>
                      {providerReference
                        ? `Provider reference ${providerReference}.`
                        : trace?.message.error_text
                          ? trace.message.error_text
                          : "Live events below will update as the message moves through queueing, dispatch, and delivery."}
                    </div>
                  </div>

                  <MessageTracePanel
                    error={traceError}
                    loading={traceLoading}
                    title="First SMS tracking"
                    trace={trace}
                  />
                </>
              ) : null}
            </article>

            <div className="onboarding-info-grid">
              <article className="panel">
                <div className="panel-header">
                  <div>
                    <span className="eyebrow">Step 2</span>
                    <h3>Your API key</h3>
                  </div>
                </div>
                <p className="section-copy">
                  It is visible immediately so you can copy it into code the
                  moment the first test message works.
                </p>
                <div className="secret-inline">
                  <code>{onboarding.api_key?.plain_key ?? "Preparing key..."}</code>
                  {onboarding.api_key ? (
                    <CopyButton
                      label="Copy key"
                      value={onboarding.api_key.plain_key}
                    />
                  ) : null}
                </div>
                <div className="list-stack">
                  <div className="list-item">
                    <div>
                      <strong>Workspace</strong>
                      <span>{onboarding.starter_app?.name ?? "Starter Workspace"}</span>
                    </div>
                    <div className="list-item-right">
                      <strong>Expires</strong>
                      <span>
                        {onboarding.api_key?.expires_at
                          ? formatDate(onboarding.api_key.expires_at)
                          : "n/a"}
                      </span>
                    </div>
                  </div>
                </div>
              </article>

              <article className="panel">
                <div className="panel-header">
                  <div>
                    <span className="eyebrow">Step 3</span>
                    <h3>Use this exact request in your app</h3>
                  </div>
                </div>
                {activationComplete && onboarding.starter_app && onboarding.api_key ? (
                  <>
                    <p className="section-copy">
                      Your test send is working. Replace only the phone number
                      and message body if needed, then drop one of these
                      snippets into your backend or script.
                    </p>
                    <div className="docs-stack">
                      <article className="docs-card">
                        <div className="secret-inline">
                          <code>{endpointURL}</code>
                          <CopyButton label="Copy endpoint" value={endpointURL} />
                        </div>
                        <div className="secret-inline">
                          <code>{`X-API-Key: ${onboarding.api_key.plain_key}`}</code>
                          <CopyButton
                            label="Copy header"
                            value={`X-API-Key: ${onboarding.api_key.plain_key}`}
                          />
                        </div>
                      </article>

                      <article className="docs-card">
                        <div className="inline-form__actions">
                          <strong>cURL example</strong>
                          <CopyButton label="Copy cURL" value={curlExample} />
                        </div>
                        <pre className="code-block">
                          <code>{curlExample}</code>
                        </pre>
                      </article>

                      <article className="docs-card">
                        <div className="inline-form__actions">
                          <strong>JavaScript example</strong>
                          <CopyButton label="Copy JS" value={fetchExample} />
                        </div>
                        <pre className="code-block">
                          <code>{fetchExample}</code>
                        </pre>
                      </article>
                    </div>
                    <div className="inline-form__actions">
                      <Link
                        className="primary-button"
                        to={`/apps/${onboarding.starter_app.id}`}
                      >
                        Open this workspace
                      </Link>
                      <Link className="ghost-button" to="/dashboard">
                        Open full dashboard
                      </Link>
                    </div>
                  </>
                ) : (
                  <div className="callout">
                    Send the first test SMS first. This section will then turn
                    into a ready-to-paste request using your live starter key.
                  </div>
                )}
              </article>
            </div>
          </section>
        </>
      )}
    </main>
  );
}
