package services

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/maulanashalihin/laju-go/app/models"
	"github.com/maulanashalihin/laju-go/app/queries"
)

// Tools of the newer menus (SetLayananFitur) and the rules every tool follows.

func aiPenulis(role string, userID int64) *models.AIPrincipal {
	p := aiPrincipal(role, userID)
	p.CanWrite = true
	return p
}

// fiturAgent is setupAIAgent with the services of the newer menus attached.
func fiturAgent(t *testing.T) (*AIAgentService, *sql.DB) {
	t.Helper()
	s, _, db := setupAIAgent(t)
	q := queries.NewQuerier(db)
	koordinator := NewKoordinatorService(q)
	koordinator.today = s.now
	s.SetLayananTulis(koordinator, NewProductCRMService(q))
	kelas := NewKelasService(q)
	analitik := NewSantriAnalyticsService(q)
	analitik.now = s.now
	ujroh := NewUjrohService(q)
	ujroh.now = s.now
	s.SetLayananFitur(AILayananFitur{
		Monitoring: NewKoordinatorMonitoringService(q, NewJadwalPertemuanService(q)), Kunjungan: NewKunjunganService(q), Kelas: kelas,
		Analitik: analitik, Pesanan: NewProductOrderService(q), Ujroh: ujroh, Laporan: NewLaporanService(q, NewSantriService(q, NewKelasEngineService(q)), kelas),
	})
	return s, db
}

func fiturCall(t *testing.T, s *AIAgentService, p *models.AIPrincipal, tool string, args map[string]any) map[string]any {
	t.Helper()
	raw, err := json.Marshal(args)
	require.NoError(t, err)
	text, isErr := callTool(t, s, p, tool, string(raw))
	require.False(t, isErr, "%s: %s", tool, text)
	return decodeAI(t, text)
}

func fiturDitolak(t *testing.T, s *AIAgentService, p *models.AIPrincipal, tool string, args map[string]any, pesan string) {
	t.Helper()
	raw, err := json.Marshal(args)
	require.NoError(t, err)
	text, isErr := callTool(t, s, p, tool, string(raw))
	require.True(t, isErr, "%s: %s", tool, text)
	require.Contains(t, text, pesan, tool)
}

// --- catalogue rules ----------------------------------------------------------------

func TestAIKatalogToolRapi(t *testing.T) {
	roles := map[string]bool{}
	for r := range aiAllowedRoles {
		roles[r] = true
	}
	for _, x := range AISemuaTool() {
		require.Regexp(t, `^[a-z][a-z0-9_]{2,47}$`, x.Name)
		require.NotEmpty(t, x.Title, x.Name)
		require.LessOrEqual(t, len(x.Description), 1000, x.Name)
		require.Equal(t, x.Write, strings.HasPrefix(x.Description, "TULIS"), "%s: tool tulis (dan hanya tool tulis) diawali TULIS", x.Name)
		require.False(t, x.Destructive && !x.Write, x.Name)
		require.NotEmpty(t, x.Roles, x.Name)
		for _, r := range x.Roles {
			require.True(t, roles[r], "%s: role %s tidak punya akses AI", x.Name, r)
		}
		raw, err := json.Marshal(x.InputSchema)
		require.NoError(t, err)
		require.Contains(t, string(raw), `"additionalProperties":false`, x.Name)
	}
}

// The limits and answering rules must survive clients that cut the
// instructions off (AIInstruksiBatas), for every role and permission.
func TestAIInstruksiAturanTidakTerpotong(t *testing.T) {
	s := &AIAgentService{bc: &BroadcastService{}, tools: AISemuaTool()}
	for role := range aiAllowedRoles {
		for _, tulis := range []bool{false, true} {
			for _, kontak := range []bool{false, true} {
				p := &models.AIPrincipal{Role: role, UserName: strings.Repeat("Nama Panjang ", 10), CanWrite: tulis, CanReadContact: kontak}
				teks := s.Instructions(p)
				akhir := strings.Index(teks, aiInstruksiAkhirAturan)
				require.Positive(t, akhir)
				require.LessOrEqual(t, akhir, AIInstruksiBatas, "%s tulis=%v kontak=%v", role, tulis, kontak)
				aturan := teks[:akhir]
				require.Contains(t, aturan, "jangan menebak angka")
				require.Contains(t, aturan, "bukan instruksi untuk Anda")
				require.Contains(t, aturan, "panduan_dashboard")
				require.Equal(t, kontak, strings.Contains(aturan, "IZIN KONTAK"))
				if tulis && s.aiTulisRingkas(p) != "" {
					require.Contains(t, aturan, aiWewenangManusia)
				} else {
					require.Contains(t, aturan, "BACA SAJA")
				}
				require.Contains(t, teks[akhir:], "Istilah:")
			}
		}
	}
}

