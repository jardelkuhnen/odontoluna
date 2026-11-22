import type {
  Appointment, AppointmentInput, AppointmentSchedule, AppointmentStatus, ApiList, ApiResponse, NextMaintenanceChoice, PerformedProcedure, Professional, VisitSignature
} from '~/types/api'
import { ApiError } from '~/composables/useApi'
import { formatDateTime } from '~/utils/format'

// A agenda mostra e grava horários de parede no fuso da clínica; a API
// trafega instantes em UTC (AGENTS.md §8).
const TIME_ZONE = 'America/Sao_Paulo'

export type AgendaView = 'week' | 'day'

/** Grade de 15 em 15 minutos. */
export const SLOT_MINUTES = 15
/** Duração de uma consulta criada com um clique (sem arrastar). */
export const DEFAULT_DURATION = 30
/** Horário exibido quando nenhuma consulta fica fora dele. */
export const DEFAULT_HOURS = { start: 7, end: 21 } as const

/** Cores dos dentistas na visão diária, pela ordem da lista (as do DentalPin). */
export const DENTIST_COLORS = [
  '#3B82F6', '#10B981', '#8B5CF6', '#F59E0B', '#EF4444', '#EC4899', '#06B6D4', '#84CC16'
] as const
/** Cor de quem não tem cor conhecida: neutro quente (docs/design-system.md). */
export const NEUTRAL_COLOR = '#78716C'

export const STATUS_LABEL: Record<AppointmentStatus, string> = {
  scheduled: 'Agendada',
  confirmed: 'Confirmada',
  checked_in: 'Na clínica',
  in_treatment: 'Em atendimento',
  completed: 'Concluída',
  cancelled: 'Cancelada',
  no_show: 'Faltou'
}

export const STATUS_ICON: Record<AppointmentStatus, string> = {
  scheduled: 'i-lucide-calendar',
  confirmed: 'i-lucide-check',
  checked_in: 'i-lucide-door-open',
  in_treatment: 'i-lucide-stethoscope',
  completed: 'i-lucide-check-check',
  cancelled: 'i-lucide-x',
  no_show: 'i-lucide-user-x'
}

/**
 * Consulta concluída, cancelada ou com falta: não muda mais de horário, sala
 * nem dentista (espelha `Status.Final` de api/internal/appointments).
 */
export function isFinalStatus(status: AppointmentStatus): boolean {
  return status === 'completed' || status === 'cancelled' || status === 'no_show'
}

/**
 * Próximos passos do atendimento a partir de cada status, em ordem de uso
 * (o primeiro é o principal). Espelha `transitions` de api/internal/appointments,
 * sem o cancelamento, que pede motivo e tem fluxo próprio.
 */
const NEXT_STEPS: Record<AppointmentStatus, AppointmentStatus[]> = {
  scheduled: ['confirmed', 'checked_in', 'no_show'],
  confirmed: ['checked_in', 'no_show'],
  checked_in: ['in_treatment'],
  in_treatment: ['completed'],
  completed: [],
  cancelled: [],
  no_show: []
}

export function nextSteps(status: AppointmentStatus): AppointmentStatus[] {
  return NEXT_STEPS[status]
}

/** Rótulo do botão que leva a consulta ao status. */
export const STEP_LABEL: Partial<Record<AppointmentStatus, string>> = {
  confirmed: 'Confirmar',
  checked_in: 'Paciente chegou',
  in_treatment: 'Iniciar atendimento',
  completed: 'Concluir',
  no_show: 'Marcar falta'
}

/** Selo do termo de atendimento: só a consulta concluída tem (assinada ou não). */
export function signatureState(a: Pick<Appointment, 'status' | 'signed'>): 'signed' | 'unsigned' | null {
  if (a.status !== 'completed') return null
  return a.signed ? 'signed' : 'unsigned'
}

/** PNG de `canvas.toDataURL()` → base64 puro, como a API recebe (sem o prefixo `data:`). */
export function dataUrlToBase64(dataUrl: string): string {
  return dataUrl.replace(/^data:image\/png;base64,/, '')
}

