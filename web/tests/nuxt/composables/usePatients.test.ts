import { beforeEach, describe, expect, it, vi } from 'vitest'
import { mockNuxtImport } from '@nuxt/test-utils/runtime'
import { emptyPatientForm, formToPatientInput, usePatients } from '~/composables/usePatients'

type Call = [string, { method?: string, body?: unknown, query?: Record<string, unknown> }]
const { fetchMock } = vi.hoisted(() => ({ fetchMock: vi.fn<(...args: Call) => Promise<unknown>>() }))
mockNuxtImport('$fetch', () => fetchMock)

beforeEach(() => {
  fetchMock.mockReset()
  fetchMock.mockResolvedValue({ data: { id: 'p1' }, meta: { page: 1, page_size: 20, total: 1 } })
})

const last = () => {
  const [path, o] = fetchMock.mock.calls.at(-1)!
  return { path, method: o.method, body: o.body, query: o.query }
}

describe('usePatients', () => {
  it('list envia busca, situação e paginação', async () => {
    await usePatients().list({ q: 'maria', archived: true, page: 2 })
    expect(last()).toMatchObject({
      path: '/patients', method: 'GET',
      query: { q: 'maria', archived: true, page: 2, page_size: 20 }
    })
  })

  it('list omite busca vazia e ativos, e aceita page_size', async () => {
    await usePatients().list({ q: '', archived: false, page: 1, pageSize: 10 })
    expect(last().query).toEqual({ q: undefined, archived: undefined, page: 1, page_size: 10 })
  })

  it('get, create, update, archive e unarchive devolvem o paciente', async () => {
    const p = usePatients()
    const input = formToPatientInput({ ...emptyPatientForm(), full_name: 'Maria' })

    expect(await p.get('p1')).toEqual({ id: 'p1' })
    expect(last()).toMatchObject({ path: '/patients/p1', method: 'GET' })

    expect(await p.create(input)).toEqual({ id: 'p1' })
    expect(last()).toMatchObject({ path: '/patients', method: 'POST', body: input })

    expect(await p.update('p1', input)).toEqual({ id: 'p1' })
    expect(last()).toMatchObject({ path: '/patients/p1', method: 'PUT', body: input })

    expect(await p.archive('p1')).toEqual({ id: 'p1' })
    expect(last()).toMatchObject({ path: '/patients/p1/archive', method: 'POST' })

    expect(await p.unarchive('p1')).toEqual({ id: 'p1' })
    expect(last()).toMatchObject({ path: '/patients/p1/unarchive', method: 'POST' })
  })

  it('getAnamnesis devolve a anamnese ou null e saveAnamnesis grava com PUT', async () => {
    const p = usePatients()
    fetchMock.mockResolvedValueOnce({ data: null })
    expect(await p.getAnamnesis('p1')).toBeNull()
    expect(last()).toMatchObject({ path: '/patients/p1/anamnesis', method: 'GET' })

    const input = { allergies: ['Látex'], conditions: [], medications: '', asa_status: 'I' as const, clinical_alerts: '', notes: '' }
    fetchMock.mockResolvedValueOnce({ data: { patient_id: 'p1', allergies: ['Látex'] } })
    expect(await p.saveAnamnesis('p1', input)).toEqual({ patient_id: 'p1', allergies: ['Látex'] })
    expect(last()).toMatchObject({ path: '/patients/p1/anamnesis', method: 'PUT', body: input })
  })
})