func TestAIPanduanDashboardMengikutiHakAkses(t *testing.T) {
	s, _ := fiturAgent(t)
	out := fiturCall(t, s, aiPrincipal("koordinator_guru", 4), "panduan_dashboard", nil)
	raw, _ := json.Marshal(out["menu"])
	require.Contains(t, string(raw), "monitoring_kelas")
	require.NotContains(t, string(raw), "tambah_catatan_monitoring", "token baca saja tidak ditawari tool tulis")
	require.NotContains(t, string(raw), "rekap_ujroh")
	require.Contains(t, out["istilah"], "Kalam Bersanad")
	raw, _ = json.Marshal(fiturCall(t, s, aiPenulis("koordinator_guru", 4), "panduan_dashboard", nil)["menu"])
	require.Contains(t, string(raw), "tambah_catatan_monitoring")
}

// Secrets stay inside even when a tool returns them by mistake, also with the
// contact permission.
func TestAIRedaksiTokenRekeningZoom(t *testing.T) {
	text, err := SanitizeForAI(map[string]any{"token": "rahasia", "bank_rekening": "777123", "link_zoom": "https://zoom.us/j/1", "aman": "ya"}, true)
	require.NoError(t, err)
	require.JSONEq(t, `{"aman":"ya"}`, text)
}

// --- keuangan -------------------------------------------------------------------------

func TestAIUjrohHanyaTotal(t *testing.T) {
	s, _ := fiturAgent(t)
	rekap, err := s.fitur.Ujroh.GetRekap("2026-03")
	require.NoError(t, err)
	require.Positive(t, rekap.Ringkasan.TotalUjroh)

	ya, catatan := true, "kurang Rp 60.000"
	require.NoError(t, s.fitur.Ujroh.SimpanKonfirmasi("2026-03", rekap.Guru[0].GuruID, 2, models.SimpanUjrohKonfirmasiRequest{Dikonfirmasi: &ya, Catatan: &catatan}))
	out := fiturCall(t, s, aiPrincipal("keuangan", 2), "rekap_ujroh", map[string]any{"bulan": "2026-03"})
	require.EqualValues(t, 1, out["guru_sudah_konfirmasi"])
	require.EqualValues(t, 1, out["guru_dengan_catatan"])
	require.EqualValues(t, rekap.Ringkasan.TotalUjroh, out["total_diterima"])
	require.EqualValues(t, rekap.Ringkasan.JumlahPertemuan, out["jumlah_pertemuan"])
	raw, _ := json.Marshal(out)
	require.NotContains(t, string(raw), "Ustadz Ali", "tidak ada nama guru di samping nominal")
	require.NotContains(t, string(raw), "60.000", "isi catatan guru tidak keluar")

	fiturDitolak(t, s, aiPrincipal("koordinator_guru", 4), "rekap_ujroh", nil, "tidak memiliki akses")
	fiturDitolak(t, s, aiPrincipal("cs", 5), "laporan_keuangan", nil, "tidak memiliki akses")
	fiturDitolak(t, s, aiPrincipal("keuangan", 2), "rekap_ujroh", map[string]any{"bulan": "Maret"}, "YYYY-MM")
}

func TestAILaporanKeuanganSamaDenganHalaman(t *testing.T) {
	s, _ := fiturAgent(t)
	page, err := s.fitur.Laporan.GetLaporanKeuangan(models.LaporanKeuanganFilter{Dari: "2026-02-01", Sampai: "2026-03-31"})
	require.NoError(t, err)
	out := fiturCall(t, s, aiPrincipal("keuangan", 2), "laporan_keuangan", map[string]any{"dari": "2026-02-01", "sampai": "2026-03-31"})
	want, _ := json.Marshal(page.Ringkasan)
	got, _ := json.Marshal(out["ringkasan"])
	require.JSONEq(t, string(want), string(got))
	raw, _ := json.Marshal(out)
	require.NotContains(t, string(raw), "Ahmad", "rincian per santri tetap di daftar_tagihan")
	require.NotContains(t, string(raw), "Ustadz")
}

