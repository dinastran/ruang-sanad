package services

import (
	"testing"
	"time"

	"github.com/maulanashalihin/laju-go/app/models"
	"github.com/stretchr/testify/require"
)

func (f *leadFixture) priorityNames(t *testing.T, reason string) []string {
	t.Helper()
	page, err := f.service.PriorityPage(t.Context(), "", reason, 1)
	require.NoError(t, err)
	names := []string{}
	for _, it := range page.Items {
		names = append(names, it.Name)
	}
	return names
}

func TestPriorityDismissHidesUntilLeadWritesAgain(t *testing.T) {
	f := setupLeadFixture(t)
	f.ingest(t, leadEvent("in1", "message.in", "2026-10-24T03:00:00Z", map[string]string{"wa_message_id": "W1", "body": "halo"}))
	l := f.lead(t)
	require.Equal(t, []string{"Fulanah"}, f.priorityNames(t, "reply"))

	require.ErrorContains(t, f.service.DismissPriority(t.Context(), l.ID, f.csID, models.LeadPriorityDismissRequest{Reason: "x"}), "alasan")
	require.ErrorContains(t, f.service.DismissPriority(t.Context(), l.ID, f.csID, models.LeadPriorityDismissRequest{Reason: "lainnya"}), "Lainnya")

	require.NoError(t, f.service.DismissPriority(t.Context(), l.ID, f.csID, models.LeadPriorityDismissRequest{Reason: "salah_sambung"}))
	require.Empty(t, f.priorityNames(t, ""))
	dismissed, err := f.service.PriorityView(t.Context(), "", "", PriorityViewDismissed, 1)
	require.NoError(t, err)
	require.Equal(t, int64(1), dismissed.Total)
	require.Equal(t, "Salah sambung", dismissed.Dismissed[0].ReasonLabel)
	require.False(t, dismissed.Dismissed[0].Spam)

	var typ, payload string
	require.NoError(t, f.db.QueryRow(`SELECT type, payload FROM lead_events WHERE lead_id = ? ORDER BY id DESC LIMIT 1`, l.ID).Scan(&typ, &payload))
	require.Equal(t, "priority.dismissed", typ)
	require.Contains(t, payload, "Salah sambung")

	// A new message after the dismissal puts the lead back automatically.
	f.clock = f.clock.Add(2 * time.Hour)
	f.ingest(t, leadEvent("in2", "message.in", "2026-10-24T08:00:00Z", map[string]string{"wa_message_id": "W2", "body": "jadi daftar"}))
	require.Equal(t, []string{"Fulanah"}, f.priorityNames(t, ""))
	dismissed, err = f.service.PriorityView(t.Context(), "", "", PriorityViewDismissed, 1)
	require.NoError(t, err)
	require.Zero(t, dismissed.Total)
}

func TestPrioritySpamLeftOutOfFunnelAndRestore(t *testing.T) {
	f := setupLeadFixture(t)
	f.ingest(t, leadEvent("in1", "message.in", "2026-10-24T03:00:00Z", map[string]string{"wa_message_id": "W1", "body": "halo"}))
	l := f.lead(t)
	report, err := f.service.Report(t.Context(), "2026-10-24", "2026-10-24")
	require.NoError(t, err)
	require.Equal(t, int64(1), report.TotalLeads)

	require.NoError(t, f.service.DismissPriority(t.Context(), l.ID, f.csID, models.LeadPriorityDismissRequest{Reason: "iseng_spam", Spam: true}))
	report, err = f.service.Report(t.Context(), "2026-10-24", "2026-10-24")
	require.NoError(t, err)
	require.Zero(t, report.TotalLeads)
	dash, err := f.service.Dashboard(t.Context(), "2026-10-24", "2026-10-24")
	require.NoError(t, err)
	require.Zero(t, dash.Report.TotalLeads)
	for _, src := range dash.Sources {
		require.Zero(t, src.Leads)
	}
	st, err := f.service.PriorityStatus(t.Context(), l.ID)
	require.NoError(t, err)
	require.True(t, st.Dismissed)
	require.True(t, st.Spam)

	require.NoError(t, f.service.RestorePriority(t.Context(), l.ID, f.csID))
	report, err = f.service.Report(t.Context(), "2026-10-24", "2026-10-24")
	require.NoError(t, err)
	require.Equal(t, int64(1), report.TotalLeads)
	require.Equal(t, []string{"Fulanah"}, f.priorityNames(t, ""))
	require.ErrorContains(t, f.service.RestorePriority(t.Context(), l.ID, f.csID), "tidak sedang")

	// A lead that is no longer open cannot be taken out.
	_, err = f.db.Exec(`UPDATE leads SET status = 'won' WHERE id = ?`, l.ID)
	require.NoError(t, err)
	require.ErrorContains(t, f.service.DismissPriority(t.Context(), l.ID, f.csID, models.LeadPriorityDismissRequest{Reason: "iseng_spam"}), "masih berjalan")
}

