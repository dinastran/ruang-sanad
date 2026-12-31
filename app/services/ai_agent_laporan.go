package services

import (
	"context"
	"errors"
	"math"
	"strings"

	"github.com/maulanashalihin/laju-go/app/models"
)

// Kelas per Guru, Analitik Santri, Pesanan Produk, Pengingat & Rapor
// Otomatis, Ujroh, and Laporan Keuangan tools. Ujroh and kasbon leave only as
// totals: no amount is ever tied to a guru (keputusan pemilik 30 Des 2026).

var aiPeriodeAnalitik = map[string]string{"hari_ini": "today", "7_hari": "7d", "14_hari": "14d", "30_hari": "30d", "bulan_ini": "this_month", "semua": "all"}

func (s *AIAgentService) laporanTools() []AITool {
	out := []AITool{}
	if s.fitur.Kelas != nil {
		out = append(out, AITool{
			Name:  "kelas_per_guru",
			Title: "Kelas per guru",
			Description: "Isi halaman Kelas > Per Guru: beban tiap guru (jumlah kelas aktif, santri, dan yang cuti) dengan daftar kelas dan jadwalnya, kelas tanpa guru, " +
				"serta kelas nonaktif yang masih punya santri. Dengan guru_id = termasuk nama santri per kelas.",
			InputSchema: aiSchema(map[string]any{
				"guru_id": aiIntProp("Satu guru saja, lengkap dengan nama santri.", 1, math.MaxInt64),
			}),
			Roles: aiRolesProduk,
			run:   s.toolKelasPerGuru,
		})
	}
	if s.fitur.Analitik != nil {
		out = append(out, AITool{
			Name:  "analitik_santri",
			Title: "Analitik santri",
			Description: "Isi halaman Analisis Santri dalam bentuk agregat: santri per status, arus masuk/cuti/nonaktif/tidak lanjut pada periode beserta periode sebelumnya, " +
				"sebaran usia, gender, domisili, level, tipe, status per angkatan, alasan berhenti, dan data yang masih kosong.",
			InputSchema: aiSchema(aiMerge(aiRangeProps(), map[string]any{
				"periode":              aiEnumProp("Periode siap pakai (kosong = bawaan halaman).", "hari_ini", "7_hari", "14_hari", "30_hari", "bulan_ini", "semua"),
				"bulan":                aiProp("string", "Satu bulan YYYY-MM (mengalahkan periode)."),
				"angkatan_pendaftaran": aiProp("string", "Saring angkatan pendaftaran."),
				"angkatan_kelas":       aiProp("string", "Saring angkatan kelas."),
				"level":                aiProp("string", "Saring kode level."),
				"tipe":                 aiProp("string", "Saring tipe kelas, mis. Reguler atau Private."),
			})),
			Roles: aiRolesProduk,
			run:   s.toolAnalitikSantri,
		})
	}
	if s.fitur.Pesanan != nil {
		out = append(out, AITool{
			Name:  "pesanan_produk",
			Title: "Pesanan produk",
			Description: "Isi halaman Pesanan Produk: pesanan terbaru dengan nomor, tanggal, sumber, status (aktif/dibatalkan), item, dan total. " +
				"Pembeli tampil nama depan saja tanpa izin kontak. Membuat dan membatalkan pesanan hanya di dashboard.",
			InputSchema: aiSchema(map[string]any{
				"kata":   aiProp("string", "Cari nomor pesanan, pembeli, atau produk."),
				"status": aiEnumProp("Saring status.", "aktif", "dibatalkan"),
				"batas":  aiIntProp("Jumlah pesanan terbaru yang diperiksa (default 50).", 1, 200),
			}),
			Roles: aiRolesProduk,
			run:   s.toolPesananProduk,
		})
	}
	if s.fitur.Pengingat != nil && s.rapor != nil {
		out = append(out, AITool{
			Name:  "status_pesan_otomatis",
			Title: "Status pengingat dan rapor otomatis",
			Description: "Kondisi pesan otomatis ke santri: pengingat kelas (mode, jumlah terkirim/menunggu/gagal per pertemuan pada satu tanggal, kelas yang datanya kurang sehingga tidak diingatkan) " +
				"dan rapor bulanan (mode, progres, yang gagal). Hanya baca; mode dan template diubah di dashboard.",
			InputSchema: aiSchema(map[string]any{
				"tanggal":       aiProp("string", "Tanggal pengingat YYYY-MM-DD (kosong = hari ini)."),
				"periode_rapor": aiProp("string", "Bulan rapor YYYY-MM (kosong = bulan lalu)."),
			}),
			Roles: aiRolesTodo,
			run:   s.toolStatusPesanOtomatis,
		})
	}
	if s.fitur.Ujroh != nil {
		out = append(out, AITool{
			Name:  "rekap_ujroh",
			Title: "Rekap ujroh bulanan",
			Description: "Total ujroh satu bulan: pokok dari pertemuan, komponen tambahan, potongan kasbon, total yang diterima, yang sudah dan belum dibayar, jumlah guru dan pertemuan, " +
				"jumlah guru yang sudah dan belum mengonfirmasi pertemuannya, jumlah guru yang punya catatan (mis. ujroh kurang), serta status kunci. Nominal per guru sengaja tidak tersedia; arahkan pengguna ke dashboard.",
			InputSchema: aiSchema(map[string]any{"bulan": aiProp("string", "Bulan YYYY-MM. Kosong = bulan berjalan.")}),
			Roles:       aiRolesKeuangan,
			run:         s.toolRekapUjroh,
		})
	}
	if s.fitur.Laporan != nil {
		out = append(out, AITool{
			Name:  "laporan_keuangan",
			Title: "Laporan keuangan",
			Description: "Isi halaman Laporan Keuangan untuk satu rentang tanggal (default bulan berjalan): pemasukan SPP dan produk, pengeluaran ujroh dan kasbon (total saja), saldo, " +
				"SPP per metode dan per angkatan, tagihan terbit, dan piutang SPP. Rincian tagihan per santri: daftar_tagihan.",
			InputSchema: aiSchema(aiRangeProps()),
			Roles:       aiRolesKeuanganPenuh,
			run:         s.toolLaporanKeuangan,
		})
	}
	return out
}

