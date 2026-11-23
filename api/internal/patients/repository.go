package patients

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/jardelkuhnen/odontoluna/api/internal/db"
)

const cpfUniqueConstraint = "patients_clinic_id_cpf_key"

type Repository struct {
	q *db.Queries
}

func NewRepository(q *db.Queries) *Repository {
	return &Repository{q: q}
}

func (r *Repository) Create(ctx context.Context, clinicID uuid.UUID, d Data) (Patient, error) {
	return one(r.q.CreatePatient(ctx, db.CreatePatientParams{
		ClinicID: clinicID, FullName: d.FullName, SocialName: d.SocialName, Cpf: d.CPF,
		BirthDate: d.BirthDate, Sex: sexToDB(d.Sex), Phone: d.Phone, Whatsapp: d.WhatsApp,
		Email: d.Email, ZipCode: d.ZipCode, Street: d.Street, Number: d.Number,
		Complement: d.Complement, District: d.District, City: d.City, State: d.State,
		Notes: d.Notes, GuardianName: d.GuardianName, GuardianCpf: d.GuardianCPF,
		GuardianPhone: d.GuardianPhone, GuardianRelationship: d.GuardianRelationship,
		EmergencyContactName: d.EmergencyContactName, EmergencyContactPhone: d.EmergencyContactPhone,
	}))
}

func (r *Repository) Get(ctx context.Context, clinicID, id uuid.UUID) (Patient, error) {
	return one(r.q.GetPatient(ctx, db.GetPatientParams{ID: id, ClinicID: clinicID}))
}

func (r *Repository) Exists(ctx context.Context, clinicID, id uuid.UUID) (bool, error) {
	return r.q.PatientExists(ctx, db.PatientExistsParams{ID: id, ClinicID: clinicID})
}

func (r *Repository) Update(ctx context.Context, clinicID, id uuid.UUID, d Data) (Patient, error) {
	return one(r.q.UpdatePatient(ctx, db.UpdatePatientParams{
		ID: id, ClinicID: clinicID, FullName: d.FullName, SocialName: d.SocialName, Cpf: d.CPF,
		BirthDate: d.BirthDate, Sex: sexToDB(d.Sex), Phone: d.Phone, Whatsapp: d.WhatsApp,
		Email: d.Email, ZipCode: d.ZipCode, Street: d.Street, Number: d.Number,
		Complement: d.Complement, District: d.District, City: d.City, State: d.State,
		Notes: d.Notes, GuardianName: d.GuardianName, GuardianCpf: d.GuardianCPF,
		GuardianPhone: d.GuardianPhone, GuardianRelationship: d.GuardianRelationship,
		EmergencyContactName: d.EmergencyContactName, EmergencyContactPhone: d.EmergencyContactPhone,
	}))
}

func (r *Repository) SetArchived(ctx context.Context, clinicID, id uuid.UUID, archived bool) (Patient, error) {
	return one(r.q.SetPatientArchived(ctx, db.SetPatientArchivedParams{ID: id, ClinicID: clinicID, Archived: archived}))
}

func (r *Repository) List(ctx context.Context, clinicID uuid.UUID, f ListFilter) ([]Patient, int64, error) {
	namePattern, digits := parseQuery(f.Query)
	total, err := r.q.CountPatients(ctx, db.CountPatientsParams{
		ClinicID: clinicID, Archived: f.Archived, NamePattern: namePattern, Digits: digits,
	})
	if err != nil {
		return nil, 0, err
	}
	rows, err := r.q.ListPatients(ctx, db.ListPatientsParams{
		ClinicID: clinicID, Archived: f.Archived, NamePattern: namePattern, Digits: digits,
		PageLimit: f.Page.Limit(), PageOffset: f.Page.Offset(),
	})
	if err != nil {
		return nil, 0, err
	}
	out := make([]Patient, len(rows))
	for i, p := range rows {
		out[i] = toModel(p)
	}
	return out, total, nil
}

