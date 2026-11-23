package patients

import (
	"time"

	"github.com/google/uuid"
)

const dateLayout = "2006-01-02"

// patientRequest é o corpo de POST e PUT. Documentos e telefones podem vir
// com ou sem máscara.
type patientRequest struct {
	FullName   string  `json:"full_name" validate:"required,max=200"`
	SocialName *string `json:"social_name" validate:"omitempty,max=200"`
	CPF        *string `json:"cpf" validate:"omitempty,cpf"`
	BirthDate  *string `json:"birth_date" validate:"omitempty,datetime=2006-01-02"`
	Sex        *string `json:"sex" validate:"omitempty,oneof=female male other"`
	Phone      *string `json:"phone" validate:"omitempty,phone"`
	WhatsApp   *string `json:"whatsapp" validate:"omitempty,phone"`
	Email      *string `json:"email" validate:"omitempty,email,max=254"`
	ZipCode    *string `json:"zip_code" validate:"omitempty,cep"`
	Street     *string `json:"street" validate:"omitempty,max=200"`
	Number     *string `json:"number" validate:"omitempty,max=20"`
	Complement *string `json:"complement" validate:"omitempty,max=200"`
	District   *string `json:"district" validate:"omitempty,max=200"`
	City       *string `json:"city" validate:"omitempty,max=200"`
	State      *string `json:"state" validate:"omitempty,uf"`
	Notes      *string `json:"notes" validate:"omitempty,max=5000"`

	GuardianName          *string `json:"guardian_name" validate:"omitempty,max=200"`
	GuardianCPF           *string `json:"guardian_cpf" validate:"omitempty,cpf"`
	GuardianPhone         *string `json:"guardian_phone" validate:"omitempty,phone"`
	GuardianRelationship  *string `json:"guardian_relationship" validate:"omitempty,max=50"`
	EmergencyContactName  *string `json:"emergency_contact_name" validate:"omitempty,max=200"`
	EmergencyContactPhone *string `json:"emergency_contact_phone" validate:"omitempty,phone"`
}

type patientResponse struct {
	ID         uuid.UUID `json:"id"`
	FullName   string    `json:"full_name"`
	SocialName *string   `json:"social_name"`
	CPF        *string   `json:"cpf"`
	BirthDate  *string   `json:"birth_date"`
	Sex        *Sex      `json:"sex"`
	Phone      *string   `json:"phone"`
	WhatsApp   *string   `json:"whatsapp"`
	Email      *string   `json:"email"`
	ZipCode    *string   `json:"zip_code"`
	Street     *string   `json:"street"`
	Number     *string   `json:"number"`
	Complement *string   `json:"complement"`
	District   *string   `json:"district"`
	City       *string   `json:"city"`
	State      *string   `json:"state"`
	Notes      *string   `json:"notes"`

	GuardianName          *string `json:"guardian_name"`
	GuardianCPF           *string `json:"guardian_cpf"`
	GuardianPhone         *string `json:"guardian_phone"`
	GuardianRelationship  *string `json:"guardian_relationship"`
	EmergencyContactName  *string `json:"emergency_contact_name"`
	EmergencyContactPhone *string `json:"emergency_contact_phone"`

	ArchivedAt *time.Time `json:"archived_at"`
	CreatedAt  time.Time  `json:"created_at"`
	UpdatedAt  time.Time  `json:"updated_at"`
}

// toData converte o corpo já validado pelo Bind.
func (r patientRequest) toData() Data {
	d := Data{
		FullName: r.FullName, SocialName: r.SocialName, CPF: r.CPF, Phone: r.Phone,
		WhatsApp: r.WhatsApp, Email: r.Email, ZipCode: r.ZipCode, Street: r.Street,
		Number: r.Number, Complement: r.Complement, District: r.District, City: r.City,
		State: r.State, Notes: r.Notes,
		GuardianName: r.GuardianName, GuardianCPF: r.GuardianCPF, GuardianPhone: r.GuardianPhone,
		GuardianRelationship: r.GuardianRelationship, EmergencyContactName: r.EmergencyContactName,
		EmergencyContactPhone: r.EmergencyContactPhone,
	}
	if r.BirthDate != nil && *r.BirthDate != "" {
		if t, err := time.Parse(dateLayout, *r.BirthDate); err == nil {
			d.BirthDate = &t
		}
	}
	if r.Sex != nil && *r.Sex != "" {
		s := Sex(*r.Sex)
		d.Sex = &s
	}
	return d
}

