package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

var supportIssueCategories = map[string]struct{}{
	"delivery_failure": {},
	"latency":          {},
	"invalid_number":   {},
	"route_issue":      {},
	"billing":          {},
	"compliance":       {},
	"wallet":           {},
	"api_integration":  {},
	"device":           {},
	"onboarding":       {},
	"other":            {},
}

var supportIssuePriorities = map[string]struct{}{
	"low":    {},
	"medium": {},
	"high":   {},
	"urgent": {},
}

var supportIssueStatuses = map[string]struct{}{
	"open":           {},
	"investigating":  {},
	"waiting_client": {},
	"resolved":       {},
	"closed":         {},
}

var supportIssueTeams = map[string]struct{}{
	"support":    {},
	"operations": {},
	"finance":    {},
	"compliance": {},
	"product":    {},
}

func normalizeSupportIssueFilter(filter supportIssueFilter) supportIssueFilter {
	filter.Status = strings.ToLower(strings.TrimSpace(filter.Status))
	if filter.Status == "all" {
		filter.Status = ""
	}
	if filter.Status != "" {
		if _, ok := supportIssueStatuses[filter.Status]; !ok {
			filter.Status = ""
		}
	}

	filter.Category = strings.ToLower(strings.TrimSpace(filter.Category))
	if filter.Category == "all" {
		filter.Category = ""
	}
	if filter.Category != "" {
		if _, ok := supportIssueCategories[filter.Category]; !ok {
			filter.Category = ""
		}
	}

	filter.Priority = strings.ToLower(strings.TrimSpace(filter.Priority))
	if filter.Priority == "all" {
		filter.Priority = ""
	}
	if filter.Priority != "" {
		if _, ok := supportIssuePriorities[filter.Priority]; !ok {
			filter.Priority = ""
		}
	}

	filter.Search = strings.TrimSpace(filter.Search)
	return filter
}

func normalizeSupportIssueCategory(value string) (string, error) {
	normalized := strings.ToLower(strings.TrimSpace(value))
	if normalized == "" {
		return "", errors.New("category is required")
	}
	if _, ok := supportIssueCategories[normalized]; !ok {
		return "", fmt.Errorf("unsupported support issue category %q", value)
	}
	return normalized, nil
}

func normalizeSupportIssuePriority(value string) (string, error) {
	normalized := strings.ToLower(strings.TrimSpace(value))
	if normalized == "" {
		normalized = "medium"
	}
	if _, ok := supportIssuePriorities[normalized]; !ok {
		return "", fmt.Errorf("unsupported support issue priority %q", value)
	}
	return normalized, nil
}

func normalizeSupportIssueStatus(value string) (string, error) {
	normalized := strings.ToLower(strings.TrimSpace(value))
	if normalized == "" {
		normalized = "open"
	}
	if _, ok := supportIssueStatuses[normalized]; !ok {
		return "", fmt.Errorf("unsupported support issue status %q", value)
	}
	return normalized, nil
}

func normalizeSupportIssueTeam(value string) (string, error) {
	normalized := strings.ToLower(strings.TrimSpace(value))
	if normalized == "" {
		normalized = "support"
	}
	if _, ok := supportIssueTeams[normalized]; !ok {
		return "", fmt.Errorf("unsupported assigned_team %q", value)
	}
	return normalized, nil
}

func supportIssueResolved(status string) bool {
	switch strings.ToLower(strings.TrimSpace(status)) {
	case "resolved", "closed":
		return true
	default:
		return false
	}
}

func parseSupportIssueFilter(r *http.Request) supportIssueFilter {
	return normalizeSupportIssueFilter(supportIssueFilter{
		Status:   r.URL.Query().Get("status"),
		Category: r.URL.Query().Get("category"),
		Priority: r.URL.Query().Get("priority"),
		Search:   r.URL.Query().Get("search"),
	})
}

func (a *application) recordMessageEvent(ctx context.Context, messageID uuid.UUID, appID *uuid.UUID, event, status string, detail map[string]any) error {
	payload, err := json.Marshal(detail)
	if err != nil {
		return err
	}
	_, err = a.db.Exec(ctx, `
		INSERT INTO message_events (id, message_id, app_id, event, status, detail, created_at)
		VALUES ($1, $2, $3, $4, $5, $6::jsonb, NOW())
	`, uuid.New(), messageID, nullableUUID(appID), strings.TrimSpace(event), strings.TrimSpace(status), jsonbValue(payload))
	return err
}

