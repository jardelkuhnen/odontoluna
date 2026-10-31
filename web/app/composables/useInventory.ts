import type {
  ApiList, ApiResponse, Material, MaterialInput, MaterialUnit, MaterialUsage, Role, StockMovement,
  StockMovementKind
} from '~/types/api'

export const MATERIALS_PAGE_SIZE = 20

/** Entrada, ajuste e cadastro de material: admin e recepção (AGENTS.md §7). */
export const STOCK_WRITE_ROLES: Role[] = ['admin', 'reception']
/** Ficha técnica do procedimento: só admin, como o catálogo. */
export const SHEET_WRITE_ROLES: Role[] = ['admin']
/** Reabrir consulta concluída: admin e dentista. */
export const REOPEN_ROLES: Role[] = ['admin', 'dentist']

export const UNIT_OPTIONS: { value: MaterialUnit, label: string }[] = [
  { value: 'un', label: 'Unidade (un)' },
  { value: 'box', label: 'Caixa' },
  { value: 'ml', label: 'Mililitro (ml)' },
  { value: 'g', label: 'Grama (g)' },
  { value: 'pair', label: 'Par' }
]

export const MOVEMENT_LABEL: Record<StockMovementKind, string> = {
  purchase: 'Entrada de compra',
  consumption: 'Baixa por consulta',
  consumption_reversal: 'Estorno de baixa',
  adjustment: 'Ajuste de inventário'
}

// --- Quantidades ---------------------------------------------------------

const MINUS = '−'

/** `3` → `3`, `2.5` → `2,5`, `-2` → `−2` (sinal de menos tipográfico). */
export function formatQuantity(n: number): string {
  const text = new Intl.NumberFormat('pt-BR', { maximumFractionDigits: 3 }).format(Math.abs(n))
  return n < 0 ? `${MINUS}${text}` : text
}

/** Unidade no singular ou no plural, conforme a quantidade (`1 par`, `3 pares`). */
export function unitLabel(unit: MaterialUnit, quantity: number): string {
  const one = Math.abs(quantity) === 1
  switch (unit) {
    case 'pair': return one ? 'par' : 'pares'
    case 'box': return one ? 'caixa' : 'caixas'
    default: return unit
  }
}

/** `3 pares`, `2,5 g`. */
export function formatStock(quantity: number, unit: MaterialUnit): string {
  return `${formatQuantity(quantity)} ${unitLabel(unit, quantity)}`
}

/**
 * Texto do aviso de estoque baixo por material: `Luvas (3 pares)`. Saldo
 * negativo mostra só o número (`Elástico (−2)`), em destaque no aviso.
 */
export function lowStockLabel(m: Pick<Material, 'name' | 'balance' | 'unit'>): string {
  return m.balance < 0
    ? `${m.name} (${formatQuantity(m.balance)})`
    : `${m.name} (${formatStock(m.balance, m.unit)})`
}

/**
 * Texto digitado (`2`, `2,5`, `1.5`, `0,125`) → número com até `decimals` casas
 * (3 no estoque; 2 nos procedimentos da consulta). Vazio,
 * negativo ou fora do formato → null; zero é aceito (contagem de inventário).
 */
export function parseQuantity(text: string, decimals = 3): number | null {
  const t = text.trim()
  if (!new RegExp(`^\\d+([.,]\\d{1,${decimals}})?$`).test(t)) return null
  return Number(t.replace(',', '.'))
}

/** Número → texto do campo (`2.5` → `2,5`). */
export function quantityToInput(n: number): string {
  return String(n).replace('.', ',')
}

// --- Formulário do material ---------------------------------------------

export interface MaterialForm {
  name: string
  unit: MaterialUnit
  min_stock: string
  active: boolean
}

export function emptyMaterialForm(): MaterialForm {
  return { name: '', unit: 'un', min_stock: '0', active: true }
}

export function materialToForm(m: Material): MaterialForm {
  return { name: m.name, unit: m.unit, min_stock: quantityToInput(m.min_stock), active: m.active }
}

/** Erros por campo; vazio quando o formulário está válido. */
export function materialFormErrors(form: MaterialForm): Record<string, string> {
  const errors: Record<string, string> = {}
  if (!form.name.trim()) errors.name = 'Campo obrigatório'
  if (parseQuantity(form.min_stock) === null) errors.min_stock = 'Informe um número, como 10 ou 2,5'
  return errors
}

/** Supõe o formulário válido (materialFormErrors vazio). */
export function formToMaterialInput(form: MaterialForm): MaterialInput {
  return {
    name: form.name.trim(),
    unit: form.unit,
    min_stock: parseQuantity(form.min_stock) ?? 0,
    active: form.active
  }
}

// --- Correção da baixa na conclusão -------------------------------------

/** Linha do modal de conclusão: quantidade em texto editável. */
export interface UsageDraft {
  material_id: string
  material_name: string
  unit: MaterialUnit
  quantity: string
}

