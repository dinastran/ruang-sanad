package services

import (
	"context"
	"testing"
	"time"

	"github.com/maulanashalihin/laju-go/app/models"
	"github.com/stretchr/testify/require"
)

// setupRapor: the pengingat fixture with November 2026 meetings for kelas 1.
// Santri 1 and 2 attended; santri 3 registered on 25 November (after the
// 20th); santri 5 had no meeting. The clock is 1 December 2026 09:30 WIB.
func setupRapor(t *testing.T) (*pengingatFixture, *RaporService) {
	t.Helper()
	f := setupPengingat(t, "19:30")
	f.clock = time.Date(2026, 12, 1, 9, 30, 0, 0, wib)
	for _, st := range []string{
		`INSERT INTO pertemuan (id, kelas_id, pertemuan_ke, tanggal, jam_mulai, status, materi) VALUES
		 (101, 1, 1, '2026-11-07', '19:30', 'selesai', 'Makharijul huruf'),
		 (102, 1, 2, '2026-11-14', '19:30', 'selesai', 'Sifatul huruf'),
		 (103, 1, 3, '2026-10-31', '19:30', 'selesai', 'Bulan lalu')`,
		`INSERT INTO absensi (pertemuan_id, santri_id, status, batas_materi) VALUES
		 (101, 1, 'hadir', 'Al-Baqarah 5'), (102, 1, 'alpa', ''),
		 (101, 2, 'telat', ''), (102, 2, 'hadir', ''),
		 (101, 3, 'hadir', ''), (103, 5, 'hadir', '')`,
		`UPDATE santri SET tanggal_daftar = '2026-11-25' WHERE id = 3`,
		`UPDATE sapa_pengaturan SET rapor_mode = 'aktif', pengingat_mode = 'mati'`,
	} {
		_, err := f.db.Exec(st)
		require.NoError(t, err, st)
	}
	r := NewRaporService(f.q, NewRiayahSantriService(f.q), f.outbox)
	r.now = func() time.Time { return f.clock }
	r.SetPencatat(f.sapa)
	return f, r
}

func (f *pengingatFixture) raporKeys(t *testing.T) map[string]string {
	t.Helper()
	rows, err := f.db.Query(`SELECT idempotency_key, status FROM wa_outbox WHERE purpose = 'rapor'`)
	require.NoError(t, err)
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var k, st string
		require.NoError(t, rows.Scan(&k, &st))
		out[k] = st
	}
	return out
}

func TestRaporRencanakanSantriLayak(t *testing.T) {
	f, r := setupRapor(t)
	res, err := r.Rencanakan(context.Background())
	require.NoError(t, err)
	require.Equal(t, 2, res.Dibuat)
	require.Equal(t, map[string]string{"rapor:1:2026-11": "queued", "rapor:2:2026-11": "queued"}, f.raporKeys(t))
	var body string
	var prio int64
	require.NoError(t, f.db.QueryRow(`SELECT body, prioritas FROM wa_outbox WHERE idempotency_key = 'rapor:1:2026-11'`).Scan(&body, &prio))
	require.Equal(t, int64(50), prio)
	require.Contains(t, body, "November 2026")
	require.Contains(t, body, "Hadir: 1, telat: 0, izin: 0, sakit: 0, alpa: 1")
	require.Contains(t, body, "Kehadiran: 50%")
	require.Contains(t, body, "sampai Al-Baqarah 5")
	require.Contains(t, body, "Kak Ahmad")
}

