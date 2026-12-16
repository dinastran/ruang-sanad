package handlers

import (
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"mime/multipart"
	"net/url"
	"strconv"

	"github.com/gofiber/fiber/v2"
	"github.com/maulanashalihin/laju-go/app/models"
	"github.com/maulanashalihin/laju-go/app/services"
	"github.com/maulanashalihin/laju-go/app/session"
)

// GuruProfilHandler: full guru profile, photo, supporting documents, and the
// import of the "Kelengkapan Profil Guru" form. Koordinator/Super Admin work
// on any guru (/app/koordinator-guru/guru/:id/...); a guru works on their own
// record (/app/guru/profil/...).
type GuruProfilHandler struct {
	profil         *services.GuruProfilService
	guru           *services.GuruService
	store          *session.Store
	inertiaService *services.InertiaService
}

func NewGuruProfilHandler(profil *services.GuruProfilService, guru *services.GuruService, store *session.Store, inertiaService *services.InertiaService) *GuruProfilHandler {
	return &GuruProfilHandler{profil: profil, guru: guru, store: store, inertiaService: inertiaService}
}

func guruProfilPesan(err error) (int, string) {
	if errors.Is(err, services.ErrGuruProfil) {
		return fiber.StatusUnprocessableEntity, err.Error()
	}
	if errors.Is(err, services.ErrGuruDokumenTakAda) {
		return fiber.StatusNotFound, "Dokumen tidak ditemukan"
	}
	if errors.Is(err, services.ErrGuruRekamanTakAda) {
		return fiber.StatusNotFound, "Rekaman tidak ditemukan"
	}
	slog.Error("guru profil", "error", err)
	return fiber.StatusInternalServerError, "Terjadi kesalahan, coba lagi"
}

func guruProfilJSONErr(c *fiber.Ctx, err error) error {
	status, msg := guruProfilPesan(err)
	return c.Status(status).JSON(fiber.Map{"error": msg})
}

func (h *GuruProfilHandler) userID(c *fiber.Ctx) int64 {
	sess, _ := h.store.Get(c)
	return toInt64(sess.Get("user_id"))
}

// guruKoordinator reads :id; guruSendiri resolves the logged-in guru.
func (h *GuruProfilHandler) guruKoordinator(c *fiber.Ctx) (int64, error) {
	id, err := strconv.ParseInt(c.Params("id"), 10, 64)
	if err != nil || id < 1 {
		return 0, fiber.NewError(fiber.StatusBadRequest, "Guru tidak valid")
	}
	return id, nil
}

func (h *GuruProfilHandler) guruSendiri(c *fiber.Ctx) (int64, error) {
	g, err := h.guru.GetGuruByUserID(h.userID(c))
	if err != nil || g == nil {
		return 0, fiber.NewError(fiber.StatusForbidden, "Akun Anda belum terhubung ke data guru")
	}
	return g.ID, nil
}

type guruResolver func(*fiber.Ctx) (int64, error)

func resolveOrJSON(c *fiber.Ctx, r guruResolver) (int64, bool, error) {
	id, err := r(c)
	if err != nil {
		var fe *fiber.Error
		if errors.As(err, &fe) {
			return 0, false, c.Status(fe.Code).JSON(fiber.Map{"error": fe.Message})
		}
		return 0, false, guruProfilJSONErr(c, err)
	}
	return id, true, nil
}

// --- shared actions --------------------------------------------------------------

func (h *GuruProfilHandler) simpan(c *fiber.Ctx, r guruResolver, back func(int64) string) error {
	id, ok, err := resolveOrJSON(c, r)
	if !ok {
		return err
	}
	var p models.GuruProfil
	if err := c.BodyParser(&p); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Data tidak valid"})
	}
	if err := h.profil.Simpan(c.UserContext(), h.userID(c), id, p); err != nil {
		_, msg := guruProfilPesan(err)
		h.store.Flash(c, "error", msg)
		return h.inertiaService.Redirect(c, back(id))
	}
	h.store.Flash(c, "success", "Profil guru disimpan")
	return h.inertiaService.Redirect(c, back(id))
}

