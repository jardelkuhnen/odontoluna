import { describe, expect, it } from 'vitest'
import {
  canAddPlanItem, canDeletePrice, canRegisterSession, formatPlanNumber, formToItemInput, formToPlanInput,
  formToPriceInput, intervalLabel, isPlanEditable, itemFormErrors, itemFormTotal, itemProgressLabel,
  parseItemDiscount, parsePlanListQuery, planActions, planFixedTotalCents,
  planFormErrors, planItemFromProcedure, planItemToForm, planListRouteQuery, planToForm, priceFormErrors,
  PLAN_STATUS_LABEL
} from '~/composables/useTreatmentPlans'
import type { PlanItemForm, PlanForm } from '~/composables/useTreatmentPlans'
import type { PlanItem, PlanStatus, Procedure, TreatmentPlan } from '~/types/api'

const procedure: Procedure = {
  id: 'proc1', category_id: 'c1', code: null, name: 'Instalação', description: null,
  price_cents: 150000, duration_minutes: 60,
  created_at: '2026-01-01T00:00:00Z', updated_at: '2026-01-01T00:00:00Z'
}

function fixedForm(patch: Partial<PlanItemForm> = {}): PlanItemForm {
  return { ...planItemFromProcedure(procedure, 'fixed'), ...patch }
}

function maintForm(patch: Partial<PlanItemForm> = {}): PlanItemForm {
  return { ...planItemFromProcedure(procedure, 'maintenance'), ...patch }
}

const fixedItem: PlanItem = {
  id: 'i1', procedure_id: 'proc1', dentist_id: 'den2', item_type: 'fixed', description: 'Instalação', tooth: '16',
  position: 0, done: false, sessions: 2, unit_price_cents: 150000, discount_cents: 10000, total_cents: 290000,
  interval_days: null, current_price_cents: null, sessions_done: 1, last_session_at: null
}

const maintItem: PlanItem = {
  id: 'i2', procedure_id: 'proc2', dentist_id: null, item_type: 'maintenance', description: 'Manutenção mensal',
  tooth: null, position: 1, done: false, sessions: null, unit_price_cents: null, discount_cents: null,
  total_cents: null, interval_days: 30, current_price_cents: 20000, sessions_done: 6,
  last_session_at: '2026-03-12T15:00:00Z',
  prices: [{ id: 'p1', price_cents: 20000, starts_on: '2026-01-01' }]
}

const plan: TreatmentPlan = {
  id: 'pl1', number: 7, patient_id: 'pat1', patient_name: 'Ana', dentist_id: 'den1', dentist_name: 'Dr. Lia',
  title: 'Aparelho', kind: 'orthodontics', notes: 'Obs', status: 'draft', close_reason: null,
  created_at: '2026-01-01T00:00:00Z', updated_at: '2026-01-01T00:00:00Z', items: [fixedItem, maintItem],
  maintenance_interval_days: 30, next_maintenance: null
}

describe('planActions', () => {
  it.each<[PlanStatus, string[]]>([
    ['draft', ['confirm', 'close']],
    ['pending', ['close']],
    ['active', ['complete', 'close']],
    ['completed', []],
    ['closed', ['reopen']]
  ])('%s → %j', (status, expected) => {
    expect(planActions(status).map(a => a.action)).toEqual(expected)
  })

  it('cada ação tem rótulo em pt-BR', () => {
    expect(planActions('draft').map(a => a.label)).toEqual(['Gerar orçamento', 'Encerrar'])
    expect(planActions('closed').map(a => a.label)).toEqual(['Reabrir'])
  })
})

describe('regras de estado', () => {
  it.each<[PlanStatus, boolean, boolean, boolean]>([
    // estado, editável, aceita item novo, aceita sessão
    ['draft', true, true, false],
    ['pending', false, false, false],
    ['active', false, true, true],
    ['completed', false, false, false],
    ['closed', false, false, false]
  ])('%s', (status, editable, addable, session) => {
    expect(isPlanEditable(status)).toBe(editable)
    expect(canAddPlanItem(status)).toBe(addable)
    expect(canRegisterSession(status)).toBe(session)
  })

  it('todo estado tem rótulo', () => {
    expect(Object.keys(PLAN_STATUS_LABEL)).toHaveLength(5)
  })
})

describe('formatação', () => {
  it.each([[1, '#0001'], [42, '#0042'], [12345, '#12345']])('formatPlanNumber(%d) → %s', (n, expected) => {
    expect(formatPlanNumber(n)).toBe(expected)
  })

  it('intervalLabel', () => {
    expect(intervalLabel(30)).toBe('a cada 30 dias')
    expect(intervalLabel(1)).toBe('a cada dia')
  })
})

