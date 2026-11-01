package inventory

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/jardelkuhnen/odontoluna/api/internal/db"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/database"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/httpx"
	"github.com/jardelkuhnen/odontoluna/api/internal/procedures"
)

type Service struct {
	pool       *pgxpool.Pool
	repo       *Repository
	procedures *procedures.Service
}

func NewService(pool *pgxpool.Pool, repo *Repository, procedures *procedures.Service) *Service {
	return &Service{pool: pool, repo: repo, procedures: procedures}
}

func (s *Service) List(ctx context.Context, clinicID uuid.UUID, f ListFilter, p httpx.Pagination) ([]Material, int64, error) {
	return s.repo.List(ctx, clinicID, f, p)
}

func (s *Service) Get(ctx context.Context, clinicID, id uuid.UUID) (Material, error) {
	return s.repo.Get(ctx, clinicID, id)
}

// Create cadastra o material, sem saldo, ativo.
func (s *Service) Create(ctx context.Context, clinicID uuid.UUID, d Data) (Material, error) {
	d, err := d.normalize()
	if err != nil {
		return Material{}, err
	}
	id, err := s.repo.Create(ctx, clinicID, d)
	if err != nil {
		return Material{}, err
	}
	return s.repo.Get(ctx, clinicID, id)
}

func (s *Service) Update(ctx context.Context, clinicID, id uuid.UUID, d Data) (Material, error) {
	d, err := d.normalize()
	if err != nil {
		return Material{}, err
	}
	if err := s.repo.Update(ctx, clinicID, id, d); err != nil {
		return Material{}, err
	}
	return s.repo.Get(ctx, clinicID, id)
}

func (s *Service) Movements(ctx context.Context, clinicID, id uuid.UUID, p httpx.Pagination) ([]Movement, int64, error) {
	if _, err := s.repo.Get(ctx, clinicID, id); err != nil {
		return nil, 0, err
	}
	return s.repo.Movements(ctx, clinicID, id, p)
}

// Receive lança uma entrada de compra. O custo unitário (centavos) é
// opcional e só fica guardado.
func (s *Service) Receive(ctx context.Context, clinicID, userID, id uuid.UUID, quantity float64, unitCostCents *int64) (Material, error) {
	if msg := quantityError(quantity); msg != "" {
		return Material{}, httpx.ValidationError(map[string]string{"quantity": msg})
	}
	if _, err := s.repo.Get(ctx, clinicID, id); err != nil {
		return Material{}, err
	}
	err := s.repo.AddMovement(ctx, clinicID, NewMovement{
		MaterialID: id, Kind: KindPurchase, Quantity: quantity, UnitCostCents: unitCostCents, CreatedBy: userID,
	})
	if err != nil {
		return Material{}, err
	}
	return s.repo.Get(ctx, clinicID, id)
}

// Adjust lança a diferença entre a contagem e o saldo, com motivo. Contagem
// igual ao saldo não lança nada e é erro de validação.
func (s *Service) Adjust(ctx context.Context, clinicID, userID, id uuid.UUID, counted float64, reason string) (Material, error) {
	reason, err := cleanReason(reason)
	if err != nil {
		return Material{}, err
	}
	if counted < 0 || counted > maxQuantity || !threeDecimals(counted) {
		return Material{}, httpx.ValidationError(map[string]string{"counted": "Deve ser zero ou mais, com no máximo três casas decimais"})
	}
	err = database.WithTx(ctx, s.pool, func(q *db.Queries) error {
		repo := NewRepository(q)
		balance, err := repo.Lock(ctx, clinicID, id)
		if err != nil {
			return err
		}
		delta := adjustmentDelta(counted, balance)
		if delta == 0 {
			return httpx.ValidationError(map[string]string{"counted": "Igual ao saldo atual"})
		}
		return repo.AddMovement(ctx, clinicID, NewMovement{
			MaterialID: id, Kind: KindAdjustment, Quantity: delta, Reason: &reason, CreatedBy: userID,
		})
	})
	if err != nil {
		return Material{}, err
	}
	return s.repo.Get(ctx, clinicID, id)
}

// ProcedureMaterials devolve a ficha técnica do procedimento.
func (s *Service) ProcedureMaterials(ctx context.Context, clinicID, procedureID uuid.UUID) ([]Usage, error) {
	if _, err := s.procedures.Get(ctx, clinicID, procedureID); err != nil {
		return nil, err
	}
	return s.repo.ProcedureMaterials(ctx, clinicID, procedureID)
}

// ReplaceProcedureMaterials troca a ficha técnica do procedimento. Materiais
// repetidos somam.
func (s *Service) ReplaceProcedureMaterials(ctx context.Context, clinicID, procedureID uuid.UUID, items []Usage) ([]Usage, error) {
	if _, err := s.procedures.Get(ctx, clinicID, procedureID); err != nil {
		return nil, err
	}
	items, err := s.checkUsages(ctx, s.repo, clinicID, "items", items)
	if err != nil {
		return nil, err
	}
	err = database.WithTx(ctx, s.pool, func(q *db.Queries) error {
		return NewRepository(q).ReplaceProcedureMaterials(ctx, clinicID, procedureID, items)
	})
	if err != nil {
		return nil, err
	}
	return s.repo.ProcedureMaterials(ctx, clinicID, procedureID)
}

