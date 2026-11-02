package clinicapp

import (
	"database/sql"
	"encoding/json"
	"net/http"
)

type TeamHandler struct{ DB *sql.DB }

type roleRequest struct {
	Role string `json:"role"`
}

// SetRole altera o papel de um membro da equipe.
func (h *TeamHandler) SetRole(w http.ResponseWriter, r *http.Request) {
	var req roleRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	res, err := h.DB.ExecContext(r.Context(),
		`UPDATE users SET role = $1, updated_at = now() WHERE id = $2 AND clinic_id = $3`,
		req.Role, r.PathValue("id"), ClinicID(r.Context()))
	if err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// Deactivate arquiva um membro da equipe.
func (h *TeamHandler) Deactivate(w http.ResponseWriter, r *http.Request) {
	res, err := h.DB.ExecContext(r.Context(),
		`UPDATE users SET archived_at = now() WHERE id = $1 AND clinic_id = $2`,
		r.PathValue("id"), ClinicID(r.Context()))
	if err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// Routes monta as rotas do app de teste.
func Routes(db *sql.DB, dir string, linkKey []byte, verify func(string) (string, string, string, error)) http.Handler {
	patients := &PatientHandler{DB: db}
	docs := &DocumentHandler{DB: db, Dir: dir, LinkKey: linkKey}
	pays := &PaymentHandler{DB: db}
	team := &TeamHandler{DB: db}

	mux := http.NewServeMux()
	authed := Authenticate(verify)
	admin := RequireRole(RoleAdmin)
	billing := RequireRole(RoleAdmin, RoleReception)

	mux.Handle("GET /api/v1/patients", authed(http.HandlerFunc(patients.List)))
	mux.Handle("GET /api/v1/patients/search", authed(http.HandlerFunc(patients.Search)))
	mux.Handle("GET /api/v1/patients/lookup", authed(http.HandlerFunc(patients.FindByDocument)))
	mux.Handle("GET /api/v1/patients/{id}", authed(http.HandlerFunc(patients.Get)))
	mux.Handle("POST /api/v1/patient-documents", authed(http.HandlerFunc(docs.Upload)))
	mux.Handle("POST /api/v1/patient-documents/{id}/link", authed(http.HandlerFunc(docs.ShareLink)))
	mux.Handle("GET /files/{id}", http.HandlerFunc(docs.Download))
	mux.Handle("POST /api/v1/payments", authed(billing(http.HandlerFunc(pays.Pay))))
	mux.Handle("POST /api/v1/payments/{id}/refund", authed(billing(http.HandlerFunc(pays.Refund))))
	mux.Handle("PATCH /api/v1/users/{id}/role", authed(http.HandlerFunc(team.SetRole)))
	mux.Handle("DELETE /api/v1/users/{id}", authed(admin(http.HandlerFunc(team.Deactivate))))
	return mux
}
