package handlers

import (
	"strconv"

	"github.com/gofiber/fiber/v2"
	"github.com/maulanashalihin/laju-go/app/models"
	"github.com/maulanashalihin/laju-go/app/queries"
	"github.com/maulanashalihin/laju-go/app/services"
	"github.com/maulanashalihin/laju-go/app/session"
)

type SantriHandler struct {
	scheduleAlternatives *services.SantriScheduleAlternativeService
	jadwalPenawaran      *services.JadwalPenawaranService
	santriStatus         *services.SantriStatusService
	santriService        *services.SantriService
	masterService        *services.MasterService
	kelasService         *services.KelasService
	productCRMService    *services.ProductCRMService
	store                *session.Store
	inertiaService       *services.InertiaService
}

func NewSantriHandler(santriService *services.SantriService, masterService *services.MasterService, kelasService *services.KelasService, productCRMService *services.ProductCRMService, store *session.Store, inertiaService *services.InertiaService) *SantriHandler {
	return &SantriHandler{
		santriService:     santriService,
		masterService:     masterService,
		kelasService:      kelasService,
		productCRMService: productCRMService,
		store:             store,
		inertiaService:    inertiaService,
	}
}

func (h *SantriHandler) WithScheduleAlternatives(s *services.SantriScheduleAlternativeService) *SantriHandler {
	h.scheduleAlternatives = s
	return h
}

// WithSantriStatus lets the detail page show and correct when the current
// nonaktif/cuti status took effect.
func (h *SantriHandler) WithSantriStatus(s *services.SantriStatusService) *SantriHandler {
	h.santriStatus = s
	return h
}

// WithJadwalPenawaran lets the santri form link a manually closed santri to
// an offered schedule, so its seat is counted.
func (h *SantriHandler) WithJadwalPenawaran(s *services.JadwalPenawaranService) *SantriHandler {
	h.jadwalPenawaran = s
	return h
}

// jadwalPenawaranProps returns the schedule options and, for an existing
// santri, its current link.
func (h *SantriHandler) jadwalPenawaranProps(c *fiber.Ctx, santriID int64) ([]models.JadwalPenawaranOpsi, *models.SantriJadwalPenawaranInfo) {
	opsi := []models.JadwalPenawaranOpsi{}
	if h.jadwalPenawaran == nil {
		return opsi, nil
	}
	if list, err := h.jadwalPenawaran.Opsi(c.UserContext()); err == nil {
		opsi = list
	}
	if santriID == 0 {
		return opsi, nil
	}
	info, err := h.jadwalPenawaran.SantriInfo(c.UserContext(), santriID)
	if err != nil {
		return opsi, nil
	}
	return opsi, &info
}

func (h *SantriHandler) Index(c *fiber.Ctx) error {
	sess, _ := h.store.Get(c)
	user := sessionUser(sess)

	page, _ := strconv.ParseInt(c.Query("page", "1"), 10, 64)
	if page < 1 {
		page = 1
	}
	limit := int64(25)
	offset := (page - 1) * limit
	idStatus := c.Query("id_status", "")
	statusDefault := "aktif"
	idBermasalah := int64(0)
	if idStatus == "bermasalah" {
		statusDefault = ""
		idBermasalah = 1
	}

	status := c.Query("status", statusDefault)
	lengkap := int64(-1)
	if status == "all" {
		status = ""
	} else if status == "perlu_dilengkapi" {
		status = "aktif"
		lengkap = 0
	}
	params := models.SantriListParams{
		AngkatanPendaftaran: c.Query("angkatan_pendaftaran", ""),
		AngkatanKelas:       c.Query("angkatan_kelas", ""),
		Level:               c.Query("level", ""),
		Tipe:                c.Query("tipe", ""),
		Jadwal:              c.Query("jadwal", ""),
		Gender:              c.Query("gender", ""),
		Status:              status,
		Search:              c.Query("search", ""),
		Lengkap:             lengkap,
		IDBermasalah:        idBermasalah,
		Offset:              offset,
		Limit:               limit,
	}

	result, err := h.santriService.List(params)
	if err != nil {
		return h.inertiaService.Render(c, "app/SantriList", fiber.Map{
			"user":  user,
			"error": "Gagal memuat data santri",
		})
	}

	angkatanList, _ := h.masterService.ListAngkatan()
	levelList, _ := h.masterService.ListLevel()
	jadwalList, _ := h.masterService.ListJadwal()
	totalIDBermasalah, _ := h.santriService.CountIDMahasantriBermasalah()

	return h.inertiaService.Render(c, "app/SantriList", fiber.Map{
		"user":                user,
		"santri":              result.Data,
		"total":               result.Total,
		"page":                page,
		"limit":               limit,
		"angkatan":            angkatanList,
		"levels":              levelList,
		"jadwals":             jadwalList,
		"id_status":           idStatus,
		"total_id_bermasalah": totalIDBermasalah,
	})
}