func formFile(c *fiber.Ctx) (*multipart.FileHeader, multipart.File, error) {
	fh, err := c.FormFile("file")
	if err != nil {
		return nil, nil, fiber.NewError(fiber.StatusBadRequest, "File tidak ditemukan")
	}
	f, err := fh.Open()
	if err != nil {
		return nil, nil, fiber.NewError(fiber.StatusBadRequest, "File tidak bisa dibuka")
	}
	return fh, f, nil
}

func fiberErrJSON(c *fiber.Ctx, err error) error {
	var fe *fiber.Error
	if errors.As(err, &fe) {
		return c.Status(fe.Code).JSON(fiber.Map{"error": fe.Message})
	}
	return guruProfilJSONErr(c, err)
}

func (h *GuruProfilHandler) foto(c *fiber.Ctx, r guruResolver) error {
	id, ok, err := resolveOrJSON(c, r)
	if !ok {
		return err
	}
	_, f, err := formFile(c)
	if err != nil {
		return fiberErrJSON(c, err)
	}
	defer f.Close()
	url, err := h.profil.SimpanFoto(c.UserContext(), id, f)
	if err != nil {
		return guruProfilJSONErr(c, err)
	}
	return c.JSON(fiber.Map{"url": url})
}

func (h *GuruProfilHandler) unggahDokumen(c *fiber.Ctx, r guruResolver) error {
	id, ok, err := resolveOrJSON(c, r)
	if !ok {
		return err
	}
	fh, f, err := formFile(c)
	if err != nil {
		return fiberErrJSON(c, err)
	}
	defer f.Close()
	docID, err := h.profil.UnggahDokumen(c.UserContext(), h.userID(c), id, c.FormValue("jenis"), fh.Filename, c.FormValue("keterangan"), f)
	if err != nil {
		return guruProfilJSONErr(c, err)
	}
	list, err := h.profil.ListDokumen(c.UserContext(), id)
	if err != nil {
		return guruProfilJSONErr(c, err)
	}
	return c.JSON(fiber.Map{"id": docID, "dokumen": list})
}

func (h *GuruProfilHandler) bukaDokumen(c *fiber.Ctx, r guruResolver) error {
	id, err := r(c)
	if err != nil {
		return c.Status(fiber.StatusForbidden).SendString("Akses ditolak")
	}
	docID, err := strconv.ParseInt(c.Params("did"), 10, 64)
	if err != nil {
		return c.Status(fiber.StatusNotFound).SendString("Dokumen tidak ditemukan")
	}
	path, mime, nama, err := h.profil.BukaDokumen(c.UserContext(), id, docID)
	if err != nil {
		status, msg := guruProfilPesan(err)
		return c.Status(status).SendString(msg)
	}
	disposisi := "inline"
	if c.Query("unduh") == "1" {
		disposisi = "attachment"
	}
	c.Set(fiber.HeaderContentType, mime)
	c.Set(fiber.HeaderContentDisposition, fmt.Sprintf(`%s; filename="dokumen"; filename*=UTF-8''%s`, disposisi, url.PathEscape(nama)))
	c.Set("X-Content-Type-Options", "nosniff")
	c.Set("Content-Security-Policy", "sandbox; default-src 'none'; img-src 'self'; style-src 'unsafe-inline'; object-src 'self'")
	c.Set(fiber.HeaderCacheControl, "private, no-store")
	return c.SendFile(path, false)
}

func (h *GuruProfilHandler) hapusDokumen(c *fiber.Ctx, r guruResolver, back func(int64) string) error {
	id, ok, err := resolveOrJSON(c, r)
	if !ok {
		return err
	}
	docID, err := strconv.ParseInt(c.Params("did"), 10, 64)
	if err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": "Dokumen tidak ditemukan"})
	}
	if err := h.profil.HapusDokumen(c.UserContext(), id, docID); err != nil {
		_, msg := guruProfilPesan(err)
		h.store.Flash(c, "error", msg)
		return h.inertiaService.Redirect(c, back(id))
	}
	h.store.Flash(c, "success", "Dokumen dihapus")
	return h.inertiaService.Redirect(c, back(id))
}

// --- recitation recordings (VN) -------------------------------------------------

