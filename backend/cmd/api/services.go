package main

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha512"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

const paystackUserAgent = "Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/51.0.2704.103 Safari/537.36"

func (a *application) issueJWT(acc account) (string, error) {
	claims := accountClaims{
		AccountID: acc.ID,
		Email:     acc.Email,
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   acc.ID.String(),
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(7 * 24 * time.Hour)),
			IssuedAt:  jwt.NewNumericDate(time.Now()),
		},
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return token.SignedString([]byte(a.cfg.JWTSecret))
}

func (a *application) createPendingPayment(ctx context.Context, tx pgx.Tx, appID uuid.UUID, apiKeyID *uuid.UUID, initiatedBy uuid.UUID, provider, purpose, phone string, amount int) (paymentRecord, error) {
	payment := paymentRecord{
		ID:          uuid.New(),
		AppID:       appID,
		APIKeyID:    apiKeyID,
		InitiatedBy: initiatedBy,
		Provider:    provider,
		Purpose:     purpose,
		Status:      "pending",
		AmountKES:   amount,
		PhoneNumber: strings.TrimSpace(phone),
		RawRequest:  json.RawMessage(`{}`),
		RawCallback: json.RawMessage(`{}`),
		CreatedAt:   time.Now().UTC(),
		UpdatedAt:   time.Now().UTC(),
	}
	if provider == "mpesa" && a.cfg.MPESAMockMode {
		payment.Provider = "mpesa_mock"
	}

	_, err := tx.Exec(ctx, `
		INSERT INTO payments (
			id, app_id, api_key_id, initiated_by, provider, purpose, status, amount_kes, phone_number,
			raw_request, raw_callback, created_at, updated_at
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10::jsonb, $11::jsonb, $12, $13)
	`, payment.ID, payment.AppID, nullableUUID(payment.APIKeyID), payment.InitiatedBy, payment.Provider, payment.Purpose,
		payment.Status, payment.AmountKES, payment.PhoneNumber, jsonbValue(payment.RawRequest), jsonbValue(payment.RawCallback), payment.CreatedAt, payment.UpdatedAt)
	return payment, err
}

func (a *application) startPaymentForKey(ctx context.Context, payment paymentRecord, keyID uuid.UUID, phoneNumber, mode string) (paymentRecord, error) {
	if a.cfg.MPESAMockMode {
		receipt := fmt.Sprintf("MOCK-%s", strings.ToUpper(payment.ID.String()[:8]))
		if err := a.completePayment(ctx, payment.ID, keyID, payment.Purpose, []byte(`{"mock":true}`), payment.AmountKES, receipt); err != nil {
			return paymentRecord{}, err
		}
		return a.loadPayment(ctx, payment.ID)
	}
	if a.cfg.MPESAConsumerKey == "" || a.cfg.MPESAConsumerSecret == "" || a.cfg.MPESAShortcode == "" || a.cfg.MPESAPasskey == "" {
		return paymentRecord{}, errors.New("mpesa is not fully configured")
	}

	response, requestBody, err := a.initiateMPESA(ctx, payment, phoneNumber, mode)
	if err != nil {
		return paymentRecord{}, err
	}

	_, err = a.db.Exec(ctx, `
		UPDATE payments
		SET checkout_request_id = $2,
		    merchant_request_id = $3,
		    raw_request = $4::jsonb,
		    updated_at = NOW()
		WHERE id = $1
	`, payment.ID, response.CheckoutRequestID, response.MerchantRequestID, jsonbValue(requestBody))
	if err != nil {
		return paymentRecord{}, err
	}

	return a.loadPayment(ctx, payment.ID)
}

