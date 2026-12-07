import { useEffect, useState } from "react";
import { Link, useNavigate, useParams } from "react-router-dom";

import { useAuth } from "../auth";
import { apiRequest } from "../lib/api";
import { formatDate } from "../lib/format";
import type { Invitation } from "../types";

export function InvitationPage() {
  const { token: authToken, account } = useAuth();
  const { token } = useParams();
  const navigate = useNavigate();
  const [invitation, setInvitation] = useState<Invitation | null>(null);
  const [inviteeExists, setInviteeExists] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [submitting, setSubmitting] = useState(false);

  useEffect(() => {
    if (!token) {
      return;
    }
    void (async () => {
      try {
        const response = await apiRequest<{
          invitation: Invitation;
          invitee_exists: boolean;
        }>(`/v1/invitations/${token}`);
        setInvitation(response.invitation);
        setInviteeExists(response.invitee_exists);
      } catch (err) {
        setError(
          err instanceof Error ? err.message : "Unable to load invitation",
        );
      }
    })();
  }, [token]);

  async function handleAccept() {
    if (!authToken || !token) {
      return;
    }
    setSubmitting(true);
    setError(null);
    try {
      const response = await apiRequest<{ accepted: boolean; app_id: string }>(
        `/v1/invitations/${token}/accept`,
        {
          method: "POST",
          token: authToken,
        },
      );
      navigate(`/apps/${response.app_id}`, { replace: true });
    } catch (err) {
      setError(
        err instanceof Error ? err.message : "Unable to accept invitation",
      );
    } finally {
      setSubmitting(false);
    }
  }

  if (error && !invitation) {
    return (
      <main className="auth-shell">
        <section className="auth-hero">
          <div className="eyebrow">App invitation</div>
          <h1>Invitation unavailable.</h1>
          <p>We could not load this invitation right now.</p>
        </section>
        <section className="auth-card">
          <div className="callout error">{error}</div>
          <div className="auth-footer">
            <Link
              className="ghost-button"
              to={account ? "/dashboard" : "/login"}
            >
              Continue
            </Link>
          </div>
        </section>
      </main>
    );
  }

  if (!invitation) {
    return (
      <main className="auth-shell">
        <section className="auth-hero">
          <div className="eyebrow">App invitation</div>
          <h1>Loading invitation...</h1>
          <p>
            We’re checking who sent it, which app it belongs to, and whether the
            invitee already has an account.
          </p>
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

  const signedInAsInvitee =
    account && account.email.toLowerCase() === invitation.email.toLowerCase();

  return (
    <main className="auth-shell">
      <section className="auth-hero">
        <div className="eyebrow">App invitation</div>
        <h1>Join {invitation.app_name} on DevSMS.</h1>
        <p>
          This invitation is reserved for <strong>{invitation.email}</strong>{" "}
          and stays active until {formatDate(invitation.expires_at)}.
        </p>
      </section>

      <section className="auth-card">
        {!account && (
          <>
            <h2>
              {inviteeExists
                ? "Sign in to accept"
                : "This invite needs a registered account"}
            </h2>
            <p className="muted-copy">
              {inviteeExists
                ? "This invitation is reserved for an existing DevSMS account. Sign in with the invited email to accept it."
                : "This invitation points to an email address that is not currently registered. Create that account first, then come back to this link, or ask the app owner to send a fresh invite after registration."}
            </p>
            {!inviteeExists && (
              <div className="callout error">
                New invitations now require the invited email to already exist
                on DevSMS before access can be granted.
              </div>
            )}
            <div
              className={`auth-footer ${inviteeExists ? "" : "auth-footer--stack"}`}
            >
              <Link to={`/login?invite=${invitation.token}`}>Go to login</Link>
              {!inviteeExists && <Link to="/register">Create account first</Link>}
            </div>
          </>
        )}

        {account && !signedInAsInvitee && (
          <>
            <h2>Wrong signed-in account</h2>
            <p className="muted-copy">
              You are signed in as {account.email}, but this invitation belongs
              to {invitation.email}.
            </p>
            <Link className="ghost-button" to="/dashboard">
              Back to dashboard
            </Link>
          </>
        )}

        {signedInAsInvitee && (
          <>
            <h2>Everything is ready.</h2>
            <p className="muted-copy">
              Accept the invitation below and this app will appear in your
              workspace immediately.
            </p>
            {error && <div className="callout error">{error}</div>}
            <button
              className="primary-button"
              onClick={() => void handleAccept()}
              disabled={submitting}
            >
              {submitting ? "Accepting..." : "Accept invitation"}
            </button>
          </>
        )}
      </section>
    </main>
  );
}
