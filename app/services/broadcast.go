package services

// Broadcast WhatsApp: pesan ke lead, santri, dan peserta program lewat device
// GOWA yang dipilih. Penerima dibekukan saat dijadwalkan, urutannya diacak,
// lalu worker mengirim satu pesan per device dengan jeda acak (detik) di dalam
// jam kirim dan batas harian per nomor.

import (
	"context"
	crand "crypto/rand"
	"database/sql"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"hash/fnv"
	"log"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/maulanashalihin/laju-go/app/models"
	"github.com/maulanashalihin/laju-go/app/queries"
)

const (
	broadcastMaxVarian    = 5
	broadcastMaxTeks      = 4000
	broadcastMaxMedia     = 16 << 20
	broadcastMaxGambar    = 5 << 20
	broadcastSisaUlang    = 5 // replays of an ambiguous text send with the same key
	broadcastMacetSetelah = 10 * time.Minute
	broadcastBalasanHari  = 7 // a reply counts for broadcasts of the last 7 days
	broadcastMaxJedaHari  = 60
	broadcastMaxLangkah   = 8
)

var (
	ErrBroadcastInvalid   = errors.New("broadcast tidak valid")
	ErrBroadcastStatus    = errors.New("status broadcast tidak mengizinkan aksi ini")
	ErrBroadcastNoDevice  = errors.New("perangkat GOWA tidak tersedia untuk broadcast")
	ErrBroadcastKosong    = errors.New("tidak ada penerima yang cocok dengan filter")
	broadcastJamPattern   = regexp.MustCompile(`^([01]\d|2[0-3]):[0-5]\d$`)
	broadcastMulaiPattern = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}$`)
)

func broadcastInvalid(msg string) error { return fmt.Errorf("%w: %s", ErrBroadcastInvalid, msg) }

// BroadcastGateway is what the broadcast worker needs from one GOWA key.
type BroadcastGateway interface {
	Send(ctx context.Context, r GowaSendRequest) (GowaSendResult, error)
	SendMedia(ctx context.Context, r GowaMediaRequest) (GowaSendResult, error)
	RequestState(ctx context.Context, requestID string) (GowaSendResult, error)
	DeviceReady(ctx context.Context, deviceID string) (bool, error)
}

// BroadcastDevice is one GOWA device allowed to send broadcasts.
type BroadcastDevice struct {
	ID, Label string
	Gateway   BroadcastGateway
}

// BroadcastDeviceKonfig is one entry of GOWA_BROADCAST_DEVICES.
type BroadcastDeviceKonfig struct{ ID, Label, Key string }

// ParseBroadcastDevices reads "device_id=key" or "device_id|Label=key",
// separated by commas or new lines. Invalid entries are skipped.
func ParseBroadcastDevices(raw string) []BroadcastDeviceKonfig {
	out := []BroadcastDeviceKonfig{}
	seen := map[string]bool{}
	for _, part := range strings.FieldsFunc(raw, func(r rune) bool { return r == ',' || r == '\n' || r == ';' }) {
		left, key, ok := strings.Cut(strings.TrimSpace(part), "=")
		if !ok {
			continue
		}
		id, label, _ := strings.Cut(left, "|")
		id, label, key = strings.TrimSpace(id), strings.TrimSpace(label), strings.TrimSpace(key)
		if id == "" || key == "" || seen[id] {
			continue
		}
		if label == "" {
			label = id
		}
		seen[id] = true
		out = append(out, BroadcastDeviceKonfig{ID: id, Label: label, Key: key})
	}
	return out
}

type broadcastSiapCache struct {
	ok bool
	at time.Time
}

type BroadcastService struct {
	q        *queries.Querier
	mediaDir string
	// appURL: public base URL for the private certificate links ({link_ijazah}).
	appURL  string
	devices map[string]BroadcastDevice
	urutan  []string
	now     func() time.Time
	// acak returns a random number in [0, n).
	acak func(n int64) int64

	mu    sync.Mutex
	siap  map[string]broadcastSiapCache
	tesAI map[int64][]time.Time // AI test sends per user, last hour
	tick  sync.Mutex
}

func NewBroadcastService(q *queries.Querier, mediaDir string, devices []BroadcastDevice) *BroadcastService {
	s := &BroadcastService{q: q, mediaDir: mediaDir, devices: map[string]BroadcastDevice{}, now: time.Now, acak: acakAman, siap: map[string]broadcastSiapCache{}}
	for _, d := range devices {
		if d.ID == "" || d.Gateway == nil {
			continue
		}
		if _, ok := s.devices[d.ID]; ok {
			continue
		}
		s.devices[d.ID] = d
		s.urutan = append(s.urutan, d.ID)
	}
	return s
}

// SetAppURL sets the public base URL used for {link_ijazah}.
func (s *BroadcastService) SetAppURL(u string) {
	s.appURL = strings.TrimRight(strings.TrimSpace(u), "/")
}

// LinkIjazah is the private certificate-data link of one participant.
func (s *BroadcastService) LinkIjazah(token string) string { return s.appURL + "/ijazah/" + token }

// SetClock and SetRandom are for tests.
func (s *BroadcastService) SetClock(now func() time.Time)   { s.now = now }
func (s *BroadcastService) SetRandom(f func(n int64) int64) { s.acak = f }

func (s *BroadcastService) t() time.Time { return s.now().UTC().Truncate(time.Second) }

func (s *BroadcastService) Aktif() bool { return len(s.devices) > 0 }

func acakAman(n int64) int64 {
	if n <= 1 {
		return 0
	}
	var b [8]byte
	if _, err := crand.Read(b[:]); err != nil {
		return time.Now().UnixNano() % n
	}
	return int64(binary.BigEndian.Uint64(b[:]) % uint64(n))
}

func (s *BroadcastService) withTx(ctx context.Context, fn func(q *queries.Querier) error) error {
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

// --- Pengaturan ----------------------------------------------------------------

func toModelBroadcastPengaturan(p queries.BroadcastPengaturan) models.BroadcastPengaturan {
	return models.BroadcastPengaturan{JedaMinDetik: p.JedaMinDetik, JedaMaxDetik: p.JedaMaxDetik, BatasHarian: p.BatasHarian,
		JamMulai: p.JamMulai, JamSelesai: p.JamSelesai, TeksStop: p.TeksStop}
}

func (s *BroadcastService) Pengaturan(ctx context.Context) (models.BroadcastPengaturan, error) {
	p, err := s.q.GetBroadcastPengaturan(ctx)
	return toModelBroadcastPengaturan(p), err
}

func (s *BroadcastService) SimpanPengaturan(ctx context.Context, in models.BroadcastPengaturan, userID int64) error {
	in.JamMulai, in.JamSelesai, in.TeksStop = strings.TrimSpace(in.JamMulai), strings.TrimSpace(in.JamSelesai), strings.TrimSpace(in.TeksStop)
	switch {
	case in.JedaMinDetik < 10 || in.JedaMinDetik > 3600:
		return broadcastInvalid("jeda minimal harus 10–3600 detik")
	case in.JedaMaxDetik < in.JedaMinDetik || in.JedaMaxDetik > 3600:
		return broadcastInvalid("jeda maksimal harus antara jeda minimal dan 3600 detik")
	case in.BatasHarian < 1 || in.BatasHarian > 1000:
		return broadcastInvalid("batas harian harus 1–1000 pesan")
	case !broadcastJamPattern.MatchString(in.JamMulai) || !broadcastJamPattern.MatchString(in.JamSelesai):
		return broadcastInvalid("jam kirim harus berformat HH:MM")
	case in.JamMulai >= in.JamSelesai:
		return broadcastInvalid("jam mulai harus sebelum jam selesai")
	case len([]rune(in.TeksStop)) > 300:
		return broadcastInvalid("teks berhenti maksimal 300 karakter")
	}
	return s.q.UpdateBroadcastPengaturan(ctx, queries.BroadcastPengaturan{
		JedaMinDetik: in.JedaMinDetik, JedaMaxDetik: in.JedaMaxDetik, BatasHarian: in.BatasHarian,
		JamMulai: in.JamMulai, JamSelesai: in.JamSelesai, TeksStop: in.TeksStop,
		UpdatedBy: sql0(userID), UpdatedAt: s.t(),
	})
}

// --- Perangkat & referensi -------------------------------------------------------

func (s *BroadcastService) Perangkat(ctx context.Context) ([]models.BroadcastPerangkat, error) {
	out := []models.BroadcastPerangkat{}
	awal := awalHariWIB(s.t())
	for _, id := range s.urutan {
		n, err := s.q.CountBroadcastAttemptsSince(ctx, id, awal)
		if err != nil {
			return nil, err
		}
		antre, err := s.q.CountBroadcastAntreDevice(ctx, id)
		if err != nil {
			return nil, err
		}
		out = append(out, models.BroadcastPerangkat{DeviceID: id, Label: s.devices[id].Label, TerkirimHariIni: n, Antre: antre})
	}
	return out, nil
}

func (s *BroadcastService) Referensi(ctx context.Context) (models.BroadcastReferensi, error) {
	return s.q.BroadcastReferensi(ctx)
}

// --- Penerima --------------------------------------------------------------------

// broadcastNomor turns a stored phone or WhatsApp chat id into 62… digits, or
// "" when there is no usable number (an empty value, or a LID chat id).
func broadcastNomor(raw string) string {
	raw = strings.TrimSpace(raw)
	if strings.Contains(raw, "@") {
		return phoneFromChatID(raw)
	}
	return NormalizeLeadPhone(raw)
}

type broadcastKumpulan struct {
	daftar []models.BroadcastKandidat
	info   models.BroadcastPratinjau
}

// kumpulkan applies the filter, de-duplicates by phone (participant, then
// santri, then lead, then imported contact), and drops numbers a person removed
// from this broadcast, numbers that opted out, leads that asked not to be
// contacted, and numbers that got a broadcast in the last N days.
func (s *BroadcastService) kumpulkan(ctx context.Context, q *queries.Querier, f models.BroadcastFilter, kecualikanHari int64, now time.Time) (broadcastKumpulan, error) {
	var hasil broadcastKumpulan
	hasil.info.PerJenis = map[string]int{"lead": 0, "santri": 0, "peserta": 0}
	kecuali, err := rapikanKecuali(f.Kecuali)
	if err != nil {
		return hasil, err
	}
	dihapus, posisi := dihapusAwal(kecuali)
	hasil.info.Dihapus = dihapus
	semua := []models.BroadcastKandidat{}
	if f.Peserta.Aktif {
		if f.Peserta.LinkIjazah() && s.appURL == "" {
			return hasil, broadcastInvalid("APP_URL belum diatur, jadi link ijazah tidak bisa dibuat")
		}
		k, err := q.BroadcastKandidatPeserta(ctx, f.Peserta)
		if err != nil {
			return hasil, err
		}
		if f.Peserta.IjazahUnduh {
			if k, err = ijazahBisaDiunduh(ctx, q, k); err != nil {
				return hasil, err
			}
		}
		semua = append(semua, k...)
	}
	if f.Santri.Aktif {
		k, err := q.BroadcastKandidatSantri(ctx, f.Santri)
		if err != nil {
			return hasil, err
		}
		semua = append(semua, k...)
	}
	if f.Lead.Aktif {
		var sejak time.Time
		if f.Lead.ChatHari > 0 {
			sejak = now.Add(-time.Duration(f.Lead.ChatHari) * 24 * time.Hour)
		}
		dari, sebelum := rentangMasukLead(f.Lead)
		k, err := q.BroadcastKandidatLead(ctx, f.Lead, sejak, dari, sebelum)
		if err != nil {
			return hasil, err
		}
		semua = append(semua, k...)
	}
	if f.Impor.Aktif {
		if err := cekDaftarImpor(ctx, q, f); err != nil {
			return hasil, err
		}
		k, err := q.BroadcastKandidatImpor(ctx, f.Impor.DaftarIDs)
		if err != nil {
			return hasil, err
		}
		semua = append(semua, k...)
		hasil.info.PerJenis["impor"] = 0
	}
	optout, err := q.BroadcastOptoutPhones(ctx)
	if err != nil {
		return hasil, err
	}
	blokir, err := q.BroadcastNomorDiblokirLead(ctx)
	if err != nil {
		return hasil, err
	}
	for _, raw := range blokir {
		if p := broadcastNomor(raw); p != "" {
			optout[p] = true
		}
	}
	baru := map[string]bool{}
	if kecualikanHari > 0 {
		if baru, err = q.BroadcastPhonesSentSince(ctx, now.Add(-time.Duration(kecualikanHari)*24*time.Hour)); err != nil {
			return hasil, err
		}
	}
	seen := map[string]bool{}
	for _, k := range semua {
		if k.Jenis != "impor" { // imported numbers are normalized when saved
			k.Phone = broadcastNomor(k.Phone)
		}
		i, hapus := posisi[k.Phone]
		switch {
		case k.Phone == "":
			hasil.info.TanpaNomor++
		case seen[k.Phone]:
			hasil.info.Dobel++
		case hapus:
			seen[k.Phone] = true
			dihapus[i] = k
		case optout[k.Phone]:
			seen[k.Phone] = true
			hasil.info.Optout++
		case baru[k.Phone]:
			seen[k.Phone] = true
			hasil.info.BaruDikirim++
		default:
			seen[k.Phone] = true
			hasil.daftar = append(hasil.daftar, k)
			hasil.info.PerJenis[k.Jenis]++
		}
	}
	hasil.info.Total = len(hasil.daftar)
	if hasil.info.PerJenis["impor"] > 0 {
		dikenal, err := nomorDikenal(ctx, q)
		if err != nil {
			return hasil, err
		}
		for _, k := range hasil.daftar {
			if k.Jenis == "impor" && !dikenal[k.Phone] {
				hasil.info.ImporBelumDikenal++
			}
		}
	}
	return hasil, nil
}

func (s *BroadcastService) Pratinjau(ctx context.Context, f models.BroadcastFilter, kecualikanHari int64) (models.BroadcastPratinjau, error) {
	if err := validasiFilter(f); err != nil {
		return models.BroadcastPratinjau{}, err
	}
	h, err := s.kumpulkan(ctx, s.q, f, kecualikanHari, s.t())
	if err != nil {
		return h.info, err
	}
	set, err := s.q.GetBroadcastPengaturan(ctx)
	if err != nil {
		return h.info, err
	}
	if set.BatasHarian > 0 {
		h.info.EstimasiHari = int(math.Ceil(float64(h.info.Total) / float64(set.BatasHarian)))
	}
	h.info.Penerima = h.daftar
	if h.info.Penerima == nil {
		h.info.Penerima = []models.BroadcastKandidat{}
	}
	return h.info, nil
}

// rentangMasukLead turns the WIB "lead masuk" dates into UTC bounds: from the
// start of MasukDari up to (excluding) the day after MasukSampai. Zero values
// mean no bound; dates are validated by validasiFilter.
func rentangMasukLead(f models.BroadcastLeadFilter) (dari, sebelum time.Time) {
	if t, err := time.ParseInLocation(time.DateOnly, f.MasukDari, wib); err == nil {
		dari = t
	}
	if t, err := time.ParseInLocation(time.DateOnly, f.MasukSampai, wib); err == nil {
		sebelum = t.AddDate(0, 0, 1)
	}
	return dari, sebelum
}

func validasiFilter(f models.BroadcastFilter) error {
	if !f.Lead.Aktif && !f.Santri.Aktif && !f.Peserta.Aktif && !f.Impor.Aktif {
		return broadcastInvalid("pilih minimal satu kelompok penerima")
	}
	if f.Impor.Aktif && len(f.Impor.DaftarIDs) == 0 {
		return broadcastInvalid("pilih minimal satu daftar kontak impor")
	}
	for _, g := range []string{f.Lead.Gender, f.Santri.Gender} {
		if g != "" && g != "L" && g != "P" {
			return broadcastInvalid("jenis kelamin tidak dikenal")
		}
	}
	if f.Lead.ChatHari < 0 || f.Lead.ChatHari > 3650 {
		return broadcastInvalid("batas hari chat terakhir tidak valid")
	}
	for _, d := range []string{f.Lead.MasukDari, f.Lead.MasukSampai} {
		if d == "" {
			continue
		}
		if _, err := time.ParseInLocation(time.DateOnly, d, wib); err != nil {
			return broadcastInvalid("tanggal lead masuk harus berformat YYYY-MM-DD")
		}
	}
	if f.Lead.MasukDari != "" && f.Lead.MasukSampai != "" && f.Lead.MasukSampai < f.Lead.MasukDari {
		return broadcastInvalid("tanggal akhir lead masuk tidak boleh sebelum tanggal awal")
	}
	allowed := func(vals []string, ok map[string]bool, label string) error {
		for _, v := range vals {
			if !ok[v] {
				return broadcastInvalid(label + " tidak dikenal")
			}
		}
		return nil
	}
	if err := allowed(f.Lead.Tahap, map[string]bool{"baru": true, "discovery": true, "rekomendasi": true, "form_dikirim": true, "data_terisi": true, "info_bayar_dikirim": true, "bukti_masuk": true, "terverifikasi": true}, "tahap lead"); err != nil {
		return err
	}
	if err := allowed(f.Lead.Status, map[string]bool{"open": true, "won": true, "lost": true}, "status lead"); err != nil {
		return err
	}
	if f.Peserta.Ijazah && f.Peserta.IjazahUnduh {
		return broadcastInvalid("pilih salah satu: link isi data ijazah atau link unduh ijazah")
	}
	if f.Peserta.LinkIjazah() {
		if !f.Peserta.Aktif || f.Lead.Aktif || f.Santri.Aktif || f.Impor.Aktif {
			return broadcastInvalid("penerima link ijazah hanya peserta program yang lulus; matikan kelompok lain")
		}
		if len(f.Peserta.Program) == 0 {
			return broadcastInvalid("pilih program untuk broadcast link ijazah")
		}
	}
	if f.Peserta.BatchID != nil && *f.Peserta.BatchID < 0 {
		return broadcastInvalid("batch tidak valid")
	}
	if err := allowed(f.Santri.Tipe, map[string]bool{"Reguler": true, "Private": true, "Semi Private": true, queries.BroadcastTipeBelumDiisi: true}, "tipe kelas"); err != nil {
		return err
	}
	return allowed(f.Santri.Status, map[string]bool{"aktif": true, "cuti": true, "nonaktif": true, "tidak_lanjut": true}, "status santri")
}

// broadcastLinkIjazah is the placeholder for a participant's private
// certificate page: the data form, and the download once approved.
const broadcastLinkIjazah = "{link_ijazah}"

// Ready-made messages for the two certificate broadcasts.
const (
	ijazahPesanBroadcast = `Assalamu'alaikum Kak {nama},

