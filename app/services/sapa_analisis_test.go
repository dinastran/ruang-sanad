package services

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

const sapaAnalisisJSON = "```json\n" + `{
  "ringkasan": "Santri merasa jadwal Selasa malam bentrok dengan lembur dan ingin pindah ke Ahad pagi.",
  "sentimen": "perlu_perhatian",
  "masalah": [
    {"kategori": "jadwal", "deskripsi": "Jadwal bentrok dengan lembur kantor", "urgensi": "tinggi"},
    {"kategori": "aneh", "deskripsi": "Zoom kadang putus", "urgensi": "super"},
    {"kategori": "materi", "deskripsi": "", "urgensi": "rendah"}
  ],
  "usulan": ["Ada kelas Ahad pagi", "  "],
  "saran_tindak_lanjut": "Tawarkan pindah ke jadwal Ahad pagi bila masih ada kursi.",
  "profil": {
    "motivasi": "Ingin lancar membaca untuk mengajari anak",
    "waktu_nyaman": "Ahad pagi",
    "gaya_komunikasi": "Singkat, sopan",
    "kepuasan": "cukup",
    "minat_lanjutan": "",
    "risiko_berhenti": "SEDANG",
    "sinyal_risiko": "Jadwal bentrok pekerjaan",
    "catatan": ""
  }
}` + "\n```"

func TestParseSapaAnalisisClampsToSchema(t *testing.T) {
	h, err := parseSapaAnalisis(sapaAnalisisJSON)
	require.NoError(t, err)
	require.Equal(t, "perlu_perhatian", h.Sentimen)
	require.Len(t, h.Masalah, 2, "empty problems are dropped")
	require.Equal(t, "lainnya", h.Masalah[1].Kategori)
	require.Equal(t, "sedang", h.Masalah[1].Urgensi)
	require.Equal(t, []string{"Ada kelas Ahad pagi"}, h.Usulan)
	require.Equal(t, "sedang", h.Profil.RisikoBerhenti)
	require.True(t, h.perluTindakLanjut(), "high urgency opens a follow-up")

	_, err = parseSapaAnalisis("maaf saya tidak bisa")
	require.Error(t, err)
	_, err = parseSapaAnalisis(`{"ringkasan": ""}`)
	require.Error(t, err)
	h, err = parseSapaAnalisis(`{"ringkasan":"Baik-baik saja","sentimen":"positif","profil":{"risiko_berhenti":"rendah"}}`)
	require.NoError(t, err)
	require.False(t, h.perluTindakLanjut())
	require.Equal(t, "tidak_diketahui", h.Profil.Kepuasan)
}

