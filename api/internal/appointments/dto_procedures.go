package appointments

import (
	"time"

	"github.com/google/uuid"
)

// proceduresRequest é o corpo de PUT /appointments/{id}/procedures: a lista
// completa do que foi lançado à mão.
type proceduresRequest struct {
	Items []procedureItemRequest `json:"items" validate:"max=100,dive"`
}

type procedureItemRequest struct {
	ProcedureID string  `json:"procedure_id" validate:"required,uuid"`
	Quantity    float64 `json:"quantity" validate:"gt=0"`
}

func (r proceduresRequest) toEntries() []ProcedureEntry {
	out := make([]ProcedureEntry, len(r.Items))
	for i, it := range r.Items {
		out[i] = ProcedureEntry{ProcedureID: uuid.MustParse(it.ProcedureID), Quantity: it.Quantity}
	}
	return out
}

type procedureResponse struct {
	ID            uuid.UUID  `json:"id"`
	ProcedureID   uuid.UUID  `json:"procedure_id"`
	ProcedureName string     `json:"procedure_name"`
	PlanItemID    *uuid.UUID `json:"plan_item_id"`
	Quantity      float64    `json:"quantity"`
	CreatedBy     uuid.UUID  `json:"created_by"`
	CreatedAt     time.Time  `json:"created_at"`
}

func toProcedureResponses(ps []PerformedProcedure) []procedureResponse {
	out := make([]procedureResponse, len(ps))
	for i, p := range ps {
		out[i] = procedureResponse{
			ID: p.ID, ProcedureID: p.ProcedureID, ProcedureName: p.ProcedureName, PlanItemID: p.PlanItemID, Quantity: p.Quantity,
			CreatedBy: p.CreatedBy, CreatedAt: p.CreatedAt.UTC(),
		}
	}
	return out
}
