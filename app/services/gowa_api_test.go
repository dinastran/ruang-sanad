package services

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"
)

func gowaTestServer(t *testing.T, status int, body string, check func(r *http.Request, payload map[string]string)) *GowaAPIClient {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		payload := map[string]string{}
		_ = json.Unmarshal(raw, &payload)
		if check != nil {
			check(r, payload)
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	c := NewGowaAPIClient(srv.URL+"/", "gwa_key")
	require.NotNil(t, c)
	return c
}

func TestGowaAPISendSent(t *testing.T) {
	c := gowaTestServer(t, 200, `{"request_id":"r1","state":"SENT","message_id":"m1"}`, func(r *http.Request, p map[string]string) {
		require.Equal(t, http.MethodPost, r.Method)
		require.Equal(t, "/api/v1/messages", r.URL.Path)
		require.Equal(t, "Bearer gwa_key", r.Header.Get("Authorization"))
		require.Equal(t, "admin-kelas", r.Header.Get("X-Device-Id"))
		require.Equal(t, "pengingat:1:2:2026-12-02T19:30", r.Header.Get("Idempotency-Key"))
		require.Equal(t, "628123456789@s.whatsapp.net", p["phone"])
		require.Equal(t, "Halo", p["message"])
	})
	res, err := c.Send(context.Background(), GowaSendRequest{DeviceID: "admin-kelas", Phone: "628123456789", Text: "Halo", IdempotencyKey: "pengingat:1:2:2026-12-02T19:30"})
	require.NoError(t, err)
	require.Equal(t, GowaSendResult{State: "SENT", RequestID: "r1", MessageID: "m1"}, res)
}

func TestGowaAPISendUncertain202(t *testing.T) {
	c := gowaTestServer(t, 202, `{"request_id":"r2","state":"UNCERTAIN"}`, nil)
	res, err := c.Send(context.Background(), GowaSendRequest{DeviceID: "d", Phone: "628123456789", Text: "x", IdempotencyKey: "key-00001"})
	require.NoError(t, err)
	require.Equal(t, "UNCERTAIN", res.State)
	require.Equal(t, "r2", res.RequestID)
}

// A key conflict is not a definite refusal: the first body may have been
// delivered, so the engine records it as uncertain.
func TestGowaAPIConflict409NotPermanent(t *testing.T) {
	c := gowaTestServer(t, 409, `{"error":"IDEMPOTENCY_CONFLICT"}`, nil)
	_, err := c.Send(context.Background(), GowaSendRequest{DeviceID: "d", Phone: "628123456789", Text: "x", IdempotencyKey: "key-00001"})
	var apiErr *GowaAPIError
	require.True(t, errors.As(err, &apiErr))
	require.False(t, apiErr.Permanent)
	require.False(t, apiErr.Retryable)
	require.Equal(t, "IDEMPOTENCY_CONFLICT", apiErr.Code)
}

func TestGowaAPIRetryable503Failed(t *testing.T) {
	c := gowaTestServer(t, 503, `{"error":"DEVICE_NOT_CONNECTED","state":"FAILED"}`, nil)
	_, err := c.Send(context.Background(), GowaSendRequest{DeviceID: "d", Phone: "628123456789", Text: "x", IdempotencyKey: "key-00001"})
	var apiErr *GowaAPIError
	require.True(t, errors.As(err, &apiErr))
	require.True(t, apiErr.Retryable)
	require.False(t, apiErr.Permanent)
}

func TestGowaAPIDeviceReady(t *testing.T) {
	c := gowaTestServer(t, 200, `{"device_id":"admin-kelas","is_connected":true,"is_logged_in":true}`, func(r *http.Request, _ map[string]string) {
		require.Equal(t, "/api/v1/devices/admin-kelas/status", r.URL.Path)
	})
	ok, err := c.DeviceReady(context.Background(), "admin-kelas")
	require.NoError(t, err)
	require.True(t, ok)
	c2 := gowaTestServer(t, 200, `{"is_connected":true,"is_logged_in":false}`, nil)
	ok, err = c2.DeviceReady(context.Background(), "admin-kelas")
	require.NoError(t, err)
	require.False(t, ok)
}

func TestGowaAPIRequestState(t *testing.T) {
	c := gowaTestServer(t, 200, `{"request_id":"r9","state":"SENT","message_id":"m9"}`, func(r *http.Request, _ map[string]string) {
		require.Equal(t, "/api/v1/messages/r9", r.URL.Path)
	})
	res, err := c.RequestState(context.Background(), "r9")
	require.NoError(t, err)
	require.Equal(t, GowaSendResult{State: "SENT", RequestID: "r9", MessageID: "m9"}, res)
}