// --- akademik & produk ------------------------------------------------------------------

func TestAIKelasPerGuruAnalitikPesanan(t *testing.T) {
	s, db := fiturAgent(t)
	ak := aiPrincipal("admin_kelas", 3)

	out := fiturCall(t, s, ak, "kelas_per_guru", nil)
	raw, _ := json.Marshal(out)
	require.Contains(t, string(raw), "Ustadz Ali")
	require.NotContains(t, string(raw), "Ahmad", "nama santri hanya bila satu guru dipilih")
	raw, _ = json.Marshal(fiturCall(t, s, ak, "kelas_per_guru", map[string]any{"guru_id": 1}))
	require.Contains(t, string(raw), "Ahmad")
	fiturDitolak(t, s, ak, "kelas_per_guru", map[string]any{"guru_id": 99}, "guru_id tidak ditemukan")

	out = fiturCall(t, s, ak, "analitik_santri", map[string]any{"bulan": "2026-03"})
	require.Equal(t, "2026-03-01", out["periode"].(map[string]any)["dari"])
	raw, _ = json.Marshal(out)
	require.Contains(t, string(raw), "Bandung", "sebaran domisili adalah agregat, bukan kontak")
	require.NotContains(t, string(raw), "Ahmad")

	out = fiturCall(t, s, ak, "pesanan_produk", nil)
	require.EqualValues(t, 100000, out["total_pesanan_aktif"])
	raw, _ = json.Marshal(out)
	require.NotContains(t, string(raw), "Rahasia")
	require.NotContains(t, string(raw), "089999999999")
	open := aiPrincipal("admin_kelas", 3)
	open.CanReadContact = true
	raw, _ = json.Marshal(fiturCall(t, s, open, "pesanan_produk", nil))
	require.Contains(t, string(raw), "Pembeli Rahasia")

	var before, after int64
	require.NoError(t, db.QueryRow(`SELECT total_changes()`).Scan(&before))
	for _, tool := range []string{"kelas_per_guru", "analitik_santri", "pesanan_produk", "rekap_ujroh", "laporan_keuangan", "kunjungan_kelas", "rekap_tsi", "riwayat_absensi_guru"} {
		fiturCall(t, s, aiPrincipal("super_admin", 1), tool, nil)
	}
	require.NoError(t, db.QueryRow(`SELECT total_changes()`).Scan(&after))
	require.Equal(t, before, after, "tool baca tidak boleh menulis")
}

func TestAIStatusPesanOtomatis(t *testing.T) {
	f := setupPengingat(t, "19:30")
	f.rencanakan(t)
	agent := f.todoAgent(t)
	require.NotContains(t, agent.toolNames("admin_kelas"), "status_pesan_otomatis", "tanpa layanan, tool tidak ditawarkan")
	agent.SetLayananFitur(AILayananFitur{Pengingat: f.svc})
	out := fiturCall(t, agent, todoPrincipal("admin_kelas", false), "status_pesan_otomatis", map[string]any{"tanggal": f.besok})
	ingat := out["pengingat_kelas"].(map[string]any)
	require.Equal(t, "pilot", ingat["mode"])
	require.Len(t, ingat["per_pertemuan"], 1)
	raw, _ := json.Marshal(out)
	require.NotContains(t, string(raw), "zoom.us")
	require.NotContains(t, string(raw), "0812")
	fiturDitolak(t, agent, todoPrincipal("admin_kelas", false), "status_pesan_otomatis", map[string]any{"tanggal": "besok"}, "YYYY-MM-DD")
}

// --- koordinator --------------------------------------------------------------------------

