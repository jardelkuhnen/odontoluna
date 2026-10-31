package appointments

import (
	"errors"
	"net/url"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jardelkuhnen/odontoluna/api/internal/platform/httpx"
)

func TestParseListFilter(t *testing.T) {
	t.Parallel()
	id := uuid.New()
	from := time.Date(2026, 10, 1, 3, 0, 0, 0, time.UTC)
	to := time.Date(2026, 10, 8, 3, 0, 0, 0, time.UTC)

	f, err := parseListFilter(url.Values{
		"from": {"2026-10-01T00:00:00-03:00"}, "to": {"2026-10-08T03:00:00Z"},
		"room_id": {id.String()}, "dentist_id": {id.String()}, "patient_id": {id.String()},
	})
	require.NoError(t, err)
	assert.True(t, from.Equal(f.From))
	assert.True(t, to.Equal(f.To))
	assert.Equal(t, &id, f.RoomID)
	assert.Equal(t, &id, f.DentistID)
	assert.Equal(t, &id, f.PatientID)

	f, err = parseListFilter(url.Values{"from": {"2026-10-01T03:00:00Z"}, "to": {"2026-10-08T03:00:00Z"}})
	require.NoError(t, err)
	assert.Nil(t, f.RoomID)
	assert.Nil(t, f.DentistID)
	assert.Nil(t, f.PatientID)

	tests := []struct {
		name   string
		q      url.Values
		fields map[string]string
	}{
		{"sem período", url.Values{}, map[string]string{"from": "Campo obrigatório", "to": "Campo obrigatório"}},
		{"datas inválidas", url.Values{"from": {"2026-10-01"}, "to": {"amanhã"}},
			map[string]string{"from": "Data inválida", "to": "Data inválida"}},
		{"ids inválidos", url.Values{
			"from": {"2026-10-01T03:00:00Z"}, "to": {"2026-10-02T03:00:00Z"},
			"room_id": {"x"}, "dentist_id": {"1"}, "patient_id": {"abc"},
		}, map[string]string{"room_id": "Identificador inválido", "dentist_id": "Identificador inválido", "patient_id": "Identificador inválido"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			_, err := parseListFilter(tt.q)
			var e *httpx.Error
			require.True(t, errors.As(err, &e))
			assert.Equal(t, tt.fields, e.Fields)
		})
	}
}

func TestParseScope(t *testing.T) {
	t.Parallel()
	tests := []struct {
		in       string
		upcoming bool
		ok       bool
	}{
		{"", true, true},
		{"upcoming", true, true},
		{"past", false, true},
		{"Past", false, false},
		{"all", false, false},
	}
	for _, tt := range tests {
		got, err := parseScope(tt.in)
		if !tt.ok {
			var e *httpx.Error
			require.True(t, errors.As(err, &e), tt.in)
			assert.Equal(t, "Deve ser upcoming ou past", e.Fields["scope"])
			continue
		}
		require.NoError(t, err, tt.in)
		assert.Equal(t, tt.upcoming, got, tt.in)
	}
}

func TestToSchedule(t *testing.T) {
	t.Parallel()
	dentist, room := uuid.New(), uuid.New()
	s := scheduleRequest{
		DentistID: dentist.String(), RoomID: room.String(),
		StartsAt: "2026-10-20T10:00:00-03:00", EndsAt: "2026-10-20T13:30:00Z", Reason: ptr("Avaliação"),
	}.toSchedule()
	assert.Equal(t, dentist, s.DentistID)
	assert.Equal(t, room, s.RoomID)
	assert.True(t, time.Date(2026, 10, 20, 13, 0, 0, 0, time.UTC).Equal(s.StartsAt))
	assert.True(t, time.Date(2026, 10, 20, 13, 30, 0, 0, time.UTC).Equal(s.EndsAt))
	assert.Equal(t, ptr("Avaliação"), s.Reason)
}

func TestToConflictResponse(t *testing.T) {
	t.Parallel()
	a := Appointment{ID: uuid.New(), Status: StatusConfirmed, PatientName: "Ana"}
	res := toConflictResponse(&ConflictError{Message: "A sala já tem consulta neste horário", Conflict: a})
	assert.Equal(t, "schedule_conflict", res.Error.Code)
	assert.Equal(t, "A sala já tem consulta neste horário", res.Error.Message)
	assert.Equal(t, a.ID, res.Error.Conflict.ID)
	assert.Equal(t, "Ana", res.Error.Conflict.PatientName)
}

func TestStatusRequestToUsages(t *testing.T) {
	t.Parallel()
	id := uuid.New()

	// Sem materials: nil (usa a ficha técnica).
	assert.Nil(t, statusRequest{Status: "completed"}.toUsages())

	// materials vazio: correção vazia, não nil.
	got := statusRequest{Status: "completed", Materials: []materialUseRequest{}}.toUsages()
	assert.NotNil(t, got)
	assert.Empty(t, got)

	got = statusRequest{Materials: []materialUseRequest{{MaterialID: id.String(), Quantity: 2.5}}}.toUsages()
	require.Len(t, got, 1)
	assert.Equal(t, id, got[0].MaterialID)
	assert.Equal(t, 2.5, got[0].Quantity)
}

func TestStatusRequestToFollowup(t *testing.T) {
	t.Parallel()
	assert.Nil(t, statusRequest{Status: "completed"}.toFollowup())

	plan := uuid.New()
	got := statusRequest{Status: "completed", NextMaintenance: &nextMaintenanceRequest{
		PlanID: plan.String(), StartsAt: "2030-04-01T09:00:00-03:00", EndsAt: "2030-04-01T12:30:00Z",
	}}.toFollowup()
	require.NotNil(t, got)
	assert.Equal(t, plan, got.PlanID)
	assert.True(t, time.Date(2030, 4, 1, 12, 0, 0, 0, time.UTC).Equal(got.StartsAt))
	assert.True(t, time.Date(2030, 4, 1, 12, 30, 0, 0, time.UTC).Equal(got.EndsAt))
}
