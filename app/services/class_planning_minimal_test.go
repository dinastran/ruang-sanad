package services

import (
	"testing"

	"github.com/maulanashalihin/laju-go/app/queries"
	"github.com/stretchr/testify/require"
)

// A new 1x/pekan class may start with 5 ikhwan or 6 akhwat; 2x/pekan keeps 8.
func TestMinimalBukaKelasBaru(t *testing.T) {
	require.Equal(t, 5, minimalBukaKelas("L", 1))
	require.Equal(t, 6, minimalBukaKelas("P", 1))
	require.Equal(t, 8, minimalBukaKelas("L", 2))
	require.Equal(t, 8, minimalBukaKelas("P", 2))

	p := planningBase() // akhwat, 2x/pekan, 8 santri
	p.Frequency, p.Slots = 1, p.Slots[:1]
	p.Teacher.Available = p.Teacher.Available[:1]
	p.Candidates = p.Candidates[:6]
	require.False(t, hasPlanningCode(ValidatePlanningActivation(p), "MIN_QUOTA_NOT_MET"), "6 akhwat open a 1x class")
	p.Candidates = p.Candidates[:5]
	require.True(t, hasPlanningCode(ValidatePlanningActivation(p), "MIN_QUOTA_NOT_MET"))

	require.EqualValues(t, 5, suggestedQuotaKelas(queries.OnboardingClassControlRow{Tipe: "Reguler", Kapasitas: 15, JenisKelamin: "L", Frekuensi: "1x/pekan"}))
	require.EqualValues(t, 6, suggestedQuotaKelas(queries.OnboardingClassControlRow{Tipe: "Reguler", Kapasitas: 15, JenisKelamin: "P", Frekuensi: "1x"}))
	require.EqualValues(t, 10, suggestedQuotaKelas(queries.OnboardingClassControlRow{Tipe: "Reguler", Kapasitas: 15, JenisKelamin: "P", Frekuensi: "2x/pekan"}))
	require.EqualValues(t, 1, suggestedQuotaKelas(queries.OnboardingClassControlRow{Tipe: "Private", Kapasitas: 15, JenisKelamin: "P", Frekuensi: "1x/pekan"}))
}

func TestPlanningMatchingKelasBaru1xMulaiDariLimaIkhwan(t *testing.T) {
	p := matchingSnapshot(5)
	for i := range p.Demand {
		p.Demand[i].Gender = "L"
		p.Demand[i].Frequency = "1x/pekan"
		p.Demand[i].OfferDays = "2"
	}
	r := PlanMatchingPreview("2026-10-31", p)
	require.NotEmpty(t, r.Suggestions)
	require.Equal(t, 5, r.Suggestions[0].MinimumToStart)
	require.NotEqual(t, "needs_quota", r.Suggestions[0].State, "5 ikhwan meet the 1x/pekan minimum")
}