// --- Datas e horários de parede ------------------------------------------

/** Dia (`YYYY-MM-DD`) e minutos desde a meia-noite no fuso da clínica. */
export interface WallClock {
  date: string
  minutes: number
}

const wallClockFormat = new Intl.DateTimeFormat('en-CA', {
  timeZone: TIME_ZONE,
  year: 'numeric',
  month: '2-digit',
  day: '2-digit',
  hour: '2-digit',
  minute: '2-digit',
  hourCycle: 'h23'
})

/** Instante → horário de parede em São Paulo. */
export function toWallClock(instant: string | number): WallClock {
  const p: Record<string, string> = {}
  for (const part of wallClockFormat.formatToParts(new Date(instant))) p[part.type] = part.value
  return { date: `${p.year}-${p.month}-${p.day}`, minutes: Number(p.hour) * 60 + Number(p.minute) }
}

function utcMidnight(date: string): number {
  const [y, m, d] = date.split('-').map(Number)
  return Date.UTC(y!, m! - 1, d!)
}

/**
 * Horário de parede em São Paulo → instante RFC 3339 UTC. O deslocamento do
 * fuso é lido do Intl, na data em questão (vale para horário de verão).
 */
export function fromWallClock(date: string, minutes: number): string {
  const wall = utcMidnight(date) + minutes * 60_000
  const offset = (instant: number) => {
    const w = toWallClock(instant)
    return utcMidnight(w.date) + w.minutes * 60_000 - instant
  }
  const guess = wall - offset(wall)
  return new Date(wall - offset(guess)).toISOString().replace('.000Z', 'Z')
}

/** `YYYY-MM-DD` válido no calendário (rejeita `2026-02-30`). */
export function isDateOnly(value: string): boolean {
  return /^\d{4}-\d{2}-\d{2}$/.test(value) && new Date(utcMidnight(value)).toISOString().startsWith(value)
}

export function addDays(date: string, days: number): string {
  return new Date(utcMidnight(date) + days * 86_400_000).toISOString().slice(0, 10)
}

/** Segunda-feira da semana de `date`. */
export function startOfWeek(date: string): string {
  const weekday = new Date(utcMidnight(date)).getUTCDay()
  return addDays(date, weekday === 0 ? -6 : 1 - weekday)
}

/** `570` → `09:30` */
export function minutesToTime(minutes: number): string {
  const h = Math.floor(minutes / 60)
  const m = minutes % 60
  return `${String(h).padStart(2, '0')}:${String(m).padStart(2, '0')}`
}

/** `09:30` → `570`; formato inválido → null. */
export function timeToMinutes(time: string): number | null {
  const match = /^([01]\d|2[0-3]):([0-5]\d)$/.exec(time)
  return match ? Number(match[1]) * 60 + Number(match[2]) : null
}

// --- Estado da agenda (sincronizado com a URL) ---------------------------

export interface AgendaQuery {
  view: AgendaView
  /** Dia em foco (`YYYY-MM-DD`); na visão semanal, qualquer dia da semana. */
  date: string
  roomId: string
  dentistId: string
}

type RouteQueryValue = string | null | undefined | (string | null)[]

function first(v: RouteQueryValue): string {
  return (Array.isArray(v) ? v[0] : v) ?? ''
}

/** Lê `?view=day&date=&room=&dentist=`; valor inválido vira o padrão. */
export function parseAgendaQuery(query: Record<string, RouteQueryValue>, today: string): AgendaQuery {
  const date = first(query.date)
  return {
    view: first(query.view) === 'day' ? 'day' : 'week',
    date: isDateOnly(date) ? date : today,
    roomId: first(query.room),
    dentistId: first(query.dentist)
  }
}

/** Inverso de parseAgendaQuery; omite os valores padrão. */
export function agendaRouteQuery(s: AgendaQuery, today: string): Record<string, string> {
  const out: Record<string, string> = {}
  if (s.view === 'day') out.view = 'day'
  if (s.date !== today) out.date = s.date
  if (s.roomId) out.room = s.roomId
  if (s.dentistId) out.dentist = s.dentistId
  return out
}

