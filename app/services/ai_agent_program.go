package services

import (
	"context"
	"fmt"
	"math"

	"github.com/maulanashalihin/laju-go/app/models"
)

// Program pendek (batch, sesi, kehadiran, kelas) and Ijazah Program tools.
// Attendance link tokens, certificate link tokens, Zoom links, and proof
// files are never returned, also not to tokens with the contact permission.

func (s *AIAgentService) programTools() []AITool {
	out := []AITool{}
	sesiProps := map[string]any{
		"judul":     aiProp("string", "Judul atau materi sesi (maks 120 karakter)."),
		"tanggal":   aiProp("string", "Tanggal sesi YYYY-MM-DD (WIB)."),
		"jam_mulai": aiProp("string", "Jam mulai JJ:MM (WIB), mis. 19:30."),
	}
	if s.fitur.Program != nil {
		out = append(out,
			AITool{
				Name:  "daftar_program",
				Title: "Daftar program",
				Description: "Isi halaman Program: program reguler dan program pendek (kelas singkat berbatch) dengan produk, harga, batch pendaftaran, " +
					"jumlah lead yang masih berjalan dan yang closing, jumlah sesi, dan jumlah peserta. Pakai program_id untuk detail_program.",
				InputSchema: aiSchema(map[string]any{
					"termasuk_nonaktif": aiProp("boolean", "true = sertakan program yang sudah dinonaktifkan."),
				}),
				Roles: aiRolesCRM,
				run:   s.toolDaftarProgram,
			},
			AITool{
				Name:  "detail_program",
				Title: "Detail program pendek",
				Description: "Satu batch program pendek: sesi dan kehadirannya, kelas ikhwan/akhwat, peserta (order_id, kelas, sesi yang dihadiri, status ijazah), " +
					"pendaftar yang bukti bayarnya menunggu verifikasi, dan daftar batch lain. Tanpa batch_id = batch pendaftaran aktif atau batch terbaru.",
				InputSchema: aiSchema(map[string]any{
					"program_id": aiIntProp("ID program (dari daftar_program).", 1, math.MaxInt64),
					"batch_id":   aiIntProp("ID batch (dari hasil sebelumnya); 0 = peserta tanpa batch.", 0, math.MaxInt64),
				}, "program_id"),
				Roles: aiRolesCRM,
				run:   s.toolDetailProgram,
			},
			AITool{
				Name: "buat_sesi_program", Title: "Buat sesi program pendek",
				Description: "TULIS. Tambah satu sesi pertemuan di batch program pendek. Cek detail_program dulu agar nomor sesi tidak dobel. Link absensi sesi dibuat sistem dan hanya tampil di dashboard.",
				InputSchema: aiSchema(aiMerge(sesiProps, map[string]any{
					"program_id": aiIntProp("ID program pendek.", 1, math.MaxInt64),
					"batch_id":   aiIntProp("ID batch dari detail_program; 0 = program tanpa batch.", 0, math.MaxInt64),
					"ke":         aiIntProp("Nomor sesi (1–100).", 1, 100),
				}), "program_id", "batch_id", "ke", "tanggal"),
				Roles: aiRolesSumberLead,
				Write: true,
				run:   s.toolBuatSesiProgram,
			},
			AITool{
				Name: "ubah_sesi_program", Title: "Ubah sesi program pendek",
				Description: "TULIS. Ubah nomor, judul, tanggal, atau jam satu sesi. Isi hanya yang berubah. Batch sesi tidak bisa dipindah dan sesi tidak bisa dihapus lewat tool ini.",
				InputSchema: aiSchema(aiMerge(sesiProps, map[string]any{
					"sesi_id": aiIntProp("ID sesi dari detail_program.", 1, math.MaxInt64),
					"ke":      aiIntProp("Nomor sesi baru (1–100).", 1, 100),
				}), "sesi_id"),
				Roles:       aiRolesSumberLead,
				Write:       true,
				Destructive: true,
				run:         s.toolUbahSesiProgram,
			},
			AITool{
				Name: "catat_hadir_program", Title: "Catat kehadiran peserta program",
				Description: "TULIS. Koreksi kehadiran peserta di satu sesi program pendek seperti centang di dashboard. hadir=false menghapus tanda hadirnya. " +
					"Kehadiran menentukan lulus otomatis (hadir beberapa sesi berturut-turut), jadi catat hanya yang benar-benar terbukti hadir atau tidak.",
				InputSchema: aiSchema(map[string]any{
					"sesi_id": aiIntProp("ID sesi dari detail_program.", 1, math.MaxInt64),
					"order_ids": map[string]any{"type": "array", "items": map[string]any{"type": "integer", "minimum": 1}, "minItems": 1, "maxItems": 100,
						"description": "order_id peserta dari detail_program (batch yang sama dengan sesi)."},
					"hadir": aiProp("boolean", "true = hadir, false = batalkan tanda hadir."),
				}, "sesi_id", "order_ids", "hadir"),
				Roles:       aiRolesSumberLead,
				Write:       true,
				Destructive: true,
				run:         s.toolCatatHadirProgram,
			},
		)
	}
	if s.fitur.Ijazah != nil {
		out = append(out, AITool{
			Name:  "ijazah_program",
			Title: "Ijazah program pendek",
			Description: "Isi halaman Ijazah Program. Tanpa program_id: jumlah lulus, perlu dicek, dan disetujui per batch. Dengan program_id: peserta lulus satu batch " +
				"dengan status datanya (belum_isi, sudah_isi = perlu dicek admin, perlu_perbaikan, disetujui) dan kelengkapan data guru di ijazah. " +
				"Menyetujui data dan mencetak ijazah dilakukan manusia di dashboard.",
			InputSchema: aiSchema(map[string]any{
				"program_id": aiIntProp("ID program. Kosong = ringkasan semua program.", 1, math.MaxInt64),
				"batch_id":   aiIntProp("ID batch. Kosong = batch bawaan halaman.", 0, math.MaxInt64),
				"kelompok":   aiEnumProp("Saring peserta ikhwan atau akhwat menurut data ijazahnya.", "ikhwan", "akhwat"),
				"status":     aiEnumProp("Saring status data ijazah.", models.IjazahBelumIsi, models.IjazahSudahIsi, models.IjazahPerluPerbaikan, models.IjazahDisetujui),
			}),
			Roles: aiRolesIjazah,
			run:   s.toolIjazahProgram,
		})
	}
	return out
}

