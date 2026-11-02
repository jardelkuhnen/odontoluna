package seed

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/jardelkuhnen/odontoluna/api/internal/appointments"
	"github.com/jardelkuhnen/odontoluna/api/internal/clinichours"
	"github.com/jardelkuhnen/odontoluna/api/internal/db"
	"github.com/jardelkuhnen/odontoluna/api/internal/inventory"
	"github.com/jardelkuhnen/odontoluna/api/internal/patients"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/br"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/httpx"
	"github.com/jardelkuhnen/odontoluna/api/internal/procedures"
	"github.com/jardelkuhnen/odontoluna/api/internal/rooms"
	"github.com/jardelkuhnen/odontoluna/api/internal/users"
	"github.com/jardelkuhnen/odontoluna/api/internal/visitnotes"
)

// Horário de atendimento (pt-BR, como no demo_data.py do DentalPin): manhã
// 08–12 e tarde 13–18 de segunda a sexta; sábado só de manhã.
func demoHours() []clinichours.Range {
	var rs []clinichours.Range
	for wd := time.Monday; wd <= time.Friday; wd++ {
		rs = append(rs,
			clinichours.Range{Weekday: wd, OpensAt: 8 * time.Hour, ClosesAt: 12 * time.Hour},
			clinichours.Range{Weekday: wd, OpensAt: 13 * time.Hour, ClosesAt: 18 * time.Hour})
	}
	return append(rs, clinichours.Range{Weekday: time.Saturday, OpensAt: 8 * time.Hour, ClosesAt: 12 * time.Hour})
}

var demoRooms = []rooms.Data{
	{Name: "Consultório 1", Color: "#0d9488"},
	{Name: "Consultório 2", Color: "#d97706"},
}

// demoAppointment é uma consulta da semana corrente. O estado não está na
// tabela: sai do horário em relação a "agora" (status), para a agenda ficar
// coerente em qualquer dia em que o seed rode.
type demoAppointment struct {
	weekday   time.Weekday
	start     string // HH:MM, horário local da clínica
	minutes   int
	patient   int // índice em demoPatients
	reason    string
	confirmed bool   // consulta futura já confirmada
	noShow    bool   // se já passou, o paciente faltou
	cancelled string // motivo; não vazio = cancelada
	note      string // nota da visita, gravada se concluída
}

var demoAppointments = []demoAppointment{
	{weekday: time.Monday, start: "08:00", minutes: 30, patient: 0, reason: "Consulta de rotina", note: "Sem queixas. Orientada sobre uso de fio dental."},
	{weekday: time.Monday, start: "09:00", minutes: 60, patient: 1, reason: "Limpeza e profilaxia", note: "Profilaxia e remoção de tártaro. Retorno em 6 meses."},
	{weekday: time.Monday, start: "10:30", minutes: 45, patient: 2, reason: "Avaliação ortodôntica", note: "Indicado aparelho fixo; orçamento a elaborar."},
	{weekday: time.Monday, start: "14:00", minutes: 60, patient: 3, reason: "Restauração do dente 36", note: "Restauração em resina composta, sem intercorrências."},
	{weekday: time.Tuesday, start: "08:30", minutes: 60, patient: 4, reason: "Tratamento de canal", note: "Primeira sessão: abertura coronária e medicação intracanal."},
	{weekday: time.Tuesday, start: "10:00", minutes: 30, patient: 5, reason: "Retorno pós-operatório", noShow: true},
	{weekday: time.Tuesday, start: "14:30", minutes: 45, patient: 6, reason: "Avaliação para clareamento", note: "Aprovada para clareamento de consultório."},
	{weekday: time.Tuesday, start: "16:00", minutes: 60, patient: 7, reason: "Ajuste da placa miorrelaxante", confirmed: true},
	{weekday: time.Wednesday, start: "08:00", minutes: 30, patient: 8, reason: "Consulta de rotina", cancelled: "Paciente avisou que não poderá comparecer."},
	{weekday: time.Wednesday, start: "09:00", minutes: 60, patient: 9, reason: "Tratamento periodontal", note: "Raspagem supragengival. Reavaliar em 15 dias."},
	{weekday: time.Wednesday, start: "11:00", minutes: 30, patient: 10, reason: "Dor de dente", note: "Cárie profunda no 26; agendar restauração."},
	{weekday: time.Wednesday, start: "15:00", minutes: 60, patient: 11, reason: "Extração do siso", confirmed: true},
	{weekday: time.Thursday, start: "08:30", minutes: 45, patient: 12, reason: "Consulta de rotina", confirmed: true},
	{weekday: time.Thursday, start: "10:00", minutes: 60, patient: 13, reason: "Instalação de faceta"},
	{weekday: time.Thursday, start: "14:00", minutes: 30, patient: 14, reason: "Aplicação de flúor", confirmed: true},
	{weekday: time.Thursday, start: "16:30", minutes: 60, patient: 0, reason: "Restauração do dente 14"},
	{weekday: time.Friday, start: "08:00", minutes: 60, patient: 1, reason: "Tratamento de canal (retorno)", confirmed: true},
	{weekday: time.Friday, start: "09:30", minutes: 45, patient: 2, reason: "Manutenção ortodôntica"},
	{weekday: time.Friday, start: "14:00", minutes: 60, patient: 3, reason: "Restauração do dente 37", cancelled: "Clínica remarcou por indisponibilidade do dentista."},
	{weekday: time.Friday, start: "17:00", minutes: 30, patient: 4, reason: "Retorno pós-canal"},
	{weekday: time.Saturday, start: "08:00", minutes: 30, patient: 5, reason: "Consulta de rotina", confirmed: true},
	{weekday: time.Saturday, start: "09:00", minutes: 60, patient: 6, reason: "Clareamento", confirmed: true},
	{weekday: time.Saturday, start: "10:30", minutes: 30, patient: 7, reason: "Revisão da placa"},
}

