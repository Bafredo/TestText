package main

import (
	"context"
	"errors"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func (a *application) handleListAdminUsers(w http.ResponseWriter, r *http.Request) {
	filter := normalizeAdminUserFilter(adminUserFilter{
		Search:           r.URL.Query().Get("search"),
		Role:             r.URL.Query().Get("role"),
		Verification:     r.URL.Query().Get("verification"),
		HasApps:          r.URL.Query().Get("has_apps"),
		CouponState:      r.URL.Query().Get("coupon_state"),
		ActiveWithinDays: parseOptionalInt(r.URL.Query().Get("active_within_days")),
	})

	users, err := a.listAdminUsers(r.Context())
	if err != nil {
		errorJSON(w, http.StatusInternalServerError, "failed to load admin users")
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"users":  filterAdminUsers(users, filter),
		"filter": filter,
	})
}

func (a *application) handleGetAdminUser(w http.ResponseWriter, r *http.Request) {
	accountID, err := uuid.Parse(chi.URLParam(r, "accountID"))
	if err != nil {
		errorJSON(w, http.StatusBadRequest, "invalid account id")
		return
	}

	detail, err := a.loadAdminUserDetail(r.Context(), accountID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			errorJSON(w, http.StatusNotFound, "account not found")
			return
		}
		errorJSON(w, http.StatusInternalServerError, "failed to load account detail")
		return
	}

	writeJSON(w, http.StatusOK, detail)
}

func (a *application) handleAdminEmailUser(w http.ResponseWriter, r *http.Request) {
	accountID, err := uuid.Parse(chi.URLParam(r, "accountID"))
	if err != nil {
		errorJSON(w, http.StatusBadRequest, "invalid account id")
		return
	}

	recipient, err := a.loadAdminEmailRecipient(r.Context(), accountID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			errorJSON(w, http.StatusNotFound, "account not found")
			return
		}
		errorJSON(w, http.StatusInternalServerError, "failed to load account")
		return
	}

	var req adminUserEmailRequest
	if err := readJSON(r, &req); err != nil {
		errorJSON(w, http.StatusBadRequest, err.Error())
		return
	}

	message, err := buildAdminOutreachEmail(recipient.FullName, req.Message)
	if err != nil {
		errorJSON(w, http.StatusBadRequest, err.Error())
		return
	}

	delivery, err := a.sendEmail(recipient.Email, message)
	if err != nil {
		errorJSON(w, http.StatusBadGateway, "failed to deliver admin email")
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"email":    recipient.Email,
		"delivery": delivery,
		"sent":     true,
	})
}

func (a *application) handleAdminBroadcastEmail(w http.ResponseWriter, r *http.Request) {
	var req adminBroadcastEmailRequest
	if err := readJSON(r, &req); err != nil {
		errorJSON(w, http.StatusBadRequest, err.Error())
		return
	}

	req.Filter = normalizeAdminUserFilter(req.Filter)
	if _, err := buildAdminOutreachEmail("DevSMS user", req.Message); err != nil {
		errorJSON(w, http.StatusBadRequest, err.Error())
		return
	}

	users, err := a.listAdminUsers(r.Context())
	if err != nil {
		errorJSON(w, http.StatusInternalServerError, "failed to load admin users")
		return
	}

	recipients := filterAdminUsers(users, req.Filter)
	summary := adminEmailDispatchSummary{
		MatchedCount: recipientsCount(recipients),
		Deliveries:   make([]adminEmailDeliverySummary, 0, len(recipients)),
	}

	for _, recipient := range recipients {
		summary.AttemptedCount++
		message, err := buildAdminOutreachEmail(recipient.FullName, req.Message)
		if err != nil {
			errorJSON(w, http.StatusBadRequest, err.Error())
			return
		}

		delivery, sendErr := a.sendEmail(recipient.Email, message)
		item := adminEmailDeliverySummary{
			Email: recipient.Email,
		}
		if sendErr != nil {
			item.Error = sendErr.Error()
		} else {
			item.Delivery = delivery
			summary.DeliveredCount++
		}
		summary.Deliveries = append(summary.Deliveries, item)
	}

	writeJSON(w, http.StatusOK, summary)
}

