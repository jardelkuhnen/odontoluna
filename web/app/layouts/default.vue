<script setup lang="ts">
import type { Role } from '~/types/api'

interface NavItem {
  label: string
  icon: string
  to: string
  /** Papéis que veem o item; sem `roles`, todos veem. */
  roles?: Role[]
}

// Cada tarefa de tela adiciona uma entrada (docs/plan/mvp-tasks.md).
const allNavItems: NavItem[] = [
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

const auth = useAuth()
const navItems = computed(() =>
  allNavItems.filter(item => !item.roles || auth.hasRole(...item.roles))
)

const { init: initDensity } = useDensity()
const route = useRoute()

// Barra lateral (desktop/tablet)
const isSidebarCollapsed = useState('sidebar:collapsed', () => false)

// Gaveta no celular (efêmera, não persiste)
const mobileNavOpen = ref(false)

watch(() => route.path, () => {
  mobileNavOpen.value = false
})

onMounted(() => {
  try {
    const savedState = localStorage.getItem('sidebar:collapsed')
    if (savedState !== null) {
      isSidebarCollapsed.value = savedState === 'true'
    } else if (window.matchMedia('(min-width: 768px) and (max-width: 1023px)').matches) {
      // Tablet: barra recolhida por padrão para dar espaço ao conteúdo
      isSidebarCollapsed.value = true
    }
  } catch {
    // localStorage indisponível (modo privado): mantém o padrão
  }
  initDensity()
})

function toggleSidebar() {
  isSidebarCollapsed.value = !isSidebarCollapsed.value
  try {
    localStorage.setItem('sidebar:collapsed', String(isSidebarCollapsed.value))
  } catch {
    // preferência só não é lembrada
  }
}

// Item ativo: rota exata ou subrota, salvo se outro item mais específico casar.
function isActive(to: string): boolean {
  if (to === '/') return route.path === '/'
  if (route.path === to) return true
  if (!route.path.startsWith(to + '/')) return false
  return !navItems.value.some(item =>
    item.to.length > to.length && route.path.startsWith(item.to)
  )
}

function navClass(to: string): string {
  return isActive(to)
    ? 'bg-[var(--color-primary-soft)] text-[var(--color-primary-soft-text)]'
    : 'text-muted hover:bg-surface hover:text-default'
}
</script>

<template>
  <div class="min-h-screen flex bg-canvas">
    <!-- Barra lateral desktop/tablet (oculta no celular) -->
    <aside
      class="hidden md:flex fixed inset-y-0 left-0 z-50 flex-col bg-surface-muted transition-[width] duration-150 ease-out"
      :class="isSidebarCollapsed ? 'w-16' : 'w-60'"
    >
      <div class="flex items-center h-14 px-4">
        <NuxtLink
          to="/"
          class="flex items-center gap-2 overflow-hidden"
          aria-label="OdontoLuna"
        >
          <img
            src="/brand/logo.png"
            alt=""
            width="32"
            height="32"
            class="shrink-0"
          >
          <span
            v-if="!isSidebarCollapsed"
            class="text-h2 text-default truncate"
          >
            OdontoLuna
          </span>
        </NuxtLink>
      </div>

      <nav class="flex-1 px-2 py-2 space-y-1 overflow-y-auto">
        <NuxtLink
          v-for="item in navItems"
          :key="item.to"
          :to="item.to"
          :title="isSidebarCollapsed ? item.label : undefined"
          class="group flex items-center gap-3 px-3 py-2 rounded-token-md text-ui transition-colors"
          :class="navClass(item.to)"
        >
          <UIcon
            :name="item.icon"
            class="w-[18px] h-[18px] shrink-0"
          />
          <span
            v-if="!isSidebarCollapsed"
            class="truncate"
          >
            {{ item.label }}
          </span>
        </NuxtLink>
      </nav>

      <div
        v-if="auth.user.value"
        class="px-3 py-3 border-t border-subtle flex items-center gap-3"
        :class="isSidebarCollapsed ? 'justify-center' : ''"
      >
        <UAvatar
          :alt="auth.user.value.name"
          size="sm"
          class="shrink-0"
        />
        <div
          v-if="!isSidebarCollapsed"
          class="flex-1 min-w-0"
        >
          <p class="text-ui text-default truncate">
            {{ auth.user.value.name }}
          </p>
          <p class="text-caption text-subtle truncate">
            {{ ROLE_LABEL[auth.user.value.role] }}
          </p>
        </div>
      </div>
    </aside>

    <!-- Gaveta de navegação no celular -->
    <USlideover
      v-model:open="mobileNavOpen"
      side="left"
      title="Menu"
      :ui="{ content: 'w-72 max-w-[80vw] bg-surface-muted' }"
    >
      <template #content>
        <div class="flex flex-col h-full">
          <div class="flex items-center justify-between h-14 px-4">
            <NuxtLink
              to="/"
              class="flex items-center gap-2 overflow-hidden"
              aria-label="OdontoLuna"
              @click="mobileNavOpen = false"
            >
              <img
                src="/brand/logo.png"
                alt=""
                width="32"
                height="32"
                class="shrink-0"
              >
              <span class="text-h2 text-default truncate">OdontoLuna</span>
            </NuxtLink>
            <UButton
              variant="ghost"
              color="neutral"
              size="sm"
              icon="i-lucide-x"
              aria-label="Fechar"
              @click="mobileNavOpen = false"
            />
          </div>

          <nav class="flex-1 px-2 py-2 space-y-1 overflow-y-auto">
            <NuxtLink
              v-for="item in navItems"
              :key="item.to"
              :to="item.to"
              class="group flex items-center gap-3 px-3 py-3 rounded-token-md text-ui transition-colors"
              :class="navClass(item.to)"
            >
              <UIcon
                :name="item.icon"
                class="w-5 h-5 shrink-0"
              />
              <span class="truncate">{{ item.label }}</span>
            </NuxtLink>
          </nav>

          <div
            v-if="auth.user.value"
            class="px-3 py-3 border-t border-subtle flex items-center gap-3"
          >
            <UAvatar
              :alt="auth.user.value.name"
              size="sm"
              class="shrink-0"
            />
            <div class="flex-1 min-w-0">
              <p class="text-ui text-default truncate">
                {{ auth.user.value.name }}
              </p>
              <p class="text-caption text-subtle truncate">
                {{ ROLE_LABEL[auth.user.value.role] }}
              </p>
            </div>
          </div>
        </div>
      </template>
    </USlideover>

    <!-- Coluna principal -->
    <div
      class="flex-1 flex flex-col min-w-0 transition-[margin] duration-150 ease-out"
      :class="isSidebarCollapsed ? 'md:ml-16' : 'md:ml-60'"
    >
      <header class="sticky top-0 z-40 flex items-center h-14 px-3 sm:px-4 bg-surface border-b border-subtle">
        <UButton
          class="md:hidden"
          variant="ghost"
          color="neutral"
          size="sm"
          icon="i-lucide-menu"
          aria-label="Abrir menu"
          @click="mobileNavOpen = true"
        />

        <UButton
          class="hidden md:inline-flex"
          variant="ghost"
          color="neutral"
          size="sm"
          :icon="isSidebarCollapsed ? 'i-lucide-panel-left-open' : 'i-lucide-panel-left-close'"
          aria-label="Alternar barra lateral"
          @click="toggleSidebar"
        />

        <div
          v-if="auth.clinic.value"
          class="ml-3 sm:ml-4 flex items-center gap-2 min-w-0"
        >
          <UIcon
            name="i-lucide-building-2"
            class="w-4 h-4 text-subtle shrink-0"
          />
          <span class="text-ui text-muted truncate">
            {{ auth.clinic.value.trade_name }}
          </span>
        </div>

        <div class="flex-1" />

        <div class="flex items-center gap-1">
          <DensityToggle />
          <UColorModeButton />
          <UButton
            v-if="auth.isAuthenticated.value"
            variant="ghost"
            color="neutral"
            size="sm"
            icon="i-lucide-log-out"
            aria-label="Sair"
            @click="auth.logout()"
          >
            <span class="hidden sm:inline">Sair</span>
          </UButton>
        </div>
      </header>

      <main class="flex-1 p-3 sm:p-4 md:p-6 min-w-0 overflow-x-clip">
        <slot />
      </main>

      <LowStockAlert />
    </div>
  </div>
</template>