func TestRaporLewatiOptOutDanDiluarJam(t *testing.T) {
	f, r := setupRapor(t)
	_, err := f.db.Exec(`UPDATE santri SET rapor_opt_out = 1 WHERE id = 2`)
	require.NoError(t, err)
	f.clock = time.Date(2026, 12, 1, 7, 0, 0, 0, wib)
	res, err := r.Rencanakan(context.Background())
	require.NoError(t, err)
	require.Zero(t, res.Dibuat)
	f.clock = time.Date(2026, 12, 1, 9, 30, 0, 0, wib)
	_, err = r.Rencanakan(context.Background())
	require.NoError(t, err)
	require.Equal(t, map[string]string{"rapor:1:2026-11": "queued"}, f.raporKeys(t))

	_, err = f.db.Exec(`UPDATE sapa_pengaturan SET rapor_mode = 'mati'`)
	require.NoError(t, err)
	_, err = f.db.Exec(`UPDATE santri SET rapor_opt_out = 0 WHERE id = 2`)
	require.NoError(t, err)
	res, err = r.Rencanakan(context.Background())
	require.NoError(t, err)
	require.Zero(t, res.Dibuat)
}

func TestRaporKuotaHarianBergeserKeHariBerikut(t *testing.T) {
	f, r := setupRapor(t)
	_, err := f.db.Exec(`UPDATE sapa_pengaturan SET kuota_rapor_harian = 1`)
	require.NoError(t, err)
	ctx := context.Background()
	res, err := r.Rencanakan(ctx)
	require.NoError(t, err)
	require.Equal(t, 1, res.Dibuat)
	f.kirimSemua(t)
	res, err = r.Rencanakan(ctx)
	require.NoError(t, err)
	require.Zero(t, res.Dibuat, "same day: quota used by the sent report")
	f.clock = time.Date(2026, 12, 2, 9, 30, 0, 0, wib)
	res, err = r.Rencanakan(ctx)
	require.NoError(t, err)
	require.Equal(t, 1, res.Dibuat)
	require.Len(t, f.raporKeys(t), 2)
}

func TestRaporTerkirimMencatatKontak(t *testing.T) {
	f, r := setupRapor(t)
	ctx := context.Background()
	_, err := r.Rencanakan(ctx)
	require.NoError(t, err)
	f.kirimSemua(t)
	require.Equal(t, map[string]string{"rapor:1:2026-11": "sent", "rapor:2:2026-11": "sent"}, f.raporKeys(t))
	var jenis, periode string
	var author any
	require.NoError(t, f.db.QueryRow(`SELECT jenis, periode, author_user_id FROM riayah_kontak WHERE santri_id = 1`).Scan(&jenis, &periode, &author))
	require.Equal(t, []any{"rapor", "2026-11", nil}, []any{jenis, periode, author})
	var otomatis int
	require.NoError(t, f.db.QueryRow(`SELECT COUNT(*) FROM sapa_pesan WHERE santri_id = 1 AND sumber = 'sapa_otomatis'`).Scan(&otomatis))
	require.Equal(t, 1, otomatis)

	f.clock = time.Date(2026, 12, 2, 9, 30, 0, 0, wib)
	res, err := r.Rencanakan(ctx)
	require.NoError(t, err)
	require.Zero(t, res.Dibuat, "one report per santri per period")
}

func TestRaporSudahDikirimGuruDibatalkan(t *testing.T) {
	f, r := setupRapor(t)
	ctx := context.Background()
	_, err := r.Rencanakan(ctx)
	require.NoError(t, err)
	_, err = f.db.Exec(`INSERT INTO riayah_kontak (santri_id, tanggal, jenis, periode) VALUES (1, '2026-12-01', 'rapor', '2026-11')`)
	require.NoError(t, err)
	f.kirimSemua(t)
	k := f.raporKeys(t)
	require.Equal(t, "cancelled", k["rapor:1:2026-11"])
	require.Equal(t, "sent", k["rapor:2:2026-11"])
}

