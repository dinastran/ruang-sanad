package services

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/maulanashalihin/laju-go/app/models"
	"github.com/maulanashalihin/laju-go/app/queries"
)

// Shared send engine for the Admin Kelas WhatsApp number (wa_outbox rows on
// channel gowa_admin_kelas). Every automatic message from that number goes
// through here, so pacing, quota, the emergency switch and idempotency apply
// to all of them together. The CS bridge channel is never touched.

const ChannelAdminKelas = "gowa_admin_kelas"

const (
	akMaksPercobaan = 5
	akJedaUlang     = 2 * time.Minute
	akBatasMacet    = 10 * time.Minute
	akCacheDevice   = 60 * time.Second
	// akBelumPasti marks a requeue after an attempt that may have reached
	// WhatsApp. Such a row is replayed with the same key and body, and never
	// becomes expired: past its deadline it becomes uncertain.
	akBelumPasti       = "belum pasti: "
	akPrioritasPenting = 20
)

type AKEnqueue struct {
	Purpose, ToPhone, Body, RefType, IdempotencyKey string
	RefID, SantriID, DibuatOleh                     int64
	Prioritas                                       int64
	NotBefore                                       time.Time
	KirimPalingLambat                               *time.Time
	Uji                                             bool
}

// AKCek is a handler's verdict just before sending. Body, when set, replaces
// the stored text (data may have changed since the row was queued).
type AKCek struct {
	Kirim  bool
	Alasan string
	Body   string
}

type AKHandler struct {
	Cek   func(ctx context.Context, row queries.WaOutbox) (AKCek, error)
	Sent  func(ctx context.Context, q *queries.Querier, row queries.WaOutbox, messageID string) error
	Batal func(ctx context.Context, row queries.WaOutbox, status, alasan string) error // cancelled|failed|expired|uncertain
}

type AKTickResult struct {
	Sent    int
	Expired int
	Note    string
}

type AdminKelasOutboxService struct {
	q        *queries.Querier
	gw       GowaGateway
	now      func() time.Time
	log      *slog.Logger
	mu       sync.Mutex
	handlers map[string]AKHandler

	devMu       sync.Mutex // guards the device cache below; held across DeviceReady
	deviceCekAt time.Time
	deviceOK    bool
	deviceNote  string
	keyDitolak  bool // F-14: GOWA answered 401 to the last check or send
}

// akKeyPeringatanHari: Todo warns this many days before the key expires (F-14).
const akKeyPeringatanHari = 14

func gowaKeyDitolak(err error) bool {
	var apiErr *GowaAPIError
	return errors.As(err, &apiErr) && apiErr.Status == http.StatusUnauthorized
}

func NewAdminKelasOutboxService(q *queries.Querier, gw GowaGateway) *AdminKelasOutboxService {
	s := &AdminKelasOutboxService{q: q, now: time.Now, log: slog.Default(), handlers: map[string]AKHandler{}}
	// A nil *GowaAPIClient in the interface would not compare equal to nil.
	if c, isClient := gw.(*GowaAPIClient); gw != nil && (!isClient || c != nil) {
		s.gw = gw
	}
	return s
}

// Gateway reports whether a GOWA client is configured.
func (s *AdminKelasOutboxService) Gateway() GowaGateway { return s.gw }

func (s *AdminKelasOutboxService) Daftar(purpose string, h AKHandler) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.handlers[purpose] = h
}

func (s *AdminKelasOutboxService) handler(purpose string) (AKHandler, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	h, ok := s.handlers[purpose]
	return h, ok
}

// t is the engine clock in UTC so every stored and compared time on this
// channel has the same text form in SQLite.
func (s *AdminKelasOutboxService) t() time.Time { return s.now().UTC() }

func akNullInt(v int64) sql.NullInt64 { return sql.NullInt64{Int64: v, Valid: v != 0} }

