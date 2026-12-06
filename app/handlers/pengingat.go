package handlers

import (
	"errors"

	"github.com/gofiber/fiber/v2"
	"github.com/maulanashalihin/laju-go/app/models"
	"github.com/maulanashalihin/laju-go/app/services"
)

// PengingatHandler serves the class-reminder tab of Sapa Mahasantri (JSON).
type PengingatHandler struct {
	pengingat *services.PengingatService
}

func NewPengingatHandler(p *services.PengingatService) *PengingatHandler {
	return &PengingatHandler{pengingat: p}
}

func (h *PengingatHandler) err(c *fiber.Ctx, err error) error {
	switch {
	case errors.Is(err, services.ErrSapaTidakAda):
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": err.Error()})
	case errors.Is(err, services.ErrSapaInput):
		return c.Status(fiber.StatusUnprocessableEntity).JSON(fiber.Map{"error": err.Error()})
	default:
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "Terjadi kesalahan; coba lagi"})
	}
}

func (h *PengingatHandler) Data(c *fiber.Ctx) error {
	d, err := h.pengingat.Halaman(c.UserContext())
	if err != nil {
		return h.err(c, err)
	}
	return c.JSON(d)
}

// Riwayat returns one day's reminders grouped per meeting (?tanggal=YYYY-MM-DD).
func (h *PengingatHandler) Riwayat(c *fiber.Ctx) error {
	d, err := h.pengingat.Riwayat(c.UserContext(), c.Query("tanggal"))
	if err != nil {
		return h.err(c, err)
	}
	return c.JSON(d)
}

func (h *PengingatHandler) SimpanPengaturan(c *fiber.Ctx) error {
	var in models.PengingatPengaturan
	if err := c.BodyParser(&in); err != nil {
		return h.err(c, errors.Join(services.ErrSapaInput, errors.New("pengaturan tidak valid")))
	}
	if err := h.pengingat.SimpanPengaturan(c.UserContext(), userID(c), in); err != nil {
		return h.err(c, err)
	}
	return h.Data(c)
}

func (h *PengingatHandler) BuatTemplate(c *fiber.Ctx) error {
	var in models.PengingatTemplateInput
	if err := c.BodyParser(&in); err != nil {
		return h.err(c, errors.Join(services.ErrSapaInput, errors.New("template tidak valid")))
	}
	if err := h.pengingat.BuatTemplate(c.UserContext(), in); err != nil {
		return h.err(c, err)
	}
	return h.Data(c)
}

func (h *PengingatHandler) UbahTemplate(c *fiber.Ctx) error {
	id, err := sapaID(c, "id")
	if err != nil {
		return h.err(c, err)
	}
	var in models.PengingatTemplateInput
	if err := c.BodyParser(&in); err != nil {
		return h.err(c, errors.Join(services.ErrSapaInput, errors.New("template tidak valid")))
	}
	if err := h.pengingat.UbahTemplate(c.UserContext(), id, in); err != nil {
		return h.err(c, err)
	}
	return h.Data(c)
}