func (s *AIAgentService) toolKelasPerGuru(ctx context.Context, p *models.AIPrincipal, a aiArgs) (any, error) {
	guruID, err := a.int("guru_id", 0, 1, math.MaxInt64)
	if err != nil {
		return nil, err
	}
	d, err := s.fitur.Kelas.PerGuru(ctx)
	if err != nil {
		return nil, err
	}
	kelasMap := func(k models.KelasPerGuruKelas, nama bool) map[string]any {
		row := map[string]any{"kelas_id": k.ID, "kelas": k.Judul, "jadwal": k.Jadwal, "angkatan": k.Angkatan, "jenis_kelamin": k.JenisKelamin,
			"jumlah_santri": len(k.Santri), "link": aiKelasLink(p, k.ID)}
		if nama {
			santri := make([]map[string]any, 0, len(k.Santri))
			for _, m := range k.Santri {
				santri = append(santri, map[string]any{"santri_id": m.ID, "nama": m.Nama, "status": m.Status})
			}
			row["santri"] = santri
		}
		return row
	}
	rows := []map[string]any{}
	totalKelas, totalSantri := 0, 0
	for _, g := range d.Guru {
		if guruID > 0 && g.GuruID != guruID {
			continue
		}
		totalKelas, totalSantri = totalKelas+g.JumlahKelas, totalSantri+g.JumlahSantri
		kelas := make([]map[string]any, 0, len(g.Kelas))
		for _, k := range g.Kelas {
			kelas = append(kelas, kelasMap(k, guruID > 0))
		}
		row := map[string]any{"guru_id": g.GuruID, "guru": strings.TrimSpace(g.Nama + " " + g.Gelar), "guru_aktif": g.IsAktif,
			"jumlah_kelas": g.JumlahKelas, "jumlah_santri": g.JumlahSantri, "jumlah_cuti": g.JumlahCuti, "kelas": kelas}
		if g.GuruID == 0 {
			row["guru"] = "Tanpa guru"
		}
		rows = append(rows, row)
	}
	if guruID > 0 && len(rows) == 0 {
		return nil, aiArgErr("guru_id tidak ditemukan atau guru nonaktif tanpa kelas; cek daftar_guru")
	}
	out := map[string]any{
		"data_per": aiWIB(s.now()), "total_kelas_aktif": totalKelas, "total_santri": totalSantri, "guru": rows,
		"catatan": "jumlah_santri = status aktif dan cuti. Kelas nonaktif tidak dihitung di beban guru.", "link": aiLink(p, "/app/kelas/per-guru"),
	}
	if guruID == 0 {
		nonaktif := make([]map[string]any, 0, len(d.KelasNonaktif))
		for _, k := range d.KelasNonaktif {
			row := kelasMap(k, false)
			row["guru"] = k.GuruNama
			nonaktif = append(nonaktif, row)
		}
		out["kelas_nonaktif_masih_ada_santri"] = nonaktif
	}
	return out, nil
}

