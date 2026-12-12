package queries

import (
 "context"
 "database/sql"
 "fmt"
 "time"
)

// Dashboard uses distinct date semantics: created_at for acquisition, converted_at for closing.
func (q *Queries) ListLeadDashboardClosings(ctx context.Context, from, to time.Time) ([]time.Time, error) {
 rows, err := q.db.QueryContext(ctx, `SELECT converted_at FROM leads WHERE status = 'won' AND converted_at >= ? AND converted_at < ? ORDER BY converted_at`, from.UTC(), to.UTC())
 if err != nil { return nil, err }
 defer rows.Close()
 out := make([]time.Time, 0)
 for rows.Next() {
  var converted time.Time
  if err := rows.Scan(&converted); err != nil { return nil, err }
  out = append(out, converted)
 }
 return out, rows.Err()
}

func (q *Queries) LeadDashboardCreatedCount(ctx context.Context, from, to time.Time) (int64, error) {
 var n int64
 err := q.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM leads WHERE created_at >= ? AND created_at < ? AND `+leadCountedInFunnelSQL, from.UTC(), to.UTC()).Scan(&n)
 return n, err
}

func (q *Queries) LeadDashboardReviewCount(ctx context.Context, from, to time.Time) (int64, error) {
 var n int64
 err := q.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM leads WHERE status = 'open' AND needs_review = 1 AND created_at >= ? AND created_at < ? AND `+leadCountedInFunnelSQL, from.UTC(), to.UTC()).Scan(&n)
 return n, err
}

type LeadDashboardQueueCount struct {
 Status string
 Count int64
}

// Queue state is current workload, intentionally not filtered by lead acquisition date.
func (q *Queries) LeadDashboardQueue(ctx context.Context) ([]LeadDashboardQueueCount, error) {
 rows, err := q.db.QueryContext(ctx, `SELECT status, COUNT(*) FROM lead_followups WHERE status IN ('pending_approval', 'approved', 'failed') GROUP BY status`)
 if err != nil { return nil, err }
 defer rows.Close()
 out := []LeadDashboardQueueCount{}
 for rows.Next() {
  var r LeadDashboardQueueCount
  if err := rows.Scan(&r.Status, &r.Count); err != nil { return nil, err }
  out = append(out, r)
 }
 return out, rows.Err()
}

type LeadDashboardPriorityRow struct {
 ID int64
 Nama string
 Stage string
 NeedsReview bool
 LastInbound sql.NullTime
 LastOutbound sql.NullTime
 CreatedAt time.Time
 // Category is handoff, verify, convert, review, or reply.
 Category string
 HandoffAt sql.NullTime
 HandoffReason string
 HandoffSummary string
 Spam bool
}

// leadHandoffOpenSQL: the CS AI asked for a human and nobody has answered yet.
const leadHandoffOpenSQL = `(handoff_at IS NOT NULL AND handoff_resolved_at IS NULL)`

// leadPriorityDismissedSQL: CS took the lead out of the queue and it has not
// written again (or been handed off again) since.
const leadPriorityDismissedSQL = `(priority_dismissed_at IS NOT NULL
 AND (last_inbound_at IS NULL OR last_inbound_at <= priority_dismissed_at)
 AND (handoff_at IS NULL OR handoff_at <= priority_dismissed_at))`

// leadCountedInFunnelSQL excludes leads marked spam from cohort reports. A
// spam lead that still closed is real, so it is counted.
const leadCountedInFunnelSQL = `(spam_at IS NULL OR status = 'won')`

// Reasons are mutually exclusive and follow one precedence everywhere.
const leadPriorityCategorySQL = `CASE WHEN ` + leadHandoffOpenSQL + ` THEN 'handoff'
 WHEN stage = 'bukti_masuk' THEN 'verify'
 WHEN stage = 'terverifikasi' THEN 'convert'
 WHEN needs_review = 1 THEN 'review' ELSE 'reply' END`

// Sort by precedence, not by the category name (alphabetical order would
// put "convert" before "verify").
const leadPriorityRankSQL = `CASE WHEN ` + leadHandoffOpenSQL + ` THEN 0
 WHEN stage = 'bukti_masuk' THEN 1
 WHEN stage = 'terverifikasi' THEN 2
 WHEN needs_review = 1 THEN 3 ELSE 4 END`

// A handoff waits from the moment the CS AI raised it.
const leadPriorityActivitySQL = `COALESCE(CASE WHEN ` + leadHandoffOpenSQL + ` THEN handoff_at END, last_inbound_at, created_at)`

