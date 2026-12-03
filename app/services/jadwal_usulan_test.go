package services

import (
	"testing"
	"time"

	"github.com/maulanashalihin/laju-go/app/models"
	"github.com/stretchr/testify/require"
)

func leadEventChat(chatID, id, typ, occurred string, data any) models.LeadIngestEvent {
	ev := leadEvent(id, typ, occurred, data)
	ev.ChatID, ev.Phone = chatID, ""
	return ev
}

func TestGenderDetectedFillsOnlyEmpty(t *testing.T) {
	f := setupLeadFixture(t)
	res := f.ingest(t,
		leadEvent("evt_gd1", "gender.detected", "2026-10-24T03:00:00Z", map[string]string{"gender": "p"}),
		leadEvent("evt_gd2", "gender.detected", "2026-10-24T03:01:00Z", map[string]string{"gender": "X"}),
	)
	require.Equal(t, 1, res.Accepted)
	require.Len(t, res.Rejected, 1)
	l := f.lead(t)
	require.Equal(t, "P", l.JenisKelamin)
	require.EqualValues(t, 0, l.NeedsReview)

	// A different gender later is not applied; the lead goes to review.
	f.ingest(t, leadEvent("evt_gd3", "gender.detected", "2026-10-24T03:02:00Z", map[string]string{"gender": "L"}))
	l = f.lead(t)
	require.Equal(t, "P", l.JenisKelamin)
	require.EqualValues(t, 1, l.NeedsReview)
}

func TestScheduleRequestedBecomesUsulanAndCanBeOpened(t *testing.T) {
	f := setupLeadFixture(t)
	svc := NewJadwalPenawaranService(f.querier)
	svc.now = func() time.Time { return f.clock }
	req := map[string]string{"hari": "4,2", "jam_mulai": "20:00", "level": "1", "keterangan": "bisa Selasa/Kamis setelah Isya"}

	res := f.ingest(t,
		leadEvent("evt_u1", "gender.detected", "2026-10-24T03:00:00Z", map[string]string{"gender": "P"}),
		leadEvent("evt_u2", "schedule.requested", "2026-10-24T03:01:00Z", req),
		// Same lead again: still one peminat.
		leadEvent("evt_u3", "schedule.requested", "2026-10-24T03:02:00Z", req),
		leadEventChat("6289999@s.whatsapp.net", "evt_u4", "gender.detected", "2026-10-24T03:03:00Z", map[string]string{"gender": "P"}),
		leadEventChat("6289999@s.whatsapp.net", "evt_u5", "schedule.requested", "2026-10-24T03:04:00Z", map[string]string{"hari": "2,4", "jam_mulai": "20:00", "level": "1"}),
		// Ikhwan at the same time is a separate proposal.
		leadEventChat("6288888@s.whatsapp.net", "evt_u6", "gender.detected", "2026-10-24T03:05:00Z", map[string]string{"gender": "L"}),
		leadEventChat("6288888@s.whatsapp.net", "evt_u7", "schedule.requested", "2026-10-24T03:06:00Z", map[string]string{"hari": "2,4", "jam_mulai": "20:00", "level": "1"}),
		leadEvent("evt_u8", "schedule.requested", "2026-10-24T03:07:00Z", map[string]string{"hari": "9", "jam_mulai": "20:00"}),
		leadEvent("evt_u9", "schedule.requested", "2026-10-24T03:07:00Z", map[string]string{"hari": "2", "jam_mulai": "8 malam"}),
	)
	require.Equal(t, 7, res.Accepted)
	require.Len(t, res.Rejected, 2)
	require.Equal(t, "bisa Selasa/Kamis setelah Isya", f.lead(t).WaktuBelajar)

	list, err := svc.ListUsulan(t.Context())
	require.NoError(t, err)
	require.Len(t, list, 2)
	akhwat := list[0]
	require.Equal(t, "P", akhwat.Gender)
	require.Equal(t, "Selasa & Kamis mulai 20.00 WIB", akhwat.Label)
	require.EqualValues(t, 2, akhwat.PeminatAktif)
	require.Len(t, akhwat.Peminat, 2)
	require.Equal(t, "bisa Selasa/Kamis setelah Isya", akhwat.Peminat[0].Keterangan)

	// Admin Kelas opens it: the schedule exists and open leads without a
	// schedule get it as their choice.
	buka := models.JadwalUsulanBukaRequest{JadwalPenawaranRequest: models.JadwalPenawaranRequest{
		Kode: "selasa-kamis-akhwat", Hari: akhwat.Hari, JamMulai: "20:00", JamSelesai: "21:30", Level: "1", Gender: "P", KuotaPerGender: 10, IsBuka: true,
	}}
	n, err := svc.BukaUsulan(t.Context(), akhwat.ID, f.adminKelas1, buka)
	require.NoError(t, err)
	require.Equal(t, 2, n)
	require.Equal(t, "selasa-kamis-akhwat", f.lead(t).JadwalKode)
	_, err = svc.BukaUsulan(t.Context(), akhwat.ID, f.adminKelas1, buka)
	require.ErrorIs(t, err, ErrJadwalUsulanSudahDiputuskan)

	open, err := svc.Open(t.Context(), "P")
	require.NoError(t, err)
	kode := []string{}
	for _, j := range open {
		kode = append(kode, j.Kode)
	}
	require.Contains(t, kode, "selasa-kamis-akhwat", "the CS AI can now offer it")

	// A new request for the same time opens a fresh proposal (the old one is decided).
	f.ingest(t, leadEventChat("6287777@s.whatsapp.net", "evt_u10", "schedule.requested", "2026-10-24T04:00:00Z", map[string]string{"hari": "2,4", "jam_mulai": "20:00", "level": "1"}))

	require.NoError(t, svc.TolakUsulan(t.Context(), list[1].ID, f.adminKelas1, models.JadwalUsulanTolakRequest{CatatanAdmin: "guru ikhwan belum ada"}))
	require.ErrorIs(t, svc.TolakUsulan(t.Context(), list[1].ID, f.adminKelas1, models.JadwalUsulanTolakRequest{}), ErrJadwalUsulanSudahDiputuskan)
	list, err = svc.ListUsulan(t.Context())
	require.NoError(t, err)
	require.Len(t, list, 3)
	require.Equal(t, "usulan", list[0].Status, "open proposals first")
	require.Equal(t, "", list[0].Gender, "gender not known for that lead")
}

func TestScheduleRequestedIgnoredAfterVerified(t *testing.T) {
	f := setupLeadFixture(t)
	f.verified(t)
	f.ingest(t, leadEvent("evt_v1", "schedule.requested", "2026-10-24T05:00:00Z", map[string]string{"hari": "1", "jam_mulai": "05:00"}))
	list, err := NewJadwalPenawaranService(f.querier).ListUsulan(t.Context())
	require.NoError(t, err)
	require.Empty(t, list)
}
