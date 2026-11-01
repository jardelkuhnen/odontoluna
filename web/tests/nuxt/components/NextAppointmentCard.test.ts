import { beforeEach, describe, expect, it, vi } from 'vitest'
import { mockNuxtImport, mountSuspended } from '@nuxt/test-utils/runtime'
import { flushPromises } from '@vue/test-utils'
import NextAppointmentCard from '~/components/patients/NextAppointmentCard.vue'
import type { Patient } from '~/types/api'

const { fetchMock } = vi.hoisted(() => ({ fetchMock: vi.fn<(url: string) => Promise<unknown>>() }))
mockNuxtImport('$fetch', () => fetchMock)

const maria = { id: 'p1', full_name: 'Maria da Silva', social_name: null } as Patient

beforeEach(() => {
  fetchMock.mockReset()
  fetchMock.mockImplementation(async (url: string) => {
    if (url.endsWith('/appointments')) return { data: [], meta: { page: 1, page_size: 10, total: 0 } }
    if (url === '/professionals') return { data: [{ id: 'd1', name: 'Dra. Ana' }] }
    if (url === '/rooms') return { data: [{ id: 'r1', name: 'Sala 1', color: '#0ea5e9' }] }
    return { data: [] }
  })
})

describe('NextAppointmentCard', () => {
  it('abre o formulário de nova consulta com o paciente já escolhido', async () => {
    const w = await mountSuspended(NextAppointmentCard, { props: { patient: maria } })
    expect(fetchMock.mock.calls.map(c => c[0])).not.toContain('/rooms')

    await w.get('[data-testid="new-appointment"]').trigger('click')
    await flushPromises()

    const urls = fetchMock.mock.calls.map(c => c[0])
    expect(urls).toEqual(expect.arrayContaining(['/rooms', '/professionals', '/clinic/hours']))
    const body = document.body.textContent ?? ''
    expect(body).toContain('Nova consulta')
    expect(body).toContain('Maria da Silva')
    expect(body).not.toContain('Cadastrar novo paciente')
  })

  it('não oferece agendar em paciente arquivado', async () => {
    const w = await mountSuspended(NextAppointmentCard, { props: { patient: maria, archived: true } })
    expect(w.find('[data-testid="new-appointment"]').exists()).toBe(false)
  })
})
