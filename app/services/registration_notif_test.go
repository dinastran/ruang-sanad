package services

import (
	"testing"
	"time"

	"github.com/maulanashalihin/laju-go/app/models"
	"github.com/stretchr/testify/require"
)

func enableRegistrationNotif(t *testing.T, f *registrationFixture, adminNomor string) {
	t.Helper()
	require.NoError(t, f.reg.SaveSettings(t.Context(), models.RegistrationSettings{
		CsWaNumber: "6281100000000", PaymentExpiryHours: 2,
		NotifPendaftarAktif: true, NotifAdminAktif: true, NotifAdminNomor: adminNomor,
	}, f.adminID))
}

func TestSubmitQueuesRegistrationNotices(t *testing.T) {
	f, linkID := setupSubmitFixture(t, "wa")
	f.reg.WithAppURL("https://dash.test/")
	enableRegistrationNotif(t, f, "0898-3878-621, 6281100000000")

	_, err := f.submit(t, validSubmit("081234567890"))
	require.NoError(t, err)

	var ack string
	require.NoError(t, f.db.QueryRow(`SELECT body FROM wa_outbox WHERE purpose = ? AND to_chat_id = ?`,
		OutboxPurposeRegistrationAck, testChatID).Scan(&ack))
	require.Contains(t, ack, "Fulanah")
	require.Contains(t, ack, "terima kasih")

	var admin string
	require.NoError(t, f.db.QueryRow(`SELECT body FROM wa_outbox WHERE purpose = ? AND to_chat_id = '628983878621@s.whatsapp.net'`,
		OutboxPurposeRegistrationAdmin).Scan(&admin))
	require.Contains(t, admin, "wa.me/6281234567890")
	require.Contains(t, admin, "Akhwat")
	require.Contains(t, admin, "https://dash.test/app/leads/")
	require.NotContains(t, admin, "(isi ulang)")
	require.Equal(t, 1, f.count(t, `SELECT COUNT(*) FROM wa_outbox WHERE purpose = ?`, OutboxPurposeRegistrationAdmin),
		"nomor CS sendiri dilewati")

	// Re-submit within 24h: admin is told again (marked), registrant is not.
	f.clock = f.clock.Add(time.Hour)
	_, err = f.submit(t, validSubmit("081234567890"))
	require.NoError(t, err)
	require.Equal(t, 1, f.count(t, `SELECT COUNT(*) FROM wa_outbox WHERE purpose = ?`, OutboxPurposeRegistrationAck))
	require.Equal(t, 1, f.count(t, `SELECT COUNT(*) FROM wa_outbox WHERE purpose = ? AND body LIKE '%(isi ulang)%'`, OutboxPurposeRegistrationAdmin))

	// After 24h the registrant gets a new acknowledgement.
	f.clock = f.clock.Add(25 * time.Hour)
	_, err = f.submit(t, validSubmit("081234567890"))
	require.NoError(t, err)
	require.Equal(t, 2, f.count(t, `SELECT COUNT(*) FROM wa_outbox WHERE purpose = ?`, OutboxPurposeRegistrationAck))

	list, err := f.reg.ListLinkRegistrations(t.Context(), linkID)
	require.NoError(t, err)
	require.Equal(t, 3, list.Total)
	require.Equal(t, 1, list.Unik)
	require.True(t, list.Items[0].IsiUlang)
	require.False(t, list.Items[2].IsiUlang, "pendaftaran pertama bukan isi ulang")
	require.Equal(t, "queued", list.Items[0].NotifStatus)
	require.Equal(t, int64(30), list.Items[0].Form.Usia)
	require.Equal(t, testJadwal, list.Items[0].Form.JadwalKode)
	require.Equal(t, "", list.Items[1].NotifStatus, "isi ulang <24 jam tidak mengirim ke pendaftar")
	require.Equal(t, "Bandung", list.Items[0].Form.Domisili)
}

func TestSubmitNoticesOff(t *testing.T) {
	f, _ := setupSubmitFixture(t, "wa") // fixture settings: notifications off
	_, err := f.submit(t, validSubmit("081234567890"))
	require.NoError(t, err)
	require.Zero(t, f.count(t, `SELECT COUNT(*) FROM wa_outbox`))
}