func (h *SantriHandler) CorrectRegistrationIdentity(c *fiber.Ctx) error {
	id, err := strconv.ParseInt(c.Params("id"), 10, 64)
	if err != nil {
		return h.inertiaService.Redirect(c, "/app/santri")
	}
	var req models.CorrectSantriRegistrationRequest
	if err := c.BodyParser(&req); err != nil {
		h.store.Flash(c, "error", "Data koreksi identitas tidak valid")
		return h.inertiaService.Redirect(c, "/app/santri/"+c.Params("id"))
	}
	if _, err := h.santriService.CorrectRegistrationIdentity(id, req); err != nil {
		h.store.Flash(c, "error", "Gagal mengoreksi identitas: "+err.Error())
		return h.inertiaService.Redirect(c, "/app/santri/"+c.Params("id"))
	}
	h.store.Flash(c, "success", "Identitas pendaftaran dan ID Mahasantri berhasil diterbitkan ulang")
	return h.inertiaService.Redirect(c, "/app/santri/"+c.Params("id"))
}

func (h *SantriHandler) New(c *fiber.Ctx) error {
	sess, _ := h.store.Get(c)
	user := sessionUser(sess)

	angkatanList, _ := h.masterService.ListAngkatan()
	levelList, _ := h.masterService.ListLevel()
	jadwalList, _ := h.masterService.ListJadwal()
	guruList, _ := h.masterService.ListGuru()
	kodeKelasList, _ := h.masterService.ListKodeKelas()
	jadwalOpsi, _ := h.jadwalPenawaranProps(c, 0)

	return h.inertiaService.Render(c, "app/SantriForm", fiber.Map{
		"user":                  user,
		"jadwal_penawaran_opsi": jadwalOpsi,
		"santri":                nil,
		"angkatan":              angkatanList,
		"levels":                levelList,
		"jadwals":               jadwalList,
		"gurus":                 guruList,
		"kode_kelas":            kodeKelasList,
	})
}

func (h *SantriHandler) Store(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(int64)

	var req models.CreateSantriRequest
	if err := c.BodyParser(&req); err != nil {
		h.store.Flash(c, "error", "Data tidak valid")
		return h.inertiaService.Redirect(c, "/app/santri/new")
	}

	_, err := h.santriService.Create(req, userID)
	if err != nil {
		h.store.Flash(c, "error", "Gagal menyimpan santri: "+err.Error())
		return h.inertiaService.Redirect(c, "/app/santri/new")
	}

	h.store.Flash(c, "success", "Santri berhasil ditambahkan")
	return h.inertiaService.Redirect(c, "/app/santri")
}

