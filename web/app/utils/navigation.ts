import type { Role } from '~/types/api'

/** Link de tela (menu lateral e busca global). */
export interface NavItem {
  label: string
  icon: string
  to: string
  /** Papéis que veem o item; sem `roles`, todos veem. */
  roles?: Role[]
}

/** Grupo do menu: rótulo e itens, na ordem de exibição. */
export interface NavGroup {
  id: string
  label: string
  items: NavItem[]
}

/** Início fica solto, acima dos grupos. */
export const HOME_ITEM: NavItem = { label: 'Início', icon: 'i-lucide-house', to: '/' }

// Cada tarefa de tela adiciona uma entrada (docs/plan/mvp-tasks.md). É a
// fonte única de telas, grupos e papéis: menu lateral, barra inferior e busca
// global leem daqui. Decisão e alternativas: docs/prototypes/jbk-135/README.md.
export const NAV_GROUPS: NavGroup[] = [
  {
    id: 'care',
    label: 'Atendimento',
    items: [
      { label: 'Agenda', icon: 'i-lucide-calendar-days', to: '/agenda' },
      { label: 'Pacientes', icon: 'i-lucide-users', to: '/patients' },
      { label: 'Planos', icon: 'i-lucide-clipboard-check', to: '/plans' },
      { label: 'Orçamentos', icon: 'i-lucide-file-text', to: '/quotes' }
    ]
  },
  {
    id: 'money',
    label: 'Financeiro',
    items: [
      { label: 'Contas', icon: 'i-lucide-landmark', to: '/finance', roles: ['admin', 'reception'] },
      { label: 'Recebimentos', icon: 'i-lucide-wallet', to: '/reports/received', roles: ['admin'] },
      { label: 'Relatórios', icon: 'i-lucide-chart-column', to: '/reports', roles: ['admin'] }
    ]
  },
  {
    id: 'clinic',
    label: 'Clínica',
    items: [
      { label: 'Catálogo', icon: 'i-lucide-clipboard-list', to: '/settings/procedures' },
      { label: 'Estoque', icon: 'i-lucide-package', to: '/inventory' },
      { label: 'Configurações', icon: 'i-lucide-settings', to: '/settings', roles: ['admin'] }
    ]
  }
]

/** Lista plana de telas (busca global): Início e depois os grupos. */
export const NAV_ITEMS: NavItem[] = [HOME_ITEM, ...NAV_GROUPS.flatMap(group => group.items)]

/** Destinos da barra inferior do celular, do mais ao menos prioritário. */
const BAR_PRIORITY = ['/agenda', '/patients', '/quotes', '/finance', '/plans']
const BAR_SIZE = 4

/** Itens que o papel pode abrir; sem papel (sem sessão) só os livres. */
export function visibleTo<T extends { roles?: Role[] }>(items: readonly T[], role: Role | undefined): T[] {
  return items.filter(item => !item.roles || (!!role && item.roles.includes(role)))
}

/** Grupos com os itens que o papel abre; grupo que ficou vazio não aparece. */
export function groupsFor(role: Role | undefined): NavGroup[] {
  return NAV_GROUPS
    .map(group => ({ ...group, items: visibleTo(group.items, role) }))
    .filter(group => group.items.length > 0)
}

/** Os 4 primeiros destinos da prioridade que o papel abre (o dentista leva Planos no lugar de Contas). */
export function barFor(role: Role | undefined): NavItem[] {
  const visible = visibleTo(NAV_ITEMS, role)
  return BAR_PRIORITY
    .map(to => visible.find(item => item.to === to))
    .filter((item): item is NavItem => item !== undefined)
    .slice(0, BAR_SIZE)
}

/**
 * Item ativo: rota exata ou subrota, salvo se outro item mais específico casar
 * (`/settings/procedures` acende Catálogo, não Configurações).
 */
export function isNavActive(to: string, path: string, items: readonly NavItem[]): boolean {
  if (to === '/') return path === '/'
  if (path === to) return true
  if (!path.startsWith(to + '/')) return false
  return !items.some(item => item.to.length > to.length && path.startsWith(item.to))
}
