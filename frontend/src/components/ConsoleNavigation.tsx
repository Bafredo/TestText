import { Link } from "react-router-dom";

import { useAuth } from "../auth";

type ConsoleNavigationProps = {
  current: "dashboard" | "apps" | "api-docs" | "admin";
};

type AppWorkspaceTabsProps = {
  appId: string;
  current: "workspace" | "docs";
};

export function ConsoleNavigation({ current }: ConsoleNavigationProps) {
  const { account } = useAuth();

  return (
    <nav className="tab-strip" aria-label="Console sections">
      <Link className={current === "dashboard" ? "tab-link tab-link--active" : "tab-link"} to="/dashboard">
        Dashboard
      </Link>
      <Link className={current === "apps" ? "tab-link tab-link--active" : "tab-link"} to="/apps">
        Apps
      </Link>
      <Link className={current === "api-docs" ? "tab-link tab-link--active" : "tab-link"} to="/api-docs">
        API Docs
      </Link>
      {account?.is_admin ? (
        <Link className={current === "admin" ? "tab-link tab-link--active" : "tab-link"} to="/admin">
          Admin
        </Link>
      ) : null}
    </nav>
  );
}

export function AppWorkspaceTabs({ appId, current }: AppWorkspaceTabsProps) {
  return (
    <nav className="tab-strip tab-strip--subtle" aria-label="App sections">
      <Link className={current === "workspace" ? "tab-link tab-link--active" : "tab-link"} to={`/apps/${appId}`}>
        Workspace
      </Link>
      <Link className={current === "docs" ? "tab-link tab-link--active" : "tab-link"} to={`/apps/${appId}/docs`}>
        Docs
      </Link>
    </nav>
  );
}
