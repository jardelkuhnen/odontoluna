import { describe, expect, it } from 'vitest'
import { mountSuspended } from '@nuxt/test-utils/runtime'
import PatientAlertsBanner from '~/components/patients/PatientAlertsBanner.vue'
import type { Anamnesis } from '~/types/api'

// JBK-164: uma faixa por severidade, sempre ícone + texto + cor (design-system §7.1).
const base: Anamnesis = {
  patient_id: 'p1', allergies: [], conditions: [], medications: '', asa_status: 'I',
  clinical_alerts: '', notes: '', updated_by: 'u1', updated_by_name: 'Dra. Ana', updated_at: '2026-11-12T12:00:00Z'
}

const mount = (props: Record<string, unknown>) => mountSuspended(PatientAlertsBanner, { props: props as never })

describe('PatientAlertsBanner', () => {
  it('carregando: não mostra nada', async () => {
    const w = await mount({ anamnesis: undefined })
    expect(w.find('[data-testid="patient-alerts"]').exists()).toBe(false)
  })

  it('sem anamnese: aviso info; "Preencher" só para quem edita', async () => {
    const reception = await mount({ anamnesis: null })
    expect(reception.get('[data-testid="alerts-empty"]').text()).toContain('Anamnese não preenchida')
    expect(reception.text()).not.toContain('Preencher')

    const dentist = await mount({ anamnesis: null, canEdit: true })
    await dentist.get('[data-testid="alerts-empty"] button').trigger('click')
    expect(dentist.emitted('edit')).toHaveLength(1)
  })

  it('anamnese parcial (sem conditions, allergies ou clinical_alerts): renderiza sem erro', async () => {
    const partial = { patient_id: 'p1', asa_status: 'I', updated_by_name: 'Dra. Ana', updated_at: '2026-11-12T12:00:00Z' }
    const clear = await mount({ anamnesis: partial })
    expect(clear.get('[data-testid="alerts-clear"]').text()).toContain('Sem alertas clínicos')

    const allergy = await mount({ anamnesis: { ...partial, allergies: ['Látex'] } })
    expect(allergy.get('[data-testid="alerts-danger"]').text()).toContain('Alergia: Látex')

    const empty = await mount({ anamnesis: {} })
    expect(empty.find('[data-testid="alerts-danger"]').exists()).toBe(false)
    expect(empty.find('[data-testid="alerts-warning"]').exists()).toBe(false)
  })

  it('anamnese sem alerta: linha neutra com data e autor', async () => {
    const w = await mount({ anamnesis: { ...base, conditions: ['smoker'] } })
    expect(w.get('[data-testid="alerts-clear"]').text()).toBe('Sem alertas clínicos · anamnese atualizada em 12/11/2026 por Dra. Ana')
    expect(w.find('[data-testid="alerts-danger"]').exists()).toBe(false)
  })

  it('crítico e atenção em faixas separadas, com papel de alerta e status', async () => {
    const w = await mount({
      anamnesis: { ...base, allergies: ['Penicilina', 'Látex'], conditions: ['anticoagulants', 'hypertension'], asa_status: 'II', clinical_alerts: 'Sangra' }
    })
    const danger = w.get('[data-testid="alerts-danger"]')
    expect(danger.attributes('role')).toBe('alert')
    expect(danger.classes()).toContain('alert-surface-danger')
    expect(danger.text()).toContain('Alergia: Penicilina, Látex')
    expect(danger.text()).toContain('Usa anticoagulante')
    expect(danger.text()).toContain('Alerta: Sangra')
    expect(danger.find('svg, [class*="i-lucide"]').exists()).toBe(true)

    const warning = w.get('[data-testid="alerts-warning"]')
    expect(warning.attributes('role')).toBe('status')
    expect(warning.classes()).toContain('alert-surface-warning')
    expect(warning.text()).toContain('Hipertensão')
    expect(warning.text()).toContain('ASA II')
    expect(warning.text()).not.toContain('Ver anamnese')

    await danger.get('button').trigger('click')
    expect(w.emitted('open')).toHaveLength(1)
  })

  it('só atenção: o link fica na faixa de atenção', async () => {
    const w = await mount({ anamnesis: { ...base, conditions: ['pregnant'] } })
    expect(w.find('[data-testid="alerts-danger"]').exists()).toBe(false)
    await w.get('[data-testid="alerts-warning"] button').trigger('click')
    expect(w.emitted('open')).toHaveLength(1)
  })

  it('compacto com destino: link para a ficha e alerta rápido embaixo', async () => {
    const w = await mount({ anamnesis: { ...base, allergies: ['Látex'], clinical_alerts: 'Sangra' }, compact: true, to: '/patients/p1' })
    const link = w.get('[data-testid="alerts-danger"] a')
    expect(link.attributes('href')).toBe('/patients/p1')
    await link.trigger('click')
    expect(w.emitted('link-click')).toHaveLength(1)
    expect(w.get('[data-testid="alerts-danger"]').text()).not.toContain('Alerta: Sangra')
    expect(w.text()).toContain('Alerta: Sangra')
  })

  it('sem link na prévia do formulário', async () => {
    const w = await mount({ anamnesis: { ...base, allergies: ['Látex'], conditions: ['diabetes'] }, noLink: true })
    expect(w.text()).not.toContain('Ver anamnese')
  })
})
