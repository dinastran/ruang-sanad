package services

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"strings"
)

// GowaMediaRequest sends an image, video, or file with a caption through the
// legacy REST Tools endpoints (/send/image, /send/video, /send/file). The key
// needs the REST Tools grant. These endpoints have no idempotency: a network
// error or a 5xx means the message may have gone out.
type GowaMediaRequest struct {
	DeviceID, Phone, Caption string
	Jenis                    string // gambar | video | file
	NamaFile                 string
	Data                     []byte
}

var gowaMediaPath = map[string][2]string{
	"gambar": {"/send/image", "image"},
	"video":  {"/send/video", "video"},
	"file":   {"/send/file", "file"},
}

type gowaLegacyBody struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	Results struct {
		MessageID string `json:"message_id"`
	} `json:"results"`
}

func (c *GowaAPIClient) SendMedia(ctx context.Context, r GowaMediaRequest) (GowaSendResult, error) {
	route, ok := gowaMediaPath[r.Jenis]
	if !ok {
		return GowaSendResult{}, &GowaAPIError{Code: "BAD_MEDIA", Msg: "jenis media tidak dikenal", Permanent: true}
	}
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	phone := strings.TrimSuffix(strings.TrimSpace(r.Phone), "@s.whatsapp.net") + "@s.whatsapp.net"
	_ = w.WriteField("phone", phone)
	if r.Caption != "" {
		_ = w.WriteField("caption", r.Caption)
	}
	part, err := w.CreateFormFile(route[1], r.NamaFile)
	if err != nil {
		return GowaSendResult{}, &GowaAPIError{Code: "BAD_REQUEST", Msg: err.Error(), Permanent: true}
	}
	if _, err := part.Write(r.Data); err != nil {
		return GowaSendResult{}, &GowaAPIError{Code: "BAD_REQUEST", Msg: err.Error(), Permanent: true}
	}
	if err := w.Close(); err != nil {
		return GowaSendResult{}, &GowaAPIError{Code: "BAD_REQUEST", Msg: err.Error(), Permanent: true}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.base+route[0], &buf)
	if err != nil {
		return GowaSendResult{}, &GowaAPIError{Code: "BAD_REQUEST", Msg: err.Error(), Permanent: true}
	}
	req.Header.Set("Authorization", "Bearer "+c.key)
	req.Header.Set("X-Device-Id", r.DeviceID)
	req.Header.Set("Content-Type", w.FormDataContentType())
	resp, err := c.http.Do(req)
	if err != nil {
		return GowaSendResult{}, err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	var out gowaLegacyBody
	_ = json.Unmarshal(raw, &out)
	if resp.StatusCode == http.StatusOK && strings.EqualFold(out.Code, "SUCCESS") {
		return GowaSendResult{State: "SENT", MessageID: out.Results.MessageID}, nil
	}
	e := &GowaAPIError{Status: resp.StatusCode, Code: out.Code, Msg: out.Message}
	switch {
	case resp.StatusCode == http.StatusTooManyRequests:
		e.Retryable = true
	case resp.StatusCode >= 400 && resp.StatusCode < 500:
		e.Permanent = true
	}
	// A 5xx stays ambiguous: the caller marks it uncertain.
	return GowaSendResult{}, e
}