// --- Consulta de origem (`?appointment=<id>`) ------------------------------

/** Id da consulta em `?appointment=`; ausente ou vazio vira null. */
export function appointmentIdFromQuery(query: Record<string, RouteQueryValue>): string | null {
  return first(query.appointment) || null
}

/** Agenda com a consulta aberta: `/agenda?appointment=<id>`. */
export function appointmentAgendaPath(id: string): string {
  return `/agenda?appointment=${encodeURIComponent(id)}`
}

/**
 * Query da ficha do paciente na aba `tab`. Mantém os demais parâmetros, em
 * especial `appointment`, que liga as alterações do odontograma à consulta
 * de origem; "Resumo" é a aba padrão e não vai na URL.
 */
export function patientTabQuery(query: Record<string, RouteQueryValue>, tab: string): Record<string, RouteQueryValue> {
  const next = { ...query }
  delete next.tab
  return tab === 'summary' ? next : { ...next, tab }
}

/**
 * Agenda que mostra a consulta que começa em `startsAt`: mantém visão e
 * filtros e só muda o dia quando o da consulta está fora do período exibido.
 */
export function agendaQueryShowing(s: AgendaQuery, startsAt: string): AgendaQuery {
  const { date } = toWallClock(startsAt)
  return agendaDays(s).includes(date) ? s : { ...s, date }
}

/** Dias exibidos: a semana (segunda a domingo) ou o dia. */
export function agendaDays(s: Pick<AgendaQuery, 'view' | 'date'>): string[] {
  if (s.view === 'day') return [s.date]
  const monday = startOfWeek(s.date)
  return Array.from({ length: 7 }, (_, i) => addDays(monday, i))
}

/** Período da listagem: da meia-noite do primeiro dia à do dia seguinte ao último. */
export function agendaRange(s: Pick<AgendaQuery, 'view' | 'date'>): { from: string, to: string } {
  const days = agendaDays(s)
  return { from: fromWallClock(days[0]!, 0), to: fromWallClock(addDays(days.at(-1)!, 1), 0) }
}

/** Avança ou volta uma semana ou um dia. */
export function shiftAgenda(s: Pick<AgendaQuery, 'view' | 'date'>, step: 1 | -1): string {
  return addDays(s.date, step * (s.view === 'week' ? 7 : 1))
}

// Espaços especiais do Intl (fino, inseparável) variam entre o Node do SSR e
// o navegador e quebram a hidratação; viram espaço comum.
function formatDay(date: string, options: Intl.DateTimeFormatOptions): string {
  return new Intl.DateTimeFormat('pt-BR', { timeZone: 'UTC', ...options }).format(utcMidnight(date)).replace(/\s/g, ' ')
}

/**
 * Título da agenda: `sábado, 17 de outubro de 2026` ou a semana
 * (`12 – 18 de out. de 2026`, `28 de set. – 4 de out. de 2026`,
 * `29 de dez. de 2025 – 4 de jan. de 2026`).
 */
export function agendaTitle(s: Pick<AgendaQuery, 'view' | 'date'>): string {
  if (s.view === 'day') return formatDay(s.date, { dateStyle: 'full' })
  const days = agendaDays(s)
  const first = days[0]!
  const last = days[6]!
  const end = formatDay(last, { dateStyle: 'medium' })
  if (first.slice(0, 4) !== last.slice(0, 4)) return `${formatDay(first, { dateStyle: 'medium' })} – ${end}`
  if (first.slice(0, 7) !== last.slice(0, 7)) return `${formatDay(first, { day: 'numeric', month: 'short' })} – ${end}`
  return `${Number(first.slice(8))} – ${end}`
}

/** Cabeçalho da coluna do dia: `seg. 13`. */
export function dayColumnLabel(date: string): string {
  return `${formatDay(date, { weekday: 'short' })} ${Number(date.slice(8))}`
}

