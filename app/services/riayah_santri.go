package services

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/maulanashalihin/laju-go/app/models"
	"github.com/maulanashalihin/laju-go/app/queries"
)

// Ambang penanda riayah (disepakati dengan pengguna).
const (
	riayahJendelaHari        = 30
	riayahMinPertemuan       = 3
	riayahBatasPersenHadir   = 70.0
	riayahAlpaBerturut       = 2
	riayahProgresMacetJumlah = 4
	riayahBelumDisapaHari    = 45 // K-02: kontak Admin Kelas (sapaan, rapor, percakapan)
	riayahPesanRaporMinimal  = 20 // karakter; pesan pribadi guru wajib di rapor
	riayahPeriodeRaporOpsi   = 6
)

// Media kontak yang diterima.
var riayahMediaKontak = map[string]string{
	"wa":         "WhatsApp",
	"telepon":    "telepon",
	"tatap_muka": "tatap muka",
	"lainnya":    "lainnya",
}

// ZonaWaktuRiayah dipakai untuk menentukan "hari ini" (Indonesia tidak
// memakai DST, jadi zona tetap sudah akurat). Server bisa berjalan di UTC.
var ZonaWaktuRiayah = time.FixedZone("WIB", 7*3600)

// HariIniRiayah mengembalikan waktu sekarang dalam zona WIB.
func HariIniRiayah() time.Time {
	return time.Now().In(ZonaWaktuRiayah)
}

var ErrRiayahAksesDitolak = errors.New("anda tidak memiliki akses ke santri ini")

type RiayahSantriService struct {
	querier *queries.Querier
	// Jumlah antrian tindak lanjut alpa untuk badge menu Admin Kelas.
	jumlahAlpa jumlahAlpaCache
}

func NewRiayahSantriService(querier *queries.Querier) *RiayahSantriService {
	return &RiayahSantriService{querier: querier}
}

func guruScope(guruID *int64) interface{} {
	if guruID == nil {
		return nil
	}
	return *guruID
}

