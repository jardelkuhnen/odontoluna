package appointments

import (
	"github.com/go-chi/chi/v5"

	"github.com/jardelkuhnen/odontoluna/api/internal/platform/auth"
)

// Routes monta /api/v1/appointments. Todos os papéis (AGENTS.md §7); reabrir
// a consulta concluída só admin e dentist. A
// lista por paciente (ListByPatient) fica em /patients/{id}/appointments,
// registrada em internal/server.
func Routes(h *Handler) chi.Router {
	r := chi.NewRouter()
	r.Get("/", h.List)
	r.Post("/", h.Create)
	r.Get("/{id}", h.Get)
	r.Put("/{id}", h.Update)
	r.Post("/{id}/status", h.SetStatus)
	r.Get("/{id}/procedures", h.Procedures)
	r.Put("/{id}/procedures", h.ReplaceProcedures)
	r.Get("/{id}/materials", h.ExpectedMaterials)
	r.With(auth.RequireRole(auth.Admin, auth.Dentist)).Post("/{id}/reopen", h.Reopen)
	return r
}