describe('progresso', () => {
  it('item fixo mostra feitas/previstas', () => {
    expect(itemProgressLabel(fixedItem)).toBe('1/2 sessões')
    expect(itemProgressLabel({ ...fixedItem, sessions_done: 0 })).toBe('0/2 sessões')
  })

  it('manutenção mostra N manutenções e a data da última', () => {
    expect(itemProgressLabel(maintItem)).toBe('6 manutenções, última em 12/03')
    expect(itemProgressLabel({ ...maintItem, sessions_done: 1 })).toBe('1 manutenção, última em 12/03')
    expect(itemProgressLabel({ ...maintItem, sessions_done: 1, last_session_at: null })).toBe('1 manutenção')
    expect(itemProgressLabel({ ...maintItem, sessions_done: 0, last_session_at: null })).toBe('Nenhuma manutenção ainda')
  })

  it('a data da última usa o fuso de São Paulo', () => {
    // 01:00 UTC de 13/03 ainda é 12/03 em São Paulo.
    expect(itemProgressLabel({ ...maintItem, last_session_at: '2026-03-13T01:00:00Z' })).toBe('6 manutenções, última em 12/03')
  })

  it('o total do orçamento soma só os itens fixos', () => {
    expect(planFixedTotalCents([fixedItem, maintItem, { ...fixedItem, total_cents: 30000 }])).toBe(320000)
    expect(planFixedTotalCents([maintItem])).toBe(0)
    expect(planFixedTotalCents([])).toBe(0)
  })
})

describe('formulário do plano', () => {
  const form = (patch: Partial<PlanForm> = {}): PlanForm => ({ ...planToForm(plan), ...patch })

  it('planToForm e formToPlanInput', () => {
    expect(planToForm(plan)).toEqual({
      patient_id: 'pat1', dentist_id: 'den1', title: 'Aparelho', kind: 'orthodontics', notes: 'Obs',
      maintenance_interval_days: 30
    })
    expect(formToPlanInput(form({ title: '  Novo  ', notes: '   ' }))).toEqual({
      patient_id: 'pat1', dentist_id: 'den1', title: 'Novo', kind: 'orthodontics', notes: null,
      maintenance_interval_days: 30
    })
    // Campo vazio no formulário usa o padrão de 30 dias.
    expect(formToPlanInput(form({ maintenance_interval_days: null })).maintenance_interval_days).toBe(30)
    expect(formToPlanInput(form({ maintenance_interval_days: 45 })).maintenance_interval_days).toBe(45)
    expect(planToForm({ ...plan, notes: null }).notes).toBe('')
  })

  it('planFormErrors aponta o que falta', () => {
    expect(planFormErrors(form())).toEqual({})
    expect(planFormErrors(form({ maintenance_interval_days: null }))).toEqual({})
    expect(planFormErrors(form({ patient_id: '', dentist_id: '', title: '  ' }))).toEqual({
      patient_id: 'Escolha o paciente', dentist_id: 'Campo obrigatório', title: 'Campo obrigatório'
    })
  })

  it.each([0, -1, 366, 1.5])('planFormErrors recusa intervalo de %s dias', (days) => {
    expect(planFormErrors(form({ maintenance_interval_days: days }))).toEqual({
      maintenance_interval_days: 'Informe de 1 a 365 dias'
    })
  })

  it.each([1, 30, 365])('planFormErrors aceita intervalo de %s dias', (days) => {
    expect(planFormErrors(form({ maintenance_interval_days: days }))).toEqual({})
  })
})