func TestRaporModeUjiTidakMemblokirRaporAsli(t *testing.T) {
	f, r := setupRapor(t)
	ctx := context.Background()
	_, err := f.db.Exec(`UPDATE sapa_pengaturan SET uji_rapor = 1, no_uji = '081299999999'`)
	require.NoError(t, err)
	_, err = r.Rencanakan(ctx)
	require.NoError(t, err)
	f.kirimSemua(t)
	require.Equal(t, map[string]string{"rapor:1:2026-11:uji": "sent", "rapor:2:2026-11:uji": "sent"}, f.raporKeys(t))
	var n int
	require.NoError(t, f.db.QueryRow(`SELECT COUNT(*) FROM riayah_kontak WHERE jenis = 'rapor'`).Scan(&n))
	require.Zero(t, n)
	require.NoError(t, f.db.QueryRow(`SELECT COUNT(*) FROM wa_outbox WHERE purpose = 'rapor' AND uji = 1`).Scan(&n))
	require.Equal(t, 2, n)

	_, err = f.db.Exec(`UPDATE sapa_pengaturan SET uji_rapor = 0`)
	require.NoError(t, err)
	f.clock = time.Date(2026, 12, 2, 9, 30, 0, 0, wib)
	res, err := r.Rencanakan(ctx)
	require.NoError(t, err)
	require.Equal(t, 2, res.Dibuat)
}

func TestRaporUjiDibatasiPerHari(t *testing.T) {
	f, r := setupRapor(t)
	for i := 10; i < 20; i++ {
		_, err := f.db.Exec(`INSERT INTO santri (id,nama,no_wa,status,kelas_id,tanggal_daftar) VALUES (?, 'Santri', '0812000000' || ?, 'aktif', 1, '2026-01-01')`, i, i)
		require.NoError(t, err)
		_, err = f.db.Exec(`INSERT INTO absensi (pertemuan_id, santri_id, status) VALUES (101, ?, 'hadir')`, i)
		require.NoError(t, err)
	}
	_, err := f.db.Exec(`UPDATE sapa_pengaturan SET uji_rapor = 1, no_uji = '081299999999'`)
	require.NoError(t, err)
	res, err := r.Rencanakan(context.Background())
	require.NoError(t, err)
	require.Equal(t, raporUjiPerHari, res.Dibuat)
}

func TestRaporUjiHariBerikutLanjutSantriLain(t *testing.T) {
	f, r := setupRapor(t)
	ctx := context.Background()
	_, err := f.db.Exec(`UPDATE sapa_pengaturan SET uji_rapor = 1, no_uji = '081299999999', kuota_rapor_harian = 1`)
	require.NoError(t, err)
	_, err = r.Rencanakan(ctx)
	require.NoError(t, err)
	f.kirimSemua(t)
	f.clock = time.Date(2026, 12, 2, 9, 30, 0, 0, wib)
	res, err := r.Rencanakan(ctx)
	require.NoError(t, err)
	require.Equal(t, 1, res.Dibuat)
	require.Contains(t, f.raporKeys(t), "rapor:2:2026-11:uji")
}

// K-02: a santri contacted 30 days ago is fine; after 45 days it is flagged.
func TestPenandaKontakEmpatPuluhLimaHari(t *testing.T) {
	today := time.Date(2026, 12, 1, 0, 0, 0, 0, wib)
	require.Nil(t, hitungPenandaKontak("2026-11-01", "", today))
	require.Nil(t, hitungPenandaKontak("2026-10-17", "", today))
	require.NotNil(t, hitungPenandaKontak("2026-10-16", "", today))
}

// K-03: cakupan kontak = santri aktif dengan kontak <= 45 hari / santri aktif.
func TestCakupanKontakAdminKelas(t *testing.T) {
	f, _ := setupRapor(t)
	_, err := f.db.Exec(`INSERT INTO riayah_kontak (santri_id, tanggal, jenis) VALUES (1, '2026-11-21', 'percakapan'), (2, '2026-10-01', 'sapa_otomatis'), (3, '2026-11-30', 'tutup_alpa')`)
	require.NoError(t, err)
	_, rk, err := NewRiayahSantriService(f.q).ListPerhatian(models.RiayahViewer{}, time.Date(2026, 12, 1, 9, 0, 0, 0, wib))
	require.NoError(t, err)
	require.Equal(t, 5, rk.TotalSantri)
	require.Equal(t, 1, rk.KontakTercakup)
	require.InDelta(t, 20.0, rk.CakupanKontakPersen, 0.01)
}

