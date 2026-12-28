package services

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// runningClassCandidate puts the fixture's santri into a running Reguler
// class (one meeting held) that already has `isi` other santri.
func runningClassCandidate(t *testing.T, isi int) (*OnboardingService, int64, int64, int64, int64) {
	t.Helper()
	db, s, caseID, picID, actorID := onboardingFixture(t)
	_, err := db.Exec("INSERT INTO guru(nama,jenis_kelamin,is_aktif) VALUES ('Guru Berjalan','P',1)")
	require.NoError(t, err)
	r, err := db.Exec(`INSERT INTO kelas
 (kunci_kelas,angkatan,tipe,jenis_kelamin,level,frekuensi,jadwal,sub_index,nama_kelas,guru_id,kapasitas,jumlah_santri,is_aktif)
 VALUES ('KB-TEST','40','Reguler','P','I','1x/pekan','Sabtu, jam 19.30 WIB',1,'Kelas Berjalan',(SELECT id FROM guru WHERE nama='Guru Berjalan'),15,0,1)`)
	require.NoError(t, err)
	kelasID, _ := r.LastInsertId()
	_, err = db.Exec(`INSERT INTO pertemuan (kelas_id, pertemuan_ke, tanggal, status) VALUES (?, 1, ?, 'selesai')`, kelasID, time.Now().AddDate(0, 0, -7))
	require.NoError(t, err)
	for i := 0; i < isi; i++ {
		_, err = db.Exec(`INSERT INTO santri (nama, status, kelas_id, jenis_kelamin) VALUES ('Lama', 'aktif', ?, 'P')`, kelasID)
		require.NoError(t, err)
	}
	_, err = db.Exec("UPDATE santri SET kelas_id=?, is_lengkap=1 WHERE id=(SELECT santri_id FROM onboarding_cases WHERE id=?)", kelasID, caseID)
	require.NoError(t, err)
	ctx := context.Background()
	require.NoError(t, s.AssignPIC(ctx, caseID, picID, actorID))
	require.NoError(t, s.Move(ctx, caseID, actorID, "matching_kelas", "", ""))
	require.NoError(t, s.Move(ctx, caseID, actorID, "waiting_kuota", "", ""))
	return s, caseID, actorID, kelasID, picID
}

// A running class needs no quota target or exception: the new santri joins
// as long as the class stays within its kapasitas.
func TestOnboardingKelasBerjalanSiapTanpaTargetKuota(t *testing.T) {
	s, caseID, actorID, _, _ := runningClassCandidate(t, 9)
	ctx := context.Background()
	require.NoError(t, s.Move(ctx, caseID, actorID, "siap_mulai", "", ""))
	today := time.Now().In(onboardingWIB).Format(time.DateOnly)
	require.NoError(t, s.Move(ctx, caseID, actorID, "masuk_kelas", "", today))

	board, err := s.ClassControls(ctx)
	require.NoError(t, err)
	require.Len(t, board.Classes, 1)
	c := board.Classes[0]
	require.True(t, c.Berjalan)
	require.False(t, c.VacancyRequired, "running classes need no vacancy alert")
	require.True(t, c.CanStart)
}

// Admin Kelas may place a santri in a class that already has 10 when the guru
// agrees; the card must then still be able to reach Masuk Kelas.
func TestOnboardingKelasBerjalanLebihSepuluhBisaSelesai(t *testing.T) {
	s, caseID, actorID, _, _ := runningClassCandidate(t, 10)
	ctx := context.Background()
	board, err := s.ClassControls(ctx)
	require.NoError(t, err)
	require.EqualValues(t, 11, board.Classes[0].JumlahSantri)
	require.True(t, board.Classes[0].CanStart)

	require.NoError(t, s.Move(ctx, caseID, actorID, "siap_mulai", "", ""))
	today := time.Now().In(onboardingWIB).Format(time.DateOnly)
	require.NoError(t, s.Move(ctx, caseID, actorID, "masuk_kelas", "", today))
}

