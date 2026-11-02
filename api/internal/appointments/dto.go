package appointments

import (
	"bytes"
	"encoding/base64"
	"net/url"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/jardelkuhnen/odontoluna/api/internal/inventory"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/httpx"
)

// scheduleRequest é o corpo de PUT /{id} (mover ou redimensionar).
// Instantes em RFC 3339.
type scheduleRequest struct {
	DentistID string  `json:"dentist_id" validate:"required,uuid"`
	RoomID    string  `json:"room_id" validate:"required,uuid"`
	StartsAt  string  `json:"starts_at" validate:"required,datetime=2006-01-02T15:04:05Z07:00"`
	EndsAt    string  `json:"ends_at" validate:"required,datetime=2006-01-02T15:04:05Z07:00"`
	Reason    *string `json:"reason" validate:"omitempty,max=500"`
}

// createRequest é o corpo de POST: o paciente e os campos de scheduleRequest.
type createRequest struct {
	PatientID string  `json:"patient_id" validate:"required,uuid"`
	DentistID string  `json:"dentist_id" validate:"required,uuid"`
	RoomID    string  `json:"room_id" validate:"required,uuid"`
	StartsAt  string  `json:"starts_at" validate:"required,datetime=2006-01-02T15:04:05Z07:00"`
	EndsAt    string  `json:"ends_at" validate:"required,datetime=2006-01-02T15:04:05Z07:00"`
	Reason    *string `json:"reason" validate:"omitempty,max=500"`
}

// statusRequest é o corpo de POST /{id}/status. reason é o motivo do
// cancelamento: com outro status, reason preenchido é 422.
//
// materials é a correção dos materiais usados e só vale em completed: ausente
// usa a ficha técnica; presente (mesmo vazio) a substitui.
type statusRequest struct {
	Status    string               `json:"status" validate:"required,oneof=scheduled confirmed checked_in in_treatment completed cancelled no_show"`
	Reason    *string              `json:"reason" validate:"omitempty,max=500"`
	Materials []materialUseRequest `json:"materials" validate:"max=100,dive"`
	// NextMaintenance agenda a próxima manutenção do plano junto com a
	// conclusão; só vale em completed.
	NextMaintenance *nextMaintenanceRequest `json:"next_maintenance"`
	// Signature é o termo assinado pelo paciente; só vale em completed.
	// Ausente conclui sem assinatura.
	Signature *signatureRequest `json:"signature"`
}

// signatureRequest: as orientações ao paciente e a assinatura, um PNG em
// base64 (sem prefixo data:).
type signatureRequest struct {
	Guidance string `json:"guidance" validate:"max=2000"`
	Image    string `json:"image" validate:"required"`
	// Consent é o "li e concordo" marcado na tela; sem ele não há assinatura.
	Consent bool `json:"consent"`
}

// toSignature devolve nil quando o corpo não trouxe assinatura. A imagem
// precisa ser base64 de um PNG de até maxSignatureImage bytes.
func (r statusRequest) toSignature() (*Signature, error) {
	if r.Signature == nil {
		return nil, nil
	}
	if !r.Signature.Consent {
		return nil, httpx.ValidationError(map[string]string{"signature.consent": "Confirme que leu e concorda com o termo"})
	}
	img, err := base64.StdEncoding.DecodeString(r.Signature.Image)
	if err != nil || len(img) == 0 || len(img) > maxSignatureImage || !bytes.HasPrefix(img, pngMagic) {
		return nil, httpx.ValidationError(map[string]string{"signature.image": "Assinatura inválida"})
	}
	return &Signature{Guidance: strings.TrimSpace(r.Signature.Guidance), Image: img}, nil
}

var pngMagic = []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1A, '\n'}

type nextMaintenanceRequest struct {
	PlanID   string `json:"plan_id" validate:"required,uuid"`
	StartsAt string `json:"starts_at" validate:"required,datetime=2006-01-02T15:04:05Z07:00"`
	EndsAt   string `json:"ends_at" validate:"required,datetime=2006-01-02T15:04:05Z07:00"`
}

// toFollowup devolve nil quando o corpo não pediu a próxima manutenção.
func (r statusRequest) toFollowup() *Followup {
	if r.NextMaintenance == nil {
		return nil
	}
	starts, _ := time.Parse(time.RFC3339, r.NextMaintenance.StartsAt)
	ends, _ := time.Parse(time.RFC3339, r.NextMaintenance.EndsAt)
	return &Followup{PlanID: uuid.MustParse(r.NextMaintenance.PlanID), StartsAt: starts, EndsAt: ends}
}

type materialUseRequest struct {
	MaterialID string  `json:"material_id" validate:"required,uuid"`
	Quantity   float64 `json:"quantity" validate:"gt=0"`
}

// toUsages devolve nil quando o corpo não trouxe materials, para o service
// distinguir "sem correção" de "correção vazia".
func (r statusRequest) toUsages() []inventory.Usage {
	if r.Materials == nil {
		return nil
	}
	out := make([]inventory.Usage, len(r.Materials))
	for i, m := range r.Materials {
		out[i] = inventory.Usage{MaterialID: uuid.MustParse(m.MaterialID), Quantity: m.Quantity}
	}
	return out
}

