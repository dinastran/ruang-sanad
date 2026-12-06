package services

import (
	"context"
	"database/sql"
	"fmt"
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

type pengingatFixture struct {
	db       *sql.DB
	q        *queries.Querier
	gw       *fakeGowa
	outbox   *AdminKelasOutboxService
	jadwal   *JadwalPertemuanService
	svc      *PengingatService
	sapa     *SapaService
	izin     *IzinService
	clock    time.Time
	besok    string // tomorrow, YYYY-MM-DD (WIB)
	jadwalID int64
}

// setupPengingat: kelas 1 (pilot, link Zoom, Ustadz Ali) with santri 1–3
// aktif and santri 4 aktif but on scheduled leave tomorrow; kelas 2 (not
// pilot, no link) with santri 5. One meeting of kelas 1 tomorrow at jam.
// The clock is today 10:00 WIB (real date, because Reschedule refuses past
// dates against the wall clock).
func setupPengingat(t *testing.T, jam string) *pengingatFixture {
	t.Helper()
	db, err := sql.Open("sqlite", ":memory:")
	require.NoError(t, err)
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = db.Close() })
	require.NoError(t, goose.SetDialect("sqlite"))
	require.NoError(t, goose.Up(db, filepath.Join("..", "..", "migrations")))
	now := time.Now().In(wib)
	f := &pengingatFixture{db: db, q: queries.NewQuerier(db), gw: newFakeGowa(),
		clock: time.Date(now.Year(), now.Month(), now.Day(), 10, 0, 0, 0, wib)}
	hariIni := f.clock.Format("2006-01-02")
	f.besok = f.clock.AddDate(0, 0, 1).Format("2006-01-02")
	lusa := f.clock.AddDate(0, 0, 3).Format("2006-01-02")
	for _, st := range []string{
		`INSERT INTO users (id,email,name,password,role) VALUES (1,'ak@x.id','Admin Kelas','x','admin_kelas')`,
		`INSERT INTO guru (id,nama,jenis_kelamin,is_aktif) VALUES (1,'Ali Rahman','L',1),(2,'Siti Aminah','P',1)`,
		`INSERT INTO kelas (id,kunci_kelas,angkatan,tipe,jenis_kelamin,level,frekuensi,nama_kelas,guru_id,kapasitas,is_aktif,jadwal,link_zoom,pengingat_pilot) VALUES
		 (1,'A','40','Reguler','L','I','1x/pekan','Kelas A',1,10,1,'Sabtu','https://us02web.zoom.us/j/111',1),
		 (2,'B','40','Reguler','L','I','1x/pekan','Kelas B',1,10,1,'Sabtu','',0)`,
		`INSERT INTO santri (id,nama,no_wa,status,kelas_id,tanggal_daftar) VALUES
		 (1,'Ahmad Satu','081211111111','aktif',1,'2026-01-01'),
		 (2,'Budi Dua','081222222222','aktif',1,'2026-01-01'),
		 (3,'Candra Tiga','081233333333','aktif',1,'2026-01-01'),
		 (5,'Eko Lima','081255555555','aktif',2,'2026-01-01')`,
		fmt.Sprintf(`INSERT INTO santri (id,nama,no_wa,status,kelas_id,tanggal_daftar,cuti_mulai,cuti_selesai) VALUES (4,'Dodi Empat','081244444444','aktif',1,'2026-01-01','%s','%s')`, hariIni, lusa),
		`UPDATE sapa_pengaturan SET pengingat_mode = 'pilot', jeda_min_detik = 20, jeda_max_detik = 20, nama_pengirim = 'Admin Kelas'`,
	} {
		_, err := db.Exec(st)
		require.NoError(t, err, st)
	}
	f.jadwalID = f.tambahJadwal(t, 1, f.besok, jam)
	f.outbox = NewAdminKelasOutboxService(f.q, f.gw)
	f.outbox.now = func() time.Time { return f.clock }
	f.jadwal = NewJadwalPertemuanService(f.q)
	sapa := NewSapaService(f.q, NewRiayahSantriService(f.q), f.outbox)
	sapa.now = func() time.Time { return f.clock }
	f.svc = NewPengingatService(f.q, f.jadwal, f.outbox)
	f.svc.now = func() time.Time { return f.clock }
	f.svc.SetPencatat(sapa)
	f.sapa = sapa
	f.izin = NewIzinService(f.q)
	f.izin.now = func() time.Time { return f.clock }
	sapa.SetIzin(f.izin)
	return f
}

