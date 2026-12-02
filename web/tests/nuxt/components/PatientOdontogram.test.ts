import { beforeEach, describe, expect, it, vi } from 'vitest'
import { mockNuxtImport, mountSuspended } from '@nuxt/test-utils/runtime'
import { flushPromises } from '@vue/test-utils'
import PatientOdontogram from '~/components/odontogram/PatientOdontogram.vue'
import type { OdontogramMark } from '~/types/api'

type Call = [string, { query?: Record<string, unknown>, method?: string, body?: unknown }?]
const { fetchMock, toastAdd } = vi.hoisted(() => ({ fetchMock: vi.fn<(...args: Call) => Promise<unknown>>(), toastAdd: vi.fn() }))
mockNuxtImport('$fetch', () => fetchMock)
mockNuxtImport('useToast', () => () => ({ add: toastAdd }))

const marks: OdontogramMark[] = [
  { id: 'm1', tooth: 16, surface: 'occlusal', kind: 'cavity', status: 'existing', created_at: '', updated_at: '' }
]

// Sem WebGL no ambiente de teste: o `Viewer` é trocado por um falso que guarda os callbacks do
// componente real, para simular o toque num dente (`onSelect`) e fora dele (`onSelect(null)`).
const { viewers } = vi.hoisted(() => ({
  viewers: [] as Array<{
    callbacks: { onSelect: (tooth: number | null, surface: string | null) => void, onReady: () => void }
    selections: Array<[number | null, string | null]>
  }>
}))
vi.mock('~/utils/odontogram3d/gl/viewer', () => ({
  Viewer: class {
    selections: Array<[number | null, string | null]> = []
    constructor(_canvas: unknown, _stage: unknown, public callbacks: (typeof viewers)[number]['callbacks']) {
      viewers.push(this)
    }

    setMarks() {}
    setSelection(tooth: number | null, surface: string | null) { this.selections.push([tooth, surface]) }
    setBone() {}
    setJaw() {}
    setNumbers() {}
    setReadonly() {}
    applyPreset() {}
    zoomBy() {}
    screenOf() { return null }
    dispose() {}
    themeChanged() {}
  }
}))

function mockApi() {
  fetchMock.mockImplementation(async (path) => {
    if (path === '/patients/p1/odontogram') return { data: marks }
    if (path === '/patients/p1/odontogram/teeth/16/history') {
      return { data: [{ id: 'e1' }], meta: { page: 1, page_size: 50, total: 1 } }
    }
    throw new Error(`chamada inesperada: ${path}`)
  })
}

async function mount(role: 'admin' | 'dentist' | 'reception' = 'admin') {
  useState('auth:user').value = { id: 'u1', role }
  const w = await mountSuspended(PatientOdontogram, { props: { patientId: 'p1' } })
  await flushPromises()
  return w
}

async function open3d(w: Awaited<ReturnType<typeof mount>>) {
  await w.findAll('[role=tab]').find(t => t.text() === '3D')!.trigger('click')
  // O componente 3D é carregado sob demanda (Lazy): espera o chunk resolver.
  await vi.waitFor(() => expect(viewers.length).toBeGreaterThan(0), { timeout: 10_000 })
  await flushPromises()
}

/** O viewer mais recente: o da ficha, ou o da apresentação se ela está aberta. */
const viewer = () => viewers.at(-1)!
const touch = (tooth: number | null, surface: string | null = null) => viewer().callbacks.onSelect(tooth, surface)

beforeEach(() => {
  viewers.length = 0
  fetchMock.mockReset()
  mockApi()
})