func (a *application) startWalletTopupPayment(ctx context.Context, payment paymentRecord, phoneNumber string) (paymentRecord, error) {
	if a.cfg.MPESAMockMode {
		receipt := fmt.Sprintf("MOCK-%s", strings.ToUpper(payment.ID.String()[:8]))
		if err := a.completeWalletTopup(ctx, payment.ID, payment.AppID, []byte(`{"mock":true}`), payment.AmountKES, receipt); err != nil {
			return paymentRecord{}, err
		}
		return a.loadPayment(ctx, payment.ID)
	}
	if a.cfg.MPESAConsumerKey == "" || a.cfg.MPESAConsumerSecret == "" || a.cfg.MPESAShortcode == "" || a.cfg.MPESAPasskey == "" {
		return paymentRecord{}, errors.New("mpesa is not fully configured")
	}

	response, requestBody, err := a.initiateMPESA(ctx, payment, phoneNumber, "wallet-topup")
	if err != nil {
		return paymentRecord{}, err
	}

	_, err = a.db.Exec(ctx, `
		UPDATE payments
		SET checkout_request_id = $2,
		    merchant_request_id = $3,
		    raw_request = $4::jsonb,
		    updated_at = NOW()
		WHERE id = $1
	`, payment.ID, response.CheckoutRequestID, response.MerchantRequestID, jsonbValue(requestBody))
	if err != nil {
		return paymentRecord{}, err
	}

	return a.loadPayment(ctx, payment.ID)
}

func (a *application) startPaystackWalletTopup(ctx context.Context, payment paymentRecord, customerEmail string) (paymentRecord, paystackInitializeResponse, error) {
	if a.cfg.PaystackSecretKey == "" {
		return paymentRecord{}, paystackInitializeResponse{}, errors.New("paystack is not fully configured")
	}

	callbackURL := fmt.Sprintf("%s/apps/%s?paystack=1", strings.TrimRight(a.cfg.FrontendBaseURL, "/"), payment.AppID.String())
	requestPayload := paystackInitializeRequest{
		Email:       strings.TrimSpace(strings.ToLower(customerEmail)),
		Amount:      payment.AmountKES * 100,
		Currency:    "KES",
		Reference:   payment.ID.String(),
		CallbackURL: callbackURL,
		Channels:    []string{"mobile_money", "card", "bank_transfer"},
		Metadata: map[string]any{
			"payment_id": payment.ID.String(),
			"app_id":     payment.AppID.String(),
			"purpose":    payment.Purpose,
		},
	}
	body, err := json.Marshal(requestPayload)
	if err != nil {
		return paymentRecord{}, paystackInitializeResponse{}, err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(a.cfg.PaystackBaseURL, "/")+"/transaction/initialize", bytes.NewReader(body))
	if err != nil {
		return paymentRecord{}, paystackInitializeResponse{}, err
	}
	req.Header.Set("Authorization", "Bearer "+a.cfg.PaystackSecretKey)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", paystackUserAgent)

	resp, err := a.httpClient.Do(req)
	if err != nil {
		return paymentRecord{}, paystackInitializeResponse{}, err
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return paymentRecord{}, paystackInitializeResponse{}, err
	}
	if resp.StatusCode >= 300 {
		return paymentRecord{}, paystackInitializeResponse{}, fmt.Errorf("paystack initialize failed: %s", strings.TrimSpace(string(respBody)))
	}

	var response paystackInitializeResponse
	if err := json.Unmarshal(respBody, &response); err != nil {
		return paymentRecord{}, paystackInitializeResponse{}, err
	}
	if !response.Status || strings.TrimSpace(response.Data.AuthorizationURL) == "" || strings.TrimSpace(response.Data.Reference) == "" {
		return paymentRecord{}, paystackInitializeResponse{}, errors.New("paystack initialize returned an incomplete response")
	}

	_, err = a.db.Exec(ctx, `
		UPDATE payments
		SET checkout_request_id = $2,
		    merchant_request_id = $3,
		    raw_request = $4::jsonb,
		    updated_at = NOW()
		WHERE id = $1
	`, payment.ID, response.Data.Reference, nullableString(response.Data.AccessCode), jsonbValue(body))
	if err != nil {
		return paymentRecord{}, paystackInitializeResponse{}, err
	}

	updatedPayment, err := a.loadPayment(ctx, payment.ID)
	if err != nil {
		return paymentRecord{}, paystackInitializeResponse{}, err
	}
	return updatedPayment, response, nil
}

