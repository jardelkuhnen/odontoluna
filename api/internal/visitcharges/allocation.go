package visitcharges

import (
	"math"

	"github.com/google/uuid"
)

// Cobertura por orçamento avulso: um procedimento lançado à mão na consulta,
// que o paciente já tem num orçamento aceito (fora de plano), consome o saldo
// desse item do orçamento mais antigo ao mais novo e só gera cobrança pelo
// que passar do saldo. As quantidades são contadas em centésimos, como o
// banco as guarda (numeric(10,2)), para a soma não ter erro de ponto flutuante.

// hundredths converte a quantidade em centésimos.
func hundredths(q float64) int64 { return int64(math.Round(q * 100)) }

// fromHundredths é a quantidade em unidades.
func fromHundredths(h int64) float64 { return float64(h) / 100 }

// line é uma linha de procedimento da consulta ainda sem cobertura.
type line struct {
	ID, ProcedureID, CreatedBy uuid.UUID
	Hundredths                 int64
}

// balance é o saldo de um item de orçamento aceito.
type balance struct {
	QuoteItemID, QuoteID, ProcedureID uuid.UUID
	QuoteNumber                       int32
	Hundredths                        int64
}

// piece é a parte de uma linha: coberta por um item de orçamento
// (QuoteItemID preenchido) ou a cobrar.
type piece struct {
	QuoteItemID *uuid.UUID
	QuoteID     *uuid.UUID
	QuoteNumber int32
	Hundredths  int64
}

// allocate reparte cada linha entre os saldos do mesmo procedimento, na
// ordem recebida (do orçamento mais antigo ao mais novo). Devolve, por linha,
// as partes cobertas na ordem dos saldos e, por último, o que sobra a cobrar.
// Os saldos são consumidos entre as linhas; os recebidos não mudam.
func allocate(lines []line, balances []balance) [][]piece {
	left := make([]int64, len(balances))
	for i, b := range balances {
		left[i] = b.Hundredths
	}
	out := make([][]piece, len(lines))
	for li, l := range lines {
		rest := l.Hundredths
		for bi, b := range balances {
			if rest == 0 {
				break
			}
			if b.ProcedureID != l.ProcedureID || left[bi] <= 0 {
				continue
			}
			take := min(rest, left[bi])
			left[bi] -= take
			rest -= take
			out[li] = append(out[li], piece{QuoteItemID: &balances[bi].QuoteItemID, QuoteID: &balances[bi].QuoteID, QuoteNumber: b.QuoteNumber, Hundredths: take})
		}
		if rest > 0 {
			out[li] = append(out[li], piece{Hundredths: rest})
		}
	}
	return out
}
