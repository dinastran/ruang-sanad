package services

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestKlasifikasiBalasan(t *testing.T) {
	for _, c := range []struct {
		isi, jenis, status string
	}{
		{"maaf ustadz saya izin malam ini ada acara keluarga", BalasanIzin, "izin"},
		{"Assalamualaikum kak, hari ini saya tidak bisa hadir", BalasanIzin, "izin"},
		{"afwan ga bisa ikut kelas, lagi demam", BalasanIzin, "sakit"},
		{"Ustadzah saya sakit, mohon izin", BalasanIzin, "sakit"},
		{"berhalangan hadir kak 🙏", BalasanIzin, "izin"},
		{"izin bertanya ustadz, halaman berapa?", BalasanLain, ""},
		{"kak saya gak bisa masuk zoom", BalasanLain, ""},
		{"siap ustadz, terima kasih 🙏", BalasanUcapan, ""},
		{"Ok kak", BalasanUcapan, ""},
		{"Jazakallahu khairan", BalasanUcapan, ""},
		{"👍🏻", BalasanUcapan, ""},
		{"siap, link nya yang mana ya?", BalasanLain, ""},
		{"Alhamdulillah baik Kak, tapi jadwalnya agak bentrok", BalasanLain, ""},
	} {
		jenis, status := KlasifikasiBalasan(c.isi)
		require.Equal(t, c.jenis, jenis, c.isi)
		require.Equal(t, c.status, status, c.isi)
	}
}

// izinSetup sends tomorrow's 19:30 reminders, then puts the clock at hm tomorrow.
func izinSetup(t *testing.T) *pengingatFixture {
	t.Helper()
	f := setupPengingat(t, "19:30")
	f.clock = f.wib(t, f.besok, "15:30")
	f.rencanakan(t)
	f.kirimSemua(t)
	return f
}

var izinPesanNo int

func (f *pengingatFixture) balasSantri(t *testing.T, chat, isi, hm string) {
	t.Helper()
	izinPesanNo++
	ts := f.wib(t, f.besok, hm).UTC().Format(time.RFC3339)
	raw := []byte(fmt.Sprintf(`{"event":"message","session_id":"","payload":{"id":"IZ%d","chat_id":%q,"timestamp":%q,"is_from_me":false,"body":%q}}`, izinPesanNo, chat, ts, isi))
	res, err := f.sapa.TerimaWebhook(context.Background(), raw)
	require.NoError(t, err)
	require.True(t, res.Disimpan, res.Alasan)
}

func (f *pengingatFixture) usulan(t *testing.T, santriID int64) (id int64, status, statusUsulan string) {
	t.Helper()
	err := f.db.QueryRow(`SELECT id, status, status_usulan FROM izin_usulan WHERE santri_id = ? AND jadwal_pertemuan_id = ?`, santriID, f.jadwalID).Scan(&id, &status, &statusUsulan)
	if err != nil {
		return 0, "", ""
	}
	return id, status, statusUsulan
}

func (f *pengingatFixture) statusPercakapan(t *testing.T, santriID int64) string {
	t.Helper()
	var st string
	require.NoError(t, f.db.QueryRow(`SELECT status FROM sapa_percakapan WHERE santri_id = ?`, santriID).Scan(&st))
	return st
}

func TestIzinUsulanDariBalasanPengingat(t *testing.T) {
	f := izinSetup(t)
	f.balasSantri(t, "6281211111111@s.whatsapp.net", "maaf ustadz saya izin malam ini ada acara keluarga", "17:00")
	id, st, su := f.usulan(t, 1)
	require.NotZero(t, id)
	require.Equal(t, "usulan", st)
	require.Equal(t, "izin", su)
	require.Equal(t, "perlu_dibalas", f.statusPercakapan(t, 1))
}

func TestIzinUsulanDiluarJendela(t *testing.T) {
	f := izinSetup(t)
	f.balasSantri(t, "6281211111111@s.whatsapp.net", "maaf saya izin ya", "20:05") // mulai 19:30 + 30 menit lewat
	id, _, _ := f.usulan(t, 1)
	require.Zero(t, id)
	f.balasSantri(t, "6281255555555@s.whatsapp.net", "saya izin hari ini", "17:00") // kelas 2 tidak dapat pengingat
	var n int
	require.NoError(t, f.db.QueryRow(`SELECT COUNT(*) FROM izin_usulan`).Scan(&n))
	require.Zero(t, n)
}

