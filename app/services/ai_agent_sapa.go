package services

import (
	"context"
	"fmt"
	"math"

	"github.com/maulanashalihin/laju-go/app/models"
)

// Sapa Mahasantri tools: the daily greeting programme of Admin Kelas, its
// conversations and the AI analyses of them. Roles mirror the
// /app/sapa-mahasantri route guard (akRole).

var aiRolesSapa = []string{"super_admin", "admin_kelas"}

// SetLayananSapa attaches Sapa Mahasantri; nil = its tools are not offered.
func (s *AIAgentService) SetLayananSapa(sapa *SapaService) {
	s.sapa = sapa
	s.tools = s.buildTools()
}

func (s *AIAgentService) sapaTools() []AITool {
	if s.sapa == nil {
		return nil
	}
	return []AITool{
		{
			Name:  "ringkasan_sapa",
			Title: "Ringkasan Sapa Mahasantri",
			Description: "Program sapaan harian Admin Kelas ke santri lewat WhatsApp untuk membangun kedekatan: sapaan terkirim vs target, " +
				"persen santri membalas (dalam 3 hari), median waktu balas Admin, pesan masuk, tren harian, masalah per kategori, sentimen, " +
				"usulan santri, kehadiran santri yang disapa vs belum, sebaran risiko berhenti, dan antrean yang perlu dibalas sekarang. " +
				"Setiap angka dibandingkan dengan periode sebelumnya yang sama panjang.",
			InputSchema: aiSchema(map[string]any{
				"periode": aiEnumProp("hari_ini, kemarin, 7/14/30 (hari terakhir), bulan, tanggal, atau rentang. Default 7.", "hari_ini", "kemarin", "7", "14", "30", "bulan", "tanggal", "rentang"),
				"bulan":   aiProp("string", "YYYY-MM untuk periode=bulan."),
				"tanggal": aiProp("string", "YYYY-MM-DD untuk periode=tanggal."),
				"dari":    aiProp("string", "YYYY-MM-DD untuk periode=rentang."),
				"sampai":  aiProp("string", "YYYY-MM-DD untuk periode=rentang (maks 366 hari)."),
			}),
			Roles: aiRolesSapa,
			run:   s.toolRingkasanSapa,
		},
		{
			Name:  "temuan_sapa",
			Title: "Temuan Sapa Mahasantri",
			Description: "Hasil analisis AI atas percakapan Sapa Mahasantri per santri: ringkasan, sentimen, masalah (kategori, urgensi), usulan, " +
				"saran tindak lanjut, dan status tindak lanjut. jenis=tindak_lanjut memberi yang masih menunggu Admin. Ini dugaan AI, bukan fakta.",
			InputSchema: aiSchema(map[string]any{
				"jenis":   aiEnumProp("tindak_lanjut (terbuka), masalah, usulan. Kosong = semua analisis.", "tindak_lanjut", "masalah", "usulan"),
				"hari":    aiIntProp("Rentang ke belakang dalam hari (default 30). Diabaikan untuk tindak_lanjut.", 1, 365),
				"halaman": aiIntProp("Halaman, mulai 1 (50 per halaman).", 1, math.MaxInt32),
			}),
			Roles: aiRolesSapa,
			run:   s.toolTemuanSapa,
		},
	}
}

