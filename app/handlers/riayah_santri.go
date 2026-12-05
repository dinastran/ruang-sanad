package handlers

import (
	"errors"
	"log/slog"
	"net/url"
	"strconv"

	"github.com/gofiber/fiber/v2"
	"github.com/maulanashalihin/laju-go/app/models"
	"github.com/maulanashalihin/laju-go/app/services"
	"github.com/maulanashalihin/laju-go/app/session"
)

// RiayahSantriHandler melayani halaman Riayah Santri dan profil santri untuk guru.
type RiayahSantriHandler struct {
	guruService         *services.GuruService
	riayahSantriService *services.RiayahSantriService
	store               *session.Store
	inertiaService      *services.InertiaService
}

func NewRiayahSantriHandler(guruService *services.GuruService, riayahSantriService *services.RiayahSantriService, store *session.Store, inertiaService *services.InertiaService) *RiayahSantriHandler {
	return &RiayahSantriHandler{
		guruService:         guruService,
		riayahSantriService: riayahSantriService,
		store:               store,
		inertiaService:      inertiaService,
	}
}

// riayahViewer menerjemahkan role menjadi cakupan data:
// guru = santri di kelasnya (baca saja, G-01); admin_kelas/super_admin =
// semua (tulis); koordinator_guru = semua (baca saja).
func riayahViewer(c *fiber.Ctx, guruService *services.GuruService, userID int64, user *models.UserResponse) (models.RiayahViewer, error) {
	viewer := models.RiayahViewer{UserID: userID}
	switch requestRole(c, user) {
	case models.RoleSuperAdmin, models.RoleAdminKelas:
		viewer.CanWrite = true
		return viewer, nil
	case models.RoleKoordinator:
		return viewer, nil
	case models.RoleGuru:
		guru, err := guruService.GetGuruByUserID(userID)
		if err != nil {
			return viewer, err
		}
		viewer.GuruID = &guru.ID
		return viewer, nil
	}
	return viewer, services.ErrRiayahAksesDitolak
}

func (h *RiayahSantriHandler) viewer(c *fiber.Ctx) (models.RiayahViewer, *models.UserResponse, error) {
	sess, _ := h.store.Get(c)
	user := sessionUser(sess)
	userID := toInt64(sess.Get("user_id"))
	viewer, err := riayahViewer(c, h.guruService, userID, user)
	return viewer, user, err
}

func (h *RiayahSantriHandler) Index(c *fiber.Ctx) error {
	viewer, user, err := h.viewer(c)
	if err != nil {
		h.store.Flash(c, "error", "Data guru tidak ditemukan")
		return h.inertiaService.Redirect(c, "/app/profile")
	}

	today := services.HariIniRiayah()
	items, ringkasan, err := h.riayahSantriService.ListPerhatian(viewer, today)
	if err != nil {
		slog.Error("riayah santri list failed", "user_id", viewer.UserID, "error", err)
		h.store.Flash(c, "error", "Gagal memuat data riayah santri")
		return h.inertiaService.Redirect(c, "/app/guru")
	}

	isKoordinator := requestRole(c, user) == models.RoleKoordinator
	guruMonitoring := []models.RiayahGuruMonitoring{}
	monitoringError := ""
	if isKoordinator {
		enrichedItems, monitoring, monitorErr := h.riayahSantriService.MonitoringGuru(items, today)
		if monitorErr != nil {
			slog.Error("riayah guru monitoring failed", "user_id", viewer.UserID, "error", monitorErr)
			monitoringError = "Ringkasan per guru belum dapat dimuat. Daftar santri tetap tersedia."
		} else {
			items = enrichedItems
			guruMonitoring = monitoring
		}
	}

	return h.inertiaService.Render(c, "guru/RiayahSantri", fiber.Map{
		"user":             user,
		"santri":           items,
		"ringkasan":        ringkasan,
		"can_write":        viewer.CanWrite,
		"is_semua":         viewer.GuruID == nil,
		"is_koordinator":   isKoordinator,
		"guru_monitoring":  guruMonitoring,
		"monitoring_error": monitoringError,
		"wa_templates":     h.riayahSantriService.ListTemplateWA(),
	})
}