// ListPerhatian mengembalikan santri dalam cakupan viewer, diurutkan dari yang
// paling perlu diperhatikan.
func (s *RiayahSantriService) ListPerhatian(viewer models.RiayahViewer, today time.Time) ([]models.RiayahSantriItem, models.RiayahRingkasan, error) {
	ctx := context.Background()
	scope := guruScope(viewer.GuruID)

	santriRows, err := s.querier.ListSantriRiayahScope(ctx, scope)
	if err != nil {
		return nil, models.RiayahRingkasan{}, err
	}
	absensiRows, err := s.querier.ListAbsensiTerakhirRiayah(ctx, scope)
	if err != nil {
		return nil, models.RiayahRingkasan{}, err
	}
	alpaRuns, err := s.querier.ListRiayahAlpaRuns(ctx, scope)
	if err != nil {
		return nil, models.RiayahRingkasan{}, err
	}
	alpaRunBySantri := make(map[int64]queries.RiayahAlpaRun, len(alpaRuns))
	for _, run := range alpaRuns {
		alpaRunBySantri[run.SantriID] = run
	}
	sejak := today.AddDate(0, 0, -riayahJendelaHari).Format("2006-01-02")
	rekapRows, err := s.querier.RekapKehadiranRiayahSejak(ctx, queries.RekapKehadiranRiayahSejakParams{Sejak: sejak, GuruID: scope})
	if err != nil {
		return nil, models.RiayahRingkasan{}, err
	}

	kontakRows, err := s.querier.ListKontakTerakhirRiayah(ctx, scope)
	if err != nil {
		return nil, models.RiayahRingkasan{}, err
	}
	kontakBySantri := make(map[int64]string, len(kontakRows))
	for _, row := range kontakRows {
		kontakBySantri[row.SantriID] = row.KontakTerakhir
	}
	tindakLanjutRows, err := s.querier.ListKontakTindakLanjutTerakhir(ctx, scope)
	if err != nil {
		return nil, models.RiayahRingkasan{}, err
	}
	tindakLanjutBySantri := make(map[int64]queries.ListKontakTindakLanjutTerakhirRow, len(tindakLanjutRows))
	for _, row := range tindakLanjutRows {
		tindakLanjutBySantri[row.SantriID] = row
	}
	raporPeriode := periodeBulanLalu(today)
	raporRows, err := s.querier.ListSantriRaporTerkirimPeriode(ctx, queries.ListSantriRaporTerkirimPeriodeParams{Periode: raporPeriode, GuruID: scope})
	if err != nil {
		return nil, models.RiayahRingkasan{}, err
	}
	raporTerkirim := make(map[int64]bool, len(raporRows))
	for _, id := range raporRows {
		raporTerkirim[id] = true
	}

	absensiBySantri := make(map[int64][]queries.ListAbsensiTerakhirRiayahRow, len(santriRows))
	for _, row := range absensiRows {
		absensiBySantri[row.SantriID] = append(absensiBySantri[row.SantriID], row)
	}
	type rekap struct{ total, hadir int64 }
	rekapBySantri := make(map[int64]rekap, len(rekapRows))
	for _, row := range rekapRows {
		hadir := int64(0)
		if row.TotalHadir.Valid {
			hadir = int64(row.TotalHadir.Float64)
		}
		rekapBySantri[row.SantriID] = rekap{total: row.Total, hadir: hadir}
	}

	items := make([]models.RiayahSantriItem, 0, len(santriRows))
	ringkasan := models.RiayahRingkasan{TotalSantri: len(santriRows), RaporPeriode: raporPeriode, CakupanKontakHari: riayahBelumDisapaHari}

	for _, row := range santriRows {
		absen := absensiBySantri[row.ID]
		r := rekapBySantri[row.ID]
		item := models.RiayahSantriItem{
			ID:               row.ID,
			Nama:             row.Nama,
			IDMahasantri:     row.IDMahasantri,
			NoWa:             row.NoWa,
			KelasID:          row.KelasID,
			NamaKelas:        row.NamaKelas,
			Level:            row.Level,
			Jadwal:           row.Jadwal,
			GuruNama:         row.GuruNama,
			TotalPertemuan30: r.total,
		}
		if r.total > 0 {
			persen := float64(r.hadir) / float64(r.total) * 100
			item.PersenHadir30 = &persen
		}
		for _, a := range absen {
			if a.BatasMateri != "" {
				item.BatasMateriTerakhir = a.BatasMateri
				break
			}
		}
		item.KontakTerakhir = kontakBySantri[row.ID]
		item.RaporTerkirim = raporTerkirim[row.ID]
		if item.RaporTerkirim {
			ringkasan.RaporTerkirim++
		}
		item.Penanda = hitungPenandaRiayah(absen, r.total, r.hadir)
		if run, ok := alpaRunBySantri[row.ID]; ok {
			if kontak, adaKontak := tindakLanjutBySantri[row.ID]; adaKontak {
				item.TindakLanjutAlpa = hitungTindakLanjutAlpa(absen, &run, &kontak)
			} else {
				item.TindakLanjutAlpa = hitungTindakLanjutAlpa(absen, &run, nil)
			}
		}
		if tl := item.TindakLanjutAlpa; tl != nil {
			if tl.Status == models.TindakLanjutSelesai {
				item.Penanda = tanpaPenandaAdminKelas(item.Penanda)
			} else {
				adaPenandaAdmin := false
				for _, p := range item.Penanda {
					if p.Penanggung == models.PenanggungAdminKelas {
						adaPenandaAdmin = true
						break
					}
				}
				if !adaPenandaAdmin {
					item.Penanda = append(item.Penanda, models.RiayahPenanda{
						Kode: models.PenandaKehadiran, Level: models.LevelMerah,
						Alasan:     fmt.Sprintf("Belum ditindaklanjuti: pernah alpa %d pertemuan berturut-turut", tl.AlpaBeruntun),
						Penanggung: models.PenanggungAdminKelas,
					})
				}
			}
		}
		mulai := ""
		if row.MulaiBelajar.Valid {
			mulai = row.MulaiBelajar.Time.Format("2006-01-02")
		} else if row.TanggalDaftar.Valid {
			mulai = row.TanggalDaftar.Time.Format("2006-01-02")
		}
		if item.KontakTerakhir != "" && hitungPenandaKontak(item.KontakTerakhir, "", today) == nil {
			ringkasan.KontakTercakup++
		}
		if p := hitungPenandaKontak(item.KontakTerakhir, mulai, today); p != nil {
			item.Penanda = append(item.Penanda, *p)
			sort.SliceStable(item.Penanda, func(i, j int) bool {
				return bobotLevel(item.Penanda[i].Level) > bobotLevel(item.Penanda[j].Level)
			})
		}

		// Bagi guru, penanda Admin Kelas hanya info dan tidak dihitung tugas.
		perlu := len(item.Penanda) > 0
		if viewer.GuruID != nil {
			perlu = item.PerluPerhatianGuru()
		}
		if perlu {
			ringkasan.PerluPerhatian++
		}
		kehadiranTerhitung := false
		for _, p := range item.Penanda {
			if p.Penanggung == models.PenanggungAdminKelas {
				ringkasan.AlpaPerluDihubungi++
				if viewer.GuruID != nil {
					continue
				}
			}
			switch p.Kode {
			case models.PenandaKehadiran:
				if !kehadiranTerhitung {
					ringkasan.Kehadiran++
					kehadiranTerhitung = true
				}
			case models.PenandaKontak:
				ringkasan.Kontak++
			case models.PenandaProgres:
				ringkasan.Progres++
			}
		}
		items = append(items, item)
	}

	sort.SliceStable(items, func(i, j int) bool {
		si, sj := skorPenanda(items[i].Penanda), skorPenanda(items[j].Penanda)
		if si != sj {
			return si > sj
		}
		return strings.ToLower(items[i].Nama) < strings.ToLower(items[j].Nama)
	})
	if ringkasan.TotalSantri > 0 {
		ringkasan.CakupanKontakPersen = float64(ringkasan.KontakTercakup) * 100 / float64(ringkasan.TotalSantri)
	}
	return items, ringkasan, nil
}

// Ringkasan menghitung jumlah santri per penanda untuk dashboard guru.
func (s *RiayahSantriService) Ringkasan(viewer models.RiayahViewer, today time.Time) (models.RiayahRingkasan, error) {
	_, ringkasan, err := s.ListPerhatian(viewer, today)
	return ringkasan, err
}

