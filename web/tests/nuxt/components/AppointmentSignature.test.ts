import { beforeEach, describe, expect, it, vi } from 'vitest'
import { mockNuxtImport, mountSuspended } from '@nuxt/test-utils/runtime'
import { flushPromises } from '@vue/test-utils'
import AppointmentSignature from '~/components/agenda/AppointmentSignature.vue'
import { ApiError } from '~/composables/useApi'

const { fetchMock, toastAdd } = vi.hoisted(() => ({ fetchMock: vi.fn(), toastAdd: vi.fn() }))
mockNuxtImport('$fetch', () => fetchMock)
mockNuxtImport('useToast', () => () => ({ add: toastAdd }))

const tab = { opener: 'x' as unknown, location: { href: '' }, close: vi.fn() }

beforeEach(() => {
  fetchMock.mockReset()
  toastAdd.mockReset()
  tab.opener = 'x'
  tab.location.href = ''
  tab.close.mockReset()
  vi.stubGlobal('open', vi.fn(() => tab))
})

const mount = (appointment: Record<string, unknown>) =>
  mountSuspended(AppointmentSignature, { props: { appointment: appointment as never } })

describe('AppointmentSignature', () => {
  it('consulta assinada mostra o selo Assinado e o botão Ver termo', async () => {
    const w = await mount({ status: 'completed', signed: true, signature_document_id: 'd1' })
    expect(w.get('[data-testid="signature-badge"]').text()).toBe('Assinado')
    expect(w.find('[data-testid="view-term"]').exists()).toBe(true)
  })

  it('concluída sem assinatura mostra Sem assinatura e nada para abrir', async () => {
    const w = await mount({ status: 'completed', signed: false, signature_document_id: null })
    expect(w.get('[data-testid="signature-badge"]').text()).toBe('Sem assinatura')
    expect(w.find('[data-testid="view-term"]').exists()).toBe(false)
  })

  it.each(['scheduled', 'in_treatment', 'cancelled', 'no_show'])('consulta %s não mostra selo', async (status) => {
    const w = await mount({ status, signed: false, signature_document_id: null })
    expect(w.find('[data-testid="appointment-signature"]').exists()).toBe(false)
  })

  it('Ver termo abre o PDF inline numa aba', async () => {
    fetchMock.mockResolvedValue({ data: { url: 'https://s/termo', expires_at: 'z' } })
    const w = await mount({ status: 'completed', signed: true, signature_document_id: 'd1' })
    await w.get('[data-testid="view-term"]').trigger('click')
    await flushPromises()
    expect(window.open).toHaveBeenCalledWith('', '_blank')
    expect(fetchMock).toHaveBeenCalledWith('/documents/d1/download', expect.objectContaining({ query: { disposition: 'inline' } }))
    expect(tab.location.href).toBe('https://s/termo')
  })

  it('Ver termo fecha a aba e avisa quando a API falha', async () => {
    fetchMock.mockRejectedValue(new ApiError(500, 'internal', 'boom'))
    const w = await mount({ status: 'completed', signed: true, signature_document_id: 'd1' })
    await w.get('[data-testid="view-term"]').trigger('click')
    await flushPromises()
    expect(tab.close).toHaveBeenCalled()
    expect(toastAdd).toHaveBeenCalledWith(expect.objectContaining({ color: 'error' }))
  })
})
