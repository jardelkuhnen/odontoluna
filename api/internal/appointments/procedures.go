package appointments

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"

	"github.com/jardelkuhnen/odontoluna/api/internal/db"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/database"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/httpx"
	"github.com/jardelkuhnen/odontoluna/api/internal/procedures"
)

// Procedures devolve o que foi feito na consulta: as linhas lançadas à mão e
// as geradas pelas sessões do plano.
func (s *Service) Procedures(ctx context.Context, clinicID, appointmentID uuid.UUID) ([]PerformedProcedure, error) {
	if _, err := s.repo.Get(ctx, clinicID, appointmentID); err != nil {
		return nil, err
	}
	return s.repo.Procedures(ctx, clinicID, appointmentID)
}

// ReplaceProcedures troca as linhas lançadas à mão pelas informadas. As
// linhas das sessões do plano ficam como estão: elas seguem o registro e o
// desfazer da sessão. Consulta concluída, cancelada ou com falta não muda
// (ErrProceduresLocked).
func (s *Service) ReplaceProcedures(ctx context.Context, clinicID, userID, appointmentID uuid.UUID, entries []ProcedureEntry) ([]PerformedProcedure, error) {
	appt, err := s.repo.Get(ctx, clinicID, appointmentID)
	if err != nil {
		return nil, err
	}
	if appt.Status.Final() {
		return nil, ErrProceduresLocked
	}
	fields := map[string]string{}
	for i, e := range entries {
		if msg := quantityError(e.Quantity); msg != "" {
			fields[fmt.Sprintf("items[%d].quantity", i)] = msg
		}
		if _, err := s.procedures.Get(ctx, clinicID, e.ProcedureID); errors.Is(err, procedures.ErrProcedureNotFound) {
			fields[fmt.Sprintf("items[%d].procedure_id", i)] = "Procedimento não encontrado"
		} else if err != nil {
			return nil, err
		}
	}
	if len(fields) > 0 {
		return nil, httpx.ValidationError(fields)
	}
	err = database.WithTx(ctx, s.pool, func(q *db.Queries) error {
		repo := NewRepository(q)
		if err := repo.DeleteManualProcedures(ctx, clinicID, appointmentID); err != nil {
			return err
		}
		for _, e := range entries {
			if err := repo.InsertProcedure(ctx, clinicID, userID, appointmentID, e.ProcedureID, nil, e.Quantity); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return s.repo.Procedures(ctx, clinicID, appointmentID)
}

// RecordSessionProcedure grava, na transação de q, a linha de uma sessão do
// plano (uma unidade do procedimento do item). Quem registra a sessão chama
// aqui, para a consulta e a sessão nunca divergirem. Em consulta já
// concluída, a sessão dá a baixa de estoque na hora, a menos que a consulta
// já tenha o procedimento lançado: aí a baixa da conclusão já o cobriu.
func (s *Service) RecordSessionProcedure(ctx context.Context, q *db.Queries, clinicID, userID, appointmentID, sessionID, procedureID, planItemID uuid.UUID) error {
	repo := NewRepository(q)
	appt, err := repo.Get(ctx, clinicID, appointmentID)
	if err != nil {
		return err
	}
	lines, err := repo.Procedures(ctx, clinicID, appointmentID)
	if err != nil {
		return err
	}
	if err := repo.InsertProcedure(ctx, clinicID, userID, appointmentID, procedureID, &planItemID, 1); err != nil {
		return err
	}
	if appt.Status != StatusCompleted || coversProcedure(lines, procedureID) {
		return nil
	}
	return s.inventory.RecordSessionConsumption(ctx, q, clinicID, userID, appointmentID, sessionID, procedureID)
}

// RemoveSessionProcedure apaga, na transação de q, a linha da sessão desfeita.
// Em consulta concluída, estorna só o que a própria sessão baixou.
func (s *Service) RemoveSessionProcedure(ctx context.Context, q *db.Queries, clinicID, userID, appointmentID, sessionID, planItemID uuid.UUID) error {
	repo := NewRepository(q)
	if err := repo.DeleteSessionProcedure(ctx, clinicID, appointmentID, planItemID); err != nil {
		return err
	}
	appt, err := repo.Get(ctx, clinicID, appointmentID)
	if err != nil {
		return err
	}
	if appt.Status != StatusCompleted {
		return nil
	}
	return s.inventory.ReverseSessionConsumption(ctx, q, clinicID, userID, appointmentID, sessionID)
}

// coversProcedure diz se alguma linha da consulta já é do procedimento.
func coversProcedure(lines []PerformedProcedure, procedureID uuid.UUID) bool {
	for _, l := range lines {
		if l.ProcedureID == procedureID {
			return true
		}
	}
	return false
}