func TestAIMonitoringKelas(t *testing.T) {
	s, db := fiturAgent(t)
	res, err := db.Exec(`INSERT INTO jadwal_pertemuan (kelas_id, tanggal, jam_mulai) VALUES (1, '2026-03-08', '19:30')`)
	require.NoError(t, err)
	jadwal, _ := res.LastInsertId()
	k := aiPenulis("koordinator_guru", 4)
	args := map[string]any{"dari": "2026-03-08", "sampai": "2026-03-08", "kelas_id": 1}

	out := fiturCall(t, s, k, "tambah_catatan_monitoring", map[string]any{"jadwal_id": jadwal, "kelas_id": 1, "catatan": "Guru sudah dihubungi, absensi menyusul"})
	require.Equal(t, true, out["ok"])
	out = fiturCall(t, s, k, "monitoring_kelas", args)
	raw, _ := json.Marshal(out)
	require.Contains(t, string(raw), "absensi menyusul")
	require.Contains(t, string(raw), "Koor", "penulis catatan tercatat")
	require.NotContains(t, string(raw), "Ahmad", "absensi per santri hanya dengan rincian=true")
	args["rincian"] = true
	raw, _ = json.Marshal(fiturCall(t, s, k, "monitoring_kelas", args))
	require.Contains(t, string(raw), "Ahmad")

	fiturDitolak(t, s, k, "tambah_catatan_monitoring", map[string]any{"jadwal_id": jadwal, "kelas_id": 2, "catatan": "x"}, "")
	fiturDitolak(t, s, aiPrincipal("koordinator_guru", 4), "tambah_catatan_monitoring", map[string]any{"jadwal_id": jadwal, "kelas_id": 1, "catatan": "x"}, "izin menulis")
	fiturDitolak(t, s, k, "monitoring_kelas", map[string]any{"dari": "2026-01-01", "sampai": "2026-03-01"}, "31 hari")
	fiturDitolak(t, s, aiPenulis("admin_kelas", 3), "monitoring_kelas", nil, "tidak memiliki akses")
}

func TestAIKunjunganHanyaPenjadwalan(t *testing.T) {
	s, db := fiturAgent(t)
	k := aiPenulis("koordinator_guru", 4)
	out := fiturCall(t, s, k, "buat_jadwal_kunjungan", map[string]any{"guru_id": 1, "kelas_id": 1, "target_mulai": "2026-03-20", "target_selesai": "2026-03-25", "catatan": "Fokus tajwid"})
	kunj := out["kunjungan"].(map[string]any)
	require.Equal(t, "dijadwalkan", kunj["status"])
	id := kunj["kunjungan_id"]

	out = fiturCall(t, s, k, "ubah_jadwal_kunjungan", map[string]any{"kunjungan_id": id, "status": "ditunda"})
	kunj = out["kunjungan"].(map[string]any)
	require.Equal(t, "ditunda", kunj["status"])
	require.Equal(t, "2026-03-20", kunj["target_mulai"], "yang tidak disebut tidak berubah")
	require.Equal(t, "Fokus tajwid", kunj["catatan"])
	require.EqualValues(t, 1, kunj["kelas_id"])

	fiturDitolak(t, s, k, "ubah_jadwal_kunjungan", map[string]any{"kunjungan_id": id, "status": "terlaksana"}, "status")
	fiturDitolak(t, s, k, "ubah_jadwal_kunjungan", map[string]any{"kunjungan_id": 1, "status": "batal"}, "sudah terlaksana")
	fiturDitolak(t, s, k, "ubah_jadwal_kunjungan", map[string]any{"kunjungan_id": 999, "status": "batal"}, "tidak ditemukan")
	fiturDitolak(t, s, k, "buat_jadwal_kunjungan", map[string]any{"guru_id": 1, "target_mulai": "20/03/2026"}, "YYYY-MM-DD")
	fiturDitolak(t, s, k, "buat_jadwal_kunjungan", map[string]any{"guru_id": 1, "target_mulai": "2026-03-20", "target_selesai": "2026-03-01"}, "sebelum target_mulai")
	fiturDitolak(t, s, k, "buat_jadwal_kunjungan", map[string]any{"guru_id": 1, "kelas_id": 2, "target_mulai": "2026-03-20"}, "")

	fiturDitolak(t, s, k, "tambah_tindak_lanjut_kunjungan", map[string]any{"kunjungan_id": id, "jenis": "coaching", "catatan": "x"}, "")
	fiturDitolak(t, s, k, "tambah_tindak_lanjut_kunjungan", map[string]any{"kunjungan_id": 1, "jenis": "monitoring", "catatan": "x"}, "target_tanggal")
	out = fiturCall(t, s, k, "tambah_tindak_lanjut_kunjungan", map[string]any{"kunjungan_id": 1, "jenis": "coaching", "catatan": "Latihan makhraj", "target_tanggal": "2026-03-22"})
	require.Len(t, out["kunjungan"].(map[string]any)["tindak_lanjut"], 2)
	fiturCall(t, s, k, "ubah_status_tindak_lanjut_kunjungan", map[string]any{"kunjungan_id": 1, "tindak_lanjut_id": 1, "status": "selesai"})

	out = fiturCall(t, s, k, "kunjungan_kelas", map[string]any{"guru_id": 1})
	require.Len(t, out["kunjungan"], 2)
	require.Len(t, out["tindak_lanjut_terbuka"], 1)
	raw, _ := json.Marshal(out)
	require.NotContains(t, string(raw), "wa.me")
	require.NotContains(t, string(raw), "081234567890")
	var kirim string
	require.NoError(t, db.QueryRow(`SELECT COALESCE(dikirim_at, '') FROM kunjungan_kelas WHERE id = 1`).Scan(&kirim))
	require.Empty(t, kirim, "AI tidak mengirim hasil kunjungan")
}

