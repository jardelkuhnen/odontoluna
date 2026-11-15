package receivables

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/jardelkuhnen/odontoluna/api/internal/db"
	"github.com/jardelkuhnen/odontoluna/api/internal/payments"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/database"
	"github.com/jardelkuhnen/odontoluna/api/internal/quotes"
)

type Service struct {
	pool     *pgxpool.Pool
	repo     *Repository
	payments *payments.Service
}

func NewService(pool *pgxpool.Pool, repo *Repository, payments *payments.Service) *Service {
	return &Service{pool: pool, repo: repo, payments: payments}
}

// Installments devolve as parcelas do orçamento com o valor pago de cada uma:
// os pagamentos já descontados os estornos quitam as parcelas em ordem de
// número. Orçamento inexistente ou de outra clínica é quotes.ErrQuoteNotFound.
func (s *Service) Installments(ctx context.Context, clinicID, quoteID uuid.UUID, now time.Time) ([]InstallmentView, error) {
	b, err := s.payments.Balance(ctx, clinicID, quoteID)
	if err != nil {
		return nil, err
	}
	list, err := s.repo.List(ctx, clinicID, quoteID)
	if err != nil {
		return nil, err
	}
	return view(list, b.PaidCents-b.RefundedCents, now), nil
}

// ReplaceInstallments troca todas as parcelas de um orçamento aceito. O
// orçamento fica travado durante a troca, então duas trocas simultâneas não
// se misturam. Só orçamento aceito tem parcelas (409) e a soma tem de ser
// igual ao total (422).
func (s *Service) ReplaceInstallments(ctx context.Context, clinicID, quoteID uuid.UUID, in []InstallmentInput, now time.Time) ([]InstallmentView, error) {
	err := database.WithTx(ctx, s.pool, func(q *db.Queries) error {
		repo := NewRepository(q)
		quote, err := repo.LockQuote(ctx, clinicID, quoteID)
		if err != nil {
			return err
		}
		if quote.Status != quotes.StatusAccepted {
			return ErrQuoteNotAccepted
		}
		if err := checkInstallments(in, quote.TotalCents); err != nil {
			return err
		}
		return repo.Replace(ctx, clinicID, quoteID, in)
	})
	if err != nil {
		return nil, err
	}
	return s.Installments(ctx, clinicID, quoteID, now)
}
