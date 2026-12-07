import { useAuth } from "../auth";
import { AdminConsole } from "../components/AdminConsole";
import { ConsoleNavigation } from "../components/ConsoleNavigation";

export function AdminPage() {
  const { account, token, logout } = useAuth();

  if (!account || !account.is_admin || !token) {
    return null;
  }

  return (
    <main className="app-shell">
      <header className="topbar">
        <div>
          <div className="eyebrow">DevSMS Admin</div>
          <h1>Platform operations and account outreach.</h1>
          <ConsoleNavigation current="admin" />
        </div>
        <div className="topbar-actions">
          <div className="status-chip">Admin operator</div>
          <button className="ghost-button" onClick={logout}>
            Sign out
          </button>
        </div>
      </header>

      <AdminConsole token={token} />
    </main>
  );
}
