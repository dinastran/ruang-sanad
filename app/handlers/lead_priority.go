package handlers

import (
	"errors"

	"github.com/gofiber/fiber/v2"
	"github.com/maulanashalihin/laju-go/app/models"
	"github.com/maulanashalihin/laju-go/app/services"
	"github.com/maulanashalihin/laju-go/app/session"
)

// LeadPriorityHandler serves the actions on the Prioritas Lead queue: take a
// lead out (optionally as spam), undo it, and close a CS AI handoff.
type LeadPriorityHandler struct {
	leads          *services.LeadService
	store          *session.Store
	inertiaService *services.InertiaService
}

func NewLeadPriorityHandler(leads *services.LeadService, store *session.Store, inertiaService *services.InertiaService) *LeadPriorityHandler {
	return &LeadPriorityHandler{leads: leads, store: store, inertiaService: inertiaService}
}

// back returns to the page the action came from (the queue or the lead page).
func (h *LeadPriorityHandler) back(c *fiber.Ctx, err error, success string) error {
	if err != nil {
		h.store.Flash(c, "error", err.Error())
	} else {
		h.store.Flash(c, "success", success)
	}
	return h.inertiaService.Back(c, "/app/leads/prioritas")
}

func (h *LeadPriorityHandler) Dismiss(c *fiber.Ctx) error {
	id, ok := leadIDParam(c)
	var req models.LeadPriorityDismissRequest
	if !ok || c.BodyParser(&req) != nil {
		return h.back(c, errors.New("data tidak valid"), "")
	}
	msg := "Lead dikeluarkan dari prioritas"
	if req.Spam {
		msg = "Lead dikeluarkan dari prioritas dan ditandai spam"
	}
	return h.back(c, h.leads.DismissPriority(c.UserContext(), id, c.Locals("user_id").(int64), req), msg)
}

func (h *LeadPriorityHandler) Restore(c *fiber.Ctx) error {
	id, ok := leadIDParam(c)
	if !ok {
		return h.back(c, errors.New("data tidak valid"), "")
	}
	return h.back(c, h.leads.RestorePriority(c.UserContext(), id, c.Locals("user_id").(int64)), "Lead dikembalikan ke prioritas")
}

func (h *LeadPriorityHandler) ResolveHandoff(c *fiber.Ctx) error {
	id, ok := leadIDParam(c)
	if !ok {
		return h.back(c, errors.New("data tidak valid"), "")
	}
	return h.back(c, h.leads.ResolveHandoff(c.UserContext(), id, c.Locals("user_id").(int64)), "Handoff ditandai selesai")
}

func canEditPriority(role string) bool {
	for _, r := range services.PriorityEditorRoles {
		if r == role {
			return true
		}
	}
	return false
}