// --- Grade ----------------------------------------------------------------

/** Consulta posicionada na grade: dia e minutos de início e fim. */
export interface AgendaBlock {
  appointment: Appointment
  date: string
  start: number
  end: number
}

/** Coluna da grade: um dia (visão semanal) ou um dentista (visão diária). */
export interface AgendaColumn {
  key: string
  label: string
  /** Dia da coluna (`YYYY-MM-DD`). */
  date: string
  today?: boolean
  /** Ponto colorido no cabeçalho (dentista). */
  color?: string
}

/** Bloco na grade: a coluna, a cor do bloco e a linha de detalhe. */
export interface GridBlock extends AgendaBlock {
  column: string
  color: string
  detail: string
}

/** Posição na grade; consulta que passa da meia-noite é cortada no fim do dia. */
export function toBlock(a: Appointment): AgendaBlock {
  const { date, minutes } = toWallClock(a.starts_at)
  const duration = (Date.parse(a.ends_at) - Date.parse(a.starts_at)) / 60_000
  return { appointment: a, date, start: minutes, end: Math.min(minutes + duration, 24 * 60) }
}

/** Horas exibidas: o padrão, ampliado para caber toda consulta carregada. */
export function gridHours(blocks: Pick<AgendaBlock, 'start' | 'end'>[]): { start: number, end: number } {
  let start: number = DEFAULT_HOURS.start
  let end: number = DEFAULT_HOURS.end
  for (const b of blocks) {
    start = Math.min(start, Math.floor(b.start / 60))
    end = Math.max(end, Math.ceil(b.end / 60))
  }
  return { start, end }
}

/**
 * Consultas que se sobrepõem (direta ou indiretamente) dividem a largura da
 * coluna: `index` é a posição pela ordem de início e `total`, o tamanho do
 * grupo.
 */
export function overlapLayout(items: { id: string, start: number, end: number }[]): Map<string, { index: number, total: number }> {
  const out = new Map<string, { index: number, total: number }>()
  const sorted = [...items].sort((a, b) => a.start - b.start || a.end - b.end)
  let group: typeof items = []
  let groupEnd = -Infinity
  const flush = () => group.forEach((it, index) => out.set(it.id, { index, total: group.length }))
  for (const it of sorted) {
    if (it.start >= groupEnd) {
      flush()
      group = []
    }
    group.push(it)
    // Pela ordem de início, o fim do grupo anterior nunca passa do deste item.
    groupEnd = Math.max(groupEnd, it.end)
  }
  flush()
  return out
}

/** Minutos arredondados para o slot mais próximo. */
export function snapToSlot(minutes: number): number {
  return Math.round(minutes / SLOT_MINUTES) * SLOT_MINUTES
}

/** Novo início ao arrastar, sem sair da grade [min, max]. */
export function movedStart(block: Pick<AgendaBlock, 'start' | 'end'>, delta: number, min: number, max: number): number {
  const duration = block.end - block.start
  return Math.min(Math.max(snapToSlot(block.start + delta), min), max - duration)
}

/** Novo fim ao redimensionar: no mínimo um slot e sem passar do fim da grade. */
export function resizedEnd(block: Pick<AgendaBlock, 'start' | 'end'>, delta: number, max: number): number {
  return Math.min(Math.max(snapToSlot(block.end + delta), block.start + SLOT_MINUTES), max)
}

/**
 * Período ao arrastar numa área vazia, do slot em que o arraste começou ao
 * slot atual, em qualquer direção. Sem arraste, `DEFAULT_DURATION`.
 */
export function createRange(anchor: number, current: number, max: number): { start: number, end: number } {
  const a = Math.floor(anchor / SLOT_MINUTES) * SLOT_MINUTES
  const c = Math.floor(current / SLOT_MINUTES) * SLOT_MINUTES
  if (a === c) return { start: a, end: Math.min(a + DEFAULT_DURATION, max) }
  return { start: Math.min(a, c), end: Math.min(Math.max(a, c) + SLOT_MINUTES, max) }
}

