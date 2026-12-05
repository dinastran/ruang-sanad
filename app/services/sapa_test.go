package services

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math/rand"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/maulanashalihin/laju-go/app/models"
	"github.com/maulanashalihin/laju-go/app/queries"
	"github.com/pressly/goose/v3"
	"github.com/stretchr/testify/require"
	_ "modernc.org/sqlite"
)

// fakeSapaSender is a GOWA gateway double: it records real deliveries and
// replays a key it already delivered, as GOWA does.
type fakeSapaSender struct {
	sent  []struct{ device, phone, text, id string }
	keys  []string // every Send call's idempotency key
	err   error
	byKey map[string]GowaSendResult
}

func (f *fakeSapaSender) Send(_ context.Context, r GowaSendRequest) (GowaSendResult, error) {
	f.keys = append(f.keys, r.IdempotencyKey)
	if f.err != nil {
		return GowaSendResult{}, f.err
	}
	if res, ok := f.byKey[r.IdempotencyKey]; ok {
		return res, nil
	}
	id := fmt.Sprintf("MSG%s-%d", r.Phone, len(f.sent)+1)
	f.sent = append(f.sent, struct{ device, phone, text, id string }{r.DeviceID, r.Phone, r.Text, id})
	res := GowaSendResult{State: "SENT", RequestID: "req-" + r.IdempotencyKey, MessageID: id}
	if f.byKey == nil {
		f.byKey = map[string]GowaSendResult{}
	}
	f.byKey[r.IdempotencyKey] = res
	return res, nil
}

func (f *fakeSapaSender) RequestState(context.Context, string) (GowaSendResult, error) {
	return GowaSendResult{}, errors.New("not used")
}

func (f *fakeSapaSender) DeviceReady(context.Context, string) (bool, error) { return true, nil }

type sapaFixture struct {
	svc    *SapaService
	db     *sql.DB
	q      *queries.Querier
	sender *fakeSapaSender
	outbox *AdminKelasOutboxService
	clock  time.Time
}

// tick runs the Sapa planner, then the shared send engine, as the two
// workers do in production. Sent and the engine's note are merged in.
func (f *sapaFixture) tick(ctx context.Context) (SapaTickResult, error) {
	res, err := f.svc.Tick(ctx)
	if err != nil {
		return res, err
	}
	out, err := f.outbox.Tick(ctx)
	res.Sent += out.Sent
	if out.Note != "" && res.Note == "" {
		res.Note = out.Note
	}
	return res, err
}

func setupSapa(t *testing.T) *sapaFixture {
	t.Helper()
	db, err := sql.Open("sqlite", ":memory:")
	require.NoError(t, err)
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = db.Close() })
	require.NoError(t, goose.SetDialect("sqlite"))
	require.NoError(t, goose.Up(db, filepath.Join("..", "..", "migrations")))
	q := queries.NewQuerier(db)
	f := &sapaFixture{db: db, q: q, sender: &fakeSapaSender{},
		clock: time.Date(2026, 12, 1, 10, 0, 0, 0, wib)} // Tuesday 10:00 WIB
	f.outbox = NewAdminKelasOutboxService(q, f.sender)
	f.outbox.now = func() time.Time { return f.clock }
	f.svc = NewSapaService(q, NewRiayahSantriService(q), f.outbox)
	f.svc.now = func() time.Time { return f.clock }
	f.svc.rnd = rand.New(rand.NewSource(1))
	for _, st := range []string{
		`INSERT INTO users (id,email,name,password,role) VALUES (1,'ak@x.id','Admin Kelas','x','admin_kelas')`,
		`INSERT INTO guru (id,nama,is_aktif) VALUES (1,'Ustadz Ali',1)`,
		`INSERT INTO kelas (id,kunci_kelas,angkatan,tipe,jenis_kelamin,level,frekuensi,nama_kelas,guru_id,kapasitas,is_aktif,jadwal) VALUES
		 (1,'A','40','Reguler','L','I','1x/pekan','Kelas A',1,10,1,'Sabtu 19.30')`,
		// 1 baru (10 hari), 2 lama tanpa kontak, 3 dikontak 5 hari lalu (dilewati),
		// 4 dikontak 60 hari lalu, 5 nomor kosong, 6 cuti, 7 momen 3 bulan.
		`INSERT INTO santri (id,nama,no_wa,status,kelas_id,tanggal_daftar) VALUES
		 (1,'Ahmad Baru','0812-1111-1111','aktif',1,'2026-11-21'),
		 (2,'Budi Lama','081222222222','aktif',1,'2025-01-10'),
		 (3,'Citra Dekat','081233333333','aktif',1,'2025-02-10'),
		 (4,'Dewi Jauh','081244444444','aktif',1,'2025-03-10'),
		 (5,'Eko Tanpa Nomor','','aktif',1,'2025-03-10'),
		 (6,'Fajar Cuti','081266666666','cuti',1,'2025-03-10'),
		 (7,'Gita Momen','081277777777','aktif',1,'2026-09-02')`,
		`INSERT INTO riayah_kontak (santri_id,tanggal,media,jenis) VALUES (3,'2026-11-26','wa','sapa'),(4,'2026-10-02','wa','sapa'),(7,'2026-10-20','wa','sapa')`,
		`UPDATE sapa_pengaturan SET kuota_harian = 3, jeda_min_detik = 60, jeda_max_detik = 60`,
	} {
		_, err := db.Exec(st)
		require.NoError(t, err, st)
	}
	return f
}

