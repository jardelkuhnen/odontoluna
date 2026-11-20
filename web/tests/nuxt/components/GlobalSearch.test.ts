import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { mockNuxtImport, mountSuspended } from '@nuxt/test-utils/runtime'
import { flushPromises } from '@vue/test-utils'
import GlobalSearch from '~/components/GlobalSearch.vue'
import type { Patient, Role } from '~/types/api'

type Call = [string, { query?: Record<string, unknown> }]
const { fetchMock, navigateMock } = vi.hoisted(() => ({
  fetchMock: vi.fn<(...args: Call) => Promise<unknown>>(),
  navigateMock: vi.fn()
}))
mockNuxtImport('$fetch', () => fetchMock)
mockNuxtImport('navigateTo', () => navigateMock)

const maria = {
  id: 'p1', full_name: 'Maria da Silva', social_name: null, cpf: '12345678909',
  phone: '11911112222', whatsapp: '5511987654321', email: 'maria@example.com'
} as Patient

const debounce = () => new Promise(resolve => setTimeout(resolve, 350))
const dialog = () => document.body.querySelector('[role="dialog"]')
const input = () => document.body.querySelector<HTMLInputElement>('[role="dialog"] input')!
const optionLabels = () => [...document.body.querySelectorAll('[role="option"]')].map(o => o.textContent?.trim() ?? '')

function press(key: string, mods: Partial<KeyboardEventInit> = {}, target: EventTarget = document.body) {
  target.dispatchEvent(new KeyboardEvent('keydown', { key, bubbles: true, cancelable: true, ...mods }))
}

async function openWith(mods: Partial<KeyboardEventInit>) {
  press('k', mods)
  await flushPromises()
}

async function type(value: string) {
  const el = input()
  el.value = value
  el.dispatchEvent(new Event('input', { bubbles: true }))
  await debounce()
  await flushPromises()
}

async function mountAs(role: Role) {
  useState('auth:user').value = { id: 'u1', role }
  return mountSuspended(GlobalSearch)
}

let wrapper: Awaited<ReturnType<typeof mountSuspended>>

beforeEach(() => {
  fetchMock.mockReset()
  navigateMock.mockReset()
  fetchMock.mockResolvedValue({ data: [maria], meta: { page: 1, page_size: 8, total: 1 } })
})

afterEach(() => {
  wrapper?.unmount()
  clearNuxtState('auth:user')
})

describe('GlobalSearch: atalho', () => {
  it.each([
    ['⌘K (Meta+K)', { metaKey: true }],
    ['Ctrl+K (Control+K)', { ctrlKey: true }]
  ])('%s abre a paleta e Esc fecha', async (_name, mods) => {
    wrapper = await mountAs('admin')
    expect(dialog()).toBeNull()

    await openWith(mods)
    expect(dialog()).not.toBeNull()
    expect(input()).not.toBeNull()

    press('Escape', {}, input())
    await flushPromises()
    expect(dialog()).toBeNull()
  })

  it('não abre com K sem modificador nem com Ctrl+K num textarea', async () => {
    wrapper = await mountAs('admin')
    const area = document.body.appendChild(document.createElement('textarea'))

    press('k')
    press('k', { ctrlKey: true }, area)
    await flushPromises()
    expect(dialog()).toBeNull()

    area.remove()
  })

  it('Ctrl+K abre a paleta mesmo com foco num campo de uma linha', async () => {
    wrapper = await mountAs('admin')
    const field = document.body.appendChild(document.createElement('input'))

    press('k', { ctrlKey: true }, field)
    await flushPromises()
    expect(dialog()).not.toBeNull()

    field.remove()
  })
})

