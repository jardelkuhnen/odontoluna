package appointments

import "github.com/go-chi/chi/v5"

// Routes monta /api/v1/appointments. Todos os papéis (AGENTS.md §7). A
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
	return r
}
