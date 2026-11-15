import type { ApiList, ApiResponse, PaymentMethod } from '~/types/api'
import type {
  Payable, PayableAttachmentUpload, PayableCategory, PayableFilter, PayableInput, PayableRecurrence,
  PayableSummary
} from '~/types/payables'
import { documentContentType, putToStorage } from '~/composables/useDocuments'
import { amountError } from '~/composables/usePayments'
import { parsePriceToCents } from '~/composables/useProcedures'

/** Linhas por página da lista. */
export const PAYABLE_PAGE_SIZE = 50

/** Teto do valor, igual ao da API (R$ 1 bilhão). */
const MAX_AMOUNT_CENTS = 100_000_000_000

const MAX_TEXT = 200
const MAX_NOTES = 2000

/** Padrão da tela: em aberto, próximos 30 dias, todas as categorias. */
export function defaultPayableFilter(): PayableFilter {
  return { status: 'open', due: '30d', category: '', q: '' }
}

/** Query da API: categoria e busca vazias não são enviadas. */
export function filterToQuery(filter: PayableFilter): Record<string, string> {
  const q = filter.q.trim()
  return {
    status: filter.status,
    due: filter.due,
    ...(filter.category ? { category: filter.category } : {}),
    ...(q ? { q } : {})
  }
}

// --- Formulário ---------------------------------------------------------

export interface PayableForm {
  description: string
  supplier: string
  category: PayableCategory
  /** Valor digitado em reais. */
  amount: string
  due_date: string
  /** Opcional: sem forma prevista até escolher. */
  method: PaymentMethod | undefined
  recurrence: PayableRecurrence
  notes: string
}

export function emptyPayableForm(): PayableForm {
  return {
    description: '', supplier: '', category: 'other', amount: '', due_date: '',
    method: undefined, recurrence: 'none', notes: ''
  }
}

/** Erros apontáveis antes de enviar, com as chaves da API. */
export function payableFormErrors(form: PayableForm): Record<string, string> {
  const errors: Record<string, string> = {}
  const description = form.description.trim()
  if (!description) errors.description = 'Campo obrigatório'
  else if (description.length > MAX_TEXT) errors.description = 'Deve ter no máximo 200 caracteres'
  if (form.supplier.trim().length > MAX_TEXT) errors.supplier = 'Deve ter no máximo 200 caracteres'
  if (form.notes.trim().length > MAX_NOTES) errors.notes = 'Deve ter no máximo 2000 caracteres'
  const amount = amountError(form.amount, MAX_AMOUNT_CENTS, 'O valor é alto demais')
  if (amount) errors.amount_cents = amount
  if (!form.due_date) errors.due_date = 'Campo obrigatório'
  return errors
}

/** Corpo da API. Supõe o formulário já validado; texto vazio não é enviado. */
export function formToPayableInput(form: PayableForm): PayableInput {
  const supplier = form.supplier.trim()
  const notes = form.notes.trim()
  return {
    description: form.description.trim(),
    ...(supplier ? { supplier } : {}),
    category: form.category,
    amount_cents: parsePriceToCents(form.amount) ?? 0,
    due_date: form.due_date,
    ...(form.method ? { method: form.method } : {}),
    recurrence: form.recurrence,
    ...(notes ? { notes } : {})
  }
}

// --- API ----------------------------------------------------------------

/** Contas a pagar: `/payables`, resumo em `/payables/summary`, CSV em `/payables/export`. */
export function usePayables() {
  const { get, post } = useApi()

  const pay = async (id: string) => (await post<ApiResponse<Payable>>(`/payables/${id}/pay`)).data

  /** Anexo em três passos: pede a URL, envia o arquivo ao storage e confirma. */
  async function attach(id: string, file: File, onProgress: (percent: number) => void) {
    const contentType = documentContentType(file)
    if (!contentType) throw new Error('Tipo de arquivo não aceito')
    const upload = (await post<ApiResponse<PayableAttachmentUpload>>(`/payables/${id}/attachment`, {
      name: file.name, content_type: contentType, size_bytes: file.size
    })).data
    await putToStorage(upload.upload_url, file, contentType, onProgress)
    return (await post<ApiResponse<Payable>>(`/payables/${id}/attachment/confirm`)).data
  }

  return {
    list: async (filter: PayableFilter, page = 1) =>
      await get<ApiList<Payable>>('/payables', {
        query: { ...filterToQuery(filter), page, page_size: PAYABLE_PAGE_SIZE }
      }),
    summary: async (filter: PayableFilter) =>
      (await get<ApiResponse<PayableSummary>>('/payables/summary', { query: filterToQuery(filter) })).data,
    /** CSV do filtro atual, sem paginação, como texto (a API manda UTF-8 com BOM). */
    exportCsv: async (filter: PayableFilter) =>
      await get<string>('/payables/export', { query: filterToQuery(filter) }),
    pay,
    unpay: async (id: string) => (await post<ApiResponse<Payable>>(`/payables/${id}/unpay`)).data,
    attach,
    /**
     * Cria a conta e, se houver arquivo, anexa. A conta fica criada mesmo que o
     * anexo falhe; `attachmentFailed` avisa quem chamou para não recriá-la.
     */
    create: async (
      input: PayableInput, file?: File | null, onProgress: (percent: number) => void = () => {}
    ): Promise<{ payable: Payable, attachmentFailed: boolean }> => {
      const created = (await post<ApiResponse<Payable>>('/payables', input)).data
      if (!file) return { payable: created, attachmentFailed: false }
      try {
        return { payable: await attach(created.id, file, onProgress), attachmentFailed: false }
      } catch {
        return { payable: created, attachmentFailed: true }
      }
    }
  }
}
