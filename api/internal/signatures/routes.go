package signatures

import (
	"github.com/go-chi/chi/v5"

	"github.com/jardelkuhnen/odontoluna/api/internal/platform/auth"
)

// Routes registra a leitura da trilha de auditoria do termo, só para admin.
// Fica sob /documents, então internal/server chama Routes num r.Group do
// grupo autenticado (como documents).
func Routes(h *Handler) func(chi.Router) {
	return func(r chi.Router) {
		r.With(auth.RequireRole(auth.Admin)).Get("/documents/{id}/signature-audit", h.Audit)
	}
}
