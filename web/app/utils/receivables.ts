// Regras de tela de "A receber": textos de origem e forma, agrupamento, rodapé,
// faixas de atraso e o resumo do modal "Registrar recebimento". Funções puras.
import { centsToPriceInput } from '~/composables/useProcedures'
import { describeMethod } from '~/composables/usePayments'
import type { PaymentForm, PaymentTarget } from '~/composables/usePayments'
import { formatQuoteNumber } from '~/composables/useQuotes'
import type { PaymentMethod } from '~/types/api'
import type { Installment } from '~/types/installments'
import type {
  AgingBand, AgingBucket, Receivable, ReceivableGroups, ReceivableKind, ReceivableOrigin, ReceivableStatus,
  ReceivableStatusFilter
} from '~/types/receivables'
import { countLabel, footerByStatus, groupByStatus, monthName, percentOf } from '~/utils/finance'
import type { FinanceGroupView } from '~/utils/finance'
import { formatDate } from '~/utils/format'
import { installmentStatusText } from '~/utils/installments'

export const RECEIVABLE_STATUS_OPTIONS: { value: ReceivableStatusFilter, label: string }[] = [
  { value: 'open', label: 'Em aberto' },
  { value: 'overdue', label: 'Vencidas' },
  { value: 'paid', label: 'Recebidas' },
  { value: 'all', label: 'Todas' }
]

/**
 * Segunda linha da conta: "Orçamento #0042 · parcela 2 de 6", "Orçamento #0042 · saldo",
 * "Manutenção ortodôntica · Plano #0012" ou "Limpeza · consulta avulsa".
 */
export function originText(kind: ReceivableKind, o: ReceivableOrigin): string {
  if (kind === 'visit_charge') {
    const procedure = o.procedure_name ?? 'Consulta'
    return `${procedure} · ${o.plan_number === null ? 'consulta avulsa' : `Plano ${formatQuoteNumber(o.plan_number)}`}`
  }
  const quote = o.quote_number === null ? 'Orçamento' : `Orçamento ${formatQuoteNumber(o.quote_number)}`
  if (kind === 'quote_balance') return `${quote} · saldo`
  return `${quote} · parcela ${o.installment_number} de ${o.installment_count}`
}

/** Coluna "Forma": a prevista ou a do último pagamento ("Cartão de crédito · 3x"); "—" sem forma. */
export function methodText(r: Pick<Receivable, 'method' | 'installments'>): string {
  return r.method ? describeMethod(r.method, r.installments) : '—'
}

/** Valor da linha: o que falta receber; na conta recebida, o valor total. */
export function displayCents(r: Pick<Receivable, 'status' | 'amount_cents' | 'open_cents'>): number {
  return r.status === 'paid' ? r.amount_cents : r.open_cents
}

/**
 * Situação da linha. Na conta recebida vale o dia do pagamento ("Recebida em 12/11"): o vencimento pode ser de
 * outro mês, e é o pagamento que a põe em "Recebidas".
 */
export function receivableStatusText(r: Pick<Receivable, 'status' | 'days' | 'paid_on'>): string {
  if (r.status === 'paid' && r.paid_on) return `Recebida em ${formatDate(r.paid_on).slice(0, 5)}`
  return installmentStatusText(r.status, r.days)
}

/** Largura da barra de "Recebido": o percentual da API (passa de 100 quando entra conta atrasada) limitado a 0–100. */
export function progressWidth(percent: number): number {
  return Math.min(100, Math.max(0, percent))
}

/** Chave da linha na lista: a origem e, na parcela, o número dela. */
export function receivableKey(r: Receivable): string {
  return `${r.kind}:${r.quote_id ?? r.visit_charge_id}:${r.origin.installment_number ?? 0}`
}

export function groupReceivables(items: Receivable[], groups: ReceivableGroups): FinanceGroupView<Receivable>[] {
  return groupByStatus(items, groups, 'Recebidas')
}

/** Rodapé do cartão: "10 parcelas em aberto", "5 parcelas recebidas em novembro" e o total. `today`: `YYYY-MM-DD`. */
export function receivablesFooter(
  status: ReceivableStatusFilter, groups: ReceivableGroups, today: string
): { text: string, totalCents: number } {
  const month = monthName(today)
  return footerByStatus(status, groups, {
    noun: ['parcela', 'parcelas'],
    overdue: ['vencida', 'vencidas'],
    paid: [`recebida em ${month}`, `recebidas em ${month}`]
  })
}

/**
 * Apoio de um indicador do resumo: "4 parcelas · 3 pacientes", "1 parcela · 1 paciente".
 * Sem `patients`, só a quantidade ("2 parcelas"). Sem contas: "Nenhuma parcela".
 */
