package selfschedule

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/jardelkuhnen/odontoluna/api/internal/appointments"
	"github.com/jardelkuhnen/odontoluna/api/internal/clinichours"
	"github.com/jardelkuhnen/odontoluna/api/internal/clinics"
	"github.com/jardelkuhnen/odontoluna/api/internal/patients"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/br"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/httpx"
	"github.com/jardelkuhnen/odontoluna/api/internal/rooms"
	"github.com/jardelkuhnen/odontoluna/api/internal/users"
)

// cancelReason é o motivo gravado no cancelamento feito pelo paciente.
const cancelReason = "Cancelado pelo paciente (atendimento automático)"

type Service struct {
	repo         *Repository
	clinics      *clinics.Service
	patients     *patients.Service
	appointments *appointments.Service
	rooms        *rooms.Service
	users        *users.Service
	hours        *clinichours.Service
	now          func() time.Time
}

func NewService(repo *Repository, clinics *clinics.Service, patients *patients.Service, appointments *appointments.Service, rooms *rooms.Service, users *users.Service, hours *clinichours.Service) *Service {
	return &Service{repo: repo, clinics: clinics, patients: patients, appointments: appointments, rooms: rooms, users: users, hours: hours, now: time.Now}
}

// DestinationClinic devolve a clínica do destino já cadastrado. Não
// identifica paciente e não cria nada. Destino desconhecido é
// ErrUnknownDestination. A sessão da conversa precisa da clínica antes
// de haver uma ficha escolhida.
func (s *Service) DestinationClinic(ctx context.Context, channel, destination string) (uuid.UUID, error) {
	return s.repo.ClinicByDestination(ctx, strings.TrimSpace(channel), strings.TrimSpace(destination))
}

// BindDestination vincula o destino validado de um canal à clínica. Ainda
// não há tela nem rota: é a emenda para a ativação do canal.
func (s *Service) BindDestination(ctx context.Context, clinicID uuid.UUID, channel, destination string) error {
	channel, destination = strings.TrimSpace(channel), strings.TrimSpace(destination)
	if channel == "" || destination == "" {
		return httpx.ValidationError(map[string]string{"destination": "Campo obrigatório"})
	}
	return s.repo.BindDestination(ctx, clinicID, channel, destination)
}

// Settings devolve as regras de autoatendimento da clínica.
func (s *Service) Settings(ctx context.Context, clinicID uuid.UUID) (Settings, error) {
	n, err := s.repo.ChangeNotice(ctx, clinicID)
	return Settings{ChangeNoticeMinutes: n}, err
}

// UpdateSettings valida e grava as regras. A validação é do servidor.
func (s *Service) UpdateSettings(ctx context.Context, clinicID uuid.UUID, in Settings) (Settings, error) {
	if err := validateNotice(in.ChangeNoticeMinutes); err != nil {
		return Settings{}, err
	}
	n, err := s.repo.SetChangeNotice(ctx, clinicID, in.ChangeNoticeMinutes)
	return Settings{ChangeNoticeMinutes: n}, err
}

// Resolve identifica clínica e paciente de uma mensagem. channel e
// destination são o destino já validado pelo transporte (ex.: assinatura do
// webhook conferida); senderPhone é o telefone de quem escreveu; nameHint é
// o nome e sobrenome que a pessoa informou, se a resposta anterior foi
// NeedName. A clínica vem só do destino e a busca do paciente é restrita a
// ela; nada é criado. Destino desconhecido é ErrUnknownDestination (o
// transporte deve ignorar a mensagem).
func (s *Service) Resolve(ctx context.Context, channel, destination, senderPhone, nameHint string) (Resolution, error) {
	clinicID, err := s.repo.ClinicByDestination(ctx, strings.TrimSpace(channel), strings.TrimSpace(destination))
	if err != nil {
		return Resolution{}, err
	}
	phone, ok := br.NormalizePhone(senderPhone)
	if !ok {
		return Resolution{Outcome: Handoff, Reason: ReasonInvalidPhone}, nil
	}
	cands, err := s.patients.FindActiveByPhone(ctx, clinicID, phone)
	if err != nil {
		return Resolution{}, err
	}
	p, outcome, reason := identify(cands, nameHint)
	res := Resolution{Outcome: outcome, Reason: reason}
	if outcome == Identified {
		res.Identity = Identity{clinicID: clinicID, patientID: p.ID}
	}
	return res, nil
}

