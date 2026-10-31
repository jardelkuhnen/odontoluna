import { describe, expect, it } from 'vitest'
import {
  formatQuoteNumber, formToQuoteInput, formTotals, isQuoteEditable, isValidTooth, itemFormLineTotal,
  itemFromProcedure, lineTotalCents, parseDiscount, parseQuoteListQuery, quoteActions, quoteFormErrors,
  quoteListRouteQuery, quoteToForm, quoteTotals, QUOTE_STATUS_LABEL
} from '~/composables/useQuotes'
import type { QuoteForm, QuoteItemForm } from '~/composables/useQuotes'
import type { Procedure, Quote, QuoteStatus } from '~/types/api'

const procedure: Procedure = {
  id: 'proc1', category_id: 'c1', code: null, name: 'Restauração', description: null,
  price_cents: 15000, duration_minutes: 30,
  created_at: '2026-01-01T00:00:00Z', updated_at: '2026-01-01T00:00:00Z'
}

function item(patch: Partial<QuoteItemForm> = {}): QuoteItemForm {
  return { ...itemFromProcedure(procedure), ...patch }
}

function form(patch: Partial<QuoteForm> = {}): QuoteForm {
  return {
    patient_id: 'pat1', dentist_id: 'den1', valid_until: '', notes: '', discount: '',
    items: [item()], ...patch
  }
}

const quote: Quote = {
  id: 'q1', number: 7, patient_id: 'pat1', patient_name: 'Ana', dentist_id: 'den1', dentist_name: 'Dr. Lia', plan_id: null,
  status: 'draft', subtotal_cents: 30000, discount_cents: 5000, total_cents: 25000,
  valid_until: '2026-12-31', notes: 'Obs', presented_at: null, decided_at: null, rejection_reason: null,
  created_at: '2026-01-01T00:00:00Z', updated_at: '2026-01-01T00:00:00Z',
  items: [{
    id: 'i1', procedure_id: 'proc1', plan_item_id: null, informational: false, description: 'Restauração', tooth: '16', quantity: 2,
    unit_price_cents: 15000, discount_cents: 1000, total_cents: 29000, position: 0
  }]
}

describe('quoteActions', () => {
  it.each<[QuoteStatus, string[]]>([
    ['draft', ['present']],
    ['presented', ['accept', 'reject', 'reopen']],
    ['rejected', ['reopen']],
    ['accepted', []]
  ])('%s → %j', (status, expected) => {
    expect(quoteActions(status).map(a => a.action)).toEqual(expected)
  })

  it('cada ação tem rótulo em pt-BR', () => {
    expect(quoteActions('presented').map(a => a.label)).toEqual(['Aceitar', 'Recusar', 'Reabrir como rascunho'])
  })
})

describe('isQuoteEditable', () => {
  it.each<[QuoteStatus, boolean]>([
    ['draft', true], ['presented', false], ['accepted', false], ['rejected', false]
  ])('%s → %s', (status, expected) => {
    expect(isQuoteEditable(status)).toBe(expected)
  })

  it('orçamento gerado de plano não se edita à mão, nem em rascunho', () => {
    expect(isQuoteEditable('draft', 'plan1')).toBe(false)
    expect(isQuoteEditable('draft', null)).toBe(true)
  })
})

describe('formatQuoteNumber', () => {
  it.each([[1, '#0001'], [42, '#0042'], [12345, '#12345']])('%d → %s', (n, expected) => {
    expect(formatQuoteNumber(n)).toBe(expected)
  })
})