func (a *application) loadPayment(ctx context.Context, paymentID uuid.UUID) (paymentRecord, error) {
	var payment paymentRecord
	err := a.db.QueryRow(ctx, `
		SELECT id, app_id, api_key_id, initiated_by, provider, purpose, status, amount_kes, phone_number,
		       checkout_request_id, merchant_request_id, receipt_number, raw_request, raw_callback, created_at, updated_at
		FROM payments
		WHERE id = $1
	`, paymentID).Scan(
		&payment.ID, &payment.AppID, &payment.APIKeyID, &payment.InitiatedBy, &payment.Provider, &payment.Purpose,
		&payment.Status, &payment.AmountKES, &payment.PhoneNumber, &payment.CheckoutRequestID, &payment.MerchantRequestID,
		&payment.ReceiptNumber, &payment.RawRequest, &payment.RawCallback, &payment.CreatedAt, &payment.UpdatedAt,
	)
	return payment, err
}

func (a *application) initiateMPESA(ctx context.Context, payment paymentRecord, phoneNumber, mode string) (mpesaSTKResponse, []byte, error) {
	token, err := a.fetchMPESAToken(ctx)
	if err != nil {
		return mpesaSTKResponse{}, nil, err
	}

	timestamp := time.Now().UTC().Format("20060102150405")
	password := base64.StdEncoding.EncodeToString([]byte(a.cfg.MPESAShortcode + a.cfg.MPESAPasskey + timestamp))
	requestPayload := mpesaSTKRequest{
		BusinessShortCode: a.cfg.MPESAShortcode,
		Password:          password,
		Timestamp:         timestamp,
		TransactionType:   a.cfg.MPESATransactionType,
		Amount:            payment.AmountKES,
		PartyA:            normalizePhone(phoneNumber),
		PartyB:            a.cfg.MPESAShortcode,
		PhoneNumber:       normalizePhone(phoneNumber),
		CallBackURL:       a.cfg.MPESACallbackURL,
		AccountReference:  fmt.Sprintf("devsms-%s", payment.AppID.String()[:8]),
		TransactionDesc:   mode,
	}

	body, err := json.Marshal(requestPayload)
	if err != nil {
		return mpesaSTKResponse{}, nil, err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(a.cfg.MPESABaseURL, "/")+"/mpesa/stkpush/v1/processrequest", strings.NewReader(string(body)))
	if err != nil {
		return mpesaSTKResponse{}, nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)

	resp, err := a.httpClient.Do(req)
	if err != nil {
		return mpesaSTKResponse{}, nil, err
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return mpesaSTKResponse{}, nil, err
	}
	if resp.StatusCode >= 300 {
		return mpesaSTKResponse{}, nil, fmt.Errorf("mpesa stk push failed: %s", strings.TrimSpace(string(respBody)))
	}

	var response mpesaSTKResponse
	if err := json.Unmarshal(respBody, &response); err != nil {
		return mpesaSTKResponse{}, nil, err
	}

	return response, body, nil
}

func (a *application) fetchMPESAToken(ctx context.Context) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(a.cfg.MPESABaseURL, "/")+"/oauth/v1/generate?grant_type=client_credentials", nil)
	if err != nil {
		return "", err
	}
	req.SetBasicAuth(a.cfg.MPESAConsumerKey, a.cfg.MPESAConsumerSecret)

	resp, err := a.httpClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return "", err
	}
	if resp.StatusCode >= 300 {
		return "", fmt.Errorf("mpesa oauth failed: %s", strings.TrimSpace(string(body)))
	}

	var tokenResp mpesaTokenResponse
	if err := json.Unmarshal(body, &tokenResp); err != nil {
		return "", err
	}
	return tokenResp.AccessToken, nil
}