// clinicEnv são os dados da clínica de que as regras precisam.
type clinicEnv struct {
	loc    *time.Location
	notice time.Duration
}

func (s *Service) env(ctx context.Context, clinicID uuid.UUID) (clinicEnv, error) {
	c, err := s.clinics.Get(ctx, clinicID)
	if err != nil {
		return clinicEnv{}, err
	}
	loc, err := time.LoadLocation(c.Timezone)
	if err != nil {
		return clinicEnv{}, err
	}
	n, err := s.repo.ChangeNotice(ctx, clinicID)
	if err != nil {
		return clinicEnv{}, err
	}
	return clinicEnv{loc: loc, notice: time.Duration(n) * time.Minute}, nil
}

// view monta a consulta como o paciente a vê.
func view(a appointments.Appointment, now time.Time, notice time.Duration) AppointmentView {
	return AppointmentView{
		ID: a.ID, StartsAt: a.StartsAt, EndsAt: a.EndsAt, DentistName: a.DentistName, Status: a.Status,
		CanChange: patientEditable(a) && canChangeAt(a.StartsAt, now, notice),
	}
}

// own devolve a consulta do paciente; de outro paciente ou clínica é
// ErrAppointmentNotFound, sem distinguir.
func (s *Service) own(ctx context.Context, id Identity, appointmentID uuid.UUID) (appointments.Appointment, error) {
	a, err := s.appointments.Get(ctx, id.clinicID, appointmentID)
	if err != nil {
		return appointments.Appointment{}, err
	}
	if a.PatientID != id.patientID {
		return appointments.Appointment{}, appointments.ErrAppointmentNotFound
	}
	return a, nil
}

// changeable confere que o paciente ainda pode cancelar/remarcar a consulta.
func changeable(a appointments.Appointment, now time.Time, notice time.Duration) error {
	if !patientEditable(a) {
		return ErrNotChangeable
	}
	if !canChangeAt(a.StartsAt, now, notice) {
		return ErrTooLate
	}
	return nil
}

// NextAppointment devolve a próxima consulta agendada ou confirmada do
// paciente; sem nenhuma, ErrNoUpcoming.
func (s *Service) NextAppointment(ctx context.Context, id Identity) (AppointmentView, error) {
	env, err := s.env(ctx, id.clinicID)
	if err != nil {
		return AppointmentView{}, err
	}
	now := s.now()
	as, _, err := s.appointments.ListByPatient(ctx, id.clinicID, id.patientID, true, httpx.Pagination{Page: 1, PageSize: upcomingScan})
	if err != nil {
		return AppointmentView{}, err
	}
	for _, a := range as {
		if a.StartsAt.After(now) && (a.Status == appointments.StatusScheduled || a.Status == appointments.StatusConfirmed) {
			return view(a, now, env.notice), nil
		}
	}
	return AppointmentView{}, ErrNoUpcoming
}

