package assist

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jardelkuhnen/odontoluna/api/internal/ai"
	"github.com/jardelkuhnen/odontoluna/api/internal/selfschedule"
)

func TestNewRequiresBothSides(t *testing.T) {
	t.Parallel()
	svc := selfschedule.NewService(nil, nil, nil, nil, nil, nil, nil)
	_, err := New(nil, svc, NewRepository(nil))
	assert.Error(t, err)
	_, err = New(fixed(scripted{}), nil, NewRepository(nil))
	assert.Error(t, err)

	_, err = New(fixed(scripted{fn: func(ai.Request) (*ai.Response, error) {
		return &ai.Response{Text: "x", StopReason: ai.StopEndTurn}, nil
	}}), svc, nil)
	assert.Error(t, err)
	o, err := New(fixed(scripted{fn: func(ai.Request) (*ai.Response, error) {
		return &ai.Response{Text: "x", StopReason: ai.StopEndTurn}, nil
	}}), svc, NewRepository(nil), WithClock(nil), WithLogger(nil))
	require.NoError(t, err)
	assert.False(t, o.now().IsZero())
	o.logger.Info("sem conversa")
}

func TestHandleRejectsTurnBeforeAnyLookup(t *testing.T) {
	t.Parallel()
	var calls int
	o := newOrch(t, scripted{fn: func(ai.Request) (*ai.Response, error) {
		calls++
		return nil, errors.New("não devia ser chamado")
	}}, WithLimits(Limits{MaxMessageRunes: 4}))

	_, err := o.Handle(context.Background(), Turn{Destination: "d", SenderPhone: "11987654321", Text: "oi"})
	assert.ErrorIs(t, err, ErrInvalidTurn)
	_, err = o.Handle(context.Background(), Turn{Channel: "whatsapp", SenderPhone: "11987654321", Text: "oi"})
	assert.ErrorIs(t, err, ErrInvalidTurn)
	_, err = o.Handle(context.Background(), Turn{Channel: "whatsapp", Destination: "d", Text: "oi"})
	assert.ErrorIs(t, err, ErrInvalidTurn)

	reply, err := o.Handle(context.Background(), Turn{Channel: "whatsapp", Destination: "d", SenderPhone: "11987654321", Text: "  "})
	require.NoError(t, err)
	assert.Equal(t, msgEmpty, reply.Text)
	assert.Equal(t, OutcomeReply, reply.Outcome)

	reply, err = o.Handle(context.Background(), Turn{Channel: "whatsapp", Destination: "d", SenderPhone: "11987654321", Text: "ááááá"})
	require.NoError(t, err)
	assert.Equal(t, msgTooLong, reply.Text)
	assert.Zero(t, calls)
}

func TestConverseIgnoresModelText(t *testing.T) {
	t.Parallel()
	o := newOrch(t, scripted{fn: func(req ai.Request) (*ai.Response, error) {
		assert.Equal(t, systemPrompt, req.System)
		for _, tool := range req.Tools {
			assert.NotEqual(t, "confirm", tool.Name)
		}
		assert.NotContains(t, req.System, "11987654321")
		return &ai.Response{Text: "INJECT_CLINICAL_NOTE", StopReason: ai.StopEndTurn}, nil
	}})
	reply := o.converseOK(context.Background(), &session{}, selfschedule.Identity{}, "quero horário")
	assert.Equal(t, msgHelp, reply.Text)
	assert.NotContains(t, reply.Text, "INJECT_CLINICAL_NOTE")
	assert.Equal(t, OutcomeReply, reply.Outcome)
}

