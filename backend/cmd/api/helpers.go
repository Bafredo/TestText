package main

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"html"
	"io"
	"log"
	"math"
	"mime"
	"mime/quotedprintable"
	"net"
	"net/http"
	"net/mail"
	"net/smtp"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func scanMessages(rows pgx.Rows) ([]messageSummary, error) {
	out := make([]messageSummary, 0)
	for rows.Next() {
		var item messageSummary
		if err := rows.Scan(
			&item.ID, &item.AppID, &item.APIKeyID, &item.Direction, &item.ToNumber, &item.FromNumber, &item.FromDevice,
			&item.CorrelationID, &item.Message, &item.Status, &item.Source, &item.ErrorText, &item.ProviderReference, &item.CreatedAt, &item.UpdatedAt,
		); err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

func scanPayments(rows pgx.Rows) ([]paymentSummary, error) {
	out := make([]paymentSummary, 0)
	for rows.Next() {
		var item paymentSummary
		if err := rows.Scan(&item.ID, &item.Provider, &item.Purpose, &item.Status, &item.AmountKES, &item.PhoneNumber,
			&item.CheckoutRequestID, &item.ReceiptNumber, &item.RawRequest, &item.RawCallback, &item.CreatedAt, &item.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

func scanWalletTransactions(rows pgx.Rows) ([]walletTransactionSummary, error) {
	out := make([]walletTransactionSummary, 0)
	for rows.Next() {
		var item walletTransactionSummary
		if err := rows.Scan(&item.ID, &item.PaymentID, &item.Type, &item.AmountKES, &item.BalanceAfterKES, &item.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

func accountFromContext(ctx context.Context) (accountContext, bool) {
	value := ctx.Value(accountContextKey)
	acc, ok := value.(accountContext)
	return acc, ok
}

func apiKeyFromContext(ctx context.Context) (apiKeyContext, bool) {
	value := ctx.Value(apiKeyContextKey)
	key, ok := value.(apiKeyContext)
	return key, ok
}

func extractCallbackValues(items []struct {
	Name  string      `json:"Name"`
	Value interface{} `json:"Value"`
}) mpesaCallbackValues {
	var out mpesaCallbackValues
	for _, item := range items {
		switch item.Name {
		case "Amount":
			out.Amount = int(toFloat(item.Value))
		case "MpesaReceiptNumber":
			out.MpesaReceipt = fmt.Sprint(item.Value)
		case "PhoneNumber":
			out.PhoneNumber = fmt.Sprint(item.Value)
		case "TransactionDate":
			out.TransactionDate = fmt.Sprint(item.Value)
		}
	}
	return out
}

func generateAPIKey() (plain, prefix, hash string, err error) {
	buf := make([]byte, 24)
	if _, err = rand.Read(buf); err != nil {
		return "", "", "", err
	}
	plain = "dsk_live_" + hex.EncodeToString(buf)
	prefix = apiKeyPrefix(plain)
	hash = hashAPIKey(plain)
	return plain, prefix, hash, nil
}

func generateOTP() (plain, hash string, err error) {
	buf := make([]byte, 4)
	if _, err = rand.Read(buf); err != nil {
		return "", "", err
	}
	value := (int(buf[0]) << 24) | (int(buf[1]) << 16) | (int(buf[2]) << 8) | int(buf[3])
	plain = fmt.Sprintf("%06d", value%1000000)
	hash = hashOTP(plain)
	return plain, hash, nil
}

func hashOTP(value string) string {
	sum := sha256.Sum256([]byte(strings.TrimSpace(value)))
	return hex.EncodeToString(sum[:])
}

func generatePasswordResetToken() (plain, hash string, err error) {
	buf := make([]byte, 32)
	if _, err = rand.Read(buf); err != nil {
		return "", "", err
	}
	plain = base64.RawURLEncoding.EncodeToString(buf)
	hash = hashPasswordResetToken(plain)
	return plain, hash, nil
}

func hashPasswordResetToken(value string) string {
	sum := sha256.Sum256([]byte(strings.TrimSpace(value)))
	return hex.EncodeToString(sum[:])
}

func humanizeValidityWindow(validity time.Duration) string {
	if validity <= 0 {
		return "30 minutes"
	}
	if validity%time.Hour == 0 {
		hours := int(validity / time.Hour)
		if hours == 1 {
			return "1 hour"
		}
		return fmt.Sprintf("%d hours", hours)
	}
	minutes := int(validity / time.Minute)
	if minutes <= 1 {
		return "1 minute"
	}
	return fmt.Sprintf("%d minutes", minutes)
}

func currentSMSCost(balance float64) float64 {
	switch {
	case balance <= 100:
		return 1.0
	case balance <= 300:
		return 0.9
	default:
		return 0.8
	}
}

const defaultAPIKeyBillingPlanCode = "1_week"

type apiKeyBillingPlan struct {
	Code     string
	Label    string
	PriceKES int
	Days     int
	Months   int
}

var apiKeyBillingPlanCatalog = []apiKeyBillingPlan{
	{Code: "1_week", Label: "1 week", PriceKES: 100, Days: 7},
	{Code: "2_weeks", Label: "2 weeks", PriceKES: 170, Days: 14},
	{Code: "1_month", Label: "1 month", PriceKES: 330, Months: 1},
	{Code: "2_months", Label: "2 months", PriceKES: 600, Months: 2},
	{Code: "4_months", Label: "4 months", PriceKES: 1150, Months: 4},
	{Code: "6_months", Label: "6 months", PriceKES: 1700, Months: 6},
}

func listAPIKeyBillingPlans() []apiKeyBillingPlanSummary {
	out := make([]apiKeyBillingPlanSummary, 0, len(apiKeyBillingPlanCatalog))
	for _, plan := range apiKeyBillingPlanCatalog {
		out = append(out, apiKeyBillingPlanSummary{
			Code:     plan.Code,
			Label:    plan.Label,
			PriceKES: plan.PriceKES,
		})
	}
	return out
}

func normalizeAPIKeyBillingPlan(code string) (apiKeyBillingPlan, error) {
	normalized := strings.ToLower(strings.TrimSpace(code))
	if normalized == "" {
		normalized = defaultAPIKeyBillingPlanCode
	}
	for _, plan := range apiKeyBillingPlanCatalog {
		if plan.Code == normalized {
			return plan, nil
		}
	}
	return apiKeyBillingPlan{}, fmt.Errorf("unsupported billing_plan %q", code)
}

func lookupAPIKeyBillingPlanByPrice(price int) (apiKeyBillingPlan, bool) {
	for _, plan := range apiKeyBillingPlanCatalog {
		if plan.PriceKES == price {
			return plan, true
		}
	}
	return apiKeyBillingPlan{}, false
}

func applyAPIKeyBillingPlan(base time.Time, plan apiKeyBillingPlan) time.Time {
	if plan.Months > 0 {
		return base.AddDate(0, plan.Months, 0)
	}
	return base.AddDate(0, 0, plan.Days)
}

func apiKeyBillingPlanSummaryFromStored(code string, price int) apiKeyBillingPlanSummary {
	normalized := strings.ToLower(strings.TrimSpace(code))
	if price <= 0 && normalized != "coupon" {
		if normalized == "" {
			normalized = defaultAPIKeyBillingPlanCode
		}
		return apiKeyBillingPlanSummary{
			Code:     normalized,
			Label:    "Starter grant",
			PriceKES: 0,
		}
	}

	if strings.EqualFold(strings.TrimSpace(code), "coupon") {
		return apiKeyBillingPlanSummary{
			Code:     "coupon",
			Label:    "Coupon grant",
			PriceKES: 0,
		}
	}

	plan, err := normalizeAPIKeyBillingPlan(code)
	if err == nil {
		return apiKeyBillingPlanSummary{
			Code:     plan.Code,
			Label:    plan.Label,
			PriceKES: plan.PriceKES,
		}
	}

	label := strings.TrimSpace(strings.ReplaceAll(code, "_", " "))
	if label == "" {
		label = "Custom plan"
	}

	return apiKeyBillingPlanSummary{
		Code:     strings.TrimSpace(code),
		Label:    label,
		PriceKES: price,
	}
}

func hydrateAPIKeySummary(item *apiKeySummary) {
	item.PriceKES = item.WeeklyPriceKES
	plan := apiKeyBillingPlanSummaryFromStored(item.BillingPlan, item.PriceKES)
	if plan.Code != "" {
		item.BillingPlan = plan.Code
	}
	item.BillingLabel = plan.Label
}

func roundMoney(value float64) float64 {
	return math.Round(value*100) / 100
}

func apiKeyPrefix(plain string) string {
	if len(plain) <= 16 {
		return plain
	}
	return plain[:16]
}

func hashAPIKey(plain string) string {
	sum := sha256.Sum256([]byte(plain))
	return hex.EncodeToString(sum[:])
}

func encryptSecret(plain, passphrase string) (string, error) {
	key := sha256.Sum256([]byte(passphrase))
	block, err := aes.NewCipher(key[:])
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return "", err
	}
	ciphertext := gcm.Seal(nil, nonce, []byte(plain), nil)
	payload := append(nonce, ciphertext...)
	return base64.StdEncoding.EncodeToString(payload), nil
}

func decryptSecret(encoded, passphrase string) (string, error) {
	key := sha256.Sum256([]byte(passphrase))
	block, err := aes.NewCipher(key[:])
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	payload, err := base64.StdEncoding.DecodeString(strings.TrimSpace(encoded))
	if err != nil {
		return "", err
	}
	if len(payload) < gcm.NonceSize() {
		return "", fmt.Errorf("invalid encrypted payload")
	}
	nonce := payload[:gcm.NonceSize()]
	ciphertext := payload[gcm.NonceSize():]
	plain, err := gcm.Open(nil, nonce, ciphertext, nil)
	if err != nil {
		return "", err
	}
	return string(plain), nil
}

func verificationEmailMessage(code string, validity time.Duration) emailMessage {
	code = strings.TrimSpace(code)
	minutes := int(validity.Minutes())
	if minutes <= 0 {
		minutes = 10
	}

	plain := fmt.Sprintf(
		"Hello,\n\nUse the verification code below to finish setting up your DevSMS account.\n\nVerification code: %s\nExpires in: %d minutes\n\nIf you did not request this email, you can safely ignore it.",
		code,
		minutes,
	)
	htmlBody := fmt.Sprintf(`<!DOCTYPE html>
<html lang="en">
  <body style="margin:0;padding:24px;background:#f4efe7;font-family:Arial,sans-serif;color:#132220;">
    <table role="presentation" cellpadding="0" cellspacing="0" width="100%%" style="max-width:600px;margin:0 auto;background:#ffffff;border:1px solid #dde5df;border-radius:18px;">
      <tr>
        <td style="padding:32px;">
          <p style="margin:0 0 12px;font-size:12px;letter-spacing:0.18em;text-transform:uppercase;color:#0d5d44;font-weight:700;">DevSMS Account Verification</p>
          <h1 style="margin:0 0 16px;font-size:28px;line-height:1.2;color:#132220;">Confirm your email address.</h1>
          <p style="margin:0 0 20px;font-size:16px;line-height:1.6;color:#4b5f5b;">Use the code below to finish setting up your DevSMS account.</p>
          <div style="margin:0 0 20px;padding:18px 20px;border-radius:16px;background:#f1f7f4;border:1px solid #cfe0d8;">
            <p style="margin:0 0 8px;font-size:12px;letter-spacing:0.08em;text-transform:uppercase;color:#0d5d44;font-weight:700;">Verification Code</p>
            <p style="margin:0;font-size:32px;line-height:1.1;font-weight:700;color:#132220;letter-spacing:0.16em;">%s</p>
          </div>
          <p style="margin:0 0 12px;font-size:15px;line-height:1.6;color:#4b5f5b;">This code expires in %d minutes.</p>
          <p style="margin:0;font-size:14px;line-height:1.6;color:#6d7d79;">If you did not request this email, you can safely ignore it.</p>
        </td>
      </tr>
    </table>
  </body>
</html>`, html.EscapeString(code), minutes)

	return emailMessage{
		Subject:   "Your DevSMS verification code",
		PlainText: plain,
		HTML:      htmlBody,
	}
}

func passwordResetEmailMessage(resetURL string, validity time.Duration) emailMessage {
	resetURL = strings.TrimSpace(resetURL)
	validityLabel := humanizeValidityWindow(validity)

	plain := fmt.Sprintf(
		"Hello,\n\nWe received a request to reset your DevSMS password.\n\nReset your password:\n%s\n\nThis link stays valid for %s.\nIf you did not request a password reset, you can ignore this email.",
		resetURL,
		validityLabel,
	)
	htmlBody := fmt.Sprintf(`<!DOCTYPE html>
<html lang="en">
  <body style="margin:0;padding:24px;background:#f4efe7;font-family:Arial,sans-serif;color:#132220;">
    <table role="presentation" cellpadding="0" cellspacing="0" width="100%%" style="max-width:600px;margin:0 auto;background:#ffffff;border:1px solid #dde5df;border-radius:18px;">
      <tr>
        <td style="padding:32px;">
          <p style="margin:0 0 12px;font-size:12px;letter-spacing:0.18em;text-transform:uppercase;color:#0d5d44;font-weight:700;">DevSMS Password Reset</p>
          <h1 style="margin:0 0 16px;font-size:28px;line-height:1.2;color:#132220;">Choose a new password.</h1>
          <p style="margin:0 0 20px;font-size:16px;line-height:1.6;color:#4b5f5b;">Use the secure link below to reset your DevSMS password.</p>
          <table role="presentation" cellpadding="0" cellspacing="0" style="margin:0 0 20px;">
            <tr>
              <td>
                <a href="%s" style="display:inline-block;padding:14px 20px;border-radius:999px;background:#0f8a63;color:#ffffff;text-decoration:none;font-weight:700;">Reset Password</a>
              </td>
            </tr>
          </table>
          <div style="margin:0 0 20px;padding:18px 20px;border-radius:16px;background:#f8fbfa;border:1px solid #dde5df;">
            <p style="margin:0 0 10px;font-size:12px;letter-spacing:0.08em;text-transform:uppercase;color:#0d5d44;font-weight:700;">Secure Link</p>
            <p style="margin:0;font-size:14px;line-height:1.6;color:#4b5f5b;word-break:break-word;"><a href="%s" style="color:#0d5d44;text-decoration:none;">%s</a></p>
          </div>
          <p style="margin:0 0 12px;font-size:15px;line-height:1.6;color:#4b5f5b;">This link stays valid for %s.</p>
          <p style="margin:0;font-size:14px;line-height:1.6;color:#6d7d79;">If you did not request a password reset, you can ignore this email.</p>
        </td>
      </tr>
    </table>
  </body>
</html>`,
		html.EscapeString(resetURL),
		html.EscapeString(resetURL),
		html.EscapeString(resetURL),
		html.EscapeString(validityLabel),
	)

	return emailMessage{
		Subject:   "Reset your DevSMS password",
		PlainText: plain,
		HTML:      htmlBody,
	}
}

func buildAdminOutreachEmail(fullName string, composer adminEmailComposer) (emailMessage, error) {
	switch strings.ToLower(strings.TrimSpace(composer.Template)) {
	case "", "custom":
		return adminCustomEmailMessage(fullName, composer)
	case "account_deactivation":
		return adminAccountDeactivationEmailMessage(fullName, composer)
	case "coupon_award":
		return adminCouponAwardEmailMessage(fullName, composer)
	default:
		return emailMessage{}, fmt.Errorf("unsupported admin email template %q", composer.Template)
	}
}

func adminCustomEmailMessage(fullName string, composer adminEmailComposer) (emailMessage, error) {
	subject := strings.TrimSpace(composer.Subject)
	body := strings.TrimSpace(composer.Body)
	if subject == "" {
		return emailMessage{}, fmt.Errorf("subject is required for a custom admin email")
	}
	if body == "" {
		return emailMessage{}, fmt.Errorf("body is required for a custom admin email")
	}

	return adminNotificationEmailMessage(
		subject,
		"DevSMS Admin",
		subject,
		append([]string{fmt.Sprintf("Hello %s,", adminRecipientLabel(fullName))}, textParagraphs(body)...),
		strings.TrimSpace(composer.Data["cta_label"]),
		strings.TrimSpace(composer.Data["cta_url"]),
		"If you have any questions, reply to this email and the DevSMS team will follow up.",
	), nil
}

func adminAccountDeactivationEmailMessage(fullName string, composer adminEmailComposer) (emailMessage, error) {
	subject := strings.TrimSpace(composer.Subject)
	if subject == "" {
		subject = "Important update about your DevSMS account"
	}

	reason := strings.TrimSpace(composer.Data["reason"])
	effectiveDate := strings.TrimSpace(composer.Data["effective_date"])
	nextSteps := strings.TrimSpace(composer.Data["next_steps"])
	supportEmail := strings.TrimSpace(composer.Data["support_email"])
	supportURL := strings.TrimSpace(composer.Data["support_url"])

	paragraphs := []string{
		fmt.Sprintf("Hello %s,", adminRecipientLabel(fullName)),
		"We are reaching out with an important update about access to your DevSMS account.",
	}
	if reason != "" {
		paragraphs = append(paragraphs, "Reason: "+reason)
	}
	if effectiveDate != "" {
		paragraphs = append(paragraphs, "Effective date: "+effectiveDate)
	}
	if nextSteps != "" {
		paragraphs = append(paragraphs, "Next steps: "+nextSteps)
	}
	if supportEmail != "" {
		paragraphs = append(paragraphs, "Support contact: "+supportEmail)
	}

	return adminNotificationEmailMessage(
		subject,
		"Account Notice",
		"Your account access is changing.",
		paragraphs,
		contactCTALabel(supportURL),
		supportURL,
		"If this update looks unexpected, contact the DevSMS team before the effective date.",
	), nil
}

func adminCouponAwardEmailMessage(fullName string, composer adminEmailComposer) (emailMessage, error) {
	subject := strings.TrimSpace(composer.Subject)
	if subject == "" {
		subject = "You have received a DevSMS coupon"
	}

	couponName := strings.TrimSpace(composer.Data["coupon_name"])
	couponCode := strings.TrimSpace(composer.Data["coupon_code"])
	couponURL := strings.TrimSpace(composer.Data["coupon_url"])
	expiresOn := strings.TrimSpace(composer.Data["expires_on"])
	note := strings.TrimSpace(composer.Data["note"])

	if couponCode == "" && couponURL == "" {
		return emailMessage{}, fmt.Errorf("coupon_code or coupon_url is required for the coupon_award template")
	}
	if couponName == "" {
		couponName = "DevSMS reward"
	}

	paragraphs := []string{
		fmt.Sprintf("Hello %s,", adminRecipientLabel(fullName)),
		fmt.Sprintf("You have been awarded %s on DevSMS.", couponName),
	}
	if couponCode != "" {
		paragraphs = append(paragraphs, "Coupon code: "+couponCode)
	}
	if couponURL != "" {
		paragraphs = append(paragraphs, "Redeem link: "+couponURL)
	}
	if expiresOn != "" {
		paragraphs = append(paragraphs, "Expires on: "+expiresOn)
	}
	if note != "" {
		paragraphs = append(paragraphs, note)
	}

	return adminNotificationEmailMessage(
		subject,
		"Coupon Award",
		"You have a new DevSMS coupon waiting.",
		paragraphs,
		"Redeem coupon",
		couponURL,
		"Use the link or code above in your DevSMS console to unlock the awarded resources.",
	), nil
}

func couponLifecycleEmailMessage(fullName string, item coupon, redemption couponRedemptionSummary, frontendBaseURL string) emailMessage {
	subject := "Your DevSMS coupon is now active"
	eyebrow := "Coupon Activated"
	title := fmt.Sprintf("%s is ready on your account.", strings.TrimSpace(item.Name))
	intro := fmt.Sprintf("You successfully activated %s on DevSMS.", strings.TrimSpace(item.Name))
	if redemption.ApplicationMethod == "admin_apply" {
		subject = "A DevSMS coupon has been applied to your account"
		eyebrow = "Coupon Applied"
		title = fmt.Sprintf("%s was added to your DevSMS account.", strings.TrimSpace(item.Name))
		intro = fmt.Sprintf("The DevSMS team applied %s directly to your account.", strings.TrimSpace(item.Name))
	}

	benefits := []string{
		fmt.Sprintf("%d API key slot%s included", redemption.GrantedAPIKeys, pluralSuffix(redemption.GrantedAPIKeys)),
		fmt.Sprintf("%d SMS credit%s included", redemption.GrantedSMS, pluralSuffix(redemption.GrantedSMS)),
		fmt.Sprintf("Active until %s", redemption.ActivatedUntil.UTC().Format("02 Jan 2006 15:04 MST")),
	}
	restrictions := []string{
		"The coupon is tied to this DevSMS account and cannot be transferred.",
		fmt.Sprintf("Unused benefits expire after %d hour%s from activation.", item.MaxActiveHours, pluralSuffix(item.MaxActiveHours)),
		"Unused benefits stop being available if coupon access is revoked or the coupon is deactivated.",
	}
	if strings.TrimSpace(item.Code) != "" {
		benefits = append(benefits, "Coupon reference: "+strings.TrimSpace(item.Code))
	}
	if note := strings.TrimSpace(valueOrEmpty(redemption.ApplicationNote)); note != "" {
		benefits = append(benefits, "Offer note: "+note)
	}

	plainSections := []string{
		fmt.Sprintf("Hello %s,", adminRecipientLabel(fullName)),
		intro,
		"Included:",
		"- " + strings.Join(benefits, "\n- "),
		"Restrictions:",
		"- " + strings.Join(restrictions, "\n- "),
	}
	ctaURL := strings.TrimRight(strings.TrimSpace(frontendBaseURL), "/")
	if ctaURL != "" {
		plainSections = append(plainSections, "Open DevSMS:\n"+ctaURL)
	}
	plainSections = append(plainSections, "If anything looks incorrect, reply to this email and the DevSMS team will help.")

	htmlBody := fmt.Sprintf(`<!DOCTYPE html>
<html lang="en">
  <body style="margin:0;padding:24px;background:#f4efe7;font-family:Arial,sans-serif;color:#132220;">
    <table role="presentation" cellpadding="0" cellspacing="0" width="100%%" style="max-width:640px;margin:0 auto;background:#ffffff;border:1px solid #dde5df;border-radius:18px;">
      <tr>
        <td style="padding:32px;">
          <p style="margin:0 0 12px;font-size:12px;letter-spacing:0.18em;text-transform:uppercase;color:#0d5d44;font-weight:700;">%s</p>
          <h1 style="margin:0 0 18px;font-size:28px;line-height:1.2;color:#132220;">%s</h1>
          <p style="margin:0 0 18px;font-size:15px;line-height:1.7;color:#4b5f5b;">Hello %s,</p>
          <p style="margin:0 0 22px;font-size:15px;line-height:1.7;color:#4b5f5b;">%s</p>
          <table role="presentation" cellpadding="0" cellspacing="0" width="100%%" style="margin:0 0 18px;border-collapse:separate;border-spacing:0 12px;">
            <tr>
              <td style="padding:18px 20px;border-radius:16px;background:#f8fbfa;border:1px solid #dde5df;vertical-align:top;">
                <p style="margin:0 0 10px;font-size:12px;letter-spacing:0.12em;text-transform:uppercase;color:#0d5d44;font-weight:700;">Included</p>
                %s
              </td>
            </tr>
            <tr>
              <td style="padding:18px 20px;border-radius:16px;background:#fff8ef;border:1px solid #f0dfc6;vertical-align:top;">
                <p style="margin:0 0 10px;font-size:12px;letter-spacing:0.12em;text-transform:uppercase;color:#9a5b00;font-weight:700;">Restrictions</p>
                %s
              </td>
            </tr>
          </table>
          %s
          <p style="margin:18px 0 0;font-size:14px;line-height:1.6;color:#6d7d79;">If anything looks incorrect, reply to this email and the DevSMS team will help.</p>
        </td>
      </tr>
    </table>
  </body>
</html>`,
		html.EscapeString(eyebrow),
		html.EscapeString(title),
		html.EscapeString(adminRecipientLabel(fullName)),
		htmlText(intro),
		htmlBulletList(benefits),
		htmlBulletList(restrictions),
		couponLifecycleCTA(ctaURL),
	)

	return emailMessage{
		Subject:   subject,
		PlainText: strings.Join(plainSections, "\n\n"),
		HTML:      htmlBody,
	}
}

func adminNotificationEmailMessage(subject, eyebrow, title string, paragraphs []string, ctaLabel, ctaURL, footer string) emailMessage {
	subject = strings.TrimSpace(subject)
	eyebrow = strings.TrimSpace(eyebrow)
	title = strings.TrimSpace(title)
	ctaLabel = strings.TrimSpace(ctaLabel)
	ctaURL = strings.TrimSpace(ctaURL)
	footer = strings.TrimSpace(footer)

	cleanParagraphs := make([]string, 0, len(paragraphs))
	for _, paragraph := range paragraphs {
		paragraph = strings.TrimSpace(paragraph)
		if paragraph == "" {
			continue
		}
		cleanParagraphs = append(cleanParagraphs, paragraph)
	}

	plainSections := append([]string{}, cleanParagraphs...)
	if ctaURL != "" {
		label := ctaLabel
		if label == "" {
			label = "Open link"
		}
		plainSections = append(plainSections, fmt.Sprintf("%s:\n%s", label, ctaURL))
	}
	if footer != "" {
		plainSections = append(plainSections, footer)
	}
	plain := strings.Join(plainSections, "\n\n")

	var htmlSections []string
	for _, paragraph := range cleanParagraphs {
		htmlSections = append(htmlSections, fmt.Sprintf(
			`<p style="margin:0 0 14px;font-size:15px;line-height:1.7;color:#4b5f5b;">%s</p>`,
			htmlText(paragraph),
		))
	}
	if ctaURL != "" {
		label := ctaLabel
		if label == "" {
			label = "Open link"
		}
		htmlSections = append(htmlSections, fmt.Sprintf(
			`<table role="presentation" cellpadding="0" cellspacing="0" style="margin:8px 0 20px;"><tr><td><a href="%s" style="display:inline-block;padding:14px 20px;border-radius:999px;background:#0f8a63;color:#ffffff;text-decoration:none;font-weight:700;">%s</a></td></tr></table>`,
			html.EscapeString(ctaURL),
			html.EscapeString(label),
		))
	}
	if footer != "" {
		htmlSections = append(htmlSections, fmt.Sprintf(
			`<p style="margin:0;font-size:14px;line-height:1.6;color:#6d7d79;">%s</p>`,
			htmlText(footer),
		))
	}

	htmlBody := fmt.Sprintf(`<!DOCTYPE html>
<html lang="en">
  <body style="margin:0;padding:24px;background:#f4efe7;font-family:Arial,sans-serif;color:#132220;">
    <table role="presentation" cellpadding="0" cellspacing="0" width="100%%" style="max-width:600px;margin:0 auto;background:#ffffff;border:1px solid #dde5df;border-radius:18px;">
      <tr>
        <td style="padding:32px;">
          <p style="margin:0 0 12px;font-size:12px;letter-spacing:0.18em;text-transform:uppercase;color:#0d5d44;font-weight:700;">%s</p>
          <h1 style="margin:0 0 18px;font-size:28px;line-height:1.2;color:#132220;">%s</h1>
          %s
        </td>
      </tr>
    </table>
  </body>
</html>`,
		html.EscapeString(eyebrow),
		html.EscapeString(title),
		strings.Join(htmlSections, ""),
	)

	return emailMessage{
		Subject:   subject,
		PlainText: plain,
		HTML:      htmlBody,
	}
}

func adminRecipientLabel(fullName string) string {
	fullName = strings.TrimSpace(fullName)
	if fullName == "" {
		return "there"
	}
	return fullName
}

func textParagraphs(body string) []string {
	body = strings.ReplaceAll(strings.TrimSpace(body), "\r\n", "\n")
	if body == "" {
		return nil
	}
	parts := strings.Split(body, "\n\n")
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		out = append(out, part)
	}
	return out
}

func htmlText(value string) string {
	return strings.ReplaceAll(html.EscapeString(strings.TrimSpace(value)), "\n", "<br>")
}

func htmlBulletList(items []string) string {
	if len(items) == 0 {
		return ""
	}
	parts := make([]string, 0, len(items))
	for _, item := range items {
		item = strings.TrimSpace(item)
		if item == "" {
			continue
		}
		parts = append(parts, fmt.Sprintf(
			`<li style="margin:0 0 8px;color:#4b5f5b;line-height:1.65;">%s</li>`,
			htmlText(item),
		))
	}
	if len(parts) == 0 {
		return ""
	}
	return `<ul style="margin:0;padding-left:20px;">` + strings.Join(parts, "") + `</ul>`
}

func couponLifecycleCTA(url string) string {
	if strings.TrimSpace(url) == "" {
		return ""
	}
	return fmt.Sprintf(
		`<table role="presentation" cellpadding="0" cellspacing="0" style="margin:0;"><tr><td><a href="%s" style="display:inline-block;padding:14px 20px;border-radius:999px;background:#0f8a63;color:#ffffff;text-decoration:none;font-weight:700;">Open DevSMS</a></td></tr></table>`,
		html.EscapeString(url),
	)
}

func pluralSuffix(count int) string {
	if count == 1 {
		return ""
	}
	return "s"
}

func valueOrEmpty(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}

func contactCTALabel(url string) string {
	if strings.TrimSpace(url) == "" {
		return ""
	}
	return "Contact support"
}

func invitationEmailMessage(appName, inviteURL, inviteeEmail string, expiresAt time.Time) emailMessage {
	appName = strings.TrimSpace(appName)
	inviteURL = strings.TrimSpace(inviteURL)
	inviteeEmail = strings.TrimSpace(strings.ToLower(inviteeEmail))
	expiresLabel := expiresAt.UTC().Format("02 Jan 2006 15:04 MST")

	plain := fmt.Sprintf(
		"Hello,\n\nA DevSMS workspace owner invited %s to join the app \"%s\".\n\nWhat to do next:\n1. Sign in to your existing DevSMS account with %s.\n2. Open the secure invitation link below.\n3. Review the workspace and accept the invitation.\n\nAccept invitation:\n%s\n\nThis invitation expires on %s.\nIf you were not expecting this email, you can ignore it.",
		inviteeEmail,
		appName,
		inviteeEmail,
		inviteURL,
		expiresLabel,
	)
	htmlBody := fmt.Sprintf(`<!DOCTYPE html>
<html lang="en">
  <body style="margin:0;padding:24px;background:#f4efe7;font-family:Arial,sans-serif;color:#132220;">
    <table role="presentation" cellpadding="0" cellspacing="0" width="100%%" style="max-width:600px;margin:0 auto;background:#ffffff;border:1px solid #dde5df;border-radius:18px;">
      <tr>
        <td style="padding:32px;">
          <p style="margin:0 0 12px;font-size:12px;letter-spacing:0.18em;text-transform:uppercase;color:#0d5d44;font-weight:700;">DevSMS Workspace Invitation</p>
          <h1 style="margin:0 0 16px;font-size:28px;line-height:1.2;color:#132220;">You were invited to join %s.</h1>
          <p style="margin:0 0 20px;font-size:16px;line-height:1.6;color:#4b5f5b;">This invitation is reserved for <strong>%s</strong>. Sign in with that DevSMS account to review the workspace and accept access.</p>
          <table role="presentation" cellpadding="0" cellspacing="0" style="margin:0 0 20px;">
            <tr>
              <td>
                <a href="%s" style="display:inline-block;padding:14px 20px;border-radius:999px;background:#0f8a63;color:#ffffff;text-decoration:none;font-weight:700;">Open Invitation</a>
              </td>
            </tr>
          </table>
          <div style="margin:0 0 20px;padding:18px 20px;border-radius:16px;background:#f8fbfa;border:1px solid #dde5df;">
            <p style="margin:0 0 10px;font-size:12px;letter-spacing:0.08em;text-transform:uppercase;color:#0d5d44;font-weight:700;">Secure Link</p>
            <p style="margin:0;font-size:14px;line-height:1.6;color:#4b5f5b;word-break:break-word;"><a href="%s" style="color:#0d5d44;text-decoration:none;">%s</a></p>
          </div>
          <p style="margin:0 0 12px;font-size:15px;line-height:1.6;color:#4b5f5b;">This invitation expires on %s.</p>
          <p style="margin:0;font-size:14px;line-height:1.6;color:#6d7d79;">If you were not expecting this email, you can ignore it.</p>
        </td>
      </tr>
    </table>
  </body>
</html>`,
		html.EscapeString(appName),
		html.EscapeString(inviteeEmail),
		html.EscapeString(inviteURL),
		html.EscapeString(inviteURL),
		html.EscapeString(inviteURL),
		html.EscapeString(expiresLabel),
	)

	return emailMessage{
		Subject:   fmt.Sprintf("Invitation to join %s on DevSMS", appName),
		PlainText: plain,
		HTML:      htmlBody,
	}
}

func encodeQuotedPrintable(value string) (string, error) {
	var buf bytes.Buffer
	writer := quotedprintable.NewWriter(&buf)
	if _, err := io.WriteString(writer, strings.ReplaceAll(value, "\n", "\r\n")); err != nil {
		return "", err
	}
	if err := writer.Close(); err != nil {
		return "", err
	}
	return buf.String(), nil
}

func emailMessageIDDomain(fromEmail string) string {
	parts := strings.Split(strings.TrimSpace(strings.ToLower(fromEmail)), "@")
	if len(parts) == 2 && strings.TrimSpace(parts[1]) != "" {
		return strings.TrimSpace(parts[1])
	}
	return "devsms.local"
}

func buildRawEmail(to string, fromName, fromEmail string, message emailMessage) ([]byte, error) {
	to = strings.TrimSpace(strings.ToLower(to))
	subject := strings.TrimSpace(message.Subject)
	plain := strings.TrimSpace(message.PlainText)
	htmlBody := strings.TrimSpace(message.HTML)
	if subject == "" {
		return nil, fmt.Errorf("email subject is required")
	}
	if plain == "" {
		return nil, fmt.Errorf("plain-text email body is required")
	}

	encodedPlain, err := encodeQuotedPrintable(plain)
	if err != nil {
		return nil, err
	}
	encodedSubject := mime.QEncoding.Encode("UTF-8", subject)
	dateHeader := time.Now().UTC().Format(time.RFC1123Z)
	messageID := fmt.Sprintf("<%s@%s>", uuid.NewString(), emailMessageIDDomain(fromEmail))

	headers := []string{
		fmt.Sprintf("From: %s", formatEmailSender(fromName, fromEmail)),
		fmt.Sprintf("To: %s", to),
		fmt.Sprintf("Reply-To: %s", formatEmailSender(fromName, fromEmail)),
		fmt.Sprintf("Subject: %s", encodedSubject),
		fmt.Sprintf("Date: %s", dateHeader),
		fmt.Sprintf("Message-ID: %s", messageID),
		"MIME-Version: 1.0",
		"X-Entity-Ref-ID: " + uuid.NewString(),
	}

	var out bytes.Buffer
	if htmlBody == "" {
		headers = append(headers,
			"Content-Type: text/plain; charset=UTF-8",
			"Content-Transfer-Encoding: quoted-printable",
		)
		out.WriteString(strings.Join(headers, "\r\n"))
		out.WriteString("\r\n\r\n")
		out.WriteString(encodedPlain)
		return out.Bytes(), nil
	}

	encodedHTML, err := encodeQuotedPrintable(htmlBody)
	if err != nil {
		return nil, err
	}

	boundary := "devsms-" + uuid.NewString()
	headers = append(headers, fmt.Sprintf(`Content-Type: multipart/alternative; boundary="%s"`, boundary))
	out.WriteString(strings.Join(headers, "\r\n"))
	out.WriteString("\r\n\r\n")
	out.WriteString(fmt.Sprintf("--%s\r\n", boundary))
	out.WriteString("Content-Type: text/plain; charset=UTF-8\r\n")
	out.WriteString("Content-Transfer-Encoding: quoted-printable\r\n\r\n")
	out.WriteString(encodedPlain)
	out.WriteString("\r\n")
	out.WriteString(fmt.Sprintf("--%s\r\n", boundary))
	out.WriteString("Content-Type: text/html; charset=UTF-8\r\n")
	out.WriteString("Content-Transfer-Encoding: quoted-printable\r\n\r\n")
	out.WriteString(encodedHTML)
	out.WriteString("\r\n")
	out.WriteString(fmt.Sprintf("--%s--\r\n", boundary))
	return out.Bytes(), nil
}

func (a *application) sendEmail(to string, message emailMessage) (string, error) {
	switch a.cfg.EmailProvider {
	case "sendgrid":
		return a.sendEmailSendGrid(to, message)
	case "", "smtp":
		return a.sendEmailSMTP(to, message)
	default:
		return "", fmt.Errorf("unsupported email provider %q", a.cfg.EmailProvider)
	}
}

func (a *application) sendEmailSMTP(to string, message emailMessage) (string, error) {
	to = strings.TrimSpace(strings.ToLower(to))
	if a.cfg.SMTPHost == "" {
		return a.maybeFallbackEmailDelivery("smtp", to, message, fmt.Errorf("smtp host is not configured"))
	}
	rawMessage, err := buildRawEmail(to, a.cfg.SMTPFromName, a.cfg.SMTPFromEmail, message)
	if err != nil {
		return "", err
	}

	addr := fmt.Sprintf("%s:%d", a.cfg.SMTPHost, a.cfg.SMTPPort)
	var auth smtp.Auth
	if a.cfg.SMTPUsername != "" {
		auth = smtp.PlainAuth("", a.cfg.SMTPUsername, a.cfg.SMTPPassword, a.cfg.SMTPHost)
	}

	// smtp.SendMail uses a plain net.Dial with no timeout, which can hang
	// registration requests for minutes when outbound SMTP is filtered.
	result := make(chan error, 1)
	go func() {
		dialer := &net.Dialer{Timeout: 5 * time.Second}
		conn, err := dialer.Dial("tcp", addr)
		if err != nil {
			result <- err
			return
		}
		defer conn.Close()
		_ = conn.SetDeadline(time.Now().Add(8 * time.Second))

		client, err := smtp.NewClient(conn, a.cfg.SMTPHost)
		if err != nil {
			result <- err
			return
		}
		defer client.Close()

		if ok, _ := client.Extension("STARTTLS"); ok {
			tlsConfig := &tls.Config{ServerName: a.cfg.SMTPHost}
			if err := client.StartTLS(tlsConfig); err != nil {
				result <- err
				return
			}
		}
		if auth != nil {
			if ok, _ := client.Extension("AUTH"); ok {
				if err := client.Auth(auth); err != nil {
					result <- err
					return
				}
			}
		}
		if err := client.Mail(a.cfg.SMTPFromEmail); err != nil {
			result <- err
			return
		}
		if err := client.Rcpt(to); err != nil {
			result <- err
			return
		}
		writer, err := client.Data()
		if err != nil {
			result <- err
			return
		}
		if _, err := writer.Write(rawMessage); err != nil {
			_ = writer.Close()
			result <- err
			return
		}
		if err := writer.Close(); err != nil {
			result <- err
			return
		}
		result <- client.Quit()
	}()

	select {
	case err := <-result:
		if err != nil {
			return a.maybeFallbackEmailDelivery("smtp", to, message, err)
		}
	case <-time.After(8 * time.Second):
		return a.maybeFallbackEmailDelivery("smtp", to, message, fmt.Errorf("smtp delivery timed out"))
	}
	return "sent", nil
}

func (a *application) sendEmailSendGrid(to string, message emailMessage) (string, error) {
	to = strings.TrimSpace(strings.ToLower(to))
	if strings.TrimSpace(a.cfg.SendGridAPIKey) == "" {
		return a.maybeFallbackEmailDelivery("sendgrid", to, message, fmt.Errorf("sendgrid api key is not configured"))
	}

	payload := map[string]any{
		"personalizations": []map[string]any{
			{
				"to": []map[string]string{
					{"email": to},
				},
			},
		},
		"subject": strings.TrimSpace(message.Subject),
		"content": []map[string]string{
			{
				"type":  "text/plain",
				"value": strings.TrimSpace(message.PlainText),
			},
		},
	}
	if htmlBody := strings.TrimSpace(message.HTML); htmlBody != "" {
		payload["content"] = append(payload["content"].([]map[string]string), map[string]string{
			"type":  "text/html",
			"value": htmlBody,
		})
	}
	from := map[string]string{
		"email": a.cfg.SMTPFromEmail,
	}
	if strings.TrimSpace(a.cfg.SMTPFromName) != "" {
		from["name"] = strings.TrimSpace(a.cfg.SMTPFromName)
	}
	payload["from"] = from

	encoded, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	req, err := http.NewRequestWithContext(
		ctx,
		http.MethodPost,
		strings.TrimRight(a.cfg.SendGridBaseURL, "/")+"/v3/mail/send",
		bytes.NewReader(encoded),
	)
	if err != nil {
		return "", err
	}
	req.Header.Set("Authorization", "Bearer "+a.cfg.SendGridAPIKey)
	req.Header.Set("Content-Type", "application/json")

	resp, err := a.httpClient.Do(req)
	if err != nil {
		return a.maybeFallbackEmailDelivery("sendgrid", to, message, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		return "sent", nil
	}

	responseBody, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	return a.maybeFallbackEmailDelivery(
		"sendgrid",
		to,
		message,
		fmt.Errorf("sendgrid returned %s: %s", resp.Status, strings.TrimSpace(string(responseBody))),
	)
}

func (a *application) maybeFallbackEmailDelivery(provider, to string, message emailMessage, err error) (string, error) {
	if a.cfg.SMTPFallbackToLog {
		a.logger.Printf("email delivery fallback to logs; provider=%s to=%s subject=%q err=%v body=%q", provider, to, strings.TrimSpace(message.Subject), err, strings.TrimSpace(message.PlainText))
		return "logged", nil
	}
	return "", err
}

func resolveEmailSender(rawFrom, rawFromEmail string) (string, string) {
	rawFrom = strings.TrimSpace(rawFrom)
	rawFromEmail = strings.TrimSpace(strings.ToLower(rawFromEmail))

	var fromName string
	if rawFrom != "" {
		if parsed, err := mail.ParseAddress(rawFrom); err == nil {
			if rawFromEmail == "" {
				rawFromEmail = strings.TrimSpace(strings.ToLower(parsed.Address))
			}
			fromName = strings.TrimSpace(parsed.Name)
		} else if strings.Contains(rawFrom, "@") {
			if rawFromEmail == "" {
				rawFromEmail = strings.TrimSpace(strings.ToLower(rawFrom))
			}
		} else {
			fromName = rawFrom
		}
	}

	if rawFromEmail == "" {
		rawFromEmail = "noreply@devsms.local"
	}

	return fromName, rawFromEmail
}

func formatEmailSender(name, email string) string {
	return (&mail.Address{
		Name:    strings.TrimSpace(name),
		Address: strings.TrimSpace(email),
	}).String()
}

func readJSON(r *http.Request, dst any) error {
	defer r.Body.Close()
	return json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(dst)
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func errorJSON(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}

func getEnv(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

func parseEmailSet(value string) map[string]struct{} {
	out := make(map[string]struct{})
	for _, part := range strings.Split(value, ",") {
		email := strings.TrimSpace(strings.ToLower(part))
		if email == "" {
			continue
		}
		out[email] = struct{}{}
	}
	return out
}

func mustEnv(key string) string {
	value := os.Getenv(key)
	if value == "" {
		log.Fatalf("missing required env var %s", key)
	}
	return value
}

func mustDuration(key string, fallback time.Duration) time.Duration {
	value := os.Getenv(key)
	if value == "" {
		return fallback
	}
	parsed, err := time.ParseDuration(value)
	if err != nil {
		log.Fatalf("invalid duration for %s: %v", key, err)
	}
	return parsed
}

func mustInt(key string, fallback int) int {
	value := os.Getenv(key)
	if value == "" {
		return fallback
	}
	parsed, err := strconv.Atoi(value)
	if err != nil {
		log.Fatalf("invalid integer for %s: %v", key, err)
	}
	return parsed
}

func mustBool(key string, fallback bool) bool {
	value := os.Getenv(key)
	if value == "" {
		return fallback
	}
	parsed, err := strconv.ParseBool(value)
	if err != nil {
		log.Fatalf("invalid bool for %s: %v", key, err)
	}
	return parsed
}

func bearerToken(header string) string {
	header = strings.TrimSpace(header)
	if header == "" {
		return ""
	}
	parts := strings.SplitN(header, " ", 2)
	if len(parts) == 2 && strings.EqualFold(parts[0], "bearer") {
		return strings.TrimSpace(parts[1])
	}
	return ""
}

func queryInt(r *http.Request, key string, fallback int) int {
	value := r.URL.Query().Get(key)
	if value == "" {
		return fallback
	}
	parsed, err := strconv.Atoi(value)
	if err != nil {
		return fallback
	}
	return parsed
}

func clampInt(value, minValue, maxValue int) int {
	return max(minValue, min(value, maxValue))
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func max(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func normalizePhone(value string) string {
	value = strings.TrimSpace(value)
	value = strings.TrimPrefix(value, "+")
	if strings.HasPrefix(value, "0") {
		return "254" + strings.TrimPrefix(value, "0")
	}
	return value
}

func (a *application) isAdminEmail(email string) bool {
	_, ok := a.cfg.AdminEmails[strings.TrimSpace(strings.ToLower(email))]
	return ok
}

func nullableString(value string) any {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil
	}
	return value
}

func nullableStringPtr(value string) *string {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil
	}
	return &value
}

func nullableUUID(value *uuid.UUID) any {
	if value == nil {
		return nil
	}
	return *value
}

func jsonbValue(raw []byte) string {
	value := strings.TrimSpace(string(raw))
	if value == "" {
		return "{}"
	}
	return value
}

func toFloat(value any) float64 {
	switch v := value.(type) {
	case float64:
		return v
	case float32:
		return float64(v)
	case int:
		return float64(v)
	case int64:
		return float64(v)
	case string:
		f, _ := strconv.ParseFloat(v, 64)
		return f
	default:
		return math.NaN()
	}
}

func paymentToKeyStatus(paymentStatus string) string {
	if paymentStatus == "succeeded" {
		return "active"
	}
	return "pending_payment"
}