// checkInWindow: quem chega até este tempo antes do horário já está na
// recepção (checked_in).
const checkInWindow = 30 * time.Minute

// mondayOf devolve a segunda-feira da semana de atendimento local de now,
// à meia-noite local. A clínica fecha no domingo; nele vale a semana que
// começa no dia seguinte.
func mondayOf(now time.Time) time.Time {
	day, _ := br.Day(now, br.SaoPaulo)
	day = day.In(br.SaoPaulo)
	back := (int(day.Weekday()) + 6) % 7
	if day.Weekday() == time.Sunday {
		back = -1
	}
	return time.Date(day.Year(), day.Month(), day.Day()-back, 0, 0, 0, 0, br.SaoPaulo)
}

// schedule dá o início e o fim da consulta na semana que começa em monday.
func (a demoAppointment) schedule(monday time.Time) (start, end time.Time, err error) {
	hm, err := time.Parse("15:04", a.start)
	if err != nil {
		return start, end, fmt.Errorf("start of %q: %w", a.reason, err)
	}
	offset := (int(a.weekday) + 6) % 7
	start = time.Date(monday.Year(), monday.Month(), monday.Day()+offset, hm.Hour(), hm.Minute(), 0, 0, br.SaoPaulo)
	return start, start.Add(time.Duration(a.minutes) * time.Minute), nil
}

// status é o estado em que a consulta fica no seed, dado o horário e "agora".
func (a demoAppointment) status(start, end, now time.Time) appointments.Status {
	switch {
	case a.cancelled != "":
		return appointments.StatusCancelled
	case !end.After(now):
		if a.noShow {
			return appointments.StatusNoShow
		}
		return appointments.StatusCompleted
	case !start.After(now):
		return appointments.StatusInTreatment
	case start.Sub(now) <= checkInWindow:
		return appointments.StatusCheckedIn
	case a.confirmed:
		return appointments.StatusConfirmed
	}
	return appointments.StatusScheduled
}

// statusPath são as mudanças, em ordem, que levam uma consulta recém-criada
// (scheduled) ao estado final pelas transições permitidas.
func statusPath(to appointments.Status) []appointments.Status {
	switch to {
	case appointments.StatusScheduled:
		return nil
	case appointments.StatusCheckedIn:
		return []appointments.Status{to}
	case appointments.StatusInTreatment:
		return []appointments.Status{appointments.StatusCheckedIn, to}
	case appointments.StatusCompleted:
		return []appointments.Status{appointments.StatusCheckedIn, appointments.StatusInTreatment, to}
	}
	return []appointments.Status{to} // confirmed, cancelled, no_show
}

