package reports

import (
	"context"
	"time"

	"github.com/google/uuid"
)

type Service struct {
	repo *Repository
}

func NewService(repo *Repository) *Service {
	return &Service{repo: repo}
}

// Received devolve os recebimentos dos dias de from a to (datas sem hora,
// inclusivas): total líquido, por forma de pagamento e por dia. Um estorno
// conta no dia em que foi lançado, não no do pagamento original.
func (s *Service) Received(ctx context.Context, clinicID uuid.UUID, from, to time.Time) (Received, error) {
	if err := checkRange(from, to); err != nil {
		return Received{}, err
	}
	rows, err := s.repo.ReceivedRows(ctx, clinicID, from, to)
	if err != nil {
		return Received{}, err
	}
	return aggregate(from, to, rows), nil
}
