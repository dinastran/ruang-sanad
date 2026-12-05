package services

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// GOWA private API (docs/private-api-keys.md in the GOWA repo): a Bearer key
// bound to one device, an Idempotency-Key on every send, and a result state
// (SENT / UNCERTAIN / PENDING). Used for the Admin Kelas number.

type GowaSendRequest struct{ DeviceID, Phone, Text, IdempotencyKey string }

// GowaSendResult.State: SENT, UNCERTAIN, PENDING (or FAILED in an error).
type GowaSendResult struct{ State, RequestID, MessageID string }

// GowaGateway is what the Admin Kelas outbox needs from GOWA.
type GowaGateway interface {
	Send(ctx context.Context, r GowaSendRequest) (GowaSendResult, error)
	RequestState(ctx context.Context, requestID string) (GowaSendResult, error)
	DeviceReady(ctx context.Context, deviceID string) (bool, error)
}

// GowaAPIError is a definite answer from GOWA. Permanent: do not retry.
// Retryable: nothing was sent, retry later with the same key. A network
// error or timeout is returned as a plain error: the send may have happened.
type GowaAPIError struct {
	Status               int
	Code, Msg            string
	Permanent, Retryable bool
}

func (e *GowaAPIError) Error() string {
	if e.Msg != "" {
		return fmt.Sprintf("GOWA HTTP %d %s: %s", e.Status, e.Code, e.Msg)
	}
	return fmt.Sprintf("GOWA HTTP %d %s", e.Status, e.Code)
}

type GowaAPIClient struct {
	base, key string
	http      *http.Client
}

// NewGowaAPIClient returns nil when the URL or key is missing.
func NewGowaAPIClient(baseURL, apiKey string) *GowaAPIClient {
	baseURL, apiKey = strings.TrimRight(strings.TrimSpace(baseURL), "/"), strings.TrimSpace(apiKey)
	if baseURL == "" || apiKey == "" {
		return nil
	}
	return &GowaAPIClient{base: baseURL, key: apiKey, http: &http.Client{Timeout: 30 * time.Second}}
}

type gowaAPIBody struct {
	RequestID   string `json:"request_id"`
	State       string `json:"state"`
	MessageID   string `json:"message_id"`
	Error       string `json:"error"`
	Note        string `json:"note"`
	IsConnected bool   `json:"is_connected"`
	IsLoggedIn  bool   `json:"is_logged_in"`
}

func (c *GowaAPIClient) do(ctx context.Context, method, path string, body []byte, header map[string]string) (int, gowaAPIBody, error) {
	var rd io.Reader
	if body != nil {
		rd = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.base+path, rd)
	if err != nil {
		return 0, gowaAPIBody{}, &GowaAPIError{Code: "BAD_REQUEST", Msg: err.Error(), Permanent: true}
	}
	req.Header.Set("Authorization", "Bearer "+c.key)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	for k, v := range header {
		req.Header.Set(k, v)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return 0, gowaAPIBody{}, err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	var out gowaAPIBody
	_ = json.Unmarshal(raw, &out)
	return resp.StatusCode, out, nil
}

func gowaAPIErr(status int, out gowaAPIBody) error {
	e := &GowaAPIError{Status: status, Code: out.Error, Msg: out.Note}
	// Only answers that say nothing was sent are Retryable or Permanent. Any
	// other 5xx (RECONCILIATION_REQUIRED, a proxy's 502/504) may follow a
	// delivered message, so it is left ambiguous and replayed with the same key.
	switch {
	case status == http.StatusTooManyRequests:
		e.Retryable = true
	case status == http.StatusServiceUnavailable && (out.State == "FAILED" || out.Error == "DEVICE_NOT_CONNECTED" || out.Error == "KEY_STORE_UNAVAILABLE"):
		e.Retryable = true
	case status == http.StatusConflict && out.Error == "IDEMPOTENCY_CONFLICT":
		// handled by the caller as uncertain
	case status >= 400 && status < 500:
		e.Permanent = true
	}
	return e
}

func (c *GowaAPIClient) Send(ctx context.Context, r GowaSendRequest) (GowaSendResult, error) {
	phone := strings.TrimSuffix(strings.TrimSpace(r.Phone), "@s.whatsapp.net") + "@s.whatsapp.net"
	body, _ := json.Marshal(map[string]string{"phone": phone, "message": r.Text})
	status, out, err := c.do(ctx, http.MethodPost, "/api/v1/messages", body, map[string]string{
		"X-Device-Id": r.DeviceID, "Idempotency-Key": r.IdempotencyKey,
	})
	if err != nil {
		return GowaSendResult{}, err
	}
	if status == http.StatusOK || status == http.StatusAccepted {
		return GowaSendResult{State: out.State, RequestID: out.RequestID, MessageID: out.MessageID}, nil
	}
	return GowaSendResult{}, gowaAPIErr(status, out)
}

func (c *GowaAPIClient) RequestState(ctx context.Context, requestID string) (GowaSendResult, error) {
	status, out, err := c.do(ctx, http.MethodGet, "/api/v1/messages/"+url.PathEscape(requestID), nil, nil)
	if err != nil {
		return GowaSendResult{}, err
	}
	if status != http.StatusOK {
		return GowaSendResult{}, gowaAPIErr(status, out)
	}
	return GowaSendResult{State: out.State, RequestID: out.RequestID, MessageID: out.MessageID}, nil
}

func (c *GowaAPIClient) DeviceReady(ctx context.Context, deviceID string) (bool, error) {
	status, out, err := c.do(ctx, http.MethodGet, "/api/v1/devices/"+url.PathEscape(deviceID)+"/status", nil, nil)
	if err != nil {
		return false, err
	}
	if status != http.StatusOK {
		return false, gowaAPIErr(status, out)
	}
	return out.IsConnected && out.IsLoggedIn, nil
}
