import { describe, expect, it } from 'vitest'
import {
  amountError, describeMethod, formToPaymentInput, formToRefundInput, paymentFormErrors, refundableCents,
  refundFormErrors, INSTALLMENT_OPTIONS, PAYMENT_METHOD_OPTIONS
} from '~/composables/usePayments'
import type { PaymentForm } from '~/composables/usePayments'
import type { Payment } from '~/types/api'

function payment(patch: Partial<Payment> = {}): Payment {
  return {
    id: 'p1', patient_id: 'pat', quote_id: 'q1', visit_charge_id: null, kind: 'payment', method: 'pix', installments: null,
    amount_cents: 10000, paid_at: '2026-10-01', refund_of_id: null, reason: null, created_by: 'u',
    created_at: '2026-10-01T12:00:00Z', ...patch
  }
}

const form = (patch: Partial<PaymentForm> = {}): PaymentForm =>
  ({ method: 'pix', installments: 1, amount: '100,00', paid_at: '2026-10-01', ...patch })

describe('describeMethod', () => {
  it.each([
    ['pix', null, 'PIX'],
    ['credit_card', 3, 'Cartão de crédito · 3x'],
    ['credit_card', null, 'Cartão de crédito'],
    ['debit_card', 2, 'Cartão de débito']
  ] as const)('%s/%s → %s', (method, n, want) => {
    expect(describeMethod(method, n)).toBe(want)
  })
})

describe('refundableCents', () => {
  const p = payment()
  it('desconta os estornos do próprio pagamento', () => {
    const ledger = [
      p,
      payment({ id: 'r1', kind: 'refund', refund_of_id: 'p1', amount_cents: 3000 }),
      payment({ id: 'r2', kind: 'refund', refund_of_id: 'other', amount_cents: 9000 })
    ]
    expect(refundableCents(p, ledger)).toBe(7000)
  })
  it('estorno não se estorna', () => {
    const r = payment({ id: 'r1', kind: 'refund', refund_of_id: 'p1', amount_cents: 3000 })
    expect(refundableCents(r, [p, r])).toBe(0)
  })
  it('sem estornos, o valor inteiro', () => {
    expect(refundableCents(p, [p])).toBe(10000)
  })
})

describe('amountError', () => {
  it.each([
    ['abc', 'Informe um valor, como 150,00'],
    ['0', 'Deve ser maior que zero'],
    ['0,00', 'Deve ser maior que zero'],
    ['100,01', 'estourou'],
    ['100,00', null],
    ['1,00', null]
  ])('%s', (text, want) => {
    expect(amountError(text, 10000, 'estourou')).toBe(want)
  })
})

describe('paymentFormErrors', () => {
  it('formulário válido não tem erro', () => {
    expect(paymentFormErrors(form(), 10000)).toEqual({})
  })
  it('valor acima do saldo e data vazia', () => {
    expect(paymentFormErrors(form({ amount: '200,00', paid_at: '' }), 10000)).toEqual({
      amount_cents: 'O valor é maior que o saldo devedor',
      paid_at: 'Campo obrigatório'
    })
  })
})

describe('refundFormErrors', () => {
  it('motivo em branco e valor acima do estornável', () => {
    expect(refundFormErrors({ amount: '80,00', reason: '  ' }, 5000)).toEqual({
      amount_cents: 'O valor é maior que o ainda estornável',
      reason: 'Campo obrigatório'
    })
  })
  it('válido', () => {
    expect(refundFormErrors({ amount: '50,00', reason: 'Erro' }, 5000)).toEqual({})
  })
})

describe('formToPaymentInput', () => {
  it('parcelas só no crédito', () => {
    expect(formToPaymentInput({ quoteId: 'q1' }, form({ installments: 6 }))).toEqual({
      quote_id: 'q1', method: 'pix', installments: null, amount_cents: 10000, paid_at: '2026-10-01'
    })
    expect(formToPaymentInput({ quoteId: 'q1' }, form({ method: 'credit_card', installments: 6, amount: '1.234,56' }))).toEqual({
      quote_id: 'q1', method: 'credit_card', installments: 6, amount_cents: 123456, paid_at: '2026-10-01'
    })
  })
})

describe('formToPaymentInput de cobrança de visita', () => {
  it('manda só visit_charge_id', () => {
    expect(formToPaymentInput({ visitChargeId: 'c1' }, form())).toEqual({
      visit_charge_id: 'c1', method: 'pix', installments: null, amount_cents: 10000, paid_at: '2026-10-01'
    })
  })
})

describe('formToRefundInput', () => {
  it('tira espaços do motivo', () => {
    expect(formToRefundInput({ amount: '10,50', reason: ' Erro ' })).toEqual({ amount_cents: 1050, reason: 'Erro' })
  })
})

describe('opções', () => {
  it('seis formas e 24 parcelas, à vista primeiro', () => {
    expect(PAYMENT_METHOD_OPTIONS).toHaveLength(6)
    expect(INSTALLMENT_OPTIONS).toHaveLength(24)
    expect(INSTALLMENT_OPTIONS[0]).toEqual({ value: 1, label: 'À vista' })
    expect(INSTALLMENT_OPTIONS[23]).toEqual({ value: 24, label: '24x' })
  })
})