func (h *SantriHandler) Show(c *fiber.Ctx) error {
	sess, _ := h.store.Get(c)
	user := sessionUser(sess)

	id, err := strconv.ParseInt(c.Params("id"), 10, 64)
	if err != nil {
		return h.inertiaService.Redirect(c, "/app/santri")
	}

	santri, err := h.santriService.GetByID(id)
	if err != nil {
		h.store.Flash(c, "error", "Santri tidak ditemukan")
		return h.inertiaService.Redirect(c, "/app/santri")
	}

	angkatanList, _ := h.masterService.ListAngkatan()
	levelList, _ := h.masterService.ListLevel()
	jadwalList, _ := h.masterService.ListJadwal()
	guruList, _ := h.masterService.ListGuru()
	kodeKelasList, _ := h.masterService.ListKodeKelas()
	produkMahasantri, _ := h.productCRMService.ListMahasantriProducts(id)
	adminNotes := []models.SantriAdminNoteResponse{}
	role := requestRole(c, user)
	if role == models.RoleAdminKelas || role == models.RoleSuperAdmin {
		adminNotes, err = h.santriService.ListAdminNotes(id)
		if err != nil {
			return err
		}
	}

	var altOffers interface{} = []queries.ScheduleAlternativeOffer{}
	var altChoices interface{} = []queries.SantriScheduleAlternativeRecord{}
	if (role == models.RoleAdminKelas || role == models.RoleSuperAdmin) && h.scheduleAlternatives != nil {
		offers, choices, alternativesErr := h.scheduleAlternatives.List(c.UserContext(), id)
		if alternativesErr != nil {
			return c.Status(fiber.StatusServiceUnavailable).SendString("Gagal memuat pilihan alternatif jadwal")
		}
		altOffers = offers
		altChoices = choices
	}
	var statusEfektif *models.SantriStatusEfektif
	if (role == models.RoleAdminKelas || role == models.RoleSuperAdmin) && h.santriStatus != nil {
		if info, ok, err := h.santriStatus.StatusEfektif(id); err == nil && ok {
			statusEfektif = &info
		}
	}
	jadwalOpsi, jadwalSantri := h.jadwalPenawaranProps(c, id)
	return h.inertiaService.Render(c, "app/SantriForm", fiber.Map{
		"status_efektif":          statusEfektif,
		"user":                    user,
		"jadwal_penawaran_opsi":   jadwalOpsi,
		"jadwal_penawaran_santri": jadwalSantri,
		"santri":                  santri,
		"mahasantri_produk":       produkMahasantri,
		"admin_notes":             adminNotes,
		"alternate_offers":        altOffers,
		"alternate_choices":       altChoices,
		"angkatan":                angkatanList,
		"levels":                  levelList,
		"jadwals":                 jadwalList,
		"gurus":                   guruList,
		"kode_kelas":              kodeKelasList,
	})
}

func (h *SantriHandler) CreateAdminNote(c *fiber.Ctx) error {
	id, err := strconv.ParseInt(c.Params("id"), 10, 64)
	if err != nil {
		return h.inertiaService.Redirect(c, "/app/santri")
	}
	var req models.SantriAdminNoteRequest
	if err := c.BodyParser(&req); err != nil {
		h.store.Flash(c, "error", "Catatan tidak valid")
		return h.inertiaService.Redirect(c, "/app/santri/"+c.Params("id"))
	}
	sess, _ := h.store.Get(c)
	if err := h.santriService.CreateAdminNote(id, sessionUser(sess).ID, req); err != nil {
		h.store.Flash(c, "error", "Gagal menyimpan catatan: "+err.Error())
		return h.inertiaService.Redirect(c, "/app/santri/"+c.Params("id"))
	}
	h.store.Flash(c, "success", "Catatan Admin Kelas tersimpan")
	return h.inertiaService.Redirect(c, "/app/santri/"+c.Params("id"))
}