describe('PatientOdontogram, vista 3D', () => {
  it('oferece a opção 3D e mostra o 3D com a dica ilustrativa', async () => {
    const w = await mount()
    expect(w.find('[data-testid=odontogram-3d]').exists()).toBe(false)
    await open3d(w)
    expect(w.find('[data-testid=odontogram-3d]').exists()).toBe(true)
    expect(w.find('[data-testid=odontogram-3d-permanent-only]').exists()).toBe(false)
    expect(w.text()).toContain('O modelo 3D é ilustrativo.')
    // Com um dente selecionado o aviso fica: ele mora na dica da vista, não na linha de "toque em um dente".
    touch(11)
    await flushPromises()
    expect(w.text()).toContain('O modelo 3D é ilustrativo.')
  })

  it('dentição decídua ou mista: estado vazio, e "Ver permanentes" volta ao 3D', async () => {
    const w = await mount()
    await open3d(w)
    for (const label of ['Decíduos', 'Misto']) {
      await w.findAll('[role=tab]').find(t => t.text() === label)!.trigger('click')
      expect(w.find('[data-testid=odontogram-3d-permanent-only]').text()).toContain('A vista 3D mostra só os dentes permanentes')
      expect(w.find('[data-testid=odontogram-3d]').exists()).toBe(false)
    }
    await w.get('[data-testid=show-permanent]').trigger('click')
    expect(w.find('[data-testid=odontogram-3d-permanent-only]').exists()).toBe(false)
    expect(w.find('[data-testid=odontogram-3d]').exists()).toBe(true)
  })

  it('arcada e compacta com dentição decídua não mostram o estado vazio', async () => {
    const w = await mount()
    await w.findAll('[role=tab]').find(t => t.text() === 'Decíduos')!.trigger('click')
    expect(w.find('[data-testid=odontogram-3d-permanent-only]').exists()).toBe(false)
    await w.findAll('[role=tab]').find(t => t.text() === 'Compacta')!.trigger('click')
    expect(w.find('[data-testid=odontogram-3d-permanent-only]').exists()).toBe(false)
  })

  it('dente no 3D abre o painel com a face em foco e carrega o histórico', async () => {
    const w = await mount()
    await open3d(w)
    expect(w.find('[data-testid=tooth-panel]').exists()).toBe(false)
    touch(16, 'occlusal')
    await flushPromises()
    expect(w.find('[data-testid=tooth-panel]').exists()).toBe(true)
    expect(viewer().selections.at(-1)).toEqual([16, 'occlusal'])
    expect(w.get('[data-testid=face-occlusal]').attributes('aria-pressed')).toBe('true')
    expect(w.get('[data-testid=face-mesial]').attributes('aria-pressed')).toBe('false')
    expect(fetchMock.mock.calls.some(([p]) => p === '/patients/p1/odontogram/teeth/16/history')).toBe(true)
  })

  it('tocar fora do dente fecha o painel e zera face em foco e histórico', async () => {
    const w = await mount()
    await open3d(w)
    touch(16, 'occlusal')
    await flushPromises()
    expect(w.find('[data-testid=tooth-timeline]').exists()).toBe(true)

    touch(null)
    await flushPromises()
    expect(w.find('[data-testid=tooth-panel]').exists()).toBe(false)
    expect(viewer().selections.at(-1)).toEqual([null, null])

    // Reabrir o mesmo dente pela grade compacta (sem face) não herda a face nem o histórico antigos.
    fetchMock.mockImplementation(() => new Promise(() => {}))
    await w.findAll('[role=tab]').find(t => t.text() === 'Compacta')!.trigger('click')
    await w.get('[data-testid=tooth-16]').trigger('click')
    await flushPromises()
    expect(w.find('[data-testid=tooth-panel]').exists()).toBe(true)
    expect(w.find('[data-testid=tooth-panel] [data-testid^="face-"][aria-pressed=true]').exists()).toBe(false)
    expect(w.find('[data-testid=tooth-timeline] li').exists()).toBe(false)
  })

  it('a recepção seleciona no 3D mas vê o painel só para leitura', async () => {
    const w = await mount('reception')
    await open3d(w)
    touch(16, 'occlusal')
    await flushPromises()
    expect(w.find('[data-testid=tooth-panel]').exists()).toBe(true)
    expect(w.find('[data-testid=state-present]').exists()).toBe(false)
    expect(w.find('[data-testid=ortho-none]').exists()).toBe(false)
    expect(w.find('[data-testid=mark-perform]').exists()).toBe(false)
  })
})

