package assist

import (
	"context"

	"github.com/jardelkuhnen/odontoluna/api/internal/selfschedule"
)

// converseOK e confirmOK rodam sem reserva (checks nil), como os testes de
// unidade sempre rodaram: sem banco.
func (o *Orchestrator) converseOK(ctx context.Context, sess *session, id selfschedule.Identity, text string) Reply {
	r, err := o.converse(ctx, sess, id, text, nil)
	if err != nil {
		panic(err)
	}
	return r
}

func (o *Orchestrator) confirmOK(ctx context.Context, sess *session, id selfschedule.Identity) Reply {
	r, err := o.confirm(ctx, sess, id, nil)
	if err != nil {
		panic(err)
	}
	return r
}
