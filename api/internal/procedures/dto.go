package procedures

import (
	"time"

	"github.com/google/uuid"

	"github.com/jardelkuhnen/odontoluna/api/internal/platform/br"
)

type categoryCreateRequest struct {
	Name     string `json:"name" validate:"required,max=60"`
	Position *int32 `json:"position" validate:"omitempty,gte=0,lte=1000"`
}

type categoryUpdateRequest struct {
	Name     string `json:"name" validate:"required,max=60"`
	Position *int32 `json:"position" validate:"required,gte=0,lte=1000"`
}

type categoryResponse struct {
	ID        uuid.UUID `json:"id"`
	Name      string    `json:"name"`
	Position  int32     `json:"position"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

func toCategoryResponse(c Category) categoryResponse {
	return categoryResponse{
		ID: c.ID, Name: c.Name, Position: c.Position,
		CreatedAt: c.CreatedAt.UTC(), UpdatedAt: c.UpdatedAt.UTC(),
	}
}

func toCategoryResponses(cs []Category) []categoryResponse {
	out := make([]categoryResponse, len(cs))
	for i, c := range cs {
		out[i] = toCategoryResponse(c)
	}
	return out
}

// procedureRequest serve para criar e para substituir (PUT). Preço até
// R$ 1.000.000,00; duração de 5 min a 8 h.
type procedureRequest struct {
	CategoryID      string  `json:"category_id" validate:"required,uuid"`
	Code            *string `json:"code" validate:"omitempty,max=20"`
	Name            string  `json:"name" validate:"required,max=120"`
	Description     *string `json:"description" validate:"omitempty,max=1000"`
	PriceCents      *int64  `json:"price_cents" validate:"required,gte=0,lte=100000000"`
	DurationMinutes *int32  `json:"duration_minutes" validate:"required,gte=5,lte=480"`
}

// toData supõe o request já validado (category_id é UUID, ponteiros
// obrigatórios preenchidos).
func (r procedureRequest) toData() Data {
	return Data{
		CategoryID:      uuid.MustParse(r.CategoryID),
		Code:            r.Code,
		Name:            r.Name,
		Description:     r.Description,
		PriceCents:      br.Cents(*r.PriceCents),
		DurationMinutes: *r.DurationMinutes,
	}
}

type procedureResponse struct {
	ID              uuid.UUID `json:"id"`
	CategoryID      uuid.UUID `json:"category_id"`
	Code            *string   `json:"code"`
	Name            string    `json:"name"`
	Description     *string   `json:"description"`
	PriceCents      int64     `json:"price_cents"`
	DurationMinutes int32     `json:"duration_minutes"`
	CreatedAt       time.Time `json:"created_at"`
	UpdatedAt       time.Time `json:"updated_at"`
}

func toResponse(p Procedure) procedureResponse {
	return procedureResponse{
		ID: p.ID, CategoryID: p.CategoryID, Code: p.Code, Name: p.Name,
		Description: p.Description, PriceCents: int64(p.PriceCents),
		DurationMinutes: p.DurationMinutes,
		CreatedAt:       p.CreatedAt.UTC(), UpdatedAt: p.UpdatedAt.UTC(),
	}
}

func toResponses(ps []Procedure) []procedureResponse {
	out := make([]procedureResponse, len(ps))
	for i, p := range ps {
		out[i] = toResponse(p)
	}
	return out
}
