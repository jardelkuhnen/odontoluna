package treatmentplans

import (
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/jardelkuhnen/odontoluna/api/internal/appointments"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/br"
	"github.com/jardelkuhnen/odontoluna/api/internal/procedures"
	"github.com/jardelkuhnen/odontoluna/api/internal/quotes"
)

// newItem monta o item a partir do pedido e do procedimento do catálogo,
// que dá a descrição padrão e o preço. Os erros de campo (sem prefixo) saem
// em bad. Na manutenção, CurrentPriceCents leva o preço do catálogo, que
// vira a primeira linha do histórico.
func newItem(proc procedures.Procedure, d ItemData) (Item, map[string]string) {
	bad := map[string]string{}
	desc := proc.Name
	if v := quotes.Clean(d.Description); v != nil {
		desc = *v
	}
	tooth := quotes.Clean(d.Tooth)
	if tooth != nil && !quotes.ValidTooth(*tooth) {
		bad["tooth"] = "Dente inválido (notação FDI, ex.: 16)"
	}
	it := Item{ProcedureID: proc.ID, DentistID: d.DentistID, Type: d.Type, Description: desc, Tooth: tooth}
	switch d.Type {
	case ItemFixed:
		if d.Sessions < 1 || d.Sessions > maxSessions {
			bad["sessions"] = fmt.Sprintf("Deve estar entre 1 e %d", maxSessions)
		}
		if d.IntervalDays != 0 {
			bad["interval_days"] = "Só vale para manutenção"
		}
		total, ok := lineTotal(d.Sessions, proc.PriceCents, d.DiscountCents)
		if !ok {
			bad["discount_cents"] = "Não pode ser maior que o valor do item"
		}
		it.Sessions, it.UnitPriceCents, it.DiscountCents, it.TotalCents = d.Sessions, proc.PriceCents, d.DiscountCents, total
	case ItemMaintenance:
		if d.IntervalDays < 1 || d.IntervalDays > maxIntervalDays {
			bad["interval_days"] = fmt.Sprintf("Deve estar entre 1 e %d dias", maxIntervalDays)
		}
		if d.Sessions != 0 || d.DiscountCents != 0 {
			bad["item_type"] = "Manutenção não tem sessões previstas nem desconto"
		}
		it.IntervalDays, it.CurrentPriceCents = d.IntervalDays, proc.PriceCents
	default:
		bad["item_type"] = "Tipo inválido"
	}
	return it, bad
}

// quoteLines devolve as linhas do orçamento para os itens que ainda não
// constam de um orçamento aceito (covered). O item fixo vira uma linha com as
// sessões previstas como quantidade; a manutenção vira a linha informativa
// "<descrição>: R$ X por visita", com o preço vigente (CurrentPriceCents).
func quoteLines(items []Item, covered map[uuid.UUID]bool) []quotes.PlanLine {
	var lines []quotes.PlanLine
	for _, it := range items {
		if covered[it.ID] {
			continue
		}
		l := quotes.PlanLine{PlanItemID: it.ID, ProcedureID: it.ProcedureID, Description: it.Description, Tooth: it.Tooth}
		if it.Type == ItemMaintenance {
			l.Description = fmt.Sprintf("%s: %s por visita", it.Description, formatMoney(it.CurrentPriceCents))
			l.Quantity, l.UnitPriceCents, l.Informational = 1, it.CurrentPriceCents, true
		} else {
			l.Quantity, l.UnitPriceCents, l.DiscountCents = it.Sessions, it.UnitPriceCents, it.DiscountCents
		}
		lines = append(lines, l)
	}
	return lines
}

// formatMoney escreve centavos como "R$ 1.234,50".
func formatMoney(c br.Cents) string {
	sign := ""
	if c < 0 {
		sign, c = "-", -c
	}
	reais := fmt.Sprintf("%d", c/100)
	var groups []string
	for len(reais) > 3 {
		groups = append([]string{reais[len(reais)-3:]}, groups...)
		reais = reais[:len(reais)-3]
	}
	groups = append([]string{reais}, groups...)
	return fmt.Sprintf("%sR$ %s,%02d", sign, strings.Join(groups, "."), c%100)
}

// sessionAppointmentError confere que a consulta serve para registrar sessão
// do plano: é do mesmo paciente e está em atendimento ou concluída. Devolve a
// mensagem do campo appointment_id, ou "" se está tudo certo.
func sessionAppointmentError(planPatient, apptPatient uuid.UUID, status appointments.Status) string {
	switch {
	case planPatient != apptPatient:
		return "A consulta é de outro paciente"
	case status != appointments.StatusInTreatment && status != appointments.StatusCompleted:
		return "A consulta precisa estar em atendimento ou concluída"
	}
	return ""
}

// itemCompleted diz se o item fixo chegou às sessões previstas.
func itemCompleted(t ItemType, done, planned int32) bool {
	return t == ItemFixed && done >= planned
}

// priceStartError confere a data de início de um reajuste: não pode ser
// anterior a hoje (o que já valeu não se reescreve). Devolve a mensagem do
// campo starts_on, ou "".
func priceStartError(startsOn, today time.Time) string {
	if startsOn.Before(today) {
		return "Não pode ser anterior a hoje"
	}
	return ""
}