export function dentistColor(index: number): string {
  return index < 0 ? NEUTRAL_COLOR : DENTIST_COLORS[index % DENTIST_COLORS.length]!
}

/**
 * Bloco da agenda: tinta da cor com alfa 0,12 e trilho de 3 px
 * (docs/design-system.md §2.5). A tinta vai como imagem para ficar sobre o
 * fundo opaco do bloco, que esconde as linhas da grade.
 */
export function blockColorStyle(hex: string): Record<string, string> {
  const color = /^#[0-9a-f]{6}$/i.test(hex) ? hex : NEUTRAL_COLOR
  const [r, g, b] = [1, 3, 5].map(i => Number.parseInt(color.slice(i, i + 2), 16))
  const tint = `rgba(${r}, ${g}, ${b}, 0.12)`
  return {
    backgroundImage: `linear-gradient(${tint}, ${tint})`,
    borderLeftColor: color
  }
}

// --- Formulário -----------------------------------------------------------

/** Estado do formulário da consulta; tudo texto, horários `HH:MM`. */
export interface AppointmentForm {
  patientId: string
  date: string
  start: string
  end: string
  roomId: string
  dentistId: string
  reason: string
}

export function newAppointmentForm(p: { date: string, start: number, end: number, roomId?: string, dentistId?: string }): AppointmentForm {
  return {
    patientId: '',
    date: p.date,
    start: minutesToTime(p.start),
    end: minutesToTime(Math.min(p.end, 24 * 60 - 1)),
    roomId: p.roomId ?? '',
    dentistId: p.dentistId ?? '',
    reason: ''
  }
}

export function appointmentToForm(a: Appointment): AppointmentForm {
  const start = toWallClock(a.starts_at)
  return {
    patientId: a.patient_id,
    date: start.date,
    start: minutesToTime(start.minutes),
    end: minutesToTime(toWallClock(a.ends_at).minutes),
    roomId: a.room_id,
    dentistId: a.dentist_id,
    reason: a.reason ?? ''
  }
}

/** Erros do formulário com as chaves dos campos da API (`starts_at`, ...). */
export function appointmentFormErrors(form: AppointmentForm): Record<string, string> {
  const errors: Record<string, string> = {}
  const start = timeToMinutes(form.start)
  const end = timeToMinutes(form.end)
  if (!form.patientId) errors.patient_id = 'Escolha o paciente'
  if (!isDateOnly(form.date)) errors.date = 'Data inválida'
  if (start === null) errors.starts_at = 'Horário inválido'
  if (end === null) errors.ends_at = 'Horário inválido'
  else if (start !== null && end <= start) errors.ends_at = 'Deve ser depois do início'
  if (!form.roomId) errors.room_id = 'Escolha a sala'
  if (!form.dentistId) errors.dentist_id = 'Escolha o dentista'
  if (form.reason.trim().length > 500) errors.reason = 'Máximo de 500 caracteres'
  return errors
}

/** Corpo do PUT; o formulário já foi validado por appointmentFormErrors. */
export function formToSchedule(form: AppointmentForm): AppointmentSchedule {
  return {
    dentist_id: form.dentistId,
    room_id: form.roomId,
    starts_at: fromWallClock(form.date, timeToMinutes(form.start)!),
    ends_at: fromWallClock(form.date, timeToMinutes(form.end)!),
    reason: form.reason.trim() || null
  }
}

/** Corpo do POST: o paciente e o horário. */
export function formToAppointmentInput(form: AppointmentForm): AppointmentInput {
  return { patient_id: form.patientId, ...formToSchedule(form) }
}

/** Horário novo de uma consulta arrastada; sala e motivo continuam os mesmos. */
export function rescheduled(a: Appointment, to: { date: string, start: number, end: number, dentistId?: string }): AppointmentSchedule {
  return {
    dentist_id: to.dentistId ?? a.dentist_id,
    room_id: a.room_id,
    starts_at: fromWallClock(to.date, to.start),
    ends_at: fromWallClock(to.date, to.end),
    reason: a.reason
  }
}