Alhamdulillah, Kakak lulus {program} dan berhak mendapat ijazah. Mohon isi data untuk ijazah (nama lengkap, bin/binti, nama dalam tulisan Arab, dan foto formal 3x4) lewat link pribadi berikut:
{link_ijazah}

Link ini khusus untuk Kakak, mohon tidak dibagikan. Jazakumullahu khairan.`

	ijazahPesanUnduh = `Assalamu'alaikum Kak {nama},

Alhamdulillah, ijazah {program} Kakak sudah jadi. Silakan unduh lewat link pribadi berikut:
{link_ijazah}

Link ini khusus untuk Kakak, mohon tidak dibagikan. Barakallahu fiikum, semoga ilmunya bermanfaat.`
)

// TemplatIjazah returns the ready-made certificate messages for the form.
func (s *BroadcastService) TemplatIjazah() models.BroadcastTemplatIjazah {
	return models.BroadcastTemplatIjazah{Isi: ijazahPesanBroadcast, Unduh: ijazahPesanUnduh}
}

// ijazahBisaDiunduh keeps participants whose batch has at least one
// certificate with complete teacher data, so the link really has a download.
func ijazahBisaDiunduh(ctx context.Context, q *queries.Querier, daftar []models.BroadcastKandidat) ([]models.BroadcastKandidat, error) {
	siap := map[int64]map[int64]bool{} // program → batch
	out := []models.BroadcastKandidat{}
	for _, k := range daftar {
		if siap[k.ProgramID] == nil {
			siap[k.ProgramID] = map[int64]bool{}
			guru, err := q.ListProgramIjazahGuru(ctx, k.ProgramID)
			if err != nil {
				return nil, err
			}
			for i := range guru {
				if lengkapiGuru(&guru[i]); guru[i].Lengkap {
					siap[k.ProgramID][guru[i].BatchID] = true
				}
			}
		}
		if siap[k.ProgramID][k.BatchID] {
			out = append(out, k)
		}
	}
	return out, nil
}

// cekLinkIjazah: {link_ijazah} only works with the lulus-participant filters,
// and those filters need it in every message (the link is the point, and it is
// how the system knows who has been sent theirs).
func cekLinkIjazah(varian []string, f models.BroadcastFilter) error {
	for _, v := range varian {
		ada := strings.Contains(v, broadcastLinkIjazah)
		if ada && !f.Peserta.LinkIjazah() {
			return broadcastInvalid("{link_ijazah} hanya bisa dipakai untuk penerima peserta lulus (link isi data atau link unduh ijazah)")
		}
		if !ada && f.Peserta.LinkIjazah() {
			return broadcastInvalid("setiap variasi pesan link ijazah wajib memuat {link_ijazah}")
		}
	}
	return nil
}

// --- Draf --------------------------------------------------------------------------

func (s *BroadcastService) siapkanInput(in models.BroadcastInput, adaMedia bool) (queries.Broadcast, error) {
	var b queries.Broadcast
	in.Judul = strings.TrimSpace(in.Judul)
	if in.Judul == "" || len([]rune(in.Judul)) > 120 {
		return b, broadcastInvalid("judul wajib diisi, maksimal 120 karakter")
	}
	if _, ok := s.devices[in.DeviceID]; !ok {
		return b, ErrBroadcastNoDevice
	}
	varian := []string{}
	for _, v := range in.Varian {
		v = strings.TrimSpace(strings.ReplaceAll(v, "\r\n", "\n"))
		if v == "" {
			continue
		}
		if len([]rune(v)) > broadcastMaxTeks {
			return b, broadcastInvalid(fmt.Sprintf("isi pesan maksimal %d karakter", broadcastMaxTeks))
		}
		varian = append(varian, v)
	}
	if len(varian) > broadcastMaxVarian {
		return b, broadcastInvalid(fmt.Sprintf("maksimal %d variasi pesan", broadcastMaxVarian))
	}
	if len(varian) == 0 && !adaMedia {
		return b, broadcastInvalid("isi minimal satu pesan")
	}
	if err := validasiFilter(in.Filter); err != nil {
		return b, err
	}
	if err := cekLinkIjazah(varian, in.Filter); err != nil {
		return b, err
	}
	kecuali, err := rapikanKecuali(in.Filter.Kecuali)
	if err != nil {
		return b, err
	}
	in.Filter.Kecuali = kecuali
	if in.Filter.Impor.Aktif && !in.SertakanStop {
		return b, errBroadcastImporStop
	}
	if in.KecualikanHari < 0 || in.KecualikanHari > 365 {
		return b, broadcastInvalid("kecualikan hari harus 0–365")
	}
	if in.JedaHari < 0 || in.JedaHari > broadcastMaxJedaHari {
		return b, broadcastInvalid(fmt.Sprintf("jeda follow-up harus 1–%d hari", broadcastMaxJedaHari))
	}
	var mulai sql.NullTime
	if in.MulaiAt = strings.TrimSpace(in.MulaiAt); in.MulaiAt != "" {
		if !broadcastMulaiPattern.MatchString(in.MulaiAt) {
			return b, broadcastInvalid("waktu mulai tidak valid")
		}
		t, err := time.ParseInLocation("2006-01-02T15:04", in.MulaiAt, wib)
		if err != nil {
			return b, broadcastInvalid("waktu mulai tidak valid")
		}
		mulai = sql.NullTime{Time: t.UTC(), Valid: true}
	}
	rawVarian, _ := json.Marshal(varian)
	rawFilter, _ := json.Marshal(in.Filter)
	b = queries.Broadcast{Judul: in.Judul, DeviceID: in.DeviceID, Varian: string(rawVarian), Filter: string(rawFilter),
		SertakanStop: boolInt(in.SertakanStop), KecualikanHari: in.KecualikanHari, MulaiAt: mulai, JedaHari: in.JedaHari}
	return b, nil
}

func (s *BroadcastService) Buat(ctx context.Context, in models.BroadcastInput, userID int64) (int64, error) {
	b, err := s.siapkanInput(in, false)
	if err != nil {
		return 0, err
	}
	if err := cekDaftarImpor(ctx, s.q, in.Filter); err != nil {
		return 0, err
	}
	now := s.t()
	b.DibuatOleh, b.CreatedAt, b.UpdatedAt = sql0(userID), now, now
	return s.q.CreateBroadcast(ctx, b)
}

func (s *BroadcastService) Ubah(ctx context.Context, id int64, in models.BroadcastInput) error {
	lama, err := s.q.GetBroadcast(ctx, id)
	if err != nil {
		return err
	}
	b, err := s.siapkanInput(in, lama.MediaJenis != "")
	if err != nil {
		return err
	}
	if err := cekDaftarImpor(ctx, s.q, in.Filter); err != nil {
		return err
	}
	b.ID, b.UpdatedAt = id, s.t()
	b.JedaHari = lama.JedaHari
	if lama.RangkaianID.Valid {
		// All steps of a follow-up sequence send from one device.
		b.DeviceID = lama.DeviceID
	}
	if lama.LangkahKe > 1 && in.JedaHari > 0 {
		b.JedaHari = in.JedaHari
	}
	n, err := s.q.UpdateBroadcastDraft(ctx, b)
	if err == nil && n == 0 {
		return ErrBroadcastStatus
	}
	return err
}

func (s *BroadcastService) HapusDraf(ctx context.Context, id int64) error {
	b, err := s.q.GetBroadcast(ctx, id)
	if err != nil {
		return err
	}
	if b.RangkaianID.Valid {
		return s.hapusRangkaian(ctx, b.RangkaianID.Int64)
	}
	n, err := s.q.DeleteBroadcastDraft(ctx, id)
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrBroadcastStatus
	}
	s.hapusFile(b.MediaPath)
	return nil
}

// --- Media ---------------------------------------------------------------------------

var broadcastMediaEkstensi = map[string]struct{ jenis, mime string }{
	".jpg": {"gambar", "image/jpeg"}, ".jpeg": {"gambar", "image/jpeg"}, ".png": {"gambar", "image/png"},
	".mp4": {"video", "video/mp4"},
	".pdf": {"file", "application/pdf"}, ".doc": {"file", "application/msword"},
	".docx": {"file", "application/vnd.openxmlformats-officedocument.wordprocessingml.document"},
	".xls":  {"file", "application/vnd.ms-excel"},
	".xlsx": {"file", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"},
	".ppt":  {"file", "application/vnd.ms-powerpoint"},
	".pptx": {"file", "application/vnd.openxmlformats-officedocument.presentationml.presentation"},
	".txt":  {"file", "text/plain"}, ".csv": {"file", "text/csv"}, ".zip": {"file", "application/zip"},
}

// cocokIsiMedia checks the bytes against the extension so a renamed file is refused.
func cocokIsiMedia(ext string, data []byte) bool {
	sniff := http.DetectContentType(data)
	switch ext {
	case ".jpg", ".jpeg":
		return sniff == "image/jpeg"
	case ".png":
		return sniff == "image/png"
	case ".mp4":
		return sniff == "video/mp4"
	case ".pdf":
		return sniff == "application/pdf"
	case ".docx", ".xlsx", ".pptx", ".zip":
		return sniff == "application/zip"
	case ".doc", ".xls", ".ppt":
		return len(data) > 8 && string(data[:8]) == "\xd0\xcf\x11\xe0\xa1\xb1\x1a\xe1"
	case ".txt", ".csv":
		return strings.HasPrefix(sniff, "text/plain")
	}
	return false
}

// cekMediaBisaDikirim refuses an attachment GOWA would reject. WebP images were
// accepted before GOWA's /send/image (JPG/PNG only) was known to refuse them.
func cekMediaBisaDikirim(b queries.Broadcast) error {
	if b.MediaJenis == "gambar" && b.MediaMime != "image/jpeg" && b.MediaMime != "image/png" {
		return broadcastInvalid("gambar lampiran harus JPG atau PNG agar bisa dikirim WhatsApp; unggah ulang gambarnya")
	}
	return nil
}

func namaFileAman(nama string) string {
	nama = filepath.Base(strings.ReplaceAll(nama, "\\", "/"))
	var b strings.Builder
	for _, r := range nama {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || strings.ContainsRune(" ._-()", r) {
			b.WriteRune(r)
		}
	}
	out := strings.TrimSpace(b.String())
	if r := []rune(out); len(r) > 100 {
		out = string(r[len(r)-100:])
	}
	if out == "" || out == "." {
		out = "lampiran"
	}
	return out
}

// SimpanMedia attaches one image, video, or file to a draft, replacing the old one.
func (s *BroadcastService) SimpanMedia(ctx context.Context, id int64, namaAsli string, data []byte) error {
	b, err := s.q.GetBroadcast(ctx, id)
	if err != nil {
		return err
	}
	if b.Status != "draf" {
		return ErrBroadcastStatus
	}
	ext := strings.ToLower(filepath.Ext(namaAsli))
	jenis, ok := broadcastMediaEkstensi[ext]
	if !ok {
		return broadcastInvalid("format file tidak didukung (gambar JPG/PNG, video MP4, atau PDF/Office/TXT/CSV/ZIP)")
	}
	if len(data) == 0 || len(data) > broadcastMaxMedia {
		return broadcastInvalid("ukuran file maksimal 16 MB")
	}
	if jenis.jenis == "gambar" && len(data) > broadcastMaxGambar {
		return broadcastInvalid("ukuran gambar maksimal 5 MB")
	}
	if !cocokIsiMedia(ext, data) {
		return broadcastInvalid("isi file tidak cocok dengan formatnya")
	}
	if err := os.MkdirAll(s.mediaDir, 0o700); err != nil {
		return err
	}
	var rnd [16]byte
	if _, err := crand.Read(rnd[:]); err != nil {
		return err
	}
	file := hex.EncodeToString(rnd[:]) + ext
	if err := os.WriteFile(filepath.Join(s.mediaDir, file), data, 0o600); err != nil {
		return err
	}
	n, err := s.q.SetBroadcastMedia(ctx, id, jenis.jenis, file, namaFileAman(namaAsli), jenis.mime, int64(len(data)), s.t())
	if err != nil || n == 0 {
		s.hapusFile(file)
		if err == nil {
			err = ErrBroadcastStatus
		}
		return err
	}
	s.hapusFile(b.MediaPath)
	return nil
}

func (s *BroadcastService) HapusMedia(ctx context.Context, id int64) error {
	b, err := s.q.GetBroadcast(ctx, id)
	if err != nil {
		return err
	}
	var varian []string
	_ = json.Unmarshal([]byte(b.Varian), &varian)
	if len(varian) == 0 {
		return broadcastInvalid("isi pesan dulu sebelum menghapus lampiran")
	}
	n, err := s.q.SetBroadcastMedia(ctx, id, "", "", "", "", 0, s.t())
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrBroadcastStatus
	}
	s.hapusFile(b.MediaPath)
	return nil
}

func (s *BroadcastService) hapusFile(nama string) {
	if nama == "" || nama != filepath.Base(nama) {
		return
	}
	_ = os.Remove(filepath.Join(s.mediaDir, nama))
}

// MediaFile returns the path and type of a broadcast's attachment, for preview.
func (s *BroadcastService) MediaFile(ctx context.Context, id int64) (string, string, string, error) {
	b, err := s.q.GetBroadcast(ctx, id)
	if err != nil {
		return "", "", "", err
	}
	if b.MediaPath == "" || b.MediaPath != filepath.Base(b.MediaPath) {
		return "", "", "", queries.ErrBroadcastNotFound
	}
	return filepath.Join(s.mediaDir, b.MediaPath), b.MediaMime, b.MediaNama, nil
}

// --- Isi pesan -------------------------------------------------------------------------

var broadcastNamaBersih = regexp.MustCompile(`[^\p{L}\s.'-]`)

// namaSapaan keeps up to three words of a name, without emoji or digits.
func namaSapaan(nama string) string {
	nama = strings.Join(strings.Fields(broadcastNamaBersih.ReplaceAllString(nama, " ")), " ")
	kata := strings.Fields(nama)
	if len(kata) > 3 {
		kata = kata[:3]
	}
	return strings.Trim(strings.Join(kata, " "), ".'- ")
}

func renderBroadcast(teks, nama, program, teksStop string) string {
	nama = namaSapaan(nama)
	if nama == "" {
		// "Kak {nama}" without a name reads "Kak", not "Kak Kak".
		teks = strings.NewReplacer("Kak {nama}", "Kak", "kak {nama}", "kak", "KAK {nama}", "KAK").Replace(teks)
		nama = "Kak"
	}
	if strings.TrimSpace(program) == "" {
		program = "Ruang Sanad"
	}
	out := strings.NewReplacer("{nama}", nama, "{program}", strings.TrimSpace(program)).Replace(teks)
	if teksStop != "" {
		if out != "" {
			out += "\n\n"
		}
		out += teksStop
	}
	return out
}

// pilihVarian picks a random variant, never the same one twice in a row.
func (s *BroadcastService) pilihVarian(n, sebelum int) int {
	if n <= 1 {
		return 0
	}
	if sebelum < 0 || sebelum >= n {
		return int(s.acak(int64(n)))
	}
	v := int(s.acak(int64(n - 1)))
	if v >= sebelum {
		v++
	}
	return v
}

// --- Jadwal ------------------------------------------------------------------------------

// Jadwalkan freezes the recipients and queues the broadcast. Without a start
// time it starts at once (within the sending hours). konfirmasiImpor: the
// person confirmed that imported contacts the dashboard does not know may be
// messaged.
func (s *BroadcastService) Jadwalkan(ctx context.Context, id, userID int64, konfirmasiImpor bool) (int, error) {
	b, err := s.q.GetBroadcast(ctx, id)
	if err != nil {
		return 0, err
	}
	if b.RangkaianID.Valid {
		return s.jadwalkanRangkaian(ctx, b.RangkaianID.Int64, userID, konfirmasiImpor)
	}
	now := s.t()
	jumlah := 0
	err = s.withTx(ctx, func(q *queries.Querier) error {
		b, err := q.GetBroadcast(ctx, id)
		if err != nil {
			return err
		}
		if b.Status != "draf" {
			return ErrBroadcastStatus
		}
		if err := cekMediaBisaDikirim(b); err != nil {
			return err
		}
		if _, ok := s.devices[b.DeviceID]; !ok {
			return ErrBroadcastNoDevice
		}
		var f models.BroadcastFilter
		if err := json.Unmarshal([]byte(b.Filter), &f); err != nil {
			return err
		}
		set, err := q.GetBroadcastPengaturan(ctx)
		if err != nil {
			return err
		}
		h, err := s.kumpulkan(ctx, q, f, b.KecualikanHari, now)
		if err != nil {
			return err
		}
		if len(h.daftar) == 0 {
			return ErrBroadcastKosong
		}
		if err := cekKirimImpor(f, []queries.Broadcast{b}, set, h.info.ImporBelumDikenal, konfirmasiImpor); err != nil {
			return err
		}
		daftar := s.acakUrutan(h.daftar)
		if err := s.bekukan(ctx, q, b, daftar, set, nil, nil, now); err != nil {
			return err
		}
		mulai := now
		if b.MulaiAt.Valid && b.MulaiAt.Time.After(now) {
			mulai = b.MulaiAt.Time.UTC()
		}
		if err := s.tandaiDijadwalkan(ctx, q, b, mulai, int64(len(daftar)), userID, now); err != nil {
			return err
		}
		jumlah = len(daftar)
		return nil
	})
	return jumlah, err
}

func (s *BroadcastService) acakUrutan(daftar []models.BroadcastKandidat) []models.BroadcastKandidat {
	for i := len(daftar) - 1; i > 0; i-- {
		j := int(s.acak(int64(i + 1)))
		daftar[i], daftar[j] = daftar[j], daftar[i]
	}
	return daftar
}

// bekukan writes the recipients of one broadcast. siap (follow-up steps) holds
// the rows until the previous step resolves; awal is the lead stage/status
// snapshot used by the stop conditions.
func (s *BroadcastService) bekukan(ctx context.Context, q *queries.Querier, b queries.Broadcast, daftar []models.BroadcastKandidat,
	set queries.BroadcastPengaturan, siap *time.Time, awal map[int64][2]string, now time.Time) error {
	var varian []string
	if err := json.Unmarshal([]byte(b.Varian), &varian); err != nil {
		return err
	}
	if len(varian) == 0 {
		if b.MediaJenis == "" {
			return broadcastInvalid("isi minimal satu pesan")
		}
		varian = []string{""}
	}
	teksStop := ""
	if b.SertakanStop == 1 {
		teksStop = strings.TrimSpace(set.TeksStop)
	}
	var siapAt sql.NullTime
	if siap != nil {
		siapAt = sql.NullTime{Time: *siap, Valid: true}
	}
	sebelum := -1
	for i, k := range daftar {
		v := s.pilihVarian(len(varian), sebelum)
		sebelum = v
		teks := varian[v]
		if k.IjazahToken != "" {
			teks = strings.ReplaceAll(teks, broadcastLinkIjazah, s.LinkIjazah(k.IjazahToken))
		}
		isi := renderBroadcast(teks, k.Nama, k.Program, teksStop)
		row := queries.BroadcastPenerima{
			BroadcastID: b.ID, Phone: k.Phone, Nama: k.Nama, Program: k.Program, Jenis: k.Jenis,
			LeadID: sql0(k.LeadID), SantriID: sql0(k.SantriID), OrderID: sql0(k.OrderID),
			Urutan: int64(i + 1), VarianKe: int64(v + 1), Isi: isi, UpdatedAt: now, SiapAt: siapAt,
		}
		if a, ok := awal[k.LeadID]; ok && k.LeadID > 0 {
			row.TahapAwal, row.StatusAwal = a[0], a[1]
		}
		if err := q.InsertBroadcastPenerima(ctx, row); err != nil {
			return err
		}
	}
	return nil
}

// tandaiDijadwalkan moves a draft to 'terjadwal'; an AI draft is recorded as
// approved by the person who scheduled it.
func (s *BroadcastService) tandaiDijadwalkan(ctx context.Context, q *queries.Querier, b queries.Broadcast, mulai time.Time, jumlah, userID int64, now time.Time) error {
	n, err := q.ScheduleBroadcast(ctx, b.ID, mulai, jumlah, userID, now)
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrBroadcastStatus
	}
	if b.AiTokenID.Valid {
		return q.SetujuiBroadcast(ctx, b.ID, userID, now)
	}
	return nil
}

