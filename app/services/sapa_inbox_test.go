package services

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

type fakeDrafter struct {
	calls  int
	prompt string
	sesi   string
	out    string
	err    error
}

func (f *fakeDrafter) Draf(_ context.Context, sesi, _ string, user string) (string, error) {
	f.calls++
	f.sesi, f.prompt = sesi, user
	return f.out, f.err
}

var sapaEventMenit int

// sapaEvent builds a GOWA message event; each call is one second later and
// all of them fall before the fixture clock (10:00 WIB).
func sapaEvent(id, chat, body string, fromMe bool) []byte {
	sapaEventMenit++
	ts := time.Date(2026, 12, 1, 2, 0, 0, 0, time.UTC).Add(time.Duration(sapaEventMenit) * time.Second).Format(time.RFC3339)
	return []byte(fmt.Sprintf(`{"event":"message","device_id":"6281@s.whatsapp.net","session_id":"admin-kelas","payload":{"id":%q,"chat_id":%q,"from":%q,"timestamp":%q,"is_from_me":%t,"body":%q}}`,
		id, chat, chat, ts, fromMe, body))
}

func TestVerifyGowaSignature(t *testing.T) {
	body := []byte(`{"event":"message"}`)
	mac := hmac.New(sha256.New, []byte("rahasia"))
	mac.Write(body)
	sig := "sha256=" + hex.EncodeToString(mac.Sum(nil))
	require.True(t, VerifyGowaSignature(body, sig, "rahasia"))
	require.False(t, VerifyGowaSignature(body, sig, "lain"))
	require.False(t, VerifyGowaSignature(body, strings.TrimPrefix(sig, "sha256="), "rahasia"))
	require.False(t, VerifyGowaSignature(body, sig, ""))
}

func (f *sapaFixture) percakapan(t *testing.T, santriID int64) (status string, belum int64) {
	t.Helper()
	require.NoError(t, f.db.QueryRow(`SELECT status, belum_dibaca FROM sapa_percakapan WHERE santri_id = ?`, santriID).Scan(&status, &belum))
	return
}

func TestSapaWebhookStoresOnlySantriChats(t *testing.T) {
	f := setupSapa(t)
	ctx := context.Background()

	res, err := f.svc.TerimaWebhook(ctx, sapaEvent("A1", "6281222222222@s.whatsapp.net", "Alhamdulillah baik Kak, tapi jadwalnya agak bentrok", false))
	require.NoError(t, err)
	require.True(t, res.Disimpan)
	st, belum := f.percakapan(t, 2)
	require.Equal(t, SapaStatusPerlu, st)
	require.EqualValues(t, 1, belum)

	// Duplicate delivery, other people, groups and empty events are ignored.
	for _, raw := range [][]byte{
		sapaEvent("A1", "6281222222222@s.whatsapp.net", "dup", false),
		sapaEvent("B1", "6289999999999@s.whatsapp.net", "bukan santri", false),
		sapaEvent("C1", "120363@g.us", "grup", false),
		sapaEvent("D1", "6281222222222@s.whatsapp.net", "", false),
		[]byte(`{"event":"message.ack","payload":{}}`),
		[]byte(`{"event":"message","session_id":"keuangan","payload":{"id":"E1","chat_id":"6281222222222@s.whatsapp.net","body":"x"}}`),
	} {
		res, err := f.svc.TerimaWebhook(ctx, raw)
		require.NoError(t, err)
		require.False(t, res.Disimpan, string(raw))
	}

	// Media keeps a label and the caption.
	_, err = f.svc.TerimaWebhook(ctx, []byte(`{"event":"message","payload":{"id":"F1","chat_id":"6281222222222@s.whatsapp.net","timestamp":"2026-12-01T02:30:00Z","image":{"url":"x","caption":"ini jadwal kerja saya"}}}`))
	require.NoError(t, err)

	// Admin answering from the phone is recorded and moves the thread on.
	_, err = f.svc.TerimaWebhook(ctx, sapaEvent("G1", "6281222222222@s.whatsapp.net", "Baik Kak, kami cek jadwal lain ya", true))
	require.NoError(t, err)
	st, belum = f.percakapan(t, 2)
	require.Equal(t, SapaStatusMenunggu, st)
	require.Zero(t, belum)

	th, err := f.svc.Percakapan(ctx, 2)
	require.NoError(t, err)
	require.Len(t, th.Pesan, 3)
	isi := map[string]string{}
	for _, m := range th.Pesan {
		isi[m.Isi] = m.Sumber
	}
	require.Equal(t, SapaSumberSantri, isi["[gambar] ini jadwal kerja saya"])
	require.Equal(t, SapaSumberAdminWA, isi["Baik Kak, kami cek jadwal lain ya"])
}