func (h *RiayahSantriHandler) Profil(c *fiber.Ctx) error {
	viewer, user, err := h.viewer(c)
	if err != nil {
		h.store.Flash(c, "error", "Data guru tidak ditemukan")
		return h.inertiaService.Redirect(c, "/app/profile")
	}
	santriID, _ := strconv.ParseInt(c.Params("sid"), 10, 64)

	profil, err := h.riayahSantriService.GetProfil(viewer, santriID, services.HariIniRiayah())
	if err != nil {
		if !errors.Is(err, services.ErrRiayahAksesDitolak) {
			slog.Error("riayah santri profil failed", "santri_id", santriID, "error", err)
		}
		h.store.Flash(c, "error", err.Error())
		return h.inertiaService.Redirect(c, "/app/riayah")
	}

	return h.inertiaService.Render(c, "guru/SantriProfil", fiber.Map{
		"user":         user,
		"profil":       profil,
		"can_write":    viewer.CanWrite,
		"wa_templates": h.riayahSantriService.ListTemplateWA(),
	})
}

func (h *RiayahSantriHandler) Rapor(c *fiber.Ctx) error {
	viewer, user, err := h.viewer(c)
	if err != nil {
		h.store.Flash(c, "error", "Data guru tidak ditemukan")
		return h.inertiaService.Redirect(c, "/app/profile")
	}
	santriID, _ := strconv.ParseInt(c.Params("sid"), 10, 64)

	rapor, err := h.riayahSantriService.GetRapor(viewer, santriID, c.Query("periode"), services.HariIniRiayah())
	if err != nil {
		if !errors.Is(err, services.ErrRiayahAksesDitolak) {
			slog.Error("riayah rapor failed", "santri_id", santriID, "error", err)
		}
		h.store.Flash(c, "error", err.Error())
		if errors.Is(err, services.ErrRiayahAksesDitolak) {
			return h.inertiaService.Redirect(c, "/app/riayah")
		}
		return h.inertiaService.Redirect(c, "/app/riayah/santri/"+c.Params("sid"))
	}

	return h.inertiaService.Render(c, "guru/RaporSantri", fiber.Map{
		"user":      user,
		"rapor":     rapor,
		"can_write": viewer.CanWrite,
	})
}

func (h *RiayahSantriHandler) CatatanCreate(c *fiber.Ctx) error {
	viewer, _, err := h.viewer(c)
	santriID, _ := strconv.ParseInt(c.Params("sid"), 10, 64)
	back := "/app/riayah/santri/" + c.Params("sid")
	if err != nil {
		h.store.Flash(c, "error", "Data guru tidak ditemukan")
		return h.inertiaService.Redirect(c, back)
	}

	var req struct {
		Catatan string `json:"catatan" form:"catatan"`
	}
	if err := c.BodyParser(&req); err != nil {
		h.store.Flash(c, "error", "Data tidak valid")
		return h.inertiaService.Redirect(c, back)
	}
	if err := h.riayahSantriService.TambahCatatan(viewer, santriID, req.Catatan); err != nil {
		h.store.Flash(c, "error", err.Error())
		return h.inertiaService.Redirect(c, back)
	}
	h.store.Flash(c, "success", "Catatan riayah tersimpan")
	return h.inertiaService.Redirect(c, back)
}

func (h *RiayahSantriHandler) CatatanDelete(c *fiber.Ctx) error {
	viewer, _, err := h.viewer(c)
	santriID, _ := strconv.ParseInt(c.Params("sid"), 10, 64)
	catatanID, _ := strconv.ParseInt(c.Params("rid"), 10, 64)
	back := "/app/riayah/santri/" + c.Params("sid")
	if err != nil {
		h.store.Flash(c, "error", "Data guru tidak ditemukan")
		return h.inertiaService.Redirect(c, back)
	}
	if err := h.riayahSantriService.HapusCatatan(viewer, santriID, catatanID); err != nil {
		h.store.Flash(c, "error", err.Error())
		return h.inertiaService.Redirect(c, back)
	}
	h.store.Flash(c, "success", "Catatan riayah dihapus")
	return h.inertiaService.Redirect(c, back)
}

