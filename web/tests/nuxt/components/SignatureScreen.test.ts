import { describe, expect, it } from 'vitest'
import { mountSuspended } from '@nuxt/test-utils/runtime'
import { defineComponent, h } from 'vue'
import SignatureScreen from '~/components/signature/SignatureScreen.vue'
import type { Appointment, PerformedProcedure } from '~/types/api'

const appointment = {
  id: 'a1', patient_name: 'Maria da Silva', dentist_name: 'Dra. Ana',
  starts_at: '2026-11-01T17:00:00Z', ends_at: '2026-11-01T17:30:00Z'
} as Appointment
const procedures = [
  { id: 'l1', procedure_name: 'Limpeza', quantity: 1 },
  { id: 'l2', procedure_name: 'Resina', quantity: 2 }
] as PerformedProcedure[]

// Canvas não existe no ambiente de teste: o campo é trocado por um stub que
// emite o estado "assinado" quando o teste pede e exporta um PNG fixo.
const PadStub = defineComponent({
  emits: ['update:empty'],
  setup(_, { emit, expose }) {
    const state = { cleared: 0 }
    expose({
      clear: () => {
        state.cleared++
        emit('update:empty', true)
      },
      toPng: () => 'data:image/png;base64,QUJD',
      state
    })
    return () => h('button', { 'data-testid': 'pad-stub', 'onClick': () => emit('update:empty', false) })
  }
})

const mount = (props: Record<string, unknown> = {}) => mountSuspended(SignatureScreen, {
  props: { appointment, clinicName: 'Clínica Sorriso', procedures, saving: false, error: null, ...props },
  global: { stubs: { SignaturePad: PadStub, Teleport: true } }
})

const byId = (w: Awaited<ReturnType<typeof mount>>, id: string) => w.get(`[data-testid="${id}"]`)
const consent = (w: Awaited<ReturnType<typeof mount>>) => byId(w, 'signature-consent').trigger('click')

describe('SignatureScreen', () => {
  it('mostra o termo: clínica, paciente, dentista, horário e procedimentos', async () => {
    const w = await mount()
    const text = byId(w, 'signature-term').text()
    expect(text).toContain('Clínica Sorriso')
    expect(text).toContain('Maria da Silva')
    expect(text).toContain('Dra. Ana')
    expect(text).toContain('01/11/2026 14:00 às 14:30')
    expect(byId(w, 'signature-procedures').text()).toContain('Limpeza')
    expect(byId(w, 'signature-procedures').text()).toContain('Resina')
  })

  it('avisa quando não há procedimentos', async () => {
    const w = await mount({ procedures: [] })
    expect(w.find('[data-testid="signature-procedures"]').exists()).toBe(false)
    expect(byId(w, 'signature-term').text()).toContain('Nenhum procedimento registrado.')
  })

  it('Confirmar fica desabilitado até haver assinatura', async () => {
    const w = await mount()
    expect(byId(w, 'signature-confirm').attributes('disabled')).toBeDefined()
    expect(byId(w, 'signature-clear').attributes('disabled')).toBeDefined()

    await byId(w, 'pad-stub').trigger('click')
    await consent(w)
    expect(byId(w, 'signature-confirm').attributes('disabled')).toBeUndefined()
    expect(byId(w, 'signature-clear').attributes('disabled')).toBeUndefined()
  })

  it('Confirmar envia as orientações aparadas e o PNG em base64 puro', async () => {
    const w = await mount()
    await byId(w, 'signature-guidance').setValue('  Evitar alimentos duros.  ')
    await byId(w, 'pad-stub').trigger('click')
    await consent(w)
    await byId(w, 'signature-confirm').trigger('click')
    expect(w.emitted('finish')).toEqual([[{ guidance: 'Evitar alimentos duros.', image: 'QUJD', consent: true }]])
  })

  it('mostra o texto do aceite e, sem marcá-lo, não deixa confirmar nem emite', async () => {
    const w = await mount()
    expect(w.text()).toContain('Li e concordo com o termo de atendimento.')
    await byId(w, 'pad-stub').trigger('click')
    expect(byId(w, 'signature-confirm').attributes('disabled')).toBeDefined()
    await byId(w, 'signature-confirm').trigger('click')
    expect(w.emitted('finish')).toBeUndefined()

    await consent(w)
    expect(byId(w, 'signature-confirm').attributes('disabled')).toBeUndefined()
    await consent(w)
    expect(byId(w, 'signature-confirm').attributes('disabled')).toBeDefined()
  })

  it('Concluir sem assinatura envia null, sem exigir nada', async () => {
    const w = await mount()
    await byId(w, 'signature-skip').trigger('click')
    expect(w.emitted('finish')).toEqual([[null]])
  })

  it('Limpar apaga a assinatura e desabilita o Confirmar de novo', async () => {
    const w = await mount()
    await byId(w, 'pad-stub').trigger('click')
    await consent(w)
    await byId(w, 'signature-clear').trigger('click')
    expect(byId(w, 'signature-confirm').attributes('disabled')).toBeDefined()
  })

  it('orientações acima de 2000 caracteres bloqueiam o Confirmar', async () => {
    const w = await mount()
    await byId(w, 'pad-stub').trigger('click')
    await consent(w)
    await byId(w, 'signature-guidance').setValue('a'.repeat(2001))
    expect(byId(w, 'signature-confirm').attributes('disabled')).toBeDefined()
    expect(w.text()).toContain('No máximo 2000 caracteres')
    await byId(w, 'signature-guidance').setValue('a'.repeat(2000))
    expect(byId(w, 'signature-confirm').attributes('disabled')).toBeUndefined()
  })

  it('mostra o erro da API e trava os botões enquanto salva', async () => {
    const w = await mount({ error: 'Assinatura inválida', saving: true })
    expect(byId(w, 'signature-error').text()).toContain('Assinatura inválida')
    expect(byId(w, 'signature-skip').attributes('disabled')).toBeDefined()
    expect(byId(w, 'signature-back').attributes('disabled')).toBeDefined()
  })

  it('Voltar emite back', async () => {
    const w = await mount()
    await byId(w, 'signature-back').trigger('click')
    expect(w.emitted('back')).toHaveLength(1)
  })
})