// ListActiveByPhone devolve os pacientes ativos cujo telefone ou WhatsApp é
// phone, já normalizado por br.NormalizePhone.
func (r *Repository) ListActiveByPhone(ctx context.Context, clinicID uuid.UUID, phone string) ([]Patient, error) {
	rows, err := r.q.ListActivePatientsByPhone(ctx, db.ListActivePatientsByPhoneParams{ClinicID: clinicID, Phone: phone})
	if err != nil {
		return nil, err
	}
	out := make([]Patient, len(rows))
	for i, p := range rows {
		out[i] = toModel(p)
	}
	return out, nil
}

// one converte a linha e traduz os erros do banco para erros do domínio.
func one(p db.Patient, err error) (Patient, error) {
	var pgErr *pgconn.PgError
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return Patient{}, ErrPatientNotFound
	case errors.As(err, &pgErr) && pgErr.ConstraintName == cpfUniqueConstraint:
		return Patient{}, ErrDuplicateCPF
	case err != nil:
		return Patient{}, err
	}
	return toModel(p), nil
}

func toModel(p db.Patient) Patient {
	return Patient{
		ID:       p.ID,
		ClinicID: p.ClinicID,
		Data: Data{
			FullName: p.FullName, SocialName: p.SocialName, CPF: p.Cpf, BirthDate: p.BirthDate,
			Sex: sexFromDB(p.Sex), Phone: p.Phone, WhatsApp: p.Whatsapp, Email: p.Email,
			ZipCode: p.ZipCode, Street: p.Street, Number: p.Number, Complement: p.Complement,
			District: p.District, City: p.City, State: p.State, Notes: p.Notes,
			GuardianName: p.GuardianName, GuardianCPF: p.GuardianCpf, GuardianPhone: p.GuardianPhone,
			GuardianRelationship: p.GuardianRelationship, EmergencyContactName: p.EmergencyContactName,
			EmergencyContactPhone: p.EmergencyContactPhone,
		},
		ArchivedAt: p.ArchivedAt,
		CreatedAt:  p.CreatedAt,
		UpdatedAt:  p.UpdatedAt,
	}
}

func sexToDB(s *Sex) *string {
	if s == nil {
		return nil
	}
	v := string(*s)
	return &v
}

func sexFromDB(s *string) *Sex {
	if s == nil {
		return nil
	}
	v := Sex(*s)
	return &v
}

// GetAnamnesis devolve a anamnese do paciente; nil quando ainda não foi
// preenchida.
func (r *Repository) GetAnamnesis(ctx context.Context, clinicID, patientID uuid.UUID) (*Anamnesis, error) {
	row, err := r.q.GetPatientAnamnesis(ctx, db.GetPatientAnamnesisParams{ClinicID: clinicID, PatientID: patientID})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	conds := make([]Condition, len(row.Conditions))
	for i, c := range row.Conditions {
		conds[i] = Condition(c)
	}
	return &Anamnesis{
		PatientID: row.PatientID,
		AnamnesisData: AnamnesisData{
			Allergies: row.Allergies, Conditions: conds, Medications: row.Medications,
			ASAStatus: ASAStatus(row.AsaStatus), ClinicalAlerts: row.ClinicalAlerts, Notes: row.Notes,
		},
		UpdatedBy: row.UpdatedBy, UpdatedByName: row.UpdatedByName, UpdatedAt: row.UpdatedAt,
	}, nil
}

// SaveAnamnesis grava a anamnese do paciente por cima da anterior.
func (r *Repository) SaveAnamnesis(ctx context.Context, clinicID, patientID, userID uuid.UUID, d AnamnesisData) error {
	conds := make([]string, len(d.Conditions))
	for i, c := range d.Conditions {
		conds[i] = string(c)
	}
	return r.q.UpsertPatientAnamnesis(ctx, db.UpsertPatientAnamnesisParams{
		ClinicID: clinicID, PatientID: patientID, Allergies: d.Allergies, Conditions: conds,
		Medications: d.Medications, AsaStatus: string(d.ASAStatus), ClinicalAlerts: d.ClinicalAlerts,
		Notes: d.Notes, UpdatedBy: userID,
	})
}