func recordMessageEventTx(ctx context.Context, tx pgx.Tx, messageID uuid.UUID, appID *uuid.UUID, event, status string, detail map[string]any) error {
	payload, err := json.Marshal(detail)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `
		INSERT INTO message_events (id, message_id, app_id, event, status, detail, created_at)
		VALUES ($1, $2, $3, $4, $5, $6::jsonb, NOW())
	`, uuid.New(), messageID, nullableUUID(appID), strings.TrimSpace(event), strings.TrimSpace(status), jsonbValue(payload))
	return err
}

func scanMessageEvents(rows pgx.Rows) ([]messageEventSummary, error) {
	out := make([]messageEventSummary, 0)
	for rows.Next() {
		var item messageEventSummary
		if err := rows.Scan(&item.ID, &item.MessageID, &item.AppID, &item.Event, &item.Status, &item.Detail, &item.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

func scanSupportIssues(rows pgx.Rows) ([]supportIssueSummary, error) {
	out := make([]supportIssueSummary, 0)
	for rows.Next() {
		var item supportIssueSummary
		if err := rows.Scan(
			&item.ID,
			&item.AccountID,
			&item.AppID,
			&item.MessageID,
			&item.AccountEmail,
			&item.AppName,
			&item.Category,
			&item.Priority,
			&item.Status,
			&item.AssignedTeam,
			&item.Summary,
			&item.Description,
			&item.RootCause,
			&item.ResolutionNotes,
			&item.CreatedBy,
			&item.CreatedByEmail,
			&item.UpdatedBy,
			&item.UpdatedByEmail,
			&item.CreatedAt,
			&item.UpdatedAt,
			&item.ResolvedAt,
		); err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

func (a *application) listMessageEvents(ctx context.Context, messageID uuid.UUID) ([]messageEventSummary, error) {
	rows, err := a.db.Query(ctx, `
		SELECT id, message_id, app_id, event, status, detail, created_at
		FROM message_events
		WHERE message_id = $1
		ORDER BY created_at ASC
	`, messageID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanMessageEvents(rows)
}

func (a *application) listSupportIssues(ctx context.Context, filter supportIssueFilter) ([]supportIssueSummary, error) {
	search := ""
	if filter.Search != "" {
		search = "%" + strings.ToLower(filter.Search) + "%"
	}

	rows, err := a.db.Query(ctx, `
		SELECT
			si.id,
			si.account_id,
			si.app_id,
			si.message_id,
			acc.email,
			ap.name,
			si.category,
			si.priority,
			si.status,
			si.assigned_team,
			si.summary,
			si.description,
			si.root_cause,
			si.resolution_notes,
			si.created_by,
			creator.email,
			si.updated_by,
			updater.email,
			si.created_at,
			si.updated_at,
			si.resolved_at
		FROM support_issues si
		LEFT JOIN accounts acc ON acc.id = si.account_id
		LEFT JOIN apps ap ON ap.id = si.app_id
		LEFT JOIN accounts creator ON creator.id = si.created_by
		LEFT JOIN accounts updater ON updater.id = si.updated_by
		WHERE ($1 = '' OR si.status = $1)
		  AND ($2 = '' OR si.category = $2)
		  AND ($3 = '' OR si.priority = $3)
		  AND (
			$4 = '' OR
			LOWER(si.summary) LIKE $4 OR
			LOWER(si.description) LIKE $4 OR
			LOWER(COALESCE(acc.email, '')) LIKE $4 OR
			LOWER(COALESCE(ap.name, '')) LIKE $4 OR
			LOWER(COALESCE(CAST(si.id AS TEXT), '')) LIKE $4 OR
			LOWER(COALESCE(CAST(si.message_id AS TEXT), '')) LIKE $4
		  )
		ORDER BY
			CASE si.priority
				WHEN 'urgent' THEN 0
				WHEN 'high' THEN 1
				WHEN 'medium' THEN 2
				ELSE 3
			END,
			si.updated_at DESC,
			si.created_at DESC
	`, filter.Status, filter.Category, filter.Priority, search)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanSupportIssues(rows)
}

func (a *application) listOpenSupportIssues(ctx context.Context, limit int) ([]supportIssueSummary, error) {
	rows, err := a.db.Query(ctx, `
		SELECT
			si.id,
			si.account_id,
			si.app_id,
			si.message_id,
			acc.email,
			ap.name,
			si.category,
			si.priority,
			si.status,
			si.assigned_team,
			si.summary,
			si.description,
			si.root_cause,
			si.resolution_notes,
			si.created_by,
			creator.email,
			si.updated_by,
			updater.email,
			si.created_at,
			si.updated_at,
			si.resolved_at
		FROM support_issues si
		LEFT JOIN accounts acc ON acc.id = si.account_id
		LEFT JOIN apps ap ON ap.id = si.app_id
		LEFT JOIN accounts creator ON creator.id = si.created_by
		LEFT JOIN accounts updater ON updater.id = si.updated_by
		WHERE si.status NOT IN ('resolved', 'closed')
		ORDER BY
			CASE si.priority
				WHEN 'urgent' THEN 0
				WHEN 'high' THEN 1
				WHEN 'medium' THEN 2
				ELSE 3
			END,
			si.updated_at DESC
		LIMIT $1
	`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanSupportIssues(rows)
}

func (a *application) listSupportIssuesForMessage(ctx context.Context, messageID uuid.UUID) ([]supportIssueSummary, error) {
	rows, err := a.db.Query(ctx, `
		SELECT
			si.id,
			si.account_id,
			si.app_id,
			si.message_id,
			acc.email,
			ap.name,
			si.category,
			si.priority,
			si.status,
			si.assigned_team,
			si.summary,
			si.description,
			si.root_cause,
			si.resolution_notes,
			si.created_by,
			creator.email,
			si.updated_by,
			updater.email,
			si.created_at,
			si.updated_at,
			si.resolved_at
		FROM support_issues si
		LEFT JOIN accounts acc ON acc.id = si.account_id
		LEFT JOIN apps ap ON ap.id = si.app_id
		LEFT JOIN accounts creator ON creator.id = si.created_by
		LEFT JOIN accounts updater ON updater.id = si.updated_by
		WHERE si.message_id = $1
		ORDER BY si.updated_at DESC, si.created_at DESC
	`, messageID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanSupportIssues(rows)
}

func (a *application) listSupportIssuesForAccount(ctx context.Context, accountID uuid.UUID, limit int) ([]supportIssueSummary, error) {
	rows, err := a.db.Query(ctx, `
		SELECT
			si.id,
			si.account_id,
			si.app_id,
			si.message_id,
			acc.email,
			ap.name,
			si.category,
			si.priority,
			si.status,
			si.assigned_team,
			si.summary,
			si.description,
			si.root_cause,
			si.resolution_notes,
			si.created_by,
			creator.email,
			si.updated_by,
			updater.email,
			si.created_at,
			si.updated_at,
			si.resolved_at
		FROM support_issues si
		LEFT JOIN accounts acc ON acc.id = si.account_id
		LEFT JOIN apps ap ON ap.id = si.app_id
		LEFT JOIN accounts creator ON creator.id = si.created_by
		LEFT JOIN accounts updater ON updater.id = si.updated_by
		WHERE si.account_id = $1
		   OR EXISTS (
				SELECT 1
				FROM app_members am
				WHERE am.app_id = si.app_id AND am.account_id = $1
		   )
		ORDER BY si.updated_at DESC, si.created_at DESC
		LIMIT $2
	`, accountID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanSupportIssues(rows)
}

func (a *application) loadMessageTraceBase(ctx context.Context, whereClause string, args ...any) (messageTraceSummary, error) {
	query := `
		SELECT id, app_id, api_key_id, direction, to_number, from_number, from_device, correlation_id,
		       message, status, source, error_text, provider_reference, created_at, updated_at
		FROM messages
		WHERE ` + whereClause

	var trace messageTraceSummary
	err := a.db.QueryRow(ctx, query, args...).Scan(
		&trace.Message.ID,
		&trace.Message.AppID,
		&trace.Message.APIKeyID,
		&trace.Message.Direction,
		&trace.Message.ToNumber,
		&trace.Message.FromNumber,
		&trace.Message.FromDevice,
		&trace.Message.CorrelationID,
		&trace.Message.Message,
		&trace.Message.Status,
		&trace.Message.Source,
		&trace.Message.ErrorText,
		&trace.Message.ProviderReference,
		&trace.Message.CreatedAt,
		&trace.Message.UpdatedAt,
	)
	if err != nil {
		return messageTraceSummary{}, err
	}

	trace.Events, err = a.listMessageEvents(ctx, trace.Message.ID)
	if err != nil {
		return messageTraceSummary{}, err
	}
	return trace, nil
}

func (a *application) loadMessageTraceForApp(ctx context.Context, appID, messageID uuid.UUID) (messageTraceSummary, error) {
	return a.loadMessageTraceBase(ctx, "id = $1 AND app_id = $2", messageID, appID)
}

func (a *application) loadMessageTraceForAdmin(ctx context.Context, messageID uuid.UUID) (messageTraceSummary, error) {
	trace, err := a.loadMessageTraceBase(ctx, "id = $1", messageID)
	if err != nil {
		return messageTraceSummary{}, err
	}
	trace.SupportIssues, err = a.listSupportIssuesForMessage(ctx, messageID)
	if err != nil {
		return messageTraceSummary{}, err
	}
	return trace, nil
}

func (a *application) enrichSupportIssueContext(ctx context.Context, req supportIssueCreateRequest) (supportIssueCreateRequest, error) {
	if req.MessageID != nil {
		var linkedAppID uuid.UUID
		if err := a.db.QueryRow(ctx, `
			SELECT app_id
			FROM messages
			WHERE id = $1 AND app_id IS NOT NULL
		`, *req.MessageID).Scan(&linkedAppID); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				var exists bool
				if probeErr := a.db.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM messages WHERE id = $1)`, *req.MessageID).Scan(&exists); probeErr != nil {
					return req, probeErr
				}
				if !exists {
					return req, errors.New("message not found")
				}
			} else {
				return req, err
			}
		}
		if req.AppID == nil && linkedAppID != uuid.Nil {
			req.AppID = &linkedAppID
		}
	}

	if req.AppID != nil && req.AccountID == nil {
		var ownerID uuid.UUID
		if err := a.db.QueryRow(ctx, `
			SELECT owner_account_id
			FROM apps
			WHERE id = $1
		`, *req.AppID).Scan(&ownerID); err == nil {
			req.AccountID = &ownerID
		}
	}

	return req, nil
}

func (a *application) createSupportIssue(ctx context.Context, actor accountContext, req supportIssueCreateRequest) (supportIssueSummary, error) {
	req, err := a.enrichSupportIssueContext(ctx, req)
	if err != nil {
		return supportIssueSummary{}, err
	}

	category, err := normalizeSupportIssueCategory(req.Category)
	if err != nil {
		return supportIssueSummary{}, err
	}
	priority, err := normalizeSupportIssuePriority(req.Priority)
	if err != nil {
		return supportIssueSummary{}, err
	}
	status, err := normalizeSupportIssueStatus(req.Status)
	if err != nil {
		return supportIssueSummary{}, err
	}
	assignedTeam, err := normalizeSupportIssueTeam(req.AssignedTeam)
	if err != nil {
		return supportIssueSummary{}, err
	}

	summary := strings.TrimSpace(req.Summary)
	description := strings.TrimSpace(req.Description)
	if summary == "" {
		return supportIssueSummary{}, errors.New("summary is required")
	}

	issueID := uuid.New()
	var resolvedAt any
	if supportIssueResolved(status) {
		resolvedAt = time.Now().UTC()
	}

	_, err = a.db.Exec(ctx, `
		INSERT INTO support_issues (
			id, account_id, app_id, message_id, category, priority, status, assigned_team,
			summary, description, created_by, updated_by, created_at, updated_at, resolved_at
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $11, NOW(), NOW(), $12)
	`, issueID, nullableUUID(req.AccountID), nullableUUID(req.AppID), nullableUUID(req.MessageID), category, priority, status, assignedTeam, summary, description, actor.ID, resolvedAt)
	if err != nil {
		return supportIssueSummary{}, err
	}

	items, err := a.listSupportIssues(ctx, supportIssueFilter{Search: issueID.String()})
	if err != nil {
		return supportIssueSummary{}, err
	}
	if len(items) == 0 {
		return supportIssueSummary{}, pgx.ErrNoRows
	}
	return items[0], nil
}

func (a *application) updateSupportIssue(ctx context.Context, issueID uuid.UUID, actor accountContext, req supportIssueUpdateRequest) (supportIssueSummary, error) {
	category, err := normalizeSupportIssueCategory(req.Category)
	if err != nil {
		return supportIssueSummary{}, err
	}
	priority, err := normalizeSupportIssuePriority(req.Priority)
	if err != nil {
		return supportIssueSummary{}, err
	}
	status, err := normalizeSupportIssueStatus(req.Status)
	if err != nil {
		return supportIssueSummary{}, err
	}
	assignedTeam, err := normalizeSupportIssueTeam(req.AssignedTeam)
	if err != nil {
		return supportIssueSummary{}, err
	}

	summary := strings.TrimSpace(req.Summary)
	description := strings.TrimSpace(req.Description)
	if summary == "" {
		return supportIssueSummary{}, errors.New("summary is required")
	}

	rootCause := nullableStringPtr(derefString(req.RootCause))
	resolutionNotes := nullableStringPtr(derefString(req.ResolutionNotes))

	var resolvedAt any
	if supportIssueResolved(status) {
		resolvedAt = time.Now().UTC()
	}

	tag, err := a.db.Exec(ctx, `
		UPDATE support_issues
		SET category = $2,
		    priority = $3,
		    status = $4,
		    assigned_team = $5,
		    summary = $6,
		    description = $7,
		    root_cause = $8,
		    resolution_notes = $9,
		    updated_by = $10,
		    updated_at = NOW(),
		    resolved_at = CASE
		    	WHEN $4 IN ('resolved', 'closed') THEN COALESCE(resolved_at, $11)
		    	ELSE NULL
		    END
		WHERE id = $1
	`, issueID, category, priority, status, assignedTeam, summary, description, rootCause, resolutionNotes, actor.ID, resolvedAt)
	if err != nil {
		return supportIssueSummary{}, err
	}
	if tag.RowsAffected() != 1 {
		return supportIssueSummary{}, pgx.ErrNoRows
	}

	items, err := a.listSupportIssues(ctx, supportIssueFilter{Search: issueID.String()})
	if err != nil {
		return supportIssueSummary{}, err
	}
	if len(items) == 0 {
		return supportIssueSummary{}, pgx.ErrNoRows
	}
	return items[0], nil
}

func applyAdminUserSupportStats(ctx context.Context, a *application, byID map[uuid.UUID]*adminUserSummary) error {
	rows, err := a.db.Query(ctx, `
		SELECT
			COALESCE(si.account_id, ap.owner_account_id) AS account_id,
			COUNT(*) FILTER (WHERE si.status NOT IN ('resolved', 'closed')),
			COUNT(*) FILTER (WHERE si.status IN ('resolved', 'closed'))
		FROM support_issues si
		LEFT JOIN apps ap ON ap.id = si.app_id
		GROUP BY COALESCE(si.account_id, ap.owner_account_id)
	`)
	if err != nil {
		return err
	}
	defer rows.Close()

	for rows.Next() {
		var accountID *uuid.UUID
		var openIssues int
		var resolvedIssues int
		if err := rows.Scan(&accountID, &openIssues, &resolvedIssues); err != nil {
			return err
		}
		if accountID == nil {
			continue
		}
		if item, ok := byID[*accountID]; ok {
			item.OpenIssueCount = openIssues
			item.ResolvedIssueCount = resolvedIssues
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}

	now := time.Now().UTC()
	for _, item := range byID {
		terminal := item.SentMessageCount + item.FailedMessageCount
		if terminal > 0 {
			item.MessageSuccessRate = roundMoney((float64(item.SentMessageCount) / float64(terminal)) * 100)
		} else {
			item.MessageSuccessRate = 100
		}

		score := 100
		switch {
		case terminal >= 10 && item.MessageSuccessRate < 80:
			score -= 35
		case terminal >= 10 && item.MessageSuccessRate < 90:
			score -= 20
		case terminal >= 10 && item.MessageSuccessRate < 95:
			score -= 10
		}

		if item.OpenIssueCount > 0 {
			score -= minInt(30, item.OpenIssueCount*10)
		}

		if item.LastActivityAt == nil {
			score -= 20
		} else {
			daysIdle := int(now.Sub(item.LastActivityAt.UTC()).Hours() / 24)
			switch {
			case daysIdle > 30:
				score -= 25
			case daysIdle > 14:
				score -= 15
			case daysIdle > 7:
				score -= 5
			}
		}

		if item.AppCount == 0 {
			score -= 10
		}

		if score < 0 {
			score = 0
		}
		item.HealthScore = score

		switch {
		case score >= 80:
			item.HealthState = "healthy"
		case score >= 55:
			item.HealthState = "watch"
		default:
			item.HealthState = "risk"
		}
	}
	return nil
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func derefString(value *string) string {
	if value == nil {
		return ""
	}
	return strings.TrimSpace(*value)
}

func (a *application) handleGetAppMessageTrace(w http.ResponseWriter, r *http.Request) {
	acc, ok := accountFromContext(r.Context())
	if !ok {
		errorJSON(w, http.StatusUnauthorized, "missing account context")
		return
	}

	appID, err := uuid.Parse(chi.URLParam(r, "appID"))
	if err != nil {
		errorJSON(w, http.StatusBadRequest, "invalid app id")
		return
	}
	messageID, err := uuid.Parse(chi.URLParam(r, "messageID"))
	if err != nil {
		errorJSON(w, http.StatusBadRequest, "invalid message id")
		return
	}

	allowed, err := a.requireAppMember(r.Context(), appID, acc.ID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			errorJSON(w, http.StatusForbidden, "app membership required")
			return
		}
		errorJSON(w, http.StatusInternalServerError, "failed to verify app access")
		return
	}
	if !allowed {
		errorJSON(w, http.StatusForbidden, "app membership required")
		return
	}

	trace, err := a.loadMessageTraceForApp(r.Context(), appID, messageID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			errorJSON(w, http.StatusNotFound, "message not found")
			return
		}
		errorJSON(w, http.StatusInternalServerError, "failed to load message trace")
		return
	}

	writeJSON(w, http.StatusOK, trace)
}

func (a *application) handleAdminMessageTrace(w http.ResponseWriter, r *http.Request) {
	messageID, err := uuid.Parse(chi.URLParam(r, "messageID"))
	if err != nil {
		errorJSON(w, http.StatusBadRequest, "invalid message id")
		return
	}

	trace, err := a.loadMessageTraceForAdmin(r.Context(), messageID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			errorJSON(w, http.StatusNotFound, "message not found")
			return
		}
		errorJSON(w, http.StatusInternalServerError, "failed to load message trace")
		return
	}

	writeJSON(w, http.StatusOK, trace)
}

func (a *application) handleListSupportIssues(w http.ResponseWriter, r *http.Request) {
	issues, err := a.listSupportIssues(r.Context(), parseSupportIssueFilter(r))
	if err != nil {
		errorJSON(w, http.StatusInternalServerError, "failed to load support issues")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"issues": issues})
}

func (a *application) handleCreateSupportIssue(w http.ResponseWriter, r *http.Request) {
	acc, ok := accountFromContext(r.Context())
	if !ok {
		errorJSON(w, http.StatusUnauthorized, "missing account context")
		return
	}

	var req supportIssueCreateRequest
	if err := readJSON(r, &req); err != nil {
		errorJSON(w, http.StatusBadRequest, err.Error())
		return
	}

	issue, err := a.createSupportIssue(r.Context(), acc, req)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			errorJSON(w, http.StatusNotFound, "linked record not found")
			return
		}
		errorJSON(w, http.StatusBadRequest, err.Error())
		return
	}

	writeJSON(w, http.StatusCreated, issue)
}

func (a *application) handleUpdateSupportIssue(w http.ResponseWriter, r *http.Request) {
	acc, ok := accountFromContext(r.Context())
	if !ok {
		errorJSON(w, http.StatusUnauthorized, "missing account context")
		return
	}

	issueID, err := uuid.Parse(chi.URLParam(r, "issueID"))
	if err != nil {
		errorJSON(w, http.StatusBadRequest, "invalid issue id")
		return
	}

	var req supportIssueUpdateRequest
	if err := readJSON(r, &req); err != nil {
		errorJSON(w, http.StatusBadRequest, err.Error())
		return
	}

	issue, err := a.updateSupportIssue(r.Context(), issueID, acc, req)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			errorJSON(w, http.StatusNotFound, "support issue not found")
			return
		}
		errorJSON(w, http.StatusBadRequest, err.Error())
		return
	}

	writeJSON(w, http.StatusOK, issue)
}

func topRiskClients(users []adminUserSummary, limit int) []adminUserSummary {
	items := append([]adminUserSummary(nil), users...)
	sort.SliceStable(items, func(i, j int) bool {
		if items[i].HealthScore != items[j].HealthScore {
			return items[i].HealthScore < items[j].HealthScore
		}
		if items[i].OpenIssueCount != items[j].OpenIssueCount {
			return items[i].OpenIssueCount > items[j].OpenIssueCount
		}
		return compareTimePtrDesc(items[i].LastActivityAt, items[j].LastActivityAt, items[i].CreatedAt, items[j].CreatedAt)
	})
	if len(items) > limit {
		items = items[:limit]
	}
	return items
}
