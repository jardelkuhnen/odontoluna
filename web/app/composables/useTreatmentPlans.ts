import type {
  ApiList, ApiResponse, PlanAction, PlanCloseReason, PlanInput, PlanItem, PlanItemInput, PlanItemType, PlanKind,
  PlanSession, PlanStatus, Procedure, Role, TreatmentPlan
} from '~/types/api'
import { centsToPriceInput, parsePriceToCents } from '~/composables/useProcedures'
import { isValidTooth } from '~/composables/useQuotes'
import { formatDate } from '~/utils/format'
import type { SemanticRole } from '~/utils/semantic'

export const PLANS_PAGE_SIZE = 20

/** Criar, editar, confirmar, encerrar e lançar reajuste: admin e dentista (AGENTS.md §7). */
export const PLAN_WRITE_ROLES: Role[] = ['admin', 'dentist']

/** Registrar e desfazer sessão: a recepção também. */
export const SESSION_ROLES: Role[] = ['admin', 'dentist', 'reception']

export const MAX_SESSIONS = 60
export const MAX_INTERVAL_DAYS = 365
/** Intervalo padrão entre manutenções do plano. */
export const DEFAULT_MAINTENANCE_DAYS = 30

// --- Estados ------------------------------------------------------------

export const PLAN_STATUS_LABEL: Record<PlanStatus, string> = {
  draft: 'Rascunho',
  pending: 'Pendente',
  active: 'Ativo',
  completed: 'Concluído',
  closed: 'Encerrado'
}

export const PLAN_STATUS_ROLE: Record<PlanStatus, SemanticRole> = {
  draft: 'neutral',
  pending: 'warning',
  active: 'success',
  completed: 'info',
  closed: 'danger'
}

export const PLAN_STATUS_OPTIONS = (Object.entries(PLAN_STATUS_LABEL) as [PlanStatus, string][])
  .map(([value, label]) => ({ value, label }))

export const PLAN_KIND_LABEL: Record<PlanKind, string> = {
  general: 'Geral',
  orthodontics: 'Ortodontia'
}

export const PLAN_KIND_OPTIONS = (Object.entries(PLAN_KIND_LABEL) as [PlanKind, string][])
  .map(([value, label]) => ({ value, label }))

export const CLOSE_REASON_LABEL: Record<PlanCloseReason, string> = {
  refused: 'Recusado',
  expired: 'Expirado',
  cancelled: 'Cancelado',
  abandoned: 'Abandonado'
}

export const CLOSE_REASON_OPTIONS = (Object.entries(CLOSE_REASON_LABEL) as [PlanCloseReason, string][])
  .map(([value, label]) => ({ value, label }))

export interface PlanActionInfo {
  action: PlanAction
  label: string
  icon: string
}

const ACTIONS: Record<PlanAction, PlanActionInfo> = {
  confirm: { action: 'confirm', label: 'Gerar orçamento', icon: 'i-lucide-file-check' },
  complete: { action: 'complete', label: 'Concluir plano', icon: 'i-lucide-check-check' },
  close: { action: 'close', label: 'Encerrar', icon: 'i-lucide-circle-x' },
  reopen: { action: 'reopen', label: 'Reabrir', icon: 'i-lucide-rotate-ccw' }
}

/** Ações permitidas por estado, as mesmas da API. Pendente e ativo mudam pelo orçamento. */
const ACTIONS_BY_STATUS: Record<PlanStatus, PlanAction[]> = {
  draft: ['confirm', 'close'],
  pending: ['close'],
  active: ['complete', 'close'],
  completed: [],
  closed: ['reopen']
}

export function planActions(status: PlanStatus): PlanActionInfo[] {
  return ACTIONS_BY_STATUS[status].map(a => ACTIONS[a])
}

/** Só o rascunho aceita edição de dados e de itens. */
export function isPlanEditable(status: PlanStatus): boolean {
  return status === 'draft'
}

/** Item novo vale no rascunho e no plano ativo (que gera orçamento complementar). */
export function canAddPlanItem(status: PlanStatus): boolean {
  return status === 'draft' || status === 'active'
}

/** Sessão só em plano ativo. */
export function canRegisterSession(status: PlanStatus): boolean {
  return status === 'active'
}

