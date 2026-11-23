import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { mockNuxtImport, mountSuspended } from '@nuxt/test-utils/runtime'
import { flushPromises } from '@vue/test-utils'
import PersonalInfoCard from '~/components/patients/PersonalInfoCard.vue'
import ContactInfoCard from '~/components/patients/ContactInfoCard.vue'
import PatientFormModal from '~/components/patients/PatientFormModal.vue'
import { ApiError } from '~/composables/useApi'
import type { Patient } from '~/types/api'

type Call = [string, { method?: string, body?: Record<string, unknown> }?]
const { fetchMock } = vi.hoisted(() => ({ fetchMock: vi.fn<(...args: Call) => Promise<unknown>>() }))
mockNuxtImport('$fetch', () => fetchMock)

// JBK-164: responsável legal (obrigatório para menor) e contato de emergência.
const base: Patient = {
  id: 'p1', full_name: 'Lucas Ribeiro', social_name: null, cpf: null, birth_date: '2017-05-03', sex: null,
  phone: null, whatsapp: null, email: null, zip_code: null, street: null, number: null, complement: null,
  district: null, city: null, state: null, notes: null, guardian_name: null, guardian_cpf: null,
  guardian_phone: null, guardian_relationship: null, emergency_contact_name: null, emergency_contact_phone: null,
  archived_at: null, created_at: '2026-01-01T00:00:00Z', updated_at: '2026-01-01T00:00:00Z'
}
const guardian = { guardian_name: 'Mariana Prado', guardian_cpf: '52998224725', guardian_phone: '5511987654321', guardian_relationship: 'Mãe' }

const mounted: { unmount: () => void }[] = []
afterEach(() => {
  while (mounted.length) mounted.pop()!.unmount()
})
beforeEach(() => fetchMock.mockReset())

describe('PersonalInfoCard — responsável legal', () => {
  it('menor com responsável: seção destacada com nome, parentesco, CPF e telefone', async () => {
    const w = await mountSuspended(PersonalInfoCard, { props: { patient: { ...base, ...guardian }, age: 9 } })
    const s = w.get('[data-testid="guardian-section"]')
    expect(s.classes()).toContain('alert-surface-warning')
    expect(s.text()).toContain('paciente menor de 18 anos')
    expect(s.text()).toContain('Mariana Prado · Mãe')
    expect(s.text()).toContain('529.982.247-25')
    expect(s.text()).toContain('(11) 98765-4321')
  })

  it('menor sem responsável: aviso e atalho para editar', async () => {
    const w = await mountSuspended(PersonalInfoCard, { props: { patient: base, age: 9 } })
    const s = w.get('[data-testid="guardian-section"]')
    expect(s.text()).toContain('Responsável não informado.')
    await s.get('button').trigger('click')
    expect(w.emitted('edit')).toHaveLength(1)
  })

  it('adulto: só aparece se preenchido, sem destaque', async () => {
    const none = await mountSuspended(PersonalInfoCard, { props: { patient: { ...base, birth_date: '1990-01-01' }, age: 36 } })
    expect(none.find('[data-testid="guardian-section"]').exists()).toBe(false)

    const tutored = await mountSuspended(PersonalInfoCard, { props: { patient: { ...base, ...guardian, birth_date: '1990-01-01' }, age: 36 } })
    const s = tutored.get('[data-testid="guardian-section"]')
    expect(s.classes()).not.toContain('alert-surface-warning')
    expect(s.text()).not.toContain('menor de 18')
  })
})

describe('ContactInfoCard — contato de emergência', () => {
  it('mostra nome e telefone formatado', async () => {
    const w = await mountSuspended(ContactInfoCard, {
      props: { patient: { ...base, emergency_contact_name: 'Rafael', emergency_contact_phone: '551134567890' } }
    })
    const s = w.get('[data-testid="emergency-contact"]')
    expect(s.text()).toContain('Rafael')
    expect(s.text()).toContain('(11) 3456-7890')
  })
})

describe('PatientFormModal — responsável legal', () => {
  async function mountForm(patient: Patient | null) {
    const w = await mountSuspended(PatientFormModal, { props: { open: true, patient } })
    mounted.push(w)
    await flushPromises()
    return w
  }
  const $ = (sel: string) => document.body.querySelector<HTMLElement>(sel)

  it('menor: destaque, idade e aviso de obrigatório', async () => {
    await mountForm({ ...base, ...guardian })
    expect($('[data-testid="guardian-form"]')!.className).toContain('alert-surface-warning')
    expect($('[data-testid="guardian-required"]')!.textContent).toContain('menor de 18 anos')
    expect($('[data-testid="form-age"]')!.textContent).toContain('menor de idade')
  })

  it('adulto: seção opcional, sem destaque', async () => {
    await mountForm({ ...base, birth_date: '1990-01-01' })
    expect($('[data-testid="guardian-form"]')!.className).not.toContain('alert-surface-warning')
    expect($('[data-testid="guardian-required"]')).toBeNull()
    expect(document.body.textContent).toContain('Opcional para maiores de idade')
  })

  it('envia responsável e emergência e mostra o erro da API no campo', async () => {
    fetchMock.mockImplementation(async (path, opts) => {
      if (path === '/patients/p1' && opts?.method === 'PUT') {
        throw new ApiError(422, 'validation_error', 'Dados inválidos', { guardian_cpf: 'Informe o CPF ou o telefone do responsável' })
      }
      return { data: null }
    })
    await mountForm({ ...base, guardian_name: 'Mariana', emergency_contact_name: 'Rafael' })
    $('button[type="submit"]')!.click()
    await flushPromises()
    const [, opts] = fetchMock.mock.calls.find(([path, o]) => path === '/patients/p1' && o?.method === 'PUT')!
    expect(opts!.body).toMatchObject({ guardian_name: 'Mariana', guardian_cpf: null, emergency_contact_name: 'Rafael' })
    expect(document.body.textContent).toContain('Informe o CPF ou o telefone do responsável')
  })
})
