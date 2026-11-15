import { describe, expect, it } from 'vitest'
import {
  categoriesPanelTitle, countLabel, financeTabsFor, groupPayables, monthName, payablesCsvName, payablesFooter,
  payableStatusRole, payableStatusText, payableSubtitle, percentOf, withCsvBom
} from '~/utils/finance'
import type { Payable, PayableGroups, PayableStatus } from '~/types/payables'

function payable(status: PayableStatus, due: string, patch: Partial<Payable> = {}): Payable {
  return {
    id: `${status}-${due}`, description: 'Conta', supplier: null, category: 'other', amount_cents: 1000, due_date: due,
    method: null, recurrence: 'none', notes: null, status, days: 0, paid_at: null, paid_by: null, created_by: 'u',
    previous_id: null, attachment: null, created_at: '2026-11-01T12:00:00Z', ...patch
  }
}

const groups: PayableGroups = {
  overdue: { count: 2, total_cents: 5000 },
  due_today: { count: 1, total_cents: 1236 },
  upcoming: { count: 5, total_cents: 12000 },
  paid: { count: 3, total_cents: 6162 }
}

describe('countLabel', () => {
  it.each([
    [0, '0 contas'], [1, '1 conta'], [2, '2 contas']
  ])('%i', (n, expected) => {
    expect(countLabel(n, 'conta', 'contas')).toBe(expected)
  })
})

describe('payableStatusText', () => {
  it.each([
    ['overdue', 1, 'Vencida há 1 dia'],
    ['overdue', 3, 'Vencida há 3 dias'],
    ['due_today', 0, 'Vence hoje'],
    ['upcoming', 1, 'Em 1 dia'],
    ['upcoming', 17, 'Em 17 dias'],
    ['paid', 0, 'Paga']
  ] as const)('%s com %i dias', (status, days, expected) => {
    expect(payableStatusText(status, days)).toBe(expected)
  })
})

describe('payableStatusRole', () => {
  it.each([
    ['overdue', 'danger'], ['due_today', 'warning'], ['upcoming', 'neutral'], ['paid', 'success']
  ] as const)('%s', (status, role) => {
    expect(payableStatusRole(status)).toBe(role)
  })
})

describe('monthName', () => {
  it.each([
    ['2026-01-31', 'janeiro'], ['2026-11-13', 'novembro'], ['2026-12-01', 'dezembro']
  ])('%s', (date, name) => {
    expect(monthName(date)).toBe(name)
  })
})

describe('categoriesPanelTitle', () => {
  it('capitaliza o mês', () => {
    expect(categoriesPanelTitle('2026-11-13')).toBe('Novembro por categoria')
  })
})

describe('percentOf', () => {
  it.each([
    [0, 100, 0], [40, 100, 40], [6162, 15265, 40], [1, 3, 33], [2, 3, 67], [150, 100, 100], [10, 0, 0], [-5, 100, 0], [5, -10, 0]
  ])('%i de %i = %i', (part, whole, expected) => {
    expect(percentOf(part, whole)).toBe(expected)
  })
})

describe('groupPayables', () => {
  it('ordena Vencidas, Hoje, Próximos dias e Pagas com os totais do resumo', () => {
    const items = [
      payable('paid', '2026-11-02'),
      payable('upcoming', '2026-11-15'),
      payable('overdue', '2026-11-10'),
      payable('due_today', '2026-11-13'),
      payable('upcoming', '2026-11-20')
    ]
    const result = groupPayables(items, groups)
    expect(result.map(g => g.status)).toEqual(['overdue', 'due_today', 'upcoming', 'paid'])
    expect(result.map(g => g.title)).toEqual(['Vencidas', 'Hoje · 13/11', 'Próximos dias', 'Pagas em novembro'])
    expect(result.map(g => g.count)).toEqual([2, 1, 5, 3])
    expect(result.map(g => g.totalCents)).toEqual([5000, 1236, 12000, 6162])
    expect(result[2]!.items.map(p => p.due_date)).toEqual(['2026-11-15', '2026-11-20'])
  })

  it('não mostra grupo sem linha na página', () => {
    const result = groupPayables([payable('upcoming', '2026-11-15')], groups)
    expect(result.map(g => g.status)).toEqual(['upcoming'])
  })

  it('página vazia, nenhum grupo', () => {
    expect(groupPayables([], groups)).toEqual([])
  })
})

describe('payablesFooter', () => {
  it.each([
    ['open', '8 contas em aberto', 18236],
    ['overdue', '2 contas vencidas', 5000],
    ['paid', '3 contas pagas', 6162],
    ['all', '11 contas', 24398]
  ] as const)('filtro %s', (status, text, totalCents) => {
    expect(payablesFooter(status, groups)).toEqual({ text, totalCents })
  })

  it('concorda no singular', () => {
    const one: PayableGroups = {
      overdue: { count: 1, total_cents: 10 }, due_today: { count: 0, total_cents: 0 },
      upcoming: { count: 0, total_cents: 0 }, paid: { count: 1, total_cents: 20 }
    }
    expect(payablesFooter('open', one).text).toBe('1 conta em aberto')
    expect(payablesFooter('overdue', one).text).toBe('1 conta vencida')
    expect(payablesFooter('paid', one).text).toBe('1 conta paga')
    expect(payablesFooter('all', one).text).toBe('2 contas')
  })

  it('sem contas', () => {
    const none: PayableGroups = {
      overdue: { count: 0, total_cents: 0 }, due_today: { count: 0, total_cents: 0 },
      upcoming: { count: 0, total_cents: 0 }, paid: { count: 0, total_cents: 0 }
    }
    expect(payablesFooter('open', none)).toEqual({ text: '0 contas em aberto', totalCents: 0 })
  })
})

describe('payableSubtitle', () => {
  it.each([
    [{ supplier: 'Concessionária de energia', recurrence: 'monthly' }, 'Concessionária de energia · mensal'],
    [{ supplier: 'Lab', recurrence: 'none' }, 'Lab'],
    [{ supplier: null, recurrence: 'weekly' }, 'semanal'],
    [{ supplier: null, recurrence: 'yearly' }, 'anual'],
    [{ supplier: null, recurrence: 'none' }, '']
  ] as const)('%j', (p, expected) => {
    expect(payableSubtitle(p)).toBe(expected)
  })
})

describe('financeTabsFor', () => {
  it('admin vê as duas abas, A receber primeiro', () => {
    expect(financeTabsFor('admin').map(t => t.value)).toEqual(['receivables', 'payables'])
  })

  it('recepção só vê A receber', () => {
    expect(financeTabsFor('reception').map(t => t.to)).toEqual(['/finance/receivables'])
  })

  it('dentista e sem papel não veem abas', () => {
    expect(financeTabsFor('dentist')).toEqual([])
    expect(financeTabsFor(undefined)).toEqual([])
  })
})

describe('payablesCsvName', () => {
  it('leva a data', () => {
    expect(payablesCsvName('2026-11-13')).toBe('contas-a-pagar-2026-11-13.csv')
  })
})

describe('withCsvBom', () => {
  it('acrescenta o BOM quando falta', () => {
    expect(withCsvBom('a;b')).toBe('﻿a;b')
  })

  it('não duplica o BOM', () => {
    expect(withCsvBom('﻿a;b')).toBe('﻿a;b')
  })
})
