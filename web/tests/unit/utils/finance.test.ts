import { describe, expect, it } from 'vitest'
import { ApiError } from '~/composables/useApi'
import {
  categoriesPanelTitle, countLabel, FINANCE_DUE_ITEMS, financeTabsFor, footerByStatus, friendlyError, groupByStatus,
  groupPayables, monthName, payablesCsvName, payablesFooter, payableStatusRole, payableStatusText, payableSubtitle,
  percentOf, withCsvBom
} from '~/utils/finance'
import type { Payable, PayableGroups, PayableStatus } from '~/types/payables'
import type { FooterWords } from '~/utils/finance'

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
    ['paid', '3 contas pagas em novembro', 6162],
    ['all', '11 contas', 24398]
  ] as const)('filtro %s', (status, text, totalCents) => {
    expect(payablesFooter(status, groups, '2026-11-13')).toEqual({ text, totalCents })
  })

  it('concorda no singular', () => {
    const one: PayableGroups = {
      overdue: { count: 1, total_cents: 10 }, due_today: { count: 0, total_cents: 0 },
      upcoming: { count: 0, total_cents: 0 }, paid: { count: 1, total_cents: 20 }
    }
    expect(payablesFooter('open', one, '2026-11-13').text).toBe('1 conta em aberto')
    expect(payablesFooter('overdue', one, '2026-11-13').text).toBe('1 conta vencida')
    expect(payablesFooter('paid', one, '2026-12-01').text).toBe('1 conta paga em dezembro')
    expect(payablesFooter('all', one, '2026-11-13').text).toBe('2 contas')
  })

  it('sem contas', () => {
    const none: PayableGroups = {
      overdue: { count: 0, total_cents: 0 }, due_today: { count: 0, total_cents: 0 },
      upcoming: { count: 0, total_cents: 0 }, paid: { count: 0, total_cents: 0 }
    }
    expect(payablesFooter('open', none, '2026-11-13')).toEqual({ text: '0 contas em aberto', totalCents: 0 })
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

describe('groupByStatus', () => {
  it('o rótulo das quitadas vem de quem chama', () => {
    const rows = [payable('paid', '2026-11-02')]
    expect(groupByStatus(rows, groups, 'Recebidas')[0]!.title).toBe('Recebidas em novembro')
    expect(groupByStatus(rows, groups, 'Pagas')[0]!.title).toBe('Pagas em novembro')
  })

  it('o título do grupo de hoje usa o vencimento da primeira linha', () => {
    expect(groupByStatus([payable('due_today', '2026-03-05')], groups, 'Pagas')[0]!.title).toBe('Hoje · 05/03')
  })
})

describe('footerByStatus', () => {
  const w: FooterWords = { noun: ['parcela', 'parcelas'], overdue: ['vencida', 'vencidas'], paid: ['recebida', 'recebidas'] }

  it.each([
    ['open', '8 parcelas em aberto'], ['overdue', '2 parcelas vencidas'], ['paid', '3 parcelas recebidas'], ['all', '11 parcelas']
  ] as const)('filtro %s usa as palavras da aba', (status, text) => {
    expect(footerByStatus(status, groups, w).text).toBe(text)
  })
})

describe('friendlyError', () => {
  it.each([
    [new ApiError(422, 'validation_error', 'Dados inválidos'), 'Dados inválidos'],
    [new ApiError(409, 'conflict', 'Já recebida'), 'Já recebida'],
    [new ApiError(400, 'bad_request', 'Requisição malformada'), 'Requisição malformada']
  ])('erro do usuário mostra a mensagem da API (%#)', (err, expected) => {
    expect(friendlyError(err, 'Falhou')).toBe(expected)
  })

  it.each([
    [new ApiError(0, 'network_error', 'Sem conexão')],
    [new ApiError(403, 'forbidden', 'Sem acesso')],
    [new ApiError(500, 'server_error', 'Erro no servidor')],
    [new ApiError(503, 'server_error', 'Indisponível')],
    [new Error('boom')],
    ['texto']
  ])('rede, 403, 5xx e erro desconhecido usam o texto padrão (%#)', (err) => {
    expect(friendlyError(err, 'Falhou')).toBe('Falhou')
  })

  it('o limite entre erro do usuário e do servidor é 500', () => {
    expect(friendlyError(new ApiError(499, 'x', 'msg'), 'Falhou')).toBe('msg')
    expect(friendlyError(new ApiError(1, 'x', 'msg'), 'Falhou')).toBe('msg')
  })
})

describe('FINANCE_DUE_ITEMS', () => {
  it('rotula o vencimento em minúsculas', () => {
    expect(FINANCE_DUE_ITEMS).toEqual([
      { value: '7d', label: 'Vencimento: próximos 7 dias' },
      { value: '30d', label: 'Vencimento: próximos 30 dias' },
      { value: 'month', label: 'Vencimento: este mês' },
      { value: 'all', label: 'Vencimento: tudo' }
    ])
  })
})