// Slots devolve os horários livres mais próximos.
func (s *Service) Slots(ctx context.Context, id Identity, req SlotRequest) ([]Slot, error) {
	env, err := s.env(ctx, id.clinicID)
	if err != nil {
		return nil, err
	}
	now := s.now()
	if req.Days == 0 {
		req.Days = 7
	}
	y, m, d := now.In(env.loc).Date()
	today := time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
	fy, fm, fd := req.FromDate.Date()
	from := time.Date(fy, fm, fd, 0, 0, 0, 0, time.UTC)
	switch {
	case req.Days < 1 || req.Days > MaxSlotDays:
		return nil, httpx.ValidationError(map[string]string{"days": "Deve ser entre 1 e 14"})
	case from.Before(today) || from.After(today.Add(maxBookingAhead)):
		return nil, httpx.ValidationError(map[string]string{"from_date": "Data fora do período de agendamento"})
	}

	duration := SlotDuration
	var fixedDentist, preferRoom, exclude uuid.UUID
	if req.ForAppointmentID != nil {
		a, err := s.own(ctx, id, *req.ForAppointmentID)
		if err != nil {
			return nil, err
		}
		if err := changeable(a, now, env.notice); err != nil {
			return nil, err
		}
		duration, fixedDentist, preferRoom, exclude = a.EndsAt.Sub(a.StartsAt), a.DentistID, a.RoomID, a.ID
	}

	hours, err := s.hours.List(ctx, id.clinicID)
	if err != nil {
		return nil, err
	}
	starts := candidateStarts(hours, env.loc, req.FromDate, req.Days, duration, now)
	if len(starts) == 0 {
		return nil, nil
	}
	dentists, roomIDs, err := s.resources(ctx, id.clinicID, fixedDentist, uuid.Nil, preferRoom)
	if err != nil {
		return nil, err
	}
	// Uma leitura da janela inteira; cada horário é conferido em memória.
	busy, err := s.busyBetween(ctx, id.clinicID, starts[0], starts[len(starts)-1].Add(duration), exclude)
	if err != nil {
		return nil, err
	}
	var out []Slot
	for _, st := range starts {
		end := st.Add(duration)
		if _, _, ok := pick(st, end, dentists, roomIDs, busy); ok {
			out = append(out, Slot{StartsAt: st.UTC(), EndsAt: end.UTC()})
			if len(out) == maxSlots {
				break
			}
		}
	}
	return out, nil
}

// resources devolve os dentistas ativos e as salas da clínica na ordem de
// preferência. fixedDentist/fixedRoom restringem a esse (se existir e estiver
// ativo; senão a lista fica vazia); preferRoom vai primeiro.
func (s *Service) resources(ctx context.Context, clinicID, fixedDentist, fixedRoom, preferRoom uuid.UUID) (dentists, roomIDs []uuid.UUID, err error) {
	ds, err := s.users.Professionals(ctx, clinicID)
	if err != nil {
		return nil, nil, err
	}
	for _, d := range ds {
		if fixedDentist == uuid.Nil || d.ID == fixedDentist {
			dentists = append(dentists, d.ID)
		}
	}
	rs, err := s.rooms.List(ctx, clinicID)
	if err != nil {
		return nil, nil, err
	}
	for _, r := range rs {
		switch {
		case fixedRoom != uuid.Nil && r.ID != fixedRoom:
		case r.ID == preferRoom:
			roomIDs = append([]uuid.UUID{r.ID}, roomIDs...)
		default:
			roomIDs = append(roomIDs, r.ID)
		}
	}
	return dentists, roomIDs, nil
}

func (s *Service) busyBetween(ctx context.Context, clinicID uuid.UUID, from, to time.Time, exclude uuid.UUID) ([]busyBlock, error) {
	as, err := s.appointments.List(ctx, clinicID, appointments.ListFilter{From: from, To: to})
	if err != nil {
		return nil, err
	}
	return busyFrom(as, exclude), nil
}

// placement é o dentista, a sala e o horário de uma consulta a gravar.
type placement struct {
	dentistID, roomID uuid.UUID
	start, end        time.Time
}