// Enqueue inserts a row, or returns the existing one for the same key.
// q may be a transaction; nil uses the service's querier.
func (s *AdminKelasOutboxService) Enqueue(ctx context.Context, q *queries.Querier, in AKEnqueue) (int64, bool, error) {
	if q == nil {
		q = s.q
	}
	key := strings.TrimSpace(in.IdempotencyKey)
	if key == "" || in.Purpose == "" {
		return 0, false, errors.New("purpose dan idempotency key wajib")
	}
	phone := NormalizeLeadPhone(in.ToPhone)
	if phone == "" {
		return 0, false, errors.New("nomor tujuan kosong")
	}
	var batas sql.NullTime
	if in.KirimPalingLambat != nil {
		batas = sql.NullTime{Time: in.KirimPalingLambat.UTC(), Valid: true}
	}
	notBefore := in.NotBefore
	if notBefore.IsZero() {
		notBefore = s.now()
	}
	id, err := q.EnqueueAdminKelasOutbox(ctx, queries.EnqueueAdminKelasOutboxParams{
		Purpose: in.Purpose, ToChatID: phone, Body: in.Body, ReferenceType: in.RefType,
		ReferenceID: akNullInt(in.RefID), NotBefore: notBefore.UTC(), Prioritas: in.Prioritas,
		KirimPalingLambat: batas, IdempotencyKey: key, SantriID: akNullInt(in.SantriID),
		DibuatOleh: akNullInt(in.DibuatOleh), Now: s.t(),
	})
	if errors.Is(err, sql.ErrNoRows) {
		n, err := q.ReviveCancelledAdminKelas(ctx, queries.ReviveCancelledAdminKelasParams{
			ToChatID: phone, Body: in.Body, NotBefore: notBefore.UTC(), Prioritas: in.Prioritas,
			KirimPalingLambat: batas, Now: s.t(), IdempotencyKey: key,
		})
		if err != nil {
			return 0, false, err
		}
		row, err := q.GetWaOutboxByIdem(ctx, key)
		if err != nil {
			return 0, false, err
		}
		return row.ID, n > 0, nil
	}
	if err != nil {
		return 0, false, err
	}
	return id, true, nil
}

func (s *AdminKelasOutboxService) device(ctx context.Context) (string, error) {
	settings, err := s.q.GetCRMSettings(ctx)
	if err != nil {
		return "", err
	}
	devices := map[string]string{}
	_ = json.Unmarshal([]byte(settings.GowaDevices), &devices)
	return strings.TrimSpace(devices[sapaDeviceRole]), nil
}

// siap checks the emergency switch, the gateway and the device. It returns a
// note explaining why nothing can be sent, or "" when sending is possible.
func (s *AdminKelasOutboxService) siap(ctx context.Context, set queries.SapaPengaturan) (string, string, error) {
	if set.KirimAktif == 0 {
		return "", "saklar darurat aktif: semua kiriman nomor Admin Kelas berhenti", nil
	}
	if s.gw == nil {
		return "", "GOWA API key Admin Kelas belum diatur", nil
	}
	dev, err := s.device(ctx)
	if err != nil {
		return "", "", err
	}
	if dev == "" {
		return "", "device GOWA Admin Kelas belum diatur", nil
	}
	now := s.t()
	s.devMu.Lock()
	defer s.devMu.Unlock()
	if s.deviceCekAt.IsZero() || now.Sub(s.deviceCekAt) >= akCacheDevice {
		ok, err := s.gw.DeviceReady(ctx, dev)
		s.deviceCekAt, s.deviceOK, s.deviceNote = now, ok && err == nil, ""
		s.keyDitolak = gowaKeyDitolak(err)
		if err != nil {
			s.deviceNote = err.Error()
		}
	}
	if !s.deviceOK && s.keyDitolak {
		return dev, "API key GOWA Admin Kelas ditolak (401); antrean ditahan sampai key diganti", nil
	}
	if !s.deviceOK {
		note := "nomor Admin Kelas terputus dari GOWA; antrean ditahan"
		if s.deviceNote != "" {
			note += " (" + s.deviceNote + ")"
		}
		return dev, note, nil
	}
	return dev, "", nil
}

func (s *AdminKelasOutboxService) batal(ctx context.Context, row queries.WaOutbox, status, alasan string) {
	if h, ok := s.handler(row.Purpose); ok && h.Batal != nil {
		if err := h.Batal(ctx, row, status, alasan); err != nil {
			s.log.Warn("outbox admin kelas: hook batal gagal", "id", row.ID, "err", err)
		}
	}
}