func (h *GuruProfilHandler) unggahRekaman(c *fiber.Ctx, r guruResolver) error {
	id, ok, err := resolveOrJSON(c, r)
	if !ok {
		return err
	}
	fh, f, err := formFile(c)
	if err != nil {
		return fiberErrJSON(c, err)
	}
	defer f.Close()
	recID, err := h.profil.UnggahRekaman(c.UserContext(), h.userID(c), id, fh.Filename, c.FormValue("keterangan"), f)
	if err != nil {
		return guruProfilJSONErr(c, err)
	}
	list, err := h.profil.ListRekaman(c.UserContext(), id)
	if err != nil {
		return guruProfilJSONErr(c, err)
	}
	return c.JSON(fiber.Map{"id": recID, "rekaman": list})
}

// bukaRekaman streams a recording for the audio player (byte ranges, so
// Safari can play and seek) or, with ?unduh=1, as a download.
func (h *GuruProfilHandler) bukaRekaman(c *fiber.Ctx, r guruResolver) error {
	id, err := r(c)
	if err != nil {
		return c.Status(fiber.StatusForbidden).SendString("Akses ditolak")
	}
	recID, err := strconv.ParseInt(c.Params("rid"), 10, 64)
	if err != nil {
		return c.Status(fiber.StatusNotFound).SendString("Rekaman tidak ditemukan")
	}
	path, mime, nama, err := h.profil.BukaRekaman(c.UserContext(), id, recID)
	if err != nil {
		status, msg := guruProfilPesan(err)
		return c.Status(status).SendString(msg)
	}
	disposisi := "inline"
	if c.Query("unduh") == "1" {
		disposisi = "attachment"
	}
	if err := c.SendFile(path, false); err != nil {
		return err
	}
	// SendFile picks the type from the extension; use the sniffed one.
	if st := c.Response().StatusCode(); st == fiber.StatusOK || st == fiber.StatusPartialContent {
		c.Set(fiber.HeaderContentType, mime)
	}
	c.Set(fiber.HeaderContentDisposition, fmt.Sprintf(`%s; filename="rekaman"; filename*=UTF-8''%s`, disposisi, url.PathEscape(nama)))
	c.Set("X-Content-Type-Options", "nosniff")
	c.Set("Content-Security-Policy", "sandbox; default-src 'none'; media-src 'self'")
	c.Set(fiber.HeaderCacheControl, "private, no-store")
	return nil
}

func (h *GuruProfilHandler) hapusRekaman(c *fiber.Ctx, r guruResolver, back func(int64) string) error {
	id, ok, err := resolveOrJSON(c, r)
	if !ok {
		return err
	}
	recID, err := strconv.ParseInt(c.Params("rid"), 10, 64)
	if err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": "Rekaman tidak ditemukan"})
	}
	if err := h.profil.HapusRekaman(c.UserContext(), id, recID); err != nil {
		_, msg := guruProfilPesan(err)
		h.store.Flash(c, "error", msg)
		return h.inertiaService.Redirect(c, back(id))
	}
	h.store.Flash(c, "success", "Rekaman dihapus")
	return h.inertiaService.Redirect(c, back(id))
}

// --- Koordinator / Super Admin -----------------------------------------------------

func backKoordinator(id int64) string { return fmt.Sprintf("/app/koordinator-guru/guru/%d", id) }

func (h *GuruProfilHandler) Simpan(c *fiber.Ctx) error {
	return h.simpan(c, h.guruKoordinator, backKoordinator)
}
func (h *GuruProfilHandler) Foto(c *fiber.Ctx) error { return h.foto(c, h.guruKoordinator) }
func (h *GuruProfilHandler) UnggahDokumen(c *fiber.Ctx) error {
	return h.unggahDokumen(c, h.guruKoordinator)
}
func (h *GuruProfilHandler) BukaDokumen(c *fiber.Ctx) error {
	return h.bukaDokumen(c, h.guruKoordinator)
}
func (h *GuruProfilHandler) HapusDokumen(c *fiber.Ctx) error {
	return h.hapusDokumen(c, h.guruKoordinator, backKoordinator)
}
func (h *GuruProfilHandler) UnggahRekaman(c *fiber.Ctx) error {
	return h.unggahRekaman(c, h.guruKoordinator)
}
func (h *GuruProfilHandler) BukaRekaman(c *fiber.Ctx) error {
	return h.bukaRekaman(c, h.guruKoordinator)
}
func (h *GuruProfilHandler) HapusRekaman(c *fiber.Ctx) error {
	return h.hapusRekaman(c, h.guruKoordinator, backKoordinator)
}

