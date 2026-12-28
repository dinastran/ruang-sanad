package services

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"

	"github.com/maulanashalihin/laju-go/app/models"
	"github.com/maulanashalihin/laju-go/app/queries"
	"github.com/pressly/goose/v3"
	"github.com/stretchr/testify/require"
	_ "modernc.org/sqlite"
)

const campurJadwal = "Senin, jam 20.30 WIB"

type campurFixture struct {
	db      *sql.DB
	querier *queries.Querier
	engine  *KelasEngineService
	guruID  int64
	adminID int64
}

func setupLevelCampur(t *testing.T) campurFixture {
	t.Helper()
	db, err := sql.Open("sqlite", ":memory:")
	require.NoError(t, err)
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = db.Close() })
	_, err = db.Exec(`PRAGMA foreign_keys = ON`)
	require.NoError(t, err)
	require.NoError(t, goose.SetDialect("sqlite"))
	require.NoError(t, goose.Up(db, filepath.Join("..", "..", "migrations")))
	_, err = db.Exec(`INSERT INTO level (kode, nama, urutan) VALUES ('I', 'PT', 1), ('II', 'TQ', 2), ('III', 'TALAQQI', 3)`)
	require.NoError(t, err)
	_, err = db.Exec(`INSERT INTO jadwal (nama) VALUES (?), ('Rabu, jam 19.00 WIB')`, campurJadwal)
	require.NoError(t, err)
	guruUser := insertTestUser(t, db, "guru-campur@example.com", "Guru Campur")
	guruID := insertTestGuru(t, db, "Guru Campur", guruUser)
	adminID := insertTestUser(t, db, "admin-campur@example.com", "Admin Campur")
	querier := queries.NewQuerier(db)
	return campurFixture{db: db, querier: querier, engine: NewKelasEngineService(querier), guruID: guruID, adminID: adminID}
}

// kelas creates an active class with the given tipe/level and n aktif santri
// of santriLevel already in it.
func (f campurFixture) kelas(t *testing.T, tipe, kode, level string, n int, santriLevel string) int64 {
	t.Helper()
	kunci := f.engine.BuatKunciKelas(kode, "L", level, "1x/pekan", campurJadwal, "40")
	nama := namaKelas("L", kode, level, "1x/pekan", campurJadwal, "40")
	_, err := f.db.Exec(`INSERT INTO kelas (kunci_kelas, angkatan, tipe, jenis_kelamin, level, frekuensi, jadwal, sub_index, nama_kelas, guru_id, kapasitas, jumlah_santri, is_aktif)
		VALUES (?, '40', ?, 'L', ?, '1x/pekan', ?, (SELECT COUNT(*)+1 FROM kelas WHERE kunci_kelas = ?), ?, ?, 15, ?, 1)`,
		kunci, tipe, level, campurJadwal, kunci, nama, f.guruID, n)
	require.NoError(t, err)
	id, err := lastID(f.db)
	require.NoError(t, err)
	for i := 0; i < n; i++ {
		f.santri(t, santriLevel, sql.NullInt64{Int64: id, Valid: true}, kode)
	}
	return id
}

func (f campurFixture) santri(t *testing.T, level string, kelasID sql.NullInt64, kode string) int64 {
	t.Helper()
	tipe := "Reguler"
	if kode == "P1X" {
		tipe = "Private"
	}
	_, err := f.db.Exec(`INSERT INTO santri (nama, jenis_kelamin, kelas_kode, angkatan_kelas, level, jadwal, tipe, frekuensi, kelas_id, status, is_lengkap)
		VALUES ('Santri', 'L', ?, '40', ?, ?, ?, '1x/pekan', ?, 'aktif', 1)`, kode, level, campurJadwal, tipe, kelasID)
	require.NoError(t, err)
	id, err := lastID(f.db)
	require.NoError(t, err)
	return id
}

