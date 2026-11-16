package payables

import (
	"github.com/go-chi/chi/v5"

	"github.com/jardelkuhnen/odontoluna/api/internal/platform/auth"
)

// Routes monta /api/v1/payables: contas a pagar mostram a folha de
// pagamento, então só o admin acessa (AGENTS.md §7). As rotas estáticas
// (summary, export) vêm antes de /{id}; o chi as prefere de qualquer forma.
func Routes(h *Handler) chi.Router {
	r := chi.NewRouter()
	r.Use(auth.RequireRole(auth.Admin))
	r.Get("/", h.List)
	r.Post("/", h.Create)
	r.Get("/summary", h.Summary)
	r.Get("/export", h.Export)
	r.Get("/{id}", h.Get)
	r.Patch("/{id}", h.Update)
	r.Delete("/{id}", h.Archive)
	r.Post("/{id}/pay", h.Pay)
	r.Post("/{id}/unpay", h.Unpay)
	r.Post("/{id}/attachment", h.RequestAttachment)
	r.Post("/{id}/attachment/confirm", h.ConfirmAttachment)
	r.Get("/{id}/attachment", h.Attachment)
	return r
}
