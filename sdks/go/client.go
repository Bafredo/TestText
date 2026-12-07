package devsms

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

const DefaultBaseURL = "https://devtext.site"

type Error struct {
	Message    string
	StatusCode int
	Details    map[string]any
}

func (e *Error) Error() string {
	return e.Message
}

type Options struct {
	BaseURL    string
	HTTPClient *http.Client
}

type Client struct {
	apiKey     string
	baseURL    string
	httpClient *http.Client
}

type SendRequest struct {
	To            string
	Message       string
	CorrelationID string
}

type SendResponse struct {
	MessageID         string
	Status            string
	To                string
	Message           string
	CorrelationID     string
	ProviderReference string
	CreatedAt         string
	UpdatedAt         string
}

type sendPayload struct {
	To            string `json:"to"`
	Message       string `json:"message"`
	CorrelationID string `json:"correlation_id,omitempty"`
}

type apiSendResponse struct {
	ID                string  `json:"id"`
	ToNumber          *string `json:"to_number"`
	Message           string  `json:"message"`
	Status            string  `json:"status"`
	CorrelationID     *string `json:"correlation_id"`
	ProviderReference *string `json:"provider_reference"`
	CreatedAt         *string `json:"created_at"`
	UpdatedAt         *string `json:"updated_at"`
}

func New(apiKey string, options *Options) (*Client, error) {
	apiKey = strings.TrimSpace(apiKey)
	if apiKey == "" {
		return nil, &Error{Message: "apiKey is required"}
	}

	baseURL := DefaultBaseURL
	httpClient := &http.Client{Timeout: 30 * time.Second}
	if options != nil {
		if strings.TrimSpace(options.BaseURL) != "" {
			baseURL = strings.TrimRight(strings.TrimSpace(options.BaseURL), "/")
		}
		if options.HTTPClient != nil {
			httpClient = options.HTTPClient
		}
	}

	return &Client{
		apiKey:     apiKey,
		baseURL:    strings.TrimRight(baseURL, "/"),
		httpClient: httpClient,
	}, nil
}

func (c *Client) Send(ctx context.Context, req SendRequest) (*SendResponse, error) {
	to := strings.TrimSpace(req.To)
	message := strings.TrimSpace(req.Message)
	correlationID := strings.TrimSpace(req.CorrelationID)

	if to == "" {
		return nil, &Error{Message: "to is required"}
	}
	if message == "" {
		return nil, &Error{Message: "message is required"}
	}

	payload := sendPayload{
		To:            to,
		Message:       message,
		CorrelationID: correlationID,
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/v1/sms/send", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("X-API-Key", c.apiKey)

	httpResp, err := c.httpClient.Do(httpReq)
	if err != nil {
		return nil, &Error{Message: err.Error()}
	}
	defer httpResp.Body.Close()

	raw, err := io.ReadAll(httpResp.Body)
	if err != nil {
		return nil, err
	}

	if httpResp.StatusCode < 200 || httpResp.StatusCode >= 300 {
		details := map[string]any{}
		_ = json.Unmarshal(raw, &details)
		message := fmt.Sprintf("DevSMS request failed with status %d", httpResp.StatusCode)
		if value, ok := details["error"].(string); ok && strings.TrimSpace(value) != "" {
			message = value
		}
		return nil, &Error{
			Message:    message,
			StatusCode: httpResp.StatusCode,
			Details:    details,
		}
	}

	var payloadResp apiSendResponse
	if err := json.Unmarshal(raw, &payloadResp); err != nil {
		return nil, err
	}

	return &SendResponse{
		MessageID:         payloadResp.ID,
		Status:            payloadResp.Status,
		To:                deref(payloadResp.ToNumber),
		Message:           payloadResp.Message,
		CorrelationID:     deref(payloadResp.CorrelationID),
		ProviderReference: deref(payloadResp.ProviderReference),
		CreatedAt:         deref(payloadResp.CreatedAt),
		UpdatedAt:         deref(payloadResp.UpdatedAt),
	}, nil
}

func deref(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}
