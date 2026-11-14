import { describe, expect, it, vi } from 'vitest'
import { flushPromises } from '@vue/test-utils'
import { mountSuspended } from '@nuxt/test-utils/runtime'
import Odontogram3D from '~/components/odontogram/Odontogram3D.client.vue'

describe('Odontogram3D', () => {
  // O happy-dom não tem WebGL: o componente mostra o aviso e não quebra.
  it('sem WebGL, mostra o aviso e esconde os controles', async () => {
    const w = await mountSuspended(Odontogram3D, { props: { marks: [] } })
    await flushPromises()
    await vi.waitFor(() => expect(w.find('[data-testid=odontogram-3d-unsupported]').exists()).toBe(true), { timeout: 10_000 })
    expect(w.text()).toContain('A vista 3D não abriu neste aparelho')
    expect(w.text()).not.toContain('Abertura da boca')
    expect(w.find('[data-testid=structure-open]').exists()).toBe(false)
    expect(w.find('[data-testid^="tooth-label-"]').exists()).toBe(false)
  })

  it('o aviso só aponta para vistas que a tela oferece', async () => {
    const hint = async (readonly: boolean) => {
      const w = await mountSuspended(Odontogram3D, { props: { marks: [], readonly } })
      await flushPromises()
      await vi.waitFor(() => expect(w.find('[data-testid=odontogram-3d-unsupported]').exists()).toBe(true), { timeout: 10_000 })
      return w.get('[data-testid=odontogram-3d-unsupported]').text()
    }
    // Na ficha há o seletor de vistas; na apresentação, só fechar e voltar à ficha.
    expect(await hint(false)).toContain('Use a vista Arcada ou Compacta')
    expect(await hint(true)).toContain('Feche a apresentação e use a vista Arcada ou Compacta na ficha')
  })

  it('expõe screenOf e devolve null sem a vista', async () => {
    const w = await mountSuspended(Odontogram3D, { props: { marks: [] } })
    await flushPromises()
    const vm = w.vm as unknown as { screenOf: (tooth: number) => unknown }
    expect(vm.screenOf(11)).toBeNull()
  })
})
