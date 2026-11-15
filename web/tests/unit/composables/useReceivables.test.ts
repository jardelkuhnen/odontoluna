import { describe, expect, it } from 'vitest'
import { defaultReceivableFilter, receivableFilterToQuery, RECEIVABLE_PAGE_SIZE } from '~/composables/useReceivables'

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
