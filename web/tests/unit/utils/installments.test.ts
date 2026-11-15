import { describe, expect, it } from 'vitest'
import {
  addMonths, firstOpenIndex, installmentsSubtitle, installmentStatusRole, installmentStatusText, isPartlyPaid,
  monthlyDueDates, openCents, splitCents, totalDifference, totalDifferenceText
} from '~/utils/installments'
import type { Installment } from '~/types/installments'

function installment(patch: Partial<Installment> = {}): Installment {
  return {
    id: 'i1', number: 1, due_date: '2026-10-05', amount_cents: 45000, method: 'boleto',
    paid_cents: 0, open_cents: 45000, status: 'upcoming', days: 22, ...patch
  }
}

describe('splitCents', () => {
  it.each([
    [100000, 3, [33333, 33333, 33334]],
    [270000, 6, [45000, 45000, 45000, 45000, 45000, 45000]],
    [100000, 1, [100000]],
    [10, 3, [3, 3, 4]],
    [2, 3, [0, 0, 2]],
    [0, 2, [0, 0]],
    [100000, 0, []],
    [100000, -1, []]
  ])('%i em %i → %j', (total, count, want) => {
    expect(splitCents(total, count)).toEqual(want)
  })

  it('a soma devolve sempre o total', () => {
    for (const [total, count] of [[99999, 7], [1, 24], [123457, 12]] as const) {
      expect(splitCents(total, count).reduce((a, b) => a + b, 0)).toBe(total)
    }
  })
})

describe('addMonths', () => {
  it.each([
    ['2026-10-05', 0, '2026-10-05'],
    ['2026-10-05', 1, '2026-11-05'],
    ['2026-10-05', 3, '2027-01-05'],
    ['2026-12-31', 1, '2027-01-31'],
    ['2026-01-31', 1, '2026-02-28'],
    ['2028-01-31', 1, '2028-02-29'],
    ['2026-01-31', 2, '2026-03-31'],
    ['2026-01-30', 1, '2026-02-28'],
    ['2026-03-31', 1, '2026-04-30'],
    ['2026-01-15', 12, '2027-01-15'],
    ['2026-01-15', 25, '2028-02-15']
  ])('%s + %i → %s', (date, months, want) => {
    expect(addMonths(date, months)).toBe(want)
  })

  it.each(['', '2026-1-5', '05/10/2026', 'abc'])('data inválida %j → vazio', (date) => {
    expect(addMonths(date, 1)).toBe('')
  })
})

describe('monthlyDueDates', () => {
  it('um por mês, contado sempre do primeiro (o dia 31 volta ao 31)', () => {
    expect(monthlyDueDates('2026-01-31', 4)).toEqual(['2026-01-31', '2026-02-28', '2026-03-31', '2026-04-30'])
  })
  it('à vista tem só o primeiro vencimento', () => {
    expect(monthlyDueDates('2026-10-05', 1)).toEqual(['2026-10-05'])
  })
  it('sem data, vencimentos vazios', () => {
    expect(monthlyDueDates('', 2)).toEqual(['', ''])
  })
  it('quantidade zero ou negativa → lista vazia', () => {
    expect(monthlyDueDates('2026-10-05', 0)).toEqual([])
    expect(monthlyDueDates('2026-10-05', -2)).toEqual([])
  })
})

describe('totalDifference', () => {
  it.each([
    [100000, 100000, { kind: 'equal' }],
    [100000, 95000, { kind: 'missing', cents: 5000 }],
    [100000, 105000, { kind: 'excess', cents: 5000 }],
    [100000, 99999, { kind: 'missing', cents: 1 }],
    [100000, 100001, { kind: 'excess', cents: 1 }],
    [0, 0, { kind: 'equal' }]
  ])('total %i, soma %i → %j', (total, sum, want) => {
    expect(totalDifference(total, sum)).toEqual(want)
  })
})

describe('totalDifferenceText', () => {
  const norm = (s: string) => s.replace(/\s/g, ' ')
  it.each([
    [{ kind: 'equal' }, 'Igual ao total do orçamento'],
    [{ kind: 'missing', cents: 5000 }, 'Faltam R$ 50,00 para o total'],
    [{ kind: 'excess', cents: 5000 }, 'Passou R$ 50,00 do total']
  ] as const)('%j → %s', (diff, want) => {
    expect(norm(totalDifferenceText(diff))).toBe(want)
  })
})

describe('installmentStatusText', () => {
  it.each([
    ['paid', 0, 'Recebida'],
    ['overdue', 8, 'Vencida há 8 dias'],
    ['overdue', 1, 'Vencida há 1 dia'],
    ['due_today', 0, 'Vence hoje'],
    ['upcoming', 22, 'Em 22 dias'],
    ['upcoming', 1, 'Em 1 dia']
  ] as const)('%s/%i → %s', (status, days, want) => {
    expect(installmentStatusText(status, days)).toBe(want)
  })
})

describe('installmentStatusRole', () => {
  it.each([
    ['paid', 'success'],
    ['overdue', 'danger'],
    ['due_today', 'warning'],
    ['upcoming', 'neutral']
  ] as const)('%s → %s', (status, want) => {
    expect(installmentStatusRole(status)).toBe(want)
  })
})

describe('openCents e installmentsSubtitle', () => {
  const norm = (s: string) => s.replace(/\s/g, ' ')
  const paid = installment({ paid_cents: 45000, open_cents: 0, status: 'paid' })
  const open = (n: number) => installment({ id: `o${n}`, number: n })

  it('soma só o que está em aberto', () => {
    expect(openCents([paid, open(2), open(3)])).toBe(90000)
    expect(openCents([])).toBe(0)
  })
  it('mostra a quantidade e o valor em aberto', () => {
    expect(norm(installmentsSubtitle([paid, open(2), open(3), open(4), open(5), open(6)])))
      .toBe('6 parcelas · R$ 2.250,00 em aberto')
  })
  it('tudo recebido → quitado', () => {
    expect(installmentsSubtitle([paid, paid])).toBe('2 parcelas · quitado')
  })
  it('uma parcela fica no singular', () => {
    expect(installmentsSubtitle([paid])).toBe('1 parcela · quitado')
  })
})

describe('firstOpenIndex', () => {
  const paid = installment({ open_cents: 0, paid_cents: 45000, status: 'paid' })
  const open = installment()
  it('a primeira em aberto, mesmo com parcelas pagas antes e depois', () => {
    expect(firstOpenIndex([paid, paid, open, paid, open])).toBe(2)
  })
  it('paga em parte também está em aberto', () => {
    expect(firstOpenIndex([paid, installment({ paid_cents: 10000, open_cents: 35000 })])).toBe(1)
  })
  it.each([[[]], [[paid, paid]]])('nada em aberto → -1 (%#)', (list) => {
    expect(firstOpenIndex(list)).toBe(-1)
  })
})

describe('isPartlyPaid', () => {
  it.each([
    [0, 45000, false],
    [10000, 35000, true],
    [45000, 0, false],
    [0, 0, false]
  ])('pago %i, aberto %i → %s', (paid, open, want) => {
    expect(isPartlyPaid({ paid_cents: paid, open_cents: open })).toBe(want)
  })
})
