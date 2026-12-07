import type { ApiKeyBillingPlanSummary } from "../types";

export const DEFAULT_API_KEY_BILLING_PLAN = "1_week";

export const FALLBACK_API_KEY_BILLING_PLANS: ApiKeyBillingPlanSummary[] = [
  { code: "1_week", label: "1 week", price_kes: 100 },
  { code: "2_weeks", label: "2 weeks", price_kes: 170 },
  { code: "1_month", label: "1 month", price_kes: 330 },
  { code: "2_months", label: "2 months", price_kes: 600 },
  { code: "4_months", label: "4 months", price_kes: 1150 },
  { code: "6_months", label: "6 months", price_kes: 1700 },
];

export function getApiKeyBillingPlans(plans?: ApiKeyBillingPlanSummary[]) {
  return plans && plans.length > 0 ? plans : FALLBACK_API_KEY_BILLING_PLANS;
}

export function findApiKeyBillingPlan(
  plans: ApiKeyBillingPlanSummary[],
  code?: string | null,
) {
  const normalized = code?.trim().toLowerCase();
  if (!normalized) {
    return plans[0] ?? null;
  }
  return plans.find((plan) => plan.code === normalized) ?? plans[0] ?? null;
}
