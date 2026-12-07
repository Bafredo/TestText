package main

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

var couponAudienceFieldCatalog = []couponAudienceField{
	{
		Key:         "email",
		Label:       "Email",
		Category:    "Identity",
		ValueType:   "text",
		Operators:   []string{"contains", "not_contains", "equals", "not_equals", "starts_with", "ends_with", "is_empty", "is_not_empty"},
		Description: "Primary account email address.",
	},
	{
		Key:         "full_name",
		Label:       "Full name",
		Category:    "Identity",
		ValueType:   "text",
		Operators:   []string{"contains", "not_contains", "equals", "not_equals", "starts_with", "ends_with", "is_empty", "is_not_empty"},
		Description: "Account profile name.",
	},
	{
		Key:         "is_admin",
		Label:       "Admin account",
		Category:    "Identity",
		ValueType:   "boolean",
		Operators:   []string{"is_true", "is_false"},
		Description: "Whether the account is part of the admin team.",
	},
	{
		Key:         "email_verified",
		Label:       "Email verified",
		Category:    "Identity",
		ValueType:   "boolean",
		Operators:   []string{"is_true", "is_false"},
		Description: "Whether the account has verified email access.",
	},
	{
		Key:         "created_at",
		Label:       "Joined at",
		Category:    "Identity",
		ValueType:   "datetime",
		Operators:   []string{"before", "after", "between", "within_days", "is_empty", "is_not_empty"},
		Description: "Account creation timestamp.",
	},
	{
		Key:         "app_count",
		Label:       "Workspace memberships",
		Category:    "Apps",
		ValueType:   "number",
		Operators:   []string{"eq", "neq", "gt", "gte", "lt", "lte", "between", "is_zero", "is_not_zero"},
		Description: "How many apps the account belongs to.",
	},
	{
		Key:         "owned_app_count",
		Label:       "Owned apps",
		Category:    "Apps",
		ValueType:   "number",
		Operators:   []string{"eq", "neq", "gt", "gte", "lt", "lte", "between", "is_zero", "is_not_zero"},
		Description: "How many apps the account owns.",
	},
	{
		Key:         "owned_app_sent_message_count",
		Label:       "Owned app sent SMS",
		Category:    "Apps",
		ValueType:   "number",
		Operators:   []string{"eq", "neq", "gt", "gte", "lt", "lte", "between", "is_zero", "is_not_zero"},
		Description: "Successful sent SMS from apps this account owns.",
	},
	{
		Key:         "total_api_keys",
		Label:       "Total API keys",
		Category:    "API keys",
		ValueType:   "number",
		Operators:   []string{"eq", "neq", "gt", "gte", "lt", "lte", "between", "is_zero", "is_not_zero"},
		Description: "All API keys created by the account.",
	},
	{
		Key:         "active_api_keys",
		Label:       "Active API keys",
		Category:    "API keys",
		ValueType:   "number",
		Operators:   []string{"eq", "neq", "gt", "gte", "lt", "lte", "between", "is_zero", "is_not_zero"},
		Description: "Currently active API keys.",
	},
	{
		Key:         "payment_count",
		Label:       "Payments started",
		Category:    "Payments",
		ValueType:   "number",
		Operators:   []string{"eq", "neq", "gt", "gte", "lt", "lte", "between", "is_zero", "is_not_zero"},
		Description: "Total payment attempts initiated.",
	},
	{
		Key:         "succeeded_payment_count",
		Label:       "Payments succeeded",
		Category:    "Payments",
		ValueType:   "number",
		Operators:   []string{"eq", "neq", "gt", "gte", "lt", "lte", "between", "is_zero", "is_not_zero"},
		Description: "Successful payments completed.",
	},
	{
		Key:         "total_payments_kes",
		Label:       "Total payments (KES)",
		Category:    "Payments",
		ValueType:   "number",
		Operators:   []string{"eq", "neq", "gt", "gte", "lt", "lte", "between", "is_zero", "is_not_zero"},
		Description: "All payment value initiated by the account.",
	},
	{
		Key:         "wallet_refills_kes",
		Label:       "Wallet refills (KES)",
		Category:    "Payments",
		ValueType:   "number",
		Operators:   []string{"eq", "neq", "gt", "gte", "lt", "lte", "between", "is_zero", "is_not_zero"},
		Description: "Successful wallet top-ups completed by the account.",
	},
	{
		Key:         "coupon_redemptions",
		Label:       "Coupon redemptions",
		Category:    "Coupons",
		ValueType:   "number",
		Operators:   []string{"eq", "neq", "gt", "gte", "lt", "lte", "between", "is_zero", "is_not_zero"},
		Description: "Coupons already redeemed or applied to the account.",
	},
	{
		Key:         "message_count",
		Label:       "Messages total",
		Category:    "Messaging",
		ValueType:   "number",
		Operators:   []string{"eq", "neq", "gt", "gte", "lt", "lte", "between", "is_zero", "is_not_zero"},
		Description: "Total messages sent with the account's API keys.",
	},
	{
		Key:         "sent_message_count",
		Label:       "Messages sent",
		Category:    "Messaging",
		ValueType:   "number",
		Operators:   []string{"eq", "neq", "gt", "gte", "lt", "lte", "between", "is_zero", "is_not_zero"},
		Description: "Messages delivered to sent status.",
	},
	{
		Key:         "failed_message_count",
		Label:       "Messages failed",
		Category:    "Messaging",
		ValueType:   "number",
		Operators:   []string{"eq", "neq", "gt", "gte", "lt", "lte", "between", "is_zero", "is_not_zero"},
		Description: "Messages that ended in failed status.",
	},
	{
		Key:         "message_success_rate",
		Label:       "Message success rate",
		Category:    "Messaging",
		ValueType:   "number",
		Operators:   []string{"eq", "neq", "gt", "gte", "lt", "lte", "between", "is_zero", "is_not_zero"},
		Description: "Delivery success rate percentage for the account.",
	},
	{
		Key:         "open_issue_count",
		Label:       "Open support issues",
		Category:    "Support",
		ValueType:   "number",
		Operators:   []string{"eq", "neq", "gt", "gte", "lt", "lte", "between", "is_zero", "is_not_zero"},
		Description: "Currently unresolved support issues.",
	},
	{
		Key:         "resolved_issue_count",
		Label:       "Resolved support issues",
		Category:    "Support",
		ValueType:   "number",
		Operators:   []string{"eq", "neq", "gt", "gte", "lt", "lte", "between", "is_zero", "is_not_zero"},
		Description: "Support issues resolved for the account.",
	},
	{
		Key:       "health_state",
		Label:     "Health state",
		Category:  "Health",
		ValueType: "enum",
		Operators: []string{"equals", "not_equals"},
		Options: []couponAudienceFieldOption{
			{Value: "healthy", Label: "Healthy"},
			{Value: "watch", Label: "Watch"},
			{Value: "risk", Label: "Risk"},
		},
		Description: "Operational health bucket from admin scoring.",
	},
	{
		Key:         "health_score",
		Label:       "Health score",
		Category:    "Health",
		ValueType:   "number",
		Operators:   []string{"eq", "neq", "gt", "gte", "lt", "lte", "between", "is_zero", "is_not_zero"},
		Description: "Operational health score calculated for the account.",
	},
	{
		Key:         "last_message_at",
		Label:       "Last message activity",
		Category:    "Activity",
		ValueType:   "datetime",
		Operators:   []string{"before", "after", "between", "within_days", "is_empty", "is_not_empty"},
		Description: "Latest message activity timestamp.",
	},
	{
		Key:         "last_payment_at",
		Label:       "Last payment activity",
		Category:    "Activity",
		ValueType:   "datetime",
		Operators:   []string{"before", "after", "between", "within_days", "is_empty", "is_not_empty"},
		Description: "Latest payment activity timestamp.",
	},
	{
		Key:         "last_coupon_at",
		Label:       "Last coupon activity",
		Category:    "Activity",
		ValueType:   "datetime",
		Operators:   []string{"before", "after", "between", "within_days", "is_empty", "is_not_empty"},
		Description: "Latest coupon redemption or application timestamp.",
	},
	{
		Key:         "last_activity_at",
		Label:       "Last platform activity",
		Category:    "Activity",
		ValueType:   "datetime",
		Operators:   []string{"before", "after", "between", "within_days", "is_empty", "is_not_empty"},
		Description: "Latest tracked activity across the account.",
	},
}

