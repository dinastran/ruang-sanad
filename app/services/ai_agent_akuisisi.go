package services

import (
	"context"
	"errors"
	"math"
	"slices"

	"github.com/maulanashalihin/laju-go/app/models"
)

// Link Pendaftaran, Affiliate, Closing CS AI vs Admin, and Prioritas Lead
// write tools. Bank accounts are never returned, also not to tokens with the
// contact permission.

var aiPenangananPilihan = []string{PenangananAI, PenangananAdminSapa, PenangananAdminBalas, PenangananForm, PenangananTanpaAI, PenangananDilayaniAI, PenangananDibantuAdmin}

func (s *AIAgentService) akuisisiTools() []AITool {
	out := []AITool{
		{
			Name:  "closing_penanganan",
			Title: "Closing CS AI vs Admin",
			Description: "Perbandingan closing oleh CS AI sendiri dengan yang dibantu admin untuk lead yang masuk pada periode (default 7 hari terakhir), " +
				"termasuk tingkat closing masing-masing, rincian per program, dan tahap lead saat admin masuk. Lead di balik angkanya: daftar_lead dengan penanganan + dari/sampai yang sama.",
			InputSchema: aiSchema(aiRangeProps()),
			Roles:       aiRolesCRM,
			run:         s.toolClosingPenanganan,
		},
		{
			Name: "keluarkan_prioritas_lead", Title: "Keluarkan lead dari prioritas",
			Description: "TULIS. Keluarkan satu lead yang masih berjalan dari antrean Prioritas Lead sampai lead itu chat lagi. Handoff CS AI yang terbuka ikut ditutup. " +
				"spam=true juga mengeluarkannya dari laporan funnel. Bisa dibatalkan dengan kembalikan_prioritas_lead. Baca detail_lead dulu; jangan dipakai untuk merapikan antrean tanpa alasan.",
			InputSchema: aiSchema(map[string]any{
				"lead_ref": aiProp("string", "Ref lead, mis. L-128."),
				"alasan":   aiEnumProp("Alasan dikeluarkan.", aiAlasanPrioritas...),
				"catatan":  aiProp("string", "Penjelasan singkat (wajib untuk alasan lainnya, maks 300 karakter)."),
				"spam":     aiProp("boolean", "true = tandai spam dan keluarkan dari laporan (default false)."),
			}, "lead_ref", "alasan"),
			Roles:       PriorityEditorRoles,
			Write:       true,
			Destructive: true,
			run:         s.toolKeluarkanPrioritas,
		},
		{
			Name: "kembalikan_prioritas_lead", Title: "Kembalikan lead ke prioritas",
			Description: "TULIS. Batalkan keluarkan_prioritas_lead: lead kembali ke antrean dan tanda spam dihapus. Handoff yang sudah ditutup tidak terbuka lagi. Daftarnya: prioritas_lead dengan tampilan=dikeluarkan.",
			InputSchema: aiSchema(map[string]any{"lead_ref": aiProp("string", "Ref lead, mis. L-128.")}, "lead_ref"),
			Roles:       PriorityEditorRoles,
			Write:       true,
			Destructive: true,
			run:         s.toolKembalikanPrioritas,
		},
		{
			Name: "selesaikan_handoff_lead", Title: "Tandai handoff CS AI selesai",
			Description: "TULIS. Tutup handoff CS AI yang masih terbuka di satu lead (prioritas_lead dengan alasan=handoff). Hanya bila admin sudah benar-benar menanganinya; " +
				"balasan admin dari HP CS menutup handoff otomatis. Tool ini tidak membalas lead dan tidak bisa dibatalkan.",
			InputSchema: aiSchema(map[string]any{"lead_ref": aiProp("string", "Ref lead, mis. L-128.")}, "lead_ref"),
			Roles:       PriorityEditorRoles,
			Write:       true,
			Destructive: true,
			run:         s.toolSelesaikanHandoff,
		},
	}
	if s.fitur.Link != nil {
		out = append(out, AITool{
			Name:  "link_pendaftaran",
			Title: "Link pendaftaran",
			Description: "Isi halaman Link Pendaftaran. Tanpa link_id: semua link dengan program, sumber, harga, dan jumlah klik, isi form, serta bayar 30 hari terakhir. " +
				"Dengan link_id: siapa saja yang mendaftar lewat link itu 30 hari terakhir (lead_ref, paket, tagihan, tahap, status pesan konfirmasi).",
			InputSchema: aiSchema(map[string]any{
				"link_id": aiIntProp("ID link. Kosong = daftar semua link.", 1, math.MaxInt64),
				"batas":   aiIntProp("Jumlah maksimal pendaftar (default 50).", 1, 200),
			}),
			Roles: aiRolesCRM,
			run:   s.toolLinkPendaftaran,
		})
	}
	if s.fitur.Affiliate != nil {
		out = append(out, AITool{
			Name:  "ringkasan_affiliate",
			Title: "Ringkasan affiliate",
			Description: "Hasil program affiliate: per affiliate klik dan pendaftar 30 hari terakhir, santri, dan komisi, plus totalnya. " +
				"Komisi affiliate bertipe guru hanya ada di total karena dibayar lewat ujroh. Rekening dan pembayaran komisi hanya di dashboard.",
			InputSchema: aiSchema(map[string]any{
				"tipe":   aiEnumProp("Saring tipe affiliate.", "guru", "eksternal"),
				"status": aiProp("string", "Saring status affiliate persis seperti di hasil (mis. aktif)."),
				"batas":  aiIntProp("Jumlah maksimal affiliate, urut dari pendaftar terbanyak (default 50).", 1, 300),
			}),
			Roles: aiRolesAffiliate,
			run:   s.toolRingkasanAffiliate,
		})
	}
	return out
}

