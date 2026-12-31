package handlers

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"log"
	"strconv"

	"github.com/gofiber/fiber/v2"
	"github.com/maulanashalihin/laju-go/app/models"
	"github.com/maulanashalihin/laju-go/app/services"
	"github.com/maulanashalihin/laju-go/app/session"
)

// ProgramIjazahHandler serves the certificate (ijazah) data of short-program
// participants who passed: the admin actions on the program page (mark lulus,
// approve, ask for corrections, photo, ZIP export) and the participant's
// private form /ijazah/:token.
type ProgramIjazahHandler struct {
	ijazah         *services.ProgramIjazahService
	store          *session.Store
	inertiaService *services.InertiaService
}

func NewProgramIjazahHandler(ijazah *services.ProgramIjazahService, store *session.Store, inertiaService *services.InertiaService) *ProgramIjazahHandler {
	return &ProgramIjazahHandler{ijazah: ijazah, store: store, inertiaService: inertiaService}
}

func ijazahPesan(err error) string {
	var ie *services.IjazahError
	if errors.As(err, &ie) || errors.Is(err, services.ErrIjazahTidakAda) || errors.Is(err, services.ErrIjazahTerkunci) || errors.Is(err, services.ErrIjazahBukanAktif) {
		return err.Error()
	}
	log.Printf("ijazah: %v", err)
	return "Terjadi kesalahan, coba lagi"
}

func (h *ProgramIjazahHandler) done(c *fiber.Ctx, pid int64, err error, success string) error {
	if err != nil {
		h.store.Flash(c, "error", ijazahPesan(err))
	} else {
		h.store.Flash(c, "success", success)
	}
	return h.inertiaService.Redirect(c, ijazahBatchPath(c, pid))
}

func (h *ProgramIjazahHandler) ids(c *fiber.Ctx) (int64, int64, error) {
	pid, err := sourceIDParam(c, "pid")
	if err != nil {
		return 0, 0, err
	}
	oid, err := sourceIDParam(c, "oid")
	return pid, oid, err
}

// --- Admin -------------------------------------------------------------------------

func (h *ProgramIjazahHandler) TandaiLulus(c *fiber.Ctx) error {
	pid, err := sourceIDParam(c, "pid")
	var req struct {
		OrderIDs []int64 `json:"order_ids"`
	}
	if err != nil || c.BodyParser(&req) != nil {
		return h.done(c, pid, errors.New("data tidak valid"), "")
	}
	n, err := h.ijazah.TandaiLulus(c.UserContext(), pid, req.OrderIDs, c.Locals("user_id").(int64))
	msg := fmt.Sprintf("%d peserta ditandai lulus.", n)
	if h.ijazah.BroadcastSiap() {
		msg += " Broadcast link ijazah sudah disiapkan sebagai draf; buka, cek, lalu Kirim."
	} else {
		msg += " Salin link data ijazah masing-masing lalu kirimkan ke peserta."
	}
	if n == 0 && err == nil {
		msg = "Peserta yang dipilih sudah ditandai lulus sebelumnya"
	}
	return h.done(c, pid, err, msg)
}

// SiapkanBroadcast opens (or first prepares) the draft broadcast that sends
// the batch's private links: the data form, or with ?jenis=unduh the
// certificate download. Nothing is sent until someone presses Kirim there.
func (h *ProgramIjazahHandler) SiapkanBroadcast(c *fiber.Ctx) error {
	pid, err := sourceIDParam(c, "pid")
	if err != nil {
		return h.done(c, pid, errors.New("data tidak valid"), "")
	}
	batch, _ := strconv.ParseInt(c.Query("batch"), 10, 64)
	id, err := h.ijazah.SiapkanBroadcast(c.UserContext(), pid, batch, c.Query("jenis") == "unduh", c.Locals("user_id").(int64))
	if err != nil {
		return h.done(c, pid, err, "")
	}
	return h.inertiaService.Redirect(c, fmt.Sprintf("/app/broadcast/%d", id))
}

func (h *ProgramIjazahHandler) BatalLulus(c *fiber.Ctx) error {
	pid, oid, err := h.ids(c)
	if err != nil {
		return h.done(c, pid, errors.New("data tidak valid"), "")
	}
	return h.done(c, pid, h.ijazah.BatalLulus(c.UserContext(), pid, oid, c.Locals("user_id").(int64)), "Tanda lulus dibatalkan; link dan data ijazah peserta itu dihapus")
}

func (h *ProgramIjazahHandler) Setujui(c *fiber.Ctx) error {
	pid, oid, err := h.ids(c)
	if err != nil {
		return h.done(c, pid, errors.New("data tidak valid"), "")
	}
	return h.done(c, pid, h.ijazah.Setujui(c.UserContext(), pid, oid, c.Locals("user_id").(int64)), "Data ijazah disetujui dan dikunci")
}

func (h *ProgramIjazahHandler) Perbaikan(c *fiber.Ctx) error {
	pid, oid, err := h.ids(c)
	var req struct {
		Alasan string `json:"alasan"`
	}
	if err != nil || c.BodyParser(&req) != nil {
		return h.done(c, pid, errors.New("data tidak valid"), "")
	}
	return h.done(c, pid, h.ijazah.MintaPerbaikan(c.UserContext(), pid, oid, req.Alasan),
		"Status diubah ke Perlu perbaikan. Kirim lagi link-nya ke peserta; alasannya tampil di form.")
}

