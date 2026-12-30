package services

import (
	"context"
	"fmt"
	"math"
	"slices"

	"github.com/maulanashalihin/laju-go/app/models"
)

// Koordinator Guru: Monitoring Kelas, Kunjungan Kelas, Penilaian TSI, and
// Riwayat Absensi tools. Visits are only scheduled here: rubric scores, the
// status terlaksana, and sending results to the guru stay with the Koordinator.

var aiKunjunganStatusAI = []string{"dijadwalkan", "ditunda", "batal"}

func (s *AIAgentService) koordinatorKelasTools() []AITool {
	out := []AITool{}
	if s.fitur.Monitoring != nil {
		out = append(out,
			AITool{
				Name:  "monitoring_kelas",
				Title: "Monitoring kelas",
				Description: "Isi halaman Monitoring Kelas per tanggal (default hari ini, maks 31 hari): jadwal yang terlaksana, terlambat, tidak terlaksana, reschedule, badal, dibatalkan, " +
					"persentase keterlaksanaan dan ketepatan jadwal, absensi yang belum lengkap, serta catatan tindak lanjut. rincian=true menambah absensi per santri dan riwayat aktivitas.",
				InputSchema: aiSchema(aiMerge(aiRangeProps(), map[string]any{
					"guru_id":        aiIntProp("Saring satu guru (dari daftar_guru).", 1, math.MaxInt64),
					"kelas_id":       aiIntProp("Saring satu kelas (dari daftar_kelas).", 1, math.MaxInt64),
					"status":         aiEnumProp("Saring status pertemuan.", "belum_mulai", "berlangsung", "selesai", "terlambat", "tidak_terlaksana", "dibatalkan", "kelas_berhenti"),
					"perlu_tindakan": aiProp("boolean", "true = hanya yang perlu tindakan (terlambat, tidak terlaksana, atau absensi belum lengkap)."),
					"rincian":        aiProp("boolean", "true = sertakan absensi per santri dan riwayat aktivitas; persempit dulu dengan guru, kelas, atau tanggal."),
					"batas":          aiIntProp("Jumlah maksimal pertemuan (default 60).", 1, 300),
				})),
				Roles: aiRolesKoordinator,
				run:   s.toolMonitoringKelas,
			},
			AITool{
				Name: "tambah_catatan_monitoring", Title: "Tambah catatan monitoring kelas",
				Description: "TULIS. Tambah catatan tindak lanjut pada satu jadwal di Monitoring Kelas. Tidak mengirim apa pun ke guru.",
				InputSchema: aiSchema(map[string]any{
					"jadwal_id": aiIntProp("jadwal_id dari monitoring_kelas.", 1, math.MaxInt64),
					"kelas_id":  aiIntProp("kelas_id jadwal itu.", 1, math.MaxInt64),
					"catatan":   aiProp("string", "Isi catatan (maks 1000 karakter)."),
				}, "jadwal_id", "kelas_id", "catatan"),
				Roles: aiRolesKoordinator,
				Write: true,
				run:   s.toolTambahCatatanMonitoring,
			},
		)
	}
	if s.fitur.Kunjungan != nil {
		jadwalProps := map[string]any{
			"kelas_id":       aiIntProp("ID kelas yang dikunjungi; harus kelas guru itu.", 1, math.MaxInt64),
			"target_mulai":   aiProp("string", "Awal rentang target kunjungan (YYYY-MM-DD)."),
			"target_selesai": aiProp("string", "Akhir rentang target kunjungan (YYYY-MM-DD)."),
			"catatan":        aiProp("string", "Catatan atau fokus kunjungan (maks 1000 karakter)."),
		}
		out = append(out,
			AITool{
				Name:  "kunjungan_kelas",
				Title: "Kunjungan kelas",
				Description: "Isi halaman Kunjungan Kelas: jadwal dan hasil observasi per guru (nilai rubrik 1–4 per aspek, predikat, status kirim, tanggapan guru), rekap nilai per guru, " +
					"tindak lanjut yang masih terbuka, dan hasil yang belum ditanggapi guru. Dengan kunjungan_id = satu kunjungan lengkap.",
				InputSchema: aiSchema(map[string]any{
					"kunjungan_id": aiIntProp("ID kunjungan untuk detail lengkap.", 1, math.MaxInt64),
					"guru_id":      aiIntProp("Saring satu guru.", 1, math.MaxInt64),
					"status":       aiEnumProp("Saring status kunjungan.", "dijadwalkan", "terlaksana", "ditunda", "batal"),
					"batas":        aiIntProp("Jumlah maksimal kunjungan (default 40).", 1, 200),
				}),
				Roles: aiRolesKoordinator,
				run:   s.toolKunjunganKelas,
			},
			AITool{
				Name: "buat_jadwal_kunjungan", Title: "Jadwalkan kunjungan kelas",
				Description: "TULIS. Jadwalkan kunjungan kelas ke satu guru (status dijadwalkan). Cek kunjungan_kelas dulu agar tidak dobel. Penilaian diisi Koordinator di dashboard.",
				InputSchema: aiSchema(aiMerge(jadwalProps, map[string]any{
					"guru_id": aiIntProp("ID guru (dari daftar_guru).", 1, math.MaxInt64),
				}), "guru_id", "target_mulai"),
				Roles: aiRolesKoordinator,
				Write: true,
				run:   s.toolBuatJadwalKunjungan,
			},
			AITool{
				Name: "ubah_jadwal_kunjungan", Title: "Ubah jadwal kunjungan",
				Description: "TULIS. Ubah kelas, target tanggal, catatan, atau status (dijadwalkan, ditunda, batal) kunjungan yang belum terlaksana. Isi hanya yang berubah. " +
					"Kunjungan yang sudah terlaksana atau sudah dikirim ke guru ditolak.",
				InputSchema: aiSchema(aiMerge(jadwalProps, map[string]any{
					"kunjungan_id": aiIntProp("ID kunjungan dari kunjungan_kelas.", 1, math.MaxInt64),
					"status":       aiEnumProp("Status baru.", aiKunjunganStatusAI...),
				}), "kunjungan_id"),
				Roles:       aiRolesKoordinator,
				Write:       true,
				Destructive: true,
				run:         s.toolUbahJadwalKunjungan,
			},
			AITool{
				Name: "tambah_tindak_lanjut_kunjungan", Title: "Tambah tindak lanjut kunjungan",
				Description: "TULIS. Tambah tindak lanjut pada kunjungan yang sudah terlaksana. Jenis monitoring juga menjadwalkan kunjungan berikutnya, jadi wajib target_tanggal. " +
					"Bila hasil kunjungannya sudah dikirim, guru mendapat pemberitahuan di aplikasi (kecuali jenis internal).",
				InputSchema: aiSchema(map[string]any{
					"kunjungan_id":   aiIntProp("ID kunjungan yang sudah terlaksana.", 1, math.MaxInt64),
					"jenis":          aiEnumProp("Jenis tindak lanjut.", aiJenisTindakLanjut()...),
					"catatan":        aiProp("string", "Isi tindak lanjut (maks 1000 karakter)."),
					"target_tanggal": aiProp("string", "Target tanggal YYYY-MM-DD. Wajib untuk monitoring."),
				}, "kunjungan_id", "jenis"),
				Roles: aiRolesKoordinator,
				Write: true,
				run:   s.toolTambahTindakLanjutKunjungan,
			},
			AITool{
				Name: "ubah_status_tindak_lanjut_kunjungan", Title: "Ubah status tindak lanjut kunjungan",
				Description: "TULIS. Tandai tindak lanjut kunjungan selesai, atau buka lagi. Hanya bila tindakannya benar-benar sudah dilakukan.",
				InputSchema: aiSchema(map[string]any{
					"kunjungan_id":     aiIntProp("ID kunjungan.", 1, math.MaxInt64),
					"tindak_lanjut_id": aiIntProp("ID tindak lanjut dari kunjungan_kelas.", 1, math.MaxInt64),
					"status":           aiEnumProp("Status baru.", "selesai", "terbuka"),
				}, "kunjungan_id", "tindak_lanjut_id", "status"),
				Roles:       aiRolesKoordinator,
				Write:       true,
				Destructive: true,
				run:         s.toolUbahStatusTindakLanjutKunjungan,
			},
		)
	}
	if s.tsi != nil {
		out = append(out, AITool{
			Name:  "rekap_tsi",
			Title: "Rekap TSI guru",
			Description: "Isi halaman Penilaian TSI satu bulan: nilai kompetensi, kepuasan, kedisiplinan, kontribusi, total, predikat, dan status penilaian tiap guru, " +
				"urut dari nilai terendah, serta guru yang belum dinilai.",
			InputSchema: aiSchema(map[string]any{"bulan": aiProp("string", "Bulan YYYY-MM. Kosong = bulan berjalan.")}),
			Roles:       aiRolesKoordinator,
			run:         s.toolRekapTSI,
		})
	}
	if s.koordinator != nil {
		out = append(out, AITool{
			Name:  "riwayat_absensi_guru",
			Title: "Riwayat absensi guru",
			Description: "Isi halaman Riwayat Absensi: kehadiran guru di pembinaan dan rapat (hadir, izin, sakit, alfa) serta kunjungan kelas, sebagai ringkasan dan rekap per guru. " +
				"rincian=true menambah baris per kegiatan. Default 90 hari terakhir.",
			InputSchema: aiSchema(aiMerge(aiRangeProps(), map[string]any{
				"kegiatan": aiEnumProp("Saring kegiatan.", "pembinaan", "rapat", "kunjungan"),
				"guru_id":  aiIntProp("Saring satu guru.", 1, math.MaxInt64),
				"status":   aiEnumProp("Saring kehadiran.", "hadir", "izin", "sakit", "alfa"),
				"rincian":  aiProp("boolean", "true = sertakan baris per kegiatan (maks 200)."),
			})),
			Roles: aiRolesKoordinator,
			run:   s.toolRiwayatAbsensiGuru,
		})
	}
	return out
}