func TestSapaAutoGreetingJoinsThreadAndEchoIsNotDuplicated(t *testing.T) {
	f := setupSapa(t)
	f.setAktif(t)
	ctx := context.Background()
	_, err := f.tick(ctx)
	require.NoError(t, err)
	sent := f.sender.sent[0]
	var santriID int64
	require.NoError(t, f.db.QueryRow(`SELECT santri_id FROM sapa_pesan WHERE sumber = 'sapa_otomatis'`).Scan(&santriID))
	st, _ := f.percakapan(t, santriID)
	require.Equal(t, SapaStatusMenunggu, st)

	// GOWA echoes our own send with the same message id.
	_, err = f.svc.TerimaWebhook(ctx, sapaEvent(sent.id, sent.phone+"@s.whatsapp.net", sent.text, true))
	require.NoError(t, err)
	var n int
	require.NoError(t, f.db.QueryRow(`SELECT COUNT(*) FROM sapa_pesan WHERE santri_id = ?`, santriID).Scan(&n))
	require.Equal(t, 1, n)
}

func TestSapaBalasFromDashboard(t *testing.T) {
	f := setupSapa(t)
	ctx := context.Background()
	_, err := f.svc.TerimaWebhook(ctx, sapaEvent("A1", "6281222222222@s.whatsapp.net", "Kak, saya mau tanya soal Zoom", false))
	require.NoError(t, err)

	require.ErrorIs(t, f.svc.Balas(ctx, 1, 2, "  "), ErrSapaInput)
	require.NoError(t, f.svc.Balas(ctx, 1, 2, "Wa'alaikumussalam Kak, boleh, ada kendala apa?"))
	require.NoError(t, f.svc.Balas(ctx, 1, 2, "Kami bantu ya Kak."))
	require.Len(t, f.sender.sent, 2)
	require.Equal(t, "6281222222222", f.sender.sent[0].phone)
	require.Equal(t, "admin-kelas", f.sender.sent[0].device)

	st, _ := f.percakapan(t, 2)
	require.Equal(t, SapaStatusMenunggu, st)
	var kontak int
	require.NoError(t, f.db.QueryRow(`SELECT COUNT(*) FROM riayah_kontak WHERE santri_id = 2 AND jenis = 'percakapan' AND author_user_id = 1`).Scan(&kontak))
	require.Equal(t, 1, kontak, "one human contact per day")

	// Echo of a dashboard reply does not duplicate it.
	_, err = f.svc.TerimaWebhook(ctx, sapaEvent(f.sender.sent[1].id, "6281222222222@s.whatsapp.net", "Kami bantu ya Kak.", true))
	require.NoError(t, err)
	th, err := f.svc.Percakapan(ctx, 2)
	require.NoError(t, err)
	require.Len(t, th.Pesan, 3)
	require.Equal(t, SapaSumberDashboard, th.Pesan[2].Sumber)
	require.Equal(t, "Admin Kelas", th.Pesan[2].Pengirim)

	require.NoError(t, f.svc.UbahStatusPercakapan(ctx, 2, SapaStatusSelesai))
	st, _ = f.percakapan(t, 2)
	require.Equal(t, SapaStatusSelesai, st)
	require.ErrorIs(t, f.svc.UbahStatusPercakapan(ctx, 2, "aneh"), ErrSapaInput)

	// GOWA refused before sending: the reply is dropped, never sent later.
	f.sender.err = &GowaAPIError{Status: 503, Code: "DEVICE_NOT_CONNECTED", Msg: "device not connected", Retryable: true}
	require.ErrorContains(t, f.svc.Balas(ctx, 1, 2, "Tes"), "device not connected")
	var st2 string
	require.NoError(t, f.db.QueryRow(`SELECT status FROM wa_outbox WHERE purpose = 'balasan_admin' AND body = 'Tes'`).Scan(&st2))
	require.Equal(t, "cancelled", st2)

	// No answer from GOWA (timeout): the reply may be out, so it stays queued
	// and is retried with the same key; it is recorded once when confirmed.
	f.sender.err = errors.New("context deadline exceeded")
	require.ErrorContains(t, f.svc.Balas(ctx, 1, 2, "Tes kedua"), "belum pasti terkirim")
	f.sender.err = nil
	f.clock = f.clock.Add(3 * time.Minute)
	_, err = f.outbox.Tick(ctx)
	require.NoError(t, err)
	var keluar int
	require.NoError(t, f.db.QueryRow(`SELECT COUNT(*) FROM sapa_pesan WHERE isi = 'Tes kedua'`).Scan(&keluar))
	require.Equal(t, 1, keluar)
}

