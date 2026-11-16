import { describe, expect, it } from 'vitest'
import type { Installment } from '~/types/installments'
import type { Receivable, ReceivableGroups, ReceivableOrigin } from '~/types/receivables'
import {
  agingRows, displayCents, groupReceivables, installmentReceiveSummary, methodText, originText, partialPaymentHint,
  indicatorHint, progressWidth, receivableKey, receivableStatusText, receivablesCsvName, receivablesFooter, receiveFormDefaults,
  receiveSummaryOf
} from '~/utils/receivables'

const origin = (patch: Partial<ReceivableOrigin> = {}): ReceivableOrigin => ({
  quote_number: null, installment_number: null, installment_count: null, plan_number: null, procedure_name: null, ...patch
})

function receivable(patch: Partial<Receivable> = {}): Receivable {
  return {
    kind: 'installment', quote_id: 'q1', visit_charge_id: null, patient_id: 'p1', patient_name: 'Fernanda Lima Ribeiro',
    origin: origin({ quote_number: 42, installment_number: 2, installment_count: 6 }), due_date: '2026-11-05', paid_on: null,
    method: 'boleto', installments: null, amount_cents: 45000, open_cents: 45000, status: 'overdue', days: 8, ...patch
  }
}

const groups: ReceivableGroups = {
  overdue: { count: 4, total_cents: 155000 },
  due_today: { count: 2, total_cents: 105500 },
  upcoming: { count: 4, total_cents: 289000 },
  paid: { count: 5, total_cents: 475000 }
}

describe('indicatorHint', () => {
  it.each([
    ['sem contas', 0, undefined, 'Nenhuma parcela'],
    ['sem contas, com pacientes', 0, 0, 'Nenhuma parcela'],
    ['uma conta', 1, undefined, '1 parcela'],
    ['várias contas', 2, undefined, '2 parcelas'],
    ['uma parcela e um paciente', 1, 1, '1 parcela · 1 paciente'],
    ['várias parcelas, um paciente', 4, 1, '4 parcelas · 1 paciente'],
    ['várias parcelas e pacientes', 4, 3, '4 parcelas · 3 pacientes'],
    ['uma parcela, vários pacientes (dado incoerente, mas o texto não esconde)', 1, 2, '1 parcela · 2 pacientes']
  ] as const)('%s', (_, count, patients, expected) => {
    expect(indicatorHint(count, patients)).toBe(expected)
  })
})

describe('originText', () => {
  it.each([
    ['parcela', 'installment', origin({ quote_number: 42, installment_number: 2, installment_count: 6 }), 'Orçamento #0042 · parcela 2 de 6'],
    ['saldo', 'quote_balance', origin({ quote_number: 42 }), 'Orçamento #0042 · saldo'],
    ['visita de plano', 'visit_charge', origin({ procedure_name: 'Manutenção ortodôntica', plan_number: 12 }), 'Manutenção ortodôntica · Plano #0012'],
    ['consulta avulsa', 'visit_charge', origin({ procedure_name: 'Limpeza' }), 'Limpeza · consulta avulsa'],
    ['visita sem procedimento', 'visit_charge', origin({ plan_number: 7 }), 'Consulta · Plano #0007'],
    ['plano 0 não é avulsa', 'visit_charge', origin({ procedure_name: 'Revisão', plan_number: 0 }), 'Revisão · Plano #0000'],
    ['orçamento sem número', 'quote_balance', origin(), 'Orçamento · saldo']
  ] as const)('%s', (_, kind, o, expected) => {
    expect(originText(kind, o)).toBe(expected)
  })
})

describe('methodText', () => {
  it.each([
    ['boleto', null, 'Boleto'],
    ['pix', null, 'PIX'],
    ['credit_card', 3, 'Cartão de crédito · 3x'],
    ['credit_card', null, 'Cartão de crédito'],
    [null, null, '—']
  ] as const)('%s com %s parcelas', (method, installments, expected) => {
    expect(methodText({ method, installments })).toBe(expected)
  })
})

describe('displayCents', () => {
  it('em aberto mostra o que falta', () => {
    expect(displayCents({ status: 'upcoming', amount_cents: 45000, open_cents: 25000 })).toBe(25000)
  })
  it('recebida mostra o valor total', () => {
    expect(displayCents({ status: 'paid', amount_cents: 45000, open_cents: 0 })).toBe(45000)
  })
})

