package services

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/maulanashalihin/laju-go/app/queries"
	"github.com/pressly/goose/v3"
	"github.com/stretchr/testify/require"
	_ "modernc.org/sqlite"
)

// fakeGowa emulates GOWA's idempotency: a key that was already delivered
// returns the stored result and is not delivered again.
type fakeGowa struct {
	ready     bool
	readyErr  error
	nextErr   error // returned once, then cleared
	nextState string
	byKey     map[string]GowaSendResult
	delivered []GowaSendRequest
	calls     int
	readyCall int
}

func newFakeGowa() *fakeGowa { return &fakeGowa{ready: true, byKey: map[string]GowaSendResult{}} }

func (f *fakeGowa) Send(_ context.Context, r GowaSendRequest) (GowaSendResult, error) {
	f.calls++
	if f.nextErr != nil {
		err := f.nextErr
		f.nextErr = nil
		return GowaSendResult{}, err
	}
	if res, ok := f.byKey[r.IdempotencyKey]; ok {
		return res, nil
	}
	state := "SENT"
	if f.nextState != "" {
		state, f.nextState = f.nextState, ""
	}
	res := GowaSendResult{State: state, RequestID: "req-" + r.IdempotencyKey}
	if state == "SENT" {
		res.MessageID = "msg-" + r.IdempotencyKey
		f.delivered = append(f.delivered, r)
	}
	f.byKey[r.IdempotencyKey] = res
	return res, nil
}

func (f *fakeGowa) RequestState(_ context.Context, id string) (GowaSendResult, error) {
	return GowaSendResult{}, errors.New("not used")
}

func (f *fakeGowa) DeviceReady(context.Context, string) (bool, error) {
	f.readyCall++
	return f.ready, f.readyErr
}

type akFixture struct {
	svc   *AdminKelasOutboxService
	q     *queries.Querier
	db    *sql.DB
	gw    *fakeGowa
	clock time.Time
	sent  []string // purposes whose Sent hook ran
	batal []string // "<purpose>:<status>"
}

func setupAK(t *testing.T) *akFixture {
	t.Helper()
	db, err := sql.Open("sqlite", ":memory:")
	require.NoError(t, err)
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = db.Close() })
	require.NoError(t, goose.SetDialect("sqlite"))
	require.NoError(t, goose.Up(db, filepath.Join("..", "..", "migrations")))
	f := &akFixture{q: queries.NewQuerier(db), db: db, gw: newFakeGowa(),
		clock: time.Date(2026, 12, 1, 10, 0, 0, 0, wib)}
	f.svc = NewAdminKelasOutboxService(f.q, f.gw)
	f.svc.now = func() time.Time { return f.clock }
	_, err = db.Exec(`UPDATE sapa_pengaturan SET jeda_min_detik = 20, jeda_max_detik = 20`)
	require.NoError(t, err)
	for _, p := range []string{"sapa", "pengingat_kelas", "balasan_admin"} {
		p := p
		f.svc.Daftar(p, AKHandler{
			Cek: func(context.Context, queries.WaOutbox) (AKCek, error) { return AKCek{Kirim: true}, nil },
			Sent: func(_ context.Context, _ *queries.Querier, row queries.WaOutbox, _ string) error {
				f.sent = append(f.sent, row.Purpose)
				return nil
			},
			Batal: func(_ context.Context, row queries.WaOutbox, status, _ string) error {
				f.batal = append(f.batal, row.Purpose+":"+status)
				return nil
			},
		})
	}
	return f
}

func (f *akFixture) enqueue(t *testing.T, purpose, key string, prioritas int64, batas *time.Time) int64 {
	t.Helper()
	id, baru, err := f.svc.Enqueue(context.Background(), nil, AKEnqueue{
		Purpose: purpose, ToPhone: "628123456789", Body: "Halo " + key, IdempotencyKey: key,
		Prioritas: prioritas, NotBefore: f.clock.Add(-time.Minute), KirimPalingLambat: batas,
	})
	require.NoError(t, err)
	require.True(t, baru)
	return id
}

