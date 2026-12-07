package main

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"time"

	mqtt "github.com/eclipse/paho.mqtt.golang"
	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

type config struct {
	AppAddr                 string
	AllowedOrigin           string
	DatabaseURL             string
	JWTSecret               string
	SecretEncryptionKey     string
	MQTTBrokerURL           string
	MQTTClientID            string
	MQTTUsername            string
	MQTTPassword            string
	MQTTDeviceJobTopic      string
	MQTTDeviceStatusTopic   string
	MQTTAppSendTopic        string
	MQTTAppEventTopicPrefix string
	DispatchInterval        time.Duration
	DeviceStaleAfter        time.Duration
	MPESABaseURL            string
	MPESAMockMode           bool
	MPESAConsumerKey        string
	MPESAConsumerSecret     string
	MPESAShortcode          string
	MPESAPasskey            string
	MPESACallbackURL        string
	MPESATransactionType    string
	PaystackBaseURL         string
	PaystackSecretKey       string
	EmailProvider           string
	SendGridBaseURL         string
	SendGridAPIKey          string
	SMTPHost                string
	SMTPPort                int
	SMTPUsername            string
	SMTPPassword            string
	SMTPFromName            string
	SMTPFromEmail           string
	SMTPFallbackToLog       bool
	FrontendBaseURL         string
	RegistrationOTPValidity time.Duration
	PasswordResetValidity   time.Duration
	AdminEmails             map[string]struct{}
}

type application struct {
	cfg        config
	db         *pgxpool.Pool
	mqttClient mqtt.Client
	httpClient *http.Client
	logger     *log.Logger
	limiters   rateLimiters
}

type contextKey string

const (
	accountContextKey contextKey = "account"
	apiKeyContextKey  contextKey = "api_key"
)

var errInsufficientWalletBalance = errors.New("insufficient wallet balance")

type accountClaims struct {
	AccountID uuid.UUID `json:"account_id"`
	Email     string    `json:"email"`
	jwt.RegisteredClaims
}

type accountContext struct {
	ID      uuid.UUID
	Email   string
	IsAdmin bool
}

type apiKeyContext struct {
	ID                 uuid.UUID
	AppID              uuid.UUID
	AppName            string
	KeyName            string
	CreatedByAccountID uuid.UUID
	ExpiresAt          time.Time
	CouponRedemptionID *uuid.UUID
}

type account struct {
	ID        uuid.UUID `json:"id"`
	Email     string    `json:"email"`
	FullName  string    `json:"full_name"`
	IsAdmin   bool      `json:"is_admin"`
	CreatedAt time.Time `json:"created_at"`
}

type appRecord struct {
	ID             uuid.UUID   `json:"id"`
	Name           string      `json:"name"`
	Webhook        *string     `json:"webhook_url,omitempty"`
	OwnerID        uuid.UUID   `json:"owner_account_id"`
	PinnedDeviceID *string     `json:"pinned_device_id,omitempty"`
	CreatedAt      time.Time   `json:"created_at"`
	Role           string      `json:"role,omitempty"`
	Topics         appTopics   `json:"topics"`
	Owner          *account    `json:"owner,omitempty"`
	Members        []appMember `json:"members,omitempty"`
}

type appMember struct {
	AccountID uuid.UUID `json:"account_id"`
	Email     string    `json:"email"`
	FullName  string    `json:"full_name"`
	Role      string    `json:"role"`
	CreatedAt time.Time `json:"created_at"`
}

type invitation struct {
	ID        uuid.UUID `json:"id"`
	AppID     uuid.UUID `json:"app_id"`
	Email     string    `json:"email"`
	Role      string    `json:"role"`
	Token     string    `json:"token"`
	Status    string    `json:"status"`
	AppName   string    `json:"app_name,omitempty"`
	ExpiresAt time.Time `json:"expires_at"`
	CreatedAt time.Time `json:"created_at"`
}

type emailMessage struct {
	Subject   string
	PlainText string
	HTML      string
}

