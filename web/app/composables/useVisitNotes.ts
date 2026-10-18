import type { ApiList, ApiResponse, Role, VisitNote } from '~/types/api'

/** Papéis que leem e gravam a nota da visita (AGENTS.md §7). */
export const NOTE_ROLES: Role[] = ['admin', 'dentist']

/** Tamanho máximo da nota, em caracteres (espelha `maxBodyLength` da API). */
export const NOTE_MAX_LENGTH = 10000

/** Erro do campo da nota, ou null se pode ser enviada. */
export function visitNoteError(body: string): string | null {
  const text = body.trim()
  if (!text) return 'Escreva a nota antes de salvar'
  if ([...text].length > NOTE_MAX_LENGTH) return `Máximo de ${NOTE_MAX_LENGTH} caracteres`
  return null
}

/** Nota da visita (`/appointments/{id}/note`) e notas do paciente. Só admin e dentista. */
export function useVisitNotes() {
  const { get, put } = useApi()

  return {
    /** null quando a consulta ainda não tem nota. */
    get: async (appointmentId: string) =>
      (await get<ApiResponse<VisitNote | null>>(`/appointments/${appointmentId}/note`)).data,
    save: async (appointmentId: string, body: string) =>
      (await put<ApiResponse<VisitNote>>(`/appointments/${appointmentId}/note`, { body: body.trim() })).data,
    listByPatient: async (patientId: string, page = 1) =>
      await get<ApiList<VisitNote>>(`/patients/${patientId}/notes`, { query: { page, page_size: 5 } })
  }
}
