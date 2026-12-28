package models

// LeadDashboard is the read-only CRM operating and acquisition overview.
type LeadDashboardDay struct {
 Day string `json:"day"`
 Leads int64 `json:"leads"`
 Closing int64 `json:"closing"`
}

type LeadDashboardPriority struct {
 ID int64 `json:"id"`
 Name string `json:"name"`
 Stage string `json:"stage"`
 // Category is handoff, verify, convert, review, or reply.
 Category string `json:"category"`
 Reason string `json:"reason"`
 ActivityAt string `json:"activity_at"`
 // Handoff fields are set only for an open CS AI handoff.
 HandoffReason string `json:"handoff_reason,omitempty"`
 HandoffSummary string `json:"handoff_summary,omitempty"`
 Spam bool `json:"spam"`
}

// LeadHandoffSummary is the open CS AI handoff count for the dashboard card.
type LeadHandoffSummary struct {
 Open int64 `json:"open"`
 // OldestAt is when the longest-waiting open handoff was raised (RFC3339, WIB).
 OldestAt string `json:"oldest_at"`
 Items []LeadDashboardPriority `json:"items"`
}

// LeadDismissedPriority is a lead CS took out of the priority queue.
type LeadDismissedPriority struct {
 ID int64 `json:"id"`
 Name string `json:"name"`
 Stage string `json:"stage"`
 Reason string `json:"reason"`
 ReasonLabel string `json:"reason_label"`
 DismissedAt string `json:"dismissed_at"`
 Spam bool `json:"spam"`
}

// LeadPriorityDismissRequest takes a lead out of the queue (PRD: Prioritas Lead).
type LeadPriorityDismissRequest struct {
 Reason string `json:"reason"`
 Note string `json:"note"`
 Spam bool `json:"spam"`
}

// LeadPriorityStatus is the queue state shown on the lead page.
type LeadPriorityStatus struct {
 Dismissed bool `json:"dismissed"`
 DismissedAt string `json:"dismissed_at"`
 DismissedReason string `json:"dismissed_reason"`
 Spam bool `json:"spam"`
 HandoffOpen bool `json:"handoff_open"`
 HandoffAt string `json:"handoff_at"`
 HandoffReason string `json:"handoff_reason"`
 HandoffSummary string `json:"handoff_summary"`
}

type LeadDashboard struct {
 From string `json:"from"`
 To string `json:"to"`
 Report *LeadReport `json:"report"`
 ClosingPeriod int64 `json:"closing_period"`
 PreviousLeads int64 `json:"previous_leads"`
 PreviousClosing int64 `json:"previous_closing"`
 ReviewCount int64 `json:"review_count"`
 Daily []LeadDashboardDay `json:"daily"`
 FollowupPending int64 `json:"followup_pending"`
 FollowupApproved int64 `json:"followup_approved"`
 FollowupFailed int64 `json:"followup_failed"`
 FollowupEligible int64 `json:"followup_eligible"`
 FollowupReplied int64 `json:"followup_replied"`
 Priorities []LeadDashboardPriority `json:"priorities"`
 Handoff LeadHandoffSummary `json:"handoff"`
 // Sources is the period cohort per lead source (landing page / iklan).
 Sources []LeadSourceStat `json:"sources"`
 Insights []string `json:"insights"`
}

// LeadClosingPenanganan compares closings the CS AI finished alone with those
// an admin helped, for leads created in a period.
type LeadClosingPenanganan struct {
 // Closing = AI + AdminSapa + AdminBalas + Form + TanpaAI.
 Closing int64 `json:"closing"`
 AI int64 `json:"ai"`
 AdminSapa int64 `json:"admin_sapa"`
 AdminBalas int64 `json:"admin_balas"`
 Form int64 `json:"form"`
 TanpaAI int64 `json:"tanpa_ai"`
 // DilayaniAI and DibantuAdmin count leads of any status: they are the
 // denominators of the two closing rates.
 DilayaniAI int64 `json:"dilayani_ai"`
 DibantuAdmin int64 `json:"dibantu_admin"`
 Program []LeadClosingProgram `json:"program"`
 Tahap []LeadClosingTahap `json:"tahap"`
}

// LeadClosingProgram is the CS AI result in one CRM program.
type LeadClosingProgram struct {
 ID int64 `json:"id"`
 Nama string `json:"nama"`
 Dilayani int64 `json:"dilayani"`
 Closing int64 `json:"closing"`
}

// LeadClosingTahap is the admin result by the lead stage when an admin first wrote.
type LeadClosingTahap struct {
 Stage string `json:"stage"`
 Dimasuki int64 `json:"dimasuki"`
 Closing int64 `json:"closing"`
}

type LeadPriorityPage struct {
 Items []LeadDashboardPriority `json:"items"`
 Total int64 `json:"total"`
 Page int `json:"page"`
 PerPage int `json:"per_page"`
 Query string `json:"query"`
 Reason string `json:"reason"`
 // View is "" (the queue) or "dikeluarkan" (dismissed leads).
 View string `json:"view"`
 Dismissed []LeadDismissedPriority `json:"dismissed"`
 HandoffOpen int64 `json:"handoff_open"`
}