func TestOnboardingKelasBerjalanLewatKapasitasDitolak(t *testing.T) {
	s, caseID, actorID, _, _ := runningClassCandidate(t, 15)
	ctx := context.Background()
	err := s.Move(ctx, caseID, actorID, "siap_mulai", "", "")
	require.ErrorIs(t, err, ErrOnboardingInvalid)
	require.Contains(t, err.Error(), "kapasitas 15")
	board, err := s.ClassControls(ctx)
	require.NoError(t, err)
	require.False(t, board.Classes[0].CanStart)
}

// The CS AI picked a running-class slot: the card suggests classes in it.
func TestOnboardingKartuSaranKelasBerjalan(t *testing.T) {
	db, s, caseID, _, _ := onboardingFixture(t)
	_, err := db.Exec("INSERT INTO guru(nama,jenis_kelamin,is_aktif) VALUES ('Guru A','P',1)")
	require.NoError(t, err)
	for i, isi := range []int{6, 10, 8} {
		r, err := db.Exec(`INSERT INTO kelas
 (kunci_kelas,angkatan,tipe,jenis_kelamin,level,frekuensi,jadwal,sub_index,nama_kelas,guru_id,kapasitas,is_aktif)
 VALUES ('KB-S'||?,'40','Reguler','P','II','1x/pekan','Sabtu, jam 19.30 WIB',1,'Sabtu '||?,(SELECT id FROM guru WHERE nama='Guru A'),15,1)`, i, i)
		require.NoError(t, err)
		k, _ := r.LastInsertId()
		_, err = db.Exec(`INSERT INTO pertemuan (kelas_id, pertemuan_ke, tanggal, status) VALUES (?, 1, ?, 'selesai')`, k, time.Now().AddDate(0, 0, -7))
		require.NoError(t, err)
		for j := 0; j < isi; j++ {
			_, err = db.Exec(`INSERT INTO santri (nama, status, kelas_id, jenis_kelamin) VALUES ('Lama', 'aktif', ?, 'P')`, k)
			require.NoError(t, err)
		}
	}
	_, err = db.Exec(`INSERT INTO leads (wa_chat_id, nama, jadwal_kode, santri_id, status)
		VALUES ('62811@s.whatsapp.net', 'Calon', 'kb-p-6-1930', (SELECT santri_id FROM onboarding_cases WHERE id=?), 'won')`, caseID)
	require.NoError(t, err)

	board, err := s.Board(context.Background(), 1)
	require.NoError(t, err)
	require.Len(t, board.Cases, 1)
	saran := board.Cases[0].SaranKelas
	require.Len(t, saran, 2, "full class is not suggested")
	require.Equal(t, "Sabtu 2", saran[0].Nama, "fuller class first keeps classes compact")
	require.EqualValues(t, 2, saran[0].Sisa)
}

func TestOnboardingBatasHPlus7(t *testing.T) {
	start := time.Date(2026, 10, 29, 23, 59, 0, 0, onboardingWIB)
	require.Equal(t, "2026-11-06T00:00:00+07:00", OnboardingDeadline(start).In(onboardingWIB).Format(time.RFC3339), "H0 = 29 Oct, H7 ends 5 Nov")

	now := time.Date(2026, 11, 1, 10, 0, 0, 0, onboardingWIB) // H3
	require.False(t, onboardingRawan(OnboardingDeadline(start), now))
	require.True(t, onboardingRawan(OnboardingDeadline(start), now.AddDate(0, 0, 2)), "H5: last three days")
	require.False(t, onboardingRawan(OnboardingDeadline(start), now.AddDate(0, 0, 5)), "H8 is overdue, not at risk")
	// A case opened under the old H+14 rule keeps its own deadline.
	lama := start.AddDate(0, 0, 15)
	require.False(t, onboardingRawan(lama, now.AddDate(0, 0, 2)))
}
