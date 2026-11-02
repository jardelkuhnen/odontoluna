package signatures

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/jardelkuhnen/odontoluna/api/internal/db"
)

// AuditRecord é uma linha de signature_audits.
type AuditRecord struct {
	Audit
	SignedAt        time.Time
	UserAgentFull   string
	SignatureSHA256 string
	TermVersion     string
	ConsentText     string
	PDFSHA256       string
	CreatedAt       time.Time
}

type Repository struct {
	q *db.Queries
}

func NewRepository(q *db.Queries) *Repository {
	return &Repository{q: q}
}

// CreateAudit grava a trilha do termo. A tabela só aceita inclusão.
func (r *Repository) CreateAudit(ctx context.Context, clinicID uuid.UUID, t Term, pdf []byte) error {
	a := t.Audit
	var port *int32
	if a.ClientPort > 0 {
		p := int32(a.ClientPort)
		port = &p
	}
	sum := sha256.Sum256(pdf)
	_, err := r.q.CreateSignatureAudit(ctx, db.CreateSignatureAuditParams{
		ClinicID: clinicID, DocumentID: a.DocumentID, AppointmentID: a.AppointmentID, SignedAt: t.SignedAt,
		UserID: a.UserID, UserName: a.UserName, UserRole: a.UserRole, SessionID: a.SessionID,
		ClientIp: a.ClientIP, ClientPort: port, UserAgent: a.UserAgent,
		SignatureSha256: t.ImageSHA256(), TermVersion: TermVersion, ConsentText: ConsentText,
		ConsentAt: a.ConsentAt, PdfSha256: hex.EncodeToString(sum[:]),
	})
	return err
}

// GetAudit devolve a trilha do documento, ou ErrAuditNotFound.
func (r *Repository) GetAudit(ctx context.Context, clinicID, documentID uuid.UUID) (AuditRecord, error) {
	row, err := r.q.GetSignatureAuditByDocument(ctx, db.GetSignatureAuditByDocumentParams{ClinicID: clinicID, DocumentID: documentID})
	if errors.Is(err, pgx.ErrNoRows) {
		return AuditRecord{}, ErrAuditNotFound
	}
	if err != nil {
		return AuditRecord{}, err
	}
	rec := AuditRecord{
		Audit: Audit{
			DocumentID: row.DocumentID, AppointmentID: row.AppointmentID, UserID: row.UserID,
			UserName: row.UserName, UserRole: row.UserRole, SessionID: row.SessionID,
			ClientIP: row.ClientIp, UserAgent: row.UserAgent, ConsentAt: row.ConsentAt,
		},
		SignedAt: row.SignedAt, UserAgentFull: row.UserAgent, SignatureSHA256: row.SignatureSha256,
		TermVersion: row.TermVersion, ConsentText: row.ConsentText, PDFSHA256: row.PdfSha256, CreatedAt: row.CreatedAt,
	}
	if row.ClientPort != nil {
		rec.ClientPort = int(*row.ClientPort)
	}
	return rec, nil
}

// WithoutAudit diz se o documento é um termo anterior à trilha de auditoria.
func (r *Repository) WithoutAudit(ctx context.Context, clinicID, documentID uuid.UUID) (bool, error) {
	v, err := r.q.GetVisitTermWithoutAudit(ctx, db.GetVisitTermWithoutAuditParams{ClinicID: clinicID, ID: documentID})
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	return v, err
}
