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

  it('propaga o erro da API', async () => {
    api.get.mockRejectedValue(new Error('falhou'))
    await expect(useOccupancy().get(8)).rejects.toThrow('falhou')
  })
})
