package treatmentplans

import (
	"github.com/go-chi/chi/v5"

	"github.com/jardelkuhnen/odontoluna/api/internal/platform/auth"
)

// Routes monta /api/v1/treatment-plans: leitura para todos, escrita e
// mudança de estado só admin e dentist; sessões também a recepção
// (AGENTS.md §7).
func Routes(h *Handler) chi.Router {
	r := chi.NewRouter()
	r.Get("/", h.List)
	r.Get("/{id}", h.Get)
	r.Get("/{id}/sessions", h.ListSessions)
	// A recepção também registra e desfaz sessão, mas não edita o plano.
	r.Group(func(r chi.Router) {
		r.Use(auth.RequireRole(auth.Admin, auth.Dentist, auth.Reception))
		r.Post("/{id}/sessions", h.RegisterSession)
		r.Delete("/{id}/sessions/{sessionId}", h.UndoSession)
	})
	r.Group(func(r chi.Router) {
		r.Use(auth.RequireRole(auth.Admin, auth.Dentist))
		r.Post("/", h.Create)
		r.Put("/{id}", h.Update)
		r.Post("/{id}/confirm", h.Confirm)
		r.Post("/{id}/complete", h.Complete)
		r.Post("/{id}/close", h.Close)
		r.Post("/{id}/reopen", h.Reopen)
		r.Post("/{id}/items", h.AddItem)
		r.Put("/{id}/items/{itemId}", h.UpdateItem)
		r.Delete("/{id}/items/{itemId}", h.DeleteItem)
		r.Post("/{id}/items/{itemId}/maintenance-prices", h.AddPrice)
		r.Delete("/{id}/items/{itemId}/maintenance-prices/{priceId}", h.DeletePrice)
	})
	return r
}
