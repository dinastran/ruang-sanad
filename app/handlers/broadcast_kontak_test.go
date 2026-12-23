package handlers

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gofiber/fiber/v2"
	"github.com/maulanashalihin/laju-go/app/queries"
	"github.com/maulanashalihin/laju-go/app/services"
	"github.com/pressly/goose/v3"
	"github.com/stretchr/testify/require"
	"github.com/xuri/excelize/v2"
)

func TestBroadcastKontakUnggah(t *testing.T) {
	db, err := sql.Open("sqlite", ":memory:")
	require.NoError(t, err)
	db.SetMaxOpenConns(1)
	defer db.Close()
	require.NoError(t, goose.SetDialect("sqlite"))
	require.NoError(t, goose.Up(db, filepath.Join("..", "..", "migrations")))
	h := NewBroadcastKontakHandler(services.NewBroadcastService(queries.NewQuerier(db), t.TempDir(), nil), nil, nil)
	app := fiber.New(fiber.Config{BodyLimit: 21 << 20})
	app.Use(func(c *fiber.Ctx) error { c.Locals("user_id", int64(0)); return c.Next() })
	app.Get("/template", h.Template)
	app.Post("/pratinjau", h.Pratinjau)
	app.Post("/impor", h.Impor)

	kirim := func(path, isi string, kolom map[string]string) (int, map[string]any) {
		t.Helper()
		var buf bytes.Buffer
		w := multipart.NewWriter(&buf)
		if isi != "" {
			fw, err := w.CreateFormFile("file", "kontak.csv")
			require.NoError(t, err)
			_, _ = io.WriteString(fw, isi)
		}
		for k, v := range kolom {
			require.NoError(t, w.WriteField(k, v))
		}
		require.NoError(t, w.Close())
		req := httptest.NewRequest(http.MethodPost, path, &buf)
		req.Header.Set("Content-Type", w.FormDataContentType())
		res, err := app.Test(req, -1)
		require.NoError(t, err)
		out := map[string]any{}
		require.NoError(t, json.NewDecoder(res.Body).Decode(&out))
		return res.StatusCode, out
	}
	const isi = "nomor_wa,nama\n081234567890,Siti\n12,Salah\n"

	code, out := kirim("/pratinjau", isi, nil)
	require.Equal(t, 200, code)
	require.EqualValues(t, 1, out["valid"])
	require.EqualValues(t, 1, out["salah_total"])

	code, out = kirim("/impor", isi, map[string]string{"nama": "Alumni"})
	require.Equal(t, 200, code, out)
	daftar := out["daftar"].(map[string]any)
	require.EqualValues(t, 1, daftar["jumlah"])

	code, out = kirim("/impor", "nomor_wa\n081234567891\n", map[string]string{"daftar_id": "1"})
	require.Equal(t, 200, code, out)
	require.EqualValues(t, 1, out["baru"])

	for _, k := range []struct {
		path, isi string
		kolom     map[string]string
		pesan     string
	}{
		{"/pratinjau", "", nil, "pilih file"},
		{"/pratinjau", strings.Repeat("a", services.BroadcastMaxFileKontak+1), nil, "5 MB"},
		{"/impor", isi, nil, "nama daftar"},
		{"/impor", isi, map[string]string{"daftar_id": "abc", "nama": "X"}, "tidak ditemukan"},
	} {
		code, out = kirim(k.path, k.isi, k.kolom)
		require.Equal(t, 422, code, k.pesan)
		require.Contains(t, out["error"], k.pesan)
	}

	res, err := app.Test(httptest.NewRequest(http.MethodGet, "/template", nil), -1)
	require.NoError(t, err)
	require.Contains(t, res.Header.Get("Content-Disposition"), "template-kontak-broadcast.xlsx")
	f, err := excelize.OpenReader(res.Body)
	require.NoError(t, err)
	defer f.Close()
	rows, err := f.GetRows("Kontak")
	require.NoError(t, err)
	require.Equal(t, [][]string{{"nomor_wa", "nama", "program"}}, rows)
}