func aiProgramLink(p *models.AIPrincipal, id, batchID int64) string {
	return aiLink(p, fmt.Sprintf("/app/leads/program/%d?batch=%d", id, batchID))
}

func (s *AIAgentService) toolDaftarProgram(ctx context.Context, p *models.AIPrincipal, a aiArgs) (any, error) {
	list, err := s.fitur.Program.List()
	if err != nil {
		return nil, err
	}
	rows := []map[string]any{}
	nonaktif := 0
	for _, x := range list {
		if !x.IsAktif {
			nonaktif++
			if !a.bool("termasuk_nonaktif") {
				continue
			}
		}
		row := map[string]any{
			"program_id": x.ID, "nama": x.Nama, "jenis": x.Jenis, "aktif": x.IsAktif, "keterangan": aiTruncate(x.Keterangan, 300),
			"lead_berjalan": x.LeadOpen, "lead_closing": x.LeadWon, "link": aiLink(p, fmt.Sprintf("/app/leads/program/%d", x.ID)),
		}
		if x.ProdukNama != "" {
			row["produk"], row["harga"] = x.ProdukNama, x.ProdukHarga
		}
		if x.Jenis == LeadProgramJenisProgram {
			row["batch_pendaftaran"] = map[string]any{"batch_id": x.ProdukBatchID, "nama": x.BatchNama}
			row["jumlah_sesi"], row["jumlah_peserta"], row["kapasitas_per_kelas"] = x.JumlahSesi, x.JumlahPeserta, x.KapasitasKelas
		}
		rows = append(rows, row)
	}
	return map[string]any{
		"data_per": aiWIB(s.now()), "jumlah": len(rows), "program": rows, "program_nonaktif": nonaktif,
		"catatan": "jenis program = program pendek (punya sesi, kelas, ijazah); jenis lain = program reguler. Harga dalam Rupiah.",
		"link":    aiLink(p, "/app/leads/program"),
	}, nil
}