func (f *akFixture) tick(t *testing.T) AKTickResult {
	t.Helper()
	res, err := f.svc.Tick(context.Background())
	require.NoError(t, err)
	return res
}

func (f *akFixture) status(t *testing.T, id int64) queries.WaOutbox {
	t.Helper()
	row, err := f.q.GetWaOutbox(context.Background(), id)
	require.NoError(t, err)
	return row
}

func (f *akFixture) advance(d time.Duration) {
	f.clock = f.clock.Add(d)
	f.svc.deviceCekAt = time.Time{} // drop the device cache
}

func TestAKSentRunsHookOnce(t *testing.T) {
	f := setupAK(t)
	id := f.enqueue(t, "sapa", "sapa:1", 60, nil)
	res := f.tick(t)
	require.Equal(t, 1, res.Sent)
	row := f.status(t, id)
	require.Equal(t, "sent", row.Status)
	require.Equal(t, "msg-sapa:1", row.WaMessageID)
	require.Equal(t, "req-sapa:1", row.RequestID)
	f.advance(time.Minute)
	f.tick(t)
	require.Len(t, f.gw.delivered, 1)
	require.Equal(t, []string{"sapa"}, f.sent)
	require.Equal(t, "admin-kelas", f.gw.delivered[0].DeviceID)
}

func TestAKPriorityOrder(t *testing.T) {
	f := setupAK(t)
	f.enqueue(t, "sapa", "sapa:1", 60, nil)
	f.enqueue(t, "pengingat_kelas", "pengingat:1", 20, nil)
	f.tick(t)
	require.Equal(t, "pengingat:1", f.gw.delivered[0].IdempotencyKey)
}

func TestAKEnqueueIdempotent(t *testing.T) {
	f := setupAK(t)
	id1 := f.enqueue(t, "sapa", "sapa:1", 60, nil)
	id2, baru, err := f.svc.Enqueue(context.Background(), nil, AKEnqueue{Purpose: "sapa", ToPhone: "628123456789", Body: "lain", IdempotencyKey: "sapa:1", Prioritas: 60, NotBefore: f.clock})
	require.NoError(t, err)
	require.False(t, baru)
	require.Equal(t, id1, id2)
	var n int
	require.NoError(t, f.db.QueryRow(`SELECT COUNT(*) FROM wa_outbox`).Scan(&n))
	require.Equal(t, 1, n)
}

func TestAKUncertainIsFinal(t *testing.T) {
	f := setupAK(t)
	id := f.enqueue(t, "sapa", "sapa:1", 60, nil)
	f.gw.nextState = "UNCERTAIN"
	f.tick(t)
	require.Equal(t, "uncertain", f.status(t, id).Status)
	for i := 0; i < 3; i++ {
		f.advance(5 * time.Minute)
		f.tick(t)
	}
	require.Equal(t, 1, f.gw.calls)
	require.Equal(t, []string{"sapa:uncertain"}, f.batal)
}

func TestAKNetworkErrorReplaysSameKeyOnce(t *testing.T) {
	f := setupAK(t)
	id := f.enqueue(t, "sapa", "sapa:1", 60, nil)
	f.gw.nextErr = errors.New("timeout")
	f.tick(t)
	require.Equal(t, "queued", f.status(t, id).Status)
	f.advance(3 * time.Minute)
	f.tick(t)
	require.Equal(t, "sent", f.status(t, id).Status)
	require.Len(t, f.gw.delivered, 1)
	require.Equal(t, "sapa:1", f.gw.delivered[0].IdempotencyKey)
}

func TestAKNetworkErrorGivesUpAsUncertain(t *testing.T) {
	f := setupAK(t)
	id := f.enqueue(t, "sapa", "sapa:1", 60, nil)
	for i := 0; i < akMaksPercobaan; i++ {
		f.gw.nextErr = errors.New("timeout")
		f.tick(t)
		f.advance(3 * time.Minute)
	}
	require.Equal(t, "uncertain", f.status(t, id).Status)
	f.tick(t)
	require.Empty(t, f.gw.delivered)
}

