import { describe, expect, it } from 'vitest'
import {
  alertsSummary, anamnesisToForm, asaSeverity, asaText, CONDITION_LABEL, CONDITION_OPTIONS,
  formToAnamnesisInput, patientAlerts, toggleItem
} from '~/utils/anamnesis'
import type { Anamnesis } from '~/types/api'

const base: Anamnesis = {
  patient_id: 'p1', allergies: [], conditions: [], medications: '', asa_status: 'I',
  clinical_alerts: '', notes: '', updated_by: 'u1', updated_by_name: 'Dra. Ana', updated_at: '2026-11-12T12:00:00Z'
}

describe('asaSeverity', () => {
  it.each([
    ['I', null], ['II', 'warning'], ['III', 'danger'], ['IV', 'danger']
  ] as const)('ASA %s → %s', (asa, expected) => {
    expect(asaSeverity(asa)).toBe(expected)
  })
})

describe('asaText', () => {
  it('rótulo e descrição', () => {
    expect(asaText('II')).toBe('ASA II · doença sistêmica leve')
    expect(asaText('IV')).toBe('ASA IV · risco constante à vida')
    expect(asaText('V' as never)).toBe('V')
  })
})

describe('CONDITION_OPTIONS', () => {
  it('cobre as 12 condições da API com rótulo', () => {
    expect(CONDITION_OPTIONS).toHaveLength(12)
    expect(CONDITION_LABEL.bleeding_disorder).toBe('Distúrbio de coagulação')
  })

  it('severidade conforme o design system §7.1', () => {
    const by = (s: string | null) => CONDITION_OPTIONS.filter(c => c.severity === s).map(c => c.value).sort()
    expect(by('danger')).toEqual(['anticoagulants', 'bisphosphonates', 'bleeding_disorder', 'heart_disease'])
    expect(by('warning')).toEqual(['diabetes', 'hypertension', 'pregnant'])
    expect(by(null)).toEqual(['hepatitis', 'hiv', 'lactating', 'pacemaker', 'smoker'])
  })
})

describe('patientAlerts', () => {
  it('sem alerta: as duas faixas null', () => {
    expect(patientAlerts(base)).toEqual({ danger: null, warning: null })
    expect(patientAlerts({ ...base, conditions: ['smoker', 'hiv'], clinical_alerts: '   ' })).toEqual({ danger: null, warning: null })
  })

  it('payload parcial: campo ausente conta como vazio, sem lançar erro', () => {
    const none = { danger: null, warning: null }
    expect(patientAlerts({})).toEqual(none)
    expect(patientAlerts([] as never)).toEqual(none)
    expect(patientAlerts({ conditions: undefined, allergies: undefined, clinical_alerts: undefined })).toEqual(none)
    expect(patientAlerts({ allergies: ['Látex'] }).danger).toEqual({ title: 'Alergia: Látex', chips: [], quick: '' })
    expect(patientAlerts({ conditions: ['pregnant', 'heart_disease'] })).toEqual({
      danger: { title: 'Contraindicação', chips: ['Cardiopatia'], quick: '' },
      warning: { chips: ['Gestante'] }
    })
    expect(patientAlerts({ asa_status: 'IV' }).danger?.chips).toEqual(['ASA IV'])
    expect(patientAlerts({ asa_status: 'II' }).warning).toEqual({ chips: ['ASA II'] })
    expect(patientAlerts({ clinical_alerts: ' sangra ' }).danger).toEqual({ title: 'Contraindicação', chips: [], quick: 'sangra' })
  })

  it('alergias no título, contraindicações e ASA III nos chips', () => {
    const a = patientAlerts({
      ...base, allergies: ['Penicilina', 'Látex'], conditions: ['anticoagulants', 'heart_disease', 'smoker'],
      asa_status: 'III', clinical_alerts: ' sangramento '
    })
    expect(a.danger).toEqual({
      title: 'Alergia: Penicilina, Látex', chips: ['Cardiopatia', 'Usa anticoagulante', 'ASA III'], quick: 'sangramento'
    })
    expect(a.warning).toBeNull()
  })

  it('só atenção: gestação, diabetes, hipertensão e ASA II', () => {
    const a = patientAlerts({ ...base, conditions: ['pregnant', 'diabetes', 'hypertension'], asa_status: 'II' })
    expect(a.danger).toBeNull()
    expect(a.warning).toEqual({ chips: ['Hipertensão', 'Diabetes', 'Gestante', 'ASA II'] })
  })

  it('crítico sem alergia vira "Contraindicação"', () => {
    expect(patientAlerts({ ...base, conditions: ['bisphosphonates'] }).danger?.title).toBe('Contraindicação')
    expect(patientAlerts({ ...base, asa_status: 'IV' }).danger).toEqual({ title: 'Contraindicação', chips: ['ASA IV'], quick: '' })
    expect(patientAlerts({ ...base, clinical_alerts: 'x' }).danger).toEqual({ title: 'Contraindicação', chips: [], quick: 'x' })
  })

  it('crítico e atenção juntos', () => {
    const a = patientAlerts({ ...base, allergies: ['Dipirona'], conditions: ['hypertension'], asa_status: 'II' })
    expect(a.danger?.title).toBe('Alergia: Dipirona')
    expect(a.warning?.chips).toEqual(['Hipertensão', 'ASA II'])
  })
})

