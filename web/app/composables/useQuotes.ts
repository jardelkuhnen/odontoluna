import type {
  ApiList, ApiResponse, Procedure, Quote, QuoteAction, QuoteInput, QuoteItem, QuoteItemInput, QuoteStatus
} from '~/types/api'
import { centsToPriceInput, parsePriceToCents } from '~/composables/useProcedures'
import type { SemanticRole } from '~/utils/semantic'

export const QUOTES_PAGE_SIZE = 20

/** Escrita e mudança de estado: admin e dentista; recepção só lê (AGENTS.md §7). */
export const QUOTE_WRITE_ROLES = ['admin', 'dentist'] as const

// --- Estados ------------------------------------------------------------

export const QUOTE_STATUS_LABEL: Record<QuoteStatus, string> = {
  draft: 'Rascunho',
  presented: 'Apresentado',
  accepted: 'Aceito',
  rejected: 'Recusado'
}

export const QUOTE_STATUS_ROLE: Record<QuoteStatus, SemanticRole> = {
  draft: 'neutral',
  presented: 'info',
  accepted: 'success',
  rejected: 'danger'
}

export const QUOTE_STATUS_OPTIONS = (Object.entries(QUOTE_STATUS_LABEL) as [QuoteStatus, string][])
  .map(([value, label]) => ({ value, label }))

export interface QuoteActionInfo {
  action: QuoteAction
  label: string
  icon: string
}

const ACTIONS: Record<QuoteAction, QuoteActionInfo> = {
  present: { action: 'present', label: 'Apresentar', icon: 'i-lucide-presentation' },
  accept: { action: 'accept', label: 'Aceitar', icon: 'i-lucide-check' },
  reject: { action: 'reject', label: 'Recusar', icon: 'i-lucide-x' },
  reopen: { action: 'reopen', label: 'Reabrir como rascunho', icon: 'i-lucide-rotate-ccw' }
}

/** Ações permitidas por estado, as mesmas da API; orçamento aceito é imutável. */
const ACTIONS_BY_STATUS: Record<QuoteStatus, QuoteAction[]> = {
  draft: ['present'],
  presented: ['accept', 'reject', 'reopen'],
  accepted: [],
  rejected: ['reopen']
}

export function quoteActions(status: QuoteStatus): QuoteActionInfo[] {
  return ACTIONS_BY_STATUS[status].map(a => ACTIONS[a])
}

/** Só o rascunho aceita edição de dados e itens; o gerado de um plano muda pelo plano. */
export function isQuoteEditable(status: QuoteStatus, planId: string | null = null): boolean {
  return status === 'draft' && !planId
}

/** `42` → `#0042`. */
export function formatQuoteNumber(n: number): string {
  return `#${String(n).padStart(4, '0')}`
}

// --- Cálculos (espelham api/internal/quotes/model.go; a API é a fonte) ---

/** Quantidade × preço unitário menos o desconto do item. */
export function lineTotalCents(quantity: number, unitPriceCents: number, discountCents: number): number {
  return quantity * unitPriceCents - discountCents
}

/** Subtotal = soma dos itens; total = subtotal menos o desconto do orçamento. */
export function quoteTotals(lines: number[], discountCents: number): { subtotal: number, total: number } {
  const subtotal = lines.reduce((sum, v) => sum + v, 0)
  return { subtotal, total: subtotal - discountCents }
}

/** Dente na notação FDI: quadrantes 1–4 (1–8) e 5–8, decíduos (1–5). */
export function isValidTooth(s: string): boolean {
  return /^([1-4][1-8]|[5-8][1-5])$/.test(s)
}

// --- Formulário ---------------------------------------------------------

export interface QuoteItemForm {
  procedure_id: string
  /** Nome do catálogo, só para exibir. */
  name: string
  /** Texto livre; vazio usa o nome do procedimento na API. */
  description: string
  tooth: string
  quantity: number
  /** Preço do catálogo (centavos), para o cálculo da linha. */
  unit_price_cents: number
  /** Desconto do item digitado em reais. */
  discount: string
  /** Linha que só informa (manutenção do plano): não entra no subtotal. */
  informational: boolean
}

export interface QuoteForm {
  patient_id: string
  dentist_id: string
  valid_until: string
  notes: string
  /** Desconto do orçamento digitado em reais. */
  discount: string
  items: QuoteItemForm[]
}

export function itemFromProcedure(p: Procedure): QuoteItemForm {
  return {
    procedure_id: p.id, name: p.name, description: '', tooth: '', quantity: 1,
    unit_price_cents: p.price_cents, discount: '', informational: false
  }
}

export function itemToForm(it: QuoteItem): QuoteItemForm {
  // O nome do catálogo não vem na resposta; a descrição gravada o substitui.
  return {
    procedure_id: it.procedure_id,
    name: it.description,
    description: it.description,
    tooth: it.tooth ?? '',
    quantity: it.quantity,
    unit_price_cents: it.unit_price_cents,
    discount: it.discount_cents ? centsToPriceInput(it.discount_cents) : '',
    informational: it.informational
  }
}