func (h *SantriHandler) UpdateAdminNote(c *fiber.Ctx) error {
	id, err := strconv.ParseInt(c.Params("id"), 10, 64)
	if err != nil {
		return h.inertiaService.Redirect(c, "/app/santri")
	}
	noteID, err := strconv.ParseInt(c.Params("noteID"), 10, 64)
	if err != nil {
		h.store.Flash(c, "error", "Catatan tidak valid")
		return h.inertiaService.Redirect(c, "/app/santri/"+c.Params("id"))
	}
	var req models.SantriAdminNoteRequest
	if err := c.BodyParser(&req); err != nil {
		h.store.Flash(c, "error", "Catatan tidak valid")
		return h.inertiaService.Redirect(c, "/app/santri/"+c.Params("id"))
	}
	sess, _ := h.store.Get(c)
	if err := h.santriService.UpdateAdminNote(id, noteID, sessionUser(sess).ID, req); err != nil {
		h.store.Flash(c, "error", "Gagal memperbarui catatan: "+err.Error())
		return h.inertiaService.Redirect(c, "/app/santri/"+c.Params("id"))
	}
	h.store.Flash(c, "success", "Catatan Admin Kelas diperbarui")
	return h.inertiaService.Redirect(c, "/app/santri/"+c.Params("id"))
}

func (h *SantriHandler) UpdateCS(c *fiber.Ctx) error {
	id, err := strconv.ParseInt(c.Params("id"), 10, 64)
	if err != nil {
		return h.inertiaService.Redirect(c, "/app/santri")
	}

	var req models.UpdateSantriCSRequest
	if err := c.BodyParser(&req); err != nil {
		h.store.Flash(c, "error", "Data tidak valid")
		return h.inertiaService.Redirect(c, "/app/santri/"+c.Params("id"))
	}

	req.ActorID, _ = c.Locals("user_id").(int64)
	if err := h.santriService.UpdateByCS(id, req); err != nil {
		h.store.Flash(c, "error", "Gagal update: "+err.Error())
		return h.inertiaService.Redirect(c, "/app/santri/"+c.Params("id"))
	}

	h.store.Flash(c, "success", "Data santri berhasil diupdate")
	return h.inertiaService.Redirect(c, "/app/santri")
}

func (h *SantriHandler) Delete(c *fiber.Ctx) error {
	id, err := strconv.ParseInt(c.Params("id"), 10, 64)
	if err != nil {
		h.store.Flash(c, "error", "ID santri tidak valid")
		return h.inertiaService.Redirect(c, "/app/santri")
	}

	if err := h.santriService.Delete(id); err != nil {
		h.store.Flash(c, "error", "Gagal menghapus santri: "+err.Error())
		return h.inertiaService.Redirect(c, "/app/santri")
	}

	h.store.Flash(c, "success", "Santri berhasil dihapus permanen")
	return h.inertiaService.Redirect(c, "/app/santri")
}

func (h *SantriHandler) UpdateAdminKelas(c *fiber.Ctx) error {
	id, err := strconv.ParseInt(c.Params("id"), 10, 64)
	if err != nil {
		return h.inertiaService.Redirect(c, "/app/perlu-dilengkapi")
	}

	var req models.UpdateSantriAdminKelasRequest
	if err := c.BodyParser(&req); err != nil {
		h.store.Flash(c, "error", "Data tidak valid")
		return h.inertiaService.Redirect(c, "/app/perlu-dilengkapi")
	}

	if err := h.santriService.UpdateByAdminKelas(id, req); err != nil {
		h.store.Flash(c, "error", "Gagal update: "+err.Error())
		return h.inertiaService.Redirect(c, "/app/perlu-dilengkapi")
	}

	h.store.Flash(c, "success", "Data kelas berhasil diupdate")
	return h.inertiaService.Redirect(c, "/app/perlu-dilengkapi")
}