describe('receivableKey', () => {
  it('parcelas do mesmo orçamento têm chaves diferentes', () => {
    const a = receivableKey(receivable())
    const b = receivableKey(receivable({ origin: origin({ installment_number: 3 }) }))
    expect(a).not.toBe(b)
  })
  it('cobrança de visita usa o id da cobrança', () => {
    expect(receivableKey(receivable({ kind: 'visit_charge', quote_id: null, visit_charge_id: 'v9', origin: origin() })))
      .toBe('visit_charge:v9:0')
  })
  it('parcela', () => {
    expect(receivableKey(receivable())).toBe('installment:q1:2')
  })
})

describe('groupReceivables', () => {
  it('quitadas viram "Recebidas em <mês>" com os totais do resumo', () => {
    const rows = [
      receivable({ status: 'paid', due_date: '2026-11-02' }),
      receivable({ status: 'overdue', due_date: '2026-11-05' }),
      receivable({ status: 'due_today', due_date: '2026-11-13' })
    ]
    const result = groupReceivables(rows, groups)
    expect(result.map(g => g.title)).toEqual(['Vencidas', 'Hoje · 13/11', 'Recebidas em novembro'])
    expect(result.map(g => [g.count, g.totalCents])).toEqual([[4, 155000], [2, 105500], [5, 475000]])
  })
})

describe('receivablesFooter', () => {
  it.each([
    ['open', '10 parcelas em aberto', 549500],
    ['overdue', '4 parcelas vencidas', 155000],
    ['paid', '5 parcelas recebidas em novembro', 475000],
    ['all', '15 parcelas', 1024500]
  ] as const)('filtro %s', (status, text, totalCents) => {
    expect(receivablesFooter(status, groups, '2026-11-13')).toEqual({ text, totalCents })
  })

  it('singular', () => {
    const one: ReceivableGroups = {
      overdue: { count: 1, total_cents: 10 }, due_today: { count: 0, total_cents: 0 },
      upcoming: { count: 0, total_cents: 0 }, paid: { count: 1, total_cents: 20 }
    }
    expect(receivablesFooter('overdue', one, '2026-11-13').text).toBe('1 parcela vencida')
    expect(receivablesFooter('paid', one, '2026-12-01').text).toBe('1 parcela recebida em dezembro')
    expect(receivablesFooter('open', one, '2026-11-13').text).toBe('1 parcela em aberto')
  })
})

describe('receivablesCsvName', () => {
  it('leva a data', () => {
    expect(receivablesCsvName('2026-11-13')).toBe('contas-a-receber-2026-11-13.csv')
  })
})

describe('agingRows', () => {
  const aging = [
    { band: '1_30', count: 3, total_cents: 95000 },
    { band: '31_60', count: 1, total_cents: 60000 },
    { band: '61_90', count: 0, total_cents: 0 },
    { band: 'over_90', count: 1, total_cents: 1000 }
  ] as const

  it('rótulos, textos e cores', () => {
    const rows = agingRows([...aging])
    expect(rows.map(r => r.label)).toEqual(['1 a 30 dias', '31 a 60 dias', '61 a 90 dias', 'Mais de 90 dias'])
    expect(rows.map(r => r.countText)).toEqual(['3 parcelas', '1 parcela', 'Nenhuma parcela', '1 parcela'])
    expect(rows.map(r => r.role)).toEqual(['warning', 'danger', 'danger', 'danger'])
  })

  it('a barra é proporcional à maior faixa', () => {
    expect(agingRows([...aging]).map(r => r.percent)).toEqual([100, 63, 0, 1])
  })

  it('sem atraso, todas as barras vazias', () => {
    const rows = agingRows(aging.map(b => ({ ...b, count: 0, total_cents: 0 })))
    expect(rows.map(r => r.percent)).toEqual([0, 0, 0, 0])
    expect(rows.every(r => r.countText === 'Nenhuma parcela')).toBe(true)
  })

  it('sem faixas, nenhuma linha', () => {
    expect(agingRows([])).toEqual([])
  })
})