type coupon struct {
	ID              uuid.UUID  `json:"id"`
	Name            string     `json:"name"`
	Code            string     `json:"code"`
	Token           string     `json:"token,omitempty"`
	MaxActiveHours  int        `json:"max_active_hours"`
	APIKeyAllowance int        `json:"api_key_allowance"`
	SMSAllowance    int        `json:"sms_allowance"`
	Active          bool       `json:"active"`
	CouponURL       string     `json:"coupon_url,omitempty"`
	CreatedAt       time.Time  `json:"created_at"`
	UpdatedAt       time.Time  `json:"updated_at"`
	DeactivatedAt   *time.Time `json:"deactivated_at,omitempty"`
}

type couponRedemptionSummary struct {
	ID                uuid.UUID  `json:"id"`
	CouponID          uuid.UUID  `json:"coupon_id"`
	CouponName        string     `json:"coupon_name"`
	CouponCode        string     `json:"coupon_code"`
	AccountID         uuid.UUID  `json:"account_id"`
	AccountEmail      string     `json:"account_email"`
	AccountFullName   string     `json:"account_full_name"`
	RedeemedAt        time.Time  `json:"redeemed_at"`
	ActivatedUntil    time.Time  `json:"activated_until"`
	GrantedAPIKeys    int        `json:"granted_api_keys"`
	UsedAPIKeys       int        `json:"used_api_keys"`
	RemainingAPIKeys  int        `json:"remaining_api_keys"`
	GrantedSMS        int        `json:"granted_sms"`
	UsedSMS           int        `json:"used_sms"`
	RemainingSMS      int        `json:"remaining_sms"`
	Status            string     `json:"status"`
	Banned            bool       `json:"banned"`
	LastUtilizedAt    *time.Time `json:"last_utilized_at,omitempty"`
	ApplicationMethod string     `json:"application_method"`
	AppliedBy         *uuid.UUID `json:"applied_by,omitempty"`
	AppliedByEmail    *string    `json:"applied_by_email,omitempty"`
	ApplicationNote   *string    `json:"application_note,omitempty"`
}

type couponBanSummary struct {
	CouponID        uuid.UUID `json:"coupon_id"`
	AccountID       uuid.UUID `json:"account_id"`
	AccountEmail    string    `json:"account_email"`
	AccountFullName string    `json:"account_full_name"`
	BannedAt        time.Time `json:"banned_at"`
}

type adminCouponSummary struct {
	Coupon              coupon                    `json:"coupon"`
	RedeemerCount       int                       `json:"redeemer_count"`
	ActiveRedeemerCount int                       `json:"active_redeemer_count"`
	Redeemers           []couponRedemptionSummary `json:"redeemers"`
	BannedUsers         []couponBanSummary        `json:"banned_users"`
}

type couponAudienceFieldOption struct {
	Value string `json:"value"`
	Label string `json:"label"`
}

type couponAudienceField struct {
	Key         string                      `json:"key"`
	Label       string                      `json:"label"`
	Category    string                      `json:"category"`
	ValueType   string                      `json:"value_type"`
	Operators   []string                    `json:"operators"`
	Options     []couponAudienceFieldOption `json:"options,omitempty"`
	Description string                      `json:"description,omitempty"`
}

type couponAudienceCriterion struct {
	Field          string   `json:"field"`
	Operator       string   `json:"operator"`
	Value          string   `json:"value,omitempty"`
	SecondaryValue string   `json:"secondary_value,omitempty"`
	Values         []string `json:"values,omitempty"`
}

type couponAudienceOptionsResponse struct {
	Fields     []couponAudienceField       `json:"fields"`
	MatchModes []couponAudienceFieldOption `json:"match_modes"`
}

type couponApplicationPreviewRequest struct {
	MatchMode  string                    `json:"match_mode"`
	AccountIDs []string                  `json:"account_ids"`
	Emails     []string                  `json:"emails"`
	Criteria   []couponAudienceCriterion `json:"criteria"`
	Limit      int                       `json:"limit"`
}

type couponApplicationRequest struct {
	MatchMode  string                    `json:"match_mode"`
	AccountIDs []string                  `json:"account_ids"`
	Emails     []string                  `json:"emails"`
	Criteria   []couponAudienceCriterion `json:"criteria"`
	Note       string                    `json:"note"`
}

