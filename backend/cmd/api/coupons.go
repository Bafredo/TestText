package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

var (
	errCouponSMSQuotaExceeded = errors.New("coupon sms quota exhausted")
	errCouponAccessRevoked    = errors.New("coupon access revoked")
)

type couponGrant struct {
	RedemptionID    uuid.UUID
	CouponID        uuid.UUID
	CouponName      string
	CouponCode      string
	AccountID       uuid.UUID
	ActivatedUntil  time.Time
	GrantedAPIKeys  int
	UsedAPIKeys     int
	GrantedSMS      int
	UsedSMS         int
	CouponActive    bool
	AccountIsBanned bool
}

func generateCouponCode() (string, error) {
	buf := make([]byte, 6)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	raw := strings.ToUpper(hex.EncodeToString(buf))
	return fmt.Sprintf("CPN-%s-%s-%s", raw[:4], raw[4:8], raw[8:12]), nil
}

func couponShareURL(baseURL, token string) string {
	return strings.TrimRight(baseURL, "/") + "/coupon/" + strings.TrimSpace(token)
}

func normalizeCouponCode(code string) string {
	return strings.ToUpper(strings.TrimSpace(code))
}

func hydrateCoupon(item *coupon, baseURL string) {
	item.Code = normalizeCouponCode(item.Code)
	item.CouponURL = couponShareURL(baseURL, item.Token)
}

func deriveCouponRedemptionStatus(couponActive, banned bool, activatedUntil time.Time, remainingAPIKeys, remainingSMS int) string {
	now := time.Now().UTC()
	switch {
	case banned:
		return "banned"
	case !couponActive:
		return "deactivated"
	case !activatedUntil.After(now):
		return "expired"
	case remainingAPIKeys == 0 && remainingSMS == 0:
		return "exhausted"
	default:
		return "active"
	}
}

