package services

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/maulanashalihin/laju-go/app/models"
	"github.com/stretchr/testify/require"
)

// aiPembuat adds a CS user with an MCP token, as the AI acts for them.
func (f *bcFixture) aiPembuat(t *testing.T, nama string) models.BroadcastPembuat {
	t.Helper()
	uid := f.exec(t, `INSERT INTO users (email, name, role) VALUES (?, ?, 'cs')`, strings.ToLower(nama)+"@x.id", nama)
	tid := f.exec(t, `INSERT INTO ai_tokens (user_id, nama, token_hash, prefix, expires_at, can_write) VALUES (?, 'Hermes', ?, 'rsai_x', '2027-01-01 00:00:00', 1)`,
		uid, fmt.Sprintf("hash-%d", uid))
	return models.BroadcastPembuat{UserID: uid, TokenID: tid}
}

func (f *bcFixture) lead(t *testing.T, phone, nama string) {
	t.Helper()
	f.exec(t, `INSERT INTO leads (wa_chat_id, phone, nama) VALUES (?, ?, ?)`, phone+"@s.whatsapp.net", phone, nama)
}

var bcSemuaLead = models.BroadcastFilter{Lead: models.BroadcastLeadFilter{Aktif: true}}

func TestBroadcastAIMenungguPersetujuan(t *testing.T) {
	f := setupBroadcast(t)
	ctx := context.Background()
	f.lead(t, "628100000001", "A")
	f.lead(t, "628100000002", "B")
	ai := f.aiPembuat(t, "Cs")
	lain := f.aiPembuat(t, "Lain")
	admin := f.exec(t, `INSERT INTO users (email, name, role) VALUES ('boss@x.id', 'Boss', 'super_admin')`)

	id, err := f.svc.BuatDrafAI(ctx, BroadcastDrafAI{Input: models.BroadcastInput{Judul: "Promo", DeviceID: "cs-ai", Varian: []string{"Halo {nama}"},
		Filter: bcSemuaLead, SertakanStop: true}}, ai, true)
	require.NoError(t, err)
	d, err := f.svc.Detail(ctx, id)
	require.NoError(t, err)
	require.Equal(t, "draf", d.Status)
	require.Equal(t, "menunggu", d.Persetujuan)
	require.True(t, d.AI)
	require.Equal(t, "Hermes", d.AITokenNama)

	f.tickSampai(t, f.clock.Add(10*time.Minute))
	require.Empty(t, f.gw.texts, "draf AI tidak terkirim sebelum disetujui")

	in := models.BroadcastInput{Judul: "Promo", DeviceID: "cs-ai", Varian: []string{"Halo lagi {nama}"}, Filter: bcSemuaLead, SertakanStop: true}
	require.ErrorIs(t, f.svc.UbahDrafAI(ctx, id, in, 0, false, ai), ErrBroadcastMenunggu)
	require.ErrorIs(t, f.svc.TarikPengajuanAI(ctx, id, lain), ErrBroadcastBukanMilikAI, "token pengguna lain")
	manusia := f.buat(t, models.BroadcastInput{Varian: []string{"x"}, Filter: bcSemuaLead})
	require.ErrorIs(t, f.svc.UbahDrafAI(ctx, manusia, in, 0, false, ai), ErrBroadcastBukanMilikAI, "draf buatan manusia")
	_, err = f.svc.Setujui(ctx, manusia, admin, false)
	require.Error(t, err, "draf manusia tidak lewat Setujui")

	require.NoError(t, f.svc.Tolak(ctx, id, "Harga belum pasti", admin))
	d, err = f.svc.Detail(ctx, id)
	require.NoError(t, err)
	require.Equal(t, "ditolak", d.Persetujuan)
	require.Equal(t, "Harga belum pasti", d.DitolakAlasan)
	_, err = f.svc.Setujui(ctx, id, admin, false)
	require.Error(t, err, "yang ditolak harus diajukan ulang")

	require.NoError(t, f.svc.UbahDrafAI(ctx, id, in, 0, false, ai))
	n, err := f.svc.AjukanAI(ctx, id, ai)
	require.NoError(t, err)
	require.Equal(t, 2, n)
	n, err = f.svc.Setujui(ctx, id, admin, false)
	require.NoError(t, err)
	require.Equal(t, 2, n)
	d, err = f.svc.Detail(ctx, id)
	require.NoError(t, err)
	require.Equal(t, "terjadwal", d.Status)
	require.Equal(t, "Boss", d.DisetujuiOleh)
	require.Empty(t, d.Persetujuan)

	f.tickSampai(t, f.clock.Add(10*time.Minute))
	require.Len(t, f.gw.texts, 2)
	for _, r := range f.gw.texts {
		require.True(t, strings.HasPrefix(r.Text, "Halo lagi"), r.Text)
	}
	require.ErrorIs(t, f.svc.HapusDrafAI(ctx, id, ai), ErrBroadcastStatus, "yang sudah jalan tidak bisa dihapus AI")
}

