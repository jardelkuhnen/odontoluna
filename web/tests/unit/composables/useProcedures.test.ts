import { describe, expect, it } from 'vitest'
import {
  centsToPriceInput, emptyProcedureForm, formatDuration, formToProcedureInput, parsePriceToCents,
  parseProcedureListQuery, procedureListRouteQuery, procedureToForm
} from '~/composables/useProcedures'
import type { Procedure } from '~/types/api'

const procedure: Procedure = {
  id: 'p1', category_id: 'c1', code: 'D01', name: 'Limpeza', description: 'Profilaxia',
  price_cents: 123456, duration_minutes: 45,
  created_at: '2026-01-01T00:00:00Z', updated_at: '2026-01-01T00:00:00Z'
}

describe('parsePriceToCents', () => {
  it.each([
    ['150', 15000],
    ['0', 0],
    ['150,5', 15050],
    ['150,05', 15005],
    ['1.234,56', 123456],
    ['R$ 80,50', 8050],
    ['  80  ', 8000],
    ['1.000.000', 100000000]
  ])('%s → %d', (text, cents) => {
    expect(parsePriceToCents(text)).toBe(cents)
  })

  it.each(['', '  ', 'abc', '-5', '1,234', '10,', ',50', '1.23', '12.34,00', '1.2345,00', '10 20'])(
    '%j é inválido', (text) => {
      expect(parsePriceToCents(text)).toBeNull()
    }
  )
})

describe('centsToPriceInput', () => {
  it.each([
    [0, '0,00'],
    [5, '0,05'],
    [15000, '150,00'],
    [123456, '1.234,56']
  ])('%d → %s', (cents, text) => {
    expect(centsToPriceInput(cents)).toBe(text)
  })

  it('ida e volta preserva o valor', () => {
    expect(parsePriceToCents(centsToPriceInput(123456))).toBe(123456)
  })
})

describe('formatDuration', () => {
  it.each([[5, '5 min'], [45, '45 min'], [60, '1h'], [90, '1h30'], [125, '2h05']])(
    '%d → %s', (minutes, text) => {
      expect(formatDuration(minutes)).toBe(text)
    }
  )
})

describe('formulário', () => {
  it('vazio começa com 30 min e a categoria informada', () => {
    expect(emptyProcedureForm('c9')).toEqual({
      category_id: 'c9', code: '', name: '', description: '', price: '', duration_minutes: 30
    })
    expect(emptyProcedureForm().category_id).toBe('')
  })

  it('procedimento → formulário → entrada da API', () => {
    const form = procedureToForm(procedure)
    expect(form.price).toBe('1.234,56')
    expect(formToProcedureInput(form)).toEqual({
      category_id: 'c1', code: 'D01', name: 'Limpeza', description: 'Profilaxia',
      price_cents: 123456, duration_minutes: 45
    })
  })

  it('campos opcionais nulos voltam como vazio e saem como null', () => {
    const form = procedureToForm({ ...procedure, code: null, description: null })
    expect(form.code).toBe('')
    expect(form.description).toBe('')
    const input = formToProcedureInput({ ...form, code: '  ', description: ' ', name: '  Limpeza ' })
    expect(input.code).toBeNull()
    expect(input.description).toBeNull()
    expect(input.name).toBe('Limpeza')
  })

  it('preço inválido sai null para a tela barrar', () => {
    expect(formToProcedureInput({ ...emptyProcedureForm('c1'), name: 'X', price: 'abc' }).price_cents).toBeNull()
  })
})

describe('filtros da lista', () => {
  it('lê a URL', () => {
    expect(parseProcedureListQuery({ q: ' canal ', category_id: 'c1', page: '3' }))
      .toEqual({ q: 'canal', categoryId: 'c1', page: 3 })
  })

  it.each([undefined, '', '0', '1', '-2', 'x', '2.5'])('página %j vira 1 (ou valor válido)', (page) => {
    expect(parseProcedureListQuery({ page }).page).toBe(page === '2.5' ? 2 : 1)
  })

  it('usa o primeiro valor de parâmetro repetido', () => {
    expect(parseProcedureListQuery({ q: ['a', 'b'] }).q).toBe('a')
  })

  it('escreve só o que difere do padrão', () => {
    expect(procedureListRouteQuery({ q: '', categoryId: '', page: 1 })).toEqual({})
    expect(procedureListRouteQuery({ q: 'a', categoryId: 'c1', page: 2 }))
      .toEqual({ q: 'a', category_id: 'c1', page: '2' })
  })
})
