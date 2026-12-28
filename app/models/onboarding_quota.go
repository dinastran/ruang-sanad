package models

type OnboardingQuotaBoard struct {
	Classes  []OnboardingQuotaClass `json:"classes"`
	Total    int64                  `json:"total"`
	Page     int64                  `json:"page"`
	PageSize int64                  `json:"page_size"`
}

type OnboardingQuotaClass struct {
	KelasID          int64  `json:"kelas_id"`
	Nama             string `json:"nama"`
	Tipe             string `json:"tipe"`
	Private          bool   `json:"private"`
	Kapasitas        int64  `json:"kapasitas"`
	JumlahSantri     int64  `json:"jumlah_santri"`
	KandidatAktif    int64  `json:"kandidat_aktif"`
	TargetKuota      int64  `json:"target_kuota"`
	SuggestedTarget  int64  `json:"suggested_target"`
	Kekurangan       int64  `json:"kekurangan"`
	FirstCandidateAt string `json:"first_candidate_at"`
	Day              int    `json:"day"`
	Phase            string `json:"phase"`
	VacancyRequired  bool   `json:"vacancy_required"`
	VacancySentAt    string `json:"vacancy_sent_at"`
	CanSendAlert     bool   `json:"can_send_alert"`
	// CanFollowUp / CanException mirror the ClassAction rules so the page
	// never shows a button the server would refuse.
	CanFollowUp         bool   `json:"can_follow_up"`
	CanException        bool   `json:"can_exception"`
	VacancyMulaiHari    int    `json:"vacancy_mulai_hari"`
	ExceptionApproved   bool   `json:"exception_approved"`
	ExceptionReason     string `json:"exception_reason"`
	ExceptionApprovedAt string `json:"exception_approved_at"`
	ExceptionApprovedBy int64  `json:"exception_approved_by"`
	GuruConfirmed       bool   `json:"guru_confirmed"`
	JadwalConfirmed     bool   `json:"jadwal_confirmed"`
	CanStart            bool   `json:"can_start"`
	IsActive            bool   `json:"is_active"`
	VacancyText         string `json:"vacancy_text"`
	// Berjalan: the class already holds meetings; new santri join it while it
	// stays within its kapasitas, without a quota target.
	Berjalan bool `json:"berjalan"`
}

type OnboardingQuotaAction struct {
	ID        int64  `json:"id"`
	EventType string `json:"event_type"`
	Note      string `json:"note"`
	ActorName string `json:"actor_name"`
	CreatedAt string `json:"created_at"`
}

type OnboardingClassMember struct {
	ID           int64  `json:"id"`
	Nama         string `json:"nama"`
	IDMahasantri string `json:"id_mahasantri"`
	Status       string `json:"status"`
	Stage        string `json:"stage"`
}

type OnboardingClassMembers struct {
	KelasID  int64                   `json:"kelas_id"`
	Nama     string                  `json:"nama"`
	Members  []OnboardingClassMember `json:"members"`
	Total    int64                   `json:"total"`
	Page     int64                   `json:"page"`
	PageSize int64                   `json:"page_size"`
}
