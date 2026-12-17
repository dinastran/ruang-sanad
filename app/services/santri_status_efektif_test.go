package services

import (
	"testing"

	"github.com/maulanashalihin/laju-go/app/models"
	"github.com/stretchr/testify/require"
)

func (f statusFixture) logTanggalEfektif(t *testing.T) (string, string) {
	t.Helper()
	var status, tgl string
	require.NoError(t, f.db.QueryRow(`SELECT status_baru, tanggal_efektif FROM santri_status_log WHERE santri_id = ? ORDER BY id DESC LIMIT 1`, f.santriID).Scan(&status, &tgl))
	return status, tgl
}

func nonaktifReq(tgl string) models.UpdateSantriStatusRequest {
	return models.UpdateSantriStatusRequest{Status: "nonaktif", AlasanKategori: "jadwal", TanggalEfektif: tgl}
}

func TestNonaktifTanggalEfektif(t *testing.T) {
	f := setupSantriStatus(t, 20)

	for name, tgl := range map[string]string{
		"masa depan":    "2026-09-23",
		"lebih 60 hari": "2026-07-23",
		"format salah":  "22-09-2026",
	} {
		t.Run(name, func(t *testing.T) {
			require.Error(t, f.service.UbahStatus(f.kelasID, f.santriID, f.adminID, nonaktifReq(tgl)))
		})
	}
	require.Equal(t, "aktif", f.santriRow(t).Status)

	// Exactly 60 days back is allowed; the input time stays in created_at.
	require.NoError(t, f.service.UbahStatus(f.kelasID, f.santriID, f.adminID, nonaktifReq("2026-07-24")))
	status, tgl := f.logTanggalEfektif(t)
	require.Equal(t, "nonaktif", status)
	require.Equal(t, "2026-07-24", tgl)

	// Without a date the effective date is today (WIB).
	require.NoError(t, f.service.UbahStatus(f.kelasID, f.santriID, f.adminID, models.UpdateSantriStatusRequest{Status: "aktif"}))
	require.NoError(t, f.service.UbahStatus(f.kelasID, f.santriID, f.adminID, nonaktifReq("")))
	_, tgl = f.logTanggalEfektif(t)
	require.Equal(t, "2026-09-22", tgl)
}

func TestCutiTanggalEfektifMengikutiMulaiCuti(t *testing.T) {
	f := setupSantriStatus(t, 20)
	require.ErrorContains(t, f.service.UbahStatus(f.kelasID, f.santriID, f.adminID, cutiReq("2026-07-01", "2026-09-30")), "60 hari")

	require.NoError(t, f.service.UbahStatus(f.kelasID, f.santriID, f.adminID, cutiReq("2026-09-01", "2026-09-30")))
	status, tgl := f.logTanggalEfektif(t)
	require.Equal(t, "cuti", status)
	require.Equal(t, "2026-09-01", tgl)

	// A long-running cuti that started over 60 days ago can still be edited
	// as long as its start is unchanged.
	_, err := f.db.Exec(`UPDATE santri SET cuti_mulai = '2026-06-01' WHERE id = ?`, f.santriID)
	require.NoError(t, err)
	require.NoError(t, f.service.UbahStatus(f.kelasID, f.santriID, f.adminID, cutiReq("2026-06-01", "2026-10-30")))
}

