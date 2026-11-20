package reports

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

// Monthly devolve a receita líquida dos últimos months meses (do dia 1 do mais
// antigo até hoje no fuso da clínica), com a base de comparação do mês atual.
// Lê as mesmas linhas de Received, então os dois relatórios sempre batem.
func (s *Service) Monthly(ctx context.Context, clinicID uuid.UUID, now time.Time, months int) (MonthlyRevenue, error) {
	if err := checkMonths(months); err != nil {
		return MonthlyRevenue{}, err
	}
	today := localDate(now, br.SaoPaulo)
	from, to := monthlyWindow(today, months)
	rows, err := s.repo.ReceivedRows(ctx, clinicID, from, to)
	if err != nil {
		return MonthlyRevenue{}, err
	}
	return aggregateMonthly(today, months, rows), nil
}
