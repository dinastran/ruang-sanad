package routes

import (
	"database/sql"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gofiber/fiber/v2"
	"github.com/pressly/goose/v3"
	"github.com/stretchr/testify/require"
	_ "modernc.org/sqlite"

	"github.com/maulanashalihin/laju-go/app/handlers"
	"github.com/maulanashalihin/laju-go/app/queries"
	"github.com/maulanashalihin/laju-go/app/services"
)

func newAPIV1App(t *testing.T) (*fiber.App, *services.APIKunciService, *sql.DB) {
	t.Helper()
	db, err := sql.Open("sqlite", ":memory:")
	require.NoError(t, err)
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = db.Close() })
	require.NoError(t, goose.SetDialect("sqlite"))
	goose.SetLogger(goose.NopLogger())
	require.NoError(t, goose.Up(db, filepath.Join("..", "migrations")))
	_, err = db.Exec(`INSERT INTO users (id, name, email, role) VALUES (1, 'Admin', 'x@contoh.id', 'super_admin');
		INSERT INTO santri (id, nama, jenis_kelamin, no_wa) VALUES (1, 'Aisyah', 'P', '6281234567890'), (2, 'Bilal', 'L', '6281234567891')`)
	require.NoError(t, err)
	q := queries.NewQuerier(db)
	kunci := services.NewAPIKunciService(q)
	data := services.NewAPIDataService(q, services.NewAIAgentService(q, nil, nil, nil, nil, nil, nil, nil, nil))
	require.NoError(t, data.Siapkan(t.Context()))
	app := fiber.New()
	setupAPIV1Routes(app, handlers.NewAPIV1Handler(kunci, data, "https://contoh.id"))
	return app, kunci, db
}

func TestAPIV1(t *testing.T) {
	app, kunci, db := newAPIV1App(t)
	baru, err := kunci.Buat(t.Context(), 1, "Website", 90, []string{"santri"}, nil)
	require.NoError(t, err)

	panggil := func(method, path, auth string) (*http.Response, map[string]any) {
		t.Helper()
		req := httptest.NewRequest(method, path, nil)
		if auth != "" {
			req.Header.Set("Authorization", auth)
		}
		res, err := app.Test(req, 5000)
		require.NoError(t, err)
		raw, _ := io.ReadAll(res.Body)
		require.NoError(t, res.Body.Close())
		out := map[string]any{}
		require.NoError(t, json.Unmarshal(raw, &out), "%s %s: %s", method, path, raw)
		require.NotContains(t, string(raw), "62812345678")
		return res, out
	}
	bearer := "Bearer " + baru.Plaintext

	for _, auth := range []string{"", "Bearer salah", "Basic " + baru.Plaintext, baru.Plaintext} {
		res, isi := panggil("GET", "/api/v1/data/santri", auth)
		require.Equal(t, 401, res.StatusCode, auth)
		require.NotEmpty(t, res.Header.Get("WWW-Authenticate"))
		require.NotContains(t, isi, "data")
	}

	res, isi := panggil("GET", "/api/v1", bearer)
	require.Equal(t, 200, res.StatusCode)
	require.Equal(t, []any{"referensi", "santri"}, isi["kelompok"])
	require.Equal(t, "no-store", res.Header.Get("Cache-Control"))

	_, isi = panggil("GET", "/api/v1/data/santri?jenis_kelamin=P", bearer)
	require.Len(t, isi["data"], 1)
	require.Contains(t, isi, "setelah_berikutnya")
	_, isi = panggil("GET", "/api/v1/data/santri/2", bearer)
	require.Equal(t, "Bilal", isi["data"].(map[string]any)["nama"])
	_, isi = panggil("GET", "/api/v1/perubahan?setelah=0&sumber=santri", bearer)
	require.Empty(t, isi["data"], "hanya mencatat sejak API dipasang")
	_, err = db.Exec(`UPDATE santri SET nama = 'Bilal R' WHERE id = 2`)
	require.NoError(t, err)
	_, isi = panggil("GET", "/api/v1/perubahan?setelah=0&sumber=santri", bearer)
	require.Len(t, isi["data"], 1)
	for _, p := range []string{"/api/v1/sumber", "/api/v1/laporan"} {
		res, isi = panggil("GET", p, bearer)
		require.Equal(t, 200, res.StatusCode)
		require.Contains(t, isi, "data")
	}
	_, isi = panggil("GET", "/api/v1/openapi.json", bearer)
	require.Equal(t, "3.1.0", isi["openapi"])

	for path, status := range map[string]int{"/api/v1/data/santri/99": 404, "/api/v1/data/sessions": 404, "/api/v1/data/tagihan": 403, "/api/v1/data/santri?kolom=no_wa": 403,
		"/api/v1/data/santri?salah=1": 400, "/api/v1/apa/saja": 404, "/api/v1/laporan/tidak_ada": 404} {
		res, isi = panggil("GET", path, bearer)
		require.Equal(t, status, res.StatusCode, path)
		require.NotEmpty(t, isi["error"], path)
		require.NotEmpty(t, isi["pesan"], path)
	}
	for _, m := range []string{"POST", "PUT", "PATCH", "DELETE"} {
		res, _ = panggil(m, "/api/v1/data/santri/1", bearer)
		require.Equal(t, 405, res.StatusCode, m)
	}

	pakai, err := kunci.Pemakaian(t.Context())
	require.NoError(t, err)
	for _, p := range pakai {
		require.False(t, strings.Contains(p.Sumber, "sessions") || strings.Contains(p.Sumber, "tidak_ada"), "nama karangan tidak dicatat")
	}
	require.NoError(t, kunci.Cabut(t.Context(), baru.Kunci.ID))
	res, _ = panggil("GET", "/api/v1/data/santri", bearer)
	require.Equal(t, 401, res.StatusCode)
}

func TestAPIV1MembatasiPermintaan(t *testing.T) {
	app, kunci, _ := newAPIV1App(t)
	baru, err := kunci.Buat(t.Context(), 1, "Website", 90, []string{"santri"}, nil)
	require.NoError(t, err)
	req := func() int {
		r := httptest.NewRequest("GET", "/api/v1", nil)
		r.Header.Set("Authorization", "Bearer "+baru.Plaintext)
		res, err := app.Test(r, 5000)
		require.NoError(t, err)
		if res.StatusCode == 429 {
			require.NotEmpty(t, res.Header.Get("Retry-After"))
		}
		return res.StatusCode
	}
	for range 120 {
		require.Equal(t, 200, req())
	}
	require.Equal(t, 429, req())
}
