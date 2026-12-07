package services

import (
	"testing"
	"time"

	"github.com/maulanashalihin/laju-go/app/models"
	"github.com/stretchr/testify/require"
)

// kelasBerjalan inserts a running class (one finished meeting) with n active
// santri and returns its id.
func (f *leadFixture) kelasBerjalan(t *testing.T, gender, level, tipe, jadwal string, n int) int64 {
	t.Helper()
	res, err := f.db.Exec(`INSERT INTO guru (nama, is_aktif) VALUES ('Guru ' || (SELECT COUNT(*) FROM guru), 1)`)
	require.NoError(t, err)
	guru, _ := res.LastInsertId()
	res, err = f.db.Exec(`INSERT INTO kelas (kunci_kelas, angkatan, tipe, jenis_kelamin, level, frekuensi, jadwal, nama_kelas, guru_id, kapasitas, is_aktif)
		VALUES (? || (SELECT COUNT(*) FROM kelas), '40', ?, ?, ?, '1x/pekan', ?, ?, ?, 15, 1)`, jadwal+gender+level+tipe, tipe, gender, level, jadwal, gender+" "+level+" "+jadwal, guru)
	require.NoError(t, err)
	id, _ := res.LastInsertId()
	_, err = f.db.Exec(`INSERT INTO pertemuan (kelas_id, pertemuan_ke, tanggal, status) VALUES (?, 1, ?, 'selesai')`, id, f.clock.AddDate(0, 0, -7))
	require.NoError(t, err)
	for i := 0; i < n; i++ {
		_, err = f.db.Exec(`INSERT INTO santri (nama, status, kelas_id, jenis_kelamin) VALUES ('S', 'aktif', ?, ?)`, id, gender)
		require.NoError(t, err)
	}
	return id
}

func jadwalByKode(list []models.JadwalPenawaranResponse, kode string) (models.JadwalPenawaranResponse, bool) {
	for _, j := range list {
		if j.Kode == kode {
			return j, true
		}
	}
	return models.JadwalPenawaranResponse{}, false
}

func TestJadwalKelasBerjalanDigabungPerSlot(t *testing.T) {
	f := setupLeadFixture(t)
	svc := NewJadwalPenawaranService(f.querier)
	svc.now = func() time.Time { return f.clock }
	f.kelasBerjalan(t, "P", "I", "Reguler", "Sabtu, jam 19.30 WIB", 7)
	f.kelasBerjalan(t, "P", "II", "Reguler", "Sabtu, jam 19.30 WIB", 9)
	f.kelasBerjalan(t, "P", "II", "Reguler", "Sabtu, jam 19.30 WIB", 12) // over 10: no seats
	f.kelasBerjalan(t, "P", "III", "Reguler", "Sabtu, jam 19.30 WIB", 2) // Talaqqi: excluded
	f.kelasBerjalan(t, "P", "I", "Private", "Sabtu, jam 19.30 WIB", 1)   // Private: excluded
	f.kelasBerjalan(t, "L", "I", "Reguler", "Selasa, jam 20.00 WIB & Jumat, jam 20.00 WIB", 4)
	f.kelasBerjalan(t, "L", "I", "Reguler", "Selasa, jam 20.00 WIB & Jumat, jam 19.30 WIB", 1) // two times: unreadable

	open, err := svc.Open(t.Context(), "P")
	require.NoError(t, err)
	sabtu, ok := jadwalByKode(open, "kb-p-6-1930")
	require.True(t, ok, "running akhwat classes on Saturday 19.30 form one slot")
	require.Equal(t, models.JadwalSumberKelasBerjalan, sabtu.Sumber)
	require.Equal(t, "Sabtu 19.30–21.00 WIB", sabtu.Label)
	require.Equal(t, "P", sabtu.Gender)
	require.EqualValues(t, 4, sabtu.SisaAkhwat, "(10-7)+(10-9)+0")
	require.Zero(t, sabtu.SisaIkhwan)
	require.Contains(t, sabtu.Catatan, "sudah berjalan")
	require.Empty(t, sabtu.Kelas, "class names are not sent to CS AI")
	require.Equal(t, "kb-p-6-1930", open[0].Kode, "running classes are offered first")

	all, err := svc.List(t.Context())
	require.NoError(t, err)
	selasa, ok := jadwalByKode(all, "kb-l-25-2000")
	require.True(t, ok)
	require.Equal(t, 2, selasa.Frekuensi)
	require.EqualValues(t, 6, selasa.SisaIkhwan)
	require.Len(t, selasa.Kelas, 1, "admin page lists the classes behind a slot")
	sabtuAdmin, _ := jadwalByKode(all, "kb-p-6-1930")
	require.Len(t, sabtuAdmin.Kelas, 3)
	n := 0
	for _, j := range all {
		if j.Sumber == models.JadwalSumberKelasBerjalan {
			n++
		}
	}
	require.Equal(t, 2, n, "Talaqqi, Private and unreadable schedules make no slot")
}