func TestBalasLewatOutbox(t *testing.T) {
	f := setupSapa(t)
	ctx := context.Background()
	require.NoError(t, f.svc.Balas(ctx, 1, 2, "Wa'alaikumussalam Kak"))
	var purpose, status string
	var prioritas int64
	require.NoError(t, f.db.QueryRow(`SELECT purpose, status, prioritas FROM wa_outbox WHERE body = ?`, "Wa'alaikumussalam Kak").Scan(&purpose, &status, &prioritas))
	require.Equal(t, "balasan_admin", purpose)
	require.Equal(t, "sent", status)
	require.Equal(t, int64(10), prioritas)
	var pesan, kontak int
	require.NoError(t, f.db.QueryRow(`SELECT COUNT(*) FROM sapa_pesan WHERE santri_id = 2 AND isi = ?`, "Wa'alaikumussalam Kak").Scan(&pesan))
	require.NoError(t, f.db.QueryRow(`SELECT COUNT(*) FROM riayah_kontak WHERE santri_id = 2 AND tanggal = '2026-12-01'`).Scan(&kontak))
	require.Equal(t, 1, pesan)
	require.Equal(t, 1, kontak)
}

func TestSapaTickDraf(t *testing.T) {
	f := setupSapa(t)
	ctx := context.Background()
	ok, err := f.svc.TickDraf(ctx)
	require.NoError(t, err)
	require.False(t, ok, "no drafter configured")

	d := &fakeDrafter{out: "Wa'alaikumussalam Kak Budi, terima kasih sudah cerita 🙏🏻"}
	f.svc.SetDrafter(d)
	_, err = f.svc.TerimaWebhook(ctx, sapaEvent("A1", "6281222222222@s.whatsapp.net", "Jadwalnya bentrok dengan kerja Kak", false))
	require.NoError(t, err)

	ok, err = f.svc.TickDraf(ctx)
	require.NoError(t, err)
	require.True(t, ok)
	require.Contains(t, d.prompt, "Santri: Jadwalnya bentrok dengan kerja Kak")
	require.Contains(t, d.prompt, "Kak Budi")
	require.NotContains(t, d.prompt, "081222222222", "no phone numbers go to the model")
	th, err := f.svc.Percakapan(ctx, 2)
	require.NoError(t, err)
	require.Equal(t, d.out, th.Draf)

	// Already drafted: nothing to do. A new message makes the draft stale.
	ok, err = f.svc.TickDraf(ctx)
	require.NoError(t, err)
	require.False(t, ok)
	_, err = f.svc.TerimaWebhook(ctx, sapaEvent("A2", "6281222222222@s.whatsapp.net", "Ada jadwal pagi?", false))
	require.NoError(t, err)
	th, err = f.svc.Percakapan(ctx, 2)
	require.NoError(t, err)
	require.Empty(t, th.Draf, "stale draft is hidden")
	require.True(t, th.DrafMenunggu)

	// Failure is stored and retried only after the back-off.
	d.err = errors.New("Hermes HTTP 502: bad gateway")
	ok, err = f.svc.TickDraf(ctx)
	require.NoError(t, err)
	require.False(t, ok)
	ok, err = f.svc.TickDraf(ctx)
	require.NoError(t, err)
	require.False(t, ok)
	require.Equal(t, 2, d.calls)
	th, err = f.svc.Percakapan(ctx, 2)
	require.NoError(t, err)
	require.Contains(t, th.DrafError, "502")

	require.NoError(t, f.svc.BuatUlangDraf(ctx, 2))
	d.err = nil
	ok, err = f.svc.TickDraf(ctx)
	require.NoError(t, err)
	require.True(t, ok)
}

// The worker must not be able to claim Admin's reply before KirimSekarang does.
func TestBalasTidakDiambilWorkerDulu(t *testing.T) {
	f := setupSapa(t)
	ctx := context.Background()
	require.NoError(t, f.svc.Balas(ctx, 1, 2, "Baik Kak"))
	var notBefore, created time.Time
	require.NoError(t, f.db.QueryRow(`SELECT not_before, created_at FROM wa_outbox WHERE body = ?`, "Baik Kak").Scan(&notBefore, &created))
	require.True(t, notBefore.After(created), "not_before %v created %v", notBefore, created)
}