func TestBroadcastAIRangkaianBerhenti(t *testing.T) {
	f := setupBroadcast(t)
	ctx := context.Background()
	f.lead(t, "628100000001", "Balas")
	f.lead(t, "628100000002", "Pindah")
	f.lead(t, "628100000003", "Terus")
	f.lead(t, "628100000004", "Closing")
	ai := f.aiPembuat(t, "Cs")
	admin := f.exec(t, `INSERT INTO users (email, name, role) VALUES ('boss@x.id', 'Boss', 'super_admin')`)

	_, rids, err := f.svc.RencanaKampanyeAI(ctx, nil, []models.BroadcastRangkaianInput{{
		Judul: "Promo Tahsin", DeviceID: "cs-ai", Filter: bcSemuaLead, SertakanStop: true,
		Berhenti: models.BroadcastBerhenti{Dibalas: true, PindahTahap: true, Closing: true},
		Langkah:  []models.BroadcastLangkahInput{{Varian: []string{"L1 {nama}"}}, {JedaHari: 2, Varian: []string{"L2 {nama}"}}, {JedaHari: 3, Varian: []string{"L3 {nama}"}}},
	}}, ai, true)
	require.NoError(t, err)
	require.Len(t, rids, 1)
	langkah, err := f.q.ListBroadcastLangkah(ctx, rids[0])
	require.NoError(t, err)
	require.Len(t, langkah, 3)
	for i, l := range langkah {
		require.Equal(t, int64(i+1), l.LangkahKe)
		require.Equal(t, "menunggu", l.Persetujuan)
	}
	require.Equal(t, "Promo Tahsin · langkah 2", langkah[1].Judul)

	f.tickSampai(t, f.clock.Add(5*time.Minute))
	require.Empty(t, f.gw.texts)
	n, err := f.svc.Setujui(ctx, langkah[2].ID, admin, false) // menyetujui satu langkah = seluruh rangkaian
	require.NoError(t, err)
	require.Equal(t, 4, n)

	f.tickSampai(t, f.clock.Add(20*time.Minute))
	require.Len(t, f.gw.texts, 4, "langkah 1 ke semua; langkah 2 belum waktunya")

	_, err = f.svc.CatatBalasan(ctx, "628100000001", "Masya Allah, mau tanya", f.clock)
	require.NoError(t, err)
	f.exec(t, `UPDATE leads SET stage = 'discovery' WHERE phone = '628100000002'`)

	f.clock = f.clock.Add(48 * time.Hour)
	f.tickSampai(t, f.clock.Add(20*time.Minute))
	require.Len(t, f.gw.texts, 6, "langkah 2 hanya ke yang belum membalas dan belum pindah tahap")
	kirim := map[string]bool{}
	for _, r := range f.gw.texts[4:] {
		require.True(t, strings.HasPrefix(r.Text, "L2"), r.Text)
		kirim[r.Phone] = true
	}
	require.Equal(t, map[string]bool{"628100000003": true, "628100000004": true}, kirim)
	alasan := map[string]string{}
	for _, p := range f.penerima(t, langkah[1].ID) {
		if p.Status == "dilewati" {
			alasan[p.Phone] = p.Alasan
		}
	}
	require.Contains(t, alasan["628100000001"], "membalas")
	require.Contains(t, alasan["628100000002"], "pindah tahap")

	f.exec(t, `UPDATE leads SET status = 'won' WHERE phone = '628100000004'`)
	f.clock = f.clock.Add(72 * time.Hour)
	f.tickSampai(t, f.clock.Add(20*time.Minute))
	require.Len(t, f.gw.texts, 7)
	require.Equal(t, "628100000003", f.gw.texts[6].Phone)
	require.True(t, strings.HasPrefix(f.gw.texts[6].Text, "L3"))
	per, _, err := f.q.CountBroadcastPenerimaStatus(ctx, langkah[2].ID)
	require.NoError(t, err)
	require.Equal(t, int64(1), per["terkirim"])
	require.Equal(t, int64(3), per["dilewati"], "berhenti berantai + closing")
	for _, l := range langkah {
		d, err := f.svc.Detail(ctx, l.ID)
		require.NoError(t, err)
		require.Equal(t, "selesai", d.Status, l.Judul)
	}
}