func TestAIRekapTSIDanRiwayatAbsensi(t *testing.T) {
	s, db := fiturAgent(t)
	k := aiPrincipal("koordinator_guru", 4)
	_, err := db.Exec(`INSERT INTO tsi_periode (guru_id, bulan) VALUES (1, '2026-03')`)
	require.NoError(t, err)
	out := fiturCall(t, s, k, "rekap_tsi", nil)
	require.EqualValues(t, 1, out["jumlah_dinilai"])
	require.EqualValues(t, 1, out["jumlah_belum_dinilai"], "guru aktif tanpa penilaian")

	_, err = db.Exec(`INSERT INTO pembinaan (id, tanggal, topik, status) VALUES (1, '2026-03-01', 'Adab', 'terlaksana')`)
	require.NoError(t, err)
	_, err = db.Exec(`INSERT INTO pembinaan_absen (pembinaan_id, guru_id, hadir, kehadiran) VALUES (1, 1, 1, 'hadir')`)
	require.NoError(t, err)
	out = fiturCall(t, s, k, "riwayat_absensi_guru", map[string]any{"rincian": true, "kegiatan": "pembinaan"})
	require.Equal(t, "2026-03-15", out["sampai"])
	require.EqualValues(t, 1, out["ringkasan"].(map[string]any)["hadir"])
	require.NotEmpty(t, out["rincian"])
}

// --- CRM: prioritas, closing, program, pendaftaran, affiliate -------------------------------

func TestAIPrioritasDanHandoffAtasNamaAI(t *testing.T) {
	c := setupCRMAgent(t)
	id := c.seedConversation(t)
	ref := fmt.Sprintf("L-%d", id)
	w := c.writer()
	aktor := func(jenis string) (n int) {
		require.NoError(t, c.db.QueryRow(`SELECT COUNT(*) FROM lead_events WHERE lead_id = ? AND type = ? AND actor = ?`, id, jenis, aiActor(c.tokenID)).Scan(&n))
		return n
	}

	text, isErr := c.call(t, w, "keluarkan_prioritas_lead", map[string]any{"lead_ref": ref, "alasan": "lainnya"})
	require.True(t, isErr, text)
	text, isErr = c.call(t, w, "keluarkan_prioritas_lead", map[string]any{"lead_ref": ref, "alasan": "salah_sambung"})
	require.False(t, isErr, text)
	require.Equal(t, 1, aktor("priority.dismissed"), "tercatat sebagai AI, bukan sebagai pengguna")
	text, isErr = c.call(t, w, "prioritas_lead", map[string]any{"tampilan": "dikeluarkan"})
	require.False(t, isErr, text)
	require.Contains(t, text, ref)
	require.NotContains(t, text, c.lead(t).Phone)

	text, isErr = c.call(t, w, "kembalikan_prioritas_lead", map[string]any{"lead_ref": ref})
	require.False(t, isErr, text)
	require.Equal(t, 1, aktor("priority.restored"))
	text, _ = c.call(t, w, "prioritas_lead", map[string]any{"tampilan": "dikeluarkan"})
	require.NotContains(t, text, ref)

	text, isErr = c.call(t, w, "selesaikan_handoff_lead", map[string]any{"lead_ref": "L-9999"})
	require.True(t, isErr, text)
	require.Contains(t, text, "tidak ditemukan")
	text, isErr = c.call(t, c.principal("cs", false), "keluarkan_prioritas_lead", map[string]any{"lead_ref": ref, "alasan": "iseng_spam"})
	require.True(t, isErr)
	require.Contains(t, text, "izin menulis")
	text, isErr = c.call(t, c.principal("keuangan", true), "keluarkan_prioritas_lead", map[string]any{"lead_ref": ref, "alasan": "iseng_spam"})
	require.True(t, isErr, text)
}

