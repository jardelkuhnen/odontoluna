import { NAV_ITEMS } from '~/utils/navigation'
import type { NavItem } from '~/utils/navigation'

/**
 * Toda tela estática do app, para a busca global: as do menu lateral mais as
 * subtelas que o menu não lista. `roles` repete o `definePageMeta` da página
 * (tests/unit/utils/globalSearch.test.ts confere; tela nova sem entrada aqui
 * reprova o teste). Telas com `[id]` abrem pelas listas.
 */
export const PALETTE_SCREENS: NavItem[] = [
  ...NAV_ITEMS,
  { label: 'Contas a receber', icon: 'i-lucide-hand-coins', to: '/finance/receivables', roles: ['admin', 'reception'] },
  { label: 'Contas a pagar', icon: 'i-lucide-receipt-text', to: '/finance/payables', roles: ['admin'] },
  { label: 'Planos sem próxima manutenção', icon: 'i-lucide-wrench', to: '/plans/pending-maintenance' },
  { label: 'Dados da clínica', icon: 'i-lucide-building-2', to: '/settings/clinic', roles: ['admin'] },
  { label: 'Equipe', icon: 'i-lucide-users-round', to: '/settings/team', roles: ['admin'] },
  { label: 'Salas', icon: 'i-lucide-door-open', to: '/settings/rooms', roles: ['admin'] },
  { label: 'Horário de funcionamento', icon: 'i-lucide-clock', to: '/settings/hours', roles: ['admin'] },
  { label: 'Atendimento automático', icon: 'i-lucide-message-circle', to: '/settings/attendance', roles: ['admin'] }
]

/**
 * Ações da busca global. Levam à tela que abre o fluxo (`?new=1`); a tela é
 * quem consome o parâmetro. `roles` segue o da tela de destino (hoje, todos).
 */
export const PALETTE_ACTIONS: NavItem[] = [
  { label: 'Nova consulta', icon: 'i-lucide-calendar-plus', to: '/agenda?new=1' },
  { label: 'Novo paciente', icon: 'i-lucide-user-plus', to: '/patients?new=1' }
]

/** O que `isSearchShortcut` lê do `KeyboardEvent` (permite testar sem DOM). */
export interface ShortcutEvent {
  key: string
  metaKey: boolean
  ctrlKey: boolean
  altKey: boolean
  shiftKey: boolean
  defaultPrevented: boolean
  target: EventTarget | null
}

/**
 * ⌘K (macOS) ou Ctrl+K (Windows/Linux) abre a busca. Vale a combinação dos
 * dois em qualquer sistema. Não intercepta quando alguém já tratou o evento
 * nem em editor de texto multilinha (`textarea`, `contenteditable`), onde
 * Ctrl+K tem uso próprio (apagar até o fim da linha, inserir link).
 */
export function isSearchShortcut(e: ShortcutEvent): boolean {
  if (e.defaultPrevented || e.altKey || e.shiftKey) return false
  if (!(e.metaKey || e.ctrlKey) || e.key.toLowerCase() !== 'k') return false
  const el = e.target as { tagName?: string, isContentEditable?: boolean } | null
  return !(el?.tagName === 'TEXTAREA' || el?.isContentEditable === true)
}