func aiJenisTindakLanjut() []string {
	out := make([]string, 0, len(tindakLanjutLabel))
	for k := range tindakLanjutLabel {
		out = append(out, k)
	}
	slices.Sort(out)
	return out
}

func (s *AIAgentService) toolMonitoringKelas(ctx context.Context, p *models.AIPrincipal, a aiArgs) (any, error) {
	dari, sampai, err := a.dateRange(31)
	if err != nil {
		return nil, err
	}
	if dari == "" {
		dari = s.today().Format("2006-01-02")
		sampai = dari
	}
	f := models.ClassMonitoringFilter{StartDate: dari, EndDate: sampai}
	if f.GuruID, err = a.int("guru_id", 0, 1, math.MaxInt64); err != nil {
		return nil, err
	}
	if f.KelasID, err = a.int("kelas_id", 0, 1, math.MaxInt64); err != nil {
		return nil, err
	}
	if f.Status, err = a.enum("status", "", "belum_mulai", "berlangsung", "selesai", "terlambat", "tidak_terlaksana", "dibatalkan", "kelas_berhenti"); err != nil {
		return nil, err
	}
	batas, err := a.int("batas", 60, 1, 300)
	if err != nil {
		return nil, err
	}
	// Like the page, List adds the missing routine schedule rows of the range
	// (idempotent), otherwise an unopened day would look empty.
	d, err := s.fitur.Monitoring.List(f)
	if err != nil {
		return nil, aiErrLayanan(err)
	}
	perlu, rinci := a.bool("perlu_tindakan"), a.bool("rincian")
	rows, cocok := []map[string]any{}, 0
	for _, x := range d.Items {
		if perlu && !x.NeedsAction {
			continue
		}
		cocok++
		if int64(len(rows)) >= batas {
			continue
		}
		row := map[string]any{
			"jadwal_id": x.ScheduleID, "kelas_id": x.KelasID, "kelas": x.NamaKelas, "tanggal": x.Tanggal, "jam_mulai": x.JamMulai,
			"status": x.Status, "guru": x.GuruUtamaNama, "kehadiran_guru": x.TeacherAttendance, "absensi_santri": x.StudentAttendance,
			"santri_aktif": x.ActiveStudentCount, "santri_diabsen": x.AttendanceCount, "materi": aiTruncate(x.Materi, 200), "perlu_tindakan": x.NeedsAction,
		}
		for k, v := range map[string]string{
			"guru_pengganti": x.GuruPenggantiNama, "alasan_badal": x.AlasanBadal, "alasan_batal": x.AlasanBatal, "jadwal_semula": x.JadwalSemula,
			"alasan_reschedule": x.AlasanReschedule, "terlaksana_tanggal": x.TerlaksanaTanggal, "catatan_pertemuan": aiTruncate(x.MeetingNote, 300),
			"mulai_sebenarnya": x.ActualStartTime, "selesai_sebenarnya": x.ActualEndTime,
		} {
			if v != "" {
				row[k] = v
			}
		}
		if x.TanpaJadwal {
			row["tanpa_jadwal"] = true
		}
		if x.IsTambahan {
			row["kelas_tambahan"] = true
		}
		if len(x.Notes) > 0 {
			notes := make([]map[string]any, 0, len(x.Notes))
			for _, n := range x.Notes {
				notes = append(notes, map[string]any{"catatan": aiTruncate(n.Note, 500), "oleh": n.AuthorName, "waktu": n.CreatedAt})
			}
			row["catatan_monitoring"] = notes
		}
		if rinci {
			absen := make([]map[string]any, 0, len(x.Attendance))
			for _, m := range x.Attendance {
				absen = append(absen, map[string]any{"santri_id": m.SantriID, "nama": m.SantriNama, "kehadiran": m.AttendanceStatus, "keterangan": m.AttendanceNote, "batas_materi": m.BatasMateri})
			}
			log := make([]map[string]any, 0, len(x.Activities))
			for _, m := range x.Activities {
				log = append(log, map[string]any{"aksi": m.Action, "rincian": aiTruncate(m.Details, 300), "oleh": m.ActorName, "waktu": m.CreatedAt})
			}
			row["absensi"], row["riwayat"] = absen, log
		}
		rows = append(rows, row)
	}
	out := map[string]any{
		"data_per": aiWIB(s.now()), "dari": dari, "sampai": sampai, "ringkasan": d.Summary,
		"jumlah": cocok, "jumlah_ditampilkan": len(rows), "pertemuan": rows,
		"catatan": "keterlaksanaan_jadwal dan ketepatan_jadwal adalah persen dari pertemuan yang sudah final (dinilai). Belum terlaksana bisa berarti guru belum menutup pertemuan di aplikasi.",
		"link":    aiLink(p, "/app/koordinator-guru/monitoring-kelas?start_date="+dari+"&end_date="+sampai),
	}
	if len(d.Dipindah) > 0 && !perlu {
		pindah := make([]map[string]any, 0, len(d.Dipindah))
		for _, m := range d.Dipindah {
			pindah = append(pindah, map[string]any{"jadwal_id": m.ScheduleID, "kelas": m.NamaKelas, "guru": m.GuruUtamaNama, "semula": m.TanggalSemula + " " + m.JamSemula,
				"menjadi": m.TanggalBaru + " " + m.JamBaru, "alasan": m.AlasanReschedule})
		}
		out["dipindah_keluar_tanggal_ini"] = pindah
	}
	return out, nil
}