func (s *AIAgentService) toolAnalitikSantri(ctx context.Context, p *models.AIPrincipal, a aiArgs) (any, error) {
	f := models.SantriAnalyticsFilters{
		AngkatanPendaftaran: a.str("angkatan_pendaftaran"), AngkatanKelas: a.str("angkatan_kelas"), Level: a.str("level"), Tipe: a.str("tipe"), Page: 1, Limit: 1,
	}
	periode, err := a.enum("periode", "", "hari_ini", "7_hari", "14_hari", "30_hari", "bulan_ini", "semua")
	if err != nil {
		return nil, err
	}
	f.Periode = aiPeriodeAnalitik[periode]
	dari, sampai, err := a.dateRange(3660)
	if err != nil {
		return nil, err
	}
	switch {
	case dari != "":
		f.Periode, f.DateFrom, f.DateTo = "custom", dari, sampai
	case a.ada("bulan"):
		if f.Bulan, err = a.month("bulan", s.today()); err != nil {
			return nil, err
		}
		f.Periode = "month"
	}
	d, err := s.fitur.Analitik.Get(f)
	if err != nil {
		return nil, aiErrLayanan(err)
	}
	return map[string]any{
		"data_per":            aiWIB(s.now()),
		"periode":             map[string]any{"label": d.Period.Label, "dari": d.Period.From, "sampai": d.Period.To, "sebelumnya_dari": d.Period.PrevFrom, "sebelumnya_sampai": d.Period.PrevTo},
		"ringkasan_status":    d.Summary,
		"arus_periode":        d.FlowSummary,
		"arus_sebelumnya":     d.FlowPrev,
		"arus_per_waktu":      d.Flow,
		"sebaran_usia":        d.AgeDistribution,
		"sebaran_gender":      d.GenderDistribution,
		"sebaran_domisili":    d.DomisiliDistribution,
		"sebaran_level":       d.LevelDistribution,
		"sebaran_tipe":        d.TipeDistribution,
		"status_per_angkatan": d.StatusByAngkatan,
		"tidak_aktif":         map[string]any{"jumlah": d.Off.Counts, "per_bulan": d.Off.Months, "alasan": d.Off.Reasons},
		"data_kosong":         d.DataQuality,
		"catatan":             "Agregat saja. Nama santri di balik angka: daftar_santri. tanpa_tanggal = berhenti/cuti tanpa tanggal tercatat, jadi tidak masuk arus periode.",
		"link":                aiLink(p, "/app/analitik-santri"),
	}, nil
}