type couponApplicationRecipient struct {
	AccountID      uuid.UUID  `json:"account_id"`
	Email          string     `json:"email"`
	FullName       string     `json:"full_name"`
	HealthState    string     `json:"health_state"`
	CreatedAt      time.Time  `json:"created_at"`
	LastActivityAt *time.Time `json:"last_activity_at,omitempty"`
}

type couponApplicationPreview struct {
	Coupon             coupon                       `json:"coupon"`
	MatchedCount       int                          `json:"matched_count"`
	DirectMatchCount   int                          `json:"direct_match_count"`
	CriteriaMatchCount int                          `json:"criteria_match_count"`
	EligibleCount      int                          `json:"eligible_count"`
	ExistingCount      int                          `json:"existing_count"`
	BannedCount        int                          `json:"banned_count"`
	Sample             []couponApplicationRecipient `json:"sample"`
}

type couponApplicationDelivery struct {
	AccountID    uuid.UUID  `json:"account_id"`
	Email        string     `json:"email"`
	FullName     string     `json:"full_name"`
	RedemptionID *uuid.UUID `json:"redemption_id,omitempty"`
	Status       string     `json:"status"`
	Delivery     string     `json:"delivery,omitempty"`
	Error        string     `json:"error,omitempty"`
}

type couponApplicationResult struct {
	Coupon             coupon                      `json:"coupon"`
	MatchedCount       int                         `json:"matched_count"`
	DirectMatchCount   int                         `json:"direct_match_count"`
	CriteriaMatchCount int                         `json:"criteria_match_count"`
	AppliedCount       int                         `json:"applied_count"`
	ExistingCount      int                         `json:"existing_count"`
	BannedCount        int                         `json:"banned_count"`
	DeliveredCount     int                         `json:"delivered_count"`
	Note               string                      `json:"note,omitempty"`
	Applications       []couponApplicationDelivery `json:"applications"`
}

type apiKeySummary struct {
	ID              uuid.UUID  `json:"id"`
	Name            string     `json:"name"`
	KeyPrefix       string     `json:"key_prefix"`
	Status          string     `json:"status"`
	RevealAvailable bool       `json:"reveal_available"`
	BillingPlan     string     `json:"billing_plan"`
	BillingLabel    string     `json:"billing_label"`
	PriceKES        int        `json:"price_kes"`
	WeeklyPriceKES  int        `json:"weekly_price_kes"`
	ExpiresAt       *time.Time `json:"expires_at,omitempty"`
	CreatedAt       time.Time  `json:"created_at"`
}

type apiKeyBillingPlanSummary struct {
	Code     string `json:"code"`
	Label    string `json:"label"`
	PriceKES int    `json:"price_kes"`
}

type paymentSummary struct {
	ID                uuid.UUID       `json:"id"`
	Provider          string          `json:"provider"`
	Purpose           string          `json:"purpose"`
	Status            string          `json:"status"`
	AmountKES         int             `json:"amount_kes"`
	PhoneNumber       string          `json:"phone_number"`
	CheckoutRequestID *string         `json:"checkout_request_id,omitempty"`
	ReceiptNumber     *string         `json:"receipt_number,omitempty"`
	RawRequest        json.RawMessage `json:"raw_request,omitempty"`
	RawCallback       json.RawMessage `json:"raw_callback,omitempty"`
	CreatedAt         time.Time       `json:"created_at"`
	UpdatedAt         time.Time       `json:"updated_at"`
}

type walletSummary struct {
	BalanceKES float64 `json:"balance_kes"`
}

type walletTransactionSummary struct {
	ID              uuid.UUID  `json:"id"`
	PaymentID       *uuid.UUID `json:"payment_id,omitempty"`
	Type            string     `json:"type"`
	AmountKES       float64    `json:"amount_kes"`
	BalanceAfterKES float64    `json:"balance_after_kes"`
	CreatedAt       time.Time  `json:"created_at"`
}

