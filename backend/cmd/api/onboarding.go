package main

import (
	"context"
	"errors"
	"math"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

const (
	onboardingStarterAppName        = "Starter Workspace"
	onboardingStarterAPIKeyName     = "Starter API Key"
	onboardingStarterAPIKeyPlanCode = "1_month"
	onboardingStarterCreditKES      = 20.0
	onboardingSuggestedRecipient    = "+254700000000"
	onboardingSuggestedMessage      = "Hello from DevSMS. This is my first test SMS."
)

type onboardingAccountState struct {
	OnboardingAppID       *uuid.UUID
	OnboardingAPIKeyID    *uuid.UUID
	OnboardingGrantedAt   *time.Time
	OnboardingCompletedAt *time.Time
}

func (a *application) handleGetOnboarding(w http.ResponseWriter, r *http.Request) {
	acc, ok := accountFromContext(r.Context())
	if !ok {
		errorJSON(w, http.StatusUnauthorized, "missing account context")
		return
	}

	response, err := a.loadOnboardingBootstrap(r.Context(), acc)
	if err != nil {
		errorJSON(w, http.StatusInternalServerError, "failed to prepare onboarding")
		return
	}
	writeJSON(w, http.StatusOK, response)
}

func (a *application) loadOnboardingBootstrap(ctx context.Context, acc accountContext) (onboardingBootstrapResponse, error) {
	state, err := a.loadOnboardingAccountState(ctx, acc.ID)
	if err != nil {
		return onboardingBootstrapResponse{}, err
	}

	totalOutboundMessages, err := a.countOutboundMessagesByCreator(ctx, acc.ID)
	if err != nil {
		return onboardingBootstrapResponse{}, err
	}
	if totalOutboundMessages > 0 && state.OnboardingCompletedAt == nil {
		now := time.Now().UTC()
		if _, err := a.db.Exec(ctx, `
			UPDATE accounts
			SET onboarding_completed_at = COALESCE(onboarding_completed_at, $2)
			WHERE id = $1
		`, acc.ID, now); err != nil {
			return onboardingBootstrapResponse{}, err
		}
		state.OnboardingCompletedAt = &now
	}

	response := onboardingBootstrapResponse{
		NeedsOnboarding:       state.OnboardingCompletedAt == nil,
		CompletedAt:           state.OnboardingCompletedAt,
		GrantedAt:             state.OnboardingGrantedAt,
		StarterCreditKES:      onboardingStarterCreditKES,
		EstimatedSMSAllowance: 0,
		SuggestedRecipient:    onboardingSuggestedRecipient,
		SuggestedMessage:      onboardingSuggestedMessage,
		TotalOutboundMessages: totalOutboundMessages,
	}
	if state.OnboardingCompletedAt != nil {
		return response, nil
	}

	tx, err := a.db.Begin(ctx)
	if err != nil {
		return onboardingBootstrapResponse{}, err
	}
	defer tx.Rollback(ctx)

	state, err = a.loadOnboardingAccountStateTx(ctx, tx, acc.ID)
	if err != nil {
		return onboardingBootstrapResponse{}, err
	}

	starterApp, err := a.ensureOnboardingAppTx(ctx, tx, acc.ID, state.OnboardingAppID)
	if err != nil {
		return onboardingBootstrapResponse{}, err
	}

	grantedAt := state.OnboardingGrantedAt
	if grantedAt == nil {
		now := time.Now().UTC()
		if err := a.applyWalletCreditTx(ctx, tx, starterApp.ID, "manual_adjustment", onboardingStarterCreditKES); err != nil {
			return onboardingBootstrapResponse{}, err
		}
		grantedAt = &now
	}

	starterKey, err := a.ensureOnboardingAPIKeyTx(ctx, tx, acc.ID, starterApp.ID, state.OnboardingAPIKeyID)
	if err != nil {
		return onboardingBootstrapResponse{}, err
	}

	if _, err := tx.Exec(ctx, `
		UPDATE accounts
		SET onboarding_app_id = $2,
		    onboarding_api_key_id = $3,
		    onboarding_granted_at = COALESCE(onboarding_granted_at, $4)
		WHERE id = $1
	`, acc.ID, starterApp.ID, starterKey.ID, grantedAt); err != nil {
		return onboardingBootstrapResponse{}, err
	}

	if err := tx.Commit(ctx); err != nil {
		return onboardingBootstrapResponse{}, err
	}

	wallet, err := a.getWalletSummary(ctx, starterApp.ID)
	if err != nil {
		return onboardingBootstrapResponse{}, err
	}

	response.NeedsOnboarding = true
	response.GrantedAt = grantedAt
	response.EstimatedSMSAllowance = estimateSMSAllowance(wallet.BalanceKES)
	response.StarterApp = &starterApp
	response.Wallet = &wallet
	response.APIKey = &starterKey
	return response, nil
}

func (a *application) markOnboardingCompleted(ctx context.Context, accountID uuid.UUID) error {
	_, err := a.db.Exec(ctx, `
		UPDATE accounts
		SET onboarding_completed_at = COALESCE(onboarding_completed_at, NOW())
		WHERE id = $1
	`, accountID)
	return err
}

func (a *application) loadOnboardingAccountState(ctx context.Context, accountID uuid.UUID) (onboardingAccountState, error) {
	var state onboardingAccountState
	err := a.db.QueryRow(ctx, `
		SELECT onboarding_app_id, onboarding_api_key_id, onboarding_granted_at, onboarding_completed_at
		FROM accounts
		WHERE id = $1
	`, accountID).Scan(
		&state.OnboardingAppID,
		&state.OnboardingAPIKeyID,
		&state.OnboardingGrantedAt,
		&state.OnboardingCompletedAt,
	)
	return state, err
}

func (a *application) loadOnboardingAccountStateTx(ctx context.Context, tx pgx.Tx, accountID uuid.UUID) (onboardingAccountState, error) {
	var state onboardingAccountState
	err := tx.QueryRow(ctx, `
		SELECT onboarding_app_id, onboarding_api_key_id, onboarding_granted_at, onboarding_completed_at
		FROM accounts
		WHERE id = $1
		FOR UPDATE
	`, accountID).Scan(
		&state.OnboardingAppID,
		&state.OnboardingAPIKeyID,
		&state.OnboardingGrantedAt,
		&state.OnboardingCompletedAt,
	)
	return state, err
}

func (a *application) countOutboundMessagesByCreator(ctx context.Context, accountID uuid.UUID) (int, error) {
	var count int
	err := a.db.QueryRow(ctx, `
		SELECT COUNT(*)
		FROM messages m
		INNER JOIN api_keys k ON k.id = m.api_key_id
		WHERE k.created_by = $1
		  AND m.direction = 'outbound'
	`, accountID).Scan(&count)
	return count, err
}

func (a *application) ensureOnboardingAppTx(ctx context.Context, tx pgx.Tx, accountID uuid.UUID, preferredAppID *uuid.UUID) (appRecord, error) {
	if preferredAppID != nil {
		app, err := a.loadOwnedAppRecordTx(ctx, tx, *preferredAppID, accountID)
		if err == nil {
			if err := a.ensureWalletExistsTx(ctx, tx, app.ID); err != nil {
				return appRecord{}, err
			}
			return app, nil
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return appRecord{}, err
		}
	}

	app, found, err := a.findMostRecentOwnedAppTx(ctx, tx, accountID)
	if err != nil {
		return appRecord{}, err
	}
	if found {
		if err := a.ensureWalletExistsTx(ctx, tx, app.ID); err != nil {
			return appRecord{}, err
		}
		return app, nil
	}

	now := time.Now().UTC()
	appID := uuid.New()
	if _, err := tx.Exec(ctx, `
		INSERT INTO apps (id, owner_account_id, name, webhook_url, created_at)
		VALUES ($1, $2, $3, NULL, $4)
	`, appID, accountID, onboardingStarterAppName, now); err != nil {
		return appRecord{}, err
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO app_members (app_id, account_id, role, created_at)
		VALUES ($1, $2, 'owner', $3)
		ON CONFLICT (app_id, account_id) DO NOTHING
	`, appID, accountID, now); err != nil {
		return appRecord{}, err
	}
	if err := a.ensureWalletExistsTx(ctx, tx, appID); err != nil {
		return appRecord{}, err
	}

	return appRecord{
		ID:        appID,
		Name:      onboardingStarterAppName,
		OwnerID:   accountID,
		CreatedAt: now,
		Role:      "owner",
		Topics:    a.buildTopics(appID),
	}, nil
}

func (a *application) ensureWalletExistsTx(ctx context.Context, tx pgx.Tx, appID uuid.UUID) error {
	_, err := tx.Exec(ctx, `
		INSERT INTO app_wallets (app_id, balance_kes, updated_at)
		VALUES ($1, 0, NOW())
		ON CONFLICT (app_id) DO NOTHING
	`, appID)
	return err
}

func (a *application) findMostRecentOwnedAppTx(ctx context.Context, tx pgx.Tx, accountID uuid.UUID) (appRecord, bool, error) {
	var app appRecord
	err := tx.QueryRow(ctx, `
		SELECT id, name, owner_account_id, created_at
		FROM apps
		WHERE owner_account_id = $1
		ORDER BY created_at DESC
		LIMIT 1
	`, accountID).Scan(&app.ID, &app.Name, &app.OwnerID, &app.CreatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return appRecord{}, false, nil
		}
		return appRecord{}, false, err
	}
	app.Role = "owner"
	app.Topics = a.buildTopics(app.ID)
	return app, true, nil
}

func (a *application) loadOwnedAppRecordTx(ctx context.Context, tx pgx.Tx, appID, accountID uuid.UUID) (appRecord, error) {
	var app appRecord
	err := tx.QueryRow(ctx, `
		SELECT id, name, owner_account_id, created_at
		FROM apps
		WHERE id = $1 AND owner_account_id = $2
	`, appID, accountID).Scan(&app.ID, &app.Name, &app.OwnerID, &app.CreatedAt)
	if err != nil {
		return appRecord{}, err
	}
	app.Role = "owner"
	app.Topics = a.buildTopics(app.ID)
	return app, nil
}

func (a *application) ensureOnboardingAPIKeyTx(ctx context.Context, tx pgx.Tx, accountID, appID uuid.UUID, preferredKeyID *uuid.UUID) (onboardingAPIKey, error) {
	if preferredKeyID != nil {
		key, err := a.loadOnboardingAPIKeyTx(ctx, tx, *preferredKeyID, appID, accountID)
		if err == nil {
			return key, nil
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return onboardingAPIKey{}, err
		}
	}

	key, found, err := a.findReusableOnboardingAPIKeyTx(ctx, tx, appID, accountID)
	if err != nil {
		return onboardingAPIKey{}, err
	}
	if found {
		return key, nil
	}

	plan, err := normalizeAPIKeyBillingPlan(onboardingStarterAPIKeyPlanCode)
	if err != nil {
		return onboardingAPIKey{}, err
	}
	plainKey, prefix, keyHash, err := generateAPIKey()
	if err != nil {
		return onboardingAPIKey{}, err
	}
	encryptedSecret, err := encryptSecret(plainKey, a.cfg.SecretEncryptionKey)
	if err != nil {
		return onboardingAPIKey{}, err
	}

	now := time.Now().UTC()
	expiresAt := applyAPIKeyBillingPlan(now, plan)
	keyID := uuid.New()
	if _, err := tx.Exec(ctx, `
		INSERT INTO api_keys (
			id, app_id, name, key_prefix, key_hash, encrypted_secret, status,
			weekly_price_kes, billing_plan, coupon_redemption_id, created_by, created_at, expires_at
		)
		VALUES ($1, $2, $3, $4, $5, $6, 'active', 0, $7, NULL, $8, $9, $10)
	`, keyID, appID, onboardingStarterAPIKeyName, prefix, keyHash, encryptedSecret, plan.Code, accountID, now, expiresAt); err != nil {
		return onboardingAPIKey{}, err
	}

	return onboardingAPIKey{
		ID:           keyID,
		Name:         onboardingStarterAPIKeyName,
		KeyPrefix:    prefix,
		PlainKey:     plainKey,
		BillingPlan:  plan.Code,
		BillingLabel: apiKeyBillingPlanSummaryFromStored(plan.Code, 0).Label,
		PriceKES:     0,
		ExpiresAt:    &expiresAt,
		CreatedAt:    now,
	}, nil
}

func (a *application) findReusableOnboardingAPIKeyTx(ctx context.Context, tx pgx.Tx, appID, accountID uuid.UUID) (onboardingAPIKey, bool, error) {
	rows, err := tx.Query(ctx, `
		SELECT id
		FROM api_keys
		WHERE app_id = $1
		  AND created_by = $2
		  AND status = 'active'
		  AND COALESCE(encrypted_secret, '') <> ''
		  AND (expires_at IS NULL OR expires_at > NOW())
		ORDER BY created_at DESC
		LIMIT 5
	`, appID, accountID)
	if err != nil {
		return onboardingAPIKey{}, false, err
	}
	defer rows.Close()

	for rows.Next() {
		var keyID uuid.UUID
		if err := rows.Scan(&keyID); err != nil {
			return onboardingAPIKey{}, false, err
		}
		key, err := a.loadOnboardingAPIKeyTx(ctx, tx, keyID, appID, accountID)
		if err == nil {
			return key, true, nil
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return onboardingAPIKey{}, false, err
		}
	}
	return onboardingAPIKey{}, false, rows.Err()
}

func (a *application) loadOnboardingAPIKeyTx(ctx context.Context, tx pgx.Tx, keyID, appID, accountID uuid.UUID) (onboardingAPIKey, error) {
	var key onboardingAPIKey
	var encryptedSecret string
	err := tx.QueryRow(ctx, `
		SELECT id, name, key_prefix, COALESCE(billing_plan, $4), weekly_price_kes, expires_at, created_at, COALESCE(encrypted_secret, '')
		FROM api_keys
		WHERE id = $1
		  AND app_id = $2
		  AND created_by = $3
		  AND status = 'active'
		  AND (expires_at IS NULL OR expires_at > NOW())
	`, keyID, appID, accountID, defaultAPIKeyBillingPlanCode).Scan(
		&key.ID,
		&key.Name,
		&key.KeyPrefix,
		&key.BillingPlan,
		&key.PriceKES,
		&key.ExpiresAt,
		&key.CreatedAt,
		&encryptedSecret,
	)
	if err != nil {
		return onboardingAPIKey{}, err
	}
	if strings.TrimSpace(encryptedSecret) == "" {
		return onboardingAPIKey{}, pgx.ErrNoRows
	}

	plainKey, err := decryptSecret(encryptedSecret, a.cfg.SecretEncryptionKey)
	if err != nil {
		return onboardingAPIKey{}, err
	}

	key.PlainKey = plainKey
	key.BillingLabel = apiKeyBillingPlanSummaryFromStored(key.BillingPlan, key.PriceKES).Label
	return key, nil
}

func (a *application) applyWalletCreditTx(ctx context.Context, tx pgx.Tx, appID uuid.UUID, entryType string, amount float64) error {
	var currentBalance float64
	if err := tx.QueryRow(ctx, `
		SELECT balance_kes
		FROM app_wallets
		WHERE app_id = $1
		FOR UPDATE
	`, appID).Scan(&currentBalance); err != nil {
		return err
	}

	newBalance := roundMoney(currentBalance + amount)
	if _, err := tx.Exec(ctx, `
		UPDATE app_wallets
		SET balance_kes = $2,
		    updated_at = NOW()
		WHERE app_id = $1
	`, appID, newBalance); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO wallet_transactions (id, app_id, type, amount_kes, balance_after_kes, created_at)
		VALUES ($1, $2, $3, $4, $5, NOW())
	`, uuid.New(), appID, entryType, amount, newBalance); err != nil {
		return err
	}
	return nil
}

func estimateSMSAllowance(balance float64) int {
	if balance <= 0 {
		return 0
	}
	return int(math.Floor(balance / currentSMSCost(balance)))
}