var aiAlasanPrioritas = []string{"iseng_spam", "salah_sambung", "ditangani_di_luar", "lainnya"}

func (s *AIAgentService) toolClosingPenanganan(ctx context.Context, p *models.AIPrincipal, a aiArgs) (any, error) {
	dari, sampai, err := a.dateRange(366)
	if err != nil {
		return nil, err
	}
	_, _, from, to, err := s.leads.dashboardRange(dari, sampai)
	if err != nil {
		return nil, err
	}
	d, err := s.leads.ClosingPenanganan(ctx, from, to)
	if err != nil {
		return nil, err
	}
	program := make([]map[string]any, 0, len(d.Program))
	for _, x := range d.Program {
		program = append(program, map[string]any{"program_id": x.ID, "program": x.Nama, "dilayani_ai": x.Dilayani, "closing_ai_sendiri": x.Closing, "persen": aiPercent(x.Closing, x.Dilayani)})
	}
	tahap := make([]map[string]any, 0, len(d.Tahap))
	for _, x := range d.Tahap {
		tahap = append(tahap, map[string]any{"tahap_saat_admin_masuk": x.Stage, "dimasuki_admin": x.Dimasuki, "closing": x.Closing, "persen": aiPercent(x.Closing, x.Dimasuki)})
	}
	return map[string]any{
		"data_per": aiWIB(s.now()), "dari": from, "sampai": to,
		"closing": d.Closing,
		"closing_per_penanganan": map[string]any{
			"ai": d.AI, "admin_sapa": d.AdminSapa, "admin_balas": d.AdminBalas, "form": d.Form, "tanpa_ai": d.TanpaAI,
		},
		"cs_ai_sendiri": map[string]any{"lead_dilayani": d.DilayaniAI, "closing": d.AI, "persen_closing": aiPercent(d.AI, d.DilayaniAI)},
		"dibantu_admin": map[string]any{"lead_dibantu": d.DibantuAdmin, "closing": d.AdminSapa + d.AdminBalas, "persen_closing": aiPercent(d.AdminSapa+d.AdminBalas, d.DibantuAdmin)},
		"per_program":   program, "per_tahap": tahap,
		"catatan": "Dihitung dari lead yang MASUK pada periode ini dan pesan sebelum bukti bayar. ai = CS AI tanpa admin; admin_sapa = admin menulis tapi tidak menjawab lead; admin_balas = admin menjawab lead atau handoff; " +
			"form = daftar lewat form tanpa chat CS AI; tanpa_ai = sisanya. Lead baru mungkin belum sempat closing, dan admin cenderung masuk ke lead yang lebih sulit atau lebih dekat closing, jadi kedua persentase tidak bisa langsung disebut siapa yang lebih baik.",
		"link": aiLink(p, "/app/leads/dashboard?from="+from+"&to="+to),
	}, nil
}