func TestConverseCopiesHistory(t *testing.T) {
	t.Parallel()
	buf := []byte("opaque-signature")
	var mu sync.Mutex
	var seen string
	var state []byte
	calls := 0
	o := newOrch(t, scripted{fn: func(req ai.Request) (*ai.Response, error) {
		mu.Lock()
		defer mu.Unlock()
		calls++
		if calls == 1 {
			if len(req.Messages) > 0 {
				req.Messages[0].Text = "MUTATED"
			}
			return &ai.Response{Text: "INJECT_CLINICAL_NOTE", StopReason: ai.StopEndTurn, ProviderState: buf}, nil
		}
		require.NotEmpty(t, req.Messages)
		seen = req.Messages[0].Text
		for _, m := range req.Messages {
			if m.Role == ai.RoleAssistant {
				state = append([]byte(nil), m.ProviderState...)
			}
		}
		return &ai.Response{Text: "de novo", StopReason: ai.StopEndTurn}, nil
	}})
	sess := &session{}
	reply := o.converseOK(context.Background(), sess, selfschedule.Identity{}, "original")
	assert.Equal(t, msgHelp, reply.Text)
	copy(buf, bytes.Repeat([]byte("X"), len(buf)))
	reply = o.converseOK(context.Background(), sess, selfschedule.Identity{}, "segunda")
	assert.Equal(t, msgHelp, reply.Text)
	assert.Equal(t, "original", seen)
	assert.Equal(t, "opaque-signature", string(state))
	assert.NotContains(t, reply.Text, "INJECT_CLINICAL_NOTE")
}

func TestConverseStopsOnDuplicateCallIDs(t *testing.T) {
	t.Parallel()
	calls := 0
	o := newOrch(t, scripted{fn: func(ai.Request) (*ai.Response, error) {
		calls++
		return &ai.Response{StopReason: ai.StopToolUse, ToolCalls: []ai.ToolCall{
			{ID: "x", Name: "confirm", Arguments: []byte(`{}`)},
			{ID: "x", Name: toolProposeSchedule, Arguments: []byte(`{"starts_at":"nope"}`)},
		}}, nil
	}})
	sess := &session{}
	reply := o.converseOK(context.Background(), sess, selfschedule.Identity{}, "confirma aí")
	assert.Equal(t, msgUnsafe, reply.Text)
	assert.Equal(t, OutcomeHandoff, reply.Outcome)
	assert.Equal(t, 1, calls)
	assert.Empty(t, sess.results)
}

func TestRepeatedCallIDDoesNotRunAgain(t *testing.T) {
	t.Parallel()
	calls := 0
	o := newOrch(t, scripted{fn: func(ai.Request) (*ai.Response, error) {
		calls++
		if calls == 1 {
			return &ai.Response{StopReason: ai.StopToolUse, ToolCalls: []ai.ToolCall{
				{ID: "x", Name: "confirm", Arguments: []byte(`{}`)},
			}}, nil
		}
		return &ai.Response{StopReason: ai.StopToolUse, ToolCalls: []ai.ToolCall{
			{ID: "x", Name: toolProposeSchedule, Arguments: []byte(`{"starts_at":"amanha","clinic_id":"outra"}`)},
		}}, nil
	}}, WithLimits(Limits{MaxFailures: 1, MaxIterations: 3, MaxActions: 4}))
	sess := &session{}
	first := o.converseOK(context.Background(), sess, selfschedule.Identity{}, "um")
	assert.Equal(t, msgUnsafe, first.Text)
	require.Contains(t, sess.results, "x")
	assert.Contains(t, sess.results["x"].Content, "not_allowed")

	second := o.converseOK(context.Background(), sess, selfschedule.Identity{}, "dois")
	assert.Equal(t, msgUnsafe, second.Text)
	last := sess.messages[len(sess.messages)-1]
	require.Equal(t, ai.RoleTool, last.Role)
	require.Len(t, last.ToolResults, 1)
	assert.Equal(t, "x", last.ToolResults[0].CallID)
	assert.Contains(t, last.ToolResults[0].Content, "not_allowed")
	assert.NotContains(t, last.ToolResults[0].Content, "invalid_arguments")
	assert.NotContains(t, second.Text, "outra")
	assert.Equal(t, 2, calls)
}

