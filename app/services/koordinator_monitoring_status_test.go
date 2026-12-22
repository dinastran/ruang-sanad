package services

import (
	"testing"
	"time"

	"github.com/maulanashalihin/laju-go/app/models"
	"github.com/stretchr/testify/require"
)

// Kasus "belum absen" yang keliru saat koordinator mengingatkan guru: kelas
// sudah berhenti, sedang cuti, atau sesinya sudah diisi di luar slot rutin.

func hariLalu(n int) string {
	return time.Now().In(wib).AddDate(0, 0, -n).Format("2006-01-02")
}

func (f *jadwalTestFixture) tambahSantri(t *testing.T, status string) int64 {
	t.Helper()
	res, err := f.db.Exec(`INSERT INTO santri (nama, kelas_id, status) VALUES ('Santri', ?, ?)`, f.kelasID, status)
	require.NoError(t, err)
	id, err := res.LastInsertId()
	require.NoError(t, err)
	return id
}

func (f *jadwalTestFixture) logStatus(t *testing.T, santriID int64, lama, baru, efektif string) {
	t.Helper()
	_, err := f.db.Exec(`INSERT INTO santri_status_log (santri_id, kelas_id, status_lama, status_baru, tanggal_efektif) VALUES (?, ?, ?, ?, ?)`, santriID, f.kelasID, lama, baru, efektif)
	require.NoError(t, err)
}

func (f *jadwalTestFixture) slot(t *testing.T, tanggal, jam, status string) int64 {
	t.Helper()
	res, err := f.db.Exec(`INSERT INTO jadwal_pertemuan (kelas_id, tanggal, jam_mulai, status) VALUES (?, ?, ?, ?)`, f.kelasID, tanggal, jam, status)
	require.NoError(t, err)
	id, err := res.LastInsertId()
	require.NoError(t, err)
	return id
}

func (f *jadwalTestFixture) sesiSelesai(t *testing.T, tanggal, jam string, santriID int64) int64 {
	t.Helper()
	res, err := f.db.Exec(`INSERT INTO pertemuan (kelas_id, pertemuan_ke, tanggal, jam_mulai, jam_selesai, status, materi) VALUES (?, (SELECT COUNT(*) + 1 FROM pertemuan), ?, ?, '10:00', 'selesai', 'Materi')`, f.kelasID, tanggal, jam)
	require.NoError(t, err)
	id, err := res.LastInsertId()
	require.NoError(t, err)
	_, err = f.db.Exec(`INSERT INTO absensi (pertemuan_id, santri_id, status) VALUES (?, ?, 'hadir')`, id, santriID)
	require.NoError(t, err)
	return id
}

func (f *jadwalTestFixture) monitoring(t *testing.T, start, end string) *models.ClassMonitoringResponse {
	t.Helper()
	res, err := NewKoordinatorMonitoringService(f.querier, f.service).List(models.ClassMonitoringFilter{StartDate: start, EndDate: end})
	require.NoError(t, err)
	return res
}

func itemPada(t *testing.T, res *models.ClassMonitoringResponse, tanggal string) models.ClassMonitoringItem {
	t.Helper()
	var hasil []models.ClassMonitoringItem
	for _, item := range res.Items {
		if item.Tanggal == tanggal {
			hasil = append(hasil, item)
		}
	}
	require.Len(t, hasil, 1, "sesi tanggal %s", tanggal)
	return hasil[0]
}

func TestMonitoringKelasTanpaSantriAktifTidakDitagih(t *testing.T) {
	for _, status := range []string{"cuti", "nonaktif", "tidak_lanjut"} {
		t.Run(status, func(t *testing.T) {
			f := setupJadwalPertemuanService(t)
			f.tambahSantri(t, status)
			id := f.slot(t, hariLalu(2), "09:00", "dijadwalkan")

			res := f.monitoring(t, hariLalu(2), hariLalu(2))
			item := itemPada(t, res, hariLalu(2))
			require.Equal(t, "kelas_berhenti", item.Status)
			require.False(t, item.NeedsAction)
			require.Equal(t, "di_luar_kpi", item.KpiStatus)
			require.EqualValues(t, 0, res.Summary.Dinilai)
			require.EqualValues(t, 0, res.Summary.TotalJadwal)
			require.EqualValues(t, 0, res.Summary.PerluTindakan)
			require.EqualValues(t, 1, res.Summary.KelasBerhenti)

			err := NewKoordinatorMonitoringService(f.querier, f.service).SendReminder(f.guruLainUser, id, f.kelasID, models.MonitoringReminderRequest{Kind: "presensi_guru"})
			require.ErrorContains(t, err, "tidak ada santri aktif")
		})
	}
}