type messageSummary struct {
	ID                uuid.UUID  `json:"id"`
	AppID             *uuid.UUID `json:"app_id,omitempty"`
	APIKeyID          *uuid.UUID `json:"api_key_id,omitempty"`
	Direction         string     `json:"direction"`
	ToNumber          *string    `json:"to_number,omitempty"`
	FromNumber        *string    `json:"from_number,omitempty"`
	FromDevice        *string    `json:"from_device,omitempty"`
	CorrelationID     *string    `json:"correlation_id,omitempty"`
	Message           string     `json:"message"`
	Status            string     `json:"status"`
	Source            string     `json:"source"`
	ErrorText         *string    `json:"error_text,omitempty"`
	ProviderReference *string    `json:"provider_reference,omitempty"`
	CreatedAt         time.Time  `json:"created_at"`
	UpdatedAt         time.Time  `json:"updated_at"`
}

type appOverview struct {
	App                 appRecord                  `json:"app"`
	Wallet              walletSummary              `json:"wallet"`
	Stats               map[string]int             `json:"stats"`
	StatusBreakdown     map[string]int             `json:"status_breakdown"`
	PinnedDevice        *deviceAdminSummary        `json:"pinned_device,omitempty"`
	RecentMessages      []messageSummary           `json:"recent_messages"`
	RecentPayments      []paymentSummary           `json:"recent_payments"`
	RecentWalletRefills []walletTransactionSummary `json:"recent_wallet_refills"`
	APIKeys             []apiKeySummary            `json:"api_keys"`
	APIKeyPlans         []apiKeyBillingPlanSummary `json:"api_key_plans"`
}

type dashboardOverview struct {
	Account             account                    `json:"account"`
	Totals              map[string]any             `json:"totals"`
	AppSummaries        []dashboardAppSummary      `json:"app_summaries"`
	RecentPayments      []paymentSummary           `json:"recent_payments"`
	RecentMessages      []messageSummary           `json:"recent_messages"`
	RecentWalletRefills []walletTransactionSummary `json:"recent_wallet_refills"`
	PendingInvitations  []invitation               `json:"pending_invitations"`
}

type onboardingAPIKey struct {
	ID           uuid.UUID  `json:"id"`
	Name         string     `json:"name"`
	KeyPrefix    string     `json:"key_prefix"`
	PlainKey     string     `json:"plain_key"`
	BillingPlan  string     `json:"billing_plan"`
	BillingLabel string     `json:"billing_label"`
	PriceKES     int        `json:"price_kes"`
	ExpiresAt    *time.Time `json:"expires_at,omitempty"`
	CreatedAt    time.Time  `json:"created_at"`
}

type onboardingBootstrapResponse struct {
	NeedsOnboarding       bool              `json:"needs_onboarding"`
	CompletedAt           *time.Time        `json:"completed_at,omitempty"`
	GrantedAt             *time.Time        `json:"granted_at,omitempty"`
	StarterApp            *appRecord        `json:"starter_app,omitempty"`
	Wallet                *walletSummary    `json:"wallet,omitempty"`
	APIKey                *onboardingAPIKey `json:"api_key,omitempty"`
	StarterCreditKES      float64           `json:"starter_credit_kes"`
	EstimatedSMSAllowance int               `json:"estimated_sms_allowance"`
	SuggestedRecipient    string            `json:"suggested_recipient"`
	SuggestedMessage      string            `json:"suggested_message"`
	TotalOutboundMessages int               `json:"total_outbound_messages"`
}

type dashboardAppSummary struct {
	AppID              uuid.UUID  `json:"app_id"`
	Name               string     `json:"name"`
	Role               string     `json:"role"`
	WalletBalanceKES   float64    `json:"wallet_balance_kes"`
	TotalMessages      int        `json:"total_messages"`
	QueuedMessages     int        `json:"queued_messages"`
	SuccessfulMessages int        `json:"successful_messages"`
	ActiveAPIKeys      int        `json:"active_api_keys"`
	LastActivityAt     *time.Time `json:"last_activity_at,omitempty"`
}

type adminOverview struct {
	Totals          map[string]int             `json:"totals"`
	Revenue         map[string]float64         `json:"revenue"`
	SMSUtilization  map[string]int             `json:"sms_utilization"`
	OperationalKPIs map[string]float64         `json:"operational_kpis"`
	IssueBreakdown  map[string]int             `json:"issue_breakdown"`
	TopClientRisks  []adminUserSummary         `json:"top_client_risks"`
	OpenIssues      []supportIssueSummary      `json:"open_issues"`
	RecentPayments  []paymentSummary           `json:"recent_payments"`
	RecentMessages  []messageSummary           `json:"recent_messages"`
	RecentRefills   []walletTransactionSummary `json:"recent_refills"`
	RecentDevices   []deviceAdminSummary       `json:"recent_devices"`
}

