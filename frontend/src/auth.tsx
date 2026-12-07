import {
  createContext,
  useContext,
  useEffect,
  useMemo,
  useState,
  type PropsWithChildren
} from "react";

import { apiRequest } from "./lib/api";
import type { Account, AuthResponse, RegistrationStartResponse } from "./types";

type AuthContextValue = {
  token: string | null;
  account: Account | null;
  loading: boolean;
  login: (email: string, password: string) => Promise<void>;
  startRegistration: (payload: { email: string; password: string; fullName: string }) => Promise<RegistrationStartResponse>;
  verifyRegistration: (email: string, otp: string) => Promise<void>;
  logout: () => void;
  refreshMe: () => Promise<void>;
};

const AuthContext = createContext<AuthContextValue | null>(null);

const TOKEN_KEY = "devsms.token";
const ACCOUNT_KEY = "devsms.account";

export function AuthProvider({ children }: PropsWithChildren) {
  const [token, setToken] = useState<string | null>(() => localStorage.getItem(TOKEN_KEY));
  const [account, setAccount] = useState<Account | null>(() => {
    const raw = localStorage.getItem(ACCOUNT_KEY);
    return raw ? (JSON.parse(raw) as Account) : null;
  });
  const [loading, setLoading] = useState<boolean>(Boolean(token));

  useEffect(() => {
    if (!token) {
      setLoading(false);
      return;
    }
    void refreshMe();
  }, [token]);

  async function refreshMe() {
    if (!token) {
      setLoading(false);
      return;
    }
    setLoading(true);
    try {
      const me = await apiRequest<Account>("/v1/me", { token });
      persistAuth(token, me);
      setAccount(me);
    } catch {
      clearAuth();
    } finally {
      setLoading(false);
    }
  }

  async function login(email: string, password: string) {
    const response = await apiRequest<AuthResponse>("/v1/auth/login", {
      method: "POST",
      body: { email, password }
    });
    persistAuth(response.token, response.account);
    setToken(response.token);
    setAccount(response.account);
  }

  async function startRegistration(payload: { email: string; password: string; fullName: string }) {
    return apiRequest<RegistrationStartResponse>("/v1/auth/register", {
      method: "POST",
      body: {
        email: payload.email,
        password: payload.password,
        full_name: payload.fullName
      }
    });
  }

  async function verifyRegistration(email: string, otp: string) {
    const response = await apiRequest<AuthResponse>("/v1/auth/register/verify", {
      method: "POST",
      body: { email, otp }
    });
    persistAuth(response.token, response.account);
    setToken(response.token);
    setAccount(response.account);
  }

  function logout() {
    clearAuth();
  }

  function clearAuth() {
    localStorage.removeItem(TOKEN_KEY);
    localStorage.removeItem(ACCOUNT_KEY);
    setToken(null);
    setAccount(null);
    setLoading(false);
  }

  const value = useMemo<AuthContextValue>(
    () => ({
      token,
      account,
      loading,
      login,
      startRegistration,
      verifyRegistration,
      logout,
      refreshMe
    }),
    [token, account, loading]
  );

  return <AuthContext.Provider value={value}>{children}</AuthContext.Provider>;
}

function persistAuth(nextToken: string, nextAccount: Account) {
  localStorage.setItem(TOKEN_KEY, nextToken);
  localStorage.setItem(ACCOUNT_KEY, JSON.stringify(nextAccount));
}

export function useAuth() {
  const context = useContext(AuthContext);
  if (!context) {
    throw new Error("useAuth must be used within AuthProvider");
  }
  return context;
}