func (h *RiayahSantriHandler) KontakCreate(c *fiber.Ctx) error {
	viewer, _, err := h.viewer(c)
	santriID, _ := strconv.ParseInt(c.Params("sid"), 10, 64)
	back := c.Query("kembali")
	if back != "/app/riayah" && back != "/app/kelas/todo" && back != "/app/kelas/tindak-lanjut-alpa" {
		back = "/app/riayah/santri/" + c.Params("sid")
	}
	if err != nil {
		h.store.Flash(c, "error", "Data guru tidak ditemukan")
		return h.inertiaService.Redirect(c, back)
	}

	var input models.RiayahKontakInput
	if err := c.BodyParser(&input); err != nil {
		h.store.Flash(c, "error", "Data tidak valid")
		return h.inertiaService.Redirect(c, back)
	}
	if err := h.riayahSantriService.CatatKontak(viewer, santriID, input, services.HariIniRiayah()); err != nil {
		h.store.Flash(c, "error", err.Error())
		if input.Jenis == "rapor" {
			back = "/app/riayah/santri/" + c.Params("sid") + "/rapor?periode=" + url.QueryEscape(input.Periode)
		}
		return h.inertiaService.Redirect(c, back)
	}
	pesan := "Kontak dengan santri tercatat"
	if input.Jenis == "rapor" {
		pesan = "Pengiriman rapor tercatat"
	}
	h.store.Flash(c, "success", pesan)
	return h.inertiaService.Redirect(c, back)
}

func (h *RiayahSantriHandler) KontakDelete(c *fiber.Ctx) error {
	viewer, _, err := h.viewer(c)
	santriID, _ := strconv.ParseInt(c.Params("sid"), 10, 64)
	kontakID, _ := strconv.ParseInt(c.Params("kid"), 10, 64)
	back := "/app/riayah/santri/" + c.Params("sid")
	if err != nil {
		h.store.Flash(c, "error", "Data guru tidak ditemukan")
		return h.inertiaService.Redirect(c, back)
	}
	if err := h.riayahSantriService.HapusKontak(viewer, santriID, kontakID); err != nil {
		h.store.Flash(c, "error", err.Error())
		return h.inertiaService.Redirect(c, back)
	}
	h.store.Flash(c, "success", "Log kontak dihapus")
	return h.inertiaService.Redirect(c, back)
}

// RaporOptOut turns the automatic monthly report off or on for one santri.
func (h *RiayahSantriHandler) RaporOptOut(c *fiber.Ctx) error {
	return h.ubahOptOut(c, h.riayahSantriService.SetRaporOptOut,
		"Rapor bulanan otomatis tidak dikirim ke santri ini", "Rapor bulanan otomatis dikirim lagi ke santri ini")
}

// PengingatOptOut turns meeting reminders off or on for one santri (P-02).
func (h *RiayahSantriHandler) PengingatOptOut(c *fiber.Ctx) error {
	return h.ubahOptOut(c, h.riayahSantriService.SetPengingatOptOut,
		"Pengingat pertemuan tidak dikirim ke santri ini", "Pengingat pertemuan dikirim lagi ke santri ini")
}

func (h *RiayahSantriHandler) ubahOptOut(c *fiber.Ctx, set func(models.RiayahViewer, int64, bool) error, pesanMati, pesanHidup string) error {
	viewer, _, err := h.viewer(c)
	santriID, _ := strconv.ParseInt(c.Params("sid"), 10, 64)
	back := "/app/riayah/santri/" + c.Params("sid")
	if err != nil {
		h.store.Flash(c, "error", "Akses ditolak")
		return h.inertiaService.Redirect(c, back)
	}
	var req struct {
		OptOut *bool `json:"opt_out"`
	}
	if err := c.BodyParser(&req); err != nil || req.OptOut == nil {
		h.store.Flash(c, "error", "Data tidak valid")
		return h.inertiaService.Redirect(c, back)
	}
	if err := set(viewer, santriID, *req.OptOut); err != nil {
		h.store.Flash(c, "error", err.Error())
		return h.inertiaService.Redirect(c, back)
	}
	if *req.OptOut {
		h.store.Flash(c, "success", pesanMati)
	} else {
		h.store.Flash(c, "success", pesanHidup)
	}
	return h.inertiaService.Redirect(c, back)
}

// G-02: the riayah pages moved from /app/guru to /app/riayah.
func lamaKe(c *fiber.Ctx, tujuan string) error {
	if q := string(c.Request().URI().QueryString()); q != "" {
		tujuan += "?" + q
	}
	return c.Redirect(tujuan, fiber.StatusMovedPermanently)
}

func (h *RiayahSantriHandler) LamaIndex(c *fiber.Ctx) error { return lamaKe(c, "/app/riayah") }

func (h *RiayahSantriHandler) LamaProfil(c *fiber.Ctx) error {
	return lamaKe(c, "/app/riayah/santri/"+url.PathEscape(c.Params("sid")))
}

func (h *RiayahSantriHandler) LamaRapor(c *fiber.Ctx) error {
	return lamaKe(c, "/app/riayah/santri/"+url.PathEscape(c.Params("sid"))+"/rapor")
}
