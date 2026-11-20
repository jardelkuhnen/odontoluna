package occupancy

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/jardelkuhnen/odontoluna/api/internal/platform/br"
)

type Service struct {
	repo *Repository
}

func NewService(repo *Repository) *Service {
	return &Service{repo: repo}
}

// Get devolve a ocupação das últimas weeks semanas (segunda a domingo; a
// atual vai só até hoje, no fuso da clínica), no total e por sala.
func (s *Service) Get(ctx context.Context, clinicID uuid.UUID, now time.Time, weeks int) (Occupancy, error) {
	if err := checkWeeks(weeks); err != nil {
		return Occupancy{}, err
	}
	loc := br.SaoPaulo
	today := localDay(now, loc)
	from := at(windowStart(today, weeks), 0, loc)
	to := at(today.AddDate(0, 0, 1), 0, loc)

	hours, err := s.repo.Hours(ctx, clinicID)
	if err != nil {
		return Occupancy{}, err
	}
	rooms, err := s.repo.Rooms(ctx, clinicID)
	if err != nil {
		return Occupancy{}, err
	}
	appts, err := s.repo.Appointments(ctx, clinicID, from, to)
	if err != nil {
		return Occupancy{}, err
	}
	return compute(today, weeks, loc, hours, rooms, appts), nil
}
