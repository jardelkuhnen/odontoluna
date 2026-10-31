package appointments

import (
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jardelkuhnen/odontoluna/api/internal/inventory"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/auth"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/httpx"
)

var allStatuses = []Status{
	StatusScheduled, StatusConfirmed, StatusCheckedIn, StatusInTreatment,
	StatusCompleted, StatusCancelled, StatusNoShow,
}

func TestCanTransitionTo(t *testing.T) {
	t.Parallel()
	allowed := map[Status][]Status{
		StatusScheduled:   {StatusConfirmed, StatusCancelled, StatusNoShow, StatusCheckedIn},
		StatusConfirmed:   {StatusCheckedIn, StatusCancelled, StatusNoShow},
		StatusCheckedIn:   {StatusInTreatment, StatusCancelled},
		StatusInTreatment: {StatusCompleted},
	}
	// Todas as combinações: só as da tabela são permitidas.
	for _, from := range allStatuses {
		for _, to := range allStatuses {
			want := false
			for _, a := range allowed[from] {
				if a == to {
					want = true
				}
			}
			assert.Equal(t, want, from.CanTransitionTo(to), "%s → %s", from, to)
		}
	}
	assert.False(t, Status("unknown").CanTransitionTo(StatusConfirmed))
}

func TestFinal(t *testing.T) {
	t.Parallel()
	tests := map[Status]bool{
		StatusScheduled: false, StatusConfirmed: false, StatusCheckedIn: false,
		StatusInTreatment: false, StatusCompleted: true, StatusCancelled: true, StatusNoShow: true,
	}
	for s, want := range tests {
		assert.Equal(t, want, s.Final(), s)
	}
}

func ptr(s string) *string { return &s }

func TestScheduleNormalize(t *testing.T) {
	t.Parallel()
	start := time.Date(2026, 10, 20, 13, 0, 0, 0, time.UTC)
	tests := []struct {
		name    string
		in      Schedule
		reason  *string
		wantErr bool
	}{
		{"válido", Schedule{StartsAt: start, EndsAt: start.Add(30 * time.Minute), Reason: ptr("  Limpeza ")}, ptr("Limpeza"), false},
		{"motivo em branco vira nil", Schedule{StartsAt: start, EndsAt: start.Add(time.Minute), Reason: ptr("  ")}, nil, false},
		{"sem motivo", Schedule{StartsAt: start, EndsAt: start.Add(time.Minute)}, nil, false},
		{"fim igual ao início", Schedule{StartsAt: start, EndsAt: start}, nil, true},
		{"fim antes do início", Schedule{StartsAt: start, EndsAt: start.Add(-time.Minute)}, nil, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := tt.in.normalize()
			if tt.wantErr {
				var e *httpx.Error
				require.True(t, errors.As(err, &e))
				assert.Equal(t, "Deve ser depois do início", e.Fields["ends_at"])
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.reason, got.Reason)
			assert.Equal(t, tt.in.StartsAt, got.StartsAt)
			assert.Equal(t, tt.in.EndsAt, got.EndsAt)
		})
	}
}

func TestListFilterValidate(t *testing.T) {
	t.Parallel()
	from := time.Date(2026, 10, 1, 3, 0, 0, 0, time.UTC)
	tests := []struct {
		name string
		to   time.Time
		want string // mensagem do campo "to"; vazio = válido
	}{
		{"um dia", from.Add(24 * time.Hour), ""},
		{"exatamente 31 dias", from.Add(maxListRange), ""},
		{"31 dias e um segundo", from.Add(maxListRange + time.Second), "Intervalo máximo de 31 dias"},
		{"to igual a from", from, "Deve ser depois de from"},
		{"to antes de from", from.Add(-time.Hour), "Deve ser depois de from"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			err := ListFilter{From: from, To: tt.to}.validate()
			if tt.want == "" {
				assert.NoError(t, err)
				return
			}
			var e *httpx.Error
			require.True(t, errors.As(err, &e))
			assert.Equal(t, tt.want, e.Fields["to"])
		})
	}
}

