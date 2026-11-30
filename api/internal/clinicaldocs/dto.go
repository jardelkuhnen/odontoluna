package clinicaldocs

import (
	"time"

	"github.com/google/uuid"
)

// prescriptionRequest é o corpo de POST /patients/{id}/prescriptions.
// Os campos são validados em PrescriptionInput.normalize.
type prescriptionRequest struct {
	DentistID     *uuid.UUID    `json:"dentist_id"`
	AppointmentID *uuid.UUID    `json:"appointment_id"`
	Items         []itemPayload `json:"items"`
	Notes         string        `json:"notes"`
}

type itemPayload struct {
	Medication   string `json:"medication"`
	Dosage       string `json:"dosage"`
	Quantity     string `json:"quantity"`
	Instructions string `json:"instructions"`
}

type prescriptionResponse struct {
	ID            uuid.UUID     `json:"id"`
	PatientID     uuid.UUID     `json:"patient_id"`
	DocumentID    uuid.UUID     `json:"document_id"`
	Kind          string        `json:"kind"`
	Subtype       string        `json:"subtype"`
	AppointmentID *uuid.UUID    `json:"appointment_id"`
	DentistID     uuid.UUID     `json:"dentist_id"`
	DentistName   string        `json:"dentist_name"`
	DentistCRO    string        `json:"dentist_cro"`
	Items         []itemPayload `json:"items"`
	Notes         string        `json:"notes"`
	IssuedAt      time.Time     `json:"issued_at"`
}

func (r prescriptionRequest) input(patientID uuid.UUID) PrescriptionInput {
	items := make([]PrescriptionItem, len(r.Items))
	for i, it := range r.Items {
		items[i] = PrescriptionItem(it)
	}
	return PrescriptionInput{
		PatientID: patientID, AppointmentID: r.AppointmentID, DentistID: r.DentistID,
		Items: items, Notes: r.Notes,
	}
}

func toResponse(p Prescription) prescriptionResponse {
	items := make([]itemPayload, len(p.Items))
	for i, it := range p.Items {
		items[i] = itemPayload(it)
	}
	return prescriptionResponse{
		ID: p.ID, PatientID: p.PatientID, DocumentID: p.DocumentID,
		Kind: KindPrescription, Subtype: SubtypeSimple, AppointmentID: p.AppointmentID,
		DentistID: p.DentistID, DentistName: p.DentistName, DentistCRO: p.DentistCRO,
		Items: items, Notes: p.Notes, IssuedAt: p.IssuedAt.UTC(),
	}
}
