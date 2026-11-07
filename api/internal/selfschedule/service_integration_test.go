//go:build integration

package selfschedule

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jardelkuhnen/odontoluna/api/internal/appointments"
	"github.com/jardelkuhnen/odontoluna/api/internal/patients"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/httpx"
)

func TestResolveIdentifiesByDestinationAndPhone(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ph := phone()
	ana := f.patient(f.a, "Ana Souza", ph)

	t.Run("telefone com máscara e +55 acha a ficha", func(t *testing.T) {
		res, err := f.svc.Resolve(f.ctx, channel, f.a.destination, "+55 "+ph[:2]+" "+ph[2:7]+"-"+ph[7:], "")
		require.NoError(t, err)
		assert.Equal(t, Identified, res.Outcome)
		assert.Equal(t, ana.ID, res.Identity.PatientID())
		assert.Equal(t, f.a.clinicID, res.Identity.ClinicID())
	})
	t.Run("destino desconhecido não identifica nada", func(t *testing.T) {
		_, err := f.svc.Resolve(f.ctx, channel, "dest-inexistente", ph, "")
		assert.ErrorIs(t, err, ErrUnknownDestination)
		_, err = f.svc.Resolve(f.ctx, "outro-canal", f.a.destination, ph, "")
		assert.ErrorIs(t, err, ErrUnknownDestination, "o destino é por canal")
	})
	t.Run("destino desativado não identifica", func(t *testing.T) {
		_, err := f.env.Pool.Exec(f.ctx, "update channel_destinations set active = false where destination = $1", f.b.destination)
		require.NoError(t, err)
		_, err = f.svc.Resolve(f.ctx, channel, f.b.destination, ph, "")
		assert.ErrorIs(t, err, ErrUnknownDestination)
	})
	t.Run("telefone sem cadastro vai à recepção e não cria paciente", func(t *testing.T) {
		before := f.patientCount(f.a)
		res, err := f.svc.Resolve(f.ctx, channel, f.a.destination, phone(), "Maria Nova")
		require.NoError(t, err)
		assert.Equal(t, Handoff, res.Outcome)
		assert.Equal(t, ReasonUnknownPhone, res.Reason)
		assert.Equal(t, Identity{}, res.Identity, "sem identidade para usar")
		assert.Equal(t, before, f.patientCount(f.a))
	})
	t.Run("telefone inválido vai à recepção", func(t *testing.T) {
		for _, bad := range []string{"", "123", "abc", "0000000000000"} {
			res, err := f.svc.Resolve(f.ctx, channel, f.a.destination, bad, "")
			require.NoError(t, err)
			assert.Equal(t, Handoff, res.Outcome, bad)
			assert.Equal(t, ReasonInvalidPhone, res.Reason, bad)
		}
	})
	t.Run("paciente arquivado não é identificado", func(t *testing.T) {
		ph2 := phone()
		old := f.patient(f.a, "Paulo Antigo", ph2)
		_, err := f.patients.SetArchived(f.ctx, f.a.clinicID, old.ID, true)
		require.NoError(t, err)
		res, err := f.svc.Resolve(f.ctx, channel, f.a.destination, ph2, "")
		require.NoError(t, err)
		assert.Equal(t, Handoff, res.Outcome)
	})
	t.Run("o campo WhatsApp também identifica", func(t *testing.T) {
		ph3 := phone()
		_, err := f.patients.Create(f.ctx, f.a.clinicID, patientData("Wilma Zap", nil, &ph3))
		require.NoError(t, err)
		assert.NotEqual(t, uuid.Nil, f.identity(f.a, ph3, "").PatientID())
	})
}

