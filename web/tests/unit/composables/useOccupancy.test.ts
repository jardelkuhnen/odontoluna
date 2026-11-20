import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { useOccupancy } from '~/composables/useOccupancy'
import { stubUseApi } from '../helpers/api'

describe('useOccupancy', () => {
  let api: ReturnType<typeof stubUseApi>

  beforeEach(() => {
    api = stubUseApi()
  })
  afterEach(() => vi.unstubAllGlobals())

  it('pede as últimas semanas e devolve o conteúdo de data', async () => {
    const data = { through: '2026-11-19', weeks: [], rooms: [] }
    api.get.mockResolvedValue({ data })

    expect(await useOccupancy().get(8)).toBe(data)
    expect(api.get).toHaveBeenCalledWith('/occupancy?weeks=8')
  })

  it('repassa outro número de semanas', async () => {
    api.get.mockResolvedValue({ data: {} })
    await useOccupancy().get(4)
    expect(api.get).toHaveBeenCalledWith('/occupancy?weeks=4')
  })

  it('heatmap pede as últimas semanas inteiras e devolve o conteúdo de data', async () => {
    const data = { from: '2026-10-19', to: '2026-11-15', weeks: 4, cells: [] }
    api.get.mockResolvedValue({ data })

    expect(await useOccupancy().heatmap(4)).toBe(data)
    expect(api.get).toHaveBeenCalledWith('/occupancy/heatmap?weeks=4')
  })

  it('heatmap repassa outro número de semanas e propaga o erro', async () => {
    api.get.mockResolvedValue({ data: {} })
    await useOccupancy().heatmap(8)
    expect(api.get).toHaveBeenCalledWith('/occupancy/heatmap?weeks=8')

    api.get.mockRejectedValue(new Error('falhou'))
    await expect(useOccupancy().heatmap(4)).rejects.toThrow('falhou')
  })

  it('propaga o erro da API', async () => {
    api.get.mockRejectedValue(new Error('falhou'))
    await expect(useOccupancy().get(8)).rejects.toThrow('falhou')
  })
})
