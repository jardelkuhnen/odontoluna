// Regras de tela do Financeiro: textos de situação, agrupamento da lista,
// rodapé e abas por papel. Funções puras; "hoje" vem da API (status e dias).
import { ApiError } from '~/composables/useApi'
import type { Role } from '~/types/api'
import type {
  Payable, PayableCategory, PayableDueFilter, PayableGroups, PayableGroupTotal, PayableStatus,
  PayableStatusFilter
} from '~/types/payables'
import { formatDate } from '~/utils/format'
import type { SemanticRole } from '~/utils/semantic'

export const PAYABLE_CATEGORY_LABEL: Record<PayableCategory, string> = {
  rent: 'Aluguel',
  payroll: 'Pessoal',
  taxes: 'Impostos',
  materials: 'Materiais',
  lab: 'Laboratório',
  utilities: 'Contas de consumo',
  other: 'Outras'
}

export const PAYABLE_CATEGORY_OPTIONS = (Object.entries(PAYABLE_CATEGORY_LABEL) as [PayableCategory, string][])
  .map(([value, label]) => ({ value, label }))

export const PAYABLE_STATUS_OPTIONS: { value: PayableStatusFilter, label: string }[] = [
  { value: 'open', label: 'Em aberto' },
  { value: 'overdue', label: 'Vencidas' },
  { value: 'paid', label: 'Pagas' },
  { value: 'all', label: 'Todas' }
]

/** Filtro de vencimento, igual em "A receber" e "A pagar". */
export const FINANCE_DUE_OPTIONS: { value: PayableDueFilter, label: string }[] = [
  { value: '7d', label: 'Próximos 7 dias' },
  { value: '30d', label: 'Próximos 30 dias' },
  { value: 'month', label: 'Este mês' },
  { value: 'all', label: 'Tudo' }
]

/** Itens do seletor de vencimento: "Vencimento: próximos 30 dias". */
export const FINANCE_DUE_ITEMS = FINANCE_DUE_OPTIONS.map(o => ({ value: o.value, label: `Vencimento: ${o.label.toLowerCase()}` }))

export const PAYABLE_RECURRENCE_OPTIONS = [
  { value: 'none', label: 'Não repetir' },
  { value: 'weekly', label: 'Toda semana' },
  { value: 'monthly', label: 'Todo mês' },
  { value: 'yearly', label: 'Todo ano' }
] as const

/** `1 conta`, `3 contas`. */
export function countLabel(count: number, singular: string, plural: string): string {
  return `${count} ${count === 1 ? singular : plural}`
}

/** `1 dia`, `3 dias`. */
function daysLabel(days: number): string {
  return countLabel(days, 'dia', 'dias')
}

/** Texto da situação: "Vencida há 3 dias", "Vence hoje", "Em 1 dia", "Paga". */
export function payableStatusText(status: PayableStatus, days: number): string {
  switch (status) {
    case 'overdue': return `Vencida há ${daysLabel(days)}`
    case 'due_today': return 'Vence hoje'
    case 'upcoming': return `Em ${daysLabel(days)}`
    case 'paid': return 'Paga'
  }
}

/** Papel de cor do selo: só a vencida leva ponto de destaque. */
export function payableStatusRole(status: PayableStatus): SemanticRole {
  switch (status) {
    case 'overdue': return 'danger'
    case 'due_today': return 'warning'
    case 'upcoming': return 'neutral'
    case 'paid': return 'success'
  }
}

/** Nome do mês de uma data `YYYY-MM-DD` (`2026-11-13` → `novembro`). */
export function monthName(date: string): string {
  const [year = 1970, month = 1] = date.split('-').map(Number)
  return new Intl.DateTimeFormat('pt-BR', { month: 'long', timeZone: 'UTC' })
    .format(new Date(Date.UTC(year, month - 1, 1)))
}

/** Percentual inteiro de `part` em `whole`, limitado a 0–100; `whole` sem valor → 0. */
export function percentOf(part: number, whole: number): number {
  if (whole <= 0 || part <= 0) return 0
  return Math.min(100, Math.round((part / whole) * 100))
}

/** Situação e grupos comuns às duas abas: a conta é a pagar ou a receber, o resto é igual. */
export type FinanceGroups = Record<PayableStatus, PayableGroupTotal>

export interface FinanceGroupView<T> {
  status: PayableStatus
  title: string
  /** Quantidade e soma do grupo inteiro (vêm do resumo), não só da página. */
  count: number
  totalCents: number
  items: T[]
}

const GROUP_ORDER: PayableStatus[] = ['overdue', 'due_today', 'upcoming', 'paid']

function groupTitle(status: PayableStatus, firstDue: string, paidLabel: string): string {
  switch (status) {
    case 'overdue': return 'Vencidas'
    case 'due_today': return `Hoje · ${formatDate(firstDue).slice(0, 5)}`
    case 'upcoming': return 'Próximos dias'
    case 'paid': return `${paidLabel} em ${monthName(firstDue)}`
  }
}

