package main

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func (a *application) authenticateAPIKey(ctx context.Context, plain string) (apiKeyContext, error) {
	var keyCtx apiKeyContext
	var status string

	err := a.db.QueryRow(ctx, `
		SELECT k.id, k.app_id, a.name, k.name, k.created_by, COALESCE(k.expires_at, NOW()), k.status, k.coupon_redemption_id
		FROM api_keys k
		INNER JOIN apps a ON a.id = k.app_id
		WHERE k.key_hash = $1
	`, hashAPIKey(strings.TrimSpace(plain))).Scan(
		&keyCtx.ID,
		&keyCtx.AppID,
		&keyCtx.AppName,
		&keyCtx.KeyName,
		&keyCtx.CreatedByAccountID,
		&keyCtx.ExpiresAt,
		&status,
		&keyCtx.CouponRedemptionID,
	)
	if err != nil {
		return apiKeyContext{}, err
	}

	if keyCtx.ExpiresAt.Before(time.Now().UTC()) && status == "active" {
		if _, updateErr := a.db.Exec(ctx, `
			UPDATE api_keys
			SET status = 'expired'
			WHERE id = $1 AND status = 'active'
		`, keyCtx.ID); updateErr != nil {
			return apiKeyContext{}, updateErr
		}
		status = "expired"
	}

	if status != "active" {
		return apiKeyContext{}, fmt.Errorf("api key inactive: %s", status)
	}
	if keyCtx.CouponRedemptionID != nil {
		if err := a.validateCouponRedemptionForAPIKey(ctx, *keyCtx.CouponRedemptionID); err != nil {
			return apiKeyContext{}, err
		}
	}

	return keyCtx, nil
}

func (a *application) appRole(ctx context.Context, appID, accountID uuid.UUID) (string, error) {
	var role string
	err := a.db.QueryRow(ctx, `
		SELECT role
		FROM app_members
		WHERE app_id = $1 AND account_id = $2
	`, appID, accountID).Scan(&role)
	return role, err
}

func (a *application) requireAppOwner(ctx context.Context, appID, accountID uuid.UUID) (bool, error) {
	role, err := a.appRole(ctx, appID, accountID)
	if err != nil {
		return false, err
	}
	return role == "owner", nil
}

func (a *application) requireAppMember(ctx context.Context, appID, accountID uuid.UUID) (bool, error) {
	_, err := a.appRole(ctx, appID, accountID)
	if err != nil {
		return false, err
	}
	return true, nil
}

