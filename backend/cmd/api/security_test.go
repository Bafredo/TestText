package main

import (
	"strings"
	"testing"
	"time"
)

func TestResolveEmailSender(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name         string
		rawFrom      string
		rawFromEmail string
		wantName     string
		wantEmail    string
	}{
		{
			name:         "name plus explicit email",
			rawFrom:      "DevSMS Notifications",
			rawFromEmail: "alerts@example.com",
			wantName:     "DevSMS Notifications",
			wantEmail:    "alerts@example.com",
		},
		{
			name:         "mailbox in from field",
			rawFrom:      "DevSMS Notifications <alerts@example.com>",
			rawFromEmail: "",
			wantName:     "DevSMS Notifications",
			wantEmail:    "alerts@example.com",
		},
		{
			name:         "fallback sender",
			rawFrom:      "",
			rawFromEmail: "",
			wantName:     "",
			wantEmail:    "noreply@devsms.local",
		},
	}

	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			gotName, gotEmail := resolveEmailSender(tt.rawFrom, tt.rawFromEmail)
			if gotName != tt.wantName {
				t.Fatalf("name mismatch: got %q want %q", gotName, tt.wantName)
			}
			if gotEmail != tt.wantEmail {
				t.Fatalf("email mismatch: got %q want %q", gotEmail, tt.wantEmail)
			}
		})
	}
}

func TestFixedWindowLimiter(t *testing.T) {
	t.Parallel()

	limiter := newFixedWindowLimiter(2, time.Minute)
	key := "client-1"
	now := time.Unix(1_700_000_000, 0).UTC()

	if allowed, retryAfter := limiter.allow(key, now); !allowed || retryAfter != 0 {
		t.Fatalf("first request should be allowed, got allowed=%v retry_after=%s", allowed, retryAfter)
	}
	if allowed, retryAfter := limiter.allow(key, now.Add(10*time.Second)); !allowed || retryAfter != 0 {
		t.Fatalf("second request should be allowed, got allowed=%v retry_after=%s", allowed, retryAfter)
	}
	if allowed, retryAfter := limiter.allow(key, now.Add(20*time.Second)); allowed || retryAfter <= 0 {
		t.Fatalf("third request should be blocked with retry_after, got allowed=%v retry_after=%s", allowed, retryAfter)
	}
	if allowed, retryAfter := limiter.allow(key, now.Add(61*time.Second)); !allowed || retryAfter != 0 {
		t.Fatalf("request after the window resets should be allowed, got allowed=%v retry_after=%s", allowed, retryAfter)
	}
}

func TestInvitationEmailMessageIncludesActionableContent(t *testing.T) {
	t.Parallel()

	message := invitationEmailMessage(
		"Ops Console",
		"https://console.example.com/invite/token-123",
		"member@example.com",
		time.Date(2026, time.March, 26, 15, 4, 0, 0, time.UTC),
	)

	if !strings.Contains(message.Subject, "Ops Console") {
		t.Fatalf("subject should include app name, got %q", message.Subject)
	}
	if !strings.Contains(message.PlainText, "https://console.example.com/invite/token-123") {
		t.Fatalf("plain text body should include invite URL")
	}
	if !strings.Contains(message.HTML, "Open Invitation") {
		t.Fatalf("html body should include primary action")
	}
	if !strings.Contains(message.HTML, "member@example.com") {
		t.Fatalf("html body should include invitee email")
	}
}

func TestGeneratePasswordResetToken(t *testing.T) {
	t.Parallel()

	plain, hash, err := generatePasswordResetToken()
	if err != nil {
		t.Fatalf("generatePasswordResetToken returned error: %v", err)
	}
	if plain == "" {
		t.Fatal("plain token should not be empty")
	}
	if strings.Contains(plain, "=") {
		t.Fatalf("plain token should use raw URL-safe encoding, got %q", plain)
	}
	if hash == "" {
		t.Fatal("hashed token should not be empty")
	}
	if got := hashPasswordResetToken(plain); got != hash {
		t.Fatalf("token hash mismatch: got %q want %q", got, hash)
	}
}

func TestHumanizeValidityWindow(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		validity time.Duration
		want     string
	}{
		{name: "default fallback", validity: 0, want: "30 minutes"},
		{name: "single minute", validity: time.Minute, want: "1 minute"},
		{name: "multiple minutes", validity: 45 * time.Minute, want: "45 minutes"},
		{name: "single hour", validity: time.Hour, want: "1 hour"},
		{name: "multiple hours", validity: 2 * time.Hour, want: "2 hours"},
	}

	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := humanizeValidityWindow(tt.validity); got != tt.want {
				t.Fatalf("validity label mismatch: got %q want %q", got, tt.want)
			}
		})
	}
}

func TestPasswordResetEmailMessageIncludesActionableContent(t *testing.T) {
	t.Parallel()

	message := passwordResetEmailMessage(
		"https://console.example.com/reset-password?token=reset-123",
		45*time.Minute,
	)

	if !strings.Contains(message.Subject, "Reset your DevSMS password") {
		t.Fatalf("subject should reference password reset, got %q", message.Subject)
	}
	if !strings.Contains(message.PlainText, "https://console.example.com/reset-password?token=reset-123") {
		t.Fatalf("plain text body should include reset URL")
	}
	if !strings.Contains(message.PlainText, "45 minutes") {
		t.Fatalf("plain text body should include validity window")
	}
	if !strings.Contains(message.HTML, "Reset Password") {
		t.Fatalf("html body should include primary action")
	}
	if !strings.Contains(message.HTML, "https://console.example.com/reset-password?token=reset-123") {
		t.Fatalf("html body should include reset URL")
	}
}