type adminUserSummary struct {
	ID                       uuid.UUID  `json:"id"`
	Email                    string     `json:"email"`
	FullName                 string     `json:"full_name"`
	IsAdmin                  bool       `json:"is_admin"`
	EmailVerified            bool       `json:"email_verified"`
	CreatedAt                time.Time  `json:"created_at"`
	AppCount                 int        `json:"app_count"`
	OwnedAppCount            int        `json:"owned_app_count"`
	OwnedAppSentMessageCount int        `json:"owned_app_sent_message_count"`
	TotalAPIKeys             int        `json:"total_api_keys"`
	ActiveAPIKeys            int        `json:"active_api_keys"`
	PaymentCount             int        `json:"payment_count"`
	SucceededPaymentCount    int        `json:"succeeded_payment_count"`
	TotalPaymentsKES         float64    `json:"total_payments_kes"`
	WalletRefillsKES         float64    `json:"wallet_refills_kes"`
	CouponRedemptions        int        `json:"coupon_redemptions"`
	MessageCount             int        `json:"message_count"`
	SentMessageCount         int        `json:"sent_message_count"`
	FailedMessageCount       int        `json:"failed_message_count"`
	OpenIssueCount           int        `json:"open_issue_count"`
	ResolvedIssueCount       int        `json:"resolved_issue_count"`
	MessageSuccessRate       float64    `json:"message_success_rate"`
	HealthScore              int        `json:"health_score"`
	HealthState              string     `json:"health_state"`
	LastMessageAt            *time.Time `json:"last_message_at,omitempty"`
	LastPaymentAt            *time.Time `json:"last_payment_at,omitempty"`
	LastCouponAt             *time.Time `json:"last_coupon_at,omitempty"`
	LastActivityAt           *time.Time `json:"last_activity_at,omitempty"`
}

type adminUserDetail struct {
	User           adminUserSummary           `json:"user"`
	Apps           []dashboardAppSummary      `json:"apps"`
	RecentPayments []paymentSummary           `json:"recent_payments"`
	RecentMessages []messageSummary           `json:"recent_messages"`
	RecentRefills  []walletTransactionSummary `json:"recent_refills"`
	APIKeys        []apiKeySummary            `json:"api_keys"`
	RecentCoupons  []couponRedemptionSummary  `json:"recent_coupons"`
	SupportIssues  []supportIssueSummary      `json:"support_issues"`
}

type adminAppRoutingSummary struct {
	AppID                   uuid.UUID  `json:"app_id"`
	AppName                 string     `json:"app_name"`
	OwnerEmail              string     `json:"owner_email"`
	OwnerName               string     `json:"owner_name"`
	PinnedDeviceID          *string    `json:"pinned_device_id,omitempty"`
	PinnedDevicePhoneNumber *string    `json:"pinned_device_phone_number,omitempty"`
	PinnedDeviceCarrier     *string    `json:"pinned_device_carrier,omitempty"`
	QueuedMessages          int        `json:"queued_messages"`
	SentMessages            int        `json:"sent_messages"`
	LastActivityAt          *time.Time `json:"last_activity_at,omitempty"`
}

type adminUserFilter struct {
	Search           string `json:"search"`
	Role             string `json:"role"`
	Verification     string `json:"verification"`
	HasApps          string `json:"has_apps"`
	CouponState      string `json:"coupon_state"`
	ActiveWithinDays int    `json:"active_within_days"`
}

type adminEmailComposer struct {
	Template string            `json:"template"`
	Subject  string            `json:"subject"`
	Body     string            `json:"body"`
	Data     map[string]string `json:"data"`
}

type adminUserEmailRequest struct {
	Message adminEmailComposer `json:"message"`
}

type adminBroadcastEmailRequest struct {
	Filter  adminUserFilter    `json:"filter"`
	Message adminEmailComposer `json:"message"`
}