/** `42` → `#0042`. */
export function formatPlanNumber(n: number): string {
  return `#${String(n).padStart(4, '0')}`
}

// --- Itens e progresso --------------------------------------------------

/** Total do que o orçamento fecha: soma dos itens fixos (a manutenção não entra). */
export function planFixedTotalCents(items: PlanItem[]): number {
  return items.reduce((sum, it) => sum + (it.item_type === 'fixed' ? it.total_cents ?? 0 : 0), 0)
}

/** `DD/MM` de um instante no fuso de São Paulo. */
function dayMonth(value: string): string {
  return formatDate(value).slice(0, 5)
}

/**
 * Progresso de um item: "3/6 sessões" no fixo; "6 manutenções, última em
 * 12/03" na manutenção.
 */
export function itemProgressLabel(it: PlanItem): string {
  if (it.item_type === 'fixed') return `${it.sessions_done}/${it.sessions ?? 0} sessões`
  if (!it.sessions_done) return 'Nenhuma manutenção ainda'
  const noun = it.sessions_done === 1 ? 'manutenção' : 'manutenções'
  const last = it.last_session_at ? `, última em ${dayMonth(it.last_session_at)}` : ''
  return `${it.sessions_done} ${noun}${last}`
}

/** "a cada 30 dias". */
export function intervalLabel(days: number): string {
  return days === 1 ? 'a cada dia' : `a cada ${days} dias`
}

// --- Formulário do plano ------------------------------------------------

export interface PlanForm {
  patient_id: string
  dentist_id: string
  title: string
  kind: PlanKind
  notes: string
  /** Dias até a próxima manutenção; digitado, então pode vir vazio. */
  maintenance_interval_days: number | null
}

export function emptyPlanForm(): PlanForm {
  return { patient_id: '', dentist_id: '', title: '', kind: 'general', notes: '', maintenance_interval_days: DEFAULT_MAINTENANCE_DAYS }
}

export function planToForm(p: TreatmentPlan): PlanForm {
  return {
    patient_id: p.patient_id, dentist_id: p.dentist_id, title: p.title, kind: p.kind, notes: p.notes ?? '',
    maintenance_interval_days: p.maintenance_interval_days
  }
}

/** Corpo da API. Supõe o formulário já validado. */
export function formToPlanInput(form: PlanForm): PlanInput {
  return {
    patient_id: form.patient_id,
    dentist_id: form.dentist_id,
    title: form.title.trim(),
    kind: form.kind,
    notes: form.notes.trim() || null,
    maintenance_interval_days: form.maintenance_interval_days ?? DEFAULT_MAINTENANCE_DAYS
  }
}

/** Erros apontáveis antes de enviar, com as chaves da API. */
export function planFormErrors(form: PlanForm): Record<string, string> {
  const errors: Record<string, string> = {}
  if (!form.patient_id) errors.patient_id = 'Escolha o paciente'
  if (!form.dentist_id) errors.dentist_id = 'Campo obrigatório'
  if (!form.title.trim()) errors.title = 'Campo obrigatório'
  const days = form.maintenance_interval_days
  if (days !== null && (!Number.isInteger(days) || days < 1 || days > MAX_INTERVAL_DAYS)) {
    errors.maintenance_interval_days = `Informe de 1 a ${MAX_INTERVAL_DAYS} dias`
  }
  return errors
}

// --- Formulário do item -------------------------------------------------

export interface PlanItemForm {
  procedure_id: string
  /** Nome do catálogo, só para exibir. */
  name: string
  item_type: PlanItemType
  description: string
  tooth: string
  /** Vazio = o dentista do plano. */
  dentist_id: string
  sessions: number
  /** Preço do catálogo (centavos), para o cálculo da linha. */
  unit_price_cents: number
  /** Desconto do item fixo digitado em reais. */
  discount: string
  interval_days: number
}

/** Procedimento escolhido → item novo (fixo, 1 sessão; manutenção a cada 30 dias). */
export function planItemFromProcedure(p: Procedure, type: PlanItemType): PlanItemForm {
  return {
    procedure_id: p.id, name: p.name, item_type: type, description: '', tooth: '', dentist_id: '',
    sessions: 1, unit_price_cents: p.price_cents, discount: '', interval_days: 30
  }
}

