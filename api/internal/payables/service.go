package payables

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/jardelkuhnen/odontoluna/api/internal/db"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/br"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/database"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/httpx"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/storage"
)

type Service struct {
	pool  *pgxpool.Pool
	repo  *Repository
	store storage.Store
	now   func() time.Time
}

func NewService(pool *pgxpool.Pool, repo *Repository, store storage.Store) *Service {
	return &Service{pool: pool, repo: repo, store: store, now: time.Now}
}

// GroupTotal é a quantidade e a soma de um grupo da lista.
type GroupTotal struct {
	Count      int64
	TotalCents br.Cents
}

// Groups são os grupos da lista do conjunto filtrado inteiro.
type Groups struct {
	Overdue, DueToday, Upcoming, Paid GroupTotal
}

func (g Groups) count() int64 {
	return g.Overdue.Count + g.DueToday.Count + g.Upcoming.Count + g.Paid.Count
}

// Indicators são os indicadores do painel; não mudam com os filtros.
type Indicators struct {
	// OverdueCount é o selo da aba: quantidade de contas vencidas.
	OverdueCount      int64
	OverdueCents      br.Cents // em aberto com vencimento antes de hoje
	DueTodayCents     br.Cents
	NextWeekCents     br.Cents // de amanhã até hoje + 7
	PaidMonthCents    br.Cents // pagas com vencimento no mês
	PlannedMonthCents br.Cents // todas com vencimento no mês
}

// CategoryTotal é a despesa do mês de uma categoria.
type CategoryTotal struct {
	Category   string
	TotalCents br.Cents
}

// Summary é o resumo do painel: os indicadores, os grupos do filtro atual e
// as despesas do mês por categoria (a soma delas é PlannedMonthCents).
type Summary struct {
	Indicators
	Groups     Groups
	ByCategory []CategoryTotal
}

func (s *Service) scope(f Filter) (scope, time.Time) {
	today := Today(s.now())
	start, end := monthBounds(today)
	return scope{Filter: f, Today: today, MonthStart: start, MonthEnd: end}, today
}

// view preenche a situação da conta em relação a today.
func view(p Payable, today time.Time) Payable {
	p.Status, p.Days = situation(p.DueDate, !p.Open(), today)
	return p
}

func (s *Service) Create(ctx context.Context, clinicID, userID uuid.UUID, f Fields) (Payable, error) {
	f, err := f.normalize()
	if err != nil {
		return Payable{}, err
	}
	p, err := s.repo.Create(ctx, clinicID, userID, f)
	if err != nil {
		return Payable{}, err
	}
	return view(p, Today(s.now())), nil
}

func (s *Service) Get(ctx context.Context, clinicID, id uuid.UUID) (Payable, error) {
	p, err := s.repo.Get(ctx, clinicID, id)
	if err != nil {
		return Payable{}, err
	}
	return view(p, Today(s.now())), nil
}

// Patch são os campos a alterar; nil mantém o valor atual e, nos textos
// opcionais (fornecedor, forma, observações), "" apaga.
type Patch struct {
	Description *string
	Supplier    *string
	Category    *string
	AmountCents *br.Cents
	DueDate     *time.Time
	Method      *string
	Recurrence  *string
	Notes       *string
}

func (p Patch) apply(f Fields) Fields {
	set := func(dst *string, v *string) {
		if v != nil {
			*dst = *v
		}
	}
	set(&f.Description, p.Description)
	set(&f.Supplier, p.Supplier)
	set(&f.Category, p.Category)
	set(&f.Method, p.Method)
	set(&f.Recurrence, p.Recurrence)
	set(&f.Notes, p.Notes)
	if p.AmountCents != nil {
		f.AmountCents = *p.AmountCents
	}
	if p.DueDate != nil {
		f.DueDate = *p.DueDate
	}
	return f
}

// Update altera uma conta em aberto; conta paga é ErrNotOpen.
func (s *Service) Update(ctx context.Context, clinicID, id uuid.UUID, patch Patch) (Payable, error) {
	cur, err := s.repo.Get(ctx, clinicID, id)
	if err != nil {
		return Payable{}, err
	}
	if !cur.Open() {
		return Payable{}, ErrNotOpen
	}
	f, err := patch.apply(Fields{
		Description: cur.Description, Supplier: cur.Supplier, Category: cur.Category,
		AmountCents: cur.AmountCents, DueDate: cur.DueDate, Method: cur.Method,
		Recurrence: cur.Recurrence, Notes: cur.Notes,
	}).normalize()
	if err != nil {
		return Payable{}, err
	}
	p, err := s.repo.Update(ctx, clinicID, id, f)
	if err != nil {
		return Payable{}, err
	}
	return view(p, Today(s.now())), nil
}

// Archive arquiva uma conta em aberto; conta paga é ErrNotOpen.
func (s *Service) Archive(ctx context.Context, clinicID, id uuid.UUID) error {
	if _, err := s.repo.Get(ctx, clinicID, id); err != nil {
		return err
	}
	return s.repo.Archive(ctx, clinicID, id)
}

// Pay marca a conta como paga hoje. Com repetição, cria a próxima conta na
// mesma transação, com vencimento no período seguinte ao desta.
func (s *Service) Pay(ctx context.Context, clinicID, userID, id uuid.UUID) (Payable, error) {
	today := Today(s.now())
	var paid Payable
	err := database.WithTx(ctx, s.pool, func(q *db.Queries) error {
		repo := NewRepository(q)
		if _, err := repo.Get(ctx, clinicID, id); err != nil {
			return err
		}
		p, err := repo.Pay(ctx, clinicID, id, userID, today)
		if err != nil {
			return err
		}
		paid = p
		if due, ok := nextDueDate(p.DueDate, p.Recurrence); ok {
			return repo.CreateNext(ctx, p, due, userID)
		}
		return nil
	})
	if err != nil {
		return Payable{}, err
	}
	return view(paid, today), nil
}