func (s *BroadcastService) Jeda(ctx context.Context, id int64) error {
	return s.ubahStatus(ctx, id, []string{"terjadwal", "berjalan"}, "dijeda")
}

// Lanjutkan resumes a paused broadcast; one whose start time has not come yet
// goes back to waiting.
func (s *BroadcastService) Lanjutkan(ctx context.Context, id int64) error {
	b, err := s.q.GetBroadcast(ctx, id)
	if err != nil {
		return err
	}
	to := "berjalan"
	if b.MulaiAt.Valid && b.MulaiAt.Time.After(s.t()) {
		to = "terjadwal"
	}
	return s.ubahStatus(ctx, id, []string{"dijeda"}, to)
}

func (s *BroadcastService) Batalkan(ctx context.Context, id int64) error {
	now := s.t()
	return s.withTx(ctx, func(q *queries.Querier) error {
		n, err := q.SetBroadcastStatus(ctx, id, []string{"terjadwal", "berjalan", "dijeda"}, "dibatalkan", now)
		if err != nil {
			return err
		}
		if n == 0 {
			return ErrBroadcastStatus
		}
		_, err = q.CancelBroadcastAntre(ctx, id, "broadcast dibatalkan", now)
		return err
	})
}

// KirimUlangGagal queues the failed recipients again and restarts the broadcast.
func (s *BroadcastService) KirimUlangGagal(ctx context.Context, id int64) (int64, error) {
	now := s.t()
	var jumlah int64
	err := s.withTx(ctx, func(q *queries.Querier) error {
		b, err := q.GetBroadcast(ctx, id)
		if err != nil {
			return err
		}
		if b.Status == "draf" || b.Status == "dibatalkan" {
			return ErrBroadcastStatus
		}
		if jumlah, err = q.ResendBroadcastGagal(ctx, id, now); err != nil {
			return err
		}
		if jumlah > 0 && b.Status == "selesai" {
			_, err = q.SetBroadcastStatus(ctx, id, []string{"selesai"}, "berjalan", now)
		}
		return err
	})
	return jumlah, err
}

