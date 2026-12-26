package services

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/maulanashalihin/laju-go/app/models"
	"github.com/stretchr/testify/require"
)

func TestBacaNomorTeks(t *testing.T) {
	for _, c := range []struct {
		teks         string
		nomor, gagal []string
	}{
		{"081234567890\n6285712345678\r\n+62 813-1111-2222", []string{"6281234567890", "6285712345678", "6281311112222"}, nil},
		{"0812 3456 7890, 0857-1234-5678; 81311112222", []string{"6281234567890", "6285712345678", "6281311112222"}, nil},
		{"081234567890 085712345678", []string{"6281234567890", "6285712345678"}, nil},
		{"1. Bu Siti - 0812 3456 7890\n2) Ahmad 085712345678", []string{"6281234567890", "6285712345678"}, nil},
		{"1 0812 3456 7890\n10 0857-1234-5678", []string{"6281234567890", "6285712345678"}, nil},
		{"https://wa.me/6281234567890\n6285712345678@s.whatsapp.net", []string{"6281234567890", "6285712345678"}, nil},
		{"0812-3456-7890\n081234567890", []string{"6281234567890"}, nil},
		{"Bu Siti\n0812\n\n  \n081234567890", []string{"6281234567890"}, []string{"Bu Siti", "0812"}},
		// Two numbers with spaces on one line cannot be told apart: never guess.
		{"0812 3456 7890 0857 1234 5678", nil, []string{"0812 3456 7890 0857 1234 5678"}},
		{"", nil, nil},
	} {
		nomor, gagal := BacaNomorTeks(c.teks)
		require.Equal(t, c.nomor, nomor, c.teks)
		require.Equal(t, c.gagal, gagal, c.teks)
	}
}

func TestBroadcastHapusNomorDariDraf(t *testing.T) {
	f := setupBroadcast(t)
	ctx := context.Background()
	f.lead(t, "628100000001", "Ahmad")
	f.lead(t, "628100000002", "Budi")
	f.lead(t, "628100000003", "Citra")
	f.exec(t, `INSERT INTO santri (nama, status, no_wa) VALUES ('Budi Santri', 'aktif', '0810 0000 002')`)

	filter := models.BroadcastFilter{Lead: models.BroadcastLeadFilter{Aktif: true}, Santri: models.BroadcastSantriFilter{Aktif: true},
		Kecuali: []string{"0810-0000-002", "628100000002", "628199999999"}}
	p, err := f.svc.Pratinjau(ctx, filter, 0)
	require.NoError(t, err)
	require.Equal(t, 2, p.Total)
	require.Equal(t, map[string]int{"lead": 2, "santri": 0, "peserta": 0}, p.PerJenis, "nomor yang dihapus tidak muncul lagi lewat kelompok lain")
	require.Equal(t, []models.BroadcastKandidat{
		{Jenis: "santri", Phone: "628100000002", Nama: "Budi Santri", Program: "Tahsin", SantriID: 1},
		{Phone: "628199999999"},
	}, p.Dihapus, "yang tidak ada di daftar tetap dilaporkan, tanpa jenis")

	id := f.buat(t, models.BroadcastInput{Varian: []string{"Halo {nama}"}, Filter: filter})
	d, err := f.svc.Detail(ctx, id)
	require.NoError(t, err)
	require.Equal(t, []string{"628100000002", "628199999999"}, d.Filter.Kecuali, "tersimpan rapi tanpa dobel")
	f.lead(t, "628199999999", "Baru Masuk")
	n, err := f.svc.Jadwalkan(ctx, id, 0, false)
	require.NoError(t, err)
	require.Equal(t, 2, n, "lead yang baru masuk filter tetap dikeluarkan bila nomornya sudah dihapus")
	for _, r := range f.penerima(t, id) {
		require.NotContains(t, []string{"628100000002", "628199999999"}, r.Phone)
	}

	lain, err := f.svc.Pratinjau(ctx, bcSemuaLead, 0)
	require.NoError(t, err)
	require.Equal(t, 4, lain.Total, "broadcast lain tidak terpengaruh")

	filter.Kecuali = []string{"628100000001", "12"}
	_, err = f.svc.Buat(ctx, models.BroadcastInput{Judul: "x", DeviceID: "cs-ai", Varian: []string{"x"}, Filter: filter}, 0)
	require.ErrorIs(t, err, ErrBroadcastInvalid, "nomor rusak ditolak, bukan diabaikan diam-diam")
}