func (f *pengingatFixture) tambahJadwal(t *testing.T, kelasID int64, tanggal, jam string) int64 {
	t.Helper()
	tgl, err := time.ParseInLocation("2006-01-02", tanggal, wib)
	require.NoError(t, err)
	res, err := f.db.Exec(`INSERT INTO jadwal_pertemuan (kelas_id, tanggal, jam_mulai) VALUES (?, ?, ?)`, kelasID, tgl, jam)
	require.NoError(t, err)
	id, err := res.LastInsertId()
	require.NoError(t, err)
	return id
}

func (f *pengingatFixture) rencanakan(t *testing.T) PengingatRencanaResult {
	t.Helper()
	res, err := f.svc.Rencanakan(context.Background())
	require.NoError(t, err)
	return res
}

type pengingatBaris struct {
	ID        int64
	SantriID  int64
	Key       string
	Status    string
	LastError string
	NotBefore time.Time
	Batas     time.Time
}

func (f *pengingatFixture) baris(t *testing.T) []pengingatBaris {
	t.Helper()
	rows, err := f.db.Query(`SELECT id FROM wa_outbox WHERE purpose = 'pengingat_kelas' ORDER BY id`)
	require.NoError(t, err)
	var ids []int64
	for rows.Next() {
		var id int64
		require.NoError(t, rows.Scan(&id))
		ids = append(ids, id)
	}
	require.NoError(t, rows.Close())
	out := []pengingatBaris{}
	for _, id := range ids {
		r, err := f.q.GetWaOutbox(context.Background(), id)
		require.NoError(t, err)
		out = append(out, pengingatBaris{ID: r.ID, SantriID: r.SantriID.Int64, Key: r.IdempotencyKey, Status: r.Status,
			LastError: r.LastError, NotBefore: r.NotBefore, Batas: r.KirimPalingLambat.Time})
	}
	return out
}

// kirimSemua runs the send engine until nothing more goes out.
func (f *pengingatFixture) kirimSemua(t *testing.T) {
	t.Helper()
	for i := 0; i < 20; i++ {
		_, err := f.outbox.Tick(context.Background())
		require.NoError(t, err)
		f.clock = f.clock.Add(30 * time.Second)
	}
}

func (f *pengingatFixture) wib(t *testing.T, tanggal, hm string) time.Time {
	t.Helper()
	v, err := time.ParseInLocation("2006-01-02 15:04", tanggal+" "+hm, wib)
	require.NoError(t, err)
	return v
}

func TestPengingatDibuatUntukSantriLayak(t *testing.T) {
	f := setupPengingat(t, "19:30")
	res := f.rencanakan(t)
	require.Equal(t, 3, res.Dibuat)
	rows := f.baris(t)
	require.Len(t, rows, 3)
	for i, r := range rows {
		require.EqualValues(t, i+1, r.SantriID, "santri 4 is on leave tomorrow")
		require.Equal(t, fmt.Sprintf("pengingat:%d:%d:%sT19:30", f.jadwalID, r.SantriID, f.besok), r.Key)
		require.True(t, r.NotBefore.Equal(f.wib(t, f.besok, "15:30")), r.NotBefore)
		require.True(t, r.Batas.Equal(f.wib(t, f.besok, "18:30")), r.Batas)
	}

	f.clock = f.wib(t, f.besok, "15:30")
	f.kirimSemua(t)
	require.Len(t, f.gw.delivered, 3)
	msg := f.gw.delivered[0].Text
	require.Contains(t, msg, "Kelas A")
	require.Contains(t, msg, "hari ini")
	require.Contains(t, msg, "19.30")
	require.Contains(t, msg, "https://us02web.zoom.us/j/111")
	require.NotContains(t, msg, "{")

	var pesan, kontak int
	require.NoError(t, f.db.QueryRow(`SELECT COUNT(*) FROM sapa_pesan WHERE sumber = ?`, SapaSumberOtomatis).Scan(&pesan))
	require.NoError(t, f.db.QueryRow(`SELECT COUNT(*) FROM riayah_kontak`).Scan(&kontak))
	require.Equal(t, 3, pesan, "reminders show in the Sapa inbox so replies have context")
	require.Zero(t, kontak, "reminders are not riayah contacts")
}

