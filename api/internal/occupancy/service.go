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

// Heatmap devolve a ocupação por dia da semana e hora nas últimas weeks
// semanas inteiras (a semana em andamento não entra), no fuso da clínica.
func (s *Service) Heatmap(ctx context.Context, clinicID uuid.UUID, now time.Time, weeks int) (Heatmap, error) {
	if err := checkWeeks(weeks); err != nil {
		return Heatmap{}, err
	}
	loc := br.SaoPaulo
	today := localDay(now, loc)
	windowFrom := windowStart(today, 1).AddDate(0, 0, -7*weeks)
	windowTo := windowStart(today, 1)
	hours, err := s.repo.Hours(ctx, clinicID)
	if err != nil {
		return Heatmap{}, err
	}
	rooms, err := s.repo.Rooms(ctx, clinicID)
	if err != nil {
		return Heatmap{}, err
	}
	appts, err := s.repo.Appointments(ctx, clinicID, at(windowFrom, 0, loc), at(windowTo, 0, loc))
	if err != nil {
		return Heatmap{}, err
	}
	return computeHeatmap(today, weeks, loc, hours, rooms, appts), nil
}
