import type {
  ApiList, ApiResponse, OdontogramEvent, OdontogramMark, OdontogramMarkInput, Role
} from '~/types/api'

/** Papéis que editam o odontograma; a recepção só visualiza (AGENTS.md §7). */
export const ODONTOGRAM_EDIT_ROLES: Role[] = ['admin', 'dentist']

/** Eventos por página da linha do tempo do dente. */
export const ODONTOGRAM_HISTORY_PAGE_SIZE = 50

/** Odontograma do paciente: marcações atuais, edição e linha do tempo do dente. */
export function useOdontogram() {
  const { get, put, post, del } = useApi()

  return {
    list: async (patientId: string) =>
      (await get<ApiResponse<OdontogramMark[]>>(`/patients/${patientId}/odontogram`)).data,
    /** Põe a marcação ou troca a situação da existente (ex.: planejada → existente). */
    set: async (patientId: string, input: OdontogramMarkInput) =>
      (await put<ApiResponse<OdontogramMark>>(`/patients/${patientId}/odontogram/marks`, input)).data,
    /**
     * "Marcar como realizado": a marcação planejada passa a existente, com a
     * mesma face e tipo; 409 se ela não está planejada.
     */
    perform: async (patientId: string, markId: string, appointmentId?: string | null) =>
      (await post<ApiResponse<OdontogramMark>>(`/patients/${patientId}/odontogram/marks/${markId}/perform`, {
        appointment_id: appointmentId ?? null
      })).data,
    remove: async (patientId: string, markId: string, appointmentId?: string | null) => {
      await del(`/patients/${patientId}/odontogram/marks/${markId}`, {
        query: { appointment_id: appointmentId ?? undefined }
      })
    },
    history: async (patientId: string, tooth: number) =>
      (await get<ApiList<OdontogramEvent>>(`/patients/${patientId}/odontogram/teeth/${tooth}/history`, {
        query: { page: 1, page_size: ODONTOGRAM_HISTORY_PAGE_SIZE }
      })).data
  }
}
