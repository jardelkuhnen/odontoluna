import type { ApiResponse, ClinicHour } from '~/types/api'
import { minutesToTime, timeToMinutes } from '~/composables/useAppointments'

/** Dias na ordem da tela (segunda a domingo) com o `weekday` da API (0 = domingo). */
export const WEEK_DAYS = [
  { weekday: 1, label: 'Segunda-feira' },
  { weekday: 2, label: 'Terça-feira' },
  { weekday: 3, label: 'Quarta-feira' },
  { weekday: 4, label: 'Quinta-feira' },
  { weekday: 5, label: 'Sexta-feira' },
  { weekday: 6, label: 'Sábado' },
  { weekday: 0, label: 'Domingo' }
] as const

/** Faixa em minutos desde a meia-noite. */
export interface MinuteRange {
  start: number
  end: number
}

/** Dia da semana (0 = domingo) de `YYYY-MM-DD`. */
export function weekdayOf(date: string): number {
  return new Date(`${date}T00:00:00Z`).getUTCDay()
}

/**
 * Faixas abertas do dia, em ordem, com as que se encostam ou sobrepõem
 * (08–12 e 12–13) fundidas numa só. Faixa inválida é ignorada.
 */
export function openRanges(hours: ClinicHour[], weekday: number): MinuteRange[] {
  const ranges = hours
    .filter(h => h.weekday === weekday)
    .map(h => ({ start: timeToMinutes(h.opens_at), end: timeToMinutes(h.closes_at) }))
    .filter((r): r is MinuteRange => r.start !== null && r.end !== null && r.end > r.start)
    .sort((a, b) => a.start - b.start)
  const merged: MinuteRange[] = []
  for (const r of ranges) {
    const last = merged.at(-1)
    if (last && r.start <= last.end) last.end = Math.max(last.end, r.end)
    else merged.push({ ...r })
  }
  return merged
}

/**
 * Trechos fechados do dia dentro de [from, to]. Clínica sem nenhum horário
 * cadastrado não tem o que sombrear: a agenda fica toda livre.
 */
export function closedRanges(hours: ClinicHour[], weekday: number, from: number, to: number): MinuteRange[] {
  if (!hours.length) return []
  const out: MinuteRange[] = []
  let cursor = from
  for (const r of openRanges(hours, weekday)) {
    if (r.start > cursor) out.push({ start: cursor, end: Math.min(r.start, to) })
    cursor = Math.max(cursor, r.end)
    if (cursor >= to) break
  }
  if (cursor < to) out.push({ start: cursor, end: to })
  return out.filter(r => r.end > r.start)
}

/** Consulta [start, end) que não cabe inteira numa faixa aberta do dia. */
export function isOutsideHours(hours: ClinicHour[], date: string, start: number, end: number): boolean {
  if (!hours.length) return false
  return !openRanges(hours, weekdayOf(date)).some(r => start >= r.start && end <= r.end)
}

/** Aviso da agenda para uma consulta fora do horário; null quando está dentro. */
export function outsideHoursWarning(hours: ClinicHour[], date: string, start: number, end: number): string | null {
  return isOutsideHours(hours, date, start, end)
    ? `Fora do horário de funcionamento da clínica (${describeDay(hours, date)}).`
    : null
}

/** `08:00–12:00, 13:00–18:00` ou `fechada` — o horário do dia de `date`. */
function describeDay(hours: ClinicHour[], date: string): string {
  const ranges = openRanges(hours, weekdayOf(date))
  if (!ranges.length) return 'fechada nesse dia'
  return `aberta ${ranges.map(r => `${minutesToTime(r.start)}–${minutesToTime(r.end)}`).join(', ')}`
}

// --- Formulário -----------------------------------------------------------

/** Faixa em edição; horários `HH:MM` como o campo de hora entrega. */
export interface HourRangeForm {
  opens_at: string
  closes_at: string
}

