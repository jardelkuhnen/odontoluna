// PROTÓTIPO JBK-136 (descartável): dados FICTÍCIOS e fixos. Nada vem da API.
// Dinheiro em centavos (AGENTS.md §8). Não mesclar: ver docs/prototypes/jbk-136/README.md.

export interface RevenueMonth {
  /** Rótulo curto do eixo, ex.: `Out` */
  short: string
  /** Rótulo completo, ex.: `outubro/2026` */
  label: string
  /** Pagamentos recebidos menos estornos (centavos) */
  netCents: number
  /** Pagamentos recebidos (centavos) */
  grossCents: number
  /** Estornos do mês (centavos) */
  refundCents: number
  /** Mês em andamento (até 20/11) */
  partial?: boolean
}

function month(short: string, label: string, grossCents: number, refundCents: number, partial = false): RevenueMonth {
  return { short, label, grossCents, refundCents, netCents: grossCents - refundCents, partial }
}

/** Dez/2025 a Nov/2026 (Nov até o dia 20). */
export const REVENUE_MONTHS: RevenueMonth[] = [
  month('Dez', 'dezembro/2025', 4_390_000, 110_000),
  month('Jan', 'janeiro/2026', 3_720_000, 70_000),
  month('Fev', 'fevereiro/2026', 4_000_000, 90_000),
  month('Mar', 'março/2026', 4_640_000, 120_000),
  month('Abr', 'abril/2026', 4_870_000, 80_000),
  month('Mai', 'maio/2026', 5_260_000, 140_000),
  month('Jun', 'junho/2026', 5_050_000, 90_000),
  month('Jul', 'julho/2026', 5_490_000, 110_000),
  month('Ago', 'agosto/2026', 5_820_000, 110_000),
  month('Set', 'setembro/2026', 5_350_000, 110_000),
  month('Out', 'outubro/2026', 6_270_000, 150_000),
  month('Nov', 'novembro/2026 (até 20/11)', 4_470_000, 90_000, true)
]

/** Líquido de outubro até o dia 20, para comparar o mês em andamento com o mesmo período. */
export const REVENUE_PREVIOUS_SAME_PERIOD_CENTS = 3_940_000

export interface OccupancyWeek {
  /** Segunda-feira da semana, `dd/mm` */
  short: string
  label: string
  /** Horas disponíveis (horário de funcionamento × salas) */
  capacityHours: number
  /** Horas com consulta não cancelada */
  bookedHours: number
  partial?: boolean
}

export const OCCUPANCY_WEEKS: OccupancyWeek[] = [
  { short: '29/09', label: 'semana de 29/09', capacityHours: 147, bookedHours: 98 },
  { short: '06/10', label: 'semana de 06/10', capacityHours: 147, bookedHours: 104 },
  { short: '13/10', label: 'semana de 13/10', capacityHours: 147, bookedHours: 112 },
  { short: '20/10', label: 'semana de 20/10', capacityHours: 147, bookedHours: 101 },
  { short: '27/10', label: 'semana de 27/10', capacityHours: 147, bookedHours: 118 },
  { short: '03/11', label: 'semana de 03/11', capacityHours: 147, bookedHours: 109 },
  { short: '10/11', label: 'semana de 10/11', capacityHours: 147, bookedHours: 124 },
  { short: '17/11', label: 'semana de 17/11 (até quinta)', capacityHours: 108, bookedHours: 79, partial: true }
]

/** Ocupação da semana anterior no mesmo período (seg a qui), em %. */
export const OCCUPANCY_PREVIOUS_SAME_PERIOD_PCT = 78

export interface OccupancyRoom {
  name: string
  capacityHours: number
  bookedHours: number
}

/** Semana de 10/11 (fechada). */
export const OCCUPANCY_ROOMS: OccupancyRoom[] = [
  { name: 'Sala 1 · Dra. Luna', capacityHours: 49, bookedHours: 46 },
  { name: 'Sala 2 · Dr. Caio', capacityHours: 49, bookedHours: 42 },
  { name: 'Sala 3 · Ortodontia', capacityHours: 49, bookedHours: 36 }
]

export const HEATMAP_DAYS = ['Seg', 'Ter', 'Qua', 'Qui', 'Sex', 'Sáb']
export const HEATMAP_DAYS_LONG = ['segunda', 'terça', 'quarta', 'quinta', 'sexta', 'sábado']

/** Média das últimas 4 semanas, % ocupado por hora e dia. `null` = fechado (almoço, tarde de sábado). */
export const HEATMAP_HOURS: { hour: string, values: (number | null)[] }[] = [
  { hour: '08h', values: [70, 85, 60, 90, 75, 95] },
  { hour: '09h', values: [85, 95, 75, 95, 85, 100] },
  { hour: '10h', values: [90, 100, 80, 90, 70, 90] },
  { hour: '11h', values: [80, 90, 65, 75, 60, 70] },
  { hour: '12h', values: [null, null, null, null, null, null] },
  { hour: '13h', values: [55, 70, 45, 60, 40, null] },
  { hour: '14h', values: [75, 85, 70, 80, 55, null] },
  { hour: '15h', values: [85, 90, 80, 85, 65, null] },
  { hour: '16h', values: [70, 75, 60, 70, 45, null] },
  { hour: '17h', values: [40, 50, 35, 45, 25, null] }
]

/** Variação percentual de `current` sobre `previous`; `null` sem base de comparação. */
export function deltaPercent(current: number, previous: number): number | null {
  if (previous <= 0) return null
  return ((current - previous) / previous) * 100
}

export function occupancyPct(bookedHours: number, capacityHours: number): number {
  return capacityHours > 0 ? (bookedHours / capacityHours) * 100 : 0
}

/** `12,3%` com sinal explícito: `+12,3%`, `−4,0%`. */
export function formatSignedPercent(value: number, unit = '%'): string {
  const abs = new Intl.NumberFormat('pt-BR', { minimumFractionDigits: 1, maximumFractionDigits: 1 }).format(Math.abs(value))
  const sign = value > 0 ? '+' : value < 0 ? '−' : ''
  return `${sign}${abs}${unit}`
}

export function formatPct(value: number): string {
  return `${Math.round(value)}%`
}

/** Faixa 0–4 do heatmap: <25, 25–49, 50–74, 75–89, ≥90. */
export function heatBin(pct: number): 0 | 1 | 2 | 3 | 4 {
  if (pct >= 90) return 4
  if (pct >= 75) return 3
  if (pct >= 50) return 2
  if (pct >= 25) return 1
  return 0
}

export const HEAT_BIN_LABELS = ['menos de 25%', '25 a 49%', '50 a 74%', '75 a 89%', '90% ou mais']

export type ChartState = 'data' | 'loading' | 'empty'
