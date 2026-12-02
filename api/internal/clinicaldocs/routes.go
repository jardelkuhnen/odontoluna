package clinicaldocs

import (
	"github.com/go-chi/chi/v5"

	"github.com/jardelkuhnen/odontoluna/api/internal/platform/auth"
)

// Routes registra a emissão de documentos clínicos. Fica sob /patients, então
// internal/server chama Routes num r.Group do grupo autenticado (como
// documents). Só admin e dentist emitem; a recepção recebe 403.
func Routes(h *Handler) func(chi.Router) {
	return func(r chi.Router) {
		r.With(auth.RequireRole(auth.Admin, auth.Dentist)).Post("/patients/{id}/prescriptions", h.IssuePrescription)
	}
}