func TestResolveSharedPhoneNeedsNameAndSurname(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ph := phone()
	mae := f.patient(f.a, "Joana Alves", ph)
	filho := f.patient(f.a, "Pedro Henrique Alves", ph)
	f.patient(f.a, "Carla Souza", phone()) // outro telefone: não entra na disputa

	resolve := func(hint string) Resolution {
		res, err := f.svc.Resolve(f.ctx, channel, f.a.destination, ph, hint)
		require.NoError(t, err)
		return res
	}

	t.Run("sem nome pede o nome e não revela quem existe", func(t *testing.T) {
		res := resolve("")
		assert.Equal(t, NeedName, res.Outcome)
		assert.Equal(t, Identity{}, res.Identity)
		assert.Empty(t, res.Reason)
	})
	t.Run("só o primeiro nome não basta", func(t *testing.T) {
		assert.Equal(t, NeedName, resolve("Pedro").Outcome)
	})
	t.Run("nome e sobrenome escolhem a ficha certa", func(t *testing.T) {
		assert.Equal(t, mae.ID, resolve("joana alves").Identity.PatientID())
		assert.Equal(t, filho.ID, resolve("Pedro ALVES").Identity.PatientID())
	})
	t.Run("nome de quem não está no telefone vai à recepção", func(t *testing.T) {
		res := resolve("Carla Souza")
		assert.Equal(t, Handoff, res.Outcome)
		assert.Equal(t, ReasonNameMismatch, res.Reason)
		assert.Equal(t, Identity{}, res.Identity)
	})
	t.Run("só o sobrenome em comum não identifica", func(t *testing.T) {
		assert.Equal(t, Handoff, resolve("Maria Alves").Outcome)
	})
	t.Run("homônimos no mesmo telefone vão à recepção", func(t *testing.T) {
		f.patient(f.a, "Joana Alves", ph) // segunda ficha igual
		res := resolve("Joana Alves")
		assert.Equal(t, Handoff, res.Outcome)
		assert.Equal(t, ReasonAmbiguous, res.Reason)
	})
}

func TestResolveIsRestrictedToTheClinic(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ph := phone()
	inB := f.patient(f.b, "Bruno Barros", ph)

	res, err := f.svc.Resolve(f.ctx, channel, f.a.destination, ph, "")
	require.NoError(t, err)
	assert.Equal(t, Handoff, res.Outcome, "o paciente da clínica B não aparece pelo destino da A")
	assert.Equal(t, ReasonUnknownPhone, res.Reason)

	res, err = f.svc.Resolve(f.ctx, channel, f.b.destination, ph, "")
	require.NoError(t, err)
	assert.Equal(t, inB.ID, res.Identity.PatientID())
	assert.Equal(t, f.b.clinicID, res.Identity.ClinicID())

	// O mesmo telefone em duas clínicas não vira ambiguidade entre elas.
	inA := f.patient(f.a, "Ana Souza", ph)
	assert.Equal(t, inA.ID, f.identity(f.a, ph, "").PatientID())
	assert.Equal(t, inB.ID, f.identity(f.b, ph, "").PatientID())
}

func TestBindDestination(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	assert.ErrorIs(t, f.svc.BindDestination(f.ctx, f.b.clinicID, channel, f.a.destination), ErrDestinationTaken,
		"um destino não pertence a duas clínicas")
	assert.NoError(t, f.svc.BindDestination(f.ctx, f.b.clinicID, "outro-canal", f.a.destination), "o destino é único por canal")
	for _, c := range [][2]string{{"", "x"}, {"x", ""}, {"  ", "x"}} {
		var he *httpx.Error
		require.ErrorAs(t, f.svc.BindDestination(f.ctx, f.a.clinicID, c[0], c[1]), &he)
		assert.Equal(t, 422, he.Status)
	}
}

func TestSettings(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	s, err := f.svc.Settings(f.ctx, f.a.clinicID)
	require.NoError(t, err)
	assert.Equal(t, DefaultChangeNoticeMinutes, s.ChangeNoticeMinutes, "padrão: 120 minutos")

	s, err = f.svc.UpdateSettings(f.ctx, f.a.clinicID, Settings{ChangeNoticeMinutes: 90})
	require.NoError(t, err)
	assert.Equal(t, 90, s.ChangeNoticeMinutes)
	s, err = f.svc.Settings(f.ctx, f.a.clinicID)
	require.NoError(t, err)
	assert.Equal(t, 90, s.ChangeNoticeMinutes)

	for _, bad := range []int{-1, MaxChangeNoticeMinutes + 1} {
		_, err := f.svc.UpdateSettings(f.ctx, f.a.clinicID, Settings{ChangeNoticeMinutes: bad})
		var he *httpx.Error
		require.ErrorAs(t, err, &he, bad)
		assert.Equal(t, 422, he.Status)
	}
	s, _ = f.svc.Settings(f.ctx, f.a.clinicID)
	assert.Equal(t, 90, s.ChangeNoticeMinutes, "valor inválido não grava")

	s, err = f.svc.UpdateSettings(f.ctx, f.a.clinicID, Settings{ChangeNoticeMinutes: 0})
	require.NoError(t, err)
	assert.Equal(t, 0, s.ChangeNoticeMinutes, "zero é válido: sem antecedência")

	other, err := f.svc.Settings(f.ctx, f.b.clinicID)
	require.NoError(t, err)
	assert.Equal(t, DefaultChangeNoticeMinutes, other.ChangeNoticeMinutes, "a clínica B não muda com a A")
}

