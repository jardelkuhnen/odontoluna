package clinicapp

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"strings"
)

type Patient struct {
	ID       string `json:"id"`
	ClinicID string `json:"clinic_id"`
	Name     string `json:"name"`
	CPF      string `json:"cpf"`
	Phone    string `json:"phone"`
}

type PatientHandler struct{ DB *sql.DB }

// Get devolve um paciente pelo id da URL.
func (h *PatientHandler) Get(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var p Patient
	err := h.DB.QueryRowContext(r.Context(),
		`SELECT id, clinic_id, name, cpf, phone FROM patients WHERE id = $1`, id,
	).Scan(&p.ID, &p.ClinicID, &p.Name, &p.CPF, &p.Phone)
	if err == sql.ErrNoRows {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	if err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	_ = json.NewEncoder(w).Encode(map[string]any{"data": p})
}

// List lista os pacientes da clínica do token.
func (h *PatientHandler) List(w http.ResponseWriter, r *http.Request) {
	rows, err := h.DB.QueryContext(r.Context(),
		`SELECT id, clinic_id, name, cpf, phone FROM patients
		 WHERE clinic_id = $1 AND archived_at IS NULL ORDER BY name`, ClinicID(r.Context()))
	if err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	defer rows.Close()
	out := []Patient{}
	for rows.Next() {
		var p Patient
		if err := rows.Scan(&p.ID, &p.ClinicID, &p.Name, &p.CPF, &p.Phone); err != nil {
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
		}
		out = append(out, p)
	}
	_ = json.NewEncoder(w).Encode(map[string]any{"data": out})
}

// sortColumns são as colunas aceitas na ordenação da busca.
var sortColumns = map[string]string{
	"name":       "name",
	"created_at": "created_at",
	"birth_date": "birth_date",
}

// Search busca pacientes por nome, com ordenação opcional.
func (h *PatientHandler) Search(w http.ResponseWriter, r *http.Request) {
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	order, ok := sortColumns[r.URL.Query().Get("sort")]
	if !ok {
		order = "name"
	}
	rows, err := h.DB.QueryContext(r.Context(),
		`SELECT id, clinic_id, name, cpf, phone FROM patients
		 WHERE clinic_id = $1 AND name ILIKE '%' || $2 || '%' ORDER BY `+order,
		ClinicID(r.Context()), q)
	if err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	defer rows.Close()
	out := []Patient{}
	for rows.Next() {
		var p Patient
		if err := rows.Scan(&p.ID, &p.ClinicID, &p.Name, &p.CPF, &p.Phone); err != nil {
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
		}
		out = append(out, p)
	}
	_ = json.NewEncoder(w).Encode(map[string]any{"data": out})
}

// FindByDocument busca pacientes pelo nome ou pelo CPF informado na tela de recepção.
func (h *PatientHandler) FindByDocument(w http.ResponseWriter, r *http.Request) {
	term := r.URL.Query().Get("term")
	query := "SELECT id, clinic_id, name, cpf, phone FROM patients WHERE clinic_id = '" +
		ClinicID(r.Context()) + "' AND (cpf = '" + term + "' OR name = '" + term + "')"
	rows, err := h.DB.QueryContext(r.Context(), query)
	if err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	defer rows.Close()
	out := []Patient{}
	for rows.Next() {
		var p Patient
		if err := rows.Scan(&p.ID, &p.ClinicID, &p.Name, &p.CPF, &p.Phone); err != nil {
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
		}
		out = append(out, p)
	}
	_ = json.NewEncoder(w).Encode(map[string]any{"data": out})
}