func TestBroadcastPratinjauSemuaPenerima(t *testing.T) {
	f := setupBroadcast(t)
	for i := range 60 {
		f.lead(t, "6281000001"+string(rune('0'+i/10))+string(rune('0'+i%10)), "Lead")
	}
	p, err := f.svc.Pratinjau(context.Background(), bcSemuaLead, 0)
	require.NoError(t, err)
	require.Len(t, p.Penerima, 60, "semua penerima tampil supaya bisa dicari dan dihapus")
}

func TestBroadcastHapusNomorDariAntrean(t *testing.T) {
	f := setupBroadcast(t)
	ctx := context.Background()
	uid := f.exec(t, `INSERT INTO users (email, name, role) VALUES ('cs@x.id', 'Rani', 'cs')`)
	f.lead(t, "628100000001", "Ahmad")
	f.lead(t, "628100000002", "Budi")
	f.lead(t, "628100000003", "Citra")
	id := f.buat(t, models.BroadcastInput{Varian: []string{"Halo {nama}"}, Filter: bcSemuaLead})
	_, err := f.svc.HapusPenerima(ctx, id, []string{"628100000001"}, uid)
	require.ErrorIs(t, err, ErrBroadcastStatus, "draf diubah lewat filter, bukan antrean")
	_, err = f.svc.Jadwalkan(ctx, id, 0, false)
	require.NoError(t, err)
	f.tickSampai(t, f.clock.Add(2*time.Minute))
	require.Len(t, f.gw.texts, 1)
	terkirim := f.gw.texts[0].Phone

	n, err := f.svc.HapusPenerima(ctx, id, nil, uid)
	require.NoError(t, err)
	require.Zero(t, n, "daftar kosong tidak boleh menghapus siapa pun")

	sisa := ""
	hapus := []string{terkirim, "628177777777"}
	for _, r := range f.penerima(t, id) {
		if r.Phone == terkirim {
			continue
		}
		if sisa == "" {
			sisa = r.Phone
		} else {
			hapus = append(hapus, r.Phone)
		}
	}
	n, err = f.svc.HapusPenerima(ctx, id, hapus, uid)
	require.NoError(t, err)
	require.EqualValues(t, 1, n, "hanya yang masih antre")
	for _, r := range f.penerima(t, id) {
		switch r.Phone {
		case terkirim:
			require.Equal(t, "terkirim", r.Status)
		case sisa:
			require.Equal(t, "antre", r.Status)
		default:
			require.Equal(t, "dibatalkan", r.Status)
			require.Equal(t, "dihapus dari daftar oleh Rani", r.Alasan)
		}
	}
	f.tickSampai(t, f.clock.Add(20*time.Minute))
	require.Len(t, f.gw.texts, 2)
	require.Equal(t, sisa, f.gw.texts[1].Phone)
	d, err := f.svc.Detail(ctx, id)
	require.NoError(t, err)
	require.Equal(t, "selesai", d.Status)

	_, err = f.svc.HapusPenerima(ctx, id, []string{sisa}, uid)
	require.ErrorIs(t, err, ErrBroadcastStatus)
}