func (a *application) applyMPESACallback(ctx context.Context, callback struct {
	MerchantRequestID string `json:"MerchantRequestID"`
	CheckoutRequestID string `json:"CheckoutRequestID"`
	ResultCode        int    `json:"ResultCode"`
	ResultDesc        string `json:"ResultDesc"`
	CallbackMetadata  struct {
		Item []struct {
			Name  string      `json:"Name"`
			Value interface{} `json:"Value"`
		} `json:"Item"`
	} `json:"CallbackMetadata"`
}, rawBody []byte) error {
	payment, err := a.findPaymentByCheckoutID(ctx, callback.CheckoutRequestID)
	if err != nil {
		return err
	}
	if payment.Purpose != "wallet_topup" && payment.APIKeyID == nil {
		return errors.New("callback payment missing api key")
	}
	if callback.ResultCode != 0 {
		_, err := a.db.Exec(ctx, `
			UPDATE payments
			SET status = 'failed',
			    raw_callback = $2::jsonb,
			    updated_at = NOW()
			WHERE id = $1
		`, payment.ID, jsonbValue(rawBody))
		return err
	}

	values := extractCallbackValues(callback.CallbackMetadata.Item)
	if payment.Purpose == "wallet_topup" {
		return a.completeWalletTopup(ctx, payment.ID, payment.AppID, rawBody, values.Amount, values.MpesaReceipt)
	}
	return a.completePayment(ctx, payment.ID, *payment.APIKeyID, payment.Purpose, rawBody, values.Amount, values.MpesaReceipt)
}

func (a *application) verifyPaystackSignature(body []byte, signature string) bool {
	if a.cfg.PaystackSecretKey == "" || strings.TrimSpace(signature) == "" {
		return false
	}
	mac := hmac.New(sha512.New, []byte(a.cfg.PaystackSecretKey))
	mac.Write(body)
	expected := fmt.Sprintf("%x", mac.Sum(nil))
	return hmac.Equal([]byte(expected), []byte(strings.TrimSpace(signature)))
}

func (a *application) verifyPaystackWalletTopup(ctx context.Context, reference string) (paymentRecord, paystackVerifyResponse, error) {
	if a.cfg.PaystackSecretKey == "" {
		return paymentRecord{}, paystackVerifyResponse{}, errors.New("paystack is not fully configured")
	}
	reference = strings.TrimSpace(reference)
	if reference == "" {
		return paymentRecord{}, paystackVerifyResponse{}, errors.New("paystack reference is required")
	}

	payment, err := a.findPaymentByCheckoutID(ctx, reference)
	if err != nil {
		return paymentRecord{}, paystackVerifyResponse{}, err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(a.cfg.PaystackBaseURL, "/")+"/transaction/verify/"+url.PathEscape(reference), nil)
	if err != nil {
		return paymentRecord{}, paystackVerifyResponse{}, err
	}
	req.Header.Set("Authorization", "Bearer "+a.cfg.PaystackSecretKey)
	req.Header.Set("User-Agent", paystackUserAgent)

	resp, err := a.httpClient.Do(req)
	if err != nil {
		return paymentRecord{}, paystackVerifyResponse{}, err
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return paymentRecord{}, paystackVerifyResponse{}, err
	}
	if resp.StatusCode >= 300 {
		return paymentRecord{}, paystackVerifyResponse{}, fmt.Errorf("paystack verify failed: %s", strings.TrimSpace(string(respBody)))
	}

	var verifyResp paystackVerifyResponse
	if err := json.Unmarshal(respBody, &verifyResp); err != nil {
		return paymentRecord{}, paystackVerifyResponse{}, err
	}
	if !verifyResp.Status {
		return paymentRecord{}, paystackVerifyResponse{}, errors.New("paystack verify did not confirm the transaction")
	}
	if verifyResp.Data.Amount != payment.AmountKES*100 {
		return paymentRecord{}, paystackVerifyResponse{}, fmt.Errorf("paystack amount mismatch: expected %d but got %d", payment.AmountKES*100, verifyResp.Data.Amount)
	}
	if currency := strings.ToUpper(strings.TrimSpace(verifyResp.Data.Currency)); currency != "" && currency != "KES" {
		return paymentRecord{}, paystackVerifyResponse{}, fmt.Errorf("unexpected paystack currency: %s", currency)
	}

	status := strings.ToLower(strings.TrimSpace(verifyResp.Data.Status))
	if status != "success" {
		_, _ = a.db.Exec(ctx, `
			UPDATE payments
			SET status = CASE WHEN $2 IN ('failed', 'abandoned') THEN 'failed' ELSE status END,
			    raw_callback = $3::jsonb,
			    updated_at = NOW()
			WHERE id = $1
		`, payment.ID, status, jsonbValue(respBody))
		return payment, verifyResp, fmt.Errorf("paystack payment not successful yet: %s", verifyResp.Data.Status)
	}

	if err := a.completeWalletTopup(ctx, payment.ID, payment.AppID, respBody, payment.AmountKES, reference); err != nil {
		return paymentRecord{}, paystackVerifyResponse{}, err
	}

	payment, err = a.loadPayment(ctx, payment.ID)
	return payment, verifyResp, err
}

