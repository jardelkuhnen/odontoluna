import type { PaymentMethod } from '~/types/api'
import type { PayableDueFilter, PayableGroups, PayableStatus, PayableStatusFilter } from '~/types/payables'

// Espelha api/internal/receivables/dto.go. Dinheiro em centavos; datas `YYYY-MM-DD`.

/** De onde vem a conta: parcela de orçamento, saldo de orçamento sem parcelas ou cobrança de visita. */
export type ReceivableKind = 'installment' | 'quote_balance' | 'visit_charge'

/** Mesma situação da conta a pagar: calculada pela API com "hoje" em America/Sao_Paulo. */
export type ReceivableStatus = PayableStatus

/** Filtro de situação da lista (`?status=`). */
export type ReceivableStatusFilter = PayableStatusFilter

/** Filtro de vencimento da lista (`?due=`). */
export type ReceivableDueFilter = PayableDueFilter

/** Faixa de atraso, da menor para a maior. */
export type AgingBand = '1_30' | '31_60' | '61_90' | 'over_90'

/** Campos da origem; os que não valem para o `kind` vêm nulos. */
export interface ReceivableOrigin {
  quote_number: number | null
  installment_number: number | null
  installment_count: number | null
  plan_number: number | null
  procedure_name: string | null
}

export interface Receivable {
  kind: ReceivableKind
  quote_id: string | null
  visit_charge_id: string | null
  patient_id: string
  patient_name: string
  origin: ReceivableOrigin
  due_date: string
  /**
   * Dia do pagamento que quitou a conta (`YYYY-MM-DD`); nulo enquanto há valor em aberto. É ele, não o
   * vencimento, que põe a conta em "Recebidas" do mês.
   */
  paid_on: string | null
  /** Prevista, ou a do último pagamento na conta recebida; nula na cobrança em aberto. */
  method: PaymentMethod | null
  /** Parcelas do cartão, na conta recebida com cartão de crédito. */
  installments: number | null
  amount_cents: number
  open_cents: number
  status: ReceivableStatus
  /** Atraso ou prazo em dias; 0 na conta quitada. */
  days: number
}

export type ReceivableGroups = PayableGroups

export interface AgingBucket {
  band: AgingBand
  count: number
  total_cents: number
}

/**
 * Os indicadores e o atraso não dependem dos filtros; `groups` segue o filtro (conjunto inteiro, não só a página).
 * `received_month_cents` é o líquido pago no mês pelo dia do pagamento (de qualquer vencimento); `planned_month_cents`,
 * o valor das contas com vencimento no mês. `received_percent` passa de 100 quando entra conta atrasada.
 * Cada indicador traz a quantidade de contas e de pacientes distintos (`*_patients`).
 */
export interface ReceivableSummary {
  overdue_count: number
  overdue_cents: number
  overdue_patients: number
  due_today_count: number
  due_today_cents: number
  due_today_patients: number
  next_7_days_count: number
  next_7_days_cents: number
  next_7_days_patients: number
  received_month_cents: number
  planned_month_cents: number
  received_percent: number
  aging: AgingBucket[]
  groups: ReceivableGroups
}

/** Filtros da lista, do resumo e da exportação. */
export interface ReceivableFilter {
  status: ReceivableStatusFilter
  due: ReceivableDueFilter
  /** '' = todos os dentistas. */
  dentist_id: string
  q: string
}