func TestUcapanAtasPengingatTidakPerluDibalas(t *testing.T) {
	f := izinSetup(t)
	f.balasSantri(t, "6281211111111@s.whatsapp.net", "siap ustadz, terima kasih 🙏", "16:00")
	require.Equal(t, "selesai", f.statusPercakapan(t, 1))
	f.balasSantri(t, "6281222222222@s.whatsapp.net", "siap, link nya yang mana ya?", "16:05")
	require.Equal(t, "perlu_dibalas", f.statusPercakapan(t, 2))
}

func (f *pengingatFixture) mulaiPertemuan(t *testing.T, status string) int64 {
	t.Helper()
	tgl, _ := time.ParseInLocation("2006-01-02", f.besok, wib)
	res, err := f.db.Exec(`INSERT INTO pertemuan (kelas_id, pertemuan_ke, tanggal, jam_mulai, status) VALUES (1, 1, ?, '19:30', ?)`, tgl, status)
	require.NoError(t, err)
	pid, _ := res.LastInsertId()
	_, err = f.db.Exec(`UPDATE jadwal_pertemuan SET pertemuan_id = ?, status = 'dimulai' WHERE id = ?`, pid, f.jadwalID)
	require.NoError(t, err)
	return pid
}

func TestKonfirmasiIzinMengisiFormGuru(t *testing.T) {
	f := izinSetup(t)
	f.balasSantri(t, "6281211111111@s.whatsapp.net", "maaf ustadz saya izin malam ini", "17:00")
	id, _, _ := f.usulan(t, 1)
	require.NoError(t, f.izin.Putuskan(context.Background(), 1, id, "sakit"))
	_, st, su := f.usulan(t, 1)
	require.Equal(t, "dikonfirmasi", st)
	require.Equal(t, "sakit", su)
	require.Equal(t, "selesai", f.statusPercakapan(t, 1))

	pid := f.mulaiPertemuan(t, "berlangsung")
	awal, err := f.izin.UntukPertemuan(context.Background(), pid)
	require.NoError(t, err)
	require.Equal(t, "sakit", awal[1].Status)
	require.NotContains(t, awal, int64(2))
	require.ErrorIs(t, f.izin.Putuskan(context.Background(), 1, id, "izin"), ErrIzinSudahDiputuskan)
}

func TestKonfirmasiSetelahPertemuanDitutup(t *testing.T) {
	f := izinSetup(t)
	f.balasSantri(t, "6281211111111@s.whatsapp.net", "saya tidak bisa hadir malam ini", "17:00")
	f.balasSantri(t, "6281222222222@s.whatsapp.net", "afwan izin ya kak", "17:01")
	pid := f.mulaiPertemuan(t, "selesai")
	_, err := f.db.Exec(`INSERT INTO absensi (pertemuan_id, santri_id, status) VALUES (?, 1, 'alpa'), (?, 2, 'hadir')`, pid, pid)
	require.NoError(t, err)

	id1, _, _ := f.usulan(t, 1)
	id2, _, _ := f.usulan(t, 2)
	require.NoError(t, f.izin.Putuskan(context.Background(), 1, id1, "izin"))
	require.NoError(t, f.izin.Putuskan(context.Background(), 1, id2, "izin"))
	var s1, s2, d1, d2 string
	require.NoError(t, f.db.QueryRow(`SELECT status FROM absensi WHERE pertemuan_id = ? AND santri_id = 1`, pid).Scan(&s1))
	require.NoError(t, f.db.QueryRow(`SELECT status FROM absensi WHERE pertemuan_id = ? AND santri_id = 2`, pid).Scan(&s2))
	require.Equal(t, "izin", s1)
	require.Equal(t, "hadir", s2)
	require.NoError(t, f.db.QueryRow(`SELECT diterapkan FROM izin_usulan WHERE id = ?`, id1).Scan(&d1))
	require.NoError(t, f.db.QueryRow(`SELECT diterapkan FROM izin_usulan WHERE id = ?`, id2).Scan(&d2))
	require.Equal(t, "diterapkan ke absensi", d1)
	require.Equal(t, "tidak diterapkan: guru mencatat hadir", d2)
}

func TestTolakIzin(t *testing.T) {
	f := izinSetup(t)
	f.balasSantri(t, "6281211111111@s.whatsapp.net", "izin ya kak", "17:00")
	id, _, _ := f.usulan(t, 1)
	require.NoError(t, f.izin.Putuskan(context.Background(), 1, id, "tolak"))
	_, st, _ := f.usulan(t, 1)
	require.Equal(t, "ditolak", st)
	pid := f.mulaiPertemuan(t, "berlangsung")
	awal, err := f.izin.UntukPertemuan(context.Background(), pid)
	require.NoError(t, err)
	require.Empty(t, awal)
}