func TestPeringatanTanggalEfektif(t *testing.T) {
	f := setupSantriStatus(t, 20)
	_, err := f.db.Exec(`INSERT INTO pertemuan (id, kelas_id, pertemuan_ke, tanggal, status) VALUES
		(1, ?, 1, '2026-09-05 00:00:00+00:00', 'selesai'), (2, ?, 2, '2026-09-15 00:00:00+00:00', 'selesai')`, f.kelasID, f.kelasID)
	require.NoError(t, err)
	_, err = f.db.Exec(`INSERT INTO absensi (pertemuan_id, santri_id, status) VALUES (1, ?, 'hadir'), (2, ?, 'hadir')`, f.santriID, f.santriID)
	require.NoError(t, err)
	_, err = f.db.Exec(`INSERT INTO tagihan (santri_id, bulan_ke, pertemuan_ke, nominal, tanggal_tagih, status) VALUES
		(?, 1, 1, 100000, '2026-09-12 00:00:00 +0000 UTC', 'belum_bayar'), (?, 2, 2, 100000, '2026-09-20 00:00:00 +0000 UTC', 'batal')`, f.santriID, f.santriID)
	require.NoError(t, err)

	req := nonaktifReq("2026-09-10")
	require.NoError(t, f.service.UbahStatus(f.kelasID, f.santriID, f.adminID, req))
	w := f.service.PeringatanTanggalEfektif(f.santriID, req)
	require.Contains(t, w, "1 absensi")
	require.Contains(t, w, "1 tagihan infaq")
	require.NotContains(t, w, ",", "flash cookie value")

	// Data is left as is.
	var n int
	require.NoError(t, f.db.QueryRow(`SELECT COUNT(*) FROM absensi WHERE santri_id = ?`, f.santriID).Scan(&n))
	require.Equal(t, 2, n)

	require.Empty(t, f.service.PeringatanTanggalEfektif(f.santriID, nonaktifReq("")))
	require.Empty(t, f.service.PeringatanTanggalEfektif(f.santriID, nonaktifReq("2026-09-16")))
}

func TestKoreksiTanggalEfektif(t *testing.T) {
	f := setupSantriStatus(t, 20)
	_, err := f.service.KoreksiTanggalEfektif(f.santriID, f.adminID, models.KoreksiTanggalEfektifRequest{TanggalEfektif: "2026-09-01"})
	require.ErrorContains(t, err, "Nonaktif")

	require.NoError(t, f.service.UbahStatus(f.kelasID, f.santriID, f.adminID, nonaktifReq("")))
	// Input on 2026-08-01 (old data): the limit counts from the input date.
	_, err = f.db.Exec(`UPDATE santri_status_log SET created_at = '2026-08-01 03:00:00' WHERE santri_id = ?`, f.santriID)
	require.NoError(t, err)

	info, ok, err := f.service.StatusEfektif(f.santriID)
	require.NoError(t, err)
	require.True(t, ok)
	require.True(t, info.BisaDikoreksi)
	require.Equal(t, "2026-06-02", info.BatasMundur)
	require.Equal(t, "2026-08-01 10:00", info.DiinputPada)
	require.Equal(t, "Admin Kelas", info.DiinputOleh)

	_, err = f.service.KoreksiTanggalEfektif(f.santriID, f.adminID, models.KoreksiTanggalEfektifRequest{TanggalEfektif: "2026-06-01"})
	require.Error(t, err)
	_, err = f.service.KoreksiTanggalEfektif(f.santriID, f.adminID, models.KoreksiTanggalEfektifRequest{TanggalEfektif: "2026-09-23"})
	require.Error(t, err)
	_, err = f.service.KoreksiTanggalEfektif(f.santriID, f.adminID, models.KoreksiTanggalEfektifRequest{TanggalEfektif: "2026-07-15"})
	require.NoError(t, err)
	_, tgl := f.logTanggalEfektif(t)
	require.Equal(t, "2026-07-15", tgl)

	info, _, err = f.service.StatusEfektif(f.santriID)
	require.NoError(t, err)
	require.Equal(t, "2026-07-15", info.TanggalEfektif)
}

func TestKoreksiTanggalEfektifTanpaRiwayat(t *testing.T) {
	f := setupSantriStatus(t, 20)
	_, err := f.db.Exec(`UPDATE santri SET status = 'nonaktif', status_alasan = 'Biaya', status_alasan_kategori = 'biaya' WHERE id = ?`, f.santriID)
	require.NoError(t, err)

	_, err = f.service.KoreksiTanggalEfektif(f.santriID, f.adminID, models.KoreksiTanggalEfektifRequest{TanggalEfektif: "2026-09-01"})
	require.NoError(t, err)
	var kategori, tgl string
	require.NoError(t, f.db.QueryRow(`SELECT alasan_kategori, tanggal_efektif FROM santri_status_log WHERE santri_id = ? AND status_baru = 'nonaktif'`, f.santriID).Scan(&kategori, &tgl))
	require.Equal(t, "biaya", kategori)
	require.Equal(t, "2026-09-01", tgl)
}
