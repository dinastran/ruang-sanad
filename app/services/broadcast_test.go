package services

import (
	"context"
	"database/sql"
	"errors"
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

// fakeBroadcastGowa records sends; no request leaves the test.
type fakeBroadcastGowa struct {
	ready   bool
	nextErr error
	texts   []GowaSendRequest
	media   []GowaMediaRequest
	byKey   map[string]GowaSendResult
}

func newFakeBroadcastGowa() *fakeBroadcastGowa {
	return &fakeBroadcastGowa{ready: true, byKey: map[string]GowaSendResult{}}
}

func (f *fakeBroadcastGowa) Send(_ context.Context, r GowaSendRequest) (GowaSendResult, error) {
	if f.nextErr != nil {
		err := f.nextErr
		f.nextErr = nil
		return GowaSendResult{}, err
	}
	if res, ok := f.byKey[r.IdempotencyKey]; ok {
		return res, nil
	}
	f.texts = append(f.texts, r)
	res := GowaSendResult{State: "SENT", RequestID: "req-" + r.IdempotencyKey, MessageID: "msg-" + r.IdempotencyKey}
	f.byKey[r.IdempotencyKey] = res
	return res, nil
}

func (f *fakeBroadcastGowa) SendMedia(_ context.Context, r GowaMediaRequest) (GowaSendResult, error) {
	if f.nextErr != nil {
		err := f.nextErr
		f.nextErr = nil
		return GowaSendResult{}, err
	}
	f.media = append(f.media, r)
	return GowaSendResult{State: "SENT", MessageID: "m"}, nil
}

func (f *fakeBroadcastGowa) RequestState(context.Context, string) (GowaSendResult, error) {
	return GowaSendResult{State: "SENT", MessageID: "m"}, nil
}

func (f *fakeBroadcastGowa) DeviceReady(context.Context, string) (bool, error) { return f.ready, nil }

type bcFixture struct {
	svc   *BroadcastService
	db    *sql.DB
	q     *queries.Querier
	gw    *fakeBroadcastGowa
	clock time.Time
}

func setupBroadcast(t *testing.T) *bcFixture {
	t.Helper()
	db, err := sql.Open("sqlite", ":memory:")
	require.NoError(t, err)
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = db.Close() })
	require.NoError(t, goose.SetDialect("sqlite"))
	require.NoError(t, goose.Up(db, filepath.Join("..", "..", "migrations")))
	f := &bcFixture{db: db, q: queries.NewQuerier(db), gw: newFakeBroadcastGowa(), clock: time.Date(2026, 12, 14, 10, 0, 0, 0, wib)}
	f.svc = NewBroadcastService(f.q, t.TempDir(), []BroadcastDevice{{ID: "cs-ai", Label: "CS AI", Gateway: f.gw}})
	f.svc.SetClock(func() time.Time { return f.clock })
	f.svc.SetRandom(func(n int64) int64 { return n - 1 }) // jeda = maksimal, varian terakhir
	return f
}

func (f *bcFixture) exec(t *testing.T, q string, args ...any) int64 {
	t.Helper()
	res, err := f.db.Exec(q, args...)
	require.NoError(t, err)
	id, _ := res.LastInsertId()
	return id
}

func (f *bcFixture) buat(t *testing.T, in models.BroadcastInput) int64 {
	t.Helper()
	if in.Judul == "" {
		in.Judul = "Info kelas"
	}
	if in.DeviceID == "" {
		in.DeviceID = "cs-ai"
	}
	id, err := f.svc.Buat(context.Background(), in, 0)
	require.NoError(t, err)
	return id
}

func (f *bcFixture) penerima(t *testing.T, id int64) []queries.BroadcastPenerima {
	t.Helper()
	rows, _, err := f.q.ListBroadcastPenerima(context.Background(), id, queries.BroadcastPenerimaFilter{}, 100, 0)
	require.NoError(t, err)
	return rows
}

// tickSampai runs the worker every second until the end time.
func (f *bcFixture) tickSampai(t *testing.T, end time.Time) {
	t.Helper()
	for !f.clock.After(end) {
		require.NoError(t, f.svc.Tick(context.Background()))
		f.clock = f.clock.Add(time.Second)
	}
}