// MonitoringGuru menyusun ringkasan riayah per guru untuk Koordinator Guru.
// Hanya aktivitas yang benar-benar diatribusikan ke guru penanggung jawab saat ini
// yang dihitung sebagai coverage, sehingga pencatatan admin tidak menaikkan kinerja guru.
func (s *RiayahSantriService) MonitoringGuru(items []models.RiayahSantriItem, today time.Time) ([]models.RiayahSantriItem, []models.RiayahGuruMonitoring, error) {
	ctx := context.Background()

	assignments, err := s.querier.ListRiayahCurrentAssignments(ctx)
	if err != nil {
		return nil, nil, err
	}
	contacts, err := s.querier.ListRiayahTeacherContacts(ctx)
	if err != nil {
		return nil, nil, err
	}
	reports, err := s.querier.ListRiayahTeacherReports(ctx, periodeBulanLalu(today))
	if err != nil {
		return nil, nil, err
	}
	activities, err := s.querier.ListRiayahTeacherActivities(ctx)
	if err != nil {
		return nil, nil, err
	}

	type pair struct {
		guruID   int64
		santriID int64
	}
	assignmentBySantri := make(map[int64]queries.RiayahCurrentAssignment, len(assignments))
	for _, assignment := range assignments {
		assignmentBySantri[assignment.SantriID] = assignment
	}

	contactByPair := make(map[pair]string, len(contacts))
	for _, contact := range contacts {
		contactByPair[pair{guruID: contact.GuruID, santriID: contact.SantriID}] = contact.KontakTerakhir
	}
	reportByPair := make(map[pair]bool, len(reports))
	for _, report := range reports {
		reportByPair[pair{guruID: report.GuruID, santriID: report.SantriID}] = true
	}
	activityByGuru := make(map[int64]string, len(activities))
	for _, activity := range activities {
		activityByGuru[activity.GuruID] = activity.Terakhir
	}

	summaryByGuru := make(map[int64]*models.RiayahGuruMonitoring)
	coveredByGuru := make(map[int64]int)

	for i := range items {
		assignment, ok := assignmentBySantri[items[i].ID]
		if !ok || assignment.GuruID <= 0 {
			continue
		}
		items[i].GuruID = assignment.GuruID
		if assignment.GuruNama != "" {
			items[i].GuruNama = assignment.GuruNama
		}

		key := pair{guruID: assignment.GuruID, santriID: items[i].ID}
		contactLast := contactByPair[key]
		contactMarker := hitungPenandaKontak(contactLast, assignment.Mulai, today)
		reportSent := reportByPair[key]

		items[i].KontakGuruTerakhir = contactLast
		items[i].GuruBelumPernahDisapa = contactLast == ""
		items[i].GuruBelumDisapa = contactMarker != nil
		items[i].GuruRaporTerkirim = reportSent

		summary := summaryByGuru[assignment.GuruID]
		if summary == nil {
			summary = &models.RiayahGuruMonitoring{
				GuruID:            assignment.GuruID,
				GuruNama:          assignment.GuruNama,
				AktivitasTerakhir: activityByGuru[assignment.GuruID],
			}
			summaryByGuru[assignment.GuruID] = summary
		}
		summary.TotalSantri++

		if contactLast != "" && contactMarker == nil {
			coveredByGuru[assignment.GuruID]++
		}
		if contactLast == "" {
			summary.BelumPernahDisapa++
		} else if contactMarker != nil {
			summary.BelumDisapa++
		}
		if !reportSent {
			summary.RaporBelum++
		}

		// G-03: sapaan santri tugas Admin Kelas; hanya penanda kehadiran dan
		// progres milik guru yang dihitung sebagai perlu perhatian.
		needsAttention := false
		for _, marker := range items[i].Penanda {
			if marker.Kode != models.PenandaKontak && marker.Penanggung == "" {
				needsAttention = true
				break
			}
		}
		if needsAttention {
			summary.PerluPerhatian++
		}
	}

	out := make([]models.RiayahGuruMonitoring, 0, len(summaryByGuru))
	for guruID, summary := range summaryByGuru {
		if summary.TotalSantri > 0 {
			summary.CoverageRiayah = float64(coveredByGuru[guruID]) / float64(summary.TotalSantri) * 100
		}
		out = append(out, *summary)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].PerluPerhatian != out[j].PerluPerhatian {
			return out[i].PerluPerhatian > out[j].PerluPerhatian
		}
		if out[i].CoverageRiayah != out[j].CoverageRiayah {
			return out[i].CoverageRiayah < out[j].CoverageRiayah
		}
		return strings.ToLower(out[i].GuruNama) < strings.ToLower(out[j].GuruNama)
	})
	return items, out, nil
}

// hitungPenandaRiayah menerima absensi terbaru lebih dulu.
func hitungPenandaRiayah(absen []queries.ListAbsensiTerakhirRiayahRow, total30, hadir30 int64) []models.RiayahPenanda {
	penanda := []models.RiayahPenanda{}

	alpaBerturut := 0
	for _, a := range absen {
		if a.Status != "alpa" {
			break
		}
		alpaBerturut++
	}
	switch {
	case alpaBerturut >= riayahAlpaBerturut:
		penanda = append(penanda, models.RiayahPenanda{
			Kode:       models.PenandaKehadiran,
			Level:      models.LevelMerah,
			Alasan:     fmt.Sprintf("Alpa %d pertemuan terakhir berturut-turut", alpaBerturut),
			Penanggung: models.PenanggungAdminKelas,
		})
	case total30 >= riayahMinPertemuan && float64(hadir30)/float64(total30)*100 < riayahBatasPersenHadir:
		penanda = append(penanda, models.RiayahPenanda{
			Kode:   models.PenandaKehadiran,
			Level:  models.LevelMerah,
			Alasan: fmt.Sprintf("Hadir %d dari %d pertemuan dalam %d hari terakhir", hadir30, total30, riayahJendelaHari),
		})
	}

	batas := make([]string, 0, riayahProgresMacetJumlah)
	for _, a := range absen {
		if a.Status != "hadir" && a.Status != "telat" {
			continue
		}
		// Pertemuan hadir tanpa batas materi memutus deret: tidak bisa
		// disimpulkan progresnya macet.
		if strings.TrimSpace(a.BatasMateri) == "" {
			break
		}
		batas = append(batas, a.BatasMateri)
		if len(batas) == riayahProgresMacetJumlah {
			break
		}
	}
	if len(batas) == riayahProgresMacetJumlah {
		sama := true
		for _, b := range batas[1:] {
			if normalisasiBatas(b) != normalisasiBatas(batas[0]) {
				sama = false
				break
			}
		}
		if sama {
			penanda = append(penanda, models.RiayahPenanda{
				Kode:   models.PenandaProgres,
				Level:  models.LevelKuning,
				Alasan: fmt.Sprintf("Batas materi \"%s\" tidak berubah dalam %d pertemuan terakhir", strings.TrimSpace(batas[0]), riayahProgresMacetJumlah),
			})
		}
	}
	return penanda
}

