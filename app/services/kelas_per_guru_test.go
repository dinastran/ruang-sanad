package services

import (
	"context"
	"testing"

	"github.com/maulanashalihin/laju-go/app/models"
	"github.com/stretchr/testify/require"
)

func TestKelasPerGuruMenghitungKelasDanSantri(t *testing.T) {
	db, querier := setupSantriDatabase(t)
	exec := func(query string, args ...any) {
		t.Helper()
		_, err := db.Exec(query, args...)
		require.NoError(t, err)
	}
	exec(`INSERT INTO level (kode, nama, urutan) VALUES ('I', 'PT', 1), ('II', 'TQ', 2), ('III', 'TALAQQI', 3)`)
	exec(`INSERT INTO guru (id, nama, gelar, is_aktif) VALUES
		(1, 'Zaid', 'Lc.', 1), (2, 'Ahmad', '', 1), (3, 'Tanpa Kelas', '', 1), (4, 'Sudah Keluar', '', 0), (5, 'Nonaktif Mengajar', '', 0)`)
	kelas := func(id int, guru any, tipe, level, jadwal string, aktif int) {
		exec(`INSERT INTO kelas (id, kunci_kelas, angkatan, tipe, jenis_kelamin, level, frekuensi, jadwal, sub_index, nama_kelas, guru_id, kapasitas, jumlah_santri, is_aktif)
			VALUES (?, ?, '40', ?, 'P', ?, '1x/pekan', ?, 1, ?, ?, 15, 0, ?)`, id, id, tipe, level, jadwal, "Kelas", guru, aktif)
	}
	kelas(10, 1, "Private", "I", "Sabtu, jam 08.30 WIB", 1)
	kelas(11, 1, "Reguler", "II", "Senin, jam 20.00 WIB", 1)
	kelas(12, 1, "Reguler", "III", "Ahad, jam 07.00 WIB", 0) // nonaktif, masih berisi santri
	kelas(13, 2, "Reguler", "III", "Ahad, jam 09.00 WIB", 0) // nonaktif, kosong
	kelas(14, nil, "Reguler", "III", "Rabu, jam 09.00 WIB", 1)
	kelas(15, 5, "Private", "III", "Kamis, jam 09.00 WIB", 1)
	santri := func(id int, nama, status, level string, kelasID any) {
		exec(`INSERT INTO santri (id, nama, status, level, kelas_id) VALUES (?, ?, ?, ?, ?)`, id, nama, status, level, kelasID)
	}
	santri(100, "Santri A", "aktif", "I", 10)
	santri(101, "siti", "aktif", "I", 11)
	santri(102, "Rahma", "cuti", "II", 11)
	santri(103, "Berhenti", "tidak_lanjut", "II", 11)
	santri(104, "Nonaktif", "nonaktif", "II", 11)
	santri(105, "Tertinggal", "aktif", "III", 12)
	santri(106, "Belum Punya Kelas", "aktif", "I", nil)

	hasil, err := NewKelasService(querier).PerGuru(context.Background())
	require.NoError(t, err)

	nama := make([]string, len(hasil.Guru))
	for i, g := range hasil.Guru {
		nama[i] = g.Nama
		require.NotNil(t, g.Kelas, "kelas harus [] di JSON, bukan null")
	}
	require.Equal(t, []string{"Ahmad", "Nonaktif Mengajar", "Tanpa Kelas", "Zaid", ""}, nama,
		"guru aktif semua tampil, guru nonaktif hanya bila masih mengajar, kelas tanpa guru paling akhir")

	zaid := hasil.Guru[3]
	require.EqualValues(t, 1, zaid.GuruID)
	require.Equal(t, "Lc.", zaid.Gelar)
	require.True(t, zaid.IsAktif)
	require.Equal(t, 2, zaid.JumlahKelas, "kelas nonaktif tidak dihitung")
	require.Equal(t, 3, zaid.JumlahSantri, "aktif + cuti")
	require.Equal(t, 1, zaid.JumlahCuti)
	require.Len(t, zaid.Kelas, 2)
	var reguler models.KelasPerGuruKelas
	for _, k := range zaid.Kelas {
		if k.ID == 11 {
			reguler = k
		}
	}
	require.Equal(t, "Reguler 1x · PT & TQ", reguler.Judul, "level campur tampil semua")
	require.Equal(t, "Senin 20.00", reguler.Jadwal)
	require.Equal(t, []models.KelasPerGuruSantri{
		{ID: 102, Nama: "Rahma", Status: "cuti"},
		{ID: 101, Nama: "siti", Status: "aktif"},
	}, reguler.Santri)

	require.Zero(t, hasil.Guru[0].JumlahKelas, "Ahmad hanya punya kelas nonaktif")
	require.False(t, hasil.Guru[1].IsAktif)
	require.Equal(t, 1, hasil.Guru[1].JumlahKelas)
	require.Zero(t, hasil.Guru[2].JumlahKelas)

	tanpaGuru := hasil.Guru[4]
	require.Zero(t, tanpaGuru.GuruID)
	require.Equal(t, 1, tanpaGuru.JumlahKelas)
	require.NotNil(t, tanpaGuru.Kelas[0].Santri)
	require.Empty(t, tanpaGuru.Kelas[0].Santri)

	require.Len(t, hasil.KelasNonaktif, 1, "kelas nonaktif yang kosong tidak perlu dibereskan")
	require.EqualValues(t, 12, hasil.KelasNonaktif[0].ID)
	require.Equal(t, "Zaid", hasil.KelasNonaktif[0].GuruNama)
	require.Equal(t, "Tertinggal", hasil.KelasNonaktif[0].Santri[0].Nama)
}

func TestKelasPerGuruDataKosong(t *testing.T) {
	_, querier := setupSantriDatabase(t)
	hasil, err := NewKelasService(querier).PerGuru(context.Background())
	require.NoError(t, err)
	require.NotNil(t, hasil.Guru)
	require.Empty(t, hasil.Guru, "tanpa kelas tak bertuan, baris 'Belum ada guru' tidak muncul")
	require.NotNil(t, hasil.KelasNonaktif)
}

func TestJudulKelasRapi(t *testing.T) {
	for _, tc := range []struct {
		tipe, frekuensi string
		level           []string
		sub             int64
		want            string
	}{
		{"Private", "1x/pekan", []string{"PT"}, 1, "Private 1x · PT"},
		{"Reguler", "2x/pekan", []string{"PT", "TQ"}, 1, "Reguler 2x · PT & TQ"},
		{"Private", "16x pertemuan", []string{"TALAQQI"}, 1, "Private 16x pertemuan · Talaqqi"},
		{"Reguler", "1x/pekan", []string{"TQ"}, 2, "Reguler 1x · TQ · Kelas 2"},
		{"", "", []string{"TALAQQI"}, 1, "Talaqqi"},
		{"Reguler", "1x/pekan", nil, 1, "Reguler 1x"},
	} {
		require.Equal(t, tc.want, judulKelasRapi(tc.tipe, tc.frekuensi, tc.level, tc.sub))
	}
}

func TestJadwalKelasRapi(t *testing.T) {
	for jadwal, want := range map[string]string{
		"Sabtu, jam 08.30 WIB":                         "Sabtu 08.30",
		"Selasa, jam 05.00 WIB & Kamis, jam 05.00 WIB": "Selasa 05.00 & Kamis 05.00",
		"Senin & Kamis, jam 19.30 WIB":                 "Senin & Kamis 19.30",
		"Fleksibel":                                    "Fleksibel",
		"":                                             "",
	} {
		require.Equal(t, want, jadwalKelasRapi(jadwal))
	}
}