func (f *sapaFixture) antrean(t *testing.T, tanggal string) []queries.ListSapaAntreanTanggalRow {
	t.Helper()
	rows, err := f.q.ListSapaAntreanTanggal(context.Background(), tanggal)
	require.NoError(t, err)
	return rows
}

func (f *sapaFixture) setAktif(t *testing.T) {
	t.Helper()
	_, err := f.db.Exec(`UPDATE sapa_pengaturan SET aktif = 1`)
	require.NoError(t, err)
}

func TestSapaRankOrderAndExclusions(t *testing.T) {
	f := setupSapa(t)
	rows, err := f.q.ListSapaKandidat(context.Background())
	require.NoError(t, err)
	penanda := map[int64][]models.RiayahPenanda{4: {{Kode: models.PenandaKehadiran, Alasan: "alpa 3x berturut"}}}
	ranked := rankKandidat(rows, penanda, f.clock, 14, nil)
	var ids []int64
	for _, c := range ranked {
		ids = append(ids, c.row.ID)
	}
	// baru → penanda → momen → paling lama; Citra (5 hari), Eko (tanpa nomor),
	// Fajar (cuti) tidak masuk.
	require.Equal(t, []int64{1, 4, 7, 2}, ids)
	require.Equal(t, SapaPrioritasBaru, ranked[0].prioritas)
	require.Equal(t, "62812111111111"[:13], ranked[0].phone[:13])
	require.Equal(t, SapaPrioritasPerhatian, ranked[1].prioritas)
	require.Contains(t, ranked[1].alasan, "alpa 3x")
	require.Equal(t, SapaPrioritasMomen, ranked[2].prioritas)
	require.Contains(t, ranked[2].alasan, "3 bulan")
	require.Equal(t, "Belum pernah dikontak", ranked[3].alasan)
}

func TestSapaRenderFillsAndFallsBack(t *testing.T) {
	hari := time.Date(2026, 12, 1, 0, 0, 0, 0, wib)
	out := sapaRender("Halo {panggilan}, {lama_belajar} bersama {guru} di {kelas} jam {jadwal}. {pengirim}",
		sapaSantriData{Nama: "(Tahsin) Gusti Putra", Mulai: time.Date(2026, 9, 1, 0, 0, 0, 0, wib), MulaiValid: true}, "Admin", hari)
	require.Equal(t, "Halo Kak Tahsin, 3 bulan bersama guru kelas di kelas Kakak jam yang sudah dipilih. Admin", out)
	require.Error(t, sapaCekVariabel("Halo {nama} {umur}"))
	require.NoError(t, sapaCekVariabel("Halo {nama} dari {pengirim}"))
}

