package documents

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/jardelkuhnen/odontoluna/api/internal/db"
	"github.com/jardelkuhnen/odontoluna/api/internal/patients"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/auth"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/database"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/httpx"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/storage"
)

type Service struct {
	pool     *pgxpool.Pool
	repo     *Repository
	patients *patients.Service
	store    storage.Store
	now      func() time.Time
}

func NewService(pool *pgxpool.Pool, repo *Repository, patients *patients.Service, store storage.Store) *Service {
	return &Service{pool: pool, repo: repo, patients: patients, store: store, now: time.Now}
}

// Upload registra o documento como pendente e devolve a URL para o cliente
// enviar o arquivo. Papel sem acesso à categoria é ErrForbidden; paciente de
// outra clínica é ErrPatientNotFound.
func (s *Service) Upload(ctx context.Context, clinicID, userID uuid.UUID, role auth.Role, patientID uuid.UUID, category, name, contentType string, size int64) (Document, string, time.Time, error) {
	name, err := cleanName(name)
	if err != nil {
		return Document{}, "", time.Time{}, err
	}
	if err := validateUpload(contentType, size); err != nil {
		return Document{}, "", time.Time{}, err
	}
	if !canAccess(role, category) {
		return Document{}, "", time.Time{}, httpx.ErrForbidden
	}
	ok, err := s.patients.Exists(ctx, clinicID, patientID)
	if err != nil {
		return Document{}, "", time.Time{}, err
	}
	if !ok {
		return Document{}, "", time.Time{}, patients.ErrPatientNotFound
	}
	d, err := s.repo.Create(ctx, clinicID, newDocument{
		PatientID: patientID, UploadedBy: userID, Category: category, Name: name,
		ContentType: contentType, SizeBytes: size,
	})
	if err != nil {
		return Document{}, "", time.Time{}, err
	}
	url, err := s.store.PresignPut(ctx, objectKey(clinicID, patientID, d.ID), contentType, size, URLTTL)
	if err != nil {
		return Document{}, "", time.Time{}, err
	}
	return d, url, s.now().Add(URLTTL), nil
}

// Confirm conclui o envio: confere no storage o tamanho e os magic bytes e
// só então marca o documento como disponível. Arquivo inválido é apagado do
// storage e do banco (422). Confirmar de novo um documento disponível não é
// erro.
func (s *Service) Confirm(ctx context.Context, clinicID uuid.UUID, role auth.Role, id uuid.UUID) (Document, error) {
	d, err := s.get(ctx, clinicID, role, id)
	if err != nil {
		return Document{}, err
	}
	if d.Status == StatusAvailable {
		return d, nil
	}
	key := objectKey(clinicID, d.PatientID, d.ID)
	obj, err := s.store.Stat(ctx, key, sniffLen)
	if errors.Is(err, storage.ErrObjectNotFound) {
		return Document{}, errNotUploaded
	}
	if err != nil {
		return Document{}, err
	}
	if err := validateObject(d, obj); err != nil {
		if err := s.store.Delete(ctx, key); err != nil {
			return Document{}, err
		}
		if err := s.repo.DeletePending(ctx, clinicID, id); err != nil {
			return Document{}, err
		}
		return Document{}, errInvalidFile
	}
	return s.repo.MarkAvailable(ctx, clinicID, id)
}

// List devolve os documentos disponíveis do paciente que o papel enxerga.
func (s *Service) List(ctx context.Context, clinicID uuid.UUID, role auth.Role, patientID uuid.UUID, p httpx.Pagination) ([]Document, int64, error) {
	ok, err := s.patients.Exists(ctx, clinicID, patientID)
	if err != nil {
		return nil, 0, err
	}
	if !ok {
		return nil, 0, patients.ErrPatientNotFound
	}
	return s.repo.List(ctx, clinicID, patientID, visibleCategories(role), p)
}

// Download emite a URL de leitura (inline para exibir no navegador, senão
// para baixar) e registra o acesso no log. Documento de categoria que o papel
// não vê é ErrDocumentNotFound.
func (s *Service) Download(ctx context.Context, clinicID, userID uuid.UUID, role auth.Role, id uuid.UUID, inline bool) (string, time.Time, error) {
	d, err := s.getAvailable(ctx, clinicID, role, id)
	if err != nil {
		return "", time.Time{}, err
	}
	url, err := s.store.PresignGet(ctx, objectKey(clinicID, d.PatientID, d.ID), d.Name, inline, URLTTL)
	if err != nil {
		return "", time.Time{}, err
	}
	if err := s.repo.LogAccess(ctx, clinicID, id, userID, ActionDownload); err != nil {
		return "", time.Time{}, err
	}
	return url, s.now().Add(URLTTL), nil
}

// Delete arquiva o documento, apaga o arquivo do storage e registra a
// exclusão no log, numa transação: se o storage falha, nada é arquivado.
func (s *Service) Delete(ctx context.Context, clinicID, userID uuid.UUID, role auth.Role, id uuid.UUID) error {
	d, err := s.getAvailable(ctx, clinicID, role, id)
	if err != nil {
		return err
	}
	return database.WithTx(ctx, s.pool, func(q *db.Queries) error {
		repo := NewRepository(q)
		if err := repo.Archive(ctx, clinicID, id); err != nil {
			return err
		}
		if err := repo.LogAccess(ctx, clinicID, id, userID, ActionDelete); err != nil {
			return err
		}
		return s.store.Delete(ctx, objectKey(clinicID, d.PatientID, d.ID))
	})
}

// get devolve o documento se o papel enxerga a categoria; senão, como se
// não existisse.
func (s *Service) get(ctx context.Context, clinicID uuid.UUID, role auth.Role, id uuid.UUID) (Document, error) {
	d, err := s.repo.Get(ctx, clinicID, id)
	if err != nil {
		return Document{}, err
	}
	if !canAccess(role, d.Category) {
		return Document{}, ErrDocumentNotFound
	}
	return d, nil
}

func (s *Service) getAvailable(ctx context.Context, clinicID uuid.UUID, role auth.Role, id uuid.UUID) (Document, error) {
	d, err := s.get(ctx, clinicID, role, id)
	if err != nil {
		return Document{}, err
	}
	if d.Status != StatusAvailable {
		return Document{}, ErrDocumentNotFound
	}
	return d, nil
}