// place confere que [start, end) é um horário agendável e livre e escolhe
// dentista e sala. fixedDentist/fixedRoom (uuid.Nil = qualquer) restringem a
// escolha; preferRoom vai primeiro; exclude é a consulta que está sendo
// remarcada. Valem: no futuro, até o limite de antecedência, na grade das
// faixas de funcionamento, paciente sem outra consulta no horário, dentista
// e sala livres. Tudo é conferido de novo na gravação pelo banco.
func (s *Service) place(ctx context.Context, id Identity, env clinicEnv, start, end time.Time, fixedDentist, fixedRoom, preferRoom, exclude uuid.UUID, now time.Time) (placement, error) {
	if !start.After(now) || start.After(now.Add(maxBookingAhead)) {
		return placement{}, ErrSlotUnavailable
	}
	hours, err := s.hours.List(ctx, id.clinicID)
	if err != nil {
		return placement{}, err
	}
	onGrid := candidateStarts(hours, env.loc, start.In(env.loc), 1, end.Sub(start), now)
	if !containsTime(onGrid, start) {
		return placement{}, ErrSlotUnavailable
	}
	mine, err := s.appointments.List(ctx, id.clinicID, appointments.ListFilter{From: start, To: end, PatientID: &id.patientID})
	if err != nil {
		return placement{}, err
	}
	if len(busyFrom(mine, exclude)) > 0 {
		return placement{}, ErrPatientBusy
	}
	dentists, roomIDs, err := s.resources(ctx, id.clinicID, fixedDentist, fixedRoom, preferRoom)
	if err != nil {
		return placement{}, err
	}
	busy, err := s.busyBetween(ctx, id.clinicID, start, end, exclude)
	if err != nil {
		return placement{}, err
	}
	d, r, ok := pick(start, end, dentists, roomIDs, busy)
	if !ok {
		return placement{}, ErrSlotUnavailable
	}
	return placement{dentistID: d, roomID: r, start: start, end: end}, nil
}

func containsTime(ts []time.Time, t time.Time) bool {
	for _, x := range ts {
		if x.Equal(t) {
			return true
		}
	}
	return false
}

func (s *Service) dentistName(ctx context.Context, clinicID, dentistID uuid.UUID) (string, error) {
	u, err := s.users.Get(ctx, clinicID, dentistID)
	return u.Name, err
}

// ProposeSchedule prepara o agendamento de uma consulta nova em startsAt
// (um horário de Slots). Nada é gravado na agenda até o paciente confirmar.
func (s *Service) ProposeSchedule(ctx context.Context, id Identity, startsAt time.Time) (Proposal, error) {
	env, err := s.env(ctx, id.clinicID)
	if err != nil {
		return Proposal{}, err
	}
	now := s.now()
	p, err := s.place(ctx, id, env, startsAt, startsAt.Add(SlotDuration), uuid.Nil, uuid.Nil, uuid.Nil, uuid.Nil, now)
	if err != nil {
		return Proposal{}, err
	}
	name, err := s.dentistName(ctx, id.clinicID, p.dentistID)
	if err != nil {
		return Proposal{}, err
	}
	c, err := s.repo.CreateConfirmation(ctx, confirmation{
		ClinicID: id.clinicID, PatientID: id.patientID, Operation: OpSchedule,
		DentistID: &p.dentistID, RoomID: &p.roomID, StartsAt: &p.start, EndsAt: &p.end,
		ExpiresAt: now.Add(ConfirmationTTL),
	})
	if err != nil {
		return Proposal{}, err
	}
	return Proposal{
		ConfirmationID: c.ID, Operation: OpSchedule, ExpiresAt: c.ExpiresAt,
		StartsAt: p.start.UTC(), EndsAt: p.end.UTC(), DentistName: name,
		Summary: summary(OpSchedule, time.Time{}, p.start, name, env.loc),
	}, nil
}

