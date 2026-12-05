package services

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/maulanashalihin/laju-go/app/models"
	"github.com/maulanashalihin/laju-go/app/queries"
)

// Todo Admin Kelas (PRD riayah Admin Kelas, section 7.6): one list of
// everything that needs a person, built from data rather than typed in.

const (
	TodoIzin       = "izin"
	TodoPesan      = "pesan"
	TodoKirim      = "kirim"
	TodoRapor      = "rapor"
	TodoAlpa       = "alpa"
	TodoTemuan     = "temuan"
	TodoDataKurang = "data_kurang"

	todoTanganiSelama = 15 * time.Minute
)

// todoUrutan is the order of T-01.
var todoUrutan = []struct{ jenis, judul string }{
	{TodoIzin, "Usulan izin"},
	{TodoPesan, "Pesan perlu dibalas"},
	{TodoKirim, "Kirim gagal / tidak pasti"},
	{TodoRapor, "Rapor belum terkirim"},
	{TodoAlpa, "Tindak lanjut alpa"},
	{TodoTemuan, "Temuan AI berisiko"},
	{TodoDataKurang, "Data kurang"},
}

var ErrTodoSedangDitangani = errors.New("percakapan ini sedang ditangani Admin lain")

type TodoAdminKelasService struct {
	q      *queries.Querier
	riayah *RiayahSantriService
	outbox *AdminKelasOutboxService
	rapor  *RaporService
	now    func() time.Time

	// The menu badge loads on every page; it reuses a count this recent.
	jumlahMu     sync.Mutex
	jumlah       models.TodoRingkasan
	jumlahSampai time.Time
}

const todoJumlahTTL = 45 * time.Second

func NewTodoAdminKelasService(q *queries.Querier, riayah *RiayahSantriService, outbox *AdminKelasOutboxService) *TodoAdminKelasService {
	return &TodoAdminKelasService{q: q, riayah: riayah, outbox: outbox, now: time.Now}
}

func todoSejak(t time.Time, now time.Time) (string, int64) {
	if t.IsZero() {
		return "", 0
	}
	m := int64(now.Sub(t) / time.Minute)
	if m < 0 {
		m = 0
	}
	return t.In(wib).Format("2006-01-02 15:04"), m
}

// Kumpulkan builds the task list without the number's live status, so the
// menu badge never waits on GOWA.
// SetRapor adds the monthly report card and "Rapor belum terkirim" tasks.
func (s *TodoAdminKelasService) SetRapor(r *RaporService) { s.rapor = r }

// todoBatas caps one list so the page stays workable.
const todoBatas = 200

