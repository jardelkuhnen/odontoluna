import type {
  ApiResponse, VisitCharge, VisitChargeDiscountInput, VisitChargePreviewItem, VisitChargeStatus
} from '~/types/api'
import type { SemanticRole } from '~/utils/semantic'
import { parsePriceToCents } from '~/composables/useProcedures'
import { formatMoney } from '~/utils/format'

/** Dar desconto e receber: admin e recepção; dentista só lê (AGENTS.md §7). */
export const VISIT_CHARGE_WRITE_ROLES = ['admin', 'reception'] as const

export const VISIT_CHARGE_STATUS_LABEL: Record<VisitChargeStatus, string> = {
  open: 'A receber',
  paid: 'Pago',
  courtesy: 'Cortesia',
  cancelled: 'Cancelada'
}

export const VISIT_CHARGE_STATUS_ROLE: Record<VisitChargeStatus, SemanticRole> = {
  open: 'warning',
  paid: 'success',
  courtesy: 'info',
  cancelled: 'neutral'
}

/** Linha da cobrança: o procedimento, com a origem quando é manutenção. */
export const chargeTitle = (c: Pick<VisitCharge, 'kind' | 'procedure_name'>): string =>
  c.kind === 'maintenance' ? `Manutenção · ${c.procedure_name}` : c.procedure_name

/** Situação de uma linha da prévia: coberta (plano ou orçamento #N) ou o valor a cobrar. */
export function previewLabel(i: Pick<VisitChargePreviewItem, 'covered' | 'quote_number' | 'amount_cents'>): string {
  if (i.covered === 'plan') return 'Coberto pelo plano'
  if (i.covered === 'quote') return `Coberto pelo orçamento #${i.quote_number}`
  return i.amount_cents > 0 ? `A cobrar ${formatMoney(i.amount_cents)}` : 'Sem cobrança'
}

/** Há saldo a receber? Cortesia e cancelada voltam `due_cents` zero. */
export const isReceivable = (c: Pick<VisitCharge, 'due_cents'>): boolean => c.due_cents > 0

/** Valor que ainda vale cobrar: o congelado menos o desconto. */
export const chargeNetCents = (c: Pick<VisitCharge, 'amount_cents' | 'discount_cents'>): number =>
  c.amount_cents - c.discount_cents

/** Cobranças que contam no extrato e no card: as canceladas ficam de fora. */
export const activeCharges = (list: VisitCharge[]): VisitCharge[] => list.filter(c => c.status !== 'cancelled')

/** Total a receber de todas as cobranças. */
export const totalReceivableCents = (list: VisitCharge[]): number =>
  list.reduce((sum, c) => sum + c.due_cents, 0)

export interface DiscountForm {
  /** Desconto em reais; vazio ou 0 remove o desconto. */
  amount: string
  reason: string
}

/** Desconto digitado em centavos: campo vazio é zero; texto inválido é `null`. */
const parseDiscount = (amount: string): number | null => amount.trim() === '' ? 0 : parsePriceToCents(amount)

/** Erros apontáveis antes de enviar, com as chaves da API. */
export function discountFormErrors(form: DiscountForm, amountCents: number): Record<string, string> {
  const errors: Record<string, string> = {}
  const cents = parseDiscount(form.amount)
  if (cents === null) errors.discount_cents = 'Informe um valor, como 50,00'
  else if (cents > amountCents) errors.discount_cents = 'O desconto é maior que o valor da cobrança'
  if (!form.reason.trim()) errors.reason = 'Campo obrigatório'
  return errors
}

/** Corpo da API. Supõe o formulário já validado. */
export function formToDiscountInput(form: DiscountForm): VisitChargeDiscountInput {
  return {
    discount_cents: parseDiscount(form.amount) ?? 0,
    reason: form.reason.trim()
  }
}

export interface VisitChargeQuery {
  patientId?: string
  planId?: string
  status?: VisitChargeStatus | ''
}

/** Cobranças de visita: `/visit-charges`. O pagamento é o `POST /payments` (usePayments). */
export function useVisitCharges() {
  const { get, post } = useApi()
  const base = '/visit-charges'

  return {
    list: async (q: VisitChargeQuery = {}) =>
      (await get<ApiResponse<VisitCharge[]>>(base, {
        query: { patient_id: q.patientId || undefined, plan_id: q.planId || undefined, status: q.status || undefined }
      })).data,
    /** O que concluir a consulta cobraria, linha a linha. */
    preview: async (appointmentId: string) =>
      (await get<ApiResponse<VisitChargePreviewItem[]>>(`${base}/preview`, { query: { appointment_id: appointmentId } })).data,
    get: async (id: string) => (await get<ApiResponse<VisitCharge>>(`${base}/${id}`)).data,
    discount: async (id: string, input: VisitChargeDiscountInput) =>
      (await post<ApiResponse<VisitCharge>>(`${base}/${id}/discount`, input)).data
  }
}
