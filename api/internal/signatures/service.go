package signatures

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"

	"github.com/jardelkuhnen/odontoluna/api/internal/appointments"
	"github.com/jardelkuhnen/odontoluna/api/internal/clinics"
	"github.com/jardelkuhnen/odontoluna/api/internal/db"
	"github.com/jardelkuhnen/odontoluna/api/internal/documents"
	"github.com/jardelkuhnen/odontoluna/api/internal/users"
)

type Service struct {
	documents    *documents.Service
	appointments *appointments.Service
	clinics      *clinics.Service
	users        *users.Service
	repo         *Repository
}

func NewService(documents *documents.Service, appointments *appointments.Service, clinics *clinics.Service, users *users.Service, repo *Repository) *Service {
	return &Service{documents: documents, appointments: appointments, clinics: clinics, users: users, repo: repo}
}

// AuditView é a trilha de auditoria de um termo. Audited false: termo anterior
// à trilha (sem backfill), sem Record.
type AuditView struct {
	Audited bool
	Record  AuditRecord
}

// Audit devolve a trilha do termo (só admin chega aqui, pela rota). Termo
// anterior à trilha vem com Audited false; documento inexistente na clínica
// ou que não é termo é ErrAuditNotFound.
func (s *Service) Audit(ctx context.Context, clinicID, documentID uuid.UUID) (AuditView, error) {
	rec, err := s.repo.GetAudit(ctx, clinicID, documentID)
	if err == nil {
		return AuditView{Audited: true, Record: rec}, nil
	}
	if !errors.Is(err, ErrAuditNotFound) {
		return AuditView{}, err
	}
	legacy, err := s.repo.WithoutAudit(ctx, clinicID, documentID)
	if err != nil {
		return AuditView{}, err
	}
	if !legacy {
		return AuditView{}, ErrAuditNotFound
	}
	return AuditView{}, nil
}

// AppointmentStatusChanged é o appointments.StatusHook do termo. Ao concluir
// com assinatura, gera o PDF e o guarda como documento do paciente; ao
// reabrir a consulta concluída, marca o termo vigente como de consulta
// reaberta. Roda na transação da mudança de status.
func (s *Service) AppointmentStatusChanged(ctx context.Context, q *db.Queries, clinicID uuid.UUID, appt appointments.Appointment, to appointments.Status, _ *appointments.Followup, sig *appointments.Signature, now time.Time) error {
	switch {
	case to == appointments.StatusCompleted && sig != nil:
		return s.sign(ctx, q, clinicID, appt, *sig, now)
	case appt.Status == appointments.StatusCompleted && to != appointments.StatusCompleted:
		return s.documents.MarkReopened(ctx, q, clinicID, appt.ID)
	}
	return nil
}

func (s *Service) sign(ctx context.Context, q *db.Queries, clinicID uuid.UUID, appt appointments.Appointment, sig appointments.Signature, now time.Time) error {
	if err := validateImage(sig.Image); err != nil {
		return err
	}
	if !sig.Client.IP.IsValid() {
		return errClientUnknown
	}
	clinic, err := s.clinics.Get(ctx, clinicID)
	if err != nil {
		return err
	}
	collector, err := s.users.Get(ctx, clinicID, sig.CollectedBy)
	if err != nil {
		return err
	}
	performed, err := s.appointments.Procedures(ctx, clinicID, appt.ID)
	if err != nil {
		return err
	}
	term := Term{
		Clinic: clinic.TradeName, Patient: appt.PatientName, Dentist: appt.DentistName,
		CollectedBy: collector.Name, StartsAt: appt.StartsAt, EndsAt: appt.EndsAt, SignedAt: now,
		Guidance: sig.Guidance, Image: sig.Image,
		Audit: Audit{
			DocumentID: uuid.New(), AppointmentID: appt.ID,
			UserID: collector.ID, UserName: collector.Name, UserRole: sig.CollectedByRole,
			SessionID: sig.SessionID, ClientIP: sig.Client.IP, ClientPort: sig.Client.Port,
			UserAgent: sig.Client.UserAgent, ConsentAt: now,
		},
	}
	for _, p := range performed {
		term.Procedures = append(term.Procedures, Procedure{Name: p.ProcedureName, Quantity: p.Quantity})
	}
	pdf, err := RenderPDF(term)
	if err != nil {
		return err
	}
	if _, err := s.documents.CreateSigned(ctx, q, clinicID, documents.SignedTerm{
		ID: term.Audit.DocumentID, PatientID: appt.PatientID, AppointmentID: appt.ID, CollectedBy: sig.CollectedBy,
		ContentSHA256: term.Hash(), SignedAt: now, PDF: pdf,
	}); err != nil {
		return err
	}
	return NewRepository(q).CreateAudit(ctx, clinicID, term, pdf)
}
