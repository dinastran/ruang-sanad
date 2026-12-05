package handlers

import (
	"errors"
	"strconv"

	"github.com/gofiber/fiber/v2"
	"github.com/maulanashalihin/laju-go/app/models"
	"github.com/maulanashalihin/laju-go/app/services"
	"github.com/maulanashalihin/laju-go/app/session"
)

// SapaHandler serves /app/sapa-mahasantri: Admin Kelas' daily automatic
// greetings to santri through GOWA (queue, templates, settings, opt-out).
type SapaHandler struct {
	sapa           *services.SapaService
	store          *session.Store
	inertiaService *services.InertiaService
}

func NewSapaHandler(sapa *services.SapaService, store *session.Store, inertiaService *services.InertiaService) *SapaHandler {
	return &SapaHandler{sapa: sapa, store: store, inertiaService: inertiaService}
}

const sapaPath = "/app/sapa-mahasantri"

func (h *SapaHandler) Index(c *fiber.Ctx) error {
	sess, _ := h.store.Get(c)
	page, err := h.sapa.Halaman(c.UserContext())
	if err != nil {
		return err
	}
	return h.inertiaService.Render(c, "app/SapaMahasantri", fiber.Map{"user": sessionUser(sess), "page": page, "tab": c.Query("tab", ""), "santri": c.QueryInt("santri", 0)})
}

// done flashes the result and redirects back. Only input errors are shown
// verbatim; anything else is logged by Fiber and shown generically.
func (h *SapaHandler) done(c *fiber.Ctx, err error, ok string) error {
	switch {
	case err == nil:
		h.store.Flash(c, "success", ok)
	case errors.Is(err, services.ErrSapaInput), errors.Is(err, services.ErrSapaTidakAda):
		h.store.Flash(c, "error", err.Error())
	default:
		return err
	}
	return h.inertiaService.Back(c, sapaPath)
}

func sapaID(c *fiber.Ctx, key string) (int64, error) {
	id, err := strconv.ParseInt(c.Params(key), 10, 64)
	if err != nil || id <= 0 {
		return 0, services.ErrSapaTidakAda
	}
	return id, nil
}

func userID(c *fiber.Ctx) int64 {
	id, _ := c.Locals("user_id").(int64)
	return id
}

func (h *SapaHandler) SimpanPengaturan(c *fiber.Ctx) error {
	var in models.SapaPengaturan
	if err := c.BodyParser(&in); err != nil {
		return h.done(c, errors.Join(services.ErrSapaInput, errors.New("pengaturan tidak valid")), "")
	}
	return h.done(c, h.sapa.SimpanPengaturan(c.UserContext(), userID(c), in), "Pengaturan disimpan")
}

// Saklar is the emergency switch for every send from the Admin Kelas number.
func (h *SapaHandler) Saklar(c *fiber.Ctx) error {
	var in struct {
		Aktif bool `json:"aktif"`
	}
	if err := c.BodyParser(&in); err != nil {
		return h.done(c, errors.Join(services.ErrSapaInput, errors.New("saklar tidak valid")), "")
	}
	msg := "Kiriman nomor Admin Kelas dihentikan"
	if in.Aktif {
		msg = "Kiriman nomor Admin Kelas berjalan lagi"
	}
	return h.done(c, h.sapa.SetSaklar(c.UserContext(), userID(c), in.Aktif), msg)
}

func (h *SapaHandler) BuatTemplate(c *fiber.Ctx) error {
	var in models.SapaTemplateInput
	if err := c.BodyParser(&in); err != nil {
		return h.done(c, errors.Join(services.ErrSapaInput, errors.New("template tidak valid")), "")
	}
	return h.done(c, h.sapa.BuatTemplate(c.UserContext(), in), "Template ditambahkan")
}

func (h *SapaHandler) UbahTemplate(c *fiber.Ctx) error {
	id, err := sapaID(c, "id")
	if err != nil {
		return h.done(c, err, "")
	}
	var in models.SapaTemplateInput
	if err := c.BodyParser(&in); err != nil {
		return h.done(c, errors.Join(services.ErrSapaInput, errors.New("template tidak valid")), "")
	}
	return h.done(c, h.sapa.UbahTemplate(c.UserContext(), id, in), "Template disimpan")
}

