package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	mqtt "github.com/eclipse/paho.mqtt.golang"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func (a *application) dispatchLoop(ctx context.Context) {
	ticker := time.NewTicker(a.cfg.DispatchInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if err := a.dispatchQueuedMessages(ctx); err != nil {
				a.logger.Printf("dispatch loop: %v", err)
			}
		}
	}
}

func (a *application) expireLoop(ctx context.Context) {
	ticker := time.NewTicker(1 * time.Minute)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			_, err := a.db.Exec(ctx, `
				UPDATE api_keys
				SET status = 'expired'
				WHERE status = 'active' AND expires_at < NOW()
			`)
			if err != nil {
				a.logger.Printf("expire loop: %v", err)
			}
		}
	}
}

func (a *application) deviceSweepLoop(ctx context.Context) {
	ticker := time.NewTicker(15 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			_, err := a.db.Exec(ctx, `
				UPDATE devices
				SET status = 'offline'
				WHERE last_seen IS NULL OR last_seen < NOW() - ($1 * interval '1 second')
			`, int(a.cfg.DeviceStaleAfter.Seconds()))
			if err != nil {
				a.logger.Printf("device sweep: %v", err)
			}
		}
	}
}

func (a *application) dispatchQueuedMessages(ctx context.Context) error {
	rows, err := a.db.Query(ctx, `
		SELECT m.id, m.app_id, m.api_key_id, m.to_number, m.correlation_id, m.message, a.pinned_device_id
		FROM messages m
		INNER JOIN apps a ON a.id = m.app_id
		WHERE direction = 'outbound' AND status = 'queued'
		ORDER BY m.created_at ASC
		LIMIT 25
	`)
	if err != nil {
		return err
	}
	defer rows.Close()

	type queuedMessage struct {
		ID            uuid.UUID
		AppID         uuid.UUID
		APIKeyID      *uuid.UUID
		To            string
		CorrelationID *string
		Message       string
		PinnedDevice  *string
	}

	queue := make([]queuedMessage, 0)
	for rows.Next() {
		var item queuedMessage
		if err := rows.Scan(&item.ID, &item.AppID, &item.APIKeyID, &item.To, &item.CorrelationID, &item.Message, &item.PinnedDevice); err != nil {
			return err
		}
		queue = append(queue, item)
	}

	for _, item := range queue {
		deviceID, err := a.selectDispatchDevice(ctx, item.PinnedDevice)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				continue
			}
			return err
		}

		tag, err := a.db.Exec(ctx, `
			UPDATE messages
			SET status = 'dispatching',
			    from_device = $2,
			    updated_at = NOW(),
			    error_text = NULL
			WHERE id = $1 AND status = 'queued'
		`, item.ID, deviceID)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			continue
		}

		payload, err := json.Marshal(outboundDeviceCommand{
			NotificationID: item.ID.String(),
			MessageID:      item.ID,
			AppID:          item.AppID,
			DeviceID:       deviceID,
			Recipient:      item.To,
			To:             item.To,
			Message:        item.Message,
			CorrelationID:  derefString(item.CorrelationID),
		})
		if err != nil {
			return err
		}
		if err := a.recordMessageEvent(ctx, item.ID, &item.AppID, "dispatching", "dispatching", map[string]any{
			"device_id":      deviceID,
			"topic":          a.resolveDeviceJobTopic(deviceID),
			"correlation_id": derefString(item.CorrelationID),
		}); err != nil {
			return err
		}
		topic := a.resolveDeviceJobTopic(deviceID)
		token := a.mqttClient.Publish(topic, 1, false, payload)
		if ok := token.WaitTimeout(10 * time.Second); !ok || token.Error() != nil {
			_, _ = a.db.Exec(ctx, `
				UPDATE messages
				SET status = 'queued',
				    error_text = $2,
				    updated_at = NOW()
				WHERE id = $1
			`, item.ID, "mqtt publish failed")
			_ = a.recordMessageEvent(ctx, item.ID, &item.AppID, "dispatch_retry", "queued", map[string]any{
				"error":          "mqtt publish failed",
				"correlation_id": derefString(item.CorrelationID),
			})
			continue
		}
		a.publishAppEvent(item.AppID, "message.dispatched", map[string]any{
			"message_id": item.ID,
			"device_id":  deviceID,
			"topic":      topic,
		})
	}
	return nil
}