func sendFotoIjazah(c *fiber.Ctx, path string) error {
	c.Set(fiber.HeaderContentType, "image/jpeg")
	c.Set("X-Content-Type-Options", "nosniff")
	c.Set(fiber.HeaderCacheControl, "private, no-store")
	return c.SendFile(path, false)
}

func (h *ProgramIjazahHandler) Foto(c *fiber.Ctx) error {
	pid, oid, err := h.ids(c)
	if err != nil {
		return c.Status(fiber.StatusNotFound).SendString("Foto tidak ditemukan")
	}
	path, err := h.ijazah.FotoAdmin(c.UserContext(), pid, oid)
	if err != nil {
		return c.Status(fiber.StatusNotFound).SendString("Foto tidak ditemukan")
	}
	return sendFotoIjazah(c, path)
}

// Ekspor downloads data.csv + photos of one batch as a ZIP. ?semua=1 also
// includes data filled in but not approved yet.
func (h *ProgramIjazahHandler) Ekspor(c *fiber.Ctx) error {
	pid, err := sourceIDParam(c, "pid")
	if err != nil {
		return h.inertiaService.Redirect(c, leadProgramsPath)
	}
	batch, _ := strconv.ParseInt(c.Query("batch"), 10, 64)
	e, err := h.ijazah.SiapkanEkspor(c.UserContext(), pid, batch, c.Query("semua") == "1")
	if err != nil {
		h.store.Flash(c, "error", ijazahPesan(err))
		return c.Redirect(leadProgramBatchPath(c, pid), fiber.StatusSeeOther)
	}
	c.Set(fiber.HeaderContentType, "application/zip")
	c.Set(fiber.HeaderContentDisposition, fmt.Sprintf(`attachment; filename="%s"`, e.NamaFile))
	c.Set(fiber.HeaderCacheControl, "private, no-store")
	c.Context().SetBodyStreamWriter(func(w *bufio.Writer) {
		if err := h.ijazah.TulisZip(w, e); err != nil {
			log.Printf("ijazah ekspor program %d: %v", pid, err)
		}
		_ = w.Flush()
	})
	return nil
}

// --- Private form -------------------------------------------------------------------------

func publicNoStore(c *fiber.Ctx) {
	c.Set(fiber.HeaderCacheControl, "no-store")
	c.Set("Referrer-Policy", "no-referrer")
	c.Set("X-Robots-Tag", "noindex, nofollow")
}

func (h *ProgramIjazahHandler) Page(c *fiber.Ctx) error {
	info, err := h.ijazah.Publik(c.UserContext(), c.Params("token"))
	props := fiber.Map{"token": c.Params("token")}
	if err != nil {
		c.Status(fiber.StatusNotFound)
		props["galat"] = ijazahPesan(err)
	} else {
		props["data"] = info
	}
	publicNoStore(c)
	return h.inertiaService.Render(c, "public/IjazahProgram", props)
}

func (h *ProgramIjazahHandler) PublicFoto(c *fiber.Ctx) error {
	path, err := h.ijazah.FotoPublik(c.UserContext(), c.Params("token"))
	if err != nil {
		return c.Status(fiber.StatusNotFound).SendString("Foto tidak ditemukan")
	}
	c.Set("Referrer-Policy", "no-referrer")
	return sendFotoIjazah(c, path)
}

// Submit takes multipart: nama_lengkap, jenis_kelamin, nama_ayah, nama_arab,
// konfirmasi ("1"), and an optional cropped photo "foto".
func (h *ProgramIjazahHandler) Submit(c *fiber.Ctx) error {
	publicNoStore(c)
	d := models.ProgramIjazahData{
		NamaLengkap: c.FormValue("nama_lengkap"), JenisKelamin: c.FormValue("jenis_kelamin"),
		NamaAyah: c.FormValue("nama_ayah"), NamaArab: c.FormValue("nama_arab"), Konfirmasi: c.FormValue("konfirmasi") == "1",
	}
	var foto io.Reader
	if fh, err := c.FormFile("foto"); err == nil {
		f, err := fh.Open()
		if err != nil {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Foto tidak bisa dibuka, coba lagi"})
		}
		defer f.Close()
		foto = f
	}
	err := h.ijazah.Kirim(c.UserContext(), c.Params("token"), d, foto)
	if err != nil {
		status := fiber.StatusUnprocessableEntity
		var ie *services.IjazahError
		switch {
		case errors.Is(err, services.ErrIjazahTidakAda), errors.Is(err, services.ErrIjazahBukanAktif):
			status = fiber.StatusNotFound
		case errors.Is(err, services.ErrIjazahTerkunci):
			status = fiber.StatusConflict
		case errors.As(err, &ie):
		default:
			status = fiber.StatusInternalServerError
		}
		return c.Status(status).JSON(fiber.Map{"error": ijazahPesan(err)})
	}
	info, err := h.ijazah.Publik(c.UserContext(), c.Params("token"))
	if err != nil {
		return c.JSON(fiber.Map{"ok": true})
	}
	return c.JSON(fiber.Map{"ok": true, "data": info})
}