// ExpectedConsumption é a baixa que a ficha técnica prevê para a consulta.
func (s *Service) ExpectedConsumption(ctx context.Context, clinicID, appointmentID uuid.UUID) ([]Usage, error) {
	return s.repo.SheetConsumption(ctx, clinicID, appointmentID)
}

// RecordConsumption grava, na transação de q, a baixa da consulta concluída.
// Sem correção (corrected nil) vale a ficha técnica dos procedimentos feitos;
// com correção (mesmo vazia), ela substitui a ficha. A baixa sempre acontece,
// mesmo com saldo negativo.
func (s *Service) RecordConsumption(ctx context.Context, q *db.Queries, clinicID, userID, appointmentID uuid.UUID, corrected []Usage) error {
	repo := NewRepository(q)
	var usages []Usage
	var err error
	if corrected == nil {
		usages, err = repo.SheetConsumption(ctx, clinicID, appointmentID)
	} else {
		usages, err = s.checkUsages(ctx, repo, clinicID, "materials", corrected)
	}
	if err != nil {
		return err
	}
	for _, u := range usages {
		err := repo.AddMovement(ctx, clinicID, NewMovement{
			MaterialID: u.MaterialID, Kind: KindConsumption, Quantity: -u.Quantity,
			AppointmentID: &appointmentID, CreatedBy: userID,
		})
		if err != nil {
			return err
		}
	}
	return nil
}

// ReverseConsumption estorna, na transação de q, o que a consulta ainda tem
// baixado. Nada é editado nem apagado: o estorno é outro lançamento.
func (s *Service) ReverseConsumption(ctx context.Context, q *db.Queries, clinicID, userID, appointmentID uuid.UUID) error {
	repo := NewRepository(q)
	net, err := repo.NetConsumption(ctx, clinicID, appointmentID)
	if err != nil {
		return err
	}
	for _, u := range net {
		err := repo.AddMovement(ctx, clinicID, NewMovement{
			MaterialID: u.MaterialID, Kind: KindConsumptionReversal, Quantity: u.Quantity,
			AppointmentID: &appointmentID, CreatedBy: userID,
		})
		if err != nil {
			return err
		}
	}
	return nil
}

// RecordSessionConsumption dá baixa, na transação de q, nos materiais da
// ficha técnica de uma unidade do procedimento, por conta da sessão do plano
// registrada numa consulta já concluída. Sem ficha, não lança nada.
func (s *Service) RecordSessionConsumption(ctx context.Context, q *db.Queries, clinicID, userID, appointmentID, sessionID, procedureID uuid.UUID) error {
	repo := NewRepository(q)
	usages, err := repo.ProcedureMaterials(ctx, clinicID, procedureID)
	if err != nil {
		return err
	}
	for _, u := range usages {
		err := repo.AddMovement(ctx, clinicID, NewMovement{
			MaterialID: u.MaterialID, Kind: KindConsumption, Quantity: -u.Quantity,
			AppointmentID: &appointmentID, PlanSessionID: &sessionID, CreatedBy: userID,
		})
		if err != nil {
			return err
		}
	}
	return nil
}

// ReverseSessionConsumption estorna, na transação de q, só o que a própria
// sessão baixou (a ficha de hoje pode ser outra). Sessão sem baixa não lança
// nada.
func (s *Service) ReverseSessionConsumption(ctx context.Context, q *db.Queries, clinicID, userID, appointmentID, sessionID uuid.UUID) error {
	repo := NewRepository(q)
	net, err := repo.SessionNetConsumption(ctx, clinicID, sessionID)
	if err != nil {
		return err
	}
	for _, u := range net {
		err := repo.AddMovement(ctx, clinicID, NewMovement{
			MaterialID: u.MaterialID, Kind: KindConsumptionReversal, Quantity: u.Quantity,
			AppointmentID: &appointmentID, PlanSessionID: &sessionID, CreatedBy: userID,
		})
		if err != nil {
			return err
		}
	}
	return nil
}

// checkUsages valida quantidades, soma materiais repetidos e confere que
// todos são da clínica (de outra clínica ou inexistente é 422).
func (s *Service) checkUsages(ctx context.Context, repo *Repository, clinicID uuid.UUID, field string, in []Usage) ([]Usage, error) {
	out, err := mergeUsages(field, in)
	if err != nil {
		return nil, err
	}
	if len(out) == 0 {
		return out, nil
	}
	ids := make([]uuid.UUID, len(out))
	for i, u := range out {
		ids[i] = u.MaterialID
	}
	n, err := repo.CountInClinic(ctx, clinicID, ids)
	if err != nil {
		return nil, err
	}
	if int(n) != len(ids) {
		return nil, httpx.ValidationError(map[string]string{field: "Material não encontrado"})
	}
	return out, nil
}
