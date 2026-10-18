import { beforeEach, describe, expect, it, vi } from 'vitest'
import { mockNuxtImport } from '@nuxt/test-utils/runtime'
import { useClinic } from '~/composables/useClinic'
import { useRooms } from '~/composables/useRooms'
import { useUsers } from '~/composables/useUsers'
import type { ClinicInput } from '~/types/api'

type Call = [string, { method?: string, body?: unknown, query?: Record<string, unknown> }]
const { fetchMock } = vi.hoisted(() => ({ fetchMock: vi.fn<(...args: Call) => Promise<unknown>>() }))
mockNuxtImport('$fetch', () => fetchMock)

beforeEach(() => {
  fetchMock.mockReset()
  fetchMock.mockResolvedValue({ data: { id: 'x1' }, meta: { page: 1, page_size: 20, total: 1 } })
})

const last = () => {
  const [path, o] = fetchMock.mock.calls.at(-1)!
  return { path, method: o.method, body: o.body, query: o.query }
}

describe('useClinic', () => {
  it('get lê /clinic', async () => {
    expect(await useClinic().get()).toEqual({ id: 'x1' })
    expect(last()).toMatchObject({ path: '/clinic', method: 'GET' })
  })

  it('update grava e atualiza o nome da clínica na sessão', async () => {
    fetchMock.mockResolvedValue({ data: { id: 'c1', trade_name: 'Novo Nome', document: '1' } })
    const input = { trade_name: 'Novo Nome' } as ClinicInput
    const saved = await useClinic().update(input)
    expect(saved).toMatchObject({ id: 'c1', trade_name: 'Novo Nome' })
    expect(last()).toMatchObject({ path: '/clinic', method: 'PUT', body: input })
    expect(useAuth().clinic.value).toEqual({ id: 'c1', trade_name: 'Novo Nome' })
  })
})

describe('useUsers', () => {
  it('list envia busca e paginação; busca vazia é omitida', async () => {
    await useUsers().list({ q: 'ana', page: 2 })
    expect(last()).toMatchObject({ path: '/users', method: 'GET', query: { q: 'ana', page: 2, page_size: 20 } })
    await useUsers().list({ q: '', page: 1 })
    expect(last().query).toEqual({ q: undefined, page: 1, page_size: 20 })
  })

  it('create, update, activate e deactivate devolvem o membro', async () => {
    const u = useUsers()
    const input = { name: 'Ana', email: 'a@x.com', role: 'admin' as const, cro: null }

    expect(await u.create({ ...input, password: '12345678' })).toEqual({ id: 'x1' })
    expect(last()).toMatchObject({ path: '/users', method: 'POST', body: { ...input, password: '12345678' } })

    expect(await u.update('u1', input)).toEqual({ id: 'x1' })
    expect(last()).toMatchObject({ path: '/users/u1', method: 'PUT', body: input })

    expect(await u.activate('u1')).toEqual({ id: 'x1' })
    expect(last()).toMatchObject({ path: '/users/u1/activate', method: 'POST' })

    expect(await u.deactivate('u1')).toEqual({ id: 'x1' })
    expect(last()).toMatchObject({ path: '/users/u1/deactivate', method: 'POST' })
  })
})

describe('useRooms', () => {
  it('list, create, update e archive', async () => {
    const r = useRooms()
    fetchMock.mockResolvedValueOnce({ data: [{ id: 'r1' }] })
    expect(await r.list()).toEqual([{ id: 'r1' }])
    expect(last()).toMatchObject({ path: '/rooms', method: 'GET' })

    const input = { name: 'Sala', color: '#3b82f6' }
    expect(await r.create(input)).toEqual({ id: 'x1' })
    expect(last()).toMatchObject({ path: '/rooms', method: 'POST', body: input })

    expect(await r.update('r1', { ...input, position: 2 })).toEqual({ id: 'x1' })
    expect(last()).toMatchObject({ path: '/rooms/r1', method: 'PUT', body: { ...input, position: 2 } })

    fetchMock.mockResolvedValueOnce(undefined)
    expect(await r.archive('r1')).toBeUndefined()
    expect(last()).toMatchObject({ path: '/rooms/r1', method: 'DELETE' })
  })
})
