package documents

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/jardelkuhnen/odontoluna/api/internal/db"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/httpx"
)

type Repository struct {
	q *db.Queries
}

func NewRepository(q *db.Queries) *Repository {
	return &Repository{q: q}
}

type newDocument struct {
	PatientID, UploadedBy uuid.UUID
	Category, Name        string
	ContentType           string
	SizeBytes             int64
}

func (r *Repository) Create(ctx context.Context, clinicID uuid.UUID, n newDocument) (Document, error) {
	row, err := r.q.CreatePatientDocument(ctx, db.CreatePatientDocumentParams{
		ClinicID: clinicID, PatientID: n.PatientID, Category: n.Category, Name: n.Name,
		ContentType: n.ContentType, SizeBytes: n.SizeBytes, UploadedBy: n.UploadedBy,
	})
	if err != nil {
		return Document{}, err
	}
	return toModel(row), nil
}

// Get devolve o documento não arquivado, pendente ou disponível.
func (r *Repository) Get(ctx context.Context, clinicID, id uuid.UUID) (Document, error) {
	row, err := r.q.GetPatientDocument(ctx, db.GetPatientDocumentParams{ClinicID: clinicID, ID: id})
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return Document{}, ErrDocumentNotFound
	case err != nil:
		return Document{}, err
	}
	return withUploader(row.PatientDocument, row.UploadedByName, row.AppointmentStartsAt), nil
}

type newSigned struct {
	ID, PatientID, AppointmentID, UploadedBy uuid.UUID
	Name, ContentSHA256                      string
	SizeBytes                                int64
}

func (r *Repository) CreateSigned(ctx context.Context, clinicID uuid.UUID, n newSigned) (Document, error) {
	row, err := r.q.CreateSignedPatientDocument(ctx, db.CreateSignedPatientDocumentParams{
		ID: n.ID, ClinicID: clinicID, PatientID: n.PatientID, Name: n.Name, SizeBytes: n.SizeBytes,
		UploadedBy: n.UploadedBy, AppointmentID: &n.AppointmentID, ContentSha256: &n.ContentSHA256,
	})
	if err != nil {
		return Document{}, err
	}
	return toModel(row), nil
}

type newIssued struct {
	ID, PatientID, UploadedBy uuid.UUID
	Name                      string
	SizeBytes                 int64
}

func (r *Repository) CreateIssued(ctx context.Context, clinicID uuid.UUID, n newIssued) (Document, error) {
	row, err := r.q.CreateIssuedPatientDocument(ctx, db.CreateIssuedPatientDocumentParams{
		ID: n.ID, ClinicID: clinicID, PatientID: n.PatientID, Name: n.Name,
		SizeBytes: n.SizeBytes, UploadedBy: n.UploadedBy,
	})
	if err != nil {
		return Document{}, err
	}
	return toModel(row), nil
}

func (r *Repository) MarkReopened(ctx context.Context, clinicID, appointmentID uuid.UUID) error {
	return r.q.MarkAppointmentDocumentsReopened(ctx, db.MarkAppointmentDocumentsReopenedParams{
		ClinicID: clinicID, AppointmentID: &appointmentID,
	})
}

func (r *Repository) MarkAvailable(ctx context.Context, clinicID, id uuid.UUID) (Document, error) {
	row, err := r.q.MarkPatientDocumentAvailable(ctx, db.MarkPatientDocumentAvailableParams{ClinicID: clinicID, ID: id})
	if _, err := one(row, err); err != nil {
		return Document{}, err
	}
	return r.Get(ctx, clinicID, id)
}

func (r *Repository) DeletePending(ctx context.Context, clinicID, id uuid.UUID) error {
	return r.q.DeletePendingPatientDocument(ctx, db.DeletePendingPatientDocumentParams{ClinicID: clinicID, ID: id})
}

// Archive arquiva o documento disponível; sem documento é ErrDocumentNotFound.
func (r *Repository) Archive(ctx context.Context, clinicID, id uuid.UUID) error {
	n, err := r.q.ArchivePatientDocument(ctx, db.ArchivePatientDocumentParams{ClinicID: clinicID, ID: id})
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrDocumentNotFound
	}
	return nil
}

func (r *Repository) List(ctx context.Context, clinicID, patientID uuid.UUID, categories []string, p httpx.Pagination) ([]Document, int64, error) {
	total, err := r.q.CountPatientDocuments(ctx, db.CountPatientDocumentsParams{
		ClinicID: clinicID, PatientID: patientID, Categories: categories,
	})
	if err != nil {
		return nil, 0, err
	}
	rows, err := r.q.ListPatientDocuments(ctx, db.ListPatientDocumentsParams{
		ClinicID: clinicID, PatientID: patientID, Categories: categories,
		PageLimit: p.Limit(), PageOffset: p.Offset(),
	})
	if err != nil {
		return nil, 0, err
	}
	out := make([]Document, len(rows))
	for i, row := range rows {
		out[i] = withUploader(row.PatientDocument, row.UploadedByName, row.AppointmentStartsAt)
	}
	return out, total, nil
}

func (r *Repository) LogAccess(ctx context.Context, clinicID, documentID, userID uuid.UUID, action string) error {
	return r.q.CreateDocumentAccessLog(ctx, db.CreateDocumentAccessLogParams{
		ClinicID: clinicID, DocumentID: documentID, UserID: userID, Action: action,
	})
}

func one(row db.PatientDocument, err error) (Document, error) {
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return Document{}, ErrDocumentNotFound
	case err != nil:
		return Document{}, err
	}
	return toModel(row), nil
}

func withUploader(d db.PatientDocument, uploaderName string, appointmentStartsAt *time.Time) Document {
	m := toModel(d)
	m.UploadedByName = uploaderName
	m.AppointmentStartsAt = appointmentStartsAt
	return m
}

func toModel(d db.PatientDocument) Document {
	m := Document{
		ID: d.ID, ClinicID: d.ClinicID, PatientID: d.PatientID, Category: d.Category,
		Name: d.Name, ContentType: d.ContentType, SizeBytes: d.SizeBytes, Status: d.Status,
		UploadedBy: d.UploadedBy, CreatedAt: d.CreatedAt, UpdatedAt: d.UpdatedAt,
		AppointmentID: d.AppointmentID, ReopenedAt: d.ReopenedAt,
	}
	if d.ContentSha256 != nil {
		m.ContentSHA256 = *d.ContentSha256
	}
	return m
}
