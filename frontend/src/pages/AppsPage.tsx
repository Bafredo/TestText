import { useEffect, useState, type FormEvent } from "react";
import { Link } from "react-router-dom";

import { useAuth } from "../auth";
import { ConsoleNavigation } from "../components/ConsoleNavigation";
import { apiRequest } from "../lib/api";
import { formatKES, formatShortDate } from "../lib/format";
import type { AppRecord, DashboardOverview } from "../types";

type CardTone = "success" | "warning" | "danger" | "neutral";

export function AppsPage() {
  const { account, token, logout } = useAuth();
  const [dashboard, setDashboard] = useState<DashboardOverview | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [createName, setCreateName] = useState("");
  const [actionMessage, setActionMessage] = useState<string | null>(null);
  const [creatingApp, setCreatingApp] = useState(false);

  async function loadApps() {
    if (!token) {
      return;
    }
    setLoading(true);
    setError(null);
    try {
      const response = await apiRequest<DashboardOverview>("/v1/dashboard", {
        token,
      });
      setDashboard(response);
    } catch (err) {
      setError(err instanceof Error ? err.message : "Failed to load apps");
    } finally {
      setLoading(false);
    }
  }

  useEffect(() => {
    void loadApps();
  }, [token]);

  async function handleCreateApp(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (!token) {
      return;
    }
    setCreatingApp(true);
    setActionMessage(null);
    try {
      const payload = await apiRequest<AppRecord>("/v1/apps", {
        method: "POST",
        token,
        body: { name: createName },
      });
      setActionMessage(`App "${payload.name}" is live.`);
      setCreateName("");
      await loadApps();
    } catch (err) {
      setActionMessage(
        err instanceof Error ? err.message : "Unable to create app",
      );
    } finally {
      setCreatingApp(false);
    }
  }

  function renderActivityLabel(lastActivityAt?: string) {
    return lastActivityAt ? formatShortDate(lastActivityAt) : "No activity yet";
  }

  function describeWallet(balance: number): {
    label: string;
    detail: string;
    tone: CardTone;
  } {
    if (balance <= 0) {
      return {
        label: "Needs top-up",
        detail: "Add funds before sending or renewing keys.",
        tone: "danger",
      };
    }
    if (balance <= 100) {
      return {
        label: "Low wallet",
        detail: "Enough for testing, but top up soon.",
        tone: "warning",
      };
    }
    return {
      label: "Ready to send",
      detail: "Wallet has room for SMS and key charges.",
      tone: "success",
    };
  }

  function describeTraffic(totalMessages: number, queuedMessages: number): {
    label: string;
    detail: string;
    tone: CardTone;
  } {
    if (queuedMessages > 0) {
      return {
        label: "Queue active",
        detail: `${queuedMessages} message${queuedMessages === 1 ? "" : "s"} waiting to send.`,
        tone: "warning",
      };
    }
    if (totalMessages > 0) {
      return {
        label: "Traffic moving",
        detail: "Recent sends are already flowing through this workspace.",
        tone: "success",
      };
    }
    return {
      label: "New workspace",
      detail: "No SMS activity yet.",
      tone: "neutral",
    };
  }

  function appBadge(name: string) {
    const trimmed = name.trim();
    if (!trimmed) {
      return "AP";
    }
    const parts = trimmed.split(/\s+/).filter(Boolean);
    if (parts.length === 1) {
      return parts[0].slice(0, 2).toUpperCase();
    }
    return `${parts[0][0] ?? ""}${parts[1][0] ?? ""}`.toUpperCase();
  }

  if (!account) {
    return null;
  }

  return (
    <main className="app-shell">
      <header className="topbar">
        <div>
          <div className="eyebrow">DevSMS Console</div>
          <h1>Applications and workspaces.</h1>
          <ConsoleNavigation current="apps" />
        </div>
        <div className="topbar-actions">
          <div className="status-chip">
            {account.is_admin ? "Admin operator" : "Workspace owner/member"}
          </div>
          <button className="ghost-button" onClick={logout}>
            Sign out
          </button>
        </div>
      </header>

      {loading && !dashboard ? (
        <>
          <section className="hero-banner">
            <div className="loading-stack">
              <div className="skeleton-line skeleton-line--title" />
              <div className="skeleton-line" />
              <div className="skeleton-line skeleton-line--short" />
            </div>
            <div className="hero-banner-grid">
              {Array.from({ length: 4 }, (_, index) => (
                <article className="metric-card" key={index}>
                  <div className="skeleton-line skeleton-line--short" />
                  <div className="skeleton-line skeleton-line--metric" />
                </article>
              ))}
            </div>
          </section>
          <section className="detail-grid">
            {Array.from({ length: 3 }, (_, index) => (
              <article
                className={`panel ${index === 0 ? "panel--wide" : ""}`}
                key={index}
              >
                <div className="loading-stack">
                  <div className="skeleton-line skeleton-line--medium" />
                  <div className="skeleton-line" />
                  <div className="skeleton-card" />
                </div>
              </article>
            ))}
          </section>
        </>
      ) : error && !dashboard ? (
        <section className="detail-grid">
          <article className="panel panel--wide">
            <div className="panel-header">
              <div>
                <span className="eyebrow">Apps unavailable</span>
                <h3>We could not load your workspaces.</h3>
              </div>
            </div>
            <div className="docs-stack">
              <div className="callout error">{error}</div>
              <div className="inline-form__actions">
                <button
                  className="primary-button"
                  onClick={() => void loadApps()}
                  type="button"
                >
                  Retry
                </button>
              </div>
            </div>
          </article>
        </section>
      ) : dashboard ? (
        <>
          <section className="hero-banner">
            <div>
              <div className="eyebrow">Workspace map</div>
              <h2>
                Create a workspace, fund it, then issue the right API key term.
              </h2>
              <p>
                Each app has its own wallet, team, API keys, and SMS routes.
                Keeping those setup steps grouped here makes it much easier for
                new users to know what to do next.
              </p>
            </div>
            <div className="hero-banner-grid">
              <article className="metric-card metric-card--hero">
                <span>Apps</span>
                <strong>{dashboard.totals.apps}</strong>
              </article>
              <article className="metric-card metric-card--hero">
                <span>Total float</span>
                <strong>
                  {formatKES(dashboard.totals.wallet_balance_kes ?? 0)}
                </strong>
              </article>
              <article className="metric-card metric-card--hero">
                <span>Messages</span>
                <strong>{dashboard.totals.messages ?? 0}</strong>
              </article>
              <article className="metric-card metric-card--hero">
                <span>Active keys</span>
                <strong>{dashboard.totals.active_api_keys ?? 0}</strong>
              </article>
            </div>
          </section>

          <section className="action-grid action-grid--three">
            <article className="action-card">
              <span className="eyebrow">Step 1</span>
              <h3>Create a workspace</h3>
              <p>
                Use a clear app name so your team can immediately tell which
                wallet, keys, and traffic belong together.
              </p>
              <span className="ghost-button">Use the form below</span>
            </article>
            <article className="action-card">
              <span className="eyebrow">Step 2</span>
              <h3>Open the app workspace</h3>
              <p>
                Each app card opens a guided page for wallet topups, API key
                purchase, invitations, and traffic review.
              </p>
              <span className="ghost-button">Choose an app</span>
            </article>
            <Link className="action-card action-card--link" to="/api-docs">
              <span className="eyebrow">Step 3</span>
              <h3>Review the API docs</h3>
              <p>
                Check the platform and per-app docs once you are ready to wire
                REST or MQTT into your product.
              </p>
              <span className="ghost-button">Open docs</span>
            </Link>
          </section>

          <section className="detail-grid">
            <article className="panel panel--wide">
              <div className="panel-header">
                <div>
                  <span className="eyebrow">Apps</span>
                  <h3>Every app in your portfolio</h3>
                  <p className="section-copy">
                    Click any app card to enter that workspace and manage its
                    wallet, keys, team, and traffic.
                  </p>
                </div>
              </div>
              <div className="app-grid app-grid--wide">
                {dashboard.app_summaries.length === 0 && (
                  <div className="callout">
                    No apps yet. Create your first workspace to get started.
                  </div>
                )}
                {dashboard.app_summaries.map((app) => {
                  const walletState = describeWallet(app.wallet_balance_kes);
                  const trafficState = describeTraffic(
                    app.total_messages,
                    app.queued_messages,
                  );

                  return (
                    <Link
                      className="app-card"
                      key={app.app_id}
                      to={`/apps/${app.app_id}`}
                      aria-label={`Open workspace for ${app.name}`}
                    >
                      <div className="app-card__hero">
                        <div className="app-card__identity">
                          <div className="app-card__badge" aria-hidden="true">
                            {appBadge(app.name)}
                          </div>
                          <div className="app-card__identity-copy">
                            <div className="app-card__chips">
                              <span className="status-chip">{app.role}</span>
                              <span
                                className={`status-pill status-pill--${walletState.tone}`}
                              >
                                {walletState.label}
                              </span>
                              <span
                                className={`status-pill status-pill--${trafficState.tone}`}
                              >
                                {trafficState.label}
                              </span>
                            </div>
                            <h4>{app.name}</h4>
                            <p className="app-card__subline">
                              Last activity{" "}
                              <strong>
                                {renderActivityLabel(app.last_activity_at)}
                              </strong>
                            </p>
                            <span className="app-card__meta">
                              Workspace ID {app.app_id.slice(0, 8)}
                            </span>
                          </div>
                        </div>
                        <span className="app-card__launch" aria-hidden="true">
                          Open &gt;
                        </span>
                      </div>

                      <div className="app-card-metrics">
                        <div className="app-card-metric">
                          <span>Wallet</span>
                          <strong>{formatKES(app.wallet_balance_kes)}</strong>
                          <small>{walletState.detail}</small>
                        </div>
                        <div className="app-card-metric">
                          <span>Active keys</span>
                          <strong>{app.active_api_keys}</strong>
                          <small>API keys your team can use right now.</small>
                        </div>
                        <div className="app-card-metric">
                          <span>Sent messages</span>
                          <strong>{app.successful_messages}</strong>
                          <small>
                            Delivered successfully from this workspace.
                          </small>
                        </div>
                        <div className="app-card-metric">
                          <span>Queued now</span>
                          <strong>{app.queued_messages}</strong>
                          <small>{trafficState.detail}</small>
                        </div>
                      </div>

                      <div className="app-card-entry">
                        <div>
                          <span>Open this workspace</span>
                          <strong>
                            Wallet, keys, team, docs, and traffic in one place
                          </strong>
                        </div>
                        <strong>Enter workspace -&gt;</strong>
                      </div>
                    </Link>
                  );
                })}
              </div>
            </article>

            <article className="panel">
              <div className="panel-header">
                <div>
                  <span className="eyebrow">Create app</span>
                  <h3>Start a new workspace</h3>
                </div>
              </div>
              <form className="form-grid" onSubmit={handleCreateApp}>
                <label>
                  App name
                  <input
                    value={createName}
                    onChange={(event) => setCreateName(event.target.value)}
                    placeholder="Payments QA"
                  />
                </label>
                <div className="section-copy">
                  Create the workspace first. You will fund the wallet, generate
                  API keys, and invite teammates from the app page.
                </div>
                {actionMessage && (
                  <div className="callout">{actionMessage}</div>
                )}
                <button
                  className="primary-button"
                  disabled={creatingApp || !createName.trim()}
                >
                  {creatingApp ? "Creating..." : "Create app"}
                </button>
              </form>
            </article>

            <article className="panel">
              <div className="panel-header">
                <div>
                  <span className="eyebrow">Portfolio totals</span>
                  <h3>Current footprint</h3>
                </div>
              </div>
              <div className="list-stack">
                <div className="list-item">
                  <div>
                    <strong>{dashboard.totals.apps}</strong>
                    <span>Apps</span>
                  </div>
                  <div className="list-item-right">
                    <strong>
                      {formatKES(dashboard.totals.wallet_balance_kes ?? 0)}
                    </strong>
                    <span>Total wallet float</span>
                  </div>
                </div>
                <div className="list-item">
                  <div>
                    <strong>{dashboard.totals.messages ?? 0}</strong>
                    <span>Messages</span>
                  </div>
                  <div className="list-item-right">
                    <strong>{dashboard.totals.active_api_keys ?? 0}</strong>
                    <span>Active keys</span>
                  </div>
                </div>
              </div>
            </article>
          </section>
        </>
      ) : null}
    </main>
  );
}