/** Faixas de cada dia da semana, pela chave `weekday`. */
export type HoursForm = Record<number, HourRangeForm[]>

export function hoursToForm(hours: ClinicHour[]): HoursForm {
  const form: HoursForm = {}
  for (const { weekday } of WEEK_DAYS) {
    form[weekday] = hours
      .filter(h => h.weekday === weekday)
      .sort((a, b) => a.opens_at.localeCompare(b.opens_at))
      .map(h => ({ opens_at: h.opens_at, closes_at: h.closes_at }))
  }
  return form
}

/** Faixa sugerida ao adicionar: manhã no primeiro turno do dia, tarde nos demais. */
export function newRange(existing: HourRangeForm[]): HourRangeForm {
  return existing.length ? { opens_at: '13:00', closes_at: '18:00' } : { opens_at: '08:00', closes_at: '12:00' }
}

/** Corpo do PUT: a semana inteira, na ordem da tela; é a ordem que indexa os erros da API. */
export function formToHours(form: HoursForm): ClinicHour[] {
  return WEEK_DAYS.flatMap(({ weekday }) =>
    (form[weekday] ?? []).map(r => ({ weekday, opens_at: r.opens_at, closes_at: r.closes_at }))
  )
}

/** Chave do erro de um campo da faixa `index` do dia: `1.0.opens_at`. */
export function rangeKey(weekday: number, index: number, field: keyof HourRangeForm): string {
  return `${weekday}.${index}.${field}`
}

/** Erros do formulário, com as mesmas regras e mensagens da API. */
export function hoursFormErrors(form: HoursForm): Record<string, string> {
  const errors: Record<string, string> = {}
  for (const { weekday } of WEEK_DAYS) {
    const ranges = form[weekday] ?? []
    const parsed = ranges.map((r, i) => {
      const start = timeToMinutes(r.opens_at)
      const end = timeToMinutes(r.closes_at)
      if (start === null) errors[rangeKey(weekday, i, 'opens_at')] = 'Horário inválido'
      if (end === null) errors[rangeKey(weekday, i, 'closes_at')] = 'Horário inválido'
      else if (start !== null && end <= start) errors[rangeKey(weekday, i, 'closes_at')] = 'Deve ser depois da abertura'
      return { i, start, end }
    })
    // Em ordem de abertura, abrir antes do maior fechamento visto sobrepõe;
    // encostar (fecha 12:00, abre 12:00) pode.
    let reach = 0
    for (const r of parsed.filter(p => p.start !== null && p.end !== null).sort((a, b) => a.start! - b.start!)) {
      if (r.start! < reach) errors[rangeKey(weekday, r.i, 'opens_at')] ||= 'Sobrepõe outra faixa do mesmo dia'
      reach = Math.max(reach, r.end!)
    }
  }
  return errors
}

/** Erros da API (`hours[3].opens_at`) → chaves do formulário. */
export function apiHoursErrors(form: HoursForm, fields: Record<string, string>): Record<string, string> {
  const flat = WEEK_DAYS.flatMap(({ weekday }) => (form[weekday] ?? []).map((_, index) => ({ weekday, index })))
  const out: Record<string, string> = {}
  for (const [key, message] of Object.entries(fields)) {
    const m = /^hours\[(\d+)\]\.(opens_at|closes_at)$/.exec(key)
    const at = m ? flat[Number(m[1])] : undefined
    if (m && at) out[rangeKey(at.weekday, at.index, m[2] as keyof HourRangeForm)] = message
  }
  return out
}

// --- API ------------------------------------------------------------------

/** Horário de funcionamento (`/clinic/hours`): leitura para todos, troca da semana só admin. */
export function useClinicHours() {
  const { get, put } = useApi()

  return {
    list: async () => (await get<ApiResponse<ClinicHour[]>>('/clinic/hours')).data,
    replace: async (hours: ClinicHour[]) =>
      (await put<ApiResponse<ClinicHour[]>>('/clinic/hours', { hours })).data
  }
}
