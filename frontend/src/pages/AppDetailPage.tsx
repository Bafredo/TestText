import { useEffect, useMemo, useState, type FormEvent } from "react";
import { Link, useLocation, useParams } from "react-router-dom";

import { useAuth } from "../auth";
import { CopyButton } from "../components/CopyButton";
import {
  AppWorkspaceTabs,
  ConsoleNavigation,
} from "../components/ConsoleNavigation";
import { MessageTrafficWorkspace } from "../components/MessageTrafficWorkspace";
import {
  DEFAULT_API_KEY_BILLING_PLAN,
  findApiKeyBillingPlan,
  getApiKeyBillingPlans,
} from "../lib/apiKeyPlans";
import { apiRequest } from "../lib/api";
import { formatDate, formatKES } from "../lib/format";
import type {
  ApiKeyBillingPlanSummary,
  ApiKeySummary,
  Invitation,
  AppOverview,
  AppRecord,
  MessageTraceSummary,
} from "../types";

type CreatedKeyResponse = {
  api_key: {
    id: string;
    name: string;
    key_prefix: string;
    plain_key: string;
    status: string;
    weekly_price_kes: number;
    price_kes: number;
    billing_plan: string;
    billing_label: string;
    resource_source?: string;
    expires_at?: string;
  };
};

type RevealKeyResponse = {
  api_key: {
    id: string;
    name: string;
    key_prefix: string;
    plain_key: string;
    reveal_available: boolean;
  };
};

type RenewKeyResponse = {
  renewed: boolean;
  expires_at?: string;
  wallet_charge_kes: number;
  price_kes: number;
  billing_plan: string;
  billing_label: string;
};

type PaystackInitResponse = {
  payment: {
    id: string;
    status: string;
    provider: string;
  };
  authorization_url: string;
  reference: string;
  access_code: string;
  customer_email: string;
};

type PaystackVerifyResponse = {
  payment: {
    id: string;
    status: string;
    provider: string;
  };
  wallet: {
    balance_kes: number;
  };
  verification: {
    data?: {
      gateway_response?: string;
      reference?: string;
    };
  };
};

type InviteMemberResponse = {
  invitation: Invitation;
  invite_url: string;
  delivery: string;
  invitee_exists: boolean;
};

type AppDetailTab = "overview" | "wallet" | "keys" | "traffic";

type SetupCard = {
  step: string;
  title: string;
  description: string;
  cta: string;
  href?: string;
  tab?: AppDetailTab;
};

