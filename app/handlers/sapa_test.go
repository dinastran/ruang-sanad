package handlers

import (
	"crypto/hmac"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gofiber/fiber/v2"
	"github.com/maulanashalihin/laju-go/app/queries"
	"github.com/maulanashalihin/laju-go/app/services"
	"github.com/pressly/goose/v3"
	"github.com/stretchr/testify/require"
)

func TestSapaWebhookRequiresSignature(t *testing.T) {
	db, err := sql.Open("sqlite3", ":memory:")
	require.NoError(t, err)
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = db.Close() })
	require.NoError(t, goose.SetDialect("sqlite3"))
	require.NoError(t, goose.Up(db, filepath.Join("..", "..", "migrations")))
	_, err = db.Exec(`INSERT INTO santri (id,nama,status,no_wa) VALUES (1,'Ahmad','aktif','081111111111')`)
	require.NoError(t, err)

	require.Nil(t, NewSapaWebhookHandler(nil, ""), "no secret = endpoint off")
	h := NewSapaWebhookHandler(services.NewSapaService(queries.NewQuerier(db), nil, nil), "rahasia")
	app := fiber.New()
	app.Post("/integrations/gowa/admin-kelas", h.Receive)

	body := `{"event":"message","payload":{"id":"X1","chat_id":"6281111111111@s.whatsapp.net","timestamp":"2026-12-01T03:00:00Z","body":"Assalamu'alaikum"}}`
	send := func(sig string) int {
		req := httptest.NewRequest("POST", "/integrations/gowa/admin-kelas", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		if sig != "" {
			req.Header.Set("X-Hub-Signature-256", sig)
		}
		resp, err := app.Test(req)
		require.NoError(t, err)
		return resp.StatusCode
	}
	require.Equal(t, 401, send(""))
	require.Equal(t, 401, send("sha256=00"))
	mac := hmac.New(sha256.New, []byte("rahasia"))
	mac.Write([]byte(body))
	require.Equal(t, 200, send("sha256="+hex.EncodeToString(mac.Sum(nil))))
	var n int
	require.NoError(t, db.QueryRow(`SELECT COUNT(*) FROM sapa_pesan WHERE santri_id = 1 AND arah = 'masuk'`).Scan(&n))
	require.Equal(t, 1, n)
}
