import { describe, expect, it } from 'vitest'
import { HOME_ITEM, NAV_GROUPS, NAV_ITEMS, barFor, groupsFor, isNavActive, visibleTo } from '~/utils/navigation'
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
  it('dentista não vê Contas, Recebimentos, Relatórios nem Configurações', () => {
    const seen = labels(visibleTo(NAV_ITEMS, 'dentist'))
    expect(seen).toContain('Agenda')
    for (const hidden of ['Contas', 'Recebimentos', 'Relatórios', 'Configurações']) expect(seen).not.toContain(hidden)
  })

  it('recepção vê Contas, mas não Recebimentos, Relatórios nem Configurações', () => {
    const seen = labels(visibleTo(NAV_ITEMS, 'reception'))
    expect(seen).toContain('Contas')
    for (const hidden of ['Recebimentos', 'Relatórios', 'Configurações']) expect(seen).not.toContain(hidden)
  })

  it('administrador vê todas as telas', () => {
    expect(visibleTo(NAV_ITEMS, 'admin')).toHaveLength(NAV_ITEMS.length)
  })
})

const ROLES = ['admin', 'reception', 'dentist'] as const

describe('NAV_GROUPS', () => {
  it('NAV_ITEMS é Início seguido dos itens dos grupos, na ordem', () => {
    expect(NAV_ITEMS).toEqual([HOME_ITEM, ...NAV_GROUPS.flatMap(g => g.items)])
  })

  it('cada rota aparece uma única vez', () => {
    const routes = NAV_ITEMS.map(i => i.to)
    expect(new Set(routes).size).toBe(routes.length)
  })
})

describe('groupsFor', () => {
  it.each([
    ['admin', ['Atendimento', 'Financeiro', 'Clínica']],
    ['reception', ['Atendimento', 'Financeiro', 'Clínica']],
    ['dentist', ['Atendimento', 'Clínica']],
    [undefined, ['Atendimento', 'Clínica']]
  ] as const)('papel %s vê os grupos %j (grupo vazio some)', (role, expected) => {
    expect(groupsFor(role).map(g => g.label)).toEqual(expected)
  })

  it.each([
    ['admin', { Atendimento: 4, Financeiro: 3, Clínica: 3 }],
    ['reception', { Atendimento: 4, Financeiro: 1, Clínica: 2 }],
    ['dentist', { Atendimento: 4, Clínica: 2 }]
  ] as const)('papel %s: itens por grupo', (role, expected) => {
    const counts = Object.fromEntries(groupsFor(role).map(g => [g.label, g.items.length]))
    expect(counts).toEqual(expected)
  })

  it('nenhum grupo devolvido está vazio e os itens respeitam o papel', () => {
    for (const role of ROLES) {
      for (const group of groupsFor(role)) {
        expect(group.items.length).toBeGreaterThan(0)
        expect(group.items).toEqual(visibleTo(group.items, role))
      }
    }
  })

  it('não altera NAV_GROUPS', () => {
    const before = JSON.stringify(NAV_GROUPS)
    groupsFor('dentist')
    expect(JSON.stringify(NAV_GROUPS)).toBe(before)
  })
})

describe('barFor', () => {
  it.each([
    ['admin', ['Agenda', 'Pacientes', 'Orçamentos', 'Contas']],
    ['reception', ['Agenda', 'Pacientes', 'Orçamentos', 'Contas']],
    ['dentist', ['Agenda', 'Pacientes', 'Orçamentos', 'Planos']]
  ] as const)('papel %s leva %j', (role, expected) => {
    expect(labels(barFor(role))).toEqual(expected)
  })

  it('sempre 4 destinos que o papel abre', () => {
    for (const role of ROLES) {
      const bar = barFor(role)
      expect(bar).toHaveLength(4)
      expect(bar).toEqual(visibleTo(bar, role))
    }
  })

  it('sem sessão, leva só os destinos livres', () => {
    expect(labels(barFor(undefined))).toEqual(['Agenda', 'Pacientes', 'Orçamentos', 'Planos'])
  })
})

describe('isNavActive', () => {
  const items = visibleTo(NAV_ITEMS, 'admin')

  it.each([
    ['/', '/', true],
    ['/', '/agenda', false],
    ['/agenda', '/agenda', true],
    ['/patients', '/patients/abc', true],
    ['/agenda', '/agendamento', false],
    ['/settings', '/settings/team', true],
    ['/settings', '/settings/procedures', false],
    ['/settings', '/settings/procedures/abc', false],
    ['/settings/procedures', '/settings/procedures', true],
    ['/reports', '/reports/received', false],
    ['/reports/received', '/reports/received', true],
    ['/reports', '/reports', true],
    ['/finance', '/finance/payables', true]
  ] as const)('item %s com a rota %s: %s', (to, path, expected) => {
    expect(isNavActive(to, path, items)).toBe(expected)
  })

  it('só o item mais específico acende (Catálogo, não Configurações)', () => {
    const active = items.filter(i => isNavActive(i.to, '/settings/procedures', items)).map(i => i.label)
    expect(active).toEqual(['Catálogo'])
  })

  it('subrota acende o pai quando o item mais específico não está na lista', () => {
    const withoutCatalog = items.filter(i => i.to !== '/settings/procedures')
    expect(isNavActive('/settings', '/settings/procedures', withoutCatalog)).toBe(true)
  })
})