func (a *application) applyPaystackWebhook(ctx context.Context, envelope paystackWebhookEnvelope, rawBody []byte) error {
	reference := strings.TrimSpace(envelope.Data.Reference)
	if reference == "" {
		return errors.New("paystack webhook missing reference")
	}

	payment, err := a.findPaymentByCheckoutID(ctx, reference)
	if err != nil {
		return err
	}

	switch strings.ToLower(strings.TrimSpace(envelope.Event)) {
	case "charge.success":
		if envelope.Data.Amount != 0 && envelope.Data.Amount != payment.AmountKES*100 {
			return fmt.Errorf("paystack webhook amount mismatch: expected %d but got %d", payment.AmountKES*100, envelope.Data.Amount)
		}
		return a.completeWalletTopup(ctx, payment.ID, payment.AppID, rawBody, payment.AmountKES, reference)
	case "charge.failed":
		_, err = a.db.Exec(ctx, `
			UPDATE payments
			SET status = 'failed',
			    raw_callback = $2::jsonb,
			    updated_at = NOW()
			WHERE id = $1 AND status = 'pending'
		`, payment.ID, jsonbValue(rawBody))
		return err
	default:
		return nil
	}
}

func (a *application) completePayment(ctx context.Context, paymentID, keyID uuid.UUID, purpose string, rawCallback []byte, amount int, receipt string) error {
	tx, err := a.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	var paymentStatus string
	if err := tx.QueryRow(ctx, `SELECT status FROM payments WHERE id = $1 FOR UPDATE`, paymentID).Scan(&paymentStatus); err != nil {
		return err
	}
	if paymentStatus == "succeeded" {
		return tx.Commit(ctx)
	}

	var currentExpiry *time.Time
	var currentBillingPlan string
	if err := tx.QueryRow(ctx, `
		SELECT expires_at, COALESCE(billing_plan, $2)
		FROM api_keys
		WHERE id = $1
		FOR UPDATE
	`, keyID, defaultAPIKeyBillingPlanCode).Scan(&currentExpiry, &currentBillingPlan); err != nil {
		return err
	}

	base := time.Now().UTC()
	if currentExpiry != nil && currentExpiry.After(base) {
		base = *currentExpiry
	}

	plan, ok := lookupAPIKeyBillingPlanByPrice(amount)
	if !ok {
		var err error
		plan, err = normalizeAPIKeyBillingPlan(currentBillingPlan)
		if err != nil {
			plan, _ = normalizeAPIKeyBillingPlan(defaultAPIKeyBillingPlanCode)
		}
	}
	newExpiry := applyAPIKeyBillingPlan(base, plan)

	if _, err := tx.Exec(ctx, `
		UPDATE payments
		SET status = 'succeeded',
		    receipt_number = $2,
		    raw_callback = $3::jsonb,
		    updated_at = NOW()
		WHERE id = $1
	`, paymentID, nullableString(receipt), jsonbValue(rawCallback)); err != nil {
		return err
	}

	if _, err := tx.Exec(ctx, `
		UPDATE api_keys
		SET status = 'active',
		    expires_at = $2,
		    last_payment_id = $3,
		    weekly_price_kes = $4,
		    billing_plan = $5
		WHERE id = $1
	`, keyID, newExpiry, paymentID, plan.PriceKES, plan.Code); err != nil {
		return err
	}

	if err := tx.Commit(ctx); err != nil {
		return err
	}

	a.publishAppEventForKey(ctx, keyID, "api_key.renewed", map[string]any{
		"api_key_id":    keyID,
		"purpose":       purpose,
		"expires_at":    newExpiry,
		"amount_kes":    amount,
		"billing_plan":  plan.Code,
		"billing_label": plan.Label,
		"receipt":       receipt,
	})

	return nil
}

