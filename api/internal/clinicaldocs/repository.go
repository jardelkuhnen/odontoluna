package clinicaldocs

import (
	"context"
	"encoding/json"

	"github.com/google/uuid"

	"github.com/jardelkuhnen/odontoluna/api/internal/db"
)

type Repository struct {
	q *db.Queries
}

func NewRepository(q *db.Queries) *Repository {
	return &Repository{q: q}
}

// newPrescription é o receituário a gravar: o PDF já existe em
// patient_documents (DocumentID).
type newPrescription struct {
	PatientID, DocumentID, DentistID, IssuedBy uuid.UUID
	AppointmentID                              *uuid.UUID
	DentistName, DentistCRO, Notes             string
	Items                                      []PrescriptionItem
}

func (r *Repository) CreatePrescription(ctx context.Context, clinicID uuid.UUID, n newPrescription) (Prescription, error) {
	content, err := json.Marshal(prescriptionContent{Items: n.Items, Notes: n.Notes})
	if err != nil {
		return Prescription{}, err
	}
	row, err := r.q.CreateClinicalDocument(ctx, db.CreateClinicalDocumentParams{
		ID: uuid.New(), ClinicID: clinicID, PatientID: n.PatientID, DocumentID: n.DocumentID,
		Kind: KindPrescription, Subtype: SubtypeSimple, AppointmentID: n.AppointmentID,
		DentistID: n.DentistID, DentistName: n.DentistName, DentistCro: n.DentistCRO,
		Content: content, IssuedBy: n.IssuedBy,
	})
	if err != nil {
		return Prescription{}, err
	}
	return Prescription{
		ID: row.ID, ClinicID: row.ClinicID, PatientID: row.PatientID, DocumentID: row.DocumentID,
		AppointmentID: row.AppointmentID, DentistID: row.DentistID, DentistName: row.DentistName,
		DentistCRO: row.DentistCro, Items: n.Items, Notes: n.Notes, IssuedAt: row.IssuedAt,
	}, nil
}
