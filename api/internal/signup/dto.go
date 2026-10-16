package signup

import "github.com/google/uuid"

type signupRequest struct {
	Clinic struct {
		TradeName    string `json:"trade_name" validate:"required,max=200"`
		DocumentType string `json:"document_type" validate:"required,oneof=cnpj cpf"`
		Document     string `json:"document" validate:"required,max=30"`
	} `json:"clinic"`
	Admin struct {
		Name     string `json:"name" validate:"required,max=200"`
		Email    string `json:"email" validate:"required,email,max=254"`
		Password string `json:"password" validate:"required,min=8,max=72"`
	} `json:"admin"`
}

func (r signupRequest) input() Input {
	return Input{
		Clinic: ClinicInput{TradeName: r.Clinic.TradeName, DocumentType: r.Clinic.DocumentType, Document: r.Clinic.Document},
		Admin:  AdminInput{Name: r.Admin.Name, Email: r.Admin.Email, Password: r.Admin.Password},
	}
}

type tokenRequest struct {
	Token string `json:"token" validate:"required"`
}

type emailRequest struct {
	Email string `json:"email" validate:"required,email,max=254"`
}

type resetPasswordRequest struct {
	Token    string `json:"token" validate:"required"`
	Password string `json:"password" validate:"required,min=8,max=72"`
}

type signupResponse struct {
	Clinic clinicResponse  `json:"clinic"`
	Admin  accountResponse `json:"admin"`
}

type clinicResponse struct {
	ID        uuid.UUID `json:"id"`
	TradeName string    `json:"trade_name"`
}

type accountResponse struct {
	ID    uuid.UUID `json:"id"`
	Name  string    `json:"name"`
	Email string    `json:"email"`
}

func toSignupResponse(r Result) signupResponse {
	return signupResponse{
		Clinic: clinicResponse{ID: r.Clinic.ID, TradeName: r.Clinic.TradeName},
		Admin:  accountResponse{ID: r.Admin.ID, Name: r.Admin.Name, Email: r.Admin.Email},
	}
}
