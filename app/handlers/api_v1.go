package handlers

import (
	"errors"
	"log/slog"
	"net/url"
	"strings"

	"github.com/gofiber/fiber/v2"
	"github.com/maulanashalihin/laju-go/app/models"
	"github.com/maulanashalihin/laju-go/app/services"
)

// APIV1Handler serves /api/v1: read-only dashboard data for other platforms.
// Every request carries an API key; there is no session or cookie.
type APIV1Handler struct {
	kunci  *services.APIKunciService
	data   *services.APIDataService
	appURL string
}

func NewAPIV1Handler(kunci *services.APIKunciService, data *services.APIDataService, appURL string) *APIV1Handler {
	return &APIV1Handler{kunci: kunci, data: data, appURL: appURL}
}

func (h *APIV1Handler) baseURL(c *fiber.Ctx) string {
	if h.appURL != "" {
		return h.appURL
	}
	return c.Protocol() + "://" + c.Hostname()
}

func apiGagal(c *fiber.Ctx, status int, kode, pesan string) error {
	return c.Status(status).JSON(fiber.Map{"error": kode, "pesan": pesan})
}

// Masuk checks the key and stores it for the endpoints below.
func (h *APIV1Handler) Masuk(c *fiber.Ctx) error {
	c.Set(fiber.HeaderCacheControl, "no-store")
	plain, ok := strings.CutPrefix(c.Get(fiber.HeaderAuthorization), "Bearer ")
	if !ok {
		c.Set(fiber.HeaderWWWAuthenticate, `Bearer realm="ruang-sanad-api"`)
		return apiGagal(c, fiber.StatusUnauthorized, "kunci_tidak_ada", "kirim header Authorization: Bearer <kunci API>")
	}
	k, err := h.kunci.Autentikasi(c.UserContext(), plain)
	if errors.Is(err, services.ErrAPIKunciInvalid) {
		c.Set(fiber.HeaderWWWAuthenticate, `Bearer realm="ruang-sanad-api", error="invalid_token"`)
		return apiGagal(c, fiber.StatusUnauthorized, "kunci_tidak_valid", err.Error())
	}
	if err != nil {
		return h.jawab(c, "", nil, 0, err)
	}
	c.Locals("api_kunci", k)
	return c.Next()
}

func apiKunciDari(c *fiber.Ctx) models.APIKunci {
	k, _ := c.Locals("api_kunci").(models.APIKunci)
	return k
}

// jawab writes the result and counts the request under a source name.
func (h *APIV1Handler) jawab(c *fiber.Ctx, sumber string, isi any, baris int, err error) error {
	if k := apiKunciDari(c); k.ID != 0 && sumber != "" {
		h.kunci.Catat(c.UserContext(), k.ID, sumber, baris, err != nil)
	}
	var g services.APIGalat
	switch {
	case err == nil:
		return c.JSON(isi)
	case errors.As(err, &g):
		status := map[string]int{services.APIGalatIzin: fiber.StatusForbidden, services.APIGalatTidakAda: fiber.StatusNotFound}[g.Kode]
		if status == 0 {
			status = fiber.StatusBadRequest
		}
		return apiGagal(c, status, g.Kode, g.Pesan)
	}
	slog.Error("api v1 gagal", "path", c.Path(), "error", err)
	return apiGagal(c, fiber.StatusInternalServerError, "kesalahan_server", "terjadi kesalahan di server; coba lagi sebentar lagi")
}

func (h *APIV1Handler) Info(c *fiber.Ctx) error {
	info, err := h.data.Info(c.UserContext(), apiKunciDari(c))
	return h.jawab(c, "", info, 0, err)
}

func (h *APIV1Handler) Sumber(c *fiber.Ctx) error {
	return h.jawab(c, "", fiber.Map{"versi_katalog": h.data.VersiKatalog(), "data": h.data.Sumber(apiKunciDari(c))}, 0, nil)
}

func (h *APIV1Handler) OpenAPI(c *fiber.Ctx) error {
	return h.jawab(c, "", h.data.OpenAPI(apiKunciDari(c), h.baseURL(c)), 0, nil)
}

// sumberTercatat keeps made-up names from a request out of the usage table.
func sumberTercatat(nama string, err error) string {
	var g services.APIGalat
	if errors.As(err, &g) && g.Kode == services.APIGalatTidakAda {
		return ""
	}
	return strings.Clone(nama)
}

func (h *APIV1Handler) Data(c *fiber.Ctx) error {
	nama := c.Params("sumber")
	hal, err := h.data.Baris(c.UserContext(), apiKunciDari(c), nama, c.Queries())
	n := 0
	if hal != nil {
		n = len(hal.Data)
	}
	return h.jawab(c, sumberTercatat(nama, err), hal, n, err)
}

func (h *APIV1Handler) Satu(c *fiber.Ctx) error {
	nama := c.Params("sumber")
	id, err := url.PathUnescape(c.Params("id"))
	if err != nil {
		return apiGagal(c, fiber.StatusBadRequest, services.APIGalatPermintaan, "id tidak valid")
	}
	row, err := h.data.Satu(c.UserContext(), apiKunciDari(c), nama, id)
	return h.jawab(c, sumberTercatat(nama, err), fiber.Map{"data": row}, 1, err)
}

func (h *APIV1Handler) Perubahan(c *fiber.Ctx) error {
	hasil, err := h.data.Perubahan(c.UserContext(), apiKunciDari(c), c.Queries())
	n := 0
	if hasil != nil {
		n = len(hasil.Data)
	}
	return h.jawab(c, "perubahan", hasil, n, err)
}

func (h *APIV1Handler) DaftarLaporan(c *fiber.Ctx) error {
	return h.jawab(c, "", fiber.Map{"data": h.data.DaftarLaporan(apiKunciDari(c))}, 0, nil)
}

func (h *APIV1Handler) Laporan(c *fiber.Ctx) error {
	nama := c.Params("nama")
	isi, err := h.data.Laporan(c.UserContext(), apiKunciDari(c), nama, h.baseURL(c), c.Queries())
	tercatat := sumberTercatat(nama, err)
	if tercatat != "" {
		tercatat = "laporan/" + tercatat
	}
	return h.jawab(c, tercatat, fiber.Map{"data": isi}, 1, err)
}

func (h *APIV1Handler) TidakAda(c *fiber.Ctx) error {
	if c.Method() != fiber.MethodGet {
		c.Set(fiber.HeaderAllow, fiber.MethodGet)
		return apiGagal(c, fiber.StatusMethodNotAllowed, "hanya_baca", "API ini hanya membaca; pakai GET")
	}
	return apiGagal(c, fiber.StatusNotFound, services.APIGalatTidakAda, "endpoint tidak ada; lihat /api/v1/openapi.json")
}