export function indicatorHint(count: number, patients?: number): string {
  if (count === 0) return 'Nenhuma parcela'
  const accounts = countLabel(count, 'parcela', 'parcelas')
  return patients === undefined ? accounts : `${accounts} · ${countLabel(patients, 'paciente', 'pacientes')}`
}

/** Nome do CSV baixado: `contas-a-receber-2026-11-13.csv`. */
export function receivablesCsvName(today: string): string {
  return `contas-a-receber-${today}.csv`
}

const BAND_LABEL: Record<AgingBand, string> = {
  '1_30': '1 a 30 dias',
  '31_60': '31 a 60 dias',
  '61_90': '61 a 90 dias',
  'over_90': 'Mais de 90 dias'
}

export interface AgingRow {
  band: AgingBand
  label: string
  /** "3 parcelas" ou "Nenhuma parcela". */
  countText: string
  totalCents: number
  /** Largura da barra: proporcional à maior faixa. */
  percent: number
  /** A primeira faixa é âmbar; as demais, vermelhas. */
  role: 'warning' | 'danger'
}

/** Linhas do painel "Atraso por faixa", na ordem que a API manda. */
export function agingRows(aging: AgingBucket[]): AgingRow[] {
  const max = Math.max(0, ...aging.map(b => b.total_cents))
  return aging.map(b => ({
    band: b.band,
    label: BAND_LABEL[b.band],
    countText: b.count === 0 ? 'Nenhuma parcela' : countLabel(b.count, 'parcela', 'parcelas'),
    totalCents: b.total_cents,
    percent: percentOf(b.total_cents, max),
    role: b.band === '1_30' ? 'warning' : 'danger'
  }))
}

// --- Modal "Registrar recebimento" ---------------------------------------

/** O que o modal mostra e recebe: a conta, quanto falta e o alvo do `POST /payments`. */
export interface ReceiveSummary {
  target: PaymentTarget
  patientName: string
  origin: string
  /** `YYYY-MM-DD`. */
  dueDate: string
  status: ReceivableStatus
  days: number
  /** "Valor da parcela", "Saldo do orçamento" ou "Valor da cobrança". */
  amountLabel: string
  /** O que o valor menor deixa em aberto: "parcela" ou "conta". */
  unit: 'parcela' | 'conta'
  amountCents: number
  /** Saldo: o teto do valor a receber. */
  openCents: number
  method: PaymentMethod | null
}

const AMOUNT_LABEL: Record<ReceivableKind, string> = {
  installment: 'Valor da parcela',
  quote_balance: 'Saldo do orçamento',
  visit_charge: 'Valor da cobrança'
}

/** Resumo do modal de uma linha da lista (`r.status` em aberto). */
export function receiveSummaryOf(r: Receivable): ReceiveSummary {
  return {
    target: r.kind === 'visit_charge' ? { visitChargeId: r.visit_charge_id ?? '' } : { quoteId: r.quote_id ?? '' },
    patientName: r.patient_name,
    origin: originText(r.kind, r.origin),
    dueDate: r.due_date,
    status: r.status,
    days: r.days,
    amountLabel: AMOUNT_LABEL[r.kind],
    unit: r.kind === 'installment' ? 'parcela' : 'conta',
    amountCents: r.amount_cents,
    openCents: r.open_cents,
    method: r.method
  }
}

/**
 * Resumo do modal de uma parcela do card do orçamento. O pagamento quita a
 * parcela mais antiga em aberto; o saldo do orçamento (`dueCents`) é o teto.
 */
export function installmentReceiveSummary(
  quote: { id: string, number: number, patient_name: string },
  installment: Installment,
  installmentCount: number,
  dueCents: number
): ReceiveSummary {
  return {
    target: { quoteId: quote.id },
    patientName: quote.patient_name,
    origin: originText('installment', {
      quote_number: quote.number, installment_number: installment.number, installment_count: installmentCount,
      plan_number: null, procedure_name: null
    }),
    dueDate: installment.due_date,
    status: installment.status,
    days: installment.days,
    amountLabel: AMOUNT_LABEL.installment,
    unit: 'parcela',
    amountCents: installment.amount_cents,
    openCents: Math.min(installment.open_cents, dueCents),
    method: installment.method
  }
}

/** Ajuda abaixo do valor: pagar menos que o saldo não quita a conta. */
export function partialPaymentHint(unit: ReceiveSummary['unit']): string {
  return `Um valor menor que o saldo deixa o restante d${unit === 'parcela' ? 'a parcela' : 'a conta'} em aberto.`
}

/** Formulário ao abrir o modal: valor em aberto, data de hoje e a forma prevista (PIX sem previsão). */
export function receiveFormDefaults(openCents: number, method: PaymentMethod | null, today: string): PaymentForm {
  return { method: method ?? 'pix', installments: 1, amount: centsToPriceInput(openCents), paid_at: today }
}
