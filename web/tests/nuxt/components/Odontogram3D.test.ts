import { describe, expect, it } from 'vitest'
import { flushPromises } from '@vue/test-utils'
import { mountSuspended } from '@nuxt/test-utils/runtime'
import Odontogram3D from '~/components/odontogram/Odontogram3D.client.vue'

describe('Odontogram3D', () => {
  // O happy-dom não tem WebGL: o componente mostra o aviso e não quebra.
  it('sem WebGL, mostra o aviso e esconde os controles', async () => {
    const w = await mountSuspended(Odontogram3D, { props: { marks: [] } })
    await flushPromises()
    await new Promise(resolve => setTimeout(resolve, 50))
    expect(w.find('[data-testid=odontogram-3d-unsupported]').exists()).toBe(true)
    expect(w.text()).toContain('A vista 3D não abriu neste aparelho')
    expect(w.text()).not.toContain('Abertura da boca')
    expect(w.find('[data-testid^="tooth-label-"]').exists()).toBe(false)
  })

  it('expõe screenOf e devolve null sem a vista', async () => {
    const w = await mountSuspended(Odontogram3D, { props: { marks: [] } })
    await flushPromises()
    const vm = w.vm as unknown as { screenOf: (tooth: number) => unknown }
    expect(vm.screenOf(11)).toBeNull()
  })
})