func (a *application) emailHasAccount(ctx context.Context, email string) (bool, error) {
	var exists bool
	err := a.db.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM accounts WHERE email = $1)`, strings.TrimSpace(strings.ToLower(email))).Scan(&exists)
	return exists, err
}

func (a *application) listInvitationsForEmail(ctx context.Context, email string) ([]invitation, error) {
	rows, err := a.db.Query(ctx, `
		SELECT ai.id, ai.app_id, ai.email, ai.role, ai.token, ai.status, a.name, ai.expires_at, ai.created_at
		FROM app_invitations ai
		INNER JOIN apps a ON a.id = ai.app_id
		WHERE LOWER(ai.email) = LOWER($1) AND ai.status = 'pending' AND ai.expires_at > NOW()
		ORDER BY ai.created_at DESC
	`, email)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := make([]invitation, 0)
	for rows.Next() {
		var item invitation
		if err := rows.Scan(&item.ID, &item.AppID, &item.Email, &item.Role, &item.Token, &item.Status, &item.AppName, &item.ExpiresAt, &item.CreatedAt); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (a *application) loadInvitationByToken(ctx context.Context, token string) (invitation, bool, error) {
	var item invitation
	err := a.db.QueryRow(ctx, `
		SELECT ai.id, ai.app_id, ai.email, ai.role, ai.token, ai.status, a.name, ai.expires_at, ai.created_at
		FROM app_invitations ai
		INNER JOIN apps a ON a.id = ai.app_id
		WHERE ai.token = $1
	`, token).Scan(&item.ID, &item.AppID, &item.Email, &item.Role, &item.Token, &item.Status, &item.AppName, &item.ExpiresAt, &item.CreatedAt)
	if err != nil {
		return invitation{}, false, err
	}
	registered, err := a.emailHasAccount(ctx, item.Email)
	return item, registered, err
}

func (a *application) loadAppRecord(ctx context.Context, appID, accountID uuid.UUID) (appRecord, error) {
	role, err := a.appRole(ctx, appID, accountID)
	if err != nil {
		return appRecord{}, err
	}

	var app appRecord
	app.Owner = &account{}
	err = a.db.QueryRow(ctx, `
		SELECT a.id, a.name, a.webhook_url, a.owner_account_id, a.pinned_device_id, a.created_at,
		       o.id, o.email, o.full_name, o.created_at
		FROM apps a
		INNER JOIN accounts o ON o.id = a.owner_account_id
		WHERE a.id = $1
	`, appID).Scan(
		&app.ID, &app.Name, &app.Webhook, &app.OwnerID, &app.PinnedDeviceID, &app.CreatedAt,
		&app.Owner.ID, &app.Owner.Email, &app.Owner.FullName, &app.Owner.CreatedAt,
	)
	if err != nil {
		return appRecord{}, err
	}
	app.Owner.IsAdmin = a.isAdminEmail(app.Owner.Email)
	app.Role = role
	app.Topics = a.buildTopics(appID)
	return app, nil
}

func (a *application) getWalletSummary(ctx context.Context, appID uuid.UUID) (walletSummary, error) {
	var wallet walletSummary
	err := a.db.QueryRow(ctx, `
		SELECT COALESCE(balance_kes, 0)
		FROM app_wallets
		WHERE app_id = $1
	`, appID).Scan(&wallet.BalanceKES)
	if err != nil {
		return walletSummary{}, err
	}
	return wallet, nil
}

func (a *application) getAppStats(ctx context.Context, appID uuid.UUID) (map[string]int, map[string]int, error) {
	stats := map[string]int{}
	var outbound, inbound, queued, dispatching, sent, failed, received int64
	var activeKeys, successfulPayments int64
	err := a.db.QueryRow(ctx, `
		SELECT
			COALESCE(COUNT(*) FILTER (WHERE direction = 'outbound'), 0),
			COALESCE(COUNT(*) FILTER (WHERE direction = 'inbound'), 0),
			COALESCE(COUNT(*) FILTER (WHERE status = 'queued'), 0),
			COALESCE(COUNT(*) FILTER (WHERE status = 'dispatching'), 0),
			COALESCE(COUNT(*) FILTER (WHERE status = 'sent'), 0),
			COALESCE(COUNT(*) FILTER (WHERE status = 'failed'), 0),
			COALESCE(COUNT(*) FILTER (WHERE status = 'received'), 0),
			(SELECT COUNT(*) FROM api_keys WHERE app_id = $1 AND status = 'active'),
			(SELECT COUNT(*) FROM payments WHERE app_id = $1 AND status = 'succeeded')
		FROM messages
		WHERE app_id = $1
	`, appID).Scan(
		&outbound,
		&inbound,
		&queued,
		&dispatching,
		&sent,
		&failed,
		&received,
		&activeKeys,
		&successfulPayments,
	)
	if err != nil {
		return nil, nil, err
	}
	stats["outbound_messages"] = int(outbound)
	stats["inbound_messages"] = int(inbound)
	stats["queued_messages"] = int(queued)
	stats["dispatching_messages"] = int(dispatching)
	stats["sent_messages"] = int(sent)
	stats["failed_messages"] = int(failed)
	stats["received_messages"] = int(received)
	stats["active_api_keys"] = int(activeKeys)
	stats["successful_payments"] = int(successfulPayments)
	breakdown := map[string]int{
		"queued":      stats["queued_messages"],
		"dispatching": stats["dispatching_messages"],
		"sent":        stats["sent_messages"],
		"failed":      stats["failed_messages"],
		"received":    stats["received_messages"],
	}
	return stats, breakdown, nil
}

func (a *application) listMessagesForApp(ctx context.Context, appID uuid.UUID, limit int) ([]messageSummary, error) {
	rows, err := a.db.Query(ctx, `
		SELECT id, app_id, api_key_id, direction, to_number, from_number, from_device, correlation_id, message,
		       status, source, error_text, provider_reference, created_at, updated_at
		FROM messages
		WHERE app_id = $1
		ORDER BY created_at DESC
		LIMIT $2
	`, appID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanMessages(rows)
}

func (a *application) listPaymentsForApp(ctx context.Context, appID uuid.UUID, limit int) ([]paymentSummary, error) {
	rows, err := a.db.Query(ctx, `
		SELECT id, provider, purpose, status, amount_kes, phone_number, checkout_request_id,
		       receipt_number, raw_request, raw_callback, created_at, updated_at
		FROM payments
		WHERE app_id = $1
		ORDER BY created_at DESC
		LIMIT $2
	`, appID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanPayments(rows)
}

func (a *application) listAPIKeysForApp(ctx context.Context, appID uuid.UUID) ([]apiKeySummary, error) {
	rows, err := a.db.Query(ctx, `
		SELECT id, name, key_prefix, status, COALESCE(encrypted_secret, '') <> '', weekly_price_kes,
		       COALESCE(billing_plan, $2), expires_at, created_at
		FROM api_keys
		WHERE app_id = $1
		ORDER BY created_at DESC
	`, appID, defaultAPIKeyBillingPlanCode)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	keys := make([]apiKeySummary, 0)
	for rows.Next() {
		var item apiKeySummary
		if err := rows.Scan(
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
			return nil, err
		}
		hydrateAPIKeySummary(&item)
		keys = append(keys, item)
	}
	return keys, rows.Err()
}

func (a *application) listWalletTransactionsForApp(ctx context.Context, appID uuid.UUID, limit int) ([]walletTransactionSummary, error) {
	rows, err := a.db.Query(ctx, `
		SELECT id, payment_id, type, amount_kes, balance_after_kes, created_at
		FROM wallet_transactions
		WHERE app_id = $1
		ORDER BY created_at DESC
		LIMIT $2
	`, appID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanWalletTransactions(rows)
}

func (a *application) listPaymentsForAccount(ctx context.Context, accountID uuid.UUID, limit int) ([]paymentSummary, error) {
	rows, err := a.db.Query(ctx, `
		SELECT p.id, p.provider, p.purpose, p.status, p.amount_kes, p.phone_number, p.checkout_request_id,
		       p.receipt_number, p.raw_request, p.raw_callback, p.created_at, p.updated_at
		FROM payments p
		INNER JOIN app_members am ON am.app_id = p.app_id
		WHERE am.account_id = $1
		ORDER BY p.created_at DESC
		LIMIT $2
	`, accountID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanPayments(rows)
}

func (a *application) listMessagesForAccount(ctx context.Context, accountID uuid.UUID, limit int) ([]messageSummary, error) {
	rows, err := a.db.Query(ctx, `
		SELECT m.id, m.app_id, m.api_key_id, m.direction, m.to_number, m.from_number, m.from_device, m.correlation_id, m.message,
		       m.status, m.source, m.error_text, m.provider_reference, m.created_at, m.updated_at
		FROM messages m
		INNER JOIN app_members am ON am.app_id = m.app_id
		WHERE am.account_id = $1
		ORDER BY m.created_at DESC
		LIMIT $2
	`, accountID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanMessages(rows)
}

func (a *application) listWalletTransactionsForAccount(ctx context.Context, accountID uuid.UUID, limit int) ([]walletTransactionSummary, error) {
	rows, err := a.db.Query(ctx, `
		SELECT wt.id, wt.payment_id, wt.type, wt.amount_kes, wt.balance_after_kes, wt.created_at
		FROM wallet_transactions wt
		INNER JOIN app_members am ON am.app_id = wt.app_id
		WHERE am.account_id = $1
		ORDER BY wt.created_at DESC
		LIMIT $2
	`, accountID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanWalletTransactions(rows)
}

func (a *application) listRecentPayments(ctx context.Context, limit int) ([]paymentSummary, error) {
	rows, err := a.db.Query(ctx, `
		SELECT id, provider, purpose, status, amount_kes, phone_number, checkout_request_id,
		       receipt_number, raw_request, raw_callback, created_at, updated_at
		FROM payments
		ORDER BY created_at DESC
		LIMIT $1
	`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanPayments(rows)
}

func (a *application) listRecentMessages(ctx context.Context, limit int) ([]messageSummary, error) {
	rows, err := a.db.Query(ctx, `
		SELECT id, app_id, api_key_id, direction, to_number, from_number, from_device, correlation_id, message,
		       status, source, error_text, provider_reference, created_at, updated_at
		FROM messages
		ORDER BY created_at DESC
		LIMIT $1
	`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanMessages(rows)
}

func (a *application) listRecentWalletTransactions(ctx context.Context, limit int) ([]walletTransactionSummary, error) {
	rows, err := a.db.Query(ctx, `
		SELECT id, payment_id, type, amount_kes, balance_after_kes, created_at
		FROM wallet_transactions
		ORDER BY created_at DESC
		LIMIT $1
	`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanWalletTransactions(rows)
}

func (a *application) listRecentDevices(ctx context.Context, limit int) ([]deviceAdminSummary, error) {
	return a.listAdminDevices(ctx, limit)
}

func (a *application) listAdminDevices(ctx context.Context, limit int) ([]deviceAdminSummary, error) {
	query := `
		SELECT id,
		       COALESCE(NULLIF(configured_phone_number, ''), NULLIF(phone_number, '')) AS effective_phone_number,
		       NULLIF(phone_number, '') AS reported_phone_number,
		       NULLIF(configured_phone_number, '') AS configured_phone_number,
		       NULLIF(carrier, '') AS carrier,
		       status,
		       signal,
		       last_seen,
		       metadata
		FROM devices
		ORDER BY status = 'online' DESC, last_seen DESC NULLS LAST, created_at DESC, id ASC
	`
	args := []any{}
	if limit > 0 {
		query += "\nLIMIT $1"
		args = append(args, limit)
	}

	rows, err := a.db.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanAdminDevices(rows)
}

func (a *application) loadAdminDevice(ctx context.Context, deviceID string) (deviceAdminSummary, error) {
	rows, err := a.db.Query(ctx, `
		SELECT id,
		       COALESCE(NULLIF(configured_phone_number, ''), NULLIF(phone_number, '')) AS effective_phone_number,
		       NULLIF(phone_number, '') AS reported_phone_number,
		       NULLIF(configured_phone_number, '') AS configured_phone_number,
		       NULLIF(carrier, '') AS carrier,
		       status,
		       signal,
		       last_seen,
		       metadata
		FROM devices
		WHERE id = $1
	`, strings.TrimSpace(deviceID))
	if err != nil {
		return deviceAdminSummary{}, err
	}
	defer rows.Close()

	items, err := scanAdminDevices(rows)
	if err != nil {
		return deviceAdminSummary{}, err
	}
	if len(items) == 0 {
		return deviceAdminSummary{}, pgx.ErrNoRows
	}
	return items[0], nil
}

func (a *application) upsertAdminDevice(ctx context.Context, deviceID, phoneNumber, carrier string) (deviceAdminSummary, error) {
	deviceID = strings.TrimSpace(deviceID)
	if deviceID == "" {
		return deviceAdminSummary{}, fmt.Errorf("device id is required")
	}

	_, err := a.db.Exec(ctx, `
		INSERT INTO devices (id, configured_phone_number, carrier, status, signal, metadata, created_at)
		VALUES ($1, NULLIF($2, ''), NULLIF($3, ''), 'offline', 0, '{}'::jsonb, NOW())
		ON CONFLICT (id) DO UPDATE
		SET configured_phone_number = NULLIF($2, ''),
		    carrier = NULLIF($3, '')
	`, deviceID, strings.TrimSpace(phoneNumber), strings.TrimSpace(carrier))
	if err != nil {
		return deviceAdminSummary{}, err
	}
	return a.loadAdminDevice(ctx, deviceID)
}

func (a *application) updateAppPinnedDevice(ctx context.Context, appID uuid.UUID, deviceID *string) error {
	var pinned any
	if deviceID != nil {
		trimmed := strings.TrimSpace(*deviceID)
		if trimmed != "" {
			var exists bool
			if err := a.db.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM devices WHERE id = $1)`, trimmed).Scan(&exists); err != nil {
				return err
			}
			if !exists {
				return pgx.ErrNoRows
			}
			pinned = trimmed
		}
	}
	tag, err := a.db.Exec(ctx, `
		UPDATE apps
		SET pinned_device_id = $2
		WHERE id = $1
	`, appID, pinned)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return pgx.ErrNoRows
	}
	return nil
}