// Keuangan renders the finance admin's monthly input page: a list of santri
// where infaq_terakhir & keterangan_tidak_lanjut are recorded per santri.
func (h *SantriHandler) Keuangan(c *fiber.Ctx) error {
	sess, _ := h.store.Get(c)
	user := sessionUser(sess)

	page, _ := strconv.ParseInt(c.Query("page", "1"), 10, 64)
	if page < 1 {
		page = 1
	}
	limit := int64(25)
	offset := (page - 1) * limit

	params := models.SantriListParams{
		AngkatanPendaftaran: c.Query("angkatan_pendaftaran", ""),
		AngkatanKelas:       c.Query("angkatan_kelas", ""),
		Status:              c.Query("status", ""),
		Gender:              c.Query("gender", ""),
		Search:              c.Query("search", ""),
		Lengkap:             -1,
		Offset:              offset,
		Limit:               limit,
	}

	result, err := h.santriService.List(params)
	if err != nil {
		return h.inertiaService.Render(c, "app/Keuangan", fiber.Map{
			"user":  user,
			"error": "Gagal memuat data santri",
		})
	}

	angkatanList, _ := h.masterService.ListAngkatan()

	return h.inertiaService.Render(c, "app/Keuangan", fiber.Map{
		"user":     user,
		"santri":   result.Data,
		"total":    result.Total,
		"page":     page,
		"limit":    limit,
		"angkatan": angkatanList,
	})
}

func (h *SantriHandler) UpdateKeuangan(c *fiber.Ctx) error {
	id, err := strconv.ParseInt(c.Params("id"), 10, 64)
	if err != nil {
		return h.inertiaService.Redirect(c, "/app/keuangan")
	}

	var req models.UpdateSantriKeuanganRequest
	if err := c.BodyParser(&req); err != nil {
		h.store.Flash(c, "error", "Data tidak valid")
		return h.inertiaService.Redirect(c, "/app/keuangan")
	}

	sess, _ := h.store.Get(c)
	if err := h.santriService.UpdateByKeuangan(id, sessionUser(sess).ID, req); err != nil {
		h.store.Flash(c, "error", "Gagal update: "+err.Error())
		return h.inertiaService.Redirect(c, "/app/keuangan")
	}

	h.store.Flash(c, "success", "Data keuangan berhasil diupdate")
	return h.inertiaService.Redirect(c, "/app/keuangan")
}

func (h *SantriHandler) PerluDilengkapi(c *fiber.Ctx) error {
	sess, _ := h.store.Get(c)
	user := sessionUser(sess)

	list, err := h.santriService.ListPerluDilengkapi()
	if err != nil {
		return h.inertiaService.Render(c, "app/PerluDilengkapi", fiber.Map{
			"user":  user,
			"error": "Gagal memuat data",
		})
	}

	levelList, _ := h.masterService.ListLevel()
	jadwalList, _ := h.masterService.ListJadwal()
	guruList, _ := h.masterService.ListGuru()
	angkatanList, _ := h.masterService.ListAngkatan()

	return h.inertiaService.Render(c, "app/PerluDilengkapi", fiber.Map{
		"user":     user,
		"santri":   list,
		"levels":   levelList,
		"jadwals":  jadwalList,
		"gurus":    guruList,
		"angkatan": angkatanList,
	})
}

// PindahKelas answers an Inertia visit, so rejections go back with a flash
// message; a JSON body would show up as a raw error overlay.
func (h *SantriHandler) PindahKelas(c *fiber.Ctx) error {
	santriID, err := strconv.ParseInt(c.Params("id"), 10, 64)
	if err != nil {
		h.store.Flash(c, "error", "Santri tidak ditemukan")
		return h.inertiaService.Back(c, "/app/santri")
	}
	fallback := "/app/santri/" + c.Params("id")

	var req struct {
		KelasTujuanID int64 `json:"kelas_tujuan_id"`
	}
	if err := c.BodyParser(&req); err != nil || req.KelasTujuanID <= 0 {
		h.store.Flash(c, "error", "Pilih kelas tujuan")
		return h.inertiaService.Back(c, fallback)
	}

	if err := h.santriService.PindahkanKelas(santriID, req.KelasTujuanID); err != nil {
		h.store.Flash(c, "error", err.Error())
		return h.inertiaService.Back(c, fallback)
	}

	h.store.Flash(c, "success", "Santri berhasil dipindahkan")
	return h.inertiaService.Redirect(c, "/app/santri/"+c.Params("id"))
}