// Kasus yang pernah mencapai dua alpa berturut-turut tetap terbuka meski
// santri berikutnya hadir; kontak atau penutupan beralasan menyelesaikannya.
func hitungTindakLanjutAlpa(absen []queries.ListAbsensiTerakhirRiayahRow, run *queries.RiayahAlpaRun, kontak *queries.ListKontakTindakLanjutTerakhirRow) *models.RiayahTindakLanjutAlpa {
	if run == nil {
		return nil
	}
	tl := &models.RiayahTindakLanjutAlpa{
		Status:       models.TindakLanjutPerlu,
		AlpaBeruntun: int(run.AlpaBeruntun),
		AlpaTerakhir: run.AlpaTerakhir,
	}
	for i := 0; i < len(absen) && i < 5; i++ {
		tl.AbsenTerakhir = append(tl.AbsenTerakhir, absen[i].Status)
	}
	if kontak != nil && kontak.Tanggal >= tl.AlpaTerakhir {
		tl.Status = models.TindakLanjutSelesai
		tl.KontakTanggal = kontak.Tanggal
		tl.KontakMedia = kontak.Media
		tl.KontakOleh = kontak.PenulisNama
		tl.KontakJenis = kontak.Jenis
		tl.KontakCatatan = kontak.Catatan
	}
	return tl
}

func tanpaPenandaAdminKelas(penanda []models.RiayahPenanda) []models.RiayahPenanda {
	out := penanda[:0]
	for _, p := range penanda {
		if p.Penanggung != models.PenanggungAdminKelas {
			out = append(out, p)
		}
	}
	return out
}

// hitungPenandaKontak menandai santri yang belum disapa lebih dari 14 hari.
// Jika belum pernah dikontak, hitungan dimulai dari tanggal mulai belajar
// supaya santri baru tidak langsung ditandai.
func hitungPenandaKontak(kontakTerakhir, mulai string, today time.Time) *models.RiayahPenanda {
	hariIni := today.Format("2006-01-02")
	acuan := kontakTerakhir
	if acuan == "" {
		acuan = mulai
	}
	if acuan == "" {
		return &models.RiayahPenanda{Kode: models.PenandaKontak, Level: models.LevelOranye, Alasan: "Belum pernah disapa"}
	}
	t, err := time.ParseInLocation("2006-01-02", acuan[:min(len(acuan), 10)], today.Location())
	if err != nil || acuan > hariIni {
		return nil
	}
	awalHariIni := time.Date(today.Year(), today.Month(), today.Day(), 0, 0, 0, 0, today.Location())
	selisih := int(awalHariIni.Sub(t).Hours()/24 + 0.5)
	if selisih <= riayahBelumDisapaHari {
		return nil
	}
	alasan := fmt.Sprintf("Terakhir disapa %d hari lalu", selisih)
	if kontakTerakhir == "" {
		alasan = fmt.Sprintf("Belum pernah disapa sejak mulai belajar (%d hari)", selisih)
	}
	return &models.RiayahPenanda{Kode: models.PenandaKontak, Level: models.LevelOranye, Alasan: alasan}
}

func normalisasiBatas(s string) string {
	return strings.Join(strings.Fields(strings.ToLower(s)), " ")
}

func bobotLevel(level string) int {
	switch level {
	case models.LevelMerah:
		return 100
	case models.LevelOranye:
		return 10
	case models.LevelKuning:
		return 1
	}
	return 0
}

func skorPenanda(penanda []models.RiayahPenanda) int {
	skor := 0
	for _, p := range penanda {
		skor += bobotLevel(p.Level)
	}
	return skor
}

// EnsureCanAccessSantri memastikan guru hanya membuka santri di kelasnya.
func (s *RiayahSantriService) EnsureCanAccessSantri(viewer models.RiayahViewer, santriID int64) (queries.Santri, error) {
	santri, err := s.querier.GetSantriByID(context.Background(), santriID)
	if err != nil {
		return queries.Santri{}, fmt.Errorf("santri tidak ditemukan")
	}
	if viewer.GuruID == nil {
		return santri, nil
	}
	if !santri.KelasID.Valid {
		return queries.Santri{}, ErrRiayahAksesDitolak
	}
	kelas, err := s.querier.GetKelasByID(context.Background(), santri.KelasID.Int64)
	if err != nil || !kelas.GuruID.Valid || kelas.GuruID.Int64 != *viewer.GuruID {
		return queries.Santri{}, ErrRiayahAksesDitolak
	}
	return santri, nil
}

