package handlers

import (
	"io"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/maulanashalihin/laju-go/app/middlewares"
	"github.com/maulanashalihin/laju-go/app/queries"
	"github.com/maulanashalihin/laju-go/app/services"
	"github.com/maulanashalihin/laju-go/app/session"
	"github.com/stretchr/testify/require"
)

func TestIntegrasiAPIHanyaSuperAdminDanRahasiaTampilSekali(t *testing.T) {
	_, _, db := setupMCP(t)
	q := queries.NewQuerier(db)
	store := session.New(q, nil, time.Hour)
	users := services.NewUserService(q)
	inertia := services.NewInertiaService(services.NewAssetService("", "", false), store)
	kunci := services.NewAPIKunciService(q)
	data := services.NewAPIDataService(q, services.NewAIAgentService(q, nil, nil, nil, nil, nil, nil, nil, nil))
	require.NoError(t, data.Siapkan(t.Context()))
	h := NewIntegrasiAPIHandler(kunci, data, services.NewAPIWebhookService(q, data, []byte("rahasia"), nil), store, inertia, "https://dashboard.example.test")

	peran := "super_admin"
	app := fiber.New()
	app.Use(func(c *fiber.Ctx) error {
		sess, err := store.Get(c)
		if err != nil {
			return err
		}
		sess.Set("user_id", int64(1))
		sess.Set("role", peran)
		return c.Next()
	}, middlewares.RoleRequired(store, users, "super_admin"))
	app.Get("/app/integrasi-api", h.Index)
	app.Post("/app/integrasi-api/kunci", h.BuatKunci)
	app.Put("/app/integrasi-api/kunci/:id", h.UbahKunci)
	app.Delete("/app/integrasi-api/kunci/:id", h.CabutKunci)
	app.Post("/app/integrasi-api/webhook", h.BuatWebhook)
	app.Put("/app/integrasi-api/webhook/:id", h.UbahWebhook)
	app.Delete("/app/integrasi-api/webhook/:id", h.HapusWebhook)
	panggil := func(method, path, body string) (int, string) {
		t.Helper()
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Inertia", "true")
		res, err := app.Test(req, 10000)
		require.NoError(t, err)
		raw, _ := io.ReadAll(res.Body)
		require.NoError(t, res.Body.Close())
		return res.StatusCode, string(raw)
	}

	for _, p := range []string{"admin", "admin_kelas", "keuangan", "cs", "koordinator_guru", "guru"} {
		peran = p
		_, err := db.Exec(`UPDATE users SET role = ? WHERE id = 1`, p)
		require.NoError(t, err)
		status, isi := panggil("POST", "/app/integrasi-api/kunci", `{"nama":"Website","masa_berlaku_hari":90,"kelompok":["santri"]}`)
		require.NotEqual(t, 200, status, p)
		require.NotContains(t, isi, services.APIKunciPrefix)
	}
	daftar, err := kunci.Daftar(t.Context())
	require.NoError(t, err)
	require.Empty(t, daftar)

	peran = "super_admin"
	_, err = db.Exec(`UPDATE users SET role = 'super_admin' WHERE id = 1`)
	require.NoError(t, err)
	status, isi := panggil("POST", "/app/integrasi-api/kunci", `{"nama":"Website","masa_berlaku_hari":90,"kelompok":["santri"]}`)
	require.Equal(t, 200, status, isi)
	_, plain, ok := strings.Cut(isi, `"plaintext":"`)
	require.True(t, ok)
	plain, _, _ = strings.Cut(plain, `"`)
	status, isi = panggil("POST", "/app/integrasi-api/webhook", `{"nama":"Website","url":"https://contoh.id/hook","kunci_id":1}`)
	require.Equal(t, 200, status, isi)
	_, tanda, ok := strings.Cut(isi, `"rahasia":"`)
	require.True(t, ok)
	tanda, _, _ = strings.Cut(tanda, `"`)

	status, isi = panggil("GET", "/app/integrasi-api", "")
	require.Equal(t, 200, status)
	require.Contains(t, isi, "app/IntegrasiAPI")
	require.Contains(t, isi, "https://dashboard.example.test/api/v1")
	require.Contains(t, isi, "https://contoh.id/hook")
	require.NotContains(t, isi, plain)
	require.NotContains(t, isi, tanda)

	for _, salah := range []string{`{"nama":"x"}`, `{"nama":"Website","masa_berlaku_hari":90}`, `bukan json`} {
		status, isi = panggil("POST", "/app/integrasi-api/kunci", salah)
		require.Equal(t, 422, status)
		require.Contains(t, isi, "error")
	}
	status, isi = panggil("POST", "/app/integrasi-api/webhook", `{"nama":"Website","url":"http://10.0.0.1","kunci_id":1}`)
	require.Equal(t, 422, status)
	require.Contains(t, isi, "https")

	status, _ = panggil("PUT", "/app/integrasi-api/kunci/1", `{"kelompok":["santri","kelas"],"izin":["kontak"]}`)
	require.Equal(t, 303, status)
	status, _ = panggil("PUT", "/app/integrasi-api/webhook/1", `{"aktif":false}`)
	require.Equal(t, 303, status)
	k, err := kunci.Autentikasi(t.Context(), plain)
	require.NoError(t, err)
	require.Equal(t, []string{"santri", "kelas"}, k.Kelompok)
	status, _ = panggil("DELETE", "/app/integrasi-api/kunci/1", "")
	require.Equal(t, 303, status)
	_, err = kunci.Autentikasi(t.Context(), plain)
	require.ErrorIs(t, err, services.ErrAPIKunciInvalid)
	status, _ = panggil("PUT", "/app/integrasi-api/kunci/abc", `{}`)
	require.Equal(t, 400, status)
}