func (s *BroadcastService) ubahStatus(ctx context.Context, id int64, from []string, to string) error {
	n, err := s.q.SetBroadcastStatus(ctx, id, from, to, s.t())
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrBroadcastStatus
	}
	return nil
}

// --- Daftar & detail ----------------------------------------------------------------------

func fmtWIB(t sql.NullTime) string {
	if !t.Valid {
		return ""
	}
	return t.Time.In(wib).Format("2006-01-02 15:04")
}

func (s *BroadcastService) ringkas(b queries.Broadcast, per map[string]int64, dibalas int64, pembuat string) models.BroadcastRingkas {
	if per == nil {
		per = map[string]int64{}
	}
	return models.BroadcastRingkas{ID: b.ID, Judul: b.Judul, DeviceID: b.DeviceID, Status: b.Status, MediaJenis: b.MediaJenis,
		MulaiAt: fmtWIB(b.MulaiAt), CreatedAt: b.CreatedAt.In(wib).Format("2006-01-02 15:04"), SelesaiAt: fmtWIB(b.SelesaiAt),
		Pembuat: pembuat, Jumlah: b.JumlahPenerima, PerStatus: per, Dibalas: dibalas,
		AI: b.AiTokenID.Valid, Persetujuan: b.Persetujuan, RangkaianID: b.RangkaianID.Int64, LangkahKe: b.LangkahKe, JedaHari: b.JedaHari}
}

