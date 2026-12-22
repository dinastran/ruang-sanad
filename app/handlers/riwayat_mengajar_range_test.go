package handlers

import (
	"io"
	"net/http/httptest"
	"testing"

	"github.com/gofiber/fiber/v2"
	"github.com/maulanashalihin/laju-go/app/services"
	"github.com/stretchr/testify/require"
)

func TestRentangRiwayatMengajar(t *testing.T) {
	app := fiber.New()
	app.Get("/", func(c *fiber.Ctx) error {
		key, start, end := resolveRiwayatMengajarRange(c)
		return c.SendString(key + " " + start + " " + end)
	})
	today := services.HariIniRiayah()
	hari := func(n int) string { return today.AddDate(0, 0, -n).Format("2006-01-02") }

	for query, want := range map[string]string{
		"":             "30 " + hari(29) + " " + hari(0),
		"?range=14":    "14 " + hari(13) + " " + hari(0),
		"?range=bulan": "bulan " + today.Format("2006-01") + "-01 " + hari(0),
		"?range=custom&start=2026-12-01&end=2026-12-05": "custom 2026-12-01 2026-12-05",
	} {
		resp, err := app.Test(httptest.NewRequest("GET", "/"+query, nil))
		require.NoError(t, err)
		body, err := io.ReadAll(resp.Body)
		require.NoError(t, err)
		require.Equal(t, want, string(body), query)
	}
}