func (s *AIAgentService) toolDetailProgram(ctx context.Context, p *models.AIPrincipal, a aiArgs) (any, error) {
	id, err := a.int("program_id", 0, 1, math.MaxInt64)
	if err != nil {
		return nil, err
	}
	if id == 0 {
		return nil, aiArgErr("program_id wajib diisi (lihat daftar_program)")
	}
	batch, err := a.int("batch_id", -1, 0, math.MaxInt64)
	if err != nil {
		return nil, err
	}
	d, err := s.fitur.Program.DetailBaca(id, batch)
	if err != nil {
		return nil, aiErrLayanan(err)
	}
	kelasNama := map[int64]string{}
	kelas := make([]map[string]any, 0, len(d.Kelas))
	for _, k := range d.Kelas {
		kelasNama[k.ID] = k.Nama
		kelas = append(kelas, map[string]any{"kelas_program_id": k.ID, "nama": k.Nama, "pengajar": k.Pengajar, "jumlah_peserta": k.Jumlah, "ada_link_zoom": k.ZoomURL != ""})
	}
	ke := map[int64]int64{}
	sesi := make([]map[string]any, 0, len(d.Sesi))
	for _, x := range d.Sesi {
		ke[x.ID] = x.Ke
		sesi = append(sesi, map[string]any{
			"sesi_id": x.ID, "ke": x.Ke, "judul": x.Judul, "tanggal": x.Tanggal, "jam_mulai": x.JamMulai,
			"hadir": x.Hadir, "persen_hadir": aiPercent(x.Hadir, int64(len(d.Peserta))),
		})
	}
	tanpaKelas, lulus := 0, 0
	peserta := make([]map[string]any, 0, len(d.Peserta))
	for _, x := range d.Peserta {
		hadirKe := make([]int64, 0, len(x.Hadir))
		for _, sid := range x.Hadir {
			if n, ok := ke[sid]; ok {
				hadirKe = append(hadirKe, n)
			}
		}
		row := map[string]any{"order_id": x.OrderID, "order_no": x.OrderNo, "terdaftar": x.Tanggal, "jenis_kelamin": x.JenisKelamin,
			"kelas": kelasNama[x.KelasID], "hadir_sesi_ke": hadirKe}
		if x.LeadID > 0 {
			row["lead_ref"], row["link"] = aiLeadRef(x.LeadID), s.leadLink(p, x.LeadID)
		}
		if kelasNama[x.KelasID] == "" {
			tanpaKelas++
		}
		if x.Ijazah != nil {
			lulus++
			row["status_ijazah"] = x.Ijazah.Status
		}
		aiNama(p.CanReadContact, row, x.Nama, x.NoWA)
		peserta = append(peserta, row)
	}
	menunggu := make([]map[string]any, 0, len(d.MenungguVerifikasi))
	for _, x := range d.MenungguVerifikasi {
		row := map[string]any{"lead_ref": aiLeadRef(x.LeadID), "jenis_kelamin": x.JenisKelamin, "nominal": x.Amount,
			"bukti_diunggah": aiWIBTeks(x.Diunggah), "perlu_ditinjau": x.PerluTinjau, "link": s.leadLink(p, x.LeadID)}
		aiNama(p.CanReadContact, row, x.Nama, x.Phone)
		menunggu = append(menunggu, row)
	}
	batches := make([]map[string]any, 0, len(d.Batches))
	for _, b := range d.Batches {
		batches = append(batches, map[string]any{"batch_id": b.ID, "nama": b.Nama, "mulai": b.Mulai, "aktif": b.IsAktif, "jumlah_sesi": b.JumlahSesi, "jumlah_peserta": b.JumlahPeserta})
	}
	return map[string]any{
		"data_per": aiWIB(s.now()),
		"program": map[string]any{"program_id": d.Program.ID, "nama": d.Program.Nama, "jenis": d.Program.Jenis, "aktif": d.Program.IsAktif,
			"produk": d.Program.ProdukNama, "harga": d.Program.ProdukHarga, "kapasitas_per_kelas": d.Program.KapasitasKelas},
		"batch_id": d.BatchID, "batch_tersedia": batches,
		"jumlah_peserta": len(peserta), "belum_punya_kelas": tanpaKelas, "lulus": lulus,
		"sesi": sesi, "kelas": kelas, "peserta": peserta, "menunggu_verifikasi_bayar": menunggu,
		"catatan": "belum_punya_kelas bisa berarti pendaftar baru yang ditempatkan sistem saat halaman program dibuka, atau jenis kelaminnya belum tercatat.",
		"link":    aiProgramLink(p, d.Program.ID, d.BatchID),
	}, nil
}

