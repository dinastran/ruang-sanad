package handlers

import (
	"fmt"
	"strconv"

	"github.com/gofiber/fiber/v2"
	"github.com/maulanashalihin/laju-go/app/models"
	"github.com/maulanashalihin/laju-go/app/services"
	"github.com/maulanashalihin/laju-go/app/session"
)

// JadwalPenawaranHandler serves /app/jadwal-penawaran: the class schedules the
// CS AI offers to calon santri, with quota per gender.
type JadwalPenawaranHandler struct {
	jadwal         *services.JadwalPenawaranService
	store          *session.Store
	inertiaService *services.InertiaService
}

func NewJadwalPenawaranHandler(jadwal *services.JadwalPenawaranService, store *session.Store, inertiaService *services.InertiaService) *JadwalPenawaranHandler {
	return &JadwalPenawaranHandler{jadwal: jadwal, store: store, inertiaService: inertiaService}
}

const jadwalPenawaranPath = "/app/jadwal-penawaran"

func (h *JadwalPenawaranHandler) Index(c *fiber.Ctx) error {
	sess, _ := h.store.Get(c)
	list, err := h.jadwal.List(c.UserContext())
	if err != nil {
		return err
	}
	usulan, err := h.jadwal.ListUsulan(c.UserContext())
	if err != nil {
		return err
	}
	return h.inertiaService.Render(c, "app/JadwalPenawaran", fiber.Map{
		"user":   sessionUser(sess),
		"jadwal": list,
		"usulan": usulan,
	})
}

func (h *JadwalPenawaranHandler) done(c *fiber.Ctx, err error, ok string) error {
	if err != nil {
		h.store.Flash(c, "error", err.Error())
	} else {
		h.store.Flash(c, "success", ok)
	}
	return h.inertiaService.Redirect(c, jadwalPenawaranPath)
}

func jadwalID(c *fiber.Ctx) (int64, bool) {
	id, err := strconv.ParseInt(c.Params("id"), 10, 64)
	return id, err == nil && id > 0
}

func (h *JadwalPenawaranHandler) Store(c *fiber.Ctx) error {
	var req models.JadwalPenawaranRequest
	if err := c.BodyParser(&req); err != nil {
		return h.done(c, fiber.NewError(fiber.StatusBadRequest, "data jadwal tidak valid"), "")
	}
	return h.done(c, h.jadwal.Create(c.UserContext(), req), "Jadwal ditambahkan")
}

func (h *JadwalPenawaranHandler) Update(c *fiber.Ctx) error {
	id, ok := jadwalID(c)
	var req models.JadwalPenawaranRequest
	if !ok || c.BodyParser(&req) != nil {
		return h.done(c, fiber.NewError(fiber.StatusBadRequest, "data jadwal tidak valid"), "")
	}
	return h.done(c, h.jadwal.Update(c.UserContext(), id, req), "Jadwal disimpan")
}

func (h *JadwalPenawaranHandler) ResetPeriode(c *fiber.Ctx) error {
	id, ok := jadwalID(c)
	if !ok {
		return h.done(c, services.ErrJadwalNotFound, "")
	}
	return h.done(c, h.jadwal.ResetPeriode(c.UserContext(), id), "Periode baru dimulai; hitungan kuota kembali dari nol")
}

func (h *JadwalPenawaranHandler) Delete(c *fiber.Ctx) error {
	id, ok := jadwalID(c)
	if !ok {
		return h.done(c, services.ErrJadwalNotFound, "")
	}
	return h.done(c, h.jadwal.Delete(c.UserContext(), id), "Jadwal dihapus")
}

// Koreksi records a manual +/- on the seats taken (e.g. santri closed from
// another CS number). The CS AI reads the corrected numbers right away.
func (h *JadwalPenawaranHandler) Koreksi(c *fiber.Ctx) error {
	id, ok := jadwalID(c)
	var req models.JadwalKoreksiRequest
	if !ok || c.BodyParser(&req) != nil {
		return h.done(c, fiber.NewError(fiber.StatusBadRequest, "data koreksi tidak valid"), "")
	}
	sess, _ := h.store.Get(c)
	return h.done(c, h.jadwal.Koreksi(c.UserContext(), id, sessionUser(sess).ID, req), "Koreksi kursi disimpan; CS AI langsung membaca angka baru")
}

// BukaUsulan opens a CS AI schedule proposal as a new offered schedule.
func (h *JadwalPenawaranHandler) BukaUsulan(c *fiber.Ctx) error {
	id, ok := jadwalID(c)
	var req models.JadwalUsulanBukaRequest
	if !ok || c.BodyParser(&req) != nil {
		return h.done(c, fiber.NewError(fiber.StatusBadRequest, "data jadwal tidak valid"), "")
	}
	sess, _ := h.store.Get(c)
	n, err := h.jadwal.BukaUsulan(c.UserContext(), id, sessionUser(sess).ID, req)
	msg := "Jadwal dibuka dari usulan"
	if n > 0 {
		msg = fmt.Sprintf("Jadwal dibuka dari usulan; %d lead peminat otomatis memilih jadwal ini", n)
	}
	return h.done(c, err, msg)
}

// TolakUsulan closes a CS AI schedule proposal.
func (h *JadwalPenawaranHandler) TolakUsulan(c *fiber.Ctx) error {
	id, ok := jadwalID(c)
	var req models.JadwalUsulanTolakRequest
	if !ok || c.BodyParser(&req) != nil {
		return h.done(c, fiber.NewError(fiber.StatusBadRequest, "data usulan tidak valid"), "")
	}
	sess, _ := h.store.Get(c)
	return h.done(c, h.jadwal.TolakUsulan(c.UserContext(), id, sessionUser(sess).ID, req), "Usulan jadwal ditolak")
}