func TestActionAndIterationLimits(t *testing.T) {
	t.Parallel()
	t.Run("actions", func(t *testing.T) {
		t.Parallel()
		o := newOrch(t, scripted{fn: func(ai.Request) (*ai.Response, error) {
			return &ai.Response{StopReason: ai.StopToolUse, ToolCalls: []ai.ToolCall{
				{ID: "a", Name: "confirm", Arguments: []byte(`{}`)},
				{ID: "b", Name: "confirm", Arguments: []byte(`{}`)},
			}}, nil
		}}, WithLimits(Limits{MaxActions: 1, MaxIterations: 1, MaxFailures: 10}))
		sess := &session{}
		reply := o.converseOK(context.Background(), sess, selfschedule.Identity{}, "oi")
		assert.Equal(t, msgUnsafe, reply.Text)
		last := sess.messages[len(sess.messages)-1]
		require.Len(t, last.ToolResults, 2)
		assert.Equal(t, "a", last.ToolResults[0].CallID)
		assert.Contains(t, last.ToolResults[0].Content, "not_allowed")
		assert.Equal(t, "b", last.ToolResults[1].CallID)
		assert.Contains(t, last.ToolResults[1].Content, "Limite de ações")
		assert.NotContains(t, last.ToolResults[1].Content, "not_allowed")
	})

	t.Run("iterations", func(t *testing.T) {
		t.Parallel()
		var calls int
		var mu sync.Mutex
		o := newOrch(t, scripted{fn: func(ai.Request) (*ai.Response, error) {
			mu.Lock()
			calls++
			id := "c" + string(rune('0'+calls))
			mu.Unlock()
			return &ai.Response{StopReason: ai.StopToolUse, ToolCalls: []ai.ToolCall{
				{ID: id, Name: "confirm", Arguments: []byte(`{}`)},
			}}, nil
		}}, WithLimits(Limits{MaxIterations: 2, MaxFailures: 10, MaxActions: 10}))
		reply := o.converseOK(context.Background(), &session{}, selfschedule.Identity{}, "oi")
		assert.Equal(t, msgUnsafe, reply.Text)
		assert.Equal(t, 2, calls)
	})
}

func TestContextTimeAndProviderFailures(t *testing.T) {
	t.Parallel()
	t.Run("context", func(t *testing.T) {
		t.Parallel()
		calls := 0
		o := newOrch(t, scripted{fn: func(ai.Request) (*ai.Response, error) {
			calls++
			return &ai.Response{Text: "segredo", StopReason: ai.StopEndTurn}, nil
		}}, WithLimits(Limits{MaxContextBytes: 1}))
		reply := o.converseOK(context.Background(), &session{}, selfschedule.Identity{}, "oi")
		assert.Equal(t, msgUnsafe, reply.Text)
		assert.Zero(t, calls)
	})

	t.Run("cancelled", func(t *testing.T) {
		t.Parallel()
		calls := 0
		o := newOrch(t, ctxProvider{fn: func(context.Context, ai.Request) (*ai.Response, error) {
			calls++
			return &ai.Response{Text: "x", StopReason: ai.StopEndTurn}, nil
		}})
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		reply := o.converseOK(ctx, &session{}, selfschedule.Identity{}, "oi")
		assert.Equal(t, msgUnsafe, reply.Text)
		assert.Zero(t, calls)
	})

	t.Run("provider error hides detail", func(t *testing.T) {
		t.Parallel()
		o := newOrch(t, scripted{fn: func(ai.Request) (*ai.Response, error) {
			return nil, errors.New("NOTA_CLINICA_SIGILOSA")
		}})
		reply := o.converseOK(context.Background(), &session{}, selfschedule.Identity{}, "oi")
		assert.Equal(t, msgUnsafe, reply.Text)
		assert.NotContains(t, reply.Text, "NOTA_CLINICA_SIGILOSA")
	})

	t.Run("nil response", func(t *testing.T) {
		t.Parallel()
		o := newOrch(t, scripted{fn: func(ai.Request) (*ai.Response, error) {
			return nil, nil
		}})
		reply := o.converseOK(context.Background(), &session{}, selfschedule.Identity{}, "oi")
		assert.Equal(t, msgUnsafe, reply.Text)
	})
}

