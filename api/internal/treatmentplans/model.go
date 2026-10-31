// Package treatmentplans é o plano de tratamento: os itens do catálogo de um
// paciente (com dentista, dente e sessões previstas), o preço da manutenção
// com histórico de reajustes e o orçamento gerado a partir dele.
package treatmentplans

import (
	"slices"
	"time"

	"github.com/google/uuid"

	"github.com/jardelkuhnen/odontoluna/api/internal/appointments"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/br"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/httpx"
	"github.com/jardelkuhnen/odontoluna/api/internal/quotes"
)

type Status string

const (
	StatusDraft     Status = "draft"
	StatusPending   Status = "pending"
	StatusActive    Status = "active"
	StatusCompleted Status = "completed"
	StatusClosed    Status = "closed"
)

func (s Status) valid() bool {
	return slices.Contains([]Status{StatusDraft, StatusPending, StatusActive, StatusCompleted, StatusClosed}, s)
}

type Kind string

const (
	KindGeneral      Kind = "general"
	KindOrthodontics Kind = "orthodontics"
)

func (k Kind) valid() bool { return k == KindGeneral || k == KindOrthodontics }

// CloseReason é o motivo de um plano encerrado.
type CloseReason string

const (
	ReasonRefused   CloseReason = "refused"
	ReasonExpired   CloseReason = "expired"
	ReasonCancelled CloseReason = "cancelled"
	ReasonAbandoned CloseReason = "abandoned"
)

func (r CloseReason) valid() bool {
	return slices.Contains([]CloseReason{ReasonRefused, ReasonExpired, ReasonCancelled, ReasonAbandoned}, r)
}

type ItemType string

const (
	ItemFixed       ItemType = "fixed"
	ItemMaintenance ItemType = "maintenance"
)

func (t ItemType) valid() bool { return t == ItemFixed || t == ItemMaintenance }

// Limites do item fixo: sessões previstas e intervalo da manutenção.
const (
	maxSessions     = 60
	maxIntervalDays = 365
)

// Plan é o plano de tratamento. Items vem preenchido só em Get e nas
// gravações; a lista devolve os planos sem itens.
type Plan struct {
	ID          uuid.UUID
	ClinicID    uuid.UUID
	Number      int32
	PatientID   uuid.UUID
	PatientName string
	DentistID   uuid.UUID
	DentistName *string // nil se o dentista não é mais da clínica
	Title       string
	Kind        Kind
	Notes       *string
	// MaintenanceIntervalDays é o intervalo sugerido até a próxima manutenção.
	MaintenanceIntervalDays int32
	Status                  Status
	// NextMaintenance é a manutenção marcada (só em Get); nil = sem próxima.
	NextMaintenance *appointments.Appointment
	// CloseReason só existe em plano encerrado.
	CloseReason *CloseReason
	CreatedAt   time.Time
	UpdatedAt   time.Time
	Items       []Item
}

// Item é uma linha do plano. Os campos de item fixo (Sessions e valores) e o
// de manutenção (IntervalDays e preços) são exclusivos; o que não vale para o
// tipo fica zerado ou nil.
type Item struct {
	ID          uuid.UUID
	ProcedureID uuid.UUID
	DentistID   *uuid.UUID // nil = o dentista do plano
	Type        ItemType
	Description string
	Tooth       *string // FDI
	Position    int32
	Done        bool

	// Item fixo.
	Sessions       int32
	UnitPriceCents br.Cents
	DiscountCents  br.Cents
	TotalCents     br.Cents

	// Manutenção: IntervalDays entre visitas; CurrentPriceCents é o preço
	// vigente hoje e Prices o histórico, do início mais antigo ao mais novo.
	IntervalDays      int32
	CurrentPriceCents br.Cents
	Prices            []Price

	// Progresso: sessões feitas e a data da última (nil se nenhuma).
	SessionsDone  int32
	LastSessionAt *time.Time
}

// Session é uma sessão feita de um item do plano, registrada a partir de uma
// consulta.
type Session struct {
	ID            uuid.UUID
	ItemID        uuid.UUID
	AppointmentID uuid.UUID
	PerformedBy   uuid.UUID
	PerformedAt   time.Time
}

// Price é uma linha do histórico de preço da manutenção.
type Price struct {
	ID         uuid.UUID
	PriceCents br.Cents
	StartsOn   time.Time // data, sem hora
}

// Data são os campos editáveis do plano.
type Data struct {
	PatientID uuid.UUID
	DentistID uuid.UUID
	Title     string
	Kind      Kind
	Notes     *string
	// MaintenanceIntervalDays: dias até a próxima manutenção (1 a 365).
	MaintenanceIntervalDays int32
}

// ItemData é o item como o cliente o envia. Description vazia usa o nome do
// procedimento; o preço vem do catálogo.
type ItemData struct {
	ProcedureID   uuid.UUID
	DentistID     *uuid.UUID
	Type          ItemType
	Description   *string
	Tooth         *string
	Sessions      int32    // só item fixo
	DiscountCents br.Cents // só item fixo
	IntervalDays  int32    // só manutenção
}

