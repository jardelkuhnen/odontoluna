package patients

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"

	"github.com/jardelkuhnen/odontoluna/api/internal/platform/br"
)

type Service struct {
	repo *Repository
	now  func() time.Time
}

func NewService(repo *Repository) *Service {
	return &Service{repo: repo, now: time.Now}
}

// List devolve a página de pacientes e o total. Por padrão só os ativos;
// com Archived, só os arquivados.
func (s *Service) List(ctx context.Context, clinicID uuid.UUID, f ListFilter) ([]Patient, int64, error) {
	return s.repo.List(ctx, clinicID, f)
}

func (s *Service) Create(ctx context.Context, clinicID uuid.UUID, d Data) (Patient, error) {
	d, err := s.normalize(d)
	if err != nil {
		return Patient{}, err
	}
	return s.repo.Create(ctx, clinicID, d)
}

// Get devolve o paciente da clínica, arquivado ou não. Usado também por
// outros domínios (agenda, orçamentos).
func (s *Service) Get(ctx context.Context, clinicID, id uuid.UUID) (Patient, error) {
	return s.repo.Get(ctx, clinicID, id)
}

// Exists diz se o paciente existe na clínica. Usado por outros domínios.
func (s *Service) Exists(ctx context.Context, clinicID, id uuid.UUID) (bool, error) {
	return s.repo.Exists(ctx, clinicID, id)
}

// FindActiveByPhone devolve os pacientes ativos da clínica ligados ao telefone
// (campo phone ou whatsapp), na ordem de cadastro. O telefone é normalizado;
// inválido não encontra ninguém. Usado pela identificação do autoatendimento.
func (s *Service) FindActiveByPhone(ctx context.Context, clinicID uuid.UUID, phone string) ([]Patient, error) {
	p, ok := br.NormalizePhone(phone)
	if !ok {
		return nil, nil
	}
	return s.repo.ListActiveByPhone(ctx, clinicID, p)
}

// Update substitui os campos editáveis.
func (s *Service) Update(ctx context.Context, clinicID, id uuid.UUID, d Data) (Patient, error) {
	d, err := s.normalize(d)
	if err != nil {
		return Patient{}, err
	}
	return s.repo.Update(ctx, clinicID, id, d)
}

// SetArchived arquiva ou desarquiva. Nada de paciente é apagado (AGENTS.md
// §9). Repetir a operação não é erro.
func (s *Service) SetArchived(ctx context.Context, clinicID, id uuid.UUID, archived bool) (Patient, error) {
	return s.repo.SetArchived(ctx, clinicID, id, archived)
}

// GetAnamnesis devolve a anamnese do paciente da clínica; nil quando ainda
// não foi preenchida. Paciente de outra clínica é "não encontrado".
func (s *Service) GetAnamnesis(ctx context.Context, clinicID, patientID uuid.UUID) (*Anamnesis, error) {
	if err := s.mustExist(ctx, clinicID, patientID); err != nil {
		return nil, err
	}
	return s.repo.GetAnamnesis(ctx, clinicID, patientID)
}

// SaveAnamnesis grava a anamnese do paciente por cima da anterior, em nome
// de userID, e devolve a versão gravada.
func (s *Service) SaveAnamnesis(ctx context.Context, clinicID, patientID, userID uuid.UUID, d AnamnesisData) (Anamnesis, error) {
	d, err := normalizeAnamnesis(d)
	if err != nil {
		return Anamnesis{}, err
	}
	if err := s.mustExist(ctx, clinicID, patientID); err != nil {
		return Anamnesis{}, err
	}
	if err := s.repo.SaveAnamnesis(ctx, clinicID, patientID, userID, d); err != nil {
		return Anamnesis{}, err
	}
	a, err := s.repo.GetAnamnesis(ctx, clinicID, patientID)
	if err != nil {
		return Anamnesis{}, err
	}
	if a == nil {
		return Anamnesis{}, errors.New("patients: anamnesis not found after save")
	}
	return *a, nil
}

func (s *Service) mustExist(ctx context.Context, clinicID, patientID uuid.UUID) error {
	ok, err := s.repo.Exists(ctx, clinicID, patientID)
	if err != nil {
		return err
	}
	if !ok {
		return ErrPatientNotFound
	}
	return nil
}

// TODO: usar o fuso da clínica (clinics.timezone) quando o domínio de
// clínicas existir (T-12); hoje todas estão em São Paulo.
func (s *Service) normalize(d Data) (Data, error) {
	return normalize(d, today(s.now(), br.SaoPaulo))
}