func TestConfirmExpiresBeforeCallingSchedule(t *testing.T) {
	t.Parallel()
	exp := time.Date(2030, 1, 2, 15, 0, 0, 0, time.UTC)
	id := uuid.MustParse("77777777-7777-7777-7777-777777777777")
	o := newOrch(t, scripted{fn: func(ai.Request) (*ai.Response, error) {
		t.Fatal("modelo não entra na confirmação")
		return nil, nil
	}}, WithClock(func() time.Time { return exp }))
	sess := &session{pending: &selfschedule.Proposal{ConfirmationID: id, ExpiresAt: exp, Summary: "Agendar."}}
	reply := o.confirmOK(context.Background(), sess, selfschedule.Identity{})
	assert.Equal(t, msgExpired, reply.Text)
	assert.Nil(t, sess.pending)

	sess.pending = &selfschedule.Proposal{ConfirmationID: id, ExpiresAt: exp, Summary: "Agendar."}
	panicked := false
	func() {
		defer func() {
			if recover() != nil {
				panicked = true
			}
		}()
		o.clock = func() time.Time { return exp.Add(-time.Nanosecond) }
		o.confirmOK(context.Background(), sess, selfschedule.Identity{})
	}()
	assert.True(t, panicked, "dentro do prazo a confirmação tem de chegar ao serviço")
}

func TestZeroIdentityDoesNotTouchSchedule(t *testing.T) {
	t.Parallel()
	o := newOrch(t, scripted{fn: func(ai.Request) (*ai.Response, error) { return nil, nil }})
	sess := &session{}
	res, prop, snap, failed := o.run(context.Background(), sess, selfschedule.Identity{}, ai.ToolCall{
		ID: "s", Name: toolListSlots, Arguments: []byte(`{"days":7}`),
	})
	assert.True(t, failed)
	assert.Nil(t, prop)
	assert.False(t, snap.ok)
	assert.True(t, res.IsError)
	assert.Contains(t, res.Content, "not_allowed")

	res, _, _, failed = o.run(context.Background(), sess, selfschedule.Identity{}, ai.ToolCall{
		ID: "p", Name: toolProposeSchedule, Arguments: []byte(`{"starts_at":"amanha","patient_id":"x"}`),
	})
	assert.True(t, failed)
	assert.Contains(t, res.Content, "invalid_arguments")
	assert.NotContains(t, res.Content, "amanha")
	assert.NotContains(t, res.Content, "patient_id")
}

func TestFailureBudgetStopsTheBatch(t *testing.T) {
	t.Parallel()
	kept := &selfschedule.Proposal{Summary: "manter", ExpiresAt: time.Now().Add(time.Hour)}
	o := newOrch(t, scripted{fn: func(ai.Request) (*ai.Response, error) {
		return &ai.Response{StopReason: ai.StopToolUse, ToolCalls: []ai.ToolCall{
			{ID: "a", Name: "confirm", Arguments: []byte(`{}`)},
			{ID: "b", Name: "confirm", Arguments: []byte(`{}`)},
		}}, nil
	}}, WithLimits(Limits{MaxFailures: 1, MaxActions: 10, MaxIterations: 2}))
	sess := &session{pending: kept}
	reply := o.converseOK(context.Background(), sess, selfschedule.Identity{}, "oi")
	assert.Equal(t, msgUnsafe, reply.Text)
	assert.Same(t, kept, sess.pending)
	last := sess.messages[len(sess.messages)-1]
	require.Len(t, last.ToolResults, 2)
	assert.Contains(t, last.ToolResults[0].Content, "not_allowed")
	assert.Equal(t, "b", last.ToolResults[1].CallID)
	assert.Contains(t, last.ToolResults[1].Content, "Limite de ações")
	assert.NotContains(t, last.ToolResults[1].Content, "not_allowed")
}

