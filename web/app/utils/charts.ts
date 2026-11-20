// Dados e textos dos gráficos de receita e ocupação (JBK-136). Funções puras:
// a API manda centavos, minutos e datas ISO; aqui viram o que a tela mostra.
import type { Occupancy, OccupancyRoom, OccupancyWeek, RevenueByMonth, RevenueMonth } from '~/types/api'
import { formatMoney } from '~/utils/format'

/** Estado de um gráfico na tela. */
export type ChartStateName = 'data' | 'loading' | 'empty' | 'error'

/** Estado de um gráfico: carregando; erro (falhou ou não veio nada); vazio; ou com dados. */
export function chartState(input: { loading: boolean, failed: boolean, present: boolean, hasData: boolean }): ChartStateName {
  if (input.loading) return 'loading'
  if (input.failed || !input.present) return 'error'
  return input.hasData ? 'data' : 'empty'
}

/** Mensagem do erro da API para mostrar no gráfico; texto padrão quando vem vazia. */
export function errorMessageOf(error: unknown): string {
  return (error as { message?: string } | null | undefined)?.message || 'Tente de novo em instantes.'
}

const MONTHS_SHORT = ['Jan', 'Fev', 'Mar', 'Abr', 'Mai', 'Jun', 'Jul', 'Ago', 'Set', 'Out', 'Nov', 'Dez']
const MONTHS_LONG = [
  'janeiro', 'fevereiro', 'março', 'abril', 'maio', 'junho',
  'julho', 'agosto', 'setembro', 'outubro', 'novembro', 'dezembro'
]
const WEEKDAYS = ['domingo', 'segunda', 'terça', 'quarta', 'quinta', 'sexta', 'sábado']

const pct = new Intl.NumberFormat('pt-BR', { minimumFractionDigits: 1, maximumFractionDigits: 1 })
const compact = new Intl.NumberFormat('pt-BR', { maximumFractionDigits: 1 })

/** Variação percentual de `current` sobre `previous`; null sem base de comparação. */
export function deltaPercent(current: number, previous: number): number | null {
  if (previous <= 0) return null
  return ((current - previous) / previous) * 100
}

/** Estorno como valor negativo para exibir; zero fica zero (o Intl mostraria `-R$ 0,00` para -0). */
export function refundCents(cents: number): number {
  return cents === 0 ? 0 : -cents
}

/** `12,3%` com sinal explícito: `+12,3%`, `−4,0%` (menos tipográfico), `0,0%`. */
export function formatSignedPercent(value: number, unit = '%'): string {
  const text = pct.format(Math.abs(value))
  const rounded = Number(text.replace(',', '.'))
  const sign = rounded === 0 ? '' : value > 0 ? '+' : '−'
  return `${sign}${text}${unit}`
}

/** Minutos ocupados sobre minutos de funcionamento, em %; 0 sem funcionamento. */
export function occupancyPct(bookedMinutes: number, capacityMinutes: number): number {
  return capacityMinutes > 0 ? (bookedMinutes / capacityMinutes) * 100 : 0
}

/** `73%`, arredondado. */
export function formatPct(value: number): string {
  return `${Math.round(value)}%`
}

/** `45 min`, `2 h`, `1 h 30 min`. */
export function formatMinutes(minutes: number): string {
  const h = Math.floor(minutes / 60)
  const m = minutes % 60
  if (h === 0) return `${m} min`
  return m === 0 ? `${h} h` : `${h} h ${m} min`
}

/** Valor curto do eixo: `R$ 0`, `R$ 20 mil`, `R$ 43,8 mil`. Abaixo de R$ 1 mil, o valor inteiro. Espaços não separáveis, como o Intl, para o rótulo não quebrar. */
export function compactMoney(cents: number): string {
  if (cents === 0) return 'R$\u00a00'
  if (Math.abs(cents) < 100_000) return formatMoney(cents)
  return `R$\u00a0${compact.format(cents / 100 / 1000)}\u00a0mil`
}

/**
 * Escala do eixo de valores: passo "redondo" (1, 2 ou 5 × 10^n centavos, a
 * partir de R$ 10) que dê até 4 intervalos, e topo no múltiplo do passo que
 * cobre `maxCents`. Sem movimento (máximo <= 0), um eixo de R$ 0 a R$ 1 mil.
 */
export function axisScale(maxCents: number): { max: number, ticks: number[] } {
  let step = 100_000
  if (maxCents > 0) {
    search: for (let unit = 1000; ; unit *= 10) {
      for (const m of [1, 2, 5]) {
        if (maxCents / (m * unit) <= 4) {
          step = m * unit
          break search
        }
      }
    }
  }
  const max = Math.max(Math.ceil(maxCents / step) * step, step)
  const ticks: number[] = []
  for (let v = 0; v <= max; v += step) ticks.push(v)
  return { max, ticks }
}