// ProposeCancel prepara o cancelamento de uma consulta do paciente. Fora do
// prazo de antecedência ou em consulta que não é dele, falha sem criar nada.
func (s *Service) ProposeCancel(ctx context.Context, id Identity, appointmentID uuid.UUID) (Proposal, error) {
	env, err := s.env(ctx, id.clinicID)
	if err != nil {
		return Proposal{}, err
	}
	now := s.now()
	a, err := s.own(ctx, id, appointmentID)
	if err != nil {
		return Proposal{}, err
	}
	if err := changeable(a, now, env.notice); err != nil {
		return Proposal{}, err
	}
	c, err := s.repo.CreateConfirmation(ctx, confirmation{
		ClinicID: id.clinicID, PatientID: id.patientID, Operation: OpCancel,
		AppointmentID: &a.ID, ExpiresAt: now.Add(ConfirmationTTL),
	})
	if err != nil {
		return Proposal{}, err
	}
	v := view(a, now, env.notice)
	return Proposal{
		ConfirmationID: c.ID, Operation: OpCancel, ExpiresAt: c.ExpiresAt, Appointment: &v,
		DentistName: a.DentistName, Summary: summary(OpCancel, a.StartsAt, time.Time{}, a.DentistName, env.loc),
	}, nil
}

// ProposeReschedule prepara a remarcação de uma consulta do paciente para
// newStartsAt (um horário de Slots com ForAppointmentID): mesmo dentista e
// mesma duração.
func (s *Service) ProposeReschedule(ctx context.Context, id Identity, appointmentID uuid.UUID, newStartsAt time.Time) (Proposal, error) {
	env, err := s.env(ctx, id.clinicID)
	if err != nil {
		return Proposal{}, err
	}
	now := s.now()
	a, err := s.own(ctx, id, appointmentID)
	if err != nil {
		return Proposal{}, err
	}
	if err := changeable(a, now, env.notice); err != nil {
		return Proposal{}, err
	}
	if newStartsAt.Equal(a.StartsAt) {
		return Proposal{}, ErrSameSlot
	}
	p, err := s.place(ctx, id, env, newStartsAt, newStartsAt.Add(a.EndsAt.Sub(a.StartsAt)), a.DentistID, uuid.Nil, a.RoomID, a.ID, now)
	if err != nil {
		return Proposal{}, err
	}
	c, err := s.repo.CreateConfirmation(ctx, confirmation{
		ClinicID: id.clinicID, PatientID: id.patientID, Operation: OpReschedule, AppointmentID: &a.ID,
		DentistID: &p.dentistID, RoomID: &p.roomID, StartsAt: &p.start, EndsAt: &p.end,
		ExpiresAt: now.Add(ConfirmationTTL),
	})
	if err != nil {
		return Proposal{}, err
	}
	v := view(a, now, env.notice)
	return Proposal{
		ConfirmationID: c.ID, Operation: OpReschedule, ExpiresAt: c.ExpiresAt, Appointment: &v,
		StartsAt: p.start.UTC(), EndsAt: p.end.UTC(), DentistName: a.DentistName,
		Summary: summary(OpReschedule, a.StartsAt, p.start, a.DentistName, env.loc),
	}, nil
}

// Confirm executa a operação que o paciente confirmou. Deve ser chamado pelo
// servidor quando o PACIENTE responde afirmativamente à proposta, nunca como
// função da IA: é o que impede o modelo de alterar a agenda sozinho.
//
// A confirmação só vale para o paciente e a clínica que a pediram (outra é
// ErrConfirmationNotFound), uma única vez (ErrConfirmationUsed) e até
// expirar (ErrConfirmationExpired). Ela é consumida antes da execução, de
// forma atômica: de chamadas simultâneas só uma executa, e se a execução
// falhar o paciente recebe uma proposta nova. Antes de gravar, tudo é
// conferido de novo com o relógio de agora (status, prazo, horário livre).
func (s *Service) Confirm(ctx context.Context, id Identity, confirmationID uuid.UUID) (Result, error) {
	now := s.now()
	c, ok, err := s.repo.Claim(ctx, id.clinicID, id.patientID, confirmationID, now)
	if err != nil {
		return Result{}, err
	}
	if !ok {
		return Result{}, s.claimError(ctx, id, confirmationID, now)
	}
	env, err := s.env(ctx, id.clinicID)
	if err != nil {
		return Result{}, err
	}
	var res Result
	switch c.Operation {
	case OpSchedule:
		res, err = s.doSchedule(ctx, id, env, c, now)
	case OpCancel:
		res, err = s.doCancel(ctx, id, env, c, now)
	case OpReschedule:
		res, err = s.doReschedule(ctx, id, env, c, now)
	default:
		err = ErrConfirmationNotFound
	}
	if err != nil {
		return Result{}, writeError(err)
	}
	return res, nil
}