// --- guru (own record) ----------------------------------------------------------

func backSendiri(int64) string { return "/app/guru/profil" }

func (h *GuruProfilHandler) Saya(c *fiber.Ctx) error {
	sess, _ := h.store.Get(c)
	user := sessionUser(sess)
	g, err := h.guru.GetGuruByUserID(toInt64(sess.Get("user_id")))
	if err != nil || g == nil {
		h.store.Flash(c, "error", "Akun Anda belum terhubung ke data guru")
		return h.inertiaService.Redirect(c, "/app")
	}
	profil, err := h.profil.Get(c.UserContext(), g.ID)
	if err != nil {
		h.store.Flash(c, "error", "Gagal memuat profil")
		return h.inertiaService.Redirect(c, "/app/guru")
	}
	dokumen, err := h.profil.ListDokumen(c.UserContext(), g.ID)
	if err != nil {
		h.store.Flash(c, "error", "Gagal memuat dokumen")
		return h.inertiaService.Redirect(c, "/app/guru")
	}
	labelField, err := h.profil.LabelFieldTambahan(c.UserContext())
	if err != nil {
		h.store.Flash(c, "error", "Gagal memuat profil")
		return h.inertiaService.Redirect(c, "/app/guru")
	}
	return h.inertiaService.Render(c, "guru/ProfilSaya", fiber.Map{"user": user, "guru": g, "profil": profil, "dokumen": dokumen, "labelField": labelField})
}

func (h *GuruProfilHandler) SimpanSaya(c *fiber.Ctx) error {
	return h.simpan(c, h.guruSendiri, backSendiri)
}
func (h *GuruProfilHandler) FotoSaya(c *fiber.Ctx) error { return h.foto(c, h.guruSendiri) }
func (h *GuruProfilHandler) UnggahDokumenSaya(c *fiber.Ctx) error {
	return h.unggahDokumen(c, h.guruSendiri)
}
func (h *GuruProfilHandler) BukaDokumenSaya(c *fiber.Ctx) error {
	return h.bukaDokumen(c, h.guruSendiri)
}
func (h *GuruProfilHandler) HapusDokumenSaya(c *fiber.Ctx) error {
	return h.hapusDokumen(c, h.guruSendiri, backSendiri)
}

// --- import ---------------------------------------------------------------------------

func (h *GuruProfilHandler) Impor(c *fiber.Ctx) error {
	sess, _ := h.store.Get(c)
	return h.inertiaService.Render(c, "koordinator/GuruImporProfil", fiber.Map{"user": sessionUser(sess)})
}

func (h *GuruProfilHandler) ImporPratinjau(c *fiber.Ctx) error {
	_, f, err := formFile(c)
	if err != nil {
		return fiberErrJSON(c, err)
	}
	defer f.Close()
	pr, err := h.profil.PratinjauImpor(c.UserContext(), f)
	if err != nil {
		return guruProfilJSONErr(c, err)
	}
	return c.JSON(pr)
}

func (h *GuruProfilHandler) ImporTerapkan(c *fiber.Ctx) error {
	_, f, err := formFile(c)
	if err != nil {
		return fiberErrJSON(c, err)
	}
	defer f.Close()
	pilihan := map[int]int64{}
	if raw := c.FormValue("pilihan"); raw != "" {
		var m map[string]int64
		if err := json.Unmarshal([]byte(raw), &m); err != nil {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Pilihan guru tidak valid"})
		}
		for k, v := range m {
			n, err := strconv.Atoi(k)
			if err != nil || v < 0 {
				return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Pilihan guru tidak valid"})
			}
			pilihan[n] = v
		}
	}
	hasil, err := h.profil.TerapkanImpor(c.UserContext(), h.userID(c), f, pilihan, c.FormValue("unduh_foto") == "1")
	if err != nil {
		return guruProfilJSONErr(c, err)
	}
	return c.JSON(hasil)
}