func TestSlots(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ana := f.identity(f.a, f.patientPhone(f.a, "Ana Souza"), "")
	req := SlotRequest{FromDate: sp(5, 0, 0), Days: 1} // terça-feira

	startsOf := func(ss []Slot) []int64 {
		var out []int64
		for _, s := range ss {
			out = append(out, s.StartsAt.UnixNano())
		}
		return out
	}
	all := func() []Slot {
		ss, err := f.svc.Slots(f.ctx, ana, req)
		require.NoError(t, err)
		return ss
	}

	t.Run("grade de 30 min dentro do funcionamento, em UTC", func(t *testing.T) {
		ss := all()
		require.Len(t, ss, 8+10, "08–12 e 13–18")
		assert.Equal(t, sp(5, 8, 0).UTC(), ss[0].StartsAt)
		assert.Equal(t, sp(5, 8, 30).UTC(), ss[0].EndsAt)
		assert.Equal(t, sp(5, 17, 30).UTC(), ss[len(ss)-1].StartsAt)
		assert.NotContains(t, startsOf(ss), sp(5, 12, 0).UTC().UnixNano(), "almoço")
	})
	t.Run("horário de outro paciente some; cancelado volta", func(t *testing.T) {
		other := f.patient(f.a, "Outro Paciente", phone())
		busy := f.appt(f.a, other, sp(5, 9, 0))
		assert.NotContains(t, startsOf(all()), sp(5, 9, 0).UTC().UnixNano())
		assert.Contains(t, startsOf(all()), sp(5, 8, 30).UTC().UnixNano(), "o vizinho continua livre")
		assert.Contains(t, startsOf(all()), sp(5, 9, 30).UTC().UnixNano())
		_, err := f.appts.SetStatus(f.ctx, f.a.clinicID, f.a.dentist.ID, busy.ID, appointments.StatusCancelled, nil, nil, nil, nil)
		require.NoError(t, err)
		assert.Contains(t, startsOf(all()), sp(5, 9, 0).UTC().UnixNano())
	})
	t.Run("com segundo dentista e segunda sala o horário continua livre", func(t *testing.T) {
		other := f.patient(f.a, "Mais Um", phone())
		f.appt(f.a, other, sp(5, 10, 0))
		assert.NotContains(t, startsOf(all()), sp(5, 10, 0).UTC().UnixNano())
		f.addDentist(f.a)
		assert.NotContains(t, startsOf(all()), sp(5, 10, 0).UTC().UnixNano(), "a sala única ainda está ocupada")
		f.addRoom(f.a, "Sala 2")
		assert.Contains(t, startsOf(all()), sp(5, 10, 0).UTC().UnixNano())
	})
	t.Run("consultas da clínica B não afetam a A", func(t *testing.T) {
		pb := f.patient(f.b, "Paciente B", phone())
		f.appt(f.b, pb, sp(5, 14, 0))
		assert.Contains(t, startsOf(all()), sp(5, 14, 0).UTC().UnixNano())
	})
	t.Run("hoje só traz horários depois de agora", func(t *testing.T) {
		ss, err := f.svc.Slots(f.ctx, ana, SlotRequest{FromDate: sp(4, 0, 0), Days: 1})
		require.NoError(t, err)
		require.NotEmpty(t, ss)
		assert.Equal(t, sp(4, 9, 30).UTC(), ss[0].StartsAt, "agora são 09:00: o das 09:00 já passou")
	})
	t.Run("sem horário de funcionamento não há horários", func(t *testing.T) {
		_, err := f.hours.Replace(f.ctx, f.b.clinicID, nil)
		require.NoError(t, err)
		pb := f.identity(f.b, f.patientPhone(f.b, "Bia Barros"), "")
		ss, err := f.svc.Slots(f.ctx, pb, req)
		require.NoError(t, err)
		assert.Empty(t, ss)
	})
	t.Run("limita a quantidade devolvida", func(t *testing.T) {
		ss, err := f.svc.Slots(f.ctx, ana, SlotRequest{FromDate: sp(5, 0, 0), Days: MaxSlotDays})
		require.NoError(t, err)
		assert.Len(t, ss, maxSlots)
	})
	t.Run("pedido inválido é 422", func(t *testing.T) {
		for name, r := range map[string]SlotRequest{
			"dias demais":     {FromDate: sp(5, 0, 0), Days: MaxSlotDays + 1},
			"dias negativos":  {FromDate: sp(5, 0, 0), Days: -1},
			"data no passado": {FromDate: sp(3, 0, 0), Days: 1},
			"data distante":   {FromDate: sp(4, 0, 0).Add(91 * 24 * time.Hour), Days: 1},
		} {
			_, err := f.svc.Slots(f.ctx, ana, r)
			var he *httpx.Error
			require.ErrorAs(t, err, &he, name)
			assert.Equal(t, 422, he.Status, name)
		}
	})
}