func (s *TodoAdminKelasService) Kumpulkan(ctx context.Context, actorID int64) ([]models.TodoBagian, models.TodoRingkasan, error) {
	now := s.now()
	hariIni := now.In(wib).Format("2006-01-02")
	per := map[string][]models.TodoItem{}

	izin, err := s.q.ListIzinUsulanTerbuka(ctx)
	if err != nil {
		return nil, models.TodoRingkasan{}, err
	}
	for _, r := range izin {
		sejak, umur := todoSejak(r.CreatedAt, now)
		per[TodoIzin] = append(per[TodoIzin], models.TodoItem{
			Jenis: TodoIzin, ID: r.ID, SantriID: r.SantriID, SantriNama: r.SantriNama, KelasID: r.KelasID, NamaKelas: r.NamaKelas, GuruNama: r.GuruNama,
			Judul: fmt.Sprintf("Pertemuan %s pukul %s", pengingatTanggal(r.Tanggal), strings.ReplaceAll(strings.TrimSpace(r.JamMulai), ":", ".")),
			Isi:   r.Kutipan, Sejak: sejak, UmurMenit: umur, StatusUsulan: r.StatusUsulan, HariIni: r.Tanggal == hariIni,
			Href: fmt.Sprintf("/app/sapa-mahasantri?tab=kotak-masuk&santri=%d", r.SantriID),
		})
	}
	// Today's meetings first (T-01); the query already orders by date.
	sort.SliceStable(per[TodoIzin], func(i, j int) bool { return per[TodoIzin][i].HariIni && !per[TodoIzin][j].HariIni })

	pesan, err := s.q.ListTodoPesanPerluDibalas(ctx)
	if err != nil {
		return nil, models.TodoRingkasan{}, err
	}
	for _, r := range pesan {
		var sejak string
		var umur int64
		if r.MasukTerakhirAt.Valid {
			sejak, umur = todoSejak(r.MasukTerakhirAt.Time, now)
		}
		it := models.TodoItem{
			Jenis: TodoPesan, ID: r.SantriID, SantriID: r.SantriID, SantriNama: r.SantriNama, KelasID: r.KelasID, NamaKelas: r.NamaKelas, GuruNama: r.GuruNama,
			Judul: "Santri menunggu balasan", Isi: r.PesanTerakhir, Sejak: sejak, UmurMenit: umur,
			Href: fmt.Sprintf("/app/sapa-mahasantri?tab=kotak-masuk&santri=%d", r.SantriID),
		}
		if r.DitanganiSampai.Valid && r.DitanganiSampai.Time.After(now) && r.DitanganiOleh > 0 {
			it.Ditangani, it.DitanganiSaya = r.DitanganiNama, r.DitanganiOleh == actorID
		}
		per[TodoPesan] = append(per[TodoPesan], it)
	}

	kirim, err := s.q.ListTodoKirimMasalah(ctx)
	if err != nil {
		return nil, models.TodoRingkasan{}, err
	}
	for _, r := range kirim {
		sejak, umur := todoSejak(r.UpdatedAt, now)
		judul := map[string]string{"sapa": "Sapaan", "pengingat_kelas": "Pengingat kelas", "balasan_admin": "Balasan Admin", "rapor": "Rapor bulanan"}[r.Purpose]
		if judul == "" {
			judul = r.Purpose
		}
		if r.Status == "uncertain" {
			judul += " tidak pasti terkirim"
		} else {
			judul += " gagal terkirim"
		}
		per[TodoKirim] = append(per[TodoKirim], models.TodoItem{
			Jenis: TodoKirim, ID: r.ID, SantriID: r.SantriID, SantriNama: r.SantriNama, KelasID: r.KelasID, NamaKelas: r.NamaKelas, GuruNama: r.GuruNama,
			Judul: judul, Isi: sapaPotong(r.Body, 200) + "\n— " + sapaPotong(strings.TrimPrefix(r.LastError, akBelumPasti), 200), Sejak: sejak, UmurMenit: umur,
			BisaKirimUlang: r.Purpose != "sapa",
			Href:           fmt.Sprintf("/app/sapa-mahasantri?tab=kotak-masuk&santri=%d", r.SantriID),
		})
	}

	if s.rapor != nil {
		belum, periode, err := s.rapor.TodoBelum(ctx, todoBatas)
		if err != nil {
			return nil, models.TodoRingkasan{}, err
		}
		for _, r := range belum {
			per[TodoRapor] = append(per[TodoRapor], models.TodoItem{
				Jenis: TodoRapor, ID: r.ID, SantriID: r.ID, SantriNama: r.Nama, KelasID: r.KelasID, NamaKelas: r.NamaKelas, GuruNama: r.GuruNama,
				Judul: "Rapor " + raporPeriodeNama(periode) + " belum terkirim",
				Isi:   "Lewat tanggal " + fmt.Sprint(raporSebarSampai) + " dan belum diantrekan.",
				Href:  fmt.Sprintf("/app/riayah/santri/%d/rapor?periode=%s", r.ID, periode),
			})
		}
	}

	var cakupan models.RiayahRingkasan
	if s.riayah != nil {
		alpa, _, rr, err := s.riayah.ListTindakLanjutAlpaRingkasan(now.In(wib))
		cakupan = rr
		if err != nil {
			return nil, models.TodoRingkasan{}, err
		}
		for _, r := range alpa {
			it := models.TodoItem{
				Jenis: TodoAlpa, ID: r.ID, SantriID: r.ID, SantriNama: r.Nama, KelasID: r.KelasID, NamaKelas: r.NamaKelas, GuruNama: r.GuruNama,
				Judul: "Alpa berturut-turut", Href: "/app/kelas/tindak-lanjut-alpa",
			}
			if t := r.TindakLanjutAlpa; t != nil {
				it.Judul = fmt.Sprintf("Alpa %d kali berturut-turut", t.AlpaBeruntun)
				if tgl, err := time.ParseInLocation("2006-01-02", t.AlpaTerakhir, wib); err == nil {
					it.Sejak, it.UmurMenit = todoSejak(tgl, now)
				}
			}
			per[TodoAlpa] = append(per[TodoAlpa], it)
		}
	}

	temuan, err := s.q.ListTodoTemuanAI(ctx)
	if err != nil {
		return nil, models.TodoRingkasan{}, err
	}
	for _, r := range temuan {
		sejak, umur := todoSejak(r.CreatedAt, now)
		per[TodoTemuan] = append(per[TodoTemuan], models.TodoItem{
			Jenis: TodoTemuan, ID: r.ID, SantriID: r.SantriID, SantriNama: r.SantriNama, KelasID: r.KelasID, NamaKelas: r.NamaKelas, GuruNama: r.GuruNama,
			Judul: "Perlu tindak lanjut dari analisis percakapan", Isi: r.Ringkasan, Sejak: sejak, UmurMenit: umur,
			Href: "/app/sapa-mahasantri?tab=temuan",
		})
	}

	kurang, err := s.dataKurang(ctx)
	if err != nil {
		return nil, models.TodoRingkasan{}, err
	}
	per[TodoDataKurang] = kurang

	var bagian []models.TodoBagian
	rk := models.TodoRingkasan{PerJenis: map[string]int{}, KontakTercakup: cakupan.KontakTercakup, SantriAktif: cakupan.TotalSantri,
		CakupanKontakPersen: cakupan.CakupanKontakPersen, CakupanKontakHari: cakupan.CakupanKontakHari}
	for _, u := range todoUrutan {
		items := per[u.jenis]
		if items == nil {
			items = []models.TodoItem{}
		}
		bagian = append(bagian, models.TodoBagian{Jenis: u.jenis, Judul: u.judul, Items: items})
		n := len(items)
		if u.jenis == TodoDataKurang {
			n = 0
			for _, it := range items {
				n += int(it.Jumlah)
			}
		}
		rk.PerJenis[u.jenis] = n
		rk.Total += n
		for _, it := range items {
			if u.jenis != TodoDataKurang && it.UmurMenit > rk.TertuaMenit {
				rk.TertuaMenit, rk.TertuaJudul = it.UmurMenit, u.judul+": "+it.SantriNama
			}
		}
	}
	return bagian, rk, nil
}

