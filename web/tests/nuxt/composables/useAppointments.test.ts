import { beforeEach, describe, expect, it, vi } from 'vitest'
import { mockNuxtImport } from '@nuxt/test-utils/runtime'
import { useAppointments } from '~/composables/useAppointments'

type Call = [string, { method?: string, body?: unknown, query?: Record<string, unknown> }]
const { fetchMock } = vi.hoisted(() => ({ fetchMock: vi.fn<(...args: Call) => Promise<unknown>>() }))
mockNuxtImport('$fetch', () => fetchMock)

beforeEach(() => {
  fetchMock.mockReset()
  fetchMock.mockResolvedValue({ data: { id: 'a1' } })
})

const last = () => {
  const [path, o] = fetchMock.mock.calls.at(-1)!
  return { path, method: o.method, body: o.body, query: o.query }
}

const range = { from: '2026-10-12T03:00:00Z', to: '2026-10-19T03:00:00Z' }
const schedule = {
  dentist_id: 'd1', room_id: 'r1', starts_at: '2026-10-17T17:00:00Z', ends_at: '2026-10-17T17:30:00Z', reason: null
}

describe('useAppointments', () => {
  it('list envia o período e os filtros', async () => {
    expect(await useAppointments().list(range, { roomId: 'r1', dentistId: 'd1' })).toEqual({ id: 'a1' })
    expect(last()).toMatchObject({
      path: '/appointments', method: 'GET', query: { ...range, room_id: 'r1', dentist_id: 'd1' }
    })
  })

  it('list omite filtros vazios', async () => {
    await useAppointments().list(range, { roomId: '', dentistId: '' })
    expect(last().query).toEqual({ ...range, room_id: undefined, dentist_id: undefined })
  })

  it('create, update e cancel devolvem a consulta', async () => {
    const a = useAppointments()
    expect(await a.create({ patient_id: 'p1', ...schedule })).toEqual({ id: 'a1' })
    expect(last()).toMatchObject({ path: '/appointments', method: 'POST', body: { patient_id: 'p1', ...schedule } })

    expect(await a.update('a1', schedule)).toEqual({ id: 'a1' })
    expect(last()).toMatchObject({ path: '/appointments/a1', method: 'PUT', body: schedule })

    expect(await a.cancel('a1', '  Paciente pediu  ')).toEqual({ id: 'a1' })
    expect(last()).toMatchObject({
      path: '/appointments/a1/status', method: 'POST', body: { status: 'cancelled', reason: 'Paciente pediu' }
    })

    await a.cancel('a1', '   ')
    expect(last().body).toEqual({ status: 'cancelled', reason: null })
  })

  it('get busca a consulta pelo id', async () => {
    expect(await useAppointments().get('a1')).toEqual({ id: 'a1' })
    expect(last()).toMatchObject({ path: '/appointments/a1', method: 'GET' })
  })

  it('professionals', async () => {
    const a = useAppointments()
    await a.professionals()
    expect(last()).toMatchObject({ path: '/professionals', method: 'GET' })
  })
})