func TestNewConflictError(t *testing.T) {
	t.Parallel()
	room, dentist := uuid.New(), uuid.New()
	s := Schedule{RoomID: room, DentistID: dentist}

	byRoom := Appointment{ID: uuid.New(), Schedule: Schedule{RoomID: room, DentistID: uuid.New()}}
	e := newConflictError(s, byRoom)
	assert.Equal(t, "A sala já tem consulta neste horário", e.Message)
	assert.Equal(t, byRoom, e.Conflict)
	assert.Equal(t, "schedule_conflict: A sala já tem consulta neste horário", e.Error())

	byDentist := Appointment{ID: uuid.New(), Schedule: Schedule{RoomID: uuid.New(), DentistID: dentist}}
	assert.Equal(t, "O dentista já tem consulta neste horário", newConflictError(s, byDentist).Message)
}

func TestActiveDentist(t *testing.T) {
	t.Parallel()
	assert.True(t, activeDentist(auth.Dentist, true))
	assert.False(t, activeDentist(auth.Dentist, false))
	assert.False(t, activeDentist(auth.Admin, true))
	assert.False(t, activeDentist(auth.Reception, true))
}

func TestCancellationReason(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		to      Status
		reason  *string
		want    *string
		wantErr bool
	}{
		{"cancelamento com motivo", StatusCancelled, ptr(" Paciente viajou "), ptr("Paciente viajou"), false},
		{"cancelamento com motivo em branco", StatusCancelled, ptr("  "), nil, false},
		{"cancelamento sem motivo", StatusCancelled, nil, nil, false},
		{"outra mudança sem motivo", StatusConfirmed, nil, nil, false},
		{"outra mudança com motivo em branco", StatusNoShow, ptr(" "), nil, false},
		{"outra mudança com motivo", StatusConfirmed, ptr("Confirmou por telefone"), nil, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := cancellationReason(tt.to, tt.reason)
			if tt.wantErr {
				var e *httpx.Error
				require.True(t, errors.As(err, &e))
				assert.Equal(t, "Só é aceito no cancelamento", e.Fields["reason"])
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestQuantityError(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		q    float64
		want string
	}{
		{"one", 1, ""},
		{"fraction", 0.5, ""},
		{"two decimals", 2.25, ""},
		{"smallest", 0.01, ""},
		{"largest", 99999999.99, ""},
		{"zero", 0, "Deve ser maior que zero"},
		{"negative", -1, "Deve ser maior que zero"},
		{"three decimals", 1.005, "No máximo duas casas decimais"},
		{"too high", 100000000, "Valor muito alto"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.want, quantityError(tt.q))
		})
	}
}

func TestMaterialsError(t *testing.T) {
	t.Parallel()
	some := []inventory.Usage{{MaterialID: uuid.New(), Quantity: 1}}
	for _, to := range allStatuses {
		// Sem correção, qualquer status; com correção (mesmo vazia), só a conclusão.
		assert.NoError(t, materialsError(to, nil), to)
		if to == StatusCompleted {
			assert.NoError(t, materialsError(to, some))
			assert.NoError(t, materialsError(to, []inventory.Usage{}))
			continue
		}
		for _, m := range [][]inventory.Usage{some, {}} {
			var e *httpx.Error
			require.ErrorAs(t, materialsError(to, m), &e, to)
			assert.Contains(t, e.Fields, "materials")
		}
	}
}

func TestFollowupError(t *testing.T) {
	t.Parallel()
	f := &Followup{PlanID: uuid.New()}
	for _, to := range allStatuses {
		t.Run(string(to), func(t *testing.T) {
			t.Parallel()
			// Sem pedido, nenhum status reclama.
			require.NoError(t, followupError(to, nil))
			err := followupError(to, f)
			if to == StatusCompleted {
				require.NoError(t, err)
				return
			}
			var e *httpx.Error
			require.ErrorAs(t, err, &e)
			assert.Equal(t, map[string]string{"next_maintenance": "Só é aceito na conclusão"}, e.Fields)
		})
	}
}

func TestCoversProcedure(t *testing.T) {
	t.Parallel()
	a, b := uuid.New(), uuid.New()
	tests := []struct {
		name  string
		lines []PerformedProcedure
		want  bool
	}{
		{"sem linhas", nil, false},
		{"outro procedimento", []PerformedProcedure{{ProcedureID: b}}, false},
		{"mesmo procedimento", []PerformedProcedure{{ProcedureID: b}, {ProcedureID: a}}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.want, coversProcedure(tt.lines, a))
		})
	}
}