// ListFilter: PatientID e Status nil não filtram.
type ListFilter struct {
	PatientID *uuid.UUID
	Status    *Status
	Page      httpx.Pagination
}

var (
	ErrPlanNotFound         = httpx.NotFound("Plano de tratamento não encontrado")
	ErrItemNotFound         = httpx.NotFound("Item do plano não encontrado")
	ErrNotEditable          = httpx.Conflict("Só é possível editar o plano em rascunho")
	ErrInvalidTransition    = httpx.Conflict("Esta ação não é permitida no estado atual do plano")
	ErrMaintenanceNotActive = httpx.Conflict("Só plano ativo tem próxima manutenção a agendar")
	ErrMaintenanceExists    = httpx.Conflict("O plano já tem uma manutenção marcada")
	ErrNotActive            = httpx.Conflict("Só é possível registrar ou desfazer sessão em plano ativo")
	ErrItemDone             = httpx.Conflict("Todas as sessões previstas deste item já foram feitas")
	ErrSessionExists        = httpx.Conflict("Este item já foi registrado nesta consulta")
	ErrSessionNotFound      = httpx.NotFound("Sessão não encontrada")
	ErrPriceNotFound        = httpx.NotFound("Reajuste não encontrado")
	ErrPriceExists          = httpx.Conflict("Já existe um preço com esta data de início")
	ErrPriceStarted         = httpx.Conflict("Só é possível apagar reajuste com data futura")
	ErrPlanFinished         = httpx.Conflict("Plano concluído ou encerrado não aceita reajuste")
	ErrNotMaintenance       = httpx.Unprocessable("not_maintenance", "Só o item de manutenção tem preço com reajuste")
	ErrEmptyPlan            = httpx.Unprocessable("empty_plan", "Adicione ao menos um item antes de confirmar o plano")
)

// Action é uma mudança de estado pedida pelo usuário.
type Action string

const (
	ActionConfirm  Action = "confirm"
	ActionComplete Action = "complete"
	ActionClose    Action = "close"
	ActionReopen   Action = "reopen"
)

// next devolve o estado e o motivo de encerramento depois de a ação do
// usuário valer no estado atual. Confirmar não muda o estado do plano (só
// gera o orçamento): quem o leva a pendente e a ativo é o orçamento
// (quoteDecided). Encerrar pede um motivo válido; reabrir devolve o plano
// a ativo se ele já tem orçamento aceito e a rascunho se não.
func next(cur Status, a Action, reason CloseReason, hasAccepted bool) (Status, *CloseReason, error) {
	switch {
	case a == ActionConfirm && cur == StatusDraft:
		return StatusDraft, nil, nil
	case a == ActionComplete && cur == StatusActive:
		return StatusCompleted, nil, nil
	case a == ActionClose && slices.Contains([]Status{StatusDraft, StatusPending, StatusActive}, cur):
		if !reason.valid() {
			return "", nil, httpx.ValidationError(map[string]string{"reason": "Motivo inválido"})
		}
		return StatusClosed, &reason, nil
	case a == ActionReopen && cur == StatusClosed:
		if hasAccepted {
			return StatusActive, nil, nil
		}
		return StatusDraft, nil, nil
	}
	return "", nil, ErrInvalidTransition
}

// quoteDecided devolve o estado do plano depois de o orçamento dele mudar
// de estado. Só o primeiro orçamento (o do plano em rascunho, pendente ou
// encerrado por recusa) move o plano; orçamento complementar de plano ativo
// não o altera.
func quoteDecided(cur Status, reason *CloseReason, a quotes.Action) (Status, *CloseReason) {
	refused := cur == StatusClosed && reason != nil && *reason == ReasonRefused
	switch {
	case a == quotes.ActionPresent && cur == StatusDraft:
		return StatusPending, nil
	case a == quotes.ActionAccept && cur == StatusPending:
		return StatusActive, nil
	case a == quotes.ActionReject && cur == StatusPending:
		r := ReasonRefused
		return StatusClosed, &r
	case a == quotes.ActionReopen && (cur == StatusPending || refused):
		return StatusDraft, nil
	}
	return cur, reason
}

// lineTotal é sessões × preço unitário menos o desconto, que não passa do
// valor bruto.
func lineTotal(sessions int32, unitPrice, discount br.Cents) (br.Cents, bool) {
	gross := br.Cents(sessions) * unitPrice
	if discount > gross {
		return 0, false
	}
	return gross - discount, true
}

// priceOn devolve o preço de um dia: o da linha de starts_on mais recente
// até aquele dia (inclusive). ok é false se nenhuma linha já começou.
func priceOn(prices []Price, day time.Time) (br.Cents, bool) {
	var best *Price
	for i := range prices {
		p := &prices[i]
		if p.StartsOn.After(day) {
			continue
		}
		if best == nil || p.StartsOn.After(best.StartsOn) {
			best = p
		}
	}
	if best == nil {
		return 0, false
	}
	return best.PriceCents, true
}