func (a *application) selectDispatchDevice(ctx context.Context, pinnedDeviceID *string) (string, error) {
	if pinnedDeviceID != nil && strings.TrimSpace(*pinnedDeviceID) != "" {
		var deviceID string
		err := a.db.QueryRow(ctx, `
			SELECT id
			FROM devices
			WHERE id = $1
			  AND status = 'online'
			  AND last_seen > NOW() - ($2 * interval '1 second')
		`, strings.TrimSpace(*pinnedDeviceID), int(a.cfg.DeviceStaleAfter.Seconds())).Scan(&deviceID)
		return deviceID, err
	}
	return a.selectAvailableDevice(ctx)
}

// resolveDeviceJobTopic keeps legacy shared-topic deployments working while
// defaulting newer installs to per-device job topics that match the firmware.
func (a *application) resolveDeviceJobTopic(deviceID string) string {
	topic := strings.TrimSpace(a.cfg.MQTTDeviceJobTopic)
	if topic == "" {
		topic = "sms/send/{deviceId}"
	}

	replacer := strings.NewReplacer(
		"{deviceId}", deviceID,
		"{deviceID}", deviceID,
		":deviceId", deviceID,
		":deviceID", deviceID,
	)
	resolved := replacer.Replace(topic)
	if strings.HasSuffix(resolved, "/+") {
		return strings.TrimSuffix(resolved, "+") + deviceID
	}
	if strings.HasSuffix(resolved, "/*") {
		return strings.TrimSuffix(resolved, "*") + deviceID
	}
	return resolved
}

func (a *application) selectAvailableDevice(ctx context.Context) (string, error) {
	var deviceID string
	err := a.db.QueryRow(ctx, `
		SELECT d.id
		FROM devices d
		LEFT JOIN messages m
		  ON m.from_device = d.id
		 AND m.direction = 'outbound'
		 AND m.status = 'dispatching'
		WHERE d.status = 'online'
		  AND d.last_seen > NOW() - ($1 * interval '1 second')
		GROUP BY d.id, d.last_seen
		ORDER BY COUNT(m.id) ASC, d.last_seen DESC
		LIMIT 1
	`, int(a.cfg.DeviceStaleAfter.Seconds())).Scan(&deviceID)
	return deviceID, err
}

func (a *application) subscribeMQTT() error {
	subscriptions := map[string]mqtt.MessageHandler{
		"device/status/+":           a.handleMQTTDeviceStatus,
		"sms/receive/+":             a.handleMQTTInboundSMS,
		"sms/result/+":              a.handleMQTTDeviceResult,
		a.cfg.MQTTDeviceStatusTopic: a.handleMQTTLegacyDeviceStatus,
		a.cfg.MQTTAppSendTopic:      a.handleMQTTAppSend,
	}

	for topic, handler := range subscriptions {
		token := a.mqttClient.Subscribe(topic, 1, handler)
		if ok := token.WaitTimeout(10 * time.Second); !ok {
			return fmt.Errorf("subscribe timeout for %s", topic)
		}
		if err := token.Error(); err != nil {
			return fmt.Errorf("subscribe %s: %w", topic, err)
		}
	}
	return nil
}

func (a *application) handleMQTTDeviceStatus(_ mqtt.Client, msg mqtt.Message) {
	parts := strings.Split(msg.Topic(), "/")
	deviceID := parts[len(parts)-1]

	var payload deviceStatusPayload
	if err := json.Unmarshal(msg.Payload(), &payload); err != nil {
		a.logger.Printf("invalid device status payload: %v", err)
		return
	}
	if payload.Status == "" {
		payload.Status = "online"
	}
	if err := a.upsertDeviceStatus(context.Background(), deviceID, payload.Status, payload.Signal, payload.PhoneNumber, payload.Metadata); err != nil {
		a.logger.Printf("device status update failed: %v", err)
	}
}

