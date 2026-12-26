package handlers

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"testing"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/maulanashalihin/laju-go/app/models"
	"github.com/maulanashalihin/laju-go/app/queries"
	"github.com/maulanashalihin/laju-go/app/services"
	"github.com/maulanashalihin/laju-go/app/session"
	"github.com/pressly/goose/v3"
	"github.com/stretchr/testify/require"
)

func TestKelasPerGuruIndex(t *testing.T) {
	db, err := sql.Open("sqlite3", ":memory:")
	require.NoError(t, err)
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = db.Close() })
	require.NoError(t, goose.SetDialect("sqlite3"))
	require.NoError(t, goose.Up(db, filepath.Join("..", "..", "migrations")))
	now := time.Now()
	for _, q := range []struct {
		sql  string
		args []any
	}{
		{`INSERT INTO guru (id, nama, is_aktif) VALUES (1, 'Guru Uji', 1)`, nil},
		{`INSERT INTO kelas (id, kunci_kelas, angkatan, tipe, jenis_kelamin, level, frekuensi, jadwal, sub_index, nama_kelas, guru_id, kapasitas, jumlah_santri) VALUES (1, 'K', '40', 'Reguler', 'L', 'I', '1x/pekan', 'Senin, jam 20.00 WIB', 1, 'Kelas K', 1, 20, 0)`, nil},
		{`INSERT INTO santri (id, nama, kelas_id, status, level) VALUES (1, 'Santri Uji', 1, 'aktif', 'I')`, nil},
		{`INSERT INTO users (id, email, name, role) VALUES (9, 'ak@example.test', 'AK', 'admin_kelas')`, nil},
		{`INSERT INTO sessions (id, user_id, data, expires_at, created_at, updated_at) VALUES ('sid', 9, '{"user_id":9,"role":"admin_kelas"}', ?, ?, ?)`, []any{now.Add(time.Hour), now, now}},
	} {
		_, err := db.Exec(q.sql, q.args...)
		require.NoError(t, err)
	}
	q := queries.NewQuerier(db)
	store := session.New(q, nil, time.Hour)
	h := NewKelasPerGuruHandler(services.NewKelasService(q), store, services.NewInertiaService(services.NewAssetService("", "", false), store))
	app := fiber.New()
	app.Get("/app/kelas/per-guru", h.Index)

	req := httptest.NewRequest(http.MethodGet, "/app/kelas/per-guru?q=uji&guru=999&urut=-santri", nil)
	req.AddCookie(&http.Cookie{Name: "session_id", Value: "sid"})
	req.Header.Set("X-Inertia", "true")
	resp, err := app.Test(req, -1)
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, 200, resp.StatusCode)
	var page struct {
		Component string `json:"component"`
		Props     struct {
			Data    models.KelasPerGuru `json:"data"`
			Filters map[string]string   `json:"filters"`
		} `json:"props"`
	}
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&page))
	require.Equal(t, "app/KelasPerGuru", page.Component)
	require.Equal(t, map[string]string{"q": "uji", "guru": "999", "urut": "-santri"}, page.Props.Filters)
	require.Len(t, page.Props.Data.Guru, 1)
	require.Equal(t, 1, page.Props.Data.Guru[0].JumlahSantri)
	require.Equal(t, "Santri Uji", page.Props.Data.Guru[0].Kelas[0].Santri[0].Nama)
}

func TestKelasListReturnURL(t *testing.T) {
	for returnTo, want := range map[string]string{
		"":                                       "/app/kelas",
		"/app/kelas?q=a":                         "/app/kelas?q=a",
		"/app/kelas/per-guru":                    "/app/kelas/per-guru",
		"/app/kelas/per-guru?guru=2":             "/app/kelas/per-guru?guru=2",
		"/app/kelas/5":                           "/app/kelas",
		"/app/santri":                            "/app/kelas",
		"https://jahat.test/app/kelas":           "/app/kelas",
		"//jahat.test/app/kelas":                 "/app/kelas",
		"//jahat.test/app/kelas/per-guru?guru=2": "/app/kelas",
	} {
		var got, detail string
		app := fiber.New()
		app.Get("/", func(c *fiber.Ctx) error {
			got = kelasListReturnURL(c)
			detail = kelasDetailReturnURL(c, "7")
			return nil
		})
		_, err := app.Test(httptest.NewRequest("GET", "/?return_to="+url.QueryEscape(returnTo), nil))
		require.NoError(t, err)
		require.Equal(t, want, got, returnTo)
		if want == "/app/kelas" {
			require.Equal(t, "/app/kelas/7", detail)
		} else {
			require.Equal(t, fmt.Sprintf("/app/kelas/7?return_to=%s", url.QueryEscape(want)), detail)
		}
	}
}