func TestBroadcastAIKirimTesNomorSendiri(t *testing.T) {
	f := setupBroadcast(t)
	ctx := context.Background()
	f.lead(t, "628100000001", "A")
	ai := f.aiPembuat(t, "Cs")
	id, err := f.svc.BuatDrafAI(ctx, BroadcastDrafAI{Input: models.BroadcastInput{Judul: "Promo", DeviceID: "cs-ai", Varian: []string{"Halo {nama}"}, Filter: bcSemuaLead}}, ai, false)
	require.NoError(t, err)

	_, _, err = f.svc.KirimTesAI(ctx, id, ai, "")
	require.ErrorIs(t, err, ErrBroadcastTanpaNomorTes)
	_, err = f.svc.KirimTes(ctx, id, "0812 3456 7890", "Tes", ai.UserID)
	require.NoError(t, err)
	for i := 0; i < broadcastTesAIPerJam; i++ {
		f.clock = f.clock.Add(time.Minute)
		_, phone, err := f.svc.KirimTesAI(ctx, id, ai, "Fulan")
		require.NoError(t, err)
		require.Equal(t, "6281234567890", phone)
	}
	_, _, err = f.svc.KirimTesAI(ctx, id, ai, "")
	require.ErrorIs(t, err, ErrBroadcastTesTerlalu)
	f.clock = f.clock.Add(61 * time.Minute)
	_, _, err = f.svc.KirimTesAI(ctx, id, ai, "")
	require.NoError(t, err)
	for _, r := range f.gw.texts {
		require.Equal(t, "6281234567890", r.Phone, "tes hanya ke nomor pemilik token")
	}
	var antre int
	require.NoError(t, f.db.QueryRow(`SELECT COUNT(*) FROM broadcast_penerima`).Scan(&antre))
	require.Zero(t, antre, "tes tidak mengantrekan penerima")
}