func TestPengingatKelasSubuh(t *testing.T) {
	f := setupPengingat(t, "05:30")
	f.rencanakan(t)
	rows := f.baris(t)
	require.Len(t, rows, 3)
	hariIni := f.clock.Format("2006-01-02")
	require.True(t, rows[0].NotBefore.Equal(f.wib(t, hariIni, "20:00")), rows[0].NotBefore)
	require.True(t, rows[0].Batas.Equal(f.wib(t, hariIni, "21:30")), rows[0].Batas)
	f.clock = f.wib(t, hariIni, "20:00")
	f.kirimSemua(t)
	require.Len(t, f.gw.delivered, 3)
	require.Contains(t, f.gw.delivered[0].Text, "besok")
}

func TestPengingatIdempotenSaatRencanakanUlang(t *testing.T) {
	f := setupPengingat(t, "19:30")
	f.rencanakan(t)
	res := f.rencanakan(t)
	require.Zero(t, res.Dibuat)
	require.Len(t, f.baris(t), 3)
}

func TestPengingatBatalSaatJadwalDibatalkan(t *testing.T) {
	f := setupPengingat(t, "19:30")
	f.rencanakan(t)
	require.NoError(t, f.jadwal.Cancel(f.jadwalID, 1, 1, "guru sakit"))
	for _, r := range f.baris(t) {
		require.Equal(t, "cancelled", r.Status)
	}
	f.clock = f.wib(t, f.besok, "15:30")
	f.kirimSemua(t)
	require.Zero(t, f.gw.calls)
	require.Zero(t, f.rencanakan(t).Dibuat)
}

func TestPengingatRescheduleBuatBaru(t *testing.T) {
	f := setupPengingat(t, "19:30")
	f.rencanakan(t)
	require.NoError(t, f.jadwal.Reschedule(f.jadwalID, 1, models.RescheduleRequest{TanggalBaru: f.besok, JamBaru: "20:00", Alasan: "guru telat"}))
	for _, r := range f.baris(t) {
		require.Equal(t, "cancelled", r.Status)
	}
	require.Equal(t, 3, f.rencanakan(t).Dibuat)
	rows := f.baris(t)
	require.Len(t, rows, 6)
	for _, r := range rows[3:] {
		require.True(t, strings.HasSuffix(r.Key, "T20:00"), r.Key)
		require.Equal(t, "queued", r.Status)
	}
	f.clock = f.wib(t, f.besok, "16:00")
	f.kirimSemua(t)
	require.Len(t, f.gw.delivered, 3)
	require.Contains(t, f.gw.delivered[0].Text, "20.00")
}

// A reminder queued before the jadwal changed is never sent even if the
// cancel hook was skipped: the send-time check compares the key.
func TestPengingatCekMenolakJadwalBerubah(t *testing.T) {
	f := setupPengingat(t, "19:30")
	f.rencanakan(t)
	_, err := f.db.Exec(`UPDATE jadwal_pertemuan SET jam_mulai = '20:00' WHERE id = ?`, f.jadwalID)
	require.NoError(t, err)
	f.clock = f.wib(t, f.besok, "15:30")
	f.kirimSemua(t)
	require.Empty(t, f.gw.delivered)
	for _, r := range f.baris(t) {
		require.Equal(t, "cancelled", r.Status)
	}
}

