package services

import (
	"context"
	"errors"
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/maulanashalihin/laju-go/app/queries"
	"github.com/stretchr/testify/require"
)

// I-1: a row that may already have reached WhatsApp must never end as expired.
func TestAKStuckPastDeadlineBecomesUncertain(t *testing.T) {
	f := setupAK(t)
	batas := f.clock.Add(5 * time.Minute)
	id := f.enqueue(t, "sapa", "sapa:1", 60, &batas)
	_, err := f.db.Exec(`UPDATE wa_outbox SET status = 'sending', attempts = 1, updated_at = ? WHERE id = ?`, f.clock.Add(-11*time.Minute).UTC(), id)
	require.NoError(t, err)
	f.advance(6 * time.Minute)
	f.tick(t)
	require.Equal(t, "uncertain", f.status(t, id).Status)
	require.Contains(t, f.batal, "sapa:uncertain")
	require.NotContains(t, f.batal, "sapa:expired")
	require.Equal(t, 0, f.gw.calls)
}

// A reminder in the same state expires instead (F-07a): see
// TestAKUncertainPengingatLewatBatasJadiExpired.
func TestAKNetworkErrorPastDeadlineBecomesUncertain(t *testing.T) {
	f := setupAK(t)
	batas := f.clock.Add(time.Minute)
	id := f.enqueue(t, "sapa", "sapa:1:1", 60, &batas)
	f.gw.nextErr = errors.New("timeout")
	f.tick(t)
	f.advance(3 * time.Minute)
	f.tick(t)
	require.Equal(t, "uncertain", f.status(t, id).Status)
}

func TestAKNeverAttemptedPastDeadlineExpires(t *testing.T) {
	f := setupAK(t)
	batas := f.clock.Add(time.Minute)
	id := f.enqueue(t, "pengingat_kelas", "pengingat:1", 20, &batas)
	f.gw.nextErr = &GowaAPIError{Status: http.StatusTooManyRequests, Retryable: true}
	f.tick(t)
	f.advance(3 * time.Minute)
	f.tick(t)
	require.Equal(t, "expired", f.status(t, id).Status)
}

// I-2: a replay sends the body of the first attempt, so GOWA's fingerprint matches.
func TestAKReplayKeepsFirstBody(t *testing.T) {
	f := setupAK(t)
	isi := "link lama"
	f.svc.Daftar("pengingat_kelas", AKHandler{Cek: func(context.Context, queries.WaOutbox) (AKCek, error) {
		return AKCek{Kirim: true, Body: isi}, nil
	}})
	id := f.enqueue(t, "pengingat_kelas", "pengingat:1", 20, nil)
	f.gw.nextErr = errors.New("timeout")
	f.tick(t)
	isi = "link baru"
	f.advance(3 * time.Minute)
	f.tick(t)
	require.Equal(t, "sent", f.status(t, id).Status)
	require.Equal(t, "link lama", f.gw.delivered[0].Text)
}

func TestAKIdempotencyConflictIsUncertain(t *testing.T) {
	f := setupAK(t)
	id := f.enqueue(t, "sapa", "sapa:1", 60, nil)
	f.gw.nextErr = gowaAPIErr(http.StatusConflict, gowaAPIBody{Error: "IDEMPOTENCY_CONFLICT"})
	f.tick(t)
	require.Equal(t, "uncertain", f.status(t, id).Status)
}

// I-3: only a definite refusal counts as "not sent".
func TestGowaAPIErrAmbiguous5xx(t *testing.T) {
	for _, c := range []struct {
		status int
		body   gowaAPIBody
		retry  bool
	}{
		{http.StatusTooManyRequests, gowaAPIBody{}, true},
		{http.StatusServiceUnavailable, gowaAPIBody{Error: "DEVICE_NOT_CONNECTED", State: "FAILED"}, true},
		{http.StatusServiceUnavailable, gowaAPIBody{Error: "KEY_STORE_UNAVAILABLE"}, true},
		{http.StatusServiceUnavailable, gowaAPIBody{Error: "RECONCILIATION_REQUIRED"}, false},
		{http.StatusBadGateway, gowaAPIBody{}, false},
		{http.StatusGatewayTimeout, gowaAPIBody{}, false},
		{http.StatusInternalServerError, gowaAPIBody{}, false},
	} {
		var e *GowaAPIError
		require.True(t, errors.As(gowaAPIErr(c.status, c.body), &e))
		require.Equal(t, c.retry, e.Retryable, "%d %s", c.status, c.body.Error)
		require.False(t, e.Permanent, "%d %s", c.status, c.body.Error)
	}
}