// GetProfil menyusun profil santri beserta timeline riayah.
// santriItemDasar fills the santri, class and guru names without markers.
func (s *RiayahSantriService) santriItemDasar(ctx context.Context, santri queries.Santri) (models.RiayahSantriItem, *int64) {
	item := models.RiayahSantriItem{
		ID:           santri.ID,
		Nama:         santri.Nama,
		IDMahasantri: santri.IDMahasantri,
		NoWa:         santri.NoWa,
		Penanda:      []models.RiayahPenanda{},
	}
	var kelasGuruID *int64
	if santri.KelasID.Valid {
		if kelas, err := s.querier.GetKelasByID(ctx, santri.KelasID.Int64); err == nil {
			item.KelasID = kelas.ID
			item.NamaKelas = kelas.NamaKelas
			item.Level = santri.Level
			item.Jadwal = kelas.Jadwal
			if kelas.GuruID.Valid {
				kelasGuruID = &kelas.GuruID.Int64
				if guru, err := s.querier.GuruGetByID(ctx, kelas.GuruID.Int64); err == nil {
					item.GuruNama = guru.Nama
				}
			}
		}
	}
	return item, kelasGuruID
}

func (s *RiayahSantriService) GetProfil(viewer models.RiayahViewer, santriID int64, today time.Time) (*models.RiayahSantriProfil, error) {
	ctx := context.Background()
	santri, err := s.EnsureCanAccessSantri(viewer, santriID)
	if err != nil {
		return nil, err
	}

	item, kelasGuruID := s.santriItemDasar(ctx, santri)
	// Penanda dihitung dari daftar yang sama agar konsisten dengan halaman riayah,
	// dipersempit ke guru kelas santri supaya tidak memindai semua santri.
	if santri.Status == "aktif" {
		// Dipersempit ke guru kelas bila ada; santri tanpa guru/kelas dihitung
		// dari cakupan semua santri.
		scope := viewer
		scope.GuruID = kelasGuruID
		if list, _, err := s.ListPerhatian(scope, today); err == nil {
			for _, it := range list {
				if it.ID == santri.ID {
					item.Penanda = it.Penanda
					item.TindakLanjutAlpa = it.TindakLanjutAlpa
					item.PersenHadir30 = it.PersenHadir30
					item.TotalPertemuan30 = it.TotalPertemuan30
					item.KontakTerakhir = it.KontakTerakhir
					break
				}
			}
		}
	}

	absensi, err := s.querier.ListTimelineAbsensiSantri(ctx, santriID)
	if err != nil {
		return nil, err
	}
	profil := &models.RiayahSantriProfil{
		Domisili:        santri.Domisili,
		RaporOptOut:     santri.RaporOptOut == 1,
		PengingatOptOut: santri.PengingatOptOut == 1,
		Timeline:        make([]models.RiayahTimelineItem, 0, len(absensi)),
	}
	if santri.Usia.Valid {
		profil.Usia = &santri.Usia.Int64
	}
	if santri.MulaiBelajar.Valid {
		profil.Mulai = santri.MulaiBelajar.Time.Format("2006-01-02")
	} else if santri.TanggalDaftar.Valid {
		profil.Mulai = santri.TanggalDaftar.Time.Format("2006-01-02")
	}

	for _, a := range absensi {
		profil.Rekap.Total++
		switch a.Status {
		case "hadir":
			profil.Rekap.Hadir++
		case "telat":
			profil.Rekap.Telat++
		case "izin":
			profil.Rekap.Izin++
		case "sakit":
			profil.Rekap.Sakit++
		case "alpa":
			profil.Rekap.Alpa++
		}
		if item.BatasMateriTerakhir == "" && a.BatasMateri != "" {
			item.BatasMateriTerakhir = a.BatasMateri
		}
		judul := a.NamaKelas
		if a.PertemuanLevelKe > 0 {
			judul = fmt.Sprintf("Pertemuan %d · %s", a.PertemuanLevelKe, a.NamaKelas)
		}
		profil.Timeline = append(profil.Timeline, models.RiayahTimelineItem{
			Jenis:   "pertemuan",
			ID:      a.ID,
			Tanggal: a.Tanggal.Format("2006-01-02"),
			Judul:   judul,
			Status:  a.Status,
			Isi:     a.Catatan,
			Materi:  a.Materi,
			Batas:   a.BatasMateri,
		})
	}

	catatan, err := s.querier.ListRiayahByTarget(ctx, queries.ListRiayahByTargetParams{TargetType: "santri", TargetID: santriID})
	if err != nil {
		return nil, err
	}
	for _, c := range catatan {
		profil.Timeline = append(profil.Timeline, models.RiayahTimelineItem{
			Jenis:     "catatan",
			ID:        c.ID,
			Tanggal:   c.CreatedAt.Format("2006-01-02"),
			Waktu:     c.CreatedAt.Format("15:04"),
			Judul:     "Catatan riayah",
			Isi:       c.Catatan,
			Penulis:   c.PenulisNama,
			BisaHapus: viewer.CanWrite && bisaKelolaCatatan(viewer, c.GuruID),
		})
	}

	kontak, err := s.querier.ListRiayahKontakBySantri(ctx, santriID)
	if err != nil {
		return nil, err
	}
	for _, k := range kontak {
		judul := "Menyapa via " + riayahMediaKontak[k.Media]
		switch k.Jenis {
		case "rapor":
			judul = "Rapor " + k.Periode + " dikirim via " + riayahMediaKontak[k.Media]
		case "tutup_alpa":
			judul = "Tindak lanjut alpa ditutup dengan alasan"
		case "tindak_lanjut_alpa":
			judul = "Tindak lanjut alpa via " + riayahMediaKontak[k.Media]
		case "sapa_otomatis":
			judul = "Sapaan otomatis Admin Kelas via " + riayahMediaKontak[k.Media]
		case "percakapan":
			judul = "Percakapan dengan Admin Kelas via " + riayahMediaKontak[k.Media]
		}
		profil.Timeline = append(profil.Timeline, models.RiayahTimelineItem{
			Jenis:     "kontak",
			ID:        k.ID,
			Tanggal:   k.Tanggal,
			Waktu:     k.CreatedAt.Format("15:04"),
			Judul:     judul,
			Isi:       k.Catatan,
			Media:     k.Media,
			Penulis:   k.PenulisNama,
			BisaHapus: viewer.CanWrite && bisaKelolaCatatan(viewer, k.GuruID),
		})
	}

	urutkanTimeline(profil.Timeline)
	profil.Santri = item
	return profil, nil
}

