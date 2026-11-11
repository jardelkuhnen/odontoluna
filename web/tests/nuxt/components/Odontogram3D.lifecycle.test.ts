import { afterEach, describe, expect, it, vi } from 'vitest'
import { flushPromises } from '@vue/test-utils'
import { mountSuspended } from '@nuxt/test-utils/runtime'
import Odontogram3D from '~/components/odontogram/Odontogram3D.client.vue'
import { FakeViewer } from './fakeViewer'

// O chunk da vista só termina de carregar quando o teste libera o portão.
const gate = vi.hoisted(() => {
  const g = { release: () => {}, promise: Promise.resolve() }
  g.promise = new Promise<void>((resolve) => {
    g.release = resolve
  })
  return g
})

vi.mock('~/utils/odontogram3d/gl/viewer', async () => {
  await gate.promise
  const { FakeViewer: Fake } = await import('./fakeViewer')
  return { Viewer: Fake }
})

afterEach(() => {
  vi.restoreAllMocks()
})

describe('Odontogram3D: desmontar durante o carregamento do chunk', () => {
  it('remove os ouvintes de tema e não cria um Viewer solto', async () => {
    const remove = vi.fn()
    const media = { matches: false, addEventListener: vi.fn(), removeEventListener: remove }
    vi.spyOn(window, 'matchMedia').mockReturnValue(media as unknown as MediaQueryList)
    const disconnect = vi.spyOn(MutationObserver.prototype, 'disconnect')

    const w = await mountSuspended(Odontogram3D, { props: { marks: [] } })
    w.unmount()
    expect(remove).toHaveBeenCalledWith('change', expect.any(Function))
    expect(disconnect).toHaveBeenCalled()

    gate.release()
    await flushPromises()
    await new Promise(resolve => setTimeout(resolve, 20))
    expect(FakeViewer.instances).toHaveLength(0)
  })
})
