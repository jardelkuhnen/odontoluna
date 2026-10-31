package treatmentplans

import (
	"net/url"
	"time"

	"github.com/google/uuid"

	"github.com/jardelkuhnen/odontoluna/api/internal/platform/br"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/httpx"
)

const dateLayout = "2006-01-02"

// planRequest serve para criar e para trocar os dados (PUT). Items só vale
// na criação; depois os itens mudam pelas rotas de item. O preço do item
// nunca vem do cliente: vem do catálogo.
type planRequest struct {
	PatientID string  `json:"patient_id" validate:"required,uuid"`
	DentistID string  `json:"dentist_id" validate:"required,uuid"`
	Title     string  `json:"title" validate:"required,max=200"`
	Kind      string  `json:"kind" validate:"omitempty,oneof=general orthodontics"`
	Notes     *string `json:"notes" validate:"omitempty,max=2000"`
	// MaintenanceIntervalDays: dias até a próxima manutenção; vazio = 30.
	MaintenanceIntervalDays int32         `json:"maintenance_interval_days" validate:"gte=0,lte=365"`
	Items                   []itemRequest `json:"items" validate:"max=100,dive"`
}

type itemRequest struct {
	ProcedureID   string  `json:"procedure_id" validate:"required,uuid"`
	DentistID     *string `json:"dentist_id" validate:"omitempty,uuid"`
	ItemType      string  `json:"item_type" validate:"required,oneof=fixed maintenance"`
	Description   *string `json:"description" validate:"omitempty,max=200"`
	Tooth         *string `json:"tooth" validate:"omitempty,max=2"`
	Sessions      int32   `json:"sessions" validate:"gte=0,lte=60"`
	DiscountCents int64   `json:"discount_cents" validate:"gte=0,lte=100000000000"`
	IntervalDays  int32   `json:"interval_days" validate:"gte=0,lte=365"`
}

type priceRequest struct {
	PriceCents int64  `json:"price_cents" validate:"gt=0,lte=100000000"`
	StartsOn   string `json:"starts_on" validate:"required,datetime=2006-01-02"`
}

type sessionRequest struct {
	ItemID        string `json:"item_id" validate:"required,uuid"`
	AppointmentID string `json:"appointment_id" validate:"required,uuid"`
}

type sessionResponse struct {
	ID            uuid.UUID `json:"id"`
	ItemID        uuid.UUID `json:"item_id"`
	AppointmentID uuid.UUID `json:"appointment_id"`
	PerformedBy   uuid.UUID `json:"performed_by"`
	PerformedAt   time.Time `json:"performed_at"`
}

func toSessionResponse(s Session) sessionResponse {
	return sessionResponse{ID: s.ID, ItemID: s.ItemID, AppointmentID: s.AppointmentID, PerformedBy: s.PerformedBy, PerformedAt: s.PerformedAt.UTC()}
}

type closeRequest struct {
	Reason string `json:"reason" validate:"required,oneof=refused expired cancelled abandoned"`
}

// toData e toItemData supõem o request já validado (ids são UUID).
func (r planRequest) toData() Data {
	k := Kind(r.Kind)
	if k == "" {
		k = KindGeneral
	}
	return Data{
		PatientID: uuid.MustParse(r.PatientID), DentistID: uuid.MustParse(r.DentistID),
		Title: r.Title, Kind: k, Notes: r.Notes, MaintenanceIntervalDays: r.MaintenanceIntervalDays,
	}
}

func (r planRequest) toItems() []ItemData {
	out := make([]ItemData, len(r.Items))
	for i, it := range r.Items {
		out[i] = it.toItemData()
	}
	return out
}

func (r itemRequest) toItemData() ItemData {
	d := ItemData{
		ProcedureID: uuid.MustParse(r.ProcedureID), Type: ItemType(r.ItemType), Description: r.Description,
		Tooth: r.Tooth, Sessions: r.Sessions, DiscountCents: br.Cents(r.DiscountCents), IntervalDays: r.IntervalDays,
	}
	if r.DentistID != nil && *r.DentistID != "" {
		id := uuid.MustParse(*r.DentistID)
		d.DentistID = &id
	}
	return d
}

type planResponse struct {
	ID                      uuid.UUID            `json:"id"`
	Number                  int32                `json:"number"`
	PatientID               uuid.UUID            `json:"patient_id"`
	PatientName             string               `json:"patient_name"`
	DentistID               uuid.UUID            `json:"dentist_id"`
	DentistName             *string              `json:"dentist_name"`
	Title                   string               `json:"title"`
	Kind                    Kind                 `json:"kind"`
	Notes                   *string              `json:"notes"`
	Status                  Status               `json:"status"`
	CloseReason             *CloseReason         `json:"close_reason"`
	CreatedAt               time.Time            `json:"created_at"`
	UpdatedAt               time.Time            `json:"updated_at"`
	MaintenanceIntervalDays int32                `json:"maintenance_interval_days"`
	NextMaintenance         *maintenanceResponse `json:"next_maintenance"`
	Items                   []itemResponse       `json:"items,omitempty"`
}