func TestParseBroadcastDevices(t *testing.T) {
	got := ParseBroadcastDevices(" cs-ai|CS AI=k1 , admin-kelas=k2\nrusak, =k3, cs-ai=dobel")
	require.Equal(t, []BroadcastDeviceKonfig{{ID: "cs-ai", Label: "CS AI", Key: "k1"}, {ID: "admin-kelas", Label: "admin-kelas", Key: "k2"}}, got)
}

func TestRenderBroadcast(t *testing.T) {
	require.Equal(t, "Assalamu'alaikum Kak Siti Aminah, info Tahsin\n\nBalas STOP", renderBroadcast("Assalamu'alaikum Kak {nama}, info {program}", "Siti Aminah 🌸 123", "Tahsin", "Balas STOP"))
	require.Equal(t, "Halo Kak, info Ruang Sanad", renderBroadcast("Halo Kak {nama}, info {program}", "  ", "", ""))
	require.Equal(t, "Halo Kak", renderBroadcast("Halo {nama}", "", "", ""))
}

func TestBroadcastPenerimaDanJadwal(t *testing.T) {
	f := setupBroadcast(t)
	ctx := context.Background()
	f.exec(t, `INSERT INTO leads (wa_chat_id, phone, nama, jenis_kelamin) VALUES ('628111100001@s.whatsapp.net', '', 'Budi Santoso', 'L')`)
	f.exec(t, `INSERT INTO leads (wa_chat_id, phone, wa_name) VALUES ('123@lid', '', 'Tanpa Nomor')`)
	f.exec(t, `INSERT INTO leads (wa_chat_id, phone, nama, followup_permission) VALUES ('628222200002@s.whatsapp.net', '628222200002', 'Tolak', 'no')`)
	f.exec(t, `INSERT INTO leads (wa_chat_id, phone, nama, spam_at) VALUES ('628333300003@s.whatsapp.net', '628333300003', 'Spam', ?)`, f.clock.UTC())
	f.exec(t, `INSERT INTO leads (wa_chat_id, phone, nama) VALUES ('628444400004@s.whatsapp.net', '0844 4400-004', 'Dobel Lead')`)
	f.exec(t, `INSERT INTO leads (wa_chat_id, phone, nama) VALUES ('628555500005@s.whatsapp.net', '628555500005', 'Opt Out')`)
	f.exec(t, `INSERT INTO santri (nama, status, no_wa) VALUES ('Dobel Santri', 'aktif', '+62 844 4400 004')`)
	f.exec(t, `INSERT INTO santri (nama, status, no_wa) VALUES ('Santri Nonaktif', 'nonaktif', '628666600006')`)
	f.exec(t, `INSERT INTO santri (nama, status, no_wa) VALUES ('Santri Tolak', 'aktif', '628222200002')`)
	require.NoError(t, f.svc.TambahOptout(ctx, "0855 5500 005", "minta", 0))

	filter := models.BroadcastFilter{Lead: models.BroadcastLeadFilter{Aktif: true}, Santri: models.BroadcastSantriFilter{Aktif: true, Status: []string{"aktif"}}}
	p, err := f.svc.Pratinjau(ctx, filter, 0)
	require.NoError(t, err)
	require.Equal(t, 2, p.Total, "Budi + Dobel Santri")
	require.Equal(t, 1, p.Dobel)
	require.Equal(t, 2, p.Optout, "Santri Tolak (nomor lead yang menolak) + opt-out manual")
	require.Equal(t, 1, p.TanpaNomor)
	require.Equal(t, map[string]int{"lead": 1, "santri": 1, "peserta": 0}, p.PerJenis)

	id := f.buat(t, models.BroadcastInput{Varian: []string{"A {nama}", "B {nama}"}, Filter: filter, SertakanStop: true})
	n, err := f.svc.Jadwalkan(ctx, id, 0, false)
	require.NoError(t, err)
	require.Equal(t, 2, n)
	rows := f.penerima(t, id)
	require.Len(t, rows, 2)
	require.NotEqual(t, rows[0].VarianKe, rows[1].VarianKe, "variasi berurutan tidak boleh sama")
	for _, r := range rows {
		require.True(t, strings.HasSuffix(r.Isi, "Balas STOP bila tidak ingin menerima info seperti ini lagi."), r.Isi)
		require.Equal(t, "antre", r.Status)
	}
	_, err = f.svc.Jadwalkan(ctx, id, 0, false)
	require.ErrorIs(t, err, ErrBroadcastStatus)

	kosong := f.buat(t, models.BroadcastInput{Varian: []string{"x"}, Filter: models.BroadcastFilter{Peserta: models.BroadcastPesertaFilter{Aktif: true}}})
	_, err = f.svc.Jadwalkan(ctx, kosong, 0, false)
	require.ErrorIs(t, err, ErrBroadcastKosong)

	_, err = f.svc.Buat(ctx, models.BroadcastInput{Judul: "x", DeviceID: "tidak-ada", Varian: []string{"x"}, Filter: filter}, 0)
	require.ErrorIs(t, err, ErrBroadcastNoDevice)
}

