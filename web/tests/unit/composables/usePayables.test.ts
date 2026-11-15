import { describe, expect, it } from 'vitest'
import {
  defaultPayableFilter, emptyPayableForm, filterToQuery, formToPayableInput, payableFormErrors, PAYABLE_PAGE_SIZE
} from '~/composables/usePayables'
import type { PayableForm } from '~/composables/usePayables'

const form = (patch: Partial<PayableForm> = {}): PayableForm => ({
  ...emptyPayableForm(), description: 'Aluguel da sala', amount: '5.200,00', due_date: '2026-12-05', ...patch
})

describe('defaultPayableFilter', () => {
  it('em aberto, próximos 30 dias, sem categoria nem busca', () => {
    expect(defaultPayableFilter()).toEqual({ status: 'open', due: '30d', category: '', q: '' })
  })
})

describe('filterToQuery', () => {
  it('omite categoria e busca vazias', () => {
    expect(filterToQuery(defaultPayableFilter())).toEqual({ status: 'open', due: '30d' })
  })

  it('envia categoria e busca aparada', () => {
    expect(filterToQuery({ status: 'paid', due: 'all', category: 'lab', q: '  coroa ' }))
      .toEqual({ status: 'paid', due: 'all', category: 'lab', q: 'coroa' })
  })

  it('busca só com espaços não é enviada', () => {
    expect(filterToQuery({ ...defaultPayableFilter(), q: '   ' })).not.toHaveProperty('q')
  })
})

describe('emptyPayableForm', () => {
  it('categoria Outras, sem repetição e sem forma', () => {
    expect(emptyPayableForm()).toEqual({
      description: '', supplier: '', category: 'other', amount: '', due_date: '',
      method: undefined, recurrence: 'none', notes: ''
    })
  })
})

describe('payableFormErrors', () => {
  it('formulário completo não tem erro', () => {
    expect(payableFormErrors(form())).toEqual({})
  })

  it('descrição, valor e vencimento são obrigatórios', () => {
    expect(payableFormErrors(emptyPayableForm())).toEqual({
      description: 'Campo obrigatório',
      amount_cents: 'Informe um valor, como 150,00',
      due_date: 'Campo obrigatório'
    })
  })

  it('descrição só com espaços é vazia', () => {
    expect(payableFormErrors(form({ description: '   ' })).description).toBe('Campo obrigatório')
  })

  it.each([
    ['200 caracteres cabem', 200, undefined],
    ['201 caracteres não cabem', 201, 'Deve ter no máximo 200 caracteres']
  ])('descrição: %s', (_, length, expected) => {
    expect(payableFormErrors(form({ description: 'a'.repeat(length) })).description).toBe(expected)
  })

  it.each([
    [200, undefined], [201, 'Deve ter no máximo 200 caracteres']
  ])('fornecedor com %i caracteres', (length, expected) => {
    expect(payableFormErrors(form({ supplier: 'a'.repeat(length) })).supplier).toBe(expected)
  })

  it('espaços nas pontas não contam no limite', () => {
    expect(payableFormErrors(form({ supplier: ` ${'a'.repeat(200)} `, notes: ` ${'a'.repeat(2000)} ` }))).toEqual({})
  })

  it.each([
    [2000, undefined], [2001, 'Deve ter no máximo 2000 caracteres']
  ])('observações com %i caracteres', (length, expected) => {
    expect(payableFormErrors(form({ notes: 'a'.repeat(length) })).notes).toBe(expected)
  })

  it.each([
    ['0,00', 'Deve ser maior que zero'],
    ['abc', 'Informe um valor, como 150,00'],
    ['1.000.000.000,01', 'O valor é alto demais']
  ])('valor %s', (amount, expected) => {
    expect(payableFormErrors(form({ amount })).amount_cents).toBe(expected)
  })

  it('o teto de R$ 1 bilhão ainda vale', () => {
    expect(payableFormErrors(form({ amount: '1.000.000.000,00' }))).toEqual({})
  })
})

describe('formToPayableInput', () => {
  it('só com o obrigatório não envia texto vazio nem forma', () => {
    expect(formToPayableInput(form())).toEqual({
      description: 'Aluguel da sala', category: 'other', amount_cents: 520000, due_date: '2026-12-05', recurrence: 'none'
    })
  })

  it('apara os textos e envia o que foi preenchido', () => {
    expect(formToPayableInput(form({
      description: ' Aluguel ', supplier: ' Imobiliária ', category: 'rent', method: 'boleto',
      recurrence: 'monthly', notes: ' ok '
    }))).toEqual({
      description: 'Aluguel', supplier: 'Imobiliária', category: 'rent', amount_cents: 520000,
      due_date: '2026-12-05', method: 'boleto', recurrence: 'monthly', notes: 'ok'
    })
  })

  it('valor em reais vira centavos', () => {
    expect(formToPayableInput(form({ amount: 'R$ 12,5' })).amount_cents).toBe(1250)
  })
})

describe('PAYABLE_PAGE_SIZE', () => {
  it('50 linhas por página', () => {
    expect(PAYABLE_PAGE_SIZE).toBe(50)
  })
})