type couponAudienceSelection struct {
	MatchedCount       int
	DirectMatchCount   int
	CriteriaMatchCount int
	MatchedUsers       []adminUserSummary
}

func couponAudienceOptions() couponAudienceOptionsResponse {
	return couponAudienceOptionsResponse{
		Fields: couponAudienceFieldCatalog,
		MatchModes: []couponAudienceFieldOption{
			{Value: "all", Label: "Match all rules"},
			{Value: "any", Label: "Match any rule"},
		},
	}
}

func couponAudienceFieldDefinition(key string) (couponAudienceField, bool) {
	for _, field := range couponAudienceFieldCatalog {
		if field.Key == key {
			return field, true
		}
	}
	return couponAudienceField{}, false
}

func normalizeCouponApplicationTargets(matchMode string, rawAccountIDs, rawEmails []string, rawCriteria []couponAudienceCriterion) (string, []uuid.UUID, []string, []couponAudienceCriterion, error) {
	matchMode = strings.TrimSpace(strings.ToLower(matchMode))
	if matchMode == "" {
		matchMode = "all"
	}
	if matchMode != "all" && matchMode != "any" {
		return "", nil, nil, nil, fmt.Errorf("unsupported match_mode %q", matchMode)
	}

	accountIDs := make([]uuid.UUID, 0, len(rawAccountIDs))
	seenAccountIDs := make(map[uuid.UUID]struct{}, len(rawAccountIDs))
	for _, raw := range rawAccountIDs {
		raw = strings.TrimSpace(raw)
		if raw == "" {
			continue
		}
		accountID, err := uuid.Parse(raw)
		if err != nil {
			return "", nil, nil, nil, fmt.Errorf("invalid account id %q", raw)
		}
		if _, ok := seenAccountIDs[accountID]; ok {
			continue
		}
		seenAccountIDs[accountID] = struct{}{}
		accountIDs = append(accountIDs, accountID)
	}

	emails := make([]string, 0, len(rawEmails))
	seenEmails := make(map[string]struct{}, len(rawEmails))
	for _, raw := range rawEmails {
		email := strings.TrimSpace(strings.ToLower(raw))
		if email == "" {
			continue
		}
		if _, ok := seenEmails[email]; ok {
			continue
		}
		seenEmails[email] = struct{}{}
		emails = append(emails, email)
	}

	criteria := make([]couponAudienceCriterion, 0, len(rawCriteria))
	for _, criterion := range rawCriteria {
		criterion.Field = strings.TrimSpace(criterion.Field)
		criterion.Operator = strings.TrimSpace(strings.ToLower(criterion.Operator))
		criterion.Value = strings.TrimSpace(criterion.Value)
		criterion.SecondaryValue = strings.TrimSpace(criterion.SecondaryValue)
		if criterion.Field == "" || criterion.Operator == "" {
			continue
		}
		for index := range criterion.Values {
			criterion.Values[index] = strings.TrimSpace(criterion.Values[index])
		}
		if err := validateCouponAudienceCriterion(criterion); err != nil {
			return "", nil, nil, nil, err
		}
		criteria = append(criteria, criterion)
	}

	return matchMode, accountIDs, emails, criteria, nil
}