func (f campurFixture) santriBaru(t *testing.T, level string) int64 {
	t.Helper()
	_, err := f.db.Exec(`INSERT INTO santri (nama, jenis_kelamin, kelas_kode, angkatan_kelas, level, jadwal, tipe, frekuensi, status, is_lengkap)
		VALUES ('Baru', 'L', 'R1X', '41', ?, 'Rabu, jam 19.00 WIB', 'Reguler', '1x/pekan', 'aktif', 1)`, level)
	require.NoError(t, err)
	id, err := lastID(f.db)
	require.NoError(t, err)
	return id
}

func (f campurFixture) pindah(t *testing.T, santriID, kelasID int64) error {
	t.Helper()
	return NewSantriService(f.querier, f.engine).PindahkanKelas(santriID, kelasID)
}

func (f campurFixture) santriRow(t *testing.T, id int64) queries.Santri {
	t.Helper()
	s, err := f.querier.GetSantriByID(context.Background(), id)
	require.NoError(t, err)
	return s
}

func (f campurFixture) materiIndividual(t *testing.T, kelasID int64) int64 {
	t.Helper()
	var v int64
	require.NoError(t, f.db.QueryRow(`SELECT materi_individual FROM kelas WHERE id = ?`, kelasID).Scan(&v))
	return v
}

func TestPindahkanSantri_LevelCampurMempertahankanLevel(t *testing.T) {
	f := setupLevelCampur(t)
	kelasID := f.kelas(t, "Reguler", "R1X", "II", 3, "II")
	sid := f.santriBaru(t, "I")

	require.NoError(t, f.pindah(t, sid, kelasID))

	s := f.santriRow(t, sid)
	require.Equal(t, "I", s.Level)
	require.Equal(t, kelasID, s.KelasID.Int64)
	require.Equal(t, campurJadwal, s.Jadwal)
	require.EqualValues(t, 1, f.materiIndividual(t, kelasID))
}

func TestPindahkanSantri_LevelTigaTetapIkutKelas(t *testing.T) {
	f := setupLevelCampur(t)
	kelasID := f.kelas(t, "Reguler", "R1X", "II", 3, "II")
	sid := f.santriBaru(t, "III")

	require.NoError(t, f.pindah(t, sid, kelasID))
	require.Equal(t, "II", f.santriRow(t, sid).Level)
}

func TestPindahkanSantri_PrivateTidakCampur(t *testing.T) {
	f := setupLevelCampur(t)
	kelasID := f.kelas(t, "Private", "P1X", "I", 1, "I")
	sid := f.santriBaru(t, "II")

	require.NoError(t, f.pindah(t, sid, kelasID))
	require.Equal(t, "I", f.santriRow(t, sid).Level)
}

// Admin Kelas picks the class, so the class's own kapasitas is the limit. The
// limit of 10 only governs what is offered to new closings automatically.
func TestPindahkanSantri_LevelCampurIkutKapasitasKelas(t *testing.T) {
	f := setupLevelCampur(t)
	kelasID := f.kelas(t, "Reguler", "R1X", "II", 10, "II")

	for terisi := 10; terisi < 15; terisi++ {
		require.NoError(t, f.pindah(t, f.santriBaru(t, "I"), kelasID), "santri ke-%d", terisi+1)
	}
	ditolak := f.santriBaru(t, "I")
	require.ErrorContains(t, f.pindah(t, ditolak, kelasID), "sudah penuh (kapasitas 15)")
	require.False(t, f.santriRow(t, ditolak).KelasID.Valid)

	require.NoError(t, NewKelasService(f.querier).SetKapasitas(kelasID, 16))
	require.NoError(t, f.pindah(t, ditolak, kelasID))
	require.Equal(t, "I", f.santriRow(t, ditolak).Level)
}

func TestPindahkanSantri_LevelSamaTidakAktifkanMateriIndividual(t *testing.T) {
	f := setupLevelCampur(t)
	kelasID := f.kelas(t, "Reguler", "R1X", "II", 3, "II")
	sid := f.santriBaru(t, "II")

	require.NoError(t, f.pindah(t, sid, kelasID))
	require.EqualValues(t, 0, f.materiIndividual(t, kelasID))
}