export function usageToDraft(u: MaterialUsage): UsageDraft {
  return { material_id: u.material_id, material_name: u.material_name, unit: u.unit, quantity: quantityToInput(u.quantity) }
}

/** Erro por índice da linha; vazio quando todas as quantidades são válidas e maiores que zero. */
export function usageDraftErrors(rows: UsageDraft[]): Record<number, string> {
  const errors: Record<number, string> = {}
  rows.forEach((r, i) => {
    const q = parseQuantity(r.quantity)
    if (q === null || q <= 0) errors[i] = 'Informe uma quantidade maior que zero'
  })
  return errors
}

/**
 * Correção a enviar ao concluir: null quando as linhas são as da ficha técnica
 * (a API usa a ficha); senão a lista completa, que a substitui. Lista vazia
 * é uma correção válida (concluir sem baixa).
 */
export function correctionFor(expected: MaterialUsage[], rows: UsageDraft[]): { material_id: string, quantity: number }[] | null {
  const parsed = rows.map(r => ({ material_id: r.material_id, quantity: parseQuantity(r.quantity) ?? 0 }))
  const same = parsed.length === expected.length
    && expected.every(e => parsed.some(p => p.material_id === e.material_id && p.quantity === e.quantity))
  return same ? null : parsed
}

// --- API -----------------------------------------------------------------

export interface MaterialListQuery {
  q?: string
  belowMin?: boolean
  page: number
  pageSize?: number
}

/**
 * Estoque (`/materials`, ficha técnica em `/procedures/{id}/materials`):
 * leitura para todos os papéis; escrita conforme STOCK_WRITE_ROLES e
 * SHEET_WRITE_ROLES.
 */
export function useInventory() {
  const { get, post, put } = useApi()

  return {
    list: (s: MaterialListQuery, signal?: AbortSignal) =>
      get<ApiList<Material>>('/materials', {
        query: {
          q: s.q || undefined,
          below_min: s.belowMin ? true : undefined,
          page: s.page,
          page_size: s.pageSize ?? MATERIALS_PAGE_SIZE
        },
        signal
      }),
    create: async (input: MaterialInput) =>
      (await post<ApiResponse<Material>>('/materials', input)).data,
    update: async (id: string, input: MaterialInput) =>
      (await put<ApiResponse<Material>>(`/materials/${id}`, input)).data,
    /** Entrada de compra; o custo unitário (centavos) é opcional. */
    receive: async (id: string, quantity: number, unitCostCents: number | null) =>
      (await post<ApiResponse<Material>>(`/materials/${id}/entries`, {
        quantity,
        unit_cost_cents: unitCostCents
      })).data,
    /** Ajuste de inventário: `counted` é a contagem física, a API lança a diferença. */
    adjust: async (id: string, counted: number, reason: string) =>
      (await post<ApiResponse<Material>>(`/materials/${id}/adjustments`, { counted, reason: reason.trim() })).data,
    movements: (id: string, page: number) =>
      get<ApiList<StockMovement>>(`/materials/${id}/movements`, { query: { page, page_size: 20 } }),
    procedureSheet: async (procedureId: string) =>
      (await get<ApiResponse<MaterialUsage[]>>(`/procedures/${procedureId}/materials`)).data,
    saveProcedureSheet: async (procedureId: string, items: { material_id: string, quantity: number }[]) =>
      (await put<ApiResponse<MaterialUsage[]>>(`/procedures/${procedureId}/materials`, { items })).data,
    /** Baixa que a ficha técnica prevê para a consulta. */
    expectedForAppointment: async (appointmentId: string) =>
      (await get<ApiResponse<MaterialUsage[]>>(`/appointments/${appointmentId}/materials`)).data
  }
}

// --- Aviso global de estoque baixo --------------------------------------

/** Intervalo da conferência do estoque com o app aberto. */
export const LOW_STOCK_POLL_MS = 3 * 60 * 1000

/**
 * Estado do aviso de estoque baixo, compartilhado pelo layout e pelas telas
 * que mudam o saldo (concluir e reabrir consulta). Fechar o aviso o esconde
 * só até a página recarregar; sem itens em alerta ele volta a valer.
 */
export function useLowStock() {
  const items = useState<Material[]>('low-stock:items', () => [])
  const dismissed = useState('low-stock:dismissed', () => false)
  const inventory = useInventory()

  async function refresh() {
    try {
      const res = await inventory.list({ belowMin: true, page: 1, pageSize: 100 })
      items.value = res.data
      if (!res.data.length) dismissed.value = false
    } catch {
      // Falha de rede/servidor: mantém o que já tinha; o próximo ciclo tenta de novo.
    }
  }

  return {
    items,
    dismissed,
    visible: computed(() => items.value.length > 0 && !dismissed.value),
    refresh,
    dismiss: () => {
      dismissed.value = true
    }
  }
}