func (s *AIAgentService) toolTambahCatatanMonitoring(ctx context.Context, p *models.AIPrincipal, a aiArgs) (any, error) {
	jadwal, err := a.int("jadwal_id", 0, 1, math.MaxInt64)
	if err != nil {
		return nil, err
	}
	kelas, err := a.int("kelas_id", 0, 1, math.MaxInt64)
	if err != nil {
		return nil, err
	}
	catatan, err := a.teks("catatan", "catatan", true, 1000)
	if err != nil {
		return nil, err
	}
	if err := s.fitur.Monitoring.AddNote(p.UserID, jadwal, kelas, models.MonitoringNoteRequest{Note: catatan}); err != nil {
		return nil, aiErrLayanan(err)
	}
	return map[string]any{"ok": true, "jadwal_id": jadwal, "kelas_id": kelas, "catatan": catatan, "link": aiLink(p, "/app/koordinator-guru/monitoring-kelas")}, nil
}

// --- Kunjungan -------------------------------------------------------------------

func aiKunjunganLink(p *models.AIPrincipal, id int64) string {
	return aiLink(p, fmt.Sprintf("/app/koordinator-guru/kunjungan/%d", id))
}

func aiTindakLanjutMap(t models.TindakLanjutResponse) map[string]any {
	return map[string]any{"tindak_lanjut_id": t.ID, "kunjungan_id": t.KunjunganID, "jenis": t.Jenis, "jenis_label": t.JenisLabel, "internal": t.Internal,
		"catatan": t.Catatan, "target_tanggal": t.TargetTanggal, "status": t.Status, "selesai": t.SelesaiAt, "terlambat": t.Terlambat}
}