func (s *BroadcastService) Daftar(ctx context.Context) ([]models.BroadcastRingkas, error) {
	list, counts, dibalas, pembuat, err := s.q.ListBroadcasts(ctx, 100)
	if err != nil {
		return nil, err
	}
	out := make([]models.BroadcastRingkas, 0, len(list))
	for _, b := range list {
		out = append(out, s.ringkas(b, counts[b.ID], dibalas[b.ID], pembuat[b.ID]))
	}
	return out, nil
}

func (s *BroadcastService) Detail(ctx context.Context, id int64) (models.BroadcastDetail, error) {
	var d models.BroadcastDetail
	b, err := s.q.GetBroadcast(ctx, id)
	if err != nil {
		return d, err
	}
	per, dibalas, err := s.q.CountBroadcastPenerimaStatus(ctx, id)
	if err != nil {
		return d, err
	}
	d.BroadcastRingkas = s.ringkas(b, per, dibalas, "")
	_ = json.Unmarshal([]byte(b.Varian), &d.Varian)
	_ = json.Unmarshal([]byte(b.Filter), &d.Filter)
	if d.Varian == nil {
		d.Varian = []string{}
	}
	d.SertakanStop, d.KecualikanHari = b.SertakanStop == 1, b.KecualikanHari
	d.MediaNama, d.MediaMime, d.MediaUkuran = b.MediaNama, b.MediaMime, b.MediaUkuran
	if b.MulaiAt.Valid {
		d.MulaiInput = b.MulaiAt.Time.In(wib).Format("2006-01-02T15:04")
	}
	if err := s.lengkapiDetail(ctx, b, &d); err != nil {
		return d, err
	}
	return d, nil
}