func (s *AdminKelasOutboxService) setStatus(ctx context.Context, row queries.WaOutbox, status, alasan string) error {
	if err := s.q.SetWaOutboxStatus(ctx, queries.SetWaOutboxStatusParams{Status: status, LastError: alasan, Now: s.t(), ID: row.ID}); err != nil {
		return err
	}
	row.Status, row.LastError = status, alasan
	s.batal(ctx, row, status, alasan)
	return nil
}

// Tick runs housekeeping and sends at most one message.
func (s *AdminKelasOutboxService) Tick(ctx context.Context) (AKTickResult, error) {
	var res AKTickResult
	now := s.t()

	// A row left in 'sending' (process died mid-send) is retried with the same
	// key: GOWA answers a delivered key from its record without resending.
	macet, err := s.q.ListAdminKelasMacet(ctx, now.Add(-akBatasMacet))
	if err != nil {
		return res, err
	}
	for _, row := range macet {
		if err := s.q.RequeueWaOutbox(ctx, queries.RequeueWaOutboxParams{NotBefore: now, LastError: akBelumPasti + "terputus saat mengirim; diulang dengan key sama", Now: now, ID: row.ID}); err != nil {
			return res, err
		}
	}

	lewat, err := s.q.ListAdminKelasLewatBatas(ctx, sql.NullTime{Time: now, Valid: true})
	if err != nil {
		return res, err
	}
	for _, row := range lewat {
		if row.Attempts > 0 && strings.HasPrefix(row.LastError, akBelumPasti) {
			// The last attempt may have been delivered: do not report it as unsent.
			if err := s.setStatus(ctx, row, "uncertain", "lewat batas waktu setelah percobaan yang belum pasti; "+strings.TrimPrefix(row.LastError, akBelumPasti)); err != nil {
				return res, err
			}
			continue
		}
		if err := s.setStatus(ctx, row, "expired", "lewat batas waktu kirim"); err != nil {
			return res, err
		}
		res.Expired++
	}

	// F-07(a): an uncertain reminder past its deadline is no longer useful
	// and needs no decision from Admin.
	kedaluwarsa, err := s.q.ExpireUncertainPengingatLewat(ctx, now)
	if err != nil {
		return res, err
	}
	res.Expired += len(kedaluwarsa)

	set, err := s.q.GetSapaPengaturan(ctx)
	if err != nil {
		return res, err
	}
	dev, note, err := s.siap(ctx, set)
	if err != nil {
		return res, err
	}
	if note != "" {
		res.Note = note
		return res, nil
	}

	if last, err := s.q.LastAdminKelasSent(ctx); err == nil && last.SentAt.Valid {
		if now.Before(last.SentAt.Time.Add(sapaJeda(last.ID, set.JedaMinDetik, set.JedaMaxDetik))) {
			res.Note = "menunggu jeda antar pesan"
			return res, nil
		}
	} else if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return res, err
	}

	jamIni, err := s.q.CountAdminKelasSentSince(ctx, sql.NullTime{Time: now.Add(-time.Hour), Valid: true})
	if err != nil {
		return res, err
	}
	if set.KuotaPerJam > 0 && jamIni >= set.KuotaPerJam {
		res.Note = "kuota per jam tercapai"
		return res, nil
	}
	hariIni, err := s.q.CountAdminKelasSentSince(ctx, sql.NullTime{Time: awalHariWIB(s.now()).UTC(), Valid: true})
	if err != nil {
		return res, err
	}
	maks := int64(1 << 30)
	switch {
	case hariIni >= set.KuotaHarianKeras:
		res.Note = "batas keras harian tercapai"
		return res, nil
	case hariIni >= set.KuotaHarianTotal:
		maks = akPrioritasPenting
	}

	row, err := s.q.NextAdminKelasDue(ctx, queries.NextAdminKelasDueParams{Now: now, MaksPrioritas: maks})
	if errors.Is(err, sql.ErrNoRows) {
		if maks == akPrioritasPenting {
			res.Note = "kuota harian tercapai; hanya pesan penting yang dikirim"
		}
		return res, nil
	}
	if err != nil {
		return res, err
	}
	row, ok, err := s.kirim(ctx, row, dev, set, false)
	if err != nil {
		return res, err
	}
	if ok && row.Status == "sent" {
		res.Sent++
	}
	return res, nil
}

