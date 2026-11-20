import type { ApiResponse, Occupancy, OccupancyHeatmap } from '~/types/api'

/** Ocupação da agenda (`/occupancy`): leitura para todos os papéis. */
export function useOccupancy() {
  const { get } = useApi()

  return {
    /** Últimas `weeks` semanas (1 a 12), no total e por sala. */
    get: async (weeks: number) =>
      (await get<ApiResponse<Occupancy>>(`/occupancy?weeks=${weeks}`)).data,

    /** Média por dia da semana e hora das últimas `weeks` semanas inteiras (1 a 12). */
    heatmap: async (weeks: number) =>
      (await get<ApiResponse<OccupancyHeatmap>>(`/occupancy/heatmap?weeks=${weeks}`)).data
  }
}
