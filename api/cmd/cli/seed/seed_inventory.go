package seed

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/jardelkuhnen/odontoluna/api/internal/appointments"
	"github.com/jardelkuhnen/odontoluna/api/internal/db"
	"github.com/jardelkuhnen/odontoluna/api/internal/inventory"
	"github.com/jardelkuhnen/odontoluna/api/internal/patients"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/httpx"
	"github.com/jardelkuhnen/odontoluna/api/internal/procedures"
	"github.com/jardelkuhnen/odontoluna/api/internal/rooms"
	"github.com/jardelkuhnen/odontoluna/api/internal/users"
)

// demoMaterial é um material do estoque demo. purchase é a entrada de compra
// inicial, com custo unitário em centavos.
type demoMaterial struct {
	name     string
	unit     inventory.Unit
	min      float64
	purchase float64
	costCts  int64
}

var demoMaterials = []demoMaterial{
	{"Luvas", inventory.UnitPair, 10, 40, 150},
	{"Elástico", inventory.UnitUnit, 20, 10, 20},
	{"Bráquete", inventory.UnitUnit, 20, 50, 900},
	{"Resina", inventory.UnitG, 10, 40, 800},
	{"Anestésico", inventory.UnitUnit, 10, 30, 450},
	{"Sugador", inventory.UnitUnit, 20, 60, 40},
	{"Fio ortodôntico", inventory.UnitUnit, 5, 15, 700},
	{"Máscara", inventory.UnitUnit, 20, 120, 60},
}

// demoSheet é a ficha técnica de um procedimento: material → quantidade.
type demoSheet struct {
	code  string
	items map[string]float64
}

var demoSheets = []demoSheet{
	{"PREV-CLEAN", map[string]float64{"Luvas": 1, "Máscara": 1, "Sugador": 1}},
	{"REST-COMP", map[string]float64{"Luvas": 1, "Resina": 2, "Anestésico": 1, "Sugador": 1, "Máscara": 1}},
	{"ORTO-CERAM", map[string]float64{"Luvas": 1, "Bráquete": 20, "Fio ortodôntico": 2, "Máscara": 1}},
	{"ORTO-REVIEW", map[string]float64{"Luvas": 1, "Elástico": 2, "Máscara": 1}},
}

// demoDone é o que foi feito em consultas concluídas da agenda demo, pelo
// motivo da consulta: procedimento do catálogo e quantidade.
var demoDone = map[string]struct {
	code string
	qty  float64
}{
	"Limpeza e profilaxia":    {"PREV-CLEAN", 1},
	"Restauração do dente 36": {"REST-COMP", 2},
	"Tratamento periodontal":  {"PERIO-SCAL", 1},
	"Avaliação ortodôntica":   {"DX-STUDY", 1},
}

// demoLowGloves é a contagem de luvas, feita no fim do seed, que deixa o
// material abaixo do mínimo (o elástico fica negativo pelas manutenções).
const demoLowGloves = 3

// seedInventory grava os materiais, as fichas técnicas e as entradas de
// compra. Roda antes das consultas serem concluídas, para a baixa sair delas.
// Se a clínica já tem materiais, não faz nada.
func seedInventory(ctx context.Context, pool *pgxpool.Pool, clinicID uuid.UUID) error {
	q := db.New(pool)
	proceduresSvc := procedures.NewService(pool, procedures.NewRepository(q))
	svc := inventory.NewService(pool, inventory.NewRepository(q), proceduresSvc)
	dentist, err := q.GetUserByEmail(ctx, demoUsers[1].email)
	if err != nil {
		return fmt.Errorf("get demo dentist: %w", err)
	}
	have, _, err := svc.List(ctx, clinicID, inventory.ListFilter{}, httpx.Pagination{Page: 1, PageSize: 1})
	if err != nil {
		return fmt.Errorf("list materials: %w", err)
	}
	if len(have) > 0 {
		return nil
	}
	ids := map[string]uuid.UUID{}
	for _, m := range demoMaterials {
		created, err := svc.Create(ctx, clinicID, inventory.Data{Name: m.name, Unit: m.unit, MinStock: m.min, Active: true})
		if err != nil {
			return fmt.Errorf("create material %q: %w", m.name, err)
		}
		ids[m.name] = created.ID
		cost := m.costCts
		if _, err := svc.Receive(ctx, clinicID, dentist.ID, created.ID, m.purchase, &cost); err != nil {
			return fmt.Errorf("receive material %q: %w", m.name, err)
		}
	}
	catalog := map[string]uuid.UUID{}
	for _, sh := range demoSheets {
		procID, err := procedureIDByCode(ctx, proceduresSvc, clinicID, sh.code, catalog)
		if err != nil {
			return err
		}
		var items []inventory.Usage
		for name, qty := range sh.items {
			items = append(items, inventory.Usage{MaterialID: ids[name], Quantity: qty})
		}
		if _, err := svc.ReplaceProcedureMaterials(ctx, clinicID, procID, items); err != nil {
			return fmt.Errorf("sheet of %s: %w", sh.code, err)
		}
	}
	return nil
}