type appointmentResponse struct {
	ID                 uuid.UUID `json:"id"`
	PatientID          uuid.UUID `json:"patient_id"`
	PatientName        string    `json:"patient_name"`
	DentistID          uuid.UUID `json:"dentist_id"`
	DentistName        string    `json:"dentist_name"`
	RoomID             uuid.UUID `json:"room_id"`
	RoomName           string    `json:"room_name"`
	StartsAt           time.Time `json:"starts_at"`
	EndsAt             time.Time `json:"ends_at"`
	Status             Status    `json:"status"`
	StatusChangedAt    time.Time `json:"status_changed_at"`
	Reason             *string   `json:"reason"`
	CancellationReason *string   `json:"cancellation_reason"`
	// TreatmentPlanID liga a consulta de manutenção ao seu plano.
	TreatmentPlanID *uuid.UUID `json:"treatment_plan_id"`
	Maintenance     bool       `json:"maintenance"`
	// Signed diz se a consulta tem termo assinado vigente; SignatureDocumentID
	// é esse documento (abre o PDF por GET /documents/{id}/download).
	Signed              bool       `json:"signed"`
	SignatureDocumentID *uuid.UUID `json:"signature_document_id"`
	CreatedAt           time.Time  `json:"created_at"`
	UpdatedAt           time.Time  `json:"updated_at"`
}

// conflictResponse é o corpo do 409 de conflito de horário: o envelope de
// erro (AGENTS.md §8) com a consulta conflitante.
type conflictResponse struct {
	Error struct {
		Code     string              `json:"code"`
		Message  string              `json:"message"`
		Conflict appointmentResponse `json:"conflict"`
	} `json:"error"`
}

// toSchedule converte o corpo já validado pelo Bind.
func (r scheduleRequest) toSchedule() Schedule {
	starts, _ := time.Parse(time.RFC3339, r.StartsAt)
	ends, _ := time.Parse(time.RFC3339, r.EndsAt)
	return Schedule{
		DentistID: uuid.MustParse(r.DentistID), RoomID: uuid.MustParse(r.RoomID),
		StartsAt: starts, EndsAt: ends, Reason: r.Reason,
	}
}

func (r createRequest) toSchedule() Schedule {
	return scheduleRequest{
		DentistID: r.DentistID, RoomID: r.RoomID, StartsAt: r.StartsAt, EndsAt: r.EndsAt, Reason: r.Reason,
	}.toSchedule()
}

// parseListFilter lê ?from=&to= (obrigatórios, RFC 3339) e os filtros
// opcionais room_id, dentist_id e patient_id.
func parseListFilter(q url.Values) (ListFilter, error) {
	var f ListFilter
	fields := map[string]string{}
	parseTime := func(name string, dst *time.Time) {
		v := q.Get(name)
		if v == "" {
			fields[name] = "Campo obrigatório"
			return
		}
		t, err := time.Parse(time.RFC3339, v)
		if err != nil {
			fields[name] = "Data inválida"
			return
		}
		*dst = t
	}
	parseID := func(name string, dst **uuid.UUID) {
		v := q.Get(name)
		if v == "" {
			return
		}
		id, err := uuid.Parse(v)
		if err != nil {
			fields[name] = "Identificador inválido"
			return
		}
		*dst = &id
	}
	parseTime("from", &f.From)
	parseTime("to", &f.To)
	parseID("room_id", &f.RoomID)
	parseID("dentist_id", &f.DentistID)
	parseID("patient_id", &f.PatientID)
	if len(fields) > 0 {
		return ListFilter{}, httpx.ValidationError(fields)
	}
	return f, nil
}

// parseScope: vazio ou "upcoming" lista as próximas; "past", as anteriores.
func parseScope(s string) (upcoming bool, err error) {
	switch s {
	case "", "upcoming":
		return true, nil
	case "past":
		return false, nil
	}
	return false, httpx.ValidationError(map[string]string{"scope": "Deve ser upcoming ou past"})
}

// toResponse: instantes em UTC (AGENTS.md §8).
func toResponse(a Appointment) appointmentResponse {
	return appointmentResponse{
		ID: a.ID, PatientID: a.PatientID, PatientName: a.PatientName,
		DentistID: a.DentistID, DentistName: a.DentistName, RoomID: a.RoomID, RoomName: a.RoomName,
		StartsAt: a.StartsAt.UTC(), EndsAt: a.EndsAt.UTC(), Status: a.Status,
		StatusChangedAt: a.StatusChangedAt.UTC(), Reason: a.Reason,
		CancellationReason: a.CancellationReason,
		TreatmentPlanID:    a.TreatmentPlanID, Maintenance: a.Maintenance,
		Signed: a.SignatureDocumentID != nil, SignatureDocumentID: a.SignatureDocumentID,
		CreatedAt: a.CreatedAt.UTC(), UpdatedAt: a.UpdatedAt.UTC(),
	}
}

func toResponses(as []Appointment) []appointmentResponse {
	out := make([]appointmentResponse, len(as))
	for i, a := range as {
		out[i] = toResponse(a)
	}
	return out
}

func toConflictResponse(e *ConflictError) conflictResponse {
	var res conflictResponse
	res.Error.Code = "schedule_conflict"
	res.Error.Message = e.Message
	res.Error.Conflict = toResponse(e.Conflict)
	return res
}