func TestPengingatSantriPindahKelasTidakDikirim(t *testing.T) {
	f := setupPengingat(t, "19:30")
	f.rencanakan(t)
	_, err := f.db.Exec(`UPDATE santri SET kelas_id = 2 WHERE id = 1`)
	require.NoError(t, err)
	_, err = f.db.Exec(`UPDATE santri SET cuti_mulai = ?, cuti_selesai = ? WHERE id = 2`, f.besok, f.besok)
	require.NoError(t, err)
	f.clock = f.wib(t, f.besok, "15:30")
	f.kirimSemua(t)
	require.Len(t, f.gw.delivered, 1)
	rows := f.baris(t)
	require.Equal(t, "cancelled", rows[0].Status)
	require.Contains(t, rows[0].LastError, "pindah kelas")
	require.Equal(t, "cancelled", rows[1].Status)
	require.Contains(t, rows[1].LastError, "cuti")
	require.Equal(t, "sent", rows[2].Status)
}

func TestPengingatLinkZoomTerbaru(t *testing.T) {
	f := setupPengingat(t, "19:30")
	f.rencanakan(t)
	_, err := f.db.Exec(`UPDATE kelas SET link_zoom = 'https://zoom.us/j/222' WHERE id = 1`)
	require.NoError(t, err)
	f.clock = f.wib(t, f.besok, "15:30")
	_, err = f.outbox.Tick(context.Background())
	require.NoError(t, err)
	require.Len(t, f.gw.delivered, 1)
	require.Contains(t, f.gw.delivered[0].Text, "https://zoom.us/j/222")

	_, err = f.db.Exec(`UPDATE kelas SET link_zoom = '' WHERE id = 1`)
	require.NoError(t, err)
	f.kirimSemua(t)
	require.Len(t, f.gw.delivered, 3)
	require.Contains(t, f.gw.delivered[1].Text, "(link ada di grup kelas)")
}

func TestPengingatBadalPakaiGuruPengganti(t *testing.T) {
	f := setupPengingat(t, "19:30")
	_, err := f.db.Exec(`UPDATE jadwal_pertemuan SET guru_pengganti_id = 2 WHERE id = ?`, f.jadwalID)
	require.NoError(t, err)
	f.rencanakan(t)
	f.clock = f.wib(t, f.besok, "15:30")
	f.kirimSemua(t)
	require.NotEmpty(t, f.gw.delivered)
	require.Contains(t, f.gw.delivered[0].Text, "Ustadzah Siti")
	require.NotContains(t, f.gw.delivered[0].Text, "Ustadz Ali")
}

func TestPengingatModePilot(t *testing.T) {
	f := setupPengingat(t, "19:30")
	f.tambahJadwal(t, 2, f.besok, "19:30")
	f.rencanakan(t)
	for _, r := range f.baris(t) {
		require.NotEqual(t, int64(5), r.SantriID, "kelas 2 is not in the pilot")
	}
	_, err := f.db.Exec(`UPDATE sapa_pengaturan SET pengingat_mode = 'semua'`)
	require.NoError(t, err)
	require.Equal(t, 1, f.rencanakan(t).Dibuat)

	_, err = f.db.Exec(`UPDATE sapa_pengaturan SET pengingat_mode = 'mati'`)
	require.NoError(t, err)
	f.clock = f.wib(t, f.besok, "15:30")
	f.kirimSemua(t)
	require.Empty(t, f.gw.delivered, "switching reminders off stops queued ones")
}

func TestPengingatDeviceDownExpired(t *testing.T) {
	f := setupPengingat(t, "19:30")
	f.gw.ready = false
	f.rencanakan(t)
	f.clock = f.wib(t, f.besok, "15:30")
	f.kirimSemua(t)
	f.clock = f.wib(t, f.besok, "18:31")
	f.outbox.deviceCekAt = time.Time{}
	_, err := f.outbox.Tick(context.Background())
	require.NoError(t, err)
	require.Zero(t, f.gw.calls)
	for _, r := range f.baris(t) {
		require.Equal(t, "expired", r.Status)
	}
}

// Too many reminders for one deadline to fit the gap: they start earlier.
func TestPengingatKapasitasMajukan(t *testing.T) {
	f := setupPengingat(t, "19:30")
	_, err := f.db.Exec(`UPDATE sapa_pengaturan SET jeda_max_detik = 7200`)
	require.NoError(t, err)
	f.rencanakan(t)
	for _, r := range f.baris(t) {
		require.True(t, r.NotBefore.Equal(f.wib(t, f.besok, "13:30")), r.NotBefore)
	}
}

