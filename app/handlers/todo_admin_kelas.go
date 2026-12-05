package handlers

import (
	"errors"
	"log/slog"
	"strconv"

	"github.com/gofiber/fiber/v2"
	"github.com/maulanashalihin/laju-go/app/services"
	"github.com/maulanashalihin/laju-go/app/session"
)

// TodoAdminKelasHandler serves /app/kelas/todo: the page (Inertia) and its
// actions (JSON, each returning the refreshed page data).
type TodoAdminKelasHandler struct {
	todo    *services.TodoAdminKelasService
	izin    *services.IzinService
	outbox  *services.AdminKelasOutboxService
	rapor   *services.RaporService
	store   *session.Store
	inertia *services.InertiaService
}

func NewTodoAdminKelasHandler(todo *services.TodoAdminKelasService, izin *services.IzinService, outbox *services.AdminKelasOutboxService, store *session.Store, inertia *services.InertiaService) *TodoAdminKelasHandler {
	return &TodoAdminKelasHandler{todo: todo, izin: izin, outbox: outbox, store: store, inertia: inertia}
}

func (h *TodoAdminKelasHandler) err(c *fiber.Ctx, err error) error {
	switch {
	case errors.Is(err, services.ErrSapaTidakAda):
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": err.Error()})
	case errors.Is(err, services.ErrIzinSudahDiputuskan), errors.Is(err, services.ErrMasalahSudahDitinjau), errors.Is(err, services.ErrTodoSedangDitangani):
		return c.Status(fiber.StatusConflict).JSON(fiber.Map{"error": err.Error()})
	case errors.Is(err, services.ErrSapaInput):
		return c.Status(fiber.StatusUnprocessableEntity).JSON(fiber.Map{"error": err.Error()})
	default:
		slog.Error("todo admin kelas", "err", err)
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "Terjadi kesalahan; coba lagi"})
	}
}

func (h *TodoAdminKelasHandler) Index(c *fiber.Ctx) error {
	sess, _ := h.store.Get(c)
	page, err := h.todo.Halaman(c.UserContext(), userID(c))
	if err != nil {
		slog.Error("todo admin kelas: halaman", "err", err)
		h.store.Flash(c, "error", "Gagal memuat Todo Admin Kelas")
		return h.inertia.Redirect(c, "/app/kelas")
	}
	return h.inertia.Render(c, "app/TodoAdminKelas", fiber.Map{"user": sessionUser(sess), "page": page})
}

func (h *TodoAdminKelasHandler) data(c *fiber.Ctx) error {
	page, err := h.todo.Halaman(c.UserContext(), userID(c))
	if err != nil {
		return h.err(c, err)
	}
	return c.JSON(page)
}

// Jumlah feeds the menu badge; it never waits on GOWA.
func (h *TodoAdminKelasHandler) Jumlah(c *fiber.Ctx) error {
	rk, err := h.todo.Jumlah(c.UserContext(), userID(c))
	if err != nil {
		return h.err(c, err)
	}
	return c.JSON(fiber.Map{"total": rk.Total, "per_jenis": rk.PerJenis})
}

func (h *TodoAdminKelasHandler) Izin(c *fiber.Ctx) error {
	id, err := strconv.ParseInt(c.Params("id"), 10, 64)
	if err != nil || id <= 0 {
		return c.SendStatus(fiber.StatusBadRequest)
	}
	var in struct {
		Aksi string `json:"aksi"`
	}
	if err := c.BodyParser(&in); err != nil {
		return c.SendStatus(fiber.StatusBadRequest)
	}
	if err := h.izin.Putuskan(c.UserContext(), userID(c), id, in.Aksi); err != nil {
		return h.err(c, err)
	}
	return h.data(c)
}

func (h *TodoAdminKelasHandler) Tangani(c *fiber.Ctx) error {
	sid, err := strconv.ParseInt(c.Params("sid"), 10, 64)
	if err != nil || sid <= 0 {
		return c.SendStatus(fiber.StatusBadRequest)
	}
	if err := h.todo.Tangani(c.UserContext(), userID(c), sid); err != nil {
		return h.err(c, err)
	}
	return c.JSON(fiber.Map{"ok": true})
}

func (h *TodoAdminKelasHandler) TinjauKirim(c *fiber.Ctx) error {
	var in struct {
		IDs  []int64 `json:"ids"`
		Aksi string  `json:"aksi"`
	}
	if err := c.BodyParser(&in); err != nil || len(in.IDs) == 0 || len(in.IDs) > 500 {
		return c.SendStatus(fiber.StatusBadRequest)
	}
	if _, err := h.outbox.TinjauMasalah(c.UserContext(), userID(c), in.IDs, in.Aksi); err != nil {
		return h.err(c, err)
	}
	return h.data(c)
}

// SetRapor enables the "Kirim rapor sekarang" action.
func (h *TodoAdminKelasHandler) SetRapor(r *services.RaporService) { h.rapor = r }

// KirimRapor queues last month's report for one santri now.
func (h *TodoAdminKelasHandler) KirimRapor(c *fiber.Ctx) error {
	sid, err := strconv.ParseInt(c.Params("sid"), 10, 64)
	if err != nil || sid <= 0 || h.rapor == nil {
		return c.SendStatus(fiber.StatusBadRequest)
	}
	if err := h.rapor.KirimSekarang(c.UserContext(), userID(c), sid); err != nil {
		return h.err(c, err)
	}
	return h.data(c)
}

func (h *TodoAdminKelasHandler) KirimUlang(c *fiber.Ctx) error {
	id, err := strconv.ParseInt(c.Params("id"), 10, 64)
	if err != nil || id <= 0 {
		return c.SendStatus(fiber.StatusBadRequest)
	}
	if _, err := h.outbox.KirimUlangMasalah(c.UserContext(), userID(c), id); err != nil {
		return h.err(c, err)
	}
	return h.data(c)
}