func hydrateCouponRedemption(item *couponRedemptionSummary, couponActive bool) {
	item.CouponCode = normalizeCouponCode(item.CouponCode)
	item.RemainingAPIKeys = maxInt(item.GrantedAPIKeys-item.UsedAPIKeys, 0)
	item.RemainingSMS = maxInt(item.GrantedSMS-item.UsedSMS, 0)
	item.Status = deriveCouponRedemptionStatus(couponActive, item.Banned, item.ActivatedUntil, item.RemainingAPIKeys, item.RemainingSMS)
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func (a *application) loadCouponByToken(ctx context.Context, token string) (coupon, error) {
	var item coupon
	err := a.db.QueryRow(ctx, `
		SELECT id, name, code, token, max_active_hours, api_key_allowance, sms_allowance, active, created_at, updated_at, deactivated_at
		FROM coupons
		WHERE token = $1
	`, strings.TrimSpace(token)).Scan(
		&item.ID,
		&item.Name,
		&item.Code,
		&item.Token,
		&item.MaxActiveHours,
		&item.APIKeyAllowance,
		&item.SMSAllowance,
		&item.Active,
		&item.CreatedAt,
		&item.UpdatedAt,
		&item.DeactivatedAt,
	)
	if err != nil {
		return coupon{}, err
	}
	hydrateCoupon(&item, a.cfg.FrontendBaseURL)
	return item, nil
}

func (a *application) loadCouponByID(ctx context.Context, couponID uuid.UUID) (coupon, error) {
	var item coupon
	err := a.db.QueryRow(ctx, `
		SELECT id, name, code, token, max_active_hours, api_key_allowance, sms_allowance, active, created_at, updated_at, deactivated_at
		FROM coupons
		WHERE id = $1
	`, couponID).Scan(
		&item.ID,
		&item.Name,
		&item.Code,
		&item.Token,
		&item.MaxActiveHours,
		&item.APIKeyAllowance,
		&item.SMSAllowance,
		&item.Active,
		&item.CreatedAt,
		&item.UpdatedAt,
		&item.DeactivatedAt,
	)
	if err != nil {
		return coupon{}, err
	}
	hydrateCoupon(&item, a.cfg.FrontendBaseURL)
	return item, nil
}

func (a *application) loadCouponForRedeemTx(ctx context.Context, tx pgx.Tx, token, code string) (coupon, error) {
	var item coupon
	var err error
	switch {
	case strings.TrimSpace(token) != "":
		err = tx.QueryRow(ctx, `
			SELECT id, name, code, token, max_active_hours, api_key_allowance, sms_allowance, active, created_at, updated_at, deactivated_at
			FROM coupons
			WHERE token = $1
		`, strings.TrimSpace(token)).Scan(
			&item.ID,
			&item.Name,
			&item.Code,
			&item.Token,
			&item.MaxActiveHours,
			&item.APIKeyAllowance,
			&item.SMSAllowance,
			&item.Active,
			&item.CreatedAt,
			&item.UpdatedAt,
			&item.DeactivatedAt,
		)
	case normalizeCouponCode(code) != "":
		err = tx.QueryRow(ctx, `
			SELECT id, name, code, token, max_active_hours, api_key_allowance, sms_allowance, active, created_at, updated_at, deactivated_at
			FROM coupons
			WHERE code = $1
		`, normalizeCouponCode(code)).Scan(
			&item.ID,
			&item.Name,
			&item.Code,
			&item.Token,
			&item.MaxActiveHours,
			&item.APIKeyAllowance,
			&item.SMSAllowance,
			&item.Active,
			&item.CreatedAt,
			&item.UpdatedAt,
			&item.DeactivatedAt,
		)
	default:
		return coupon{}, fmt.Errorf("coupon code or token is required")
	}
	if err != nil {
		return coupon{}, err
	}
	hydrateCoupon(&item, a.cfg.FrontendBaseURL)
	return item, nil
}

func (a *application) listCouponRedemptionsForAccount(ctx context.Context, accountID uuid.UUID) ([]couponRedemptionSummary, error) {
	rows, err := a.db.Query(ctx, `
		SELECT cr.id, cr.coupon_id, c.name, c.code, cr.account_id, ac.email, ac.full_name,
		       cr.redeemed_at, cr.activated_until, cr.granted_api_keys, cr.used_api_keys,
		       cr.granted_sms, cr.used_sms, cr.last_utilized_at, c.active,
		       EXISTS(
		           SELECT 1
		           FROM coupon_bans cb
		           WHERE cb.coupon_id = cr.coupon_id AND cb.account_id = cr.account_id
		       ),
		       COALESCE(cr.application_method, 'redeem'),
		       cr.applied_by,
		       aba.email,
		       cr.application_note
		FROM coupon_redemptions cr
		INNER JOIN coupons c ON c.id = cr.coupon_id
		INNER JOIN accounts ac ON ac.id = cr.account_id
		LEFT JOIN accounts aba ON aba.id = cr.applied_by
		WHERE cr.account_id = $1
		ORDER BY cr.redeemed_at DESC
	`, accountID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := make([]couponRedemptionSummary, 0)
	for rows.Next() {
		var item couponRedemptionSummary
		var couponActive bool
		if err := rows.Scan(
			&item.ID,
			&item.CouponID,
			&item.CouponName,
			&item.CouponCode,
			&item.AccountID,
			&item.AccountEmail,
			&item.AccountFullName,
			&item.RedeemedAt,
			&item.ActivatedUntil,
			&item.GrantedAPIKeys,
			&item.UsedAPIKeys,
			&item.GrantedSMS,
			&item.UsedSMS,
			&item.LastUtilizedAt,
			&couponActive,
			&item.Banned,
			&item.ApplicationMethod,
			&item.AppliedBy,
			&item.AppliedByEmail,
			&item.ApplicationNote,
		); err != nil {
			return nil, err
		}
		hydrateCouponRedemption(&item, couponActive)
		items = append(items, item)
	}
	return items, rows.Err()
}

func (a *application) listCouponsForAdmin(ctx context.Context) ([]adminCouponSummary, error) {
	rows, err := a.db.Query(ctx, `
		SELECT id, name, code, token, max_active_hours, api_key_allowance, sms_allowance, active, created_at, updated_at, deactivated_at
		FROM coupons
		ORDER BY created_at DESC
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := make([]adminCouponSummary, 0)
	indexByID := make(map[uuid.UUID]int)
	for rows.Next() {
		var item adminCouponSummary
		if err := rows.Scan(
			&item.Coupon.ID,
			&item.Coupon.Name,
			&item.Coupon.Code,
			&item.Coupon.Token,
			&item.Coupon.MaxActiveHours,
			&item.Coupon.APIKeyAllowance,
			&item.Coupon.SMSAllowance,
			&item.Coupon.Active,
			&item.Coupon.CreatedAt,
			&item.Coupon.UpdatedAt,
			&item.Coupon.DeactivatedAt,
		); err != nil {
			return nil, err
		}
		hydrateCoupon(&item.Coupon, a.cfg.FrontendBaseURL)
		item.Redeemers = make([]couponRedemptionSummary, 0)
		item.BannedUsers = make([]couponBanSummary, 0)
		indexByID[item.Coupon.ID] = len(items)
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(items) == 0 {
		return items, nil
	}

	redeemers, err := a.db.Query(ctx, `
		SELECT cr.id, cr.coupon_id, c.name, c.code, cr.account_id, ac.email, ac.full_name,
		       cr.redeemed_at, cr.activated_until, cr.granted_api_keys, cr.used_api_keys,
		       cr.granted_sms, cr.used_sms, cr.last_utilized_at, c.active,
		       EXISTS(
		           SELECT 1
		           FROM coupon_bans cb
		           WHERE cb.coupon_id = cr.coupon_id AND cb.account_id = cr.account_id
		       ),
		       COALESCE(cr.application_method, 'redeem'),
		       cr.applied_by,
		       aba.email,
		       cr.application_note
		FROM coupon_redemptions cr
		INNER JOIN coupons c ON c.id = cr.coupon_id
		INNER JOIN accounts ac ON ac.id = cr.account_id
		LEFT JOIN accounts aba ON aba.id = cr.applied_by
		ORDER BY cr.redeemed_at DESC
	`)
	if err != nil {
		return nil, err
	}
	defer redeemers.Close()
	for redeemers.Next() {
		var item couponRedemptionSummary
		var couponActive bool
		if err := redeemers.Scan(
			&item.ID,
			&item.CouponID,
			&item.CouponName,
			&item.CouponCode,
			&item.AccountID,
			&item.AccountEmail,
			&item.AccountFullName,
			&item.RedeemedAt,
			&item.ActivatedUntil,
			&item.GrantedAPIKeys,
			&item.UsedAPIKeys,
			&item.GrantedSMS,
			&item.UsedSMS,
			&item.LastUtilizedAt,
			&couponActive,
			&item.Banned,
			&item.ApplicationMethod,
			&item.AppliedBy,
			&item.AppliedByEmail,
			&item.ApplicationNote,
		); err != nil {
			return nil, err
		}
		hydrateCouponRedemption(&item, couponActive)
		if idx, ok := indexByID[item.CouponID]; ok {
			items[idx].RedeemerCount++
			if item.Status == "active" {
				items[idx].ActiveRedeemerCount++
			}
			items[idx].Redeemers = append(items[idx].Redeemers, item)
		}
	}
	if err := redeemers.Err(); err != nil {
		return nil, err
	}

	bans, err := a.db.Query(ctx, `
		SELECT cb.coupon_id, cb.account_id, ac.email, ac.full_name, cb.created_at
		FROM coupon_bans cb
		INNER JOIN accounts ac ON ac.id = cb.account_id
		ORDER BY cb.created_at DESC
	`)
	if err != nil {
		return nil, err
	}
	defer bans.Close()
	for bans.Next() {
		var item couponBanSummary
		if err := bans.Scan(&item.CouponID, &item.AccountID, &item.AccountEmail, &item.AccountFullName, &item.BannedAt); err != nil {
			return nil, err
		}
		if idx, ok := indexByID[item.CouponID]; ok {
			items[idx].BannedUsers = append(items[idx].BannedUsers, item)
		}
	}
	return items, bans.Err()
}

func (a *application) consumeAvailableCouponAPIKeyAllowanceTx(ctx context.Context, tx pgx.Tx, accountID uuid.UUID) (*couponGrant, error) {
	var grant couponGrant
	err := tx.QueryRow(ctx, `
		SELECT cr.id, cr.coupon_id, c.name, c.code, cr.account_id, cr.activated_until,
		       cr.granted_api_keys, cr.used_api_keys, cr.granted_sms, cr.used_sms,
		       c.active,
		       EXISTS(
		           SELECT 1
		           FROM coupon_bans cb
		           WHERE cb.coupon_id = cr.coupon_id AND cb.account_id = cr.account_id
		       )
		FROM coupon_redemptions cr
		INNER JOIN coupons c ON c.id = cr.coupon_id
		WHERE cr.account_id = $1
		  AND c.active = TRUE
		  AND cr.activated_until > NOW()
		  AND cr.used_api_keys < cr.granted_api_keys
		  AND NOT EXISTS(
		      SELECT 1
		      FROM coupon_bans cb
		      WHERE cb.coupon_id = cr.coupon_id AND cb.account_id = cr.account_id
		  )
		ORDER BY cr.activated_until ASC, cr.redeemed_at ASC
		LIMIT 1
		FOR UPDATE OF cr
	`, accountID).Scan(
		&grant.RedemptionID,
		&grant.CouponID,
		&grant.CouponName,
		&grant.CouponCode,
		&grant.AccountID,
		&grant.ActivatedUntil,
		&grant.GrantedAPIKeys,
		&grant.UsedAPIKeys,
		&grant.GrantedSMS,
		&grant.UsedSMS,
		&grant.CouponActive,
		&grant.AccountIsBanned,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	if _, err := tx.Exec(ctx, `
		UPDATE coupon_redemptions
		SET used_api_keys = used_api_keys + 1,
		    last_utilized_at = NOW()
		WHERE id = $1
	`, grant.RedemptionID); err != nil {
		return nil, err
	}
	grant.UsedAPIKeys++
	return &grant, nil
}

func (a *application) consumeAvailableCouponSMSQuotaTx(ctx context.Context, tx pgx.Tx, accountID uuid.UUID) (*couponGrant, error) {
	var grant couponGrant
	err := tx.QueryRow(ctx, `
		SELECT cr.id, cr.coupon_id, c.name, c.code, cr.account_id, cr.activated_until,
		       cr.granted_api_keys, cr.used_api_keys, cr.granted_sms, cr.used_sms,
		       c.active,
		       EXISTS(
		           SELECT 1
		           FROM coupon_bans cb
		           WHERE cb.coupon_id = cr.coupon_id AND cb.account_id = cr.account_id
		       )
		FROM coupon_redemptions cr
		INNER JOIN coupons c ON c.id = cr.coupon_id
		WHERE cr.account_id = $1
		  AND c.active = TRUE
		  AND cr.activated_until > NOW()
		  AND cr.used_sms < cr.granted_sms
		  AND NOT EXISTS(
		      SELECT 1
		      FROM coupon_bans cb
		      WHERE cb.coupon_id = cr.coupon_id AND cb.account_id = cr.account_id
		  )
		ORDER BY cr.activated_until ASC, cr.redeemed_at ASC
		LIMIT 1
		FOR UPDATE OF cr
	`, accountID).Scan(
		&grant.RedemptionID,
		&grant.CouponID,
		&grant.CouponName,
		&grant.CouponCode,
		&grant.AccountID,
		&grant.ActivatedUntil,
		&grant.GrantedAPIKeys,
		&grant.UsedAPIKeys,
		&grant.GrantedSMS,
		&grant.UsedSMS,
		&grant.CouponActive,
		&grant.AccountIsBanned,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	if _, err := tx.Exec(ctx, `
		UPDATE coupon_redemptions
		SET used_sms = used_sms + 1,
		    last_utilized_at = NOW()
		WHERE id = $1
	`, grant.RedemptionID); err != nil {
		return nil, err
	}
	grant.UsedSMS++
	return &grant, nil
}

func (a *application) validateCouponRedemptionForAPIKey(ctx context.Context, redemptionID uuid.UUID) error {
	var activatedUntil time.Time
	var couponActive bool
	var banned bool
	err := a.db.QueryRow(ctx, `
		SELECT cr.activated_until,
		       c.active,
		       EXISTS(
		           SELECT 1
		           FROM coupon_bans cb
		           WHERE cb.coupon_id = cr.coupon_id AND cb.account_id = cr.account_id
		       )
		FROM coupon_redemptions cr
		INNER JOIN coupons c ON c.id = cr.coupon_id
		WHERE cr.id = $1
	`, redemptionID).Scan(&activatedUntil, &couponActive, &banned)
	if err != nil {
		return err
	}
	switch {
	case banned:
		return fmt.Errorf("api key inactive: coupon access revoked")
	case !couponActive:
		return fmt.Errorf("api key inactive: coupon has been deactivated")
	case !activatedUntil.After(time.Now().UTC()):
		return fmt.Errorf("api key inactive: coupon access expired")
	default:
		return nil
	}
}

func (a *application) consumeCouponSMSQuotaTx(ctx context.Context, tx pgx.Tx, redemptionID uuid.UUID) error {
	var grant couponGrant
	err := tx.QueryRow(ctx, `
		SELECT cr.id, cr.coupon_id, c.name, c.code, cr.account_id, cr.activated_until,
		       cr.granted_api_keys, cr.used_api_keys, cr.granted_sms, cr.used_sms,
		       c.active,
		       EXISTS(
		           SELECT 1
		           FROM coupon_bans cb
		           WHERE cb.coupon_id = cr.coupon_id AND cb.account_id = cr.account_id
		       )
		FROM coupon_redemptions cr
		INNER JOIN coupons c ON c.id = cr.coupon_id
		WHERE cr.id = $1
		FOR UPDATE OF cr
	`, redemptionID).Scan(
		&grant.RedemptionID,
		&grant.CouponID,
		&grant.CouponName,
		&grant.CouponCode,
		&grant.AccountID,
		&grant.ActivatedUntil,
		&grant.GrantedAPIKeys,
		&grant.UsedAPIKeys,
		&grant.GrantedSMS,
		&grant.UsedSMS,
		&grant.CouponActive,
		&grant.AccountIsBanned,
	)
	if err != nil {
		return err
	}
	switch {
	case grant.AccountIsBanned || !grant.CouponActive || !grant.ActivatedUntil.After(time.Now().UTC()):
		return errCouponAccessRevoked
	case grant.UsedSMS >= grant.GrantedSMS:
		return errCouponSMSQuotaExceeded
	}
	_, err = tx.Exec(ctx, `
		UPDATE coupon_redemptions
		SET used_sms = used_sms + 1,
		    last_utilized_at = NOW()
		WHERE id = $1
	`, redemptionID)
	return err
}

func (a *application) handleListAdminCoupons(w http.ResponseWriter, r *http.Request) {
	coupons, err := a.listCouponsForAdmin(r.Context())
	if err != nil {
		errorJSON(w, http.StatusInternalServerError, "failed to load coupons")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"coupons": coupons})
}

func (a *application) handleCouponAudienceOptions(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, couponAudienceOptions())
}

func (a *application) handlePreviewCouponApplication(w http.ResponseWriter, r *http.Request) {
	couponID, err := uuid.Parse(chi.URLParam(r, "couponID"))
	if err != nil {
		errorJSON(w, http.StatusBadRequest, "invalid coupon id")
		return
	}

	var req couponApplicationPreviewRequest
	if err := readJSON(r, &req); err != nil {
		errorJSON(w, http.StatusBadRequest, err.Error())
		return
	}

	matchMode, accountIDs, emails, criteria, err := normalizeCouponApplicationTargets(req.MatchMode, req.AccountIDs, req.Emails, req.Criteria)
	if err != nil {
		errorJSON(w, http.StatusBadRequest, err.Error())
		return
	}
	if len(accountIDs) == 0 && len(emails) == 0 && len(criteria) == 0 {
		errorJSON(w, http.StatusBadRequest, "select at least one account or one audience rule")
		return
	}

	item, selection, existing, banned, err := a.prepareCouponApplicationAudience(r.Context(), couponID, matchMode, accountIDs, emails, criteria)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			errorJSON(w, http.StatusNotFound, "coupon not found")
			return
		}
		errorJSON(w, http.StatusInternalServerError, "failed to preview coupon audience")
		return
	}

	eligibleCount := 0
	for _, user := range selection.MatchedUsers {
		if _, alreadyRedeemed := existing[user.ID]; alreadyRedeemed {
			continue
		}
		if _, isBanned := banned[user.ID]; isBanned {
			continue
		}
		eligibleCount++
	}

	writeJSON(w, http.StatusOK, couponApplicationPreview{
		Coupon:             item,
		MatchedCount:       selection.MatchedCount,
		DirectMatchCount:   selection.DirectMatchCount,
		CriteriaMatchCount: selection.CriteriaMatchCount,
		EligibleCount:      eligibleCount,
		ExistingCount:      len(existing),
		BannedCount:        len(banned),
		Sample:             couponApplicationSample(selection.MatchedUsers, req.Limit),
	})
}

func (a *application) handleApplyCouponToAccounts(w http.ResponseWriter, r *http.Request) {
	adminAccount, _ := accountFromContext(r.Context())
	couponID, err := uuid.Parse(chi.URLParam(r, "couponID"))
	if err != nil {
		errorJSON(w, http.StatusBadRequest, "invalid coupon id")
		return
	}

	var req couponApplicationRequest
	if err := readJSON(r, &req); err != nil {
		errorJSON(w, http.StatusBadRequest, err.Error())
		return
	}

	matchMode, accountIDs, emails, criteria, err := normalizeCouponApplicationTargets(req.MatchMode, req.AccountIDs, req.Emails, req.Criteria)
	if err != nil {
		errorJSON(w, http.StatusBadRequest, err.Error())
		return
	}
	if len(accountIDs) == 0 && len(emails) == 0 && len(criteria) == 0 {
		errorJSON(w, http.StatusBadRequest, "select at least one account or one audience rule")
		return
	}

	item, selection, existing, banned, err := a.prepareCouponApplicationAudience(r.Context(), couponID, matchMode, accountIDs, emails, criteria)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			errorJSON(w, http.StatusNotFound, "coupon not found")
			return
		}
		errorJSON(w, http.StatusInternalServerError, "failed to evaluate coupon audience")
		return
	}
	if !item.Active {
		errorJSON(w, http.StatusConflict, "coupon is no longer active")
		return
	}

	trimmedNote := strings.TrimSpace(req.Note)
	var notePtr *string
	if trimmedNote != "" {
		notePtr = &trimmedNote
	}

	result := couponApplicationResult{
		Coupon:             item,
		MatchedCount:       selection.MatchedCount,
		DirectMatchCount:   selection.DirectMatchCount,
		CriteriaMatchCount: selection.CriteriaMatchCount,
		ExistingCount:      len(existing),
		BannedCount:        len(banned),
		Applications:       make([]couponApplicationDelivery, 0, len(selection.MatchedUsers)),
	}
	if notePtr != nil {
		result.Note = trimmedNote
	}

	eligibleUsers := make([]adminUserSummary, 0, len(selection.MatchedUsers))
	for _, user := range selection.MatchedUsers {
		delivery := couponApplicationDelivery{
			AccountID: user.ID,
			Email:     user.Email,
			FullName:  user.FullName,
		}
		if _, alreadyRedeemed := existing[user.ID]; alreadyRedeemed {
			delivery.Status = "already_redeemed"
			result.Applications = append(result.Applications, delivery)
			continue
		}
		if _, isBanned := banned[user.ID]; isBanned {
			delivery.Status = "banned"
			result.Applications = append(result.Applications, delivery)
			continue
		}
		delivery.Status = "pending"
		result.Applications = append(result.Applications, delivery)
		eligibleUsers = append(eligibleUsers, user)
	}

	if len(eligibleUsers) == 0 {
		writeJSON(w, http.StatusOK, result)
		return
	}

	tx, err := a.db.Begin(r.Context())
	if err != nil {
		errorJSON(w, http.StatusInternalServerError, "failed to start coupon application")
		return
	}
	defer tx.Rollback(r.Context())

	redemptionsByAccount := make(map[uuid.UUID]couponRedemptionSummary, len(eligibleUsers))
	for _, user := range eligibleUsers {
		redemption, err := insertCouponRedemptionTx(
			r.Context(),
			tx,
			item,
			user.ID,
			user.Email,
			user.FullName,
			"admin_apply",
			&adminAccount.ID,
			notePtr,
		)
		if err != nil {
			if strings.Contains(strings.ToLower(err.Error()), "duplicate") {
				existing[user.ID] = struct{}{}
				continue
			}
			errorJSON(w, http.StatusInternalServerError, "failed to apply coupon")
			return
		}
		redemptionsByAccount[user.ID] = redemption
	}

	if err := tx.Commit(r.Context()); err != nil {
		errorJSON(w, http.StatusInternalServerError, "failed to finalize coupon application")
		return
	}

	for index := range result.Applications {
		itemResult := &result.Applications[index]
		redemption, ok := redemptionsByAccount[itemResult.AccountID]
		if !ok {
			if itemResult.Status == "pending" {
				itemResult.Status = "already_redeemed"
				result.ExistingCount++
			}
			continue
		}
		itemResult.Status = "applied"
		itemResult.RedemptionID = &redemption.ID
		result.AppliedCount++

		delivery, sendErr := a.sendEmail(itemResult.Email, couponLifecycleEmailMessage(itemResult.FullName, item, redemption, a.cfg.FrontendBaseURL))
		if sendErr != nil {
			itemResult.Error = sendErr.Error()
			a.logger.Printf("coupon application email delivery failed for %s: %v", itemResult.Email, sendErr)
			continue
		}
		itemResult.Delivery = delivery
		result.DeliveredCount++
	}

	writeJSON(w, http.StatusOK, result)
}

func (a *application) handleCreateCoupon(w http.ResponseWriter, r *http.Request) {
	acc, _ := accountFromContext(r.Context())
	var req createCouponRequest
	if err := readJSON(r, &req); err != nil {
		errorJSON(w, http.StatusBadRequest, err.Error())
		return
	}

	req.Name = strings.TrimSpace(req.Name)
	if req.Name == "" {
		errorJSON(w, http.StatusBadRequest, "name is required")
		return
	}
	if req.MaxActiveHours <= 0 {
		errorJSON(w, http.StatusBadRequest, "max_active_hours must be greater than zero")
		return
	}
	if req.APIKeyAllowance < 0 || req.SMSAllowance < 0 {
		errorJSON(w, http.StatusBadRequest, "resource allowances cannot be negative")
		return
	}
	if req.APIKeyAllowance == 0 && req.SMSAllowance == 0 {
		errorJSON(w, http.StatusBadRequest, "at least one coupon resource must be granted")
		return
	}

	now := time.Now().UTC()
	var item coupon
	var err error
	for attempt := 0; attempt < 5; attempt++ {
		code, codeErr := generateCouponCode()
		if codeErr != nil {
			errorJSON(w, http.StatusInternalServerError, "failed to generate coupon code")
			return
		}
		item = coupon{
			ID:              uuid.New(),
			Name:            req.Name,
			Code:            code,
			Token:           uuid.NewString(),
			MaxActiveHours:  req.MaxActiveHours,
			APIKeyAllowance: req.APIKeyAllowance,
			SMSAllowance:    req.SMSAllowance,
			Active:          true,
			CreatedAt:       now,
			UpdatedAt:       now,
		}
		_, err = a.db.Exec(r.Context(), `
			INSERT INTO coupons (
				id, name, code, token, max_active_hours, api_key_allowance, sms_allowance,
				active, created_by, created_at, updated_at
			)
			VALUES ($1, $2, $3, $4, $5, $6, $7, TRUE, $8, $9, $10)
		`, item.ID, item.Name, item.Code, item.Token, item.MaxActiveHours, item.APIKeyAllowance, item.SMSAllowance, acc.ID, item.CreatedAt, item.UpdatedAt)
		if err == nil {
			hydrateCoupon(&item, a.cfg.FrontendBaseURL)
			writeJSON(w, http.StatusCreated, map[string]any{"coupon": item})
			return
		}
		if !strings.Contains(strings.ToLower(err.Error()), "duplicate") {
			errorJSON(w, http.StatusInternalServerError, "failed to create coupon")
			return
		}
	}

	errorJSON(w, http.StatusInternalServerError, "failed to create a unique coupon code")
}

func (a *application) handleDeactivateCoupon(w http.ResponseWriter, r *http.Request) {
	couponID, err := uuid.Parse(chi.URLParam(r, "couponID"))
	if err != nil {
		errorJSON(w, http.StatusBadRequest, "invalid coupon id")
		return
	}

	tag, err := a.db.Exec(r.Context(), `
		UPDATE coupons
		SET active = FALSE,
		    deactivated_at = COALESCE(deactivated_at, NOW()),
		    updated_at = NOW()
		WHERE id = $1
	`, couponID)
	if err != nil {
		errorJSON(w, http.StatusInternalServerError, "failed to deactivate coupon")
		return
	}
	if tag.RowsAffected() == 0 {
		errorJSON(w, http.StatusNotFound, "coupon not found")
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{"deactivated": true})
}

func (a *application) handleBanCouponUser(w http.ResponseWriter, r *http.Request) {
	acc, _ := accountFromContext(r.Context())
	couponID, err := uuid.Parse(chi.URLParam(r, "couponID"))
	if err != nil {
		errorJSON(w, http.StatusBadRequest, "invalid coupon id")
		return
	}

	var req couponBanRequest
	if err := readJSON(r, &req); err != nil {
		errorJSON(w, http.StatusBadRequest, err.Error())
		return
	}
	email := strings.TrimSpace(strings.ToLower(req.Email))
	if email == "" {
		errorJSON(w, http.StatusBadRequest, "email is required")
		return
	}

	var exists bool
	if err := a.db.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM coupons WHERE id = $1)`, couponID).Scan(&exists); err != nil {
		errorJSON(w, http.StatusInternalServerError, "failed to load coupon")
		return
	}
	if !exists {
		errorJSON(w, http.StatusNotFound, "coupon not found")
		return
	}

	var banned couponBanSummary
	if err := a.db.QueryRow(r.Context(), `
		SELECT id, email, full_name
		FROM accounts
		WHERE email = $1
	`, email).Scan(&banned.AccountID, &banned.AccountEmail, &banned.AccountFullName); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			errorJSON(w, http.StatusNotFound, "account not found")
			return
		}
		errorJSON(w, http.StatusInternalServerError, "failed to load account")
		return
	}
	banned.CouponID = couponID
	banned.BannedAt = time.Now().UTC()

	if _, err := a.db.Exec(r.Context(), `
		INSERT INTO coupon_bans (coupon_id, account_id, banned_by, created_at)
		VALUES ($1, $2, $3, $4)
		ON CONFLICT (coupon_id, account_id) DO NOTHING
	`, couponID, banned.AccountID, acc.ID, banned.BannedAt); err != nil {
		errorJSON(w, http.StatusInternalServerError, "failed to ban coupon access")
		return
	}

	writeJSON(w, http.StatusCreated, map[string]any{"banned_user": banned})
}