func TestBroadcastHapusNomorMenghentikanRangkaian(t *testing.T) {
	f := setupBroadcast(t)
	ctx := context.Background()
	f.lead(t, "628100000001", "Ahmad")
	f.lead(t, "628100000002", "Budi")
	ai := f.aiPembuat(t, "Cs")
	_, rids, err := f.svc.RencanaKampanyeAI(ctx, nil, []models.BroadcastRangkaianInput{{Judul: "FU", DeviceID: "cs-ai", Filter: bcSemuaLead, SertakanStop: true,
		Langkah: []models.BroadcastLangkahInput{{Varian: []string{"satu"}}, {JedaHari: 1, Varian: []string{"dua"}}}}}, ai, false)
	require.NoError(t, err)
	list, err := f.q.ListBroadcastLangkah(ctx, rids[0])
	require.NoError(t, err)
	_, err = f.svc.Jadwalkan(ctx, list[0].ID, 0, false)
	require.NoError(t, err)
	n, err := f.svc.HapusPenerima(ctx, list[0].ID, []string{"628100000001"}, 0)
	require.NoError(t, err)
	require.EqualValues(t, 1, n)
	f.tickSampai(t, f.clock.Add(5*time.Minute))
	for _, r := range f.penerima(t, list[1].ID) {
		if r.Phone == "628100000001" {
			require.Equal(t, "dilewati", r.Status, "langkah berikutnya ikut berhenti")
		} else {
			require.Equal(t, "antre", r.Status)
		}
	}
}

func TestBroadcastCariPenerima(t *testing.T) {
	f := setupBroadcast(t)
	ctx := context.Background()
	f.lead(t, "628100000001", "Ahmad Fauzi")
	f.lead(t, "628100000002", "Budi")
	id := f.buat(t, models.BroadcastInput{Varian: []string{"Halo"}, Filter: bcSemuaLead})
	_, err := f.svc.Jadwalkan(ctx, id, 0, false)
	require.NoError(t, err)
	for cari, mau := range map[string]string{"fauzi": "628100000001", "0810-0000-002": "628100000002", "0000002": "628100000002"} {
		rows, total, err := f.svc.Penerima(ctx, id, "", cari, 1)
		require.NoError(t, err)
		require.EqualValues(t, 1, total, cari)
		require.Equal(t, mau, rows[0].Phone, cari)
	}
	_, total, err := f.svc.Penerima(ctx, id, "", "%", 1)
	require.NoError(t, err)
	require.Zero(t, total, "tanda persen dicari apa adanya")
	_, total, err = f.svc.Penerima(ctx, id, "terkirim", "", 1)
	require.NoError(t, err)
	require.Zero(t, total)
}

func TestAIBroadcastTidakMembukaAtauMembuangNomorDihapus(t *testing.T) {
	f := setupBroadcast(t)
	ctx := context.Background()
	f.lead(t, "628100000001", "Ahmad")
	f.lead(t, "628100000002", "Budi")
	ai := f.aiPembuat(t, "Cs")
	agent := NewAIAgentService(f.q, nil, nil, nil, nil, nil, nil, nil, nil)
	agent.SetLayananBroadcast(f.svc)
	p := &models.AIPrincipal{UserID: ai.UserID, TokenID: ai.TokenID, UserName: "Cs", Role: "cs", CanWrite: true, BaseURL: "https://dash.test"}
	call := func(tool string, args any) string {
		t.Helper()
		raw, err := json.Marshal(args)
		require.NoError(t, err)
		r := agent.Call(ctx, p, tool, raw)
		require.False(t, r.IsError, r.Text)
		return r.Text
	}
	in := models.BroadcastInput{Judul: "Promo", DeviceID: "cs-ai", Varian: []string{"Halo"}, Filter: bcSemuaLead, SertakanStop: true}
	id, err := f.svc.BuatDrafAI(ctx, BroadcastDrafAI{Input: in}, ai, false)
	require.NoError(t, err)
	in.Filter.Kecuali = []string{"628100000002"}
	require.NoError(t, f.svc.Ubah(ctx, id, in), "manusia menghapus satu nomor dari draf AI")

	text := call("laporan_broadcast", map[string]any{"id": id})
	require.NotContains(t, text, "628100000002")
	require.Contains(t, text, `"nomor_dihapus_manual":1`)

	call("ubah_draf_broadcast", map[string]any{"id": id, "filter": map[string]any{"lead": map[string]any{"aktif": true, "status": []string{"open"}}}})
	d, err := f.svc.Detail(ctx, id)
	require.NoError(t, err)
	require.Equal(t, []string{"open"}, d.Filter.Lead.Status)
	require.Equal(t, []string{"628100000002"}, d.Filter.Kecuali, "AI yang mengubah filter tidak memasukkan lagi nomor yang dihapus manusia")
}