func TestSapaGuruSapaan(t *testing.T) {
	cases := []struct{ nama, jk, want string }{
		{"Ahmad Rif'an Najih", "L", "Ustadz Ahmad"},
		{"Lufi Vidiasari S.Ak", "P", "Ustadzah Lufi"},
		{"Ustadzah Hana", "p", "Ustadzah Hana"},
		{"Ustadz Ali", "L", "Ustadz Ali"},
		{"Kasmawati", "", "Kasmawati"},
		{"Ust. Ali", "", "Ali"},
		{"", "L", ""},
	}
	for _, c := range cases {
		require.Equal(t, c.want, sapaGuru(c.nama, c.jk), c.nama)
	}
	hari := time.Date(2026, 12, 1, 0, 0, 0, 0, wib)
	d := sapaSantriData{Nama: "Aisyah", Guru: "Niken Ayu Dinda Sari", GuruJenisKelamin: "P"}
	require.Equal(t, "belajar bersama Ustadzah Niken", sapaRender("belajar bersama {guru}", d, "", hari))
	// A title typed before {guru} in an older template is not doubled.
	require.Equal(t, "bersama Ustadzah Niken, Ustadzah Niken", sapaRender("bersama Ustadzah {guru}, ustadz/ah {guru}", d, "", hari))
	d.GuruJenisKelamin = ""
	require.Equal(t, "bersama Niken", sapaRender("bersama Ustadzah {guru}", d, "", hari))
	require.Equal(t, "Niken Ayu Dinda Sari (sebut: Ustadzah Niken)", sapaGuruKonteks("Niken Ayu Dinda Sari", "P"))
	require.Equal(t, "Kasmawati", sapaGuruKonteks("Kasmawati", ""))
}

func TestSapaTickOffBuildsTomorrowOnly(t *testing.T) {
	f := setupSapa(t)
	res, err := f.tick(context.Background())
	require.NoError(t, err)
	require.Equal(t, "Sapa Mahasantri dimatikan", res.Note)
	require.Empty(t, f.antrean(t, "2026-12-01"))
	require.Len(t, f.antrean(t, "2026-12-02"), 3)
	require.Empty(t, f.sender.sent)
}

func TestSapaTickSendsWithGapQuotaAndLogsRiayah(t *testing.T) {
	f := setupSapa(t)
	f.setAktif(t)
	ctx := context.Background()

	res, err := f.tick(ctx)
	require.NoError(t, err)
	require.Equal(t, 1, res.Sent)
	require.Len(t, f.sender.sent, 1)
	require.Equal(t, "admin-kelas", f.sender.sent[0].device)
	require.True(t, strings.HasPrefix(f.sender.sent[0].text, "Assalamu'alaikum Kak Ahmad"), f.sender.sent[0].text)

	var jenis string
	require.NoError(t, f.db.QueryRow(`SELECT jenis FROM riayah_kontak WHERE santri_id = 1`).Scan(&jenis))
	require.Equal(t, SapaJenisKontak, jenis)

	// Gap not yet passed.
	res, err = f.tick(ctx)
	require.NoError(t, err)
	require.Equal(t, "menunggu jeda antar pesan", res.Note)

	for i := 0; i < 5; i++ {
		f.clock = f.clock.Add(2 * time.Minute)
		_, err = f.tick(ctx)
		require.NoError(t, err)
	}
	require.Len(t, f.sender.sent, 3, "daily quota is 3")
	res, err = f.tick(ctx)
	require.NoError(t, err)
	require.Equal(t, "kuota harian tercapai", res.Note)

	// Tomorrow's queue never repeats santri greeted today or waiting today.
	tomorrow := f.antrean(t, "2026-12-02")
	today := map[int64]bool{}
	for _, r := range f.antrean(t, "2026-12-01") {
		today[r.SantriID] = true
	}
	for _, r := range tomorrow {
		require.False(t, today[r.SantriID], "santri %d scheduled twice", r.SantriID)
	}
}