describe('PatientOdontogram, apresentação', () => {
  const present = async (w: Awaited<ReturnType<typeof mount>>) => {
    await w.get('[data-testid=open-presentation]').trigger('click')
    await flushPromises()
  }
  const presentation = () => document.body.querySelector('[data-testid=odontogram-presentation]')!

  it('abre na vista 3D, somente leitura, quando ela está ativa', async () => {
    const w = await mount()
    await open3d(w)
    await present(w)
    expect(presentation().querySelector('[data-testid=odontogram-3d]')).not.toBeNull()
    // Somente leitura: tocar num dente da apresentação não abre o painel da ficha.
    touch(16, 'occlusal')
    await flushPromises()
    expect(w.find('[data-testid=tooth-panel]').exists()).toBe(false)
    w.unmount()
  })

  it('abre na arcada quando a vista ativa é a arcada', async () => {
    const w = await mount()
    await present(w)
    expect(presentation().querySelector('[data-testid=odontogram-3d]')).toBeNull()
    expect(presentation().querySelector('[data-testid=arch-upper]')).not.toBeNull()
    w.unmount()
  })

  it('cai na arcada se a dentição não é permanente, mesmo com o 3D escolhido', async () => {
    const w = await mount()
    await open3d(w)
    await w.findAll('[role=tab]').find(t => t.text() === 'Misto')!.trigger('click')
    await present(w)
    expect(presentation().querySelector('[data-testid=odontogram-3d]')).toBeNull()
    expect(presentation().querySelector('[data-testid=arch-upper]')).not.toBeNull()
    w.unmount()
  })
})

describe('PatientOdontogram, marcar como realizado', () => {
  const planned: OdontogramMark = { ...marks[0]!, status: 'planned' }
  let current: OdontogramMark[]
  let performStatus: number | null

  beforeEach(() => {
    // useAsyncData guarda as marcações entre montagens: cada teste parte da planejada.
    clearNuxtData()
    toastAdd.mockReset()
    current = [planned]
    performStatus = null
    fetchMock.mockImplementation(async (path, opts) => {
      if (path === '/patients/p1/odontogram') return { data: current }
      if (path === '/patients/p1/odontogram/teeth/16/history') return { data: [], meta: { page: 1, page_size: 50, total: 0 } }
      if (path === '/patients/p1/odontogram/marks/m1/perform' && opts?.method === 'POST') {
        if (performStatus) {
          throw Object.assign(new Error('conflict'), {
            status: performStatus,
            data: { error: { code: 'conflict', message: 'Só uma marcação planejada pode ser marcada como realizada' } }
          })
        }
        current = [{ ...planned, status: 'existing' }]
        return { data: current[0] }
      }
      throw new Error(`chamada inesperada: ${path}`)
    })
  })

  async function openTooth(role: 'admin' | 'dentist' | 'reception' = 'dentist', appointmentId?: string) {
    useState('auth:user').value = { id: 'u1', role }
    const w = await mountSuspended(PatientOdontogram, { props: { patientId: 'p1', appointmentId } })
    await flushPromises()
    await w.findAll('[role=tab]').find(t => t.text() === 'Compacta')!.trigger('click')
    await w.get('[data-testid=tooth-16]').trigger('click')
    await flushPromises()
    return w
  }

  const performCalls = () => fetchMock.mock.calls.filter(([p]) => p.endsWith('/perform'))

  it('um clique realiza a marcação com a consulta de origem e recarrega', async () => {
    const w = await openTooth('dentist', 'a1')
    await w.get('[data-testid=mark-perform]').trigger('click')
    await flushPromises()
    expect(performCalls()).toHaveLength(1)
    expect(performCalls()[0]![1]).toMatchObject({ method: 'POST', body: { appointment_id: 'a1' } })
    expect(w.find('[data-testid=mark-perform]').exists()).toBe(false)
    expect(w.get('[data-testid=tooth-marks]').text()).toContain('Existente')
  })

  it('sem consulta envia appointment_id null', async () => {
    const w = await openTooth('admin')
    await w.get('[data-testid=mark-perform]').trigger('click')
    await flushPromises()
    expect(performCalls()[0]![1]).toMatchObject({ body: { appointment_id: null } })
  })

  it('409 vira aviso com a mensagem da API e a marcação continua planejada', async () => {
    performStatus = 409
    const w = await openTooth()
    await w.get('[data-testid=mark-perform]').trigger('click')
    await flushPromises()
    expect(toastAdd).toHaveBeenCalledWith(expect.objectContaining({
      color: 'error', description: 'Só uma marcação planejada pode ser marcada como realizada'
    }))
    expect(w.find('[data-testid=mark-perform]').exists()).toBe(true)
  })

  it('a recepção não vê o botão, mesmo com marcação planejada', async () => {
    const w = await openTooth('reception')
    expect(w.get('[data-testid=tooth-marks]').text()).toContain('Planejado')
    expect(w.find('[data-testid=mark-perform]').exists()).toBe(false)
  })
})