type adminEmailDeliverySummary struct {
	Email    string `json:"email"`
	Delivery string `json:"delivery,omitempty"`
	Error    string `json:"error,omitempty"`
}

type adminEmailDispatchSummary struct {
	MatchedCount   int                         `json:"matched_count"`
	AttemptedCount int                         `json:"attempted_count"`
	DeliveredCount int                         `json:"delivered_count"`
	Deliveries     []adminEmailDeliverySummary `json:"deliveries"`
}

type messageEventSummary struct {
	ID        uuid.UUID       `json:"id"`
	MessageID uuid.UUID       `json:"message_id"`
	AppID     *uuid.UUID      `json:"app_id,omitempty"`
	Event     string          `json:"event"`
	Status    string          `json:"status"`
	Detail    json.RawMessage `json:"detail,omitempty"`
	CreatedAt time.Time       `json:"created_at"`
}

type messageTraceSummary struct {
	Message       messageSummary        `json:"message"`
	Events        []messageEventSummary `json:"events"`
	SupportIssues []supportIssueSummary `json:"support_issues,omitempty"`
}

type supportIssueSummary struct {
	ID              uuid.UUID  `json:"id"`
	AccountID       *uuid.UUID `json:"account_id,omitempty"`
	AppID           *uuid.UUID `json:"app_id,omitempty"`
	MessageID       *uuid.UUID `json:"message_id,omitempty"`
	AccountEmail    *string    `json:"account_email,omitempty"`
	AppName         *string    `json:"app_name,omitempty"`
	Category        string     `json:"category"`
	Priority        string     `json:"priority"`
	Status          string     `json:"status"`
	AssignedTeam    string     `json:"assigned_team"`
	Summary         string     `json:"summary"`
	Description     string     `json:"description"`
	RootCause       *string    `json:"root_cause,omitempty"`
	ResolutionNotes *string    `json:"resolution_notes,omitempty"`
	CreatedBy       uuid.UUID  `json:"created_by"`
	CreatedByEmail  *string    `json:"created_by_email,omitempty"`
	UpdatedBy       *uuid.UUID `json:"updated_by,omitempty"`
	UpdatedByEmail  *string    `json:"updated_by_email,omitempty"`
	CreatedAt       time.Time  `json:"created_at"`
	UpdatedAt       time.Time  `json:"updated_at"`
	ResolvedAt      *time.Time `json:"resolved_at,omitempty"`
}

type supportIssueFilter struct {
	Status   string `json:"status"`
	Category string `json:"category"`
	Priority string `json:"priority"`
	Search   string `json:"search"`
}

type supportIssueCreateRequest struct {
	AccountID    *uuid.UUID `json:"account_id"`
	AppID        *uuid.UUID `json:"app_id"`
	MessageID    *uuid.UUID `json:"message_id"`
	Category     string     `json:"category"`
	Priority     string     `json:"priority"`
	Status       string     `json:"status"`
	AssignedTeam string     `json:"assigned_team"`
	Summary      string     `json:"summary"`
	Description  string     `json:"description"`
}

type supportIssueUpdateRequest struct {
	Category        string  `json:"category"`
	Priority        string  `json:"priority"`
	Status          string  `json:"status"`
	AssignedTeam    string  `json:"assigned_team"`
	Summary         string  `json:"summary"`
	Description     string  `json:"description"`
	RootCause       *string `json:"root_cause"`
	ResolutionNotes *string `json:"resolution_notes"`
}

type deviceAdminSummary struct {
	ID                    string          `json:"id"`
	PhoneNumber           *string         `json:"phone_number,omitempty"`
	ReportedPhoneNumber   *string         `json:"reported_phone_number,omitempty"`
	ConfiguredPhoneNumber *string         `json:"configured_phone_number,omitempty"`
	Carrier               *string         `json:"carrier,omitempty"`
	Status                string          `json:"status"`
	Signal                int             `json:"signal"`
	LastSeen              *time.Time      `json:"last_seen,omitempty"`
	Metadata              json.RawMessage `json:"metadata,omitempty"`
}

type appTopics struct {
	RESTSend       string `json:"rest_send"`
	RESTMessages   string `json:"rest_messages"`
	MQTTPublish    string `json:"mqtt_publish"`
	MQTTEvents     string `json:"mqtt_events"`
	DeviceCommands string `json:"device_commands"`
}

type registerRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
	FullName string `json:"full_name"`
}

type verifyRegistrationRequest struct {
	Email string `json:"email"`
	OTP   string `json:"otp"`
}

type loginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

type forgotPasswordRequest struct {
	Email string `json:"email"`
}

type resetPasswordRequest struct {
	Token    string `json:"token"`
	Password string `json:"password"`
}

type changePasswordRequest struct {
	CurrentPassword string `json:"current_password"`
	NewPassword     string `json:"new_password"`
}

type createAppRequest struct {
	Name string `json:"name"`
}

type setAppPinnedDeviceRequest struct {
	DeviceID string `json:"device_id"`
}

type inviteRequest struct {
	Email string `json:"email"`
}

type createCouponRequest struct {
	Name            string `json:"name"`
	MaxActiveHours  int    `json:"max_active_hours"`
	APIKeyAllowance int    `json:"api_key_allowance"`
	SMSAllowance    int    `json:"sms_allowance"`
}

type redeemCouponRequest struct {
	Token string `json:"token"`
	Code  string `json:"code"`
}

type couponBanRequest struct {
	Email string `json:"email"`
}

type apiKeyCreateRequest struct {
	Name        string `json:"name"`
	BillingPlan string `json:"billing_plan"`
}

type apiKeyRevealRequest struct {
	Password string `json:"password"`
}

type apiKeyRenewRequest struct {
	BillingPlan string `json:"billing_plan"`
}

type adminDeviceCreateRequest struct {
	ID          string `json:"id"`
	PhoneNumber string `json:"phone_number"`
	Carrier     string `json:"carrier"`
}

type adminDeviceUpdateRequest struct {
	PhoneNumber string `json:"phone_number"`
	Carrier     string `json:"carrier"`
}

type balanceRefillRequest struct {
	PhoneNumber string `json:"phone_number"`
	AmountKES   int    `json:"amount_kes"`
}

type paystackRefillRequest struct {
	Email       string `json:"email"`
	PhoneNumber string `json:"phone_number"`
	AmountKES   int    `json:"amount_kes"`
}

type paystackVerifyRequest struct {
	Reference string `json:"reference"`
}

type sendSMSRequest struct {
	To            string `json:"to"`
	Message       string `json:"message"`
	CorrelationID string `json:"correlation_id"`
}

type mqttAppSendRequest struct {
	APIKey        string `json:"api_key"`
	To            string `json:"to"`
	Message       string `json:"message"`
	CorrelationID string `json:"correlation_id"`
}

type outboundDeviceCommand struct {
	NotificationID string    `json:"notification_id"`
	MessageID      uuid.UUID `json:"message_id"`
	AppID          uuid.UUID `json:"app_id"`
	DeviceID       string    `json:"device_id,omitempty"`
	Recipient      string    `json:"recipient"`
	To             string    `json:"to"`
	Message        string    `json:"message"`
	CorrelationID  string    `json:"correlation_id,omitempty"`
}

type inboundDevicePayload struct {
	AppID      *uuid.UUID `json:"app_id,omitempty"`
	From       string     `json:"from"`
	To         string     `json:"to"`
	Message    string     `json:"message"`
	ReceivedAt time.Time  `json:"received_at"`
}

type deviceStatusPayload struct {
	Status      string         `json:"status"`
	Signal      int            `json:"signal"`
	PhoneNumber string         `json:"phone_number"`
	Metadata    map[string]any `json:"metadata"`
}

type deviceResultPayload struct {
	MessageID         uuid.UUID `json:"message_id"`
	Status            string    `json:"status"`
	Error             string    `json:"error,omitempty"`
	ProviderReference string    `json:"provider_reference,omitempty"`
}

type legacyDeviceStatusPayload struct {
	NotificationID    string `json:"notification_id"`
	MessageID         string `json:"message_id"`
	DeviceID          string `json:"device_id"`
	Recipient         string `json:"recipient"`
	Success           bool   `json:"success"`
	Status            string `json:"status"`
	Provider          string `json:"provider"`
	Error             string `json:"error,omitempty"`
	ProviderReference string `json:"provider_reference,omitempty"`
}

