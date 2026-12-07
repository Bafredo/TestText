import { useEffect, useState, type FormEvent } from "react";
import { Link, useLocation, useSearchParams } from "react-router-dom";

import { apiRequest } from "../lib/api";
import { useAuth } from "../auth";
import type { Invitation } from "../types";

type AuthPageProps = {
  mode: "login" | "register";
  onSuccess: () => void;
};

export function AuthPage({ mode, onSuccess }: AuthPageProps) {
  const { login, startRegistration, verifyRegistration } = useAuth();
  const [searchParams] = useSearchParams();
  const location = useLocation();
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [confirmPassword, setConfirmPassword] = useState("");
  const [fullName, setFullName] = useState("");
  const [otp, setOTP] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [info, setInfo] = useState<string | null>(null);
  const [submitting, setSubmitting] = useState(false);
  const [pendingVerification, setPendingVerification] = useState(false);
  const [invite, setInvite] = useState<Invitation | null>(null);
  const [inviteeExists, setInviteeExists] = useState(false);

  const isLogin = mode === "login";
  const inviteToken = searchParams.get("invite");

  useEffect(() => {
    const flash = (location.state as { info?: string } | null)?.info;
    if (flash) {
      setInfo(flash);
    }
  }, [location.state]);

  useEffect(() => {
    if (!inviteToken) {
      return;
    }
    void (async () => {
      try {
        const response = await apiRequest<{ invitation: Invitation; invitee_exists: boolean }>(`/v1/invitations/${inviteToken}`);
        setInvite(response.invitation);
        setInviteeExists(response.invitee_exists);
        setEmail(response.invitation.email);
      } catch {
        setInvite(null);
        setInviteeExists(false);
      }
    })();
  }, [inviteToken]);

  async function handleSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setSubmitting(true);
    setError(null);
    setInfo(null);
    try {
      if (isLogin) {
        await login(email, password);
        onSuccess();
        return;
      }

      if (!pendingVerification) {
        if (password !== confirmPassword) {
          setError("Passwords do not match.");
          return;
        }
        const response = await startRegistration({ email, password, fullName });
        setPendingVerification(true);
        setInfo(
          response.delivery === "logged"
            ? `Verification was prepared for ${response.email}, but email delivery is unavailable on this server right now. The fallback verification code was written to the server logs.`
            : `Verification code sent to ${response.email}. Delivery: ${response.delivery}.`
        );
      } else {
        await verifyRegistration(email, otp);
        onSuccess();
        return;
      }
    } catch (err) {
      setError(err instanceof Error ? err.message : "Unable to complete request");
    } finally {
      setSubmitting(false);
    }
  }

  return (
    <div className="auth-shell">
      <section className="auth-hero">
        <div className="eyebrow">Real-SIM SMS infrastructure</div>
        <h1>Build, bill, and monitor a physical-SIM gateway from one calm console.</h1>
        <p>
          DevSMS gives your team app workspaces, renewable API keys, M-Pesa-powered refills, and live SMS observability
          across real devices.
        </p>
        <div className="hero-grid">
          <div className="hero-card">
            <strong>Weekly key billing</strong>
            <span>100 KES per API key with clear renewal visibility.</span>
          </div>
          <div className="hero-card">
            <strong>Team apps</strong>
            <span>Owners can invite and remove members per app.</span>
          </div>
          <div className="hero-card">
            <strong>Live device telemetry</strong>
            <span>Heartbeat, queue, sent, failed, and inbound message views.</span>
          </div>
        </div>
      </section>

      <section className="auth-card">
        <div className="auth-card-header">
          <span className="eyebrow">{isLogin ? "Welcome back" : "Create your account"}</span>
          <h2>{isLogin ? "Sign in to your console" : pendingVerification ? "Verify your email" : "Launch your DevSMS workspace"}</h2>
        </div>

        <form className="form-grid" onSubmit={handleSubmit}>
          {invite && (
            <div className="callout">
              Invitation waiting for <strong>{invite.email}</strong> to join <strong>{invite.app_name}</strong>.
            </div>
          )}
          {invite && !isLogin && inviteeExists && (
            <div className="callout callout--accent">
              This invitation is for an existing DevSMS account. Sign in with
              <strong> {invite.email}</strong> to accept it after login.
            </div>
          )}

          {!isLogin && !pendingVerification && (
            <label>
              Full name
              <input value={fullName} onChange={(event) => setFullName(event.target.value)} placeholder="Ada Lovelace" />
            </label>
          )}
          <label>
            Email address
            <input
              type="email"
              value={email}
              onChange={(event) => setEmail(event.target.value)}
              placeholder="you@example.com"
              disabled={pendingVerification}
            />
          </label>
          {pendingVerification ? (
            <label>
              Verification code
              <input value={otp} onChange={(event) => setOTP(event.target.value)} placeholder="6-digit code" />
            </label>
          ) : (
            <>
              <label>
                Password
                <input
                  type="password"
                  value={password}
                  onChange={(event) => setPassword(event.target.value)}
                  placeholder="At least something memorable"
                />
              </label>
              {!isLogin && (
                <label>
                  Confirm password
                  <input
                    type="password"
                    value={confirmPassword}
                    onChange={(event) => setConfirmPassword(event.target.value)}
                    placeholder="Repeat your password"
                  />
                </label>
              )}
            </>
          )}
          {info && <div className="callout">{info}</div>}
          {error && <div className="callout error">{error}</div>}
          <button className="primary-button" type="submit" disabled={submitting}>
            {submitting ? "Working..." : isLogin ? "Sign in" : pendingVerification ? "Verify and continue" : "Send verification code"}
          </button>
        </form>

        <div className={`auth-footer${isLogin ? " auth-footer--stack" : ""}`}>
          {isLogin ? (
            <>
              <span>
                Need an account? <Link to="/register">Register here</Link>
              </span>
              <Link className="back-link" to="/forgot-password">
                Forgot your password?
              </Link>
            </>
          ) : (
            <span>
              Already set up?{" "}
              <Link to={inviteToken ? `/login?invite=${inviteToken}` : "/login"}>
                Sign in instead
              </Link>
            </span>
          )}
        </div>
      </section>
    </div>
  );
}