type itemResponse struct {
	ID          uuid.UUID  `json:"id"`
	ProcedureID uuid.UUID  `json:"procedure_id"`
	DentistID   *uuid.UUID `json:"dentist_id"`
	ItemType    ItemType   `json:"item_type"`
	Description string     `json:"description"`
	Tooth       *string    `json:"tooth"`
	Position    int32      `json:"position"`
	Done        bool       `json:"done"`
	// Item fixo.
	Sessions       *int32 `json:"sessions"`
	UnitPriceCents *int64 `json:"unit_price_cents"`
	DiscountCents  *int64 `json:"discount_cents"`
	TotalCents     *int64 `json:"total_cents"`
	// Manutenção.
	IntervalDays      *int32          `json:"interval_days"`
	CurrentPriceCents *int64          `json:"current_price_cents"`
	Prices            []priceResponse `json:"prices,omitempty"`
	// Progresso: "feitas/previstas" no item fixo, "N manutenções, última em
	// DD/MM" na manutenção.
	SessionsDone  int32      `json:"sessions_done"`
	LastSessionAt *time.Time `json:"last_session_at"`
}

type priceResponse struct {
	ID         uuid.UUID `json:"id"`
	PriceCents int64     `json:"price_cents"`
	StartsOn   string    `json:"starts_on"`
}

// toResponse: instantes em UTC e datas como YYYY-MM-DD (AGENTS.md §8). Os
// campos do tipo que não vale para o item saem null.
func toResponse(p Plan) planResponse {
	res := planResponse{
		ID: p.ID, Number: p.Number, PatientID: p.PatientID, PatientName: p.PatientName,
		DentistID: p.DentistID, DentistName: p.DentistName, Title: p.Title, Kind: p.Kind, Notes: p.Notes,
		Status: p.Status, CloseReason: p.CloseReason, CreatedAt: p.CreatedAt.UTC(), UpdatedAt: p.UpdatedAt.UTC(),
		MaintenanceIntervalDays: p.MaintenanceIntervalDays, NextMaintenance: toMaintenanceResponse(p.NextMaintenance),
	}
	for _, it := range p.Items {
		r := itemResponse{
			ID: it.ID, ProcedureID: it.ProcedureID, DentistID: it.DentistID, ItemType: it.Type,
			Description: it.Description, Tooth: it.Tooth, Position: it.Position, Done: it.Done,
			SessionsDone: it.SessionsDone, LastSessionAt: utc(it.LastSessionAt),
		}
		if it.Type == ItemMaintenance {
			cur, days := int64(it.CurrentPriceCents), it.IntervalDays
			r.IntervalDays, r.CurrentPriceCents = &days, &cur
			for _, pr := range it.Prices {
				r.Prices = append(r.Prices, priceResponse{ID: pr.ID, PriceCents: int64(pr.PriceCents), StartsOn: pr.StartsOn.Format(dateLayout)})
			}
		} else {
			sessions, unit, disc, total := it.Sessions, int64(it.UnitPriceCents), int64(it.DiscountCents), int64(it.TotalCents)
			r.Sessions, r.UnitPriceCents, r.DiscountCents, r.TotalCents = &sessions, &unit, &disc, &total
		}
		res.Items = append(res.Items, r)
	}
	return res
}

func toResponses(ps []Plan) []planResponse {
	out := make([]planResponse, len(ps))
	for i, p := range ps {
		out[i] = toResponse(p)
	}
	return out
}

// parseFilter lê patient_id e status da query; valor inválido é erro de
// validação (422). A paginação é lida à parte.
func parseFilter(v url.Values) (ListFilter, error) {
	var f ListFilter
	fields := map[string]string{}
	if s := v.Get("patient_id"); s != "" {
		id, err := uuid.Parse(s)
		if err != nil {
			fields["patient_id"] = "Identificador inválido"
		} else {
			f.PatientID = &id
		}
	}
	if s := Status(v.Get("status")); s != "" {
		if !s.valid() {
			fields["status"] = "Estado inválido"
		} else {
			f.Status = &s
		}
	}
	if len(fields) > 0 {
		return ListFilter{}, httpx.ValidationError(fields)
	}
	return f, nil
}

func utc(t *time.Time) *time.Time {
	if t == nil {
		return nil
	}
	u := t.UTC()
	return &u
}
