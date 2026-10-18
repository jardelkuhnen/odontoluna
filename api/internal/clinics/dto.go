package clinics

import (
	"time"

	"github.com/google/uuid"
)

// clinicRequest é o corpo do PUT: substitui todos os campos editáveis.
// Documento, telefone e CEP podem vir com ou sem máscara. Formatos (CNPJ/CPF,
// telefone, CEP, UF, e-mail) são validados no service, depois de tirar os
// espaços: aqui só obrigatoriedade e tamanho.
type clinicRequest struct {
	LegalName      *string `json:"legal_name" validate:"omitempty,max=200"`
	TradeName      string  `json:"trade_name" validate:"required,max=200"`
	DocumentType   string  `json:"document_type" validate:"required,oneof=cnpj cpf"`
	Document       string  `json:"document" validate:"required,max=30"`
	CROResponsible *string `json:"cro_responsible" validate:"omitempty,max=30"`
	Email          *string `json:"email" validate:"omitempty,max=254"`
	Phone          *string `json:"phone" validate:"omitempty,max=30"`
	ZipCode        *string `json:"zip_code" validate:"omitempty,max=20"`
	Street         *string `json:"street" validate:"omitempty,max=200"`
	Number         *string `json:"number" validate:"omitempty,max=20"`
	Complement     *string `json:"complement" validate:"omitempty,max=200"`
	District       *string `json:"district" validate:"omitempty,max=200"`
	City           *string `json:"city" validate:"omitempty,max=200"`
	State          *string `json:"state" validate:"omitempty,max=10"`
	Timezone       string  `json:"timezone" validate:"required"`
}

type clinicResponse struct {
	ID             uuid.UUID    `json:"id"`
	LegalName      *string      `json:"legal_name"`
	TradeName      string       `json:"trade_name"`
	DocumentType   DocumentType `json:"document_type"`
	Document       string       `json:"document"`
	CROResponsible *string      `json:"cro_responsible"`
	Email          *string      `json:"email"`
	Phone          *string      `json:"phone"`
	ZipCode        *string      `json:"zip_code"`
	Street         *string      `json:"street"`
	Number         *string      `json:"number"`
	Complement     *string      `json:"complement"`
	District       *string      `json:"district"`
	City           *string      `json:"city"`
	State          *string      `json:"state"`
	Timezone       string       `json:"timezone"`
	CreatedAt      time.Time    `json:"created_at"`
	UpdatedAt      time.Time    `json:"updated_at"`
}

// toData converte o corpo já validado pelo Bind.
func (r clinicRequest) toData() Data {
	return Data{
		LegalName: r.LegalName, TradeName: r.TradeName, DocumentType: DocumentType(r.DocumentType),
		Document: r.Document, CROResponsible: r.CROResponsible, Email: r.Email, Phone: r.Phone,
		ZipCode: r.ZipCode, Street: r.Street, Number: r.Number, Complement: r.Complement,
		District: r.District, City: r.City, State: r.State, Timezone: r.Timezone,
	}
}

func toResponse(c Clinic) clinicResponse {
	return clinicResponse{
		ID: c.ID, LegalName: c.LegalName, TradeName: c.TradeName, DocumentType: c.DocumentType,
		Document: c.Document, CROResponsible: c.CROResponsible, Email: c.Email, Phone: c.Phone,
		ZipCode: c.ZipCode, Street: c.Street, Number: c.Number, Complement: c.Complement,
		District: c.District, City: c.City, State: c.State, Timezone: c.Timezone,
		CreatedAt: c.CreatedAt.UTC(), UpdatedAt: c.UpdatedAt.UTC(),
	}
}