describe('GlobalSearch: pacientes', () => {
  it('busca por nome depois do debounce e mostra o CPF mascarado, sem telefone', async () => {
    wrapper = await mountAs('reception')
    await openWith({ metaKey: true })

    await type('m')
    expect(fetchMock).not.toHaveBeenCalled()

    await type('maria')
    expect(fetchMock).toHaveBeenCalledOnce()
    expect(fetchMock.mock.calls[0]![0]).toBe('/patients')
    expect(fetchMock.mock.calls[0]![1].query).toEqual({ q: 'maria', archived: undefined, page: 1, page_size: 8 })

    const text = dialog()!.textContent!
    expect(text).toContain('Maria da Silva')
    expect(text).toContain('***.456.789-**')
    for (const leaked of ['12345678909', '123.456.789-09', '11911112222', '98765', 'maria@example.com']) {
      expect(text).not.toContain(leaked)
    }
  })

  it('busca por CPF com pontuação envia o termo como digitado (o backend normaliza)', async () => {
    wrapper = await mountAs('reception')
    await openWith({ ctrlKey: true })

    await type('456.789')
    expect(fetchMock.mock.calls[0]![1].query).toMatchObject({ q: '456.789' })
    expect(optionLabels()[0]).toContain('Maria da Silva')
  })

  it('Enter no paciente destacado abre a ficha e fecha a paleta', async () => {
    wrapper = await mountAs('reception')
    await openWith({ metaKey: true })
    await type('maria')

    press('Enter', {}, input())
    await flushPromises()
    expect(navigateMock).toHaveBeenCalledWith('/patients/p1')
    expect(dialog()).toBeNull()
  })

  it('paciente sem CPF aparece sem a linha de documento', async () => {
    fetchMock.mockResolvedValue({ data: [{ ...maria, cpf: null }], meta: { page: 1, page_size: 8, total: 1 } })
    wrapper = await mountAs('reception')
    await openWith({ metaKey: true })
    await type('maria')

    expect(optionLabels()[0]).toBe('Maria da Silva')
  })

  it('mostra carregando enquanto busca, vazio sem resultado e erro se a API falha', async () => {
    wrapper = await mountAs('reception')
    await openWith({ metaKey: true })

    fetchMock.mockResolvedValue({ data: [], meta: { page: 1, page_size: 8, total: 0 } })
    await type('zzzz')
    expect(dialog()!.textContent).toContain('Nenhum resultado para “zzzz”.')

    let release: (v: unknown) => void = () => {}
    fetchMock.mockReturnValue(new Promise((resolve) => {
      release = resolve
    }))
    await type('yyyy')
    expect(dialog()!.textContent).toContain('Buscando pacientes...')
    release({ data: [], meta: { page: 1, page_size: 8, total: 0 } })
    await flushPromises()

    fetchMock.mockReset()
    fetchMock.mockRejectedValue(new Error('boom'))
    await type('xxxx')
    expect(dialog()!.textContent).toContain('Não foi possível buscar pacientes. Tente novamente.')
  })

  it('limpa o termo e os resultados ao fechar', async () => {
    wrapper = await mountAs('reception')
    await openWith({ metaKey: true })
    await type('maria')

    press('Escape', {}, input())
    await flushPromises()
    await openWith({ metaKey: true })
    expect(input().value).toBe('')
    expect(optionLabels().join(' ')).not.toContain('Maria da Silva')
  })
})

describe('GlobalSearch: telas e ações', () => {
  it('Nova consulta e Novo paciente levam ao fluxo de criação', async () => {
    // Nenhum paciente casa com o termo, como na API real: sobram as ações.
    fetchMock.mockResolvedValue({ data: [], meta: { page: 1, page_size: 8, total: 0 } })
    wrapper = await mountAs('reception')
    await openWith({ metaKey: true })

    await type('nova consulta')
    expect(optionLabels()).toContain('Nova consulta')
    press('Enter', {}, input())
    await flushPromises()
    expect(navigateMock).toHaveBeenCalledWith('/agenda?new=1')

    await openWith({ ctrlKey: true })
    await type('novo paciente')
    press('Enter', {}, input())
    await flushPromises()
    expect(navigateMock).toHaveBeenLastCalledWith('/patients?new=1')
    expect(fetchMock).toHaveBeenCalled() // a busca de pacientes segue o termo; as ações são locais
  })

  const RESTRICTED = [
    'Financeiro', 'Relatórios', 'Recebimentos', 'Configurações', 'Contas a receber', 'Contas a pagar',
    'Dados da clínica', 'Equipe', 'Salas', 'Horário de funcionamento', 'Atendimento automático'
  ]

  it.each([
    ['admin', RESTRICTED],
    ['reception', ['Financeiro', 'Contas a receber']],
    ['dentist', []]
  ] as const)('papel %s vê as telas restritas: %j', async (role, allowed) => {
    wrapper = await mountAs(role)
    await openWith({ metaKey: true })

    const seen = optionLabels()
    expect(seen).toEqual(expect.arrayContaining(['Agenda', 'Pacientes', 'Nova consulta', 'Novo paciente']))
    for (const label of RESTRICTED) {
      expect(seen.includes(label), label).toBe((allowed as readonly string[]).includes(label))
    }
  })

  it('subtela fora do menu lateral é achada pela busca e abre com Enter', async () => {
    fetchMock.mockResolvedValue({ data: [], meta: { page: 1, page_size: 8, total: 0 } })
    wrapper = await mountAs('admin')
    await openWith({ ctrlKey: true })

    await type('equipe')
    expect(optionLabels()).toContain('Equipe')
    press('Enter', {}, input())
    await flushPromises()
    expect(navigateMock).toHaveBeenCalledWith('/settings/team')
  })
})
