package documents

import (
	"github.com/go-chi/chi/v5"

	"github.com/jardelkuhnen/odontoluna/api/internal/platform/auth"
)

// Routes registra os documentos do paciente. Os caminhos ficam sob /patients
// e /documents, então internal/server chama Routes num r.Group do grupo
// autenticado (como visitnotes). Todo papel envia e baixa; o service limita
// a recepção aos documentos administrativos. Só admin e dentist excluem.
func Routes(h *Handler) func(chi.Router) {
	return func(r chi.Router) {
		r.Post("/patients/{id}/documents", h.Upload)
		r.Get("/patients/{id}/documents", h.ListByPatient)
		r.Post("/documents/{id}/confirm", h.Confirm)
		r.Get("/documents/{id}/download", h.Download)
		r.With(auth.RequireRole(auth.Admin, auth.Dentist)).Delete("/documents/{id}", h.Delete)
	}
}
