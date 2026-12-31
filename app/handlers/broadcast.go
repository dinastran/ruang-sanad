package handlers

import (
	"errors"
	"fmt"
	"io"
	"log/slog"
	"strconv"
	"strings"

	"github.com/gofiber/fiber/v2"
	"github.com/maulanashalihin/laju-go/app/models"
	"github.com/maulanashalihin/laju-go/app/queries"
	"github.com/maulanashalihin/laju-go/app/services"
	"github.com/maulanashalihin/laju-go/app/session"
)

const broadcastPath = "/app/broadcast"

// BroadcastHandler serves /app/broadcast: WhatsApp broadcasts to leads,
// santri, and program participants through a chosen GOWA device.
type BroadcastHandler struct {
	bc             *services.BroadcastService
	store          *session.Store
	inertiaService *services.InertiaService
}

func NewBroadcastHandler(bc *services.BroadcastService, store *session.Store, inertiaService *services.InertiaService) *BroadcastHandler {
	return &BroadcastHandler{bc: bc, store: store, inertiaService: inertiaService}
}

// pesanError shows input and state errors as they are; anything else is
// logged and shown generically so internals do not reach the page.
func pesanError(err error) string {
	var apiErr *services.GowaAPIError
	switch {
	case errors.Is(err, services.ErrBroadcastInvalid), errors.Is(err, services.ErrBroadcastStatus),
		errors.Is(err, services.ErrBroadcastNoDevice), errors.Is(err, services.ErrBroadcastKosong),
		errors.Is(err, queries.ErrBroadcastNotFound), errors.Is(err, queries.ErrBroadcastKontakNotFound):
		return err.Error()
	case errors.As(err, &apiErr):
		if apiErr.Code != "" {
			return fmt.Sprintf("GOWA menolak (HTTP %d, %s)", apiErr.Status, apiErr.Code)
		}
		return fmt.Sprintf("GOWA menolak (HTTP %d)", apiErr.Status)
	}
	slog.Error("broadcast", "error", err)
	return "Terjadi kesalahan, coba lagi"
}

func (h *BroadcastHandler) done(c *fiber.Ctx, err error, ok, path string) error {
	if err != nil {
		h.store.Flash(c, "error", pesanError(err))
		return h.inertiaService.Back(c, path)
	}
	h.store.Flash(c, "success", ok)
	return h.inertiaService.Redirect(c, path)
}

func broadcastID(c *fiber.Ctx) (int64, string, error) {
	id, err := strconv.ParseInt(c.Params("id"), 10, 64)
	if err != nil || id <= 0 {
		return 0, broadcastPath, queries.ErrBroadcastNotFound
	}
	return id, fmt.Sprintf("%s/%d", broadcastPath, id), nil
}

func (h *BroadcastHandler) Index(c *fiber.Ctx) error {
	sess, _ := h.store.Get(c)
	ctx := c.UserContext()
	list, err := h.bc.Daftar(ctx)
	if err != nil {
		return err
	}
	perangkat, err := h.bc.Perangkat(ctx)
	if err != nil {
		return err
	}
	set, err := h.bc.Pengaturan(ctx)
	if err != nil {
		return err
	}
	return h.inertiaService.Render(c, "app/Broadcast", fiber.Map{
		"user": sessionUser(sess), "broadcasts": list, "perangkat": perangkat, "pengaturan": set,
	})
}

func (h *BroadcastHandler) formProps(c *fiber.Ctx) (fiber.Map, error) {
	sess, _ := h.store.Get(c)
	ctx := c.UserContext()
	ref, err := h.bc.Referensi(ctx)
	if err != nil {
		return nil, err
	}
	perangkat, err := h.bc.Perangkat(ctx)
	if err != nil {
		return nil, err
	}
	set, err := h.bc.Pengaturan(ctx)
	if err != nil {
		return nil, err
	}
	kontak, err := h.bc.DaftarKontak(ctx)
	if err != nil {
		return nil, err
	}
	return fiber.Map{"user": sessionUser(sess), "referensi": ref, "perangkat": perangkat, "pengaturan": set, "daftarKontak": kontak, "templatIjazah": h.bc.TemplatIjazah()}, nil
}

