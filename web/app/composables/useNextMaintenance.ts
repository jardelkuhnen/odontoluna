import type {
  ApiList, ApiResponse, Appointment, MaintenanceInput, NextMaintenanceSuggestion, PendingMaintenancePlan, PlanMaintenance
} from '~/types/api'
import { fromWallClock, isDateOnly, minutesToTime, timeToMinutes, toWallClock } from '~/composables/useAppointments'
import { formatDate, formatDateTime } from '~/utils/format'

/** Linhas por página de "Planos sem próxima manutenção". */
export const PENDING_PAGE_SIZE = 20

/** Data (`YYYY-MM-DD`) e hora (`HH:MM`) de um instante no fuso da clínica. */
export function splitWallClock(instant: string): { date: string, time: string } {
  const w = toWallClock(instant)
  return { date: w.date, time: minutesToTime(w.minutes) }
}

/**
 * Início e fim (instantes UTC) a partir da data e hora digitadas, mantendo a
 * duração em minutos. Data ou hora inválida → null.
 */
export function maintenanceWindow(date: string, time: string, durationMinutes: number): { starts_at: string, ends_at: string } | null {
  const minutes = timeToMinutes(time)
  if (!isDateOnly(date) || minutes === null) return null
  const starts = fromWallClock(date, minutes)
  return { starts_at: starts, ends_at: new Date(Date.parse(starts) + durationMinutes * 60_000).toISOString().replace('.000Z', 'Z') }
}

/** Duração, em minutos, da consulta sugerida. */
export function durationMinutes(m: Pick<PlanMaintenance, 'starts_at' | 'ends_at'>): number {
  return Math.round((Date.parse(m.ends_at) - Date.parse(m.starts_at)) / 60_000)
}

/**
 * Consultas do mesmo dentista que ocupam parte do período, sem contar as
 * canceladas nem a própria consulta que está sendo concluída. Só um aviso: a
 * manutenção é salva mesmo assim.
 */
export function dentistConflicts(
  list: Appointment[], dentistId: string, startsAt: string, endsAt: string, ignoreId: string
): Appointment[] {
  const start = Date.parse(startsAt)
  const end = Date.parse(endsAt)
  return list.filter(a =>
    a.id !== ignoreId
    && a.dentist_id === dentistId
    && a.status !== 'cancelled'
    && Date.parse(a.starts_at) < end
    && Date.parse(a.ends_at) > start
  )
}

/** `01/04/2030 09:00 · Dr. Ana` */
export function maintenanceSummary(m: Pick<PlanMaintenance, 'starts_at' | 'dentist_name'>): string {
  return `${formatDateTime(m.starts_at)} · ${m.dentist_name}`
}

/** Data da última visita da lista de pendentes. */
export function lastVisitLabel(iso: string | null): string {
  return iso ? `Última visita em ${formatDate(iso)}` : 'Nenhuma visita registrada'
}

/** Manutenção marcada que a recepção ainda pode mexer: agendada ou confirmada. */
export function maintenanceStatusLabel(m: PlanMaintenance): string {
  return m.status === 'confirmed' ? 'Confirmada' : 'Agendada'
}

/** Sugestão, próxima manutenção e lista de pendentes (todos os papéis, AGENTS.md §7). */
export function useNextMaintenance() {
  const { get, post } = useApi()

  return {
    /** Sugestão do modal de conclusão; null se a consulta não registrou manutenção de plano ativo. */
    suggestion: async (appointmentId: string) =>
      (await get<ApiResponse<NextMaintenanceSuggestion | null>>('/treatment-plans/next-maintenance', {
        query: { appointment_id: appointmentId }
      })).data,
    schedule: async (planId: string, input: MaintenanceInput) =>
      (await post<ApiResponse<PlanMaintenance>>(`/treatment-plans/${planId}/next-maintenance`, input)).data,
    pending: (page: number, signal?: AbortSignal) =>
      get<ApiList<PendingMaintenancePlan>>('/treatment-plans/pending-maintenance', {
        query: { page, page_size: PENDING_PAGE_SIZE },
        signal
      })
  }
}