// Unpay desfaz a baixa. A conta seguinte que a baixa criou continua: pagar
// de novo não cria outra.
func (s *Service) Unpay(ctx context.Context, clinicID, id uuid.UUID) (Payable, error) {
	if _, err := s.repo.Get(ctx, clinicID, id); err != nil {
		return Payable{}, err
	}
	p, err := s.repo.Unpay(ctx, clinicID, id)
	if err != nil {
		return Payable{}, err
	}
	return view(p, Today(s.now())), nil
}

// List devolve a página do conjunto filtrado e o total dele.
func (s *Service) List(ctx context.Context, clinicID uuid.UUID, f Filter, page httpx.Pagination) ([]Payable, int64, error) {
	sc, today := s.scope(f)
	groups, err := s.repo.Groups(ctx, clinicID, sc)
	if err != nil {
		return nil, 0, err
	}
	limit := page.Limit()
	rows, err := s.repo.List(ctx, clinicID, sc, &limit, page.Offset())
	if err != nil {
		return nil, 0, err
	}
	return views(rows, today), groups.count(), nil
}

// Export devolve todas as contas do conjunto filtrado, sem paginação.
func (s *Service) Export(ctx context.Context, clinicID uuid.UUID, f Filter) ([]Payable, error) {
	sc, today := s.scope(f)
	rows, err := s.repo.List(ctx, clinicID, sc, nil, 0)
	if err != nil {
		return nil, err
	}
	return views(rows, today), nil
}

func views(rows []Payable, today time.Time) []Payable {
	for i, p := range rows {
		rows[i] = view(p, today)
	}
	return rows
}

// Summary devolve os indicadores (sem filtro), os grupos do filtro e as
// despesas do mês por categoria.
func (s *Service) Summary(ctx context.Context, clinicID uuid.UUID, f Filter) (Summary, error) {
	sc, _ := s.scope(f)
	ind, err := s.repo.Indicators(ctx, clinicID, sc)
	if err != nil {
		return Summary{}, err
	}
	groups, err := s.repo.Groups(ctx, clinicID, sc)
	if err != nil {
		return Summary{}, err
	}
	byCategory, err := s.repo.MonthByCategory(ctx, clinicID, sc)
	if err != nil {
		return Summary{}, err
	}
	return Summary{Indicators: ind, Groups: groups, ByCategory: byCategory}, nil
}

// RequestAttachment registra o anexo como pendente e devolve a URL para o
// cliente enviar o arquivo com PUT. Um anexo novo substitui o anterior.
func (s *Service) RequestAttachment(ctx context.Context, clinicID, id uuid.UUID, name, contentType string, size int64) (string, time.Time, error) {
	name, err := cleanName(name)
	if err != nil {
		return "", time.Time{}, err
	}
	if err := validateUpload(contentType, size); err != nil {
		return "", time.Time{}, err
	}
	if _, err := s.repo.SetAttachment(ctx, clinicID, id, Attachment{Name: name, ContentType: contentType, SizeBytes: size}); err != nil {
		return "", time.Time{}, err
	}
	url, err := s.store.PresignPut(ctx, objectKey(clinicID, id), contentType, size, URLTTL)
	if err != nil {
		return "", time.Time{}, err
	}
	return url, s.now().Add(URLTTL), nil
}

// ConfirmAttachment confere no storage o tamanho e os magic bytes e só então
// marca o anexo como disponível. Arquivo inválido é apagado do storage e do
// registro (422). Confirmar de novo não é erro.
func (s *Service) ConfirmAttachment(ctx context.Context, clinicID, id uuid.UUID) (Payable, error) {
	p, err := s.repo.Get(ctx, clinicID, id)
	if err != nil {
		return Payable{}, err
	}
	if p.Attachment == nil {
		return Payable{}, ErrAttachmentNotFound
	}
	if p.Attachment.Confirmed {
		return view(p, Today(s.now())), nil
	}
	key := objectKey(clinicID, id)
	obj, err := s.store.Stat(ctx, key, sniffLen)
	if errors.Is(err, storage.ErrObjectNotFound) {
		return Payable{}, errNotUploaded
	}
	if err != nil {
		return Payable{}, err
	}
	if err := validateObject(*p.Attachment, obj); err != nil {
		if err := s.store.Delete(ctx, key); err != nil {
			return Payable{}, err
		}
		if err := s.repo.ClearAttachment(ctx, clinicID, id); err != nil {
			return Payable{}, err
		}
		return Payable{}, errInvalidFile
	}
	p, err = s.repo.ConfirmAttachment(ctx, clinicID, id)
	if err != nil {
		return Payable{}, err
	}
	return view(p, Today(s.now())), nil
}

// AttachmentURL emite a URL de leitura do anexo (inline para exibir no
// navegador, senão para baixar).
func (s *Service) AttachmentURL(ctx context.Context, clinicID, id uuid.UUID, inline bool) (Attachment, string, time.Time, error) {
	p, err := s.repo.Get(ctx, clinicID, id)
	if err != nil {
		return Attachment{}, "", time.Time{}, err
	}
	if p.Attachment == nil || !p.Attachment.Confirmed {
		return Attachment{}, "", time.Time{}, ErrAttachmentNotFound
	}
	url, err := s.store.PresignGet(ctx, objectKey(clinicID, id), p.Attachment.Name, inline, URLTTL)
	if err != nil {
		return Attachment{}, "", time.Time{}, err
	}
	return *p.Attachment, url, s.now().Add(URLTTL), nil
}