export function AppDetailPage() {
  const { appId } = useParams();
  const location = useLocation();
  const { account, token } = useAuth();
  const [appDetails, setAppDetails] = useState<AppRecord | null>(null);
  const [overview, setOverview] = useState<AppOverview | null>(null);
  const [loading, setLoading] = useState(true);
  const [refreshing, setRefreshing] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [flash, setFlash] = useState<string | null>(null);
  const [secretKey, setSecretKey] = useState<string | null>(null);
  const [revealedKeys, setRevealedKeys] = useState<Record<string, string>>({});

  const [inviteEmail, setInviteEmail] = useState("");
  const [refillAmount, setRefillAmount] = useState("100");
  const [paystackEmail, setPaystackEmail] = useState(account?.email ?? "");
  const [paystackPhone, setPaystackPhone] = useState("");
  const [keyName, setKeyName] = useState("");
  const [keyNameError, setKeyNameError] = useState<string | null>(null);
  const [selectedBillingPlan, setSelectedBillingPlan] = useState(
    DEFAULT_API_KEY_BILLING_PLAN,
  );
  const [renewKeyID, setRenewKeyID] = useState<string | null>(null);
  const [renewBillingPlan, setRenewBillingPlan] = useState(
    DEFAULT_API_KEY_BILLING_PLAN,
  );
  const [inviting, setInviting] = useState(false);
  const [creatingKey, setCreatingKey] = useState(false);
  const [refillingPaystack, setRefillingPaystack] = useState(false);
  const [verifyingPaystackReference, setVerifyingPaystackReference] = useState<
    string | null
  >(null);
  const [renewingKeyID, setRenewingKeyID] = useState<string | null>(null);
  const [revealPassword, setRevealPassword] = useState("");
  const [revealKeyID, setRevealKeyID] = useState<string | null>(null);
  const [revealingKeyID, setRevealingKeyID] = useState<string | null>(null);
  const [removingMemberID, setRemovingMemberID] = useState<string | null>(null);
  const [selectedMessageID, setSelectedMessageID] = useState<string | null>(null);
  const [messageTrace, setMessageTrace] = useState<MessageTraceSummary | null>(
    null,
  );
  const [messageTraceLoading, setMessageTraceLoading] = useState(false);
  const [messageTraceError, setMessageTraceError] = useState<string | null>(null);
  const [detailTab, setDetailTab] = useState<AppDetailTab>("overview");

  async function loadApp() {
    if (!token || !appId) {
      return;
    }

    const hasData = Boolean(appDetails && overview);
    if (hasData) {
      setRefreshing(true);
    } else {
      setLoading(true);
    }

    setError(null);
    try {
      const [detailResponse, overviewResponse] = await Promise.all([
        apiRequest<AppRecord>(`/v1/apps/${appId}`, { token }),
        apiRequest<AppOverview>(`/v1/apps/${appId}/overview`, { token }),
      ]);
      setAppDetails(detailResponse);
      setOverview(overviewResponse);
    } catch (err) {
      setError(err instanceof Error ? err.message : "Unable to load app");
    } finally {
      if (hasData) {
        setRefreshing(false);
      } else {
        setLoading(false);
      }
    }
  }

  useEffect(() => {
    void loadApp();
  }, [appId, token]);

  useEffect(() => {
    if (account?.email) {
      setPaystackEmail((current) => current || account.email);
    }
  }, [account?.email]);

  useEffect(() => {
    if (!token || !appId || !selectedMessageID) {
      setMessageTrace(null);
      setMessageTraceError(null);
      return;
    }

    let cancelled = false;

    async function loadMessageTrace() {
      setMessageTraceLoading(true);
      setMessageTraceError(null);
      try {
        const response = await apiRequest<MessageTraceSummary>(
          `/v1/apps/${appId}/messages/${selectedMessageID}`,
          { token },
        );
        if (!cancelled) {
          setMessageTrace(response);
        }
      } catch (err) {
        if (!cancelled) {
          setMessageTraceError(
            err instanceof Error ? err.message : "Unable to load message trace",
          );
          setMessageTrace(null);
        }
      } finally {
        if (!cancelled) {
          setMessageTraceLoading(false);
        }
      }
    }

    void loadMessageTrace();

    return () => {
      cancelled = true;
    };
  }, [appId, selectedMessageID, token]);

  useEffect(() => {
    const params = new URLSearchParams(location.search);
    const reference =
      params.get("reference") ??
      params.get("trxref") ??
      params.get("paystack_reference");
    if (
      !token ||
      !appId ||
      !reference ||
      verifyingPaystackReference === reference
    ) {
      return;
    }

    let cancelled = false;

    async function verifyPaystackReturn() {
      setVerifyingPaystackReference(reference);
      try {
        const response = await apiRequest<PaystackVerifyResponse>(
          `/v1/apps/${appId}/balance/refill/paystack/verify`,
          {
            method: "POST",
            token,
            body: { reference },
          },
        );
        if (cancelled) {
          return;
        }
        setFlash(
          `Paystack payment confirmed${response.verification.data?.gateway_response ? `: ${response.verification.data.gateway_response}` : ""}. Wallet is now ${formatKES(response.wallet.balance_kes)}.`,
        );
        await loadApp();
        params.delete("reference");
        params.delete("trxref");
        params.delete("paystack_reference");
        params.delete("paystack");
        const search = params.toString();
        window.history.replaceState(
          {},
          "",
          `${location.pathname}${search ? `?${search}` : ""}`,
        );
      } catch (err) {
        if (!cancelled) {
          setFlash(
            err instanceof Error
              ? err.message
              : "Unable to verify Paystack payment",
          );
        }
      } finally {
        if (!cancelled) {
          setVerifyingPaystackReference(null);
        }
      }
    }

    void verifyPaystackReturn();

    return () => {
      cancelled = true;
    };
  }, [
    appId,
    location.pathname,
    location.search,
    token,
    verifyingPaystackReference,
  ]);

  async function handleInvite(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (!token || !appId) {
      return;
    }

    setInviting(true);
    try {
      const response = await apiRequest<InviteMemberResponse>(
        `/v1/apps/${appId}/invite`,
        {
          method: "POST",
          token,
          body: { email: inviteEmail },
        },
      );
      setFlash(
        response.delivery === "sent"
          ? `Invitation emailed to ${response.invitation.email}. They can open the link in the email and accept it from their console.`
          : `Invitation created for ${response.invitation.email}, but email delivery is not configured on this server. Configure SMTP or SendGrid before inviting members.`,
      );
      setInviteEmail("");
      await loadApp();
    } catch (err) {
      setFlash(err instanceof Error ? err.message : "Unable to invite member");
    } finally {
      setInviting(false);
    }
  }

  async function handlePaystackRefill(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (!token || !appId) {
      return;
    }

    setRefillingPaystack(true);
    try {
      const response = await apiRequest<PaystackInitResponse>(
        `/v1/apps/${appId}/balance/refill/paystack`,
        {
          method: "POST",
          token,
          body: {
            email: paystackEmail,
            phone_number: paystackPhone,
            amount_kes: Number(refillAmount),
          },
        },
      );
      setFlash(
        `Redirecting to Paystack checkout for ${response.customer_email}...`,
      );
      window.location.assign(response.authorization_url);
    } catch (err) {
      setFlash(
        err instanceof Error
          ? err.message
          : "Unable to start Paystack checkout",
      );
      setRefillingPaystack(false);
    }
  }

  async function handleCreateKey(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (!token || !appId) {
      return;
    }
    if (!keyName.trim()) {
      const message = "Label not filled. Add a key label before creating the API key.";
      setKeyNameError(message);
      setFlash(message);
      return;
    }

    setCreatingKey(true);
    try {
      const response = await apiRequest<CreatedKeyResponse>(
        `/v1/apps/${appId}/api-keys`,
        {
          method: "POST",
          token,
          body: { name: keyName, billing_plan: selectedBillingPlan },
        },
      );
      setSecretKey(response.api_key.plain_key);
      setRevealedKeys((current) => ({
        ...current,
        [response.api_key.id]: response.api_key.plain_key,
      }));
      setFlash(
        response.api_key.resource_source === "coupon"
          ? `Coupon-backed API key ${response.api_key.name} created. It stays active until ${formatDate(response.api_key.expires_at)}.`
          : `API key ${response.api_key.name} created for ${response.api_key.billing_label}. Copy the secret now.`,
      );
      setKeyName("");
      setKeyNameError(null);
      setSelectedBillingPlan(DEFAULT_API_KEY_BILLING_PLAN);
      await loadApp();
    } catch (err) {
      setFlash(err instanceof Error ? err.message : "Unable to create API key");
    } finally {
      setCreatingKey(false);
    }
  }

  function toggleRenewPanel(key: ApiKeySummary) {
    if (renewKeyID === key.id) {
      setRenewKeyID(null);
      return;
    }

    setRenewKeyID(key.id);
    setRenewBillingPlan(key.billing_plan || DEFAULT_API_KEY_BILLING_PLAN);
  }

  async function handleRenew(key: ApiKeySummary) {
    if (!token || !appId) {
      return;
    }

    setRenewingKeyID(key.id);
    try {
      const response = await apiRequest<RenewKeyResponse>(
        `/v1/apps/${appId}/api-keys/${key.id}/renew`,
        {
          method: "POST",
          token,
          body: { billing_plan: renewBillingPlan },
        },
      );
      setFlash(
        `${key.name} renewed for ${response.billing_label}. New expiry: ${formatDate(response.expires_at)}.`,
      );
      setRenewKeyID(null);
      await loadApp();
    } catch (err) {
      setFlash(err instanceof Error ? err.message : "Unable to renew key");
    } finally {
      setRenewingKeyID(null);
    }
  }

  async function handleRevealKey(
    event: FormEvent<HTMLFormElement>,
    keyId: string,
  ) {
    event.preventDefault();
    if (!token || !appId) {
      return;
    }

    setRevealingKeyID(keyId);
    try {
      const response = await apiRequest<RevealKeyResponse>(
        `/v1/apps/${appId}/api-keys/${keyId}/reveal`,
        {
          method: "POST",
          token,
          body: { password: revealPassword },
        },
      );
      setRevealedKeys((current) => ({
        ...current,
        [keyId]: response.api_key.plain_key,
      }));
      setSecretKey(response.api_key.plain_key);
      setRevealPassword("");
      setRevealKeyID(keyId);
      setFlash(
        `API key ${response.api_key.name} revealed after password confirmation.`,
      );
    } catch (err) {
      setFlash(err instanceof Error ? err.message : "Unable to reveal api key");
    } finally {
      setRevealingKeyID(null);
    }
  }

  async function handleRemoveMember(accountId: string) {
    if (!token || !appId) {
      return;
    }

    setRemovingMemberID(accountId);
    try {
      await apiRequest(`/v1/apps/${appId}/members/${accountId}`, {
        method: "DELETE",
        token,
      });
      setFlash("Member removed.");
      await loadApp();
    } catch (err) {
      setFlash(err instanceof Error ? err.message : "Unable to remove member");
    } finally {
      setRemovingMemberID(null);
    }
  }

  const paystackReturnReference = useMemo(() => {
    const params = new URLSearchParams(location.search);
    return (
      params.get("reference") ??
      params.get("trxref") ??
      params.get("paystack_reference")
    );
  }, [location.search]);

  const workspaceReady = Boolean(overview && appDetails);
  const currentOverview = overview as AppOverview;
  const currentAppDetails = appDetails as AppRecord;
  const isOwner = appDetails?.role === "owner";
  const smsUnitCost =
    overview && overview.wallet.balance_kes <= 100
      ? "1.00 KES"
      : overview && overview.wallet.balance_kes <= 300
        ? "0.90 KES"
        : "0.80 KES";
  const availablePlans = useMemo(
    () => getApiKeyBillingPlans(overview?.api_key_plans),
    [overview?.api_key_plans],
  );
  const selectedPlan = useMemo(
    () => findApiKeyBillingPlan(availablePlans, selectedBillingPlan),
    [availablePlans, selectedBillingPlan],
  );
  const renewalPlan = useMemo(
    () => findApiKeyBillingPlan(availablePlans, renewBillingPlan),
    [availablePlans, renewBillingPlan],
  );
  const walletAfterPurchase =
    overview && selectedPlan
      ? overview.wallet.balance_kes - selectedPlan.price_kes
      : null;
  const purchaseShortfall =
    overview && selectedPlan
      ? Math.max(0, selectedPlan.price_kes - overview.wallet.balance_kes)
      : 0;
  const setupCards: SetupCard[] = workspaceReady
    ? isOwner
      ? [
          {
            step: "Step 1",
            title: "Fund the wallet",
            description: `Current balance is ${formatKES(currentOverview.wallet.balance_kes)}. Fund this first so keys and SMS charges can both move smoothly.`,
            tab: "wallet",
            cta: "Open wallet",
          },
          {
            step: "Step 2",
            title: "Create an API key",
            description: selectedPlan
              ? `Choose a term and charge ${formatKES(selectedPlan.price_kes)} from this app wallet when you issue the key.`
              : "Choose the right duration, then issue the key from this workspace.",
            tab: "keys",
            cta: "Open key tools",
          },
          {
            step: "Step 3",
            title: "Share access safely",
            description:
              "Invite teammates after setup so everyone can manage payments, traffic, and docs from the same workspace.",
            tab: "overview",
            cta: "Manage team",
          },
        ]
      : [
          {
            step: "Wallet",
            title: "Check balance before sending",
            description: `This app currently has ${formatKES(currentOverview.wallet.balance_kes)} available for SMS and renewals.`,
            tab: "wallet",
            cta: "Open wallet",
          },
          {
            step: "Keys",
            title: "Use an active app key",
            description:
              "Owners issue and renew keys. You can review active credentials and expiry health below.",
            tab: "keys",
            cta: "View keys",
          },
          {
            step: "Traffic",
            title: "Validate message flow",
            description:
              "Use the recent traffic table to confirm queueing, delivery, and failures without leaving the workspace.",
            tab: "traffic",
            cta: "View messages",
          },
        ]
    : [];

  return (
    <main className="app-shell app-shell--detail">
      <header className="topbar">
        <div>
          <Link className="back-link" to="/apps">
            Back to apps
          </Link>
          <div className="eyebrow">App workspace</div>
          <h1>{overview?.app.name ?? appDetails?.name ?? "Workspace"}</h1>
          <ConsoleNavigation current="apps" />
        </div>
        <div className="topbar-actions">
          <div className="status-chip">
            {appDetails?.role ?? "Loading workspace"}
          </div>
          <div
            className={`status-chip ${workspaceReady ? "" : "status-chip--muted"}`}
          >
            {overview
              ? `${formatKES(overview.wallet.balance_kes)} available`
              : "Syncing balance..."}
          </div>
        </div>
      </header>

      {workspaceReady && (
        <AppWorkspaceTabs appId={currentOverview.app.id} current="workspace" />
      )}

      {refreshing && (
        <div className="loading-note">Refreshing workspace data...</div>
      )}
      {error && workspaceReady && <div className="callout error">{error}</div>}
      {flash && <div className="callout">{flash}</div>}
      {verifyingPaystackReference && (
        <div className="callout callout--accent">
          Verifying Paystack reference <code>{verifyingPaystackReference}</code>
          ...
        </div>
      )}
      {paystackReturnReference && !verifyingPaystackReference && (
        <div className="callout callout--accent">
          Paystack redirected back with reference{" "}
          <code>{paystackReturnReference}</code>.
        </div>
      )}
      {secretKey && (
        <div className="callout callout--accent">
          <strong>API key secret</strong>
          <div className="secret-inline">
            <code>{secretKey}</code>
            <CopyButton value={secretKey} label="Copy key" />
          </div>
        </div>
      )}

      {!workspaceReady ? (
        loading ? (
          <AppDetailSkeleton />
        ) : (
          <section className="detail-grid">
            <article className="panel panel--wide">
              <div className="panel-header">
                <div>
                  <span className="eyebrow">Workspace unavailable</span>
                  <h3>We could not load this app right now.</h3>
                </div>
              </div>
              <div className="docs-stack">
                <div className="callout error">
                  {error ?? "App not available."}
                </div>
                <div className="inline-form__actions">
                  <button
                    className="primary-button"
                    onClick={() => void loadApp()}
                    type="button"
                  >
                    Retry
                  </button>
                  <Link className="ghost-button" to="/apps">
                    Back to apps
                  </Link>
                </div>
              </div>
            </article>
          </section>
        )
      ) : (
        <>
          <section className="hero-banner">
            <div>
              <div className="eyebrow">Guided setup</div>
              <h2>
                Everything important for this app is organized in one working
                order.
              </h2>
              <p>
                Start with wallet funding, then create or renew API keys, then
                invite teammates or inspect message flow. This keeps the setup
                path obvious for new users and quick for returning operators.
              </p>
            </div>
            <div className="hero-banner-grid">
              <article className="metric-card metric-card--hero">
                <span>Wallet</span>
                <strong>{formatKES(currentOverview.wallet.balance_kes)}</strong>
              </article>
              <article className="metric-card metric-card--hero">
                <span>Active keys</span>
                <strong>{currentOverview.stats.active_api_keys ?? 0}</strong>
              </article>
              <article className="metric-card metric-card--hero">
                <span>Sent</span>
                <strong>{currentOverview.stats.sent_messages ?? 0}</strong>
              </article>
              <article className="metric-card metric-card--hero">
                <span>SMS rate</span>
                <strong>{smsUnitCost}</strong>
              </article>
            </div>
          </section>

          <section className="action-grid action-grid--three">
            {setupCards.map((card) => (
              <article className="action-card" key={card.title}>
                <span className="eyebrow">{card.step}</span>
                <h3>{card.title}</h3>
                <p>{card.description}</p>
                {card.tab ? (
                  <button
                    className="ghost-button"
                    onClick={() => setDetailTab(card.tab!)}
                    type="button"
                  >
                    {card.cta}
                  </button>
                ) : (
                  <a className="ghost-button" href={card.href ?? "#overview"}>
                    {card.cta}
                  </a>
                )}
              </article>
            ))}
          </section>

          <nav
            className="tab-strip tab-strip--subtle"
            aria-label="Workspace detail sections"
          >
            <button
              className={
                detailTab === "overview"
                  ? "tab-link tab-link--active"
                  : "tab-link"
              }
              onClick={() => setDetailTab("overview")}
              type="button"
            >
              Overview
            </button>
            <button
              className={
                detailTab === "wallet"
                  ? "tab-link tab-link--active"
                  : "tab-link"
              }
              onClick={() => setDetailTab("wallet")}
              type="button"
            >
              Wallet
            </button>
            <button
              className={
                detailTab === "keys"
                  ? "tab-link tab-link--active"
                  : "tab-link"
              }
              onClick={() => setDetailTab("keys")}
              type="button"
            >
              API Keys
            </button>
            <button
              className={
                detailTab === "traffic"
                  ? "tab-link tab-link--active"
                  : "tab-link"
              }
              onClick={() => setDetailTab("traffic")}
              type="button"
            >
              Traffic
            </button>
          </nav>

          {detailTab === "overview" ? (
            <section className="detail-grid">
              <article className="panel panel--wide" id="overview">
                <div className="panel-header">
                  <div>
                    <span className="eyebrow">Overview</span>
                    <h3>Finance, delivery health, and app routes</h3>
                  </div>
                  <Link
                    className="ghost-button"
                    to={`/apps/${currentOverview.app.id}/docs`}
                  >
                    Open integration docs
                  </Link>
                </div>
                <div className="metric-grid">
                  <div className="metric-card">
                    <span>Wallet balance</span>
                    <strong>
                      {formatKES(currentOverview.wallet.balance_kes)}
                    </strong>
                  </div>
                  <div className="metric-card">
                    <span>Outbound</span>
                    <strong>
                      {currentOverview.stats.outbound_messages ?? 0}
                    </strong>
                  </div>
                  <div className="metric-card">
                    <span>Inbound</span>
                    <strong>{currentOverview.stats.inbound_messages ?? 0}</strong>
                  </div>
                  <div className="metric-card">
                    <span>Queued</span>
                    <strong>{currentOverview.stats.queued_messages ?? 0}</strong>
                  </div>
                  <div className="metric-card">
                    <span>Failed</span>
                    <strong>{currentOverview.stats.failed_messages ?? 0}</strong>
                  </div>
                  <div className="metric-card">
                    <span>Successful refills</span>
                    <strong>
                      {currentOverview.stats.successful_payments ?? 0}
                    </strong>
                  </div>
                </div>
                <div className="topic-grid">
                  <div className="topic-card">
                    <span>MQTT send topic</span>
                    <div className="secret-inline">
                      <code>{currentOverview.app.topics.mqtt_publish}</code>
                      <CopyButton
                        value={currentOverview.app.topics.mqtt_publish}
                      />
                    </div>
                  </div>
                  <div className="topic-card">
                    <span>MQTT events</span>
                    <div className="secret-inline">
                      <code>{currentOverview.app.topics.mqtt_events}</code>
                      <CopyButton
                        value={currentOverview.app.topics.mqtt_events}
                      />
                    </div>
                  </div>
                  <div className="topic-card">
                    <span>REST send endpoint</span>
                    <div className="secret-inline">
                      <code>{currentOverview.app.topics.rest_send}</code>
                      <CopyButton value={currentOverview.app.topics.rest_send} />
                    </div>
                  </div>
                </div>
                <div className="inline-panel">
                  <div className="panel-header">
                    <div>
                      <span className="eyebrow">Node routing</span>
                      <h3>Keep this app on one device when needed</h3>
                    </div>
                  </div>
                  <p className="section-copy">
                    Leave this unpinned to use the current automatic routing
                    behavior, or lock the app to one node so every request is
                    serviced by the same device.
                  </p>
                  <div className="metric-grid">
                    <div className="metric-card">
                      <span>Current routing mode</span>
                      <strong>
                        {currentOverview.pinned_device
                          ? `Pinned to ${currentOverview.pinned_device.id}`
                          : "Automatic"}
                      </strong>
                    </div>
                    <div className="metric-card">
                      <span>Node phone number</span>
                      <strong>
                        {currentOverview.pinned_device?.phone_number ??
                          "Dynamic / not pinned"}
                      </strong>
                    </div>
                    <div className="metric-card">
                      <span>Carrier</span>
                      <strong>
                        {currentOverview.pinned_device?.carrier ??
                          "Any available node"}
                      </strong>
                    </div>
                  </div>
                  <div className="callout">
                    Node pinning is managed by the admin team on request. If
                    you need this app locked to a specific device, contact
                    support or an administrator and share this workspace ID:
                    <div className="secret-inline secret-inline--compact">
                      <code>{currentOverview.app.id}</code>
                      <CopyButton
                        label="Copy app ID"
                        value={currentOverview.app.id}
                      />
                    </div>
                  </div>
                  {currentOverview.pinned_device ? (
                    <div className="callout callout--accent">
                      This app is currently pinned to{" "}
                      <strong>{currentOverview.pinned_device.id}</strong>. New
                      requests wait for that node instead of falling back to a
                      different device.
                    </div>
                  ) : null}
                </div>
              </article>

              <article className="panel" id="team-setup">
                <div className="panel-header">
                  <div>
                    <span className="eyebrow">Team</span>
                    <h3>People in this app</h3>
                  </div>
                </div>
                <div className="list-stack">
                  {currentAppDetails.members?.map((member) => (
                    <div className="list-item" key={member.account_id}>
                      <div>
                        <strong>{member.full_name}</strong>
                        <span>
                          {member.email} • {member.role}
                        </span>
                      </div>
                      {isOwner && member.role !== "owner" && (
                        <button
                          className="ghost-button"
                          disabled={removingMemberID === member.account_id}
                          onClick={() =>
                            void handleRemoveMember(member.account_id)
                          }
                          type="button"
                        >
                          {removingMemberID === member.account_id
                            ? "Removing..."
                            : "Remove"}
                        </button>
                      )}
                    </div>
                  ))}
                </div>
                {isOwner && (
                  <>
                    <p className="muted-copy">
                      Invite an existing DevSMS account by email. We will send a
                      direct link to the acceptance page, and the invited
                      address must already be registered on the platform.
                    </p>
                    <form
                      className="form-grid form-grid--invite"
                      onSubmit={handleInvite}
                    >
                      <label>
                        Invite member email
                        <input
                          autoComplete="email"
                          inputMode="email"
                          type="email"
                          value={inviteEmail}
                          onChange={(event) =>
                            setInviteEmail(event.target.value)
                          }
                          placeholder="teammate@example.com"
                        />
                      </label>
                      <button
                        className="ghost-button"
                        disabled={inviting || !inviteEmail.trim()}
                      >
                        {inviting ? "Sending..." : "Create invitation"}
                      </button>
                    </form>
                  </>
                )}
              </article>
            </section>
          ) : null}

          {detailTab === "wallet" ? (
            <section className="detail-grid">
              <article className="panel" id="wallet-setup">
                <div className="panel-header">
                  <div>
                    <span className="eyebrow">Wallet</span>
                    <h3>Fund and monitor this app wallet</h3>
                  </div>
                </div>
                <div className="metric-grid">
                  <div className="metric-card">
                    <span>Balance</span>
                    <strong>{formatKES(currentOverview.wallet.balance_kes)}</strong>
                  </div>
                  <div className="metric-card">
                    <span>Successful refills</span>
                    <strong>{currentOverview.stats.successful_payments ?? 0}</strong>
                  </div>
                  <div className="metric-card">
                    <span>Sent messages</span>
                    <strong>{currentOverview.stats.sent_messages ?? 0}</strong>
                  </div>
                </div>
                {isOwner ? (
                  <form className="form-grid" onSubmit={handlePaystackRefill}>
                    <label>
                      Customer email
                      <input
                        value={paystackEmail}
                        onChange={(event) =>
                          setPaystackEmail(event.target.value)
                        }
                        placeholder="billing@example.com"
                      />
                    </label>
                    <label>
                      Phone for mobile money
                      <input
                        value={paystackPhone}
                        onChange={(event) =>
                          setPaystackPhone(event.target.value)
                        }
                        placeholder="+254712345678"
                      />
                    </label>
                    <label>
                      Amount in KES
                      <input
                        value={refillAmount}
                        onChange={(event) =>
                          setRefillAmount(event.target.value)
                        }
                        placeholder="100"
                      />
                    </label>
                    <div className="callout">
                      Paystack checkout supports card and transfer by default.
                      Mobile money and M-Pesa availability depends on what your
                      Paystack account has enabled.
                    </div>
                    <button
                      className="primary-button"
                      disabled={refillingPaystack}
                    >
                      {refillingPaystack
                        ? "Redirecting..."
                        : "Continue to Paystack"}
                    </button>
                  </form>
                ) : (
                  <div className="callout">
                    Only workspace owners can start wallet funding from here.
                    You can still review balance and refill history in this tab.
                  </div>
                )}
              </article>

              <article className="panel">
                <div className="panel-header">
                  <div>
                    <span className="eyebrow">Refill history</span>
                    <h3>Latest wallet movements</h3>
                  </div>
                </div>
                <div className="list-stack">
                  {currentOverview.recent_wallet_refills.length === 0 && (
                    <div className="callout">
                      No wallet movements recorded yet.
                    </div>
                  )}
                  {currentOverview.recent_wallet_refills.map((refill) => (
                    <div className="list-item" key={refill.id}>
                      <div>
                        <strong>{formatKES(refill.amount_kes)}</strong>
                        <span>{formatDate(refill.created_at)}</span>
                      </div>
                      <div className="list-item-right">
                        <strong>{refill.type}</strong>
                        <span>{formatKES(refill.balance_after_kes)} after</span>
                      </div>
                    </div>
                  ))}
                </div>
              </article>
            </section>
          ) : null}

          {detailTab === "keys" ? (
            <section className="detail-grid">
              <article className="panel" id="key-setup">
                <div className="panel-header">
                  <div>
                    <span className="eyebrow">API keys</span>
                    <h3>Purchase and manage sending credentials</h3>
                  </div>
                </div>
                {isOwner ? (
                  <form className="form-grid" onSubmit={handleCreateKey}>
                    <label>
                      Key label
                      <input
                        value={keyName}
                        onChange={(event) => {
                          setKeyName(event.target.value);
                          if (event.target.value.trim()) {
                            setKeyNameError(null);
                          }
                        }}
                        aria-invalid={keyNameError ? "true" : "false"}
                        placeholder="Primary integration"
                      />
                    </label>
                    {keyNameError && (
                      <div className="field-error" role="alert">
                        {keyNameError}
                      </div>
                    )}
                    <div className="section-copy">
                      Pick how long this key should stay active. The selected
                      amount is charged from this app wallet immediately unless
                      a redeemed coupon covers the key.
                    </div>
                    <BillingPlanPicker
                      balanceKES={currentOverview.wallet.balance_kes}
                      plans={availablePlans}
                      selectedCode={selectedBillingPlan}
                      onSelect={setSelectedBillingPlan}
                    />
                    {selectedPlan && (
                      <div
                        className={`callout ${purchaseShortfall > 0 ? "error callout--stacked" : ""}`}
                      >
                        <strong>
                          {selectedPlan.label} for{" "}
                          {formatKES(selectedPlan.price_kes)}
                        </strong>
                        {purchaseShortfall > 0 ? (
                          <>
                            <div>
                              This workspace wallet currently has{" "}
                              <strong>
                                {formatKES(currentOverview.wallet.balance_kes)}
                              </strong>
                              . Top up at least{" "}
                              <strong>{formatKES(purchaseShortfall)}</strong>{" "}
                              more to cover this package from wallet balance.
                              If you have an active coupon grant, the key can
                              still be issued without a wallet charge.
                            </div>
                            <button
                              className="ghost-button ghost-button--small"
                              onClick={() => setDetailTab("wallet")}
                              type="button"
                            >
                              Open wallet tab
                            </button>
                          </>
                        ) : (
                          <div>
                            Wallet after purchase:{" "}
                            {formatKES(walletAfterPurchase ?? 0)}.
                          </div>
                        )}
                      </div>
                    )}
                    <button
                      className="primary-button"
                      disabled={creatingKey}
                    >
                      {creatingKey
                        ? "Creating..."
                        : selectedPlan
                          ? `Create key for ${selectedPlan.label}`
                          : "Create key"}
                    </button>
                  </form>
                ) : (
                  <div className="callout">
                    Only workspace owners can purchase new API keys, but you
                    can review existing credentials and their status below.
                  </div>
                )}
              </article>

              <article className="panel panel--wide" id="api-keys">
                <div className="panel-header">
                  <div>
                    <span className="eyebrow">API keys</span>
                    <h3>
                      Create, reveal, and renew credentials without leaving
                      this page
                    </h3>
                  </div>
                </div>
                <div className="list-stack">
                  {currentOverview.api_keys.length === 0 && (
                    <div className="callout">
                      No API keys yet. Create one after funding the wallet.
                    </div>
                  )}
                  {currentOverview.api_keys.map((key) => {
                    const keyPlan = findApiKeyBillingPlan(
                      availablePlans,
                      key.billing_plan,
                    );
                    const renewFormOpen = renewKeyID === key.id;
                    const revealFormOpen = revealKeyID === key.id;

                    return (
                      <div className="list-item list-item--stacked" key={key.id}>
                        <div className="list-item__main">
                          <div>
                            <strong>{key.name}</strong>
                            <span>
                              {key.key_prefix} •{" "}
                              {key.billing_label ||
                                keyPlan?.label ||
                                "Custom term"}{" "}
                              • {formatKES(key.price_kes || key.weekly_price_kes)}{" "}
                              • expires {formatDate(key.expires_at)}
                            </span>
                          </div>
                          <div className="list-item-right">
                            <strong>{key.status}</strong>
                            <div className="inline-form__actions">
                              <CopyButton
                                value={key.key_prefix}
                                label="Copy prefix"
                              />
                              {isOwner && key.reveal_available && (
                                <button
                                  className="ghost-button"
                                  onClick={() =>
                                    setRevealKeyID((current) =>
                                      current === key.id ? null : key.id,
                                    )
                                  }
                                  type="button"
                                >
                                  {revealFormOpen ? "Close reveal" : "Reveal"}
                                </button>
                              )}
                              {isOwner && (
                                <button
                                  className="ghost-button"
                                  onClick={() => toggleRenewPanel(key)}
                                  type="button"
                                >
                                  {renewFormOpen ? "Close renewal" : "Renew"}
                                </button>
                              )}
                            </div>
                          </div>
                        </div>

                        {revealedKeys[key.id] && (
                          <div className="secret-inline secret-inline--compact">
                            <code>{revealedKeys[key.id]}</code>
                            <CopyButton
                              value={revealedKeys[key.id]}
                              label="Copy key"
                            />
                          </div>
                        )}

                        {!key.reveal_available && isOwner && (
                          <span className="muted-copy">
                            Legacy key: reveal is unavailable for this key.
                          </span>
                        )}

                        {revealFormOpen && isOwner && (
                          <form
                            className="inline-panel"
                            onSubmit={(event) =>
                              void handleRevealKey(event, key.id)
                            }
                          >
                            <label>
                              Confirm your password to reveal this API key
                              <input
                                onChange={(event) =>
                                  setRevealPassword(event.target.value)
                                }
                                placeholder="Enter your account password"
                                type="password"
                                value={revealPassword}
                              />
                            </label>
                            <div className="inline-form__actions">
                              <button
                                className="primary-button"
                                disabled={revealingKeyID === key.id}
                              >
                                {revealingKeyID === key.id
                                  ? "Revealing..."
                                  : "Reveal key"}
                              </button>
                              <button
                                className="ghost-button"
                                onClick={() => setRevealKeyID(null)}
                                type="button"
                              >
                                Cancel
                              </button>
                            </div>
                          </form>
                        )}

                        {renewFormOpen && isOwner && (
                          <div className="inline-panel">
                            <div className="section-copy">
                              Choose how long to extend this key. The new term
                              charges the app wallet right away.
                            </div>
                            <BillingPlanPicker
                              balanceKES={currentOverview.wallet.balance_kes}
                              compact
                              plans={availablePlans}
                              selectedCode={renewBillingPlan}
                              onSelect={setRenewBillingPlan}
                            />
                            <div className="inline-form__actions">
                              <button
                                className="primary-button"
                                disabled={renewingKeyID === key.id}
                                onClick={() => void handleRenew(key)}
                                type="button"
                              >
                                {renewingKeyID === key.id
                                  ? "Renewing..."
                                  : renewalPlan
                                    ? `Renew for ${renewalPlan.label}`
                                    : "Renew key"}
                              </button>
                              <button
                                className="ghost-button"
                                onClick={() => setRenewKeyID(null)}
                                type="button"
                              >
                                Cancel
                              </button>
                            </div>
                          </div>
                        )}
                      </div>
                    );
                  })}
                </div>
              </article>
            </section>
          ) : null}

          {detailTab === "traffic" ? (
            <MessageTrafficWorkspace
              description="Review recent app SMS events on the left, then inspect queue, dispatch, and delivery tracking on the right without leaving this workspace."
              emptyState="No messages yet for this app."
              eyebrow="Recent messages"
              id="traffic"
              messages={currentOverview.recent_messages}
              onSelectMessage={setSelectedMessageID}
              routeLabel="Address"
              selectedMessageID={selectedMessageID}
              title="Traffic snapshot"
              trace={messageTrace}
              traceError={messageTraceError}
              traceLoading={messageTraceLoading}
              traceTitle="Client-visible lifecycle timeline"
            />
          ) : null}
        </>
      )}
    </main>
  );
}