func validateCouponAudienceCriterion(criterion couponAudienceCriterion) error {
	field, ok := couponAudienceFieldDefinition(criterion.Field)
	if !ok {
		return fmt.Errorf("unsupported audience field %q", criterion.Field)
	}
	if !containsString(field.Operators, criterion.Operator) {
		return fmt.Errorf("operator %q is not supported for %s", criterion.Operator, field.Label)
	}

	switch criterion.Operator {
	case "is_true", "is_false", "is_zero", "is_not_zero", "is_empty", "is_not_empty":
		return nil
	case "between":
		if criterion.Value == "" || criterion.SecondaryValue == "" {
			return fmt.Errorf("%s requires both values", field.Label)
		}
	case "within_days":
		if criterion.Value == "" {
			return fmt.Errorf("%s requires a day count", field.Label)
		}
	default:
		if criterion.Value == "" && len(criterion.Values) == 0 {
			return fmt.Errorf("%s requires a comparison value", field.Label)
		}
	}

	switch field.ValueType {
	case "number":
		switch criterion.Operator {
		case "between":
			if _, err := parseCouponAudienceNumber(criterion.Value); err != nil {
				return fmt.Errorf("%s requires a numeric first value", field.Label)
			}
			if _, err := parseCouponAudienceNumber(criterion.SecondaryValue); err != nil {
				return fmt.Errorf("%s requires a numeric second value", field.Label)
			}
		default:
			if criterion.Operator != "is_zero" && criterion.Operator != "is_not_zero" {
				if _, err := parseCouponAudienceNumber(criterion.Value); err != nil {
					return fmt.Errorf("%s requires a numeric value", field.Label)
				}
			}
		}
	case "datetime":
		switch criterion.Operator {
		case "between":
			if _, err := parseCouponAudienceTime(criterion.Value); err != nil {
				return fmt.Errorf("%s requires a valid first timestamp", field.Label)
			}
			if _, err := parseCouponAudienceTime(criterion.SecondaryValue); err != nil {
				return fmt.Errorf("%s requires a valid second timestamp", field.Label)
			}
		case "within_days":
			days, err := strconv.Atoi(criterion.Value)
			if err != nil || days < 0 {
				return fmt.Errorf("%s requires a non-negative day count", field.Label)
			}
		case "is_empty", "is_not_empty":
			return nil
		default:
			if _, err := parseCouponAudienceTime(criterion.Value); err != nil {
				return fmt.Errorf("%s requires a valid timestamp", field.Label)
			}
		}
	case "enum":
		if len(field.Options) == 0 {
			return nil
		}
		if !couponFieldOptionExists(field.Options, criterion.Value) {
			return fmt.Errorf("%q is not a valid option for %s", criterion.Value, field.Label)
		}
	}

	return nil
}

