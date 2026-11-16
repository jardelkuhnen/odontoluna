package receivables

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/jardelkuhnen/odontoluna/api/internal/db"
	"github.com/jardelkuhnen/odontoluna/api/internal/payments"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/database"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/httpx"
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

// rows lê as origens do recorte de dentista e busca do filtro e monta as
// linhas, com a situação em relação a now. Status e vencimento do filtro
// ainda não foram aplicados.
func (s *Service) rows(ctx context.Context, clinicID uuid.UUID, f Filter, now time.Time) ([]Row, error) {
	start, end := monthBounds(dateOf(now))
	pattern, number := f.search()
	quotes, charges, err := s.repo.Sources(ctx, clinicID, Scope{
		DentistID: f.DentistID, NamePattern: pattern, QuoteNumber: number, MonthStart: start, MonthEnd: end,
	})
	if err != nil {
		return nil, err
	}
	return buildRows(quotes, charges, now), nil
}

// List devolve a página do conjunto filtrado, nos grupos da lista, e o total
// dele.
func (s *Service) List(ctx context.Context, clinicID uuid.UUID, f Filter, page httpx.Pagination, now time.Time) ([]Row, int64, error) {
	all, err := s.rows(ctx, clinicID, f, now)
	if err != nil {
		return nil, 0, err
	}
	matched := selectRows(all, f, now)
	return pageOf(matched, page), int64(len(matched)), nil
}

// Export devolve todas as contas do conjunto filtrado, sem paginação.
func (s *Service) Export(ctx context.Context, clinicID uuid.UUID, f Filter, now time.Time) ([]Row, error) {
	all, err := s.rows(ctx, clinicID, f, now)
	if err != nil {
		return nil, err
	}
	return selectRows(all, f, now), nil
}

// Summary é o resumo do painel: os indicadores e o atraso por faixa, que não
// mudam com o filtro, e os grupos do filtro atual.
type Summary struct {
	Indicators
	Aging  []AgeBucket
	Groups Groups
}

// Summary calcula o resumo. Os indicadores e as faixas usam todas as contas
// da clínica; os grupos, o conjunto filtrado inteiro, não só a página. O
// recebido do mês é o líquido do livro pelo dia do pagamento, como o relatório
// de recebimentos.
func (s *Service) Summary(ctx context.Context, clinicID uuid.UUID, f Filter, now time.Time) (Summary, error) {
	all, err := s.rows(ctx, clinicID, Filter{}, now)
	if err != nil {
		return Summary{}, err
	}
	scoped := all
	if f.DentistID != nil || f.Q != "" {
		if scoped, err = s.rows(ctx, clinicID, f, now); err != nil {
			return Summary{}, err
		}
	}
	start, end := monthBounds(dateOf(now))
	received, err := s.repo.ReceivedInMonth(ctx, clinicID, start, end)
	if err != nil {
		return Summary{}, err
	}
	return Summary{
		Indicators: indicators(all, received, now),
		Aging:      aging(all),
		Groups:     groupTotals(selectRows(scoped, f, now)),
	}, nil
}
