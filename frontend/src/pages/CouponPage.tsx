import { useEffect, useMemo, useState } from "react";
import { Link, useParams } from "react-router-dom";

import { useAuth } from "../auth";
import { apiRequest } from "../lib/api";
import { formatDate } from "../lib/format";
import type { Coupon, CouponRedemption } from "../types";

export function CouponPage() {
  const { token: authToken, account } = useAuth();
  const { token } = useParams();
  const [coupon, setCoupon] = useState<Coupon | null>(null);
  const [redemptions, setRedemptions] = useState<CouponRedemption[]>([]);
  const [error, setError] = useState<string | null>(null);
  const [info, setInfo] = useState<string | null>(null);
  const [submitting, setSubmitting] = useState(false);

  useEffect(() => {
    if (!token) {
      return;
    }
    void (async () => {
      try {
        const response = await apiRequest<{ coupon: Coupon }>(
          `/v1/coupons/token/${token}`,
        );
        setCoupon(response.coupon);
      } catch (err) {
        setError(err instanceof Error ? err.message : "Unable to load coupon");
      }
    })();
  }, [token]);

  useEffect(() => {
    if (!authToken) {
      setRedemptions([]);
      return;
    }
    void (async () => {
      try {
        const response = await apiRequest<{ redemptions: CouponRedemption[] }>(
          "/v1/coupons/mine",
          { token: authToken },
        );
        setRedemptions(response.redemptions);
      } catch {
        setRedemptions([]);
      }
    })();
  }, [authToken]);

  const existingRedemption = useMemo(
    () =>
      coupon
        ? redemptions.find((item) => item.coupon_id === coupon.id) ?? null
        : null,
    [coupon, redemptions],
  );

  async function handleRedeem() {
    if (!authToken || !token) {
      return;
    }
    setSubmitting(true);
    setError(null);
    setInfo(null);
    try {
      const response = await apiRequest<{
        coupon: Coupon;
        redemption: CouponRedemption;
      }>("/v1/coupons/redeem", {
        method: "POST",
        token: authToken,
        body: { token },
      });
      setCoupon(response.coupon);
      setRedemptions((current) => [response.redemption, ...current]);
      setInfo(
        `Coupon redeemed. Access is active until ${formatDate(response.redemption.activated_until)}.`,
      );
    } catch (err) {
      setError(err instanceof Error ? err.message : "Unable to redeem coupon");
    } finally {
      setSubmitting(false);
    }
  }

  if (error && !coupon) {
    return (
      <main className="auth-shell">
        <section className="auth-hero">
          <div className="eyebrow">Coupon access</div>
          <h1>Coupon unavailable.</h1>
          <p>This share link is not valid right now.</p>
        </section>
        <section className="auth-card">
          <div className="callout error">{error}</div>
          <div className="auth-footer">
            <Link className="ghost-button" to={account ? "/dashboard" : "/login"}>
              Continue
            </Link>
          </div>
        </section>
      </main>
    );
  }

  if (!coupon) {
    return (
      <main className="auth-shell">
        <section className="auth-hero">
          <div className="eyebrow">Coupon access</div>
          <h1>Loading coupon...</h1>
          <p>We’re checking the share link and resource limits now.</p>
        </section>
        <section className="auth-card">
          <div className="loading-stack">
            <div className="skeleton-line skeleton-line--title" />
            <div className="skeleton-line" />
            <div className="skeleton-line skeleton-line--short" />
            <div className="skeleton-card" />
          </div>
        </section>
      </main>
    );
  }

  const returnTo = `/coupon/${token}`;

  return (
    <main className="auth-shell">
      <section className="auth-hero">
        <div>
          <div className="eyebrow">Coupon access</div>
          <h1>{coupon.name}</h1>
          <p>
            Redeem this coupon once to unlock time-limited DevSMS resources for
            your account.
          </p>
        </div>
        <div className="hero-grid">
          <article className="hero-card">
            <strong>{coupon.max_active_hours} hours</strong>
            <span>Activation window after redemption.</span>
          </article>
          <article className="hero-card">
            <strong>{coupon.api_key_allowance} API keys</strong>
            <span>Coupon-backed keys you can issue.</span>
          </article>
          <article className="hero-card">
            <strong>{coupon.sms_allowance} SMS</strong>
            <span>Coupon-backed message allowance.</span>
          </article>
        </div>
      </section>

      <section className="auth-card">
        <div className="docs-stack">
          <div className="callout callout--accent">
            Coupon code: <strong>{coupon.code}</strong>
          </div>
          {!coupon.active && (
            <div className="callout error">
              This coupon has been deactivated by an administrator.
            </div>
          )}
          {existingRedemption && (
            <div className="callout">
              Already redeemed. Status: <strong>{existingRedemption.status}</strong>.
              Active until {formatDate(existingRedemption.activated_until)}.
            </div>
          )}
          {info && <div className="callout">{info}</div>}
          {error && <div className="callout error">{error}</div>}

          {!account ? (
            <>
              <p className="muted-copy">
                Sign in or register first, then come back here to redeem the
                coupon on your DevSMS account.
              </p>
              <div className="auth-footer auth-footer--stack">
                <Link to="/login" state={{ from: returnTo }}>
                  Sign in to redeem
                </Link>
                <Link to="/register" state={{ from: returnTo }}>
                  Create account
                </Link>
              </div>
            </>
          ) : existingRedemption ? (
            <Link className="ghost-button" to="/dashboard">
              Go to dashboard
            </Link>
          ) : (
            <>
              <p className="muted-copy">
                Redeem this coupon on <strong>{account.email}</strong>. It can
                only be redeemed once per user.
              </p>
              <button
                className="primary-button"
                disabled={!coupon.active || submitting}
                onClick={() => void handleRedeem()}
                type="button"
              >
                {submitting ? "Redeeming..." : "Redeem coupon"}
              </button>
            </>
          )}
        </div>
      </section>
    </main>
  );
}