func TestSapaAutoGreetingDoesNotCloseAlpaFollowup(t *testing.T) {
	f := setupSapa(t)
	f.setAktif(t)
	_, err := f.tick(context.Background())
	require.NoError(t, err)
	rows, err := f.q.ListKontakTindakLanjutTerakhir(context.Background(), sql.NullInt64{})
	require.NoError(t, err)
	for _, r := range rows {
		require.NotEqual(t, SapaJenisKontak, r.Jenis)
	}
}

func TestSapaUjiModeSkipAndRetry(t *testing.T) {
	f := setupSapa(t)
	f.setAktif(t)
	ctx := context.Background()
	_, err := f.db.Exec(`UPDATE sapa_pengaturan SET no_uji = '0899-0000-000', uji_sapa = 1`)
	require.NoError(t, err)

	_, err = f.tick(ctx)
	require.NoError(t, err)
	require.Equal(t, "628990000000", f.sender.sent[0].phone)
	var n int
	require.NoError(t, f.db.QueryRow(`SELECT COUNT(*) FROM riayah_kontak WHERE jenis = ?`, SapaJenisKontak).Scan(&n))
	require.Zero(t, n, "test sends are not santri contacts")

	// Santri contacted by Admin after the queue was built is skipped at send time.
	queue := f.antrean(t, "2026-12-01")
	var next int64
	for _, r := range queue {
		if r.Status == "antre" {
			next = r.SantriID
			break
		}
	}
	_, err = f.db.Exec(`INSERT INTO riayah_kontak (santri_id,tanggal,media,jenis) VALUES (?, '2026-12-01','telepon','sapa')`, next)
	require.NoError(t, err)
	f.clock = f.clock.Add(2 * time.Minute)
	res, err := f.tick(ctx)
	require.NoError(t, err)
	require.Equal(t, 1, res.Skipped)
}

// A send GOWA cannot confirm is never repeated with a new key: it ends
// "tidak pasti" and the next greeting moves on.
func TestSapaTidakDobelSaatTimeout(t *testing.T) {
	f := setupSapa(t)
	f.setAktif(t)
	ctx := context.Background()
	f.sender.err = errors.New("context deadline exceeded")
	for i := 0; i < akMaksPercobaan; i++ {
		_, err := f.tick(ctx)
		require.NoError(t, err)
		f.clock = f.clock.Add(3 * time.Minute)
	}
	require.Empty(t, f.sender.sent)
	require.Len(t, f.sender.keys, akMaksPercobaan)
	for _, k := range f.sender.keys {
		require.Equal(t, f.sender.keys[0], k, "every retry reuses the same key")
	}
	var status, lastErr string
	require.NoError(t, f.db.QueryRow(`SELECT status, last_error FROM sapa_antrean WHERE ? LIKE 'sapa:' || id || ':%'`, f.sender.keys[0]).Scan(&status, &lastErr))
	require.Equal(t, "gagal", status)
	require.Contains(t, lastErr, "tidak pasti")

	f.sender.err = nil
	for i := 0; i < 3; i++ {
		_, err := f.tick(ctx)
		require.NoError(t, err)
		f.clock = f.clock.Add(2 * time.Minute)
	}
	require.NotEmpty(t, f.sender.sent)
	for _, k := range f.sender.keys[akMaksPercobaan:] {
		require.NotEqual(t, f.sender.keys[0], k, "the uncertain greeting is not sent again")
	}
}