func containsString(items []string, target string) bool {
	for _, item := range items {
		if item == target {
			return true
		}
	}
	return false
}

func couponFieldOptionExists(options []couponAudienceFieldOption, value string) bool {
	for _, option := range options {
		if option.Value == value {
			return true
		}
	}
	return false
}

func parseCouponAudienceNumber(raw string) (float64, error) {
	return strconv.ParseFloat(strings.TrimSpace(raw), 64)
}

func parseCouponAudienceTime(raw string) (time.Time, error) {
	raw = strings.TrimSpace(raw)
	layouts := []string{
		time.RFC3339,
		"2006-01-02T15:04",
		"2006-01-02",
	}
	var lastErr error
	for _, layout := range layouts {
		value, err := time.Parse(layout, raw)
		if err == nil {
			if layout != time.RFC3339 {
				return value.UTC(), nil
			}
			return value.UTC(), nil
		}
		lastErr = err
	}
	if lastErr == nil {
		lastErr = fmt.Errorf("invalid timestamp")
	}
	return time.Time{}, lastErr
}

func filterCouponAudienceUsers(users []adminUserSummary, accountIDs []uuid.UUID, emails []string, matchMode string, criteria []couponAudienceCriterion) (couponAudienceSelection, error) {
	byID := make(map[uuid.UUID]adminUserSummary, len(users))
	byEmail := make(map[string]adminUserSummary, len(users))
	for _, user := range users {
		byID[user.ID] = user
		byEmail[strings.TrimSpace(strings.ToLower(user.Email))] = user
	}

	directMatches := make(map[uuid.UUID]struct{})
	for _, accountID := range accountIDs {
		if user, ok := byID[accountID]; ok {
			directMatches[user.ID] = struct{}{}
		}
	}
	for _, email := range emails {
		if user, ok := byEmail[email]; ok {
			directMatches[user.ID] = struct{}{}
		}
	}

	criteriaMatches := make(map[uuid.UUID]struct{})
	if len(criteria) > 0 {
		for _, user := range users {
			matched, err := matchesCouponAudienceCriteria(user, matchMode, criteria)
			if err != nil {
				return couponAudienceSelection{}, err
			}
			if matched {
				criteriaMatches[user.ID] = struct{}{}
			}
		}
	}

	matchedUsers := make([]adminUserSummary, 0)
	for _, user := range users {
		_, direct := directMatches[user.ID]
		_, criteriaMatched := criteriaMatches[user.ID]
		if direct || criteriaMatched {
			matchedUsers = append(matchedUsers, user)
		}
	}

	return couponAudienceSelection{
		MatchedCount:       len(matchedUsers),
		DirectMatchCount:   len(directMatches),
		CriteriaMatchCount: len(criteriaMatches),
		MatchedUsers:       matchedUsers,
	}, nil
}

