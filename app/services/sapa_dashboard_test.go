package services

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestParseSapaPeriode(t *testing.T) {
	now := time.Date(2026, 12, 15, 10, 0, 0, 0, wib)
	cases := []struct {
		preset, bulan, tanggal, dari, sampai string
		wantDari, wantSampai                 string
		wantErr                              bool
	}{
		{preset: "", wantDari: "2026-12-09", wantSampai: "2026-12-15"},
		{preset: "hari_ini", wantDari: "2026-12-15", wantSampai: "2026-12-15"},
		{preset: "kemarin", wantDari: "2026-12-14", wantSampai: "2026-12-14"},
		{preset: "30", wantDari: "2026-11-16", wantSampai: "2026-12-15"},
		{preset: "bulan", bulan: "2026-12", wantDari: "2026-12-01", wantSampai: "2026-12-15"},
		{preset: "bulan", bulan: "2026-02", wantDari: "2026-02-01", wantSampai: "2026-02-28"},
		{preset: "tanggal", tanggal: "2026-12-03", wantDari: "2026-12-03", wantSampai: "2026-12-03"},
		{preset: "rentang", dari: "2026-10-01", sampai: "2026-10-31", wantDari: "2026-10-01", wantSampai: "2026-10-31"},
		{preset: "rentang", dari: "2026-10-31", sampai: "2026-10-01", wantErr: true},
		{preset: "rentang", dari: "2025-01-01", sampai: "2026-12-01", wantErr: true},
		{preset: "tanggal", tanggal: "2027-01-01", wantErr: true},
		{preset: "aneh", wantErr: true},
	}
	for _, c := range cases {
		p, err := ParseSapaPeriode(c.preset, c.bulan, c.tanggal, c.dari, c.sampai, now)
		if c.wantErr {
			require.Error(t, err, c)
			continue
		}
		require.NoError(t, err, c)
		require.Equal(t, c.wantDari, p.Dari.Format("2006-01-02"), c)
		require.Equal(t, c.wantSampai, p.Sampai.Format("2006-01-02"), c)
	}
	p, _ := ParseSapaPeriode("7", "", "", "", "", now)
	prev := p.sebelumnya()
	require.Equal(t, "2026-12-02", prev.Dari.Format("2006-01-02"))
	require.Equal(t, "2026-12-08", prev.Sampai.Format("2006-01-02"))
}

func TestSapaDashboardNumbers(t *testing.T) {
	f := setupSapa(t)
	f.setAktif(t)
	ctx := context.Background()
	// Send today's 3 greetings (quota 3, 1-minute gap in fixture).
	for i := 0; i < 6; i++ {
		_, err := f.svc.Tick(ctx)
		require.NoError(t, err)
		f.clock = f.clock.Add(2 * time.Minute)
	}
	require.Len(t, f.sender.sent, 3)
	// One santri replies 10 minutes later, Admin answers 30 minutes after that.
	replier := f.sender.sent[0]
	f.clock = f.clock.Add(10 * time.Minute)
	_, err := f.svc.TerimaWebhook(ctx, []byte(`{"event":"message","payload":{"id":"R1","chat_id":"`+replier.phone+`@s.whatsapp.net","timestamp":"`+f.clock.UTC().Format(time.RFC3339)+`","body":"Alhamdulillah baik Kak"}}`))
	require.NoError(t, err)
	var sid int64
	require.NoError(t, f.db.QueryRow(`SELECT santri_id FROM sapa_pesan WHERE wa_message_id = 'R1'`).Scan(&sid))
	f.clock = f.clock.Add(30 * time.Minute)
	require.NoError(t, f.svc.Balas(ctx, 1, sid, "Alhamdulillah, senang mendengarnya Kak"))
	_, err = f.db.Exec(`INSERT INTO sapa_analisis (santri_id, pesan_dari_id, pesan_sampai_id, ringkasan, sentimen, masalah, usulan, tindak_lanjut_status, created_at)
		VALUES (?, 1, 2, 'Santri nyaman', 'positif', '[{"kategori":"jadwal","deskripsi":"x","urgensi":"tinggi"}]', '["Kelas pagi"]', 'perlu', ?)`, sid, f.clock.UTC())
	require.NoError(t, err)

	p, err := ParseSapaPeriode("hari_ini", "", "", "", "", f.clock)
	require.NoError(t, err)
	d, err := f.svc.Dashboard(ctx, p)
	require.NoError(t, err)
	kpi := map[string]*float64{}
	for _, k := range d.KPI {
		kpi[k.Kode] = k.Nilai
	}
	require.EqualValues(t, 3, *kpi["terkirim"])
	require.EqualValues(t, 100, *kpi["capaian"])
	require.InDelta(t, 33.3, *kpi["membalas"], 0.05)
	require.EqualValues(t, 30, *kpi["waktu_balas"])
	require.EqualValues(t, 1, *kpi["pesan_masuk"])
	require.EqualValues(t, 1, *kpi["balasan_admin"])
	require.Len(t, d.Harian, 1)
	require.EqualValues(t, 3, d.Harian[0].Terkirim)
	require.EqualValues(t, 1, d.Sentimen["positif"])
	require.Equal(t, "jadwal", d.Masalah[0].Kategori)
	require.EqualValues(t, 1, d.Masalah[0].Tinggi)
	require.Len(t, d.Usulan, 1)
	require.Len(t, d.Admin, 1)
	require.Equal(t, "Admin Kelas", d.Admin[0].Nama)
	require.EqualValues(t, 1, d.Sekarang.TindakLanjutTerbuka)

	// Previous period (yesterday) had nothing: comparisons are zero or nil.
	for _, k := range d.KPI {
		if k.Kode == "membalas" || k.Kode == "capaian" {
			continue
		}
		if k.Kode == "waktu_balas" {
			require.Nil(t, k.Sebelumnya)
			continue
		}
		require.NotNil(t, k.Sebelumnya, k.Kode)
		require.Zero(t, *k.Sebelumnya, k.Kode)
	}
}

func TestAIToolsSapa(t *testing.T) {
	f := setupSapa(t)
	f.setAktif(t)
	ctx := context.Background()
	_, err := f.svc.Tick(ctx)
	require.NoError(t, err)
	agent := NewAIAgentService(f.q, nil, nil, nil, nil, nil, nil, nil, nil)
	agent.now = func() time.Time { return f.clock }
	agent.SetLayananSapa(f.svc)

	out, isErr := callTool(t, agent, aiPrincipal("admin_kelas", 1), "ringkasan_sapa", `{"periode":"hari_ini"}`)
	require.False(t, isErr, out)
	require.Contains(t, out, `"Sapaan terkirim"`)
	require.Contains(t, out, "/app/sapa-mahasantri?tab=dashboard")
	require.NotContains(t, out, "081111111111", "no phone numbers")

	out, isErr = callTool(t, agent, aiPrincipal("super_admin", 1), "temuan_sapa", `{"jenis":"tindak_lanjut"}`)
	require.False(t, isErr, out)
	_, isErr = callTool(t, agent, aiPrincipal("super_admin", 1), "ringkasan_sapa", `{"periode":"rentang","dari":"2026-12-05","sampai":"2026-12-01"}`)
	require.True(t, isErr)
	_, isErr = callTool(t, agent, aiPrincipal("cs", 5), "ringkasan_sapa", `{}`)
	require.True(t, isErr, "cs has no access to Sapa Mahasantri")
}