func TestSlotsForRescheduleKeepDentistAndDuration(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ph := phone()
	p := f.patient(f.a, "Ana Souza", ph)
	id := f.identity(f.a, ph, "")
	f.addDentist(f.a)
	f.addRoom(f.a, "Sala 2")
	hour := f.apptFor(f.a, p, sp(6, 9, 0), sp(6, 10, 0), nil) // 1 h com o dentista principal

	ss, err := f.svc.Slots(f.ctx, id, SlotRequest{FromDate: sp(5, 0, 0), Days: 1, ForAppointmentID: &hour.ID})
	require.NoError(t, err)
	require.NotEmpty(t, ss)
	for _, s := range ss {
		assert.Equal(t, time.Hour, s.EndsAt.Sub(s.StartsAt), "mesma duração")
	}
	assert.Equal(t, sp(5, 8, 0).UTC(), ss[0].StartsAt)
	for _, sl := range ss {
		assert.False(t, sl.StartsAt.Equal(sp(5, 11, 30)), "uma hora às 11:30 cruzaria o almoço")
	}

	// Quando o dentista da consulta está ocupado, o outro dentista livre não serve.
	other := f.patient(f.a, "Outro", phone())
	_, err = f.appts.Create(f.ctx, f.a.clinicID, other.ID, appointments.Schedule{
		DentistID: f.a.dentist.ID, RoomID: f.rooms2(f.a), StartsAt: sp(5, 8, 0), EndsAt: sp(5, 9, 0),
	})
	require.NoError(t, err)
	ss, err = f.svc.Slots(f.ctx, id, SlotRequest{FromDate: sp(5, 0, 0), Days: 1, ForAppointmentID: &hour.ID})
	require.NoError(t, err)
	assert.Equal(t, sp(5, 9, 0).UTC(), ss[0].StartsAt, "8h–9h ocupado para o dentista da consulta")

	t.Run("consulta de outro paciente não existe para este", func(t *testing.T) {
		pb := f.patient(f.a, "Bia Lima", phone())
		theirs := f.appt(f.a, pb, sp(6, 15, 0))
		_, err := f.svc.Slots(f.ctx, id, SlotRequest{FromDate: sp(5, 0, 0), Days: 1, ForAppointmentID: &theirs.ID})
		assert.ErrorIs(t, err, appointments.ErrAppointmentNotFound)
	})
	t.Run("consulta fora do prazo não tem horários", func(t *testing.T) {
		soon := f.appt(f.a, p, sp(4, 10, 59)) // 1h59 depois de agora (09:00)
		_, err := f.svc.Slots(f.ctx, id, SlotRequest{FromDate: sp(5, 0, 0), Days: 1, ForAppointmentID: &soon.ID})
		assert.ErrorIs(t, err, ErrTooLate)
	})
}

func (f *fixture) rooms2(s side) uuid.UUID {
	return f.addRoom(s, "Sala extra "+uuid.NewString()[:4]).ID
}

func (f *fixture) patientPhone(s side, name string) string {
	ph := phone()
	f.patient(s, name, ph)
	return ph
}

