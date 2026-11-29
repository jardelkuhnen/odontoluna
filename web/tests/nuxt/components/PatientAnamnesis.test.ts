import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { mockNuxtImport, mountSuspended } from '@nuxt/test-utils/runtime'
import { flushPromises } from '@vue/test-utils'
import PatientAnamnesisCard from '~/components/patients/PatientAnamnesisCard.vue'
import PatientAnamnesisModal from '~/components/patients/PatientAnamnesisModal.vue'
import { ApiError } from '~/composables/useApi'
import type { Anamnesis } from '~/types/api'

type Call = [string, { method?: string, body?: Record<string, unknown> }?]
const { fetchMock, toastAdd } = vi.hoisted(() => ({
  fetchMock: vi.fn<(...args: Call) => Promise<unknown>>(),
  toastAdd: vi.fn()
}))
mockNuxtImport('$fetch', () => fetchMock)
mockNuxtImport('useToast', () => () => ({ add: toastAdd }))

const saved: Anamnesis = {
  patient_id: 'p1', allergies: ['Penicilina', 'Iodo'], conditions: ['anticoagulants', 'smoker'], medications: 'Varfarina',
  asa_status: 'II', clinical_alerts: 'Sangra', notes: 'Apendicectomia', updated_by: 'u1', updated_by_name: 'Dra. Ana',
  updated_at: '2026-11-12T12:00:00Z'
}

const mounted: { unmount: () => void }[] = []
afterEach(() => {
  while (mounted.length) mounted.pop()!.unmount()
})
beforeEach(() => {
  fetchMock.mockReset()
  toastAdd.mockReset()
})

describe('PatientAnamnesisCard', () => {
  it('mostra os campos, a ASA e quem atualizou; quem edita vê o botão', async () => {
    const w = await mountSuspended(PatientAnamnesisCard, { props: { anamnesis: saved, canEdit: true } })
    const text = w.text()
    for (const s of ['Penicilina', 'Iodo', 'Usa anticoagulante', 'Fumante', 'Varfarina', 'ASA II · doença sistêmica leve', 'Sangra', 'Apendicectomia', 'Atualizada em 12/11/2026 por Dra. Ana']) {
      expect(text).toContain(s)
    }
    await w.get('[data-testid="edit-anamnesis"]').trigger('click')
    expect(w.emitted('edit')).toHaveLength(1)
    expect(w.find('[data-testid="anamnesis-readonly"]').exists()).toBe(false)
  })

  it('recepção: somente leitura, sem botão', async () => {
    const w = await mountSuspended(PatientAnamnesisCard, { props: { anamnesis: saved, canEdit: false } })
    expect(w.find('[data-testid="edit-anamnesis"]').exists()).toBe(false)
    expect(w.get('[data-testid="anamnesis-readonly"]').text()).toContain('Somente leitura')
    expect(w.text()).toContain('Só admin e dentista alteram a anamnese.')
  })

  it('sem anamnese: convite para preencher; sem nada registrado: "Nenhuma registrada"', async () => {
    const empty = await mountSuspended(PatientAnamnesisCard, { props: { anamnesis: null, canEdit: true } })
    expect(empty.text()).toContain('Anamnese ainda não preenchida.')
    expect(empty.get('[data-testid="edit-anamnesis"]').text()).toBe('Preencher anamnese')

    const clean = await mountSuspended(PatientAnamnesisCard, { props: { anamnesis: { ...saved, allergies: [], conditions: [], medications: '' }, canEdit: true } })
    expect(clean.text()).toContain('Nenhuma registrada')
    expect(clean.text()).toContain('—')
  })
})

describe('PatientAnamnesisModal', () => {
  async function mountModal(anamnesis: Anamnesis | null = saved) {
    const w = await mountSuspended(PatientAnamnesisModal, {
      props: { open: true, patientId: 'p1', patientName: 'Mariana', anamnesis }
    })
    mounted.push(w)
    await flushPromises()
    return w
  }
  const $ = <T extends Element>(sel: string) => document.body.querySelector<T>(sel)
  const click = async (sel: string) => {
    $<HTMLElement>(sel)!.click()
    await flushPromises()
  }

  it('preenche com a anamnese, a prévia acompanha e grava o formulário inteiro', async () => {
    fetchMock.mockImplementation(async (_path, opts) => ({ data: { ...saved, ...opts!.body } }))
    const w = await mountModal()
    expect($<HTMLInputElement>('[data-testid="allergy-Penicilina"]')!.checked).toBe(true)
    expect($<HTMLInputElement>('[data-testid="condition-anticoagulants"]')!.checked).toBe(true)
    expect($('[data-testid="asa-II"]')!.getAttribute('aria-checked')).toBe('true')
    expect($('[data-testid="anamnesis-preview"]')!.textContent).toContain('Alergia: Penicilina, Iodo')

    await click('[data-testid="allergy-Látex"]')
    await click('[data-testid="condition-diabetes"]')
    await click('[data-testid="asa-III"]')
    const preview = $('[data-testid="anamnesis-preview"]')!.textContent
    expect(preview).toContain('Alergia: Penicilina, Látex, Iodo')
    expect(preview).toContain('ASA III')
    expect(preview).toContain('Diabetes')

    await click('[data-testid="save-anamnesis"]')
    expect(fetchMock).toHaveBeenCalledWith('/patients/p1/anamnesis', expect.objectContaining({
      method: 'PUT',
      body: {
        allergies: ['Penicilina', 'Látex', 'Iodo'], conditions: ['diabetes', 'anticoagulants', 'smoker'],
        medications: 'Varfarina', asa_status: 'III', clinical_alerts: 'Sangra', notes: 'Apendicectomia'
      }
    }))
    expect(w.emitted('saved')?.[0]?.[0]).toMatchObject({ asa_status: 'III' })
    expect(w.emitted('update:open')?.[0]).toEqual([false])
    expect(toastAdd).toHaveBeenCalledWith(expect.objectContaining({ title: 'Anamnese salva' }))
  })

  it('sem anamnese: formulário vazio e prévia "Sem alertas clínicos"', async () => {
    await mountModal(null)
    expect($('[data-testid="anamnesis-preview"]')!.textContent).toContain('Sem alertas clínicos')
    expect($('[data-testid="asa-I"]')!.getAttribute('aria-checked')).toBe('true')
    await click('[data-testid="condition-pregnant"]')
    expect($('[data-testid="anamnesis-preview"]')!.textContent).toContain('Gestante')
  })

  it('erro de validação da API fica no campo e o modal continua aberto', async () => {
    fetchMock.mockRejectedValue(new ApiError(422, 'validation_error', 'Dados inválidos', { allergies: 'Informe até 30 alergias' }))
    const w = await mountModal()
    await click('[data-testid="save-anamnesis"]')
    expect(document.body.textContent).toContain('Informe até 30 alergias')
    expect(w.emitted('saved')).toBeUndefined()
  })

  it('erro sem campo aparece no topo do formulário', async () => {
    fetchMock.mockRejectedValue(new ApiError(409, 'conflict', 'Conflito ao salvar', {}))
    await mountModal()
    await click('[data-testid="save-anamnesis"]')
    expect(document.body.textContent).toContain('Conflito ao salvar')
  })
})