func (h *SapaHandler) TambahAntrean(c *fiber.Ctx) error {
	var in struct {
		SantriID int64  `json:"santri_id"`
		Tanggal  string `json:"tanggal"`
	}
	if err := c.BodyParser(&in); err != nil {
		return h.done(c, errors.Join(services.ErrSapaInput, errors.New("data tidak valid")), "")
	}
	return h.done(c, h.sapa.TambahManual(c.UserContext(), userID(c), in.SantriID, in.Tanggal), "Santri ditambahkan ke antrean")
}

func (h *SapaHandler) Batalkan(c *fiber.Ctx) error {
	id, err := sapaID(c, "id")
	if err != nil {
		return h.done(c, err, "")
	}
	return h.done(c, h.sapa.Batalkan(c.UserContext(), id), "Dibatalkan; slot diisi santri berikutnya")
}

func (h *SapaHandler) Tunda(c *fiber.Ctx) error {
	id, err := sapaID(c, "id")
	if err != nil {
		return h.done(c, err, "")
	}
	var in struct {
		Tanggal string `json:"tanggal"`
	}
	_ = c.BodyParser(&in)
	return h.done(c, h.sapa.Tunda(c.UserContext(), id, in.Tanggal), "Sapaan dipindah ke "+in.Tanggal)
}

func (h *SapaHandler) UbahPesan(c *fiber.Ctx) error {
	id, err := sapaID(c, "id")
	if err != nil {
		return h.done(c, err, "")
	}
	var in struct {
		Pesan string `json:"pesan"`
	}
	_ = c.BodyParser(&in)
	return h.done(c, h.sapa.UbahPesan(c.UserContext(), id, in.Pesan), "Pesan disimpan")
}

func (h *SapaHandler) KirimUlang(c *fiber.Ctx) error {
	id, err := sapaID(c, "id")
	if err != nil {
		return h.done(c, err, "")
	}
	return h.done(c, h.sapa.KirimUlang(c.UserContext(), id), "Dimasukkan lagi ke antrean hari ini")
}

func (h *SapaHandler) Optout(c *fiber.Ctx) error {
	var in struct {
		SantriID int64  `json:"santri_id"`
		Alasan   string `json:"alasan"`
	}
	if err := c.BodyParser(&in); err != nil {
		return h.done(c, errors.Join(services.ErrSapaInput, errors.New("data tidak valid")), "")
	}
	return h.done(c, h.sapa.Optout(c.UserContext(), userID(c), in.SantriID, in.Alasan), "Santri tidak akan disapa otomatis")
}

func (h *SapaHandler) HapusOptout(c *fiber.Ctx) error {
	id, err := sapaID(c, "sid")
	if err != nil {
		return h.done(c, err, "")
	}
	return h.done(c, h.sapa.HapusOptout(c.UserContext(), id), "Santri bisa disapa otomatis lagi")
}

// CariSantri is a JSON endpoint for the add-to-queue picker.
func (h *SapaHandler) CariSantri(c *fiber.Ctx) error {
	rows, err := h.sapa.CariSantri(c.UserContext(), c.Query("q"))
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "Gagal mencari santri"})
	}
	return c.JSON(fiber.Map{"items": rows})
}

// --- Kotak masuk (JSON for the inbox tab; fetch() carries X-XSRF-TOKEN) ---------

func (h *SapaHandler) jsonErr(c *fiber.Ctx, err error) error {
	switch {
	case errors.Is(err, services.ErrSapaTidakAda):
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": err.Error()})
	case errors.Is(err, services.ErrSapaInput):
		return c.Status(fiber.StatusUnprocessableEntity).JSON(fiber.Map{"error": err.Error()})
	default:
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "Terjadi kesalahan; coba lagi"})
	}
}

func (h *SapaHandler) KotakMasuk(c *fiber.Ctx) error {
	list, counts, err := h.sapa.KotakMasuk(c.UserContext(), c.Query("status"))
	if err != nil {
		return h.jsonErr(c, err)
	}
	return c.JSON(fiber.Map{"items": list, "jumlah": counts})
}

func (h *SapaHandler) Percakapan(c *fiber.Ctx) error {
	id, err := sapaID(c, "sid")
	if err != nil {
		return h.jsonErr(c, err)
	}
	t, err := h.sapa.Percakapan(c.UserContext(), id)
	if err != nil {
		return h.jsonErr(c, err)
	}
	return c.JSON(t)
}

