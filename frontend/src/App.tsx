import type { ReactElement } from "react";
import {
  Navigate,
  Route,
  Routes,
  useLocation,
  useNavigate,
} from "react-router-dom";

import { useAuth } from "./auth";
import { AdminPage } from "./pages/AdminPage";
import { AppDetailPage } from "./pages/AppDetailPage";
import { AppDocsPage } from "./pages/AppDocsPage";
import { ApiDocsPage } from "./pages/ApiDocsPage";
import { AppsPage } from "./pages/AppsPage";
import { AuthPage } from "./pages/AuthPage";
import { DashboardPage } from "./pages/DashboardPage";
import { InvitationPage } from "./pages/InvitationPage";
import { OnboardingPage } from "./pages/OnboardingPage";
import { PasswordPage } from "./pages/PasswordPage";
import { CouponPage } from "./pages/CouponPage";

export default function App() {
  const { account, loading } = useAuth();
  const location = useLocation();
  const navigate = useNavigate();

  if (loading) {
    return (
      <main className="auth-shell">
        <section className="auth-hero">
          <div>
            <div className="eyebrow">DevSMS Console</div>
            <h1>Loading your workspace...</h1>
            <p>
              Your account, apps, and wallet context are being restored now.
            </p>
          </div>
          <div className="hero-grid">
            {Array.from({ length: 3 }, (_, index) => (
              <article className="hero-card" key={index}>
                <div className="skeleton-line skeleton-line--short" />
                <div className="skeleton-line skeleton-line--metric" />
              </article>
            ))}
          </div>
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

  const authenticated = Boolean(account);
  const from =
    (location.state as { from?: string } | null)?.from || "/dashboard";
  const inviteToken = new URLSearchParams(location.search).get("invite");
  const inviteDestination = inviteToken ? `/invite/${inviteToken}` : null;

  return (
    <Routes>
      <Route
        path="/login"
        element={
          authenticated ? (
            <Navigate to={from} replace />
          ) : (
            <AuthPage
              mode="login"
              onSuccess={() => {
                navigate(inviteDestination ?? from, { replace: true });
              }}
            />
          )
        }
      />
      <Route
        path="/register"
        element={
          authenticated ? (
            <Navigate to="/dashboard" replace />
          ) : (
            <AuthPage
              mode="register"
              onSuccess={() => {
                navigate(inviteDestination ?? "/getting-started", { replace: true });
              }}
            />
          )
        }
      />
      <Route
        path="/forgot-password"
        element={
          authenticated ? (
            <Navigate to="/dashboard" replace />
          ) : (
            <PasswordPage mode="forgot" />
          )
        }
      />
      <Route
        path="/reset-password"
        element={
          authenticated ? (
            <Navigate to="/dashboard" replace />
          ) : (
            <PasswordPage mode="reset" />
          )
        }
      />
      <Route path="/invite/:token" element={<InvitationPage />} />
      <Route path="/coupon/:token" element={<CouponPage />} />
      <Route
        path="/dashboard"
        element={
          <ProtectedRoute>
            <DashboardPage />
          </ProtectedRoute>
        }
      />
      <Route
        path="/getting-started"
        element={
          <ProtectedRoute>
            <OnboardingPage />
          </ProtectedRoute>
        }
      />
      <Route
        path="/apps"
        element={
          <ProtectedRoute>
            <AppsPage />
          </ProtectedRoute>
        }
      />
      <Route
        path="/apps/:appId"
        element={
          <ProtectedRoute>
            <AppDetailPage />
          </ProtectedRoute>
        }
      />
      <Route
        path="/apps/:appId/docs"
        element={
          <ProtectedRoute>
            <AppDocsPage />
          </ProtectedRoute>
        }
      />
      <Route
        path="/api-docs"
        element={
          <ProtectedRoute>
            <ApiDocsPage />
          </ProtectedRoute>
        }
      />
      <Route
        path="/admin"
        element={
          <ProtectedRoute requireAdmin>
            <AdminPage />
          </ProtectedRoute>
        }
      />
      <Route
        path="*"
        element={
          <Navigate to={authenticated ? "/dashboard" : "/login"} replace />
        }
      />
    </Routes>
  );
}

function ProtectedRoute({
  children,
  requireAdmin = false,
}: {
  children: ReactElement;
  requireAdmin?: boolean;
}) {
  const { account } = useAuth();
  const location = useLocation();
  if (!account) {
    return <Navigate to="/login" replace state={{ from: location.pathname }} />;
  }
  if (requireAdmin && !account.is_admin) {
    return <Navigate to="/dashboard" replace />;
  }
  return children;
}