func TestSapaAdminActions(t *testing.T) {
	f := setupSapa(t)
	ctx := context.Background()
	_, err := f.tick(ctx) // builds tomorrow
	require.NoError(t, err)
	besok := f.antrean(t, "2026-12-02")
	require.Len(t, besok, 3)

	// Cancel frees the slot and the next candidate fills it.
	require.NoError(t, f.svc.Batalkan(ctx, besok[0].ID))
	var aktif int
	require.NoError(t, f.db.QueryRow(`SELECT COUNT(*) FROM sapa_antrean WHERE tanggal='2026-12-02' AND status='antre'`).Scan(&aktif))
	require.Equal(t, 3, aktif)

	require.NoError(t, f.svc.UbahPesan(ctx, besok[1].ID, "Assalamu'alaikum Kak, pesan khusus dari Admin."))
	require.Error(t, f.svc.UbahPesan(ctx, besok[1].ID, "Halo {nama} belum jadi"))

	require.NoError(t, f.svc.Optout(ctx, 1, besok[2].SantriID, "minta tidak dihubungi"))
	got, err := f.q.GetSapaAntrean(ctx, besok[2].ID)
	require.NoError(t, err)
	require.Equal(t, "batal", got.Status)
	require.Error(t, f.svc.TambahManual(ctx, 1, besok[2].SantriID, "2026-12-03"))

	require.Error(t, f.svc.TambahManual(ctx, 1, 6, "2026-12-03"), "santri cuti")
	require.NoError(t, f.svc.TambahManual(ctx, 1, 3, "2026-12-03"))

	require.Error(t, f.svc.BuatTemplate(ctx, models.SapaTemplateInput{Tema: "rutin", Nama: "X", Isi: "Halo {nama}, apa kabar {hobi}?", IsAktif: true}))
	require.NoError(t, f.svc.BuatTemplate(ctx, models.SapaTemplateInput{Tema: "rutin", Nama: "X", Isi: "Halo {panggilan}, apa kabar hari ini?", IsAktif: true}))

	require.Error(t, f.svc.SimpanPengaturan(ctx, 1, models.SapaPengaturan{KuotaHarian: 10, JamMulai: "20:00", JamSelesai: "09:00", JedaMinDetik: 180, JedaMaxDetik: 600, NamaPengirim: "Admin"}))
	require.NoError(t, f.svc.SimpanPengaturan(ctx, 1, models.SapaPengaturan{Aktif: true, KuotaHarian: 10, JamMulai: "09:00", JamSelesai: "20:00", JedaMinDetik: 180, JedaMaxDetik: 600, LewatiHari: 14, NamaPengirim: "Admin Kelas", KuotaPerJam: 120, KuotaHarianTotal: 400, KuotaHarianKeras: 500}))

	page, err := f.svc.Halaman(ctx)
	require.NoError(t, err)
	require.EqualValues(t, 5, page.Ringkasan.SantriAktif) // 6 aktif - 1 optout
	require.Equal(t, "admin-kelas", page.Ringkasan.Perangkat)
	require.Len(t, page.Optout, 1)
	require.Equal(t, []string{"Ustadz Ali"}, page.GuruTanpaJenisKelamin)
	_, err = f.db.Exec(`UPDATE guru SET jenis_kelamin = 'L' WHERE id = 1`)
	require.NoError(t, err)
	page, err = f.svc.Halaman(ctx)
	require.NoError(t, err)
	require.Empty(t, page.GuruTanpaJenisKelamin)
}

func sapaRitme() models.SapaPengaturan {
	return models.SapaPengaturan{Aktif: true, KuotaHarian: 25, JamMulai: "09:00", JamSelesai: "20:00", JedaMinDetik: 20, JedaMaxDetik: 60,
		LewatiHari: 14, NamaPengirim: "Admin Kelas", KuotaPerJam: 120, KuotaHarianTotal: 400, KuotaHarianKeras: 500}
}