// BatalkanAntre cancels a row that is still queued (no hook runs).
func (s *AdminKelasOutboxService) BatalkanAntre(ctx context.Context, id int64, alasan string) error {
	row, err := s.q.GetWaOutbox(ctx, id)
	if err != nil || row.Status != "queued" {
		return err
	}
	return s.q.SetWaOutboxStatus(ctx, queries.SetWaOutboxStatusParams{Status: "cancelled", LastError: alasan, Now: s.t(), ID: id})
}

// KirimSekarang sends one row right away, skipping the gap and the hourly
// quota but not the emergency switch or the device check.
func (s *AdminKelasOutboxService) KirimSekarang(ctx context.Context, id int64) (queries.WaOutbox, error) {
	row, err := s.q.GetWaOutbox(ctx, id)
	if err != nil {
		return row, err
	}
	if row.Status != "queued" {
		return row, nil
	}
	set, err := s.q.GetSapaPengaturan(ctx)
	if err != nil {
		return row, err
	}
	dev, note, err := s.siap(ctx, set)
	if err != nil {
		return row, err
	}
	if note != "" {
		return row, errors.New(note)
	}
	row, _, err = s.kirim(ctx, row, dev, set, true)
	return row, err
}

func akUji(purpose string, set queries.SapaPengaturan) bool {
	if NormalizeLeadPhone(set.NoUji) == "" {
		return false
	}
	switch purpose {
	case "sapa":
		return set.UjiSapa == 1
	case "pengingat_kelas":
		return set.UjiPengingat == 1
	case "rapor":
		return set.UjiRapor == 1
	}
	return false
}

