// Package clinichours é o horário de funcionamento semanal da clínica. Fora
// dele a agenda só avisa; não bloqueia a marcação.
package clinichours

import (
	"cmp"
	"fmt"
	"slices"
	"time"

	"github.com/jardelkuhnen/odontoluna/api/internal/platform/httpx"
)

// Range é uma faixa de funcionamento num dia da semana, no horário local da
// clínica (America/Sao_Paulo). Um dia pode ter várias faixas.
type Range struct {
	Weekday  time.Weekday  // 0 = domingo
	OpensAt  time.Duration // desde a meia-noite
	ClosesAt time.Duration
}

// validateWeek confere a semana inteira: cada faixa fecha depois de abrir e
// faixas do mesmo dia não se sobrepõem (encostar, 08–12 e 12–13, pode). Os
// erros vêm por campo, com o índice da faixa no pedido.
func validateWeek(rs []Range) error {
	fields := map[string]string{}
	for i, r := range rs {
		if r.ClosesAt <= r.OpensAt {
			fields[field(i, "closes_at")] = "Deve ser depois da abertura"
		}
	}
	if len(fields) > 0 {
		return httpx.ValidationError(fields)
	}

	// Em ordem de abertura, uma faixa sobrepõe outra do mesmo dia quando
	// abre antes do maior fechamento visto até ali naquele dia (end começa
	// em 0, então a primeira faixa nunca sobrepõe).
	idx := make([]int, len(rs))
	for i := range idx {
		idx[i] = i
	}
	slices.SortStableFunc(idx, func(a, b int) int {
		return cmp.Or(cmp.Compare(rs[a].Weekday, rs[b].Weekday), cmp.Compare(rs[a].OpensAt, rs[b].OpensAt))
	})
	var day time.Weekday
	var end time.Duration
	for _, i := range idx {
		r := rs[i]
		if r.Weekday != day {
			day, end = r.Weekday, 0
		} else if r.OpensAt < end {
			fields[field(i, "opens_at")] = "Sobrepõe outra faixa do mesmo dia"
		}
		end = max(end, r.ClosesAt)
	}
	if len(fields) > 0 {
		return httpx.ValidationError(fields)
	}
	return nil
}

func field(i int, name string) string {
	return fmt.Sprintf("hours[%d].%s", i, name)
}
