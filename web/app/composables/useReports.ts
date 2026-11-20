import type { ApiResponse, ReceivedReport, RevenueByMonth } from '~/types/api'
import { todayInSaoPaulo } from '~/composables/usePatients'

/** Maior período aceito pela API (dias, inclusive). */
export const MAX_RANGE_DAYS = 366

export interface DateRange {
  from: string
  to: string
}

const DAY_MS = 24 * 60 * 60 * 1000
const ISO_DATE = /^\d{4}-\d{2}-\d{2}$/

/** `YYYY-MM-DD` → instante UTC à meia-noite; null se não for uma data real. */
function parseDay(value: string): number | null {
  if (!ISO_DATE.test(value)) return null
  const t = Date.parse(`${value}T00:00:00Z`)
  return Number.isNaN(t) || new Date(t).toISOString().slice(0, 10) !== value ? null : t
}

/** Do dia 1 do mês de hoje até hoje. */
export function defaultRange(now: Date): DateRange {
  const today = todayInSaoPaulo(now)
  return { from: `${today.slice(0, 8)}01`, to: today }
}

/** Erros apontáveis antes de enviar, com as chaves da API. */
export function rangeErrors(range: DateRange): Record<string, string> {
  const errors: Record<string, string> = {}
  const from = parseDay(range.from)
  const to = parseDay(range.to)
  if (!range.from) errors.from = 'Campo obrigatório'
  else if (from === null) errors.from = 'Data inválida'
  if (!range.to) errors.to = 'Campo obrigatório'
  else if (to === null) errors.to = 'Data inválida'
  if (from !== null && to !== null) {
    if (to < from) errors.to = 'Deve ser igual ou posterior à data inicial'
    else if ((to - from) / DAY_MS + 1 > MAX_RANGE_DAYS) {
      errors.to = `O período pode ter no máximo ${MAX_RANGE_DAYS} dias`
    }
  }
  return errors
}

/** Relatórios: só admin (AGENTS.md §7). */
export function useReports() {
  const { get } = useApi()

  return {
    received: async (range: DateRange) =>
      (await get<ApiResponse<ReceivedReport>>(`/reports/received?from=${range.from}&to=${range.to}`)).data,

    /** Receita líquida dos últimos `months` meses (2 a 12). */
    revenueByMonth: async (months: number) =>
      (await get<ApiResponse<RevenueByMonth>>(`/reports/revenue-by-month?months=${months}`)).data
  }
}