// kirim claims and sends one row. ok is false when another worker claimed it.
// langsung (KirimSekarang): a definite "not sent" from GOWA is returned as the
// error instead of being retried later, so the caller can tell its user.
func (s *AdminKelasOutboxService) kirim(ctx context.Context, row queries.WaOutbox, dev string, set queries.SapaPengaturan, langsung bool) (queries.WaOutbox, bool, error) {
	now := s.t()
	n, err := s.q.ClaimWaOutboxRow(ctx, queries.ClaimWaOutboxRowParams{UpdatedAt: now, ID: row.ID})
	if err != nil || n == 0 {
		return row, false, err
	}
	row.Status, row.Attempts = "sending", row.Attempts+1

	h, ok := s.handler(row.Purpose)
	if !ok {
		return row, true, s.setStatus(ctx, row, "cancelled", "purpose tidak dikenal")
	}
	if h.Cek != nil {
		cek, err := h.Cek(ctx, row)
		if err != nil {
			_ = s.q.RequeueWaOutbox(ctx, queries.RequeueWaOutboxParams{NotBefore: now.Add(akJedaUlang), LastError: "cek gagal: " + err.Error(), Now: now, ID: row.ID})
			return row, true, err
		}
		if !cek.Kirim {
			row.Status = "cancelled"
			return row, true, s.setStatus(ctx, row, "cancelled", cek.Alasan)
		}
		// A replay after an uncertain attempt must send the same body, or GOWA
		// rejects the key as a conflict. Otherwise use the fresh render and
		// store it first, so a later replay has it.
		replay := row.Attempts > 1 && strings.HasPrefix(row.LastError, akBelumPasti)
		if cek.Body != "" && cek.Body != row.Body && !replay {
			row.Body = cek.Body
			if err := s.q.SetWaOutboxBody(ctx, queries.SetWaOutboxBodyParams{Body: row.Body, Now: now, ID: row.ID}); err != nil {
				_ = s.q.RequeueWaOutbox(ctx, queries.RequeueWaOutboxParams{NotBefore: now.Add(akJedaUlang), LastError: "simpan isi gagal: " + err.Error(), Now: now, ID: row.ID})
				return row, true, err
			}
		}
	}

	to, key, uji := row.ToChatID, row.IdempotencyKey, int64(0)
	if akUji(row.Purpose, set) {
		to, key, uji = NormalizeLeadPhone(set.NoUji), key+":uji", 1
	}
	hasil, sendErr := s.gw.Send(ctx, GowaSendRequest{DeviceID: dev, Phone: to, Text: row.Body, IdempotencyKey: key})
	now = s.t()

	var apiErr *GowaAPIError
	switch {
	case sendErr == nil && hasil.State == "SENT":
		row.Status, row.RequestID, row.WaMessageID, row.Uji = "sent", hasil.RequestID, hasil.MessageID, uji
		row.SentAt = sql.NullTime{Time: now, Valid: true}
		err := s.withTx(ctx, func(q *queries.Querier) error {
			if err := q.MarkWaOutboxHasil(ctx, queries.MarkWaOutboxHasilParams{
				Status: "sent", RequestID: hasil.RequestID, WaMessageID: hasil.MessageID, SentAt: row.SentAt,
				ToChatID: row.ToChatID, Body: row.Body, Uji: uji, Now: now, ID: row.ID,
			}); err != nil {
				return err
			}
			if h.Sent != nil {
				return h.Sent(ctx, q, row, hasil.MessageID)
			}
			return nil
		})
		return row, true, err
	case sendErr == nil && hasil.State == "UNCERTAIN":
		row.RequestID = hasil.RequestID
		return s.final(ctx, row, "uncertain", "GOWA tidak bisa memastikan pesan terkirim; tidak dikirim ulang otomatis", hasil.RequestID, uji)
	case errors.As(sendErr, &apiErr) && apiErr.Code == "IDEMPOTENCY_CONFLICT":
		return s.final(ctx, row, "uncertain", "GOWA menolak kunci yang sama dengan isi berbeda; pesan pertama mungkin sudah terkirim", "", uji)
	case gowaKeyDitolak(sendErr):
		// Nothing was sent: hold the queue until the key is replaced (F-14).
		s.devMu.Lock()
		s.deviceOK, s.deviceCekAt, s.keyDitolak, s.deviceNote = false, now, true, ""
		s.devMu.Unlock()
		err := s.q.RequeueWaOutbox(ctx, queries.RequeueWaOutboxParams{NotBefore: now.Add(akJedaUlang), LastError: apiErr.Error(), Now: now, ID: row.ID})
		row.Status = "queued"
		return row, true, err
	case errors.As(sendErr, &apiErr) && apiErr.Permanent:
		return s.final(ctx, row, "failed", apiErr.Error(), "", uji)
	case errors.As(sendErr, &apiErr) && apiErr.Retryable && apiErr.Code == "DEVICE_NOT_CONNECTED" && !langsung:
		s.devMu.Lock()
		s.deviceOK, s.deviceCekAt, s.deviceNote = false, now, "GOWA: device tidak terhubung"
		s.devMu.Unlock()
		err := s.q.RequeueWaOutbox(ctx, queries.RequeueWaOutboxParams{NotBefore: now.Add(akJedaUlang), LastError: apiErr.Error(), Now: now, ID: row.ID})
		row.Status = "queued"
		return row, true, err
	case errors.As(sendErr, &apiErr) && apiErr.Retryable && langsung:
		row2, _, err := s.final(ctx, row, "cancelled", "tidak terkirim: "+apiErr.Error(), "", uji)
		if err != nil {
			return row2, true, err
		}
		return row2, true, apiErr
	case errors.As(sendErr, &apiErr) && apiErr.Retryable:
		err := s.q.RequeueWaOutbox(ctx, queries.RequeueWaOutboxParams{NotBefore: now.Add(akJedaUlang), LastError: apiErr.Error(), Now: now, ID: row.ID})
		row.Status = "queued"
		return row, true, err
	default:
		// Network error, timeout, an ambiguous 5xx or GOWA still PENDING: the
		// message may have gone out. Retry with the same key and body; GOWA
		// replays a delivered key instead of sending again.
		alasan := "GOWA masih memproses"
		if errors.As(sendErr, &apiErr) {
			alasan = "GOWA: " + apiErr.Error()
		} else if sendErr != nil {
			alasan = "jaringan: " + sendErr.Error()
		}
		if row.Attempts >= akMaksPercobaan {
			return s.final(ctx, row, "uncertain", alasan+"; berhenti setelah "+fmt.Sprint(akMaksPercobaan)+" percobaan", hasil.RequestID, uji)
		}
		err := s.q.RequeueWaOutbox(ctx, queries.RequeueWaOutboxParams{NotBefore: now.Add(akJedaUlang), LastError: akBelumPasti + alasan, Now: now, ID: row.ID})
		row.Status, row.LastError = "queued", akBelumPasti+alasan
		return row, true, err
	}
}