// bisaKelolaCatatan mengikuti aturan lama: guru hanya catatannya sendiri,
// admin (tanpa profil guru) boleh semua catatan.
func bisaKelolaCatatan(viewer models.RiayahViewer, guruID sql.NullInt64) bool {
	if viewer.GuruID == nil {
		return true
	}
	return guruID.Valid && guruID.Int64 == *viewer.GuruID
}

func urutkanTimeline(items []models.RiayahTimelineItem) {
	sort.SliceStable(items, func(i, j int) bool {
		if items[i].Tanggal != items[j].Tanggal {
			return items[i].Tanggal > items[j].Tanggal
		}
		return items[i].Waktu > items[j].Waktu
	})
}

// TambahCatatan menulis catatan riayah untuk santri.
func (s *RiayahSantriService) TambahCatatan(viewer models.RiayahViewer, santriID int64, catatan string) error {
	if !viewer.CanWrite {
		return ErrRiayahAksesDitolak
	}
	catatan = strings.TrimSpace(catatan)
	if catatan == "" {
		return fmt.Errorf("catatan wajib diisi")
	}
	if _, err := s.EnsureCanAccessSantri(viewer, santriID); err != nil {
		return err
	}
	ctx := context.Background()
	author := sql.NullInt64{Int64: viewer.UserID, Valid: true}
	if viewer.GuruID == nil {
		_, err := s.querier.CreateUserRiayah(ctx, queries.CreateUserRiayahParams{AuthorUserID: author, TargetType: "santri", TargetID: santriID, Catatan: catatan})
		return err
	}
	_, err := s.querier.CreateRiayah(ctx, queries.CreateRiayahParams{
		GuruID:       sql.NullInt64{Int64: *viewer.GuruID, Valid: true},
		AuthorUserID: author,
		TargetType:   "santri",
		TargetID:     santriID,
		Catatan:      catatan,
	})
	return err
}

// HapusCatatan menghapus catatan riayah milik viewer.
func (s *RiayahSantriService) HapusCatatan(viewer models.RiayahViewer, santriID, catatanID int64) error {
	if !viewer.CanWrite {
		return ErrRiayahAksesDitolak
	}
	if _, err := s.EnsureCanAccessSantri(viewer, santriID); err != nil {
		return err
	}
	ctx := context.Background()
	c, err := s.querier.GetRiayahByID(ctx, catatanID)
	if err != nil || c.TargetType != "santri" || c.TargetID != santriID {
		return fmt.Errorf("catatan riayah tidak ditemukan")
	}
	if !bisaKelolaCatatan(viewer, c.GuruID) {
		return ErrRiayahAksesDitolak
	}
	return s.querier.DeleteRiayahByID(ctx, catatanID)
}

// CatatKontak mencatat bahwa guru telah menyapa/menghubungi santri.
func (s *RiayahSantriService) CatatKontak(viewer models.RiayahViewer, santriID int64, input models.RiayahKontakInput, today time.Time) error {
	if !viewer.CanWrite {
		return ErrRiayahAksesDitolak
	}
	if _, ok := riayahMediaKontak[input.Media]; !ok {
		return fmt.Errorf("media kontak tidak valid")
	}
	if input.Jenis == "" {
		input.Jenis = "sapa"
	}
	if input.Jenis != "sapa" && input.Jenis != "rapor" && input.Jenis != "tindak_lanjut_alpa" {
		return fmt.Errorf("jenis kontak tidak valid")
	}
	if input.Jenis == "tindak_lanjut_alpa" && utf8.RuneCountInString(strings.TrimSpace(input.Catatan)) < 10 {
		return fmt.Errorf("hasil tindak lanjut alpa wajib dijelaskan (minimal 10 karakter)")
	}
	if input.Jenis == "rapor" {
		if _, err := time.Parse("2006-01", input.Periode); err != nil {
			return fmt.Errorf("periode rapor tidak valid")
		}
		if utf8.RuneCountInString(strings.TrimSpace(input.Catatan)) < riayahPesanRaporMinimal {
			return fmt.Errorf("pesan pribadi guru wajib diisi (minimal %d karakter)", riayahPesanRaporMinimal)
		}
		if input.Periode > today.Format("2006-01") {
			return fmt.Errorf("periode rapor tidak boleh di masa depan")
		}
	} else {
		input.Periode = ""
	}
	if input.Tanggal == "" {
		input.Tanggal = today.Format("2006-01-02")
	}
	t, err := time.Parse("2006-01-02", input.Tanggal)
	if err != nil {
		return fmt.Errorf("tanggal kontak tidak valid")
	}
	// Toleransi 1 hari untuk perangkat di WITA/WIT yang sudah berganti tanggal.
	if input.Tanggal > today.AddDate(0, 0, 1).Format("2006-01-02") {
		return fmt.Errorf("tanggal kontak tidak boleh di masa depan")
	}
	if _, err := s.EnsureCanAccessSantri(viewer, santriID); err != nil {
		return err
	}
	params := queries.CreateRiayahKontakParams{
		SantriID:     santriID,
		AuthorUserID: sql.NullInt64{Int64: viewer.UserID, Valid: true},
		Tanggal:      t.Format("2006-01-02"),
		Media:        input.Media,
		Jenis:        input.Jenis,
		Periode:      input.Periode,
		Catatan:      strings.TrimSpace(input.Catatan),
	}
	if viewer.GuruID != nil {
		params.GuruID = sql.NullInt64{Int64: *viewer.GuruID, Valid: true}
	}
	if input.Jenis == "rapor" {
		// Cegah catatan ganda (klik dua kali / dua tab) di hari yang sama.
		n, err := s.querier.CountRaporSantriPeriode(context.Background(), queries.CountRaporSantriPeriodeParams{SantriID: santriID, Periode: input.Periode, Tanggal: params.Tanggal})
		if err != nil {
			return err
		}
		if n > 0 {
			return fmt.Errorf("rapor periode ini sudah tercatat terkirim hari ini")
		}
	}
	_, err = s.querier.CreateRiayahKontak(context.Background(), params)
	if err == nil {
		s.jumlahAlpa.reset()
	}
	return err
}