function parts(iso: string): [number, number, number] {
  const [y = 0, m = 1, d = 1] = iso.split('-').map(Number)
  return [y, m, d]
}

/** `2026-11` → `novembro/2026`. */
export function monthLong(month: string): string {
  const [y, m] = parts(month)
  return `${MONTHS_LONG[m - 1]}/${y}`
}

/** `2026-11-20` → `20/11`. */
export function dayMonth(iso: string): string {
  const [, m, d] = parts(iso)
  return `${String(d).padStart(2, '0')}/${String(m).padStart(2, '0')}`
}

/** `2026-11-19` → `quinta`. */
export function weekdayName(iso: string): string {
  const [y, m, d] = parts(iso)
  return WEEKDAYS[new Date(Date.UTC(y, m - 1, d)).getUTCDay()]!
}

// --- receita por mês -------------------------------------------------------

export interface ChartMonth {
  key: string
  /** Rótulo do eixo: `Nov` */
  short: string
  /** `novembro/2026` ou `novembro/2026 (até 20/11)` */
  label: string
  netCents: number
  receivedCents: number
  refundedCents: number
  partial: boolean
}

export function toChartMonths(revenue: RevenueByMonth): ChartMonth[] {
  return revenue.months.map((m: RevenueMonth) => ({
    key: m.month,
    short: MONTHS_SHORT[parts(m.month)[1] - 1]!,
    label: m.partial ? `${monthLong(m.month)} (até ${dayMonth(revenue.through)})` : monthLong(m.month),
    netCents: m.net_cents,
    receivedCents: m.received_cents,
    refundedCents: m.refunded_cents,
    partial: m.partial
  }))
}

/** Há algum recebimento ou estorno no período? */
export function hasRevenue(months: ChartMonth[]): boolean {
  return months.some(m => m.receivedCents !== 0 || m.refundedCents !== 0)
}

export interface Delta {
  value: number | null
  /** Com o que se compara, para o texto "vs. …". */
  base: string
}

/**
 * Variação da receita líquida do mês `index` sobre o anterior. O mês em
 * andamento compara com o mesmo período do mês anterior (a base vem da API),
 * nunca com o mês fechado.
 */
export function monthDelta(months: ChartMonth[], index: number, revenue: RevenueByMonth): Delta {
  const month = months[index]
  if (!month) return { value: null, base: '' }
  if (month.partial) {
    const { month: prev, through_day: day, net_cents: base } = revenue.comparison
    return { value: deltaPercent(month.netCents, base), base: `1 a ${day} de ${monthLong(prev).split('/')[0]}` }
  }
  const prev = months[index - 1]
  return prev ? { value: deltaPercent(month.netCents, prev.netCents), base: prev.label } : { value: null, base: '' }
}

// --- ocupação ---------------------------------------------------------------

export interface ChartWeek {
  key: string
  /** Rótulo do eixo: `17/11` */
  short: string
  /** `semana de 17/11` ou `semana de 17/11 (até quinta)` */
  label: string
  capacityMinutes: number
  bookedMinutes: number
  partial: boolean
}

export function toChartWeeks(occupancy: Occupancy): ChartWeek[] {
  return occupancy.weeks.map((w: OccupancyWeek) => ({
    key: w.start,
    short: dayMonth(w.start),
    label: w.partial
      ? `semana de ${dayMonth(w.start)} (até ${weekdayName(occupancy.through)})`
      : `semana de ${dayMonth(w.start)}`,
    capacityMinutes: w.capacity_minutes,
    bookedMinutes: w.booked_minutes,
    partial: w.partial
  }))
}

/** Sem horário de funcionamento ou sem salas não há o que medir. */
export function hasCapacity(weeks: ChartWeek[]): boolean {
  return weeks.some(w => w.capacityMinutes > 0)
}

export interface OccupancyHeadline {
  /** A semana mais recente (a em andamento, se houver). */
  current: ChartWeek
  /** Ocupação dela, em %. */
  pct: number
  /** Pontos percentuais sobre a semana anterior inteira; null sem base. */
  deltaPp: number | null
}

/**
 * Número de destaque da ocupação. A ocupação é uma razão, então a semana em
 * andamento se compara com a anterior inteira em pontos percentuais.
 */
export function occupancyHeadline(weeks: ChartWeek[]): OccupancyHeadline | null {
  const current = weeks.at(-1)
  if (!current) return null
  const pct = occupancyPct(current.bookedMinutes, current.capacityMinutes)
  const prev = weeks.at(-2)
  const deltaPp = prev && prev.capacityMinutes > 0 ? pct - occupancyPct(prev.bookedMinutes, prev.capacityMinutes) : null
  return { current, pct, deltaPp }
}

