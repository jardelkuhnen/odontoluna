package seed

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/jardelkuhnen/odontoluna/api/internal/db"
	"github.com/jardelkuhnen/odontoluna/api/internal/patients"
)

// demoAnamneses, pelo nome do paciente: alertas críticos, de atenção e uma
// anamnese sem alerta, para o banner da ficha e da agenda.
var demoAnamneses = map[string]patients.AnamnesisData{
	"Ana Beatriz Martins": {ASAStatus: patients.ASAI, Notes: "Sem doenças sistêmicas."},
	"Carlos Eduardo Pereira": {
		Allergies: []string{"Penicilina"}, ASAStatus: patients.ASAI,
	},
	"Luciana Ferreira Gomes": {
		Conditions:  []patients.Condition{patients.ConditionHypertension},
		Medications: "Losartana 50 mg, 1x ao dia", ASAStatus: patients.ASAII,
		ClinicalAlerts: "Confirmar medicação antes de anestesia.",
	},
	"Patrícia Alves Barbosa": {
		Conditions: []patients.Condition{patients.ConditionPregnant}, ASAStatus: patients.ASAII,
		Notes: "Gestação de 20 semanas.",
	},
	"Gustavo Henrique Teixeira": {
		Allergies:   []string{"Látex", "Dipirona"},
		Conditions:  []patients.Condition{patients.ConditionDiabetes, patients.ConditionHeartDisease, patients.ConditionAnticoagulants},
		Medications: "Metformina 850 mg, 2x ao dia\nVarfarina 5 mg, 1x ao dia", ASAStatus: patients.ASAIII,
		ClinicalAlerts: "Suspender varfarina só com orientação do cardiologista.",
		Notes:          "Infarto em 2019; stent coronário.",
	},
	"Sofia Mendes Carvalho": {Allergies: []string{"Dipirona"}, ASAStatus: patients.ASAI},
}

// seedAnamneses grava as anamneses demo com o dentista demo como autor.
// Paciente que já tem anamnese fica como está.
func seedAnamneses(ctx context.Context, pool *pgxpool.Pool, clinicID uuid.UUID) error {
	q := db.New(pool)
	svc := patients.NewService(patients.NewRepository(q))
	dentist, err := q.GetUserByEmail(ctx, demoUsers[1].email)
	if err != nil {
		return fmt.Errorf("get demo dentist: %w", err)
	}
	for _, p := range demoPatients {
		d, ok := demoAnamneses[p.name]
		if !ok {
			continue
		}
		patientID, err := patientIDByCPF(ctx, svc, clinicID, p)
		if err != nil {
			return err
		}
		have, err := svc.GetAnamnesis(ctx, clinicID, patientID)
		if err != nil {
			return fmt.Errorf("get anamnesis of %s: %w", p.name, err)
		}
		if have != nil {
			continue
		}
		if _, err := svc.SaveAnamnesis(ctx, clinicID, patientID, dentist.ID, d); err != nil {
			return fmt.Errorf("seed anamnesis of %s: %w", p.name, err)
		}
	}
	return nil
}
