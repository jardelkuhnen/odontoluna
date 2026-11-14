import { beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises } from '@vue/test-utils'
import { mountSuspended } from '@nuxt/test-utils/runtime'
import Odontogram3D from '~/components/odontogram/Odontogram3D.client.vue'
import type { OdontogramMark } from '~/types/api'
import { FakeViewer } from './fakeViewer'

vi.mock('~/utils/odontogram3d/gl/viewer', async () => {
  const { FakeViewer: Fake } = await import('./fakeViewer')
  return { Viewer: Fake }
})

const cavity: OdontogramMark = {
  id: 'm1', tooth: 16, kind: 'cavity', status: 'planned', surface: 'occlusal', created_at: '', updated_at: ''
}

async function mountWithViewer(props: { selectedTooth?: number | null, selectedSurface?: 'buccal' | null } = {}) {
  const w = await mountSuspended(Odontogram3D, { props: { marks: [cavity], ...props } })
  await vi.waitFor(() => expect(FakeViewer.instances).toHaveLength(1), { timeout: 10_000 })
  await flushPromises()
  return { w, viewer: FakeViewer.instances[0]! }
}

describe('Odontogram3D: acessibilidade', () => {
  beforeEach(() => {
    FakeViewer.instances.length = 0
  })

  it('o canvas é um widget focável com nome e dica associados', async () => {
    const { w } = await mountWithViewer()
    const canvas = w.get('[data-testid=odontogram-3d-canvas]')
    expect(canvas.attributes('role')).toBe('application')
    expect(canvas.attributes('tabindex')).toBe('0')
    expect(canvas.attributes('aria-label')).toBe('Odontograma em 3D')
    const hint = w.get(`#${canvas.attributes('aria-describedby')}`)
    expect(hint.text()).toContain('setas')
  })

  it('anuncia dente e face a cada mudança da seleção', async () => {
    const { w } = await mountWithViewer()
    const live = () => w.get('[aria-live=polite]').text()
    expect(live()).toBe('')

    await w.setProps({ selectedTooth: 16, selectedSurface: null })
    expect(live()).toBe('Dente 16: Cárie · Oclusal (Planejado)')

    await w.setProps({ selectedSurface: 'buccal' })
    expect(live()).toBe('Dente 16: Cárie · Oclusal (Planejado). Face vestibular')

    await w.setProps({ selectedTooth: null, selectedSurface: null })
    expect(live()).toBe('Seleção removida')
  })

  it('só o botão do dente selecionado entra na ordem do Tab', async () => {
    const { w, viewer } = await mountWithViewer()
    viewer.handlers.onLabels([
      { tooth: 11, selected: false, number: { x: 10, y: 10 }, badge: null },
      { tooth: 12, selected: true, number: { x: 40, y: 10 }, badge: null }
    ])
    await flushPromises()
    expect(w.get('[data-testid=tooth-label-11]').attributes('tabindex')).toBe('-1')
    expect(w.get('[data-testid=tooth-label-12]').attributes('tabindex')).toBe('0')
  })
})
