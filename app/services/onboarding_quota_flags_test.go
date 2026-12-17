package services

import (
	"database/sql"
	"testing"
	"time"

	"github.com/maulanashalihin/laju-go/app/queries"
	"github.com/stretchr/testify/require"
)

// The page shows follow-up and exception buttons from these flags, so they
// must open on the same day the server starts accepting the action.
func TestQuotaFlagsFollowPhaseDays(t *testing.T) {
	start := time.Date(2026, 12, 1, 10, 0, 0, 0, onboardingWIB)
	row := queries.OnboardingClassControlRow{
		KelasID: 1, KelasNama: "Kelas A", Tipe: "Reguler", Kapasitas: 10, JumlahSantri: 3, IsAktif: 1,
		GuruID: sql.NullInt64{Int64: 1, Valid: true}, Jadwal: "Sabtu 19.30", FirstCaseAt: start,
		TargetKuota: sql.NullInt64{Int64: 6, Valid: true},
	}
	at := func(day int) time.Time { return start.AddDate(0, 0, day) }

	m := quotaRowToModel(row, at(onboardingFaseFill-1))
	require.False(t, m.CanSendAlert)
	require.Equal(t, onboardingFaseFill, m.VacancyMulaiHari)
	require.True(t, quotaRowToModel(row, at(onboardingFaseFill)).CanSendAlert)

	require.False(t, quotaRowToModel(row, at(onboardingFasePush-1)).CanFollowUp)
	require.True(t, quotaRowToModel(row, at(onboardingFasePush)).CanFollowUp)

	require.False(t, quotaRowToModel(row, at(onboardingFaseResolve-1)).CanException)
	require.True(t, quotaRowToModel(row, at(onboardingFaseResolve)).CanException)

	full := row
	full.JumlahSantri = 6
	require.False(t, quotaRowToModel(full, at(onboardingFaseResolve)).CanException, "quota met: no exception needed")
	approved := row
	approved.ExceptionApprovedAt = sql.NullTime{Time: start, Valid: true}
	require.False(t, quotaRowToModel(approved, at(onboardingFaseResolve)).CanException, "already approved")
	running := row
	running.Berjalan = true
	m = quotaRowToModel(running, at(onboardingFaseResolve))
	require.False(t, m.CanFollowUp)
	require.False(t, m.CanException)
}