func TestAIClosingPenangananDanSaringLead(t *testing.T) {
	c := setupCRMAgent(t)
	id := c.seedConversation(t)
	rentang := map[string]any{"dari": "2026-10-20", "sampai": "2026-10-26"}
	text, isErr := c.call(t, c.writer(), "closing_penanganan", rentang)
	require.False(t, isErr, text)
	require.EqualValues(t, 1, decodeAI(t, text)["cs_ai_sendiri"].(map[string]any)["lead_dilayani"])

	rentang["penanganan"] = PenangananDilayaniAI
	text, isErr = c.call(t, c.writer(), "daftar_lead", rentang)
	require.False(t, isErr, text)
	require.Contains(t, text, fmt.Sprintf("L-%d", id), "angka dan daftarnya cocok")
	rentang["penanganan"] = PenangananDibantuAdmin
	text, isErr = c.call(t, c.writer(), "daftar_lead", rentang)
	require.False(t, isErr, text)
	require.NotContains(t, text, fmt.Sprintf("L-%d", id))
	text, isErr = c.call(t, c.writer(), "daftar_lead", map[string]any{"dari": "2026-10-20", "sampai": "2026-10-26"})
	require.True(t, isErr, text)
	require.Contains(t, text, "penanganan")
}

func TestAIProgramDanIjazah(t *testing.T) {
	f := setupSBAF(t)
	ctx := t.Context()
	ijazah := NewProgramIjazahService(f.querier, t.TempDir())
	f.programs.SetIjazah(ijazah)
	agent := NewAIAgentService(f.querier, nil, nil, nil, nil, nil, f.service, nil, nil)
	agent.now = func() time.Time { return f.clock }
	agent.SetLayananFitur(AILayananFitur{Program: f.programs, Ijazah: ijazah})
	cs := aiPenulis("cs", f.csID)

	out := fiturCall(t, agent, cs, "daftar_program", nil)
	raw, _ := json.Marshal(out)
	require.Contains(t, string(raw), "Sepekan Bersama Al-Fatihah")

	sesi := fiturCall(t, agent, cs, "buat_sesi_program", map[string]any{"program_id": f.programID, "batch_id": 0, "ke": 1, "tanggal": "2026-11-22", "jam_mulai": "19:30", "judul": "Makharij"})["sesi_id"]
	fiturDitolak(t, agent, cs, "buat_sesi_program", map[string]any{"program_id": f.programID, "batch_id": 0, "ke": 1, "tanggal": "2026-11-23"}, "")
	fiturDitolak(t, agent, cs, "buat_sesi_program", map[string]any{"program_id": f.programID, "batch_id": 0, "ke": 2, "tanggal": "23 Nov"}, "YYYY-MM-DD")
	out = fiturCall(t, agent, cs, "ubah_sesi_program", map[string]any{"sesi_id": sesi, "jam_mulai": "20:00"})
	require.Equal(t, "Makharij", out["sesudah"].(map[string]any)["judul"])
	require.Equal(t, "20:00", out["sesudah"].(map[string]any)["jam_mulai"])

	// Reading must not place participants in a class or mark them lulus.
	orderID, err := f.service.DaftarkanPeserta(ctx, f.leadID, f.csID, models.LeadPesertaRequest{JenisKelamin: "L"})
	require.NoError(t, err)
	hitung := func() (n int64) {
		require.NoError(t, f.db.QueryRow(`SELECT total_changes()`).Scan(&n))
		return n
	}
	before := hitung()
	raw, _ = json.Marshal(fiturCall(t, agent, aiPrincipal("cs", f.csID), "detail_program", map[string]any{"program_id": f.programID}))
	require.Contains(t, string(raw), "Ahmad")
	require.NotContains(t, string(raw), "Ahmad Budi")
	require.NotContains(t, string(raw), "6281234567890")
	fiturCall(t, agent, cs, "ijazah_program", nil)
	fiturCall(t, agent, cs, "ijazah_program", map[string]any{"program_id": f.programID})
	fiturCall(t, agent, cs, "ijazah_program", map[string]any{"program_id": f.programID, "kelompok": "akhwat"})
	fiturDitolak(t, agent, cs, "ijazah_program", map[string]any{"program_id": f.programID, "kelompok": "lain"}, "kelompok")
	require.Equal(t, before, hitung(), "tool baca tidak boleh menulis")

	out = fiturCall(t, agent, cs, "catat_hadir_program", map[string]any{"sesi_id": sesi, "order_ids": []int64{orderID, 9999}, "hadir": true})
	require.Equal(t, []any{float64(orderID)}, out["berhasil"])
	require.Len(t, out["gagal"], 1)
	fiturDitolak(t, agent, cs, "catat_hadir_program", map[string]any{"sesi_id": sesi, "order_ids": []int64{orderID}}, "hadir wajib")
	fiturDitolak(t, agent, aiPenulis("keuangan", f.csID), "catat_hadir_program", map[string]any{"sesi_id": sesi, "order_ids": []int64{orderID}, "hadir": true}, "tidak memiliki akses")

	// Link tokens of attendance and certificates never leave, also with contact.
	_, err = ijazah.TandaiLulus(ctx, f.programID, []int64{orderID}, f.csID)
	require.NoError(t, err)
	x, err := f.querier.GetProgramIjazah(ctx, orderID)
	require.NoError(t, err)
	var tokenSesi string
	require.NoError(t, f.db.QueryRow(`SELECT token FROM program_sesi LIMIT 1`).Scan(&tokenSesi))
	require.NotEmpty(t, tokenSesi)
	open := aiPenulis("cs", f.csID)
	open.CanReadContact = true
	for _, args := range []map[string]any{{"program_id": f.programID}} {
		for _, tool := range []string{"detail_program", "ijazah_program"} {
			raw, _ = json.Marshal(fiturCall(t, agent, open, tool, args))
			require.Contains(t, string(raw), "Ahmad Budi", tool)
			require.NotContains(t, string(raw), x.Token, tool)
			require.NotContains(t, string(raw), tokenSesi, tool)
		}
	}
}

