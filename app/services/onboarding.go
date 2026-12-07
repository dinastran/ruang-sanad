package services

import (
	"context"
	"database/sql"
	"time"

	"github.com/maulanashalihin/laju-go/app/models"
	"github.com/maulanashalihin/laju-go/app/queries"
)

const OnboardingStageBaru = "onboarding_baru"

var onboardingWIB = time.FixedZone("WIB", 7*60*60)

// OnboardingBatasHari: a new santri must start class by the end of H+7
// (registration calendar date in WIB is H0). Cases opened before this rule
// keep the deadline stored on them (H+14).
const OnboardingBatasHari = 7

// onboardingRawanHari is the at-risk window: the last days before a deadline.
const onboardingRawanHari = 3

// OnboardingDeadline is the exclusive midnight boundary after the last day.
func OnboardingDeadline(registeredAt time.Time) time.Time {
	local := registeredAt.In(onboardingWIB)
	midnight := time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, onboardingWIB)
	return midnight.AddDate(0, 0, OnboardingBatasHari+1).UTC()
}

// onboardingRawan is true in the last onboardingRawanHari calendar days
// before the case's own deadline (not yet overdue).
func onboardingRawan(deadline, now time.Time) bool {
	if !now.Before(deadline) {
		return false
	}
	return onboardingCalendarDays(now, deadline) <= onboardingRawanHari
}

// OpenInitialOnboarding runs within the santri creation transaction.
// Failed insert/activity recording aborts both santri and onboarding creation.
func OpenInitialOnboarding(ctx context.Context, q *queries.Querier, santriID, actorID int64, registeredAt time.Time) error {
	registeredAt = registeredAt.UTC()
	result, err := q.CreateOnboardingCase(ctx, queries.CreateOnboardingCaseParams{
		SantriID: santriID, RegisteredAt: registeredAt,
		DeadlineAt: OnboardingDeadline(registeredAt),
		CreatedAt:  registeredAt, UpdatedAt: registeredAt,
	})
	if err != nil {
		return err
	}
	caseID, err := result.LastInsertId()
	if err != nil {
		return err
	}
	return q.CreateOnboardingActivity(ctx, queries.CreateOnboardingActivityParams{
		CaseID:      caseID,
		ActorUserID: sql.NullInt64{Int64: actorID, Valid: actorID > 0},
		EventType:   "onboarding.created", ToStage: OnboardingStageBaru,
		CreatedAt: registeredAt,
	})
}

type OnboardingService struct{ querier *queries.Querier }

func NewOnboardingService(q *queries.Querier) *OnboardingService {
	return &OnboardingService{querier: q}
}

// The endpoint is intentionally capped until PR 2 adds cursor pagination.
func (s *OnboardingService) List(ctx context.Context) ([]models.OnboardingCaseListItem, error) {
	rows, err := s.querier.ListOnboardingCases(ctx, 100)
	if err != nil {
		return nil, err
	}
	out := make([]models.OnboardingCaseListItem, 0, len(rows))
	for _, r := range rows {
		out = append(out, models.OnboardingCaseListItem{
			ID: r.ID, SantriID: r.SantriID, Nama: r.Nama, IDMahasantri: r.IDMahasantri, Stage: r.Stage,
			RegisteredAt: r.RegisteredAt.In(onboardingWIB).Format(time.RFC3339),
			DeadlineAt:   r.DeadlineAt.In(onboardingWIB).Format(time.RFC3339),
		})
	}
	return out, nil
}