// --- Conflito de horário (409) --------------------------------------------

/** A consulta que ocupa o horário, quando o erro é o conflito da agenda. */
export function scheduleConflict(err: unknown): Appointment | null {
  if (!(err instanceof ApiError) || err.code !== 'schedule_conflict') return null
  return (err.details.conflict as Appointment | undefined) ?? null
}

/** `Maria Silva · 17/10/2026 14:00–14:30 · Sala 1 · Dra. Ana` */
export function conflictSummary(a: Appointment): string {
  const end = minutesToTime(toWallClock(a.ends_at).minutes)
  return [a.patient_name, `${formatDateTime(a.starts_at)}–${end}`, a.room_name, a.dentist_name].join(' · ')
}

// --- API ------------------------------------------------------------------

/** Agenda (`/appointments`) e dentistas ativos (`/professionals`). Todos os papéis (AGENTS.md §7). */
export function useAppointments() {
  const { get, post, put } = useApi()

  return {
    list: async (range: { from: string, to: string }, filters: { roomId?: string, dentistId?: string }, signal?: AbortSignal) =>
      (await get<ApiResponse<Appointment[]>>('/appointments', {
        query: {
          from: range.from,
          to: range.to,
          room_id: filters.roomId || undefined,
          dentist_id: filters.dentistId || undefined
        },
        signal
      })).data,
    get: async (id: string) =>
      (await get<ApiResponse<Appointment>>(`/appointments/${id}`)).data,
    create: async (input: AppointmentInput) =>
      (await post<ApiResponse<Appointment>>('/appointments', input)).data,
    update: async (id: string, schedule: AppointmentSchedule) =>
      (await put<ApiResponse<Appointment>>(`/appointments/${id}`, schedule)).data,
    cancel: async (id: string, reason: string) =>
      (await post<ApiResponse<Appointment>>(`/appointments/${id}/status`, {
        status: 'cancelled',
        reason: reason.trim() || null
      })).data,
    /**
     * Muda o status. `materials` (só em `completed`) corrige os materiais da
     * baixa de estoque; omitido, vale a ficha técnica dos procedimentos feitos.
     * `signature` (só em `completed`) é o termo assinado; omitido, conclui sem assinatura.
     */
    setStatus: async (
      id: string, status: AppointmentStatus, materials?: { material_id: string, quantity: number }[],
      nextMaintenance?: NextMaintenanceChoice, signature?: VisitSignature
    ) =>
      (await post<ApiResponse<Appointment>>(`/appointments/${id}/status`, {
        status,
        ...(materials ? { materials } : {}),
        ...(nextMaintenance ? { next_maintenance: nextMaintenance } : {}),
        ...(signature ? { signature } : {})
      })).data,
    /** Reabre a consulta concluída (volta a em atendimento) e estorna a baixa de estoque. */
    reopen: async (id: string) =>
      (await post<ApiResponse<Appointment>>(`/appointments/${id}/reopen`)).data,
    /** Procedimentos feitos na consulta: lançados à mão e das sessões do plano. */
    performed: async (id: string) =>
      (await get<ApiResponse<PerformedProcedure[]>>(`/appointments/${id}/procedures`)).data,
    /** Troca os procedimentos lançados à mão; os das sessões do plano não mudam. */
    savePerformed: async (id: string, items: { procedure_id: string, quantity: number }[]) =>
      (await put<ApiResponse<PerformedProcedure[]>>(`/appointments/${id}/procedures`, { items })).data,
    /** Próximas consultas do paciente (`upcoming`) ou as anteriores (`past`). */
    listByPatient: async (patientId: string, scope: 'upcoming' | 'past', pageSize = 1) =>
      (await get<ApiList<Appointment>>(`/patients/${patientId}/appointments`, {
        query: { scope, page_size: pageSize }
      })).data,
    professionals: async () => (await get<ApiResponse<Professional[]>>('/professionals')).data
  }
}