func matchesCouponAudienceCriteria(user adminUserSummary, matchMode string, criteria []couponAudienceCriterion) (bool, error) {
	if len(criteria) == 0 {
		return false, nil
	}

	results := make([]bool, 0, len(criteria))
	for _, criterion := range criteria {
		matched, err := matchCouponAudienceCriterion(user, criterion)
		if err != nil {
			return false, err
		}
		results = append(results, matched)
	}

	if matchMode == "any" {
		for _, matched := range results {
			if matched {
				return true, nil
			}
		}
		return false, nil
	}

	for _, matched := range results {
		if !matched {
			return false, nil
		}
	}
	return true, nil
}

func matchCouponAudienceCriterion(user adminUserSummary, criterion couponAudienceCriterion) (bool, error) {
	field, ok := couponAudienceFieldDefinition(criterion.Field)
	if !ok {
		return false, fmt.Errorf("unsupported audience field %q", criterion.Field)
	}

	switch field.ValueType {
	case "text", "enum":
		value := couponAudienceTextFieldValue(user, criterion.Field)
		return matchCouponAudienceText(value, criterion), nil
	case "boolean":
		value, err := couponAudienceBooleanFieldValue(user, criterion.Field)
		if err != nil {
			return false, err
		}
		return matchCouponAudienceBoolean(value, criterion.Operator), nil
	case "number":
		value, err := couponAudienceNumberFieldValue(user, criterion.Field)
		if err != nil {
			return false, err
		}
		return matchCouponAudienceNumber(value, criterion)
	case "datetime":
		value, err := couponAudienceTimeFieldValue(user, criterion.Field)
		if err != nil {
			return false, err
		}
		return matchCouponAudienceTime(value, criterion)
	default:
		return false, fmt.Errorf("unsupported audience field type %q", field.ValueType)
	}
}

func couponAudienceTextFieldValue(user adminUserSummary, field string) string {
	switch field {
	case "email":
		return user.Email
	case "full_name":
		return user.FullName
	case "health_state":
		return user.HealthState
	default:
		return ""
	}
}

func couponAudienceBooleanFieldValue(user adminUserSummary, field string) (bool, error) {
	switch field {
	case "is_admin":
		return user.IsAdmin, nil
	case "email_verified":
		return user.EmailVerified, nil
	default:
		return false, fmt.Errorf("unsupported boolean field %q", field)
	}
}

func couponAudienceNumberFieldValue(user adminUserSummary, field string) (float64, error) {
	switch field {
	case "app_count":
		return float64(user.AppCount), nil
	case "owned_app_count":
		return float64(user.OwnedAppCount), nil
	case "owned_app_sent_message_count":
		return float64(user.OwnedAppSentMessageCount), nil
	case "total_api_keys":
		return float64(user.TotalAPIKeys), nil
	case "active_api_keys":
		return float64(user.ActiveAPIKeys), nil
	case "payment_count":
		return float64(user.PaymentCount), nil
	case "succeeded_payment_count":
		return float64(user.SucceededPaymentCount), nil
	case "total_payments_kes":
		return user.TotalPaymentsKES, nil
	case "wallet_refills_kes":
		return user.WalletRefillsKES, nil
	case "coupon_redemptions":
		return float64(user.CouponRedemptions), nil
	case "message_count":
		return float64(user.MessageCount), nil
	case "sent_message_count":
		return float64(user.SentMessageCount), nil
	case "failed_message_count":
		return float64(user.FailedMessageCount), nil
	case "message_success_rate":
		return user.MessageSuccessRate, nil
	case "open_issue_count":
		return float64(user.OpenIssueCount), nil
	case "resolved_issue_count":
		return float64(user.ResolvedIssueCount), nil
	case "health_score":
		return float64(user.HealthScore), nil
	default:
		return 0, fmt.Errorf("unsupported numeric field %q", field)
	}
}

