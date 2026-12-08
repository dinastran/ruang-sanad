package handlers

import (
	"database/sql"
	"encoding/json"
	"io"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/gofiber/fiber/v2"
	"github.com/maulanashalihin/laju-go/app/models"
	"github.com/maulanashalihin/laju-go/app/queries"
	"github.com/maulanashalihin/laju-go/app/services"
	"github.com/pressly/goose/v3"
	"github.com/stretchr/testify/require"
)

func TestCsAiLeadSourceTriggersEndpoint(t *testing.T) {
	db, err := sql.Open("sqlite3", ":memory:")
	require.NoError(t, err)
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = db.Close() })
	require.NoError(t, goose.SetDialect("sqlite3"))
	require.NoError(t, goose.Up(db, filepath.Join("..", "..", "migrations")))
	q := queries.NewQuerier(db)
	leads := services.NewLeadService(q, services.NewSantriService(q, services.NewKelasEngineService(q)))
	ctx := t.Context()

	ctwa, err := leads.CreateSource(ctx, models.LeadSourceRequest{Nama: "SBAF CTWA", Jenis: "ctwa", IsAktif: true})
	require.NoError(t, err)
	require.NoError(t, leads.AddSourcePattern(ctx, ctwa, "Sepekan Bersama Al-Fatihah melalu WA ini"))
	off, err := leads.CreateSource(ctx, models.LeadSourceRequest{Nama: "CTWA Lama", Jenis: "ctwa", IsAktif: false})
	require.NoError(t, err)
	require.NoError(t, leads.AddSourcePattern(ctx, off, "iklan lama yang sudah berhenti"))
	other, err := leads.CreateSource(ctx, models.LeadSourceRequest{Nama: "Rujukan Alumni", Jenis: "lainnya", IsAktif: true})
	require.NoError(t, err)
	require.NoError(t, leads.AddSourcePattern(ctx, other, "saya dapat info dari alumni"))
	_, err = leads.CreateSource(ctx, models.LeadSourceRequest{Nama: "Salah Jenis", Jenis: "tiktok", IsAktif: true})
	require.ErrorContains(t, err, "jenis sumber")

	h := NewCsAiIngestHandler(leads, testIngestToken, []string{"0.0.0.0/0"})
	app := fiber.New()
	app.Get("/integrations/cs-ai/sumber-lead", h.Guard, h.LeadSourceTriggers)
	get := func(auth string) (int, []byte) {
		req := httptest.NewRequest("GET", "/integrations/cs-ai/sumber-lead", nil)
		if auth != "" {
			req.Header.Set("Authorization", auth)
		}
		resp, err := app.Test(req, -1)
		require.NoError(t, err)
		defer resp.Body.Close()
		raw, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, raw
	}

	code, _ := get("")
	require.Equal(t, fiber.StatusUnauthorized, code)

	code, raw := get("Bearer " + testIngestToken)
	require.Equal(t, fiber.StatusOK, code)
	var out struct {
		Pemicu []models.CSAILeadSourceTrigger `json:"pemicu"`
	}
	require.NoError(t, json.Unmarshal(raw, &out))
	got := map[string]string{}
	for _, p := range out.Pemicu {
		got[p.TeksNormal] = p.Jenis
	}
	// Seeded "LP Kelas Reguler Tahsin" is classed lpwa by the migration; the
	// seeded Meta default text has no jenis and is left out, as are inactive
	// sources and sources marked lainnya.
	require.Equal(t, map[string]string{
		"sepekan bersama al fatihah melalu wa ini":                  "ctwa",
		"saya ingin tanya tentang kelas reguler tahsin ruang sanad": "lpwa",
	}, got)
}