func (h *BroadcastHandler) Baru(c *fiber.Ctx) error {
	props, err := h.formProps(c)
	if err != nil {
		return err
	}
	props["broadcast"] = nil
	return h.inertiaService.Render(c, "app/BroadcastDetail", props)
}

func (h *BroadcastHandler) Show(c *fiber.Ctx) error {
	id, _, err := broadcastID(c)
	if err != nil {
		return c.Redirect(broadcastPath)
	}
	d, err := h.bc.Detail(c.UserContext(), id)
	if errors.Is(err, queries.ErrBroadcastNotFound) {
		h.store.Flash(c, "error", err.Error())
		return c.Redirect(broadcastPath)
	}
	if err != nil {
		return err
	}
	props, err := h.formProps(c)
	if err != nil {
		return err
	}
	status := c.Query("status", "")
	halaman, _ := strconv.ParseInt(c.Query("halaman", "1"), 10, 64)
	cari := c.Query("cari", "")
	penerima, total, err := h.bc.Penerima(c.UserContext(), id, status, cari, halaman)
	if err != nil {
		return err
	}
	impor, err := h.bc.ImporDraf(c.UserContext(), id)
	if err != nil {
		return err
	}
	props["impor"] = impor
	props["broadcast"] = d
	props["penerima"] = penerima
	props["penerimaTotal"] = total
	props["filterStatus"] = status
	props["cari"] = cari
	props["halaman"] = halaman
	return h.inertiaService.Render(c, "app/BroadcastDetail", props)
}

func (h *BroadcastHandler) Buat(c *fiber.Ctx) error {
	var in models.BroadcastInput
	if err := c.BodyParser(&in); err != nil {
		return h.done(c, fmt.Errorf("%w: data tidak terbaca", services.ErrBroadcastInvalid), "", broadcastPath+"/baru")
	}
	id, err := h.bc.Buat(c.UserContext(), in, userID(c))
	if err != nil {
		return h.done(c, err, "", broadcastPath+"/baru")
	}
	return h.done(c, nil, "Draf broadcast disimpan. Lampirkan media bila perlu, cek penerima, lalu jadwalkan.", fmt.Sprintf("%s/%d", broadcastPath, id))
}

func (h *BroadcastHandler) Ubah(c *fiber.Ctx) error {
	id, path, err := broadcastID(c)
	if err != nil {
		return h.done(c, err, "", path)
	}
	var in models.BroadcastInput
	if err := c.BodyParser(&in); err != nil {
		return h.done(c, fmt.Errorf("%w: data tidak terbaca", services.ErrBroadcastInvalid), "", path)
	}
	return h.done(c, h.bc.Ubah(c.UserContext(), id, in), "Draf disimpan", path)
}

func (h *BroadcastHandler) Hapus(c *fiber.Ctx) error {
	id, path, err := broadcastID(c)
	if err != nil {
		return h.done(c, err, "", path)
	}
	if err := h.bc.HapusDraf(c.UserContext(), id); err != nil {
		return h.done(c, err, "", path)
	}
	return h.done(c, nil, "Draf dihapus", broadcastPath)
}

// Pratinjau returns the recipients for the filter (JSON). tempel holds pasted
// numbers to remove; they come back in "dihapus" and are saved with the draft.
func (h *BroadcastHandler) Pratinjau(c *fiber.Ctx) error {
	var in struct {
		Filter         models.BroadcastFilter `json:"filter"`
		KecualikanHari int64                  `json:"kecualikan_hari"`
		Tempel         string                 `json:"tempel"`
	}
	if err := c.BodyParser(&in); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "data tidak terbaca"})
	}
	nomor, gagal := services.BacaNomorTeks(in.Tempel)
	in.Filter.Kecuali = append(in.Filter.Kecuali, nomor...)
	res, err := h.bc.Pratinjau(c.UserContext(), in.Filter, in.KecualikanHari)
	if err != nil {
		return c.Status(fiber.StatusUnprocessableEntity).JSON(fiber.Map{"error": pesanError(err)})
	}
	return c.JSON(struct {
		models.BroadcastPratinjau
		TakTerbaca []string `json:"tak_terbaca"`
	}{res, gagal})
}

