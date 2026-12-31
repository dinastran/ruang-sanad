package handlers

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"log"
	"mime/multipart"
	"strconv"
	"strings"

	"github.com/gofiber/fiber/v2"
	"github.com/maulanashalihin/laju-go/app/services"
	"github.com/maulanashalihin/laju-go/app/session"
)

// IjazahCetakHandler prints the certificates of short-program participants
// who passed: the Ijazah Program page (admin_kelas, cs, super_admin), the
// teacher (mujiz) data per batch, and the PDF downloads for staff and for the
// participant's private link.
type IjazahCetakHandler struct {
	ijazah         *services.ProgramIjazahService
	store          *session.Store
	inertiaService *services.InertiaService
}

func NewIjazahCetakHandler(ijazah *services.ProgramIjazahService, store *session.Store, inertiaService *services.InertiaService) *IjazahCetakHandler {
	return &IjazahCetakHandler{ijazah: ijazah, store: store, inertiaService: inertiaService}
}

const ijazahProgramPath = "/app/ijazah-program"

// ijazahBatchPath is the page an ijazah action returns to: the Ijazah Program
// page, or the CRM program page, whichever the request came from.
func ijazahBatchPath(c *fiber.Ctx, pid int64) string {
	if !strings.HasPrefix(c.Path(), ijazahProgramPath) {
		return leadProgramBatchPath(c, pid)
	}
	if b, err := strconv.ParseInt(c.Query("batch"), 10, 64); err == nil && b >= 0 {
		return fmt.Sprintf("%s/%d?batch=%d", ijazahProgramPath, pid, b)
	}
	return fmt.Sprintf("%s/%d", ijazahProgramPath, pid)
}

func (h *IjazahCetakHandler) Index(c *fiber.Ctx) error {
	sess, _ := h.store.Get(c)
	programs, err := h.ijazah.DaftarProgram(c.UserContext())
	if err != nil {
		return err
	}
	return h.inertiaService.Render(c, "app/IjazahPrograms", fiber.Map{"user": sessionUser(sess), "programs": programs})
}

func (h *IjazahCetakHandler) Show(c *fiber.Ctx) error {
	sess, _ := h.store.Get(c)
	pid, err := sourceIDParam(c, "pid")
	if err != nil {
		return h.inertiaService.Redirect(c, ijazahProgramPath)
	}
	batch, err := strconv.ParseInt(c.Query("batch"), 10, 64)
	if err != nil {
		batch = -1
	}
	d, err := h.ijazah.Halaman(c.UserContext(), pid, batch)
	if err != nil {
		h.store.Flash(c, "error", ijazahPesan(err))
		return h.inertiaService.Redirect(c, ijazahProgramPath)
	}
	return h.inertiaService.Render(c, "app/IjazahProgramDetail", fiber.Map{"user": sessionUser(sess), "program": d})
}

func (h *IjazahCetakHandler) batch(c *fiber.Ctx) int64 {
	b, _ := strconv.ParseInt(c.Query("batch"), 10, 64)
	return max(b, 0)
}

// SimpanGuru takes multipart: nama, nama_arab, tanggal, nama_syaikh, and
// optionally "foto" and "foto_syaikh" (cropped JPEG 3:4) and "ttd" (PNG/JPG).
// JSON answer: called with fetch.
func (h *IjazahCetakHandler) SimpanGuru(c *fiber.Ctx) error {
	pid, err := sourceIDParam(c, "pid")
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Data tidak valid"})
	}
	in := services.IjazahGuruInput{Nama: c.FormValue("nama"), NamaArab: c.FormValue("nama_arab"), Tanggal: c.FormValue("tanggal"), NamaSyaikh: c.FormValue("nama_syaikh")}
	for nama, ke := range map[string]*io.Reader{"foto": &in.Foto, "foto_syaikh": &in.FotoSyaikh, "ttd": &in.TTD} {
		fh, err := c.FormFile(nama)
		if err != nil {
			continue // not sent: keep the current file
		}
		var f multipart.File
		if f, err = fh.Open(); err != nil {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Gambar tidak bisa dibuka, coba lagi"})
		}
		defer f.Close()
		*ke = f
	}
	if err := h.ijazah.SimpanGuru(c.UserContext(), pid, h.batch(c), c.Params("jenis"), in, c.Locals("user_id").(int64)); err != nil {
		status := fiber.StatusInternalServerError
		var ie *services.IjazahError
		if errors.As(err, &ie) {
			status = fiber.StatusUnprocessableEntity
		}
		return c.Status(status).JSON(fiber.Map{"error": ijazahPesan(err)})
	}
	return c.JSON(fiber.Map{"ok": true})
}