func TestHandoffTopsQueueAndClosesOnAdminReply(t *testing.T) {
	f := setupLeadFixture(t)
	f.ingest(t,
		leadEvent("in1", "message.in", "2026-10-24T03:00:00Z", map[string]string{"wa_message_id": "W1", "body": "bisa bayar cicil?"}),
		leadEvent("ho1", "handoff", "2026-10-24T03:01:00Z", map[string]string{"reason": "tanya cicilan", "summary": "minta bayar 2x"}),
	)
	// Another lead with proof of payment ranks below the handoff.
	_, err := f.db.Exec(`INSERT INTO leads (wa_chat_id, nama, stage, created_at, updated_at) VALUES ('other@s.whatsapp.net', 'Zahra', 'bukti_masuk', ?, ?)`, f.clock, f.clock)
	require.NoError(t, err)
	page, err := f.service.PriorityPage(t.Context(), "", "", 1)
	require.NoError(t, err)
	require.Len(t, page.Items, 2)
	require.Equal(t, "handoff", page.Items[0].Category)
	require.Equal(t, "CS AI butuh admin", page.Items[0].Reason)
	require.Equal(t, "tanya cicilan", page.Items[0].HandoffReason)
	require.Equal(t, "minta bayar 2x", page.Items[0].HandoffSummary)
	require.Equal(t, int64(1), page.HandoffOpen)

	summary, err := f.service.HandoffSummary(t.Context())
	require.NoError(t, err)
	require.Equal(t, int64(1), summary.Open)
	require.Equal(t, "2026-10-24T10:01:00+07:00", summary.OldestAt)
	require.Len(t, summary.Items, 1)

	// The AI's own reply does not close it; a person on the CS phone does.
	f.ingest(t, leadEvent("out1", "message.out", "2026-10-24T03:02:00Z", map[string]string{"wa_message_id": "W2", "body": "sebentar", "sender": "ai"}))
	require.Equal(t, []string{"Fulanah"}, f.priorityNames(t, "handoff"))
	f.ingest(t, leadEvent("out2", "message.out", "2026-10-24T03:10:00Z", map[string]string{"wa_message_id": "W3", "body": "bisa kak", "sender": "admin"}))
	require.Empty(t, f.priorityNames(t, "handoff"))
	var n int
	require.NoError(t, f.db.QueryRow(`SELECT COUNT(*) FROM lead_events WHERE type = 'handoff.resolved'`).Scan(&n))
	require.Equal(t, 1, n)
	summary, err = f.service.HandoffSummary(t.Context())
	require.NoError(t, err)
	require.Zero(t, summary.Open)
}

func TestHandoffManualResolveAndDismissCloseIt(t *testing.T) {
	f := setupLeadFixture(t)
	f.ingest(t, leadEvent("ho1", "handoff", "2026-10-24T03:01:00Z", map[string]string{"reason": "komplain"}))
	l := f.lead(t)
	require.NoError(t, f.service.ResolveHandoff(t.Context(), l.ID, f.csID))
	require.ErrorContains(t, f.service.ResolveHandoff(t.Context(), l.ID, f.csID), "tidak ada handoff")
	st, err := f.service.PriorityStatus(t.Context(), l.ID)
	require.NoError(t, err)
	require.False(t, st.HandoffOpen)

	// A new handoff opens again; dismissing the lead closes it too.
	f.ingest(t, leadEvent("ho2", "handoff", "2026-10-24T04:00:00Z", map[string]string{"reason": "iseng"}))
	require.Equal(t, []string{"Fulanah"}, f.priorityNames(t, "handoff"))
	f.clock = f.clock.Add(time.Hour)
	require.NoError(t, f.service.DismissPriority(t.Context(), l.ID, f.csID, models.LeadPriorityDismissRequest{Reason: "iseng_spam", Spam: true}))
	summary, err := f.service.HandoffSummary(t.Context())
	require.NoError(t, err)
	require.Zero(t, summary.Open)
	require.Empty(t, f.priorityNames(t, ""))
}
