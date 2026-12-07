import { useEffect, useMemo, useState } from "react";
import { Link, useParams } from "react-router-dom";

import { useAuth } from "../auth";
import { AppSmsDocs } from "../components/AppSmsDocs";
import { CopyButton } from "../components/CopyButton";
import {
  AppWorkspaceTabs,
  ConsoleNavigation,
} from "../components/ConsoleNavigation";
import { getApiKeyBillingPlans } from "../lib/apiKeyPlans";
import { apiRequest } from "../lib/api";
import { formatKES } from "../lib/format";
import type { AppOverview } from "../types";

export function AppDocsPage() {
  const { appId } = useParams();
  const { token } = useAuth();
  const [overview, setOverview] = useState<AppOverview | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    async function loadDocs() {
      if (!token || !appId) {
        return;
      }
      setLoading(true);
      setError(null);
      try {
        const response = await apiRequest<AppOverview>(
          `/v1/apps/${appId}/overview`,
          { token },
        );
        setOverview(response);
      } catch (err) {
        setError(
          err instanceof Error ? err.message : "Unable to load app docs",
        );
      } finally {
        setLoading(false);
      }
    }

    void loadDocs();
  }, [appId, token]);

  const plans = useMemo(
    () => getApiKeyBillingPlans(overview?.api_key_plans),
    [overview?.api_key_plans],
  );

  return (
    <main className="app-shell app-shell--detail">
      <header className="topbar">
        <div>
          <Link className="back-link" to="/apps">
            Back to apps
          </Link>
          <div className="eyebrow">App docs</div>
          <h1>{overview?.app.name ?? "Workspace"} integration guide</h1>
          <ConsoleNavigation current="apps" />
        </div>
        <div className="topbar-actions">
          <div className="status-chip">{overview?.app.role ?? "member"}</div>
          <div
            className={`status-chip ${overview ? "" : "status-chip--muted"}`}
          >
            {overview
              ? `${formatKES(overview.wallet.balance_kes)} available`
              : "Loading wallet..."}
          </div>
        </div>
      </header>

      {overview && <AppWorkspaceTabs appId={overview.app.id} current="docs" />}

      {loading && !overview ? (
        <section className="detail-grid">
          <article className="panel panel--wide">
            <div className="loading-stack">
              <div className="skeleton-line skeleton-line--title" />
              <div className="skeleton-line" />
              <div className="skeleton-line skeleton-line--short" />
            </div>
          </article>
          {Array.from({ length: 3 }, (_, index) => (
            <article className="panel" key={index}>
              <div className="loading-stack">
                <div className="skeleton-line skeleton-line--medium" />
                <div className="skeleton-line" />
                <div className="skeleton-card" />
              </div>
            </article>
          ))}
        </section>
      ) : error && !overview ? (
        <section className="detail-grid">
          <article className="panel panel--wide">
            <div className="panel-header">
              <div>
                <span className="eyebrow">Documentation unavailable</span>
                <h3>We could not load this app’s integration docs.</h3>
              </div>
            </div>
            <div className="docs-stack">
              <div className="callout error">{error}</div>
              <div className="inline-form__actions">
                <Link className="ghost-button" to="/apps">
                  Back to apps
                </Link>
              </div>
            </div>
          </article>
        </section>
      ) : overview ? (
        <section className="detail-grid">
          <article className="panel panel--wide">
            <div className="panel-header">
              <div>
                <span className="eyebrow">Quick start</span>
                <h3>Everything your developers need to send SMS</h3>
              </div>
            </div>
            <p className="muted-copy">
              Use the REST endpoint or app MQTT topic below, authenticate with
              an app API key, and consume lifecycle events from the events topic
              for queueing, dispatch, delivery, and inbound traffic updates.
            </p>
            <div className="topic-grid">
              <div className="topic-card">
                <span>REST send endpoint</span>
                <div className="secret-inline">
                  <code>{overview.app.topics.rest_send}</code>
                  <CopyButton value={overview.app.topics.rest_send} />
                </div>
              </div>
              <div className="topic-card">
                <span>MQTT publish topic</span>
                <div className="secret-inline">
                  <code>{overview.app.topics.mqtt_publish}</code>
                  <CopyButton value={overview.app.topics.mqtt_publish} />
                </div>
              </div>
              <div className="topic-card">
                <span>MQTT events topic</span>
                <div className="secret-inline">
                  <code>{overview.app.topics.mqtt_events}</code>
                  <CopyButton value={overview.app.topics.mqtt_events} />
                </div>
              </div>
            </div>
          </article>

          <article className="panel">
            <div className="panel-header">
              <div>
                <span className="eyebrow">API key terms</span>
                <h3>Available billing durations</h3>
              </div>
            </div>
            <div className="list-stack">
              {plans.map((plan) => (
                <div className="list-item" key={plan.code}>
                  <div>
                    <strong>{plan.label}</strong>
                    <span>{plan.code.replace(/_/g, " ")}</span>
                  </div>
                  <div className="list-item-right">
                    <strong>{formatKES(plan.price_kes)}</strong>
                    <span>Charged from the app wallet</span>
                  </div>
                </div>
              ))}
            </div>
          </article>

          <AppSmsDocs overview={overview} />
        </section>
      ) : null}
    </main>
  );
}