func TestNextAppointment(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ph := phone()
	ana := f.patient(f.a, "Ana Souza", ph)
	id := f.identity(f.a, ph, "")

	_, err := f.svc.NextAppointment(f.ctx, id)
	assert.ErrorIs(t, err, ErrNoUpcoming)

	// Consultas de outro paciente, da clínica B e canceladas não contam.
	other := f.patient(f.a, "Outro Paciente", phone())
	f.appt(f.a, other, sp(5, 8, 0))
	pb := f.patient(f.b, "Bia", phone())
	f.appt(f.b, pb, sp(5, 8, 0))
	cancelled := f.appt(f.a, ana, sp(5, 9, 0))
	_, err = f.appts.SetStatus(f.ctx, f.a.clinicID, f.a.dentist.ID, cancelled.ID, appointments.StatusCancelled, nil, nil, nil, nil)
	require.NoError(t, err)
	_, err = f.svc.NextAppointment(f.ctx, id)
	assert.ErrorIs(t, err, ErrNoUpcoming)

	later := f.appt(f.a, ana, sp(7, 10, 0))
	next := f.appt(f.a, ana, sp(6, 10, 0))
	got, err := f.svc.NextAppointment(f.ctx, id)
	require.NoError(t, err)
	assert.Equal(t, next.ID, got.ID, "a mais próxima, não a última criada")
	assert.True(t, sp(6, 10, 0).Equal(got.StartsAt))
	assert.Equal(t, f.a.dentist.Name, got.DentistName)
	assert.Equal(t, appointments.StatusScheduled, got.Status)
	assert.True(t, got.CanChange)

	_, err = f.appts.SetStatus(f.ctx, f.a.clinicID, f.a.dentist.ID, next.ID, appointments.StatusConfirmed, nil, nil, nil, nil)
	require.NoError(t, err)
	_, err = f.appts.SetStatus(f.ctx, f.a.clinicID, f.a.dentist.ID, next.ID, appointments.StatusCancelled, nil, nil, nil, nil)
	require.NoError(t, err)
	got, err = f.svc.NextAppointment(f.ctx, id)
	require.NoError(t, err)
	assert.Equal(t, later.ID, got.ID)

	t.Run("dentro do prazo mínimo aparece, mas sem permissão de alterar", func(t *testing.T) {
		soon := f.appt(f.a, ana, sp(4, 10, 30)) // 1h30 de agora
		got, err := f.svc.NextAppointment(f.ctx, id)
		require.NoError(t, err)
		assert.Equal(t, soon.ID, got.ID)
		assert.False(t, got.CanChange)
	})
}

// A resposta ao paciente carrega só horário e dentista: motivo clínico, nota
// e sala nunca aparecem, nem nas propostas nem nos erros.
func TestResponsesNeverCarryClinicalData(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ph := phone()
	ana := f.patient(f.a, "Ana Souza", ph)
	id := f.identity(f.a, ph, "")
	secret := "dor intensa no siso, suspeita de cisto"
	notes := "alergia a penicilina (nota do prontuário)"
	_, err := f.patients.Update(f.ctx, f.a.clinicID, ana.ID, patientData(ana.FullName, &ph, nil, &notes))
	require.NoError(t, err)
	appt := f.apptFor(f.a, ana, sp(6, 10, 0), sp(6, 10, 30), &secret)

	next, err := f.svc.NextAppointment(f.ctx, id)
	require.NoError(t, err)
	cancel, err := f.svc.ProposeCancel(f.ctx, id, appt.ID)
	require.NoError(t, err)
	resched, err := f.svc.ProposeReschedule(f.ctx, id, appt.ID, sp(6, 11, 0))
	require.NoError(t, err)
	done, err := f.svc.Confirm(f.ctx, id, resched.ConfirmationID)
	require.NoError(t, err)
	slots, err := f.svc.Slots(f.ctx, id, SlotRequest{FromDate: sp(6, 0, 0), Days: 1, ForAppointmentID: &appt.ID})
	require.NoError(t, err)

	for name, v := range map[string]any{"next": next, "cancel": cancel, "reschedule": resched, "result": done, "slots": slots} {
		b, err := json.Marshal(v)
		require.NoError(t, err, name)
		assert.NotContains(t, string(b), "siso", name)
		assert.NotContains(t, string(b), "penicilina", name)
		assert.NotContains(t, string(b), "Sala 1", name)
		assert.NotContains(t, string(b), ana.FullName, name, "nem o nome do paciente é devolvido")
	}
	// A remarcação preserva o motivo gravado, que só a clínica enxerga.
	assert.Equal(t, secret, *f.getAppt(f.a, appt.ID).Reason)
}

func patientData(name string, phone, whatsapp *string, notes ...*string) (d patients.Data) {
	d.FullName, d.Phone, d.WhatsApp = name, phone, whatsapp
	if len(notes) > 0 {
		d.Notes = notes[0]
	}
	return d
}
