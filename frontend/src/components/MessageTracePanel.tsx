import { formatDate } from "../lib/format";
import type { MessageTraceSummary } from "../types";

type MessageTracePanelProps = {
  title: string;
  trace: MessageTraceSummary | null;
  loading: boolean;
  error: string | null;
};

function humanizeToken(value: string) {
  return value.split("_").join(" ");
}

function stringifyDetailValue(value: unknown) {
  if (value === null || value === undefined || value === "") {
    return "n/a";
  }
  if (typeof value === "string") {
    return value;
  }
  if (typeof value === "number" || typeof value === "boolean") {
    return String(value);
  }
  return JSON.stringify(value);
}

export function MessageTracePanel({
  title,
  trace,
  loading,
  error,
}: MessageTracePanelProps) {
  return (
    <article className="inline-panel message-trace-panel">
      <div className="panel-header">
        <div>
          <span className="eyebrow">Trace view</span>
          <h3>{title}</h3>
        </div>
      </div>

      {loading ? <div className="callout">Loading message trace...</div> : null}
      {error ? <div className="callout error">{error}</div> : null}
      {!loading && !error && !trace ? (
        <div className="callout">
          Choose a message to inspect its queue, dispatch, delivery, and refund
          trail.
        </div>
      ) : null}

      {trace ? (
        <div className="message-trace-layout">
          <div className="message-trace-layout__events">
            <div className="list-stack">
              <strong>SMS events</strong>
              {trace.events.length === 0 ? (
                <div className="callout">No lifecycle events recorded yet.</div>
              ) : (
                trace.events.map((event) => (
                  <div className="list-item list-item--stacked" key={event.id}>
                    <div className="admin-summary-row">
                      <strong>
                        {humanizeToken(event.event)} / {event.status}
                      </strong>
                      <span>{formatDate(event.created_at)}</span>
                    </div>
                    {event.detail && Object.keys(event.detail).length > 0 ? (
                      <div className="meta-cluster">
                        {Object.entries(event.detail).map(([key, value]) => (
                          <span className="status-chip" key={key}>
                            {humanizeToken(key)}: {stringifyDetailValue(value)}
                          </span>
                        ))}
                      </div>
                    ) : null}
                  </div>
                ))
              )}
            </div>
          </div>

          <div className="message-trace-layout__tracking">
            <div className="metric-grid">
              <div className="metric-card">
                <span>Status</span>
                <strong>{trace.message.status}</strong>
              </div>
              <div className="metric-card">
                <span>Source</span>
                <strong>{trace.message.source}</strong>
              </div>
              <div className="metric-card">
                <span>Direction</span>
                <strong>{trace.message.direction}</strong>
              </div>
              <div className="metric-card">
                <span>Correlation</span>
                <strong>{trace.message.correlation_id ?? "n/a"}</strong>
              </div>
            </div>

            <div className="list-stack">
              <strong>Tracking</strong>
              <div className="list-item list-item--stacked">
                <strong>Message</strong>
                <span>{trace.message.message}</span>
              </div>
              <div className="list-item">
                <div>
                  <strong>Route</strong>
                  <span>
                    {trace.message.to_number ??
                      trace.message.from_number ??
                      trace.message.from_device ??
                      "unknown"}
                  </span>
                </div>
                <div className="list-item-right">
                  <strong>Created</strong>
                  <span>{formatDate(trace.message.created_at)}</span>
                </div>
              </div>
            </div>

            {trace.support_issues && trace.support_issues.length > 0 ? (
              <div className="list-stack">
                <strong>Linked support issues</strong>
                {trace.support_issues.map((issue) => (
                  <div className="list-item" key={issue.id}>
                    <div>
                      <strong>{issue.summary}</strong>
                      <span>
                        {humanizeToken(issue.category)} / {issue.assigned_team}
                      </span>
                    </div>
                    <div className="list-item-right">
                      <strong>{issue.priority}</strong>
                      <span>{issue.status}</span>
                    </div>
                  </div>
                ))}
              </div>
            ) : null}
          </div>
        </div>
      ) : null}
    </article>
  );
}