func aiKunjunganMap(p *models.AIPrincipal, k models.KunjunganResponse) map[string]any {
	row := map[string]any{
		"kunjungan_id": k.ID, "guru_id": k.GuruID, "guru": k.GuruNama, "kelas_id": k.KelasID, "kelas": k.KelasNama, "status": k.Status,
		"target_mulai": k.TargetMulai, "target_selesai": k.TargetSelesai, "tanggal": k.Tanggal, "jam": k.Jam, "catatan": k.Catatan, "link": aiKunjunganLink(p, k.ID),
	}
	if k.Status == "terlaksana" {
		nilai := make([]map[string]any, 0, len(k.Aspek))
		for _, x := range k.Aspek {
			nilai = append(nilai, map[string]any{"aspek": x.Label, "nilai": x.Nilai, "predikat": x.Predikat})
		}
		row["nilai"], row["nilai_lengkap"], row["rata_rata"], row["predikat"] = nilai, k.NilaiLengkap, k.NilaiRataRata, k.Predikat
		row["status_kirim"], row["tanggapan_guru"] = k.StatusKirim, k.TanggapanGuru
	}
	tl := make([]map[string]any, 0, len(k.TindakLanjut))
	for _, t := range k.TindakLanjut {
		tl = append(tl, aiTindakLanjutMap(t))
	}
	row["tindak_lanjut"] = tl
	return row
}