// SelesaikanTindakLanjutAlpa menutup kasus tanpa mengklaim sudah mengontak
// santri. Alasan disimpan di log audit, bukan sebagai sapaan biasa.
func (s *RiayahSantriService) SelesaikanTindakLanjutAlpa(actorID, santriID int64, alasan string, today time.Time) error {
	alasan = strings.TrimSpace(alasan)
	if actorID <= 0 || santriID <= 0 {
		return ErrRiayahAksesDitolak
	}
	if utf8.RuneCountInString(alasan) < 10 {
		return fmt.Errorf("alasan penyelesaian wajib diisi (minimal 10 karakter)")
	}
	perlu, _, err := s.ListTindakLanjutAlpa(today)
	if err != nil {
		return err
	}
	ada := false
	for _, item := range perlu {
		if item.ID == santriID {
			ada = true
			break
		}
	}
	if !ada {
		return fmt.Errorf("kasus tindak lanjut alpa tidak ditemukan atau sudah selesai")
	}
	_, err = s.querier.CreateRiayahKontak(context.Background(), queries.CreateRiayahKontakParams{
		SantriID:     santriID,
		AuthorUserID: sql.NullInt64{Int64: actorID, Valid: true},
		Tanggal:      today.Format("2006-01-02"),
		Media:        "lainnya",
		Jenis:        "tutup_alpa",
		Catatan:      alasan,
	})
	if err == nil {
		s.jumlahAlpa.reset()
	}
	return err
}

// HapusKontak menghapus log kontak milik viewer (koreksi salah catat).
func (s *RiayahSantriService) HapusKontak(viewer models.RiayahViewer, santriID, kontakID int64) error {
	if !viewer.CanWrite {
		return ErrRiayahAksesDitolak
	}
	if _, err := s.EnsureCanAccessSantri(viewer, santriID); err != nil {
		return err
	}
	ctx := context.Background()
	k, err := s.querier.GetRiayahKontakByID(ctx, kontakID)
	if err != nil || k.SantriID != santriID {
		return fmt.Errorf("log kontak tidak ditemukan")
	}
	if !bisaKelolaCatatan(viewer, k.GuruID) {
		return ErrRiayahAksesDitolak
	}
	if err := s.querier.DeleteRiayahKontakByID(ctx, kontakID); err != nil {
		return err
	}
	s.jumlahAlpa.reset()
	return nil
}

func periodeBulanLalu(today time.Time) string {
	awalBulan := time.Date(today.Year(), today.Month(), 1, 0, 0, 0, 0, today.Location())
	return awalBulan.AddDate(0, -1, 0).Format("2006-01")
}

// Template bawaan dipakai bersama template santri dari koordinator.
var riayahTemplateBawaan = []models.RiayahWATemplate{
	{Nama: "Menanyakan kabar", Body: "Assalamu'alaikum {nama},\n\nApa kabar? Semoga ananda sehat dan dimudahkan urusannya. Kalau ada kendala dalam belajar, jangan sungkan cerita ya."},
	{Nama: "Apresiasi", Body: "Assalamu'alaikum {nama},\n\nBarakallahu fiik atas semangat belajarnya di kelas {nama_kelas}. Terus istiqamah ya."},
	{Nama: "Mengingatkan kehadiran", Body: "Assalamu'alaikum {nama},\n\nBeberapa pertemuan terakhir ananda belum hadir di kelas {nama_kelas} ({jadwal}). Semoga tidak ada halangan. Kami tunggu di pertemuan berikutnya."},
}

// ListTemplateWA mengembalikan template aktif untuk santri dari koordinator,
// diikuti template bawaan.
func (s *RiayahSantriService) ListTemplateWA() []models.RiayahWATemplate {
	out := []models.RiayahWATemplate{}
	if rows, err := s.querier.ListWaTemplate(context.Background()); err == nil {
		for _, r := range rows {
			if r.IsAktif == 1 && r.TargetType == "santri" && strings.TrimSpace(r.Body) != "" {
				out = append(out, models.RiayahWATemplate{Nama: r.Nama, Body: r.Body})
			}
		}
	}
	return append(out, riayahTemplateBawaan...)
}

