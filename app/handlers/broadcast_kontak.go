package handlers

import (
	"errors"
	"fmt"
	"io"
	"strconv"

	"github.com/gofiber/fiber/v2"
	"github.com/maulanashalihin/laju-go/app/queries"
	"github.com/maulanashalihin/laju-go/app/services"
	"github.com/maulanashalihin/laju-go/app/session"
)

const broadcastKontakPath = broadcastPath + "/kontak"

// BroadcastKontakHandler serves /app/broadcast/kontak: contact lists imported
// from Excel or CSV files, used as broadcast recipients.
type BroadcastKontakHandler struct {
	bc             *services.BroadcastService
	store          *session.Store
	inertiaService *services.InertiaService
}

func NewBroadcastKontakHandler(bc *services.BroadcastService, store *session.Store, inertiaService *services.InertiaService) *BroadcastKontakHandler {
	return &BroadcastKontakHandler{bc: bc, store: store, inertiaService: inertiaService}
}

func (h *BroadcastKontakHandler) Index(c *fiber.Ctx) error {
	sess, _ := h.store.Get(c)
	list, err := h.bc.DaftarKontak(c.UserContext())
	if err != nil {
		return err
	}
	return h.inertiaService.Render(c, "app/BroadcastKontak", fiber.Map{"user": sessionUser(sess), "daftar": list})
}

func (h *BroadcastKontakHandler) Show(c *fiber.Ctx) error {
	id, err := c.ParamsInt("id")
	if err != nil {
		return c.Redirect(broadcastKontakPath)
	}
	halaman, _ := strconv.ParseInt(c.Query("halaman", "1"), 10, 64)
	halaman = max(halaman, 1)
	d, isi, total, err := h.bc.IsiDaftarKontak(c.UserContext(), int64(id), c.Query("cari"), halaman)
	if errors.Is(err, queries.ErrBroadcastKontakNotFound) {
		h.store.Flash(c, "error", err.Error())
		return c.Redirect(broadcastKontakPath)
	}
	if err != nil {
		return err
	}
	sess, _ := h.store.Get(c)
	return h.inertiaService.Render(c, "app/BroadcastKontakDetail", fiber.Map{
		"user": sessionUser(sess), "daftar": d, "kontak": isi, "total": total, "cari": c.Query("cari"), "halaman": halaman,
	})
}

func (h *BroadcastKontakHandler) Template(c *fiber.Ctx) error {
	data, err := services.TemplateKontak()
	if err != nil {
		return err
	}
	c.Set(fiber.HeaderContentType, "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	c.Set(fiber.HeaderContentDisposition, `attachment; filename="template-kontak-broadcast.xlsx"`)
	return c.Send(data)
}

// bacaUnggahan returns the uploaded contact file; the service checks its size
// and content, so at most one byte over the limit is read.
func bacaUnggahan(c *fiber.Ctx) ([]byte, error) {
	fh, err := c.FormFile("file")
	if err != nil {
		return nil, fmt.Errorf("%w: pilih file dulu", services.ErrBroadcastInvalid)
	}
	f, err := fh.Open()
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return io.ReadAll(io.LimitReader(f, services.BroadcastMaxFileKontak+1))
}

func kontakJSON(c *fiber.Ctx, res any, err error) error {
	if err != nil {
		return c.Status(fiber.StatusUnprocessableEntity).JSON(fiber.Map{"error": pesanError(err)})
	}
	return c.JSON(res)
}

// Pratinjau reports what a file contains; nothing is saved (JSON).
func (h *BroadcastKontakHandler) Pratinjau(c *fiber.Ctx) error {
	data, err := bacaUnggahan(c)
	if err != nil {
		return kontakJSON(c, nil, err)
	}
	res, err := h.bc.PratinjauKontak(c.UserContext(), data)
	return kontakJSON(c, res, err)
}

// Impor saves a file to a new list ("nama") or an existing one ("daftar_id") (JSON).
func (h *BroadcastKontakHandler) Impor(c *fiber.Ctx) error {
	data, err := bacaUnggahan(c)
	if err != nil {
		return kontakJSON(c, nil, err)
	}
	var daftarID int64
	if v := c.FormValue("daftar_id"); v != "" {
		if daftarID, err = strconv.ParseInt(v, 10, 64); err != nil || daftarID <= 0 {
			return kontakJSON(c, nil, queries.ErrBroadcastKontakNotFound)
		}
	}
	res, err := h.bc.ImporKontak(c.UserContext(), data, daftarID, c.FormValue("nama"), userID(c))
	return kontakJSON(c, res, err)
}

func (h *BroadcastKontakHandler) selesai(c *fiber.Ctx, err error, ok, path string) error {
	if err != nil {
		h.store.Flash(c, "error", pesanError(err))
		return h.inertiaService.Back(c, path)
	}
	h.store.Flash(c, "success", ok)
	return h.inertiaService.Redirect(c, path)
}

func (h *BroadcastKontakHandler) HapusDaftar(c *fiber.Ctx) error {
	id, err := c.ParamsInt("id")
	if err == nil {
		err = h.bc.HapusDaftarKontak(c.UserContext(), int64(id))
	}
	return h.selesai(c, err, "Daftar kontak dihapus", broadcastKontakPath)
}

func (h *BroadcastKontakHandler) HapusKontak(c *fiber.Ctx) error {
	id, err := c.ParamsInt("id")
	if err != nil {
		return h.selesai(c, err, "", broadcastKontakPath)
	}
	var in struct {
		KontakID int64 `json:"kontak_id"`
	}
	if err = c.BodyParser(&in); err == nil {
		err = h.bc.HapusKontak(c.UserContext(), int64(id), in.KontakID)
	}
	if err != nil {
		h.store.Flash(c, "error", pesanError(err))
	} else {
		h.store.Flash(c, "success", "Kontak dihapus dari daftar")
	}
	return h.inertiaService.Back(c, fmt.Sprintf("%s/%d", broadcastKontakPath, id))
}