// --- textos das sparklines (leitor de tela) -----------------------------------

/** Resumo da sparkline de receita: o gráfico em si fica escondido do leitor de tela. */
export function revenueSparkLabel(months: ChartMonth[]): string {
  const first = months[0]
  const last = months.at(-1)
  if (!first || !last) return ''
  const peak = months.reduce((best, m) => (m.netCents > best.netCents ? m : best), first)
  const end = peak === last ? 'o maior do período' : `pico de ${formatMoney(peak.netCents)} em ${peak.label}`
  return `Receita líquida dos últimos ${months.length} meses: de ${formatMoney(first.netCents)} em ${first.label} `
    + `a ${formatMoney(last.netCents)} em ${last.label}, com ${end}.`
}

/** Resumo da sparkline de ocupação. */
export function occupancySparkLabel(weeks: ChartWeek[]): string {
  const first = weeks[0]
  const last = weeks.at(-1)
  if (!first || !last) return ''
  const rate = (w: ChartWeek) => occupancyPct(w.bookedMinutes, w.capacityMinutes)
  const peak = weeks.reduce((best, w) => (rate(w) > rate(best) ? w : best), first)
  const end = peak === last ? 'a maior do período' : `pico de ${formatPct(rate(peak))} na ${peak.label}`
  return `Ocupação das últimas ${weeks.length} semanas: de ${formatPct(rate(first))} na ${first.label} `
    + `a ${formatPct(rate(last))} na ${last.label}, com ${end}.`
}

// --- tabelas alternativas -----------------------------------------------------

export interface TableColumn {
  key: string
  label: string
  numeric?: boolean
}

export interface ChartTable {
  caption: string
  columns: TableColumn[]
  rows: Record<string, string>[]
}

/** Tabela dos últimos `count` meses; a variação do primeiro usa o mês anterior mesmo fora da tabela. */
export function revenueTable(months: ChartMonth[], revenue: RevenueByMonth, count = months.length): ChartTable {
  const offset = Math.max(months.length - count, 0)
  return {
    caption: `Receita por mês, últimos ${months.length - offset} meses. Valores em reais, líquidos de estorno, por data de recebimento.`,
    columns: [
      { key: 'month', label: 'Mês' },
      { key: 'received', label: 'Recebido', numeric: true },
      { key: 'refunded', label: 'Estornos', numeric: true },
      { key: 'net', label: 'Receita líquida', numeric: true },
      { key: 'delta', label: 'Variação', numeric: true }
    ],
    rows: months.slice(offset).map((m, i) => {
      const delta = monthDelta(months, offset + i, revenue).value
      return {
        month: m.label,
        received: formatMoney(m.receivedCents),
        refunded: formatMoney(refundCents(m.refundedCents)),
        net: formatMoney(m.netCents),
        delta: delta === null ? '—' : formatSignedPercent(delta)
      }
    })
  }
}

export function weeksTable(weeks: ChartWeek[]): ChartTable {
  return {
    caption: 'Ocupação da agenda por semana: horas com consulta não cancelada sobre as horas de funcionamento de todas as salas.',
    columns: [
      { key: 'week', label: 'Semana' },
      { key: 'booked', label: 'Horas ocupadas', numeric: true },
      { key: 'free', label: 'Horas livres', numeric: true },
      { key: 'capacity', label: 'Capacidade', numeric: true },
      { key: 'pct', label: 'Ocupação', numeric: true }
    ],
    rows: weeks.map(w => ({
      week: w.label,
      booked: formatMinutes(w.bookedMinutes),
      free: formatMinutes(w.capacityMinutes - w.bookedMinutes),
      capacity: formatMinutes(w.capacityMinutes),
      pct: formatPct(occupancyPct(w.bookedMinutes, w.capacityMinutes))
    }))
  }
}

export function roomsTable(rooms: OccupancyRoom[], weekCount: number): ChartTable {
  return {
    caption: `Ocupação por sala nas últimas ${weekCount} semanas.`,
    columns: [
      { key: 'room', label: 'Sala' },
      { key: 'booked', label: 'Horas ocupadas', numeric: true },
      { key: 'capacity', label: 'Capacidade', numeric: true },
      { key: 'pct', label: 'Ocupação', numeric: true }
    ],
    rows: rooms.map(r => ({
      room: r.name,
      booked: formatMinutes(r.booked_minutes),
      capacity: formatMinutes(r.capacity_minutes),
      pct: formatPct(occupancyPct(r.booked_minutes, r.capacity_minutes))
    }))
  }
}