func TestSimpanPengaturanRitme(t *testing.T) {
	f := setupSapa(t)
	ctx := context.Background()
	require.NoError(t, f.svc.SimpanPengaturan(ctx, 1, sapaRitme()), "jeda 20–60 detik diizinkan")

	cases := map[string]func(*models.SapaPengaturan){
		"jeda di bawah 20":     func(p *models.SapaPengaturan) { p.JedaMinDetik = 19 },
		"kuota per jam 0":      func(p *models.SapaPengaturan) { p.KuotaPerJam = 0 },
		"kuota per jam 601":    func(p *models.SapaPengaturan) { p.KuotaPerJam = 601 },
		"total 0":              func(p *models.SapaPengaturan) { p.KuotaHarianTotal = 0 },
		"keras di bawah total": func(p *models.SapaPengaturan) { p.KuotaHarianKeras = 399 },
		"tanggal key salah":    func(p *models.SapaPengaturan) { p.APIKeyKedaluwarsa = "05-03-2027" },
		"no uji tidak valid":   func(p *models.SapaPengaturan) { p.NoUji = "abc"; p.UjiSapa = true },
	}
	for name, mut := range cases {
		in := sapaRitme()
		mut(&in)
		require.ErrorIs(t, f.svc.SimpanPengaturan(ctx, 1, in), ErrSapaInput, name)
	}

	in := sapaRitme()
	in.KuotaPerJam, in.KuotaHarianTotal, in.KuotaHarianKeras = 90, 300, 450
	in.NoUji, in.UjiSapa, in.UjiPengingat, in.APIKeyKedaluwarsa = "0899-0000-000", false, true, "2027-03-05"
	require.NoError(t, f.svc.SimpanPengaturan(ctx, 1, in))
	got, err := f.q.GetSapaPengaturan(ctx)
	require.NoError(t, err)
	require.EqualValues(t, 90, got.KuotaPerJam)
	require.EqualValues(t, 300, got.KuotaHarianTotal)
	require.EqualValues(t, 450, got.KuotaHarianKeras)
	require.EqualValues(t, 0, got.UjiSapa)
	require.EqualValues(t, 1, got.UjiPengingat)
	require.Equal(t, "2027-03-05", got.ApiKeyKedaluwarsa)
	require.EqualValues(t, 1, got.KirimAktif, "the emergency switch is not part of the settings form")

	// Without a test number no test mode can be on.
	in.NoUji = ""
	require.NoError(t, f.svc.SimpanPengaturan(ctx, 1, in))
	got, err = f.q.GetSapaPengaturan(ctx)
	require.NoError(t, err)
	require.EqualValues(t, 0, got.UjiPengingat)
}

func TestSapaSaklarDanStatus(t *testing.T) {
	f := setupSapa(t)
	ctx := context.Background()
	require.NoError(t, f.svc.SetSaklar(ctx, 1, false))
	page, err := f.svc.Halaman(ctx)
	require.NoError(t, err)
	require.False(t, page.Pengaturan.KirimAktif)
	require.False(t, page.Status.KirimAktif)
	require.Contains(t, page.Status.Catatan, "saklar darurat")

	require.NoError(t, f.svc.SetSaklar(ctx, 1, true))
	_, err = f.db.Exec(`UPDATE sapa_pengaturan SET api_key_kedaluwarsa = '2026-12-11'`)
	require.NoError(t, err)
	page, err = f.svc.Halaman(ctx)
	require.NoError(t, err)
	require.True(t, page.Status.KirimAktif)
	require.True(t, page.Status.NomorTerhubung)
	require.NotNil(t, page.Status.KeyKedaluwarsaHari)
	require.EqualValues(t, 10, *page.Status.KeyKedaluwarsaHari)
}

// Admin's explicit "kirim ulang" after a failed send goes out once, with a
// new key (the earlier key is spent on the failed attempt).
func TestSapaKirimUlangSetelahGagal(t *testing.T) {
	f := setupSapa(t)
	f.setAktif(t)
	ctx := context.Background()
	f.sender.err = &GowaAPIError{Status: 400, Code: "INVALID", Permanent: true}
	_, err := f.tick(ctx)
	require.NoError(t, err)
	var id int64
	require.NoError(t, f.db.QueryRow(`SELECT id FROM sapa_antrean WHERE status = 'gagal'`).Scan(&id))

	f.sender.err = nil
	require.NoError(t, f.svc.KirimUlang(ctx, id))
	for i := 0; i < 3; i++ {
		f.clock = f.clock.Add(2 * time.Minute)
		_, err = f.tick(ctx)
		require.NoError(t, err)
	}
	var status string
	require.NoError(t, f.db.QueryRow(`SELECT status FROM sapa_antrean WHERE id = ?`, id).Scan(&status))
	require.Equal(t, "terkirim", status)
}