type heartbeatRequest struct {
	DeviceID    string         `json:"device_id"`
	Status      string         `json:"status"`
	Signal      int            `json:"signal"`
	PhoneNumber string         `json:"phone_number"`
	Metadata    map[string]any `json:"metadata"`
}

type internalReceiveRequest struct {
	DeviceID   string     `json:"device_id"`
	AppID      *uuid.UUID `json:"app_id,omitempty"`
	From       string     `json:"from"`
	To         string     `json:"to"`
	Message    string     `json:"message"`
	ReceivedAt *time.Time `json:"received_at,omitempty"`
}

type mpesaTokenResponse struct {
	AccessToken string `json:"access_token"`
	ExpiresIn   string `json:"expires_in"`
}

type mpesaSTKRequest struct {
	BusinessShortCode string `json:"BusinessShortCode"`
	Password          string `json:"Password"`
	Timestamp         string `json:"Timestamp"`
	TransactionType   string `json:"TransactionType"`
	Amount            int    `json:"Amount"`
	PartyA            string `json:"PartyA"`
	PartyB            string `json:"PartyB"`
	PhoneNumber       string `json:"PhoneNumber"`
	CallBackURL       string `json:"CallBackURL"`
	AccountReference  string `json:"AccountReference"`
	TransactionDesc   string `json:"TransactionDesc"`
}

type mpesaSTKResponse struct {
	MerchantRequestID string `json:"MerchantRequestID"`
	CheckoutRequestID string `json:"CheckoutRequestID"`
	ResponseCode      string `json:"ResponseCode"`
	ResponseDesc      string `json:"ResponseDescription"`
	CustomerMessage   string `json:"CustomerMessage"`
}

type mpesaCallbackEnvelope struct {
	Body struct {
		STKCallback struct {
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
		} `json:"stkCallback"`
	} `json:"Body"`
}

type mpesaCallbackValues struct {
	Amount          int
	MpesaReceipt    string
	PhoneNumber     string
	TransactionDate string
}

type paystackInitializeRequest struct {
	Email       string         `json:"email"`
	Amount      int            `json:"amount"`
	Currency    string         `json:"currency"`
	Reference   string         `json:"reference"`
	CallbackURL string         `json:"callback_url,omitempty"`
	Channels    []string       `json:"channels,omitempty"`
	Metadata    map[string]any `json:"metadata,omitempty"`
}

type paystackInitializeResponse struct {
	Status  bool   `json:"status"`
	Message string `json:"message"`
	Data    struct {
		AuthorizationURL string `json:"authorization_url"`
		AccessCode       string `json:"access_code"`
		Reference        string `json:"reference"`
	} `json:"data"`
}

type paystackVerifyResponse struct {
	Status  bool   `json:"status"`
	Message string `json:"message"`
	Data    struct {
		Status          string         `json:"status"`
		Reference       string         `json:"reference"`
		Amount          int            `json:"amount"`
		Currency        string         `json:"currency"`
		GatewayResponse string         `json:"gateway_response"`
		PaidAt          *time.Time     `json:"paid_at"`
		Metadata        map[string]any `json:"metadata"`
	} `json:"data"`
}

type paystackWebhookEnvelope struct {
	Event string `json:"event"`
	Data  struct {
		Status          string         `json:"status"`
		Reference       string         `json:"reference"`
		Amount          int            `json:"amount"`
		Currency        string         `json:"currency"`
		GatewayResponse string         `json:"gateway_response"`
		PaidAt          *time.Time     `json:"paid_at"`
		Metadata        map[string]any `json:"metadata"`
	} `json:"data"`
}

type paymentRecord struct {
	ID                uuid.UUID
	AppID             uuid.UUID
	APIKeyID          *uuid.UUID
	InitiatedBy       uuid.UUID
	Provider          string
	Purpose           string
	Status            string
	AmountKES         int
	PhoneNumber       string
	CheckoutRequestID *string
	MerchantRequestID *string
	ReceiptNumber     *string
	RawRequest        json.RawMessage
	RawCallback       json.RawMessage
	CreatedAt         time.Time
	UpdatedAt         time.Time
}