func (a *application) completeWalletTopup(ctx context.Context, paymentID, appID uuid.UUID, rawCallback []byte, amount int, receipt string) error {
	tx, err := a.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	var paymentStatus string
	var provider string
	if err := tx.QueryRow(ctx, `
		SELECT status, provider
		FROM payments
		WHERE id = $1
		FOR UPDATE
	`, paymentID).Scan(&paymentStatus, &provider); err != nil {
		return err
	}
	if paymentStatus == "succeeded" {
		return tx.Commit(ctx)
	}

	var currentBalance float64
	if err := tx.QueryRow(ctx, `
		SELECT balance_kes
		FROM app_wallets
		WHERE app_id = $1
		FOR UPDATE
	`, appID).Scan(&currentBalance); err != nil {
		return err
	}

	newBalance := currentBalance + float64(amount)
	if _, err := tx.Exec(ctx, `
		UPDATE payments
		SET status = 'succeeded',
		    receipt_number = $2,
		    raw_callback = $3::jsonb,
		    updated_at = NOW()
		WHERE id = $1
	`, paymentID, nullableString(receipt), jsonbValue(rawCallback)); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `
		UPDATE app_wallets
		SET balance_kes = $2,
		    updated_at = NOW()
		WHERE app_id = $1
	`, appID, newBalance); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO wallet_transactions (id, app_id, payment_id, type, amount_kes, balance_after_kes, created_at)
		VALUES ($1, $2, $3, 'refill', $4, $5, NOW())
	`, uuid.New(), appID, paymentID, amount, newBalance); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}

	a.publishAppEvent(appID, "wallet.refilled", map[string]any{
		"payment_id":   paymentID,
		"amount_kes":   float64(amount),
		"balance_kes":  newBalance,
		"receipt":      receipt,
		"occurred_via": provider,
	})
	return nil
}

func (a *application) applyWalletChargeTx(ctx context.Context, tx pgx.Tx, appID uuid.UUID, entryType string, amount float64, paymentID *uuid.UUID) error {
	var currentBalance float64
	if err := tx.QueryRow(ctx, `
		SELECT balance_kes
		FROM app_wallets
		WHERE app_id = $1
		FOR UPDATE
	`, appID).Scan(&currentBalance); err != nil {
		return err
	}
	if currentBalance < amount {
		return fmt.Errorf("%w: need %.2f KES and have %.2f KES", errInsufficientWalletBalance, amount, currentBalance)
	}
	newBalance := roundMoney(currentBalance - amount)
	if _, err := tx.Exec(ctx, `
		UPDATE app_wallets
		SET balance_kes = $2,
		    updated_at = NOW()
		WHERE app_id = $1
	`, appID, newBalance); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO wallet_transactions (id, app_id, payment_id, type, amount_kes, balance_after_kes, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, NOW())
	`, uuid.New(), appID, paymentID, entryType, -amount, newBalance); err != nil {
		return err
	}
	return nil
}