type BillingPlanPickerProps = {
  plans: ApiKeyBillingPlanSummary[];
  selectedCode: string;
  onSelect: (code: string) => void;
  balanceKES: number;
  compact?: boolean;
};

function BillingPlanPicker({
  plans,
  selectedCode,
  onSelect,
  balanceKES,
  compact = false,
}: BillingPlanPickerProps) {
  return (
    <div className={`plan-grid ${compact ? "plan-grid--compact" : ""}`}>
      {plans.map((plan) => {
        const selected = plan.code === selectedCode;
        const affordable = balanceKES >= plan.price_kes;
        return (
          <button
            className={`plan-option ${selected ? "plan-option--selected" : ""}`}
            key={plan.code}
            onClick={() => onSelect(plan.code)}
            type="button"
          >
            <span>{plan.label}</span>
            <strong>{formatKES(plan.price_kes)}</strong>
            <small>
              {affordable
                ? "Wallet can cover this now"
                : `Need ${formatKES(plan.price_kes - balanceKES)} more`}
            </small>
          </button>
        );
      })}
    </div>
  );
}

function AppDetailSkeleton() {
  return (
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

      <section className="detail-grid">
        <article className="panel panel--wide">
          <div className="loading-stack">
            <div className="skeleton-line skeleton-line--medium" />
            <div className="metric-grid">
              {Array.from({ length: 6 }, (_, index) => (
                <div className="metric-card" key={index}>
                  <div className="skeleton-line skeleton-line--short" />
                  <div className="skeleton-line skeleton-line--metric" />
                </div>
              ))}
            </div>
          </div>
        </article>
        {Array.from({ length: 4 }, (_, index) => (
          <article
            className={`panel ${index === 3 ? "panel--wide" : ""}`}
            key={index}
          >
            <div className="loading-stack">
              <div className="skeleton-line skeleton-line--medium" />
              <div className="skeleton-line" />
              <div className="skeleton-line skeleton-line--short" />
              <div className="skeleton-card" />
            </div>
          </article>
        ))}
      </section>
    </>
  );
}
