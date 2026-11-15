// Regras de tela das parcelas do orçamento: divisão em centavos, vencimentos
// mensais, conferência da soma e textos. Funções puras.
import type { Installment, InstallmentStatus } from '~/types/installments'
import { countLabel, payableStatusRole } from '~/utils/finance'
import { formatMoney } from '~/utils/format'

/** Mesmos selos de situação da conta a pagar (JBK-129). */
export const installmentStatusRole = payableStatusRole

/** Texto da situação: "Recebida", "Vencida há 8 dias", "Vence hoje", "Em 1 dia". */
export function installmentStatusText(status: InstallmentStatus, days: number): string {
  switch (status) {
    case 'overdue': return `Vencida há ${countLabel(days, 'dia', 'dias')}`
    case 'due_today': return 'Vence hoje'
    case 'upcoming': return `Em ${countLabel(days, 'dia', 'dias')}`
    case 'paid': return 'Recebida'
  }
}

/** Divide `total` em `count` valores iguais, em centavos; a sobra vai para a última. */
export function splitCents(total: number, count: number): number[] {
  if (count < 1) return []
  const each = Math.floor(total / count)
  return Array.from({ length: count }, (_, i) => i === count - 1 ? total - each * (count - 1) : each)
}

/**
 * Soma `months` meses a uma data `YYYY-MM-DD`, mantendo o dia e limitando ao
 * último dia do mês (`2026-01-31` + 1 → `2026-02-28`). Data inválida → ''.
 */
export function addMonths(date: string, months: number): string {
  const m = /^(\d{4})-(\d{2})-(\d{2})$/.exec(date)
  if (!m) return ''
  const [year, month, day] = [Number(m[1]), Number(m[2]), Number(m[3])]
  const target = new Date(Date.UTC(year, month - 1 + months, 1))
  const lastDay = new Date(Date.UTC(target.getUTCFullYear(), target.getUTCMonth() + 1, 0)).getUTCDate()
  target.setUTCDate(Math.min(day, lastDay))
  return target.toISOString().slice(0, 10)
}

/** `count` vencimentos mensais a partir de `first`, sempre contados do primeiro (o dia 31 volta ao 31). */
export function monthlyDueDates(first: string, count: number): string[] {
  return Array.from({ length: Math.max(count, 0) }, (_, i) => addMonths(first, i))
}

export type TotalDifference
  = | { kind: 'equal' }
    | { kind: 'missing', cents: number }
    | { kind: 'excess', cents: number }

/** Compara a soma das parcelas com o total do orçamento. */
export function totalDifference(totalCents: number, sumCents: number): TotalDifference {
  if (sumCents === totalCents) return { kind: 'equal' }
  return sumCents < totalCents
    ? { kind: 'missing', cents: totalCents - sumCents }
    : { kind: 'excess', cents: sumCents - totalCents }
}

export function totalDifferenceText(diff: TotalDifference): string {
  switch (diff.kind) {
    case 'equal': return 'Igual ao total do orçamento'
    case 'missing': return `Faltam ${formatMoney(diff.cents)} para o total`
    case 'excess': return `Passou ${formatMoney(diff.cents)} do total`
  }
}

/** Valor em aberto de todas as parcelas. */
export function openCents(list: Installment[]): number {
  return list.reduce((sum, i) => sum + i.open_cents, 0)
}

/** Subtítulo do card: "6 parcelas · R$ 2.250,00 em aberto" ou "6 parcelas · quitado". */
export function installmentsSubtitle(list: Installment[]): string {
  const open = openCents(list)
  return `${countLabel(list.length, 'parcela', 'parcelas')} · ${open > 0 ? `${formatMoney(open)} em aberto` : 'quitado'}`
}

/** Índice da parcela em aberto mais antiga, a que o próximo pagamento quita; -1 se tudo foi recebido. */
export function firstOpenIndex(list: Installment[]): number {
  return list.findIndex(i => i.open_cents > 0)
}

/** Paga em parte: mostra o valor em aberto com o valor da parcela em legenda. */
export function isPartlyPaid(i: Pick<Installment, 'paid_cents' | 'open_cents'>): boolean {
  return i.paid_cents > 0 && i.open_cents > 0
}