describe('alertsSummary', () => {
  it('uma linha', () => {
    expect(alertsSummary(patientAlerts({ ...base, allergies: ['Látex'], conditions: ['anticoagulants', 'diabetes'] })))
      .toBe('Alergia: Látex · Usa anticoagulante · +1 atenção')
    expect(alertsSummary(patientAlerts({ ...base, conditions: ['diabetes'], asa_status: 'II' })))
      .toBe('Atenção: Diabetes, ASA II')
    expect(alertsSummary(patientAlerts(base))).toBe('')
  })
})

describe('formulário', () => {
  it('sem anamnese: formulário vazio com ASA I', () => {
    expect(anamnesisToForm(null)).toEqual({
      presetAllergies: [], otherAllergies: '', conditions: [], medications: '', asa_status: 'I', clinical_alerts: '', notes: ''
    })
  })

  it('alergia igual a atalho marca o atalho; as outras vão para o texto', () => {
    const f = anamnesisToForm({
      ...base, allergies: ['penicilina', 'Iodo', 'LÁTEX', 'frutos do mar'], conditions: ['diabetes'],
      medications: 'm', asa_status: 'III', clinical_alerts: 'a', notes: 'n'
    })
    expect(f).toEqual({
      presetAllergies: ['Penicilina', 'Látex'], otherAllergies: 'Iodo, frutos do mar', conditions: ['diabetes'],
      medications: 'm', asa_status: 'III', clinical_alerts: 'a', notes: 'n'
    })
  })

  it('atalho reconhecido mesmo com espaços nas pontas', () => {
    expect(anamnesisToForm({ ...base, allergies: [' penicilina '] }).presetAllergies).toEqual(['Penicilina'])
  })

  it('não altera a lista de condições da anamnese', () => {
    const a = { ...base, conditions: ['hiv' as const] }
    anamnesisToForm(a).conditions.push('smoker')
    expect(a.conditions).toEqual(['hiv'])
  })

  it('corpo da API: atalhos na ordem, outras separadas por vírgula ou ponto e vírgula, textos aparados', () => {
    expect(formToAnamnesisInput({
      presetAllergies: ['Látex', 'Penicilina'], otherAllergies: ' iodo ;  , frutos do mar,',
      conditions: ['smoker', 'hypertension'], medications: ' m ', asa_status: 'II', clinical_alerts: ' a ', notes: ' n '
    })).toEqual({
      allergies: ['Penicilina', 'Látex', 'iodo', 'frutos do mar'], conditions: ['hypertension', 'smoker'],
      medications: 'm', asa_status: 'II', clinical_alerts: 'a', notes: 'n'
    })
  })

  it('ida e volta preserva a anamnese', () => {
    const a: Anamnesis = { ...base, allergies: ['Dipirona', 'Iodo'], conditions: ['diabetes', 'pacemaker'], asa_status: 'II' }
    expect(formToAnamnesisInput(anamnesisToForm(a))).toEqual({
      allergies: ['Dipirona', 'Iodo'], conditions: ['diabetes', 'pacemaker'], medications: '', asa_status: 'II',
      clinical_alerts: '', notes: ''
    })
  })
})

describe('toggleItem', () => {
  it('liga e desliga sem mutar', () => {
    const list = ['a', 'b']
    expect(toggleItem(list, 'c')).toEqual(['a', 'b', 'c'])
    expect(toggleItem(list, 'a')).toEqual(['b'])
    expect(list).toEqual(['a', 'b'])
  })
})
