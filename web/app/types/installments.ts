// Parcelas de um orçamento aceito (GET/PUT /quotes/{id}/installments).
import type { PaymentMethod } from '~/types/api'

/** Situação da parcela em relação a hoje; "hoje" e os dias vêm da API. */
export type InstallmentStatus = 'overdue' | 'due_today' | 'upcoming' | 'paid'

export interface Installment {
  id: string
  number: number
  /** `YYYY-MM-DD`. */
  due_date: string
  amount_cents: number
  method: PaymentMethod | null
  paid_cents: number
  open_cents: number
  status: InstallmentStatus
  /** Dias de atraso (vencida) ou até o vencimento (em dia). */
  days: number
}

/** Uma parcela do corpo de PUT; os números seguem 1..n. */
export interface InstallmentInput {
  number: number
  due_date: string
  amount_cents: number
  method: PaymentMethod | null
}

export interface InstallmentsInput {
  installments: InstallmentInput[]
}