// seedAppointments prepara salas e horário da clínica, se ainda não têm, e
// agenda as consultas da semana corrente com suas notas. Se a semana já tem
// consultas, não faz nada.
func seedAppointments(ctx context.Context, q *db.Queries, clinicID uuid.UUID, now time.Time) error {
	patientsSvc := patients.NewService(patients.NewRepository(q))
	roomsSvc := rooms.NewService(rooms.NewRepository(q))
	usersSvc := users.NewService(nil, users.NewRepository(q))
	proceduresSvc := procedures.NewService(nil, procedures.NewRepository(q))
	apptSvc := appointments.NewService(nil, appointments.NewRepository(q), patientsSvc, roomsSvc, usersSvc,
		proceduresSvc, inventory.NewService(nil, inventory.NewRepository(q), proceduresSvc))
	notesSvc := visitnotes.NewService(visitnotes.NewRepository(q), apptSvc, patientsSvc)

	if err := seedHours(ctx, q, clinicID); err != nil {
		return err
	}
	rs, err := seedRooms(ctx, roomsSvc, clinicID)
	if err != nil {
		return err
	}
	dentist, err := q.GetUserByEmail(ctx, demoUsers[1].email)
	if err != nil {
		return fmt.Errorf("get demo dentist: %w", err)
	}

	monday := mondayOf(now)
	existing, err := apptSvc.List(ctx, clinicID, appointments.ListFilter{From: monday, To: monday.AddDate(0, 0, 7)})
	if err != nil {
		return fmt.Errorf("list week appointments: %w", err)
	}
	if len(existing) > 0 {
		return nil
	}

	for i, a := range demoAppointments {
		start, end, err := a.schedule(monday)
		if err != nil {
			return err
		}
		patientID, err := patientIDByCPF(ctx, patientsSvc, clinicID, demoPatients[a.patient])
		if err != nil {
			return err
		}
		reason := a.reason
		appt, err := apptSvc.Create(ctx, clinicID, patientID, appointments.Schedule{
			DentistID: dentist.ID, RoomID: rs[i%len(rs)].ID, StartsAt: start.UTC(), EndsAt: end.UTC(), Reason: &reason,
		})
		if err != nil {
			return fmt.Errorf("create appointment %q at %s: %w", a.reason, a.start, err)
		}
		to := a.status(start, end, now)
		// Concluir dá baixa no estoque, que o seed grava depois (nesta transação
		// não há pool): a consulta fica em atendimento até
		// completeFinishedAppointments.
		path := statusPath(to)
		if to == appointments.StatusCompleted {
			path = path[:len(path)-1]
		}
		for _, s := range path {
			var why *string
			if s == appointments.StatusCancelled {
				why = &a.cancelled
			}
			if _, err := apptSvc.SetStatus(ctx, clinicID, dentist.ID, appt.ID, s, why, nil, nil, nil); err != nil {
				return fmt.Errorf("set %s on appointment %q: %w", s, a.reason, err)
			}
		}
		if a.note != "" && to == appointments.StatusCompleted {
			if _, err := notesSvc.Save(ctx, clinicID, appt.ID, dentist.ID, a.note); err != nil {
				return fmt.Errorf("save note of appointment %q: %w", a.reason, err)
			}
		}
	}
	return nil
}

// seedHours grava o horário demo só se a clínica não tem nenhum. Usa o
// repository com a transação do seed: o service abriria outra.
func seedHours(ctx context.Context, q *db.Queries, clinicID uuid.UUID) error {
	repo := clinichours.NewRepository(q)
	have, err := repo.List(ctx, clinicID)
	if err != nil {
		return fmt.Errorf("list clinic hours: %w", err)
	}
	if len(have) > 0 {
		return nil
	}
	if err := repo.Replace(ctx, clinicID, demoHours()); err != nil {
		return fmt.Errorf("replace clinic hours: %w", err)
	}
	return nil
}

// seedRooms cria as salas demo se a clínica não tem nenhuma e devolve as
// salas ativas.
func seedRooms(ctx context.Context, svc *rooms.Service, clinicID uuid.UUID) ([]rooms.Room, error) {
	have, err := svc.List(ctx, clinicID)
	if err != nil {
		return nil, fmt.Errorf("list rooms: %w", err)
	}
	if len(have) > 0 {
		return have, nil
	}
	for _, d := range demoRooms {
		r, err := svc.Create(ctx, clinicID, d)
		if err != nil {
			return nil, fmt.Errorf("create room %s: %w", d.Name, err)
		}
		have = append(have, r)
	}
	return have, nil
}

// patientIDByCPF acha o paciente demo na clínica (ativo).
func patientIDByCPF(ctx context.Context, svc *patients.Service, clinicID uuid.UUID, p demoPatient) (uuid.UUID, error) {
	found, _, err := svc.List(ctx, clinicID, patients.ListFilter{
		Query: cpfFromBase(p.cpfBase), Page: httpx.Pagination{Page: 1, PageSize: 1},
	})
	if err != nil {
		return uuid.Nil, fmt.Errorf("find patient %s: %w", p.name, err)
	}
	if len(found) == 0 {
		return uuid.Nil, fmt.Errorf("demo patient %s not found", p.name)
	}
	return found[0].ID, nil
}