func TestPengingatDataKurang(t *testing.T) {
	f := setupPengingat(t, "19:30")
	_, err := f.db.Exec(`UPDATE sapa_pengaturan SET pengingat_mode = 'semua'`)
	require.NoError(t, err)
	list, err := f.svc.DataKurang(context.Background())
	require.NoError(t, err)
	got := map[int64]string{}
	for _, d := range list {
		got[d.KelasID] = d.Alasan
	}
	require.Equal(t, "link_zoom_dan_jadwal_kosong", got[2])
	require.Equal(t, "jadwal_rutin_kosong", got[1])
}

func TestSimpanPengaturanPengingatValidasi(t *testing.T) {
	f := setupPengingat(t, "19:30")
	ctx := context.Background()
	bad := []models.PengingatPengaturan{
		{Mode: "kadang", JamSebelum: 4, BatasJam: 1},
		{Mode: "semua", JamSebelum: 1, BatasJam: 0},
		{Mode: "semua", JamSebelum: 9, BatasJam: 1},
		{Mode: "semua", JamSebelum: 4, BatasJam: 4},
		{Mode: "semua", JamSebelum: 3, BatasJam: 3},
		{Mode: "semua", JamSebelum: 4, BatasJam: -1},
	}
	for _, in := range bad {
		require.ErrorIs(t, f.svc.SimpanPengaturan(ctx, 1, in), ErrSapaInput, "%+v", in)
	}
	require.NoError(t, f.svc.SimpanPengaturan(ctx, 1, models.PengingatPengaturan{Mode: "semua", JamSebelum: 3, BatasJam: 0}))
	set, err := f.q.GetSapaPengaturan(ctx)
	require.NoError(t, err)
	require.Equal(t, "semua", set.PengingatMode)
	require.EqualValues(t, 3, set.PengingatJamSebelum)
	require.EqualValues(t, 0, set.PengingatBatasJam)
}

func TestTemplatePengingatWajibJam(t *testing.T) {
	f := setupPengingat(t, "19:30")
	ctx := context.Background()
	require.ErrorIs(t, f.svc.BuatTemplate(ctx, models.PengingatTemplateInput{Nama: "Tanpa jam", Isi: "Halo {panggilan}, kelas {kelas} {kapan}.", IsAktif: true}), ErrSapaInput)
	require.ErrorIs(t, f.svc.BuatTemplate(ctx, models.PengingatTemplateInput{Nama: "Variabel asing", Isi: "Halo {panggilan}, pukul {jam} {hobi}", IsAktif: true}), ErrSapaInput)
	require.ErrorIs(t, f.svc.BuatTemplate(ctx, models.PengingatTemplateInput{Nama: "", Isi: "pukul {jam}", IsAktif: true}), ErrSapaInput)
	require.NoError(t, f.svc.BuatTemplate(ctx, models.PengingatTemplateInput{Nama: "Baru", Isi: "{panggilan}, kelas {kelas} pukul {jam} WIB. {link_zoom}", IsAktif: true}))

	h, err := f.svc.Halaman(ctx)
	require.NoError(t, err)
	require.Len(t, h.Template, 4)
	require.Contains(t, h.Template[3].Pratinjau, "pukul 19.30 WIB")
	require.Equal(t, PengingatVariabel, h.Variabel)

	// The last active template cannot be switched off.
	for _, tpl := range h.Template[:3] {
		require.NoError(t, f.svc.UbahTemplate(ctx, tpl.ID, models.PengingatTemplateInput{Nama: tpl.Nama, Isi: tpl.Isi, IsAktif: false}))
	}
	last := h.Template[3]
	require.ErrorIs(t, f.svc.UbahTemplate(ctx, last.ID, models.PengingatTemplateInput{Nama: last.Nama, Isi: last.Isi, IsAktif: false}), ErrSapaInput)
	require.ErrorIs(t, f.svc.UbahTemplate(ctx, 9999, models.PengingatTemplateInput{Nama: "x", Isi: "{jam}", IsAktif: true}), ErrSapaTidakAda)
}