export function quoteToForm(q: Quote): QuoteForm {
  return {
    patient_id: q.patient_id,
    dentist_id: q.dentist_id,
    valid_until: q.valid_until ?? '',
    notes: q.notes ?? '',
    discount: q.discount_cents ? centsToPriceInput(q.discount_cents) : '',
    items: (q.items ?? []).map(itemToForm)
  }
}

/** Desconto em branco é zero; texto fora do formato → null. */
export function parseDiscount(text: string): number | null {
  return text.trim() ? parsePriceToCents(text) : 0
}

export function itemFormLineTotal(it: QuoteItemForm): number {
  return lineTotalCents(it.quantity, it.unit_price_cents, parseDiscount(it.discount) ?? 0)
}

export function formTotals(form: QuoteForm): { subtotal: number, total: number } {
  return quoteTotals(
    form.items.filter(it => !it.informational).map(itemFormLineTotal),
    parseDiscount(form.discount) ?? 0
  )
}

/** Corpo da API. Supõe o formulário já validado (descontos válidos). */
export function formToQuoteInput(form: QuoteForm): QuoteInput {
  const opt = (v: string) => v.trim() || null
  return {
    patient_id: form.patient_id,
    dentist_id: form.dentist_id,
    valid_until: opt(form.valid_until),
    notes: opt(form.notes),
    discount_cents: parseDiscount(form.discount) ?? 0,
    items: form.items.map((it): QuoteItemInput => ({
      procedure_id: it.procedure_id,
      description: opt(it.description),
      tooth: opt(it.tooth),
      quantity: it.quantity,
      discount_cents: parseDiscount(it.discount) ?? 0
    }))
  }
}

/** Erros apontáveis antes de enviar, com as chaves da API (`items[0].tooth`). */
export function quoteFormErrors(form: QuoteForm): Record<string, string> {
  const errors: Record<string, string> = {}
  if (!form.dentist_id) errors.dentist_id = 'Campo obrigatório'
  const discount = parseDiscount(form.discount)
  if (discount === null) errors.discount_cents = 'Informe um valor, como 150,00'
  form.items.forEach((it, i) => {
    const itemDiscount = parseDiscount(it.discount)
    if (itemDiscount === null) errors[`items[${i}].discount_cents`] = 'Informe um valor, como 150,00'
    else if (itemDiscount > it.quantity * it.unit_price_cents) {
      errors[`items[${i}].discount_cents`] = 'Não pode ser maior que o valor do item'
    }
    if (it.tooth.trim() && !isValidTooth(it.tooth.trim())) {
      errors[`items[${i}].tooth`] = 'Dente inválido (notação FDI, ex.: 16)'
    }
    if (!Number.isInteger(it.quantity) || it.quantity < 1 || it.quantity > 999) {
      errors[`items[${i}].quantity`] = 'Entre 1 e 999'
    }
  })
  if (discount !== null && discount > formTotals(form).subtotal) {
    errors.discount_cents = 'Não pode ser maior que o subtotal'
  }
  return errors
}

// --- Filtros da lista (sincronizados com a URL) -------------------------

export interface QuoteListQuery {
  /** Vazio = todos. */
  status: QuoteStatus | ''
  patientId: string
  page: number
}

type RouteQueryValue = string | null | undefined | (string | null)[]

function first(v: RouteQueryValue): string {
  return (Array.isArray(v) ? v[0] : v) ?? ''
}

/** Lê `?status=&patient_id=&page=` da URL; valor inválido vira o padrão. */
export function parseQuoteListQuery(query: Record<string, RouteQueryValue>): QuoteListQuery {
  const page = Number.parseInt(first(query.page), 10)
  const status = first(query.status)
  return {
    status: status in QUOTE_STATUS_LABEL ? status as QuoteStatus : '',
    patientId: first(query.patient_id).trim(),
    page: Number.isInteger(page) && page > 1 ? page : 1
  }
}

/** Inverso de parseQuoteListQuery; omite os valores padrão. */
export function quoteListRouteQuery(s: QuoteListQuery): Record<string, string> {
  const out: Record<string, string> = {}
  if (s.status) out.status = s.status
  if (s.patientId) out.patient_id = s.patientId
  if (s.page > 1) out.page = String(s.page)
  return out
}

// --- API ----------------------------------------------------------------

/** Orçamentos (`/quotes`): leitura para todos, escrita só admin e dentista. */
export function useQuotes() {
  const { get, post, put } = useApi()

  return {
    list: (s: QuoteListQuery & { pageSize?: number }, signal?: AbortSignal) =>
      get<ApiList<Quote>>('/quotes', {
        query: {
          status: s.status || undefined,
          patient_id: s.patientId || undefined,
          page: s.page,
          page_size: s.pageSize ?? QUOTES_PAGE_SIZE
        },
        signal
      }),
    get: async (id: string) => (await get<ApiResponse<Quote>>(`/quotes/${id}`)).data,
    create: async (input: QuoteInput) => (await post<ApiResponse<Quote>>('/quotes', input)).data,
    update: async (id: string, input: QuoteInput) =>
      (await put<ApiResponse<Quote>>(`/quotes/${id}`, input)).data,
    /** `reason` é obrigatório só em `reject`. */
    transition: async (id: string, action: QuoteAction, reason?: string) =>
      (await post<ApiResponse<Quote>>(`/quotes/${id}/${action}`, action === 'reject' ? { reason } : undefined)).data
  }
}
