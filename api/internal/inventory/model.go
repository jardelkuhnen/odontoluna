// Package inventory é o estoque de materiais da clínica: cadastro, ficha
// técnica dos procedimentos e o histórico de movimentações, que só recebe
// inclusões. O estoque é só aviso: o saldo pode ficar negativo e nunca trava
// uma consulta.
package inventory

import (
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/jardelkuhnen/odontoluna/api/internal/platform/httpx"
)

type Unit string

// Espelham o check de materials.unit.
const (
	UnitUnit Unit = "un"
	UnitBox  Unit = "box"
	UnitMl   Unit = "ml"
	UnitG    Unit = "g"
	UnitPair Unit = "pair"
)

type Kind string

// Espelham o check de stock_movements.kind.
const (
	KindPurchase            Kind = "purchase"
	KindConsumption         Kind = "consumption"
	KindConsumptionReversal Kind = "consumption_reversal"
	KindAdjustment          Kind = "adjustment"
)

// Material com o saldo atual (soma das movimentações). BelowMin: ativo e no
// mínimo ou abaixo dele.
type Material struct {
	ID uuid.UUID
	Data
	Balance   float64
	BelowMin  bool
	CreatedAt time.Time
	UpdatedAt time.Time
}

// Data são os campos editáveis do material.
type Data struct {
	Name     string
	Unit     Unit
	MinStock float64
	Active   bool
}

// Movement é um lançamento do histórico. Quantity tem sinal: entrada
// positiva, baixa negativa; no ajuste é a diferença lançada.
type Movement struct {
	ID            uuid.UUID
	MaterialID    uuid.UUID
	Kind          Kind
	Quantity      float64
	UnitCostCents *int64
	Reason        *string
	AppointmentID *uuid.UUID
	CreatedBy     uuid.UUID
	CreatedAt     time.Time
}

// Usage é uma quantidade de material: item da ficha técnica, baixa prevista
// ou correção informada na conclusão. Nome e unidade só vêm nas leituras.
type Usage struct {
	MaterialID   uuid.UUID
	MaterialName string
	Unit         Unit
	Quantity     float64
}

var (
	ErrMaterialNotFound = httpx.NotFound("Material não encontrado")
	ErrNameTaken        = httpx.Conflict("Já existe um material com este nome")
)

var units = []Unit{UnitUnit, UnitBox, UnitMl, UnitG, UnitPair}

func (u Unit) valid() bool {
	for _, v := range units {
		if u == v {
			return true
		}
	}
	return false
}

// maxQuantity é o maior valor de numeric(12,3) que a API aceita.
const maxQuantity = 999999999.999

// quantityError confere uma quantidade: maior que zero, com no máximo três
// casas decimais. Devolve a mensagem do campo, ou "".
func quantityError(q float64) string {
	switch {
	case q <= 0:
		return "Deve ser maior que zero"
	case q > maxQuantity:
		return "Valor muito alto"
	case !threeDecimals(q):
		return "No máximo três casas decimais"
	}
	return ""
}

// threeDecimals: a tolerância absorve o erro de ponto flutuante de valores grandes.
func threeDecimals(q float64) bool {
	return math.Abs(q*1000-math.Round(q*1000)) <= 1e-3
}

// normalize limpa e confere os campos do material.
func (d Data) normalize() (Data, error) {
	d.Name = strings.TrimSpace(d.Name)
	fields := map[string]string{}
	if d.Name == "" {
		fields["name"] = "Informe o nome"
	}
	if !d.Unit.valid() {
		fields["unit"] = "Unidade inválida"
	}
	if d.MinStock < 0 || d.MinStock > maxQuantity || !threeDecimals(d.MinStock) {
		fields["min_stock"] = "Deve ser zero ou mais, com no máximo três casas decimais"
	}
	if len(fields) > 0 {
		return Data{}, httpx.ValidationError(fields)
	}
	return d, nil
}

// adjustmentDelta é a diferença entre a contagem e o saldo, a lançar no
// ajuste de inventário.
func adjustmentDelta(counted, balance float64) float64 {
	return math.Round((counted-balance)*1000) / 1000
}

// cleanReason limpa o motivo do ajuste, que é obrigatório.
func cleanReason(reason string) (string, error) {
	r := strings.TrimSpace(reason)
	if r == "" {
		return "", httpx.ValidationError(map[string]string{"reason": "Informe o motivo"})
	}
	return r, nil
}

// mergeUsages valida e soma as quantidades do mesmo material, mantendo a
// ordem da primeira aparição. field é o prefixo dos campos de erro.
func mergeUsages(field string, in []Usage) ([]Usage, error) {
	fields := map[string]string{}
	var out []Usage
	index := map[uuid.UUID]int{}
	for i, u := range in {
		if msg := quantityError(u.Quantity); msg != "" {
			fields[usageField(field, i)] = msg
			continue
		}
		if j, ok := index[u.MaterialID]; ok {
			out[j].Quantity = math.Round((out[j].Quantity+u.Quantity)*1000) / 1000
			continue
		}
		index[u.MaterialID] = len(out)
		out = append(out, Usage{MaterialID: u.MaterialID, Quantity: u.Quantity})
	}
	if len(fields) > 0 {
		return nil, httpx.ValidationError(fields)
	}
	return out, nil
}

func usageField(field string, i int) string {
	return fmt.Sprintf("%s[%d].quantity", field, i)
}

// movementFor devolve o tipo e a quantidade assinada do lançamento de uma
// baixa de quantity: negativa na baixa, positiva no estorno.
func movementFor(quantity float64, reverse bool) (Kind, float64) {
	if reverse {
		return KindConsumptionReversal, quantity
	}
	return KindConsumption, -quantity
}