func (s *AIAgentService) toolBuatSesiProgram(ctx context.Context, p *models.AIPrincipal, a aiArgs) (any, error) {
	id, err := a.int("program_id", 0, 1, math.MaxInt64)
	if err != nil {
		return nil, err
	}
	if id == 0 || !a.ada("batch_id") || !a.ada("ke") {
		return nil, aiArgErr("program_id, batch_id, dan ke wajib diisi (lihat detail_program)")
	}
	req := models.ProgramSesiRequest{Judul: a.str("judul"), JamMulai: a.str("jam_mulai")}
	if req.BatchID, err = a.int("batch_id", 0, 0, math.MaxInt64); err != nil {
		return nil, err
	}
	if req.Ke, err = a.int("ke", 0, 1, 100); err != nil {
		return nil, err
	}
	if req.Tanggal, err = aiTanggal(a.str("tanggal"), "tanggal", true); err != nil {
		return nil, err
	}
	sesiID, err := s.fitur.Program.CreateSesi(id, req)
	if err != nil {
		return nil, aiErrLayanan(err)
	}
	return map[string]any{"ok": true, "sesi_id": sesiID, "program_id": id, "batch_id": req.BatchID, "ke": req.Ke,
		"tanggal": req.Tanggal, "jam_mulai": req.JamMulai, "link": aiProgramLink(p, id, req.BatchID)}, nil
}

func (s *AIAgentService) toolUbahSesiProgram(ctx context.Context, p *models.AIPrincipal, a aiArgs) (any, error) {
	id, err := a.int("sesi_id", 0, 1, math.MaxInt64)
	if err != nil {
		return nil, err
	}
	cur, err := s.querier.GetProgramSesi(ctx, id)
	if err != nil {
		return nil, aiErrLayanan(err)
	}
	req := models.ProgramSesiRequest{BatchID: cur.BatchID, Judul: a.strOr("judul", cur.Judul), JamMulai: a.strOr("jam_mulai", cur.JamMulai)}
	if req.Ke, err = a.int("ke", cur.Ke, 1, 100); err != nil {
		return nil, err
	}
	if req.Tanggal, err = aiTanggal(a.strOr("tanggal", cur.Tanggal), "tanggal", true); err != nil {
		return nil, err
	}
	if err := s.fitur.Program.UpdateSesi(id, req); err != nil {
		return nil, aiErrLayanan(err)
	}
	return map[string]any{
		"ok": true, "sesi_id": id,
		"sebelum": map[string]any{"ke": cur.Ke, "judul": cur.Judul, "tanggal": cur.Tanggal, "jam_mulai": cur.JamMulai},
		"sesudah": map[string]any{"ke": req.Ke, "judul": req.Judul, "tanggal": req.Tanggal, "jam_mulai": req.JamMulai},
		"link":    aiProgramLink(p, cur.ProgramID, cur.BatchID),
	}, nil
}

func (s *AIAgentService) toolCatatHadirProgram(ctx context.Context, p *models.AIPrincipal, a aiArgs) (any, error) {
	id, err := a.int("sesi_id", 0, 1, math.MaxInt64)
	if err != nil {
		return nil, err
	}
	orders, err := a.ids("order_ids", 100)
	if err != nil {
		return nil, err
	}
	if _, ok := a.m["hadir"].(bool); !ok {
		return nil, aiArgErr("hadir wajib diisi true atau false")
	}
	sesi, err := s.querier.GetProgramSesi(ctx, id)
	if err != nil {
		return nil, aiErrLayanan(err)
	}
	hadir := a.bool("hadir")
	berhasil, gagal := []int64{}, []map[string]any{}
	for _, order := range orders {
		if _, err := s.fitur.Program.SetHadir(id, order, hadir); err != nil {
			e := aiErrLayanan(err)
			if _, ok := e.(aiArgError); !ok {
				return nil, e
			}
			gagal = append(gagal, map[string]any{"order_id": order, "alasan": e.Error()})
			continue
		}
		berhasil = append(berhasil, order)
	}
	return map[string]any{"ok": len(gagal) == 0, "sesi_id": id, "ke": sesi.Ke, "hadir": hadir, "berhasil": berhasil, "gagal": gagal,
		"link": aiProgramLink(p, sesi.ProgramID, sesi.BatchID)}, nil
}