export function planItemToForm(it: PlanItem): PlanItemForm {
  return {
    procedure_id: it.procedure_id,
    name: it.description,
    item_type: it.item_type,
    description: it.description,
    tooth: it.tooth ?? '',
    dentist_id: it.dentist_id ?? '',
    sessions: it.sessions ?? 1,
    unit_price_cents: it.unit_price_cents ?? it.current_price_cents ?? 0,
    discount: it.discount_cents ? centsToPriceInput(it.discount_cents) : '',
    interval_days: it.interval_days ?? 30
  }
}

/** Desconto em branco é zero; texto fora do formato → null. */
export function parseItemDiscount(text: string): number | null {
  return text.trim() ? parsePriceToCents(text) : 0
}

/** Sessões × preço unitário menos o desconto (prévia; o total é da API). */
export function itemFormTotal(f: PlanItemForm): number {
  return f.sessions * f.unit_price_cents - (parseItemDiscount(f.discount) ?? 0)
}

/** Corpo da API. O que não vale para o tipo vai zerado. */
export function formToItemInput(f: PlanItemForm): PlanItemInput {
  const fixed = f.item_type === 'fixed'
  return {
    procedure_id: f.procedure_id,
    dentist_id: f.dentist_id || null,
    item_type: f.item_type,
    description: f.description.trim() || null,
    tooth: f.tooth.trim() || null,
    sessions: fixed ? f.sessions : 0,
    discount_cents: fixed ? parseItemDiscount(f.discount) ?? 0 : 0,
    interval_days: fixed ? 0 : f.interval_days
  }
}

/** Erros apontáveis antes de enviar, com as chaves da API. */
export function itemFormErrors(f: PlanItemForm): Record<string, string> {
  const errors: Record<string, string> = {}
  if (!f.procedure_id) errors.procedure_id = 'Escolha o procedimento'
  if (f.tooth.trim() && !isValidTooth(f.tooth.trim())) errors.tooth = 'Dente inválido (notação FDI, ex.: 16)'
  if (f.item_type === 'fixed') {
    const validSessions = Number.isInteger(f.sessions) && f.sessions >= 1 && f.sessions <= MAX_SESSIONS
    if (!validSessions) errors.sessions = `Entre 1 e ${MAX_SESSIONS}`
    const discount = parseItemDiscount(f.discount)
    if (discount === null) errors.discount_cents = 'Informe um valor, como 150,00'
    // Com sessões inválidas o valor bruto não faz sentido; o erro já está apontado.
    else if (validSessions && discount > f.sessions * f.unit_price_cents) {
      errors.discount_cents = 'Não pode ser maior que o valor do item'
    }
  } else if (!Number.isInteger(f.interval_days) || f.interval_days < 1 || f.interval_days > MAX_INTERVAL_DAYS) {
    errors.interval_days = `Entre 1 e ${MAX_INTERVAL_DAYS} dias`
  }
  return errors
}

// --- Reajuste da manutenção --------------------------------------------

export interface PriceForm {
  /** Valor digitado em reais. */
  price: string
  /** `YYYY-MM-DD` */
  starts_on: string
}

/** Corpo da API. Supõe o formulário já validado. */
export function formToPriceInput(f: PriceForm): { price_cents: number, starts_on: string } {
  return { price_cents: parsePriceToCents(f.price) ?? 0, starts_on: f.starts_on }
}

/** Erros apontáveis antes de enviar; `today` é `YYYY-MM-DD` (o reajuste não vai ao passado). */
export function priceFormErrors(f: PriceForm, today: string): Record<string, string> {
  const errors: Record<string, string> = {}
  const cents = parsePriceToCents(f.price)
  if (cents === null) errors.price_cents = 'Informe um valor, como 220,00'
  else if (cents <= 0) errors.price_cents = 'Deve ser maior que zero'
  if (!f.starts_on) errors.starts_on = 'Campo obrigatório'
  else if (f.starts_on < today) errors.starts_on = 'Não pode ser anterior a hoje'
  return errors
}