func TestBroadcastWorkerJedaAcakDanBatas(t *testing.T) {
	f := setupBroadcast(t)
	ctx := context.Background()
	for _, p := range []string{"6281000001", "6281000002", "6281000003", "6281000004"} {
		f.exec(t, `INSERT INTO leads (wa_chat_id, phone, nama) VALUES (?, ?, 'Lead')`, p+"@s.whatsapp.net", p)
	}
	_, err := f.db.Exec(`UPDATE broadcast_pengaturan SET batas_harian = 3`)
	require.NoError(t, err)
	id := f.buat(t, models.BroadcastInput{Varian: []string{"Halo {nama}"}, Filter: models.BroadcastFilter{Lead: models.BroadcastLeadFilter{Aktif: true}}})
	_, err = f.svc.Jadwalkan(ctx, id, 0, false)
	require.NoError(t, err)

	f.tickSampai(t, f.clock.Add(15*time.Minute))
	require.Len(t, f.gw.texts, 3, "batas harian 3 pesan per nomor")
	rows := f.penerima(t, id)
	var kirim []time.Time
	for _, r := range rows {
		if r.Status == "terkirim" {
			kirim = append(kirim, r.DicobaAt.Time)
		}
	}
	require.Len(t, kirim, 3)
	for i := 1; i < len(kirim); i++ {
		require.GreaterOrEqual(t, kirim[i].Sub(kirim[i-1]), 180*time.Second, "jeda acak (di tes = maksimal 180 dtk)")
	}
	require.NotEqual(t, 0, kirim[0].Second(), "pesan pertama tidak jatuh di detik ke-0")
	keys := map[string]bool{}
	for _, r := range f.gw.texts {
		require.False(t, keys[r.IdempotencyKey])
		keys[r.IdempotencyKey] = true
	}

	// Besok pukul 07.59 belum boleh kirim; setelah jam buka sisa 1 pesan terkirim.
	f.clock = time.Date(2026, 12, 15, 7, 59, 0, 0, wib)
	f.tickSampai(t, time.Date(2026, 12, 15, 7, 59, 59, 0, wib))
	require.Len(t, f.gw.texts, 3)
	f.tickSampai(t, time.Date(2026, 12, 15, 8, 5, 0, 0, wib))
	require.Len(t, f.gw.texts, 4)
	d, err := f.svc.Detail(ctx, id)
	require.NoError(t, err)
	require.Equal(t, "selesai", d.Status)

	var n int
	require.NoError(t, f.db.QueryRow(`SELECT COUNT(*) FROM lead_events WHERE type = 'broadcast.sent'`).Scan(&n))
	require.Equal(t, 4, n, "kiriman tercatat di timeline lead")
}

