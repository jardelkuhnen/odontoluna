import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { defaultRange, MAX_RANGE_DAYS, rangeErrors, useReports } from '~/composables/useReports'
import { stubUseApi } from '../helpers/api'

describe('defaultRange', () => {
  it('vai do dia 1 do mês até hoje', () => {
    expect(defaultRange(new Date('2026-10-31T15:00:00Z'))).toEqual({ from: '2026-10-01', to: '2026-10-31' })
  })
  it('usa o mês de São Paulo na virada', () => {
    expect(defaultRange(new Date('2026-11-01T01:00:00Z'))).toEqual({ from: '2026-10-01', to: '2026-10-31' })
  })
})

describe('rangeErrors', () => {
  it('aceita período válido, inclusive de um dia', () => {
    expect(rangeErrors({ from: '2026-10-01', to: '2026-10-31' })).toEqual({})
    expect(rangeErrors({ from: '2026-10-01', to: '2026-10-01' })).toEqual({})
  })
  it('exige as duas datas', () => {
    expect(rangeErrors({ from: '', to: '' })).toEqual({ from: 'Campo obrigatório', to: 'Campo obrigatório' })
  })
  it('recusa data inexistente ou fora do formato', () => {
    expect(rangeErrors({ from: '2026-02-30', to: '2026-10-01' })).toEqual({ from: 'Data inválida' })
    expect(rangeErrors({ from: '2026-10-01', to: '01/10/2026' })).toEqual({ to: 'Data inválida' })
  })
  it('recusa fim antes do início', () => {
    expect(rangeErrors({ from: '2026-10-02', to: '2026-10-01' }).to).toMatch(/posterior/)
  })
  it('limita o período a 366 dias inclusive', () => {
    expect(MAX_RANGE_DAYS).toBe(366)
    expect(rangeErrors({ from: '2026-01-01', to: '2026-12-31' })).toEqual({}) // 365 dias
    expect(rangeErrors({ from: '2024-01-01', to: '2024-12-31' })).toEqual({}) // 366 dias
    expect(rangeErrors({ from: '2026-01-01', to: '2027-01-01' })).toEqual({}) // 366 dias
    expect(rangeErrors({ from: '2026-01-01', to: '2027-01-02' }).to).toMatch(/366/) // 367 dias
  })
})

describe('useReports', () => {
  let api: ReturnType<typeof stubUseApi>

  beforeEach(() => {
    api = stubUseApi()
  })
  afterEach(() => vi.unstubAllGlobals())

  it('received pede o período e devolve o conteúdo de data', async () => {
    const data = { net_cents: 1 }
    api.get.mockResolvedValue({ data })
    expect(await useReports().received({ from: '2026-10-01', to: '2026-10-31' })).toBe(data)
    expect(api.get).toHaveBeenCalledWith('/reports/received?from=2026-10-01&to=2026-10-31')
  })

  it('revenueByMonth pede os últimos meses e devolve o conteúdo de data', async () => {
    const data = { through: '2026-11-20', months: [], comparison: {} }
    api.get.mockResolvedValue({ data })
    expect(await useReports().revenueByMonth(12)).toBe(data)
    expect(api.get).toHaveBeenCalledWith('/reports/revenue-by-month?months=12')
  })
})