func TestHalamanPengingatRingkasan(t *testing.T) {
	f := setupPengingat(t, "19:30")
	ctx := context.Background()
	f.rencanakan(t)
	_, err := f.db.Exec(`UPDATE santri SET kelas_id = 2 WHERE id = 1`)
	require.NoError(t, err)
	f.clock = f.wib(t, f.besok, "15:30")
	f.kirimSemua(t)
	h, err := f.svc.Halaman(ctx)
	require.NoError(t, err)
	require.EqualValues(t, 2, h.Ringkasan.Terkirim)
	require.EqualValues(t, 1, h.Ringkasan.Batal)
	require.EqualValues(t, 0, h.Ringkasan.Dijadwalkan)
	require.Equal(t, "pilot", h.Pengaturan.Mode)
	require.Len(t, h.DataKurang, 1, "kelas A has no routine schedule")
}

// P-02/P-05: a santri who opted out gets no reminder, and one who opts out
// after the reminder was queued is skipped at send time.
func TestPengingatOptOut(t *testing.T) {
	f := setupPengingat(t, "19:30")
	_, err := f.db.Exec(`UPDATE santri SET pengingat_opt_out = 1 WHERE id = 1`)
	require.NoError(t, err)
	res := f.rencanakan(t)
	require.Equal(t, 2, res.Dibuat)
	_, err = f.db.Exec(`UPDATE santri SET pengingat_opt_out = 1 WHERE id = 2`)
	require.NoError(t, err)
	f.clock = f.wib(t, f.besok, "15:30")
	f.kirimSemua(t)
	require.Len(t, f.gw.delivered, 1)
	rows := f.baris(t)
	require.Equal(t, int64(2), rows[0].SantriID)
	require.Equal(t, "cancelled", rows[0].Status)
	require.Contains(t, rows[0].LastError, "tidak ingin menerima pengingat")
}

func TestRiwayatPengingatPerPertemuan(t *testing.T) {
	f := setupPengingat(t, "19:30")
	ctx := context.Background()
	f.rencanakan(t)
	_, err := f.db.Exec(`UPDATE santri SET kelas_id = 2 WHERE id = 1`)
	require.NoError(t, err)
	f.clock = f.wib(t, f.besok, "15:30")
	f.kirimSemua(t)

	r, err := f.svc.Riwayat(ctx, "")
	require.NoError(t, err)
	require.Equal(t, f.besok, r.Tanggal)
	require.Equal(t, 2, r.Jumlah.Terkirim)
	require.Equal(t, 1, r.Jumlah.Batal)
	require.False(t, r.Terpotong)
	require.Len(t, r.Pertemuan, 1)
	p := r.Pertemuan[0]
	require.Equal(t, f.jadwalID, p.JadwalID)
	require.Equal(t, "Kelas A", p.NamaKelas)
	require.Equal(t, f.besok, p.Tanggal)
	require.Equal(t, "19.30", p.Jam)
	require.Len(t, p.Pesan, 3)
	require.Equal(t, "Ahmad Satu", p.Pesan[0].SantriNama, "sorted by name")
	require.Equal(t, "batal", p.Pesan[0].Status)
	require.Equal(t, "santri pindah kelas", p.Pesan[0].Keterangan)
	require.Equal(t, "terkirim", p.Pesan[1].Status)
	require.Empty(t, p.Pesan[1].Keterangan)
	require.Contains(t, p.Pesan[1].Isi, "19.30")
	require.Regexp(t, `^15:3\d$`, p.Pesan[1].Waktu)

	kemarin, err := f.svc.Riwayat(ctx, f.clock.AddDate(0, 0, -1).Format("2006-01-02"))
	require.NoError(t, err)
	require.Empty(t, kemarin.Pertemuan)
	require.Zero(t, kemarin.Jumlah.Terkirim)

	_, err = f.svc.Riwayat(ctx, "06-12-2026")
	require.ErrorIs(t, err, ErrSapaInput)
}