// Penerima lists one page of the frozen recipients, by status and searched by
// name or number.
func (s *BroadcastService) Penerima(ctx context.Context, id int64, status, cari string, halaman int64) ([]models.BroadcastPenerima, int64, error) {
	if halaman < 1 {
		halaman = 1
	}
	const per = 50
	nama, nomor := kataCari(cari)
	rows, total, err := s.q.ListBroadcastPenerima(ctx, id, queries.BroadcastPenerimaFilter{Status: status, Nama: nama, Nomor: nomor}, per, (halaman-1)*per)
	if err != nil {
		return nil, 0, err
	}
	out := make([]models.BroadcastPenerima, 0, len(rows))
	for _, p := range rows {
		out = append(out, models.BroadcastPenerima{ID: p.ID, Phone: p.Phone, Nama: p.Nama, Program: p.Program, Jenis: p.Jenis,
			LeadID: p.LeadID.Int64, SantriID: p.SantriID.Int64, VarianKe: p.VarianKe, Status: p.Status, Alasan: p.Alasan,
			Percobaan: p.Percobaan, TerkirimAt: fmtWIB(p.TerkirimAt), DibalasAt: fmtWIB(p.DibalasAt)})
	}
	return out, total, nil
}

// --- Kirim tes ------------------------------------------------------------------------------

// KirimTes sends the first variant (with its attachment) to one number right
// away. It is not counted in the report.
func (s *BroadcastService) KirimTes(ctx context.Context, id int64, nomor, nama string, userID int64) (string, error) {
	phone := broadcastNomor(nomor)
	if phone == "" {
		return "", broadcastInvalid("nomor tes tidak valid")
	}
	if userID > 0 {
		if err := s.q.SimpanBroadcastNomorTes(ctx, userID, phone, s.t()); err != nil {
			return "", err
		}
	}
	return s.kirimTes(ctx, id, phone, nama)
}

func (s *BroadcastService) kirimTes(ctx context.Context, id int64, phone, nama string) (string, error) {
	b, err := s.q.GetBroadcast(ctx, id)
	if err != nil {
		return "", err
	}
	if err := cekMediaBisaDikirim(b); err != nil {
		return "", err
	}
	dev, ok := s.devices[b.DeviceID]
	if !ok {
		return "", ErrBroadcastNoDevice
	}
	var varian []string
	_ = json.Unmarshal([]byte(b.Varian), &varian)
	if len(varian) == 0 {
		varian = []string{""}
	}
	set, err := s.q.GetBroadcastPengaturan(ctx)
	if err != nil {
		return "", err
	}
	teksStop := ""
	if b.SertakanStop == 1 {
		teksStop = strings.TrimSpace(set.TeksStop)
	}
	// A test shows where each participant's own link goes.
	teks := strings.ReplaceAll(varian[0], broadcastLinkIjazah, s.LinkIjazah("contoh-link-pribadi-peserta"))
	isi := renderBroadcast(teks, nama, "", teksStop)
	var res GowaSendResult
	if b.MediaJenis != "" {
		data, err := os.ReadFile(filepath.Join(s.mediaDir, filepath.Base(b.MediaPath)))
		if err != nil {
			return "", broadcastInvalid("file lampiran tidak ditemukan")
		}
		res, err = dev.Gateway.SendMedia(ctx, GowaMediaRequest{DeviceID: dev.ID, Phone: phone, Caption: isi, Jenis: b.MediaJenis, NamaFile: b.MediaNama, Mime: b.MediaMime, Data: data})
		if err != nil {
			return "", err
		}
	} else {
		res, err = dev.Gateway.Send(ctx, GowaSendRequest{DeviceID: dev.ID, Phone: phone, Text: isi,
			IdempotencyKey: fmt.Sprintf("bct-%d-%d", id, s.now().UnixNano())})
		if err != nil {
			return "", err
		}
	}
	return res.State, nil
}

// --- Opt-out & balasan --------------------------------------------------------------------

func (s *BroadcastService) DaftarOptout(ctx context.Context) ([]models.BroadcastOptout, int64, error) {
	rows, total, err := s.q.ListBroadcastOptout(ctx, 200)
	if err != nil {
		return nil, 0, err
	}
	out := make([]models.BroadcastOptout, 0, len(rows))
	for _, o := range rows {
		out = append(out, models.BroadcastOptout{Phone: o.Phone, Sumber: o.Sumber, Alasan: o.Alasan, CreatedAt: o.CreatedAt.In(wib).Format("2006-01-02 15:04")})
	}
	return out, total, nil
}