func TestAKStuckSendingReplaysSameKey(t *testing.T) {
	f := setupAK(t)
	id := f.enqueue(t, "sapa", "sapa:1", 60, nil)
	// The process died after GOWA delivered but before the result was stored.
	_, err := f.gw.Send(context.Background(), GowaSendRequest{IdempotencyKey: "sapa:1"})
	require.NoError(t, err)
	_, err = f.db.Exec(`UPDATE wa_outbox SET status = 'sending', updated_at = ? WHERE id = ?`, f.clock.Add(-11*time.Minute).UTC(), id)
	require.NoError(t, err)
	f.tick(t) // requeue
	f.advance(time.Minute)
	f.tick(t)
	require.Equal(t, "sent", f.status(t, id).Status)
	require.Len(t, f.gw.delivered, 1)
}

func TestAKDeviceDownPausesQueue(t *testing.T) {
	f := setupAK(t)
	batas := f.clock.Add(30 * time.Minute)
	pengingat := f.enqueue(t, "pengingat_kelas", "pengingat:1", 20, &batas)
	sapa := f.enqueue(t, "sapa", "sapa:1", 60, nil)
	f.gw.ready = false
	res := f.tick(t)
	require.Equal(t, 0, f.gw.calls)
	require.Contains(t, res.Note, "terputus")
	f.advance(31 * time.Minute)
	f.tick(t)
	require.Equal(t, "expired", f.status(t, pengingat).Status)
	require.Contains(t, f.batal, "pengingat_kelas:expired")
	f.gw.ready = true
	f.advance(time.Minute)
	f.tick(t)
	require.Equal(t, "sent", f.status(t, sapa).Status)
}

func TestAKSaklarDarurat(t *testing.T) {
	f := setupAK(t)
	f.enqueue(t, "sapa", "sapa:1", 60, nil)
	_, err := f.db.Exec(`UPDATE sapa_pengaturan SET kirim_aktif = 0`)
	require.NoError(t, err)
	res := f.tick(t)
	require.Equal(t, 0, f.gw.calls)
	require.Contains(t, res.Note, "darurat")
}

func TestAKKuotaKerasUntukPrioritasTinggi(t *testing.T) {
	f := setupAK(t)
	_, err := f.db.Exec(`UPDATE sapa_pengaturan SET kuota_harian_total = 1, kuota_harian_keras = 2`)
	require.NoError(t, err)
	f.enqueue(t, "sapa", "sapa:0", 60, nil)
	f.tick(t)
	f.advance(time.Minute)
	sapa := f.enqueue(t, "sapa", "sapa:1", 60, nil)
	pengingat := f.enqueue(t, "pengingat_kelas", "pengingat:1", 20, nil)
	f.tick(t)
	f.advance(time.Minute)
	f.tick(t)
	require.Equal(t, "sent", f.status(t, pengingat).Status)
	require.Equal(t, "queued", f.status(t, sapa).Status)
	p2 := f.enqueue(t, "pengingat_kelas", "pengingat:2", 20, nil)
	f.advance(time.Minute)
	f.tick(t)
	require.Equal(t, "queued", f.status(t, p2).Status)
}

func TestAKKuotaPerJam(t *testing.T) {
	f := setupAK(t)
	_, err := f.db.Exec(`UPDATE sapa_pengaturan SET kuota_per_jam = 1`)
	require.NoError(t, err)
	f.enqueue(t, "sapa", "sapa:1", 60, nil)
	f.enqueue(t, "sapa", "sapa:2", 60, nil)
	f.tick(t)
	f.advance(time.Minute)
	f.tick(t)
	require.Len(t, f.gw.delivered, 1)
	f.advance(time.Hour)
	f.tick(t)
	require.Len(t, f.gw.delivered, 2)
}

