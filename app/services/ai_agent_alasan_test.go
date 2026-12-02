package services

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestAIAgentRekapAlasanNonaktif(t *testing.T) {
	s, _, db := setupAIAgent(t)
	for _, st := range []string{
		`INSERT INTO santri (id,nama,status,status_alasan,status_alasan_kategori,kelas_id,tanggal_daftar,no_wa) VALUES
		 (20,'Hana','nonaktif','Jadwal tidak cocok: shift malam','jadwal',1,'2026-01-05','081200000020'),
		 (21,'Irfan','nonaktif','Jadwal tidak cocok','jadwal',1,'2026-01-06',''),
		 (22,'Jamal','nonaktif','Biaya','biaya',2,'2026-01-07',''),
		 (23,'Kiki','nonaktif','pindah kota','',2,'2026-01-08','')`,
		`INSERT INTO santri_status_log (santri_id,kelas_id,status_lama,status_baru,alasan,alasan_kategori,created_at) VALUES
		 (20,1,'aktif','nonaktif','Jadwal tidak cocok: shift malam','jadwal','2026-02-10 03:00:00'),
		 (21,1,'aktif','nonaktif','Jadwal tidak cocok','jadwal','2026-03-02 03:00:00'),
		 (22,2,'aktif','nonaktif','Biaya','biaya','2026-03-03 03:00:00'),
		 (23,2,'aktif','nonaktif','pindah kota','','2026-01-20 03:00:00'),
		 (22,2,'aktif','nonaktif','Di luar periode','biaya','2025-01-01 03:00:00')`,
	} {
		_, err := db.Exec(st)
		require.NoError(t, err, st)
	}
	p := aiPrincipal("super_admin", 1)

	text, isErr := callTool(t, s, p, "rekap_alasan_nonaktif", `{}`)
	require.False(t, isErr, text)
	require.NotContains(t, text, "081200000020", "tanpa kontak")
	var out struct {
		Total       int64 `json:"total_nonaktif"`
		Belum       int64 `json:"belum_dikategorikan"`
		PerKategori []struct {
			Kategori string `json:"kategori"`
			Jumlah   int64  `json:"jumlah"`
		} `json:"per_kategori"`
		PerBulan []struct {
			Bulan string `json:"bulan"`
			Total int64  `json:"total"`
		} `json:"per_bulan"`
		PerGuru []struct {
			Nama  string `json:"nama"`
			Total int64  `json:"total"`
		} `json:"per_guru"`
		Contoh []struct {
			Alasan string `json:"alasan"`
		} `json:"contoh_belum_dikategorikan"`
	}
	require.NoError(t, json.Unmarshal([]byte(text), &out))
	require.EqualValues(t, 4, out.Total, "default 6 bulan terakhir, log 2025 tidak ikut")
	require.EqualValues(t, 1, out.Belum)
	require.Equal(t, "jadwal", out.PerKategori[0].Kategori)
	require.EqualValues(t, 2, out.PerKategori[0].Jumlah)
	require.Equal(t, "belum_dikategorikan", out.PerKategori[len(out.PerKategori)-1].Kategori)
	require.Len(t, out.PerBulan, 3)
	require.Equal(t, "2026-01", out.PerBulan[0].Bulan)
	require.Equal(t, "pindah kota", out.Contoh[0].Alasan)
	require.Len(t, out.PerGuru, 2)

	// Satu kategori + filter guru: daftar santrinya.
	text, isErr = callTool(t, s, p, "rekap_alasan_nonaktif", `{"kategori":"jadwal","guru_id":1}`)
	require.False(t, isErr, text)
	var daftar struct {
		Total  int64 `json:"total_nonaktif"`
		Santri []struct {
			Nama string `json:"nama"`
		} `json:"santri"`
	}
	require.NoError(t, json.Unmarshal([]byte(text), &daftar))
	require.EqualValues(t, 2, daftar.Total)
	require.Len(t, daftar.Santri, 2)

	_, isErr = callTool(t, s, p, "rekap_alasan_nonaktif", `{"kategori":"bosan"}`)
	require.True(t, isErr)
	_, isErr = callTool(t, s, aiPrincipal("cs", 5), "rekap_alasan_nonaktif", `{}`)
	require.True(t, isErr, "cs tidak punya akses")

	// daftar_santri: filter kategori dan field alasan.
	text, isErr = callTool(t, s, p, "daftar_santri", `{"alasan_kategori":"jadwal"}`)
	require.False(t, isErr, text)
	require.Contains(t, text, `"status_alasan_kategori":"jadwal"`)
	require.Contains(t, text, "Hana")
	require.NotContains(t, text, "Jamal")
	text, isErr = callTool(t, s, p, "daftar_santri", `{"alasan_kategori":"belum_dikategorikan"}`)
	require.False(t, isErr, text)
	require.Contains(t, text, "Kiki")
	require.NotContains(t, text, "Hana")

	// detail_santri: kategori di profil dan riwayat.
	text, isErr = callTool(t, s, p, "detail_santri", `{"santri_id":20}`)
	require.False(t, isErr, text)
	require.Contains(t, text, `"status_alasan_kategori":"jadwal"`)
	require.Contains(t, text, `"alasan_kategori":"jadwal"`)
}
