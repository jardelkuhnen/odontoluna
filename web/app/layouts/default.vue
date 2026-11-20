<script setup lang="ts">
const auth = useAuth()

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

      <NavMenu
        class="flex-1 overflow-y-auto"
        :role="auth.user.value?.role"
        :path="route.path"
        :collapsed="isSidebarCollapsed"
      />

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

    <!-- Gaveta de navegação no celular: folha que sobe da barra inferior -->
    <USlideover
      v-model:open="mobileNavOpen"
      side="bottom"
      title="Menu"
      description="Navegação por seções"
      :ui="{ content: 'max-h-[90vh] rounded-t-xl bg-surface-muted', title: 'sr-only', description: 'sr-only' }"
    >
      <template #content>
        <div class="flex flex-col min-h-0">
          <div class="mx-auto mt-2 h-1 w-9 rounded-full bg-[var(--color-border-strong)]" />
          <div class="flex items-center justify-between pl-4 pr-2">
            <p class="text-h3 text-default">
              Menu
            </p>
            <UButton
              variant="ghost"
              color="neutral"
              size="sm"
              icon="i-lucide-x"
              aria-label="Fechar"
              @click="mobileNavOpen = false"
            />
          </div>

          <NavMenu
            class="flex-1 overflow-y-auto"
            :role="auth.user.value?.role"
            :path="route.path"
            touch
          />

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
        <NuxtLink
          to="/"
          class="md:hidden shrink-0"
          aria-label="OdontoLuna"
        >
          <img
            src="/brand/logo.png"
            alt=""
            width="28"
            height="28"
          >
        </NuxtLink>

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
          class="ml-3 flex items-center gap-2 min-w-0"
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

      <main class="flex-1 p-3 pb-[calc(4rem+1.5rem+env(safe-area-inset-bottom))] sm:p-4 sm:pb-[calc(4rem+1.5rem+env(safe-area-inset-bottom))] md:p-6 min-w-0 overflow-x-clip">
        <slot />
      </main>

      <LowStockAlert />
    </div>

    <NavBottomBar
      :role="auth.user.value?.role"
      :path="route.path"
      :menu-open="mobileNavOpen"
      @open-menu="mobileNavOpen = true"
    />

    <GlobalSearch />
  </div>
</template>