func (s *AIAgentService) toolKunjunganKelas(ctx context.Context, p *models.AIPrincipal, a aiArgs) (any, error) {
	id, err := a.int("kunjungan_id", 0, 1, math.MaxInt64)
	if err != nil {
		return nil, err
	}
	if id > 0 {
		k, err := s.fitur.Kunjungan.Detail(id, s.today())
		if err != nil {
			return nil, aiErrLayanan(err)
		}
		return map[string]any{"data_per": aiWIB(s.now()), "kunjungan": aiKunjunganMap(p, k), "skala": "Nilai 1–4 per aspek; 0 = belum dinilai."}, nil
	}
	guruID, err := a.int("guru_id", 0, 1, math.MaxInt64)
	if err != nil {
		return nil, err
	}
	status, err := a.enum("status", "", "dijadwalkan", "terlaksana", "ditunda", "batal")
	if err != nil {
		return nil, err
	}
	batas, err := a.int("batas", 40, 1, 200)
	if err != nil {
		return nil, err
	}
	d, err := s.fitur.Kunjungan.Dashboard(s.today())
	if err != nil {
		return nil, err
	}
	perStatus := map[string]int{}
	rows, cocok := []map[string]any{}, 0
	for _, k := range d.Kunjungan {
		if guruID > 0 && k.GuruID != guruID {
			continue
		}
		perStatus[k.Status]++
		if status != "" && k.Status != status {
			continue
		}
		cocok++
		if int64(len(rows)) < batas {
			rows = append(rows, aiKunjunganMap(p, k))
		}
	}
	rekap := []models.KunjunganRekapGuru{}
	for _, r := range d.Rekap {
		if guruID == 0 || r.GuruID == guruID {
			rekap = append(rekap, r)
		}
	}
	terbuka := []map[string]any{}
	for _, t := range d.TindakLanjutTerbuka {
		if guruID > 0 && t.GuruID != guruID {
			continue
		}
		row := aiTindakLanjutMap(t)
		row["guru"], row["kelas"], row["tanggal_kunjungan"] = t.GuruNama, t.KelasNama, t.KunjunganTanggal
		terbuka = append(terbuka, row)
	}
	belum := []map[string]any{}
	for _, k := range d.BelumDitanggapi {
		if guruID == 0 || k.GuruID == guruID {
			belum = append(belum, map[string]any{"kunjungan_id": k.ID, "guru": k.GuruNama, "tanggal": k.Tanggal, "status_kirim": k.StatusKirim, "link": aiKunjunganLink(p, k.ID)})
		}
	}
	return map[string]any{
		"data_per": aiWIB(s.now()), "jumlah_per_status": perStatus, "jumlah": cocok, "jumlah_ditampilkan": len(rows), "kunjungan": rows,
		"rekap_guru": rekap, "tindak_lanjut_terbuka": terbuka, "belum_ditanggapi_guru": belum,
		"catatan": "Nilai 1–4 per aspek. rekap_guru hanya menghitung hasil yang sudah dikirim ke guru.", "link": aiLink(p, "/app/koordinator-guru/kunjungan"),
	}, nil
}

