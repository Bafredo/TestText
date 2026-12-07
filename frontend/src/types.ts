export interface Account {
  id: string;
  email: string;
  full_name: string;
  is_admin: boolean;
  created_at: string;
}

export interface AppTopics {
  rest_send: string;
  rest_messages: string;
  mqtt_publish: string;
  mqtt_events: string;
  device_commands: string;
}

export interface AppMember {
  account_id: string;
  email: string;
  full_name: string;
  role: string;
  created_at: string;
}

export interface AppRecord {
  id: string;
  name: string;
  owner_account_id: string;
  pinned_device_id?: string;
  created_at: string;
  role?: string;
  topics: AppTopics;
  members?: AppMember[];
}

export interface OnboardingAPIKey {
  id: string;
  name: string;
  key_prefix: string;
  plain_key: string;
  billing_plan: string;
  billing_label: string;
  price_kes: number;
  expires_at?: string;
  created_at: string;
}

export interface OnboardingBootstrapResponse {
  needs_onboarding: boolean;
  completed_at?: string;
  granted_at?: string;
  starter_app?: AppRecord;
  wallet?: WalletSummary;
  api_key?: OnboardingAPIKey;
  starter_credit_kes: number;
  estimated_sms_allowance: number;
  suggested_recipient: string;
  suggested_message: string;
  total_outbound_messages: number;
}

export interface Invitation {
  id: string;
  app_id: string;
  app_name?: string;
  email: string;
  role: string;
  token: string;
  status: string;
  expires_at: string;
  created_at: string;
}

export interface Coupon {
  id: string;
  name: string;
  code: string;
  token?: string;
  max_active_hours: number;
  api_key_allowance: number;
  sms_allowance: number;
  active: boolean;
  coupon_url?: string;
  created_at: string;
  updated_at: string;
  deactivated_at?: string;
}

export interface CouponRedemption {
  id: string;
  coupon_id: string;
  coupon_name: string;
  coupon_code: string;
  account_id: string;
  account_email: string;
  account_full_name: string;
  redeemed_at: string;
  activated_until: string;
  granted_api_keys: number;
  used_api_keys: number;
  remaining_api_keys: number;
  granted_sms: number;
  used_sms: number;
  remaining_sms: number;
  status: string;
  banned: boolean;
  last_utilized_at?: string;
  application_method: string;
  applied_by?: string;
  applied_by_email?: string;
  application_note?: string;
}

export interface CouponBan {
  coupon_id: string;
  account_id: string;
  account_email: string;
  account_full_name: string;
  banned_at: string;
}

export interface AdminCoupon {
  coupon: Coupon;
  redeemer_count: number;
  active_redeemer_count: number;
  redeemers: CouponRedemption[];
  banned_users: CouponBan[];
}

export interface CouponAudienceFieldOption {
  value: string;
  label: string;
}

export interface CouponAudienceField {
  key: string;
  label: string;
  category: string;
  value_type: string;
  operators: string[];
  options?: CouponAudienceFieldOption[];
  description?: string;
}

export interface CouponAudienceCriterion {
  field: string;
  operator: string;
  value?: string;
  secondary_value?: string;
  values?: string[];
}

export interface CouponAudienceOptionsResponse {
  fields: CouponAudienceField[];
  match_modes: CouponAudienceFieldOption[];
}

export interface CouponApplicationRecipient {
  account_id: string;
  email: string;
  full_name: string;
  health_state: string;
  created_at: string;
  last_activity_at?: string;
}

export interface CouponApplicationPreview {
  coupon: Coupon;
  matched_count: number;
  direct_match_count: number;
  criteria_match_count: number;
  eligible_count: number;
  existing_count: number;
  banned_count: number;
  sample: CouponApplicationRecipient[];
}

export interface CouponApplicationDelivery {
  account_id: string;
  email: string;
  full_name: string;
  redemption_id?: string;
  status: string;
  delivery?: string;
  error?: string;
}

export interface CouponApplicationResult {
  coupon: Coupon;
  matched_count: number;
  direct_match_count: number;
  criteria_match_count: number;
  applied_count: number;
  existing_count: number;
  banned_count: number;
  delivered_count: number;
  note?: string;
  applications: CouponApplicationDelivery[];
}

export interface PaymentSummary {
  id: string;
  provider: string;
  purpose: string;
  status: string;
  amount_kes: number;
  phone_number: string;
  receipt_number?: string;
  created_at: string;
  updated_at: string;
}

export interface MessageSummary {
  id: string;
  app_id?: string;
  api_key_id?: string;
  direction: string;
  to_number?: string;
  from_number?: string;
  from_device?: string;
  correlation_id?: string;
  message: string;
  status: string;
  source: string;
  error_text?: string;
  provider_reference?: string;
  created_at: string;
  updated_at: string;
}

export interface MessageEventSummary {
  id: string;
  message_id: string;
  app_id?: string;
  event: string;
  status: string;
  detail?: Record<string, unknown>;
  created_at: string;
}

export interface SupportIssueSummary {
  id: string;
  account_id?: string;
  app_id?: string;
  message_id?: string;
  account_email?: string;
  app_name?: string;
  category: string;
  priority: string;
  status: string;
  assigned_team: string;
  summary: string;
  description: string;
  root_cause?: string;
  resolution_notes?: string;
  created_by: string;
  created_by_email?: string;
  updated_by?: string;
  updated_by_email?: string;
  created_at: string;
  updated_at: string;
  resolved_at?: string;
}

