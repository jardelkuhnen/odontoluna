import { describe, expect, it } from 'vitest'
import {
  editInstallmentsForm, generateRows, installmentsFormErrors, newInstallmentsForm, quoteInstallmentsKey,
  rowsToInput, rowsTotalCents
} from '~/composables/useInstallments'
import type { InstallmentRow } from '~/composables/useInstallments'
import type { Installment } from '~/types/installments'

const row = (patch: Partial<InstallmentRow> = {}): InstallmentRow =>
  ({ due_date: '2026-10-05', amount: '100,00', method: 'boleto', ...patch })

function installment(patch: Partial<Installment> = {}): Installment {
  return {
    id: 'i1', number: 1, due_date: '2026-10-05', amount_cents: 45000, method: 'boleto',
    paid_cents: 0, open_cents: 45000, status: 'upcoming', days: 22, ...patch
  }
}

describe('quoteInstallmentsKey', () => {
  it('uma chave por orçamento', () => {
    expect(quoteInstallmentsKey('abc')).toBe('quote:abc:installments')
  })
})

describe('generateRows', () => {
  it('R$ 1.000,00 em 3x: a sobra do arredondamento vai para a última', () => {
    expect(generateRows(100000, 3, '2026-01-15', 'boleto')).toEqual([
      { due_date: '2026-01-15', amount: '333,33', method: 'boleto' },
      { due_date: '2026-02-15', amount: '333,33', method: 'boleto' },
      { due_date: '2026-03-15', amount: '333,34', method: 'boleto' }
    ])
  })
  it('primeiro vencimento em 31/01 gera 28/02 e 31/03', () => {
    const dates = generateRows(300000, 3, '2026-01-31', 'pix').map(r => r.due_date)
    expect(dates).toEqual(['2026-01-31', '2026-02-28', '2026-03-31'])
  })
  it('todas as linhas levam a forma escolhida', () => {
    expect(generateRows(1000, 2, '2026-01-15', 'pix').map(r => r.method)).toEqual(['pix', 'pix'])
  })
  it('sem primeiro vencimento, linhas sem data mas com valor', () => {
    expect(generateRows(1000, 2, '', 'pix')).toEqual([
      { due_date: '', amount: '5,00', method: 'pix' },
      { due_date: '', amount: '5,00', method: 'pix' }
    ])
  })
})

describe('newInstallmentsForm', () => {
  it('começa à vista, hoje, no boleto, com o total numa linha', () => {
    expect(newInstallmentsForm(270000, '2026-11-13')).toEqual({
      count: 1,
      first_due: '2026-11-13',
      method: 'boleto',
      rows: [{ due_date: '2026-11-13', amount: '2.700,00', method: 'boleto' }]
    })
  })
})

describe('editInstallmentsForm', () => {
  it('as linhas são as parcelas gravadas e o gerador reflete a primeira', () => {
    const form = editInstallmentsForm([
      installment({ due_date: '2026-10-05', amount_cents: 45000, method: 'pix' }),
      installment({ number: 2, due_date: '2026-11-05', amount_cents: 44000, method: null })
    ])
    expect(form).toEqual({
      count: 2,
      first_due: '2026-10-05',
      method: 'pix',
      rows: [
        { due_date: '2026-10-05', amount: '450,00', method: 'pix' },
        { due_date: '2026-11-05', amount: '440,00', method: 'pix' }
      ]
    })
  })
  it('sem forma na primeira parcela, boleto', () => {
    expect(editInstallmentsForm([installment({ method: null })]).method).toBe('boleto')
  })
  it('lista vazia → formulário vazio', () => {
    expect(editInstallmentsForm([])).toEqual({ count: 0, first_due: '', method: 'boleto', rows: [] })
  })
})

describe('rowsTotalCents', () => {
  it('soma os valores digitados', () => {
    expect(rowsTotalCents([row({ amount: '333,33' }), row({ amount: '1.000,01' })])).toBe(133334)
  })
  it('valor ilegível conta zero', () => {
    expect(rowsTotalCents([row({ amount: '' }), row({ amount: 'abc' }), row({ amount: '5,00' })])).toBe(500)
  })
  it('sem linhas, zero', () => {
    expect(rowsTotalCents([])).toBe(0)
  })
})

describe('installmentsFormErrors', () => {
  it('linhas corretas, sem erro', () => {
    expect(installmentsFormErrors([row(), row({ due_date: '2026-11-05' }), row({ due_date: '2026-11-05' })])).toEqual({})
  })
  it('vencimento vazio é obrigatório, com a chave da API', () => {
    expect(installmentsFormErrors([row(), row({ due_date: '' })]))
      .toEqual({ 'installments[1].due_date': 'Campo obrigatório' })
  })
  it('vencimento anterior ao da parcela anterior', () => {
    expect(installmentsFormErrors([row({ due_date: '2026-11-05' }), row({ due_date: '2026-10-05' })]))
      .toEqual({ 'installments[1].due_date': 'Não pode ser anterior ao vencimento da parcela anterior' })
  })
  it('a primeira parcela não é comparada com nada', () => {
    expect(installmentsFormErrors([row({ due_date: '1999-01-01' })])).toEqual({})
  })
  it('depois de uma data vazia não compara; só a vazia reclama', () => {
    expect(installmentsFormErrors([row({ due_date: '' }), row({ due_date: '2026-10-05' })]))
      .toEqual({ 'installments[0].due_date': 'Campo obrigatório' })
  })
  it.each([
    ['', 'Informe um valor, como 150,00'],
    ['abc', 'Informe um valor, como 150,00'],
    ['0,00', 'Deve ser maior que zero']
  ])('valor %j → %s', (amount, message) => {
    expect(installmentsFormErrors([row({ amount })])).toEqual({ 'installments[0].amount_cents': message })
  })
  it('reúne os erros de várias linhas', () => {
    const errors = installmentsFormErrors([row({ amount: '0' }), row({ due_date: '', amount: '' })])
    expect(Object.keys(errors).sort()).toEqual([
      'installments[0].amount_cents', 'installments[1].amount_cents', 'installments[1].due_date'
    ])
  })
})

describe('rowsToInput', () => {
  it('numera de 1 a n e converte o valor para centavos', () => {
    expect(rowsToInput([row({ amount: '333,33' }), row({ due_date: '2026-11-05', amount: '1.000,00', method: 'pix' })]))
      .toEqual({
        installments: [
          { number: 1, due_date: '2026-10-05', amount_cents: 33333, method: 'boleto' },
          { number: 2, due_date: '2026-11-05', amount_cents: 100000, method: 'pix' }
        ]
      })
  })
})