// aiTargetKunjungan checks the target range; the service stores an invalid
// date as empty, so it must be refused here.
func aiTargetKunjungan(mulai, selesai string, wajib bool) (string, string, error) {
	mulai, err := aiTanggal(mulai, "target_mulai", wajib)
	if err != nil {
		return "", "", err
	}
	selesai, err = aiTanggal(selesai, "target_selesai", false)
	if err != nil {
		return "", "", err
	}
	if selesai != "" && (mulai == "" || selesai < mulai) {
		return "", "", aiArgErr("target_selesai tidak boleh sebelum target_mulai")
	}
	return mulai, selesai, nil
}

func (s *AIAgentService) toolBuatJadwalKunjungan(ctx context.Context, p *models.AIPrincipal, a aiArgs) (any, error) {
	req := models.KunjunganRequest{Status: "dijadwalkan"}
	var err error
	if req.GuruID, err = a.int("guru_id", 0, 1, math.MaxInt64); err != nil {
		return nil, err
	}
	if req.KelasID, err = a.int("kelas_id", 0, 1, math.MaxInt64); err != nil {
		return nil, err
	}
	if req.TargetMulai, req.TargetSelesai, err = aiTargetKunjungan(a.str("target_mulai"), a.str("target_selesai"), true); err != nil {
		return nil, err
	}
	if req.Catatan, err = a.teks("catatan", "catatan", false, 1000); err != nil {
		return nil, err
	}
	id, err := s.fitur.Kunjungan.Create(req)
	if err != nil {
		return nil, aiErrLayanan(err)
	}
	k, err := s.fitur.Kunjungan.Detail(id, s.today())
	if err != nil {
		return nil, err
	}
	return map[string]any{"ok": true, "kunjungan": aiKunjunganMap(p, k)}, nil
}

func (s *AIAgentService) toolUbahJadwalKunjungan(ctx context.Context, p *models.AIPrincipal, a aiArgs) (any, error) {
	id, err := a.int("kunjungan_id", 0, 1, math.MaxInt64)
	if err != nil {
		return nil, err
	}
	cur, err := s.fitur.Kunjungan.Detail(id, s.today())
	if err != nil {
		return nil, aiErrLayanan(err)
	}
	if cur.Status == "terlaksana" || cur.StatusKirim != "draft" {
		return nil, aiArgErr("kunjungan ini sudah terlaksana atau sudah dikirim ke guru; ubah lewat dashboard")
	}
	req := models.KunjunganRequest{GuruID: cur.GuruID, Tanggal: cur.Tanggal, Jam: cur.Jam}
	kelasLama := int64(0)
	if cur.KelasID != nil {
		kelasLama = *cur.KelasID
	}
	if req.KelasID, err = a.int("kelas_id", kelasLama, 1, math.MaxInt64); err != nil {
		return nil, err
	}
	if req.TargetMulai, req.TargetSelesai, err = aiTargetKunjungan(a.strOr("target_mulai", cur.TargetMulai), a.strOr("target_selesai", cur.TargetSelesai), false); err != nil {
		return nil, err
	}
	if req.Status, err = a.enum("status", cur.Status, aiKunjunganStatusAI...); err != nil {
		return nil, err
	}
	req.Catatan = cur.Catatan
	if a.ada("catatan") {
		if req.Catatan, err = a.teks("catatan", "catatan", false, 1000); err != nil {
			return nil, err
		}
	}
	if err := s.fitur.Kunjungan.Update(id, req); err != nil {
		return nil, aiErrLayanan(err)
	}
	baru, err := s.fitur.Kunjungan.Detail(id, s.today())
	if err != nil {
		return nil, err
	}
	return map[string]any{
		"ok": true, "kunjungan": aiKunjunganMap(p, baru),
		"sebelum": map[string]any{"kelas": cur.KelasNama, "target_mulai": cur.TargetMulai, "target_selesai": cur.TargetSelesai, "status": cur.Status, "catatan": cur.Catatan},
	}, nil
}

