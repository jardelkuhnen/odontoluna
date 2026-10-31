package inventory

import (
	"time"

	"github.com/google/uuid"
)

type materialRequest struct {
	Name     string  `json:"name" validate:"required,max=120"`
	Unit     string  `json:"unit" validate:"required,oneof=un box ml g pair"`
	MinStock float64 `json:"min_stock" validate:"gte=0"`
	Active   *bool   `json:"active"`
}

// toData supõe o request já validado; active ausente é ativo.
func (r materialRequest) toData() Data {
	active := r.Active == nil || *r.Active
	return Data{Name: r.Name, Unit: Unit(r.Unit), MinStock: r.MinStock, Active: active}
}

type entryRequest struct {
	Quantity      float64 `json:"quantity" validate:"gt=0"`
	UnitCostCents *int64  `json:"unit_cost_cents" validate:"omitempty,gte=0,lte=100000000"`
}

type adjustmentRequest struct {
	Counted float64 `json:"counted" validate:"gte=0"`
	Reason  string  `json:"reason" validate:"required,max=500"`
}

// usagesRequest é o corpo de PUT /procedures/{id}/materials: a ficha completa.
type usagesRequest struct {
	Items []usageRequest `json:"items" validate:"max=100,dive"`
}

type usageRequest struct {
	MaterialID string  `json:"material_id" validate:"required,uuid"`
	Quantity   float64 `json:"quantity" validate:"gt=0"`
}

func (r usagesRequest) toUsages() []Usage {
	out := make([]Usage, len(r.Items))
	for i, it := range r.Items {
		out[i] = Usage{MaterialID: uuid.MustParse(it.MaterialID), Quantity: it.Quantity}
	}
	return out
}

type materialResponse struct {
	ID        uuid.UUID `json:"id"`
	Name      string    `json:"name"`
	Unit      Unit      `json:"unit"`
	MinStock  float64   `json:"min_stock"`
	Active    bool      `json:"active"`
	Balance   float64   `json:"balance"`
	BelowMin  bool      `json:"below_min"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

func toMaterialResponse(m Material) materialResponse {
	return materialResponse{
		ID: m.ID, Name: m.Name, Unit: m.Unit, MinStock: m.MinStock, Active: m.Active,
		Balance: m.Balance, BelowMin: m.BelowMin, CreatedAt: m.CreatedAt.UTC(), UpdatedAt: m.UpdatedAt.UTC(),
	}
}

func toMaterialResponses(ms []Material) []materialResponse {
	out := make([]materialResponse, len(ms))
	for i, m := range ms {
		out[i] = toMaterialResponse(m)
	}
	return out
}

type movementResponse struct {
	ID            uuid.UUID  `json:"id"`
	MaterialID    uuid.UUID  `json:"material_id"`
	Kind          Kind       `json:"kind"`
	Quantity      float64    `json:"quantity"`
	UnitCostCents *int64     `json:"unit_cost_cents"`
	Reason        *string    `json:"reason"`
	AppointmentID *uuid.UUID `json:"appointment_id"`
	CreatedBy     uuid.UUID  `json:"created_by"`
	CreatedAt     time.Time  `json:"created_at"`
}

func toMovementResponses(ms []Movement) []movementResponse {
	out := make([]movementResponse, len(ms))
	for i, m := range ms {
		out[i] = movementResponse{
			ID: m.ID, MaterialID: m.MaterialID, Kind: m.Kind, Quantity: m.Quantity,
			UnitCostCents: m.UnitCostCents, Reason: m.Reason, AppointmentID: m.AppointmentID,
			CreatedBy: m.CreatedBy, CreatedAt: m.CreatedAt.UTC(),
		}
	}
	return out
}

type UsageResponse struct {
	MaterialID   uuid.UUID `json:"material_id"`
	MaterialName string    `json:"material_name"`
	Unit         Unit      `json:"unit"`
	Quantity     float64   `json:"quantity"`
}

// ToUsageResponses é usado pela rota de baixa prevista da consulta.
func ToUsageResponses(us []Usage) []UsageResponse {
	out := make([]UsageResponse, len(us))
	for i, u := range us {
		out[i] = UsageResponse(u)
	}
	return out
}
