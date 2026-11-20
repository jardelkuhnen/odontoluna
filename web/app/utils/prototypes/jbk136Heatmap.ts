// PROTÓTIPO JBK-136 (descartável, NÃO MESCLAR): heatmap de horários com dados FICTÍCIOS.
// Média das últimas 4 semanas, % ocupado por dia da semana e hora. `null` = fechado.

export const DAYS = ['Seg', 'Ter', 'Qua', 'Qui', 'Sex', 'Sáb']
export const DAYS_LONG = ['segunda', 'terça', 'quarta', 'quinta', 'sexta', 'sábado']

export const ROWS: { hour: string, values: (number | null)[] }[] = [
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

export const BIN_LABELS = ['menos de 25%', '25 a 49%', '50 a 74%', '75 a 89%', '90% ou mais']

/** Faixa 0–4: <25, 25–49, 50–74, 75–89, ≥90. */
export function heatBin(pct: number): 0 | 1 | 2 | 3 | 4 {
  if (pct >= 90) return 4
  if (pct >= 75) return 3
  if (pct >= 50) return 2
  if (pct >= 25) return 1
  return 0
}

export interface Slot {
  day: number
  hour: string
  pct: number
}

/** Horários abertos, com a ocupação de cada um. */
export function openSlots(): Slot[] {
  return ROWS.flatMap(r => r.values.flatMap((pct, day) => pct === null ? [] : [{ day, hour: r.hour, pct }]))
}

/** Os `n` horários mais vazios (empate: o mais cedo na semana). */
export function emptiest(n: number): Slot[] {
  return [...openSlots()].sort((a, b) => a.pct - b.pct || a.day - b.day).slice(0, n)
}

/** Os `n` horários mais cheios. */
export function busiest(n: number): Slot[] {
  return [...openSlots()].sort((a, b) => b.pct - a.pct || a.day - b.day).slice(0, n)
}

/** Ocupação média de cada dia, só nos horários abertos. */
export function dayAverages(): number[] {
  return DAYS.map((_, day) => {
    const vals = ROWS.map(r => r.values[day]).filter((v): v is number => v !== null)
    return Math.round(vals.reduce((a, b) => a + b, 0) / vals.length)
  })
}

export const HEATMAP_TABLE = {
  caption: 'Ocupação média por dia da semana e hora, últimas 4 semanas. "fechado" = fora do horário de funcionamento.',
  columns: [{ key: 'hour', label: 'Hora' }, ...DAYS.map((d, i) => ({ key: `d${i}`, label: d, numeric: true }))],
  rows: ROWS.map(r => ({
    hour: r.hour,
    ...Object.fromEntries(r.values.map((v, i) => [`d${i}`, v === null ? 'fechado' : `${v}%`]))
  }))
}