func (s *AIAgentService) toolTambahTindakLanjutKunjungan(ctx context.Context, p *models.AIPrincipal, a aiArgs) (any, error) {
	id, err := a.int("kunjungan_id", 0, 1, math.MaxInt64)
	if err != nil {
		return nil, err
	}
	jenis, err := a.enum("jenis", "", aiJenisTindakLanjut()...)
	if err != nil {
		return nil, err
	}
	req := models.TindakLanjutRequest{Jenis: jenis, Catatan: a.str("catatan")}
	if req.TargetTanggal, err = aiTanggal(a.str("target_tanggal"), "target_tanggal", jenis == TindakLanjutMonitoring); err != nil {
		return nil, err
	}
	if err := s.fitur.Kunjungan.TambahTindakLanjut(id, req, p.UserID); err != nil {
		return nil, aiErrLayanan(err)
	}
	k, err := s.fitur.Kunjungan.Detail(id, s.today())
	if err != nil {
		return nil, err
	}
	return map[string]any{"ok": true, "kunjungan": aiKunjunganMap(p, k)}, nil
}

func (s *AIAgentService) toolUbahStatusTindakLanjutKunjungan(ctx context.Context, p *models.AIPrincipal, a aiArgs) (any, error) {
	id, err := a.int("kunjungan_id", 0, 1, math.MaxInt64)
	if err != nil {
		return nil, err
	}
	tl, err := a.int("tindak_lanjut_id", 0, 1, math.MaxInt64)
	if err != nil {
		return nil, err
	}
	status, err := a.enum("status", "", "selesai", "terbuka")
	if err != nil {
		return nil, err
	}
	if err := s.fitur.Kunjungan.SetStatusTindakLanjut(id, tl, status); err != nil {
		return nil, aiErrLayanan(err)
	}
	return map[string]any{"ok": true, "kunjungan_id": id, "tindak_lanjut_id": tl, "status": status, "link": aiKunjunganLink(p, id)}, nil
}

// --- TSI & absensi guru ------------------------------------------------------------

func (s *AIAgentService) toolRekapTSI(ctx context.Context, p *models.AIPrincipal, a aiArgs) (any, error) {
	bulan, err := a.month("bulan", s.today())
	if err != nil {
		return nil, err
	}
	list, err := s.tsi.GetRekap(bulan)
	if err != nil {
		return nil, err
	}
	slices.SortStableFunc(list, func(x, y models.TsiRekapRow) int {
		switch {
		case x.Total < y.Total:
			return -1
		case x.Total > y.Total:
			return 1
		}
		return 0
	})
	dinilai, perPredikat, ada := []map[string]any{}, map[string]int{}, map[int64]bool{}
	for _, x := range list {
		ada[x.GuruID] = true
		perPredikat[x.Predikat]++
		dinilai = append(dinilai, map[string]any{"guru_id": x.GuruID, "guru": x.GuruNama, "status_penilaian": x.Status, "kompetensi": x.Kompetensi, "kepuasan": x.Kepuasan,
			"kedisiplinan": x.Kedisiplinan, "kontribusi": x.Kontribusi, "total": x.Total, "predikat": x.Predikat, "link": aiGuruLink(p, x.GuruID)})
	}
	belum := []map[string]any{}
	if s.koordinator != nil {
		guru, err := s.koordinator.ListGuruSimple()
		if err != nil {
			return nil, err
		}
		for _, g := range guru {
			if !ada[g.ID] {
				belum = append(belum, map[string]any{"guru_id": g.ID, "guru": g.Nama, "link": aiGuruLink(p, g.ID)})
			}
		}
	}
	return map[string]any{
		"data_per": aiWIB(s.now()), "bulan": bulan, "jumlah_dinilai": len(dinilai), "jumlah_belum_dinilai": len(belum), "jumlah_per_predikat": perPredikat,
		"dinilai": dinilai, "belum_dinilai": belum, "link": aiLink(p, "/app/koordinator-guru/tsi?bulan="+bulan),
	}, nil
}

