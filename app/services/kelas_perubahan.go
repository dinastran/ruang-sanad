package services

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/maulanashalihin/laju-go/app/models"
	"github.com/maulanashalihin/laju-go/app/queries"
)

const (
	PerubahanLevelKelas       = "level_kelas"
	PerubahanJadwalKelas      = "jadwal_kelas"
	PerubahanJadwalRutin      = "jadwal_rutin"
	PerubahanLevelSantri      = "level_santri"
	PerubahanKoreksiPertemuan = "koreksi_pertemuan"
	// PerubahanKoreksiLevel moves the start of the current level (admin
	// changed the level late) without touching global numbers or billing.
	PerubahanKoreksiLevel = "koreksi_pertemuan_level"
)

// KelasPerubahanService handles Admin Kelas changes to a class's level or
// schedule. Both are part of kunci_kelas, so the class identity (kunci,
// sub_index, nama) is rebuilt while the class row, guru, and santri stay put.
type KelasPerubahanService struct {
	querier *queries.Querier
	engine  *KelasEngineService
}

func NewKelasPerubahanService(querier *queries.Querier, engine *KelasEngineService) *KelasPerubahanService {
	return &KelasPerubahanService{querier: querier, engine: engine}
}

// GantiLevelKelas moves a whole class to another level. Meeting numbering
// restarts at 1 for the new level (pertemuan_level_ke) while the internal
// pertemuan_ke keeps counting so billing periods are unaffected.
func (s *KelasPerubahanService) GantiLevelKelas(kelasID int64, levelKode string, userID int64) error {
	levelKode = strings.TrimSpace(levelKode)
	ctx := context.Background()
	tx, err := s.querier.BeginTx(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	q := s.querier.WithTx(tx)

	kelas, err := q.GetKelasByID(ctx, kelasID)
	if err != nil {
		return fmt.Errorf("kelas tidak ditemukan")
	}
	levelBaru, err := q.GetLevelByKode(ctx, levelKode)
	if err != nil {
		return fmt.Errorf("level tidak ditemukan di master data")
	}
	if kelas.Level == levelBaru.Kode {
		return fmt.Errorf("level baru sama dengan level kelas saat ini")
	}
	if isTipeReguler(kelas.Tipe) && !levelCampurDiizinkan[levelBaru.Kode] {
		n, err := q.CountLevelBerbedaKelas(ctx, sql.NullInt64{Int64: kelasID, Valid: true})
		if err != nil {
			return err
		}
		if n > 1 {
			return fmt.Errorf("kelas ini berisi santri level campur (I & II); samakan level santri atau pindahkan sebagian dulu sebelum ganti ke level %s", levelBaru.Kode)
		}
	}
	if _, err := q.GetActivePertemuanByKelas(ctx, kelasID); err == nil {
		return fmt.Errorf("masih ada pertemuan yang berlangsung; selesaikan dulu sebelum ganti level")
	} else if !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	next, err := q.GetNextPertemuanKe(ctx, kelasID)
	if err != nil {
		return err
	}
	levelPertemuanAwal := next - 1

	if err := s.updateIdentitas(ctx, q, kelas, levelBaru.Kode, kelas.Jadwal, levelPertemuanAwal); err != nil {
		return err
	}
	levelLama := s.engine.WithQuerier(q).resolveLevelNama(ctx, kelas.Level)
	levelBaruNama := s.engine.WithQuerier(q).resolveLevelNama(ctx, levelBaru.Kode)
	if err := q.CreateKelasPerubahan(ctx, queries.CreateKelasPerubahanParams{
		KelasID:     sql.NullInt64{Int64: kelasID, Valid: true},
		Jenis:       PerubahanLevelKelas,
		NilaiLama:   levelLama,
		NilaiBaru:   levelBaruNama,
		PertemuanKe: levelPertemuanAwal,
		DibuatOleh:  nullUserID(userID),
	}); err != nil {
		return err
	}
	if err := notifyGuruKelas(ctx, q, kelas.GuruID, kelasID, userID, "Level kelas berubah",
		fmt.Sprintf("Level kelas %s diganti dari %s ke %s. Pertemuan berikutnya menjadi pertemuan ke-1 di level %s.", kelas.NamaKelas, levelLama, levelBaruNama, levelBaruNama)); err != nil {
		return err
	}
	return tx.Commit()
}

// GantiJadwalKelasHasil reports what GantiJadwalKelas changed besides the
// reference text.
type GantiJadwalKelasHasil struct {
	Jadwal string
	// RutinDisinkron is false when a chosen master entry has no readable day
	// and time, so the routine slots were left untouched.
	RutinDisinkron bool
}

// GantiJadwalKelas permanently replaces the class's routine schedule with one
// or more master jadwal entries (e.g. "Senin, Jam 05.00" + "Rabu, Jam 05.00"
// for a 2x/pekan class), combined into a single reference text. The routine
// slots used for automatic sessions follow the new days and times. Already
// scheduled sessions are left as-is but flagged so guru/admin can reschedule.
func (s *KelasPerubahanService) GantiJadwalKelas(kelasID int64, jadwals []string, userID int64) (GantiJadwalKelasHasil, error) {
	entri := make([]string, 0, len(jadwals))
	seen := make(map[string]bool, len(jadwals))
	for _, j := range jadwals {
		j = strings.TrimSpace(j)
		if j != "" && !seen[j] {
			seen[j] = true
			entri = append(entri, j)
		}
	}
	if len(entri) == 0 {
		return GantiJadwalKelasHasil{}, fmt.Errorf("pilih minimal satu jadwal")
	}
	ctx := context.Background()
	tx, err := s.querier.BeginTx(ctx)
	if err != nil {
		return GantiJadwalKelasHasil{}, err
	}
	defer func() { _ = tx.Rollback() }()
	q := s.querier.WithTx(tx)

	kelas, err := q.GetKelasByID(ctx, kelasID)
	if err != nil {
		return GantiJadwalKelasHasil{}, fmt.Errorf("kelas tidak ditemukan")
	}
	for _, j := range entri {
		if _, err := q.GetJadwalByNama(ctx, j); err != nil {
			return GantiJadwalKelasHasil{}, fmt.Errorf("jadwal %q tidak ditemukan di master data", j)
		}
	}
	jadwal, slots, slotsOK := gabungJadwal(entri)
	if kelas.Jadwal == jadwal {
		return GantiJadwalKelasHasil{}, fmt.Errorf("jadwal baru sama dengan jadwal kelas saat ini")
	}
	state, err := q.GetKelasPerubahanState(ctx, kelasID)
	if err != nil {
		return GantiJadwalKelasHasil{}, err
	}
	if err := s.updateIdentitas(ctx, q, kelas, kelas.Level, jadwal, state.LevelPertemuanAwal); err != nil {
		return GantiJadwalKelasHasil{}, err
	}
	var rutin jadwalRutinHasil
	if slotsOK {
		if rutin, err = terapkanJadwalRutin(ctx, q, kelasID, userID, slots); err != nil {
			return GantiJadwalKelasHasil{}, err
		}
	}
	if err := q.MarkJadwalPertemuanKelasBerubah(ctx, kelasID); err != nil {
		return GantiJadwalKelasHasil{}, err
	}
	if err := q.CreateKelasPerubahan(ctx, queries.CreateKelasPerubahanParams{
		KelasID:    sql.NullInt64{Int64: kelasID, Valid: true},
		Jenis:      PerubahanJadwalKelas,
		NilaiLama:  kelas.Jadwal,
		NilaiBaru:  jadwal,
		DibuatOleh: nullUserID(userID),
	}); err != nil {
		return GantiJadwalKelasHasil{}, err
	}
	pesan := fmt.Sprintf("Jadwal rutin kelas %s diganti dari %s menjadi %s.", kelas.NamaKelas, kelas.Jadwal, jadwal)
	switch {
	case rutin.Berubah && rutin.MulaiBesok:
		pesan += " Jadwal otomatis mengikuti pola baru mulai besok; jadwal hari ini tidak diubah."
	case rutin.Berubah:
		pesan += " Jadwal otomatis mengikuti pola baru mulai hari ini."
	case !slotsOK:
		pesan += " Jadwal rutin otomatis belum ikut diubah; atur manual di halaman kelas."
	}
	pesan += " Periksa kembali sesi yang sudah terjadwal."
	if err := notifyGuruKelas(ctx, q, kelas.GuruID, kelasID, userID, "Jadwal kelas berubah", pesan); err != nil {
		return GantiJadwalKelasHasil{}, err
	}
	if err := tx.Commit(); err != nil {
		return GantiJadwalKelasHasil{}, err
	}
	return GantiJadwalKelasHasil{Jadwal: jadwal, RutinDisinkron: slotsOK}, nil
}

// gabungJadwal merges master jadwal entries into one reference text plus the
// routine slots they describe. Entries sharing the same time text collapse to
// "Senin & Rabu, Jam 05.00"; otherwise the full entries are joined with " & ".
// Days are ordered Senin..Ahad. slotsOK is false when any entry lacks a
// readable day or time.
func gabungJadwal(entri []string) (string, []models.JadwalRutinSlotRequest, bool) {
	type bagian struct {
		teks, hari, jam string
		urut            int64
		slots           []models.JadwalRutinSlotRequest
	}
	list := make([]bagian, 0, len(entri))
	slotsOK := true
	for _, e := range entri {
		b := bagian{teks: e, urut: 8}
		if hari, jam, found := strings.Cut(e, ","); found {
			b.hari, b.jam = strings.TrimSpace(hari), strings.TrimSpace(jam)
		}
		days, jamMulai := parseJadwalKelas(e)
		if len(days) == 0 || jamMulai == "" {
			slotsOK = false
		}
		for d := range days {
			iso := isoHari(d)
			b.urut = min(b.urut, iso)
			b.slots = append(b.slots, models.JadwalRutinSlotRequest{Hari: iso, JamMulai: jamMulai})
		}
		list = append(list, b)
	}
	sort.SliceStable(list, func(i, j int) bool { return list[i].urut < list[j].urut })

	if len(list) == 1 {
		return list[0].teks, list[0].slots, slotsOK
	}
	samaJam := true
	for _, b := range list {
		if b.hari == "" || b.jam == "" || b.jam != list[0].jam {
			samaJam = false
			break
		}
	}
	parts := make([]string, 0, len(list))
	var slots []models.JadwalRutinSlotRequest
	seen := map[models.JadwalRutinSlotRequest]bool{}
	for _, b := range list {
		if samaJam {
			parts = append(parts, b.hari)
		} else {
			parts = append(parts, b.teks)
		}
		for _, sl := range b.slots {
			if !seen[sl] {
				seen[sl] = true
				slots = append(slots, sl)
			}
		}
	}
	teks := strings.Join(parts, " & ")
	if samaJam {
		teks += ", " + list[0].jam
	}
	return teks, slots, slotsOK
}

func isoHari(d time.Weekday) int64 {
	if d == time.Sunday {
		return 7
	}
	return int64(d)
}

// GantiLevelSantri moves selected santri from kelasAsalID to a class of a
// different level, chosen by the admin or newly created.
func (s *KelasPerubahanService) GantiLevelSantri(kelasAsalID int64, req models.GantiLevelSantriRequest, userID int64) (int64, error) {
	req.SantriIDs = uniqueIDs(req.SantriIDs)
	if len(req.SantriIDs) == 0 {
		return 0, fmt.Errorf("pilih minimal satu santri")
	}
	ctx := context.Background()
	tx, err := s.querier.BeginTx(ctx)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()
	q := s.querier.WithTx(tx)
	engine := s.engine.WithQuerier(q)

	kelasAsal, err := q.GetKelasByID(ctx, kelasAsalID)
	if err != nil {
		return 0, fmt.Errorf("kelas asal tidak ditemukan")
	}
	if err := ensureTanpaPertemuanBerlangsung(ctx, q, sql.NullInt64{Int64: kelasAsalID, Valid: true}); err != nil {
		return 0, err
	}
	for _, santriID := range req.SantriIDs {
		santri, err := q.GetSantriByID(ctx, santriID)
		if err != nil || !santri.KelasID.Valid || santri.KelasID.Int64 != kelasAsalID {
			return 0, fmt.Errorf("santri tidak terdaftar di kelas ini")
		}
	}
	if req.TetapDiKelas {
		return s.gantiLevelSantriTetap(ctx, tx, q, kelasAsal, req, userID)
	}

	var kelasTujuanID int64
	if req.BuatKelasBaru {
		kelasTujuanID, err = s.buatKelasLevelBaru(ctx, q, kelasAsal, strings.TrimSpace(req.Level), int64(len(req.SantriIDs)))
		if err != nil {
			return 0, err
		}
	} else {
		if req.KelasTujuanID == 0 || req.KelasTujuanID == kelasAsalID {
			return 0, fmt.Errorf("pilih kelas tujuan")
		}
		kelasTujuanID = req.KelasTujuanID
		if err := ensureTanpaPertemuanBerlangsung(ctx, q, sql.NullInt64{Int64: kelasTujuanID, Valid: true}); err != nil {
			return 0, fmt.Errorf("kelas tujuan: %w", err)
		}
	}

	kelasTujuan, err := q.GetKelasByID(ctx, kelasTujuanID)
	if err != nil {
		return 0, fmt.Errorf("kelas tujuan tidak ditemukan")
	}
	if kelasTujuan.Level == kelasAsal.Level {
		return 0, fmt.Errorf("level kelas tujuan sama dengan level saat ini; gunakan Pindahkan untuk pindah kelas biasa")
	}
	if !req.BuatKelasBaru && kelasTujuan.JumlahSantri+int64(len(req.SantriIDs)) > kelasTujuan.Kapasitas {
		return 0, fmt.Errorf("kelas tujuan tidak cukup (sisa %d kursi)", max(kelasTujuan.Kapasitas-kelasTujuan.JumlahSantri, 0))
	}

	levelLama := engine.resolveLevelNama(ctx, kelasAsal.Level)
	levelBaru := engine.resolveLevelNama(ctx, kelasTujuan.Level)
	nama := make([]string, 0, len(req.SantriIDs))
	for _, santriID := range req.SantriIDs {
		santri, err := q.GetSantriByID(ctx, santriID)
		if err != nil {
			return 0, err
		}
		// Naik level: take the destination's level before moving so the move
		// is not treated as a mixed-level placement.
		if err := q.UpdateSantriLevel(ctx, queries.UpdateSantriLevelParams{Level: kelasTujuan.Level, UpdatedAt: time.Now(), ID: santriID}); err != nil {
			return 0, err
		}
		if err := engine.PindahkanSantri(ctx, santriID, kelasTujuanID); err != nil {
			return 0, fmt.Errorf("%s: %w", santri.Nama, err)
		}
		if err := q.CreateKelasPerubahan(ctx, queries.CreateKelasPerubahanParams{
			KelasID:       sql.NullInt64{Int64: kelasAsalID, Valid: true},
			SantriID:      sql.NullInt64{Int64: santriID, Valid: true},
			KelasTujuanID: sql.NullInt64{Int64: kelasTujuanID, Valid: true},
			Jenis:         PerubahanLevelSantri,
			NilaiLama:     levelLama,
			NilaiBaru:     levelBaru,
			DibuatOleh:    nullUserID(userID),
		}); err != nil {
			return 0, err
		}
		nama = append(nama, santri.Nama)
	}

	daftar := strings.Join(nama, ", ")
	if err := notifyGuruKelas(ctx, q, kelasAsal.GuruID, kelasAsalID, userID, "Santri naik level",
		fmt.Sprintf("%s dipindahkan dari kelas %s ke kelas level %s (%s).", daftar, kelasAsal.NamaKelas, levelBaru, kelasTujuan.NamaKelas)); err != nil {
		return 0, err
	}
	if kelasTujuan.GuruID.Valid && (!kelasAsal.GuruID.Valid || kelasTujuan.GuruID.Int64 != kelasAsal.GuruID.Int64) {
		if err := notifyGuruKelas(ctx, q, kelasTujuan.GuruID, kelasTujuanID, userID, "Santri baru di kelas Anda",
			fmt.Sprintf("%s masuk ke kelas %s setelah naik level dari %s.", daftar, kelasTujuan.NamaKelas, levelLama)); err != nil {
			return 0, err
		}
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return kelasTujuanID, nil
}

func (s *KelasPerubahanService) KoreksiNomorPertemuan(kelasID, pertemuanTerakhir, userID int64, alasan string) error {
	if pertemuanTerakhir < 0 {
		return fmt.Errorf("pertemuan terakhir tidak boleh negatif")
	}
	alasan = strings.TrimSpace(alasan)
	if alasan == "" {
		return fmt.Errorf("alasan koreksi wajib diisi")
	}
	if len([]rune(alasan)) > 500 {
		return fmt.Errorf("alasan koreksi maksimal 500 karakter")
	}

	ctx := context.Background()
	tx, err := s.querier.BeginTx(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	q := s.querier.WithTx(tx)

	kelas, err := q.GetKelasByID(ctx, kelasID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("kelas tidak ditemukan")
		}
		return err
	}
	if _, err := q.GetActivePertemuanByKelas(ctx, kelasID); err == nil {
		return fmt.Errorf("koreksi tidak dapat dilakukan saat ada pertemuan yang sedang berlangsung")
	} else if !errors.Is(err, sql.ErrNoRows) {
		return err
	}

	bounds, err := q.GetPertemuanRebaseBounds(ctx, kelasID)
	if err != nil {
		return err
	}
	if bounds.Total == 0 {
		return fmt.Errorf("kelas belum memiliki pertemuan di aplikasi; gunakan pengaturan pertemuan terakhir sebelum sistem")
	}

	delta := pertemuanTerakhir - kelas.PertemuanTerakhir
	if delta == 0 {
		return fmt.Errorf("nomor pertemuan belum berubah")
	}
	if bounds.MinPertemuanKe+delta < 1 {
		return fmt.Errorf("koreksi menghasilkan nomor pertemuan tidak valid")
	}

	firstLevelKe, err := q.GetFirstPertemuanLevelKe(ctx, kelasID)
	if err != nil {
		return err
	}
	firstLevelBoundary, err := q.GetFirstLevelChangeBoundary(ctx, kelasID)
	if err != nil {
		return err
	}
	// If the first digital meeting displayed the same number as its global
	// pertemuan_ke, the visible numbering inherited the legacy anchor and must
	// move with it. A class that already started a fresh level at 1 keeps all
	// per-level snapshots stable while only its global numbering is rebased.
	if firstLevelKe == bounds.MinPertemuanKe {
		if firstLevelBoundary > 0 {
			if err := q.ShiftPertemuanLevelKeThrough(ctx, queries.ShiftPertemuanLevelKeThroughParams{
				Delta: delta, KelasID: kelasID, Boundary: firstLevelBoundary,
			}); err != nil {
				return err
			}
		} else if err := q.ShiftAllPertemuanLevelKe(ctx, queries.ShiftAllPertemuanLevelKeParams{
			Delta: delta, KelasID: kelasID,
		}); err != nil {
			return err
		}
	}

	absDelta := delta
	if absDelta < 0 {
		absDelta = -absDelta
	}
	offset := bounds.MaxPertemuanKe + absDelta + 1024
	if offset <= bounds.MaxPertemuanKe {
		return fmt.Errorf("nomor pertemuan terlalu besar untuk dikoreksi")
	}
	// Two-phase shift avoids UNIQUE(kelas_id, pertemuan_ke) collisions when
	// adjacent meeting numbers are moved up or down.
	if err := q.OffsetPertemuanKeForRebase(ctx, queries.OffsetPertemuanKeForRebaseParams{
		Offset: offset, KelasID: kelasID,
	}); err != nil {
		return err
	}
	if err := q.FinalizePertemuanKeRebase(ctx, queries.FinalizePertemuanKeRebaseParams{
		Offset: offset, Delta: delta, KelasID: kelasID,
	}); err != nil {
		return err
	}
	if err := q.RebaseKelasMeetingAnchors(ctx, queries.RebaseKelasMeetingAnchorsParams{
		NewAnchor: pertemuanTerakhir, Delta: delta, KelasID: kelasID,
	}); err != nil {
		return err
	}
	if err := q.ShiftLevelChangeBoundaries(ctx, queries.ShiftLevelChangeBoundariesParams{
		Delta: delta, KelasID: kelasID,
	}); err != nil {
		return err
	}
	if err := q.ShiftSantriPertemuanAwalByKelas(ctx, queries.ShiftSantriPertemuanAwalByKelasParams{
		Delta: delta, KelasID: kelasID,
	}); err != nil {
		return err
	}
	if err := q.SyncTagihanPertemuanKeByKelas(ctx, kelasID); err != nil {
		return err
	}

	if err := q.CreateKelasPerubahan(ctx, queries.CreateKelasPerubahanParams{
		KelasID:     sql.NullInt64{Int64: kelasID, Valid: true},
		Jenis:       PerubahanKoreksiPertemuan,
		NilaiLama:   fmt.Sprintf("%d", kelas.PertemuanTerakhir),
		NilaiBaru:   fmt.Sprintf("%d", pertemuanTerakhir),
		PertemuanKe: bounds.MaxPertemuanKe + delta,
		Alasan:      alasan,
		DibuatOleh:  nullUserID(userID),
	}); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *KelasPerubahanService) ListRiwayat(kelasID int64) ([]models.KelasPerubahanResponse, error) {
	rows, err := s.querier.ListKelasPerubahanByKelas(context.Background(), sql.NullInt64{Int64: kelasID, Valid: true})
	if err != nil {
		return nil, err
	}
	out := make([]models.KelasPerubahanResponse, 0, len(rows))
	for _, r := range rows {
		out = append(out, models.KelasPerubahanResponse{
			ID:              r.ID,
			Jenis:           r.Jenis,
			NilaiLama:       r.NilaiLama,
			NilaiBaru:       r.NilaiBaru,
			PertemuanKe:     r.PertemuanKe,
			Alasan:           r.Alasan,
			SantriNama:      r.SantriNama,
			KelasAsalID:     nullInt64Ptr(r.KelasID),
			KelasAsalNama:   r.KelasAsalNama,
			KelasTujuanID:   nullInt64Ptr(r.KelasTujuanID),
			KelasTujuanNama: r.KelasTujuanNama,
			DibuatOlehNama:  r.DibuatOlehNama,
			CreatedAt:       r.CreatedAt.In(wib).Format("2006-01-02 15:04"),
		})
	}
	return out, nil
}

// updateIdentitas rebuilds kunci/sub_index/nama for a class with a new level
// and/or jadwal and syncs the santri placement fields so the kelas engine keeps
// recognising them as members of this class. When the new kunci is already used
// by another class, this class stays separate under the next free sub_index.
func (s *KelasPerubahanService) updateIdentitas(ctx context.Context, q *queries.Querier, kelas queries.GetKelasByIDRow, levelKode, jadwal string, levelPertemuanAwal int64) error {
	engine := s.engine.WithQuerier(q)
	kelasKode, err := kelasKodeKelas(ctx, q, kelas)
	if err != nil {
		return err
	}
	kunci := engine.BuatKunciKelas(kelasKode, kelas.JenisKelamin, levelKode, kelas.Frekuensi, jadwal, kelas.Angkatan)
	subIndex := kelas.SubIndex
	if kunci != kelas.KunciKelas {
		next, err := q.GetNextKelasSubIndexByKunci(ctx, kunci)
		if err != nil {
			return err
		}
		subIndex = next
	}
	nama := namaKelas(kelas.JenisKelamin, kelasKode, engine.resolveLevelNama(ctx, levelKode), kelas.Frekuensi, jadwal, kelas.Angkatan)
	if subIndex > 1 {
		nama = fmt.Sprintf("%s — Kelas %d", nama, subIndex)
	}
	if err := q.UpdateKelasIdentitas(ctx, queries.UpdateKelasIdentitasParams{
		Level:              levelKode,
		Jadwal:             jadwal,
		KunciKelas:         kunci,
		SubIndex:           subIndex,
		NamaKelas:          nama,
		LevelPertemuanAwal: levelPertemuanAwal,
		ID:                 kelas.ID,
	}); err != nil {
		return err
	}
	if err := aktifkanMateriIndividualLevel(ctx, q, kelas.ID, levelKode); err != nil {
		return err
	}
	kelasNull := sql.NullInt64{Int64: kelas.ID, Valid: true}
	now := time.Now()
	// A Reguler level I/II class may hold santri of several levels: only those
	// on the old base level follow the new one. Other classes keep one level.
	if !isTipeReguler(kelas.Tipe) || !levelCampurDiizinkan[kelas.Level] {
		return q.SyncSantriLevelJadwalByKelas(ctx, queries.SyncSantriLevelJadwalByKelasParams{
			Level: levelKode, Jadwal: jadwal, UpdatedAt: now, KelasID: kelasNull,
		})
	}
	if err := q.SyncSantriJadwalByKelas(ctx, queries.SyncSantriJadwalByKelasParams{Jadwal: jadwal, UpdatedAt: now, KelasID: kelasNull}); err != nil {
		return err
	}
	if levelKode == kelas.Level {
		return nil
	}
	return q.SyncSantriLevelByKelasLevel(ctx, queries.SyncSantriLevelByKelasLevelParams{
		LevelBaru: levelKode, UpdatedAt: now, KelasID: kelasNull, LevelLama: kelas.Level,
	})
}

// buatKelasLevelBaru opens an empty class that mirrors the origin class but with
// a different level. It always creates a new row (next free sub_index) because
// the admin explicitly asked for a new class.
//
// The new class continues the origin's internal pertemuan_ke so the moved
// santri's billing periods (bulan_ke) keep advancing instead of colliding with
// periods already billed, while its per-level numbering starts at 1.
func (s *KelasPerubahanService) buatKelasLevelBaru(ctx context.Context, q *queries.Querier, asal queries.GetKelasByIDRow, levelKode string, jumlahSantri int64) (int64, error) {
	level, err := q.GetLevelByKode(ctx, levelKode)
	if err != nil {
		return 0, fmt.Errorf("level tidak ditemukan di master data")
	}
	if level.Kode == asal.Level {
		return 0, fmt.Errorf("level kelas baru sama dengan level saat ini")
	}
	engine := s.engine.WithQuerier(q)
	kelasKode, err := kelasKodeKelas(ctx, q, asal)
	if err != nil {
		return 0, err
	}
	kunci := engine.BuatKunciKelas(kelasKode, asal.JenisKelamin, level.Kode, asal.Frekuensi, asal.Jadwal, asal.Angkatan)
	subIndex, err := q.GetNextKelasSubIndexByKunci(ctx, kunci)
	if err != nil {
		return 0, err
	}
	nama := namaKelas(asal.JenisKelamin, kelasKode, engine.resolveLevelNama(ctx, level.Kode), asal.Frekuensi, asal.Jadwal, asal.Angkatan)
	if subIndex > 1 {
		nama = fmt.Sprintf("%s — Kelas %d", nama, subIndex)
	}
	result, err := q.CreateKelas(ctx, queries.CreateKelasParams{
		KunciKelas:   kunci,
		Angkatan:     asal.Angkatan,
		Tipe:         asal.Tipe,
		JenisKelamin: asal.JenisKelamin,
		Level:        level.Kode,
		Frekuensi:    asal.Frekuensi,
		Jadwal:       asal.Jadwal,
		SubIndex:     subIndex,
		NamaKelas:    nama,
		Kapasitas:    DefaultKapasitas,
		CreatedAt:    time.Now(),
	})
	if err != nil {
		return 0, err
	}
	id, err := result.LastInsertId()
	if err != nil {
		return 0, err
	}
	nextAsal, err := q.GetNextPertemuanKe(ctx, asal.ID)
	if err != nil {
		return 0, err
	}
	if err := q.SetKelasAwalPertemuan(ctx, queries.SetKelasAwalPertemuanParams{
		PertemuanTerakhir:  nextAsal - 1,
		LevelPertemuanAwal: nextAsal - 1,
		Kapasitas:          max(DefaultKapasitas, jumlahSantri),
		ID:                 id,
	}); err != nil {
		return 0, err
	}
	if err := aktifkanMateriIndividualLevel(ctx, q, id, level.Kode); err != nil {
		return 0, err
	}
	return id, nil
}

// kelasKodeDariKunci extracts the kelas_kode segment from a kunci_kelas. The
// first segment is the kode unless the kode was empty, in which case the first
// segment is the gender.
func kelasKodeDariKunci(kunci, jenisKelamin string) string {
	first, _, found := strings.Cut(kunci, " | ")
	if !found {
		return ""
	}
	first = strings.TrimSpace(first)
	if first == jenisKelamin {
		return ""
	}
	return first
}

// kelasKodeKelas returns the kelas_kode encoded in a class's kunci. Legacy keys
// without segments fall back to a member santri's kelas_kode so the rebuilt
// kunci still matches what the kelas engine computes for those santri.
func kelasKodeKelas(ctx context.Context, q *queries.Querier, kelas queries.GetKelasByIDRow) (string, error) {
	if strings.Contains(kelas.KunciKelas, " | ") {
		return kelasKodeDariKunci(kelas.KunciKelas, kelas.JenisKelamin), nil
	}
	santri, err := q.GetSantriByKelasID(ctx, sql.NullInt64{Int64: kelas.ID, Valid: true})
	if err != nil {
		return "", err
	}
	for _, st := range santri {
		if st.KelasKode != "" {
			return st.KelasKode, nil
		}
	}
	return "", nil
}

func uniqueIDs(ids []int64) []int64 {
	seen := make(map[int64]bool, len(ids))
	out := make([]int64, 0, len(ids))
	for _, id := range ids {
		if id > 0 && !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	return out
}

func notifyGuruKelas(ctx context.Context, q *queries.Querier, guruID sql.NullInt64, kelasID, actorID int64, title, message string) error {
	if !guruID.Valid {
		return nil
	}
	guru, err := q.GetGuruByID(ctx, guruID.Int64)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	if !guru.UserID.Valid {
		return nil
	}
	_, err = q.CreateNotification(ctx, queries.CreateNotificationParams{
		UserID:        guru.UserID.Int64,
		Type:          "perubahan_kelas",
		Title:         title,
		Message:       message,
		ActionUrl:     fmt.Sprintf("/app/guru/kelas/%d", kelasID),
		ReferenceType: "kelas",
		ReferenceID:   sql.NullInt64{Int64: kelasID, Valid: true},
		CreatedBy:     nullUserID(actorID),
	})
	return err
}

func nullUserID(userID int64) sql.NullInt64 {
	return sql.NullInt64{Int64: userID, Valid: userID > 0}
}

// gantiLevelSantriTetap changes the level of santri in a Reguler level I/II
// class without moving them: the class may hold both levels.
func (s *KelasPerubahanService) gantiLevelSantriTetap(ctx context.Context, tx *sql.Tx, q *queries.Querier, kelasAsal queries.GetKelasByIDRow, req models.GantiLevelSantriRequest, userID int64) (int64, error) {
	levelKode := strings.TrimSpace(req.Level)
	if !bisaLevelCampur(kelasAsal.Tipe, kelasAsal.Level, levelKode) {
		return 0, fmt.Errorf("tetap di kelas hanya untuk kelas Reguler level I/II dengan level tujuan I atau II")
	}
	if _, err := q.GetLevelByKode(ctx, levelKode); err != nil {
		return 0, fmt.Errorf("level tidak ditemukan di master data")
	}
	engine := s.engine.WithQuerier(q)
	levelBaru := engine.resolveLevelNama(ctx, levelKode)
	now := time.Now()
	nama := make([]string, 0, len(req.SantriIDs))
	for _, santriID := range req.SantriIDs {
		santri, err := q.GetSantriByID(ctx, santriID)
		if err != nil {
			return 0, err
		}
		if santri.Level == levelKode {
			continue
		}
		if err := q.UpdateSantriLevel(ctx, queries.UpdateSantriLevelParams{Level: levelKode, UpdatedAt: now, ID: santriID}); err != nil {
			return 0, err
		}
		if err := q.CreateKelasPerubahan(ctx, queries.CreateKelasPerubahanParams{
			KelasID:       sql.NullInt64{Int64: kelasAsal.ID, Valid: true},
			SantriID:      sql.NullInt64{Int64: santriID, Valid: true},
			KelasTujuanID: sql.NullInt64{Int64: kelasAsal.ID, Valid: true},
			Jenis:         PerubahanLevelSantri,
			NilaiLama:     engine.resolveLevelNama(ctx, santri.Level),
			NilaiBaru:     levelBaru,
			DibuatOleh:    nullUserID(userID),
		}); err != nil {
			return 0, err
		}
		nama = append(nama, santri.Nama)
	}
	if len(nama) == 0 {
		return 0, fmt.Errorf("santri terpilih sudah berada di level %s", levelBaru)
	}
	if err := sinkronMateriIndividual(ctx, q, kelasAsal.ID); err != nil {
		return 0, err
	}
	if err := notifyGuruKelas(ctx, q, kelasAsal.GuruID, kelasAsal.ID, userID, "Santri naik level",
		fmt.Sprintf("%s kini level %s dan tetap di kelas %s.", strings.Join(nama, ", "), levelBaru, kelasAsal.NamaKelas)); err != nil {
		return 0, err
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return kelasAsal.ID, nil
}

// TambahSantri places a santri who has no class yet into kelasID, e.g. a new
// mahasantri joining a running Reguler class. Moving between classes stays
// with Pindahkan.
func (s *KelasPerubahanService) TambahSantri(kelasID, santriID int64) error {
	ctx := context.Background()
	tx, err := s.querier.BeginTx(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	q := s.querier.WithTx(tx)
	santri, err := q.GetSantriByID(ctx, santriID)
	if err != nil {
		return fmt.Errorf("santri tidak ditemukan")
	}
	if santri.KelasID.Valid {
		return fmt.Errorf("santri sudah punya kelas; gunakan Pindahkan")
	}
	if santri.Status != StatusSantriAktif {
		return fmt.Errorf("hanya santri aktif yang bisa dimasukkan ke kelas")
	}
	if err := s.engine.WithQuerier(q).PindahkanSantri(ctx, santriID, kelasID); err != nil {
		return err
	}
	return tx.Commit()
}