func (s *AIAgentService) toolKeluarkanPrioritas(ctx context.Context, p *models.AIPrincipal, a aiArgs) (any, error) {
	id, err := a.leadRef("lead_ref")
	if err != nil {
		return nil, err
	}
	alasan, err := a.enum("alasan", "", aiAlasanPrioritas...)
	if err != nil {
		return nil, err
	}
	catatan, err := a.teks("catatan", "catatan", alasan == "lainnya", maxPriorityDismissNote)
	if err != nil {
		return nil, err
	}
	req := models.LeadPriorityDismissRequest{Reason: alasan, Note: catatan, Spam: a.bool("spam")}
	if err := s.leads.DismissPriorityByAI(ctx, id, p.TokenID, req); err != nil {
		return nil, aiErrLayanan(err)
	}
	return map[string]any{"ok": true, "lead_ref": aiLeadRef(id), "alasan": PriorityDismissReasons[alasan], "spam": req.Spam,
		"catatan": "Lead kembali ke antrean otomatis bila chat lagi, atau lewat kembalikan_prioritas_lead.", "link": s.leadLink(p, id)}, nil
}

func (s *AIAgentService) toolKembalikanPrioritas(ctx context.Context, p *models.AIPrincipal, a aiArgs) (any, error) {
	id, err := a.leadRef("lead_ref")
	if err != nil {
		return nil, err
	}
	if err := s.leads.RestorePriorityByAI(ctx, id, p.TokenID); err != nil {
		return nil, aiErrLayanan(err)
	}
	return map[string]any{"ok": true, "lead_ref": aiLeadRef(id), "link": s.leadLink(p, id)}, nil
}

func (s *AIAgentService) toolSelesaikanHandoff(ctx context.Context, p *models.AIPrincipal, a aiArgs) (any, error) {
	id, err := a.leadRef("lead_ref")
	if err != nil {
		return nil, err
	}
	if err := s.leads.ResolveHandoffByAI(ctx, id, p.TokenID); err != nil {
		return nil, aiErrLayanan(err)
	}
	return map[string]any{"ok": true, "lead_ref": aiLeadRef(id), "link": s.leadLink(p, id)}, nil
}

func (s *AIAgentService) toolLinkPendaftaran(ctx context.Context, p *models.AIPrincipal, a aiArgs) (any, error) {
	id, err := a.int("link_id", 0, 1, math.MaxInt64)
	if err != nil {
		return nil, err
	}
	batas, err := a.int("batas", 50, 1, 200)
	if err != nil {
		return nil, err
	}
	link := aiLink(p, "/app/leads/link-pendaftaran")
	if id == 0 {
		list, err := s.fitur.Link.ListLinks(ctx)
		if err != nil {
			return nil, err
		}
		rows := make([]map[string]any, 0, len(list))
		for _, x := range list {
			rows = append(rows, map[string]any{
				"link_id": x.ID, "judul": x.Judul, "url": aiLink(p, "/daftar/"+x.Slug), "mode": x.Mode, "setelah_isi_form": x.AfterSubmit, "aktif": x.IsAktif,
				"program": x.ProgramNama, "sumber": x.SumberNama, "harga": x.HargaLabel,
				"klik_30_hari": x.Klik, "isi_form_30_hari": x.Submit, "bayar_30_hari": x.Bayar,
				"persen_isi_dari_klik": aiPercent(x.Submit, x.Klik), "persen_bayar_dari_isi": aiPercent(x.Bayar, x.Submit),
			})
		}
		return map[string]any{"data_per": aiWIB(s.now()), "jumlah": len(rows), "link_pendaftaran": rows, "link": link}, nil
	}
	d, err := s.fitur.Link.ListLinkRegistrations(ctx, id)
	if errors.Is(err, ErrLinkTidakAktif) {
		return nil, aiArgErr("link_id tidak ditemukan; lihat link_pendaftaran tanpa link_id")
	}
	if err != nil {
		return nil, aiErrLayanan(err)
	}
	rows := []map[string]any{}
	for _, x := range d.Items {
		if int64(len(rows)) >= batas {
			break
		}
		row := map[string]any{
			"lead_ref": aiLeadRef(x.LeadID), "nama_depan": aiFirstName(x.Nama, ""), "jenis_kelamin": x.JenisKelamin, "tahap": x.Stage, "status": x.Status,
			"paket": x.Paket, "harga_paket": x.PaketHarga, "tagihan": x.Tagihan, "jadwal_dipilih": x.Form.Jadwal, "kode_referal": x.Form.KodeReferal,
			"isi_ulang": x.IsiUlang, "pesan_konfirmasi": x.NotifStatus, "pesan_ke_admin": x.AdminStatus, "waktu": aiWIBTeks(x.CreatedAt), "link": s.leadLink(p, x.LeadID),
		}
		if x.NotifError != "" {
			row["galat_pesan"] = aiTruncate(aiContactText(p, x.NotifError), 200)
		}
		aiLeadContact(p, row, x.Nama, x.WaName, x.Phone, x.Form.Domisili)
		rows = append(rows, row)
	}
	return map[string]any{
		"data_per": aiWIB(s.now()), "link_id": id, "judul": d.Judul, "isi_form": d.Total, "orang_berbeda": d.Unik, "pesan_gagal": d.Gagal,
		"jumlah_ditampilkan": len(rows), "pendaftar": rows, "catatan": "30 hari terakhir, terbaru dulu.", "link": link,
	}, nil
}