export interface MessageTraceSummary {
  message: MessageSummary;
  events: MessageEventSummary[];
  support_issues?: SupportIssueSummary[];
}

export interface ApiKeySummary {
  id: string;
  name: string;
  key_prefix: string;
  status: string;
  reveal_available?: boolean;
  billing_plan: string;
  billing_label: string;
  price_kes: number;
  weekly_price_kes: number;
  expires_at?: string;
  created_at: string;
}

export interface ApiKeyBillingPlanSummary {
  code: string;
  label: string;
  price_kes: number;
}

export interface WalletSummary {
  balance_kes: number;
}

export interface WalletTransactionSummary {
  id: string;
  payment_id?: string;
  type: string;
  amount_kes: number;
  balance_after_kes: number;
  created_at: string;
}

export interface DashboardAppSummary {
  app_id: string;
  name: string;
  role: string;
  wallet_balance_kes: number;
  total_messages: number;
  queued_messages: number;
  successful_messages: number;
  active_api_keys: number;
  last_activity_at?: string;
}

export interface DashboardOverview {
  account: Account;
  totals: Record<string, number>;
  app_summaries: DashboardAppSummary[];
  recent_payments: PaymentSummary[];
  recent_messages: MessageSummary[];
  recent_wallet_refills: WalletTransactionSummary[];
  pending_invitations: Invitation[];
}

export interface AppOverview {
  app: AppRecord;
  wallet: WalletSummary;
  stats: Record<string, number>;
  status_breakdown: Record<string, number>;
  pinned_device?: DeviceAdminSummary;
  recent_messages: MessageSummary[];
  recent_payments: PaymentSummary[];
  recent_wallet_refills: WalletTransactionSummary[];
  api_keys: ApiKeySummary[];
  api_key_plans: ApiKeyBillingPlanSummary[];
}

export interface DeviceAdminSummary {
  id: string;
  phone_number?: string;
  reported_phone_number?: string;
  configured_phone_number?: string;
  carrier?: string;
  status: string;
  signal: number;
  last_seen?: string;
}

export interface AdminAppRoutingSummary {
  app_id: string;
  app_name: string;
  owner_email: string;
  owner_name: string;
  pinned_device_id?: string;
  pinned_device_phone_number?: string;
  pinned_device_carrier?: string;
  queued_messages: number;
  sent_messages: number;
  last_activity_at?: string;
}

export interface AdminOverview {
  totals: Record<string, number>;
  revenue: Record<string, number>;
  sms_utilization: Record<string, number>;
  operational_kpis: Record<string, number>;
  issue_breakdown: Record<string, number>;
  top_client_risks: AdminUserSummary[];
  open_issues: SupportIssueSummary[];
  recent_payments: PaymentSummary[];
  recent_messages: MessageSummary[];
  recent_refills: WalletTransactionSummary[];
  recent_devices: DeviceAdminSummary[];
}

export interface AdminUserSummary {
  id: string;
  email: string;
  full_name: string;
  is_admin: boolean;
  email_verified: boolean;
  created_at: string;
  app_count: number;
  owned_app_count: number;
  owned_app_sent_message_count: number;
  total_api_keys: number;
  active_api_keys: number;
  payment_count: number;
  succeeded_payment_count: number;
  total_payments_kes: number;
  wallet_refills_kes: number;
  coupon_redemptions: number;
  message_count: number;
  sent_message_count: number;
  failed_message_count: number;
  open_issue_count: number;
  resolved_issue_count: number;
  message_success_rate: number;
  health_score: number;
  health_state: string;
  last_message_at?: string;
  last_payment_at?: string;
  last_coupon_at?: string;
  last_activity_at?: string;
}

export interface AdminUserDetail {
  user: AdminUserSummary;
  apps: DashboardAppSummary[];
  recent_payments: PaymentSummary[];
  recent_messages: MessageSummary[];
  recent_refills: WalletTransactionSummary[];
  api_keys: ApiKeySummary[];
  recent_coupons: CouponRedemption[];
  support_issues: SupportIssueSummary[];
}

export interface AdminUserFilter {
  search: string;
  role: string;
  verification: string;
  has_apps: string;
  coupon_state: string;
  active_within_days: number;
}

export interface AdminEmailComposer {
  template: string;
  subject: string;
  body: string;
  data: Record<string, string>;
}

export interface SupportIssueFilter {
  status: string;
  category: string;
  priority: string;
  search: string;
}

export interface SupportIssueCreateRequest {
  account_id?: string;
  app_id?: string;
  message_id?: string;
  category: string;
  priority: string;
  status: string;
  assigned_team: string;
  summary: string;
  description: string;
}

export interface SupportIssueUpdateRequest {
  category: string;
  priority: string;
  status: string;
  assigned_team: string;
  summary: string;
  description: string;
  root_cause?: string;
  resolution_notes?: string;
}

export interface AdminEmailDeliverySummary {
  email: string;
  delivery?: string;
  error?: string;
}

export interface AdminEmailDispatchSummary {
  matched_count: number;
  attempted_count: number;
  delivered_count: number;
  deliveries: AdminEmailDeliverySummary[];
}

export interface AuthResponse {
  account: Account;
  token: string;
}

export interface RegistrationStartResponse {
  pending_registration: boolean;
  email: string;
  delivery: string;
}