/**
 * Agrupa a página na ordem Vencidas, Hoje, Próximos dias, quitadas (`paidLabel`:
 * "Pagas" ou "Recebidas"); grupo sem linha na página não aparece.
 */
export function groupByStatus<T extends { status: PayableStatus, due_date: string }>(
  items: T[], groups: FinanceGroups, paidLabel: string
): FinanceGroupView<T>[] {
  const views: FinanceGroupView<T>[] = []
  for (const status of GROUP_ORDER) {
    const rows = items.filter(p => p.status === status)
    const first = rows[0]
    if (!first) continue
    views.push({
      status,
      title: groupTitle(status, first.due_date, paidLabel),
      count: groups[status].count,
      totalCents: groups[status].total_cents,
      items: rows
    })
  }
  return views
}

export function groupPayables(items: Payable[], groups: PayableGroups): FinanceGroupView<Payable>[] {
  return groupByStatus(items, groups, 'Pagas')
}

const FOOTER_GROUPS: Record<PayableStatusFilter, PayableStatus[]> = {
  open: ['overdue', 'due_today', 'upcoming'],
  overdue: ['overdue'],
  paid: ['paid'],
  all: GROUP_ORDER
}

/** Palavras do rodapé de cada aba: o substantivo e o que concorda com ele (singular, plural). */
export interface FooterWords {
  noun: [string, string]
  overdue: [string, string]
  paid: [string, string]
}

/** Rodapé do cartão: "7 contas em aberto" e o total, somando os grupos do filtro. */
export function footerByStatus(
  status: PayableStatusFilter, groups: FinanceGroups, words: FooterWords
): { text: string, totalCents: number } {
  const picked: PayableGroupTotal[] = FOOTER_GROUPS[status].map(s => groups[s])
  const count = picked.reduce((sum, g) => sum + g.count, 0)
  const totalCents = picked.reduce((sum, g) => sum + g.total_cents, 0)
  const plural = count === 1 ? 0 : 1
  const suffix: Record<PayableStatusFilter, string> = {
    open: ' em aberto',
    overdue: ` ${words.overdue[plural]}`,
    paid: ` ${words.paid[plural]}`,
    all: ''
  }
  return { text: `${count} ${words.noun[plural]}${suffix[status]}`, totalCents }
}

/** Rodapé de "A pagar": "7 contas em aberto", "3 contas pagas em novembro" e o total. `today`: `YYYY-MM-DD`. */
export function payablesFooter(
  status: PayableStatusFilter, groups: PayableGroups, today: string
): { text: string, totalCents: number } {
  const month = monthName(today)
  return footerByStatus(status, groups, {
    noun: ['conta', 'contas'],
    overdue: ['vencida', 'vencidas'],
    paid: [`paga em ${month}`, `pagas em ${month}`]
  })
}

export interface FinanceTab {
  value: 'receivables' | 'payables'
  label: string
  to: string
  roles: Role[]
}

const FINANCE_TABS: FinanceTab[] = [
  { value: 'receivables', label: 'A receber', to: '/finance/receivables', roles: ['admin', 'reception'] },
  { value: 'payables', label: 'A pagar', to: '/finance/payables', roles: ['admin'] }
]

/** Abas do Financeiro que o papel enxerga, na ordem de exibição. */
export function financeTabsFor(role: Role | undefined): FinanceTab[] {
  return FINANCE_TABS.filter(tab => role !== undefined && tab.roles.includes(role))
}

/** Nome do CSV baixado: `contas-a-pagar-2026-11-13.csv`. */
export function payablesCsvName(today: string): string {
  return `contas-a-pagar-${today}.csv`
}

const RECURRENCE_ADJECTIVE: Record<Payable['recurrence'], string> = {
  none: '',
  weekly: 'semanal',
  monthly: 'mensal',
  yearly: 'anual'
}

/** Segunda linha da conta: fornecedor e repetição ("Concessionária de energia · mensal"). */
export function payableSubtitle(p: Pick<Payable, 'supplier' | 'recurrence'>): string {
  return [p.supplier, RECURRENCE_ADJECTIVE[p.recurrence]].filter(Boolean).join(' · ')
}

/** Título do painel lateral: "Novembro por categoria" (`today` em `YYYY-MM-DD`). */
export function categoriesPanelTitle(today: string): string {
  const month = monthName(today)
  return `${month.charAt(0).toUpperCase()}${month.slice(1)} por categoria`
}

/** A API manda o CSV com BOM, que a leitura como texto descarta; o Excel precisa dele para ler UTF-8. */
export function withCsvBom(csv: string): string {
  return csv.startsWith('\uFEFF') ? csv : `\uFEFF${csv}`
}

/** Texto do aviso de erro: a mensagem da API quando é do usuário; senão, `fallback` (rede, 5xx, 403). */
export function friendlyError(err: unknown, fallback: string): string {
  return err instanceof ApiError && err.status !== 0 && err.status < 500 && err.status !== 403
    ? err.message
    : fallback
}
