package main

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"golang.org/x/crypto/bcrypt"
)

func (a *application) routes() http.Handler {
	r := chi.NewRouter()
	limiters := a.limiters
	r.Use(a.corsMiddleware)
	r.Use(middleware.RealIP)
	r.Use(middleware.RequestID)
	r.Use(middleware.Recoverer)
	r.Use(middleware.Logger)
	r.Use(middleware.Timeout(30 * time.Second))

	r.Get("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})

	r.With(a.rateLimitMiddleware("auth.register.ip", limiters.authRegisterIP, rateLimitRequestIP, "too many registration attempts from this IP; try again later")).Post("/v1/auth/register", a.handleRegister)
	r.With(a.rateLimitMiddleware("auth.verify.ip", limiters.authVerifyIP, rateLimitRequestIP, "too many verification attempts from this IP; try again later")).Post("/v1/auth/register/verify", a.handleVerifyRegistration)
	r.With(a.rateLimitMiddleware("auth.login.ip", limiters.authLoginIP, rateLimitRequestIP, "too many login attempts from this IP; try again later")).Post("/v1/auth/login", a.handleLogin)
	r.With(a.rateLimitMiddleware("auth.forgot.ip", limiters.authForgotIP, rateLimitRequestIP, "too many password reset attempts from this IP; try again later")).Post("/v1/auth/password/forgot", a.handleForgotPassword)
	r.With(a.rateLimitMiddleware("auth.reset.ip", limiters.authResetIP, rateLimitRequestIP, "too many password reset submissions from this IP; try again later")).Post("/v1/auth/password/reset", a.handleResetPassword)
	r.With(a.rateLimitMiddleware("invitation.lookup.ip", limiters.invitationLookupIP, rateLimitRequestIP, "too many invitation lookups; try again later")).Get("/v1/invitations/{token}", a.handleGetInvitation)
	r.Get("/v1/coupons/token/{token}", a.handleGetCouponByToken)
	r.With(a.rateLimitMiddleware("mpesa.callback.ip", limiters.mpesaCallbackIP, rateLimitRequestIP, "too many callback requests; try again later")).Post("/v1/payments/mpesa/callback", a.handleMPESACallback)
	r.With(a.rateLimitMiddleware("paystack.webhook.ip", limiters.paystackWebhookIP, rateLimitRequestIP, "too many webhook requests; try again later")).Post("/v1/payments/paystack/webhook", a.handlePaystackWebhook)
	r.With(a.rateLimitMiddleware("internal.heartbeat.ip", limiters.internalHeartbeatIP, rateLimitRequestIP, "too many device heartbeat requests; try again later")).Post("/v1/internal/devices/heartbeat", a.handleInternalHeartbeat)
	r.With(a.rateLimitMiddleware("internal.receive.ip", limiters.internalReceiveIP, rateLimitRequestIP, "too many internal receive requests; try again later")).Post("/v1/internal/sms/receive", a.handleInternalReceive)

	r.Group(func(r chi.Router) {
		r.Use(a.authMiddleware)
		r.Get("/v1/me", a.handleMe)
		r.With(a.rateLimitMiddleware("auth.password.change.account", limiters.authPasswordChangeAcc, rateLimitAccountID, "too many password change attempts; try again later")).Post("/v1/auth/password/change", a.handleChangePassword)
		r.Get("/v1/dashboard", a.handleDashboard)
		r.Get("/v1/onboarding", a.handleGetOnboarding)
		r.Get("/v1/coupons/mine", a.handleListMyCoupons)
		r.Post("/v1/coupons/redeem", a.handleRedeemCoupon)
		r.Get("/v1/invitations/mine", a.handleListMyInvitations)
		r.Get("/v1/apps", a.handleListApps)
		r.Post("/v1/apps", a.handleCreateApp)
		r.Get("/v1/apps/{appID}", a.handleGetApp)
		r.Get("/v1/apps/{appID}/overview", a.handleAppOverview)
		r.Get("/v1/apps/{appID}/wallet", a.handleAppWallet)
		r.With(a.rateLimitMiddleware("payment.initiate.account", limiters.paymentInitiationAcct, rateLimitAccountID, "too many payment attempts; try again later")).Post("/v1/apps/{appID}/balance/refill", a.handleBalanceRefill)
		r.With(a.rateLimitMiddleware("payment.initiate.account", limiters.paymentInitiationAcct, rateLimitAccountID, "too many payment attempts; try again later")).Post("/v1/apps/{appID}/balance/refill/paystack", a.handlePaystackRefill)
		r.With(a.rateLimitMiddleware("payment.verify.account", limiters.paystackVerifyAcct, rateLimitAccountID, "too many payment verification attempts; try again later")).Post("/v1/apps/{appID}/balance/refill/paystack/verify", a.handleVerifyPaystackRefill)
		r.With(a.rateLimitMiddleware("invite.account", limiters.inviteAccount, rateLimitAccountID, "too many invitations sent; try again later")).Post("/v1/apps/{appID}/invite", a.handleInviteMember)
		r.Post("/v1/invitations/{token}/accept", a.handleAcceptInvitation)
		r.Delete("/v1/apps/{appID}/members/{accountID}", a.handleRemoveMember)
		r.Get("/v1/apps/{appID}/api-keys", a.handleListAPIKeys)
		r.With(a.rateLimitMiddleware("api_key.mutate.account", limiters.apiKeyMutationAcct, rateLimitAccountID, "too many API key changes; try again later")).Post("/v1/apps/{appID}/api-keys", a.handleCreateAPIKey)
		r.With(a.rateLimitMiddleware("api_key.reveal.account", limiters.apiKeyRevealAcct, rateLimitAccountID, "too many API key reveal attempts; try again later")).Post("/v1/apps/{appID}/api-keys/{keyID}/reveal", a.handleRevealAPIKey)
		r.With(a.rateLimitMiddleware("api_key.mutate.account", limiters.apiKeyMutationAcct, rateLimitAccountID, "too many API key changes; try again later")).Post("/v1/apps/{appID}/api-keys/{keyID}/renew", a.handleRenewAPIKey)
		r.With(a.rateLimitMiddleware("api_key.mutate.account", limiters.apiKeyMutationAcct, rateLimitAccountID, "too many API key changes; try again later")).Delete("/v1/apps/{appID}/api-keys/{keyID}", a.handleRevokeAPIKey)
		r.Get("/v1/apps/{appID}/messages", a.handleListAppMessages)
		r.Get("/v1/apps/{appID}/messages/{messageID}", a.handleGetAppMessageTrace)
		r.Get("/v1/apps/{appID}/payments", a.handleListPayments)
		r.Group(func(r chi.Router) {
			r.Use(a.adminMiddleware)
			r.Get("/v1/admin/overview", a.handleAdminOverview)
			r.Get("/v1/admin/users", a.handleListAdminUsers)
			r.Get("/v1/admin/users/{accountID}", a.handleGetAdminUser)
			r.Get("/v1/admin/messages/{messageID}", a.handleAdminMessageTrace)
			r.Get("/v1/admin/support/issues", a.handleListSupportIssues)
			r.Post("/v1/admin/support/issues", a.handleCreateSupportIssue)
			r.Patch("/v1/admin/support/issues/{issueID}", a.handleUpdateSupportIssue)
			r.Post("/v1/admin/users/{accountID}/email", a.handleAdminEmailUser)
			r.Post("/v1/admin/emails/broadcast", a.handleAdminBroadcastEmail)
			r.Get("/v1/admin/devices", a.handleListAdminDevices)
			r.Post("/v1/admin/devices", a.handleCreateAdminDevice)
			r.Patch("/v1/admin/devices/{deviceID}", a.handleUpdateAdminDevice)
			r.Get("/v1/admin/apps/routing", a.handleListAdminAppRouting)
			r.Put("/v1/admin/apps/{appID}/device-pin", a.handleAdminSetAppPinnedDevice)
			r.Get("/v1/admin/coupons", a.handleListAdminCoupons)
			r.Get("/v1/admin/coupons/audience/options", a.handleCouponAudienceOptions)
			r.Post("/v1/admin/coupons", a.handleCreateCoupon)
			r.Post("/v1/admin/coupons/{couponID}/apply/preview", a.handlePreviewCouponApplication)
			r.Post("/v1/admin/coupons/{couponID}/apply", a.handleApplyCouponToAccounts)
			r.Post("/v1/admin/coupons/{couponID}/deactivate", a.handleDeactivateCoupon)
			r.Post("/v1/admin/coupons/{couponID}/ban", a.handleBanCouponUser)
		})
	})

	r.Group(func(r chi.Router) {
		r.Use(a.apiKeyMiddleware)
		r.With(
			a.rateLimitMiddleware("sms.send.api_key", limiters.smsSendAPIKey, rateLimitAPIKeyID, "sms send rate limit exceeded; try again later"),
			a.rateLimitMiddleware("sms.send.ip", limiters.smsSendIP, rateLimitRequestIP, "sms send rate limit exceeded; try again later"),
		).Post("/v1/sms/send", a.handleSendSMS)
		r.Get("/v1/messages", a.handleListMessagesByAPIKey)
	})

	return r
}

func (a *application) handleRegister(w http.ResponseWriter, r *http.Request) {
	var req registerRequest
	if err := readJSON(r, &req); err != nil {
		errorJSON(w, http.StatusBadRequest, err.Error())
		return
	}
	req.Email = strings.TrimSpace(strings.ToLower(req.Email))
	if req.Email == "" || req.Password == "" || strings.TrimSpace(req.FullName) == "" {
		errorJSON(w, http.StatusBadRequest, "email, password, and full_name are required")
		return
	}
	if !a.enforceRateLimit(w, r, "auth.register.email", a.limiters.authRegisterEmail, rateLimitEmailKey(req.Email), "too many verification emails requested for this address; try again later") {
		return
	}
	var exists bool
	if err := a.db.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM accounts WHERE email = $1)`, req.Email).Scan(&exists); err != nil {
		errorJSON(w, http.StatusInternalServerError, "failed to inspect account state")
		return
	}
	if exists {
		errorJSON(w, http.StatusConflict, "account already exists")
		return
	}

	passwordHash, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
	if err != nil {
		errorJSON(w, http.StatusInternalServerError, "failed to hash password")
		return
	}

	otp, otpHash, err := generateOTP()
	if err != nil {
		errorJSON(w, http.StatusInternalServerError, "failed to generate otp")
		return
	}

	_, err = a.db.Exec(r.Context(), `
		INSERT INTO pending_registrations (id, email, full_name, password_hash, otp_hash, expires_at, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, NOW(), NOW())
		ON CONFLICT (email) DO UPDATE
		SET full_name = EXCLUDED.full_name,
		    password_hash = EXCLUDED.password_hash,
		    otp_hash = EXCLUDED.otp_hash,
		    expires_at = EXCLUDED.expires_at,
		    updated_at = NOW()
	`, uuid.New(), req.Email, strings.TrimSpace(req.FullName), string(passwordHash), otpHash, time.Now().UTC().Add(a.cfg.RegistrationOTPValidity))
	if err != nil {
		errorJSON(w, http.StatusInternalServerError, "failed to start registration")
		return
	}

	delivery, err := a.sendEmail(req.Email, verificationEmailMessage(otp, a.cfg.RegistrationOTPValidity))
	if err != nil {
		errorJSON(w, http.StatusBadGateway, "failed to deliver verification email")
		return
	}

	writeJSON(w, http.StatusAccepted, map[string]any{
		"pending_registration": true,
		"email":                req.Email,
		"delivery":             delivery,
	})
}

func (a *application) handleVerifyRegistration(w http.ResponseWriter, r *http.Request) {
	var req verifyRegistrationRequest
	if err := readJSON(r, &req); err != nil {
		errorJSON(w, http.StatusBadRequest, err.Error())
		return
	}
	req.Email = strings.TrimSpace(strings.ToLower(req.Email))
	if req.Email == "" || strings.TrimSpace(req.OTP) == "" {
		errorJSON(w, http.StatusBadRequest, "email and otp are required")
		return
	}
	if !a.enforceRateLimit(w, r, "auth.verify.email", a.limiters.authVerifyEmail, rateLimitEmailKey(req.Email), "too many verification attempts for this address; try again later") {
		return
	}

	var fullName, passwordHash, otpHash string
	var expiresAt time.Time
	err := a.db.QueryRow(r.Context(), `
		SELECT full_name, password_hash, otp_hash, expires_at
		FROM pending_registrations
		WHERE email = $1
	`, req.Email).Scan(&fullName, &passwordHash, &otpHash, &expiresAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			errorJSON(w, http.StatusNotFound, "pending registration not found")
			return
		}
		errorJSON(w, http.StatusInternalServerError, "failed to load pending registration")
		return
	}
	if time.Now().UTC().After(expiresAt) {
		errorJSON(w, http.StatusConflict, "verification code expired")
		return
	}
	if otpHash != hashOTP(req.OTP) {
		errorJSON(w, http.StatusUnauthorized, "invalid verification code")
		return
	}

	acc := account{
		ID:        uuid.New(),
		Email:     req.Email,
		FullName:  fullName,
		IsAdmin:   a.isAdminEmail(req.Email),
		CreatedAt: time.Now().UTC(),
	}

	tx, err := a.db.Begin(r.Context())
	if err != nil {
		errorJSON(w, http.StatusInternalServerError, "failed to start verification transaction")
		return
	}
	defer tx.Rollback(r.Context())

	if _, err := tx.Exec(r.Context(), `
		INSERT INTO accounts (id, email, password_hash, full_name, email_verified, created_at)
		VALUES ($1, $2, $3, $4, TRUE, $5)
	`, acc.ID, acc.Email, passwordHash, acc.FullName, acc.CreatedAt); err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "duplicate") {
			errorJSON(w, http.StatusConflict, "account already exists")
			return
		}
		errorJSON(w, http.StatusInternalServerError, "failed to create account")
		return
	}
	if _, err := tx.Exec(r.Context(), `DELETE FROM pending_registrations WHERE email = $1`, req.Email); err != nil {
		errorJSON(w, http.StatusInternalServerError, "failed to finalize registration")
		return
	}
	if err := tx.Commit(r.Context()); err != nil {
		errorJSON(w, http.StatusInternalServerError, "failed to commit registration")
		return
	}

	token, err := a.issueJWT(acc)
	if err != nil {
		errorJSON(w, http.StatusInternalServerError, "failed to issue token")
		return
	}

	writeJSON(w, http.StatusCreated, map[string]any{
		"account": acc,
		"token":   token,
	})
}

func (a *application) handleLogin(w http.ResponseWriter, r *http.Request) {
	var req loginRequest
	if err := readJSON(r, &req); err != nil {
		errorJSON(w, http.StatusBadRequest, err.Error())
		return
	}
	req.Email = strings.TrimSpace(strings.ToLower(req.Email))
	if !a.enforceRateLimit(w, r, "auth.login.email", a.limiters.authLoginEmail, rateLimitEmailKey(req.Email), "too many login attempts for this account; try again later") {
		return
	}

	var acc account
	var passwordHash string
	var emailVerified bool
	err := a.db.QueryRow(r.Context(), `
		SELECT id, email, full_name, created_at, password_hash, email_verified
		FROM accounts
		WHERE email = $1
	`, req.Email).Scan(&acc.ID, &acc.Email, &acc.FullName, &acc.CreatedAt, &passwordHash, &emailVerified)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			errorJSON(w, http.StatusUnauthorized, "invalid credentials")
			return
		}
		errorJSON(w, http.StatusInternalServerError, "failed to load account")
		return
	}

	acc.IsAdmin = a.isAdminEmail(acc.Email)
	if !emailVerified {
		errorJSON(w, http.StatusForbidden, "email address is not verified")
		return
	}

	if err := bcrypt.CompareHashAndPassword([]byte(passwordHash), []byte(req.Password)); err != nil {
		errorJSON(w, http.StatusUnauthorized, "invalid credentials")
		return
	}

	token, err := a.issueJWT(acc)
	if err != nil {
		errorJSON(w, http.StatusInternalServerError, "failed to issue token")
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"account": acc,
		"token":   token,
	})
}

func (a *application) handleForgotPassword(w http.ResponseWriter, r *http.Request) {
	var req forgotPasswordRequest
	if err := readJSON(r, &req); err != nil {
		errorJSON(w, http.StatusBadRequest, err.Error())
		return
	}
	req.Email = strings.TrimSpace(strings.ToLower(req.Email))
	if req.Email == "" {
		errorJSON(w, http.StatusBadRequest, "email is required")
		return
	}
	if !a.enforceRateLimit(w, r, "auth.forgot.email", a.limiters.authForgotEmail, rateLimitEmailKey(req.Email), "too many password reset emails requested for this address; try again later") {
		return
	}

	writeAccepted := func() {
		writeJSON(w, http.StatusAccepted, map[string]any{"accepted": true})
	}

	var accountID uuid.UUID
	var email string
	var emailVerified bool
	err := a.db.QueryRow(r.Context(), `
		SELECT id, email, email_verified
		FROM accounts
		WHERE email = $1
	`, req.Email).Scan(&accountID, &email, &emailVerified)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			writeAccepted()
			return
		}
		errorJSON(w, http.StatusInternalServerError, "failed to inspect account")
		return
	}
	if !emailVerified {
		writeAccepted()
		return
	}

	token, tokenHash, err := generatePasswordResetToken()
	if err != nil {
		errorJSON(w, http.StatusInternalServerError, "failed to prepare password reset")
		return
	}

	tx, err := a.db.Begin(r.Context())
	if err != nil {
		errorJSON(w, http.StatusInternalServerError, "failed to start password reset")
		return
	}
	defer tx.Rollback(r.Context())

	if _, err := tx.Exec(r.Context(), `
		DELETE FROM password_reset_tokens
		WHERE account_id = $1
	`, accountID); err != nil {
		errorJSON(w, http.StatusInternalServerError, "failed to prepare password reset")
		return
	}
	if _, err := tx.Exec(r.Context(), `
		INSERT INTO password_reset_tokens (id, account_id, token_hash, expires_at, created_at)
		VALUES ($1, $2, $3, $4, NOW())
	`, uuid.New(), accountID, tokenHash, time.Now().UTC().Add(a.cfg.PasswordResetValidity)); err != nil {
		errorJSON(w, http.StatusInternalServerError, "failed to store password reset")
		return
	}
	if err := tx.Commit(r.Context()); err != nil {
		errorJSON(w, http.StatusInternalServerError, "failed to finalize password reset")
		return
	}

	resetURL := strings.TrimRight(a.cfg.FrontendBaseURL, "/") + "/reset-password?token=" + token
	if _, err := a.sendEmail(email, passwordResetEmailMessage(resetURL, a.cfg.PasswordResetValidity)); err != nil {
		a.logger.Printf("password reset email delivery failed for %s: %v", email, err)
	}

	writeAccepted()
}

func (a *application) handleResetPassword(w http.ResponseWriter, r *http.Request) {
	var req resetPasswordRequest
	if err := readJSON(r, &req); err != nil {
		errorJSON(w, http.StatusBadRequest, err.Error())
		return
	}
	req.Token = strings.TrimSpace(req.Token)
	if req.Token == "" || req.Password == "" {
		errorJSON(w, http.StatusBadRequest, "token and password are required")
		return
	}

	var resetID uuid.UUID
	var accountID uuid.UUID
	var expiresAt time.Time
	err := a.db.QueryRow(r.Context(), `
		SELECT id, account_id, expires_at
		FROM password_reset_tokens
		WHERE token_hash = $1 AND used_at IS NULL
	`, hashPasswordResetToken(req.Token)).Scan(&resetID, &accountID, &expiresAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			errorJSON(w, http.StatusBadRequest, "invalid or expired reset link")
			return
		}
		errorJSON(w, http.StatusInternalServerError, "failed to inspect password reset")
		return
	}
	if time.Now().UTC().After(expiresAt) {
		if _, err := a.db.Exec(r.Context(), `DELETE FROM password_reset_tokens WHERE id = $1`, resetID); err != nil {
			a.logger.Printf("failed to remove expired password reset %s: %v", resetID, err)
		}
		errorJSON(w, http.StatusBadRequest, "invalid or expired reset link")
		return
	}

	passwordHash, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
	if err != nil {
		errorJSON(w, http.StatusInternalServerError, "failed to hash password")
		return
	}

	tx, err := a.db.Begin(r.Context())
	if err != nil {
		errorJSON(w, http.StatusInternalServerError, "failed to start password reset")
		return
	}
	defer tx.Rollback(r.Context())

	tag, err := tx.Exec(r.Context(), `
		UPDATE password_reset_tokens
		SET used_at = NOW()
		WHERE id = $1 AND used_at IS NULL AND expires_at > NOW()
	`, resetID)
	if err != nil {
		errorJSON(w, http.StatusInternalServerError, "failed to finalize password reset")
		return
	}
	if tag.RowsAffected() != 1 {
		errorJSON(w, http.StatusBadRequest, "invalid or expired reset link")
		return
	}
	if _, err := tx.Exec(r.Context(), `
		UPDATE accounts
		SET password_hash = $1
		WHERE id = $2
	`, string(passwordHash), accountID); err != nil {
		errorJSON(w, http.StatusInternalServerError, "failed to update password")
		return
	}
	if _, err := tx.Exec(r.Context(), `
		DELETE FROM password_reset_tokens
		WHERE account_id = $1
	`, accountID); err != nil {
		errorJSON(w, http.StatusInternalServerError, "failed to clean up password resets")
		return
	}
	if err := tx.Commit(r.Context()); err != nil {
		errorJSON(w, http.StatusInternalServerError, "failed to commit password reset")
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{"password_reset": true})
}

func (a *application) handleChangePassword(w http.ResponseWriter, r *http.Request) {
	acc, ok := accountFromContext(r.Context())
	if !ok {
		errorJSON(w, http.StatusUnauthorized, "missing account context")
		return
	}

	var req changePasswordRequest
	if err := readJSON(r, &req); err != nil {
		errorJSON(w, http.StatusBadRequest, err.Error())
		return
	}
	if req.CurrentPassword == "" || req.NewPassword == "" {
		errorJSON(w, http.StatusBadRequest, "current_password and new_password are required")
		return
	}
	if req.CurrentPassword == req.NewPassword {
		errorJSON(w, http.StatusBadRequest, "new password must be different")
		return
	}

	var passwordHash string
	if err := a.db.QueryRow(r.Context(), `
		SELECT password_hash
		FROM accounts
		WHERE id = $1
	`, acc.ID).Scan(&passwordHash); err != nil {
		errorJSON(w, http.StatusInternalServerError, "failed to verify current password")
		return
	}
	if err := bcrypt.CompareHashAndPassword([]byte(passwordHash), []byte(req.CurrentPassword)); err != nil {
		errorJSON(w, http.StatusUnauthorized, "current password is incorrect")
		return
	}

	newPasswordHash, err := bcrypt.GenerateFromPassword([]byte(req.NewPassword), bcrypt.DefaultCost)
	if err != nil {
		errorJSON(w, http.StatusInternalServerError, "failed to hash password")
		return
	}

	tx, err := a.db.Begin(r.Context())
	if err != nil {
		errorJSON(w, http.StatusInternalServerError, "failed to start password change")
		return
	}
	defer tx.Rollback(r.Context())

	if _, err := tx.Exec(r.Context(), `
		UPDATE accounts
		SET password_hash = $1
		WHERE id = $2
	`, string(newPasswordHash), acc.ID); err != nil {
		errorJSON(w, http.StatusInternalServerError, "failed to update password")
		return
	}
	if _, err := tx.Exec(r.Context(), `
		DELETE FROM password_reset_tokens
		WHERE account_id = $1
	`, acc.ID); err != nil {
		errorJSON(w, http.StatusInternalServerError, "failed to clear pending password resets")
		return
	}
	if err := tx.Commit(r.Context()); err != nil {
		errorJSON(w, http.StatusInternalServerError, "failed to commit password change")
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{"password_changed": true})
}

func (a *application) handleMe(w http.ResponseWriter, r *http.Request) {
	acc, ok := accountFromContext(r.Context())
	if !ok {
		errorJSON(w, http.StatusUnauthorized, "missing account context")
		return
	}

	var out account
	err := a.db.QueryRow(r.Context(), `
		SELECT id, email, full_name, created_at
		FROM accounts
		WHERE id = $1
	`, acc.ID).Scan(&out.ID, &out.Email, &out.FullName, &out.CreatedAt)
	if err != nil {
		errorJSON(w, http.StatusInternalServerError, "failed to load account")
		return
	}
	out.IsAdmin = a.isAdminEmail(out.Email)

	writeJSON(w, http.StatusOK, out)
}

func (a *application) handleDashboard(w http.ResponseWriter, r *http.Request) {
	acc, ok := accountFromContext(r.Context())
	if !ok {
		errorJSON(w, http.StatusUnauthorized, "missing account context")
		return
	}

	accountOut := account{
		ID:      acc.ID,
		Email:   acc.Email,
		IsAdmin: acc.IsAdmin,
	}
	if err := a.db.QueryRow(r.Context(), `
		SELECT full_name, created_at
		FROM accounts
		WHERE id = $1
	`, acc.ID).Scan(&accountOut.FullName, &accountOut.CreatedAt); err != nil {
		errorJSON(w, http.StatusInternalServerError, "failed to load dashboard account")
		return
	}

	appRows, err := a.db.Query(r.Context(), `
		SELECT
			a.id,
			a.name,
			am.role,
			COALESCE(w.balance_kes, 0),
			(SELECT COUNT(*) FROM messages m WHERE m.app_id = a.id),
			(SELECT COUNT(*) FROM messages m WHERE m.app_id = a.id AND m.status = 'queued'),
			(SELECT COUNT(*) FROM messages m WHERE m.app_id = a.id AND m.status = 'sent'),
			(SELECT COUNT(*) FROM api_keys k WHERE k.app_id = a.id AND k.status = 'active'),
			(SELECT MAX(m.created_at) FROM messages m WHERE m.app_id = a.id)
		FROM apps a
		INNER JOIN app_members am ON am.app_id = a.id
		LEFT JOIN app_wallets w ON w.app_id = a.id
		WHERE am.account_id = $1
		ORDER BY a.created_at DESC
	`, acc.ID)
	if err != nil {
		errorJSON(w, http.StatusInternalServerError, "failed to load app summaries")
		return
	}
	defer appRows.Close()

	summaries := make([]dashboardAppSummary, 0)
	totals := map[string]any{
		"apps":                0,
		"wallet_balance_kes":  0.0,
		"messages":            0,
		"queued_messages":     0,
		"successful_messages": 0,
		"active_api_keys":     0,
	}
	for appRows.Next() {
		var item dashboardAppSummary
		if err := appRows.Scan(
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
			errorJSON(w, http.StatusInternalServerError, "failed to scan app summaries")
			return
		}
		totals["apps"] = totals["apps"].(int) + 1
		totals["wallet_balance_kes"] = totals["wallet_balance_kes"].(float64) + item.WalletBalanceKES
		totals["messages"] = totals["messages"].(int) + item.TotalMessages
		totals["queued_messages"] = totals["queued_messages"].(int) + item.QueuedMessages
		totals["successful_messages"] = totals["successful_messages"].(int) + item.SuccessfulMessages
		totals["active_api_keys"] = totals["active_api_keys"].(int) + item.ActiveAPIKeys
		summaries = append(summaries, item)
	}

	payments, err := a.listPaymentsForAccount(r.Context(), acc.ID, 8)
	if err != nil {
		errorJSON(w, http.StatusInternalServerError, "failed to load recent payments")
		return
	}
	messages, err := a.listMessagesForAccount(r.Context(), acc.ID, 10)
	if err != nil {
		errorJSON(w, http.StatusInternalServerError, "failed to load recent messages")
		return
	}
	refills, err := a.listWalletTransactionsForAccount(r.Context(), acc.ID, 8)
	if err != nil {
		errorJSON(w, http.StatusInternalServerError, "failed to load recent refills")
		return
	}
	invitations, err := a.listInvitationsForEmail(r.Context(), acc.Email)
	if err != nil {
		errorJSON(w, http.StatusInternalServerError, "failed to load pending invitations")
		return
	}

	writeJSON(w, http.StatusOK, dashboardOverview{
		Account:             accountOut,
		Totals:              totals,
		AppSummaries:        summaries,
		RecentPayments:      payments,
		RecentMessages:      messages,
		RecentWalletRefills: refills,
		PendingInvitations:  invitations,
	})
}

func (a *application) handleCreateApp(w http.ResponseWriter, r *http.Request) {
	acc, _ := accountFromContext(r.Context())
	var req createAppRequest
	if err := readJSON(r, &req); err != nil {
		errorJSON(w, http.StatusBadRequest, err.Error())
		return
	}
	if strings.TrimSpace(req.Name) == "" {
		errorJSON(w, http.StatusBadRequest, "name is required")
		return
	}

	appID := uuid.New()
	now := time.Now().UTC()

	tx, err := a.db.Begin(r.Context())
	if err != nil {
		errorJSON(w, http.StatusInternalServerError, "failed to start transaction")
		return
	}
	defer tx.Rollback(r.Context())

	if _, err := tx.Exec(r.Context(), `
		INSERT INTO apps (id, owner_account_id, name, webhook_url, created_at)
		VALUES ($1, $2, $3, $4, $5)
	`, appID, acc.ID, strings.TrimSpace(req.Name), nil, now); err != nil {
		errorJSON(w, http.StatusInternalServerError, "failed to create app")
		return
	}
	if _, err := tx.Exec(r.Context(), `
		INSERT INTO app_members (app_id, account_id, role, created_at)
		VALUES ($1, $2, 'owner', $3)
	`, appID, acc.ID, now); err != nil {
		errorJSON(w, http.StatusInternalServerError, "failed to create membership")
		return
	}
	if _, err := tx.Exec(r.Context(), `
		INSERT INTO app_wallets (app_id, balance_kes, updated_at)
		VALUES ($1, 0, $2)
		ON CONFLICT (app_id) DO NOTHING
	`, appID, now); err != nil {
		errorJSON(w, http.StatusInternalServerError, "failed to create wallet")
		return
	}
	if err := tx.Commit(r.Context()); err != nil {
		errorJSON(w, http.StatusInternalServerError, "failed to commit app")
		return
	}

	app := appRecord{
		ID:        appID,
		Name:      strings.TrimSpace(req.Name),
		OwnerID:   acc.ID,
		CreatedAt: now,
		Role:      "owner",
		Topics:    a.buildTopics(appID),
	}

	writeJSON(w, http.StatusCreated, app)
}

func (a *application) handleListApps(w http.ResponseWriter, r *http.Request) {
	acc, _ := accountFromContext(r.Context())
	rows, err := a.db.Query(r.Context(), `
		SELECT a.id, a.name, a.webhook_url, a.owner_account_id, a.created_at, am.role
		FROM apps a
		INNER JOIN app_members am ON am.app_id = a.id
		WHERE am.account_id = $1
		ORDER BY a.created_at DESC
	`, acc.ID)
	if err != nil {
		errorJSON(w, http.StatusInternalServerError, "failed to list apps")
		return
	}
	defer rows.Close()

	apps := make([]appRecord, 0)
	for rows.Next() {
		var app appRecord
		if err := rows.Scan(&app.ID, &app.Name, &app.Webhook, &app.OwnerID, &app.CreatedAt, &app.Role); err != nil {
			errorJSON(w, http.StatusInternalServerError, "failed to scan apps")
			return
		}
		app.Topics = a.buildTopics(app.ID)
		apps = append(apps, app)
	}

	writeJSON(w, http.StatusOK, map[string]any{"apps": apps})
}

func (a *application) handleGetApp(w http.ResponseWriter, r *http.Request) {
	acc, _ := accountFromContext(r.Context())
	appID, err := uuid.Parse(chi.URLParam(r, "appID"))
	if err != nil {
		errorJSON(w, http.StatusBadRequest, "invalid app id")
		return
	}
	role, err := a.appRole(r.Context(), appID, acc.ID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			errorJSON(w, http.StatusForbidden, "app access denied")
			return
		}
		errorJSON(w, http.StatusInternalServerError, "failed to verify membership")
		return
	}

	var app appRecord
	app.Owner = &account{}
	err = a.db.QueryRow(r.Context(), `
		SELECT a.id, a.name, a.webhook_url, a.owner_account_id, a.created_at,
		       o.id, o.email, o.full_name, o.created_at
		FROM apps a
		INNER JOIN accounts o ON o.id = a.owner_account_id
		WHERE a.id = $1
	`, appID).Scan(
		&app.ID, &app.Name, &app.Webhook, &app.OwnerID, &app.CreatedAt,
		&app.Owner.ID, &app.Owner.Email, &app.Owner.FullName, &app.Owner.CreatedAt,
	)
	if err != nil {
		errorJSON(w, http.StatusInternalServerError, "failed to load app")
		return
	}
	app.Owner.IsAdmin = a.isAdminEmail(app.Owner.Email)
	app.Role = role
	app.Topics = a.buildTopics(app.ID)

	memberRows, err := a.db.Query(r.Context(), `
		SELECT am.account_id, ac.email, ac.full_name, am.role, am.created_at
		FROM app_members am
		INNER JOIN accounts ac ON ac.id = am.account_id
		WHERE am.app_id = $1
		ORDER BY am.created_at ASC
	`, appID)
	if err != nil {
		errorJSON(w, http.StatusInternalServerError, "failed to load members")
		return
	}
	defer memberRows.Close()
	members := make([]appMember, 0)
	for memberRows.Next() {
		var m appMember
		if err := memberRows.Scan(&m.AccountID, &m.Email, &m.FullName, &m.Role, &m.CreatedAt); err != nil {
			errorJSON(w, http.StatusInternalServerError, "failed to scan members")
			return
		}
		members = append(members, m)
	}
	app.Members = members

	writeJSON(w, http.StatusOK, app)
}

func (a *application) handleAppOverview(w http.ResponseWriter, r *http.Request) {
	acc, _ := accountFromContext(r.Context())
	appID, err := uuid.Parse(chi.URLParam(r, "appID"))
	if err != nil {
		errorJSON(w, http.StatusBadRequest, "invalid app id")
		return
	}
	if ok, err := a.requireAppMember(r.Context(), appID, acc.ID); err != nil || !ok {
		if err != nil {
			errorJSON(w, http.StatusInternalServerError, "failed to verify membership")
			return
		}
		errorJSON(w, http.StatusForbidden, "app access denied")
		return
	}

	app, err := a.loadAppRecord(r.Context(), appID, acc.ID)
	if err != nil {
		errorJSON(w, http.StatusInternalServerError, "failed to load app")
		return
	}
	wallet, err := a.getWalletSummary(r.Context(), appID)
	if err != nil {
		errorJSON(w, http.StatusInternalServerError, "failed to load wallet")
		return
	}
	stats, breakdown, err := a.getAppStats(r.Context(), appID)
	if err != nil {
		errorJSON(w, http.StatusInternalServerError, "failed to load app stats")
		return
	}
	messages, err := a.listMessagesForApp(r.Context(), appID, 8)
	if err != nil {
		errorJSON(w, http.StatusInternalServerError, "failed to load recent messages")
		return
	}
	payments, err := a.listPaymentsForApp(r.Context(), appID, 8)
	if err != nil {
		errorJSON(w, http.StatusInternalServerError, "failed to load recent payments")
		return
	}
	refills, err := a.listWalletTransactionsForApp(r.Context(), appID, 8)
	if err != nil {
		errorJSON(w, http.StatusInternalServerError, "failed to load wallet refills")
		return
	}
	keys, err := a.listAPIKeysForApp(r.Context(), appID)
	if err != nil {
		errorJSON(w, http.StatusInternalServerError, "failed to load api keys")
		return
	}
	pinnedDevice, err := a.loadPinnedDeviceForApp(r.Context(), appID)
	if err != nil {
		errorJSON(w, http.StatusInternalServerError, "failed to load pinned device")
		return
	}

	writeJSON(w, http.StatusOK, appOverview{
		App:                 app,
		Wallet:              wallet,
		Stats:               stats,
		StatusBreakdown:     breakdown,
		PinnedDevice:        pinnedDevice,
		RecentMessages:      messages,
		RecentPayments:      payments,
		RecentWalletRefills: refills,
		APIKeys:             keys,
		APIKeyPlans:         listAPIKeyBillingPlans(),
	})
}

func (a *application) handleAdminSetAppPinnedDevice(w http.ResponseWriter, r *http.Request) {
	appID, err := uuid.Parse(chi.URLParam(r, "appID"))
	if err != nil {
		errorJSON(w, http.StatusBadRequest, "invalid app id")
		return
	}

	var req setAppPinnedDeviceRequest
	if err := readJSON(r, &req); err != nil {
		errorJSON(w, http.StatusBadRequest, err.Error())
		return
	}

	var deviceID *string
	if trimmed := strings.TrimSpace(req.DeviceID); trimmed != "" {
		deviceID = &trimmed
	}
	if err := a.updateAppPinnedDevice(r.Context(), appID, deviceID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			errorJSON(w, http.StatusNotFound, "device not found")
			return
		}
		errorJSON(w, http.StatusInternalServerError, "failed to update device pinning")
		return
	}
	summary, err := a.loadAdminAppRoutingSummary(r.Context(), appID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			errorJSON(w, http.StatusNotFound, "app not found")
			return
		}
		errorJSON(w, http.StatusInternalServerError, "failed to reload app routing")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"app_routing": summary,
	})
}

func (a *application) handleListAdminAppRouting(w http.ResponseWriter, r *http.Request) {
	apps, err := a.listAdminAppRoutingSummaries(r.Context())
	if err != nil {
		errorJSON(w, http.StatusInternalServerError, "failed to load app routing")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"apps": apps,
	})
}

func (a *application) handleAppWallet(w http.ResponseWriter, r *http.Request) {
	acc, _ := accountFromContext(r.Context())
	appID, err := uuid.Parse(chi.URLParam(r, "appID"))
	if err != nil {
		errorJSON(w, http.StatusBadRequest, "invalid app id")
		return
	}
	if ok, err := a.requireAppMember(r.Context(), appID, acc.ID); err != nil || !ok {
		if err != nil {
			errorJSON(w, http.StatusInternalServerError, "failed to verify membership")
			return
		}
		errorJSON(w, http.StatusForbidden, "app access denied")
		return
	}
	wallet, err := a.getWalletSummary(r.Context(), appID)
	if err != nil {
		errorJSON(w, http.StatusInternalServerError, "failed to load wallet")
		return
	}
	transactions, err := a.listWalletTransactionsForApp(r.Context(), appID, 25)
	if err != nil {
		errorJSON(w, http.StatusInternalServerError, "failed to load wallet transactions")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"wallet":       wallet,
		"transactions": transactions,
	})
}

func (a *application) handleBalanceRefill(w http.ResponseWriter, r *http.Request) {
	acc, _ := accountFromContext(r.Context())
	appID, err := uuid.Parse(chi.URLParam(r, "appID"))
	if err != nil {
		errorJSON(w, http.StatusBadRequest, "invalid app id")
		return
	}
	if ok, err := a.requireAppOwner(r.Context(), appID, acc.ID); err != nil || !ok {
		if err != nil {
			errorJSON(w, http.StatusInternalServerError, "failed to verify ownership")
			return
		}
		errorJSON(w, http.StatusForbidden, "owner access required")
		return
	}

	var req balanceRefillRequest
	if err := readJSON(r, &req); err != nil {
		errorJSON(w, http.StatusBadRequest, err.Error())
		return
	}
	if strings.TrimSpace(req.PhoneNumber) == "" || req.AmountKES <= 0 {
		errorJSON(w, http.StatusBadRequest, "phone_number and a positive amount_kes are required")
		return
	}

	tx, err := a.db.Begin(r.Context())
	if err != nil {
		errorJSON(w, http.StatusInternalServerError, "failed to start transaction")
		return
	}
	defer tx.Rollback(r.Context())

	payment, err := a.createPendingPayment(r.Context(), tx, appID, nil, acc.ID, "mpesa", "wallet_topup", req.PhoneNumber, req.AmountKES)
	if err != nil {
		errorJSON(w, http.StatusInternalServerError, "failed to create refill payment")
		return
	}
	if err := tx.Commit(r.Context()); err != nil {
		errorJSON(w, http.StatusInternalServerError, "failed to commit refill")
		return
	}

	payment, err = a.startWalletTopupPayment(r.Context(), payment, req.PhoneNumber)
	if err != nil {
		errorJSON(w, http.StatusBadGateway, err.Error())
		return
	}
	wallet, err := a.getWalletSummary(r.Context(), appID)
	if err != nil {
		errorJSON(w, http.StatusInternalServerError, "failed to refresh wallet")
		return
	}

	writeJSON(w, http.StatusCreated, map[string]any{
		"payment": payment,
		"wallet":  wallet,
	})
}

func (a *application) handlePaystackRefill(w http.ResponseWriter, r *http.Request) {
	acc, _ := accountFromContext(r.Context())
	appID, err := uuid.Parse(chi.URLParam(r, "appID"))
	if err != nil {
		errorJSON(w, http.StatusBadRequest, "invalid app id")
		return
	}
	if ok, err := a.requireAppOwner(r.Context(), appID, acc.ID); err != nil || !ok {
		if err != nil {
			errorJSON(w, http.StatusInternalServerError, "failed to verify ownership")
			return
		}
		errorJSON(w, http.StatusForbidden, "owner access required")
		return
	}

	var req paystackRefillRequest
	if err := readJSON(r, &req); err != nil {
		errorJSON(w, http.StatusBadRequest, err.Error())
		return
	}
	email := strings.TrimSpace(strings.ToLower(req.Email))
	if email == "" {
		email = acc.Email
	}
	if email == "" || req.AmountKES <= 0 {
		errorJSON(w, http.StatusBadRequest, "email and a positive amount_kes are required")
		return
	}

	tx, err := a.db.Begin(r.Context())
	if err != nil {
		errorJSON(w, http.StatusInternalServerError, "failed to start transaction")
		return
	}
	defer tx.Rollback(r.Context())

	contact := strings.TrimSpace(req.PhoneNumber)
	if contact == "" {
		contact = email
	}
	payment, err := a.createPendingPayment(r.Context(), tx, appID, nil, acc.ID, "paystack", "wallet_topup", contact, req.AmountKES)
	if err != nil {
		errorJSON(w, http.StatusInternalServerError, "failed to create refill payment")
		return
	}
	if err := tx.Commit(r.Context()); err != nil {
		errorJSON(w, http.StatusInternalServerError, "failed to commit refill")
		return
	}

	payment, initResponse, err := a.startPaystackWalletTopup(r.Context(), payment, email)
	if err != nil {
		errorJSON(w, http.StatusBadGateway, err.Error())
		return
	}

	writeJSON(w, http.StatusCreated, map[string]any{
		"payment":           payment,
		"authorization_url": initResponse.Data.AuthorizationURL,
		"reference":         initResponse.Data.Reference,
		"access_code":       initResponse.Data.AccessCode,
		"customer_email":    email,
		"payment_provider":  "paystack",
		"paystack_checkout": true,
	})
}

func (a *application) handleVerifyPaystackRefill(w http.ResponseWriter, r *http.Request) {
	acc, _ := accountFromContext(r.Context())
	appID, err := uuid.Parse(chi.URLParam(r, "appID"))
	if err != nil {
		errorJSON(w, http.StatusBadRequest, "invalid app id")
		return
	}
	if ok, err := a.requireAppOwner(r.Context(), appID, acc.ID); err != nil || !ok {
		if err != nil {
			errorJSON(w, http.StatusInternalServerError, "failed to verify ownership")
			return
		}
		errorJSON(w, http.StatusForbidden, "owner access required")
		return
	}

	var req paystackVerifyRequest
	if err := readJSON(r, &req); err != nil {
		errorJSON(w, http.StatusBadRequest, err.Error())
		return
	}
	req.Reference = strings.TrimSpace(req.Reference)
	if req.Reference == "" {
		errorJSON(w, http.StatusBadRequest, "reference is required")
		return
	}

	payment, verification, err := a.verifyPaystackWalletTopup(r.Context(), req.Reference)
	if err != nil {
		errorJSON(w, http.StatusBadGateway, err.Error())
		return
	}
	if payment.AppID != appID {
		errorJSON(w, http.StatusForbidden, "app access denied")
		return
	}
	wallet, err := a.getWalletSummary(r.Context(), appID)
	if err != nil {
		errorJSON(w, http.StatusInternalServerError, "failed to refresh wallet")
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"payment":      payment,
		"verification": verification,
		"wallet":       wallet,
	})
}

func (a *application) handleInviteMember(w http.ResponseWriter, r *http.Request) {
	acc, _ := accountFromContext(r.Context())
	appID, err := uuid.Parse(chi.URLParam(r, "appID"))
	if err != nil {
		errorJSON(w, http.StatusBadRequest, "invalid app id")
		return
	}
	if ok, err := a.requireAppOwner(r.Context(), appID, acc.ID); err != nil || !ok {
		if err != nil {
			errorJSON(w, http.StatusInternalServerError, "failed to verify ownership")
			return
		}
		errorJSON(w, http.StatusForbidden, "owner access required")
		return
	}

	var req inviteRequest
	if err := readJSON(r, &req); err != nil {
		errorJSON(w, http.StatusBadRequest, err.Error())
		return
	}
	email := strings.TrimSpace(strings.ToLower(req.Email))
	if email == "" {
		errorJSON(w, http.StatusBadRequest, "email is required")
		return
	}
	if !a.enforceRateLimit(w, r, "invite.target_email", a.limiters.inviteTargetEmail, rateLimitEmailKey(email), "too many invitations have been sent to this address; try again later") {
		return
	}
	registered, err := a.emailHasAccount(r.Context(), email)
	if err != nil {
		errorJSON(w, http.StatusInternalServerError, "failed to inspect invitee state")
		return
	}
	if !registered {
		errorJSON(w, http.StatusConflict, "the invited member email must already be registered on DevSMS")
		return
	}

	var alreadyMember bool
	if err := a.db.QueryRow(r.Context(), `
		SELECT EXISTS(
			SELECT 1
			FROM app_members am
			INNER JOIN accounts ac ON ac.id = am.account_id
			WHERE am.app_id = $1 AND LOWER(ac.email) = LOWER($2)
		)
	`, appID, email).Scan(&alreadyMember); err != nil {
		errorJSON(w, http.StatusInternalServerError, "failed to verify existing membership")
		return
	}
	if alreadyMember {
		errorJSON(w, http.StatusConflict, "this account is already a member of the app")
		return
	}

	var pendingInvite bool
	if err := a.db.QueryRow(r.Context(), `
		SELECT EXISTS(
			SELECT 1
			FROM app_invitations
			WHERE app_id = $1
			  AND LOWER(email) = LOWER($2)
			  AND status = 'pending'
			  AND expires_at > NOW()
		)
	`, appID, email).Scan(&pendingInvite); err != nil {
		errorJSON(w, http.StatusInternalServerError, "failed to inspect existing invitations")
		return
	}
	if pendingInvite {
		errorJSON(w, http.StatusConflict, "a pending invitation already exists for this email")
		return
	}

	invite := invitation{
		ID:        uuid.New(),
		AppID:     appID,
		Email:     email,
		Role:      "member",
		Token:     uuid.NewString(),
		Status:    "pending",
		ExpiresAt: time.Now().UTC().Add(7 * 24 * time.Hour),
		CreatedAt: time.Now().UTC(),
	}

	var appName string
	if err := a.db.QueryRow(r.Context(), `SELECT name FROM apps WHERE id = $1`, appID).Scan(&appName); err != nil {
		errorJSON(w, http.StatusInternalServerError, "failed to load app name")
		return
	}
	invite.AppName = appName

	_, err = a.db.Exec(r.Context(), `
		INSERT INTO app_invitations (id, app_id, email, role, token, status, invited_by, expires_at, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
	`, invite.ID, invite.AppID, invite.Email, invite.Role, invite.Token, invite.Status, acc.ID, invite.ExpiresAt, invite.CreatedAt)
	if err != nil {
		errorJSON(w, http.StatusInternalServerError, "failed to create invitation")
		return
	}

	inviteURL := strings.TrimRight(a.cfg.FrontendBaseURL, "/") + "/invite/" + invite.Token
	delivery, err := a.sendEmail(invite.Email, invitationEmailMessage(appName, inviteURL, invite.Email, invite.ExpiresAt))
	if err != nil {
		errorJSON(w, http.StatusBadGateway, "failed to send invitation email")
		return
	}

	writeJSON(w, http.StatusCreated, map[string]any{
		"invitation":     invite,
		"invite_url":     inviteURL,
		"delivery":       delivery,
		"invitee_exists": registered,
	})
}

func (a *application) handleGetInvitation(w http.ResponseWriter, r *http.Request) {
	token := chi.URLParam(r, "token")
	invite, registered, err := a.loadInvitationByToken(r.Context(), token)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			errorJSON(w, http.StatusNotFound, "invitation not found")
			return
		}
		errorJSON(w, http.StatusInternalServerError, "failed to load invitation")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"invitation":     invite,
		"invitee_exists": registered,
	})
}

func (a *application) handleListMyInvitations(w http.ResponseWriter, r *http.Request) {
	acc, _ := accountFromContext(r.Context())
	invitations, err := a.listInvitationsForEmail(r.Context(), acc.Email)
	if err != nil {
		errorJSON(w, http.StatusInternalServerError, "failed to load invitations")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"invitations": invitations})
}

func (a *application) handleAcceptInvitation(w http.ResponseWriter, r *http.Request) {
	acc, _ := accountFromContext(r.Context())
	token := chi.URLParam(r, "token")
	if token == "" {
		errorJSON(w, http.StatusBadRequest, "token is required")
		return
	}

	var invite invitation
	err := a.db.QueryRow(r.Context(), `
		SELECT id, app_id, email, role, token, status, expires_at, created_at
		FROM app_invitations
		WHERE token = $1
	`, token).Scan(&invite.ID, &invite.AppID, &invite.Email, &invite.Role, &invite.Token, &invite.Status, &invite.ExpiresAt, &invite.CreatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			errorJSON(w, http.StatusNotFound, "invitation not found")
			return
		}
		errorJSON(w, http.StatusInternalServerError, "failed to load invitation")
		return
	}
	if invite.Status != "pending" || time.Now().UTC().After(invite.ExpiresAt) {
		errorJSON(w, http.StatusConflict, "invitation is no longer valid")
		return
	}
	if !strings.EqualFold(invite.Email, acc.Email) {
		errorJSON(w, http.StatusForbidden, "invitation email does not match the signed-in account")
		return
	}

	tx, err := a.db.Begin(r.Context())
	if err != nil {
		errorJSON(w, http.StatusInternalServerError, "failed to start transaction")
		return
	}
	defer tx.Rollback(r.Context())

	if _, err := tx.Exec(r.Context(), `
		INSERT INTO app_members (app_id, account_id, role, created_at)
		VALUES ($1, $2, 'member', NOW())
		ON CONFLICT (app_id, account_id) DO NOTHING
	`, invite.AppID, acc.ID); err != nil {
		errorJSON(w, http.StatusInternalServerError, "failed to add member")
		return
	}
	if _, err := tx.Exec(r.Context(), `
		UPDATE app_invitations
		SET status = 'accepted',
		    accepted_by_account_id = $2
		WHERE id = $1
	`, invite.ID, acc.ID); err != nil {
		errorJSON(w, http.StatusInternalServerError, "failed to update invitation")
		return
	}
	if err := tx.Commit(r.Context()); err != nil {
		errorJSON(w, http.StatusInternalServerError, "failed to commit acceptance")
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{"accepted": true, "app_id": invite.AppID})
}

func (a *application) handleRemoveMember(w http.ResponseWriter, r *http.Request) {
	acc, _ := accountFromContext(r.Context())
	appID, err := uuid.Parse(chi.URLParam(r, "appID"))
	if err != nil {
		errorJSON(w, http.StatusBadRequest, "invalid app id")
		return
	}
	targetID, err := uuid.Parse(chi.URLParam(r, "accountID"))
	if err != nil {
		errorJSON(w, http.StatusBadRequest, "invalid account id")
		return
	}
	if ok, err := a.requireAppOwner(r.Context(), appID, acc.ID); err != nil || !ok {
		if err != nil {
			errorJSON(w, http.StatusInternalServerError, "failed to verify ownership")
			return
		}
		errorJSON(w, http.StatusForbidden, "owner access required")
		return
	}
	if acc.ID == targetID {
		errorJSON(w, http.StatusBadRequest, "owner cannot remove themselves")
		return
	}

	commandTag, err := a.db.Exec(r.Context(), `
		DELETE FROM app_members
		WHERE app_id = $1 AND account_id = $2
	`, appID, targetID)
	if err != nil {
		errorJSON(w, http.StatusInternalServerError, "failed to remove member")
		return
	}
	if commandTag.RowsAffected() == 0 {
		errorJSON(w, http.StatusNotFound, "member not found")
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{"removed": true})
}

func (a *application) handleListAPIKeys(w http.ResponseWriter, r *http.Request) {
	acc, _ := accountFromContext(r.Context())
	appID, err := uuid.Parse(chi.URLParam(r, "appID"))
	if err != nil {
		errorJSON(w, http.StatusBadRequest, "invalid app id")
		return
	}
	if ok, err := a.requireAppMember(r.Context(), appID, acc.ID); err != nil || !ok {
		if err != nil {
			errorJSON(w, http.StatusInternalServerError, "failed to verify membership")
			return
		}
		errorJSON(w, http.StatusForbidden, "app access denied")
		return
	}

	rows, err := a.db.Query(r.Context(), `
		SELECT id, name, key_prefix, status, COALESCE(encrypted_secret, '') <> '', weekly_price_kes,
		       COALESCE(billing_plan, $2), expires_at, created_at
		FROM api_keys
		WHERE app_id = $1
		ORDER BY created_at DESC
	`, appID, defaultAPIKeyBillingPlanCode)
	if err != nil {
		errorJSON(w, http.StatusInternalServerError, "failed to list api keys")
		return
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
			errorJSON(w, http.StatusInternalServerError, "failed to scan api keys")
			return
		}
		hydrateAPIKeySummary(&item)
		keys = append(keys, item)
	}

	writeJSON(w, http.StatusOK, map[string]any{"api_keys": keys})
}

func (a *application) handleCreateAPIKey(w http.ResponseWriter, r *http.Request) {
	acc, _ := accountFromContext(r.Context())
	appID, err := uuid.Parse(chi.URLParam(r, "appID"))
	if err != nil {
		errorJSON(w, http.StatusBadRequest, "invalid app id")
		return
	}
	if ok, err := a.requireAppOwner(r.Context(), appID, acc.ID); err != nil || !ok {
		if err != nil {
			errorJSON(w, http.StatusInternalServerError, "failed to verify ownership")
			return
		}
		errorJSON(w, http.StatusForbidden, "owner access required")
		return
	}

	var req apiKeyCreateRequest
	if err := readJSON(r, &req); err != nil {
		errorJSON(w, http.StatusBadRequest, err.Error())
		return
	}
	if strings.TrimSpace(req.Name) == "" {
		errorJSON(w, http.StatusBadRequest, "name is required")
		return
	}
	plan, err := normalizeAPIKeyBillingPlan(req.BillingPlan)
	if err != nil {
		errorJSON(w, http.StatusBadRequest, err.Error())
		return
	}

	plainKey, prefix, keyHash, err := generateAPIKey()
	if err != nil {
		errorJSON(w, http.StatusInternalServerError, "failed to generate api key")
		return
	}
	encryptedSecret, err := encryptSecret(plainKey, a.cfg.SecretEncryptionKey)
	if err != nil {
		errorJSON(w, http.StatusInternalServerError, "failed to secure api key")
		return
	}
	keyID := uuid.New()
	now := time.Now().UTC()

	tx, err := a.db.Begin(r.Context())
	if err != nil {
		errorJSON(w, http.StatusInternalServerError, "failed to start transaction")
		return
	}
	defer tx.Rollback(r.Context())

	couponGrant, err := a.consumeAvailableCouponAPIKeyAllowanceTx(r.Context(), tx, acc.ID)
	if err != nil {
		errorJSON(w, http.StatusInternalServerError, "failed to inspect coupon allowances")
		return
	}

	expiresAt := applyAPIKeyBillingPlan(now, plan)
	weeklyPrice := plan.PriceKES
	billingPlan := plan.Code
	resourceSource := "wallet"
	var walletCharge float64 = float64(plan.PriceKES)
	var couponRedemptionID *uuid.UUID
	if couponGrant != nil {
		expiresAt = couponGrant.ActivatedUntil
		weeklyPrice = 0
		billingPlan = "coupon"
		resourceSource = "coupon"
		walletCharge = 0
		couponRedemptionID = &couponGrant.RedemptionID
	}

	if _, err := tx.Exec(r.Context(), `
		INSERT INTO api_keys (
			id, app_id, name, key_prefix, key_hash, encrypted_secret, status, weekly_price_kes, billing_plan, coupon_redemption_id, created_by, created_at, expires_at
		)
		VALUES ($1, $2, $3, $4, $5, $6, 'active', $7, $8, $9, $10, $11, $12)
	`, keyID, appID, strings.TrimSpace(req.Name), prefix, keyHash, encryptedSecret, weeklyPrice, billingPlan, nullableUUID(couponRedemptionID), acc.ID, now, expiresAt); err != nil {
		errorJSON(w, http.StatusInternalServerError, "failed to create api key")
		return
	}
	if couponGrant == nil {
		if err := a.applyWalletChargeTx(r.Context(), tx, appID, "api_key_purchase", float64(plan.PriceKES), nil); err != nil {
			if errors.Is(err, errInsufficientWalletBalance) {
				errorJSON(w, http.StatusPaymentRequired, err.Error())
				return
			}
			errorJSON(w, http.StatusInternalServerError, "failed to charge wallet")
			return
		}
	}

	if err := tx.Commit(r.Context()); err != nil {
		errorJSON(w, http.StatusInternalServerError, "failed to commit api key")
		return
	}

	writeJSON(w, http.StatusCreated, map[string]any{
		"api_key": map[string]any{
			"id":               keyID,
			"name":             strings.TrimSpace(req.Name),
			"key_prefix":       prefix,
			"plain_key":        plainKey,
			"reveal_available": true,
			"status":           "active",
			"weekly_price_kes": weeklyPrice,
			"price_kes":        weeklyPrice,
			"billing_plan":     billingPlan,
			"billing_label":    map[bool]string{true: "Coupon grant", false: plan.Label}[couponGrant != nil],
			"expires_at":       expiresAt,
			"resource_source":  resourceSource,
		},
		"wallet_charge_kes": walletCharge,
	})
}

func (a *application) handleRevealAPIKey(w http.ResponseWriter, r *http.Request) {
	acc, _ := accountFromContext(r.Context())
	appID, err := uuid.Parse(chi.URLParam(r, "appID"))
	if err != nil {
		errorJSON(w, http.StatusBadRequest, "invalid app id")
		return
	}
	keyID, err := uuid.Parse(chi.URLParam(r, "keyID"))
	if err != nil {
		errorJSON(w, http.StatusBadRequest, "invalid key id")
		return
	}
	if ok, err := a.requireAppOwner(r.Context(), appID, acc.ID); err != nil || !ok {
		if err != nil {
			errorJSON(w, http.StatusInternalServerError, "failed to verify ownership")
			return
		}
		errorJSON(w, http.StatusForbidden, "owner access required")
		return
	}

	var req apiKeyRevealRequest
	if err := readJSON(r, &req); err != nil {
		errorJSON(w, http.StatusBadRequest, err.Error())
		return
	}
	if req.Password == "" {
		errorJSON(w, http.StatusBadRequest, "password is required")
		return
	}

	var passwordHash string
	if err := a.db.QueryRow(r.Context(), `SELECT password_hash FROM accounts WHERE id = $1`, acc.ID).Scan(&passwordHash); err != nil {
		errorJSON(w, http.StatusInternalServerError, "failed to verify account password")
		return
	}
	if err := bcrypt.CompareHashAndPassword([]byte(passwordHash), []byte(req.Password)); err != nil {
		errorJSON(w, http.StatusUnauthorized, "invalid password")
		return
	}

	var currentAppID uuid.UUID
	var keyName, keyPrefix string
	var encryptedSecret *string
	if err := a.db.QueryRow(r.Context(), `
		SELECT app_id, name, key_prefix, encrypted_secret
		FROM api_keys
		WHERE id = $1
	`, keyID).Scan(&currentAppID, &keyName, &keyPrefix, &encryptedSecret); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			errorJSON(w, http.StatusNotFound, "api key not found")
			return
		}
		errorJSON(w, http.StatusInternalServerError, "failed to load api key")
		return
	}
	if currentAppID != appID {
		errorJSON(w, http.StatusBadRequest, "api key does not belong to app")
		return
	}
	if encryptedSecret == nil || strings.TrimSpace(*encryptedSecret) == "" {
		errorJSON(w, http.StatusConflict, "this api key cannot be revealed because it was created before secure reveal support")
		return
	}

	plainKey, err := decryptSecret(*encryptedSecret, a.cfg.SecretEncryptionKey)
	if err != nil {
		errorJSON(w, http.StatusInternalServerError, "failed to reveal api key")
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"api_key": map[string]any{
			"id":               keyID,
			"name":             keyName,
			"key_prefix":       keyPrefix,
			"plain_key":        plainKey,
			"reveal_available": true,
		},
	})
}

func (a *application) handleRenewAPIKey(w http.ResponseWriter, r *http.Request) {
	acc, _ := accountFromContext(r.Context())
	appID, err := uuid.Parse(chi.URLParam(r, "appID"))
	if err != nil {
		errorJSON(w, http.StatusBadRequest, "invalid app id")
		return
	}
	keyID, err := uuid.Parse(chi.URLParam(r, "keyID"))
	if err != nil {
		errorJSON(w, http.StatusBadRequest, "invalid key id")
		return
	}
	if ok, err := a.requireAppOwner(r.Context(), appID, acc.ID); err != nil || !ok {
		if err != nil {
			errorJSON(w, http.StatusInternalServerError, "failed to verify ownership")
			return
		}
		errorJSON(w, http.StatusForbidden, "owner access required")
		return
	}

	var currentAppID uuid.UUID
	var status string
	err = a.db.QueryRow(r.Context(), `
		SELECT app_id, status
		FROM api_keys
		WHERE id = $1
	`, keyID).Scan(&currentAppID, &status)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			errorJSON(w, http.StatusNotFound, "api key not found")
			return
		}
		errorJSON(w, http.StatusInternalServerError, "failed to load api key")
		return
	}
	if currentAppID != appID {
		errorJSON(w, http.StatusBadRequest, "api key does not belong to app")
		return
	}
	if status == "revoked" {
		errorJSON(w, http.StatusConflict, "revoked keys cannot be renewed")
		return
	}
	var req apiKeyRenewRequest
	if r.ContentLength != 0 && r.Body != http.NoBody {
		if err := readJSON(r, &req); err != nil && !errors.Is(err, io.EOF) {
			errorJSON(w, http.StatusBadRequest, err.Error())
			return
		}
	}
	plan, err := normalizeAPIKeyBillingPlan(req.BillingPlan)
	if err != nil {
		errorJSON(w, http.StatusBadRequest, err.Error())
		return
	}

	tx, err := a.db.Begin(r.Context())
	if err != nil {
		errorJSON(w, http.StatusInternalServerError, "failed to start transaction")
		return
	}
	defer tx.Rollback(r.Context())

	if err := a.applyWalletChargeTx(r.Context(), tx, appID, "api_key_renewal", float64(plan.PriceKES), nil); err != nil {
		if errors.Is(err, errInsufficientWalletBalance) {
			errorJSON(w, http.StatusPaymentRequired, err.Error())
			return
		}
		errorJSON(w, http.StatusInternalServerError, "failed to charge wallet")
		return
	}
	var currentExpiry *time.Time
	if err := tx.QueryRow(r.Context(), `SELECT expires_at FROM api_keys WHERE id = $1 FOR UPDATE`, keyID).Scan(&currentExpiry); err != nil {
		errorJSON(w, http.StatusInternalServerError, "failed to load api key expiry")
		return
	}
	base := time.Now().UTC()
	if currentExpiry != nil && currentExpiry.After(base) {
		base = *currentExpiry
	}
	expiresAt := applyAPIKeyBillingPlan(base, plan)
	if _, err := tx.Exec(r.Context(), `
		UPDATE api_keys
		SET status = 'active',
		    expires_at = $2,
		    weekly_price_kes = $3,
		    billing_plan = $4,
		    coupon_redemption_id = NULL
		WHERE id = $1
	`, keyID, expiresAt, plan.PriceKES, plan.Code); err != nil {
		errorJSON(w, http.StatusInternalServerError, "failed to renew api key")
		return
	}
	if err := tx.Commit(r.Context()); err != nil {
		errorJSON(w, http.StatusInternalServerError, "failed to commit renewal")
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"renewed":           true,
		"expires_at":        expiresAt,
		"wallet_charge_kes": float64(plan.PriceKES),
		"price_kes":         plan.PriceKES,
		"billing_plan":      plan.Code,
		"billing_label":     plan.Label,
	})
}

func (a *application) handleRevokeAPIKey(w http.ResponseWriter, r *http.Request) {
	acc, _ := accountFromContext(r.Context())
	appID, err := uuid.Parse(chi.URLParam(r, "appID"))
	if err != nil {
		errorJSON(w, http.StatusBadRequest, "invalid app id")
		return
	}
	keyID, err := uuid.Parse(chi.URLParam(r, "keyID"))
	if err != nil {
		errorJSON(w, http.StatusBadRequest, "invalid key id")
		return
	}
	if ok, err := a.requireAppOwner(r.Context(), appID, acc.ID); err != nil || !ok {
		if err != nil {
			errorJSON(w, http.StatusInternalServerError, "failed to verify ownership")
			return
		}
		errorJSON(w, http.StatusForbidden, "owner access required")
		return
	}

	tag, err := a.db.Exec(r.Context(), `
		UPDATE api_keys
		SET status = 'revoked', revoked_at = NOW()
		WHERE id = $1 AND app_id = $2
	`, keyID, appID)
	if err != nil {
		errorJSON(w, http.StatusInternalServerError, "failed to revoke api key")
		return
	}
	if tag.RowsAffected() == 0 {
		errorJSON(w, http.StatusNotFound, "api key not found")
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{"revoked": true})
}

func (a *application) handleListAppMessages(w http.ResponseWriter, r *http.Request) {
	acc, _ := accountFromContext(r.Context())
	appID, err := uuid.Parse(chi.URLParam(r, "appID"))
	if err != nil {
		errorJSON(w, http.StatusBadRequest, "invalid app id")
		return
	}
	if ok, err := a.requireAppMember(r.Context(), appID, acc.ID); err != nil || !ok {
		if err != nil {
			errorJSON(w, http.StatusInternalServerError, "failed to verify membership")
			return
		}
		errorJSON(w, http.StatusForbidden, "app access denied")
		return
	}

	limit := clampInt(queryInt(r, "limit", 50), 1, 200)
	rows, err := a.db.Query(r.Context(), `
		SELECT id, app_id, api_key_id, direction, to_number, from_number, from_device, correlation_id, message,
		       status, source, error_text, provider_reference, created_at, updated_at
		FROM messages
		WHERE app_id = $1
		ORDER BY created_at DESC
		LIMIT $2
	`, appID, limit)
	if err != nil {
		errorJSON(w, http.StatusInternalServerError, "failed to list messages")
		return
	}
	defer rows.Close()

	out, err := scanMessages(rows)
	if err != nil {
		errorJSON(w, http.StatusInternalServerError, "failed to scan messages")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"messages": out})
}

func (a *application) handleListPayments(w http.ResponseWriter, r *http.Request) {
	acc, _ := accountFromContext(r.Context())
	appID, err := uuid.Parse(chi.URLParam(r, "appID"))
	if err != nil {
		errorJSON(w, http.StatusBadRequest, "invalid app id")
		return
	}
	if ok, err := a.requireAppMember(r.Context(), appID, acc.ID); err != nil || !ok {
		if err != nil {
			errorJSON(w, http.StatusInternalServerError, "failed to verify membership")
			return
		}
		errorJSON(w, http.StatusForbidden, "app access denied")
		return
	}

	rows, err := a.db.Query(r.Context(), `
		SELECT id, provider, purpose, status, amount_kes, phone_number, checkout_request_id,
		       receipt_number, raw_request, raw_callback, created_at, updated_at
		FROM payments
		WHERE app_id = $1
		ORDER BY created_at DESC
		LIMIT 100
	`, appID)
	if err != nil {
		errorJSON(w, http.StatusInternalServerError, "failed to list payments")
		return
	}
	defer rows.Close()

	out := make([]paymentSummary, 0)
	for rows.Next() {
		var item paymentSummary
		if err := rows.Scan(&item.ID, &item.Provider, &item.Purpose, &item.Status, &item.AmountKES, &item.PhoneNumber,
			&item.CheckoutRequestID, &item.ReceiptNumber, &item.RawRequest, &item.RawCallback, &item.CreatedAt, &item.UpdatedAt); err != nil {
			errorJSON(w, http.StatusInternalServerError, "failed to scan payments")
			return
		}
		out = append(out, item)
	}

	writeJSON(w, http.StatusOK, map[string]any{"payments": out})
}

func (a *application) handleAdminOverview(w http.ResponseWriter, r *http.Request) {
	var overview adminOverview
	overview.Totals = map[string]int{}
	overview.Revenue = map[string]float64{}
	overview.SMSUtilization = map[string]int{}
	overview.OperationalKPIs = map[string]float64{}
	overview.IssueBreakdown = map[string]int{}

	var accountsCount, appsCount, activeKeys, onlineDevices, pendingPayments, walletRefills, couponCount, couponRedemptions int
	if err := a.db.QueryRow(r.Context(), `
		SELECT
			(SELECT COUNT(*) FROM accounts),
			(SELECT COUNT(*) FROM apps),
			(SELECT COUNT(*) FROM api_keys WHERE status = 'active'),
			(SELECT COUNT(*) FROM devices WHERE status = 'online'),
			(SELECT COUNT(*) FROM payments WHERE status = 'pending'),
			(SELECT COUNT(*) FROM wallet_transactions),
			(SELECT COUNT(*) FROM coupons),
			(SELECT COUNT(*) FROM coupon_redemptions)
	`).Scan(&accountsCount, &appsCount, &activeKeys, &onlineDevices, &pendingPayments, &walletRefills, &couponCount, &couponRedemptions); err != nil {
		errorJSON(w, http.StatusInternalServerError, "failed to load admin totals")
		return
	}
	overview.Totals["accounts"] = accountsCount
	overview.Totals["clients"] = accountsCount
	overview.Totals["apps"] = appsCount
	overview.Totals["active_api_keys"] = activeKeys
	overview.Totals["online_devices"] = onlineDevices
	overview.Totals["pending_payments"] = pendingPayments
	overview.Totals["wallet_refills"] = walletRefills
	overview.Totals["coupons"] = couponCount
	overview.Totals["coupon_redemptions"] = couponRedemptions

	var totalSuccessKES, walletRefillsKES, apiKeyProfitKES, smsProfitKES float64
	if err := a.db.QueryRow(r.Context(), `
		SELECT
			(SELECT COALESCE(SUM(amount_kes), 0)::numeric FROM payments WHERE status = 'succeeded'),
			(SELECT COALESCE(SUM(amount_kes), 0)::numeric FROM payments WHERE purpose = 'wallet_topup' AND status = 'succeeded'),
			(SELECT COALESCE(-SUM(amount_kes), 0)::numeric FROM wallet_transactions WHERE type IN ('api_key_purchase', 'api_key_renewal')),
			(SELECT COALESCE(-SUM(amount_kes), 0)::numeric FROM wallet_transactions WHERE type IN ('sms_charge', 'sms_refund'))
	`).Scan(&totalSuccessKES, &walletRefillsKES, &apiKeyProfitKES, &smsProfitKES); err != nil {
		errorJSON(w, http.StatusInternalServerError, "failed to load revenue summary")
		return
	}
	overview.Revenue["total_success_kes"] = roundMoney(totalSuccessKES)
	overview.Revenue["wallet_refills_kes"] = roundMoney(walletRefillsKES)
	overview.Revenue["api_key_billings_kes"] = roundMoney(apiKeyProfitKES)
	overview.Revenue["api_key_subscription_profit_kes"] = roundMoney(apiKeyProfitKES)
	overview.Revenue["sms_profit_kes"] = roundMoney(smsProfitKES)
	overview.Revenue["total_platform_profit_kes"] = roundMoney(apiKeyProfitKES + smsProfitKES)

	var outboundCount, inboundCount, sentCount, failedCount, queuedCount int
	if err := a.db.QueryRow(r.Context(), `
		SELECT
			COALESCE(COUNT(*) FILTER (WHERE direction = 'outbound'), 0),
			COALESCE(COUNT(*) FILTER (WHERE direction = 'inbound'), 0),
			COALESCE(COUNT(*) FILTER (WHERE status = 'sent'), 0),
			COALESCE(COUNT(*) FILTER (WHERE status = 'failed'), 0),
			COALESCE(COUNT(*) FILTER (WHERE status = 'queued'), 0)
		FROM messages
	`).Scan(&outboundCount, &inboundCount, &sentCount, &failedCount, &queuedCount); err != nil {
		errorJSON(w, http.StatusInternalServerError, "failed to load sms utilization")
		return
	}
	overview.SMSUtilization["outbound"] = outboundCount
	overview.SMSUtilization["inbound"] = inboundCount
	overview.SMSUtilization["sent"] = sentCount
	overview.SMSUtilization["failed"] = failedCount
	overview.SMSUtilization["queued"] = queuedCount

	users, err := a.listAdminUsers(r.Context())
	if err != nil {
		errorJSON(w, http.StatusInternalServerError, "failed to load client health")
		return
	}

	terminalOutbound := sentCount + failedCount
	if terminalOutbound > 0 {
		overview.OperationalKPIs["delivery_success_rate"] = roundMoney((float64(sentCount) / float64(terminalOutbound)) * 100)
		overview.OperationalKPIs["delivery_failure_rate"] = roundMoney((float64(failedCount) / float64(terminalOutbound)) * 100)
	}
	overview.OperationalKPIs["queue_backlog"] = float64(queuedCount)

	now := time.Now().UTC()
	activeClients7D := 0
	inactiveClients30D := 0
	clientsAtRisk := 0
	clientsWatch := 0
	totalHealthScore := 0
	for _, user := range users {
		totalHealthScore += user.HealthScore
		switch user.HealthState {
		case "risk":
			clientsAtRisk++
		case "watch":
			clientsWatch++
		}
		if user.LastActivityAt != nil && user.LastActivityAt.After(now.Add(-7*24*time.Hour)) {
			activeClients7D++
		}
		if user.LastActivityAt == nil || user.LastActivityAt.Before(now.Add(-30*24*time.Hour)) {
			inactiveClients30D++
		}
	}
	if len(users) > 0 {
		overview.OperationalKPIs["avg_client_health_score"] = roundMoney(float64(totalHealthScore) / float64(len(users)))
	}
	overview.OperationalKPIs["active_clients_7d"] = float64(activeClients7D)
	overview.OperationalKPIs["inactive_clients_30d"] = float64(inactiveClients30D)
	overview.OperationalKPIs["clients_at_risk"] = float64(clientsAtRisk)
	overview.OperationalKPIs["clients_watchlist"] = float64(clientsWatch)
	overview.TopClientRisks = topRiskClients(users, 8)

	issueRows, err := a.db.Query(r.Context(), `
		SELECT category, COUNT(*)
		FROM support_issues
		WHERE status NOT IN ('resolved', 'closed')
		GROUP BY category
	`)
	if err != nil {
		errorJSON(w, http.StatusInternalServerError, "failed to load support issue breakdown")
		return
	}
	defer issueRows.Close()

	openIssueCount := 0
	urgentIssueCount := 0
	for issueRows.Next() {
		var category string
		var count int
		if err := issueRows.Scan(&category, &count); err != nil {
			errorJSON(w, http.StatusInternalServerError, "failed to scan support issue breakdown")
			return
		}
		overview.IssueBreakdown[category] = count
		openIssueCount += count
	}
	if err := issueRows.Err(); err != nil {
		errorJSON(w, http.StatusInternalServerError, "failed to load support issue breakdown")
		return
	}

	if err := a.db.QueryRow(r.Context(), `
		SELECT COUNT(*)
		FROM support_issues
		WHERE status NOT IN ('resolved', 'closed') AND priority = 'urgent'
	`).Scan(&urgentIssueCount); err != nil {
		errorJSON(w, http.StatusInternalServerError, "failed to load urgent issue count")
		return
	}
	overview.Totals["open_support_issues"] = openIssueCount
	overview.Totals["urgent_support_issues"] = urgentIssueCount
	overview.OperationalKPIs["open_support_issues"] = float64(openIssueCount)
	overview.OperationalKPIs["urgent_support_issues"] = float64(urgentIssueCount)

	overview.RecentPayments, err = a.listRecentPayments(r.Context(), 12)
	if err != nil {
		errorJSON(w, http.StatusInternalServerError, "failed to load recent payments")
		return
	}
	overview.RecentMessages, err = a.listRecentMessages(r.Context(), 12)
	if err != nil {
		errorJSON(w, http.StatusInternalServerError, "failed to load recent messages")
		return
	}
	overview.RecentRefills, err = a.listRecentWalletTransactions(r.Context(), 12)
	if err != nil {
		errorJSON(w, http.StatusInternalServerError, "failed to load recent refills")
		return
	}
	overview.RecentDevices, err = a.listRecentDevices(r.Context(), 12)
	if err != nil {
		errorJSON(w, http.StatusInternalServerError, "failed to load recent devices")
		return
	}
	overview.OpenIssues, err = a.listOpenSupportIssues(r.Context(), 10)
	if err != nil {
		errorJSON(w, http.StatusInternalServerError, "failed to load open support issues")
		return
	}

	writeJSON(w, http.StatusOK, overview)
}

func (a *application) handleListAdminDevices(w http.ResponseWriter, r *http.Request) {
	devices, err := a.listAdminDevices(r.Context(), 0)
	if err != nil {
		errorJSON(w, http.StatusInternalServerError, "failed to load devices")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"devices": devices,
	})
}

func (a *application) handleCreateAdminDevice(w http.ResponseWriter, r *http.Request) {
	var req adminDeviceCreateRequest
	if err := readJSON(r, &req); err != nil {
		errorJSON(w, http.StatusBadRequest, err.Error())
		return
	}
	if strings.TrimSpace(req.ID) == "" {
		errorJSON(w, http.StatusBadRequest, "device id is required")
		return
	}

	device, err := a.upsertAdminDevice(r.Context(), req.ID, req.PhoneNumber, req.Carrier)
	if err != nil {
		errorJSON(w, http.StatusInternalServerError, "failed to save device")
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"device": device,
	})
}

func (a *application) handleUpdateAdminDevice(w http.ResponseWriter, r *http.Request) {
	deviceID := strings.TrimSpace(chi.URLParam(r, "deviceID"))
	if deviceID == "" {
		errorJSON(w, http.StatusBadRequest, "device id is required")
		return
	}
	if _, err := a.loadAdminDevice(r.Context(), deviceID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			errorJSON(w, http.StatusNotFound, "device not found")
			return
		}
		errorJSON(w, http.StatusInternalServerError, "failed to load device")
		return
	}

	var req adminDeviceUpdateRequest
	if err := readJSON(r, &req); err != nil {
		errorJSON(w, http.StatusBadRequest, err.Error())
		return
	}

	device, err := a.upsertAdminDevice(r.Context(), deviceID, req.PhoneNumber, req.Carrier)
	if err != nil {
		errorJSON(w, http.StatusInternalServerError, "failed to update device")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"device": device,
	})
}

func (a *application) handleSendSMS(w http.ResponseWriter, r *http.Request) {
	keyCtx, ok := apiKeyFromContext(r.Context())
	if !ok {
		errorJSON(w, http.StatusUnauthorized, "missing api key context")
		return
	}
	var req sendSMSRequest
	if err := readJSON(r, &req); err != nil {
		errorJSON(w, http.StatusBadRequest, err.Error())
		return
	}
	if strings.TrimSpace(req.To) == "" || strings.TrimSpace(req.Message) == "" {
		errorJSON(w, http.StatusBadRequest, "to and message are required")
		return
	}

	msg, err := a.enqueueOutboundMessage(
		r.Context(),
		keyCtx.AppID,
		&keyCtx.ID,
		&keyCtx.CreatedByAccountID,
		keyCtx.CouponRedemptionID,
		strings.TrimSpace(req.To),
		strings.TrimSpace(req.Message),
		strings.TrimSpace(req.CorrelationID),
		"rest",
	)
	if err != nil {
		if errors.Is(err, errInsufficientWalletBalance) || errors.Is(err, errCouponSMSQuotaExceeded) || errors.Is(err, errCouponAccessRevoked) {
			errorJSON(w, http.StatusPaymentRequired, err.Error())
			return
		}
		errorJSON(w, http.StatusInternalServerError, "failed to queue message")
		return
	}
	if err := a.markOnboardingCompleted(r.Context(), keyCtx.CreatedByAccountID); err != nil {
		a.logger.Printf("mark onboarding completed: %v", err)
	}
	a.publishAppEvent(keyCtx.AppID, "message.queued", map[string]any{
		"message_id":     msg.ID,
		"to":             req.To,
		"source":         "rest",
		"correlation_id": derefString(msg.CorrelationID),
	})

	writeJSON(w, http.StatusAccepted, msg)
}

func (a *application) handleListMessagesByAPIKey(w http.ResponseWriter, r *http.Request) {
	keyCtx, ok := apiKeyFromContext(r.Context())
	if !ok {
		errorJSON(w, http.StatusUnauthorized, "missing api key context")
		return
	}
	limit := clampInt(queryInt(r, "limit", 50), 1, 200)
	rows, err := a.db.Query(r.Context(), `
		SELECT id, app_id, api_key_id, direction, to_number, from_number, from_device, correlation_id, message,
		       status, source, error_text, provider_reference, created_at, updated_at
		FROM messages
		WHERE app_id = $1
		ORDER BY created_at DESC
		LIMIT $2
	`, keyCtx.AppID, limit)
	if err != nil {
		errorJSON(w, http.StatusInternalServerError, "failed to list messages")
		return
	}
	defer rows.Close()

	out, err := scanMessages(rows)
	if err != nil {
		errorJSON(w, http.StatusInternalServerError, "failed to scan messages")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"messages": out})
}

func (a *application) handleInternalHeartbeat(w http.ResponseWriter, r *http.Request) {
	var req heartbeatRequest
	if err := readJSON(r, &req); err != nil {
		errorJSON(w, http.StatusBadRequest, err.Error())
		return
	}
	if strings.TrimSpace(req.DeviceID) == "" {
		errorJSON(w, http.StatusBadRequest, "device_id is required")
		return
	}
	if err := a.upsertDeviceStatus(r.Context(), req.DeviceID, req.Status, req.Signal, req.PhoneNumber, req.Metadata); err != nil {
		errorJSON(w, http.StatusInternalServerError, "failed to save heartbeat")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"saved": true})
}

func (a *application) handleInternalReceive(w http.ResponseWriter, r *http.Request) {
	var req internalReceiveRequest
	if err := readJSON(r, &req); err != nil {
		errorJSON(w, http.StatusBadRequest, err.Error())
		return
	}
	if strings.TrimSpace(req.DeviceID) == "" || strings.TrimSpace(req.From) == "" || strings.TrimSpace(req.Message) == "" {
		errorJSON(w, http.StatusBadRequest, "device_id, from, and message are required")
		return
	}
	receivedAt := time.Now().UTC()
	if req.ReceivedAt != nil {
		receivedAt = req.ReceivedAt.UTC()
	}
	msg, err := a.insertInboundMessage(r.Context(), req.AppID, req.DeviceID, req.From, req.To, req.Message, receivedAt, "internal")
	if err != nil {
		errorJSON(w, http.StatusInternalServerError, "failed to persist inbound message")
		return
	}
	writeJSON(w, http.StatusCreated, msg)
}

func (a *application) handleMPESACallback(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		errorJSON(w, http.StatusBadRequest, "failed to read callback body")
		return
	}

	var callback mpesaCallbackEnvelope
	if err := json.Unmarshal(body, &callback); err != nil {
		errorJSON(w, http.StatusBadRequest, "invalid callback payload")
		return
	}

	payload := callback.Body.STKCallback
	if payload.CheckoutRequestID == "" {
		errorJSON(w, http.StatusBadRequest, "missing checkout request id")
		return
	}

	if err := a.applyMPESACallback(r.Context(), payload, body); err != nil {
		a.logger.Printf("mpesa callback error: %v", err)
		errorJSON(w, http.StatusInternalServerError, "failed to apply callback")
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"ResultCode": 0,
		"ResultDesc": "Accepted",
	})
}

func (a *application) handlePaystackWebhook(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		errorJSON(w, http.StatusBadRequest, "failed to read paystack webhook")
		return
	}
	if !a.verifyPaystackSignature(body, r.Header.Get("x-paystack-signature")) {
		errorJSON(w, http.StatusUnauthorized, "invalid paystack signature")
		return
	}

	var payload paystackWebhookEnvelope
	if err := json.Unmarshal(body, &payload); err != nil {
		errorJSON(w, http.StatusBadRequest, "invalid paystack payload")
		return
	}

	if err := a.applyPaystackWebhook(r.Context(), payload, body); err != nil {
		a.logger.Printf("paystack webhook error: %v", err)
		errorJSON(w, http.StatusBadGateway, "failed to apply paystack webhook")
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{"received": true})
}