// HapusPenerima removes queued recipients from a scheduled broadcast: one row
// (nomor) or pasted numbers (tempel).
func (h *BroadcastHandler) HapusPenerima(c *fiber.Ctx) error {
	id, path, err := broadcastID(c)
	if err != nil {
		return h.done(c, err, "", path)
	}
	var in struct {
		Nomor  string `json:"nomor"`
		Tempel string `json:"tempel"`
	}
	if err := c.BodyParser(&in); err != nil {
		return h.done(c, fmt.Errorf("%w: data tidak terbaca", services.ErrBroadcastInvalid), "", path)
	}
	nomor, gagal := services.BacaNomorTeks(in.Tempel)
	if in.Nomor != "" {
		nomor = append(nomor, in.Nomor)
	}
	if len(nomor) == 0 {
		return h.done(c, fmt.Errorf("%w: tidak ada nomor yang terbaca", services.ErrBroadcastInvalid), "", path)
	}
	n, err := h.bc.HapusPenerima(c.UserContext(), id, nomor, userID(c))
	if err != nil {
		return h.done(c, err, "", path)
	}
	jenis := "success"
	if n == 0 {
		jenis = "error"
	}
	h.store.Flash(c, jenis, pesanHapusPenerima(n, len(nomor), gagal))
	// Back, not path: keeps the search and status filter of the list open.
	return h.inertiaService.Back(c, path)
}

func pesanHapusPenerima(dihapus int64, diminta int, gagal []string) string {
	pesan := fmt.Sprintf("%d penerima dihapus dari antrean", dihapus)
	if dihapus == 0 {
		pesan = "Tidak ada yang dihapus: nomor ini tidak sedang antre (sudah diproses atau bukan penerima)"
	} else if sisa := int64(diminta) - dihapus; sisa > 0 {
		pesan += fmt.Sprintf("; %d nomor lain tidak sedang antre (sudah diproses atau bukan penerima)", sisa)
	}
	if len(gagal) > 0 {
		pesan += "; tidak terbaca: " + strings.Join(gagal[:min(len(gagal), 5)], ", ")
		if len(gagal) > 5 {
			pesan += fmt.Sprintf(" dan %d lainnya", len(gagal)-5)
		}
	}
	return pesan
}

func (h *BroadcastHandler) UnggahMedia(c *fiber.Ctx) error {
	id, path, err := broadcastID(c)
	if err != nil {
		return h.done(c, err, "", path)
	}
	fh, err := c.FormFile("file")
	if err != nil {
		return h.done(c, fmt.Errorf("%w: pilih file dulu", services.ErrBroadcastInvalid), "", path)
	}
	f, err := fh.Open()
	if err != nil {
		return h.done(c, err, "", path)
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, 16<<20+1))
	if err != nil {
		return h.done(c, err, "", path)
	}
	return h.done(c, h.bc.SimpanMedia(c.UserContext(), id, fh.Filename, data), "Lampiran disimpan", path)
}

func (h *BroadcastHandler) HapusMedia(c *fiber.Ctx) error {
	id, path, err := broadcastID(c)
	if err != nil {
		return h.done(c, err, "", path)
	}
	return h.done(c, h.bc.HapusMedia(c.UserContext(), id), "Lampiran dihapus", path)
}

// Media serves the attachment for preview, to signed-in CS only.
func (h *BroadcastHandler) Media(c *fiber.Ctx) error {
	id, _, err := broadcastID(c)
	if err != nil {
		return fiber.ErrNotFound
	}
	file, mime, nama, err := h.bc.MediaFile(c.UserContext(), id)
	if err != nil {
		return fiber.ErrNotFound
	}
	c.Set("X-Content-Type-Options", "nosniff")
	c.Set("Cache-Control", "private, no-store")
	c.Set("Content-Security-Policy", "default-src 'none'; img-src 'self'; media-src 'self'; style-src 'unsafe-inline'")
	if err := c.SendFile(file); err != nil {
		return fiber.ErrNotFound
	}
	c.Set(fiber.HeaderContentType, mime)
	disp := "attachment"
	if mime == "image/jpeg" || mime == "image/png" || mime == "image/webp" || mime == "video/mp4" {
		disp = "inline"
	}
	c.Set(fiber.HeaderContentDisposition, fmt.Sprintf("%s; filename=%q", disp, nama))
	return nil
}