func TestAKJedaAntarPesan(t *testing.T) {
	f := setupAK(t)
	f.enqueue(t, "sapa", "sapa:1", 60, nil)
	f.enqueue(t, "sapa", "sapa:2", 60, nil)
	f.tick(t)
	f.clock = f.clock.Add(5 * time.Second)
	f.tick(t)
	require.Len(t, f.gw.delivered, 1)
	f.clock = f.clock.Add(20 * time.Second)
	f.tick(t)
	require.Len(t, f.gw.delivered, 2)
}

func TestAKCekBatal(t *testing.T) {
	f := setupAK(t)
	f.svc.Daftar("pengingat_kelas", AKHandler{
		Cek: func(context.Context, queries.WaOutbox) (AKCek, error) {
			return AKCek{Kirim: false, Alasan: "jadwal dibatalkan"}, nil
		},
		Batal: func(_ context.Context, row queries.WaOutbox, status, _ string) error {
			f.batal = append(f.batal, row.Purpose+":"+status)
			return nil
		},
	})
	id := f.enqueue(t, "pengingat_kelas", "pengingat:1", 20, nil)
	f.tick(t)
	row := f.status(t, id)
	require.Equal(t, "cancelled", row.Status)
	require.Equal(t, "jadwal dibatalkan", row.LastError)
	require.Equal(t, 0, f.gw.calls)
}

func TestAKCekMengubahIsi(t *testing.T) {
	f := setupAK(t)
	f.svc.Daftar("pengingat_kelas", AKHandler{Cek: func(context.Context, queries.WaOutbox) (AKCek, error) {
		return AKCek{Kirim: true, Body: "isi terbaru"}, nil
	}})
	f.enqueue(t, "pengingat_kelas", "pengingat:1", 20, nil)
	f.tick(t)
	require.Equal(t, "isi terbaru", f.gw.delivered[0].Text)
}

func TestAKRetryableRequeuesSameKey(t *testing.T) {
	f := setupAK(t)
	id := f.enqueue(t, "sapa", "sapa:1", 60, nil)
	f.gw.nextErr = &GowaAPIError{Status: 503, Code: "DEVICE_NOT_CONNECTED", Retryable: true}
	f.tick(t)
	require.Equal(t, "queued", f.status(t, id).Status)
	f.advance(3 * time.Minute)
	f.tick(t)
	require.Equal(t, "sent", f.status(t, id).Status)
	require.Equal(t, "sapa:1", f.gw.delivered[0].IdempotencyKey)
}

func TestAKPermanentErrorFails(t *testing.T) {
	f := setupAK(t)
	id := f.enqueue(t, "sapa", "sapa:1", 60, nil)
	f.gw.nextErr = &GowaAPIError{Status: 400, Code: "INVALID_RECIPIENT", Permanent: true}
	f.tick(t)
	require.Equal(t, "failed", f.status(t, id).Status)
	require.Equal(t, []string{"sapa:failed"}, f.batal)
}

func TestAKUjiPerJenis(t *testing.T) {
	f := setupAK(t)
	_, err := f.db.Exec(`UPDATE sapa_pengaturan SET no_uji = '628999000111', uji_pengingat = 1, uji_sapa = 0`)
	require.NoError(t, err)
	p := f.enqueue(t, "pengingat_kelas", "pengingat:1", 20, nil)
	s := f.enqueue(t, "sapa", "sapa:1", 60, nil)
	f.tick(t)
	f.advance(time.Minute)
	f.tick(t)
	require.Equal(t, "628999000111", f.gw.delivered[0].Phone)
	require.Equal(t, "pengingat:1:uji", f.gw.delivered[0].IdempotencyKey)
	require.Equal(t, int64(1), f.status(t, p).Uji)
	require.Equal(t, "628123456789", f.gw.delivered[1].Phone)
	require.Equal(t, int64(0), f.status(t, s).Uji)
}