func TestSapaTickAnalisisWaitsForQuietThenStores(t *testing.T) {
	f := setupSapa(t)
	ctx := context.Background()
	d := &fakeDrafter{out: sapaAnalisisJSON}
	f.svc.SetDrafter(d)
	_, err := f.svc.TerimaWebhook(ctx, sapaEvent("A1", "6281222222222@s.whatsapp.net", "Kak, jadwal Selasa bentrok lembur", false))
	require.NoError(t, err)

	// Still active (<24h since last message): no analysis yet.
	ok, err := f.svc.TickAnalisis(ctx)
	require.NoError(t, err)
	require.False(t, ok)

	f.clock = f.clock.Add(25 * time.Hour)
	ok, err = f.svc.TickAnalisis(ctx)
	require.NoError(t, err)
	require.True(t, ok)
	require.Contains(t, d.prompt, "EPISODE YANG DIANALISIS")
	require.Contains(t, d.prompt, "Santri: Kak, jadwal Selasa bentrok lembur")
	require.Contains(t, d.prompt, "Profil sebelumnya: (belum ada)")
	require.NotContains(t, d.prompt, "081222222222")

	th, err := f.svc.Percakapan(ctx, 2)
	require.NoError(t, err)
	require.Len(t, th.Analisis, 1)
	a := th.Analisis[0]
	require.Equal(t, "perlu_perhatian", a.Sentimen)
	require.Equal(t, "perlu", a.TindakLanjutStatus)
	require.Len(t, a.Masalah, 2)
	require.NotNil(t, th.Profil)
	require.Equal(t, "Ahad pagi", th.Profil.WaktuNyaman)

	// Nothing new: nothing to analyze.
	ok, err = f.svc.TickAnalisis(ctx)
	require.NoError(t, err)
	require.False(t, ok)
	require.ErrorIs(t, f.svc.MintaAnalisis(ctx, 2), ErrSapaInput)

	// A new message + Admin asking: analyzed now, with the previous profile.
	_, err = f.svc.TerimaWebhook(ctx, sapaEvent("A2", "6281222222222@s.whatsapp.net", "Alhamdulillah sudah pindah, nyaman sekarang", false))
	require.NoError(t, err)
	require.NoError(t, f.svc.MintaAnalisis(ctx, 2))
	d.out = `{"ringkasan":"Santri nyaman setelah pindah jadwal.","sentimen":"positif","masalah":[],"usulan":[],"profil":{"waktu_nyaman":"Ahad pagi","kepuasan":"puas","risiko_berhenti":"rendah"}}`
	ok, err = f.svc.TickAnalisis(ctx)
	require.NoError(t, err)
	require.True(t, ok)
	require.Contains(t, d.prompt, `"waktu_nyaman":"Ahad pagi"`, "previous profile is passed on")
	require.Contains(t, d.prompt, "Konteks (pesan sebelumnya")
	th, err = f.svc.Percakapan(ctx, 2)
	require.NoError(t, err)
	require.Len(t, th.Analisis, 2)
	require.Equal(t, "", th.Analisis[0].TindakLanjutStatus)
	require.Equal(t, "puas", th.Profil.Kepuasan)

	// Follow-up of the first analysis is closed by Admin with a note.
	require.ErrorIs(t, f.svc.SelesaikanTindakLanjut(ctx, 1, th.Analisis[1].ID, "ok"), ErrSapaInput)
	require.NoError(t, f.svc.SelesaikanTindakLanjut(ctx, 1, th.Analisis[1].ID, "Sudah dipindah ke Ahad pagi"))
	require.ErrorIs(t, f.svc.SelesaikanTindakLanjut(ctx, 1, th.Analisis[1].ID, "Sudah dipindah ke Ahad pagi"), ErrSapaInput)

	tm, err := f.svc.Temuan(ctx, "masalah", 30, 1)
	require.NoError(t, err)
	require.Len(t, tm.Items, 1)
	require.Equal(t, "Budi Lama", tm.Items[0].SantriNama)
	require.Equal(t, "Admin Kelas", tm.Items[0].TindakLanjutOleh)
	tm, err = f.svc.Temuan(ctx, "tindak_lanjut", 30, 1)
	require.NoError(t, err)
	require.Empty(t, tm.Items)
	require.Zero(t, tm.TindakLanjutTerbuka)
	_, err = f.svc.Temuan(ctx, "aneh", 30, 1)
	require.ErrorIs(t, err, ErrSapaInput)
}

func TestSapaTickAnalisisFailureBacksOff(t *testing.T) {
	f := setupSapa(t)
	ctx := context.Background()
	d := &fakeDrafter{out: "bukan json"}
	f.svc.SetDrafter(d)
	_, err := f.svc.TerimaWebhook(ctx, sapaEvent("A1", "6281222222222@s.whatsapp.net", "Assalamu'alaikum", false))
	require.NoError(t, err)
	require.NoError(t, f.svc.UbahStatusPercakapan(ctx, 2, SapaStatusSelesai)) // closed = analyze without waiting

	ok, err := f.svc.TickAnalisis(ctx)
	require.NoError(t, err)
	require.False(t, ok)
	th, err := f.svc.Percakapan(ctx, 2)
	require.NoError(t, err)
	require.True(t, strings.Contains(th.AnalisisError, "JSON"), th.AnalisisError)

	d.err = errors.New("should not be called during back-off")
	ok, err = f.svc.TickAnalisis(ctx)
	require.NoError(t, err)
	require.False(t, ok)
	require.Equal(t, 1, d.calls)

	f.clock = f.clock.Add(31 * time.Minute)
	d.err, d.out = nil, `{"ringkasan":"Salam pembuka saja.","sentimen":"netral"}`
	ok, err = f.svc.TickAnalisis(ctx)
	require.NoError(t, err)
	require.True(t, ok)
}
