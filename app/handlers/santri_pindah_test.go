package handlers

import (
	"database/sql"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/maulanashalihin/laju-go/app/queries"
	"github.com/maulanashalihin/laju-go/app/services"
	"github.com/maulanashalihin/laju-go/app/session"
	"github.com/pressly/goose/v3"
	"github.com/stretchr/testify/require"
)

// The page posts through Inertia, which shows a raw error overlay for any JSON
// answer. Every rejection must therefore redirect back with a flash message.
func TestPindahKelasDitolakKembaliDenganPesan(t *testing.T) {
	db, err := sql.Open("sqlite3", ":memory:")
	require.NoError(t, err)
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = db.Close() })
	require.NoError(t, goose.SetDialect("sqlite3"))
	require.NoError(t, goose.Up(db, filepath.Join("..", "..", "migrations")))
	for _, q := range []string{
		`INSERT INTO kelas (id, kunci_kelas, angkatan, tipe, jenis_kelamin, level, frekuensi, jadwal, sub_index, nama_kelas, kapasitas, jumlah_santri) VALUES
			(1, 'A', '42', 'Reguler', 'P', 'I', '2x/pekan', 'J', 1, 'Asal', 15, 1),
			(2, 'B', '42', 'Reguler', 'P', 'II', '2x/pekan', 'J', 1, 'Tujuan', 1, 1)`,
		`INSERT INTO santri (id, nama, jenis_kelamin, kelas_id, status, level) VALUES (1, 'Pindah', 'P', 1, 'aktif', 'II'), (2, 'Lama', 'P', 2, 'aktif', 'II')`,
	} {
		_, err := db.Exec(q)
		require.NoError(t, err)
	}
	q := queries.NewQuerier(db)
	store := session.New(q, nil, time.Hour)
	h := NewSantriHandler(services.NewSantriService(q, services.NewKelasEngineService(q)), nil, nil, nil, store,
		services.NewInertiaService(services.NewAssetService("", "", false), store))
	app := fiber.New()
	app.Post("/app/santri/:id/pindah", h.PindahKelas)

	for name, tc := range map[string]struct{ path, body, pesan string }{
		"kelas penuh":      {"/app/santri/1/pindah", `{"kelas_tujuan_id":2}`, "sudah penuh (kapasitas 1)"},
		"tujuan kosong":    {"/app/santri/1/pindah", `{}`, "Pilih kelas tujuan"},
		"body rusak":       {"/app/santri/1/pindah", `{`, "Pilih kelas tujuan"},
		"id santri ngawur": {"/app/santri/x/pindah", `{"kelas_tujuan_id":2}`, "Santri tidak ditemukan"},
		"santri tidak ada": {"/app/santri/99/pindah", `{"kelas_tujuan_id":2}`, "santri tidak ditemukan"},
		"tujuan tidak ada": {"/app/santri/1/pindah", `{"kelas_tujuan_id":99}`, "kelas tujuan tidak ditemukan"},
	} {
		t.Run(name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, tc.path, strings.NewReader(tc.body))
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("X-Inertia", "true")
			req.Header.Set("Referer", "/app/kelas/1")
			resp, err := app.Test(req, -1)
			require.NoError(t, err)
			defer resp.Body.Close()
			require.Equal(t, http.StatusSeeOther, resp.StatusCode)
			require.Equal(t, "/app/kelas/1", resp.Header.Get("Location"))
			pesan := ""
			for _, c := range resp.Cookies() {
				if c.Name == "flash_error" {
					pesan, err = url.QueryUnescape(c.Value)
					require.NoError(t, err)
				}
			}
			require.Contains(t, pesan, tc.pesan)
			var kelasID int64
			require.NoError(t, db.QueryRow(`SELECT kelas_id FROM santri WHERE id = 1`).Scan(&kelasID))
			require.EqualValues(t, 1, kelasID)
		})
	}
}
