package patients

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/jardelkuhnen/odontoluna/api/internal/platform/httpx"
)

// ASAStatus é a classificação de risco ASA (American Society of
// Anesthesiologists) usada em odontologia: I a IV.
type ASAStatus string

const (
	ASAI   ASAStatus = "I"
	ASAII  ASAStatus = "II"
	ASAIII ASAStatus = "III"
	ASAIV  ASAStatus = "IV"
)

var asaStatuses = []ASAStatus{ASAI, ASAII, ASAIII, ASAIV}

// Condition é uma condição sistêmica marcada na anamnese. Espelha o check
// da coluna patient_anamneses.conditions.
type Condition string

const (
	ConditionHypertension     Condition = "hypertension"
	ConditionDiabetes         Condition = "diabetes"
	ConditionHeartDisease     Condition = "heart_disease"
	ConditionBleedingDisorder Condition = "bleeding_disorder"
	ConditionHepatitis        Condition = "hepatitis"
	ConditionHIV              Condition = "hiv"
	ConditionPregnant         Condition = "pregnant"
	ConditionLactating        Condition = "lactating"
	ConditionSmoker           Condition = "smoker"
	ConditionBisphosphonates  Condition = "bisphosphonates"
	ConditionAnticoagulants   Condition = "anticoagulants"
	ConditionPacemaker        Condition = "pacemaker"
)

// conditions na ordem em que são gravadas e devolvidas.
var conditions = []Condition{
	ConditionHypertension, ConditionDiabetes, ConditionHeartDisease, ConditionBleedingDisorder,
	ConditionHepatitis, ConditionHIV, ConditionPregnant, ConditionLactating, ConditionSmoker,
	ConditionBisphosphonates, ConditionAnticoagulants, ConditionPacemaker,
}

const (
	maxAllergies      = 30
	maxAllergyLen     = 100
	maxMedicationsLen = 2000
	maxAlertsLen      = 500
	maxAnamnesisNotes = 5000
)

// Anamnesis é a anamnese do paciente: uma por paciente, sobrescrita a cada
// edição, com quem a atualizou por último.
type Anamnesis struct {
	PatientID uuid.UUID
	AnamnesisData
	UpdatedBy     uuid.UUID
	UpdatedByName string
	UpdatedAt     time.Time
}

// AnamnesisData são os campos editáveis da anamnese.
type AnamnesisData struct {
	Allergies      []string
	Conditions     []Condition
	Medications    string
	ASAStatus      ASAStatus
	ClinicalAlerts string
	Notes          string
}

// normalizeAnamnesis limpa e confere a anamnese: alergias sem espaços nas
// pontas, sem vazias e sem repetidas (ignorando maiúsculas), condições
// conhecidas na ordem canônica e ASA I quando não informado.
func normalizeAnamnesis(d AnamnesisData) (AnamnesisData, error) {
	fields := map[string]string{}

	allergies := make([]string, 0, len(d.Allergies))
	seen := map[string]bool{}
	for _, a := range d.Allergies {
		a = strings.TrimSpace(a)
		key := strings.ToLower(a)
		if a == "" || seen[key] {
			continue
		}
		seen[key] = true
		if len([]rune(a)) > maxAllergyLen {
			fields["allergies"] = fmt.Sprintf("Cada alergia pode ter até %d caracteres", maxAllergyLen)
		}
		allergies = append(allergies, a)
	}
	if len(allergies) > maxAllergies {
		fields["allergies"] = fmt.Sprintf("Informe até %d alergias", maxAllergies)
	}

	marked := map[Condition]bool{}
	for _, c := range d.Conditions {
		if !slices.Contains(conditions, c) {
			fields["conditions"] = "Condição desconhecida"
			continue
		}
		marked[c] = true
	}
	conds := make([]Condition, 0, len(marked))
	for _, c := range conditions {
		if marked[c] {
			conds = append(conds, c)
		}
	}

	if d.ASAStatus == "" {
		d.ASAStatus = ASAI
	}
	if !slices.Contains(asaStatuses, d.ASAStatus) {
		fields["asa_status"] = "Classificação ASA inválida"
	}

	d.Medications = strings.TrimSpace(d.Medications)
	d.ClinicalAlerts = strings.TrimSpace(d.ClinicalAlerts)
	d.Notes = strings.TrimSpace(d.Notes)
	checkLen(fields, "medications", d.Medications, maxMedicationsLen)
	checkLen(fields, "clinical_alerts", d.ClinicalAlerts, maxAlertsLen)
	checkLen(fields, "notes", d.Notes, maxAnamnesisNotes)

	if len(fields) > 0 {
		return AnamnesisData{}, httpx.ValidationError(fields)
	}
	d.Allergies, d.Conditions = allergies, conds
	return d, nil
}

// checkLen marca o campo quando o texto passa de limit caracteres.
func checkLen(fields map[string]string, field, s string, limit int) {
	if len([]rune(s)) > limit {
		fields[field] = fmt.Sprintf("Use até %d caracteres", limit)
	}
}