func (s *AIAgentService) toolPesananProduk(ctx context.Context, p *models.AIPrincipal, a aiArgs) (any, error) {
	status, err := a.enum("status", "", "aktif", "dibatalkan")
	if err != nil {
		return nil, err
	}
	batas, err := a.int("batas", 50, 1, 200)
	if err != nil {
		return nil, err
	}
	list, err := s.fitur.Pesanan.List(a.str("kata"), batas)
	if err != nil {
		return nil, err
	}
	rows := []map[string]any{}
	var omzet int64
	for _, o := range list {
		if status != "" && o.Status != status {
			continue
		}
		if o.Status == "aktif" {
			omzet += o.Total
		}
		items := make([]map[string]any, 0, len(o.Items))
		for _, it := range o.Items {
			items = append(items, map[string]any{"produk": it.ProdukNama, "batch": it.BatchNama, "kategori": it.Kategori, "qty": it.Qty, "harga_satuan": it.HargaSatuan, "subtotal": it.Subtotal})
		}
		row := map[string]any{"order_id": o.ID, "order_no": o.OrderNo, "tanggal": o.Tanggal, "sumber": o.Sumber, "status": o.Status, "catatan": aiContactText(p, o.Catatan),
			"dicatat_oleh": o.DicatatOleh, "total": o.Total, "item": items}
		aiNama(p.CanReadContact, row, o.NamaPembeli, o.NoWA)
		rows = append(rows, row)
	}
	return map[string]any{
		"data_per": aiWIB(s.now()), "jumlah": len(rows), "total_pesanan_aktif": omzet, "pesanan": rows,
		"catatan": "Total dalam Rupiah dan hanya untuk pesanan yang ditampilkan. Omzet per bulan: tren_program dengan dimensi=produk.", "link": aiLink(p, "/app/produk-crm/orders"),
	}, nil
}

func (s *AIAgentService) toolStatusPesanOtomatis(ctx context.Context, p *models.AIPrincipal, a aiArgs) (any, error) {
	tanggal, err := aiTanggal(a.str("tanggal"), "tanggal", false)
	if err != nil {
		return nil, err
	}
	periode := ""
	if a.ada("periode_rapor") {
		if periode, err = a.month("periode_rapor", s.today()); err != nil {
			return nil, err
		}
	}
	h, err := s.fitur.Pengingat.Halaman(ctx)
	if err != nil {
		return nil, err
	}
	r, err := s.fitur.Pengingat.Riwayat(ctx, tanggal)
	if err != nil {
		return nil, aiErrLayanan(err)
	}
	// Only messages that did not arrive are listed; the text is left out.
	gagal := func(kelas string, pesan []models.PengingatRiwayatPesan) []map[string]any {
		out := []map[string]any{}
		for _, m := range pesan {
			if m.Status == "gagal" || m.Status == "lewat_batas" {
				out = append(out, map[string]any{"santri_id": m.SantriID, "santri": m.SantriNama, "kelas": kelas, "status": m.Status, "keterangan": aiContactText(p, m.Keterangan)})
			}
		}
		return out
	}
	pertemuan, gagalIngat := make([]map[string]any, 0, len(r.Pertemuan)), []map[string]any{}
	for _, x := range r.Pertemuan {
		pertemuan = append(pertemuan, map[string]any{"kelas_id": x.KelasID, "kelas": x.NamaKelas, "tanggal": x.Tanggal, "jam": x.Jam, "jumlah": x.Jumlah})
		gagalIngat = append(gagalIngat, gagal(x.NamaKelas, x.Pesan)...)
	}
	rp, err := s.rapor.Halaman(ctx)
	if err != nil {
		return nil, err
	}
	rr, err := s.rapor.Riwayat(ctx, periode)
	if err != nil {
		return nil, aiErrLayanan(err)
	}
	gagalRapor := []map[string]any{}
	for _, x := range rr.Kelas {
		gagalRapor = append(gagalRapor, gagal(x.NamaKelas, x.Pesan)...)
	}
	return map[string]any{
		"data_per": aiWIB(s.now()),
		"pengingat_kelas": map[string]any{
			"mode": h.Pengaturan.Mode, "jam_sebelum_kelas": h.Pengaturan.JamSebelum, "tanggal": r.Tanggal, "jumlah": r.Jumlah,
			"per_pertemuan": pertemuan, "gagal": gagalIngat, "kelas_data_kurang": h.DataKurang, "link": aiLink(p, "/app/sapa-mahasantri?tab=pengingat"),
		},
		"rapor_otomatis": map[string]any{
			"mode": rp.Pengaturan.Mode, "mode_uji": rp.Pengaturan.Uji, "kuota_harian": rp.Pengaturan.KuotaHarian, "progres_bulan_lalu": rp.Ringkasan,
			"periode": rr.Periode, "jumlah": rr.Jumlah, "gagal": gagalRapor, "link": aiLink(p, "/app/sapa-mahasantri?tab=rapor"),
		},
		"catatan": "Pesan gagal ditindaklanjuti lewat todo_admin_kelas. Mode mati berarti tidak ada pesan yang direncanakan, bukan gangguan.",
	}, nil
}

