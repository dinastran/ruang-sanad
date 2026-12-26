package handlers

import (
	"log/slog"

	"github.com/gofiber/fiber/v2"
	"github.com/maulanashalihin/laju-go/app/services"
	"github.com/maulanashalihin/laju-go/app/session"
)

// KelasPerGuruHandler serves the "Per Guru" tab of the Kelas menu.
type KelasPerGuruHandler struct {
	kelasService   *services.KelasService
	store          *session.Store
	inertiaService *services.InertiaService
}

func NewKelasPerGuruHandler(kelasService *services.KelasService, store *session.Store, inertiaService *services.InertiaService) *KelasPerGuruHandler {
	return &KelasPerGuruHandler{kelasService: kelasService, store: store, inertiaService: inertiaService}
}

func (h *KelasPerGuruHandler) Index(c *fiber.Ctx) error {
	sess, _ := h.store.Get(c)
	props := fiber.Map{
		"user": sessionUser(sess),
		"filters": fiber.Map{
			"q":    c.Query("q", ""),
			"guru": c.Query("guru", ""),
			"urut": c.Query("urut", ""),
		},
	}
	data, err := h.kelasService.PerGuru(c.UserContext())
	if err != nil {
		slog.Error("kelas per guru failed", "error", err)
		props["error"] = "Daftar guru gagal dimuat. Muat ulang halaman ini."
	} else {
		props["data"] = data
	}
	return h.inertiaService.Render(c, "app/KelasPerGuru", props)
}