// K-03 shown in the Todo summary and on the Sapa page.
func TestCakupanKontakDiTodoDanSapa(t *testing.T) {
	f, _ := setupRapor(t)
	_, err := f.db.Exec(`INSERT INTO riayah_kontak (santri_id, tanggal, jenis) VALUES (1, '2026-11-21', 'percakapan')`)
	require.NoError(t, err)
	_, rk, err := f.todo().Kumpulkan(context.Background(), 1)
	require.NoError(t, err)
	require.InDelta(t, 20.0, rk.CakupanKontakPersen, 0.01)
	require.Equal(t, 1, rk.KontakTercakup)

	set, err := f.q.GetSapaPengaturan(context.Background())
	require.NoError(t, err)
	sr, err := f.sapa.ringkasan(context.Background(), set, f.clock)
	require.NoError(t, err)
	require.InDelta(t, 20.0, sr.CakupanKontakPersen, 0.01)
}

func TestRaporPengaturanDanTemplate(t *testing.T) {
	f, r := setupRapor(t)
	ctx := context.Background()
	require.ErrorIs(t, r.SimpanPengaturan(ctx, 1, models.RaporPengaturan{Mode: "kadang", KuotaHarian: 100}), ErrSapaInput)
	require.ErrorIs(t, r.SimpanPengaturan(ctx, 1, models.RaporPengaturan{Mode: RaporModeAktif, KuotaHarian: 0}), ErrSapaInput)
	require.NoError(t, r.SimpanPengaturan(ctx, 1, models.RaporPengaturan{Mode: RaporModeAktif, KuotaHarian: 80, Uji: true}))
	set, err := f.q.GetSapaPengaturan(ctx)
	require.NoError(t, err)
	require.Equal(t, []any{"aktif", int64(80), int64(1)}, []any{set.RaporMode, set.KuotaRaporHarian, set.UjiRapor})

	require.ErrorIs(t, r.BuatTemplate(ctx, models.PengingatTemplateInput{Nama: "x", Isi: "Rapor {nama} {jam}", IsAktif: true}), ErrSapaInput, "unknown variable")
	require.ErrorIs(t, r.BuatTemplate(ctx, models.PengingatTemplateInput{Nama: "x", Isi: "Rapor {nama}", IsAktif: true}), ErrSapaInput, "needs {periode}")
	require.NoError(t, r.BuatTemplate(ctx, models.PengingatTemplateInput{Nama: "Singkat", Isi: "Rapor {periode}: hadir {hadir}/{total}", IsAktif: true}))

	_, err = r.Rencanakan(ctx)
	require.NoError(t, err)
	h, err := r.Halaman(ctx)
	require.NoError(t, err)
	require.Equal(t, "2026-11", h.Ringkasan.Periode)
	require.Equal(t, int64(2), h.Ringkasan.Dijadwalkan)
	require.Len(t, h.Template, 2)
	require.Contains(t, h.Template[1].Pratinjau, "hadir")
	require.ErrorIs(t, r.UbahTemplate(ctx, 1, models.PengingatTemplateInput{Nama: "a", Isi: "{periode}", IsAktif: false}), nil)
	require.ErrorIs(t, r.UbahTemplate(ctx, h.Template[1].ID, models.PengingatTemplateInput{Nama: "a", Isi: "{periode}", IsAktif: false}), ErrSapaInput, "one stays active")
}