// claimError explica por que a confirmação não pôde ser consumida.
func (s *Service) claimError(ctx context.Context, id Identity, confirmationID uuid.UUID, now time.Time) error {
	c, err := s.repo.Confirmation(ctx, id.clinicID, id.patientID, confirmationID)
	switch {
	case err != nil:
		return err
	case c.UsedAt != nil:
		return ErrConfirmationUsed
	case confirmationExpired(c.ExpiresAt, now):
		return ErrConfirmationExpired
	}
	// Consumida entre o Claim e esta leitura por outra chamada: já foi usada.
	return ErrConfirmationUsed
}

func (s *Service) doSchedule(ctx context.Context, id Identity, env clinicEnv, c confirmation, now time.Time) (Result, error) {
	p, err := s.place(ctx, id, env, *c.StartsAt, *c.EndsAt, *c.DentistID, *c.RoomID, uuid.Nil, uuid.Nil, now)
	if err != nil {
		return Result{}, err
	}
	a, err := s.appointments.Create(ctx, id.clinicID, id.patientID, appointments.Schedule{
		DentistID: p.dentistID, RoomID: p.roomID, StartsAt: p.start, EndsAt: p.end,
	})
	if err != nil {
		return Result{}, err
	}
	return Result{Operation: OpSchedule, Appointment: view(a, now, env.notice)}, nil
}

func (s *Service) doCancel(ctx context.Context, id Identity, env clinicEnv, c confirmation, now time.Time) (Result, error) {
	a, err := s.own(ctx, id, *c.AppointmentID)
	if err != nil {
		return Result{}, err
	}
	if err := changeable(a, now, env.notice); err != nil {
		return Result{}, err
	}
	reason := cancelReason
	done, err := s.appointments.CancelIf(ctx, id.clinicID, a.ID, a.Status, &reason)
	if err != nil {
		return Result{}, err
	}
	return Result{Operation: OpCancel, Appointment: view(done, now, env.notice)}, nil
}

func (s *Service) doReschedule(ctx context.Context, id Identity, env clinicEnv, c confirmation, now time.Time) (Result, error) {
	a, err := s.own(ctx, id, *c.AppointmentID)
	if err != nil {
		return Result{}, err
	}
	if err := changeable(a, now, env.notice); err != nil {
		return Result{}, err
	}
	// O dentista é o da proposta; se a recepção o trocou, a proposta não vale.
	if a.DentistID != *c.DentistID {
		return Result{}, ErrChangedMeanwhile
	}
	p, err := s.place(ctx, id, env, *c.StartsAt, *c.EndsAt, *c.DentistID, *c.RoomID, uuid.Nil, a.ID, now)
	if err != nil {
		return Result{}, err
	}
	done, err := s.appointments.UpdateIf(ctx, id.clinicID, a.ID, a.Status, appointments.Schedule{
		DentistID: p.dentistID, RoomID: p.roomID, StartsAt: p.start, EndsAt: p.end, Reason: a.Reason,
	})
	if err != nil {
		return Result{}, err
	}
	return Result{Operation: OpReschedule, Appointment: view(done, now, env.notice)}, nil
}

// writeError traduz os erros da agenda para os do autoatendimento. Em
// especial, o conflito de horário traz a consulta de outro paciente, que
// nunca pode chegar até aqui.
func writeError(err error) error {
	var conflict *appointments.ConflictError
	switch {
	case errors.As(err, &conflict), errors.Is(err, appointments.ErrSlotTaken):
		return ErrSlotUnavailable
	case errors.Is(err, appointments.ErrChanged), errors.Is(err, appointments.ErrFinal), errors.Is(err, appointments.ErrInvalidTransition):
		return ErrChangedMeanwhile
	}
	return err
}