func (f campurFixture) jumlahSantriKelas(t *testing.T, kelasID int64) (int64, int64) {
	t.Helper()
	var jumlah, total int64
	require.NoError(t, f.db.QueryRow(`SELECT jumlah_santri FROM kelas WHERE id = ?`, kelasID).Scan(&jumlah))
	require.NoError(t, f.db.QueryRow(`SELECT COUNT(*) FROM kelas`).Scan(&total))
	return jumlah, total
}

func TestProcessSantri_KelasCampurTidakDipindah(t *testing.T) {
	f := setupLevelCampur(t)
	kelasID := f.kelas(t, "Reguler", "R1X", "II", 3, "II")
	sid := f.santri(t, "I", sql.NullInt64{Int64: kelasID, Valid: true}, "R1X")
	_, err := f.db.Exec(`UPDATE kelas SET jumlah_santri = 4 WHERE id = ?`, kelasID)
	require.NoError(t, err)

	s := f.santriRow(t, sid)
	require.NoError(t, f.engine.ProcessSantri(context.Background(), &s))

	after := f.santriRow(t, sid)
	require.Equal(t, kelasID, after.KelasID.Int64)
	require.Equal(t, "I", after.Level)
	jumlah, total := f.jumlahSantriKelas(t, kelasID)
	require.EqualValues(t, 4, jumlah)
	require.EqualValues(t, 1, total)
}

func TestProcessSantri_KelasCampurJadwalBedaDipindah(t *testing.T) {
	f := setupLevelCampur(t)
	kelasID := f.kelas(t, "Reguler", "R1X", "II", 3, "II")
	sid := f.santri(t, "I", sql.NullInt64{Int64: kelasID, Valid: true}, "R1X")

	s := f.santriRow(t, sid)
	s.Jadwal = "Rabu, jam 19.00 WIB"
	require.NoError(t, f.engine.ProcessSantri(context.Background(), &s))

	require.NotEqual(t, kelasID, f.santriRow(t, sid).KelasID.Int64)
}

func (f campurFixture) perubahan() *KelasPerubahanService {
	return NewKelasPerubahanService(f.querier, f.engine)
}

func TestGantiLevelSantri_TetapDiKelas(t *testing.T) {
	f := setupLevelCampur(t)
	kelasID := f.kelas(t, "Reguler", "R1X", "II", 2, "II")
	sid := f.santri(t, "I", sql.NullInt64{Int64: kelasID, Valid: true}, "R1X")

	tujuan, err := f.perubahan().GantiLevelSantri(kelasID, models.GantiLevelSantriRequest{SantriIDs: []int64{sid}, Level: "II", TetapDiKelas: true}, f.adminID)
	require.NoError(t, err)
	require.Equal(t, kelasID, tujuan)

	s := f.santriRow(t, sid)
	require.Equal(t, "II", s.Level)
	require.Equal(t, kelasID, s.KelasID.Int64)
	var n int64
	require.NoError(t, f.db.QueryRow(`SELECT COUNT(*) FROM kelas_perubahan WHERE jenis = 'level_santri' AND santri_id = ? AND kelas_tujuan_id = ?`, sid, kelasID).Scan(&n))
	require.EqualValues(t, 1, n)
}

func TestGantiLevelSantri_TetapDiKelasDitolakDiLuarAturan(t *testing.T) {
	f := setupLevelCampur(t)
	kelasID := f.kelas(t, "Reguler", "R1X", "II", 1, "II")
	sid := f.santri(t, "II", sql.NullInt64{Int64: kelasID, Valid: true}, "R1X")

	_, err := f.perubahan().GantiLevelSantri(kelasID, models.GantiLevelSantriRequest{SantriIDs: []int64{sid}, Level: "III", TetapDiKelas: true}, f.adminID)
	require.Error(t, err)
	require.Equal(t, "II", f.santriRow(t, sid).Level)
}