func (h *SapaHandler) Balas(c *fiber.Ctx) error {
	id, err := sapaID(c, "sid")
	if err != nil {
		return h.jsonErr(c, err)
	}
	var in struct {
		Pesan string `json:"pesan"`
	}
	if err := c.BodyParser(&in); err != nil {
		return h.jsonErr(c, errors.Join(services.ErrSapaInput, errors.New("balasan tidak valid")))
	}
	if err := h.sapa.Balas(c.UserContext(), userID(c), id, in.Pesan); err != nil {
		return h.jsonErr(c, err)
	}
	return c.JSON(fiber.Map{"ok": true})
}

func (h *SapaHandler) StatusPercakapan(c *fiber.Ctx) error {
	id, err := sapaID(c, "sid")
	if err != nil {
		return h.jsonErr(c, err)
	}
	var in struct {
		Status string `json:"status"`
	}
	_ = c.BodyParser(&in)
	if err := h.sapa.UbahStatusPercakapan(c.UserContext(), id, in.Status); err != nil {
		return h.jsonErr(c, err)
	}
	return c.JSON(fiber.Map{"ok": true})
}

func (h *SapaHandler) BuatUlangDraf(c *fiber.Ctx) error {
	id, err := sapaID(c, "sid")
	if err != nil {
		return h.jsonErr(c, err)
	}
	if err := h.sapa.BuatUlangDraf(c.UserContext(), id); err != nil {
		return h.jsonErr(c, err)
	}
	return c.JSON(fiber.Map{"ok": true})
}

// --- GOWA webhook (machine endpoint, outside /app) --------------------------------

// SapaWebhookHandler receives GOWA events of the admin_kelas device, signed
// with the device webhook secret (X-Hub-Signature-256).
type SapaWebhookHandler struct {
	sapa   *services.SapaService
	secret string
}

func NewSapaWebhookHandler(sapa *services.SapaService, secret string) *SapaWebhookHandler {
	if secret == "" {
		return nil
	}
	return &SapaWebhookHandler{sapa: sapa, secret: secret}
}

func (h *SapaWebhookHandler) Receive(c *fiber.Ctx) error {
	body := c.Body()
	if !services.VerifyGowaSignature(body, c.Get("X-Hub-Signature-256"), h.secret) {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": services.ErrSapaWebhookSignature.Error()})
	}
	res, err := h.sapa.TerimaWebhook(c.UserContext(), body)
	if err != nil {
		// 5xx makes GOWA retry the delivery.
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "gagal menyimpan pesan"})
	}
	return c.JSON(fiber.Map{"ok": true, "disimpan": res.Disimpan, "alasan": res.Alasan})
}

// --- Analisis & temuan (PR 3) -----------------------------------------------------

func (h *SapaHandler) MintaAnalisis(c *fiber.Ctx) error {
	id, err := sapaID(c, "sid")
	if err != nil {
		return h.jsonErr(c, err)
	}
	if err := h.sapa.MintaAnalisis(c.UserContext(), id); err != nil {
		return h.jsonErr(c, err)
	}
	return c.JSON(fiber.Map{"ok": true})
}

func (h *SapaHandler) SelesaikanTindakLanjut(c *fiber.Ctx) error {
	id, err := sapaID(c, "id")
	if err != nil {
		return h.jsonErr(c, err)
	}
	var in struct {
		Catatan string `json:"catatan"`
	}
	_ = c.BodyParser(&in)
	if err := h.sapa.SelesaikanTindakLanjut(c.UserContext(), userID(c), id, in.Catatan); err != nil {
		return h.jsonErr(c, err)
	}
	return c.JSON(fiber.Map{"ok": true})
}

func (h *SapaHandler) Temuan(c *fiber.Ctx) error {
	hari, _ := strconv.ParseInt(c.Query("hari", "30"), 10, 64)
	halaman, _ := strconv.ParseInt(c.Query("halaman", "1"), 10, 64)
	res, err := h.sapa.Temuan(c.UserContext(), c.Query("jenis"), hari, halaman)
	if err != nil {
		return h.jsonErr(c, err)
	}
	return c.JSON(res)
}

// Dashboard returns the Sapa Mahasantri dashboard for a period (JSON).
func (h *SapaHandler) Dashboard(c *fiber.Ctx) error {
	p, err := services.ParseSapaPeriode(c.Query("preset"), c.Query("bulan"), c.Query("tanggal"), c.Query("dari"), c.Query("sampai"), services.HariIniRiayah())
	if err != nil {
		return h.jsonErr(c, err)
	}
	d, err := h.sapa.Dashboard(c.UserContext(), p)
	if err != nil {
		return h.jsonErr(c, err)
	}
	return c.JSON(d)
}