func (a *application) refundMessageCharge(ctx context.Context, messageID uuid.UUID) error {
	tx, err := a.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	var appID uuid.UUID
	var cost float64
	var refundedAt *time.Time
	var couponRedemptionID *uuid.UUID
	if err := tx.QueryRow(ctx, `
		SELECT app_id, cost_kes, refunded_at, coupon_redemption_id
		FROM messages
		WHERE id = $1
		FOR UPDATE
	`, messageID).Scan(&appID, &cost, &refundedAt, &couponRedemptionID); err != nil {
		return err
	}
	if refundedAt != nil {
		return tx.Commit(ctx)
	}
	if couponRedemptionID != nil {
		if _, err := tx.Exec(ctx, `
			UPDATE coupon_redemptions
			SET used_sms = GREATEST(used_sms - 1, 0)
			WHERE id = $1
		`, *couponRedemptionID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
			UPDATE messages
			SET refunded_at = NOW()
			WHERE id = $1
		`, messageID); err != nil {
			return err
		}
		if err := recordMessageEventTx(ctx, tx, messageID, &appID, "refunded", "refunded", map[string]any{
			"coupon_redemption_id": couponRedemptionID.String(),
			"cost_kes":             0.0,
		}); err != nil {
			return err
		}
		if err := tx.Commit(ctx); err != nil {
			return err
		}
		a.publishAppEvent(appID, "message.refunded", map[string]any{
			"message_id":           messageID,
			"coupon_redemption_id": *couponRedemptionID,
			"cost_kes":             0.0,
		})
		return nil
	}
	if cost <= 0 {
		return tx.Commit(ctx)
	}

	var currentBalance float64
	if err := tx.QueryRow(ctx, `
		SELECT balance_kes
		FROM app_wallets
		WHERE app_id = $1
		FOR UPDATE
	`, appID).Scan(&currentBalance); err != nil {
		return err
	}
	newBalance := roundMoney(currentBalance + cost)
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
		VALUES ($1, $2, 'sms_refund', $3, $4, NOW())
	`, uuid.New(), appID, cost, newBalance); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `
		UPDATE messages
		SET refunded_at = NOW()
		WHERE id = $1
	`, messageID); err != nil {
		return err
	}
	if err := recordMessageEventTx(ctx, tx, messageID, &appID, "refunded", "refunded", map[string]any{
		"cost_kes":    cost,
		"balance_kes": newBalance,
	}); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	a.publishAppEvent(appID, "message.refunded", map[string]any{
		"message_id":  messageID,
		"cost_kes":    cost,
		"balance_kes": newBalance,
	})
	return nil
}

func (a *application) findPaymentByCheckoutID(ctx context.Context, checkoutID string) (paymentRecord, error) {
	var payment paymentRecord
	err := a.db.QueryRow(ctx, `
		SELECT id, app_id, api_key_id, initiated_by, provider, purpose, status, amount_kes, phone_number,
		       checkout_request_id, merchant_request_id, receipt_number, raw_request, raw_callback, created_at, updated_at
		FROM payments
		WHERE checkout_request_id = $1
	`, checkoutID).Scan(
		&payment.ID, &payment.AppID, &payment.APIKeyID, &payment.InitiatedBy, &payment.Provider, &payment.Purpose,
		&payment.Status, &payment.AmountKES, &payment.PhoneNumber, &payment.CheckoutRequestID, &payment.MerchantRequestID,
		&payment.ReceiptNumber, &payment.RawRequest, &payment.RawCallback, &payment.CreatedAt, &payment.UpdatedAt,
	)
	return payment, err
}