/** Só reajuste que ainda não começou pode ser apagado. */
export function canDeletePrice(startsOn: string, today: string): boolean {
  return startsOn > today
}

// --- Filtros da lista (sincronizados com a URL) -------------------------

export interface PlanListQuery {
  /** Vazio = todos. */
  status: PlanStatus | ''
  patientId: string
  page: number
}

type RouteQueryValue = string | null | undefined | (string | null)[]

function first(v: RouteQueryValue): string {
  return (Array.isArray(v) ? v[0] : v) ?? ''
}

/** Lê `?status=&patient_id=&page=` da URL; valor inválido vira o padrão. */
export function parsePlanListQuery(query: Record<string, RouteQueryValue>): PlanListQuery {
  const page = Number.parseInt(first(query.page), 10)
  const status = first(query.status)
  return {
    status: status in PLAN_STATUS_LABEL ? status as PlanStatus : '',
    patientId: first(query.patient_id).trim(),
    page: Number.isInteger(page) && page > 1 ? page : 1
  }
}

/** Inverso de parsePlanListQuery; omite os valores padrão. */
export function planListRouteQuery(s: PlanListQuery): Record<string, string> {
  const out: Record<string, string> = {}
  if (s.status) out.status = s.status
  if (s.patientId) out.patient_id = s.patientId
  if (s.page > 1) out.page = String(s.page)
  return out
}

// --- API ----------------------------------------------------------------

/** Planos de tratamento (`/treatment-plans`): leitura para todos; escrita conforme os papéis acima. */
export function useTreatmentPlans() {
  const { get, post, put, del } = useApi()
  const base = '/treatment-plans'

  return {
    list: (s: PlanListQuery & { pageSize?: number }, signal?: AbortSignal) =>
      get<ApiList<TreatmentPlan>>(base, {
        query: {
          status: s.status || undefined,
          patient_id: s.patientId || undefined,
          page: s.page,
          page_size: s.pageSize ?? PLANS_PAGE_SIZE
        },
        signal
      }),
    get: async (id: string) => (await get<ApiResponse<TreatmentPlan>>(`${base}/${id}`)).data,
    create: async (input: PlanInput) => (await post<ApiResponse<TreatmentPlan>>(base, input)).data,
    update: async (id: string, input: PlanInput) =>
      (await put<ApiResponse<TreatmentPlan>>(`${base}/${id}`, input)).data,
    /** `reason` é obrigatório só em `close`. */
    transition: async (id: string, action: PlanAction, reason?: PlanCloseReason) =>
      (await post<ApiResponse<TreatmentPlan>>(`${base}/${id}/${action}`, action === 'close' ? { reason } : undefined)).data,
    addItem: async (id: string, input: PlanItemInput) =>
      (await post<ApiResponse<TreatmentPlan>>(`${base}/${id}/items`, input)).data,
    updateItem: async (id: string, itemId: string, input: PlanItemInput) =>
      (await put<ApiResponse<TreatmentPlan>>(`${base}/${id}/items/${itemId}`, input)).data,
    deleteItem: (id: string, itemId: string) => del<null>(`${base}/${id}/items/${itemId}`),
    addPrice: async (id: string, itemId: string, input: { price_cents: number, starts_on: string }) =>
      (await post<ApiResponse<TreatmentPlan>>(`${base}/${id}/items/${itemId}/maintenance-prices`, input)).data,
    deletePrice: async (id: string, itemId: string, priceId: string) =>
      (await del<ApiResponse<TreatmentPlan>>(`${base}/${id}/items/${itemId}/maintenance-prices/${priceId}`)).data,
    sessions: async (id: string, appointmentId?: string) =>
      (await get<ApiResponse<PlanSession[]>>(`${base}/${id}/sessions`, {
        query: { appointment_id: appointmentId || undefined }
      })).data,
    registerSession: async (id: string, itemId: string, appointmentId: string) =>
      (await post<ApiResponse<PlanSession>>(`${base}/${id}/sessions`, { item_id: itemId, appointment_id: appointmentId })).data,
    undoSession: (id: string, sessionId: string) => del<null>(`${base}/${id}/sessions/${sessionId}`)
  }
}