func (h *IjazahCetakHandler) SalinGuru(c *fiber.Ctx) error {
	pid, err := sourceIDParam(c, "pid")
	if err == nil {
		_, err = h.ijazah.SalinGuru(c.UserContext(), pid, h.batch(c), c.Locals("user_id").(int64))
	}
	if err != nil {
		h.store.Flash(c, "error", ijazahPesan(err))
	} else {
		h.store.Flash(c, "success", "Data guru disalin. Periksa tanggalnya untuk batch ini.")
	}
	return h.inertiaService.Redirect(c, ijazahBatchPath(c, pid))
}

// BerkasGuru serves a teacher's photo or signature (staff only).
func (h *IjazahCetakHandler) BerkasGuru(c *fiber.Ctx) error {
	pid, err := sourceIDParam(c, "pid")
	if err != nil {
		return c.Status(fiber.StatusNotFound).SendString("Gambar tidak ditemukan")
	}
	path, err := h.ijazah.BerkasGuru(c.UserContext(), pid, h.batch(c), c.Params("jenis"), c.Params("berkas"))
	if err != nil {
		return c.Status(fiber.StatusNotFound).SendString("Gambar tidak ditemukan")
	}
	if err := sendFotoIjazah(c, path); err != nil {
		return err
	}
	if c.Params("berkas") == "ttd" {
		c.Set(fiber.HeaderContentType, "image/png")
	}
	return nil
}

func kirimPDF(c *fiber.Ctx, x *services.IjazahPDF, cara string) error {
	c.Set(fiber.HeaderContentType, "application/pdf")
	c.Set(fiber.HeaderContentDisposition, fmt.Sprintf(`%s; filename="%s"`, cara, x.NamaFile))
	c.Set("X-Content-Type-Options", "nosniff")
	c.Set(fiber.HeaderCacheControl, "private, no-store")
	return c.Send(x.Data)
}

func (h *IjazahCetakHandler) gagal(c *fiber.Ctx, pid int64, err error) error {
	h.store.Flash(c, "error", ijazahPesan(err))
	return c.Redirect(ijazahBatchPath(c, pid), fiber.StatusSeeOther)
}

// Contoh opens a sample certificate in the browser.
func (h *IjazahCetakHandler) Contoh(c *fiber.Ctx) error {
	pid, err := sourceIDParam(c, "pid")
	if err != nil {
		return c.Redirect(ijazahProgramPath, fiber.StatusSeeOther)
	}
	x, err := h.ijazah.Contoh(c.UserContext(), pid, h.batch(c), c.Params("jenis"))
	if err != nil {
		return h.gagal(c, pid, err)
	}
	return kirimPDF(c, x, "inline")
}

func (h *IjazahCetakHandler) PDF(c *fiber.Ctx) error {
	pid, err := sourceIDParam(c, "pid")
	if err != nil {
		return c.Redirect(ijazahProgramPath, fiber.StatusSeeOther)
	}
	oid, err := sourceIDParam(c, "oid")
	if err != nil {
		return h.gagal(c, pid, services.ErrIjazahTidakAda)
	}
	x, err := h.ijazah.CetakAdmin(c.UserContext(), pid, oid, c.Params("jenis"))
	if err != nil {
		return h.gagal(c, pid, err)
	}
	return kirimPDF(c, x, "attachment")
}

// Zip downloads every approved participant's certificates of one batch;
// ?jk=L or ?jk=P limits it to ikhwan or akhwat.
func (h *IjazahCetakHandler) Zip(c *fiber.Ctx) error {
	pid, err := sourceIDParam(c, "pid")
	if err != nil {
		return c.Redirect(ijazahProgramPath, fiber.StatusSeeOther)
	}
	ctx := c.UserContext()
	z, err := h.ijazah.SiapkanZip(ctx, pid, h.batch(c), c.Query("jk"))
	if err != nil {
		return h.gagal(c, pid, err)
	}
	c.Set(fiber.HeaderContentType, "application/zip")
	c.Set(fiber.HeaderContentDisposition, fmt.Sprintf(`attachment; filename="%s"`, z.NamaFile))
	c.Set(fiber.HeaderCacheControl, "private, no-store")
	c.Context().SetBodyStreamWriter(func(w *bufio.Writer) {
		if err := h.ijazah.TulisZipPDF(ctx, w, z); err != nil {
			log.Printf("ijazah zip program %d: %v", pid, err)
		}
		_ = w.Flush()
	})
	return nil
}

// PublicPDF is the participant's own download from the private link.
func (h *IjazahCetakHandler) PublicPDF(c *fiber.Ctx) error {
	publicNoStore(c)
	x, err := h.ijazah.CetakPublik(c.UserContext(), c.Params("token"), c.Params("jenis"))
	if err != nil {
		return c.Status(fiber.StatusNotFound).SendString(ijazahPesan(err))
	}
	return kirimPDF(c, x, "attachment")
}