func (s *BroadcastService) TambahOptout(ctx context.Context, nomor, alasan string, userID int64) error {
	phone := broadcastNomor(nomor)
	if phone == "" {
		return broadcastInvalid("nomor tidak valid")
	}
	alasan = strings.TrimSpace(alasan)
	if r := []rune(alasan); len(r) > 200 {
		alasan = string(r[:200])
	}
	_, err := s.q.AddBroadcastOptout(ctx, queries.BroadcastOptout{Phone: phone, Sumber: "manual", Alasan: alasan, DicatatOleh: sql0(userID), CreatedAt: s.t()})
	return err
}

func (s *BroadcastService) HapusOptout(ctx context.Context, nomor string) error {
	phone := broadcastNomor(nomor)
	if phone == "" {
		return broadcastInvalid("nomor tidak valid")
	}
	_, err := s.q.DeleteBroadcastOptout(ctx, phone)
	return err
}

// CatatBalasan records a reply from a number: it marks recent broadcasts as
// replied, and a STOP reply adds the number to the opt-out list. Returns
// whether the number opted out.
func (s *BroadcastService) CatatBalasan(ctx context.Context, nomor, isi string, at time.Time) (bool, error) {
	phone := broadcastNomor(nomor)
	if phone == "" {
		return false, nil
	}
	now := s.t()
	if at.IsZero() || at.After(now) {
		at = now
	}
	if _, err := s.q.MarkBroadcastDibalas(ctx, phone, at.Add(-broadcastBalasanHari*24*time.Hour), at.UTC().Truncate(time.Second)); err != nil {
		return false, err
	}
	if _, err := s.q.MarkBroadcastRangkaianDibalas(ctx, phone, at.UTC().Truncate(time.Second)); err != nil {
		return false, err
	}
	if !IsLeadStopRequest(isi) {
		return false, nil
	}
	_, err := s.q.AddBroadcastOptout(ctx, queries.BroadcastOptout{Phone: phone, Sumber: "balasan", Alasan: "membalas permintaan berhenti", CreatedAt: now})
	return err == nil, err
}

// --- Worker --------------------------------------------------------------------------------

// Tick runs one round of the sender: start due broadcasts, recover stuck
// rows, send at most one message per device whose random gap has passed,
// confirm uncertain sends, then close finished broadcasts.
func (s *BroadcastService) Tick(ctx context.Context) error {
	if !s.tick.TryLock() {
		return nil
	}
	defer s.tick.Unlock()
	now := s.t()
	if _, err := s.q.StartDueBroadcasts(ctx, now); err != nil {
		return err
	}
	if err := s.pulihkanMacet(ctx, now); err != nil {
		return err
	}
	if err := s.rilisLangkah(ctx, now); err != nil {
		return err
	}
	set, err := s.q.GetBroadcastPengaturan(ctx)
	if err != nil {
		return err
	}
	devices, err := s.q.BroadcastDevicesWithWork(ctx, now)
	if err != nil {
		return err
	}
	for _, id := range devices {
		dev, ok := s.devices[id]
		if !ok {
			continue
		}
		if err := s.kirimSatu(ctx, dev, set, now); err != nil {
			log.Printf("broadcast: device %s: %v", id, err)
		}
	}
	for _, id := range s.urutan {
		s.pastikan(ctx, s.devices[id], now)
	}
	_, err = s.q.FinishBroadcasts(ctx, now)
	return err
}

func jamWIB(day time.Time, hhmm string) time.Time {
	t, err := time.ParseInLocation("15:04", hhmm, wib)
	if err != nil {
		return day
	}
	return time.Date(day.Year(), day.Month(), day.Day(), t.Hour(), t.Minute(), 0, 0, wib)
}

// offsetDetik is a stable pseudo-random number in [0, n) for a key, so the
// first message of a day or of a broadcast does not land on a round minute.
func offsetDetik(key string, n int64) int64 {
	if n <= 1 {
		return 0
	}
	h := fnv.New64a()
	_, _ = h.Write([]byte(key))
	return int64(h.Sum64() % uint64(n))
}

func (s *BroadcastService) deviceSiap(ctx context.Context, dev BroadcastDevice, now time.Time) bool {
	s.mu.Lock()
	c, ok := s.siap[dev.ID]
	s.mu.Unlock()
	if ok && now.Sub(c.at) < time.Minute {
		return c.ok
	}
	siap, err := dev.Gateway.DeviceReady(ctx, dev.ID)
	if err != nil {
		siap = false
	}
	s.mu.Lock()
	s.siap[dev.ID] = broadcastSiapCache{ok: siap, at: now}
	s.mu.Unlock()
	return siap
}

func (s *BroadcastService) kirimSatu(ctx context.Context, dev BroadcastDevice, set queries.BroadcastPengaturan, now time.Time) error {
	hari := now.In(wib)
	buka, tutup := jamWIB(hari, set.JamMulai), jamWIB(hari, set.JamSelesai)
	if now.Before(buka) || !now.Before(tutup) {
		return nil
	}
	awal := awalHariWIB(now)
	n, err := s.q.CountBroadcastAttemptsSince(ctx, dev.ID, awal)
	if err != nil {
		return err
	}
	if n >= set.BatasHarian {
		return nil
	}
	p, err := s.q.NextBroadcastPenerima(ctx, dev.ID, now)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	b, err := s.q.GetBroadcast(ctx, p.BroadcastID)
	if err != nil {
		return err
	}
	jatuh := buka.Add(time.Duration(offsetDetik(dev.ID+hari.Format("20060102"), set.JedaMaxDetik)) * time.Second)
	if lastAt, jeda, ok, err := s.q.LastBroadcastAttempt(ctx, dev.ID); err != nil {
		return err
	} else if ok && !lastAt.Before(buka) {
		jatuh = lastAt.Add(time.Duration(jeda) * time.Second)
	}
	if b.MulaiAt.Valid {
		if m := b.MulaiAt.Time.Add(time.Duration(offsetDetik(fmt.Sprint("bc", b.ID), 60)) * time.Second); m.After(jatuh) {
			jatuh = m
		}
	}
	if now.Before(jatuh) {
		return nil
	}
	if alasan, err := s.harusDilewati(ctx, p); err != nil {
		return err
	} else if alasan != "" {
		return s.q.SetBroadcastPenerimaHasil(ctx, queries.BroadcastHasilParams{ID: p.ID, Status: "dilewati", Alasan: alasan, Now: now})
	}
	if !s.deviceSiap(ctx, dev, now) {
		return nil
	}
	jeda := set.JedaMinDetik
	if set.JedaMaxDetik > set.JedaMinDetik {
		jeda += s.acak(set.JedaMaxDetik - set.JedaMinDetik + 1)
	}
	if c, err := s.q.ClaimBroadcastPenerima(ctx, p.ID, jeda, now); err != nil || c == 0 {
		return err
	}
	p, err = s.q.GetBroadcastPenerima(ctx, p.ID)
	if err != nil {
		return err
	}
	return s.kirim(ctx, dev, b, p, now)
}

func (s *BroadcastService) harusDilewati(ctx context.Context, p queries.BroadcastPenerima) (string, error) {
	out, err := s.q.IsBroadcastOptout(ctx, p.Phone)
	if err != nil {
		return "", err
	}
	if out {
		return "nomor minta berhenti menerima broadcast", nil
	}
	if p.LeadID.Valid {
		blok, err := s.q.BroadcastKontakLeadDiblokir(ctx, p.LeadID.Int64)
		if err != nil {
			return "", err
		}
		if blok {
			return "lead minta tidak dihubungi", nil
		}
	} else {
		// Santri, participants, and imported contacts carry no lead id, but the
		// same person may have asked CS not to be contacted since scheduling.
		blokir, err := s.q.BroadcastNomorDiblokirLead(ctx)
		if err != nil {
			return "", err
		}
		for _, raw := range blokir {
			if broadcastNomor(raw) == p.Phone {
				return "nomor ini minta tidak dihubungi", nil
			}
		}
	}
	return s.berhentiRangkaian(ctx, p)
}