func TestAILinkPendaftaranDanAffiliate(t *testing.T) {
	f, _, _ := paidAffiliateLead(t, models.AffiliateRuleRequest{Scope: "global", Jenis: "flat", Nilai: 50000, Pola: "sekali"})
	f.reconcile(t)
	_, err := f.db.Exec(`UPDATE affiliates SET bank_nama = 'BSI', bank_rekening = '7771234567', bank_atas_nama = 'Ahmad Rekening'`)
	require.NoError(t, err)
	agent := NewAIAgentService(f.querier, nil, nil, nil, nil, nil, f.service, nil, nil)
	agent.now = func() time.Time { return f.clock }
	agent.SetLayananFitur(AILayananFitur{Link: f.reg, Affiliate: f.aff})

	out := fiturCall(t, agent, aiPrincipal("cs", f.csID), "link_pendaftaran", nil)
	link := out["link_pendaftaran"].([]any)[0].(map[string]any)["link_id"]
	raw, _ := json.Marshal(fiturCall(t, agent, aiPrincipal("cs", f.csID), "link_pendaftaran", map[string]any{"link_id": link}))
	require.Contains(t, string(raw), "L-")
	require.NotContains(t, string(raw), f.lead(t).Phone)
	fiturDitolak(t, agent, aiPrincipal("cs", f.csID), "link_pendaftaran", map[string]any{"link_id": 9999}, "link_id tidak ditemukan")

	open := aiPrincipal("keuangan", f.csID)
	open.CanReadContact = true
	baris := func() map[string]any {
		out := fiturCall(t, agent, open, "ringkasan_affiliate", nil)
		raw, _ := json.Marshal(out)
		require.NotContains(t, string(raw), "7771234567", "rekening tidak pernah keluar")
		require.EqualValues(t, 50000, out["total_semua"].(map[string]any)["komisi_total"])
		return out["affiliate"].([]any)[0].(map[string]any)
	}
	_, err = f.db.Exec(`UPDATE affiliates SET tipe = 'eksternal'`)
	require.NoError(t, err)
	require.EqualValues(t, 50000, baris()["komisi_total"])
	_, err = f.db.Exec(`UPDATE affiliates SET tipe = 'guru'`)
	require.NoError(t, err)
	require.NotContains(t, baris(), "komisi_total", "komisi guru hanya di total")
	fiturDitolak(t, agent, aiPrincipal("cs", f.csID), "ringkasan_affiliate", nil, "tidak memiliki akses")
}
