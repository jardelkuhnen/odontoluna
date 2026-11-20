import { describe, expect, it } from 'vitest'
import { NAV_ITEMS, visibleTo } from '~/utils/navigation'
import type { NavItem } from '~/utils/navigation'

const labels = (items: NavItem[]) => items.map(i => i.label)

describe('visibleTo', () => {
  const items: NavItem[] = [
    { label: 'Livre', icon: 'i', to: '/a' },
    { label: 'Admin', icon: 'i', to: '/b', roles: ['admin'] },
    { label: 'Admin e recepção', icon: 'i', to: '/c', roles: ['admin', 'reception'] }
  ]

  it.each([
    ['admin', ['Livre', 'Admin', 'Admin e recepção']],
    ['reception', ['Livre', 'Admin e recepção']],
    ['dentist', ['Livre']],
    [undefined, ['Livre']]
  ] as const)('papel %s vê %j', (role, expected) => {
    expect(labels(visibleTo(items, role))).toEqual(expected)
  })

  it('item com lista de papéis vazia não aparece para ninguém', () => {
    const nobody: NavItem[] = [{ label: 'x', icon: 'i', to: '/x', roles: [] }]
    expect(visibleTo(nobody, 'admin')).toEqual([])
  })
})

describe('NAV_ITEMS (AGENTS.md §7)', () => {
  it('dentista não vê Financeiro, Recebimentos nem Configurações', () => {
    const seen = labels(visibleTo(NAV_ITEMS, 'dentist'))
    expect(seen).toContain('Agenda')
    for (const hidden of ['Financeiro', 'Recebimentos', 'Configurações']) expect(seen).not.toContain(hidden)
  })

  it('recepção vê Financeiro, mas não Recebimentos nem Configurações', () => {
    const seen = labels(visibleTo(NAV_ITEMS, 'reception'))
    expect(seen).toContain('Financeiro')
    for (const hidden of ['Recebimentos', 'Configurações']) expect(seen).not.toContain(hidden)
  })

  it('administrador vê todas as telas', () => {
    expect(visibleTo(NAV_ITEMS, 'admin')).toHaveLength(NAV_ITEMS.length)
  })
})