func (s *AdminKelasOutboxService) final(ctx context.Context, row queries.WaOutbox, status, alasan, requestID string, uji int64) (queries.WaOutbox, bool, error) {
	if err := s.q.MarkWaOutboxHasil(ctx, queries.MarkWaOutboxHasilParams{
		Status: status, RequestID: requestID, LastError: alasan, ToChatID: row.ToChatID, Body: row.Body, Uji: uji, Now: s.t(), ID: row.ID,
	}); err != nil {
		return row, true, err
	}
	row.Status, row.LastError, row.RequestID, row.Uji = status, alasan, requestID, uji
	s.batal(ctx, row, status, alasan)
	return row, true, nil
}

func (s *AdminKelasOutboxService) withTx(ctx context.Context, fn func(q *queries.Querier) error) error {
	tx, err := s.q.BeginTx(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if err := fn(s.q.WithTx(tx)); err != nil {
		return err
	}
	return tx.Commit()
}

func awalHariWIB(t time.Time) time.Time {
	w := t.In(wib)
	return time.Date(w.Year(), w.Month(), w.Day(), 0, 0, 0, 0, wib)
}

// Status summarises the engine for the settings page.
func (s *AdminKelasOutboxService) Status(ctx context.Context) (models.AdminKelasKirimStatus, error) {
	var st models.AdminKelasKirimStatus
	set, err := s.q.GetSapaPengaturan(ctx)
	if err != nil {
		return st, err
	}
	now := s.t()
	awal := awalHariWIB(s.now()).UTC()
	st.KirimAktif = set.KirimAktif == 1
	st.KuotaPerJam, st.KuotaHarianTotal, st.KuotaHarianKeras = set.KuotaPerJam, set.KuotaHarianTotal, set.KuotaHarianKeras
	if st.TerkirimHariIni, err = s.q.CountAdminKelasSentSince(ctx, sql.NullTime{Time: awal, Valid: true}); err != nil {
		return st, err
	}
	if st.TerkirimJamIni, err = s.q.CountAdminKelasSentSince(ctx, sql.NullTime{Time: now.Add(-time.Hour), Valid: true}); err != nil {
		return st, err
	}
	c, err := s.q.CountAdminKelasStatus(ctx, awal)
	if err != nil {
		return st, err
	}
	st.Antre, st.Gagal, st.TidakPasti = c.Antre, c.Gagal, c.TidakPasti
	_, note, err := s.siap(ctx, queries.SapaPengaturan{KirimAktif: 1})
	if err != nil {
		return st, err
	}
	s.devMu.Lock()
	st.NomorDicek = s.gw != nil && !s.deviceCekAt.IsZero()
	s.devMu.Unlock()
	st.NomorTerhubung = note == ""
	st.Catatan = note
	if !st.KirimAktif {
		st.Catatan = "saklar darurat aktif: semua kiriman nomor Admin Kelas berhenti"
	}
	if d := strings.TrimSpace(set.ApiKeyKedaluwarsa); d != "" {
		if tgl, err := time.ParseInLocation("2006-01-02", d, wib); err == nil {
			hari := int64(tgl.Sub(awalHariWIB(s.now())).Hours() / 24)
			st.KeyKedaluwarsaHari = &hari
			switch {
			case hari < 0:
				st.PeringatanKey = "API key GOWA Admin Kelas sudah kedaluwarsa (" + d + "); ganti key sekarang"
			case hari == 0:
				st.PeringatanKey = "API key GOWA Admin Kelas kedaluwarsa hari ini; ganti key sekarang"
			case hari <= akKeyPeringatanHari:
				st.PeringatanKey = fmt.Sprintf("API key GOWA Admin Kelas kedaluwarsa dalam %d hari (%s); siapkan rotasi key", hari, d)
			}
		}
	}
	s.devMu.Lock()
	if s.keyDitolak {
		st.PeringatanKey = "API key GOWA Admin Kelas ditolak (401); antrean ditahan. Ganti GOWA_ADMIN_KELAS_API_KEY lalu mulai ulang aplikasi"
	}
	s.devMu.Unlock()
	return st, nil
}
