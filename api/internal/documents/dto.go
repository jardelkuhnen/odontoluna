package documents

import (
	"time"

	"github.com/google/uuid"
)

// uploadRequest é o corpo de POST /patients/{id}/documents.
type uploadRequest struct {
	Category    string `json:"category" validate:"required,oneof=clinical administrative"`
	Name        string `json:"name" validate:"required"`
	ContentType string `json:"content_type" validate:"required"`
	SizeBytes   int64  `json:"size_bytes" validate:"required"`
}

type documentResponse struct {
	ID          uuid.UUID `json:"id"`
	PatientID   uuid.UUID `json:"patient_id"`
	Category    string    `json:"category"`
	Name        string    `json:"name"`
	ContentType string    `json:"content_type"`
	SizeBytes   int64     `json:"size_bytes"`
	Status      string    `json:"status"`
	UploadedBy  uuid.UUID `json:"uploaded_by"`
	// UploadedByName vem no list e no confirm; no envio (create) fica vazio.
	UploadedByName string    `json:"uploaded_by_name"`
	CreatedAt      time.Time `json:"created_at"`
}

// uploadResponse traz a URL para o cliente enviar o arquivo com PUT, com o
// Content-Type e o tamanho declarados.
type uploadResponse struct {
	documentResponse
	UploadURL string    `json:"upload_url"`
	ExpiresAt time.Time `json:"expires_at"`
}

type downloadResponse struct {
	URL       string    `json:"url"`
	ExpiresAt time.Time `json:"expires_at"`
}

func toResponse(d Document) documentResponse {
	return documentResponse{
		ID: d.ID, PatientID: d.PatientID, Category: d.Category, Name: d.Name,
		ContentType: d.ContentType, SizeBytes: d.SizeBytes, Status: d.Status,
		UploadedBy: d.UploadedBy, UploadedByName: d.UploadedByName, CreatedAt: d.CreatedAt.UTC(),
	}
}

func toResponses(ds []Document) []documentResponse {
	out := make([]documentResponse, len(ds))
	for i, d := range ds {
		out[i] = toResponse(d)
	}
	return out
}