func (a *application) enqueueOutboundMessage(ctx context.Context, appID uuid.UUID, apiKeyID, creatorAccountID, couponRedemptionID *uuid.UUID, to, message, correlationID, source string) (messageSummary, error) {
	msg := messageSummary{
		ID:            uuid.New(),
		AppID:         &appID,
		APIKeyID:      apiKeyID,
		Direction:     "outbound",
		ToNumber:      &to,
		CorrelationID: nullableStringPtr(correlationID),
		Message:       message,
		Status:        "queued",
		Source:        source,
		CreatedAt:     time.Now().UTC(),
		UpdatedAt:     time.Now().UTC(),
	}

	tx, err := a.db.Begin(ctx)
	if err != nil {
		return messageSummary{}, err
	}
	defer tx.Rollback(ctx)

	cost := 0.0
	usedCouponRedemptionID := couponRedemptionID
	if couponRedemptionID != nil {
		if err := a.consumeCouponSMSQuotaTx(ctx, tx, *couponRedemptionID); err != nil {
			return messageSummary{}, err
		}
	} else {
		if creatorAccountID != nil {
			grant, err := a.consumeAvailableCouponSMSQuotaTx(ctx, tx, *creatorAccountID)
			if err != nil {
				return messageSummary{}, err
			}
			if grant != nil {
				usedCouponRedemptionID = &grant.RedemptionID
			}
		}
		if usedCouponRedemptionID == nil {
			var balance float64
			if err := tx.QueryRow(ctx, `SELECT balance_kes FROM app_wallets WHERE app_id = $1 FOR UPDATE`, appID).Scan(&balance); err != nil {
				return messageSummary{}, err
			}
			cost = currentSMSCost(balance)
			if err := a.applyWalletChargeTx(ctx, tx, appID, "sms_charge", cost, nil); err != nil {
				return messageSummary{}, err
			}
		}
	}

	_, err = tx.Exec(ctx, `
		INSERT INTO messages (
			id, app_id, api_key_id, coupon_redemption_id, direction, to_number, correlation_id, message, status, source, cost_kes, created_at, updated_at
		)
		VALUES ($1, $2, $3, $4, 'outbound', $5, $6, $7, 'queued', $8, $9, $10, $11)
	`, msg.ID, appID, apiKeyID, nullableUUID(usedCouponRedemptionID), to, msg.CorrelationID, message, source, cost, msg.CreatedAt, msg.UpdatedAt)
	if err != nil {
		return messageSummary{}, err
	}
	if err := recordMessageEventTx(ctx, tx, msg.ID, &appID, "queued", "queued", map[string]any{
		"source":         source,
		"to":             to,
		"correlation_id": derefString(msg.CorrelationID),
		"cost_kes":       cost,
	}); err != nil {
		return messageSummary{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return messageSummary{}, err
	}
	return msg, nil
}

func (a *application) insertInboundMessage(ctx context.Context, appID *uuid.UUID, deviceID, from, to, message string, receivedAt time.Time, source string) (messageSummary, error) {
	msg := messageSummary{
		ID:         uuid.New(),
		AppID:      appID,
		Direction:  "inbound",
		FromNumber: &from,
		ToNumber:   nullableStringPtr(strings.TrimSpace(to)),
		FromDevice: nullableStringPtr(strings.TrimSpace(deviceID)),
		Message:    strings.TrimSpace(message),
		Status:     "received",
		Source:     source,
		CreatedAt:  receivedAt.UTC(),
		UpdatedAt:  receivedAt.UTC(),
	}

	_, err := a.db.Exec(ctx, `
		INSERT INTO messages (
			id, app_id, direction, to_number, from_number, from_device, correlation_id, message, status, source, created_at, updated_at
		)
		VALUES ($1, $2, 'inbound', $3, $4, $5, NULL, $6, 'received', $7, $8, $9)
	`, msg.ID, appID, msg.ToNumber, msg.FromNumber, deviceID, msg.Message, source, msg.CreatedAt, msg.UpdatedAt)
	if err != nil {
		return messageSummary{}, err
	}
	if err := a.recordMessageEvent(ctx, msg.ID, appID, "received", "received", map[string]any{
		"source":    source,
		"from":      from,
		"to":        to,
		"device_id": deviceID,
	}); err != nil {
		return messageSummary{}, err
	}

	if appID != nil {
		a.publishAppEvent(*appID, "message.received", map[string]any{
			"message_id": msg.ID,
			"from":       from,
			"to":         to,
			"message":    message,
			"device_id":  deviceID,
		})
	}
	return msg, nil
}
