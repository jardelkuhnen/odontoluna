import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import {
  defaultReceivableFilter, receivableFilterToQuery, RECEIVABLE_PAGE_SIZE, useReceivables
} from '~/composables/useReceivables'
import { stubUseApi } from '../helpers/api'

describe('defaultReceivableFilter', () => {
  it('em aberto, próximos 30 dias, sem dentista nem busca', () => {
    expect(defaultReceivableFilter()).toEqual({ status: 'open', due: '30d', dentist_id: '', q: '' })
  })
})

describe('receivableFilterToQuery', () => {
  it('omite dentista e busca vazios', () => {
    expect(receivableFilterToQuery(defaultReceivableFilter())).toEqual({ status: 'open', due: '30d' })
  })

  it('envia dentista e busca aparada', () => {
    expect(receivableFilterToQuery({ status: 'paid', due: 'all', dentist_id: 'd1', q: '  0042 ' }))
      .toEqual({ status: 'paid', due: 'all', dentist_id: 'd1', q: '0042' })
  })

  it('busca só com espaços não é enviada', () => {
    expect(receivableFilterToQuery({ ...defaultReceivableFilter(), q: '   ' })).not.toHaveProperty('q')
  })
})

describe('RECEIVABLE_PAGE_SIZE', () => {
  it('50 linhas por página', () => {
    expect(RECEIVABLE_PAGE_SIZE).toBe(50)
  })
})

describe('useReceivables (cliente HTTP)', () => {
  let api: ReturnType<typeof stubUseApi>

  beforeEach(() => {
    api = stubUseApi()
  })
  afterEach(() => vi.unstubAllGlobals())

  const filled = { status: 'paid', due: 'all', dentist_id: 'd1', q: '  0042 ' } as const

  describe('list', () => {
    it('pede a primeira página com o filtro padrão e 50 por página', async () => {
      api.get.mockResolvedValue({ data: [{ id: 'r1' }], meta: { page: 1, page_size: 50, total: 1 } })

      const res = await useReceivables().list(defaultReceivableFilter())

      expect(api.get).toHaveBeenCalledTimes(1)
      expect(api.get).toHaveBeenCalledWith('/receivables', {
        query: { status: 'open', due: '30d', page: 1, page_size: 50 }
      })
      expect(res).toEqual({ data: [{ id: 'r1' }], meta: { page: 1, page_size: 50, total: 1 } })
    })

    it('envia dentista, busca aparada e a página pedida', async () => {
      api.get.mockResolvedValue({ data: [], meta: {} })

      await useReceivables().list(filled, 3)

      expect(api.get).toHaveBeenCalledWith('/receivables', {
        query: { status: 'paid', due: 'all', dentist_id: 'd1', q: '0042', page: 3, page_size: RECEIVABLE_PAGE_SIZE }
      })
    })

    it('devolve o envelope inteiro (dados e meta), não só o dado', async () => {
      const envelope = { data: [{ id: 'r1' }], meta: { page: 2, page_size: 50, total: 80 } }
      api.get.mockResolvedValue(envelope)
      expect(await useReceivables().list(defaultReceivableFilter(), 2)).toBe(envelope)
    })

    it('repassa o erro da API', async () => {
      const err = new Error('falhou')
      api.get.mockRejectedValue(err)
      await expect(useReceivables().list(defaultReceivableFilter())).rejects.toBe(err)
    })
  })

  describe('summary', () => {
    it('usa o filtro padrão, sem paginação, e devolve só o dado', async () => {
      const summary = { overdue_cents: 100, open_cents: 200 }
      api.get.mockResolvedValue({ data: summary })

      expect(await useReceivables().summary(defaultReceivableFilter())).toBe(summary)

      expect(api.get).toHaveBeenCalledTimes(1)
      expect(api.get).toHaveBeenCalledWith('/receivables/summary', { query: { status: 'open', due: '30d' } })
    })

    it('envia dentista e busca aparada, sem página', async () => {
      api.get.mockResolvedValue({ data: {} })

      await useReceivables().summary(filled)

      expect(api.get).toHaveBeenCalledWith('/receivables/summary', {
        query: { status: 'paid', due: 'all', dentist_id: 'd1', q: '0042' }
      })
    })

    it('repassa o erro da API', async () => {
      const err = new Error('falhou')
      api.get.mockRejectedValue(err)
      await expect(useReceivables().summary(defaultReceivableFilter())).rejects.toBe(err)
    })
  })

  describe('exportCsv', () => {
    it('pede o CSV do filtro padrão e devolve o texto', async () => {
      api.get.mockResolvedValue('\uFEFFVencimento;Paciente')

      expect(await useReceivables().exportCsv(defaultReceivableFilter())).toBe('\uFEFFVencimento;Paciente')

      expect(api.get).toHaveBeenCalledTimes(1)
      expect(api.get).toHaveBeenCalledWith('/receivables/export', { query: { status: 'open', due: '30d' } })
    })

    it('envia dentista e busca aparada, sem página', async () => {
      api.get.mockResolvedValue('csv')

      await useReceivables().exportCsv(filled)

      expect(api.get).toHaveBeenCalledWith('/receivables/export', {
        query: { status: 'paid', due: 'all', dentist_id: 'd1', q: '0042' }
      })
    })

    it('repassa o erro da API', async () => {
      const err = new Error('falhou')
      api.get.mockRejectedValue(err)
      await expect(useReceivables().exportCsv(defaultReceivableFilter())).rejects.toBe(err)
    })
  })

  it('só lê: não faz POST, PUT, PATCH nem DELETE', async () => {
    api.get.mockResolvedValue({ data: {} })
    const r = useReceivables()
    await r.list(defaultReceivableFilter())
    await r.summary(defaultReceivableFilter())
    await r.exportCsv(defaultReceivableFilter())
    expect(api.post).not.toHaveBeenCalled()
    expect(api.put).not.toHaveBeenCalled()
    expect(api.patch).not.toHaveBeenCalled()
    expect(api.del).not.toHaveBeenCalled()
  })
})