// Review I-1: santri whose number is unusable must not use up the planner's
// page, or santri behind them are never planned.
func TestRaporNomorRusakTidakMenghalangi(t *testing.T) {
	f, r := setupRapor(t)
	_, err := f.db.Exec(`UPDATE santri SET no_wa = '-12' WHERE id IN (1, 2)`)
	require.NoError(t, err)
	_, err = f.db.Exec(`INSERT INTO santri (id,nama,no_wa,status,kelas_id,tanggal_daftar) VALUES (10, 'Santri', '081200000010', 'aktif', 1, '2026-01-01')`)
	require.NoError(t, err)
	_, err = f.db.Exec(`INSERT INTO absensi (pertemuan_id, santri_id, status) VALUES (101, 10, 'hadir')`)
	require.NoError(t, err)
	_, err = f.db.Exec(`UPDATE sapa_pengaturan SET kuota_rapor_harian = 2`)
	require.NoError(t, err)
	res, err := r.Rencanakan(context.Background())
	require.NoError(t, err)
	require.Equal(t, 1, res.Dibuat)
	require.Equal(t, map[string]string{"rapor:10:2026-11": "queued"}, f.raporKeys(t))
}

// Review I-2: pausing reports, or switching test mode, while live reports
// wait must not drop them: they are planned again once resumed (R-01).
func TestRaporJedaTidakMembuangAntrean(t *testing.T) {
	f, r := setupRapor(t)
	ctx := context.Background()
	_, err := r.Rencanakan(ctx)
	require.NoError(t, err)
	_, err = f.db.Exec(`UPDATE sapa_pengaturan SET rapor_mode = 'mati'`)
	require.NoError(t, err)
	f.kirimSemua(t)
	require.Equal(t, map[string]string{"rapor:1:2026-11": "cancelled", "rapor:2:2026-11": "cancelled"}, f.raporKeys(t))

	_, err = f.db.Exec(`UPDATE sapa_pengaturan SET rapor_mode = 'aktif'`)
	require.NoError(t, err)
	f.clock = time.Date(2026, 12, 2, 9, 30, 0, 0, wib)
	res, err := r.Rencanakan(ctx)
	require.NoError(t, err)
	require.Equal(t, 2, res.Dibuat)
	f.kirimSemua(t)
	require.Equal(t, map[string]string{"rapor:1:2026-11": "sent", "rapor:2:2026-11": "sent"}, f.raporKeys(t))
}

// Review I-3: resending a failed test report stays a test report.
func TestRaporKirimUlangUjiTetapUji(t *testing.T) {
	f, r := setupRapor(t)
	ctx := context.Background()
	_, err := f.db.Exec(`UPDATE sapa_pengaturan SET uji_rapor = 1, no_uji = '081299999999', kuota_rapor_harian = 1`)
	require.NoError(t, err)
	_, err = r.Rencanakan(ctx)
	require.NoError(t, err)
	f.gw.nextState = "UNCERTAIN"
	f.kirimSemua(t)
	require.Equal(t, map[string]string{"rapor:1:2026-11:uji": "uncertain"}, f.raporKeys(t))
	var id int64
	require.NoError(t, f.db.QueryRow(`SELECT id FROM wa_outbox WHERE idempotency_key = 'rapor:1:2026-11:uji'`).Scan(&id))
	baru, err := f.outbox.KirimUlangMasalah(ctx, 0, id)
	require.NoError(t, err)
	var key string
	require.NoError(t, f.db.QueryRow(`SELECT idempotency_key FROM wa_outbox WHERE id = ?`, baru).Scan(&key))
	require.Equal(t, "rapor:1:2026-11:uji:r1", key)
	f.kirimSemua(t)
	var n int
	require.NoError(t, f.db.QueryRow(`SELECT COUNT(*) FROM riayah_kontak WHERE jenis = 'rapor'`).Scan(&n))
	require.Zero(t, n, "a test resend records no contact")
	require.NoError(t, f.db.QueryRow(`SELECT uji FROM wa_outbox WHERE id = ?`, baru).Scan(&n))
	require.Equal(t, 1, n)
}

