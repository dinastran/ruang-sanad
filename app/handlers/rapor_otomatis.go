package handlers

import (
	"errors"

	"github.com/gofiber/fiber/v2"
	"github.com/maulanashalihin/laju-go/app/models"
	"github.com/maulanashalihin/laju-go/app/services"
)

// RaporHandler serves the monthly-report tab of Sapa Mahasantri (JSON).
type RaporHandler struct {
	rapor *services.RaporService
	p     *PengingatHandler // shared error mapping
}

func NewRaporHandler(r *services.RaporService) *RaporHandler {
	return &RaporHandler{rapor: r, p: &PengingatHandler{}}
}

func (h *RaporHandler) Data(c *fiber.Ctx) error {
	d, err := h.rapor.Halaman(c.UserContext())
	if err != nil {
		return h.p.err(c, err)
	}
	return c.JSON(d)
}

// Riwayat returns one period's reports grouped per class (?periode=YYYY-MM).
func (h *RaporHandler) Riwayat(c *fiber.Ctx) error {
	d, err := h.rapor.Riwayat(c.UserContext(), c.Query("periode"))
	if err != nil {
		return h.p.err(c, err)
	}
	return c.JSON(d)
}

func (h *RaporHandler) SimpanPengaturan(c *fiber.Ctx) error {
	var in models.RaporPengaturan
	if err := c.BodyParser(&in); err != nil {
		return h.p.err(c, errors.Join(services.ErrSapaInput, errors.New("pengaturan tidak valid")))
	}
	if err := h.rapor.SimpanPengaturan(c.UserContext(), userID(c), in); err != nil {
		return h.p.err(c, err)
	}
	return h.Data(c)
}

func (h *RaporHandler) BuatTemplate(c *fiber.Ctx) error {
	var in models.PengingatTemplateInput
	if err := c.BodyParser(&in); err != nil {
		return h.p.err(c, errors.Join(services.ErrSapaInput, errors.New("template tidak valid")))
	}
	if err := h.rapor.BuatTemplate(c.UserContext(), in); err != nil {
		return h.p.err(c, err)
	}
	return h.Data(c)
}

func (h *RaporHandler) UbahTemplate(c *fiber.Ctx) error {
	id, err := sapaID(c, "id")
	if err != nil {
		return h.p.err(c, err)
	}
	var in models.PengingatTemplateInput
	if err := c.BodyParser(&in); err != nil {
		return h.p.err(c, errors.Join(services.ErrSapaInput, errors.New("template tidak valid")))
	}
	if err := h.rapor.UbahTemplate(c.UserContext(), id, in); err != nil {
		return h.p.err(c, err)
	}
	return h.Data(c)
}
