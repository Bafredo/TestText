import { useEffect, useState, type FormEvent } from "react";
import { Link, useNavigate, useSearchParams } from "react-router-dom";

import { apiRequest } from "../lib/api";

type PasswordPageProps = {
  mode: "forgot" | "reset";
};

export function PasswordPage({ mode }: PasswordPageProps) {
  const navigate = useNavigate();
  const [searchParams] = useSearchParams();
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [confirmPassword, setConfirmPassword] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [info, setInfo] = useState<string | null>(null);
  const [submitting, setSubmitting] = useState(false);

  const resetToken = searchParams.get("token")?.trim() ?? "";
  const isReset = mode === "reset";

  useEffect(() => {
    if (isReset && !resetToken) {
      setError("This reset link is missing its token. Request a fresh password reset email.");
    }
  }, [isReset, resetToken]);

  async function handleSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setSubmitting(true);
    setError(null);
    setInfo(null);

    try {
      if (!isReset) {
        await apiRequest<{ accepted: boolean }>("/v1/auth/password/forgot", {
          method: "POST",
          body: { email },
        });
        setInfo(
          "If a verified DevSMS account exists for that email address, a password reset link is on the way.",
        );
        return;
      }

      if (!resetToken) {
        setError("This reset link is invalid. Request a fresh password reset email.");
        return;
      }
      if (password !== confirmPassword) {
        setError("Passwords do not match.");
        return;
      }

      await apiRequest<{ password_reset: boolean }>("/v1/auth/password/reset", {
        method: "POST",
        body: { token: resetToken, password },
      });
      navigate("/login", {
        replace: true,
        state: { info: "Password updated. Sign in with your new password." },
      });
    } catch (err) {
      setError(err instanceof Error ? err.message : "Unable to complete request");
    } finally {
      setSubmitting(false);
    }
  }

  return (
    <div className="auth-shell">
      <section className="auth-hero">
        <div className="eyebrow">Account recovery</div>
        <h1>
          {isReset
            ? "Set a new password and get back into your workspace."
            : "Request a secure reset link for your DevSMS account."}
        </h1>
        <p>
          {isReset
            ? "Choose a fresh password for your DevSMS console. Once it saves, you can sign in immediately."
            : "We will email a password reset link to your verified DevSMS mailbox if the account exists."}
        </p>
        <div className="hero-grid">
          <div className="hero-card">
            <strong>Secure link delivery</strong>
            <span>Password reset links are emailed instead of shown on screen.</span>
          </div>
          <div className="hero-card">
            <strong>Short-lived access</strong>
            <span>Reset links expire automatically and become unusable after a successful reset.</span>
          </div>
          <div className="hero-card">
            <strong>Fast return to work</strong>
            <span>After updating your password, sign in again and continue where you left off.</span>
          </div>
        </div>
      </section>

      <section className="auth-card">
        <div className="auth-card-header">
          <span className="eyebrow">{isReset ? "Reset password" : "Forgot password"}</span>
          <h2>{isReset ? "Choose a new password" : "Email a reset link"}</h2>
        </div>

        <form className="form-grid" onSubmit={handleSubmit}>
          {isReset ? (
            <>
              <label>
                New password
                <input
                  type="password"
                  value={password}
                  onChange={(event) => setPassword(event.target.value)}
                  placeholder="Enter a new password"
                />
              </label>
              <label>
                Confirm new password
                <input
                  type="password"
                  value={confirmPassword}
                  onChange={(event) => setConfirmPassword(event.target.value)}
                  placeholder="Repeat the new password"
                />
              </label>
            </>
          ) : (
            <label>
              Email address
              <input
                type="email"
                value={email}
                onChange={(event) => setEmail(event.target.value)}
                placeholder="you@example.com"
              />
            </label>
          )}

          {info && <div className="callout">{info}</div>}
          {error && <div className="callout error">{error}</div>}

          <button
            className="primary-button"
            type="submit"
            disabled={
              submitting ||
              (isReset ? !password || !confirmPassword : !email.trim())
            }
          >
            {submitting
              ? "Working..."
              : isReset
                ? "Save new password"
                : "Send reset link"}
          </button>
        </form>

        <div className="auth-footer auth-footer--stack">
          <Link className="back-link" to="/login">
            Back to sign in
          </Link>
          {!isReset && (
            <span>
              Need a new account? <Link to="/register">Register here</Link>
            </span>
          )}
        </div>
      </section>
    </div>
  );
}