// Review I-4: the planner uses a light query path; its report must match the
// guru page report apart from the attention markers.
func TestRaporRingkasSamaDenganRaporHalaman(t *testing.T) {
	f, _ := setupRapor(t)
	svc := NewRiayahSantriService(f.q)
	penuh, err := svc.GetRapor(models.RiayahViewer{}, 1, "2026-11", f.clock)
	require.NoError(t, err)
	ringkas, err := svc.GetRaporRingkas(1, "2026-11", f.clock)
	require.NoError(t, err)
	penuh.Santri.Penanda, ringkas.Santri.Penanda = nil, nil
	penuh.Santri.TindakLanjutAlpa, ringkas.Santri.TindakLanjutAlpa = nil, nil
	// 30-day attention stats come from ListPerhatian; the message does not use them.
	penuh.Santri.PersenHadir30, penuh.Santri.TotalPertemuan30, penuh.Santri.BatasMateriTerakhir = nil, 0, ""
	require.Equal(t, penuh, ringkas)
	require.NotEmpty(t, ringkas.Santri.NamaKelas)
	require.NotEmpty(t, ringkas.Santri.GuruNama)
}

// R-01: reports are spread over the 1st-10th rather than sent all on day 1;
// a santri still waiting after the 10th is planned, nothing is dropped.
func TestRaporDisebarTanggalSatuSampaiSepuluh(t *testing.T) {
	f, r := setupRapor(t)
	ctx := context.Background()
	for i := 10; i < 208; i++ { // 2 fixture santri + 198 = 200 due
		_, err := f.db.Exec(`INSERT INTO santri (id,nama,no_wa,status,kelas_id,tanggal_daftar) VALUES (?, 'Santri', '0812' || printf('%08d', ?), 'aktif', 1, '2026-01-01')`, i, i)
		require.NoError(t, err)
		_, err = f.db.Exec(`INSERT INTO absensi (pertemuan_id, santri_id, status) VALUES (101, ?, 'hadir')`, i)
		require.NoError(t, err)
	}
	res, err := r.Rencanakan(ctx)
	require.NoError(t, err)
	require.Equal(t, 20, res.Dibuat, "200 reports over 10 days")
	res, err = r.Rencanakan(ctx)
	require.NoError(t, err)
	require.Zero(t, res.Dibuat, "same day: today's share is planned")

	_, err = f.db.Exec(`UPDATE wa_outbox SET status = 'sent', sent_at = ? WHERE purpose = 'rapor'`, time.Date(2026, 12, 1, 3, 0, 0, 0, time.UTC))
	require.NoError(t, err)
	f.clock = time.Date(2026, 12, 9, 9, 30, 0, 0, wib) // days 2-8 skipped: catch up
	res, err = r.Rencanakan(ctx)
	require.NoError(t, err)
	require.Equal(t, 90, res.Dibuat, "180 left over the 9th and 10th")

	f.clock = time.Date(2026, 12, 11, 9, 30, 0, 0, wib)
	_, err = f.db.Exec(`UPDATE wa_outbox SET status = 'sent', sent_at = ? WHERE purpose = 'rapor'`, time.Date(2026, 12, 9, 3, 0, 0, 0, time.UTC))
	require.NoError(t, err)
	res, err = r.Rencanakan(ctx)
	require.NoError(t, err)
	require.Equal(t, 90, res.Dibuat, "after the 10th the rest goes out within the daily quota")
}

func (f *pengingatFixture) todoRapor(r *RaporService) *TodoAdminKelasService {
	s := f.todo()
	s.SetRapor(r)
	return s
}

func todoBagian(t *testing.T, bagian []models.TodoBagian, jenis string) []models.TodoItem {
	t.Helper()
	for _, b := range bagian {
		if b.Jenis == jenis {
			return b.Items
		}
	}
	t.Fatalf("bagian %s tidak ada", jenis)
	return nil
}

// Todo shows the monthly report progress card.
func TestTodoKartuProgresRapor(t *testing.T) {
	f, r := setupRapor(t)
	ctx := context.Background()
	_, err := r.Rencanakan(ctx)
	require.NoError(t, err)
	h, err := f.todoRapor(r).Halaman(ctx, 1)
	require.NoError(t, err)
	require.NotNil(t, h.Rapor)
	require.Equal(t, "2026-11", h.Rapor.Periode)
	require.Equal(t, "aktif", h.Rapor.Mode)
	require.Equal(t, int64(2), h.Rapor.Dijadwalkan)
	require.Zero(t, h.Rapor.Belum)
}