func TestGantiJadwalKelas_KelasCampurLevelTidakBerubah(t *testing.T) {
	f := setupLevelCampur(t)
	kelasID := f.kelas(t, "Reguler", "R1X", "II", 0, "II")
	s1 := f.santri(t, "I", sql.NullInt64{Int64: kelasID, Valid: true}, "R1X")
	s2 := f.santri(t, "II", sql.NullInt64{Int64: kelasID, Valid: true}, "R1X")

	_, err := f.perubahan().GantiJadwalKelas(kelasID, []string{"Rabu, jam 19.00 WIB"}, f.adminID)
	require.NoError(t, err)

	a, b := f.santriRow(t, s1), f.santriRow(t, s2)
	require.Equal(t, "Rabu, jam 19.00 WIB", a.Jadwal)
	require.Equal(t, "Rabu, jam 19.00 WIB", b.Jadwal)
	require.Equal(t, "I", a.Level)
	require.Equal(t, "II", b.Level)
}

func TestGantiLevelKelas_KelasCampurHanyaLevelDasar(t *testing.T) {
	f := setupLevelCampur(t)
	k1 := f.kelas(t, "Reguler", "R1X", "I", 0, "I")
	a1 := f.santri(t, "I", sql.NullInt64{Int64: k1, Valid: true}, "R1X")
	a2 := f.santri(t, "II", sql.NullInt64{Int64: k1, Valid: true}, "R1X")
	require.NoError(t, f.perubahan().GantiLevelKelas(k1, "II", f.adminID))
	require.Equal(t, "II", f.santriRow(t, a1).Level)
	require.Equal(t, "II", f.santriRow(t, a2).Level)

	k2 := f.kelas(t, "Reguler", "R2X", "II", 0, "II")
	b1 := f.santri(t, "I", sql.NullInt64{Int64: k2, Valid: true}, "R2X")
	b2 := f.santri(t, "II", sql.NullInt64{Int64: k2, Valid: true}, "R2X")
	require.NoError(t, f.perubahan().GantiLevelKelas(k2, "I", f.adminID))
	require.Equal(t, "I", f.santriRow(t, b1).Level)
	require.Equal(t, "I", f.santriRow(t, b2).Level)
}

func TestGantiLevelSantri_PindahKeKelasRegulerIkutLevelTujuan(t *testing.T) {
	f := setupLevelCampur(t)
	asal := f.kelas(t, "Reguler", "R1X", "I", 0, "I")
	sid := f.santri(t, "I", sql.NullInt64{Int64: asal, Valid: true}, "R1X")
	tujuan := f.kelas(t, "Reguler", "R2X", "II", 2, "II")

	_, err := f.perubahan().GantiLevelSantri(asal, models.GantiLevelSantriRequest{SantriIDs: []int64{sid}, KelasTujuanID: tujuan}, f.adminID)
	require.NoError(t, err)
	s := f.santriRow(t, sid)
	require.Equal(t, tujuan, s.KelasID.Int64)
	require.Equal(t, "II", s.Level)
}

func TestGantiLevelSantri_PindahTidakAktifkanMateriIndividual(t *testing.T) {
	f := setupLevelCampur(t)
	asal := f.kelas(t, "Reguler", "R1X", "I", 0, "I")
	sid := f.santri(t, "I", sql.NullInt64{Int64: asal, Valid: true}, "R1X")
	tujuan := f.kelas(t, "Reguler", "R2X", "II", 10, "II")

	_, err := f.perubahan().GantiLevelSantri(asal, models.GantiLevelSantriRequest{SantriIDs: []int64{sid}, KelasTujuanID: tujuan}, f.adminID)
	require.NoError(t, err)
	require.EqualValues(t, 0, f.materiIndividual(t, tujuan))
}