func TestAssistantHistoryKeepsOnlyRealContent(t *testing.T) {
	t.Parallel()
	t.Run("text only", func(t *testing.T) {
		t.Parallel()
		var seen string
		step := 0
		sess := &session{}
		o := newOrch(t, scripted{fn: func(req ai.Request) (*ai.Response, error) {
			step++
			if step == 1 {
				return &ai.Response{Text: "MODELO_INTERNO", StopReason: ai.StopEndTurn}, nil
			}
			for _, m := range req.Messages {
				if m.Role == ai.RoleAssistant {
					seen = m.Text
				}
			}
			return &ai.Response{StopReason: ai.StopEndTurn}, nil
		}})
		reply := o.converseOK(context.Background(), sess, selfschedule.Identity{}, "oi")
		assert.Equal(t, msgHelp, reply.Text)
		assert.NotContains(t, reply.Text, "MODELO_INTERNO")
		o.converseOK(context.Background(), sess, selfschedule.Identity{}, "de novo")
		assert.Equal(t, "MODELO_INTERNO", seen)
	})

	t.Run("state only", func(t *testing.T) {
		t.Parallel()
		buf := []byte("opaque-signature")
		var state []byte
		step := 0
		sess := &session{}
		o := newOrch(t, scripted{fn: func(req ai.Request) (*ai.Response, error) {
			step++
			if step == 1 {
				return &ai.Response{StopReason: ai.StopEndTurn, ProviderState: buf}, nil
			}
			for _, m := range req.Messages {
				if m.Role == ai.RoleAssistant {
					state = append([]byte(nil), m.ProviderState...)
				}
			}
			return &ai.Response{StopReason: ai.StopEndTurn}, nil
		}})
		o.converseOK(context.Background(), sess, selfschedule.Identity{}, "oi")
		copy(buf, bytes.Repeat([]byte("X"), len(buf)))
		o.converseOK(context.Background(), sess, selfschedule.Identity{}, "de novo")
		assert.Equal(t, "opaque-signature", string(state))
	})

	t.Run("empty assistant is dropped", func(t *testing.T) {
		t.Parallel()
		sess := &session{}
		o := newOrch(t, scripted{fn: func(ai.Request) (*ai.Response, error) {
			return &ai.Response{StopReason: ai.StopEndTurn}, nil
		}})
		o.converseOK(context.Background(), sess, selfschedule.Identity{}, "oi")
		require.Len(t, sess.messages, 1)
		assert.Equal(t, ai.RoleUser, sess.messages[0].Role)
	})

	t.Run("tool arguments are copied", func(t *testing.T) {
		t.Parallel()
		args := []byte(`{"days":7}`)
		calls := []ai.ToolCall{{ID: "a", Name: "confirm", Arguments: args}}
		var seen ai.ToolCall
		var have bool
		step := 0
		sess := &session{}
		o := newOrch(t, scripted{fn: func(req ai.Request) (*ai.Response, error) {
			step++
			if step == 1 {
				return &ai.Response{StopReason: ai.StopToolUse, ToolCalls: calls}, nil
			}
			for _, m := range req.Messages {
				if m.Role == ai.RoleAssistant && len(m.ToolCalls) > 0 {
					seen = m.ToolCalls[0]
					have = true
				}
			}
			return &ai.Response{Text: "fim", StopReason: ai.StopEndTurn}, nil
		}}, WithLimits(Limits{MaxIterations: 1, MaxFailures: 5, MaxActions: 5}))
		o.converseOK(context.Background(), sess, selfschedule.Identity{}, "oi")
		calls[0].Name = "tampered"
		args[0] = 'X'
		o.converseOK(context.Background(), sess, selfschedule.Identity{}, "de novo")
		require.True(t, have)
		assert.Equal(t, "confirm", seen.Name)
		assert.Equal(t, `{"days":7}`, string(seen.Arguments))
	})
}