// dataKurang groups missing data per kind (T-04), not one row per santri.
func (s *TodoAdminKelasService) dataKurang(ctx context.Context) ([]models.TodoItem, error) {
	var out []models.TodoItem
	santri, err := s.q.ListSantriAktifNoWA(ctx)
	if err != nil {
		return nil, err
	}
	var tanpaWA int64
	for _, r := range santri {
		if NormalizeLeadPhone(r.NoWa) == "" {
			tanpaWA++
		}
	}
	if tanpaWA > 0 {
		out = append(out, models.TodoItem{Jenis: TodoDataKurang, Judul: "Santri aktif tanpa nomor WA yang valid", Isi: "Pengingat dan sapaan tidak bisa dikirim.", Jumlah: tanpaWA, Href: "/app/perlu-dilengkapi"})
	}
	kelas, err := s.q.ListKelasDataKurangPengingat(ctx, "semua")
	if err != nil {
		return nil, err
	}
	var tanpaLink, tanpaJadwal []string
	for _, k := range kelas {
		if strings.Contains(k.Alasan, "link_zoom") {
			tanpaLink = append(tanpaLink, k.NamaKelas)
		}
		if strings.Contains(k.Alasan, "jadwal") {
			tanpaJadwal = append(tanpaJadwal, k.NamaKelas)
		}
	}
	if len(tanpaLink) > 0 {
		out = append(out, models.TodoItem{Jenis: TodoDataKurang, Judul: "Kelas tanpa link Zoom", Isi: todoDaftarNama(tanpaLink), Jumlah: int64(len(tanpaLink)), Href: "/app/sapa-mahasantri?tab=pengingat"})
	}
	if len(tanpaJadwal) > 0 {
		out = append(out, models.TodoItem{Jenis: TodoDataKurang, Judul: "Kelas tanpa jadwal rutin", Isi: todoDaftarNama(tanpaJadwal), Jumlah: int64(len(tanpaJadwal)), Href: "/app/sapa-mahasantri?tab=pengingat"})
	}
	return out, nil
}