func (h *BroadcastHandler) KirimTes(c *fiber.Ctx) error {
	id, path, err := broadcastID(c)
	if err != nil {
		return h.done(c, err, "", path)
	}
	var in struct {
		Nomor string `json:"nomor"`
		Nama  string `json:"nama"`
	}
	if err := c.BodyParser(&in); err != nil {
		return h.done(c, fmt.Errorf("%w: data tidak terbaca", services.ErrBroadcastInvalid), "", path)
	}
	state, err := h.bc.KirimTes(c.UserContext(), id, in.Nomor, in.Nama, userID(c))
	if err != nil {
		return h.done(c, err, "", path)
	}
	msg := "Pesan tes terkirim ke " + in.Nomor
	if state != "SENT" {
		msg = "Pesan tes diterima GOWA, tetapi belum pasti terkirim. Cek WhatsApp nomor tes."
	}
	return h.done(c, nil, msg, path)
}

// konfirmasiImpor: the person ticked that unknown imported contacts may be messaged.
func konfirmasiImpor(c *fiber.Ctx) bool {
	var in struct {
		Konfirmasi bool `json:"konfirmasi_impor"`
	}
	return c.BodyParser(&in) == nil && in.Konfirmasi
}

func (h *BroadcastHandler) Jadwalkan(c *fiber.Ctx) error {
	id, path, err := broadcastID(c)
	if err != nil {
		return h.done(c, err, "", path)
	}
	n, err := h.bc.Jadwalkan(c.UserContext(), id, userID(c), konfirmasiImpor(c))
	return h.done(c, err, fmt.Sprintf("Broadcast dijadwalkan untuk %d penerima", n), path)
}

// Setujui approves a broadcast (or follow-up sequence) that the AI submitted
// and schedules it; the AI itself can never do this.
func (h *BroadcastHandler) Setujui(c *fiber.Ctx) error {
	id, path, err := broadcastID(c)
	if err != nil {
		return h.done(c, err, "", path)
	}
	n, err := h.bc.Setujui(c.UserContext(), id, userID(c), konfirmasiImpor(c))
	return h.done(c, err, fmt.Sprintf("Disetujui dan dijadwalkan untuk %d penerima", n), path)
}

// Tolak rejects an AI submission with an optional reason; the draft stays so
// the AI (or a person) can fix and resubmit it.
func (h *BroadcastHandler) Tolak(c *fiber.Ctx) error {
	id, path, err := broadcastID(c)
	if err != nil {
		return h.done(c, err, "", path)
	}
	var in struct {
		Alasan string `json:"alasan"`
	}
	if err := c.BodyParser(&in); err != nil {
		return h.done(c, fmt.Errorf("%w: data tidak terbaca", services.ErrBroadcastInvalid), "", path)
	}
	return h.done(c, h.bc.Tolak(c.UserContext(), id, in.Alasan, userID(c)), "Pengajuan ditolak; draf tidak dikirim", path)
}

func (h *BroadcastHandler) Jeda(c *fiber.Ctx) error {
	id, path, err := broadcastID(c)
	if err != nil {
		return h.done(c, err, "", path)
	}
	return h.done(c, h.bc.Jeda(c.UserContext(), id), "Broadcast dijeda", path)
}

func (h *BroadcastHandler) Lanjutkan(c *fiber.Ctx) error {
	id, path, err := broadcastID(c)
	if err != nil {
		return h.done(c, err, "", path)
	}
	return h.done(c, h.bc.Lanjutkan(c.UserContext(), id), "Broadcast dilanjutkan", path)
}

func (h *BroadcastHandler) Batalkan(c *fiber.Ctx) error {
	id, path, err := broadcastID(c)
	if err != nil {
		return h.done(c, err, "", path)
	}
	return h.done(c, h.bc.Batalkan(c.UserContext(), id), "Broadcast dibatalkan; pesan yang belum terkirim tidak akan dikirim", path)
}