func TestJadwalKelasBerjalanKursiDipakaiSampaiMasukKelas(t *testing.T) {
	f := setupLeadFixture(t)
	svc := NewJadwalPenawaranService(f.querier)
	svc.now = func() time.Time { return f.clock }
	kelas := f.kelasBerjalan(t, "P", "I", "Reguler", "Sabtu, jam 19.30 WIB", 8)
	_, err := svc.List(t.Context())
	require.NoError(t, err)

	f.ingest(t,
		leadEvent("evt_kb0", "message.in", "2026-10-24T03:00:00Z", map[string]string{"wa_message_id": "W0", "body": "mau sabtu malam"}),
		leadEvent("evt_kb1", "schedule.selected", "2026-10-24T03:01:00Z", map[string]string{"jadwal_kode": "kb-p-6-1930", "wa_message_id": "W1"}))
	l := f.lead(t)
	require.Equal(t, "kb-p-6-1930", l.JadwalKode, "the CS AI may pick a running-class slot")
	_, err = f.db.Exec(`UPDATE leads SET jenis_kelamin = 'P', verified_at = ?, stage = 'terverifikasi' WHERE id = ?`, f.clock, l.ID)
	require.NoError(t, err)
	list, err := svc.List(t.Context())
	require.NoError(t, err)
	j, _ := jadwalByKode(list, "kb-p-6-1930")
	require.EqualValues(t, 1, j.SisaAkhwat, "paid santri waiting for placement holds a seat")

	res, err := f.db.Exec(`INSERT INTO santri (nama, status, jenis_kelamin) VALUES ('Baru', 'aktif', 'P')`)
	require.NoError(t, err)
	sid, _ := res.LastInsertId()
	_, err = f.db.Exec(`UPDATE leads SET santri_id = ?, status = 'won' WHERE id = ?`, sid, l.ID)
	require.NoError(t, err)
	list, _ = svc.List(t.Context())
	j, _ = jadwalByKode(list, "kb-p-6-1930")
	require.EqualValues(t, 1, j.SisaAkhwat, "converted but not placed: still held")

	_, err = f.db.Exec(`UPDATE santri SET status = 'tidak_lanjut' WHERE id = ?`, sid)
	require.NoError(t, err)
	list, _ = svc.List(t.Context())
	j, _ = jadwalByKode(list, "kb-p-6-1930")
	require.EqualValues(t, 2, j.SisaAkhwat, "santri who stopped before placement frees the seat")
	_, err = f.db.Exec(`UPDATE santri SET status = 'aktif' WHERE id = ?`, sid)
	require.NoError(t, err)

	_, err = f.db.Exec(`UPDATE santri SET kelas_id = ? WHERE id = ?`, kelas, sid)
	require.NoError(t, err)
	list, _ = svc.List(t.Context())
	j, _ = jadwalByKode(list, "kb-p-6-1930")
	require.EqualValues(t, 1, j.SisaAkhwat, "placed: counted once, as class occupancy")

	// Class leaves the eligible set: slot is emptied and closed.
	_, err = f.db.Exec(`UPDATE kelas SET is_aktif = 0 WHERE id = ?`, kelas)
	require.NoError(t, err)
	open, err := svc.Open(t.Context(), "")
	require.NoError(t, err)
	_, ok := jadwalByKode(open, "kb-p-6-1930")
	require.False(t, ok)
	_, err = f.db.Exec(`UPDATE kelas SET is_aktif = 1 WHERE id = ?`, kelas)
	require.NoError(t, err)
	open, _ = svc.Open(t.Context(), "")
	_, ok = jadwalByKode(open, "kb-p-6-1930")
	require.True(t, ok, "reopened when classes are back")
}

func TestJadwalKelasBerjalanTidakBisaDiubahManual(t *testing.T) {
	f := setupLeadFixture(t)
	svc := NewJadwalPenawaranService(f.querier)
	svc.now = func() time.Time { return f.clock }
	f.kelasBerjalan(t, "P", "I", "Reguler", "Sabtu, jam 19.30 WIB", 3)
	list, err := svc.List(t.Context())
	require.NoError(t, err)
	j, _ := jadwalByKode(list, "kb-p-6-1930")

	require.Error(t, svc.Create(t.Context(), models.JadwalPenawaranRequest{Kode: "kb-x", Hari: "1", JamMulai: "19:30", JamSelesai: "21:00", KuotaPerGender: 5}), "kb- prefix is reserved")
	require.Error(t, svc.Delete(t.Context(), j.ID))
	require.Error(t, svc.ResetPeriode(t.Context(), j.ID))
	// Update only opens/closes it; schedule and quota stay automatic.
	require.NoError(t, svc.Update(t.Context(), j.ID, models.JadwalPenawaranRequest{Hari: "1", JamMulai: "06:00", JamSelesai: "07:30", KuotaPerGender: 99, IsBuka: false, Urutan: 3}))
	list, _ = svc.List(t.Context())
	j, _ = jadwalByKode(list, "kb-p-6-1930")
	require.False(t, j.IsBuka, "admin can close a slot and the sync keeps it closed")
	require.Equal(t, "6", j.Hari)
	require.EqualValues(t, 7, j.SisaAkhwat)
}