func aiRekapHadir(r RekapKehadiranGuru) map[string]any {
	out := map[string]any{"hadir": r.Hadir, "izin": r.Izin, "sakit": r.Sakit, "alfa": r.Alfa, "total": r.Total}
	if r.Persen >= 0 {
		out["persen_hadir"] = aiRound(r.Persen)
	}
	return out
}

func (s *AIAgentService) toolRiwayatAbsensiGuru(ctx context.Context, p *models.AIPrincipal, a aiArgs) (any, error) {
	dari, sampai, err := a.dateRange(366)
	if err != nil {
		return nil, err
	}
	today := s.today()
	if dari == "" {
		dari, sampai = today.AddDate(0, 0, -89).Format("2006-01-02"), today.Format("2006-01-02")
	}
	f := FilterRiwayatAbsensi{Mulai: dari, Sampai: sampai}
	if f.Kegiatan, err = a.enum("kegiatan", "", "pembinaan", "rapat", "kunjungan"); err != nil {
		return nil, err
	}
	if f.GuruID, err = a.int("guru_id", 0, 1, math.MaxInt64); err != nil {
		return nil, err
	}
	if f.Status, err = a.enum("status", "", "hadir", "izin", "sakit", "alfa"); err != nil {
		return nil, err
	}
	d, err := s.koordinator.LaporanRiwayatAbsensi(f, today)
	if err != nil {
		return nil, aiErrLayanan(err)
	}
	perGuru := make([]map[string]any, 0, len(d.PerGuru))
	for _, g := range d.PerGuru {
		row := aiRekapHadir(g.Rekap)
		row["guru_id"], row["guru"], row["kunjungan"], row["kunjungan_terlaksana"], row["link"] = g.GuruID, g.Nama, g.Kunjungan, g.KunjunganTerlaksana, aiGuruLink(p, g.GuruID)
		perGuru = append(perGuru, row)
	}
	out := map[string]any{
		"data_per": aiWIB(s.now()), "dari": dari, "sampai": sampai, "ringkasan": aiRekapHadir(d.Ringkasan), "jumlah_sesi": d.Sesi, "sesi_pembinaan": d.SesiPembinaan,
		"kunjungan": d.Kunjungan, "kunjungan_terlaksana": d.KunjunganTerlaksana, "per_guru": perGuru,
		"catatan": "Kehadiran hanya menghitung pembinaan dan rapat yang absennya sudah diisi. Guru tanpa catatan belum tentu tidak hadir.",
		"link":    aiLink(p, "/app/koordinator-guru/riwayat-absensi"),
	}
	if a.bool("rincian") {
		const maks = 200
		rows := []map[string]any{}
		for _, x := range d.Detail[:min(len(d.Detail), maks)] {
			rows = append(rows, map[string]any{"guru": x.GuruNama, "kegiatan": x.Kegiatan, "judul": x.Judul, "tanggal": x.Tanggal, "status": StatusRiwayat(x), "jam_masuk": x.JamMasuk,
				"keterangan": x.Keterangan, "alasan": x.Alasan})
		}
		out["rincian"], out["jumlah_rincian"] = rows, len(d.Detail)
	}
	return out, nil
}
