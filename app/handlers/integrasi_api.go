package handlers

import (
	"errors"
	"strconv"

	"github.com/gofiber/fiber/v2"
	"github.com/maulanashalihin/laju-go/app/models"
	"github.com/maulanashalihin/laju-go/app/queries"
	"github.com/maulanashalihin/laju-go/app/services"
	"github.com/maulanashalihin/laju-go/app/session"
)

// IntegrasiAPIHandler serves the "Integrasi API" page where the super admin
// manages API keys and webhooks.
type IntegrasiAPIHandler struct {
	kunci          *services.APIKunciService
	data           *services.APIDataService
	webhook        *services.APIWebhookService
	store          *session.Store
	inertiaService *services.InertiaService
	appURL         string
}

func NewIntegrasiAPIHandler(kunci *services.APIKunciService, data *services.APIDataService, webhook *services.APIWebhookService, store *session.Store, inertiaService *services.InertiaService, appURL string) *IntegrasiAPIHandler {
	return &IntegrasiAPIHandler{kunci: kunci, data: data, webhook: webhook, store: store, inertiaService: inertiaService, appURL: appURL}
}

const integrasiAPIPath = "/app/integrasi-api"

func (h *IntegrasiAPIHandler) Index(c *fiber.Ctx) error {
	sess, _ := h.store.Get(c)
	ctx := c.UserContext()
	kunci, err := h.kunci.Daftar(ctx)
	if err != nil {
		return err
	}
	webhook, err := h.webhook.Daftar(ctx)
	if err != nil {
		return err
	}
	pemakaian, err := h.kunci.Pemakaian(ctx)
	if err != nil {
		return err
	}
	base := h.appURL
	if base == "" {
		base = c.Protocol() + "://" + c.Hostname()
	}
	return h.inertiaService.Render(c, "app/IntegrasiAPI", fiber.Map{
		"user":           sessionUser(sess),
		"api_url":        base + "/api/v1",
		"kunci":          kunci,
		"webhook":        webhook,
		"pemakaian":      pemakaian,
		"kelompok":       services.APIKelompokSemua,
		"izin":           services.APIIzinSemua,
		"katalog":        h.data.Katalog(),
		"pencatat_aktif": h.data.PencatatAktif(),
	})
}

// galatJSON answers a fetch() call from the page.
func galatJSON(c *fiber.Ctx, err error) error {
	return c.Status(fiber.StatusUnprocessableEntity).JSON(fiber.Map{"error": err.Error()})
}

// BuatKunci returns the plaintext once as JSON, so the secret never passes
// through the session/flash store.
func (h *IntegrasiAPIHandler) BuatKunci(c *fiber.Ctx) error {
	sess, _ := h.store.Get(c)
	var req struct {
		Nama     string   `json:"nama"`
		Hari     int      `json:"masa_berlaku_hari"`
		Kelompok []string `json:"kelompok"`
		Izin     []string `json:"izin"`
	}
	if err := c.BodyParser(&req); err != nil {
		return galatJSON(c, errors.New("data tidak valid"))
	}
	baru, err := h.kunci.Buat(c.UserContext(), sessionUser(sess).ID, req.Nama, req.Hari, req.Kelompok, req.Izin)
	if err != nil {
		return galatJSON(c, err)
	}
	c.Set(fiber.HeaderCacheControl, "no-store")
	return c.JSON(baru)
}

// kembali flashes the outcome and returns to the page (router.put/delete).
func (h *IntegrasiAPIHandler) kembali(c *fiber.Ctx, berhasil string, err error) error {
	if err != nil {
		h.store.Flash(c, "error", err.Error())
	} else {
		h.store.Flash(c, "success", berhasil)
	}
	return h.inertiaService.Redirect(c, integrasiAPIPath)
}

func idParam(c *fiber.Ctx) (int64, error) {
	id, err := strconv.ParseInt(c.Params("id"), 10, 64)
	if err != nil || id <= 0 {
		return 0, fiber.ErrBadRequest
	}
	return id, nil
}

func (h *IntegrasiAPIHandler) UbahKunci(c *fiber.Ctx) error {
	id, err := idParam(c)
	if err != nil {
		return err
	}
	var req struct {
		Kelompok []string `json:"kelompok"`
		Izin     []string `json:"izin"`
	}
	if err := c.BodyParser(&req); err != nil {
		return fiber.ErrBadRequest
	}
	return h.kembali(c, "Izin kunci disimpan dan langsung berlaku.", h.kunci.UbahHak(c.UserContext(), id, req.Kelompok, req.Izin))
}

func (h *IntegrasiAPIHandler) CabutKunci(c *fiber.Ctx) error {
	id, err := idParam(c)
	if err != nil {
		return err
	}
	return h.kembali(c, "Kunci dicabut. Platform yang memakainya tidak bisa membaca data lagi.", h.kunci.Cabut(c.UserContext(), id))
}

// BuatWebhook returns the signing secret once as JSON.
func (h *IntegrasiAPIHandler) BuatWebhook(c *fiber.Ctx) error {
	var req struct {
		KunciID      int64    `json:"kunci_id"`
		Nama         string   `json:"nama"`
		URL          string   `json:"url"`
		Sumber       []string `json:"sumber"`
		SertakanData bool     `json:"sertakan_data"`
	}
	if err := c.BodyParser(&req); err != nil {
		return galatJSON(c, errors.New("data tidak valid"))
	}
	baru, err := h.webhook.Buat(c.UserContext(), models.APIWebhook{KunciID: req.KunciID, Nama: req.Nama, URL: req.URL, Sumber: req.Sumber, SertakanData: req.SertakanData})
	if errors.Is(err, queries.ErrAPIKunciTidakAda) {
		err = errors.New("pilih kunci API yang masih aktif")
	}
	if err != nil {
		return galatJSON(c, err)
	}
	c.Set(fiber.HeaderCacheControl, "no-store")
	return c.JSON(baru)
}

func (h *IntegrasiAPIHandler) UbahWebhook(c *fiber.Ctx) error {
	id, err := idParam(c)
	if err != nil {
		return err
	}
	var req struct {
		Aktif bool `json:"aktif"`
	}
	if err := c.BodyParser(&req); err != nil {
		return fiber.ErrBadRequest
	}
	pesan := "Webhook dimatikan. Perubahan tetap dicatat dan dikirim saat dinyalakan lagi."
	if req.Aktif {
		pesan = "Webhook dinyalakan. Perubahan yang tertunda dikirim dalam satu menit."
	}
	return h.kembali(c, pesan, h.webhook.SetAktif(c.UserContext(), id, req.Aktif))
}

func (h *IntegrasiAPIHandler) TesWebhook(c *fiber.Ctx) error {
	id, err := idParam(c)
	if err != nil {
		return err
	}
	err = h.webhook.Tes(c.UserContext(), id)
	if err != nil && !errors.Is(err, services.ErrAPIWebhookTidakAda) {
		err = errors.New("Tes gagal: penerima " + err.Error())
	}
	return h.kembali(c, "Tes berhasil diterima.", err)
}

func (h *IntegrasiAPIHandler) HapusWebhook(c *fiber.Ctx) error {
	id, err := idParam(c)
	if err != nil {
		return err
	}
	return h.kembali(c, "Webhook dihapus.", h.webhook.Hapus(c.UserContext(), id))
}