func TestBroadcastJadwalJedaBatal(t *testing.T) {
	f := setupBroadcast(t)
	ctx := context.Background()
	f.exec(t, `INSERT INTO leads (wa_chat_id, phone, nama) VALUES ('628100000001@s.whatsapp.net', '628100000001', 'A')`)
	f.exec(t, `INSERT INTO leads (wa_chat_id, phone, nama) VALUES ('628100000002@s.whatsapp.net', '628100000002', 'B')`)
	id := f.buat(t, models.BroadcastInput{Varian: []string{"Halo"}, Filter: models.BroadcastFilter{Lead: models.BroadcastLeadFilter{Aktif: true}}, MulaiAt: "2026-12-14T13:00"})
	_, err := f.svc.Jadwalkan(ctx, id, 0, false)
	require.NoError(t, err)
	f.tickSampai(t, f.clock.Add(10*time.Minute))
	require.Empty(t, f.gw.texts, "belum waktunya")

	f.clock = time.Date(2026, 12, 14, 13, 0, 0, 0, wib)
	f.tickSampai(t, f.clock.Add(time.Minute))
	require.Len(t, f.gw.texts, 1)
	require.NoError(t, f.svc.Jeda(ctx, id))
	f.tickSampai(t, f.clock.Add(10*time.Minute))
	require.Len(t, f.gw.texts, 1, "dijeda")
	require.NoError(t, f.svc.Batalkan(ctx, id))
	d, err := f.svc.Detail(ctx, id)
	require.NoError(t, err)
	require.Equal(t, "dibatalkan", d.Status)
	require.Equal(t, int64(1), d.PerStatus["dibatalkan"])
}

func TestBroadcastStopDanBalasan(t *testing.T) {
	f := setupBroadcast(t)
	ctx := context.Background()
	f.exec(t, `INSERT INTO leads (wa_chat_id, phone, nama) VALUES ('628100000001@s.whatsapp.net', '628100000001', 'A')`)
	f.exec(t, `INSERT INTO leads (wa_chat_id, phone, nama) VALUES ('628100000002@s.whatsapp.net', '628100000002', 'B')`)
	_, err := f.db.Exec(`UPDATE broadcast_pengaturan SET jeda_min_detik = 600, jeda_max_detik = 600`)
	require.NoError(t, err)
	id := f.buat(t, models.BroadcastInput{Varian: []string{"Halo"}, Filter: models.BroadcastFilter{Lead: models.BroadcastLeadFilter{Aktif: true}}})
	_, err = f.svc.Jadwalkan(ctx, id, 0, false)
	require.NoError(t, err)
	f.tickSampai(t, f.clock.Add(2*time.Minute))
	require.Len(t, f.gw.texts, 1)
	sudah := f.gw.texts[0].Phone
	belum := "628100000001"
	if sudah == belum {
		belum = "628100000002"
	}
	f.clock = f.clock.Add(time.Minute)
	stop, err := f.svc.CatatBalasan(ctx, "0"+strings.TrimPrefix(sudah, "62"), "Terima kasih", f.clock)
	require.NoError(t, err)
	require.False(t, stop)
	stop, err = f.svc.CatatBalasan(ctx, belum, "STOP", f.clock)
	require.NoError(t, err)
	require.True(t, stop)
	f.tickSampai(t, f.clock.Add(15*time.Minute))
	require.Len(t, f.gw.texts, 1, "nomor yang STOP dilewati")
	per, dibalas, err := f.q.CountBroadcastPenerimaStatus(ctx, id)
	require.NoError(t, err)
	require.Equal(t, int64(1), per["dilewati"])
	require.Equal(t, int64(1), dibalas)

	// Broadcast berikutnya tidak menyertakan nomor yang STOP; nomor yang
	// baru menerima broadcast dikecualikan bila diminta.
	p, err := f.svc.Pratinjau(ctx, models.BroadcastFilter{Lead: models.BroadcastLeadFilter{Aktif: true}}, 7)
	require.NoError(t, err)
	require.Equal(t, 0, p.Total)
	require.Equal(t, 1, p.Optout)
	require.Equal(t, 1, p.BaruDikirim)
}