// toResponse: instantes em UTC e datas em YYYY-MM-DD (AGENTS.md §8).
func toResponse(p Patient) patientResponse {
	res := patientResponse{
		ID: p.ID, FullName: p.FullName, SocialName: p.SocialName, CPF: p.CPF, Sex: p.Sex,
		Phone: p.Phone, WhatsApp: p.WhatsApp, Email: p.Email, ZipCode: p.ZipCode,
		Street: p.Street, Number: p.Number, Complement: p.Complement, District: p.District,
		City: p.City, State: p.State, Notes: p.Notes,
		GuardianName: p.GuardianName, GuardianCPF: p.GuardianCPF, GuardianPhone: p.GuardianPhone,
		GuardianRelationship: p.GuardianRelationship, EmergencyContactName: p.EmergencyContactName,
		EmergencyContactPhone: p.EmergencyContactPhone,
		CreatedAt:             p.CreatedAt.UTC(), UpdatedAt: p.UpdatedAt.UTC(),
	}
	if p.BirthDate != nil {
		s := p.BirthDate.Format(dateLayout)
		res.BirthDate = &s
	}
	if p.ArchivedAt != nil {
		t := p.ArchivedAt.UTC()
		res.ArchivedAt = &t
	}
	return res
}

func toResponses(ps []Patient) []patientResponse {
	out := make([]patientResponse, len(ps))
	for i, p := range ps {
		out[i] = toResponse(p)
	}
	return out
}

// anamnesisRequest é o corpo de PUT /patients/{id}/anamnesis. Condições e
// ASA são conferidas pelo model (normalizeAnamnesis).
type anamnesisRequest struct {
	Allergies      []string `json:"allergies" validate:"max=100"`
	Conditions     []string `json:"conditions" validate:"max=50"`
	Medications    string   `json:"medications"`
	ASAStatus      string   `json:"asa_status"`
	ClinicalAlerts string   `json:"clinical_alerts"`
	Notes          string   `json:"notes"`
}

type anamnesisResponse struct {
	PatientID      uuid.UUID   `json:"patient_id"`
	Allergies      []string    `json:"allergies"`
	Conditions     []Condition `json:"conditions"`
	Medications    string      `json:"medications"`
	ASAStatus      ASAStatus   `json:"asa_status"`
	ClinicalAlerts string      `json:"clinical_alerts"`
	Notes          string      `json:"notes"`
	UpdatedBy      uuid.UUID   `json:"updated_by"`
	UpdatedByName  string      `json:"updated_by_name"`
	UpdatedAt      time.Time   `json:"updated_at"`
}

func (r anamnesisRequest) toData() AnamnesisData {
	conds := make([]Condition, len(r.Conditions))
	for i, c := range r.Conditions {
		conds[i] = Condition(c)
	}
	return AnamnesisData{
		Allergies: r.Allergies, Conditions: conds, Medications: r.Medications,
		ASAStatus: ASAStatus(r.ASAStatus), ClinicalAlerts: r.ClinicalAlerts, Notes: r.Notes,
	}
}

// toAnamnesisResponse: listas vazias saem como [] e o instante em UTC.
func toAnamnesisResponse(a Anamnesis) anamnesisResponse {
	res := anamnesisResponse{
		PatientID: a.PatientID, Allergies: a.Allergies, Conditions: a.Conditions,
		Medications: a.Medications, ASAStatus: a.ASAStatus, ClinicalAlerts: a.ClinicalAlerts,
		Notes: a.Notes, UpdatedBy: a.UpdatedBy, UpdatedByName: a.UpdatedByName,
		UpdatedAt: a.UpdatedAt.UTC(),
	}
	if res.Allergies == nil {
		res.Allergies = []string{}
	}
	if res.Conditions == nil {
		res.Conditions = []Condition{}
	}
	return res
}
