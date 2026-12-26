package session

import (
	"net/http/httptest"
	"testing"

	"github.com/gofiber/fiber/v2"
	"github.com/stretchr/testify/require"
)

// A ";" ends a cookie value, so an unescaped message lost everything after it.
func TestFlashUtuh(t *testing.T) {
	const pesan = `2 kontak belum dikenal; centang "setuju", 100% + é`
	s := &Store{}
	app := fiber.New()
	app.Get("/isi", func(c *fiber.Ctx) error { s.Flash(c, "error", pesan); return nil })
	app.Get("/baca", func(c *fiber.Ctx) error { return c.SendString(s.GetFlash(c, "error")) })

	res, err := app.Test(httptest.NewRequest("GET", "/isi", nil))
	require.NoError(t, err)
	baca := func(cookie string) string {
		req := httptest.NewRequest("GET", "/baca", nil)
		req.Header.Set("Cookie", cookie)
		res, err := app.Test(req)
		require.NoError(t, err)
		buf := make([]byte, 200)
		n, _ := res.Body.Read(buf)
		return string(buf[:n])
	}
	require.Len(t, res.Cookies(), 1)
	require.Equal(t, pesan, baca("flash_error="+res.Cookies()[0].Value))
	require.Equal(t, "diskon 50% saja", baca("flash_error=diskon 50% saja"), "cookie dari versi sebelumnya")
}