describe('cálculos', () => {
  it('lineTotalCents: quantidade × preço − desconto', () => {
    expect(lineTotalCents(3, 15000, 2500)).toBe(42500)
    expect(lineTotalCents(1, 15000, 0)).toBe(15000)
  })

  it('quoteTotals: subtotal soma as linhas e total tira o desconto', () => {
    expect(quoteTotals([10000, 5000], 3000)).toEqual({ subtotal: 15000, total: 12000 })
    expect(quoteTotals([], 0)).toEqual({ subtotal: 0, total: 0 })
  })

  it('itemFormLineTotal usa o desconto digitado em reais', () => {
    expect(itemFormLineTotal(item({ quantity: 2, discount: '50,00' }))).toBe(25000)
    expect(itemFormLineTotal(item({ quantity: 2, discount: 'abc' }))).toBe(30000)
  })

  it('formTotals deixa a linha informativa fora do subtotal', () => {
    const f = form({ items: [item({ quantity: 1 }), item({ informational: true, unit_price_cents: 20000 })] })
    expect(formTotals(f)).toEqual({ subtotal: 15000, total: 15000 })
  })

  it('quoteToForm leva o marcador informativo', () => {
    const q: Quote = { ...quote, items: [{ ...quote.items![0]!, informational: true }] }
    expect(quoteToForm(q).items[0]!.informational).toBe(true)
    expect(quoteToForm(quote).items[0]!.informational).toBe(false)
  })

  it('formTotals combina itens e desconto do orçamento', () => {
    const f = form({ discount: '10,00', items: [item({ quantity: 2 }), item({ discount: '20' })] })
    expect(formTotals(f)).toEqual({ subtotal: 43000, total: 42000 })
  })
})

describe('parseDiscount', () => {
  it.each([['', 0], ['  ', 0], ['0', 0], ['12,50', 1250], ['1.000', 100000]])('%j → %d', (text, cents) => {
    expect(parseDiscount(text)).toBe(cents)
  })
  it.each(['abc', '-1', '1,234'])('%j é inválido', (text) => {
    expect(parseDiscount(text)).toBeNull()
  })
})

describe('isValidTooth (FDI)', () => {
  it.each(['11', '18', '48', '51', '55', '81', '85'])('%s é válido', (t) => {
    expect(isValidTooth(t)).toBe(true)
  })
  it.each(['', '1', '10', '19', '09', '56', '86', '90', '111', 'a1', '1a', ' 16'])('%j é inválido', (t) => {
    expect(isValidTooth(t)).toBe(false)
  })
})

describe('quoteToForm / formToQuoteInput', () => {
  it('converte a resposta em formulário editável', () => {
    const f = quoteToForm(quote)
    expect(f).toMatchObject({
      patient_id: 'pat1', dentist_id: 'den1', valid_until: '2026-12-31', notes: 'Obs', discount: '50,00'
    })
    expect(f.items[0]).toMatchObject({
      procedure_id: 'proc1', tooth: '16', quantity: 2, unit_price_cents: 15000, discount: '10,00'
    })
  })

  it('campos nulos e zero viram texto vazio', () => {
    const f = quoteToForm({
      ...quote, valid_until: null, notes: null, discount_cents: 0,
      items: [{ ...quote.items![0]!, tooth: null, discount_cents: 0 }]
    })
    expect(f).toMatchObject({ valid_until: '', notes: '', discount: '' })
    expect(f.items[0]).toMatchObject({ tooth: '', discount: '' })
  })

  it('orçamento sem itens na resposta vira lista vazia', () => {
    expect(quoteToForm({ ...quote, items: undefined }).items).toEqual([])
  })

  it('ida e volta mantém o conteúdo enviado à API', () => {
    expect(formToQuoteInput(quoteToForm(quote))).toEqual({
      patient_id: 'pat1', dentist_id: 'den1', valid_until: '2026-12-31', notes: 'Obs', discount_cents: 5000,
      items: [{ procedure_id: 'proc1', description: 'Restauração', tooth: '16', quantity: 2, discount_cents: 1000 }]
    })
  })

  it('textos vazios ou só com espaços viram null e desconto vazio vira 0', () => {
    expect(formToQuoteInput(form({ valid_until: ' ', notes: '  ', items: [item({ tooth: ' ', description: ' ' })] })))
      .toEqual({
        patient_id: 'pat1', dentist_id: 'den1', valid_until: null, notes: null, discount_cents: 0,
        items: [{ procedure_id: 'proc1', description: null, tooth: null, quantity: 1, discount_cents: 0 }]
      })
  })
})

