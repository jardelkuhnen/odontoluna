import { beforeEach, describe, expect, it, vi } from 'vitest'
import { mockNuxtImport, mountSuspended } from '@nuxt/test-utils/runtime'
import { flushPromises } from '@vue/test-utils'
import PatientSearch from '~/components/ui/PatientSearch.vue'
import type { Patient } from '~/types/api'

type Call = [string, { query?: Record<string, unknown> }]
const { fetchMock } = vi.hoisted(() => ({ fetchMock: vi.fn<(...args: Call) => Promise<unknown>>() }))
mockNuxtImport('$fetch', () => fetchMock)

const maria = {
  id: 'p1', full_name: 'Maria da Silva', social_name: 'Mia', cpf: '52998224725', phone: null,
  whatsapp: '5511987654321', email: null
} as Patient

const debounce = () => new Promise(resolve => setTimeout(resolve, 350))

beforeEach(() => {
  fetchMock.mockReset()
  fetchMock.mockResolvedValue({ data: [maria], meta: { page: 1, page_size: 10, total: 1 } })
})

describe('PatientSearch', () => {
  it('busca pacientes ativos a partir de 2 caracteres e escolhe um', async () => {
    const w = await mountSuspended(PatientSearch)
    const input = w.find('input')
    await input.trigger('focus')

    await input.setValue('m')
    await debounce()
    expect(fetchMock).not.toHaveBeenCalled()

    await input.setValue('mi')
    await debounce()
    await flushPromises()
    expect(fetchMock).toHaveBeenCalledOnce()
    expect(fetchMock.mock.calls[0]![0]).toBe('/patients')
    expect(fetchMock.mock.calls[0]![1].query).toEqual({ q: 'mi', archived: undefined, page: 1, page_size: 10 })

    const option = w.find('[role="option"]')
    expect(option.text()).toContain('Mia')
    expect(option.text()).toContain('529.982.247-25 · (11) 98765-4321')

    await option.trigger('mousedown')
    expect(w.emitted('update:modelValue')).toEqual([[maria]])
    expect((input.element as HTMLInputElement).value).toBe('Mia')
    expect(w.find('[role="listbox"]').exists()).toBe(false)
  })

  it('teclado: seta para baixo e Enter escolhem o resultado', async () => {
    const w = await mountSuspended(PatientSearch)
    const input = w.find('input')
    await input.trigger('focus')
    await input.setValue('maria')
    await debounce()
    await flushPromises()

    await input.trigger('keydown', { key: 'ArrowDown' })
    expect(w.find('[role="option"]').attributes('aria-selected')).toBe('true')
    await input.trigger('keydown', { key: 'Enter' })
    expect(w.emitted('update:modelValue')).toEqual([[maria]])
  })

  it('mostra aviso quando não encontra e limpa a seleção', async () => {
    fetchMock.mockResolvedValue({ data: [], meta: { page: 1, page_size: 10, total: 0 } })
    const w = await mountSuspended(PatientSearch, { props: { modelValue: maria } })
    const input = w.find('input')
    expect((input.element as HTMLInputElement).value).toBe('Mia')

    await input.trigger('focus')
    await input.setValue('zz')
    await debounce()
    await flushPromises()
    expect(w.text()).toContain('Nenhum paciente encontrado')

    await w.find('button[aria-label="Limpar paciente"]').trigger('click')
    expect(w.emitted('update:modelValue')).toEqual([[null]])
  })
})