const leadPriorityFromSQL = ` FROM leads WHERE status = 'open' AND NOT ` + leadPriorityDismissedSQL + ` AND (
 ` + leadHandoffOpenSQL + ` OR stage IN ('bukti_masuk','terverifikasi') OR needs_review = 1 OR
 (last_inbound_at IS NOT NULL AND (last_outbound_at IS NULL OR last_inbound_at > last_outbound_at))
 )`

const leadPriorityColumnsSQL = `SELECT id, COALESCE(NULLIF(nama, ''), NULLIF(wa_name, ''), 'Lead L-' || id),
 stage, needs_review, last_inbound_at, last_outbound_at, created_at, ` + leadPriorityCategorySQL + `,
 handoff_at, handoff_reason, handoff_summary, spam_at IS NOT NULL`

func scanLeadPriorityRows(rows *sql.Rows, capacity int) ([]LeadDashboardPriorityRow, error) {
 defer rows.Close()
 out := make([]LeadDashboardPriorityRow, 0, capacity)
 for rows.Next() {
  var r LeadDashboardPriorityRow
  if err := rows.Scan(&r.ID, &r.Nama, &r.Stage, &r.NeedsReview, &r.LastInbound, &r.LastOutbound, &r.CreatedAt,
   &r.Category, &r.HandoffAt, &r.HandoffReason, &r.HandoffSummary, &r.Spam); err != nil {
   return nil, err
  }
  out = append(out, r)
 }
 return out, rows.Err()
}

// A bounded global action queue, not a sample of a selected acquisition cohort.
func (q *Queries) LeadDashboardPriorities(ctx context.Context) ([]LeadDashboardPriorityRow, error) {
 rows, err := q.db.QueryContext(ctx, leadPriorityColumnsSQL+leadPriorityFromSQL+
  ` ORDER BY `+leadPriorityRankSQL+`, `+leadPriorityActivitySQL+` DESC, id DESC LIMIT 12`)
 if err != nil { return nil, err }
 return scanLeadPriorityRows(rows, 12)
}

// Count only follow-ups whose full 72-hour response window has elapsed.
func (q *Queries) LeadDashboardMaturedFollowups(ctx context.Context, from, to, cutoff time.Time) (eligible, replied int64, err error) {
 err = q.db.QueryRowContext(ctx, `SELECT COUNT(*),
 COALESCE(SUM(CASE WHEN EXISTS (
   SELECT 1 FROM lead_messages m WHERE m.lead_id = f.lead_id AND m.direction = 'in'
   AND datetime(m.sent_at) > datetime(f.sent_at)
   AND datetime(m.sent_at) <= datetime(f.sent_at, '+72 hours')
  ) THEN 1 ELSE 0 END), 0)
 FROM lead_followups f JOIN leads l ON l.id = f.lead_id
 WHERE f.status = 'sent' AND f.sent_at >= ? AND f.sent_at < ? AND f.sent_at <= ?
 AND (l.spam_at IS NULL OR l.status = 'won')`,
 from.UTC(), to.UTC(), cutoff.UTC()).Scan(&eligible, &replied)
 return
}

// LeadDashboardPriorityPage returns the entire actionable queue in bounded pages.
// Reasons are mutually exclusive and follow the same precedence as the dashboard.
func (q *Queries) LeadDashboardPriorityPage(ctx context.Context, search, reason string, limit, offset int) ([]LeadDashboardPriorityRow, int64, error) {
 where := leadPriorityFromSQL
 args := []any{}
 if reason != "" {
  where += " AND (" + leadPriorityCategorySQL + ") = ?"
  args = append(args, reason)
 }
 where, args = leadSearchFilter(where, args, search)
 var total int64
 if err := q.db.QueryRowContext(ctx, "SELECT COUNT(*)"+where, args...).Scan(&total); err != nil {
  return nil, 0, err
 }
 sqlQuery := leadPriorityColumnsSQL + where + " ORDER BY " + leadPriorityRankSQL +
  ", " + leadPriorityActivitySQL + " ASC, id ASC LIMIT ? OFFSET ?"
 rows, err := q.db.QueryContext(ctx, sqlQuery, append(args, limit, offset)...)
 if err != nil { return nil, 0, fmt.Errorf("list lead priorities: %w", err) }
 out, err := scanLeadPriorityRows(rows, limit)
 return out, total, err
}

func leadSearchFilter(where string, args []any, search string) (string, []any) {
 if search == "" { return where, args }
 where += " AND (LOWER(COALESCE(nama,'')) LIKE ? OR LOWER(COALESCE(wa_name,'')) LIKE ? OR CAST(id AS TEXT) LIKE ?)"
 term := "%" + search + "%"
 return where, append(args, term, term, term)
}