func (s *AIAgentService) toolRingkasanAffiliate(ctx context.Context, p *models.AIPrincipal, a aiArgs) (any, error) {
	tipe, err := a.enum("tipe", "", "guru", "eksternal")
	if err != nil {
		return nil, err
	}
	batas, err := a.int("batas", 50, 1, 300)
	if err != nil {
		return nil, err
	}
	list, err := s.fitur.Affiliate.AdminRows(ctx)
	if err != nil {
		return nil, err
	}
	status := a.str("status")
	perStatus := map[string]int{}
	var klik, daftar, santri, siap, total, komisiGuru int64
	dipilih := make([]models.AffiliateRow, 0, len(list))
	for _, x := range list {
		// Totals cover every affiliate: a filtered total could single out one guru.
		perStatus[x.Status]++
		klik, daftar, santri = klik+x.Klik, daftar+x.Daftar, santri+x.Santri
		siap, total = siap+x.KomisiSiap, total+x.KomisiTotal
		if x.Tipe == "guru" {
			komisiGuru += x.KomisiTotal
		}
		if (tipe != "" && x.Tipe != tipe) || (status != "" && x.Status != status) {
			continue
		}
		dipilih = append(dipilih, x)
	}
	slices.SortStableFunc(dipilih, func(x, y models.AffiliateRow) int {
		if x.Daftar != y.Daftar {
			return int(y.Daftar - x.Daftar)
		}
		return int(y.Klik - x.Klik)
	})
	rows := []map[string]any{}
	for _, x := range dipilih {
		if int64(len(rows)) >= batas {
			break
		}
		row := map[string]any{"kode": x.Kode, "tipe": x.Tipe, "nama": x.Nama, "status": x.Status, "punya_akun": x.PunyaAkun,
			"klik_30_hari": x.Klik, "daftar_30_hari": x.Daftar, "santri": x.Santri}
		if x.Tipe != "guru" {
			row["komisi_siap_dibayar"], row["komisi_total"] = x.KomisiSiap, x.KomisiTotal
		}
		rows = append(rows, row)
	}
	return map[string]any{
		"data_per": aiWIB(s.now()), "jumlah": len(dipilih), "jumlah_ditampilkan": len(rows), "jumlah_per_status": perStatus,
		"total_semua": map[string]any{"klik_30_hari": klik, "daftar_30_hari": daftar, "santri": santri, "komisi_siap_dibayar": siap, "komisi_total": total, "komisi_total_tipe_guru": komisiGuru},
		"affiliate":   rows,
		"catatan":     "Rupiah. total_semua mencakup semua affiliate, tidak ikut saringan. Komisi per orang tidak ditampilkan untuk tipe guru.",
		"link":        aiLink(p, "/app/leads/affiliate"),
	}, nil
}