func (a *application) loadPinnedDeviceForApp(ctx context.Context, appID uuid.UUID) (*deviceAdminSummary, error) {
	var pinnedDeviceID *string
	if err := a.db.QueryRow(ctx, `SELECT pinned_device_id FROM apps WHERE id = $1`, appID).Scan(&pinnedDeviceID); err != nil {
		return nil, err
	}
	if pinnedDeviceID == nil || strings.TrimSpace(*pinnedDeviceID) == "" {
		return nil, nil
	}
	device, err := a.loadAdminDevice(ctx, *pinnedDeviceID)
	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}
	return &device, nil
}

func (a *application) listAdminAppRoutingSummaries(ctx context.Context) ([]adminAppRoutingSummary, error) {
	rows, err := a.db.Query(ctx, `
		SELECT a.id,
		       a.name,
		       o.email,
		       o.full_name,
		       a.pinned_device_id,
		       COALESCE(NULLIF(d.configured_phone_number, ''), NULLIF(d.phone_number, '')) AS pinned_device_phone_number,
		       NULLIF(d.carrier, '') AS pinned_device_carrier,
		       COALESCE(COUNT(m.id) FILTER (WHERE m.direction = 'outbound' AND m.status = 'queued'), 0) AS queued_messages,
		       COALESCE(COUNT(m.id) FILTER (WHERE m.direction = 'outbound' AND m.status = 'sent'), 0) AS sent_messages,
		       MAX(m.created_at) AS last_activity_at
		FROM apps a
		INNER JOIN accounts o ON o.id = a.owner_account_id
		LEFT JOIN devices d ON d.id = a.pinned_device_id
		LEFT JOIN messages m ON m.app_id = a.id
		GROUP BY a.id, a.name, o.email, o.full_name, a.pinned_device_id, d.configured_phone_number, d.phone_number, d.carrier, a.created_at
		ORDER BY MAX(m.created_at) DESC NULLS LAST, a.created_at DESC, a.name ASC
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanAdminAppRouting(rows)
}

func (a *application) loadAdminAppRoutingSummary(ctx context.Context, appID uuid.UUID) (adminAppRoutingSummary, error) {
	rows, err := a.db.Query(ctx, `
		SELECT a.id,
		       a.name,
		       o.email,
		       o.full_name,
		       a.pinned_device_id,
		       COALESCE(NULLIF(d.configured_phone_number, ''), NULLIF(d.phone_number, '')) AS pinned_device_phone_number,
		       NULLIF(d.carrier, '') AS pinned_device_carrier,
		       COALESCE(COUNT(m.id) FILTER (WHERE m.direction = 'outbound' AND m.status = 'queued'), 0) AS queued_messages,
		       COALESCE(COUNT(m.id) FILTER (WHERE m.direction = 'outbound' AND m.status = 'sent'), 0) AS sent_messages,
		       MAX(m.created_at) AS last_activity_at
		FROM apps a
		INNER JOIN accounts o ON o.id = a.owner_account_id
		LEFT JOIN devices d ON d.id = a.pinned_device_id
		LEFT JOIN messages m ON m.app_id = a.id
		WHERE a.id = $1
		GROUP BY a.id, a.name, o.email, o.full_name, a.pinned_device_id, d.configured_phone_number, d.phone_number, d.carrier
	`, appID)
	if err != nil {
		return adminAppRoutingSummary{}, err
	}
	defer rows.Close()

	items, err := scanAdminAppRouting(rows)
	if err != nil {
		return adminAppRoutingSummary{}, err
	}
	if len(items) == 0 {
		return adminAppRoutingSummary{}, pgx.ErrNoRows
	}
	return items[0], nil
}

func scanAdminDevices(rows pgx.Rows) ([]deviceAdminSummary, error) {
	items := make([]deviceAdminSummary, 0)
	for rows.Next() {
		var item deviceAdminSummary
		if err := rows.Scan(
			&item.ID,
			&item.PhoneNumber,
			&item.ReportedPhoneNumber,
			&item.ConfiguredPhoneNumber,
			&item.Carrier,
			&item.Status,
			&item.Signal,
			&item.LastSeen,
			&item.Metadata,
		); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func scanAdminAppRouting(rows pgx.Rows) ([]adminAppRoutingSummary, error) {
	items := make([]adminAppRoutingSummary, 0)
	for rows.Next() {
		var item adminAppRoutingSummary
		if err := rows.Scan(
			&item.AppID,
			&item.AppName,
			&item.OwnerEmail,
			&item.OwnerName,
			&item.PinnedDeviceID,
			&item.PinnedDevicePhoneNumber,
			&item.PinnedDeviceCarrier,
			&item.QueuedMessages,
			&item.SentMessages,
			&item.LastActivityAt,
		); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}
