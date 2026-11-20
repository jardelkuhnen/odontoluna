import type { Role } from '~/types/api'

/** Link de tela (menu lateral e busca global). */
export interface NavItem {
  label: string
  icon: string
  to: string
  /** Papéis que veem o item; sem `roles`, todos veem. */
  roles?: Role[]
}

// Cada tarefa de tela adiciona uma entrada (docs/plan/mvp-tasks.md). É a
// fonte única de telas e papéis: menu lateral e busca global leem daqui.
export const NAV_ITEMS: NavItem[] = [
  { label: 'Início', icon: 'i-lucide-house', to: '/' },
  { label: 'Agenda', icon: 'i-lucide-calendar-days', to: '/agenda' },
  { label: 'Pacientes', icon: 'i-lucide-users', to: '/patients' },
  { label: 'Planos', icon: 'i-lucide-clipboard-check', to: '/plans' },
  { label: 'Estoque', icon: 'i-lucide-package', to: '/inventory' },
  { label: 'Orçamentos', icon: 'i-lucide-file-text', to: '/quotes' },
  { label: 'Catálogo', icon: 'i-lucide-clipboard-list', to: '/settings/procedures' },
  { label: 'Financeiro', icon: 'i-lucide-landmark', to: '/finance', roles: ['admin', 'reception'] },
  { label: 'Relatórios', icon: 'i-lucide-chart-column', to: '/reports', roles: ['admin'] },
  { label: 'Recebimentos', icon: 'i-lucide-wallet', to: '/reports/received', roles: ['admin'] },
  { label: 'Configurações', icon: 'i-lucide-settings', to: '/settings', roles: ['admin'] }
]

/** Itens que o papel pode abrir; sem papel (sem sessão) só os livres. */
export function visibleTo<T extends { roles?: Role[] }>(items: readonly T[], role: Role | undefined): T[] {
  return items.filter(item => !item.roles || (!!role && item.roles.includes(role)))
}
