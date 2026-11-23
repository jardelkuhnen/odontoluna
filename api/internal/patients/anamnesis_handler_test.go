//go:build integration

package patients_test

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jardelkuhnen/odontoluna/api/internal/platform/testutil"
)

type anamnesis struct {
	PatientID      string   `json:"patient_id"`
	Allergies      []string `json:"allergies"`
	Conditions     []string `json:"conditions"`
	Medications    string   `json:"medications"`
	ASAStatus      string   `json:"asa_status"`
	ClinicalAlerts string   `json:"clinical_alerts"`
	Notes          string   `json:"notes"`
	UpdatedBy      string   `json:"updated_by"`
	UpdatedByName  string   `json:"updated_by_name"`
	UpdatedAt      string   `json:"updated_at"`
}

const fullAnamnesis = `{"allergies":["Penicilina"," Látex ","penicilina"],"conditions":["anticoagulants","hypertension"],
	"medications":"Varfarina 5 mg","asa_status":"II","clinical_alerts":"Sangramento prolongado","notes":"Apendicectomia"}`

func TestAnamnesisEmptyThenSaved(t *testing.T) {
	t.Parallel()
	env := testutil.TwoClinics(t)
	a := newAPI(t, env, env.A.Dentist)
	p := a.create(`{"full_name":"Mariana"}`)
	path := "/api/v1/patients/" + p.ID + "/anamnesis"

	w := a.do("GET", path, "")
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	assert.JSONEq(t, `{"data":null}`, w.Body.String(), "sem anamnese ainda")

	w = a.do("PUT", path, fullAnamnesis)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	saved := decode[anamnesis](t, w)
	assert.Equal(t, p.ID, saved.PatientID)
	assert.Equal(t, []string{"Penicilina", "Látex"}, saved.Allergies)
	assert.Equal(t, []string{"hypertension", "anticoagulants"}, saved.Conditions)
	assert.Equal(t, "II", saved.ASAStatus)
	assert.Equal(t, "Varfarina 5 mg", saved.Medications)
	assert.Equal(t, "Sangramento prolongado", saved.ClinicalAlerts)
	assert.Equal(t, "Apendicectomia", saved.Notes)
	assert.Equal(t, env.A.Dentist.ID.String(), saved.UpdatedBy)
	assert.Equal(t, env.A.Dentist.Name, saved.UpdatedByName)
	assert.NotEmpty(t, saved.UpdatedAt)

	// A recepção lê (banner da agenda e da ficha).
	got := decode[anamnesis](t, a.as(env.A.Reception).do("GET", path, ""))
	assert.Equal(t, saved, got)

	// Gravar de novo substitui tudo e registra quem alterou.
	w = a.as(env.A.Admin).do("PUT", path, `{"allergies":[],"conditions":[]}`)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	again := decode[anamnesis](t, w)
	assert.Equal(t, []string{}, again.Allergies)
	assert.Equal(t, []string{}, again.Conditions)
	assert.Equal(t, "I", again.ASAStatus, "ASA padrão")
	assert.Equal(t, "", again.Medications)
	assert.Equal(t, env.A.Admin.ID.String(), again.UpdatedBy)
}

func TestAnamnesisValidation(t *testing.T) {
	t.Parallel()
	env := testutil.TwoClinics(t)
	a := newAPI(t, env, env.A.Admin)
	p := a.create(`{"full_name":"Ana"}`)
	path := "/api/v1/patients/" + p.ID + "/anamnesis"

	for _, tt := range []struct{ name, body, field string }{
		{"condição desconhecida", `{"conditions":["cancer"]}`, "conditions"},
		{"ASA V", `{"asa_status":"V"}`, "asa_status"},
	} {
		w := a.do("PUT", path, tt.body)
		require.Equal(t, http.StatusUnprocessableEntity, w.Code, tt.name)
		code, fields := errorBody(t, w)
		assert.Equal(t, "validation_error", code, tt.name)
		assert.Contains(t, fields, tt.field, tt.name)
	}
	assert.Equal(t, http.StatusBadRequest, a.do("PUT", path, `{"allergies":"Látex"}`).Code)
	assert.JSONEq(t, `{"data":null}`, a.do("GET", path, "").Body.String(), "nada gravado")
}

func TestAnamnesisReceptionCannotWrite(t *testing.T) {
	t.Parallel()
	env := testutil.TwoClinics(t)
	a := newAPI(t, env, env.A.Reception)
	p := a.create(`{"full_name":"Ana"}`)
	path := "/api/v1/patients/" + p.ID + "/anamnesis"

	assert.Equal(t, http.StatusForbidden, a.do("PUT", path, fullAnamnesis).Code)
	assert.Equal(t, http.StatusOK, a.do("GET", path, "").Code)
	assert.JSONEq(t, `{"data":null}`, a.do("GET", path, "").Body.String(), "nada gravado")
	assert.Equal(t, http.StatusUnauthorized, a.as(testutil.User{}).do("GET", path, "").Code)
}

