import type {
  ApiResponse, Balance, Payment, PaymentInput, PaymentMethod, RefundInput, Statement
} from '~/types/api'
import { parsePriceToCents } from '~/composables/useProcedures'

/** Registrar pagamento e estornar: admin e recepção; dentista só lê (AGENTS.md §7). */
export const PAYMENT_WRITE_ROLES = ['admin', 'reception'] as const

export const PAYMENT_METHOD_LABEL: Record<PaymentMethod, string> = {
  pix: 'PIX',
  cash: 'Dinheiro',
  debit_card: 'Cartão de débito',
  credit_card: 'Cartão de crédito',
  boleto: 'Boleto',
  bank_transfer: 'Transferência'
}

export const PAYMENT_METHOD_OPTIONS = (Object.entries(PAYMENT_METHOD_LABEL) as [PaymentMethod, string][])
  .map(([value, label]) => ({ value, label }))

/** Chave do `useAsyncData` do card de pagamentos; quem muda as parcelas atualiza por ela. */
export const quotePaymentsKey = (quoteId: string) => `quote:${quoteId}:payments`

export const MAX_INSTALLMENTS = 24

export const INSTALLMENT_OPTIONS = Array.from({ length: MAX_INSTALLMENTS }, (_, i) => ({
  value: i + 1,
  label: i === 0 ? 'À vista' : `${i + 1}x`
}))

/** `Cartão de crédito · 3x`; as demais formas, só o nome. */
export function describeMethod(method: PaymentMethod, installments: number | null): string {
  const label = PAYMENT_METHOD_LABEL[method]
  return method === 'credit_card' && installments ? `${label} · ${installments}x` : label
}

/** Quanto do pagamento ainda pode ser estornado: valor menos os estornos dele. */
export function refundableCents(payment: Payment, ledger: Payment[]): number {
  if (payment.kind !== 'payment') return 0
  const refunded = ledger
    .filter(p => p.kind === 'refund' && p.refund_of_id === payment.id)
    .reduce((sum, p) => sum + p.amount_cents, 0)
  return payment.amount_cents - refunded
}

// --- Formulário ---------------------------------------------------------

export interface PaymentForm {
  method: PaymentMethod
  installments: number
  /** Valor digitado em reais. */
  amount: string
  paid_at: string
}

export interface RefundForm {
  amount: string
  reason: string
}

/** Erros apontáveis antes de enviar, com as chaves da API. `maxCents` é o teto (saldo ou estornável). */
export function amountError(text: string, maxCents: number, maxMessage: string): string | null {
  const cents = parsePriceToCents(text)
  if (cents === null) return 'Informe um valor, como 150,00'
  if (cents <= 0) return 'Deve ser maior que zero'
  if (cents > maxCents) return maxMessage
  return null
}

export function paymentFormErrors(form: PaymentForm, dueCents: number): Record<string, string> {
  const errors: Record<string, string> = {}
  const amount = amountError(form.amount, dueCents, 'O valor é maior que o saldo devedor')
  if (amount) errors.amount_cents = amount
  if (!form.paid_at) errors.paid_at = 'Campo obrigatório'
  return errors
}

export function refundFormErrors(form: RefundForm, refundable: number): Record<string, string> {
  const errors: Record<string, string> = {}
  const amount = amountError(form.amount, refundable, 'O valor é maior que o ainda estornável')
  if (amount) errors.amount_cents = amount
  if (!form.reason.trim()) errors.reason = 'Campo obrigatório'
  return errors
}

/** O que o pagamento quita: um orçamento aceito ou uma cobrança de visita. */
export type PaymentTarget = { quoteId: string } | { visitChargeId: string }

/** Corpo da API. Supõe o formulário já validado; parcelas só no crédito. */
export function formToPaymentInput(target: PaymentTarget, form: PaymentForm): PaymentInput {
  return {
    ...('quoteId' in target ? { quote_id: target.quoteId } : { visit_charge_id: target.visitChargeId }),
    method: form.method,
    installments: form.method === 'credit_card' ? form.installments : null,
    amount_cents: parsePriceToCents(form.amount) ?? 0,
    paid_at: form.paid_at
  }
}

export function formToRefundInput(form: RefundForm): RefundInput {
  return { amount_cents: parsePriceToCents(form.amount) ?? 0, reason: form.reason.trim() }
}

// --- API ----------------------------------------------------------------

/** Pagamentos: `/payments`, saldo em `/quotes/{id}/balance`, extrato em `/patients/{id}/statement`. */
export function usePayments() {
  const { get, post } = useApi()

  return {
    balance: async (quoteId: string) => (await get<ApiResponse<Balance>>(`/quotes/${quoteId}/balance`)).data,
    statement: async (patientId: string) =>
      (await get<ApiResponse<Statement>>(`/patients/${patientId}/statement`)).data,
    pay: async (input: PaymentInput) => (await post<ApiResponse<Payment>>('/payments', input)).data,
    refund: async (paymentId: string, input: RefundInput) =>
      (await post<ApiResponse<Payment>>(`/payments/${paymentId}/refund`, input)).data
  }
}