func (a *application) loadAdminEmailRecipient(ctx context.Context, accountID uuid.UUID) (adminUserSummary, error) {
	var item adminUserSummary
	err := a.db.QueryRow(ctx, `
		SELECT id, email, full_name, email_verified, created_at
		FROM accounts
		WHERE id = $1
	`, accountID).Scan(&item.ID, &item.Email, &item.FullName, &item.EmailVerified, &item.CreatedAt)
	if err != nil {
		return adminUserSummary{}, err
	}
	item.IsAdmin = a.isAdminEmail(item.Email)
	createdAt := item.CreatedAt
	item.LastActivityAt = &createdAt
	return item, nil
}

func (a *application) loadAdminUserDetail(ctx context.Context, accountID uuid.UUID) (adminUserDetail, error) {
	users, err := a.listAdminUsers(ctx)
	if err != nil {
		return adminUserDetail{}, err
	}

	var detail adminUserDetail
	found := false
	for _, user := range users {
		if user.ID == accountID {
			detail.User = user
			found = true
			break
		}
	}
	if !found {
		return adminUserDetail{}, pgx.ErrNoRows
	}

	rows, err := a.db.Query(ctx, `
		SELECT
			ap.id,
			ap.name,
			am.role,
			COALESCE(aw.balance_kes, 0)::numeric,
			COALESCE((SELECT COUNT(*) FROM messages m WHERE m.app_id = ap.id), 0),
			COALESCE((SELECT COUNT(*) FROM messages m WHERE m.app_id = ap.id AND m.status = 'queued'), 0),
			COALESCE((SELECT COUNT(*) FROM messages m WHERE m.app_id = ap.id AND m.status = 'sent'), 0),
			COALESCE((SELECT COUNT(*) FROM api_keys ak WHERE ak.app_id = ap.id AND ak.status = 'active'), 0),
			(SELECT MAX(COALESCE(m.updated_at, m.created_at)) FROM messages m WHERE m.app_id = ap.id)
		FROM app_members am
		INNER JOIN apps ap ON ap.id = am.app_id
		LEFT JOIN app_wallets aw ON aw.app_id = ap.id
		WHERE am.account_id = $1
		ORDER BY COALESCE((SELECT MAX(COALESCE(m.updated_at, m.created_at)) FROM messages m WHERE m.app_id = ap.id), ap.created_at) DESC
	`, accountID)
	if err != nil {
		return adminUserDetail{}, err
	}
	defer rows.Close()

	detail.Apps = make([]dashboardAppSummary, 0)
	for rows.Next() {
		var item dashboardAppSummary
		if err := rows.Scan(
			&item.AppID,
			&item.Name,
			&item.Role,
			&item.WalletBalanceKES,
			&item.TotalMessages,
			&item.QueuedMessages,
			&item.SuccessfulMessages,
			&item.ActiveAPIKeys,
			&item.LastActivityAt,
		); err != nil {
			return adminUserDetail{}, err
		}
		detail.Apps = append(detail.Apps, item)
	}
	if err := rows.Err(); err != nil {
		return adminUserDetail{}, err
	}

	keyRows, err := a.db.Query(ctx, `
		SELECT
			id,
			name,
			key_prefix,
			status,
			COALESCE(encrypted_secret, '') <> '',
			weekly_price_kes,
			COALESCE(billing_plan, $2),
			expires_at,
			created_at
		FROM api_keys
		WHERE created_by = $1
		ORDER BY created_at DESC
		LIMIT 12
	`, accountID, defaultAPIKeyBillingPlanCode)
	if err != nil {
		return adminUserDetail{}, err
	}
	defer keyRows.Close()

	detail.APIKeys = make([]apiKeySummary, 0)
	for keyRows.Next() {
		var item apiKeySummary
		if err := keyRows.Scan(
			&item.ID,
			&item.Name,
			&item.KeyPrefix,
			&item.Status,
			&item.RevealAvailable,
			&item.WeeklyPriceKES,
			&item.BillingPlan,
			&item.ExpiresAt,
			&item.CreatedAt,
		); err != nil {
			return adminUserDetail{}, err
		}
		hydrateAPIKeySummary(&item)
		detail.APIKeys = append(detail.APIKeys, item)
	}
	if err := keyRows.Err(); err != nil {
		return adminUserDetail{}, err
	}

	paymentRows, err := a.db.Query(ctx, `
		SELECT id, provider, purpose, status, amount_kes, phone_number, checkout_request_id,
		       receipt_number, raw_request, raw_callback, created_at, updated_at
		FROM payments
		WHERE initiated_by = $1
		ORDER BY created_at DESC
		LIMIT 12
	`, accountID)
	if err != nil {
		return adminUserDetail{}, err
	}
	defer paymentRows.Close()
	detail.RecentPayments, err = scanPayments(paymentRows)
	if err != nil {
		return adminUserDetail{}, err
	}

	detail.RecentMessages, err = a.listMessagesForAccount(ctx, accountID, 12)
	if err != nil {
		return adminUserDetail{}, err
	}
	detail.RecentRefills, err = a.listWalletTransactionsForAccount(ctx, accountID, 12)
	if err != nil {
		return adminUserDetail{}, err
	}
	detail.RecentCoupons, err = a.listCouponRedemptionsForAccount(ctx, accountID)
	if err != nil {
		return adminUserDetail{}, err
	}
	if len(detail.RecentCoupons) > 12 {
		detail.RecentCoupons = detail.RecentCoupons[:12]
	}
	detail.SupportIssues, err = a.listSupportIssuesForAccount(ctx, accountID, 12)
	if err != nil {
		return adminUserDetail{}, err
	}

	return detail, nil
}