func TestAKKirimSekarangAmbiguousKeepsRow(t *testing.T) {
	f := setupAK(t)
	id, _, err := f.svc.Enqueue(context.Background(), nil, AKEnqueue{Purpose: "balasan_admin", ToPhone: "628123456789", Body: "x", IdempotencyKey: "balas:1", Prioritas: 10, NotBefore: f.clock})
	require.NoError(t, err)
	f.gw.nextErr = gowaAPIErr(http.StatusServiceUnavailable, gowaAPIBody{Error: "RECONCILIATION_REQUIRED"})
	row, err := f.svc.KirimSekarang(context.Background(), id)
	require.NoError(t, err)
	require.Equal(t, "queued", row.Status)
	require.Equal(t, "queued", f.status(t, id).Status)
}

// I-5: the device cache is shared by the worker and request goroutines.
func TestAKDeviceCacheConcurrent(t *testing.T) {
	f := setupAK(t)
	var wg sync.WaitGroup
	for i := 0; i < 4; i++ {
		wg.Add(2)
		go func() { defer wg.Done(); _, _ = f.svc.Status(context.Background()) }()
		go func() { defer wg.Done(); _, _ = f.svc.Tick(context.Background()) }()
	}
	wg.Wait()
}

// I-6: a reminder cancelled while still queued comes back when the same slot returns.
func TestAKEnqueueRevivesCancelledQueued(t *testing.T) {
	f := setupAK(t)
	ctx := context.Background()
	in := AKEnqueue{Purpose: "pengingat_kelas", ToPhone: "628123456789", Body: "A", IdempotencyKey: "pengingat:1:2:2026-12-02T19:30", Prioritas: 20, RefType: "jadwal_pertemuan", RefID: 1, NotBefore: f.clock}
	id, _, err := f.svc.Enqueue(ctx, nil, in)
	require.NoError(t, err)
	require.NoError(t, f.q.CancelOutboxByReference(ctx, queries.CancelOutboxByReferenceParams{Alasan: "jadwal dipindah", Now: f.clock.UTC(), ReferenceType: "jadwal_pertemuan", ReferenceID: akNullInt(1)}))
	in.Body = "B"
	id2, baru, err := f.svc.Enqueue(ctx, nil, in)
	require.NoError(t, err)
	require.True(t, baru)
	require.Equal(t, id, id2)
	row := f.status(t, id)
	require.Equal(t, "queued", row.Status)
	require.Equal(t, "B", row.Body)
}

func TestAKEnqueueKeepsCancelledAfterCek(t *testing.T) {
	f := setupAK(t)
	f.svc.Daftar("pengingat_kelas", AKHandler{Cek: func(context.Context, queries.WaOutbox) (AKCek, error) {
		return AKCek{Alasan: "santri sedang cuti"}, nil
	}})
	id := f.enqueue(t, "pengingat_kelas", "pengingat:9", 20, nil)
	f.tick(t)
	require.Equal(t, "cancelled", f.status(t, id).Status)
	_, baru, err := f.svc.Enqueue(context.Background(), nil, AKEnqueue{Purpose: "pengingat_kelas", ToPhone: "628123456789", Body: "x", IdempotencyKey: "pengingat:9", Prioritas: 20, NotBefore: f.clock})
	require.NoError(t, err)
	require.False(t, baru)
	require.Equal(t, "cancelled", f.status(t, id).Status)
}