func TestBroadcastHasilTidakPasti(t *testing.T) {
	f := setupBroadcast(t)
	ctx := context.Background()
	f.exec(t, `INSERT INTO leads (wa_chat_id, phone, nama) VALUES ('628100000001@s.whatsapp.net', '628100000001', 'A')`)
	id := f.buat(t, models.BroadcastInput{Varian: []string{"Halo"}, Filter: models.BroadcastFilter{Lead: models.BroadcastLeadFilter{Aktif: true}}})
	_, err := f.svc.Jadwalkan(ctx, id, 0, false)
	require.NoError(t, err)
	f.gw.nextErr = errors.New("timeout")
	f.tickSampai(t, f.clock.Add(2*time.Minute))
	require.Empty(t, f.gw.texts)
	rows := f.penerima(t, id)
	require.Equal(t, "antre", rows[0].Status)
	key := rows[0].Kunci
	require.NotEmpty(t, key)
	f.tickSampai(t, f.clock.Add(4*time.Minute))
	require.Len(t, f.gw.texts, 1)
	require.Equal(t, key, f.gw.texts[0].IdempotencyKey, "dicoba ulang dengan kunci yang sama")

	// Kirim ulang yang gagal permanen memakai kunci baru.
	f.exec(t, `INSERT INTO leads (wa_chat_id, phone, nama) VALUES ('628100000002@s.whatsapp.net', '628100000002', 'B')`)
	id2 := f.buat(t, models.BroadcastInput{Varian: []string{"Halo lagi"}, Filter: models.BroadcastFilter{Lead: models.BroadcastLeadFilter{Aktif: true}}})
	_, err = f.svc.Jadwalkan(ctx, id2, 0, false)
	require.NoError(t, err)
	f.gw.nextErr = &GowaAPIError{Status: 400, Code: "INVALID_RECIPIENT", Permanent: true}
	f.tickSampai(t, f.clock.Add(4*time.Minute))
	per, _, err := f.q.CountBroadcastPenerimaStatus(ctx, id2)
	require.NoError(t, err)
	require.Equal(t, int64(1), per["gagal"])
	require.Equal(t, int64(1), per["terkirim"])
	n, err := f.svc.KirimUlangGagal(ctx, id2)
	require.NoError(t, err)
	require.Equal(t, int64(1), n)
	f.tickSampai(t, f.clock.Add(4*time.Minute))
	per, _, err = f.q.CountBroadcastPenerimaStatus(ctx, id2)
	require.NoError(t, err)
	require.Equal(t, int64(2), per["terkirim"])
}

func TestBroadcastMedia(t *testing.T) {
	f := setupBroadcast(t)
	ctx := context.Background()
	f.exec(t, `INSERT INTO leads (wa_chat_id, phone, nama) VALUES ('628100000001@s.whatsapp.net', '628100000001', 'A')`)
	id := f.buat(t, models.BroadcastInput{Varian: []string{"Brosur {nama}"}, Filter: models.BroadcastFilter{Lead: models.BroadcastLeadFilter{Aktif: true}}})
	png := append([]byte("\x89PNG\r\n\x1a\n"), make([]byte, 64)...)
	require.ErrorIs(t, f.svc.SimpanMedia(ctx, id, "brosur.png", []byte("bukan gambar")), ErrBroadcastInvalid)
	require.ErrorIs(t, f.svc.SimpanMedia(ctx, id, "skrip.exe", png), ErrBroadcastInvalid)
	require.NoError(t, f.svc.SimpanMedia(ctx, id, "../Brosur Desember.png", png))
	d, err := f.svc.Detail(ctx, id)
	require.NoError(t, err)
	require.Equal(t, "gambar", d.MediaJenis)
	require.Equal(t, "Brosur Desember.png", d.MediaNama)
	_, err = f.svc.Jadwalkan(ctx, id, 0, false)
	require.NoError(t, err)
	f.gw.nextErr = &GowaAPIError{Status: 502}
	f.tickSampai(t, f.clock.Add(2*time.Minute))
	rows := f.penerima(t, id)
	require.Equal(t, "tidak_pasti", rows[0].Status, "media tidak idempoten: jangan kirim ulang otomatis")
	require.Empty(t, f.gw.media)
}

