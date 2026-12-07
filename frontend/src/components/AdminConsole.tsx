import { useEffect, useState, type FormEvent } from "react";

import { apiRequest } from "../lib/api";
import { formatDate, formatKES } from "../lib/format";
import type {
  AdminAppRoutingSummary,
  AdminCoupon,
  AdminEmailComposer,
  AdminEmailDispatchSummary,
  AdminOverview,
  AdminUserDetail,
  AdminUserFilter,
  AdminUserSummary,
  CouponApplicationPreview,
  CouponApplicationResult,
  CouponAudienceCriterion,
  CouponAudienceField,
  CouponAudienceFieldOption,
  CouponAudienceOptionsResponse,
  DeviceAdminSummary,
  MessageTraceSummary,
  SupportIssueCreateRequest,
  SupportIssueFilter,
  SupportIssueSummary,
  SupportIssueUpdateRequest,
} from "../types";
import { CopyButton } from "./CopyButton";
import {
  AdminEmailComposerForm,
  createEmptyAdminEmailComposer,
} from "./AdminEmailComposer";
import { CouponQRCode } from "./CouponQRCode";
import { MessageTrafficWorkspace } from "./MessageTrafficWorkspace";

type AdminConsoleProps = {
  token: string;
};

type AdminTab =
  | "overview"
  | "users"
  | "tracking"
  | "support"
  | "broadcast"
  | "coupons"
  | "devices";

type AdminTrackingScope = "platform" | "selected_user";

type DeviceFormState = {
  phone_number: string;
  carrier: string;
};

type AppRoutingFormState = {
  pinned_device_id: string;
};

const DEFAULT_USER_FILTER: AdminUserFilter = {
  search: "",
  role: "any",
  verification: "any",
  has_apps: "any",
  coupon_state: "any",
  active_within_days: 0,
};

const DEFAULT_SUPPORT_FILTER: SupportIssueFilter = {
  status: "all",
  category: "all",
  priority: "all",
  search: "",
};

const ADMIN_TABS: Array<{ id: AdminTab; label: string }> = [
  { id: "overview", label: "Overview" },
  { id: "users", label: "Users" },
  { id: "tracking", label: "SMS Tracking" },
  { id: "support", label: "Support" },
  { id: "broadcast", label: "Broadcast" },
  { id: "coupons", label: "Coupons" },
  { id: "devices", label: "Devices" },
];

function buildFilterQuery(filter: AdminUserFilter) {
  const params = new URLSearchParams();
  const search = filter.search.trim();
  if (search) {
    params.set("search", search);
  }
  if (filter.role !== "any") {
    params.set("role", filter.role);
  }
  if (filter.verification !== "any") {
    params.set("verification", filter.verification);
  }
  if (filter.has_apps !== "any") {
    params.set("has_apps", filter.has_apps);
  }
  if (filter.coupon_state !== "any") {
    params.set("coupon_state", filter.coupon_state);
  }
  if (filter.active_within_days > 0) {
    params.set("active_within_days", String(filter.active_within_days));
  }
  return params.toString();
}

function buildSupportFilterQuery(filter: SupportIssueFilter) {
  const params = new URLSearchParams();
  const search = filter.search.trim();
  if (search) {
    params.set("search", search);
  }
  if (filter.status !== "all") {
    params.set("status", filter.status);
  }
  if (filter.category !== "all") {
    params.set("category", filter.category);
  }
  if (filter.priority !== "all") {
    params.set("priority", filter.priority);
  }
  return params.toString();
}

type AdminUserFilterFieldsProps = {
  value: AdminUserFilter;
  onChange: (next: AdminUserFilter) => void;
};

function AdminUserFilterFields({
  value,
  onChange,
}: AdminUserFilterFieldsProps) {
  function updateField<Key extends keyof AdminUserFilter>(
    key: Key,
    nextValue: AdminUserFilter[Key],
  ) {
    onChange({
      ...value,
      [key]: nextValue,
    });
  }

  return (
    <div className="form-grid">
      <label>
        Search
        <input
          onChange={(event) => updateField("search", event.target.value)}
          placeholder="Email or full name"
          value={value.search}
        />
      </label>
      <label>
        Role
        <select
          onChange={(event) => updateField("role", event.target.value)}
          value={value.role}
        >
          <option value="any">Any role</option>
          <option value="admin">Admins only</option>
          <option value="user">Non-admin users</option>
        </select>
      </label>
      <label>
        Verification
        <select
          onChange={(event) => updateField("verification", event.target.value)}
          value={value.verification}
        >
          <option value="any">Any verification state</option>
          <option value="verified">Verified only</option>
          <option value="unverified">Unverified only</option>
        </select>
      </label>
      <label>
        Has apps
        <select
          onChange={(event) => updateField("has_apps", event.target.value)}
          value={value.has_apps}
        >
          <option value="any">Any app membership</option>
          <option value="yes">Has apps</option>
          <option value="no">No apps</option>
        </select>
      </label>
      <label>
        Coupon state
        <select
          onChange={(event) => updateField("coupon_state", event.target.value)}
          value={value.coupon_state}
        >
          <option value="any">Any coupon state</option>
          <option value="redeemed">Redeemed a coupon</option>
          <option value="none">No coupon redemption</option>
        </select>
      </label>
      <label>
        Active within days
        <input
          inputMode="numeric"
          onChange={(event) =>
            updateField(
              "active_within_days",
              Number.parseInt(event.target.value || "0", 10) || 0,
            )
          }
          placeholder="0"
          value={value.active_within_days || ""}
        />
      </label>
    </div>
  );
}

type SupportIssueFilterFieldsProps = {
  value: SupportIssueFilter;
  onChange: (next: SupportIssueFilter) => void;
};

function SupportIssueFilterFields({
  value,
  onChange,
}: SupportIssueFilterFieldsProps) {
  function updateField<Key extends keyof SupportIssueFilter>(
    key: Key,
    nextValue: SupportIssueFilter[Key],
  ) {
    onChange({
      ...value,
      [key]: nextValue,
    });
  }

  return (
    <div className="form-grid">
      <label>
        Search
        <input
          onChange={(event) => updateField("search", event.target.value)}
          placeholder="Summary, email, app, issue id"
          value={value.search}
        />
      </label>
      <label>
        Status
        <select
          onChange={(event) => updateField("status", event.target.value)}
          value={value.status}
        >
          <option value="all">All statuses</option>
          <option value="open">Open</option>
          <option value="investigating">Investigating</option>
          <option value="waiting_client">Waiting client</option>
          <option value="resolved">Resolved</option>
          <option value="closed">Closed</option>
        </select>
      </label>
      <label>
        Category
        <select
          onChange={(event) => updateField("category", event.target.value)}
          value={value.category}
        >
          <option value="all">All categories</option>
          <option value="delivery_failure">Delivery failure</option>
          <option value="latency">Latency</option>
          <option value="invalid_number">Invalid number</option>
          <option value="route_issue">Route issue</option>
          <option value="billing">Billing</option>
          <option value="compliance">Compliance</option>
          <option value="wallet">Wallet</option>
          <option value="api_integration">API integration</option>
          <option value="device">Device</option>
          <option value="onboarding">Onboarding</option>
          <option value="other">Other</option>
        </select>
      </label>
      <label>
        Priority
        <select
          onChange={(event) => updateField("priority", event.target.value)}
          value={value.priority}
        >
          <option value="all">All priorities</option>
          <option value="urgent">Urgent</option>
          <option value="high">High</option>
          <option value="medium">Medium</option>
          <option value="low">Low</option>
        </select>
      </label>
    </div>
  );
}

function statusLabel(user: AdminUserSummary) {
  const labels = [];
  labels.push(user.email_verified ? "Verified" : "Unverified");
  if (user.is_admin) {
    labels.push("Admin");
  }
  if (user.app_count > 0) {
    labels.push(`${user.app_count} app${user.app_count === 1 ? "" : "s"}`);
  }
  labels.push(`Health ${user.health_state}`);
  return labels.join(" / ");
}

const OPERATOR_LABELS: Record<string, string> = {
  contains: "contains",
  not_contains: "does not contain",
  equals: "is exactly",
  not_equals: "is not",
  starts_with: "starts with",
  ends_with: "ends with",
  is_empty: "is empty",
  is_not_empty: "is not empty",
  is_true: "is true",
  is_false: "is false",
  eq: "equals",
  neq: "does not equal",
  gt: "is greater than",
  gte: "is at least",
  lt: "is less than",
  lte: "is at most",
  between: "is between",
  within_days: "is within the last days",
  is_zero: "is zero",
  is_not_zero: "is not zero",
};

function createCouponCriterion(fields: CouponAudienceField[]): CouponAudienceCriterion {
  const field = fields[0];
  return {
    field: field?.key ?? "",
    operator: field?.operators[0] ?? "equals",
    value: "",
    secondary_value: "",
  };
}

function parseCouponAudienceEmails(raw: string) {
  return raw
    .split(/[\n,]+/)
    .map((value) => value.trim().toLowerCase())
    .filter(Boolean);
}

function findCouponAudienceField(
  fields: CouponAudienceField[],
  key: string,
) {
  return fields.find((field) => field.key === key);
}

function displayUserLabel(user: AdminUserSummary) {
  return user.full_name || user.email;
}

function displayCouponApplicator(item: {
  application_method?: string;
  applied_by_email?: string;
}) {
  if (item.application_method === "admin_apply") {
    return item.applied_by_email
      ? `Applied by ${item.applied_by_email}`
      : "Applied by admin";
  }
  return "Redeemed by user";
}

function buildDeviceFormState(device?: DeviceAdminSummary): DeviceFormState {
  return {
    phone_number:
      device?.configured_phone_number ??
      device?.phone_number ??
      device?.reported_phone_number ??
      "",
    carrier: device?.carrier ?? "",
  };
}

function buildAppRoutingFormState(
  item?: AdminAppRoutingSummary,
): AppRoutingFormState {
  return {
    pinned_device_id: item?.pinned_device_id ?? "",
  };
}