func TestListKandidatTambahSantri(t *testing.T) {
	f := setupLevelCampur(t)
	kelasID := f.kelas(t, "Reguler", "R1X", "II", 1, "II")
	baru := f.santriBaru(t, "I")
	_, err := f.db.Exec(`INSERT INTO santri (nama, jenis_kelamin, level, status) VALUES ('Akhwat', 'P', 'I', 'aktif'), ('Cuti', 'L', 'I', 'cuti')`)
	require.NoError(t, err)

	list, err := NewKelasService(f.querier).ListKandidatTambahSantri(kelasID)
	require.NoError(t, err)
	require.Len(t, list, 1)
	require.Equal(t, baru, list[0].ID)
}

func TestTambahSantriKeKelas(t *testing.T) {
	f := setupLevelCampur(t)
	kelasID := f.kelas(t, "Reguler", "R1X", "II", 1, "II")
	baru := f.santriBaru(t, "I")
	require.NoError(t, f.perubahan().TambahSantri(kelasID, baru))
	s := f.santriRow(t, baru)
	require.Equal(t, kelasID, s.KelasID.Int64)
	require.Equal(t, "I", s.Level)

	lain := f.kelas(t, "Reguler", "R2X", "II", 0, "II")
	err := f.perubahan().TambahSantri(lain, baru)
	require.ErrorContains(t, err, "sudah punya kelas")
}

func TestProcessSantri_EditLevelAktifkanMateriIndividual(t *testing.T) {
	f := setupLevelCampur(t)
	kelasID := f.kelas(t, "Reguler", "R1X", "I", 2, "I")
	sid := f.santri(t, "I", sql.NullInt64{Int64: kelasID, Valid: true}, "R1X")
	_, err := f.db.Exec(`UPDATE santri SET level = 'II' WHERE id = ?`, sid)
	require.NoError(t, err)

	s := f.santriRow(t, sid)
	require.NoError(t, f.engine.ProcessSantri(context.Background(), &s))
	require.Equal(t, kelasID, f.santriRow(t, sid).KelasID.Int64)
	require.EqualValues(t, 1, f.materiIndividual(t, kelasID))
}

func TestGantiLevelKelas_KelasCampurKeLevelLuarDitolak(t *testing.T) {
	f := setupLevelCampur(t)
	kelasID := f.kelas(t, "Reguler", "R1X", "I", 0, "I")
	f.santri(t, "I", sql.NullInt64{Int64: kelasID, Valid: true}, "R1X")
	f.santri(t, "II", sql.NullInt64{Int64: kelasID, Valid: true}, "R1X")

	err := f.perubahan().GantiLevelKelas(kelasID, "III", f.adminID)
	require.ErrorContains(t, err, "level campur")
	var level string
	require.NoError(t, f.db.QueryRow(`SELECT level FROM kelas WHERE id = ?`, kelasID).Scan(&level))
	require.Equal(t, "I", level)
}

func TestTambahSantri_KelasCampurSepuluhIkutKapasitas(t *testing.T) {
	f := setupLevelCampur(t)
	kelasID := f.kelas(t, "Reguler", "R1X", "II", 5, "II")
	for i := 0; i < 5; i++ {
		f.santri(t, "I", sql.NullInt64{Int64: kelasID, Valid: true}, "R1X")
	}
	sid := f.santriBaru(t, "II")
	require.NoError(t, f.perubahan().TambahSantri(kelasID, sid))
	require.Equal(t, kelasID, f.santriRow(t, sid).KelasID.Int64)
}

func TestRiayah_LevelSantriBukanLevelKelas(t *testing.T) {
	f := setupLevelCampur(t)
	kelasID := f.kelas(t, "Reguler", "R1X", "II", 1, "II")
	sid := f.santri(t, "I", sql.NullInt64{Int64: kelasID, Valid: true}, "R1X")

	rows, err := f.querier.ListSantriRiayahScope(context.Background(), nil)
	require.NoError(t, err)
	found := false
	for _, r := range rows {
		if r.ID == sid {
			found = true
			require.Equal(t, "I", r.Level)
		}
	}
	require.True(t, found)
}