func TestBroadcastFilterTanggalLeadMasuk(t *testing.T) {
	f := setupBroadcast(t)
	ctx := context.Background()
	// created_at is UTC as written by CURRENT_TIMESTAMP; 20 Des WIB = 19 Des 17:00 UTC sampai 20 Des 17:00 UTC.
	f.exec(t, `INSERT INTO leads (wa_chat_id, phone, nama, created_at) VALUES ('628100000001@s.whatsapp.net', '628100000001', 'Malam 19', '2026-12-19 16:59:59')`)
	f.exec(t, `INSERT INTO leads (wa_chat_id, phone, nama, created_at) VALUES ('628100000002@s.whatsapp.net', '628100000002', 'Awal 20', '2026-12-19 17:00:00')`)
	f.exec(t, `INSERT INTO leads (wa_chat_id, phone, nama, created_at) VALUES ('628100000003@s.whatsapp.net', '628100000003', 'Akhir 20', '2026-12-20 16:59:59')`)
	f.exec(t, `INSERT INTO leads (wa_chat_id, phone, nama, created_at) VALUES ('628100000004@s.whatsapp.net', '628100000004', 'Awal 21', '2026-12-20 17:00:00')`)

	hitung := func(dari, sampai string) int {
		t.Helper()
		p, err := f.svc.Pratinjau(ctx, models.BroadcastFilter{Lead: models.BroadcastLeadFilter{Aktif: true, MasukDari: dari, MasukSampai: sampai}}, 0)
		require.NoError(t, err)
		return p.Total
	}
	require.Equal(t, 2, hitung("2026-12-20", "2026-12-20"), "hanya lead yang masuk 20 Des WIB")
	require.Equal(t, 3, hitung("2026-12-20", ""), "mulai 20 Des tanpa batas akhir")
	require.Equal(t, 1, hitung("", "2026-12-19"), "sampai 19 Des")
	require.Equal(t, 4, hitung("", ""))

	_, err := f.svc.Pratinjau(ctx, models.BroadcastFilter{Lead: models.BroadcastLeadFilter{Aktif: true, MasukDari: "2026-12-21", MasukSampai: "2026-12-20"}}, 0)
	require.ErrorIs(t, err, ErrBroadcastInvalid)
	_, err = f.svc.Pratinjau(ctx, models.BroadcastFilter{Lead: models.BroadcastLeadFilter{Aktif: true, MasukDari: "20-12-2026"}}, 0)
	require.ErrorIs(t, err, ErrBroadcastInvalid)
}

// Leads from the CS chat and the registration form are saved with a Go
// time.Time, which the driver stores as "2026-12-20 03:00:00 +0000 UTC".
// SQLite's datetime() cannot read that, so the date filter matched no lead.
func TestBroadcastFilterTanggalLeadMasukDitulisDriver(t *testing.T) {
	f := setupBroadcast(t)
	ctx := context.Background()
	for i, at := range []time.Time{
		time.Date(2026, 12, 19, 23, 59, 59, 0, wib),
		time.Date(2026, 12, 20, 0, 0, 0, 0, wib),
		time.Date(2026, 12, 20, 23, 59, 59, 0, wib),
		time.Date(2026, 12, 21, 0, 0, 0, 0, wib),
	} {
		phone := fmt.Sprintf("62810000000%d", i+1)
		_, err := f.q.CreateLead(ctx, queries.CreateLeadParams{WaChatID: phone + "@s.whatsapp.net", Phone: phone, CreatedAt: at.UTC(), UpdatedAt: at.UTC()})
		require.NoError(t, err)
	}
	var raw string
	require.NoError(t, f.db.QueryRow(`SELECT CAST(created_at AS TEXT) FROM leads ORDER BY id LIMIT 1`).Scan(&raw))
	require.Contains(t, raw, "+0000 UTC", "precondition: driver format")

	for _, c := range []struct {
		dari, sampai string
		mau          []string
	}{
		{"2026-12-20", "2026-12-20", []string{"628100000002", "628100000003"}},
		{"2026-12-20", "", []string{"628100000002", "628100000003", "628100000004"}},
		{"", "2026-12-19", []string{"628100000001"}},
	} {
		p, err := f.svc.Pratinjau(ctx, models.BroadcastFilter{Lead: models.BroadcastLeadFilter{Aktif: true, MasukDari: c.dari, MasukSampai: c.sampai}}, 0)
		require.NoError(t, err)
		got := []string{}
		for _, k := range p.Penerima {
			got = append(got, k.Phone)
		}
		require.Equal(t, c.mau, got, "%s s.d. %s", c.dari, c.sampai)
	}
}