func (h *BroadcastHandler) KirimUlang(c *fiber.Ctx) error {
	id, path, err := broadcastID(c)
	if err != nil {
		return h.done(c, err, "", path)
	}
	n, err := h.bc.KirimUlangGagal(c.UserContext(), id)
	if err == nil && n == 0 {
		return h.done(c, nil, "Tidak ada pesan gagal untuk dikirim ulang", path)
	}
	return h.done(c, err, fmt.Sprintf("%d pesan gagal masuk antrean lagi", n), path)
}

// --- Pengaturan & opt-out --------------------------------------------------------

const broadcastPengaturanPath = broadcastPath + "/pengaturan"

func (h *BroadcastHandler) HalamanPengaturan(c *fiber.Ctx) error {
	sess, _ := h.store.Get(c)
	ctx := c.UserContext()
	set, err := h.bc.Pengaturan(ctx)
	if err != nil {
		return err
	}
	optout, total, err := h.bc.DaftarOptout(ctx)
	if err != nil {
		return err
	}
	perangkat, err := h.bc.Perangkat(ctx)
	if err != nil {
		return err
	}
	return h.inertiaService.Render(c, "app/BroadcastPengaturan", fiber.Map{
		"user": sessionUser(sess), "pengaturan": set, "optout": optout, "optoutTotal": total, "perangkat": perangkat,
	})
}

func (h *BroadcastHandler) SimpanPengaturan(c *fiber.Ctx) error {
	var in models.BroadcastPengaturan
	if err := c.BodyParser(&in); err != nil {
		return h.done(c, fmt.Errorf("%w: data tidak terbaca", services.ErrBroadcastInvalid), "", broadcastPengaturanPath)
	}
	return h.done(c, h.bc.SimpanPengaturan(c.UserContext(), in, userID(c)), "Pengaturan broadcast disimpan", broadcastPengaturanPath)
}

func (h *BroadcastHandler) TambahOptout(c *fiber.Ctx) error {
	var in struct {
		Nomor  string `json:"nomor"`
		Alasan string `json:"alasan"`
	}
	if err := c.BodyParser(&in); err != nil {
		return h.done(c, fmt.Errorf("%w: data tidak terbaca", services.ErrBroadcastInvalid), "", broadcastPengaturanPath)
	}
	return h.done(c, h.bc.TambahOptout(c.UserContext(), in.Nomor, in.Alasan, userID(c)), "Nomor tidak akan menerima broadcast lagi", broadcastPengaturanPath)
}

func (h *BroadcastHandler) HapusOptout(c *fiber.Ctx) error {
	var in struct {
		Nomor string `json:"nomor"`
	}
	if err := c.BodyParser(&in); err != nil {
		return h.done(c, fmt.Errorf("%w: data tidak terbaca", services.ErrBroadcastInvalid), "", broadcastPengaturanPath)
	}
	return h.done(c, h.bc.HapusOptout(c.UserContext(), in.Nomor), "Nomor bisa menerima broadcast lagi", broadcastPengaturanPath)
}

// --- Webhook ------------------------------------------------------------------------

// BroadcastWebhookHandler receives GOWA message events of broadcast devices
// (HMAC-signed, no session or CSRF).
type BroadcastWebhookHandler struct {
	bc     *services.BroadcastService
	secret string
}

func NewBroadcastWebhookHandler(bc *services.BroadcastService, secret string) *BroadcastWebhookHandler {
	return &BroadcastWebhookHandler{bc: bc, secret: secret}
}

func (h *BroadcastWebhookHandler) Receive(c *fiber.Ctx) error {
	body := c.Body()
	if h.secret == "" || !services.VerifyGowaSignature(body, c.Get("X-Hub-Signature-256"), h.secret) {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "tanda tangan webhook tidak valid"})
	}
	note, err := h.bc.TerimaWebhook(c.UserContext(), body)
	if err != nil {
		slog.Error("webhook broadcast", "error", err)
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "gagal mencatat balasan"})
	}
	return c.JSON(fiber.Map{"ok": true, "catatan": note})
}