describe('receiveSummaryOf', () => {
  it('parcela: alvo é o orçamento e o valor é da parcela', () => {
    expect(receiveSummaryOf(receivable({ open_cents: 25000 }))).toEqual({
      target: { quoteId: 'q1' }, patientName: 'Fernanda Lima Ribeiro', origin: 'Orçamento #0042 · parcela 2 de 6',
      dueDate: '2026-11-05', status: 'overdue', days: 8, amountLabel: 'Valor da parcela', unit: 'parcela',
      amountCents: 45000, openCents: 25000, method: 'boleto'
    })
  })

  it('saldo do orçamento: alvo é o orçamento', () => {
    const s = receiveSummaryOf(receivable({ kind: 'quote_balance', origin: origin({ quote_number: 42 }) }))
    expect(s.target).toEqual({ quoteId: 'q1' })
    expect(s.amountLabel).toBe('Saldo do orçamento')
    expect(s.unit).toBe('conta')
  })

  it('cobrança de visita: alvo é a cobrança e a forma começa sem previsão', () => {
    const s = receiveSummaryOf(receivable({
      kind: 'visit_charge', quote_id: null, visit_charge_id: 'v1', method: null,
      origin: origin({ procedure_name: 'Manutenção ortodôntica', plan_number: 12 })
    }))
    expect(s.target).toEqual({ visitChargeId: 'v1' })
    expect(s.amountLabel).toBe('Valor da cobrança')
    expect(s.method).toBeNull()
    expect(s.origin).toBe('Manutenção ortodôntica · Plano #0012')
  })
})

describe('installmentReceiveSummary', () => {
  const quote = { id: 'q1', number: 42, patient_name: 'Fernanda' }
  const installment: Installment = {
    id: 'i2', number: 2, due_date: '2026-11-05', amount_cents: 45000, method: 'pix',
    paid_cents: 20000, open_cents: 25000, status: 'overdue', days: 8
  }

  it('monta o resumo da parcela com o saldo dela', () => {
    expect(installmentReceiveSummary(quote, installment, 6, 160000)).toEqual({
      target: { quoteId: 'q1' }, patientName: 'Fernanda', origin: 'Orçamento #0042 · parcela 2 de 6',
      dueDate: '2026-11-05', status: 'overdue', days: 8, amountLabel: 'Valor da parcela', unit: 'parcela',
      amountCents: 45000, openCents: 25000, method: 'pix'
    })
  })

  it('o saldo do orçamento é o teto', () => {
    expect(installmentReceiveSummary(quote, installment, 6, 10000).openCents).toBe(10000)
  })
})

describe('partialPaymentHint', () => {
  it.each([
    ['parcela', 'Um valor menor que o saldo deixa o restante da parcela em aberto.'],
    ['conta', 'Um valor menor que o saldo deixa o restante da conta em aberto.']
  ] as const)('%s', (unit, expected) => {
    expect(partialPaymentHint(unit)).toBe(expected)
  })
})

describe('receiveFormDefaults', () => {
  it('abre com o valor em aberto, hoje e a forma prevista', () => {
    expect(receiveFormDefaults(45000, 'boleto', '2026-11-13'))
      .toEqual({ method: 'boleto', installments: 1, amount: '450,00', paid_at: '2026-11-13' })
  })

  it('sem forma prevista, PIX', () => {
    expect(receiveFormDefaults(123456, null, '2026-11-13').method).toBe('pix')
    expect(receiveFormDefaults(123456, null, '2026-11-13').amount).toBe('1.234,56')
  })
})

describe('receivableStatusText', () => {
  it.each([
    ['vencida', { status: 'overdue', days: 8, paid_on: null }, 'Vencida há 8 dias'],
    ['vence hoje', { status: 'due_today', days: 0, paid_on: null }, 'Vence hoje'],
    ['a vencer', { status: 'upcoming', days: 1, paid_on: null }, 'Em 1 dia'],
    ['recebida mostra o dia do pagamento, não o vencimento', { status: 'paid', days: 0, paid_on: '2026-11-12' }, 'Recebida em 12/11'],
    ['recebida no primeiro dia do mês', { status: 'paid', days: 0, paid_on: '2026-11-01' }, 'Recebida em 01/11'],
    ['recebida sem a data (API antiga)', { status: 'paid', days: 0, paid_on: null }, 'Recebida'],
    ['em aberto ignora paid_on', { status: 'overdue', days: 2, paid_on: '2026-11-12' }, 'Vencida há 2 dias']
  ] as const)('%s', (_, r, expected) => {
    expect(receivableStatusText(r)).toBe(expected)
  })
})

describe('progressWidth', () => {
  it.each([
    [0, 0], [59, 59], [100, 100], [101, 100], [159, 100], [-5, 0]
  ])('%i%% vira barra de %i%%', (percent, expected) => {
    expect(progressWidth(percent)).toBe(expected)
  })
})