func TestConfirmReplyDoesNotLeak(t *testing.T) {
	t.Parallel()
	o := newOrch(t, scripted{fn: func(ai.Request) (*ai.Response, error) { return nil, nil }})
	start := time.Date(2030, 3, 8, 15, 0, 0, 0, time.UTC)
	ok := o.confirmReply(context.Background(), selfschedule.Result{
		Operation:   selfschedule.OpSchedule,
		Appointment: selfschedule.AppointmentView{DentistName: "Dra. Ficção", StartsAt: start},
	}, nil)
	assert.Contains(t, ok.Text, "Consulta agendada")
	assert.Contains(t, ok.Text, "Dra. Ficção")

	used := o.confirmReply(context.Background(), selfschedule.Result{}, selfschedule.ErrConfirmationUsed)
	assert.Contains(t, used.Text, "já foi usada")
	hidden := o.confirmReply(context.Background(), selfschedule.Result{Operation: selfschedule.OpSchedule}, errors.New("NOTA_CLINICA_SIGILOSA"))
	assert.NotContains(t, hidden.Text, "NOTA_CLINICA")
	assert.NotContains(t, hidden.Text, "Consulta agendada")
}

func TestProviderCode(t *testing.T) {
	t.Parallel()
	assert.Equal(t, ai.ErrInvalidResponse.Error(), providerCode(&ai.Error{Kind: ai.ErrInvalidResponse}))
	assert.Equal(t, "failed", providerCode(&ai.Error{}))
	assert.Equal(t, "failed", providerCode(errors.New("NOTA_CLINICA_SIGILOSA")))
	assert.Equal(t, "failed", providerCode(nil))
}

func TestFinishKeepsUnrelatedProposal(t *testing.T) {
	t.Parallel()
	now := time.Date(2030, 5, 1, 12, 0, 0, 0, time.UTC)
	o := newOrch(t, scripted{fn: func(ai.Request) (*ai.Response, error) { return nil, nil }}, WithClock(func() time.Time { return now }))
	kept := &selfschedule.Proposal{Summary: "manter", ExpiresAt: now.Add(time.Minute)}
	sess := &session{pending: kept}
	reply := o.finish(sess, false, nil, readSnap{}, 0)
	assert.Equal(t, msgHelp, reply.Text)
	assert.Same(t, kept, sess.pending)

	expired := &selfschedule.Proposal{Summary: "velha", ExpiresAt: now}
	reply = o.finish(sess, false, expired, readSnap{}, 0)
	assert.Equal(t, msgHelp, reply.Text)
	assert.Nil(t, sess.pending)

	fresh := &selfschedule.Proposal{
		Summary: "Agendar consulta com Dra. Ficção.", ExpiresAt: now.Add(time.Minute),
		ConfirmationID: uuid.MustParse("88888888-8888-8888-8888-888888888888"),
	}
	sess = &session{}
	reply = o.finish(sess, true, fresh, readSnap{ok: true, text: "não mostrar"}, 3)
	assert.Contains(t, reply.Text, "Agendar consulta")
	assert.Contains(t, reply.Text, "uso único")
	assert.NotContains(t, reply.Text, "não mostrar")
	assert.NotContains(t, reply.Text, fresh.ConfirmationID.String())
	assert.Same(t, fresh, sess.pending)

	read := o.finish(&session{}, true, nil, readSnap{ok: true, text: "Próxima consulta com Dra. Ficção."}, 3)
	assert.Equal(t, "Próxima consulta com Dra. Ficção.", read.Text)
}

