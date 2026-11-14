import { beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises } from '@vue/test-utils'
import { mountSuspended } from '@nuxt/test-utils/runtime'
import Odontogram3D from '~/components/odontogram/Odontogram3D.client.vue'
import { FakeViewer } from './fakeViewer'

vi.mock('~/utils/odontogram3d/gl/viewer', async () => {
  const { FakeViewer: Fake } = await import('./fakeViewer')
  return { Viewer: Fake }
})

async function mountWithViewer(props: { readonly?: boolean }) {
  const w = await mountSuspended(Odontogram3D, { props: { marks: [], ...props } })
  await vi.waitFor(() => expect(FakeViewer.instances).toHaveLength(1), { timeout: 10_000 })
  await flushPromises()
  return { w, viewer: FakeViewer.instances[0]! }
}

describe('Odontogram3D: somente leitura', () => {
  beforeEach(() => {
    FakeViewer.instances.length = 0
  })

  it('avisa o Viewer, mostra a dica de girar e esconde os controles de edição', async () => {
    const { w, viewer } = await mountWithViewer({ readonly: true })
    expect(viewer.setReadonly).toHaveBeenCalledWith(true)
    expect(w.text()).toContain('Arraste para girar.')
    expect(w.text()).toContain('O modelo 3D é ilustrativo.')
    expect(w.text()).not.toContain('Abertura da boca')
  })

  it('fora da apresentação o aviso de ilustrativo continua com um dente selecionado', async () => {
    const { w } = await mountWithViewer({})
    await w.setProps({ selectedTooth: 11 })
    expect(w.text()).toContain('O modelo 3D é ilustrativo.')
  })

  it('não emite select nem clear', async () => {
    const { w, viewer } = await mountWithViewer({ readonly: true })
    viewer.handlers.onSelect(11, 'buccal')
    viewer.handlers.onSelect(null, null)
    expect(w.emitted('select')).toBeUndefined()
    expect(w.emitted('clear')).toBeUndefined()
  })

  it('fora da apresentação emite select e clear', async () => {
    const { w, viewer } = await mountWithViewer({})
    expect(viewer.setReadonly).toHaveBeenCalledWith(false)
    viewer.handlers.onSelect(11, 'buccal')
    viewer.handlers.onSelect(null, null)
    expect(w.emitted('select')).toEqual([[11, 'buccal']])
    expect(w.emitted('clear')).toHaveLength(1)
  })

  it('acompanha a troca da propriedade', async () => {
    const { w, viewer } = await mountWithViewer({ readonly: true })
    await w.setProps({ readonly: false })
    expect(viewer.setReadonly).toHaveBeenLastCalledWith(false)
  })
})
