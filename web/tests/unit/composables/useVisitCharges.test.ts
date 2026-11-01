import { describe, expect, it } from 'vitest'
import {
  activeCharges, chargeNetCents, chargeTitle, discountFormErrors, formToDiscountInput, isReceivable, previewLabel, totalReceivableCents,
  VISIT_CHARGE_STATUS_LABEL, VISIT_CHARGE_STATUS_ROLE
} from '~/composables/useVisitCharges'
import { formatMoney } from '~/utils/format'
import type { VisitCharge } from '~/types/api'

function charge(patch: Partial<VisitCharge> = {}): VisitCharge {
  return {
    id: 'c1', patient_id: 'p', patient_name: 'Ana', kind: 'maintenance', plan_id: 'pl', item_id: 'it',
    procedure_id: 'pr', procedure_name: 'Manutenção mensal', session_id: 's', appointment_id: 'a',
    amount_cents: 20000, discount_cents: 0, discount_reason: null, charge_date: '2026-10-01', status: 'open',
    paid_cents: 0, refunded_cents: 0, due_cents: 20000, cancelled_at: null, cancel_reason: null,
    created_at: '2026-10-01T12:00:00Z', ...patch
  }
}

describe('isReceivable', () => {
  it.each([[20000, true], [1, true], [0, false]])('due %i → %s', (due, want) => {
    expect(isReceivable(charge({ due_cents: due }))).toBe(want)
  })
})

describe('chargeNetCents', () => {
  it('desconta o desconto do valor congelado', () => {
    expect(chargeNetCents(charge({ discount_cents: 5000 }))).toBe(15000)
    expect(chargeNetCents(charge())).toBe(20000)
  })
})

describe('activeCharges e totais', () => {
  const list = [
    charge({ id: 'a' }),
    charge({ id: 'b', status: 'cancelled', due_cents: 0 }),
    charge({ id: 'c', status: 'paid', due_cents: 0 }),
    charge({ id: 'd', due_cents: 5000 })
  ]
  it('tira as canceladas', () => {
    expect(activeCharges(list).map(c => c.id)).toEqual(['a', 'c', 'd'])
  })
  it('soma só o que falta receber', () => {
    expect(totalReceivableCents(list)).toBe(25000)
    expect(totalReceivableCents([])).toBe(0)
  })
})

describe('discountFormErrors', () => {
  const ok = { amount: '50,00', reason: 'Paciente fiel' }
  it('aceita desconto válido, o valor inteiro e o vazio (remove o desconto)', () => {
    expect(discountFormErrors(ok, 20000)).toEqual({})
    expect(discountFormErrors({ ...ok, amount: '200,00' }, 20000)).toEqual({})
    expect(discountFormErrors({ ...ok, amount: '' }, 20000)).toEqual({})
    expect(discountFormErrors({ ...ok, amount: '   ' }, 20000)).toEqual({})
  })
  it.each([
    ['abc', 'Informe um valor, como 50,00'],
    ['200,01', 'O desconto é maior que o valor da cobrança']
  ])('valor %s', (amount, msg) => {
    expect(discountFormErrors({ ...ok, amount }, 20000)).toEqual({ discount_cents: msg })
  })
  it('motivo é obrigatório', () => {
    expect(discountFormErrors({ ...ok, reason: '  ' }, 20000)).toEqual({ reason: 'Campo obrigatório' })
  })
})

describe('formToDiscountInput', () => {
  it('converte reais em centavos e tira espaços do motivo', () => {
    expect(formToDiscountInput({ amount: '1.234,56', reason: ' Cortesia ' })).toEqual({ discount_cents: 123456, reason: 'Cortesia' })
  })
  it('vazio vira zero', () => {
    expect(formToDiscountInput({ amount: ' ', reason: 'x' })).toEqual({ discount_cents: 0, reason: 'x' })
  })
})

describe('rótulos', () => {
  it('todo status tem rótulo e papel', () => {
    for (const s of ['open', 'paid', 'courtesy', 'cancelled'] as const) {
      expect(VISIT_CHARGE_STATUS_LABEL[s]).toBeTruthy()
      expect(VISIT_CHARGE_STATUS_ROLE[s]).toBeTruthy()
    }
    expect(VISIT_CHARGE_STATUS_LABEL.open).toBe('A receber')
  })
})

describe('chargeTitle', () => {
  it('manutenção mostra a origem e o procedimento', () => {
    expect(chargeTitle(charge())).toBe('Manutenção · Manutenção mensal')
  })
  it('consulta avulsa mostra só o procedimento', () => {
    expect(chargeTitle(charge({ kind: 'procedure', plan_id: null, item_id: null, procedure_name: 'Limpeza' }))).toBe('Limpeza')
  })
})

describe('previewLabel', () => {
  const base = { covered: '' as const, quote_number: null, amount_cents: 0 }
  it.each([
    [{ ...base, covered: 'plan' as const }, 'Coberto pelo plano'],
    [{ ...base, covered: 'quote' as const, quote_number: 12 }, 'Coberto pelo orçamento #12'],
    [{ ...base, amount_cents: 15000 }, `A cobrar ${formatMoney(15000)}`],
    [base, 'Sem cobrança']
  ])('%o → %s', (item, want) => {
    expect(previewLabel(item)).toBe(want)
  })
})