func todoDaftarNama(nama []string) string {
	if len(nama) > 8 {
		return strings.Join(nama[:8], ", ") + fmt.Sprintf(", dan %d lainnya", len(nama)-8)
	}
	return strings.Join(nama, ", ")
}

// Halaman adds the number's status (T-05) to the task list.
// Jumlah is the badge count, rebuilt at most every todoJumlahTTL. Halaman
// refreshes it, so the badge follows actions taken on the Todo page.
func (s *TodoAdminKelasService) Jumlah(ctx context.Context, actorID int64) (models.TodoRingkasan, error) {
	s.jumlahMu.Lock()
	if time.Now().Before(s.jumlahSampai) {
		rk := s.jumlah
		s.jumlahMu.Unlock()
		return rk, nil
	}
	s.jumlahMu.Unlock()
	_, rk, err := s.Kumpulkan(ctx, actorID)
	if err != nil {
		return rk, err
	}
	s.simpanJumlah(rk)
	return rk, nil
}

func (s *TodoAdminKelasService) simpanJumlah(rk models.TodoRingkasan) {
	s.jumlahMu.Lock()
	s.jumlah, s.jumlahSampai = rk, time.Now().Add(todoJumlahTTL)
	s.jumlahMu.Unlock()
}

func (s *TodoAdminKelasService) Halaman(ctx context.Context, actorID int64) (models.TodoHalaman, error) {
	bagian, rk, err := s.Kumpulkan(ctx, actorID)
	if err == nil {
		s.simpanJumlah(rk)
	}
	if err != nil {
		return models.TodoHalaman{}, err
	}
	h := models.TodoHalaman{Bagian: bagian, Ringkasan: rk}
	if s.rapor != nil {
		r, err := s.rapor.Ringkasan(ctx)
		if err != nil {
			return h, err
		}
		h.Rapor = &r
	}
	if s.outbox != nil {
		if h.Status, err = s.outbox.Status(ctx); err != nil {
			return h, err
		}
	}
	return h, nil
}

// Tangani marks a thread as being handled by actorID for 15 minutes (T-03).
func (s *TodoAdminKelasService) Tangani(ctx context.Context, actorID, santriID int64) error {
	now := s.now().UTC()
	n, err := s.q.TanganiSapaPercakapan(ctx, queries.TanganiSapaPercakapanParams{
		Oleh: sql.NullInt64{Int64: actorID, Valid: actorID > 0}, Sampai: sql.NullTime{Time: now.Add(todoTanganiSelama), Valid: true},
		SantriID: santriID, Now: sql.NullTime{Time: now, Valid: true},
	})
	if err != nil {
		return err
	}
	if n == 0 {
		if _, err := s.q.GetSapaPercakapan(ctx, santriID); errors.Is(err, sql.ErrNoRows) {
			return ErrSapaTidakAda
		}
		return ErrTodoSedangDitangani
	}
	return nil
}

// pengingatTanggal formats "2026-12-06" as "Sabtu, 6 Desember".
func pengingatTanggal(tanggal string) string {
	t, err := time.ParseInLocation("2006-01-02", tanggal, wib)
	if err != nil {
		return tanggal
	}
	return fmt.Sprintf("%s, %d %s", pengingatNamaHari[t.Weekday()], t.Day(), namaBulanID[t.Month()-1])
}
