import type { ApiResponse, PaymentMethod } from '~/types/api'
import type { Installment, InstallmentsInput } from '~/types/installments'
import { centsToPriceInput, parsePriceToCents } from '~/composables/useProcedures'
import { monthlyDueDates, splitCents } from '~/utils/installments'

/** Chave do `useAsyncData` do card de parcelas; quem muda pagamento atualiza por ela. */
export const quoteInstallmentsKey = (quoteId: string) => `quote:${quoteId}:installments`

// --- Formulário ---------------------------------------------------------

export interface InstallmentRow {
  /** `YYYY-MM-DD`. */
  due_date: string
  /** Valor digitado em reais. */
  amount: string
  method: PaymentMethod
}

export interface InstallmentsForm {
  /** Quantidade do gerador: 1 é "À vista". */
  count: number
  first_due: string
  method: PaymentMethod
  rows: InstallmentRow[]
}

/** Linhas do gerador: valores iguais (sobra na última) e vencimentos mensais. */
export function generateRows(totalCents: number, count: number, firstDue: string, method: PaymentMethod): InstallmentRow[] {
  const dates = monthlyDueDates(firstDue, count)
  return splitCents(totalCents, count).map((cents, i) => ({
    due_date: dates[i] ?? '', amount: centsToPriceInput(cents), method
  }))
}

/** Formulário novo: à vista, vence hoje, no boleto. */
export function newInstallmentsForm(totalCents: number, today: string): InstallmentsForm {
  return {
    count: 1, first_due: today, method: 'boleto', rows: generateRows(totalCents, 1, today, 'boleto')
  }
}

/** Formulário de edição: as linhas são as parcelas gravadas; o gerador reflete a primeira. */
export function editInstallmentsForm(list: Installment[]): InstallmentsForm {
  const first = list[0]
  const method = first?.method ?? 'boleto'
  return {
    count: list.length,
    first_due: first?.due_date ?? '',
    method,
    rows: list.map(i => ({ due_date: i.due_date, amount: centsToPriceInput(i.amount_cents), method: i.method ?? method }))
  }
}

/** Soma das linhas, em centavos; valor ilegível conta zero (o erro aparece ao salvar). */
export function rowsTotalCents(rows: InstallmentRow[]): number {
  return rows.reduce((sum, r) => sum + (parsePriceToCents(r.amount) ?? 0), 0)
}

/** Erros apontáveis antes de enviar, com as chaves da API (`installments[0].due_date`). */
export function installmentsFormErrors(rows: InstallmentRow[]): Record<string, string> {
  const errors: Record<string, string> = {}
  rows.forEach((row, i) => {
    const key = `installments[${i}].`
    const previous = rows[i - 1]
    if (!row.due_date) errors[`${key}due_date`] = 'Campo obrigatório'
    else if (previous?.due_date && row.due_date < previous.due_date) {
      errors[`${key}due_date`] = 'Não pode ser anterior ao vencimento da parcela anterior'
    }
    const cents = parsePriceToCents(row.amount)
    if (cents === null) errors[`${key}amount_cents`] = 'Informe um valor, como 150,00'
    else if (cents <= 0) errors[`${key}amount_cents`] = 'Deve ser maior que zero'
  })
  return errors
}

/** Corpo da API. Supõe as linhas já validadas. */
export function rowsToInput(rows: InstallmentRow[]): InstallmentsInput {
  return {
    installments: rows.map((r, i) => ({
      number: i + 1, due_date: r.due_date, amount_cents: parsePriceToCents(r.amount) ?? 0, method: r.method
    }))
  }
}

// --- API ----------------------------------------------------------------

/** Parcelas do orçamento: `/quotes/{id}/installments`. */
export function useInstallments() {
  const { get, put } = useApi()

  return {
    list: async (quoteId: string) =>
      (await get<ApiResponse<Installment[]>>(`/quotes/${quoteId}/installments`)).data,
    replace: async (quoteId: string, input: InstallmentsInput) =>
      (await put<ApiResponse<Installment[]>>(`/quotes/${quoteId}/installments`, input)).data
  }
}