func TestMonitoringKelasDinonaktifkanTetapMenilaiSesiSebelumPertemuanTerakhir(t *testing.T) {
	f := setupJadwalPertemuanService(t)
	santri := f.tambahSantri(t, "aktif")
	f.slot(t, hariLalu(16), "09:00", "dijadwalkan") // benar-benar terlewat: kelas masih berjalan sesudahnya
	terakhir := f.slot(t, hariLalu(9), "09:00", "selesai")
	p := f.sesiSelesai(t, hariLalu(9), "09:00", santri)
	_, err := f.db.Exec(`UPDATE jadwal_pertemuan SET pertemuan_id = ? WHERE id = ?`, p, terakhir)
	require.NoError(t, err)
	f.slot(t, hariLalu(2), "09:00", "dijadwalkan") // sesudah kelas berhenti
	_, err = f.db.Exec(`UPDATE kelas SET is_aktif = 0 WHERE id = ?`, f.kelasID)
	require.NoError(t, err)

	res := f.monitoring(t, hariLalu(16), hariLalu(1))
	require.Equal(t, "tidak_terlaksana", itemPada(t, res, hariLalu(16)).Status)
	require.Equal(t, "selesai", itemPada(t, res, hariLalu(9)).Status)
	require.Equal(t, "kelas_berhenti", itemPada(t, res, hariLalu(2)).Status)
}

func TestMonitoringMasaCutiTidakDitagihSetelahSantriKembali(t *testing.T) {
	f := setupJadwalPertemuanService(t)
	santri := f.tambahSantri(t, "aktif")
	f.logStatus(t, santri, "aktif", "cuti_terjadwal", hariLalu(14))
	f.logStatus(t, santri, "aktif", "cuti", hariLalu(10))
	f.logStatus(t, santri, "cuti", "aktif", hariLalu(3))
	for _, n := range []int{12, 10, 6, 3, 1} {
		f.slot(t, hariLalu(n), "09:00", "dijadwalkan")
	}

	res := f.monitoring(t, hariLalu(12), hariLalu(1))
	require.Equal(t, "tidak_terlaksana", itemPada(t, res, hariLalu(12)).Status)
	require.Equal(t, "kelas_berhenti", itemPada(t, res, hariLalu(10)).Status)
	require.Equal(t, "kelas_berhenti", itemPada(t, res, hariLalu(6)).Status)
	require.Equal(t, "tidak_terlaksana", itemPada(t, res, hariLalu(3)).Status)
	require.Equal(t, "tidak_terlaksana", itemPada(t, res, hariLalu(1)).Status)
}

func TestMonitoringSebagianSantriCutiTetapDitagih(t *testing.T) {
	f := setupJadwalPertemuanService(t)
	f.tambahSantri(t, "aktif")
	cuti := f.tambahSantri(t, "cuti")
	f.logStatus(t, cuti, "aktif", "cuti", hariLalu(10))
	f.slot(t, hariLalu(2), "09:00", "dijadwalkan")

	item := itemPada(t, f.monitoring(t, hariLalu(2), hariLalu(2)), hariLalu(2))
	require.Equal(t, "tidak_terlaksana", item.Status)
	require.True(t, item.NeedsAction)
}

func TestMonitoringSlotTerpenuhiPertemuanDimajukanSehari(t *testing.T) {
	f := setupJadwalPertemuanService(t)
	santri := f.tambahSantri(t, "aktif")
	f.slot(t, hariLalu(3), "09:00", "dijadwalkan")
	p := f.sesiSelesai(t, hariLalu(4), "20:00", santri)

	res := f.monitoring(t, hariLalu(4), hariLalu(3))
	require.Len(t, res.Items, 1, "sesi yang sama tidak tampil dua kali")
	item := itemPada(t, res, hariLalu(3))
	require.Equal(t, "selesai", item.Status)
	require.Equal(t, hariLalu(4), item.TerlaksanaTanggal)
	require.NotNil(t, item.PertemuanID)
	require.Equal(t, p, *item.PertemuanID)
	require.Equal(t, "lengkap", item.StudentAttendance)
	require.Equal(t, "hadir", item.TeacherAttendance)
	require.Equal(t, "Materi", item.Materi)
	require.Len(t, item.Attendance, 1)
	require.False(t, item.NeedsAction)
	require.EqualValues(t, 1, res.Summary.Dinilai)
	require.EqualValues(t, 1, res.Summary.Terlaksana)
	require.EqualValues(t, 1, res.Summary.Reschedule)
	require.EqualValues(t, 0, res.Summary.TerlaksanaSesuaiJadwal)

	// Hasil sama bila hanya hari slotnya yang dibuka, dan hari pelaksanaannya
	// tetap menampilkan sesi itu.
	require.Equal(t, "selesai", itemPada(t, f.monitoring(t, hariLalu(3), hariLalu(3)), hariLalu(3)).Status)
	require.True(t, itemPada(t, f.monitoring(t, hariLalu(4), hariLalu(4)), hariLalu(4)).TanpaJadwal)
}