func couponAudienceTimeFieldValue(user adminUserSummary, field string) (*time.Time, error) {
	switch field {
	case "created_at":
		return cloneTime(user.CreatedAt), nil
	case "last_message_at":
		return user.LastMessageAt, nil
	case "last_payment_at":
		return user.LastPaymentAt, nil
	case "last_coupon_at":
		return user.LastCouponAt, nil
	case "last_activity_at":
		return user.LastActivityAt, nil
	default:
		return nil, fmt.Errorf("unsupported datetime field %q", field)
	}
}

func matchCouponAudienceText(value string, criterion couponAudienceCriterion) bool {
	left := strings.TrimSpace(strings.ToLower(value))
	right := strings.TrimSpace(strings.ToLower(criterion.Value))
	switch criterion.Operator {
	case "contains":
		return strings.Contains(left, right)
	case "not_contains":
		return !strings.Contains(left, right)
	case "equals":
		return left == right
	case "not_equals":
		return left != right
	case "starts_with":
		return strings.HasPrefix(left, right)
	case "ends_with":
		return strings.HasSuffix(left, right)
	case "is_empty":
		return left == ""
	case "is_not_empty":
		return left != ""
	default:
		return false
	}
}

func matchCouponAudienceBoolean(value bool, operator string) bool {
	switch operator {
	case "is_true":
		return value
	case "is_false":
		return !value
	default:
		return false
	}
}

func matchCouponAudienceNumber(value float64, criterion couponAudienceCriterion) (bool, error) {
	switch criterion.Operator {
	case "is_zero":
		return value == 0, nil
	case "is_not_zero":
		return value != 0, nil
	}

	first, err := parseCouponAudienceNumber(criterion.Value)
	if err != nil {
		return false, err
	}

	switch criterion.Operator {
	case "eq":
		return value == first, nil
	case "neq":
		return value != first, nil
	case "gt":
		return value > first, nil
	case "gte":
		return value >= first, nil
	case "lt":
		return value < first, nil
	case "lte":
		return value <= first, nil
	case "between":
		second, err := parseCouponAudienceNumber(criterion.SecondaryValue)
		if err != nil {
			return false, err
		}
		if first > second {
			first, second = second, first
		}
		return value >= first && value <= second, nil
	default:
		return false, fmt.Errorf("unsupported numeric operator %q", criterion.Operator)
	}
}

func matchCouponAudienceTime(value *time.Time, criterion couponAudienceCriterion) (bool, error) {
	switch criterion.Operator {
	case "is_empty":
		return value == nil, nil
	case "is_not_empty":
		return value != nil, nil
	}
	if value == nil {
		return false, nil
	}

	switch criterion.Operator {
	case "within_days":
		days, err := strconv.Atoi(criterion.Value)
		if err != nil {
			return false, err
		}
		cutoff := time.Now().UTC().Add(-time.Duration(days) * 24 * time.Hour)
		return value.After(cutoff), nil
	}

	first, err := parseCouponAudienceTime(criterion.Value)
	if err != nil {
		return false, err
	}
	switch criterion.Operator {
	case "before":
		return value.Before(first), nil
	case "after":
		return value.After(first), nil
	case "between":
		second, err := parseCouponAudienceTime(criterion.SecondaryValue)
		if err != nil {
			return false, err
		}
		if first.After(second) {
			first, second = second, first
		}
		return (value.Equal(first) || value.After(first)) && (value.Equal(second) || value.Before(second)), nil
	default:
		return false, fmt.Errorf("unsupported datetime operator %q", criterion.Operator)
	}
}

func (a *application) loadCouponEligibilityMaps(ctx context.Context, couponID uuid.UUID, accountIDs []uuid.UUID) (map[uuid.UUID]struct{}, map[uuid.UUID]struct{}, error) {
	existing := make(map[uuid.UUID]struct{})
	banned := make(map[uuid.UUID]struct{})
	if len(accountIDs) == 0 {
		return existing, banned, nil
	}

	rows, err := a.db.Query(ctx, `
		SELECT account_id
		FROM coupon_redemptions
		WHERE coupon_id = $1
		  AND account_id = ANY($2)
	`, couponID, accountIDs)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var accountID uuid.UUID
		if err := rows.Scan(&accountID); err != nil {
			return nil, nil, err
		}
		existing[accountID] = struct{}{}
	}
	if err := rows.Err(); err != nil {
		return nil, nil, err
	}

	banRows, err := a.db.Query(ctx, `
		SELECT account_id
		FROM coupon_bans
		WHERE coupon_id = $1
		  AND account_id = ANY($2)
	`, couponID, accountIDs)
	if err != nil {
		return nil, nil, err
	}
	defer banRows.Close()
	for banRows.Next() {
		var accountID uuid.UUID
		if err := banRows.Scan(&accountID); err != nil {
			return nil, nil, err
		}
		banned[accountID] = struct{}{}
	}
	if err := banRows.Err(); err != nil {
		return nil, nil, err
	}

	return existing, banned, nil
}