// After the 1st-10th window, santri still without a report are Todo tasks
// with a send-now action; before it the planner spreads them.
func TestTodoRaporBelumTerkirim(t *testing.T) {
	f, r := setupRapor(t)
	ctx := context.Background()
	todo := f.todoRapor(r)

	f.clock = time.Date(2026, 12, 5, 9, 30, 0, 0, wib)
	bagian, _, err := todo.Kumpulkan(ctx, 1)
	require.NoError(t, err)
	require.Empty(t, todoBagian(t, bagian, TodoRapor), "still within the 1st-10th window")
	h, err := todo.Halaman(ctx, 1)
	require.NoError(t, err)
	require.Equal(t, int64(2), h.Rapor.Belum)

	f.clock = time.Date(2026, 12, 11, 9, 30, 0, 0, wib)
	bagian, rk, err := todo.Kumpulkan(ctx, 1)
	require.NoError(t, err)
	items := todoBagian(t, bagian, TodoRapor)
	require.Len(t, items, 2)
	require.Equal(t, int64(1), items[0].SantriID)
	require.Equal(t, "Kelas A", items[0].NamaKelas)
	require.Contains(t, items[0].Judul, "November 2026")
	require.Equal(t, 2, rk.PerJenis[TodoRapor])

	require.NoError(t, r.KirimSekarang(ctx, 1, 1))
	require.Equal(t, "queued", f.raporKeys(t)["rapor:1:2026-11"])
	require.Error(t, r.KirimSekarang(ctx, 1, 1), "already queued")
	bagian, _, err = todo.Kumpulkan(ctx, 1)
	require.NoError(t, err)
	require.Len(t, todoBagian(t, bagian, TodoRapor), 1)

	_, err = f.db.Exec(`UPDATE sapa_pengaturan SET rapor_mode = 'mati'`)
	require.NoError(t, err)
	require.Error(t, r.KirimSekarang(ctx, 1, 2))
	bagian, _, err = todo.Kumpulkan(ctx, 1)
	require.NoError(t, err)
	require.Empty(t, todoBagian(t, bagian, TodoRapor), "reports switched off: no tasks")
}

func TestRiwayatRaporPerKelas(t *testing.T) {
	f, r := setupRapor(t)
	ctx := context.Background()
	_, err := r.Rencanakan(ctx)
	require.NoError(t, err)
	_, err = f.db.Exec(`INSERT INTO riayah_kontak (santri_id, tanggal, jenis, periode) VALUES (1, '2026-12-01', 'rapor', '2026-11')`)
	require.NoError(t, err)
	f.kirimSemua(t)

	h, err := r.Riwayat(ctx, "")
	require.NoError(t, err)
	require.Equal(t, "2026-11", h.Periode)
	require.Equal(t, 1, h.Jumlah.Terkirim)
	require.Equal(t, 1, h.Jumlah.Batal)
	require.Len(t, h.Kelas, 1)
	k := h.Kelas[0]
	require.Equal(t, "Kelas A", k.NamaKelas)
	require.Len(t, k.Pesan, 2)
	require.Equal(t, "Ahmad Satu", k.Pesan[0].SantriNama)
	require.Equal(t, "batal", k.Pesan[0].Status)
	require.NotEmpty(t, k.Pesan[0].Keterangan)
	require.Equal(t, "terkirim", k.Pesan[1].Status)
	require.Equal(t, "2026-12-01", k.Pesan[1].Tanggal)
	require.Contains(t, k.Pesan[1].Isi, "November 2026")

	lain, err := r.Riwayat(ctx, "2026-10")
	require.NoError(t, err)
	require.Empty(t, lain.Kelas)

	_, err = r.Riwayat(ctx, "2026-1")
	require.ErrorIs(t, err, ErrSapaInput)
}