describe('quoteFormErrors', () => {
  it('formulário válido não tem erro', () => {
    expect(quoteFormErrors(form({ items: [item({ tooth: '16', discount: '10' })] }))).toEqual({})
  })

  it('exige dentista', () => {
    expect(quoteFormErrors(form({ dentist_id: '' }))).toEqual({ dentist_id: 'Campo obrigatório' })
  })

  it('desconto do orçamento inválido ou acima do subtotal', () => {
    expect(quoteFormErrors(form({ discount: 'x' })).discount_cents).toBe('Informe um valor, como 150,00')
    expect(quoteFormErrors(form({ discount: '150,01' })).discount_cents).toBe('Não pode ser maior que o subtotal')
    expect(quoteFormErrors(form({ discount: '150,00' }))).toEqual({})
  })

  it('desconto do item inválido ou acima do valor da linha', () => {
    const e1 = quoteFormErrors(form({ items: [item(), item({ discount: 'x' })] }))
    expect(e1['items[1].discount_cents']).toBe('Informe um valor, como 150,00')
    const e2 = quoteFormErrors(form({ items: [item({ quantity: 2, discount: '300,01' })] }))
    expect(e2['items[0].discount_cents']).toBe('Não pode ser maior que o valor do item')
    expect(quoteFormErrors(form({ items: [item({ quantity: 2, discount: '300' })] }))).toEqual({})
  })

  it('dente fora da notação FDI', () => {
    expect(quoteFormErrors(form({ items: [item({ tooth: '19' })] }))['items[0].tooth'])
      .toBe('Dente inválido (notação FDI, ex.: 16)')
    expect(quoteFormErrors(form({ items: [item({ tooth: ' 16 ' })] }))).toEqual({})
  })

  it.each([0, -1, 1000, 1.5])('quantidade %s é inválida', (quantity) => {
    expect(quoteFormErrors(form({ items: [item({ quantity })] }))['items[0].quantity']).toBe('Entre 1 e 999')
  })

  it.each([1, 999])('quantidade %s é válida', (quantity) => {
    expect(quoteFormErrors(form({ items: [item({ quantity })] }))).toEqual({})
  })
})

describe('filtros da lista na URL', () => {
  it('lê estado, paciente e página', () => {
    expect(parseQuoteListQuery({ status: 'accepted', patient_id: ' p1 ', page: '3' }))
      .toEqual({ status: 'accepted', patientId: 'p1', page: 3 })
  })

  it('valor inválido ou ausente vira o padrão', () => {
    expect(parseQuoteListQuery({})).toEqual({ status: '', patientId: '', page: 1 })
    expect(parseQuoteListQuery({ status: 'bogus', page: '0' })).toEqual({ status: '', patientId: '', page: 1 })
    expect(parseQuoteListQuery({ page: 'x' }).page).toBe(1)
    expect(parseQuoteListQuery({ page: '1' }).page).toBe(1)
    expect(parseQuoteListQuery({ status: ['draft', 'accepted'] }).status).toBe('draft')
  })

  it('aceita todo estado conhecido', () => {
    for (const s of Object.keys(QUOTE_STATUS_LABEL)) {
      expect(parseQuoteListQuery({ status: s }).status).toBe(s)
    }
  })

  it('ida e volta omite os padrões', () => {
    expect(quoteListRouteQuery({ status: '', patientId: '', page: 1 })).toEqual({})
    expect(quoteListRouteQuery({ status: 'draft', patientId: 'p1', page: 2 }))
      .toEqual({ status: 'draft', patient_id: 'p1', page: '2' })
  })
})
