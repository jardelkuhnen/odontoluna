import { describe, expect, it } from 'vitest'
import {
  correctionFor, emptyMaterialForm, formatQuantity, formatStock, formToMaterialInput, lowStockLabel,
  materialFormErrors, materialToForm, parseQuantity, quantityToInput, unitLabel, usageDraftErrors, usageToDraft
} from '~/composables/useInventory'
import type { Material, MaterialUsage } from '~/types/api'

const material: Material = {
  id: 'm1', name: 'Luvas', unit: 'pair', min_stock: 10, active: true, balance: 3, below_min: true,
  created_at: '2026-01-01T00:00:00Z', updated_at: '2026-01-01T00:00:00Z'
}

describe('formatQuantity', () => {
  it.each([
    [3, '3'],
    [2.5, '2,5'],
    [0.125, '0,125'],
    [1.0004, '1'],
    [0, '0'],
    [1234.5, '1.234,5'],
    [-2, '−2'],
    [-0.5, '−0,5']
  ])('%d → %s', (n, text) => {
    expect(formatQuantity(n)).toBe(text)
  })
})

describe('unitLabel', () => {
  it.each([
    ['pair', 1, 'par'],
    ['pair', 3, 'pares'],
    ['pair', 1.5, 'pares'],
    ['pair', 0, 'pares'],
    ['box', 1, 'caixa'],
    ['box', 2, 'caixas'],
    ['un', 1, 'un'],
    ['un', 9, 'un'],
    ['ml', 5, 'ml'],
    ['g', 2, 'g']
  ] as const)('%s × %d → %s', (unit, qty, label) => {
    expect(unitLabel(unit, qty)).toBe(label)
  })
})

describe('formatStock e lowStockLabel', () => {
  it('mostra a quantidade com a unidade', () => {
    expect(formatStock(3, 'pair')).toBe('3 pares')
    expect(formatStock(1, 'pair')).toBe('1 par')
    expect(formatStock(2.5, 'g')).toBe('2,5 g')
  })

  it('saldo positivo leva a unidade', () => {
    expect(lowStockLabel(material)).toBe('Luvas (3 pares)')
    expect(lowStockLabel({ ...material, balance: 0 })).toBe('Luvas (0 pares)')
  })

  it('saldo negativo mostra só o número', () => {
    expect(lowStockLabel({ name: 'Elástico', unit: 'un', balance: -2 })).toBe('Elástico (−2)')
  })
})

describe('parseQuantity', () => {
  it.each([
    ['2', 2],
    ['0', 0],
    ['2,5', 2.5],
    ['2.5', 2.5],
    ['  10  ', 10],
    ['0,05', 0.05],
    ['0,125', 0.125],
    ['1.001', 1.001]
  ])('%j → %d', (text, n) => {
    expect(parseQuantity(text)).toBe(n)
  })

  it.each(['', ' ', 'abc', '-1', '1,2345', '0,0001', '1.', ',5', '1,2,3', '1 2'])('%j é inválido', (text) => {
    expect(parseQuantity(text)).toBeNull()
  })
})

describe('parseQuantity com limite de casas', () => {
  it('2 casas rejeita a terceira', () => {
    expect(parseQuantity('1,25', 2)).toBe(1.25)
    expect(parseQuantity('1,125', 2)).toBeNull()
  })
})

describe('quantityToInput', () => {
  it('usa vírgula decimal', () => {
    expect(quantityToInput(2.5)).toBe('2,5')
    expect(quantityToInput(10)).toBe('10')
  })
})

describe('formulário do material', () => {
  it('começa ativo, em unidades, com mínimo 0', () => {
    expect(emptyMaterialForm()).toEqual({ name: '', unit: 'un', min_stock: '0', active: true })
  })

  it('materialToForm e formToMaterialInput fazem o caminho de ida e volta', () => {
    const form = materialToForm({ ...material, min_stock: 2.5 })
    expect(form).toEqual({ name: 'Luvas', unit: 'pair', min_stock: '2,5', active: true })
    expect(formToMaterialInput({ ...form, name: '  Luvas  ' })).toEqual({
      name: 'Luvas', unit: 'pair', min_stock: 2.5, active: true
    })
  })

  it('aponta os campos inválidos', () => {
    expect(materialFormErrors(emptyMaterialForm())).toEqual({ name: 'Campo obrigatório' })
    expect(materialFormErrors({ ...emptyMaterialForm(), name: 'A', min_stock: 'x' }))
      .toEqual({ min_stock: 'Informe um número, como 10 ou 2,5' })
    expect(materialFormErrors({ ...emptyMaterialForm(), name: 'A', min_stock: '' }))
      .toHaveProperty('min_stock')
    expect(materialFormErrors({ ...emptyMaterialForm(), name: 'A' })).toEqual({})
  })
})

describe('correção da baixa', () => {
  const expected: MaterialUsage[] = [
    { material_id: 'a', material_name: 'Elástico', unit: 'un', quantity: 2 },
    { material_id: 'b', material_name: 'Luvas', unit: 'pair', quantity: 1 }
  ]

  it('usageToDraft guarda a quantidade em texto', () => {
    expect(usageToDraft({ ...expected[0]!, quantity: 1.5 })).toEqual({
      material_id: 'a', material_name: 'Elástico', unit: 'un', quantity: '1,5'
    })
  })

  it('sem mudança não envia correção', () => {
    expect(correctionFor(expected, expected.map(usageToDraft))).toBeNull()
    // A ordem das linhas não conta.
    expect(correctionFor(expected, expected.map(usageToDraft).reverse())).toBeNull()
  })

  it('quantidade diferente envia a lista completa', () => {
    const rows = expected.map(usageToDraft)
    rows[0]!.quantity = '3'
    expect(correctionFor(expected, rows)).toEqual([
      { material_id: 'a', quantity: 3 },
      { material_id: 'b', quantity: 1 }
    ])
  })

  it('linha removida ou acrescentada é correção', () => {
    const rows = expected.map(usageToDraft)
    expect(correctionFor(expected, rows.slice(1))).toEqual([{ material_id: 'b', quantity: 1 }])
    expect(correctionFor(expected, [])).toEqual([])
    expect(correctionFor(expected, [...rows, { material_id: 'c', material_name: 'X', unit: 'un', quantity: '1' }]))
      .toHaveLength(3)
  })

  it('sem ficha e sem linhas não há correção; com linha nova há', () => {
    expect(correctionFor([], [])).toBeNull()
    expect(correctionFor([], [{ material_id: 'c', material_name: 'X', unit: 'un', quantity: '1' }]))
      .toEqual([{ material_id: 'c', quantity: 1 }])
  })

  it('usageDraftErrors exige quantidade maior que zero', () => {
    const base = { material_id: 'a', material_name: 'A', unit: 'un' as const }
    expect(usageDraftErrors([
      { ...base, quantity: '2' },
      { ...base, quantity: '0' },
      { ...base, quantity: '' },
      { ...base, quantity: '1,5' }
    ])).toEqual({
      1: 'Informe uma quantidade maior que zero',
      2: 'Informe uma quantidade maior que zero'
    })
  })
})
