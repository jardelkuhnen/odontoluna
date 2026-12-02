import { beforeEach, describe, expect, it, vi } from 'vitest'
import { mockNuxtImport } from '@nuxt/test-utils/runtime'
import { ODONTOGRAM_EDIT_ROLES, ODONTOGRAM_HISTORY_PAGE_SIZE, useOdontogram } from '~/composables/useOdontogram'

type Call = [string, { method?: string, body?: unknown, query?: Record<string, unknown> }]
const { fetchMock } = vi.hoisted(() => ({ fetchMock: vi.fn<(...args: Call) => Promise<unknown>>() }))
mockNuxtImport('$fetch', () => fetchMock)

beforeEach(() => {
  fetchMock.mockReset()
  fetchMock.mockResolvedValue({ data: [{ id: 'm1' }] })
})

const last = () => {
  const [path, o] = fetchMock.mock.calls.at(-1)!
  return { path, method: o.method, body: o.body, query: o.query }
}

describe('useOdontogram', () => {
  it('list devolve as marcações do paciente', async () => {
    expect(await useOdontogram().list('p1')).toEqual([{ id: 'm1' }])
    expect(last()).toMatchObject({ path: '/patients/p1/odontogram', method: 'GET' })
  })

  it('set envia a marcação e devolve a gravada', async () => {
    fetchMock.mockResolvedValue({ data: { id: 'm1' } })
    const input = { tooth: 16, surface: 'mesial' as const, kind: 'cavity' as const, status: 'planned' as const, appointment_id: 'a1' }
    expect(await useOdontogram().set('p1', input)).toEqual({ id: 'm1' })
    expect(last()).toMatchObject({ path: '/patients/p1/odontogram/marks', method: 'PUT', body: input })
  })

  it('perform realiza a marcação com a consulta e devolve a gravada', async () => {
    fetchMock.mockResolvedValue({ data: { id: 'm1', status: 'existing' } })
    expect(await useOdontogram().perform('p1', 'm1', 'a1')).toEqual({ id: 'm1', status: 'existing' })
    expect(last()).toMatchObject({ path: '/patients/p1/odontogram/marks/m1/perform', method: 'POST', body: { appointment_id: 'a1' } })
  })

  it('perform sem consulta envia appointment_id null', async () => {
    await useOdontogram().perform('p1', 'm1')
    expect(last().body).toEqual({ appointment_id: null })
    await useOdontogram().perform('p1', 'm1', null)
    expect(last().body).toEqual({ appointment_id: null })
  })

  it('remove envia a consulta quando há', async () => {
    await useOdontogram().remove('p1', 'm1', 'a1')
    expect(last()).toMatchObject({ path: '/patients/p1/odontogram/marks/m1', method: 'DELETE', query: { appointment_id: 'a1' } })
  })

  it('remove sem consulta não envia appointment_id', async () => {
    await useOdontogram().remove('p1', 'm1')
    expect(last().query).toEqual({ appointment_id: undefined })
    await useOdontogram().remove('p1', 'm1', null)
    expect(last().query).toEqual({ appointment_id: undefined })
  })

  it('history pede a linha do tempo do dente', async () => {
    expect(await useOdontogram().history('p1', 36)).toEqual([{ id: 'm1' }])
    expect(last()).toMatchObject({
      path: '/patients/p1/odontogram/teeth/36/history', method: 'GET',
      query: { page: 1, page_size: ODONTOGRAM_HISTORY_PAGE_SIZE }
    })
  })

  it('só admin e dentista editam (AGENTS.md §7)', () => {
    expect(ODONTOGRAM_EDIT_ROLES).toEqual(['admin', 'dentist'])
  })
})
