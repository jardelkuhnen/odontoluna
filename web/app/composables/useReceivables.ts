import type { ApiList, ApiResponse } from '~/types/api'
import type { Receivable, ReceivableFilter, ReceivableSummary } from '~/types/receivables'

/** Linhas por página da lista. */
export const RECEIVABLE_PAGE_SIZE = 50

/** Padrão da tela: em aberto, próximos 30 dias, todos os dentistas. */
export function defaultReceivableFilter(): ReceivableFilter {
  return { status: 'open', due: '30d', dentist_id: '', q: '' }
}

/** Query da API: dentista e busca vazios não são enviados. */
export function receivableFilterToQuery(filter: ReceivableFilter): Record<string, string> {
  const q = filter.q.trim()
  return {
    status: filter.status,
    due: filter.due,
    ...(filter.dentist_id ? { dentist_id: filter.dentist_id } : {}),
    ...(q ? { q } : {})
  }
}

/**
 * Contas a receber: lista em `/receivables`, resumo em `/receivables/summary`,
 * CSV em `/receivables/export`. Receber é o `POST /payments` (`usePayments`).
 * Admin e recepção (AGENTS.md §7).
 */
export function useReceivables() {
  const { get } = useApi()

  return {
    list: async (filter: ReceivableFilter, page = 1) =>
      await get<ApiList<Receivable>>('/receivables', {
        query: { ...receivableFilterToQuery(filter), page, page_size: RECEIVABLE_PAGE_SIZE }
      }),
    summary: async (filter: ReceivableFilter) =>
      (await get<ApiResponse<ReceivableSummary>>('/receivables/summary', { query: receivableFilterToQuery(filter) })).data,
    /** CSV do filtro atual, sem paginação, como texto (a API manda UTF-8 com BOM). */
    exportCsv: async (filter: ReceivableFilter) =>
      await get<string>('/receivables/export', { query: receivableFilterToQuery(filter) })
  }
}
