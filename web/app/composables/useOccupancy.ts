import type { ApiResponse, Occupancy } from '~/types/api'

/** Ocupação da agenda (`/occupancy`): leitura para todos os papéis. */
export function useOccupancy() {
  const { get } = useApi()

  return {
    /** Últimas `weeks` semanas (1 a 12), no total e por sala. */
    get: async (weeks: number) =>
      (await get<ApiResponse<Occupancy>>(`/occupancy?weeks=${weeks}`)).data
  }
}