func (s *BroadcastService) kirim(ctx context.Context, dev BroadcastDevice, b queries.Broadcast, p queries.BroadcastPenerima, now time.Time) error {
	hasil := queries.BroadcastHasilParams{ID: p.ID, Now: now}
	sendCtx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	var res GowaSendResult
	var err error
	media := b.MediaJenis != ""
	if media {
		data, rerr := os.ReadFile(filepath.Join(s.mediaDir, filepath.Base(b.MediaPath)))
		if rerr != nil {
			hasil.Status, hasil.Alasan = "gagal", "file lampiran tidak ditemukan"
			return s.q.SetBroadcastPenerimaHasil(ctx, hasil)
		}
		res, err = dev.Gateway.SendMedia(sendCtx, GowaMediaRequest{DeviceID: dev.ID, Phone: p.Phone, Caption: p.Isi, Jenis: b.MediaJenis, NamaFile: b.MediaNama, Mime: b.MediaMime, Data: data})
	} else {
		res, err = dev.Gateway.Send(sendCtx, GowaSendRequest{DeviceID: dev.ID, Phone: p.Phone, Text: p.Isi, IdempotencyKey: p.Kunci})
	}
	if err == nil {
		hasil.RequestID, hasil.WaMessageID = res.RequestID, res.MessageID
		hasil.TerkirimAt = sql.NullTime{Time: now, Valid: true}
		if res.State == "SENT" {
			hasil.Status = "terkirim"
		} else {
			hasil.Status, hasil.Alasan = "tidak_pasti", "GOWA belum memastikan pesan terkirim"
		}
		if err := s.q.SetBroadcastPenerimaHasil(ctx, hasil); err != nil {
			return err
		}
		s.catatLead(ctx, b, p, now)
		return nil
	}
	var apiErr *GowaAPIError
	switch {
	case errors.As(err, &apiErr) && apiErr.Status == http.StatusUnauthorized:
		// The key was refused: nothing went out. Pause so someone fixes the key.
		if rerr := s.q.RequeueBroadcastPenerima(ctx, p.ID, "API key GOWA ditolak, broadcast dijeda", now); rerr != nil {
			return rerr
		}
		_, rerr := s.q.SetBroadcastStatus(ctx, b.ID, []string{"berjalan"}, "dijeda", now)
		return rerr
	case errors.As(err, &apiErr) && apiErr.Code == "IDEMPOTENCY_CONFLICT":
		hasil.Status, hasil.Alasan = "tidak_pasti", "kunci kirim bentrok di GOWA, cek manual"
		hasil.TerkirimAt = sql.NullTime{Time: now, Valid: true}
	case errors.As(err, &apiErr) && apiErr.Permanent:
		hasil.Status, hasil.Alasan = "gagal", ringkasError(apiErr)
	case errors.As(err, &apiErr) && apiErr.Retryable:
		return s.q.RequeueBroadcastPenerima(ctx, p.ID, "dicoba lagi: "+ringkasError(apiErr), now)
	case !media && p.Percobaan < broadcastSisaUlang:
		// Ambiguous text send: replay later with the same Idempotency-Key.
		return s.q.RequeueBroadcastPenerima(ctx, p.ID, "belum pasti, dicoba lagi: "+ringkasError(err), now)
	default:
		hasil.Status, hasil.Alasan = "tidak_pasti", "hasil kirim tidak pasti, cek chat sebelum kirim ulang: "+ringkasError(err)
		hasil.TerkirimAt = sql.NullTime{Time: now, Valid: true}
	}
	return s.q.SetBroadcastPenerimaHasil(ctx, hasil)
}

func ringkasError(err error) string {
	msg := err.Error()
	if r := []rune(msg); len(r) > 200 {
		msg = string(r[:200])
	}
	return msg
}

// catatLead writes a "broadcast.sent" event on the lead timeline.
func (s *BroadcastService) catatLead(ctx context.Context, b queries.Broadcast, p queries.BroadcastPenerima, now time.Time) {
	if !p.LeadID.Valid {
		return
	}
	err := writeLeadEvent(ctx, s.q, p.LeadID.Int64, fmt.Sprintf("broadcast:%d:%d", b.ID, p.ID), "broadcast.sent", "system",
		map[string]any{"broadcast_id": b.ID, "judul": b.Judul, "varian_ke": p.VarianKe, "device_id": b.DeviceID}, now)
	if err != nil && !strings.Contains(err.Error(), "UNIQUE") {
		log.Printf("broadcast: event lead %d: %v", p.LeadID.Int64, err)
	}
}

// pulihkanMacet handles rows left in 'mengirim' (a crash mid-send): text is
// replayed with the same key, media is marked uncertain.
func (s *BroadcastService) pulihkanMacet(ctx context.Context, now time.Time) error {
	rows, err := s.q.ListBroadcastMacet(ctx, now.Add(-broadcastMacetSetelah))
	if err != nil {
		return err
	}
	for _, p := range rows {
		b, err := s.q.GetBroadcast(ctx, p.BroadcastID)
		if err != nil {
			return err
		}
		if b.MediaJenis == "" && p.Percobaan < broadcastSisaUlang {
			err = s.q.RequeueBroadcastPenerima(ctx, p.ID, "dilanjutkan setelah proses kirim terhenti", now)
		} else {
			err = s.q.SetBroadcastPenerimaHasil(ctx, queries.BroadcastHasilParams{ID: p.ID, Status: "tidak_pasti",
				Alasan: "proses kirim terhenti, cek chat sebelum kirim ulang", TerkirimAt: sql.NullTime{Time: now, Valid: true}, Now: now})
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// pastikan asks GOWA for the final state of a few uncertain text sends.
func (s *BroadcastService) pastikan(ctx context.Context, dev BroadcastDevice, now time.Time) {
	rows, err := s.q.ListBroadcastBelumPasti(ctx, dev.ID, now.Add(-24*time.Hour), now.Add(-time.Minute), 2)
	if err != nil {
		return
	}
	for _, p := range rows {
		res, err := dev.Gateway.RequestState(ctx, p.RequestID)
		var apiErr *GowaAPIError
		switch {
		case err == nil && res.State == "SENT":
			_ = s.q.SetBroadcastPenerimaHasil(ctx, queries.BroadcastHasilParams{ID: p.ID, Status: "terkirim", RequestID: p.RequestID,
				WaMessageID: res.MessageID, TerkirimAt: p.TerkirimAt, Now: now})
		case err == nil && res.State == "FAILED", errors.As(err, &apiErr) && apiErr.Permanent && apiErr.Status != http.StatusNotFound:
			_ = s.q.SetBroadcastPenerimaHasil(ctx, queries.BroadcastHasilParams{ID: p.ID, Status: "gagal", RequestID: p.RequestID,
				Alasan: "GOWA melaporkan pesan gagal", Now: now})
		default:
			_ = s.q.TouchBroadcastPenerima(ctx, p.ID, now)
		}
	}
}

// sql0 turns an id into a nullable column value (0 = NULL).
func sql0(id int64) sql.NullInt64 { return sql.NullInt64{Int64: id, Valid: id > 0} }

// BroadcastBalasan is the part of the broadcast service that inbound message
// handlers (Sapa webhook, CS AI bridge) call for every reply they receive.
type BroadcastBalasan interface {
	CatatBalasan(ctx context.Context, nomor, isi string, at time.Time) (bool, error)
}

// TerimaWebhook handles GOWA "message" events of broadcast devices: a reply
// marks the broadcast as replied, and STOP opts the number out. Returns a
// short note for the response.
func (s *BroadcastService) TerimaWebhook(ctx context.Context, raw []byte) (string, error) {
	var ev gowaWebhook
	if err := json.Unmarshal(raw, &ev); err != nil {
		return "JSON tidak valid", nil
	}
	if ev.Event != "message" {
		return "bukan event pesan", nil
	}
	if ev.SessionID != "" {
		if _, ok := s.devices[ev.SessionID]; !ok {
			return "bukan device broadcast", nil
		}
	}
	var m gowaMessage
	if err := json.Unmarshal(ev.Payload, &m); err != nil {
		return "payload tidak valid", nil
	}
	if m.IsFromMe || !strings.HasSuffix(m.ChatID, "@s.whatsapp.net") {
		return "bukan balasan pribadi", nil
	}
	waktu := s.t()
	if t, err := time.Parse(time.RFC3339, m.Timestamp); err == nil {
		waktu = t.UTC()
	}
	stop, err := s.CatatBalasan(ctx, m.ChatID, gowaText(m), waktu)
	if err != nil {
		return "", err
	}
	if stop {
		return "nomor berhenti menerima broadcast", nil
	}
	return "balasan dicatat", nil
}