// completeFinishedAppointments conclui as consultas da semana demo que já
// passaram (o seed da agenda as deixa em atendimento), lançando antes os
// procedimentos feitos, para a conclusão dar baixa no estoque.
func completeFinishedAppointments(ctx context.Context, pool *pgxpool.Pool, clinicID uuid.UUID, now time.Time) error {
	q := db.New(pool)
	patientsSvc := patients.NewService(patients.NewRepository(q))
	roomsSvc := rooms.NewService(rooms.NewRepository(q))
	usersSvc := users.NewService(pool, users.NewRepository(q))
	proceduresSvc := procedures.NewService(pool, procedures.NewRepository(q))
	invSvc := inventory.NewService(pool, inventory.NewRepository(q), proceduresSvc)
	apptSvc := appointments.NewService(pool, appointments.NewRepository(q), patientsSvc, roomsSvc, usersSvc, proceduresSvc, invSvc)
	dentist, err := q.GetUserByEmail(ctx, demoUsers[1].email)
	if err != nil {
		return fmt.Errorf("get demo dentist: %w", err)
	}
	monday := mondayOf(now)
	week, err := apptSvc.List(ctx, clinicID, appointments.ListFilter{From: monday, To: monday.AddDate(0, 0, 7)})
	if err != nil {
		return fmt.Errorf("list week appointments: %w", err)
	}
	catalog := map[string]uuid.UUID{}
	for _, a := range week {
		if a.Status != appointments.StatusInTreatment || a.EndsAt.After(now) {
			continue
		}
		if done, ok := demoDone[derefString(a.Reason)]; ok {
			procID, err := procedureIDByCode(ctx, proceduresSvc, clinicID, done.code, catalog)
			if err != nil {
				return err
			}
			entries := []appointments.ProcedureEntry{{ProcedureID: procID, Quantity: done.qty}}
			if _, err := apptSvc.ReplaceProcedures(ctx, clinicID, dentist.ID, a.ID, entries); err != nil {
				return fmt.Errorf("record procedures of %q: %w", derefString(a.Reason), err)
			}
		}
		if _, err := apptSvc.SetStatus(ctx, clinicID, dentist.ID, a.ID, appointments.StatusCompleted, nil, nil, nil, nil); err != nil {
			return fmt.Errorf("complete appointment %q: %w", derefString(a.Reason), err)
		}
	}
	return nil
}

// seedStockCount faz a contagem das luvas, que deixa o saldo abaixo do mínimo.
// Só ajusta se o saldo ainda não é o da contagem.
func seedStockCount(ctx context.Context, pool *pgxpool.Pool, clinicID uuid.UUID) error {
	q := db.New(pool)
	svc := inventory.NewService(pool, inventory.NewRepository(q), procedures.NewService(pool, procedures.NewRepository(q)))
	dentist, err := q.GetUserByEmail(ctx, demoUsers[1].email)
	if err != nil {
		return fmt.Errorf("get demo dentist: %w", err)
	}
	ms, _, err := svc.List(ctx, clinicID, inventory.ListFilter{Search: "Luvas"}, httpx.Pagination{Page: 1, PageSize: 10})
	if err != nil {
		return fmt.Errorf("find gloves: %w", err)
	}
	for _, m := range ms {
		if m.Name == "Luvas" && m.Balance != demoLowGloves {
			if _, err := svc.Adjust(ctx, clinicID, dentist.ID, m.ID, demoLowGloves, "Contagem de inventário"); err != nil {
				return fmt.Errorf("count gloves: %w", err)
			}
		}
	}
	return nil
}

func derefString(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}
