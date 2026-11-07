import { beforeEach, describe, expect, it, vi } from 'vitest'
import { mockNuxtImport } from '@nuxt/test-utils/runtime'
import { useAttendanceSettings } from '~/composables/useAttendanceSettings'

type Call = [string, { method?: string, body?: unknown }]
const { fetchMock } = vi.hoisted(() => ({ fetchMock: vi.fn<(...args: Call) => Promise<unknown>>() }))
mockNuxtImport('$fetch', () => fetchMock)

beforeEach(() => {
  fetchMock.mockReset()
})

const last = () => {
  const [path, o] = fetchMock.mock.calls.at(-1)!
  return { path, method: o.method, body: o.body }
}

describe('useAttendanceSettings', () => {
  it('lê o prazo e o provedor da clínica', async () => {
    fetchMock.mockResolvedValueOnce({ data: { change_notice_minutes: 120 } })
    expect(await useAttendanceSettings().getNotice()).toEqual({ change_notice_minutes: 120 })
    expect(last()).toMatchObject({ path: '/clinic/self-service', method: 'GET' })

    const simulator = { provider: 'simulator', model: '', integration: { state: 'simulator', channel_active: false } }
    fetchMock.mockResolvedValueOnce({ data: simulator })
    expect(await useAttendanceSettings().getAssistant()).toEqual(simulator)
    expect(last()).toMatchObject({ path: '/clinic/assistant', method: 'GET' })
  })

  it('grava minutos e provedor sem campo de chave', async () => {
    fetchMock.mockResolvedValueOnce({ data: { change_notice_minutes: 90 } })
    expect(await useAttendanceSettings().updateNotice(90)).toEqual({ change_notice_minutes: 90 })
    expect(last()).toMatchObject({
      path: '/clinic/self-service',
      method: 'PUT',
      body: { change_notice_minutes: 90 }
    })

    const body = { provider: 'claude' as const, model: 'claude-sonnet-4-5' }
    fetchMock.mockResolvedValueOnce({ data: body })
    expect(await useAttendanceSettings().updateAssistant(body)).toEqual(body)
    const saved = last()
    expect(saved).toMatchObject({ path: '/clinic/assistant', method: 'PUT', body })
    expect(JSON.stringify(saved.body)).not.toMatch(/api_key|secret|token/)
  })
})
