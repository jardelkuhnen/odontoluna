import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { ODONTOGRAM_EDIT_ROLES, ODONTOGRAM_HISTORY_PAGE_SIZE, useOdontogram } from '~/composables/useOdontogram'
import { stubUseApi } from '../helpers/api'

// Projeto "unit": o Stryker só atribui mutantes a estes testes (o teste do
// ambiente Nuxt em tests/nuxt/composables não conta na mutação).
describe('useOdontogram', () => {
  let api: ReturnType<typeof stubUseApi>

  beforeEach(() => {
    api = stubUseApi()
  })
  afterEach(() => vi.unstubAllGlobals())

  const mark = { id: 'm1', tooth: 16, surface: 'occlusal', kind: 'cavity', status: 'existing' }

  it('list devolve as marcações do paciente', async () => {
    api.get.mockResolvedValue({ data: [mark] })
    expect(await useOdontogram().list('p1')).toEqual([mark])
    expect(api.get).toHaveBeenCalledWith('/patients/p1/odontogram')
  })

  it('set envia a marcação e devolve a gravada', async () => {
    api.put.mockResolvedValue({ data: mark })
    const input = { tooth: 16, surface: 'occlusal' as const, kind: 'cavity' as const, status: 'planned' as const, appointment_id: 'a1' }
    expect(await useOdontogram().set('p1', input)).toEqual(mark)
    expect(api.put).toHaveBeenCalledWith('/patients/p1/odontogram/marks', input)
  })

  it('perform realiza a marcação com a consulta e devolve a gravada', async () => {
    api.post.mockResolvedValue({ data: mark })
    expect(await useOdontogram().perform('p1', 'm1', 'a1')).toEqual(mark)
    expect(api.post).toHaveBeenCalledWith('/patients/p1/odontogram/marks/m1/perform', { appointment_id: 'a1' })
  })

  it('perform sem consulta envia appointment_id null', async () => {
    api.post.mockResolvedValue({ data: mark })
    await useOdontogram().perform('p1', 'm1')
    expect(api.post).toHaveBeenLastCalledWith('/patients/p1/odontogram/marks/m1/perform', { appointment_id: null })
    await useOdontogram().perform('p1', 'm1', null)
    expect(api.post).toHaveBeenLastCalledWith('/patients/p1/odontogram/marks/m1/perform', { appointment_id: null })
  })

  it('remove envia a consulta quando há, e nada quando não há', async () => {
    api.del.mockResolvedValue(undefined)
    expect(await useOdontogram().remove('p1', 'm1', 'a1')).toBeUndefined()
    expect(api.del).toHaveBeenLastCalledWith('/patients/p1/odontogram/marks/m1', { query: { appointment_id: 'a1' } })
    await useOdontogram().remove('p1', 'm1', null)
    expect(api.del).toHaveBeenLastCalledWith('/patients/p1/odontogram/marks/m1', { query: { appointment_id: undefined } })
    await useOdontogram().remove('p1', 'm1')
    expect(api.del).toHaveBeenLastCalledWith('/patients/p1/odontogram/marks/m1', { query: { appointment_id: undefined } })
  })

  it('history pede a primeira página da linha do tempo do dente', async () => {
    api.get.mockResolvedValue({ data: [{ id: 'e1' }], meta: { page: 1, page_size: 50, total: 1 } })
    expect(await useOdontogram().history('p1', 36)).toEqual([{ id: 'e1' }])
    expect(api.get).toHaveBeenCalledWith('/patients/p1/odontogram/teeth/36/history', {
      query: { page: 1, page_size: 50 }
    })
  })

  it('constantes: 50 eventos por página; só admin e dentista editam', () => {
    expect(ODONTOGRAM_HISTORY_PAGE_SIZE).toBe(50)
    expect(ODONTOGRAM_EDIT_ROLES).toEqual(['admin', 'dentist'])
  })
})