func TestMonitoringSlotTerpenuhiSesiTambahanHariSama(t *testing.T) {
	f := setupJadwalPertemuanService(t)
	santri := f.tambahSantri(t, "aktif")
	f.slot(t, hariLalu(2), "09:00", "dijadwalkan")
	tambahan := f.slot(t, hariLalu(2), "08:55", "selesai")
	p := f.sesiSelesai(t, hariLalu(2), "08:55", santri)
	_, err := f.db.Exec(`UPDATE jadwal_pertemuan SET is_tambahan = 1, pertemuan_id = ? WHERE id = ?`, p, tambahan)
	require.NoError(t, err)
	require.NoError(t, NewKoordinatorMonitoringService(f.querier, f.service).AddNote(f.guruLainUser, tambahan, f.kelasID, models.MonitoringNoteRequest{Note: "Catatan di sesi tambahan"}))

	res := f.monitoring(t, hariLalu(2), hariLalu(2))
	item := itemPada(t, res, hariLalu(2))
	require.Equal(t, "selesai", item.Status)
	require.False(t, item.IsTambahan)
	require.Empty(t, item.TerlaksanaTanggal)
	require.Len(t, item.Notes, 1, "catatan sesi tambahan tidak hilang")
	require.EqualValues(t, 1, res.Summary.TerlaksanaSesuaiJadwal)
}

func TestMonitoringSatuPertemuanHanyaMemenuhiSatuSlot(t *testing.T) {
	f := setupJadwalPertemuanService(t)
	santri := f.tambahSantri(t, "aktif")
	f.slot(t, hariLalu(7), "09:00", "dijadwalkan")
	f.slot(t, hariLalu(4), "09:00", "dijadwalkan")
	f.sesiSelesai(t, hariLalu(5), "09:00", santri)

	res := f.monitoring(t, hariLalu(7), hariLalu(4))
	require.Equal(t, "tidak_terlaksana", itemPada(t, res, hariLalu(7)).Status)
	require.Equal(t, "selesai", itemPada(t, res, hariLalu(4)).Status)
}

func TestMonitoringPertemuanJauhTidakMemenuhiSlot(t *testing.T) {
	f := setupJadwalPertemuanService(t)
	santri := f.tambahSantri(t, "aktif")
	f.slot(t, hariLalu(10), "09:00", "dijadwalkan")
	f.sesiSelesai(t, hariLalu(12), "09:00", santri) // dua hari sebelum slot
	f.sesiSelesai(t, hariLalu(3), "09:00", santri)  // tujuh hari sesudah slot

	res := f.monitoring(t, hariLalu(12), hariLalu(3))
	require.Equal(t, "tidak_terlaksana", itemPada(t, res, hariLalu(10)).Status)
	require.Len(t, res.Items, 3)
}

func TestJadwalRutinTidakDibuatUntukKelasTanpaSantriAktif(t *testing.T) {
	f := setupJadwalPertemuanService(t)
	santri := f.tambahSantri(t, "cuti")
	today := startOfToday()
	require.NoError(t, NewKelasService(f.querier).SetJadwalRutin(f.kelasID, f.guruUtamaUser, models.SetJadwalRutinRequest{
		Slots: []models.JadwalRutinSlotRequest{{Hari: int64(isoWeekday(today)), JamMulai: "08:00"}},
	}))
	hitung := func() int {
		t.Helper()
		var n int
		require.NoError(t, f.service.EnsureRoutineOccurrencesForClass(f.kelasID, today, today))
		require.NoError(t, f.db.QueryRow(`SELECT COUNT(*) FROM jadwal_pertemuan WHERE kelas_id = ?`, f.kelasID).Scan(&n))
		return n
	}
	require.Zero(t, hitung())

	// Santri kembali aktif: jadwal rutin berjalan lagi tanpa pengaturan ulang.
	_, err := f.db.Exec(`UPDATE santri SET status = 'aktif' WHERE id = ?`, santri)
	require.NoError(t, err)
	require.Equal(t, 1, hitung())
}

func TestJadwalGuruMenyembunyikanKelasTanpaSantriAktif(t *testing.T) {
	f := setupJadwalPertemuanService(t)
	santri := f.tambahSantri(t, "nonaktif")
	f.slot(t, hariLalu(2), "09:00", "dijadwalkan")
	berjalan := f.slot(t, hariLalu(1), "09:00", "dimulai")

	list, err := f.service.List(&f.guruUtamaID)
	require.NoError(t, err)
	require.Len(t, list, 1, "pertemuan yang masih terbuka tetap harus bisa ditutup")
	require.Equal(t, berjalan, list[0].ID)

	_, err = f.db.Exec(`UPDATE santri SET status = 'aktif' WHERE id = ?`, santri)
	require.NoError(t, err)
	list, err = f.service.List(&f.guruUtamaID)
	require.NoError(t, err)
	require.Len(t, list, 2)
}

func TestJadwalGuruMenandaiSlotYangSudahDilaksanakan(t *testing.T) {
	f := setupJadwalPertemuanService(t)
	santri := f.tambahSantri(t, "aktif")
	sudah := f.slot(t, hariLalu(3), "09:00", "dijadwalkan")
	belum := f.slot(t, hariLalu(10), "09:00", "dijadwalkan")
	f.sesiSelesai(t, hariLalu(4), "20:00", santri)

	list, err := f.service.List(&f.guruUtamaID)
	require.NoError(t, err)
	terlaksana := map[int64]string{}
	for _, item := range list {
		terlaksana[item.ID] = item.TerlaksanaTanggal
	}
	require.Equal(t, map[int64]string{sudah: hariLalu(4), belum: ""}, terlaksana)
}
