package inventory

import (
	"github.com/go-chi/chi/v5"

	"github.com/jardelkuhnen/odontoluna/api/internal/platform/auth"
)

// Routes registra materiais, movimentações e a ficha técnica dos
// procedimentos (AGENTS.md §7): leitura para todos; material, entrada e
// ajuste só admin e reception; ficha técnica só admin, como o catálogo. A
// ficha fica sob /procedures, então internal/server chama Routes num
// r.Group do grupo autenticado (o chi prefere estas rotas ao Mount).
func Routes(h *Handler) func(chi.Router) {
	return func(r chi.Router) {
		r.Get("/materials", h.List)
		r.Get("/materials/{id}", h.Get)
		r.Get("/materials/{id}/movements", h.Movements)
		r.Get("/procedures/{id}/materials", h.ProcedureMaterials)
		r.Group(func(r chi.Router) {
			r.Use(auth.RequireRole(auth.Admin, auth.Reception))
			r.Post("/materials", h.Create)
			r.Put("/materials/{id}", h.Update)
			r.Post("/materials/{id}/entries", h.Receive)
			r.Post("/materials/{id}/adjustments", h.Adjust)
		})
		r.With(auth.RequireRole(auth.Admin)).Put("/procedures/{id}/materials", h.ReplaceProcedureMaterials)
	}
}
