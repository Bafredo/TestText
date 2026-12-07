import { useEffect, useMemo, useState, type FormEvent } from "react";
import { Link, Navigate } from "react-router-dom";

import { useAuth } from "../auth";
import { ConsoleNavigation } from "../components/ConsoleNavigation";
import { apiRequest } from "../lib/api";
import { formatDate, formatKES } from "../lib/format";
import type { CouponRedemption, DashboardOverview } from "../types";

export function DashboardPage() {
  const { account, token, logout } = useAuth();
  const [dashboard, setDashboard] = useState<DashboardOverview | null>(null);
  const [couponRedemptions, setCouponRedemptions] = useState<CouponRedemption[]>(
    [],
  );
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [couponFlash, setCouponFlash] = useState<string | null>(null);
  const [couponError, setCouponError] = useState<string | null>(null);

  const [couponCode, setCouponCode] = useState("");
  const [redeemingCoupon, setRedeemingCoupon] = useState(false);
  const [currentPassword, setCurrentPassword] = useState("");
  const [newPassword, setNewPassword] = useState("");
  const [confirmNewPassword, setConfirmNewPassword] = useState("");
  const [changingPassword, setChangingPassword] = useState(false);
  const [passwordFlash, setPasswordFlash] = useState<string | null>(null);
  const [passwordError, setPasswordError] = useState<string | null>(null);

  async function loadDashboard() {
    if (!token) {
      return;
    }
    setLoading(true);
    setError(null);
    try {
      const [dashboardResponse, couponResponse] = await Promise.all([
        apiRequest<DashboardOverview>("/v1/dashboard", { token }),
        apiRequest<{ redemptions: CouponRedemption[] }>("/v1/coupons/mine", {
          token,
        }),
      ]);
      setDashboard(dashboardResponse);
      setCouponRedemptions(couponResponse.redemptions);
    } catch (err) {
      setError(err instanceof Error ? err.message : "Failed to load dashboard");
    } finally {
      setLoading(false);
    }
  }

  useEffect(() => {
    void loadDashboard();
  }, [token]);

  const topMetrics = useMemo(
    () =>
      dashboard
        ? [
            { label: "Apps", value: dashboard.totals.apps.toString() },
            {
              label: "Wallet float",
              value: formatKES(dashboard.totals.wallet_balance_kes ?? 0),
            },
            {
              label: "Messages",
              value: (dashboard.totals.messages ?? 0).toString(),
            },
            {
              label: "Active keys",
              value: (dashboard.totals.active_api_keys ?? 0).toString(),
            },
          ]
        : [],
    [dashboard],
  );

  if (!account) {
    return null;
  }

  if (
    dashboard &&
    !loading &&
    !error &&
    (dashboard.totals.messages ?? 0) === 0
  ) {
    return <Navigate to="/getting-started" replace />;
  }

  async function handleRedeemCoupon(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (!token) {
      return;
    }
    setRedeemingCoupon(true);
    setCouponFlash(null);
    setCouponError(null);
    try {
      const response = await apiRequest<{
        redemption: CouponRedemption;
      }>("/v1/coupons/redeem", {
        method: "POST",
        token,
        body: { code: couponCode },
      });
      setCouponCode("");
      setCouponFlash(
        `Coupon redeemed. Access is active until ${formatDate(response.redemption.activated_until)}.`,
      );
      await loadDashboard();
    } catch (err) {
      setCouponError(
        err instanceof Error ? err.message : "Unable to redeem coupon",
      );
    } finally {
      setRedeemingCoupon(false);
    }
  }

  async function handleChangePassword(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (!token) {
      return;
    }
    setChangingPassword(true);
    setPasswordFlash(null);
    setPasswordError(null);

    try {
      if (newPassword !== confirmNewPassword) {
        setPasswordError("New passwords do not match.");
        return;
      }

      await apiRequest<{ password_changed: boolean }>("/v1/auth/password/change", {
        method: "POST",
        token,
        body: {
          current_password: currentPassword,
          new_password: newPassword,
        },
      });
      setCurrentPassword("");
      setNewPassword("");
      setConfirmNewPassword("");
      setPasswordFlash("Password updated. Use the new password the next time you sign in.");
    } catch (err) {
      setPasswordError(
        err instanceof Error ? err.message : "Unable to change password",
      );
    } finally {
      setChangingPassword(false);
    }
  }

  return (
    <main className="app-shell">
      <header className="topbar">
        <div>
          <div className="eyebrow">DevSMS Console</div>
          <h1>Good to see you, {account.full_name.split(" ")[0]}.</h1>
          <ConsoleNavigation current="dashboard" />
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
          <section className="action-grid action-grid--three">
            {Array.from({ length: 3 }, (_, index) => (
              <article className="action-card" key={index}>
                <div className="skeleton-line skeleton-line--tiny" />
                <div className="skeleton-line skeleton-line--medium" />
                <div className="skeleton-line" />
                <div className="skeleton-line skeleton-line--short" />
              </article>
            ))}
          </section>
          <section className="dashboard-grid">
            {Array.from({ length: 4 }, (_, index) => (
              <article
                className={`panel ${index === 3 ? "panel--wide" : ""}`}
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
                <span className="eyebrow">Dashboard unavailable</span>
                <h3>We could not load your console data.</h3>
              </div>
            </div>
            <div className="docs-stack">
              <div className="callout error">{error}</div>
              <div className="inline-form__actions">
                <button
                  className="primary-button"
                  onClick={() => void loadDashboard()}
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
              <div className="eyebrow">Control room</div>
              <h2>Every app, refill, invite, SMS path, and coupon in one place.</h2>
              <p>
                Use coupons to unlock time-limited keys and SMS quotas, then
                monitor how those redemptions perform alongside your normal app
                operations.
              </p>
            </div>
            <div className="hero-banner-grid">
              {topMetrics.map((metric) => (
                <article
                  className="metric-card metric-card--hero"
                  key={metric.label}
                >
                  <span>{metric.label}</span>
                  <strong>{metric.value}</strong>
                </article>
              ))}
            </div>
          </section>

          <section className="action-grid action-grid--three">
            <Link className="action-card action-card--link" to="/apps">
              <span className="eyebrow">Start here</span>
              <h3>Open your workspaces</h3>
              <p>
                Create a new app or jump into an existing one to fund its wallet
                and manage keys.
              </p>
              <span className="ghost-button">Go to apps</span>
            </Link>
            <Link className="action-card action-card--link" to="/api-docs">
              <span className="eyebrow">Docs</span>
              <h3>Review send and follow-up docs</h3>
              <p>
                Use the docs tab for SMS sending, polling, and event-driven
                follow-up integration patterns before wiring a new client.
              </p>
              <span className="ghost-button">Open docs</span>
            </Link>
            <article className="action-card">
              <span className="eyebrow">Coupon access</span>
              <h3>Redeem or monitor grants</h3>
              <p>
                {couponRedemptions.length === 0
                  ? "You have no redeemed coupons yet."
                  : `${couponRedemptions.length} coupon redemption${couponRedemptions.length === 1 ? "" : "s"} linked to your account.`}
              </p>
              <span className="ghost-button">
                {couponRedemptions.length === 0 ? "Redeem below" : "See below"}
              </span>
            </article>
          </section>

          <section className="dashboard-grid">
            <article className="panel panel--wide">
              <div className="panel-header">
                <div>
                  <span className="eyebrow">Coupons</span>
                  <h3>Redeem a coupon and track your active resource grants</h3>
                </div>
              </div>
              {couponFlash && <div className="callout">{couponFlash}</div>}
              {couponError && <div className="callout error">{couponError}</div>}
              <div className="coupon-redeem-grid">
                <form className="inline-panel" onSubmit={handleRedeemCoupon}>
                  <label>
                    Coupon code
                    <input
                      autoComplete="off"
                      onChange={(event) => setCouponCode(event.target.value)}
                      placeholder="CPN-ABCD-EF12-3456"
                      value={couponCode}
                    />
                  </label>
                  <div className="inline-form__actions">
                    <button
                      className="primary-button"
                      disabled={redeemingCoupon || !couponCode.trim()}
                    >
                      {redeemingCoupon ? "Redeeming..." : "Redeem coupon"}
                    </button>
                  </div>
                </form>

                <div className="list-stack">
                  {couponRedemptions.length === 0 && (
                    <div className="callout">
                      Redeemed coupons will appear here with their key and SMS
                      utilization.
                    </div>
                  )}
                  {couponRedemptions.map((item) => (
                    <div className="list-item list-item--stacked" key={item.id}>
                      <div className="list-item__main">
                        <div>
                          <strong>{item.coupon_name}</strong>
                          <span>
                            {item.coupon_code} / redeemed{" "}
                            {formatDate(item.redeemed_at)}
                          </span>
                        </div>
                        <div className="list-item-right">
                          <strong>{item.status}</strong>
                          <span>Active until {formatDate(item.activated_until)}</span>
                        </div>
                      </div>
                      <div className="metric-grid">
                        <div className="metric-card">
                          <span>API keys used</span>
                          <strong>
                            {item.used_api_keys}/{item.granted_api_keys}
                          </strong>
                        </div>
                        <div className="metric-card">
                          <span>SMS used</span>
                          <strong>
                            {item.used_sms}/{item.granted_sms}
                          </strong>
                        </div>
                        <div className="metric-card">
                          <span>Keys remaining</span>
                          <strong>{item.remaining_api_keys}</strong>
                        </div>
                        <div className="metric-card">
                          <span>SMS remaining</span>
                          <strong>{item.remaining_sms}</strong>
                        </div>
                      </div>
                    </div>
                  ))}
                </div>
              </div>
            </article>

            <article className="panel">
              <div className="panel-header">
                <div>
                  <span className="eyebrow">Account security</span>
                  <h3>Change your sign-in password</h3>
                </div>
              </div>
              <form className="inline-panel" onSubmit={handleChangePassword}>
                <label>
                  Current password
                  <input
                    type="password"
                    value={currentPassword}
                    onChange={(event) => setCurrentPassword(event.target.value)}
                    placeholder="Enter your current password"
                  />
                </label>
                <label>
                  New password
                  <input
                    type="password"
                    value={newPassword}
                    onChange={(event) => setNewPassword(event.target.value)}
                    placeholder="Choose a new password"
                  />
                </label>
                <label>
                  Confirm new password
                  <input
                    type="password"
                    value={confirmNewPassword}
                    onChange={(event) => setConfirmNewPassword(event.target.value)}
                    placeholder="Repeat the new password"
                  />
                </label>
                {passwordFlash && <div className="callout">{passwordFlash}</div>}
                {passwordError && <div className="callout error">{passwordError}</div>}
                <button
                  className="primary-button"
                  disabled={
                    changingPassword ||
                    !currentPassword ||
                    !newPassword ||
                    !confirmNewPassword
                  }
                >
                  {changingPassword ? "Saving..." : "Update password"}
                </button>
              </form>
            </article>

            <article className="panel">
              <div className="panel-header">
                <div>
                  <span className="eyebrow">Invitations</span>
                  <h3>Pending invites for you</h3>
                </div>
              </div>
              <div className="list-stack">
                {dashboard.pending_invitations.length === 0 && (
                  <div className="callout">
                    No pending invitations right now.
                  </div>
                )}
                {dashboard.pending_invitations.map((invite) => (
                  <Link
                    className="list-item"
                    key={invite.id}
                    to={`/invite/${invite.token}`}
                  >
                    <div>
                      <strong>{invite.app_name}</strong>
                      <span>{invite.email}</span>
                    </div>
                    <div className="list-item-right">
                      <strong>Accept</strong>
                      <span>Expires {formatDate(invite.expires_at)}</span>
                    </div>
                  </Link>
                ))}
              </div>
            </article>

            <article className="panel">
              <div className="panel-header">
                <div>
                  <span className="eyebrow">Finance</span>
                  <h3>Recent payments</h3>
                </div>
              </div>
              <div className="list-stack">
                {dashboard.recent_payments.length === 0 && (
                  <div className="callout">No recent payments yet.</div>
                )}
                {dashboard.recent_payments.map((payment) => (
                  <div className="list-item" key={payment.id}>
                    <div>
                      <strong>{payment.purpose.split("_").join(" ")}</strong>
                      <span>{payment.phone_number}</span>
                    </div>
                    <div className="list-item-right">
                      <strong>{formatKES(payment.amount_kes)}</strong>
                      <span>{payment.status}</span>
                    </div>
                  </div>
                ))}
              </div>
            </article>

            <article className="panel">
              <div className="panel-header">
                <div>
                  <span className="eyebrow">Refills</span>
                  <h3>Balance movements</h3>
                </div>
              </div>
              <div className="list-stack">
                {dashboard.recent_wallet_refills.length === 0 && (
                  <div className="callout">No wallet movements yet.</div>
                )}
                {dashboard.recent_wallet_refills.map((refill) => (
                  <div className="list-item" key={refill.id}>
                    <div>
                      <strong>{refill.type}</strong>
                      <span>{formatDate(refill.created_at)}</span>
                    </div>
                    <div className="list-item-right">
                      <strong>{formatKES(refill.amount_kes)}</strong>
                      <span>Balance {formatKES(refill.balance_after_kes)}</span>
                    </div>
                  </div>
                ))}
              </div>
            </article>

            <article className="panel panel--wide">
              <div className="panel-header">
                <div>
                  <span className="eyebrow">SMS activity</span>
                  <h3>Latest traffic across your apps</h3>
                </div>
              </div>
              <div className="table-shell">
                <table>
                  <thead>
                    <tr>
                      <th>Direction</th>
                      <th>Route</th>
                      <th>Status</th>
                      <th>Message</th>
                      <th>Created</th>
                    </tr>
                  </thead>
                  <tbody>
                    {dashboard.recent_messages.length === 0 && (
                      <tr>
                        <td colSpan={5}>No message activity yet.</td>
                      </tr>
                    )}
                    {dashboard.recent_messages.map((message) => (
                      <tr key={message.id}>
                        <td data-label="Direction">{message.direction}</td>
                        <td data-label="Route">
                          {message.to_number ??
                            message.from_number ??
                            "unknown"}
                        </td>
                        <td data-label="Status">{message.status}</td>
                        <td data-label="Message" className="truncate-cell">
                          {message.message}
                        </td>
                        <td data-label="Created">
                          {formatDate(message.created_at)}
                        </td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            </article>

          </section>
        </>
      ) : null}
    </main>
  );
}