func (a *application) handleMQTTInboundSMS(_ mqtt.Client, msg mqtt.Message) {
	parts := strings.Split(msg.Topic(), "/")
	deviceID := parts[len(parts)-1]
	var payload inboundDevicePayload
	if err := json.Unmarshal(msg.Payload(), &payload); err != nil {
		a.logger.Printf("invalid inbound sms payload: %v", err)
		return
	}
	if payload.ReceivedAt.IsZero() {
		payload.ReceivedAt = time.Now().UTC()
	}
	if _, err := a.insertInboundMessage(context.Background(), payload.AppID, deviceID, payload.From, payload.To, payload.Message, payload.ReceivedAt, "device"); err != nil {
		a.logger.Printf("save inbound message failed: %v", err)
	}
}

func (a *application) handleMQTTDeviceResult(_ mqtt.Client, msg mqtt.Message) {
	parts := strings.Split(msg.Topic(), "/")
	deviceID := parts[len(parts)-1]

	var payload deviceResultPayload
	if err := json.Unmarshal(msg.Payload(), &payload); err != nil {
		a.logger.Printf("invalid device result payload: %v", err)
		return
	}

	a.applyDeviceResult(deviceID, payload.MessageID, payload.Status, payload.Error, payload.ProviderReference)
}

func (a *application) handleMQTTLegacyDeviceStatus(_ mqtt.Client, msg mqtt.Message) {
	var payload legacyDeviceStatusPayload
	if err := json.Unmarshal(msg.Payload(), &payload); err != nil {
		a.logger.Printf("invalid legacy device status payload: %v", err)
		return
	}

	messageIDText := strings.TrimSpace(payload.MessageID)
	if messageIDText == "" {
		messageIDText = strings.TrimSpace(payload.NotificationID)
	}
	messageID, err := uuid.Parse(messageIDText)
	if err != nil {
		a.logger.Printf("invalid legacy device status message id: %v", err)
		return
	}

	status := strings.ToLower(strings.TrimSpace(payload.Status))
	if status == "" {
		if payload.Success {
			status = "sent"
		} else {
			status = "failed"
		}
	}

	a.applyDeviceResult(payload.DeviceID, messageID, status, payload.Error, payload.ProviderReference)
}

func (a *application) applyDeviceResult(deviceID string, messageID uuid.UUID, statusText, errText, providerReference string) {
	status := strings.ToLower(strings.TrimSpace(statusText))
	if status != "sent" {
		status = "failed"
	}

	_, err := a.db.Exec(context.Background(), `
		UPDATE messages
		SET status = $2,
		    error_text = $3,
		    provider_reference = $4,
		    updated_at = NOW()
		WHERE id = $1
	`, messageID, status, nullableString(errText), nullableString(providerReference))
	if err != nil {
		a.logger.Printf("update message result failed: %v", err)
		return
	}
	if err := a.recordMessageEvent(context.Background(), messageID, nil, "delivery_result", status, map[string]any{
		"device_id":          deviceID,
		"error":              strings.TrimSpace(errText),
		"provider_reference": strings.TrimSpace(providerReference),
	}); err != nil {
		a.logger.Printf("record message event failed: %v", err)
	}
	if status == "failed" {
		if err := a.refundMessageCharge(context.Background(), messageID); err != nil {
			a.logger.Printf("refund message charge failed: %v", err)
		}
	}

	var appID uuid.UUID
	err = a.db.QueryRow(context.Background(), `SELECT app_id FROM messages WHERE id = $1`, messageID).Scan(&appID)
	if err == nil {
		a.publishAppEvent(appID, "message."+status, map[string]any{
			"message_id": messageID,
			"device_id":  deviceID,
			"error":      errText,
			"reference":  providerReference,
		})
	}
}

