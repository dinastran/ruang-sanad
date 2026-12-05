package services

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// F-07(a): an uncertain reminder past its deadline needs no decision.
func TestAKUncertainPengingatLewatBatasJadiExpired(t *testing.T) {
	f := setupAK(t)
	batas := f.clock.Add(30 * time.Minute)
	p := f.enqueue(t, "pengingat_kelas", "pengingat:1:1:2026-12-01T19:30", 20, &batas)
	s := f.enqueue(t, "sapa", "sapa:1:1", 60, nil)
	f.gw.nextState = "UNCERTAIN"
	f.tick(t)
	require.Equal(t, "uncertain", f.status(t, p).Status)
	f.advance(31 * time.Minute)
	f.gw.nextState = "UNCERTAIN"
	f.tick(t)
	require.Equal(t, "uncertain", f.status(t, s).Status)
	f.advance(time.Minute)
	f.tick(t)
	require.Equal(t, "expired", f.status(t, p).Status)
	require.Equal(t, "uncertain", f.status(t, s).Status, "only reminders expire")
}

func TestAKTinjauMasalah(t *testing.T) {
	f := setupAK(t)
	a := f.enqueue(t, "sapa", "sapa:1:1", 60, nil)
	f.gw.nextState = "UNCERTAIN"
	f.tick(t)
	n, err := f.svc.TinjauMasalah(context.Background(), 0, []int64{a, 999}, "terkirim")
	require.NoError(t, err)
	require.Equal(t, 1, n)
	row := f.status(t, a)
	require.Equal(t, "uncertain", row.Status)
	require.Equal(t, "terkirim", row.Tinjauan)
	_, err = f.svc.TinjauMasalah(context.Background(), 0, []int64{a}, "hapus")
	require.Error(t, err)
}

func TestAKKirimUlangMasalahKeyBaru(t *testing.T) {
	f := setupAK(t)
	batas := f.clock.Add(time.Hour)
	key := "pengingat:1:1:2026-12-01T19:30"
	a := f.enqueue(t, "pengingat_kelas", key, 20, &batas)
	f.gw.nextState = "UNCERTAIN"
	f.tick(t)
	baru, err := f.svc.KirimUlangMasalah(context.Background(), 0, a)
	require.NoError(t, err)
	require.Equal(t, "kirim_ulang", f.status(t, a).Tinjauan)
	row := f.status(t, baru)
	require.Equal(t, key+":r1", row.IdempotencyKey)
	require.Equal(t, "queued", row.Status)
	require.True(t, row.KirimPalingLambat.Valid)
	f.advance(time.Minute)
	f.tick(t)
	require.Equal(t, "sent", f.status(t, baru).Status)
	_, err = f.svc.KirimUlangMasalah(context.Background(), 0, a)
	require.Error(t, err, "already reviewed")
}

func TestAKKirimUlangLewatBatasDitolak(t *testing.T) {
	f := setupAK(t)
	batas := f.clock.Add(10 * time.Minute)
	a := f.enqueue(t, "pengingat_kelas", "pengingat:1:1:2026-12-01T19:30", 20, &batas)
	f.gw.nextState = "UNCERTAIN"
	f.tick(t)
	f.clock = f.clock.Add(11 * time.Minute)
	_, err := f.svc.KirimUlangMasalah(context.Background(), 0, a)
	require.Error(t, err)
}

func TestPengingatDariKeyKirimUlang(t *testing.T) {
	j, s, tgl, jam, ok := pengingatDariKey("pengingat:7:9:2026-12-01T19:30:r2")
	require.True(t, ok)
	require.Equal(t, []any{int64(7), int64(9), "2026-12-01", "19:30"}, []any{j, s, tgl, jam})
}

// Review I-4: resending a resend numbers on from the original key.
func TestAKKirimUlangDariKirimUlang(t *testing.T) {
	f := setupAK(t)
	batas := f.clock.Add(time.Hour)
	key := "pengingat:1:1:2026-12-01T19:30"
	a := f.enqueue(t, "pengingat_kelas", key, 20, &batas)
	f.gw.nextState = "UNCERTAIN"
	f.tick(t)
	r1, err := f.svc.KirimUlangMasalah(context.Background(), 0, a)
	require.NoError(t, err)
	f.advance(time.Minute)
	f.gw.nextState = "UNCERTAIN"
	f.tick(t)
	require.Equal(t, "uncertain", f.status(t, r1).Status)
	r2, err := f.svc.KirimUlangMasalah(context.Background(), 0, r1)
	require.NoError(t, err)
	require.Equal(t, key+":r2", f.status(t, r2).IdempotencyKey)
}