func TestAIBroadcastTools(t *testing.T) {
	f := setupBroadcast(t)
	ctx := context.Background()
	f.lead(t, "628100000001", "Ahmad Fauzi")
	ai := f.aiPembuat(t, "Cs")
	agent := NewAIAgentService(f.q, nil, nil, nil, nil, nil, nil, nil, nil)
	require.Empty(t, agent.broadcastTools(), "tanpa layanan broadcast tidak ada tool")
	agent.SetLayananBroadcast(f.svc)

	nama := func(list []AITool) map[string]bool {
		out := map[string]bool{}
		for _, t := range list {
			out[t.Name] = true
		}
		return out
	}
	require.True(t, nama(agent.ToolsFor("cs", true))["buat_rangkaian_followup"])
	require.True(t, nama(agent.ToolsFor("super_admin", true))["rencana_kampanye_broadcast"])
	require.True(t, nama(agent.ToolsFor("cs", false))["laporan_broadcast"])
	require.False(t, nama(agent.ToolsFor("cs", false))["buat_draf_broadcast"], "tool tulis butuh izin tulis")
	require.False(t, nama(agent.ToolsFor("guru", true))["referensi_broadcast"])
	require.False(t, nama(agent.ToolsFor("keuangan", true))["cek_audiens_broadcast"])
	for _, tool := range agent.ToolsFor("cs", true) {
		require.NotEqual(t, "setujui_broadcast", tool.Name, "AI tidak bisa menyetujui")
	}

	p := &models.AIPrincipal{UserID: ai.UserID, TokenID: ai.TokenID, UserName: "Cs", Role: "cs", CanWrite: true, BaseURL: "https://dash.test"}
	require.Contains(t, agent.Instructions(p), "Broadcast WhatsApp: mulai dari referensi_broadcast")
	require.NotContains(t, agent.Instructions(&models.AIPrincipal{Role: "guru"}), "Broadcast WhatsApp: mulai dari referensi_broadcast")

	call := func(tool string, args any) (map[string]any, string, bool) {
		raw, err := json.Marshal(args)
		require.NoError(t, err)
		r := agent.Call(ctx, p, tool, raw)
		out := map[string]any{}
		_ = json.Unmarshal([]byte(r.Text), &out)
		return out, r.Text, r.IsError
	}

	_, text, isErr := call("cek_audiens_broadcast", map[string]any{"filter": map[string]any{"lead": map[string]any{"aktif": true}}})
	require.False(t, isErr, text)
	require.Contains(t, text, `"total":1`)
	require.NotContains(t, text, "628100000001", "nomor tidak keluar tanpa izin kontak")
	require.NotContains(t, text, "Fauzi", "nama lengkap tidak keluar tanpa izin kontak")

	_, text, isErr = call("buat_draf_broadcast", map[string]any{"judul": "Promo", "varian": []string{"Halo {nama}"},
		"filter": map[string]any{"lead": map[string]any{"aktif": true, "tahapan": []string{"baru"}}}})
	require.True(t, isErr, "kunci filter salah ditolak agar audiens tidak melebar")
	require.Contains(t, text, "tahapan")

	out, text, isErr := call("buat_draf_broadcast", map[string]any{"judul": "Promo", "varian": []string{"Halo {nama}", "Assalamu'alaikum {nama}"},
		"filter": map[string]any{"lead": map[string]any{"aktif": true, "status": []string{"open"}}}, "ajukan": true})
	require.False(t, isErr, text)
	require.Equal(t, "menunggu_persetujuan", out["status"])
	require.Contains(t, out["link"], "https://dash.test/app/broadcast/")
	id := int64(out["id"].(float64))

	_, text, isErr = call("daftar_broadcast", map[string]any{"status": "menunggu_persetujuan"})
	require.False(t, isErr, text)
	require.Contains(t, text, `"jumlah":1`)

	_, text, isErr = call("buat_rangkaian_followup", map[string]any{"judul": "FU", "filter": map[string]any{"lead": map[string]any{"aktif": true}},
		"langkah": []map[string]any{{"varian": []string{"satu"}}, {"jeda_hari": 2, "varian": []string{"dua"}}}})
	require.False(t, isErr, text)
	require.Contains(t, text, `"langkah_ke":2`)

	_, text, isErr = call("jeda_broadcast", map[string]any{"id": id, "aksi": "jeda"})
	require.True(t, isErr, "draf belum berjalan tidak bisa dijeda")
	f.tickSampai(t, f.clock.Add(10*time.Minute))
	require.Empty(t, f.gw.texts, "tidak ada yang terkirim lewat tool")

	_, text, isErr = call("laporan_broadcast", map[string]any{"id": id})
	require.False(t, isErr, text)
	require.Contains(t, text, `"token_ai":"Hermes"`)
}
