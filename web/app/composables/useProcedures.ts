import type {
  ApiList, ApiResponse, Procedure, ProcedureCategory, ProcedureCategoryInput, ProcedureInput
} from '~/types/api'

export const PROCEDURES_PAGE_SIZE = 20

// --- Preço --------------------------------------------------------------

/** Padrão brasileiro: ponto de milhar opcional e vírgula decimal (`1.234,56`). */
const PRICE_BR = /^(\d+|\d{1,3}(\.\d{3})+)(,\d{1,2})?$/
/** Ponto decimal do teclado numérico, sem vírgula (`150.00`, `80.5`). */
const PRICE_DOT_DECIMAL = /^\d+\.\d{1,2}$/

/**
 * Preço digitado em reais → centavos. Aceita o padrão brasileiro (`150`,
 * `1.234,56`, `R$ 80,5`) e o ponto decimal sem vírgula (`150.00`, `80.5`).
 * Ponto seguido de 3 dígitos é milhar (`150.000` → R$ 150.000,00); o campo
 * formatado no blur (`<CurrencyInput>`) deixa isso visível.
 * Texto vazio ou fora do formato → null; a faixa válida é da API.
 */
export function parsePriceToCents(text: string): number | null {
  const t = text.replace(/^\s*R\$\s*/, '').trim()
  const br = PRICE_BR.test(t)
  if (!br && !PRICE_DOT_DECIMAL.test(t)) return null
  const [reais, decimals = ''] = br ? t.replace(/\./g, '').split(',') : t.split('.')
  return Number(reais) * 100 + Number(decimals.padEnd(2, '0'))
}

/** Centavos → texto do campo (`15000` → `150,00`, `123456` → `1.234,56`). */
export function centsToPriceInput(cents: number): string {
  return new Intl.NumberFormat('pt-BR', { minimumFractionDigits: 2, maximumFractionDigits: 2 })
    .format(cents / 100)
}

/**
 * Texto do campo de preço reescrito no padrão brasileiro (`150.5` → `150,50`,
 * `150.000` → `150.000,00`), para o usuário confirmar o valor entendido.
 * Texto vazio ou inválido volta como veio: a validação do formulário avisa.
 */
export function normalizePriceInput(text: string): string {
  const cents = parsePriceToCents(text)
  return cents === null ? text : centsToPriceInput(cents)
}

// --- Formulário ---------------------------------------------------------

export interface ProcedureForm {
  category_id: string
  code: string
  name: string
  description: string
  price: string
  duration_minutes: number | null
}

export const DEFAULT_DURATION_MINUTES = 30

export function emptyProcedureForm(categoryId = ''): ProcedureForm {
  return {
    category_id: categoryId,
    code: '',
    name: '',
    description: '',
    price: '',
    duration_minutes: DEFAULT_DURATION_MINUTES
  }
}

export function procedureToForm(p: Procedure): ProcedureForm {
  return {
    category_id: p.category_id,
    code: p.code ?? '',
    name: p.name,
    description: p.description ?? '',
    price: centsToPriceInput(p.price_cents),
    duration_minutes: p.duration_minutes
  }
}

/** Corpo da API: textos sem espaços nas pontas; campo vazio vira null. */
export function formToProcedureInput(form: ProcedureForm): ProcedureInput {
  const opt = (v: string) => v.trim() || null
  return {
    category_id: form.category_id,
    code: opt(form.code),
    name: form.name.trim(),
    description: opt(form.description),
    price_cents: parsePriceToCents(form.price),
    duration_minutes: form.duration_minutes
  }
}

/** `90` → `1h30`, `60` → `1h`, `45` → `45 min`. */
export function formatDuration(minutes: number): string {
  const h = Math.floor(minutes / 60)
  const m = minutes % 60
  if (!h) return `${m} min`
  return m ? `${h}h${String(m).padStart(2, '0')}` : `${h}h`
}

// --- Filtros da lista (sincronizados com a URL) -------------------------

export interface ProcedureListQuery {
  q: string
  /** Id da categoria; vazio = todas. */
  categoryId: string
  page: number
}

type RouteQueryValue = string | null | undefined | (string | null)[]

function first(v: RouteQueryValue): string {
  return (Array.isArray(v) ? v[0] : v) ?? ''
}

/** Lê `?q=&category_id=&page=` da URL; valor inválido vira o padrão. */
export function parseProcedureListQuery(query: Record<string, RouteQueryValue>): ProcedureListQuery {
  const page = Number.parseInt(first(query.page), 10)
  return {
    q: first(query.q).trim(),
    categoryId: first(query.category_id).trim(),
    page: Number.isInteger(page) && page > 1 ? page : 1
  }
}

/** Inverso de parseProcedureListQuery; omite os valores padrão. */
export function procedureListRouteQuery(s: ProcedureListQuery): Record<string, string> {
  const out: Record<string, string> = {}
  if (s.q) out.q = s.q
  if (s.categoryId) out.category_id = s.categoryId
  if (s.page > 1) out.page = String(s.page)
  return out
}

// --- API ----------------------------------------------------------------

/**
 * Catálogo da clínica (`/procedures` e `/procedure-categories`): leitura
 * para todos os papéis, escrita só admin (AGENTS.md §7).
 */
export function useProcedures() {
  const { get, post, put, del } = useApi()

  return {
    list: (s: ProcedureListQuery, signal?: AbortSignal) =>
      get<ApiList<Procedure>>('/procedures', {
        query: {
          q: s.q || undefined,
          category_id: s.categoryId || undefined,
          page: s.page,
          page_size: PROCEDURES_PAGE_SIZE
        },
        signal
      }),
    create: async (input: ProcedureInput) =>
      (await post<ApiResponse<Procedure>>('/procedures', input)).data,
    update: async (id: string, input: ProcedureInput) =>
      (await put<ApiResponse<Procedure>>(`/procedures/${id}`, input)).data,
    /** Arquiva: o procedimento sai do catálogo; orçamentos antigos não mudam. */
    archive: async (id: string) => {
      await del(`/procedures/${id}`)
    },

    listCategories: async () =>
      (await get<ApiResponse<ProcedureCategory[]>>('/procedure-categories')).data,
    createCategory: async (input: ProcedureCategoryInput) =>
      (await post<ApiResponse<ProcedureCategory>>('/procedure-categories', input)).data,
    updateCategory: async (id: string, input: ProcedureCategoryInput) =>
      (await put<ApiResponse<ProcedureCategory>>(`/procedure-categories/${id}`, input)).data,
    /** Arquiva; a API recusa (409) se ainda houver procedimentos ativos nela. */
    archiveCategory: async (id: string) => {
      await del(`/procedure-categories/${id}`)
    }
  }
}
