import { formatDate } from "../lib/format";
import type { MessageSummary, MessageTraceSummary } from "../types";
import { MessageTracePanel } from "./MessageTracePanel";

type MessageTrafficWorkspaceProps = {
  id?: string;
  eyebrow: string;
  title: string;
  description?: string;
  emptyState: string;
  traceTitle: string;
  messages: MessageSummary[];
  selectedMessageID: string | null;
  onSelectMessage: (messageID: string) => void;
  trace: MessageTraceSummary | null;
  traceLoading: boolean;
  traceError: string | null;
  routeLabel?: string;
};

function resolveMessageRoute(message: MessageSummary) {
  return (
    message.to_number ??
    message.from_number ??
    message.from_device ??
    "unknown"
  );
}

export function MessageTrafficWorkspace({
  id,
  eyebrow,
  title,
  description,
  emptyState,
  traceTitle,
  messages,
  selectedMessageID,
  onSelectMessage,
  trace,
  traceLoading,
  traceError,
  routeLabel = "Route",
}: MessageTrafficWorkspaceProps) {
  return (
    <section className="message-traffic-workspace" id={id}>
      <article className="inline-panel message-traffic-workspace__events">
        <div className="panel-header">
          <div>
            <span className="eyebrow">{eyebrow}</span>
            <h3>{title}</h3>
          </div>
        </div>
        {description ? <p className="section-copy">{description}</p> : null}
        <div className="table-shell">
          <table className="message-traffic-table">
            <thead>
              <tr>
                <th>Direction</th>
                <th>{routeLabel}</th>
                <th>Correlation</th>
                <th>Status</th>
                <th>Message</th>
                <th>Time</th>
                <th>Tracking</th>
              </tr>
            </thead>
            <tbody>
              {messages.length === 0 ? (
                <tr>
                  <td colSpan={7}>{emptyState}</td>
                </tr>
              ) : (
                messages.map((message) => {
                  const isSelected = selectedMessageID === message.id;
                  return (
                    <tr
                      className={
                        isSelected ? "message-traffic-row--active" : undefined
                      }
                      key={message.id}
                    >
                      <td data-label="Direction">{message.direction}</td>
                      <td data-label={routeLabel}>
                        {resolveMessageRoute(message)}
                      </td>
                      <td data-label="Correlation">
                        {message.correlation_id ?? "n/a"}
                      </td>
                      <td data-label="Status">{message.status}</td>
                      <td data-label="Message" className="truncate-cell">
                        {message.message}
                      </td>
                      <td data-label="Time">{formatDate(message.created_at)}</td>
                      <td data-label="Tracking">
                        <button
                          className="ghost-button ghost-button--small"
                          onClick={() => onSelectMessage(message.id)}
                          type="button"
                        >
                          {isSelected ? "Tracking" : "Open"}
                        </button>
                      </td>
                    </tr>
                  );
                })
              )}
            </tbody>
          </table>
        </div>
      </article>

      <MessageTracePanel
        error={traceError}
        loading={traceLoading}
        title={traceTitle}
        trace={trace}
      />
    </section>
  );
}