func TestRegistrationNotifSettingsValidation(t *testing.T) {
	f := setupRegistrationFixture(t)
	ctx := t.Context()
	base := models.RegistrationSettings{CsWaNumber: "6281100000000", PaymentExpiryHours: 2, NotifAdminAktif: true}
	require.Error(t, f.reg.SaveSettings(ctx, base, f.adminID), "admin aktif tanpa nomor")

	base.NotifAdminNomor = "12"
	require.Error(t, f.reg.SaveSettings(ctx, base, f.adminID))

	base.NotifAdminNomor = "08983878621"
	base.NotifPendaftarTemplate = "Halo [[FORM]]"
	require.Error(t, f.reg.SaveSettings(ctx, base, f.adminID))

	base.NotifPendaftarTemplate = DefaultNotifPendaftar
	require.NoError(t, f.reg.SaveSettings(ctx, base, f.adminID))
	got, err := f.reg.Settings(ctx)
	require.NoError(t, err)
	require.Equal(t, "628983878621", got.NotifAdminNomor)
	require.Equal(t, DefaultNotifPendaftar, got.NotifPendaftarTemplate, "kosong di DB tampil sebagai teks default")
}

func TestIngestIgnoresAdminNoticeEcho(t *testing.T) {
	f := setupRegistrationFixture(t)
	ev := models.LeadIngestEvent{
		EventID: "evt_admin_echo", Type: "message.out", OccurredAt: time.Now().UTC().Format(time.RFC3339),
		ChatID: "628983878621@s.whatsapp.net", Phone: "628983878621",
		Data: []byte(`{"wa_message_id":"X1","body":"Pendaftar baru","sender":"followup","purpose":"registration_admin"}`),
	}
	_, err := f.service.ingestOne(t.Context(), ev)
	require.NoError(t, err)
	require.Zero(t, f.count(t, `SELECT COUNT(*) FROM leads WHERE phone = '628983878621'`))
}

func TestRegistrationPaketAndRetry(t *testing.T) {
	f, linkID := setupSubmitFixture(t, "wa")
	enableRegistrationNotif(t, f, "628983878621")
	res, err := f.db.Exec(`INSERT INTO produk_varian (produk_id, nama, harga, paket_kode, urutan, is_aktif, created_at, updated_at)
		VALUES (?, 'Infaq 75rb', 75000, '', 1, 1, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)`, f.produkID)
	require.NoError(t, err)
	varianID, _ := res.LastInsertId()
	in := validSubmit("081234567890")
	in.VarianID = varianID
	_, err = f.submit(t, in)
	require.NoError(t, err)

	var admin string
	require.NoError(t, f.db.QueryRow(`SELECT body FROM wa_outbox WHERE purpose = ?`, OutboxPurposeRegistrationAdmin).Scan(&admin))
	require.Contains(t, admin, "Paket: Infaq 75rb · Rp75.000")

	_, err = f.db.Exec(`UPDATE wa_outbox SET status = 'failed', last_error = 'bridge menolak pesan: HTTP 400 invalid: purpose tidak dikenal'`)
	require.NoError(t, err)
	list, err := f.reg.ListLinkRegistrations(t.Context(), linkID)
	require.NoError(t, err)
	require.Equal(t, "Infaq 75rb", list.Items[0].Paket)
	require.EqualValues(t, 75000, list.Items[0].PaketHarga)
	require.Equal(t, "failed", list.Items[0].NotifStatus)
	require.Contains(t, list.Items[0].NotifError, "purpose tidak dikenal")
	require.Equal(t, "failed", list.Items[0].AdminStatus)
	require.Equal(t, 1, list.Gagal)

	f.reg.WithOutbox(NewWAOutboxService(f.querier, nil))
	n, err := f.reg.RetryFailedNotices(t.Context(), linkID, f.adminID)
	require.NoError(t, err)
	require.Equal(t, 2, n)
	require.Equal(t, 2, f.count(t, `SELECT COUNT(*) FROM wa_outbox WHERE status = 'queued'`))
}
