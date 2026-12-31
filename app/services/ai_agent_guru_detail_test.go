package services

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/maulanashalihin/laju-go/app/queries"
)

func guruDetailAgent(t *testing.T) *AIAgentService {
	t.Helper()
	s, db := fiturAgent(t)
	q := queries.NewQuerier(db)
	s.fitur.Guru = NewGuruService(q)
	s.fitur.ProfilGuru = NewGuruProfilService(q, t.TempDir(), t.TempDir())
	s.fitur.AvailableGuru = NewGuruAvailabilityService(q)
	s.fitur.LevelGuru = NewGuruTeachingLevelsService(q)
	s.fitur.RiayahGuru = NewRiayahService(q)
	for _, st := range []string{
		`UPDATE guru SET gelar='Lc.', jenis_kelamin='L', status='tetap', user_id=6, foto='/storage/guru-foto/g1-acak.jpg' WHERE id=1`,
		`INSERT INTO guru_profil (guru_id,tempat_lahir,tanggal_lahir,status_nikah,domisili,ringkasan,riwayat_pendidikan,sanad,hafalan_juz)
		 VALUES (1,'Garut','1990-05-01','menikah','Bandung','Pengajar tahsin','LIPIA','Sanad Hafs dari Syaikh X',30)`,
		`INSERT INTO guru_kompetensi (guru_id,hafalan_quran,sanad_qiroah) VALUES (1,3,2)`,
		`INSERT INTO guru_availability (guru_id,hari,jam_mulai,jam_selesai,berlaku_mulai) VALUES (1,1,'19:30','21:00','2026-01-01')`,
		`INSERT INTO guru_dokumen (guru_id,jenis,nama_file,path,mime,ukuran,keterangan,uploaded_by) VALUES
		 (1,'ijazah','ijazah.pdf','/rahasia/dok-1.pdf','application/pdf',204800,'S1',1),
		 (1,'bacaan','bacaan.mp3','/rahasia/vn-1.mp3','audio/mpeg',512000,'Al-Fatihah',1)`,
		`INSERT INTO catatan_riayah (guru_id,author_user_id,target_type,target_id,catatan) VALUES (1,4,'guru',1,'Sudah dibina soal ketepatan waktu')`,
	} {
		_, err := db.Exec(st)
		require.NoError(t, err, st)
	}
	return s
}

func TestAIDetailGuruIsiHalaman(t *testing.T) {
	s := guruDetailAgent(t)
	p := aiPrincipal("koordinator_guru", 4)
	got := fiturCall(t, s, p, "detail_guru", map[string]any{"guru_id": 1})

	data := got["data_guru"].(map[string]any)
	require.Equal(t, "Ustadz Ali", data["nama"])
	require.Equal(t, "Lc.", data["gelar"])
	require.Equal(t, "Guru Tetap", data["status"])
	require.Equal(t, true, data["akun_login"].(map[string]any)["terhubung"])

	profil := got["profil_lengkap"].(map[string]any)
	require.Equal(t, "LIPIA", profil["riwayat_pendidikan"])
	require.Equal(t, "Sanad Hafs dari Syaikh X", profil["sanad"])

	komp := got["kompetensi"].([]any)
	require.Len(t, komp, 8)
	require.Equal(t, "Bersanad", komp[0].(map[string]any)["tingkat"])

	av := got["jadwal_available"].([]any)
	require.Len(t, av, 1)
	require.Equal(t, "Senin", av[0].(map[string]any)["hari"])

	require.Len(t, got["dokumen_pendukung"].([]any), 1)
	rek := got["rekaman_bacaan"].([]any)
	require.Len(t, rek, 1)
	require.Equal(t, "Al-Fatihah", rek[0].(map[string]any)["keterangan"])

	riayah := got["catatan_riayah_guru"].(map[string]any)
	require.EqualValues(t, 1, riayah["total"])
	require.Contains(t, got, "izin_level_mengajar")

	// Tanpa izin kontak: kontak, data pribadi, dan foto tidak keluar.
	for _, k := range []string{"no_wa", "email", "foto_profil_url", "foto"} {
		require.NotContains(t, data, k)
	}
	for _, k := range []string{"tanggal_lahir", "status_nikah", "domisili"} {
		require.NotContains(t, profil, k)
	}
	require.NotContains(t, data["akun_login"].(map[string]any), "email_akun")
}

func TestAIDetailGuruIzinKontak(t *testing.T) {
	s := guruDetailAgent(t)
	p := aiPrincipal("super_admin", 1)
	p.CanReadContact = true
	text, isErr := callTool(t, s, p, "detail_guru", `{"guru_id":1}`)
	require.False(t, isErr, text)
	got := decodeAI(t, text)

	data := got["data_guru"].(map[string]any)
	require.Equal(t, "081234567890", data["no_wa"])
	require.Equal(t, "https://dash.test/storage/guru-foto/g1-acak.jpg", data["foto_profil_url"])
	profil := got["profil_lengkap"].(map[string]any)
	require.Equal(t, "1990-05-01", profil["tanggal_lahir"])
	require.Equal(t, "Bandung", profil["domisili"])

	// Berkas privat tidak pernah keluar, juga untuk token berizin kontak.
	require.NotContains(t, text, "/rahasia/")
	require.NotContains(t, text, "\"path\"")
}

func TestAIFotoGuruURL(t *testing.T) {
	p := aiPrincipal("super_admin", 1)
	require.Equal(t, "", aiFotoGuruURL(p, ""))
	require.Equal(t, "https://dash.test/storage/guru-foto/a.jpg", aiFotoGuruURL(p, "/storage/guru-foto/a.jpg"))
	require.Equal(t, "https://cdn.test/a.jpg", aiFotoGuruURL(p, "https://cdn.test/a.jpg"))
	require.Equal(t, "", aiFotoGuruURL(p, "javascript:alert(1)"))
}

func TestAIDetailGuruDitolakUntukAdminKelas(t *testing.T) {
	s := guruDetailAgent(t)
	_, isErr := callTool(t, s, aiPrincipal("admin_kelas", 3), "detail_guru", `{"guru_id":1}`)
	require.True(t, isErr)
}
