package main

import (
	"regexp"
	"testing"
	"time"
)

func TestGenerateCouponCodeFormat(t *testing.T) {
	t.Parallel()

	code, err := generateCouponCode()
	if err != nil {
		t.Fatalf("generateCouponCode returned error: %v", err)
	}

	if matched := regexp.MustCompile(`^CPN-[A-Z0-9]{4}-[A-Z0-9]{4}-[A-Z0-9]{4}$`).MatchString(code); !matched {
		t.Fatalf("unexpected coupon code format: %q", code)
	}
}

func TestDeriveCouponRedemptionStatus(t *testing.T) {
	t.Parallel()

	future := time.Now().UTC().Add(2 * time.Hour)
	past := time.Now().UTC().Add(-2 * time.Hour)

	tests := []struct {
		name             string
		couponActive     bool
		banned           bool
		activatedUntil   time.Time
		remainingAPIKeys int
		remainingSMS     int
		want             string
	}{
		{
			name:             "active",
			couponActive:     true,
			activatedUntil:   future,
			remainingAPIKeys: 1,
			remainingSMS:     10,
			want:             "active",
		},
		{
			name:           "banned",
			couponActive:   true,
			banned:         true,
			activatedUntil: future,
			want:           "banned",
		},
		{
			name:           "deactivated",
			couponActive:   false,
			activatedUntil: future,
			want:           "deactivated",
		},
		{
			name:           "expired",
			couponActive:   true,
			activatedUntil: past,
			want:           "expired",
		},
		{
			name:           "exhausted",
			couponActive:   true,
			activatedUntil: future,
			want:           "exhausted",
		},
	}

	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got := deriveCouponRedemptionStatus(tt.couponActive, tt.banned, tt.activatedUntil, tt.remainingAPIKeys, tt.remainingSMS)
			if got != tt.want {
				t.Fatalf("status mismatch: got %q want %q", got, tt.want)
			}
		})
	}
}

func TestMatchCouponAudienceCriterion(t *testing.T) {
	t.Parallel()

	now := time.Now().UTC()
	user := adminUserSummary{
		Email:              "mary@example.com",
		FullName:           "Mary Client",
		EmailVerified:      true,
		AppCount:           3,
		MessageSuccessRate: 92.5,
		HealthState:        "watch",
		LastActivityAt:     cloneTime(now.Add(-24 * time.Hour)),
		CreatedAt:          now.Add(-14 * 24 * time.Hour),
	}

	tests := []struct {
		name      string
		criterion couponAudienceCriterion
		want      bool
	}{
		{
			name: "text contains",
			criterion: couponAudienceCriterion{
				Field:    "email",
				Operator: "contains",
				Value:    "@example.com",
			},
			want: true,
		},
		{
			name: "number greater than",
			criterion: couponAudienceCriterion{
				Field:    "app_count",
				Operator: "gt",
				Value:    "2",
			},
			want: true,
		},
		{
			name: "enum equals",
			criterion: couponAudienceCriterion{
				Field:    "health_state",
				Operator: "equals",
				Value:    "watch",
			},
			want: true,
		},
		{
			name: "datetime within days",
			criterion: couponAudienceCriterion{
				Field:    "last_activity_at",
				Operator: "within_days",
				Value:    "2",
			},
			want: true,
		},
		{
			name: "boolean false",
			criterion: couponAudienceCriterion{
				Field:    "email_verified",
				Operator: "is_false",
			},
			want: false,
		},
	}

	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := matchCouponAudienceCriterion(user, tt.criterion)
			if err != nil {
				t.Fatalf("matchCouponAudienceCriterion returned error: %v", err)
			}
			if got != tt.want {
				t.Fatalf("match mismatch: got %v want %v", got, tt.want)
			}
		})
	}
}