func TestBuildAdminOutreachEmailCustomTemplate(t *testing.T) {
	t.Parallel()

	message, err := buildAdminOutreachEmail("Jane Doe", adminEmailComposer{
		Template: "custom",
		Subject:  "Maintenance window",
		Body:     "Your workspace will be read-only for 30 minutes.\nPlease save any changes before then.",
		Data: map[string]string{
			"cta_label": "Open dashboard",
			"cta_url":   "https://console.example.com/dashboard",
		},
	})
	if err != nil {
		t.Fatalf("buildAdminOutreachEmail returned error: %v", err)
	}
	if message.Subject != "Maintenance window" {
		t.Fatalf("unexpected subject: %q", message.Subject)
	}
	if !strings.Contains(message.PlainText, "Hello Jane Doe,") {
		t.Fatalf("plain text should greet the recipient")
	}
	if !strings.Contains(message.PlainText, "https://console.example.com/dashboard") {
		t.Fatalf("plain text should include CTA URL")
	}
	if !strings.Contains(message.HTML, "Open dashboard") {
		t.Fatalf("html should include CTA label")
	}
}

func TestBuildAdminOutreachEmailAccountDeactivationTemplate(t *testing.T) {
	t.Parallel()

	message, err := buildAdminOutreachEmail("John Operator", adminEmailComposer{
		Template: "account_deactivation",
		Data: map[string]string{
			"reason":         "Repeated abuse complaints",
			"effective_date": "2026-04-05",
			"next_steps":     "Export your reports before that date.",
			"support_email":  "support@example.com",
			"support_url":    "https://console.example.com/support",
		},
	})
	if err != nil {
		t.Fatalf("buildAdminOutreachEmail returned error: %v", err)
	}
	if !strings.Contains(message.Subject, "Important update") {
		t.Fatalf("default subject should be used, got %q", message.Subject)
	}
	if !strings.Contains(message.PlainText, "Repeated abuse complaints") {
		t.Fatalf("plain text should include deactivation reason")
	}
	if !strings.Contains(message.PlainText, "2026-04-05") {
		t.Fatalf("plain text should include effective date")
	}
	if !strings.Contains(message.HTML, "https://console.example.com/support") {
		t.Fatalf("html should include support URL")
	}
}

func TestBuildAdminOutreachEmailCouponAwardTemplate(t *testing.T) {
	t.Parallel()

	message, err := buildAdminOutreachEmail("Mary Client", adminEmailComposer{
		Template: "coupon_award",
		Data: map[string]string{
			"coupon_name": "Launch bonus",
			"coupon_code": "CPN-ABCD-EF12",
			"coupon_url":  "https://console.example.com/coupon/token-123",
			"expires_on":  "2026-04-30",
			"note":        "Use this to unlock your first sending credits.",
		},
	})
	if err != nil {
		t.Fatalf("buildAdminOutreachEmail returned error: %v", err)
	}
	if !strings.Contains(message.Subject, "coupon") {
		t.Fatalf("default subject should mention coupon, got %q", message.Subject)
	}
	if !strings.Contains(message.PlainText, "CPN-ABCD-EF12") {
		t.Fatalf("plain text should include coupon code")
	}
	if !strings.Contains(message.PlainText, "2026-04-30") {
		t.Fatalf("plain text should include expiry date")
	}
	if !strings.Contains(message.HTML, "Redeem coupon") {
		t.Fatalf("html should include redeem CTA")
	}
}

func TestCouponLifecycleEmailMessageIncludesBenefitsAndRestrictions(t *testing.T) {
	t.Parallel()

	message := couponLifecycleEmailMessage(
		"Mary Client",
		coupon{
			Name:           "Launch bonus",
			Code:           "CPN-ABCD-EF12",
			MaxActiveHours: 24,
		},
		couponRedemptionSummary{
			GrantedAPIKeys:    2,
			GrantedSMS:        150,
			ActivatedUntil:    time.Date(2026, time.April, 30, 15, 4, 0, 0, time.UTC),
			ApplicationMethod: "admin_apply",
			ApplicationNote:   ptrString("Only valid for your onboarding phase."),
		},
		"https://console.example.com",
	)

	for _, fragment := range []string{
		"Included:",
		"Restrictions:",
		"150 SMS credits included",
		"Only valid for your onboarding phase.",
		"https://console.example.com",
	} {
		if !strings.Contains(message.PlainText, fragment) {
			t.Fatalf("plain text should include %q", fragment)
		}
	}
	if !strings.Contains(message.HTML, "Restrictions") {
		t.Fatalf("html should include restrictions heading")
	}
	if !strings.Contains(message.HTML, "Open DevSMS") {
		t.Fatalf("html should include console CTA")
	}
}

func ptrString(value string) *string {
	return &value
}

func TestBuildRawEmailCreatesMultipartMessage(t *testing.T) {
	t.Parallel()

	raw, err := buildRawEmail(
		"member@example.com",
		"DevSMS",
		"noreply@example.com",
		emailMessage{
			Subject:   "Invitation to join Ops Console on DevSMS",
			PlainText: "Plain text body",
			HTML:      "<html><body><p>HTML body</p></body></html>",
		},
	)
	if err != nil {
		t.Fatalf("buildRawEmail returned error: %v", err)
	}

	output := string(raw)
	for _, fragment := range []string{
		"Subject: Invitation to join Ops Console on DevSMS",
		"Content-Type: multipart/alternative;",
		"Content-Type: text/plain; charset=UTF-8",
		"Content-Type: text/html; charset=UTF-8",
		"Message-ID: <",
		"Reply-To:",
		"noreply@example.com",
	} {
		if !strings.Contains(output, fragment) {
			t.Fatalf("expected raw email to contain %q", fragment)
		}
	}
}