export function AdminConsole({ token }: AdminConsoleProps) {
  const [activeTab, setActiveTab] = useState<AdminTab>("overview");
  const [overview, setOverview] = useState<AdminOverview | null>(null);
  const [coupons, setCoupons] = useState<AdminCoupon[]>([]);
  const [loading, setLoading] = useState(true);
  const [loadError, setLoadError] = useState<string | null>(null);

  const [users, setUsers] = useState<AdminUserSummary[]>([]);
  const [allUsers, setAllUsers] = useState<AdminUserSummary[]>([]);
  const [usersLoading, setUsersLoading] = useState(true);
  const [usersError, setUsersError] = useState<string | null>(null);
  const [usersFilter, setUsersFilter] = useState<AdminUserFilter>({
    ...DEFAULT_USER_FILTER,
  });
  const [selectedUserID, setSelectedUserID] = useState<string | null>(null);
  const [selectedUser, setSelectedUser] = useState<AdminUserDetail | null>(null);
  const [selectedUserLoading, setSelectedUserLoading] = useState(false);
  const [selectedUserError, setSelectedUserError] = useState<string | null>(null);
  const [userEmailComposer, setUserEmailComposer] = useState<AdminEmailComposer>(
    createEmptyAdminEmailComposer(),
  );
  const [userEmailSending, setUserEmailSending] = useState(false);
  const [userEmailFlash, setUserEmailFlash] = useState<string | null>(null);
  const [userEmailError, setUserEmailError] = useState<string | null>(null);

  const [broadcastFilter, setBroadcastFilter] = useState<AdminUserFilter>({
    ...DEFAULT_USER_FILTER,
  });
  const [broadcastRecipients, setBroadcastRecipients] = useState<
    AdminUserSummary[]
  >([]);
  const [broadcastLoading, setBroadcastLoading] = useState(true);
  const [broadcastError, setBroadcastError] = useState<string | null>(null);
  const [broadcastComposer, setBroadcastComposer] =
    useState<AdminEmailComposer>(createEmptyAdminEmailComposer());
  const [broadcastSending, setBroadcastSending] = useState(false);
  const [broadcastFlash, setBroadcastFlash] = useState<string | null>(null);
  const [broadcastResult, setBroadcastResult] =
    useState<AdminEmailDispatchSummary | null>(null);

  const [supportIssues, setSupportIssues] = useState<SupportIssueSummary[]>([]);
  const [supportLoading, setSupportLoading] = useState(true);
  const [supportError, setSupportError] = useState<string | null>(null);
  const [supportFilter, setSupportFilter] = useState<SupportIssueFilter>({
    ...DEFAULT_SUPPORT_FILTER,
  });
  const [selectedSupportIssueID, setSelectedSupportIssueID] = useState<
    string | null
  >(null);
  const [supportCreateForm, setSupportCreateForm] =
    useState<SupportIssueCreateRequest>({
      category: "delivery_failure",
      priority: "medium",
      status: "open",
      assigned_team: "support",
      summary: "",
      description: "",
    });
  const [supportUpdateForm, setSupportUpdateForm] =
    useState<SupportIssueUpdateRequest>({
      category: "delivery_failure",
      priority: "medium",
      status: "open",
      assigned_team: "support",
      summary: "",
      description: "",
      root_cause: "",
      resolution_notes: "",
    });
  const [supportSaving, setSupportSaving] = useState(false);
  const [supportFlash, setSupportFlash] = useState<string | null>(null);

  const [selectedAdminMessageID, setSelectedAdminMessageID] = useState<
    string | null
  >(null);
  const [adminMessageTrace, setAdminMessageTrace] =
    useState<MessageTraceSummary | null>(null);
  const [adminMessageTraceLoading, setAdminMessageTraceLoading] =
    useState(false);
  const [adminMessageTraceError, setAdminMessageTraceError] = useState<
    string | null
  >(null);
  const [trackingScope, setTrackingScope] =
    useState<AdminTrackingScope>("platform");

  const [couponName, setCouponName] = useState("");
  const [couponHours, setCouponHours] = useState("24");
  const [couponAPIKeys, setCouponAPIKeys] = useState("1");
  const [couponSMS, setCouponSMS] = useState("50");
  const [selectedCouponID, setSelectedCouponID] = useState<string | null>(null);
  const [expandedCouponIDs, setExpandedCouponIDs] = useState<
    Record<string, boolean>
  >({});
  const [couponAudienceFields, setCouponAudienceFields] = useState<
    CouponAudienceField[]
  >([]);
  const [couponMatchModes, setCouponMatchModes] = useState<
    CouponAudienceFieldOption[]
  >([]);
  const [couponTargetAccountDraft, setCouponTargetAccountDraft] = useState("");
  const [couponTargetAccountIDs, setCouponTargetAccountIDs] = useState<
    string[]
  >([]);
  const [couponTargetEmails, setCouponTargetEmails] = useState("");
  const [couponAudienceMatchMode, setCouponAudienceMatchMode] =
    useState("all");
  const [couponAudienceCriteria, setCouponAudienceCriteria] = useState<
    CouponAudienceCriterion[]
  >([]);
  const [couponApplicationNote, setCouponApplicationNote] = useState("");
  const [couponPreviewLoading, setCouponPreviewLoading] = useState(false);
  const [couponPreview, setCouponPreview] =
    useState<CouponApplicationPreview | null>(null);
  const [couponApplying, setCouponApplying] = useState(false);
  const [couponApplyResult, setCouponApplyResult] =
    useState<CouponApplicationResult | null>(null);
  const [creatingCoupon, setCreatingCoupon] = useState(false);
  const [deactivatingCouponID, setDeactivatingCouponID] = useState<
    string | null
  >(null);
  const [banningCouponID, setBanningCouponID] = useState<string | null>(null);
  const [banEmails, setBanEmails] = useState<Record<string, string>>({});
  const [couponFlash, setCouponFlash] = useState<string | null>(null);
  const [couponError, setCouponError] = useState<string | null>(null);

  const [devices, setDevices] = useState<DeviceAdminSummary[]>([]);
  const [devicesLoading, setDevicesLoading] = useState(true);
  const [devicesError, setDevicesError] = useState<string | null>(null);
  const [deviceFlash, setDeviceFlash] = useState<string | null>(null);
  const [creatingDevice, setCreatingDevice] = useState(false);
  const [savingDeviceID, setSavingDeviceID] = useState<string | null>(null);
  const [newDeviceID, setNewDeviceID] = useState("");
  const [newDevicePhone, setNewDevicePhone] = useState("");
  const [newDeviceCarrier, setNewDeviceCarrier] = useState("");
  const [deviceForms, setDeviceForms] = useState<Record<string, DeviceFormState>>(
    {},
  );
  const [appRouting, setAppRouting] = useState<AdminAppRoutingSummary[]>([]);
  const [appRoutingLoading, setAppRoutingLoading] = useState(true);
  const [appRoutingForms, setAppRoutingForms] = useState<
    Record<string, AppRoutingFormState>
  >({});
  const [savingAppRoutingID, setSavingAppRoutingID] = useState<string | null>(
    null,
  );

  async function loadAdminSummary() {
    setLoadError(null);
    try {
      const [overviewResponse, couponsResponse] = await Promise.all([
        apiRequest<AdminOverview>("/v1/admin/overview", { token }),
        apiRequest<{ coupons: AdminCoupon[] }>("/v1/admin/coupons", { token }),
      ]);
      setOverview(overviewResponse);
      setCoupons(couponsResponse.coupons);
    } catch (err) {
      setLoadError(
        err instanceof Error ? err.message : "Unable to load admin console",
      );
    }
  }

  async function loadCouponAudienceOptions() {
    try {
      const response = await apiRequest<CouponAudienceOptionsResponse>(
        "/v1/admin/coupons/audience/options",
        { token },
      );
      setCouponAudienceFields(response.fields);
      setCouponMatchModes(response.match_modes);
      setCouponAudienceCriteria((current) =>
        current.length > 0 ? current : [],
      );
      setCouponAudienceMatchMode(response.match_modes[0]?.value ?? "all");
    } catch (err) {
      setCouponError(
        err instanceof Error
          ? err.message
          : "Unable to load coupon audience options",
      );
    }
  }

  async function loadUsers(nextFilter: AdminUserFilter) {
    setUsersLoading(true);
    setUsersError(null);
    try {
      const query = buildFilterQuery(nextFilter);
      const response = await apiRequest<{ users: AdminUserSummary[] }>(
        `/v1/admin/users${query ? `?${query}` : ""}`,
        { token },
      );
      setUsers(response.users);
      if (!query) {
        setAllUsers(response.users);
      }
      setSelectedUserID((current) => {
        if (current && response.users.some((user) => user.id === current)) {
          return current;
        }
        return response.users[0]?.id ?? null;
      });
    } catch (err) {
      setUsersError(
        err instanceof Error ? err.message : "Unable to load admin users",
      );
      setUsers([]);
      setSelectedUserID(null);
    } finally {
      setUsersLoading(false);
    }
  }

  async function loadBroadcastRecipients(nextFilter: AdminUserFilter) {
    setBroadcastLoading(true);
    setBroadcastError(null);
    try {
      const query = buildFilterQuery(nextFilter);
      const response = await apiRequest<{ users: AdminUserSummary[] }>(
        `/v1/admin/users${query ? `?${query}` : ""}`,
        { token },
      );
      setBroadcastRecipients(response.users);
    } catch (err) {
      setBroadcastError(
        err instanceof Error
          ? err.message
          : "Unable to preview broadcast recipients",
      );
      setBroadcastRecipients([]);
    } finally {
      setBroadcastLoading(false);
    }
  }

  async function loadSupportIssues(nextFilter: SupportIssueFilter) {
    setSupportLoading(true);
    setSupportError(null);
    try {
      const query = buildSupportFilterQuery(nextFilter);
      const response = await apiRequest<{ issues: SupportIssueSummary[] }>(
        `/v1/admin/support/issues${query ? `?${query}` : ""}`,
        { token },
      );
      setSupportIssues(response.issues);
      setSelectedSupportIssueID((current) => {
        if (current && response.issues.some((issue) => issue.id === current)) {
          return current;
        }
        return response.issues[0]?.id ?? null;
      });
    } catch (err) {
      setSupportError(
        err instanceof Error ? err.message : "Unable to load support issues",
      );
      setSupportIssues([]);
      setSelectedSupportIssueID(null);
    } finally {
      setSupportLoading(false);
    }
  }

  async function loadDevices() {
    setDevicesLoading(true);
    setDevicesError(null);
    try {
      const response = await apiRequest<{ devices: DeviceAdminSummary[] }>(
        "/v1/admin/devices",
        { token },
      );
      setDevices(response.devices);
    } catch (err) {
      setDevicesError(
        err instanceof Error ? err.message : "Unable to load devices",
      );
      setDevices([]);
    } finally {
      setDevicesLoading(false);
    }
  }

  async function loadAdminAppRouting() {
    setAppRoutingLoading(true);
    setDevicesError(null);
    try {
      const response = await apiRequest<{ apps: AdminAppRoutingSummary[] }>(
        "/v1/admin/apps/routing",
        { token },
      );
      setAppRouting(response.apps);
    } catch (err) {
      setDevicesError(
        err instanceof Error ? err.message : "Unable to load app routing",
      );
      setAppRouting([]);
    } finally {
      setAppRoutingLoading(false);
    }
  }

  async function handleApplySupportFilters(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    await loadSupportIssues(supportFilter);
  }

  async function handleResetSupportFilters() {
    setSupportFilter({ ...DEFAULT_SUPPORT_FILTER });
    await loadSupportIssues(DEFAULT_SUPPORT_FILTER);
  }

  async function handleCreateSupportIssue(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setSupportSaving(true);
    setSupportFlash(null);
    setSupportError(null);
    try {
      await apiRequest<SupportIssueSummary>("/v1/admin/support/issues", {
        method: "POST",
        token,
        body: {
          ...supportCreateForm,
          account_id: supportCreateForm.account_id?.trim() || undefined,
          app_id: supportCreateForm.app_id?.trim() || undefined,
          message_id: supportCreateForm.message_id?.trim() || undefined,
          summary: supportCreateForm.summary.trim(),
          description: supportCreateForm.description.trim(),
        },
      });
      setSupportFlash("Support issue created.");
      setSupportCreateForm({
        category: "delivery_failure",
        priority: "medium",
        status: "open",
        assigned_team: "support",
        summary: "",
        description: "",
      });
      await loadSupportIssues(supportFilter);
      await loadAdminSummary();
      await loadUsers(usersFilter);
    } catch (err) {
      setSupportError(
        err instanceof Error ? err.message : "Unable to create support issue",
      );
    } finally {
      setSupportSaving(false);
    }
  }

  async function handleUpdateSupportIssue(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (!selectedSupportIssueID) {
      return;
    }
    setSupportSaving(true);
    setSupportFlash(null);
    setSupportError(null);
    try {
      await apiRequest<SupportIssueSummary>(
        `/v1/admin/support/issues/${selectedSupportIssueID}`,
        {
          method: "PATCH",
          token,
          body: {
            ...supportUpdateForm,
            summary: supportUpdateForm.summary.trim(),
            description: supportUpdateForm.description.trim(),
            root_cause: supportUpdateForm.root_cause?.trim() || undefined,
            resolution_notes:
              supportUpdateForm.resolution_notes?.trim() || undefined,
          },
        },
      );
      setSupportFlash("Support issue updated.");
      await loadSupportIssues(supportFilter);
      await loadAdminSummary();
      await loadUsers(usersFilter);
    } catch (err) {
      setSupportError(
        err instanceof Error ? err.message : "Unable to update support issue",
      );
    } finally {
      setSupportSaving(false);
    }
  }

  useEffect(() => {
    async function initializeAdminConsole() {
      setLoading(true);
      await Promise.all([
        loadAdminSummary(),
        loadUsers(DEFAULT_USER_FILTER),
        loadBroadcastRecipients(DEFAULT_USER_FILTER),
        loadSupportIssues(DEFAULT_SUPPORT_FILTER),
        loadCouponAudienceOptions(),
        loadDevices(),
        loadAdminAppRouting(),
      ]);
      setLoading(false);
    }

    void initializeAdminConsole();
  }, [token]);

  useEffect(() => {
    const selectedIssue =
      supportIssues.find((issue) => issue.id === selectedSupportIssueID) ?? null;
    if (!selectedIssue) {
      return;
    }
    setSupportUpdateForm({
      category: selectedIssue.category,
      priority: selectedIssue.priority,
      status: selectedIssue.status,
      assigned_team: selectedIssue.assigned_team,
      summary: selectedIssue.summary,
      description: selectedIssue.description,
      root_cause: selectedIssue.root_cause ?? "",
      resolution_notes: selectedIssue.resolution_notes ?? "",
    });
  }, [selectedSupportIssueID, supportIssues]);

  useEffect(() => {
    if (!selectedAdminMessageID) {
      setAdminMessageTrace(null);
      setAdminMessageTraceError(null);
      return;
    }

    let cancelled = false;

    async function loadSelectedMessageTrace() {
      setAdminMessageTraceLoading(true);
      setAdminMessageTraceError(null);
      try {
        const response = await apiRequest<MessageTraceSummary>(
          `/v1/admin/messages/${selectedAdminMessageID}`,
          { token },
        );
        if (!cancelled) {
          setAdminMessageTrace(response);
        }
      } catch (err) {
        if (!cancelled) {
          setAdminMessageTraceError(
            err instanceof Error
              ? err.message
              : "Unable to load admin message trace",
          );
          setAdminMessageTrace(null);
        }
      } finally {
        if (!cancelled) {
          setAdminMessageTraceLoading(false);
        }
      }
    }

    void loadSelectedMessageTrace();

    return () => {
      cancelled = true;
    };
  }, [selectedAdminMessageID, token]);

  useEffect(() => {
    setSelectedAdminMessageID(null);
  }, [trackingScope, selectedUserID]);

  useEffect(() => {
    if (trackingScope === "selected_user" && !selectedUser) {
      setTrackingScope("platform");
    }
  }, [selectedUser, trackingScope]);

  async function loadSelectedUserDetail(accountID: string | null) {
    if (!accountID) {
      setSelectedUser(null);
      setSelectedUserError(null);
      return;
    }
    setSelectedUserLoading(true);
    setSelectedUserError(null);
    try {
      const response = await apiRequest<AdminUserDetail>(
        `/v1/admin/users/${accountID}`,
        { token },
      );
      setSelectedUser(response);
    } catch (err) {
      setSelectedUserError(
        err instanceof Error ? err.message : "Unable to load account activity",
      );
      setSelectedUser(null);
    } finally {
      setSelectedUserLoading(false);
    }
  }

  useEffect(() => {
    setUserEmailComposer(createEmptyAdminEmailComposer());
    setUserEmailFlash(null);
    setUserEmailError(null);
    void loadSelectedUserDetail(selectedUserID);
  }, [selectedUserID, token]);

  useEffect(() => {
    if (coupons.length === 0) {
      setSelectedCouponID(null);
      return;
    }
    setSelectedCouponID((current) =>
      current && coupons.some((item) => item.coupon.id === current)
        ? current
        : coupons[0]?.coupon.id ?? null,
    );
    setExpandedCouponIDs((current) => {
      if (Object.keys(current).length > 0) {
        return current;
      }
      return coupons[0] ? { [coupons[0].coupon.id]: true } : {};
    });
  }, [coupons]);

  useEffect(() => {
    setCouponPreview(null);
    setCouponApplyResult(null);
  }, [selectedCouponID]);

  useEffect(() => {
    setDeviceForms(
      Object.fromEntries(
        devices.map((device) => [device.id, buildDeviceFormState(device)]),
      ),
    );
  }, [devices]);

  useEffect(() => {
    setAppRoutingForms(
      Object.fromEntries(
        appRouting.map((item) => [item.app_id, buildAppRoutingFormState(item)]),
      ),
    );
  }, [appRouting]);

  async function handleApplyUserFilters(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    await loadUsers(usersFilter);
  }

  async function handleResetUserFilters() {
    const next = { ...DEFAULT_USER_FILTER };
    setUsersFilter(next);
    await loadUsers(next);
  }

  async function handleCreateDevice(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (!newDeviceID.trim()) {
      setDeviceFlash("Device ID is required before adding a node record.");
      return;
    }

    setCreatingDevice(true);
    setDeviceFlash(null);
    setDevicesError(null);
    try {
      await apiRequest<{ device: DeviceAdminSummary }>("/v1/admin/devices", {
        method: "POST",
        token,
        body: {
          id: newDeviceID,
          phone_number: newDevicePhone,
          carrier: newDeviceCarrier,
        },
      });
      setNewDeviceID("");
      setNewDevicePhone("");
      setNewDeviceCarrier("");
      setDeviceFlash(`Device ${newDeviceID.trim()} saved.`);
      await Promise.all([loadDevices(), loadAdminSummary(), loadAdminAppRouting()]);
    } catch (err) {
      setDevicesError(
        err instanceof Error ? err.message : "Unable to save device",
      );
    } finally {
      setCreatingDevice(false);
    }
  }

  async function handleSaveDevice(deviceID: string) {
    const form = deviceForms[deviceID] ?? buildDeviceFormState();
    setSavingDeviceID(deviceID);
    setDeviceFlash(null);
    setDevicesError(null);
    try {
      await apiRequest<{ device: DeviceAdminSummary }>(
        `/v1/admin/devices/${deviceID}`,
        {
          method: "PATCH",
          token,
          body: {
            phone_number: form.phone_number,
            carrier: form.carrier,
          },
        },
      );
      setDeviceFlash(`Device ${deviceID} updated.`);
      await Promise.all([loadDevices(), loadAdminSummary(), loadAdminAppRouting()]);
    } catch (err) {
      setDevicesError(
        err instanceof Error ? err.message : "Unable to update device",
      );
    } finally {
      setSavingDeviceID(null);
    }
  }

  async function handleSaveAppRouting(appID: string) {
    const form = appRoutingForms[appID] ?? buildAppRoutingFormState();
    setSavingAppRoutingID(appID);
    setDeviceFlash(null);
    setDevicesError(null);
    try {
      await apiRequest<{ app_routing: AdminAppRoutingSummary }>(
        `/v1/admin/apps/${appID}/device-pin`,
        {
          method: "PUT",
          token,
          body: {
            device_id: form.pinned_device_id,
          },
        },
      );
      setDeviceFlash(
        form.pinned_device_id
          ? `Pinned app ${appID} to ${form.pinned_device_id}.`
          : `Cleared node pinning for app ${appID}.`,
      );
      await Promise.all([loadAdminAppRouting(), loadAdminSummary()]);
    } catch (err) {
      setDevicesError(
        err instanceof Error ? err.message : "Unable to update app routing",
      );
    } finally {
      setSavingAppRoutingID(null);
    }
  }

  async function handlePreviewBroadcast(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setBroadcastFlash(null);
    setBroadcastResult(null);
    await loadBroadcastRecipients(broadcastFilter);
  }

  async function handleResetBroadcastFilters() {
    const next = { ...DEFAULT_USER_FILTER };
    setBroadcastFilter(next);
    setBroadcastFlash(null);
    setBroadcastResult(null);
    await loadBroadcastRecipients(next);
  }

  async function handleSendUserEmail(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (!selectedUserID || !selectedUser) {
      return;
    }
    setUserEmailSending(true);
    setUserEmailFlash(null);
    setUserEmailError(null);
    try {
      const response = await apiRequest<{ delivery?: string; email: string }>(
        `/v1/admin/users/${selectedUserID}/email`,
        {
          method: "POST",
          token,
          body: {
            message: userEmailComposer,
          },
        },
      );
      setUserEmailFlash(
        `Email sent to ${response.email}${response.delivery ? ` via ${response.delivery}` : ""}.`,
      );
    } catch (err) {
      setUserEmailError(
        err instanceof Error ? err.message : "Unable to send account email",
      );
    } finally {
      setUserEmailSending(false);
    }
  }

  async function handleBroadcastEmail(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setBroadcastSending(true);
    setBroadcastFlash(null);
    setBroadcastError(null);
    setBroadcastResult(null);
    try {
      const response = await apiRequest<AdminEmailDispatchSummary>(
        "/v1/admin/emails/broadcast",
        {
          method: "POST",
          token,
          body: {
            filter: broadcastFilter,
            message: broadcastComposer,
          },
        },
      );
      setBroadcastResult(response);
      setBroadcastFlash(
        `Broadcast complete. ${response.delivered_count} of ${response.attempted_count} emails were delivered.`,
      );
      await loadBroadcastRecipients(broadcastFilter);
    } catch (err) {
      setBroadcastError(
        err instanceof Error ? err.message : "Unable to send broadcast email",
      );
    } finally {
      setBroadcastSending(false);
    }
  }

  async function handleCreateCoupon(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setCreatingCoupon(true);
    setCouponFlash(null);
    setCouponError(null);
    try {
      const response = await apiRequest<{ coupon: AdminCoupon["coupon"] }>(
        "/v1/admin/coupons",
        {
          method: "POST",
          token,
          body: {
            name: couponName,
            max_active_hours: Number(couponHours),
            api_key_allowance: Number(couponAPIKeys),
            sms_allowance: Number(couponSMS),
          },
        },
      );
      setCouponName("");
      setCouponHours("24");
      setCouponAPIKeys("1");
      setCouponSMS("50");
      setSelectedCouponID(response.coupon.id);
      setExpandedCouponIDs((current) => ({
        ...current,
        [response.coupon.id]: true,
      }));
      setCouponFlash(`Coupon ${response.coupon.code} created and ready to share.`);
      await loadAdminSummary();
    } catch (err) {
      setCouponError(
        err instanceof Error ? err.message : "Unable to create coupon",
      );
    } finally {
      setCreatingCoupon(false);
    }
  }

  async function handleDeactivateCoupon(couponID: string) {
    setDeactivatingCouponID(couponID);
    setCouponFlash(null);
    setCouponError(null);
    try {
      await apiRequest(`/v1/admin/coupons/${couponID}/deactivate`, {
        method: "POST",
        token,
      });
      setCouponFlash("Coupon deactivated.");
      await loadAdminSummary();
    } catch (err) {
      setCouponError(
        err instanceof Error ? err.message : "Unable to deactivate coupon",
      );
    } finally {
      setDeactivatingCouponID(null);
    }
  }

  async function handleBanCouponUser(
    event: FormEvent<HTMLFormElement>,
    couponID: string,
  ) {
    event.preventDefault();
    setBanningCouponID(couponID);
    setCouponFlash(null);
    setCouponError(null);
    try {
      await apiRequest(`/v1/admin/coupons/${couponID}/ban`, {
        method: "POST",
        token,
        body: { email: banEmails[couponID] ?? "" },
      });
      setBanEmails((current) => ({ ...current, [couponID]: "" }));
      setCouponFlash("User banned from coupon access.");
      await loadAdminSummary();
    } catch (err) {
      setCouponError(
        err instanceof Error ? err.message : "Unable to ban coupon access",
      );
    } finally {
      setBanningCouponID(null);
    }
  }

  function toggleCouponExpansion(couponID: string) {
    setExpandedCouponIDs((current) => ({
      ...current,
      [couponID]: !current[couponID],
    }));
  }

  function addCouponAudienceCriterion() {
    if (couponAudienceFields.length === 0) {
      return;
    }
    setCouponAudienceCriteria((current) => [
      ...current,
      createCouponCriterion(couponAudienceFields),
    ]);
    setCouponPreview(null);
    setCouponApplyResult(null);
  }

  function updateCouponAudienceCriterion(
    index: number,
    patch: Partial<CouponAudienceCriterion>,
  ) {
    setCouponAudienceCriteria((current) =>
      current.map((criterion, criterionIndex) =>
        criterionIndex === index
          ? {
              ...criterion,
              ...patch,
            }
          : criterion,
      ),
    );
    setCouponPreview(null);
    setCouponApplyResult(null);
  }

  function handleCouponCriterionFieldChange(index: number, fieldKey: string) {
    const field = findCouponAudienceField(couponAudienceFields, fieldKey);
    updateCouponAudienceCriterion(index, {
      field: fieldKey,
      operator: field?.operators[0] ?? "equals",
      value: "",
      secondary_value: "",
    });
  }

  function removeCouponAudienceCriterion(index: number) {
    setCouponAudienceCriteria((current) =>
      current.filter((_, criterionIndex) => criterionIndex !== index),
    );
    setCouponPreview(null);
    setCouponApplyResult(null);
  }

  function addCouponTargetAccount() {
    if (!couponTargetAccountDraft) {
      return;
    }
    setCouponTargetAccountIDs((current) =>
      current.includes(couponTargetAccountDraft)
        ? current
        : [...current, couponTargetAccountDraft],
    );
    setCouponTargetAccountDraft("");
    setCouponPreview(null);
    setCouponApplyResult(null);
  }

  function removeCouponTargetAccount(accountID: string) {
    setCouponTargetAccountIDs((current) =>
      current.filter((item) => item !== accountID),
    );
    setCouponPreview(null);
    setCouponApplyResult(null);
  }

  function buildCouponApplicationPayload() {
    return {
      match_mode: couponAudienceMatchMode,
      account_ids: couponTargetAccountIDs,
      emails: parseCouponAudienceEmails(couponTargetEmails),
      criteria: couponAudienceCriteria
        .filter((criterion) => criterion.field && criterion.operator)
        .map((criterion) => ({
          field: criterion.field,
          operator: criterion.operator,
          value: criterion.value?.trim() ?? "",
          secondary_value: criterion.secondary_value?.trim() ?? "",
          values: criterion.values ?? [],
        })),
    };
  }

  async function handlePreviewCouponApplication() {
    if (!selectedCouponID) {
      setCouponError("Choose a coupon to preview its audience.");
      return;
    }
    setCouponPreviewLoading(true);
    setCouponFlash(null);
    setCouponError(null);
    setCouponApplyResult(null);
    try {
      const response = await apiRequest<CouponApplicationPreview>(
        `/v1/admin/coupons/${selectedCouponID}/apply/preview`,
        {
          method: "POST",
          token,
          body: {
            ...buildCouponApplicationPayload(),
            limit: 10,
          },
        },
      );
      setCouponPreview(response);
      setCouponFlash(
        `Audience preview ready for ${response.coupon.name}. ${response.eligible_count} accounts can receive it now.`,
      );
    } catch (err) {
      setCouponError(
        err instanceof Error
          ? err.message
          : "Unable to preview coupon application audience",
      );
      setCouponPreview(null);
    } finally {
      setCouponPreviewLoading(false);
    }
  }

  async function handleApplyCouponAudience() {
    if (!selectedCouponID) {
      setCouponError("Choose a coupon before applying it to accounts.");
      return;
    }
    setCouponApplying(true);
    setCouponFlash(null);
    setCouponError(null);
    try {
      const response = await apiRequest<CouponApplicationResult>(
        `/v1/admin/coupons/${selectedCouponID}/apply`,
        {
          method: "POST",
          token,
          body: {
            ...buildCouponApplicationPayload(),
            note: couponApplicationNote.trim(),
          },
        },
      );
      setCouponApplyResult(response);
      setCouponPreview(null);
      setCouponFlash(
        `${response.applied_count} account${response.applied_count === 1 ? "" : "s"} received ${response.coupon.name}. ${response.delivered_count} email notification${response.delivered_count === 1 ? "" : "s"} went out.`,
      );
      await Promise.all([
        loadAdminSummary(),
        loadUsers(usersFilter),
        selectedUserID ? loadSelectedUserDetail(selectedUserID) : Promise.resolve(),
      ]);
    } catch (err) {
      setCouponError(
        err instanceof Error ? err.message : "Unable to apply coupon audience",
      );
      setCouponApplyResult(null);
    } finally {
      setCouponApplying(false);
    }
  }

  const selectedSupportIssue =
    supportIssues.find((issue) => issue.id === selectedSupportIssueID) ?? null;
  const recentJoinUsers = [...(allUsers.length > 0 ? allUsers : users)]
    .sort(
      (left, right) =>
        new Date(right.created_at).getTime() - new Date(left.created_at).getTime(),
    )
    .slice(0, 6);
  const trackingMessages =
    trackingScope === "selected_user" && selectedUser
      ? selectedUser.recent_messages
      : overview?.recent_messages ?? [];
  const selectedCoupon =
    coupons.find((item) => item.coupon.id === selectedCouponID) ?? null;
  const couponTargetAccounts = allUsers.filter((user) =>
    couponTargetAccountIDs.includes(user.id),
  );

  function openTrackingTab(nextScope: AdminTrackingScope) {
    setTrackingScope(nextScope);
    setSelectedAdminMessageID(null);
    setActiveTab("tracking");
  }

  return (
    <article className="panel panel--wide admin-console">
      <div className="panel-header">
        <div>
          <span className="eyebrow">Admin command center</span>
          <h3>Operate users, broadcasts, coupons, and platform activity</h3>
        </div>
      </div>

      <nav className="tab-strip tab-strip--subtle" aria-label="Admin sections">
        {ADMIN_TABS.map((tab) => (
          <button
            className={
              activeTab === tab.id ? "tab-link tab-link--active" : "tab-link"
            }
            key={tab.id}
            onClick={() => setActiveTab(tab.id)}
            type="button"
          >
            {tab.label}
          </button>
        ))}
      </nav>

      {loading && !overview ? (
        <div className="loading-stack">
          <div className="skeleton-line skeleton-line--medium" />
          <div className="skeleton-line" />
          <div className="skeleton-card" />
        </div>
      ) : loadError && !overview ? (
        <div className="callout error">{loadError}</div>
      ) : null}

      {loadError && overview ? <div className="callout error">{loadError}</div> : null}

      {activeTab === "overview" && overview ? (
        <div className="admin-section-stack">
          <section className="inline-panel admin-overview-hero">
            <div className="panel-header">
              <div>
                <span className="eyebrow">Platform pulse</span>
                <h3>Focus on health, revenue, and recent movement</h3>
              </div>
            </div>
            <div className="metric-grid metric-grid--compact">
              <div className="metric-card">
                <span>Clients</span>
                <strong>
                  {overview.totals.clients ?? overview.totals.accounts ?? 0}
                </strong>
              </div>
              <div className="metric-card">
                <span>Total platform profit</span>
                <strong>
                  {formatKES(overview.revenue.total_platform_profit_kes ?? 0)}
                </strong>
              </div>
              <div className="metric-card">
                <span>Delivery success</span>
                <strong>
                  {(overview.operational_kpis.delivery_success_rate ?? 0).toFixed(
                    1,
                  )}
                  %
                </strong>
              </div>
              <div className="metric-card">
                <span>Open issues</span>
                <strong>{overview.totals.open_support_issues ?? 0}</strong>
              </div>
            </div>
          </section>

          <div className="admin-console-grid admin-console-grid--wide">
            <article className="inline-panel">
              <div className="panel-header">
                <div>
                  <span className="eyebrow">Revenue</span>
                  <h3>Commercial picture</h3>
                </div>
              </div>
              <div className="metric-grid metric-grid--compact">
                <div className="metric-card">
                  <span>SMS profit</span>
                  <strong>{formatKES(overview.revenue.sms_profit_kes ?? 0)}</strong>
                </div>
                <div className="metric-card">
                  <span>API key profit</span>
                  <strong>
                    {formatKES(
                      overview.revenue.api_key_subscription_profit_kes ??
                        overview.revenue.api_key_billings_kes ??
                        0,
                    )}
                  </strong>
                </div>
                <div className="metric-card">
                  <span>Wallet refills</span>
                  <strong>
                    {formatKES(overview.revenue.wallet_refills_kes ?? 0)}
                  </strong>
                </div>
                <div className="metric-card">
                  <span>Pending payments</span>
                  <strong>{overview.totals.pending_payments ?? 0}</strong>
                </div>
              </div>
            </article>

            <article className="inline-panel">
              <div className="panel-header">
                <div>
                  <span className="eyebrow">Traffic</span>
                  <h3>Messaging and device load</h3>
                </div>
              </div>
              <div className="metric-grid metric-grid--compact">
                <div className="metric-card">
                  <span>Total sent SMS</span>
                  <strong>{overview.sms_utilization.sent ?? 0}</strong>
                </div>
                <div className="metric-card">
                  <span>Queued SMS</span>
                  <strong>{overview.sms_utilization.queued ?? 0}</strong>
                </div>
                <div className="metric-card">
                  <span>Apps</span>
                  <strong>{overview.totals.apps ?? 0}</strong>
                </div>
                <div className="metric-card">
                  <span>Online devices</span>
                  <strong>{overview.totals.online_devices ?? 0}</strong>
                </div>
              </div>
            </article>

            <article className="inline-panel">
              <div className="panel-header">
                <div>
                  <span className="eyebrow">Reliability</span>
                  <h3>Where attention is needed</h3>
                </div>
              </div>
              <div className="metric-grid metric-grid--compact">
                <div className="metric-card">
                  <span>Clients at risk</span>
                  <strong>
                    {Math.round(overview.operational_kpis.clients_at_risk ?? 0)}
                  </strong>
                </div>
                <div className="metric-card">
                  <span>Coupon redemptions</span>
                  <strong>{overview.totals.coupon_redemptions ?? 0}</strong>
                </div>
                <div className="metric-card">
                  <span>Total coupons</span>
                  <strong>{overview.totals.coupons ?? 0}</strong>
                </div>
                <div className="metric-card">
                  <span>Open issues</span>
                  <strong>{overview.totals.open_support_issues ?? 0}</strong>
                </div>
              </div>
              <div className="list-stack">
                <strong>Issue breakdown</strong>
                {Object.entries(overview.issue_breakdown).length === 0 ? (
                  <div className="callout">
                    Support issue categories will appear as tickets accumulate.
                  </div>
                ) : (
                  Object.entries(overview.issue_breakdown)
                    .sort((left, right) => right[1] - left[1])
                    .map(([category, count]) => (
                      <div className="list-item" key={category}>
                        <div>
                          <strong>{category.split("_").join(" ")}</strong>
                          <span>Open issues in this category</span>
                        </div>
                        <div className="list-item-right">
                          <strong>{count}</strong>
                        </div>
                      </div>
                    ))
                )}
              </div>
            </article>

            <article className="inline-panel">
              <div className="panel-header">
                <div>
                  <span className="eyebrow">Recent traffic</span>
                  <h3>Latest message activity</h3>
                </div>
              </div>
              <div className="list-stack">
                {overview.recent_messages.length === 0 ? (
                  <div className="callout">No recent message activity yet.</div>
                ) : (
                  overview.recent_messages.slice(0, 6).map((message) => (
                    <div className="list-item" key={message.id}>
                      <div>
                        <strong>{message.to_number ?? message.id}</strong>
                        <span>{message.message}</span>
                      </div>
                      <div className="list-item-right">
                        <strong>{message.status}</strong>
                        <span>{formatDate(message.created_at)}</span>
                      </div>
                    </div>
                  ))
                )}
              </div>
            </article>
          </div>

          <div className="admin-console-grid admin-console-grid--wide">
            <div className="inline-panel">
              <strong>Recent payments</strong>
              <div className="list-stack">
                {overview.recent_payments.length === 0 ? (
                  <div className="callout">No recent payments yet.</div>
                ) : (
                  overview.recent_payments.map((payment) => (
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
                  ))
                )}
              </div>
            </div>

            <div className="inline-panel">
              <strong>Top client risks</strong>
              <div className="list-stack">
                {overview.top_client_risks.length === 0 ? (
                  <div className="callout">
                    Client health rankings will appear as activity grows.
                  </div>
                ) : (
                  overview.top_client_risks.map((user) => (
                    <div className="list-item" key={user.id}>
                      <div>
                        <strong>{user.full_name || user.email}</strong>
                        <span>{user.email}</span>
                      </div>
                      <div className="list-item-right">
                        <strong>
                          {user.health_state} / {user.health_score}
                        </strong>
                        <span>
                          {user.open_issue_count} open issue
                          {user.open_issue_count === 1 ? "" : "s"}
                        </span>
                      </div>
                    </div>
                  ))
                )}
              </div>
            </div>

            <div className="inline-panel">
              <strong>Open support issues</strong>
              <div className="list-stack">
                {overview.open_issues.length === 0 ? (
                  <div className="callout">No unresolved support issues.</div>
                ) : (
                  overview.open_issues.map((issue) => (
                    <div className="list-item" key={issue.id}>
                      <div>
                        <strong>{issue.summary}</strong>
                        <span>
                          {issue.account_email ??
                            issue.app_name ??
                            issue.message_id ??
                            "Unlinked"}
                        </span>
                      </div>
                      <div className="list-item-right">
                        <strong>{issue.priority}</strong>
                        <span>{issue.status}</span>
                      </div>
                    </div>
                  ))
                )}
              </div>
            </div>

            <div className="inline-panel">
              <strong>Recent wallet refills</strong>
              <div className="list-stack">
                {overview.recent_refills.length === 0 ? (
                  <div className="callout">No recent wallet movements yet.</div>
                ) : (
                  overview.recent_refills.map((refill) => (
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
                  ))
                )}
              </div>
            </div>

            <div className="inline-panel">
              <strong>Recent devices</strong>
              <div className="list-stack">
                {overview.recent_devices.length === 0 ? (
                  <div className="callout">No recent device heartbeats yet.</div>
                ) : (
                  overview.recent_devices.slice(0, 6).map((device) => (
                    <div className="list-item" key={device.id}>
                      <div>
                        <strong>{device.id}</strong>
                        <span>
                          {device.phone_number || "no SIM number"}
                          {device.carrier ? ` / ${device.carrier}` : ""}
                        </span>
                      </div>
                      <div className="list-item-right">
                        <strong>{device.status}</strong>
                        <span>
                          Signal {device.signal}
                          {device.last_seen
                            ? ` / ${formatDate(device.last_seen)}`
                            : ""}
                        </span>
                      </div>
                    </div>
                  ))
                )}
              </div>
            </div>

            <div className="inline-panel admin-grid-span">
              <div className="panel-header">
                <div>
                  <span className="eyebrow">Traffic console</span>
                  <h3>SMS tracking now lives in its own admin tab</h3>
                </div>
                <button
                  className="ghost-button"
                  onClick={() => openTrackingTab("platform")}
                  type="button"
                >
                  Open tracking
                </button>
              </div>
              <p className="section-copy">
                Use the dedicated SMS Tracking tab to inspect platform message
                events on the left and delivery tracking on the right.
              </p>
            </div>
          </div>
        </div>
      ) : null}

      {activeTab === "users" ? (
        <div className="admin-console-grid">
          <aside className="inline-panel">
            <div className="panel-header">
              <div>
                <span className="eyebrow">User management</span>
                <h3>Find and monitor accounts</h3>
              </div>
            </div>
            <form className="form-grid" onSubmit={handleApplyUserFilters}>
              <AdminUserFilterFields
                onChange={setUsersFilter}
                value={usersFilter}
              />
              <div className="inline-form__actions">
                <button className="primary-button" disabled={usersLoading}>
                  {usersLoading ? "Loading..." : "Apply filters"}
                </button>
                <button
                  className="ghost-button"
                  onClick={() => void handleResetUserFilters()}
                  type="button"
                >
                  Reset
                </button>
              </div>
            </form>
            {usersError ? <div className="callout error">{usersError}</div> : null}
            <div className="list-stack">
              <strong>Recent joins</strong>
              {recentJoinUsers.length === 0 ? (
                <div className="callout">No recent account joins yet.</div>
              ) : (
                recentJoinUsers.map((user) => (
                  <button
                    className={
                      selectedUserID === user.id
                        ? "list-item admin-user-button admin-user-button--active"
                        : "list-item admin-user-button"
                    }
                    key={user.id}
                    onClick={() => setSelectedUserID(user.id)}
                    type="button"
                  >
                    <div>
                      <strong>{user.full_name || user.email}</strong>
                      <span>{user.email}</span>
                    </div>
                    <div className="list-item-right">
                      <strong>Joined</strong>
                      <span>{formatDate(user.created_at)}</span>
                    </div>
                  </button>
                ))
              )}
            </div>
            <div className="admin-list-scroll list-stack">
              {users.length === 0 && !usersLoading ? (
                <div className="callout">
                  No users matched the current filter.
                </div>
              ) : null}
              {users.map((user) => (
                <button
                  className={
                    selectedUserID === user.id
                      ? "list-item admin-user-button admin-user-button--active"
                      : "list-item admin-user-button"
                  }
                  key={user.id}
                  onClick={() => setSelectedUserID(user.id)}
                  type="button"
                >
                  <div>
                    <strong>{user.full_name || user.email}</strong>
                    <span>{user.email}</span>
                  </div>
                  <div className="list-item-right">
                    <strong>{statusLabel(user)}</strong>
                    <span>
                      Last active{" "}
                      {user.last_activity_at
                        ? formatDate(user.last_activity_at)
                        : "Never"}
                    </span>
                  </div>
                </button>
              ))}
            </div>
          </aside>

          <div className="admin-detail-stack">
            {selectedUserLoading ? (
              <div className="loading-stack">
                <div className="skeleton-line skeleton-line--medium" />
                <div className="skeleton-line" />
                <div className="skeleton-card" />
              </div>
            ) : selectedUserError ? (
              <div className="callout error">{selectedUserError}</div>
            ) : selectedUser ? (
              <>
                <article className="inline-panel">
                  <div className="admin-summary-row">
                    <div>
                      <strong>{selectedUser.user.full_name || selectedUser.user.email}</strong>
                      <p className="section-copy">{selectedUser.user.email}</p>
                    </div>
                    <div className="admin-chip-row">
                      <span className="status-chip">
                        {selectedUser.user.email_verified
                          ? "Verified"
                          : "Unverified"}
                      </span>
                      {selectedUser.user.is_admin ? (
                        <span className="status-chip">Admin</span>
                      ) : null}
                    </div>
                  </div>
                  <div className="metric-grid">
                    <div className="metric-card">
                      <span>Apps</span>
                      <strong>{selectedUser.user.app_count}</strong>
                    </div>
                    <div className="metric-card">
                      <span>Owned app sent SMS</span>
                      <strong>{selectedUser.user.owned_app_sent_message_count}</strong>
                    </div>
                    <div className="metric-card">
                      <span>Active API keys</span>
                      <strong>{selectedUser.user.active_api_keys}</strong>
                    </div>
                    <div className="metric-card">
                      <span>Messages</span>
                      <strong>{selectedUser.user.message_count}</strong>
                    </div>
                    <div className="metric-card">
                      <span>Spend</span>
                      <strong>{formatKES(selectedUser.user.total_payments_kes)}</strong>
                    </div>
                    <div className="metric-card">
                      <span>Health score</span>
                      <strong>
                        {selectedUser.user.health_score} /{" "}
                        {selectedUser.user.health_state}
                      </strong>
                    </div>
                    <div className="metric-card">
                      <span>Success rate</span>
                      <strong>
                        {selectedUser.user.message_success_rate.toFixed(1)}%
                      </strong>
                    </div>
                    <div className="metric-card">
                      <span>Open issues</span>
                      <strong>{selectedUser.user.open_issue_count}</strong>
                    </div>
                  </div>
                  <div className="list-stack">
                    <div className="list-item">
                      <div>
                        <strong>Joined</strong>
                        <span>{formatDate(selectedUser.user.created_at)}</span>
                      </div>
                      <div className="list-item-right">
                        <strong>Last activity</strong>
                        <span>
                          {selectedUser.user.last_activity_at
                            ? formatDate(selectedUser.user.last_activity_at)
                            : "No activity yet"}
                        </span>
                      </div>
                    </div>
                  </div>
                </article>

                <article className="inline-panel">
                  <div className="panel-header">
                    <div>
                      <span className="eyebrow">Direct outreach</span>
                      <h3>Email this account</h3>
                    </div>
                  </div>
                  <form className="form-grid" onSubmit={handleSendUserEmail}>
                    <AdminEmailComposerForm
                      onChange={setUserEmailComposer}
                      value={userEmailComposer}
                    />
                    {userEmailFlash ? <div className="callout">{userEmailFlash}</div> : null}
                    {userEmailError ? (
                      <div className="callout error">{userEmailError}</div>
                    ) : null}
                    <button
                      className="primary-button"
                      disabled={userEmailSending}
                    >
                      {userEmailSending ? "Sending..." : "Send email"}
                    </button>
                  </form>
                </article>

                <div className="admin-console-grid admin-console-grid--wide">
                  <article className="inline-panel">
                    <strong>Workspace memberships</strong>
                    <div className="list-stack">
                      {selectedUser.apps.length === 0 ? (
                        <div className="callout">This account has no apps yet.</div>
                      ) : (
                        selectedUser.apps.map((app) => (
                          <div className="list-item" key={app.app_id}>
                            <div>
                              <strong>{app.name}</strong>
                              <span>{app.role}</span>
                            </div>
                            <div className="list-item-right">
                              <strong>{formatKES(app.wallet_balance_kes)}</strong>
                              <span>{app.total_messages} messages</span>
                            </div>
                          </div>
                        ))
                      )}
                    </div>
                  </article>

                  <article className="inline-panel">
                    <strong>API key summary</strong>
                    <div className="list-stack">
                      {selectedUser.api_keys.length === 0 ? (
                        <div className="callout">
                          No API keys created by this account yet.
                        </div>
                      ) : (
                        selectedUser.api_keys.map((key) => (
                          <div className="list-item" key={key.id}>
                            <div>
                              <strong>{key.name}</strong>
                              <span>
                                {key.key_prefix} / {key.billing_label}
                              </span>
                            </div>
                            <div className="list-item-right">
                              <strong>{key.status}</strong>
                              <span>
                                {key.expires_at
                                  ? `Expires ${formatDate(key.expires_at)}`
                                  : `Created ${formatDate(key.created_at)}`}
                              </span>
                            </div>
                          </div>
                        ))
                      )}
                    </div>
                  </article>

                  <article className="inline-panel">
                    <strong>Recent coupons</strong>
                    <div className="list-stack">
                      {selectedUser.recent_coupons.length === 0 ? (
                        <div className="callout">
                          No coupon activity for this account yet.
                        </div>
                      ) : (
                        selectedUser.recent_coupons.map((coupon) => (
                          <div className="list-item" key={coupon.id}>
                            <div>
                              <strong>{coupon.coupon_name}</strong>
                              <span>{coupon.coupon_code}</span>
                            </div>
                            <div className="list-item-right">
                              <strong>{coupon.status}</strong>
                              <span>{formatDate(coupon.redeemed_at)}</span>
                            </div>
                          </div>
                        ))
                      )}
                    </div>
                  </article>

                  <article className="inline-panel">
                    <strong>Support issues</strong>
                    <div className="list-stack">
                      {selectedUser.support_issues.length === 0 ? (
                        <div className="callout">
                          No support issues linked to this account yet.
                        </div>
                      ) : (
                        selectedUser.support_issues.map((issue) => (
                          <div className="list-item" key={issue.id}>
                            <div>
                              <strong>{issue.summary}</strong>
                              <span>
                                {issue.category.split("_").join(" ")} /{" "}
                                {issue.assigned_team}
                              </span>
                            </div>
                            <div className="list-item-right">
                              <strong>{issue.priority}</strong>
                              <span>{issue.status}</span>
                            </div>
                          </div>
                        ))
                      )}
                    </div>
                  </article>

                  <article className="inline-panel">
                    <strong>Recent payments</strong>
                    <div className="list-stack">
                      {selectedUser.recent_payments.length === 0 ? (
                        <div className="callout">No payments yet.</div>
                      ) : (
                        selectedUser.recent_payments.map((payment) => (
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
                        ))
                      )}
                    </div>
                  </article>

                  <article className="inline-panel">
                    <strong>Recent wallet refills</strong>
                    <div className="list-stack">
                      {selectedUser.recent_refills.length === 0 ? (
                        <div className="callout">No refill activity yet.</div>
                      ) : (
                        selectedUser.recent_refills.map((refill) => (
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
                        ))
                      )}
                    </div>
                  </article>

                  <article className="inline-panel admin-grid-span">
                    <div className="panel-header">
                      <div>
                        <span className="eyebrow">Account traffic</span>
                        <h3>Inspect this account’s SMS tracking separately</h3>
                      </div>
                      <button
                        className="ghost-button"
                        onClick={() => openTrackingTab("selected_user")}
                        type="button"
                      >
                        Open account tracking
                      </button>
                    </div>
                    <p className="section-copy">
                      Message events and trace details now live in the SMS
                      Tracking tab so account operations stay focused here.
                    </p>
                  </article>
                </div>
              </>
            ) : (
              <div className="callout">
                Pick an account from the left to inspect activity and send a
                targeted email.
              </div>
            )}
          </div>
        </div>
      ) : null}

      {activeTab === "tracking" && overview ? (
        <div className="admin-section-stack">
          {selectedUser ? (
            <nav
              className="tab-strip tab-strip--subtle"
              aria-label="Tracking scopes"
            >
              <button
                className={
                  trackingScope === "platform"
                    ? "tab-link tab-link--active"
                    : "tab-link"
                }
                onClick={() => setTrackingScope("platform")}
                type="button"
              >
                Platform traffic
              </button>
              <button
                className={
                  trackingScope === "selected_user"
                    ? "tab-link tab-link--active"
                    : "tab-link"
                }
                onClick={() => setTrackingScope("selected_user")}
                type="button"
              >
                {selectedUser.user.full_name || selectedUser.user.email}
              </button>
            </nav>
          ) : null}

          <MessageTrafficWorkspace
            description={
              trackingScope === "selected_user" && selectedUser
                ? "Focus this view on one account’s recent SMS events while keeping the lifecycle trace open beside it."
                : "Inspect platform message flow without leaving the admin console. Recent SMS events stay on the left and the selected tracking trail stays on the right."
            }
            emptyState={
              trackingScope === "selected_user"
                ? "No SMS activity yet for this account."
                : "No platform message activity yet."
            }
            eyebrow={
              trackingScope === "selected_user" ? "Account traffic" : "Platform traffic"
            }
            messages={trackingMessages}
            onSelectMessage={setSelectedAdminMessageID}
            selectedMessageID={selectedAdminMessageID}
            title={
              trackingScope === "selected_user" && selectedUser
                ? `SMS events for ${selectedUser.user.full_name || selectedUser.user.email}`
                : "Platform SMS events"
            }
            trace={adminMessageTrace}
            traceError={adminMessageTraceError}
            traceLoading={adminMessageTraceLoading}
            traceTitle={
              trackingScope === "selected_user"
                ? "Selected account tracking"
                : "Platform message tracking"
            }
          />
        </div>
      ) : null}

      {activeTab === "support" ? (
        <div className="admin-console-grid">
          <aside className="inline-panel">
            <div className="panel-header">
              <div>
                <span className="eyebrow">Support queue</span>
                <h3>Track issues by category, owner, and status</h3>
              </div>
            </div>
            <form className="form-grid" onSubmit={handleApplySupportFilters}>
              <SupportIssueFilterFields
                onChange={setSupportFilter}
                value={supportFilter}
              />
              <div className="inline-form__actions">
                <button className="primary-button" disabled={supportLoading}>
                  {supportLoading ? "Loading..." : "Apply filters"}
                </button>
                <button
                  className="ghost-button"
                  onClick={() => void handleResetSupportFilters()}
                  type="button"
                >
                  Reset
                </button>
              </div>
            </form>
            {supportFlash ? <div className="callout">{supportFlash}</div> : null}
            {supportError ? <div className="callout error">{supportError}</div> : null}
            <div className="admin-list-scroll list-stack">
              {supportIssues.length === 0 && !supportLoading ? (
                <div className="callout">No support issues match this view.</div>
              ) : null}
              {supportIssues.map((issue) => (
                <button
                  className={
                    selectedSupportIssueID === issue.id
                      ? "list-item admin-user-button admin-user-button--active"
                      : "list-item admin-user-button"
                  }
                  key={issue.id}
                  onClick={() => setSelectedSupportIssueID(issue.id)}
                  type="button"
                >
                  <div>
                    <strong>{issue.summary}</strong>
                    <span>{issue.account_email ?? issue.app_name ?? issue.id}</span>
                  </div>
                  <div className="list-item-right">
                    <strong>{issue.priority}</strong>
                    <span>{issue.status}</span>
                  </div>
                </button>
              ))}
            </div>
          </aside>

          <div className="admin-detail-stack">
            <article className="inline-panel">
              <div className="panel-header">
                <div>
                  <span className="eyebrow">Create issue</span>
                  <h3>Standardize client problems for faster resolution</h3>
                </div>
              </div>
              <form className="form-grid" onSubmit={handleCreateSupportIssue}>
                <label>
                  Summary
                  <input
                    onChange={(event) =>
                      setSupportCreateForm((current) => ({
                        ...current,
                        summary: event.target.value,
                      }))
                    }
                    placeholder="OTP deliveries failing on Safaricom"
                    value={supportCreateForm.summary}
                  />
                </label>
                <label>
                  Account ID
                  <input
                    onChange={(event) =>
                      setSupportCreateForm((current) => ({
                        ...current,
                        account_id: event.target.value,
                      }))
                    }
                    placeholder="Optional UUID"
                    value={supportCreateForm.account_id ?? ""}
                  />
                </label>
                <label>
                  App ID
                  <input
                    onChange={(event) =>
                      setSupportCreateForm((current) => ({
                        ...current,
                        app_id: event.target.value,
                      }))
                    }
                    placeholder="Optional UUID"
                    value={supportCreateForm.app_id ?? ""}
                  />
                </label>
                <label>
                  Message ID
                  <input
                    onChange={(event) =>
                      setSupportCreateForm((current) => ({
                        ...current,
                        message_id: event.target.value,
                      }))
                    }
                    placeholder="Optional UUID"
                    value={supportCreateForm.message_id ?? ""}
                  />
                </label>
                <label>
                  Category
                  <select
                    onChange={(event) =>
                      setSupportCreateForm((current) => ({
                        ...current,
                        category: event.target.value,
                      }))
                    }
                    value={supportCreateForm.category}
                  >
                    <option value="delivery_failure">Delivery failure</option>
                    <option value="latency">Latency</option>
                    <option value="invalid_number">Invalid number</option>
                    <option value="route_issue">Route issue</option>
                    <option value="billing">Billing</option>
                    <option value="compliance">Compliance</option>
                    <option value="wallet">Wallet</option>
                    <option value="api_integration">API integration</option>
                    <option value="device">Device</option>
                    <option value="onboarding">Onboarding</option>
                    <option value="other">Other</option>
                  </select>
                </label>
                <label>
                  Priority
                  <select
                    onChange={(event) =>
                      setSupportCreateForm((current) => ({
                        ...current,
                        priority: event.target.value,
                      }))
                    }
                    value={supportCreateForm.priority}
                  >
                    <option value="urgent">Urgent</option>
                    <option value="high">High</option>
                    <option value="medium">Medium</option>
                    <option value="low">Low</option>
                  </select>
                </label>
                <label>
                  Status
                  <select
                    onChange={(event) =>
                      setSupportCreateForm((current) => ({
                        ...current,
                        status: event.target.value,
                      }))
                    }
                    value={supportCreateForm.status}
                  >
                    <option value="open">Open</option>
                    <option value="investigating">Investigating</option>
                    <option value="waiting_client">Waiting client</option>
                    <option value="resolved">Resolved</option>
                    <option value="closed">Closed</option>
                  </select>
                </label>
                <label>
                  Assigned team
                  <select
                    onChange={(event) =>
                      setSupportCreateForm((current) => ({
                        ...current,
                        assigned_team: event.target.value,
                      }))
                    }
                    value={supportCreateForm.assigned_team}
                  >
                    <option value="support">Support</option>
                    <option value="operations">Operations</option>
                    <option value="finance">Finance</option>
                    <option value="compliance">Compliance</option>
                    <option value="product">Product</option>
                  </select>
                </label>
                <label>
                  Description
                  <textarea
                    onChange={(event) =>
                      setSupportCreateForm((current) => ({
                        ...current,
                        description: event.target.value,
                      }))
                    }
                    placeholder="Capture the customer complaint, observed behavior, and scope."
                    rows={5}
                    value={supportCreateForm.description}
                  />
                </label>
                <button className="primary-button" disabled={supportSaving}>
                  {supportSaving ? "Saving..." : "Create support issue"}
                </button>
              </form>
            </article>

            <article className="inline-panel">
              <div className="panel-header">
                <div>
                  <span className="eyebrow">Update issue</span>
                  <h3>Drive investigation, root cause, and closure</h3>
                </div>
              </div>
              {!selectedSupportIssue ? (
                <div className="callout">
                  Pick an issue from the left to update ownership and outcome.
                </div>
              ) : (
                <form className="form-grid" onSubmit={handleUpdateSupportIssue}>
                  <div className="metric-grid">
                    <div className="metric-card">
                      <span>Issue</span>
                      <strong>{selectedSupportIssue.id.slice(0, 8)}</strong>
                    </div>
                    <div className="metric-card">
                      <span>Linked account</span>
                      <strong>{selectedSupportIssue.account_email ?? "n/a"}</strong>
                    </div>
                    <div className="metric-card">
                      <span>Linked app</span>
                      <strong>{selectedSupportIssue.app_name ?? "n/a"}</strong>
                    </div>
                    <div className="metric-card">
                      <span>Updated</span>
                      <strong>{formatDate(selectedSupportIssue.updated_at)}</strong>
                    </div>
                  </div>
                  <label>
                    Summary
                    <input
                      onChange={(event) =>
                        setSupportUpdateForm((current) => ({
                          ...current,
                          summary: event.target.value,
                        }))
                      }
                      value={supportUpdateForm.summary}
                    />
                  </label>
                  <label>
                    Category
                    <select
                      onChange={(event) =>
                        setSupportUpdateForm((current) => ({
                          ...current,
                          category: event.target.value,
                        }))
                      }
                      value={supportUpdateForm.category}
                    >
                      <option value="delivery_failure">Delivery failure</option>
                      <option value="latency">Latency</option>
                      <option value="invalid_number">Invalid number</option>
                      <option value="route_issue">Route issue</option>
                      <option value="billing">Billing</option>
                      <option value="compliance">Compliance</option>
                      <option value="wallet">Wallet</option>
                      <option value="api_integration">API integration</option>
                      <option value="device">Device</option>
                      <option value="onboarding">Onboarding</option>
                      <option value="other">Other</option>
                    </select>
                  </label>
                  <label>
                    Priority
                    <select
                      onChange={(event) =>
                        setSupportUpdateForm((current) => ({
                          ...current,
                          priority: event.target.value,
                        }))
                      }
                      value={supportUpdateForm.priority}
                    >
                      <option value="urgent">Urgent</option>
                      <option value="high">High</option>
                      <option value="medium">Medium</option>
                      <option value="low">Low</option>
                    </select>
                  </label>
                  <label>
                    Status
                    <select
                      onChange={(event) =>
                        setSupportUpdateForm((current) => ({
                          ...current,
                          status: event.target.value,
                        }))
                      }
                      value={supportUpdateForm.status}
                    >
                      <option value="open">Open</option>
                      <option value="investigating">Investigating</option>
                      <option value="waiting_client">Waiting client</option>
                      <option value="resolved">Resolved</option>
                      <option value="closed">Closed</option>
                    </select>
                  </label>
                  <label>
                    Assigned team
                    <select
                      onChange={(event) =>
                        setSupportUpdateForm((current) => ({
                          ...current,
                          assigned_team: event.target.value,
                        }))
                      }
                      value={supportUpdateForm.assigned_team}
                    >
                      <option value="support">Support</option>
                      <option value="operations">Operations</option>
                      <option value="finance">Finance</option>
                      <option value="compliance">Compliance</option>
                      <option value="product">Product</option>
                    </select>
                  </label>
                  <label>
                    Description
                    <textarea
                      onChange={(event) =>
                        setSupportUpdateForm((current) => ({
                          ...current,
                          description: event.target.value,
                        }))
                      }
                      rows={4}
                      value={supportUpdateForm.description}
                    />
                  </label>
                  <label>
                    Root cause
                    <textarea
                      onChange={(event) =>
                        setSupportUpdateForm((current) => ({
                          ...current,
                          root_cause: event.target.value,
                        }))
                      }
                      rows={3}
                      value={supportUpdateForm.root_cause ?? ""}
                    />
                  </label>
                  <label>
                    Resolution notes
                    <textarea
                      onChange={(event) =>
                        setSupportUpdateForm((current) => ({
                          ...current,
                          resolution_notes: event.target.value,
                        }))
                      }
                      rows={3}
                      value={supportUpdateForm.resolution_notes ?? ""}
                    />
                  </label>
                  <button className="primary-button" disabled={supportSaving}>
                    {supportSaving ? "Saving..." : "Update support issue"}
                  </button>
                </form>
              )}
            </article>
          </div>
        </div>
      ) : null}

      {activeTab === "broadcast" ? (
        <div className="admin-console-grid">
          <article className="inline-panel">
            <div className="panel-header">
              <div>
                <span className="eyebrow">Audience</span>
                <h3>Choose who should receive this email</h3>
              </div>
            </div>
            <form className="form-grid" onSubmit={handlePreviewBroadcast}>
              <AdminUserFilterFields
                onChange={setBroadcastFilter}
                value={broadcastFilter}
              />
              <div className="inline-form__actions">
                <button className="primary-button" disabled={broadcastLoading}>
                  {broadcastLoading ? "Loading..." : "Preview recipients"}
                </button>
                <button
                  className="ghost-button"
                  onClick={() => void handleResetBroadcastFilters()}
                  type="button"
                >
                  Reset
                </button>
              </div>
            </form>
            {broadcastError ? (
              <div className="callout error">{broadcastError}</div>
            ) : null}
            <div className="callout">
              {broadcastRecipients.length === 0
                ? "No accounts match the current audience filter."
                : `${broadcastRecipients.length} account${broadcastRecipients.length === 1 ? "" : "s"} currently match this audience.`}
            </div>
            <div className="admin-list-scroll list-stack">
              {broadcastRecipients.slice(0, 12).map((user) => (
                <div className="list-item" key={user.id}>
                  <div>
                    <strong>{user.full_name || user.email}</strong>
                    <span>{user.email}</span>
                  </div>
                  <div className="list-item-right">
                    <strong>{statusLabel(user)}</strong>
                    <span>
                      Last active{" "}
                      {user.last_activity_at
                        ? formatDate(user.last_activity_at)
                        : "Never"}
                    </span>
                  </div>
                </div>
              ))}
              {broadcastRecipients.length > 12 ? (
                <div className="callout">
                  Showing the first 12 matches. The broadcast will target all{" "}
                  {broadcastRecipients.length} matched accounts.
                </div>
              ) : null}
            </div>
          </article>

          <article className="inline-panel">
            <div className="panel-header">
              <div>
                <span className="eyebrow">Broadcast content</span>
                <h3>Send to all matched users</h3>
              </div>
            </div>
            <form className="form-grid" onSubmit={handleBroadcastEmail}>
              <AdminEmailComposerForm
                onChange={setBroadcastComposer}
                value={broadcastComposer}
              />
              {broadcastFlash ? <div className="callout">{broadcastFlash}</div> : null}
              {broadcastError ? (
                <div className="callout error">{broadcastError}</div>
              ) : null}
              <button
                className="primary-button"
                disabled={broadcastSending || broadcastRecipients.length === 0}
              >
                {broadcastSending ? "Sending..." : "Send broadcast email"}
              </button>
            </form>

            {broadcastResult ? (
              <div className="admin-section-stack">
                <div className="metric-grid">
                  <div className="metric-card">
                    <span>Matched</span>
                    <strong>{broadcastResult.matched_count}</strong>
                  </div>
                  <div className="metric-card">
                    <span>Attempted</span>
                    <strong>{broadcastResult.attempted_count}</strong>
                  </div>
                  <div className="metric-card">
                    <span>Delivered</span>
                    <strong>{broadcastResult.delivered_count}</strong>
                  </div>
                </div>
                <div className="list-stack">
                  {broadcastResult.deliveries.filter((item) => item.error).length ===
                  0 ? (
                    <div className="callout">
                      No delivery errors were reported for this broadcast.
                    </div>
                  ) : (
                    broadcastResult.deliveries
                      .filter((item) => item.error)
                      .map((item) => (
                        <div className="list-item" key={item.email}>
                          <div>
                            <strong>{item.email}</strong>
                            <span>Delivery failed</span>
                          </div>
                          <div className="list-item-right">
                            <strong>Error</strong>
                            <span>{item.error}</span>
                          </div>
                        </div>
                      ))
                  )}
                </div>
              </div>
            ) : null}
          </article>
        </div>
      ) : null}

      {activeTab === "coupons" ? (
        <div className="admin-section-stack">
          {couponFlash ? <div className="callout">{couponFlash}</div> : null}
          {couponError ? <div className="callout error">{couponError}</div> : null}
          <div className="coupon-admin-grid coupon-admin-grid--workspace">
            <div className="coupon-sidebar-stack">
              <form className="inline-panel" onSubmit={handleCreateCoupon}>
                <div className="panel-header">
                  <div>
                    <span className="eyebrow">Create coupon</span>
                    <h3>Mint a new offer</h3>
                  </div>
                </div>
                <label>
                  Coupon name
                  <input
                    onChange={(event) => setCouponName(event.target.value)}
                    placeholder="Starter launch pack"
                    value={couponName}
                  />
                </label>
                <label>
                  Active hours after redeem
                  <input
                    inputMode="numeric"
                    onChange={(event) => setCouponHours(event.target.value)}
                    placeholder="24"
                    value={couponHours}
                  />
                </label>
                <label>
                  API keys allowed
                  <input
                    inputMode="numeric"
                    onChange={(event) => setCouponAPIKeys(event.target.value)}
                    placeholder="1"
                    value={couponAPIKeys}
                  />
                </label>
                <label>
                  SMS allowance
                  <input
                    inputMode="numeric"
                    onChange={(event) => setCouponSMS(event.target.value)}
                    placeholder="50"
                    value={couponSMS}
                  />
                </label>
                <button className="primary-button" disabled={creatingCoupon}>
                  {creatingCoupon ? "Creating..." : "Create coupon"}
                </button>
              </form>

              <article className="inline-panel">
                <div className="panel-header">
                  <div>
                    <span className="eyebrow">Auto apply</span>
                    <h3>
                      {selectedCoupon
                        ? `Apply ${selectedCoupon.coupon.name}`
                        : "Pick a coupon to target"}
                    </h3>
                  </div>
                </div>
                <p className="section-copy">
                  Combine direct account picks with audience rules. Matching
                  accounts receive the coupon immediately and get an email that
                  highlights the offer and its limits.
                </p>
                <label>
                  Coupon
                  <select
                    onChange={(event) => setSelectedCouponID(event.target.value)}
                    value={selectedCouponID ?? ""}
                  >
                    {coupons.length === 0 ? (
                      <option value="">No coupons available</option>
                    ) : null}
                    {coupons.map((item) => (
                      <option key={item.coupon.id} value={item.coupon.id}>
                        {item.coupon.name} ({item.coupon.code})
                      </option>
                    ))}
                  </select>
                </label>

                <div className="list-stack">
                  <strong>Direct account targeting</strong>
                  <div className="coupon-inline-controls">
                    <select
                      onChange={(event) =>
                        setCouponTargetAccountDraft(event.target.value)
                      }
                      value={couponTargetAccountDraft}
                    >
                      <option value="">Select an account</option>
                      {allUsers
                        .filter((user) => !couponTargetAccountIDs.includes(user.id))
                        .map((user) => (
                          <option key={user.id} value={user.id}>
                            {displayUserLabel(user)} ({user.email})
                          </option>
                        ))}
                    </select>
                    <button
                      className="ghost-button"
                      onClick={addCouponTargetAccount}
                      type="button"
                    >
                      Add account
                    </button>
                  </div>
                  <label>
                    Extra emails
                    <textarea
                      onChange={(event) => setCouponTargetEmails(event.target.value)}
                      placeholder="member@example.com, growth@example.com"
                      rows={3}
                      value={couponTargetEmails}
                    />
                  </label>
                  {couponTargetAccounts.length > 0 ? (
                    <div className="meta-cluster">
                      {couponTargetAccounts.map((user) => (
                        <button
                          className="status-chip status-chip--action"
                          key={user.id}
                          onClick={() => removeCouponTargetAccount(user.id)}
                          type="button"
                        >
                          {displayUserLabel(user)} x
                        </button>
                      ))}
                    </div>
                  ) : (
                    <div className="callout">
                      No specific accounts selected yet.
                    </div>
                  )}
                </div>

                <div className="list-stack">
                  <div className="panel-header">
                    <strong>Audience rules</strong>
                    <button
                      className="ghost-button"
                      onClick={addCouponAudienceCriterion}
                      type="button"
                    >
                      Add rule
                    </button>
                  </div>
                  <label>
                    Rule matching
                    <select
                      onChange={(event) =>
                        setCouponAudienceMatchMode(event.target.value)
                      }
                      value={couponAudienceMatchMode}
                    >
                      {(couponMatchModes.length > 0
                        ? couponMatchModes
                        : [{ value: "all", label: "Match all rules" }]
                      ).map((mode) => (
                        <option key={mode.value} value={mode.value}>
                          {mode.label}
                        </option>
                      ))}
                    </select>
                  </label>
                  {couponAudienceCriteria.length === 0 ? (
                    <div className="callout">
                      Add one or more rules when you want to target accounts by
                      platform activity, payment history, health state, support
                      load, or any of the loaded account metrics.
                    </div>
                  ) : (
                    couponAudienceCriteria.map((criterion, index) => {
                      const field = findCouponAudienceField(
                        couponAudienceFields,
                        criterion.field,
                      );
                      const selectedOperator =
                        criterion.operator || field?.operators[0] || "equals";
                      const isZeroValueOperator =
                        selectedOperator === "is_true" ||
                        selectedOperator === "is_false" ||
                        selectedOperator === "is_zero" ||
                        selectedOperator === "is_not_zero" ||
                        selectedOperator === "is_empty" ||
                        selectedOperator === "is_not_empty";
                      const isRangeOperator = selectedOperator === "between";
                      const isWithinDaysOperator =
                        selectedOperator === "within_days";
                      const isEnumField = field?.value_type === "enum";
                      const isDateField = field?.value_type === "datetime";
                      const inputType = isDateField ? "datetime-local" : "text";
                      return (
                        <div className="coupon-criterion-card" key={`${criterion.field}-${index}`}>
                          <div className="coupon-criterion-grid">
                            <label>
                              Field
                              <select
                                onChange={(event) =>
                                  handleCouponCriterionFieldChange(
                                    index,
                                    event.target.value,
                                  )
                                }
                                value={criterion.field}
                              >
                                {couponAudienceFields.map((option) => (
                                  <option key={option.key} value={option.key}>
                                    {option.category}: {option.label}
                                  </option>
                                ))}
                              </select>
                            </label>
                            <label>
                              Operator
                              <select
                                onChange={(event) =>
                                  updateCouponAudienceCriterion(index, {
                                    operator: event.target.value,
                                    value: "",
                                    secondary_value: "",
                                  })
                                }
                                value={selectedOperator}
                              >
                                {(field?.operators ?? ["equals"]).map((operator) => (
                                  <option key={operator} value={operator}>
                                    {OPERATOR_LABELS[operator] ?? operator}
                                  </option>
                                ))}
                              </select>
                            </label>
                            <button
                              className="ghost-button"
                              onClick={() => removeCouponAudienceCriterion(index)}
                              type="button"
                            >
                              Remove
                            </button>
                          </div>
                          {field?.description ? (
                            <p className="section-copy">{field.description}</p>
                          ) : null}
                          {!isZeroValueOperator ? (
                            <div className="coupon-criterion-grid">
                              <label>
                                Value
                                {isEnumField ? (
                                  <select
                                    onChange={(event) =>
                                      updateCouponAudienceCriterion(index, {
                                        value: event.target.value,
                                      })
                                    }
                                    value={criterion.value ?? ""}
                                  >
                                    <option value="">Select value</option>
                                    {field?.options?.map((option) => (
                                      <option
                                        key={option.value}
                                        value={option.value}
                                      >
                                        {option.label}
                                      </option>
                                    ))}
                                  </select>
                                ) : (
                                  <input
                                    inputMode={
                                      isWithinDaysOperator ||
                                      field?.value_type === "number"
                                        ? "numeric"
                                        : undefined
                                    }
                                    onChange={(event) =>
                                      updateCouponAudienceCriterion(index, {
                                        value: event.target.value,
                                      })
                                    }
                                    placeholder={
                                      isWithinDaysOperator
                                        ? "7"
                                        : isDateField
                                          ? "2026-03-31T08:30"
                                          : "Value"
                                    }
                                    type={inputType}
                                    value={criterion.value ?? ""}
                                  />
                                )}
                              </label>
                              {isRangeOperator ? (
                                <label>
                                  And
                                  <input
                                    inputMode={
                                      field?.value_type === "number"
                                        ? "numeric"
                                        : undefined
                                    }
                                    onChange={(event) =>
                                      updateCouponAudienceCriterion(index, {
                                        secondary_value: event.target.value,
                                      })
                                    }
                                    placeholder={
                                      isDateField
                                        ? "2026-04-30T18:00"
                                        : "Second value"
                                    }
                                    type={inputType}
                                    value={criterion.secondary_value ?? ""}
                                  />
                                </label>
                              ) : (
                                <div />
                              )}
                            </div>
                          ) : (
                            <div className="callout">
                              This rule uses the selected operator only and
                              does not need a value.
                            </div>
                          )}
                        </div>
                      );
                    })
                  )}
                </div>

                <label>
                  Offer note for recipients
                  <textarea
                    onChange={(event) => setCouponApplicationNote(event.target.value)}
                    placeholder="Optional context to include in the coupon email."
                    rows={3}
                    value={couponApplicationNote}
                  />
                </label>

                <div className="inline-form__actions">
                  <button
                    className="ghost-button"
                    disabled={couponPreviewLoading || couponApplying}
                    onClick={() => void handlePreviewCouponApplication()}
                    type="button"
                  >
                    {couponPreviewLoading ? "Previewing..." : "Preview audience"}
                  </button>
                  <button
                    className="primary-button"
                    disabled={couponApplying || !selectedCouponID}
                    onClick={() => void handleApplyCouponAudience()}
                    type="button"
                  >
                    {couponApplying ? "Applying..." : "Apply coupon"}
                  </button>
                </div>
              </article>

              {couponPreview ? (
                <article className="inline-panel">
                  <div className="panel-header">
                    <div>
                      <span className="eyebrow">Audience preview</span>
                      <h3>{couponPreview.coupon.name}</h3>
                    </div>
                  </div>
                  <div className="metric-grid metric-grid--compact">
                    <div className="metric-card">
                      <span>Matched</span>
                      <strong>{couponPreview.matched_count}</strong>
                    </div>
                    <div className="metric-card">
                      <span>Eligible now</span>
                      <strong>{couponPreview.eligible_count}</strong>
                    </div>
                    <div className="metric-card">
                      <span>Already redeemed</span>
                      <strong>{couponPreview.existing_count}</strong>
                    </div>
                    <div className="metric-card">
                      <span>Banned</span>
                      <strong>{couponPreview.banned_count}</strong>
                    </div>
                  </div>
                  <div className="list-stack">
                    <strong>Sample audience</strong>
                    {couponPreview.sample.length === 0 ? (
                      <div className="callout">
                        No accounts matched the current selection.
                      </div>
                    ) : (
                      couponPreview.sample.map((user) => (
                        <div className="list-item" key={user.account_id}>
                          <div>
                            <strong>{user.full_name || user.email}</strong>
                            <span>{user.email}</span>
                          </div>
                          <div className="list-item-right">
                            <strong>{user.health_state}</strong>
                            <span>
                              {user.last_activity_at
                                ? formatDate(user.last_activity_at)
                                : "No recent activity"}
                            </span>
                          </div>
                        </div>
                      ))
                    )}
                  </div>
                </article>
              ) : null}

              {couponApplyResult ? (
                <article className="inline-panel">
                  <div className="panel-header">
                    <div>
                      <span className="eyebrow">Last application</span>
                      <h3>{couponApplyResult.coupon.name}</h3>
                    </div>
                  </div>
                  <div className="metric-grid metric-grid--compact">
                    <div className="metric-card">
                      <span>Applied</span>
                      <strong>{couponApplyResult.applied_count}</strong>
                    </div>
                    <div className="metric-card">
                      <span>Emailed</span>
                      <strong>{couponApplyResult.delivered_count}</strong>
                    </div>
                    <div className="metric-card">
                      <span>Already redeemed</span>
                      <strong>{couponApplyResult.existing_count}</strong>
                    </div>
                    <div className="metric-card">
                      <span>Banned</span>
                      <strong>{couponApplyResult.banned_count}</strong>
                    </div>
                  </div>
                  <div className="list-stack">
                    <strong>Account outcomes</strong>
                    {couponApplyResult.applications.length === 0 ? (
                      <div className="callout">No accounts were processed.</div>
                    ) : (
                      couponApplyResult.applications.slice(0, 12).map((result) => (
                        <div className="list-item" key={result.account_id}>
                          <div>
                            <strong>{result.full_name || result.email}</strong>
                            <span>{result.email}</span>
                          </div>
                          <div className="list-item-right">
                            <strong>{result.status}</strong>
                            <span>{result.delivery || result.error || "No mail update"}</span>
                          </div>
                        </div>
                      ))
                    )}
                  </div>
                </article>
              ) : null}
            </div>

            <div className="coupon-library-stack">
              <div className="inline-panel">
                <div className="panel-header">
                  <div>
                    <span className="eyebrow">Coupon library</span>
                    <h3>Compact cards with deeper details on demand</h3>
                  </div>
                </div>
                <div className="coupon-card-grid coupon-card-grid--compact">
                  {coupons.length === 0 ? (
                    <div className="callout">No coupons created yet.</div>
                  ) : null}
                  {coupons.map((item) => {
                    const isExpanded = Boolean(expandedCouponIDs[item.coupon.id]);
                    const isSelected = item.coupon.id === selectedCouponID;
                    const couponCardClassName = [
                      "docs-card",
                      "coupon-card",
                      "coupon-card--compact",
                      isSelected ? "coupon-card--selected" : "",
                      isExpanded ? "coupon-card--expanded" : "",
                    ]
                      .filter(Boolean)
                      .join(" ");
                    return (
                      <article className={couponCardClassName} key={item.coupon.id}>
                        <div className="coupon-card__summary">
                          <div>
                            <span className="eyebrow">
                              {item.coupon.active ? "Active" : "Inactive"}
                            </span>
                            <h3>{item.coupon.name}</h3>
                            <p className="section-copy">{item.coupon.code}</p>
                          </div>
                          <div className="list-item-right">
                            <strong>{item.redeemer_count}</strong>
                            <span>
                              {item.active_redeemer_count} active now
                            </span>
                          </div>
                        </div>
                        <div className="coupon-card__stats">
                          <span>{item.coupon.max_active_hours}h active</span>
                          <span>{item.coupon.api_key_allowance} key slots</span>
                          <span>{item.coupon.sms_allowance} SMS</span>
                        </div>
                        <div className="inline-form__actions coupon-card__actions">
                          <button
                            className="ghost-button"
                            onClick={() => setSelectedCouponID(item.coupon.id)}
                            type="button"
                          >
                            {isSelected ? "Selected" : "Use for audience"}
                          </button>
                          <button
                            className="ghost-button"
                            onClick={() => toggleCouponExpansion(item.coupon.id)}
                            type="button"
                          >
                            {isExpanded ? "Hide details" : "Open details"}
                          </button>
                          <button
                            className="ghost-button"
                            disabled={
                              !item.coupon.active ||
                              deactivatingCouponID === item.coupon.id
                            }
                            onClick={() => void handleDeactivateCoupon(item.coupon.id)}
                            type="button"
                          >
                            {deactivatingCouponID === item.coupon.id
                              ? "Deactivating..."
                              : item.coupon.active
                                ? "Deactivate"
                                : "Inactive"}
                          </button>
                        </div>

                        {isExpanded ? (
                          <div className="coupon-card__details">
                            <div className="coupon-share-card">
                              <CouponQRCode
                                alt={`QR code for ${item.coupon.name}`}
                                value={item.coupon.coupon_url ?? ""}
                              />
                              <div className="docs-stack">
                                <div className="secret-inline">
                                  <code>{item.coupon.code}</code>
                                  <CopyButton
                                    label="Copy code"
                                    value={item.coupon.code}
                                  />
                                </div>
                                <div className="secret-inline">
                                  <code>{item.coupon.coupon_url}</code>
                                  <CopyButton
                                    label="Copy link"
                                    value={item.coupon.coupon_url ?? ""}
                                  />
                                </div>
                              </div>
                            </div>

                            <form
                              className="inline-panel"
                              onSubmit={(event) =>
                                void handleBanCouponUser(event, item.coupon.id)
                              }
                            >
                              <label>
                                Ban account by email
                                <input
                                  onChange={(event) =>
                                    setBanEmails((current) => ({
                                      ...current,
                                      [item.coupon.id]: event.target.value,
                                    }))
                                  }
                                  placeholder="member@example.com"
                                  type="email"
                                  value={banEmails[item.coupon.id] ?? ""}
                                />
                              </label>
                              <button
                                className="ghost-button"
                                disabled={
                                  banningCouponID === item.coupon.id ||
                                  !(banEmails[item.coupon.id] ?? "").trim()
                                }
                              >
                                {banningCouponID === item.coupon.id
                                  ? "Banning..."
                                  : "Ban from coupon"}
                              </button>
                            </form>

                            <div className="coupon-monitor-grid">
                              <div className="list-stack coupon-monitor-column">
                                <strong>Redeemers</strong>
                                {item.redeemers.length === 0 ? (
                                  <div className="callout">
                                    Nobody has redeemed or received this coupon yet.
                                  </div>
                                ) : (
                                  item.redeemers.map((redeemer) => (
                                    <div
                                      className="list-item list-item--stacked"
                                      key={redeemer.id}
                                    >
                                      <div className="list-item__main">
                                        <div>
                                          <strong>
                                            {redeemer.account_full_name}
                                          </strong>
                                          <span>{redeemer.account_email}</span>
                                        </div>
                                        <div className="list-item-right">
                                          <strong>{redeemer.status}</strong>
                                          <span>
                                            Until{" "}
                                            {formatDate(redeemer.activated_until)}
                                          </span>
                                        </div>
                                      </div>
                                      <span>
                                        {displayCouponApplicator(redeemer)} / Keys{" "}
                                        {redeemer.used_api_keys}/
                                        {redeemer.granted_api_keys} / SMS{" "}
                                        {redeemer.used_sms}/{redeemer.granted_sms}
                                      </span>
                                      {redeemer.application_note ? (
                                        <span>{redeemer.application_note}</span>
                                      ) : null}
                                    </div>
                                  ))
                                )}
                              </div>

                              <div className="list-stack coupon-monitor-column">
                                <strong>Banned users</strong>
                                {item.banned_users.length === 0 ? (
                                  <div className="callout">
                                    No banned users for this coupon.
                                  </div>
                                ) : (
                                  item.banned_users.map((banned) => (
                                    <div className="list-item" key={banned.account_id}>
                                      <div>
                                        <strong>{banned.account_full_name}</strong>
                                        <span>{banned.account_email}</span>
                                      </div>
                                      <div className="list-item-right">
                                        <strong>Banned</strong>
                                        <span>{formatDate(banned.banned_at)}</span>
                                      </div>
                                    </div>
                                  ))
                                )}
                              </div>
                            </div>
                          </div>
                        ) : null}
                      </article>
                    );
                  })}
                </div>
              </div>
            </div>
          </div>
        </div>
      ) : null}

      {activeTab === "devices" && overview ? (
        <div className="admin-console-grid">
          <aside className="inline-panel">
            <div className="panel-header">
              <div>
                <span className="eyebrow">Device management</span>
                <h3>Register and enrich node inventory</h3>
              </div>
            </div>
            <p className="section-copy">
              Add or update the phone number and carrier for each node without
              changing how live heartbeats and MQTT routing work today.
            </p>
            <form className="form-grid" onSubmit={handleCreateDevice}>
              <label>
                Device ID
                <input
                  onChange={(event) => setNewDeviceID(event.target.value)}
                  placeholder="node-01"
                  value={newDeviceID}
                />
              </label>
              <label>
                Phone number
                <input
                  onChange={(event) => setNewDevicePhone(event.target.value)}
                  placeholder="+254712345678"
                  value={newDevicePhone}
                />
              </label>
              <label>
                Carrier
                <input
                  onChange={(event) => setNewDeviceCarrier(event.target.value)}
                  placeholder="Safaricom"
                  value={newDeviceCarrier}
                />
              </label>
              <button className="primary-button" disabled={creatingDevice}>
                {creatingDevice ? "Saving..." : "Add device"}
              </button>
            </form>
            <div className="callout">
              Manually entered fields stay attached to the node record even
              while the device continues reporting status, signal, and metadata
              the same way it already does.
            </div>
          </aside>

          <div className="admin-detail-stack">
            {deviceFlash ? <div className="callout">{deviceFlash}</div> : null}
            {devicesError ? <div className="callout error">{devicesError}</div> : null}
            {devicesLoading ? (
              <div className="callout">Loading device inventory...</div>
            ) : devices.length === 0 ? (
              <div className="callout">No devices have been registered yet.</div>
            ) : (
              <>
                <div className="list-stack">
                  {devices.map((device) => {
                    const form =
                      deviceForms[device.id] ?? buildDeviceFormState(device);

                    return (
                      <article className="inline-panel" key={device.id}>
                        <div className="panel-header">
                          <div>
                            <span className="eyebrow">Node record</span>
                            <h3>{device.id}</h3>
                          </div>
                          <div className="list-item-right">
                            <strong>{device.status}</strong>
                            <span>
                              Signal {device.signal}
                              {device.last_seen
                                ? ` / ${formatDate(device.last_seen)}`
                                : ""}
                            </span>
                          </div>
                        </div>

                        <div className="metric-grid">
                          <div className="metric-card">
                            <span>Effective number</span>
                            <strong>{device.phone_number || "Not set"}</strong>
                          </div>
                          <div className="metric-card">
                            <span>Configured carrier</span>
                            <strong>{device.carrier || "Not set"}</strong>
                          </div>
                          <div className="metric-card">
                            <span>Reported number</span>
                            <strong>
                              {device.reported_phone_number || "Unknown"}
                            </strong>
                          </div>
                        </div>

                        <form
                          className="form-grid"
                          onSubmit={(event) => {
                            event.preventDefault();
                            void handleSaveDevice(device.id);
                          }}
                        >
                          <label>
                            Managed phone number
                            <input
                              onChange={(event) =>
                                setDeviceForms((current) => ({
                                  ...current,
                                  [device.id]: {
                                    ...form,
                                    phone_number: event.target.value,
                                  },
                                }))
                              }
                              placeholder="+254712345678"
                              value={form.phone_number}
                            />
                          </label>
                          <label>
                            Carrier
                            <input
                              onChange={(event) =>
                                setDeviceForms((current) => ({
                                  ...current,
                                  [device.id]: {
                                    ...form,
                                    carrier: event.target.value,
                                  },
                                }))
                              }
                              placeholder="Safaricom"
                              value={form.carrier}
                            />
                          </label>
                          <div className="inline-form__actions">
                            <button
                              className="primary-button"
                              disabled={savingDeviceID === device.id}
                            >
                              {savingDeviceID === device.id
                                ? "Saving..."
                                : "Save details"}
                            </button>
                          </div>
                        </form>
                      </article>
                    );
                  })}
                </div>

                <div className="inline-panel">
                  <div className="panel-header">
                    <div>
                      <span className="eyebrow">App routing control</span>
                      <h3>Pin apps to nodes on behalf of clients</h3>
                    </div>
                  </div>
                  <p className="section-copy">
                    Clients can view their routing state, but only admins can
                    pin an app to a specific node. Clearing the pin returns the
                    app to automatic routing.
                  </p>
                  {appRoutingLoading ? (
                    <div className="callout">Loading app routing inventory...</div>
                  ) : appRouting.length === 0 ? (
                    <div className="callout">No apps found yet.</div>
                  ) : (
                    <div className="list-stack">
                      {appRouting.map((item) => {
                        const form =
                          appRoutingForms[item.app_id] ??
                          buildAppRoutingFormState(item);

                        return (
                          <article className="list-item list-item--stacked" key={item.app_id}>
                            <div className="list-item__main">
                              <div>
                                <strong>{item.app_name}</strong>
                                <span>
                                  {item.owner_name || item.owner_email} /{" "}
                                  {item.owner_email}
                                </span>
                              </div>
                              <div className="list-item-right">
                                <strong>
                                  {item.pinned_device_id
                                    ? `Pinned to ${item.pinned_device_id}`
                                    : "Automatic"}
                                </strong>
                                <span>
                                  Queued {item.queued_messages} / Sent{" "}
                                  {item.sent_messages}
                                </span>
                              </div>
                            </div>
                            <div className="metric-grid">
                              <div className="metric-card">
                                <span>App ID</span>
                                <strong>{item.app_id}</strong>
                              </div>
                              <div className="metric-card">
                                <span>Pinned number</span>
                                <strong>
                                  {item.pinned_device_phone_number || "Not pinned"}
                                </strong>
                              </div>
                              <div className="metric-card">
                                <span>Carrier</span>
                                <strong>
                                  {item.pinned_device_carrier || "Automatic"}
                                </strong>
                              </div>
                            </div>
                            <form
                              className="form-grid"
                              onSubmit={(event) => {
                                event.preventDefault();
                                void handleSaveAppRouting(item.app_id);
                              }}
                            >
                              <label>
                                Assigned node
                                <select
                                  onChange={(event) =>
                                    setAppRoutingForms((current) => ({
                                      ...current,
                                      [item.app_id]: {
                                        pinned_device_id: event.target.value,
                                      },
                                    }))
                                  }
                                  value={form.pinned_device_id}
                                >
                                  <option value="">Automatic least-busy routing</option>
                                  {devices.map((device) => (
                                    <option key={device.id} value={device.id}>
                                      {device.id}
                                      {device.phone_number
                                        ? ` / ${device.phone_number}`
                                        : ""}
                                      {device.carrier ? ` / ${device.carrier}` : ""}
                                      {` / ${device.status}`}
                                    </option>
                                  ))}
                                </select>
                              </label>
                              <div className="inline-form__actions">
                                <button
                                  className="primary-button"
                                  disabled={savingAppRoutingID === item.app_id}
                                >
                                  {savingAppRoutingID === item.app_id
                                    ? "Saving..."
                                    : "Save routing"}
                                </button>
                              </div>
                            </form>
                          </article>
                        );
                      })}
                    </div>
                  )}
                </div>
              </>
            )}
          </div>
        </div>
      ) : null}
    </article>
  );
}