func (a *application) handleMQTTAppSend(_ mqtt.Client, msg mqtt.Message) {
	parts := strings.Split(msg.Topic(), "/")
	if len(parts) < 4 {
		a.logger.Printf("invalid app send topic: %s", msg.Topic())
		return
	}
	appID, err := uuid.Parse(parts[1])
	if err != nil {
		a.logger.Printf("invalid app id in topic: %v", err)
		return
	}

	var payload mqttAppSendRequest
	if err := json.Unmarshal(msg.Payload(), &payload); err != nil {
		a.publishAppEvent(appID, "message.rejected", map[string]any{"reason": "invalid_json"})
		return
	}
	keyCtx, err := a.authenticateAPIKey(context.Background(), payload.APIKey)
	if err != nil || keyCtx.AppID != appID {
		a.publishAppEvent(appID, "message.rejected", map[string]any{"reason": "invalid_api_key"})
		return
	}
	if strings.TrimSpace(payload.To) == "" || strings.TrimSpace(payload.Message) == "" {
		a.publishAppEvent(appID, "message.rejected", map[string]any{"reason": "missing_fields"})
		return
	}
	message, err := a.enqueueOutboundMessage(context.Background(), appID, &keyCtx.ID, &keyCtx.CreatedByAccountID, keyCtx.CouponRedemptionID, payload.To, payload.Message, payload.CorrelationID, "mqtt")
	if err != nil {
		reason := "db_error"
		if errors.Is(err, errInsufficientWalletBalance) {
			reason = "insufficient_wallet_balance"
		} else if errors.Is(err, errCouponSMSQuotaExceeded) {
			reason = "coupon_sms_quota_exhausted"
		} else if errors.Is(err, errCouponAccessRevoked) {
			reason = "coupon_access_revoked"
		}
		a.publishAppEvent(appID, "message.rejected", map[string]any{"reason": reason})
		return
	}
	a.publishAppEvent(appID, "message.queued", map[string]any{
		"message_id":     message.ID,
		"correlation_id": payload.CorrelationID,
		"source":         "mqtt",
	})
}

func (a *application) upsertDeviceStatus(ctx context.Context, deviceID, status string, signal int, phoneNumber string, metadata map[string]any) error {
	if status == "" {
		status = "online"
	}
	if metadata == nil {
		metadata = map[string]any{}
	}
	rawMetadata, err := json.Marshal(metadata)
	if err != nil {
		return err
	}

	_, err = a.db.Exec(ctx, `
		INSERT INTO devices (id, phone_number, status, signal, metadata, last_seen, created_at)
		VALUES ($1, NULLIF($2, ''), $3, $4, $5::jsonb, NOW(), NOW())
		ON CONFLICT (id) DO UPDATE
		SET phone_number = COALESCE(NULLIF(EXCLUDED.phone_number, ''), devices.phone_number),
		    status = EXCLUDED.status,
		    signal = EXCLUDED.signal,
		    metadata = EXCLUDED.metadata,
		    last_seen = NOW()
	`, deviceID, phoneNumber, status, signal, jsonbValue(rawMetadata))
	return err
}

func (a *application) buildTopics(appID uuid.UUID) appTopics {
	return appTopics{
		RESTSend:       "/v1/sms/send",
		RESTMessages:   "/v1/messages",
		MQTTPublish:    fmt.Sprintf("%s/%s/sms/send", a.cfg.MQTTAppEventTopicPrefix, appID),
		MQTTEvents:     fmt.Sprintf("%s/%s/sms/events", a.cfg.MQTTAppEventTopicPrefix, appID),
		DeviceCommands: a.cfg.MQTTDeviceJobTopic,
	}
}

func (a *application) publishAppEvent(appID uuid.UUID, event string, payload map[string]any) {
	if a.mqttClient == nil || !a.mqttClient.IsConnected() {
		return
	}
	envelope := map[string]any{
		"event":       event,
		"app_id":      appID,
		"occurred_at": time.Now().UTC(),
		"payload":     payload,
	}
	body, err := json.Marshal(envelope)
	if err != nil {
		return
	}
	topic := fmt.Sprintf("%s/%s/sms/events", a.cfg.MQTTAppEventTopicPrefix, appID)
	token := a.mqttClient.Publish(topic, 1, false, body)
	token.WaitTimeout(3 * time.Second)
}

func (a *application) publishAppEventForKey(ctx context.Context, keyID uuid.UUID, event string, payload map[string]any) {
	var appID uuid.UUID
	if err := a.db.QueryRow(ctx, `SELECT app_id FROM api_keys WHERE id = $1`, keyID).Scan(&appID); err == nil {
		a.publishAppEvent(appID, event, payload)
	}
}