func couponApplicationSample(users []adminUserSummary, limit int) []couponApplicationRecipient {
	if limit <= 0 {
		limit = 12
	}
	if limit > len(users) {
		limit = len(users)
	}
	sample := make([]couponApplicationRecipient, 0, limit)
	for _, user := range users[:limit] {
		sample = append(sample, couponApplicationRecipient{
			AccountID:      user.ID,
			Email:          user.Email,
			FullName:       user.FullName,
			HealthState:    user.HealthState,
			CreatedAt:      user.CreatedAt,
			LastActivityAt: user.LastActivityAt,
		})
	}
	return sample
}

func (a *application) prepareCouponApplicationAudience(ctx context.Context, couponID uuid.UUID, matchMode string, accountIDs []uuid.UUID, emails []string, criteria []couponAudienceCriterion) (coupon, couponAudienceSelection, map[uuid.UUID]struct{}, map[uuid.UUID]struct{}, error) {
	item, err := a.loadCouponByID(ctx, couponID)
	if err != nil {
		return coupon{}, couponAudienceSelection{}, nil, nil, err
	}

	users, err := a.listAdminUsers(ctx)
	if err != nil {
		return coupon{}, couponAudienceSelection{}, nil, nil, err
	}

	selection, err := filterCouponAudienceUsers(users, accountIDs, emails, matchMode, criteria)
	if err != nil {
		return coupon{}, couponAudienceSelection{}, nil, nil, err
	}

	matchedIDs := make([]uuid.UUID, 0, len(selection.MatchedUsers))
	for _, user := range selection.MatchedUsers {
		matchedIDs = append(matchedIDs, user.ID)
	}
	existing, banned, err := a.loadCouponEligibilityMaps(ctx, couponID, matchedIDs)
	if err != nil {
		return coupon{}, couponAudienceSelection{}, nil, nil, err
	}

	return item, selection, existing, banned, nil
}

func insertCouponRedemptionTx(ctx context.Context, tx pgx.Tx, item coupon, accountID uuid.UUID, accountEmail, accountFullName, applicationMethod string, appliedBy *uuid.UUID, applicationNote *string) (couponRedemptionSummary, error) {
	redeemedAt := time.Now().UTC()
	redemption := couponRedemptionSummary{
		ID:                uuid.New(),
		CouponID:          item.ID,
		CouponName:        item.Name,
		CouponCode:        item.Code,
		AccountID:         accountID,
		AccountEmail:      accountEmail,
		AccountFullName:   accountFullName,
		RedeemedAt:        redeemedAt,
		ActivatedUntil:    redeemedAt.Add(time.Duration(item.MaxActiveHours) * time.Hour),
		GrantedAPIKeys:    item.APIKeyAllowance,
		GrantedSMS:        item.SMSAllowance,
		ApplicationMethod: applicationMethod,
		AppliedBy:         appliedBy,
		ApplicationNote:   applicationNote,
	}

	if _, err := tx.Exec(ctx, `
		INSERT INTO coupon_redemptions (
			id, coupon_id, account_id, redeemed_at, activated_until,
			granted_api_keys, used_api_keys, granted_sms, used_sms, last_utilized_at,
			application_method, applied_by, application_note
		)
		VALUES ($1, $2, $3, $4, $5, $6, 0, $7, 0, NULL, $8, $9, $10)
	`, redemption.ID, redemption.CouponID, redemption.AccountID, redemption.RedeemedAt, redemption.ActivatedUntil, redemption.GrantedAPIKeys, redemption.GrantedSMS, redemption.ApplicationMethod, nullableUUID(appliedBy), nullableString(valueOrEmpty(applicationNote))); err != nil {
		return couponRedemptionSummary{}, err
	}

	hydrateCouponRedemption(&redemption, true)
	return redemption, nil
}