func (s *AIAgentService) toolRekapUjroh(ctx context.Context, p *models.AIPrincipal, a aiArgs) (any, error) {
	bulan, err := a.month("bulan", s.today())
	if err != nil {
		return nil, err
	}
	d, err := s.fitur.Ujroh.GetRekap(bulan)
	if err != nil {
		if errors.Is(err, ErrUjrohBulanTidakValid) {
			return nil, aiArgErr("%s", err.Error())
		}
		return nil, err
	}
	dibayar, selisih, konfirmasiBeda := 0, 0, 0
	for _, g := range d.Guru {
		if g.Dibayar {
			dibayar++
		}
		if g.Selisih {
			selisih++
		}
		if g.Dikonfirmasi && g.DikonfirmasiJumlah != g.JumlahPertemuan {
			konfirmasiBeda++
		}
	}
	return map[string]any{
		"data_per": aiWIB(s.now()), "bulan": d.Bulan, "terkunci": d.Terkunci, "dikunci": aiWIBTeks(d.DikunciAt),
		"total_diterima": d.Ringkasan.TotalUjroh, "total_pokok": d.Ringkasan.TotalPokok, "total_komponen": d.Ringkasan.TotalKomponen, "total_kasbon": d.Ringkasan.TotalKasbon,
		"total_sudah_dibayar": d.Ringkasan.TotalDibayar, "total_belum_dibayar": d.Ringkasan.TotalBelum,
		"jumlah_guru": d.Ringkasan.JumlahGuru, "guru_sudah_dibayar": dibayar, "jumlah_pertemuan": d.Ringkasan.JumlahPertemuan,
		"guru_sudah_konfirmasi": d.Ringkasan.GuruKonfirmasi, "guru_belum_konfirmasi": d.Ringkasan.JumlahGuru - d.Ringkasan.GuruKonfirmasi, "guru_dengan_catatan": d.Ringkasan.GuruBercatatan,
		"perlu_dicek": map[string]any{
			"pertemuan_belum_ditutup": d.Berlangsung, "pertemuan_tanpa_guru": len(d.TanpaGuru), "guru_beda_dengan_kunci": selisih, "guru_baru_setelah_kunci": len(d.GuruBaruSelisih),
			"pertemuan_berubah_setelah_konfirmasi": konfirmasiBeda,
		},
		"catatan": "Rupiah. total_diterima = pokok + komponen − kasbon. Bulan yang belum terkunci masih bisa berubah. Rincian per guru dan isi catatannya hanya di dashboard.",
		"link":    aiLink(p, "/app/keuangan/ujroh?bulan="+d.Bulan),
	}, nil
}

func (s *AIAgentService) toolLaporanKeuangan(ctx context.Context, p *models.AIPrincipal, a aiArgs) (any, error) {
	dari, sampai, err := a.dateRange(366)
	if err != nil {
		return nil, err
	}
	d, err := s.fitur.Laporan.GetLaporanKeuangan(models.LaporanKeuanganFilter{Dari: dari, Sampai: sampai})
	if err != nil {
		if errors.Is(err, ErrLaporanPeriodeTidakValid) {
			return nil, aiArgErr("%s", err.Error())
		}
		return nil, err
	}
	return map[string]any{
		"data_per": aiWIB(s.now()), "dari": d.Filter.Dari, "sampai": d.Filter.Sampai,
		"ringkasan": d.Ringkasan, "spp_per_metode": d.SppPerMetode, "spp_per_angkatan": d.SppPerAngkatan,
		"tagihan_terbit": d.Tagihan, "piutang_spp_saat_ini": d.Piutang,
		"catatan": "Rupiah. Hanya transaksi yang tercatat di dashboard (SPP, produk, ujroh, kasbon), jadi saldo bukan laba lembaga: biaya iklan, gaji staf, dan operasional lain tidak termasuk.",
		"link":    aiLink(p, "/app/laporan/keuangan?dari="+d.Filter.Dari+"&sampai="+d.Filter.Sampai),
	}, nil
}
