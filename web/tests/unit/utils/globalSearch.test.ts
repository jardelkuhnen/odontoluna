import { readdirSync, readFileSync } from 'node:fs'
import { join, relative } from 'node:path'
import { describe, expect, it } from 'vitest'
import { isSearchShortcut, PALETTE_ACTIONS, PALETTE_SCREENS } from '~/utils/globalSearch'
import { visibleTo } from '~/utils/navigation'
import type { ShortcutEvent } from '~/utils/globalSearch'

function event(over: Partial<ShortcutEvent> = {}): ShortcutEvent {
  return {
    key: 'k', metaKey: false, ctrlKey: false, altKey: false, shiftKey: false,
    defaultPrevented: false, target: null, ...over
  }
}

describe('isSearchShortcut', () => {
  it.each([
    ['⌘K (Meta+K)', { metaKey: true }],
    ['Ctrl+K', { ctrlKey: true }],
    ['⌘K com Caps Lock (K maiúsculo)', { metaKey: true, key: 'K' }],
    ['Ctrl+K em input de uma linha', { ctrlKey: true, target: { tagName: 'INPUT' } as unknown as EventTarget }]
  ])('abre com %s', (_name, over) => {
    expect(isSearchShortcut(event(over))).toBe(true)
  })

  it.each([
    ['K sem modificador', {}],
    ['outra tecla com ⌘', { metaKey: true, key: 'j' }],
    ['outra tecla com Ctrl', { ctrlKey: true, key: 'p' }],
    ['⌘⇧K', { metaKey: true, shiftKey: true }],
    ['Ctrl+Alt+K', { ctrlKey: true, altKey: true }],
    ['evento já tratado por outro (defaultPrevented)', { ctrlKey: true, defaultPrevented: true }],
    ['Ctrl+K em textarea', { ctrlKey: true, target: { tagName: 'TEXTAREA' } as unknown as EventTarget }],
    ['⌘K em contenteditable', { metaKey: true, target: { tagName: 'DIV', isContentEditable: true } as unknown as EventTarget }]
  ])('não abre com %s', (_name, over) => {
    expect(isSearchShortcut(event(over))).toBe(false)
  })
})

describe('PALETTE_ACTIONS', () => {
  it('Nova consulta e Novo paciente levam ao fluxo de criação da tela', () => {
    expect(PALETTE_ACTIONS.map(a => [a.label, a.to])).toEqual([
      ['Nova consulta', '/agenda?new=1'],
      ['Novo paciente', '/patients?new=1']
    ])
  })
})

// --- Toda tela estática está na paleta, com o papel da página --------------

const PAGES_DIR = join(import.meta.dirname, '../../../app/pages')

function pageFiles(dir: string): string[] {
  return readdirSync(dir, { withFileTypes: true }).flatMap(entry =>
    entry.isDirectory() ? pageFiles(join(dir, entry.name)) : [join(dir, entry.name)])
}

/** Rotas estáticas e logadas: sem `[param]`, sem `_dev` e fora dos layouts guest/print. */
function appScreens() {
  return pageFiles(PAGES_DIR)
    .filter(f => f.endsWith('.vue'))
    .map(file => ({ file, src: readFileSync(file, 'utf8') }))
    .filter(({ file, src }) => {
      const rel = relative(PAGES_DIR, file)
      return !rel.includes('[') && !rel.split('/').some(part => part.startsWith('_'))
        && !/layout:\s*'(guest|print)'/.test(src)
    })
    .map(({ file, src }) => {
      const route = '/' + relative(PAGES_DIR, file).replace(/\.vue$/, '').replace(/(^|\/)index$/, '')
      const roles = /definePageMeta\(\{[^}]*roles:\s*\[([^\]]*)\]/.exec(src)?.[1]
      return { route, roles: roles ? [...roles.matchAll(/'(\w+)'/g)].map(m => m[1]) : undefined }
    })
}

describe('PALETTE_SCREENS', () => {
  const screens = appScreens()

  it('encontra as telas do app (a varredura não pode ficar vazia)', () => {
    expect(screens.length).toBeGreaterThanOrEqual(15)
  })

  it.each(screens)('$route está na paleta com os papéis da página ($roles)', ({ route, roles }) => {
    const entry = PALETTE_SCREENS.find(s => s.to === route)
    expect(entry, `${route} falta em PALETTE_SCREENS`).toBeDefined()
    expect(entry!.roles).toEqual(roles)
  })

  it('não há rota repetida nem entrada sem página', () => {
    const routes = PALETTE_SCREENS.map(s => s.to)
    expect(new Set(routes).size).toBe(routes.length)
    const known = new Set(screens.map(s => s.route))
    expect(routes.filter(r => !known.has(r))).toEqual([])
  })

  it.each([
    ['admin', ['Equipe', 'Salas', 'Contas a pagar', 'Contas a receber', 'Dados da clínica']],
    ['reception', ['Contas a receber']],
    ['dentist', []]
  ] as const)('papel %s vê as subtelas restritas %j', (role, expected) => {
    const seen = visibleTo(PALETTE_SCREENS, role).map(s => s.label)
    const restricted = ['Equipe', 'Salas', 'Contas a pagar', 'Contas a receber', 'Dados da clínica']
    expect(restricted.filter(l => seen.includes(l))).toEqual(restricted.filter(l => (expected as readonly string[]).includes(l)))
  })
})