// GetRapor menyiapkan bahan rapor bulanan. Periode kosong = bulan lalu.
func (s *RiayahSantriService) GetRapor(viewer models.RiayahViewer, santriID int64, periode string, today time.Time) (*models.RiayahRapor, error) {
	if periode == "" {
		periode = periodeBulanLalu(today)
	}
	awal, err := time.Parse("2006-01", periode)
	if err != nil {
		return nil, fmt.Errorf("periode rapor tidak valid")
	}
	if periode > today.Format("2006-01") {
		return nil, fmt.Errorf("periode rapor tidak boleh di masa depan")
	}
	profil, err := s.GetProfil(viewer, santriID, today)
	if err != nil {
		return nil, err
	}
	return s.susunRapor(profil.Santri, periode, awal, today)
}

// GetRaporRingkas builds the same report without the attention markers, for
// the automatic report (review I-4): GetProfil runs the whole ListPerhatian.
func (s *RiayahSantriService) GetRaporRingkas(santriID int64, periode string, today time.Time) (*models.RiayahRapor, error) {
	awal, err := time.Parse("2006-01", periode)
	if err != nil {
		return nil, fmt.Errorf("periode rapor tidak valid")
	}
	ctx := context.Background()
	santri, err := s.querier.GetSantriByID(ctx, santriID)
	if err != nil {
		return nil, err
	}
	item, _ := s.santriItemDasar(ctx, santri)
	return s.susunRapor(item, periode, awal, today)
}

func (s *RiayahSantriService) susunRapor(santri models.RiayahSantriItem, periode string, awal, today time.Time) (*models.RiayahRapor, error) {
	ctx := context.Background()
	santriID := santri.ID
	rapor := &models.RiayahRapor{
		Periode:      periode,
		Santri:       santri,
		Pertemuan:    []models.RiayahTimelineItem{},
		TerkirimPada: []string{},
		PesanMinimal: riayahPesanRaporMinimal,
	}
	bulanIni := time.Date(today.Year(), today.Month(), 1, 0, 0, 0, 0, time.UTC)
	for i := 0; i < riayahPeriodeRaporOpsi; i++ {
		rapor.PeriodeOpsi = append(rapor.PeriodeOpsi, bulanIni.AddDate(0, -i, 0).Format("2006-01"))
	}

	rows, err := s.querier.ListAbsensiSantriPeriode(ctx, queries.ListAbsensiSantriPeriodeParams{
		SantriID: santriID,
		Mulai:    awal.Format("2006-01-02"),
		Selesai:  awal.AddDate(0, 1, 0).Format("2006-01-02"),
	})
	if err != nil {
		return nil, err
	}
	for _, a := range rows {
		rapor.Rekap.Total++
		switch a.Status {
		case "hadir":
			rapor.Rekap.Hadir++
		case "telat":
			rapor.Rekap.Telat++
		case "izin":
			rapor.Rekap.Izin++
		case "sakit":
			rapor.Rekap.Sakit++
		case "alpa":
			rapor.Rekap.Alpa++
		}
		if a.BatasMateri != "" {
			if rapor.BatasAwal == "" {
				rapor.BatasAwal = a.BatasMateri
			}
			rapor.BatasAkhir = a.BatasMateri
		}
		judul := a.NamaKelas
		if a.PertemuanLevelKe > 0 {
			judul = fmt.Sprintf("Pertemuan %d", a.PertemuanLevelKe)
		}
		rapor.Pertemuan = append(rapor.Pertemuan, models.RiayahTimelineItem{
			Jenis:   "pertemuan",
			Tanggal: a.Tanggal.Format("2006-01-02"),
			Judul:   judul,
			Status:  a.Status,
			Isi:     a.Catatan,
			Materi:  a.Materi,
			Batas:   a.BatasMateri,
		})
	}

	terkirim, err := s.querier.ListRaporTerkirimSantri(ctx, santriID)
	if err != nil {
		return nil, err
	}
	for _, t := range terkirim {
		if t.Periode == periode {
			rapor.TerkirimPada = append(rapor.TerkirimPada, t.Tanggal)
		}
	}
	return rapor, nil
}

// SetPengingatOptOut stops (or resumes) meeting reminders for one santri (P-02).
func (s *RiayahSantriService) SetPengingatOptOut(viewer models.RiayahViewer, santriID int64, optOut bool) error {
	if !viewer.CanWrite {
		return ErrRiayahAksesDitolak
	}
	if _, err := s.EnsureCanAccessSantri(viewer, santriID); err != nil {
		return err
	}
	_, err := s.querier.SetSantriPengingatOptOut(context.Background(), queries.SetSantriPengingatOptOutParams{PengingatOptOut: boolInt(optOut), ID: santriID})
	return err
}

// SetRaporOptOut stops (or resumes) the automatic monthly report for one
// santri (R-02).
func (s *RiayahSantriService) SetRaporOptOut(viewer models.RiayahViewer, santriID int64, optOut bool) error {
	if !viewer.CanWrite {
		return ErrRiayahAksesDitolak
	}
	if _, err := s.EnsureCanAccessSantri(viewer, santriID); err != nil {
		return err
	}
	_, err := s.querier.SetSantriRaporOptOut(context.Background(), queries.SetSantriRaporOptOutParams{RaporOptOut: boolInt(optOut), ID: santriID})
	return err
}