func (a *application) handleGetCouponByToken(w http.ResponseWriter, r *http.Request) {
	token := chi.URLParam(r, "token")
	item, err := a.loadCouponByToken(r.Context(), token)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			errorJSON(w, http.StatusNotFound, "coupon not found")
			return
		}
		errorJSON(w, http.StatusInternalServerError, "failed to load coupon")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"coupon": item})
}

func (a *application) handleRedeemCoupon(w http.ResponseWriter, r *http.Request) {
	acc, _ := accountFromContext(r.Context())
	var req redeemCouponRequest
	if err := readJSON(r, &req); err != nil {
		errorJSON(w, http.StatusBadRequest, err.Error())
		return
	}

	tx, err := a.db.Begin(r.Context())
	if err != nil {
		errorJSON(w, http.StatusInternalServerError, "failed to start coupon redemption")
		return
	}
	defer tx.Rollback(r.Context())

	item, err := a.loadCouponForRedeemTx(r.Context(), tx, req.Token, req.Code)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			errorJSON(w, http.StatusNotFound, "coupon not found")
			return
		}
		errorJSON(w, http.StatusBadRequest, err.Error())
		return
	}
	if !item.Active {
		errorJSON(w, http.StatusConflict, "coupon is no longer active")
		return
	}

	var banned bool
	if err := tx.QueryRow(r.Context(), `
		SELECT EXISTS(
			SELECT 1
			FROM coupon_bans
			WHERE coupon_id = $1 AND account_id = $2
		)
	`, item.ID, acc.ID).Scan(&banned); err != nil {
		errorJSON(w, http.StatusInternalServerError, "failed to inspect coupon access")
		return
	}
	if banned {
		errorJSON(w, http.StatusForbidden, "you are banned from redeeming this coupon")
		return
	}

	var redeemed bool
	if err := tx.QueryRow(r.Context(), `
		SELECT EXISTS(
			SELECT 1
			FROM coupon_redemptions
			WHERE coupon_id = $1 AND account_id = $2
		)
	`, item.ID, acc.ID).Scan(&redeemed); err != nil {
		errorJSON(w, http.StatusInternalServerError, "failed to inspect coupon redemption state")
		return
	}
	if redeemed {
		errorJSON(w, http.StatusConflict, "you have already redeemed this coupon")
		return
	}

	accountFullName := acc.Email
	if err := tx.QueryRow(r.Context(), `
		SELECT full_name
		FROM accounts
		WHERE id = $1
	`, acc.ID).Scan(&accountFullName); err != nil {
		errorJSON(w, http.StatusInternalServerError, "failed to load account profile")
		return
	}

	redemption, err := insertCouponRedemptionTx(
		r.Context(),
		tx,
		item,
		acc.ID,
		acc.Email,
		accountFullName,
		"redeem",
		nil,
		nil,
	)
	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "duplicate") {
			errorJSON(w, http.StatusConflict, "you have already redeemed this coupon")
			return
		}
		errorJSON(w, http.StatusInternalServerError, "failed to redeem coupon")
		return
	}
	if err := tx.Commit(r.Context()); err != nil {
		errorJSON(w, http.StatusInternalServerError, "failed to finalize coupon redemption")
		return
	}

	delivery, sendErr := a.sendEmail(acc.Email, couponLifecycleEmailMessage(accountFullName, item, redemption, a.cfg.FrontendBaseURL))
	response := map[string]any{
		"coupon":     item,
		"redemption": redemption,
	}
	if sendErr != nil {
		a.logger.Printf("coupon redemption email delivery failed for %s: %v", acc.Email, sendErr)
		response["email_error"] = sendErr.Error()
	} else if strings.TrimSpace(delivery) != "" {
		response["email_delivery"] = delivery
	}
	writeJSON(w, http.StatusCreated, response)
}

func (a *application) handleListMyCoupons(w http.ResponseWriter, r *http.Request) {
	acc, _ := accountFromContext(r.Context())
	items, err := a.listCouponRedemptionsForAccount(r.Context(), acc.ID)
	if err != nil {
		errorJSON(w, http.StatusInternalServerError, "failed to load coupon redemptions")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"redemptions": items})
}