func TestAnamnesisIsolation(t *testing.T) {
	t.Parallel()
	env := testutil.TwoClinics(t)
	a := newAPI(t, env, env.A.Dentist)
	p := a.create(`{"full_name":"Paciente da A"}`)
	path := "/api/v1/patients/" + p.ID + "/anamnesis"
	require.Equal(t, http.StatusOK, a.do("PUT", path, fullAnamnesis).Code)

	b := a.as(env.B.Dentist)
	assert.Equal(t, http.StatusNotFound, b.do("GET", path, "").Code)
	assert.Equal(t, http.StatusNotFound, b.do("PUT", path, `{"allergies":["Invasor"]}`).Code)
	assert.Equal(t, http.StatusNotFound, b.as(env.B.Admin).do("PUT", path, `{"allergies":["Invasor"]}`).Code)

	got := decode[anamnesis](t, a.do("GET", path, ""))
	assert.Equal(t, []string{"Penicilina", "Látex"}, got.Allergies, "nada mudou")

	// Id inexistente ou inválido também é 404.
	assert.Equal(t, http.StatusNotFound, a.do("GET", "/api/v1/patients/"+env.A.Admin.ID.String()+"/anamnesis", "").Code)
	assert.Equal(t, http.StatusNotFound, a.do("PUT", "/api/v1/patients/nao-e-uuid/anamnesis", fullAnamnesis).Code)
}

func TestGuardianAndEmergencyContact(t *testing.T) {
	t.Parallel()
	env := testutil.TwoClinics(t)
	a := newAPI(t, env, env.A.Reception)

	w := a.do("POST", "/api/v1/patients", `{"full_name":"Lucas","birth_date":"2017-05-03"}`)
	require.Equal(t, http.StatusUnprocessableEntity, w.Code, w.Body.String())
	_, fields := errorBody(t, w)
	assert.Equal(t, map[string]string{
		"guardian_name": "Obrigatório para paciente menor de 18 anos",
		"guardian_cpf":  "Informe o CPF ou o telefone do responsável",
	}, fields)

	w = a.do("POST", "/api/v1/patients", `{"full_name":"Lucas","birth_date":"2017-05-03","guardian_name":"Mariana","guardian_cpf":"111.444.777-00"}`)
	require.Equal(t, http.StatusUnprocessableEntity, w.Code)
	_, fields = errorBody(t, w)
	assert.Equal(t, map[string]string{"guardian_cpf": "CPF inválido"}, fields)

	w = a.do("POST", "/api/v1/patients", `{"full_name":"Lucas","birth_date":"2017-05-03",
		"guardian_name":" Mariana ","guardian_cpf":"529.982.247-25","guardian_phone":"(11) 98765-4321",
		"guardian_relationship":"Mãe","emergency_contact_name":"Rafael","emergency_contact_phone":"(11) 3456-7890"}`)
	require.Equal(t, http.StatusCreated, w.Code, w.Body.String())
	type guardian struct {
		ID                    string  `json:"id"`
		GuardianName          *string `json:"guardian_name"`
		GuardianCPF           *string `json:"guardian_cpf"`
		GuardianPhone         *string `json:"guardian_phone"`
		GuardianRelationship  *string `json:"guardian_relationship"`
		EmergencyContactName  *string `json:"emergency_contact_name"`
		EmergencyContactPhone *string `json:"emergency_contact_phone"`
	}
	created := decode[guardian](t, w)
	got := decode[guardian](t, a.do("GET", "/api/v1/patients/"+created.ID, ""))
	assert.Equal(t, created, got)
	assert.Equal(t, "Mariana", *got.GuardianName)
	assert.Equal(t, "52998224725", *got.GuardianCPF)
	assert.Equal(t, "5511987654321", *got.GuardianPhone)
	assert.Equal(t, "Mãe", *got.GuardianRelationship)
	assert.Equal(t, "Rafael", *got.EmergencyContactName)
	assert.Equal(t, "551134567890", *got.EmergencyContactPhone)

	// Editar o menor sem o responsável volta a exigir.
	w = a.do("PUT", "/api/v1/patients/"+created.ID, `{"full_name":"Lucas","birth_date":"2017-05-03"}`)
	assert.Equal(t, http.StatusUnprocessableEntity, w.Code)

	// Adulto sem responsável continua válido.
	adult := a.do("POST", "/api/v1/patients", `{"full_name":"Ana","birth_date":"1990-05-17","emergency_contact_name":"Rafael"}`)
	assert.Equal(t, http.StatusCreated, adult.Code, adult.Body.String())
}