describe('formulário do item', () => {
  it('planItemFromProcedure começa fixo com 1 sessão ou manutenção a cada 30 dias', () => {
    expect(fixedForm()).toMatchObject({ item_type: 'fixed', sessions: 1, unit_price_cents: 150000, name: 'Instalação' })
    expect(maintForm()).toMatchObject({ item_type: 'maintenance', interval_days: 30 })
  })

  it('planItemToForm lê o item do plano', () => {
    expect(planItemToForm(fixedItem)).toMatchObject({
      item_type: 'fixed', tooth: '16', dentist_id: 'den2', sessions: 2, unit_price_cents: 150000, discount: '100,00'
    })
    expect(planItemToForm({ ...fixedItem, discount_cents: 0, dentist_id: null, tooth: null })).toMatchObject({
      discount: '', dentist_id: '', tooth: ''
    })
    expect(planItemToForm(maintItem)).toMatchObject({
      item_type: 'maintenance', interval_days: 30, unit_price_cents: 20000, sessions: 1
    })
  })

  it('parseItemDiscount', () => {
    expect(parseItemDiscount('')).toBe(0)
    expect(parseItemDiscount('  ')).toBe(0)
    expect(parseItemDiscount('150,50')).toBe(15050)
    expect(parseItemDiscount('abc')).toBeNull()
  })

  it('itemFormTotal: sessões × preço − desconto', () => {
    expect(itemFormTotal(fixedForm({ sessions: 3, discount: '100,00' }))).toBe(440000)
    expect(itemFormTotal(fixedForm({ sessions: 1 }))).toBe(150000)
  })

  it('formToItemInput zera o que não vale para o tipo', () => {
    expect(formToItemInput(fixedForm({ sessions: 2, discount: '10,00', tooth: ' 16 ', description: ' x ', interval_days: 99 }))).toEqual({
      procedure_id: 'proc1', dentist_id: null, item_type: 'fixed', description: 'x', tooth: '16',
      sessions: 2, discount_cents: 1000, interval_days: 0
    })
    expect(formToItemInput(maintForm({ sessions: 5, discount: '10,00', dentist_id: 'den2', interval_days: 15 }))).toEqual({
      procedure_id: 'proc1', dentist_id: 'den2', item_type: 'maintenance', description: null, tooth: null,
      sessions: 0, discount_cents: 0, interval_days: 15
    })
  })

  describe('itemFormErrors', () => {
    it('item válido não tem erro', () => {
      expect(itemFormErrors(fixedForm({ sessions: 60, tooth: '48' }))).toEqual({})
      expect(itemFormErrors(maintForm({ interval_days: 365 }))).toEqual({})
    })

    it.each([0, 61, 1.5, -1])('sessões %s fora de 1–60', (sessions) => {
      expect(itemFormErrors(fixedForm({ sessions }))).toEqual({ sessions: 'Entre 1 e 60' })
    })

    it.each([0, 366, 2.5])('intervalo %s fora de 1–365', (interval_days) => {
      expect(itemFormErrors(maintForm({ interval_days }))).toEqual({ interval_days: 'Entre 1 e 365 dias' })
    })

    it('manutenção não valida sessões nem desconto, e item fixo não valida intervalo', () => {
      expect(itemFormErrors(maintForm({ sessions: 0, discount: 'abc' }))).toEqual({})
      expect(itemFormErrors(fixedForm({ interval_days: 0 }))).toEqual({})
    })

    it('desconto: formato e teto no valor bruto', () => {
      expect(itemFormErrors(fixedForm({ discount: 'abc' }))).toEqual({ discount_cents: 'Informe um valor, como 150,00' })
      expect(itemFormErrors(fixedForm({ sessions: 2, discount: '3.000,00' }))).toEqual({}) // = bruto
      expect(itemFormErrors(fixedForm({ sessions: 2, discount: '3.000,01' }))).toEqual({
        discount_cents: 'Não pode ser maior que o valor do item'
      })
    })

    it('dente FDI e procedimento obrigatório', () => {
      expect(itemFormErrors(fixedForm({ tooth: '99' }))).toEqual({ tooth: 'Dente inválido (notação FDI, ex.: 16)' })
      expect(itemFormErrors(fixedForm({ tooth: '' }))).toEqual({})
      expect(itemFormErrors(fixedForm({ procedure_id: '' }))).toEqual({ procedure_id: 'Escolha o procedimento' })
    })
  })
})

describe('reajuste', () => {
  const today = '2026-10-31'

  it('priceFormErrors', () => {
    expect(priceFormErrors({ price: '220,00', starts_on: '2027-01-01' }, today)).toEqual({})
    expect(priceFormErrors({ price: '220,00', starts_on: today }, today)).toEqual({}) // hoje vale
    expect(priceFormErrors({ price: '220,00', starts_on: '2026-10-30' }, today)).toEqual({ starts_on: 'Não pode ser anterior a hoje' })
    expect(priceFormErrors({ price: '220,00', starts_on: '' }, today)).toEqual({ starts_on: 'Campo obrigatório' })
    expect(priceFormErrors({ price: 'abc', starts_on: today }, today)).toEqual({ price_cents: 'Informe um valor, como 220,00' })
    expect(priceFormErrors({ price: '0', starts_on: today }, today)).toEqual({ price_cents: 'Deve ser maior que zero' })
  })

  it('formToPriceInput converte para centavos', () => {
    expect(formToPriceInput({ price: '220,00', starts_on: '2027-01-01' })).toEqual({ price_cents: 22000, starts_on: '2027-01-01' })
    expect(formToPriceInput({ price: '1.234,56', starts_on: '2027-01-01' }).price_cents).toBe(123456)
  })

  it('só apaga reajuste que ainda não começou', () => {
    expect(canDeletePrice('2026-11-01', '2026-10-31')).toBe(true)
    expect(canDeletePrice('2026-10-31', '2026-10-31')).toBe(false)
    expect(canDeletePrice('2026-01-01', '2026-10-31')).toBe(false)
  })
})

describe('filtros da lista', () => {
  it('parsePlanListQuery lê a URL e ignora valor inválido', () => {
    expect(parsePlanListQuery({})).toEqual({ status: '', patientId: '', page: 1 })
    expect(parsePlanListQuery({ status: 'active', patient_id: ' p1 ', page: '3' })).toEqual({
      status: 'active', patientId: 'p1', page: 3
    })
    expect(parsePlanListQuery({ status: 'nope', page: 'x' })).toEqual({ status: '', patientId: '', page: 1 })
    expect(parsePlanListQuery({ page: '0' }).page).toBe(1)
    expect(parsePlanListQuery({ status: ['closed', 'active'] }).status).toBe('closed')
  })

  it('planListRouteQuery omite os padrões e inverte o parse', () => {
    expect(planListRouteQuery({ status: '', patientId: '', page: 1 })).toEqual({})
    const q = { status: 'pending' as const, patientId: 'p1', page: 2 }
    expect(planListRouteQuery(q)).toEqual({ status: 'pending', patient_id: 'p1', page: '2' })
    expect(parsePlanListQuery(planListRouteQuery(q))).toEqual(q)
  })
})