func (s *AIAgentService) toolIjazahProgram(ctx context.Context, p *models.AIPrincipal, a aiArgs) (any, error) {
	id, err := a.int("program_id", 0, 1, math.MaxInt64)
	if err != nil {
		return nil, err
	}
	batchMap := func(b models.ProgramIjazahBatch) map[string]any {
		return map[string]any{"batch_id": b.ID, "nama": b.Nama, "mulai": b.Mulai, "lulus": b.Lulus, "perlu_dicek": b.PerluDicek, "disetujui": b.Disetujui, "data_guru_siap": b.GuruSiap}
	}
	if id == 0 {
		list, err := s.fitur.Ijazah.DaftarProgram(ctx)
		if err != nil {
			return nil, err
		}
		rows := make([]map[string]any, 0, len(list))
		for _, x := range list {
			batches := make([]map[string]any, 0, len(x.Batch))
			for _, b := range x.Batch {
				batches = append(batches, batchMap(b))
			}
			rows = append(rows, map[string]any{"program_id": x.ID, "nama": x.Nama, "batch": batches, "link": aiLink(p, fmt.Sprintf("/app/ijazah-program/%d", x.ID))})
		}
		return map[string]any{"data_per": aiWIB(s.now()), "program": rows, "link": aiLink(p, "/app/ijazah-program")}, nil
	}
	batch, err := a.int("batch_id", -1, 0, math.MaxInt64)
	if err != nil {
		return nil, err
	}
	status, err := a.enum("status", "", models.IjazahBelumIsi, models.IjazahSudahIsi, models.IjazahPerluPerbaikan, models.IjazahDisetujui)
	if err != nil {
		return nil, err
	}
	kelompok, err := a.enum("kelompok", "", "ikhwan", "akhwat")
	if err != nil {
		return nil, err
	}
	d, err := s.fitur.Ijazah.HalamanBaca(ctx, id, batch)
	if err != nil {
		return nil, aiErrLayanan(err)
	}
	peserta := []map[string]any{}
	for _, x := range d.Peserta {
		if x.Ijazah == nil || (status != "" && x.Ijazah.Status != status) {
			continue
		}
		// Empty until the participant fills in the form.
		k := map[string]string{"L": "ikhwan", "P": "akhwat"}[x.Ijazah.JenisKelamin]
		if kelompok != "" && k != kelompok {
			continue
		}
		row := map[string]any{
			"order_id": x.OrderID, "order_no": x.OrderNo, "status": x.Ijazah.Status, "alasan_perbaikan": x.Ijazah.AlasanPerbaikan,
			"lulus": aiWIBTeks(x.Ijazah.LulusAt), "diisi": aiWIBTeks(x.Ijazah.DiisiAt), "disetujui": aiWIBTeks(x.Ijazah.DisetujuiAt),
			"kelompok": k, "cara_lulus": x.Ijazah.Sumber, "sudah_kirim_foto": x.Ijazah.AdaFoto,
		}
		if p.CanReadContact {
			row["nama"], row["nama_di_ijazah"] = x.Nama, x.Ijazah.NamaIjazah
		} else {
			row["nama_depan"] = aiSafeFirstName(x.Nama)
		}
		peserta = append(peserta, row)
	}
	guru := make([]map[string]any, 0, len(d.Guru.Ijazah))
	for _, g := range d.Guru.Ijazah {
		guru = append(guru, map[string]any{"ijazah": g.Label, "guru": g.Nama, "tanggal_ijazah": g.Tanggal, "lengkap": g.Lengkap, "yang_kurang": g.Kurang})
	}
	batches := make([]map[string]any, 0, len(d.Batches))
	for _, b := range d.Batches {
		batches = append(batches, batchMap(b))
	}
	return map[string]any{
		"data_per": aiWIB(s.now()), "program_id": d.ID, "program": d.Nama, "batch_id": d.BatchID, "batch": d.BatchNama, "batch_tersedia": batches,
		"jumlah": len(peserta), "peserta": peserta, "guru_di_ijazah": guru,
		"link": aiLink(p, fmt.Sprintf("/app/ijazah-program/%d?batch=%d", d.ID, d.BatchID)),
	}, nil
}