func (a *application) listAdminUsers(ctx context.Context) ([]adminUserSummary, error) {
	rows, err := a.db.Query(ctx, `
		SELECT id, email, full_name, email_verified, created_at
		FROM accounts
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	byID := make(map[uuid.UUID]*adminUserSummary)
	for rows.Next() {
		var item adminUserSummary
		if err := rows.Scan(&item.ID, &item.Email, &item.FullName, &item.EmailVerified, &item.CreatedAt); err != nil {
			return nil, err
		}
		item.IsAdmin = a.isAdminEmail(item.Email)
		item.LastActivityAt = cloneTime(item.CreatedAt)
		byID[item.ID] = &item
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	if err := applyAdminUserAppMembershipStats(ctx, a, byID); err != nil {
		return nil, err
	}
	if err := applyAdminUserOwnedAppStats(ctx, a, byID); err != nil {
		return nil, err
	}
	if err := applyAdminUserAPIKeyStats(ctx, a, byID); err != nil {
		return nil, err
	}
	if err := applyAdminUserPaymentStats(ctx, a, byID); err != nil {
		return nil, err
	}
	if err := applyAdminUserCouponStats(ctx, a, byID); err != nil {
		return nil, err
	}
	if err := applyAdminUserMessageStats(ctx, a, byID); err != nil {
		return nil, err
	}
	if err := applyAdminUserSupportStats(ctx, a, byID); err != nil {
		return nil, err
	}

	items := make([]adminUserSummary, 0, len(byID))
	for _, item := range byID {
		item.TotalPaymentsKES = roundMoney(item.TotalPaymentsKES)
		item.WalletRefillsKES = roundMoney(item.WalletRefillsKES)
		items = append(items, *item)
	}

	sort.SliceStable(items, func(i, j int) bool {
		return compareTimePtrDesc(items[i].LastActivityAt, items[j].LastActivityAt, items[i].CreatedAt, items[j].CreatedAt)
	})
	return items, nil
}

func applyAdminUserAppMembershipStats(ctx context.Context, a *application, byID map[uuid.UUID]*adminUserSummary) error {
	rows, err := a.db.Query(ctx, `
		SELECT account_id, COUNT(*), MAX(created_at)
		FROM app_members
		GROUP BY account_id
	`)
	if err != nil {
		return err
	}
	defer rows.Close()

	for rows.Next() {
		var accountID uuid.UUID
		var count int
		var lastAt time.Time
		if err := rows.Scan(&accountID, &count, &lastAt); err != nil {
			return err
		}
		if item, ok := byID[accountID]; ok {
			item.AppCount = count
			bumpLatest(&item.LastActivityAt, &lastAt)
		}
	}
	return rows.Err()
}

func applyAdminUserOwnedAppStats(ctx context.Context, a *application, byID map[uuid.UUID]*adminUserSummary) error {
	rows, err := a.db.Query(ctx, `
		SELECT
			ap.owner_account_id,
			COUNT(DISTINCT ap.id),
			COALESCE(COUNT(m.id) FILTER (WHERE m.status = 'sent'), 0),
			MAX(COALESCE(m.created_at, ap.created_at))
		FROM apps ap
		LEFT JOIN messages m ON m.app_id = ap.id
		GROUP BY ap.owner_account_id
	`)
	if err != nil {
		return err
	}
	defer rows.Close()

	for rows.Next() {
		var accountID uuid.UUID
		var count int
		var sentCount int
		var lastAt time.Time
		if err := rows.Scan(&accountID, &count, &sentCount, &lastAt); err != nil {
			return err
		}
		if item, ok := byID[accountID]; ok {
			item.OwnedAppCount = count
			item.OwnedAppSentMessageCount = sentCount
			if item.AppCount < count {
				item.AppCount = count
			}
			bumpLatest(&item.LastActivityAt, &lastAt)
		}
	}
	return rows.Err()
}

func applyAdminUserAPIKeyStats(ctx context.Context, a *application, byID map[uuid.UUID]*adminUserSummary) error {
	rows, err := a.db.Query(ctx, `
		SELECT created_by, COUNT(*), COUNT(*) FILTER (WHERE status = 'active'), MAX(created_at)
		FROM api_keys
		GROUP BY created_by
	`)
	if err != nil {
		return err
	}
	defer rows.Close()

	for rows.Next() {
		var accountID uuid.UUID
		var totalCount int
		var activeCount int
		var lastAt time.Time
		if err := rows.Scan(&accountID, &totalCount, &activeCount, &lastAt); err != nil {
			return err
		}
		if item, ok := byID[accountID]; ok {
			item.TotalAPIKeys = totalCount
			item.ActiveAPIKeys = activeCount
			bumpLatest(&item.LastActivityAt, &lastAt)
		}
	}
	return rows.Err()
}

func applyAdminUserPaymentStats(ctx context.Context, a *application, byID map[uuid.UUID]*adminUserSummary) error {
	rows, err := a.db.Query(ctx, `
		SELECT
			initiated_by,
			COUNT(*),
			COUNT(*) FILTER (WHERE status = 'succeeded'),
			COALESCE(SUM(amount_kes), 0)::numeric,
			COALESCE(SUM(amount_kes) FILTER (WHERE purpose = 'wallet_topup' AND status = 'succeeded'), 0)::numeric,
			MAX(created_at)
		FROM payments
		GROUP BY initiated_by
	`)
	if err != nil {
		return err
	}
	defer rows.Close()

	for rows.Next() {
		var accountID uuid.UUID
		var paymentCount int
		var succeededCount int
		var totalPayments float64
		var walletRefills float64
		var lastAt time.Time
		if err := rows.Scan(&accountID, &paymentCount, &succeededCount, &totalPayments, &walletRefills, &lastAt); err != nil {
			return err
		}
		if item, ok := byID[accountID]; ok {
			item.PaymentCount = paymentCount
			item.SucceededPaymentCount = succeededCount
			item.TotalPaymentsKES = totalPayments
			item.WalletRefillsKES = walletRefills
			item.LastPaymentAt = cloneTime(lastAt)
			bumpLatest(&item.LastActivityAt, &lastAt)
		}
	}
	return rows.Err()
}

func applyAdminUserCouponStats(ctx context.Context, a *application, byID map[uuid.UUID]*adminUserSummary) error {
	rows, err := a.db.Query(ctx, `
		SELECT account_id, COUNT(*), MAX(redeemed_at)
		FROM coupon_redemptions
		GROUP BY account_id
	`)
	if err != nil {
		return err
	}
	defer rows.Close()

	for rows.Next() {
		var accountID uuid.UUID
		var count int
		var lastAt time.Time
		if err := rows.Scan(&accountID, &count, &lastAt); err != nil {
			return err
		}
		if item, ok := byID[accountID]; ok {
			item.CouponRedemptions = count
			item.LastCouponAt = cloneTime(lastAt)
			bumpLatest(&item.LastActivityAt, &lastAt)
		}
	}
	return rows.Err()
}

func applyAdminUserMessageStats(ctx context.Context, a *application, byID map[uuid.UUID]*adminUserSummary) error {
	rows, err := a.db.Query(ctx, `
		SELECT
			ak.created_by,
			COUNT(*),
			COUNT(*) FILTER (WHERE m.status = 'sent'),
			COUNT(*) FILTER (WHERE m.status = 'failed'),
			MAX(m.created_at)
		FROM messages m
		INNER JOIN api_keys ak ON ak.id = m.api_key_id
		GROUP BY ak.created_by
	`)
	if err != nil {
		return err
	}
	defer rows.Close()

	for rows.Next() {
		var accountID uuid.UUID
		var count int
		var sentCount int
		var failedCount int
		var lastAt time.Time
		if err := rows.Scan(&accountID, &count, &sentCount, &failedCount, &lastAt); err != nil {
			return err
		}
		if item, ok := byID[accountID]; ok {
			item.MessageCount = count
			item.SentMessageCount = sentCount
			item.FailedMessageCount = failedCount
			item.LastMessageAt = cloneTime(lastAt)
			bumpLatest(&item.LastActivityAt, &lastAt)
		}
	}
	return rows.Err()
}

func normalizeAdminUserFilter(filter adminUserFilter) adminUserFilter {
	filter.Search = strings.TrimSpace(strings.ToLower(filter.Search))
	filter.Role = normalizeFilterEnum(filter.Role, "any", "admin", "user")
	filter.Verification = normalizeFilterEnum(filter.Verification, "any", "verified", "unverified")
	filter.HasApps = normalizeFilterEnum(filter.HasApps, "any", "yes", "no")
	filter.CouponState = normalizeFilterEnum(filter.CouponState, "any", "redeemed", "none")
	if filter.ActiveWithinDays < 0 {
		filter.ActiveWithinDays = 0
	}
	return filter
}

func filterAdminUsers(users []adminUserSummary, filter adminUserFilter) []adminUserSummary {
	if filter.Search == "" &&
		filter.Role == "any" &&
		filter.Verification == "any" &&
		filter.HasApps == "any" &&
		filter.CouponState == "any" &&
		filter.ActiveWithinDays == 0 {
		return users
	}

	now := time.Now().UTC()
	filtered := make([]adminUserSummary, 0, len(users))
	for _, item := range users {
		if filter.Search != "" {
			searchable := strings.ToLower(item.Email + " " + item.FullName)
			if !strings.Contains(searchable, filter.Search) {
				continue
			}
		}
		if filter.Role == "admin" && !item.IsAdmin {
			continue
		}
		if filter.Role == "user" && item.IsAdmin {
			continue
		}
		if filter.Verification == "verified" && !item.EmailVerified {
			continue
		}
		if filter.Verification == "unverified" && item.EmailVerified {
			continue
		}
		if filter.HasApps == "yes" && item.AppCount == 0 {
			continue
		}
		if filter.HasApps == "no" && item.AppCount > 0 {
			continue
		}
		if filter.CouponState == "redeemed" && item.CouponRedemptions == 0 {
			continue
		}
		if filter.CouponState == "none" && item.CouponRedemptions > 0 {
			continue
		}
		if filter.ActiveWithinDays > 0 {
			if item.LastActivityAt == nil {
				continue
			}
			cutoff := now.Add(-time.Duration(filter.ActiveWithinDays) * 24 * time.Hour)
			if item.LastActivityAt.Before(cutoff) {
				continue
			}
		}
		filtered = append(filtered, item)
	}
	return filtered
}

func normalizeFilterEnum(value string, fallback string, allowed ...string) string {
	value = strings.TrimSpace(strings.ToLower(value))
	if value == "" {
		return fallback
	}
	for _, item := range allowed {
		if value == item {
			return value
		}
	}
	return fallback
}

func parseOptionalInt(raw string) int {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return 0
	}
	value, err := strconv.Atoi(raw)
	if err != nil {
		return 0
	}
	return value
}

func cloneTime(value time.Time) *time.Time {
	copy := value
	return &copy
}

func bumpLatest(current **time.Time, candidate *time.Time) {
	if candidate == nil {
		return
	}
	if *current == nil || candidate.After(**current) {
		*current = cloneTime(*candidate)
	}
}

func compareTimePtrDesc(left, right *time.Time, fallbackLeft, fallbackRight time.Time) bool {
	switch {
	case left == nil && right == nil:
		return fallbackLeft.After(fallbackRight)
	case left == nil:
		return false
	case right == nil:
		return true
	case left.Equal(*right):
		return fallbackLeft.After(fallbackRight)
	default:
		return left.After(*right)
	}
}

func recipientsCount(items []adminUserSummary) int {
	return len(items)
}