func (s *AIAgentService) toolRingkasanSapa(ctx context.Context, p *models.AIPrincipal, a aiArgs) (any, error) {
	periode, err := a.enum("periode", "7", "hari_ini", "kemarin", "7", "14", "30", "bulan", "tanggal", "rentang")
	if err != nil {
		return nil, err
	}
	per, err := ParseSapaPeriode(periode, a.str("bulan"), a.str("tanggal"), a.str("dari"), a.str("sampai"), s.today())
	if err != nil {
		return nil, aiArgErr("%s", err.Error())
	}
	d, err := s.sapa.Dashboard(ctx, per)
	if err != nil {
		return nil, err
	}
	kpi := make([]map[string]any, 0, len(d.KPI))
	for _, k := range d.KPI {
		kpi = append(kpi, map[string]any{"metrik": k.Label, "nilai": k.Nilai, "periode_sebelumnya": k.Sebelumnya, "satuan": k.Satuan, "naik_lebih_baik": k.NaikBaik})
	}
	usulan := make([]map[string]any, 0, len(d.Usulan))
	for _, u := range d.Usulan {
		usulan = append(usulan, map[string]any{"usulan": u.Teks, "santri": u.SantriNama, "tanggal": u.Tanggal, "link_santri": aiSantriLink(p, u.SantriID)})
	}
	return map[string]any{
		"data_per":                     d.DataPer,
		"periode":                      fmt.Sprintf("%s (%s s.d. %s, %d hari); pembanding %s s.d. %s", d.Periode.Label, d.Periode.Dari, d.Periode.Sampai, d.Periode.Hari, d.Periode.SebelumnyaDari, d.Periode.SebelumnyaSampai),
		"kpi":                          kpi,
		"rincian":                      d.Rincian,
		"definisi":                     "membalas = santri yang mengirim pesan dalam 3 hari setelah sapaan pertamanya di periode; waktu balas = median menit dari pesan santri ke balasan Admin pertama; kehadiran = hadir+telat di pertemuan periode ini (perbandingan, bukan sebab-akibat). Masalah, sentimen, usulan, dan risiko adalah dugaan AI.",
		"harian":                       d.Harian,
		"alasan_disapa":                d.Prioritas,
		"jumlah_analisis":              d.Analisis,
		"sentimen":                     d.Sentimen,
		"masalah_per_kategori":         d.Masalah,
		"usulan_terbaru":               usulan,
		"jumlah_usulan":                d.JumlahUsulan,
		"kehadiran":                    d.Kehadiran,
		"risiko_berhenti_profil_aktif": d.Risiko,
		"admin":                        d.Admin,
		"sekarang":                     d.Sekarang,
		"link":                         aiLink(p, "/app/sapa-mahasantri?tab=dashboard"),
	}, nil
}

func (s *AIAgentService) toolTemuanSapa(ctx context.Context, p *models.AIPrincipal, a aiArgs) (any, error) {
	jenis, err := a.enum("jenis", "", "tindak_lanjut", "masalah", "usulan")
	if err != nil {
		return nil, err
	}
	hari, err := a.int("hari", 30, 1, 365)
	if err != nil {
		return nil, err
	}
	halaman, err := a.int("halaman", 1, 1, math.MaxInt32)
	if err != nil {
		return nil, err
	}
	t, err := s.sapa.Temuan(ctx, jenis, hari, halaman)
	if err != nil {
		return nil, err
	}
	items := make([]map[string]any, 0, len(t.Items))
	for _, it := range t.Items {
		items = append(items, map[string]any{
			"analisis_id": it.ID, "santri": it.SantriNama, "id_mahasantri": it.IDMahasantri, "kelas": it.NamaKelas, "waktu": it.Waktu,
			"ringkasan": it.Ringkasan, "sentimen": it.Sentimen, "masalah": it.Masalah, "usulan": it.Usulan,
			"saran_tindak_lanjut": it.SaranTindakLanjut, "tindak_lanjut": it.TindakLanjutStatus,
			"tindak_lanjut_catatan": it.TindakLanjutCatatan, "ditindaklanjuti_oleh": it.TindakLanjutOleh,
			"link_santri": aiSantriLink(p, it.SantriID),
		})
	}
	return map[string]any{
		"data_per": aiWIB(s.now()), "halaman": t.Halaman, "ada_halaman_berikut": t.AdaBerikut,
		"tindak_lanjut_terbuka": t.TindakLanjutTerbuka, "temuan": items,
		"catatan": "Dugaan AI dari percakapan WhatsApp; cek isi chat sebelum menyimpulkan.",
		"link":    aiLink(p, "/app/sapa-mahasantri?tab=temuan"),
	}, nil
}
