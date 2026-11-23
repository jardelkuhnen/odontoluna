package patients

import (
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jardelkuhnen/odontoluna/api/internal/platform/httpx"
)

func TestNormalizeAnamnesis(t *testing.T) {
	t.Parallel()
	in := AnamnesisData{
		Allergies:      []string{"  Penicilina ", "", "látex", "penicilina", "Látex", "AINEs"},
		Conditions:     []Condition{ConditionAnticoagulants, ConditionHypertension, ConditionAnticoagulants},
		Medications:    "  Varfarina 5 mg \n",
		ASAStatus:      ASAII,
		ClinicalAlerts: " sangramento prolongado ",
		Notes:          "\tapendicectomia ",
	}

	got, err := normalizeAnamnesis(in)

	require.NoError(t, err)
	assert.Equal(t, AnamnesisData{
		Allergies:      []string{"Penicilina", "látex", "AINEs"},
		Conditions:     []Condition{ConditionHypertension, ConditionAnticoagulants},
		Medications:    "Varfarina 5 mg",
		ASAStatus:      ASAII,
		ClinicalAlerts: "sangramento prolongado",
		Notes:          "apendicectomia",
	}, got)
}

func TestNormalizeAnamnesisEmpty(t *testing.T) {
	t.Parallel()
	got, err := normalizeAnamnesis(AnamnesisData{})

	require.NoError(t, err)
	assert.Equal(t, AnamnesisData{Allergies: []string{}, Conditions: []Condition{}, ASAStatus: ASAI}, got)
}

func TestNormalizeAnamnesisAllConditionsInOrder(t *testing.T) {
	t.Parallel()
	rev := make([]Condition, len(conditions))
	for i, c := range conditions {
		rev[len(conditions)-1-i] = c
	}

	got, err := normalizeAnamnesis(AnamnesisData{Conditions: rev, ASAStatus: ASAIV})

	require.NoError(t, err)
	assert.Equal(t, conditions, got.Conditions)
	assert.Equal(t, ASAIV, got.ASAStatus)
}

func TestNormalizeAnamnesisLimits(t *testing.T) {
	t.Parallel()
	many := make([]string, maxAllergies)
	for i := range many {
		many[i] = strings.Repeat("a", i+1)
	}
	ok := AnamnesisData{
		Allergies:      append(many[:maxAllergies-1:maxAllergies-1], strings.Repeat("é", maxAllergyLen)),
		Medications:    strings.Repeat("é", maxMedicationsLen),
		ClinicalAlerts: strings.Repeat("é", maxAlertsLen),
		Notes:          strings.Repeat("é", maxAnamnesisNotes),
	}
	_, err := normalizeAnamnesis(ok)
	assert.NoError(t, err, "no limite (em caracteres, não bytes) é válido")
}

func TestNormalizeAnamnesisInvalid(t *testing.T) {
	t.Parallel()
	tooMany := make([]string, maxAllergies+1)
	for i := range tooMany {
		tooMany[i] = strings.Repeat("a", i+1)
	}
	tests := []struct {
		name string
		data AnamnesisData
		want map[string]string
	}{
		{"alergias demais", AnamnesisData{Allergies: tooMany}, map[string]string{"allergies": "Informe até 30 alergias"}},
		{"alergia longa", AnamnesisData{Allergies: []string{strings.Repeat("a", maxAllergyLen+1)}},
			map[string]string{"allergies": "Cada alergia pode ter até 100 caracteres"}},
		{"condição desconhecida", AnamnesisData{Conditions: []Condition{"cancer"}}, map[string]string{"conditions": "Condição desconhecida"}},
		{"ASA V", AnamnesisData{ASAStatus: "V"}, map[string]string{"asa_status": "Classificação ASA inválida"}},
		{"textos longos", AnamnesisData{
			Medications:    strings.Repeat("a", maxMedicationsLen+1),
			ClinicalAlerts: strings.Repeat("a", maxAlertsLen+1),
			Notes:          strings.Repeat("a", maxAnamnesisNotes+1),
		}, map[string]string{
			"medications": "Use até 2000 caracteres", "clinical_alerts": "Use até 500 caracteres", "notes": "Use até 5000 caracteres",
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			_, err := normalizeAnamnesis(tt.data)

			var e *httpx.Error
			require.ErrorAs(t, err, &e)
			assert.Equal(t, 422, e.Status)
			assert.Equal(t, tt.want, e.Fields)
		})
	}
}

func TestAnamnesisRequestToData(t *testing.T) {
	t.Parallel()
	d := anamnesisRequest{
		Allergies: []string{"Látex"}, Conditions: []string{"diabetes"}, Medications: "m",
		ASAStatus: "III", ClinicalAlerts: "a", Notes: "n",
	}.toData()

	assert.Equal(t, AnamnesisData{
		Allergies: []string{"Látex"}, Conditions: []Condition{ConditionDiabetes}, Medications: "m",
		ASAStatus: ASAIII, ClinicalAlerts: "a", Notes: "n",
	}, d)
}

func TestToAnamnesisResponse(t *testing.T) {
	t.Parallel()
	loc := time.FixedZone("-03", -3*60*60)
	at := time.Date(2026, 11, 12, 9, 0, 0, 0, loc)
	user := uuid.New()

	res := toAnamnesisResponse(Anamnesis{UpdatedAt: at, UpdatedBy: user, UpdatedByName: "Ana", AnamnesisData: AnamnesisData{ASAStatus: ASAI}})

	assert.Equal(t, []string{}, res.Allergies)
	assert.Equal(t, []Condition{}, res.Conditions)
	assert.Equal(t, time.UTC, res.UpdatedAt.Location())
	assert.True(t, res.UpdatedAt.Equal(at))
	assert.Equal(t, user, res.UpdatedBy)
	assert.Equal(t, "Ana", res.UpdatedByName)

	full := toAnamnesisResponse(Anamnesis{AnamnesisData: AnamnesisData{Allergies: []string{"x"}, Conditions: []Condition{ConditionHIV}}})
	assert.Equal(t, []string{"x"}, full.Allergies)
	assert.Equal(t, []Condition{ConditionHIV}, full.Conditions)
}