func TestAKKirimSekarangTanpaJeda(t *testing.T) {
	f := setupAK(t)
	f.enqueue(t, "sapa", "sapa:1", 60, nil)
	f.tick(t)
	id, _, err := f.svc.Enqueue(context.Background(), nil, AKEnqueue{Purpose: "balasan_admin", ToPhone: "628123456789", Body: "Wa'alaikumsalam", IdempotencyKey: "balas:abc", Prioritas: 10, NotBefore: f.clock})
	require.NoError(t, err)
	row, err := f.svc.KirimSekarang(context.Background(), id)
	require.NoError(t, err)
	require.Equal(t, "sent", row.Status)
	require.Len(t, f.gw.delivered, 2)
}

func TestCSChannelUntouched(t *testing.T) {
	f := setupAK(t)
	_, err := f.db.Exec(`INSERT INTO wa_outbox (purpose, channel, to_chat_id, body, not_before, status) VALUES ('followup','bridge_cs','628111@s.whatsapp.net','x',?, 'queued')`, f.clock.Add(-time.Hour).UTC())
	require.NoError(t, err)
	f.tick(t)
	require.Equal(t, 0, f.gw.calls)
	var st string
	require.NoError(t, f.db.QueryRow(`SELECT status FROM wa_outbox WHERE channel = 'bridge_cs'`).Scan(&st))
	require.Equal(t, "queued", st)
}

// F-14: Todo warns 14 days before the API key expires.
func TestAKPeringatanKeyKedaluwarsa(t *testing.T) {
	f := setupAK(t)
	ctx := context.Background()
	for _, c := range []struct {
		tgl, ada string
	}{
		{"2026-12-21", ""},
		{"2026-12-15", "14 hari"},
		{"2026-12-01", "hari ini"},
		{"2026-11-30", "sudah kedaluwarsa"},
	} {
		_, err := f.db.Exec(`UPDATE sapa_pengaturan SET api_key_kedaluwarsa = ?`, c.tgl)
		require.NoError(t, err)
		st, err := f.svc.Status(ctx)
		require.NoError(t, err)
		if c.ada == "" {
			require.Empty(t, st.PeringatanKey, c.tgl)
		} else {
			require.Contains(t, st.PeringatanKey, c.ada, c.tgl)
		}
	}
}

// F-14: a 401 from GOWA means the key was rejected and nothing was sent: the
// message stays queued, sending is held, and Todo shows the warning.
func TestAKKeyDitolak401(t *testing.T) {
	f := setupAK(t)
	ctx := context.Background()
	id := f.enqueue(t, "pengingat_kelas", "pengingat:1", 20, nil)
	f.gw.nextErr = &GowaAPIError{Status: 401, Code: "INVALID_API_KEY", Permanent: true}
	f.tick(t)
	require.Equal(t, "queued", f.status(t, id).Status)
	st, err := f.svc.Status(ctx)
	require.NoError(t, err)
	require.Contains(t, st.PeringatanKey, "ditolak")
	calls := f.gw.calls
	f.clock = f.clock.Add(30 * time.Second)
	f.tick(t)
	require.Equal(t, calls, f.gw.calls, "held until the next key check")

	// The device check answers 401 too while the key is wrong.
	f.gw.readyErr = &GowaAPIError{Status: 401, Code: "INVALID_API_KEY", Permanent: true}
	f.advance(3 * time.Minute)
	f.tick(t)
	st, err = f.svc.Status(ctx)
	require.NoError(t, err)
	require.Contains(t, st.PeringatanKey, "ditolak")
	require.Equal(t, "queued", f.status(t, id).Status)

	// Key replaced: the check passes, the warning clears and the queue moves.
	f.gw.readyErr = nil
	f.advance(3 * time.Minute)
	f.tick(t)
	require.Equal(t, "sent", f.status(t, id).Status)
	st, err = f.svc.Status(ctx)
	require.NoError(t, err)
	require.Empty(t, st.PeringatanKey)
}