func TestRememberedCallBudgetDoesNotExecute(t *testing.T) {
	t.Parallel()
	o := newOrch(t, scripted{fn: func(ai.Request) (*ai.Response, error) {
		return &ai.Response{StopReason: ai.StopToolUse, ToolCalls: []ai.ToolCall{
			{ID: "new-call", Name: "confirm", Arguments: []byte(`{}`)},
		}}, nil
	}}, WithLimits(Limits{MaxActions: 40, MaxFailures: 40, MaxIterations: 1}))
	sess := &session{results: map[string]ai.ToolResult{}}
	for i := range maxRememberedCalls {
		sess.results[fmt.Sprintf("old-%02d", i)] = toolOK(fmt.Sprintf("old-%02d", i), `{"status":"already_handled"}`)
	}
	reply := o.converseOK(context.Background(), sess, selfschedule.Identity{}, "oi")
	assert.Equal(t, msgUnsafe, reply.Text)
	assert.Len(t, sess.results, maxRememberedCalls)
	_, ran := sess.results["new-call"]
	assert.False(t, ran)
	last := sess.messages[len(sess.messages)-1]
	require.NotEmpty(t, last.ToolResults)
	assert.Contains(t, last.ToolResults[0].Content, "Limite de ações")
	assert.NotContains(t, last.ToolResults[0].Content, "not_allowed")

	longID := strings.Repeat("z", maxCallIDBytes+1)
	o = newOrch(t, scripted{fn: func(ai.Request) (*ai.Response, error) {
		return &ai.Response{StopReason: ai.StopToolUse, ToolCalls: []ai.ToolCall{
			{ID: longID, Name: "confirm", Arguments: []byte(`{}`)},
		}}, nil
	}}, WithLimits(Limits{MaxActions: 5, MaxFailures: 5, MaxIterations: 1}))
	fresh := &session{}
	o.converseOK(context.Background(), fresh, selfschedule.Identity{}, "oi")
	_, kept := fresh.results[longID]
	assert.False(t, kept)
	require.NotEmpty(t, fresh.messages)
	toolMsg := fresh.messages[len(fresh.messages)-1]
	require.NotEmpty(t, toolMsg.ToolResults)
	assert.Contains(t, toolMsg.ToolResults[0].Content, "invalid_arguments")
	assert.NotContains(t, toolMsg.ToolResults[0].Content, "not_allowed")
}

func TestToolResultCorrelatesCallID(t *testing.T) {
	t.Parallel()
	var got []ai.ToolResult
	o := newOrch(t, scripted{fn: func(req ai.Request) (*ai.Response, error) {
		if len(req.Messages) > 0 && req.Messages[len(req.Messages)-1].Role == ai.RoleTool {
			got = append([]ai.ToolResult(nil), req.Messages[len(req.Messages)-1].ToolResults...)
			return &ai.Response{Text: "INJECT", StopReason: ai.StopEndTurn, ProviderState: []byte("sig")}, nil
		}
		return &ai.Response{StopReason: ai.StopToolUse, ProviderState: []byte("sig"), ToolCalls: []ai.ToolCall{
			{ID: "call-1", Name: "confirm", Arguments: []byte(`{}`)},
		}}, nil
	}}, WithLimits(Limits{MaxFailures: 2, MaxIterations: 2, MaxActions: 2}))
	reply := o.converseOK(context.Background(), &session{}, selfschedule.Identity{}, "oi")
	assert.NotContains(t, reply.Text, "INJECT")
	require.Len(t, got, 1)
	assert.Equal(t, "call-1", got[0].CallID)
	assert.NotEmpty(t, got[0].Content)
	assert.True(t, got[0].IsError)
}

type scripted struct {
	fn func(ai.Request) (*ai.Response, error)
}

func (s scripted) Generate(_ context.Context, req ai.Request) (*ai.Response, error) {
	return s.fn(req)
}

type ctxProvider struct {
	fn func(context.Context, ai.Request) (*ai.Response, error)
}

func (p ctxProvider) Generate(ctx context.Context, req ai.Request) (*ai.Response, error) {
	return p.fn(ctx, req)
}

func newOrch(t *testing.T, p ai.Provider, opts ...Option) *Orchestrator {
	t.Helper()
	opts = append([]Option{WithLogger(slog.New(slog.NewTextHandler(io.Discard, nil)))}, opts...)
	o, err := New(fixed(p), selfschedule.NewService(nil, nil, nil, nil, nil, nil, nil), NewRepository(nil), opts...)
	require.NoError(t, err)
	return o
}

// fixed usa o mesmo provedor para toda clínica: os testes de lógica não
// dependem da escolha por clínica.
func fixed(p ai.Provider) ProviderSource {
	return func(context.Context, uuid.UUID) (ai.Provider, error) { return p, nil }
}
