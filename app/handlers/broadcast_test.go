package handlers

import (
	"database/sql"
	"encoding/json"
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
	_ "modernc.org/sqlite"
)

func TestBroadcastPratinjauTempelNomor(t *testing.T) {
	db, err := sql.Open("sqlite", ":memory:")
	require.NoError(t, err)
	db.SetMaxOpenConns(1)
	defer db.Close()
	require.NoError(t, goose.SetDialect("sqlite"))
	require.NoError(t, goose.Up(db, filepath.Join("..", "..", "migrations")))
	_, err = db.Exec(`INSERT INTO leads (wa_chat_id, phone, nama) VALUES ('a@lid', '6281234567890', 'Siti'), ('b@lid', '6285712345678', 'Budi'), ('c@lid', '6281311112222', 'Citra')`)
	require.NoError(t, err)
	h := NewBroadcastHandler(services.NewBroadcastService(queries.NewQuerier(db), t.TempDir(), nil), nil, nil)
	app := fiber.New()
	app.Post("/pratinjau", h.Pratinjau)

	req := httptest.NewRequest(http.MethodPost, "/pratinjau", strings.NewReader(
		`{"filter":{"lead":{"aktif":true},"kecuali":["6285712345678"]},"tempel":"1. Siti 0812-3456-7890\n0899 9999 9999\nBu Ani"}`))
	req.Header.Set("Content-Type", "application/json")
	res, err := app.Test(req, -1)
	require.NoError(t, err)
	require.Equal(t, 200, res.StatusCode)
	var out struct {
		Total      int                             `json:"total"`
		Penerima   []struct{ Phone string }        `json:"penerima"`
		Dihapus    []struct{ Phone, Jenis string } `json:"dihapus"`
		TakTerbaca []string                        `json:"tak_terbaca"`
	}
	require.NoError(t, json.NewDecoder(res.Body).Decode(&out))
	require.Equal(t, 1, out.Total)
	require.Equal(t, "6281311112222", out.Penerima[0].Phone)
	require.Equal(t, []struct{ Phone, Jenis string }{{"6285712345678", "lead"}, {"6281234567890", "lead"}, {"6289999999999", ""}}, out.Dihapus)
	require.Equal(t, []string{"Bu Ani"}, out.TakTerbaca)
}

func TestPesanHapusPenerima(t *testing.T) {
	require.Equal(t, "2 penerima dihapus dari antrean", pesanHapusPenerima(2, 2, nil))
	require.Equal(t, "Tidak ada yang dihapus: nomor ini tidak sedang antre (sudah diproses atau bukan penerima)", pesanHapusPenerima(0, 2, nil))
	require.Equal(t, "1 penerima dihapus dari antrean; 2 nomor lain tidak sedang antre (sudah diproses atau bukan penerima); tidak terbaca: Bu Ani",
		pesanHapusPenerima(1, 3, []string{"Bu Ani"}))
}
