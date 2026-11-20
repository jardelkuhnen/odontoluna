<script setup lang="ts">
import type { Role } from '~/types/api'
import { NAV_ITEMS, barFor, isNavActive, visibleTo } from '~/utils/navigation'

/**
 * Barra inferior do celular: os 4 destinos mais usados do papel e o botão
 * "Menu", que abre a gaveta com o mapa completo. Quando a tela ativa só existe
 * na gaveta, o "Menu" acende.
 */
const props = defineProps<{
  role: Role | undefined
  path: string
  menuOpen: boolean
}>()

const emit = defineEmits<{ 'open-menu': [] }>()

const bar = computed(() => barFor(props.role))
const visible = computed(() => visibleTo(NAV_ITEMS, props.role))
const activeInBar = computed(() => bar.value.some(item => isNavActive(item.to, props.path, visible.value)))
const menuActive = computed(() => !activeInBar.value)

const tabClass = 'flex-1 min-w-0 min-h-16 flex flex-col items-center justify-center gap-0.5 text-caption transition-colors'
function pillClass(active: boolean): string {
  return `relative grid place-items-center w-14 h-7 rounded-full transition-colors ${active ? 'bg-[var(--color-primary-soft)]' : ''}`
}
function labelClass(active: boolean): string {
  return active ? 'text-[var(--color-primary-soft-text)] font-semibold' : 'text-muted font-medium'
}
</script>

<template>
  <nav
    class="md:hidden fixed inset-x-0 bottom-0 z-40 flex bg-surface border-t border-default pb-[env(safe-area-inset-bottom)]"
    aria-label="Navegação principal"
  >
    <NuxtLink
      v-for="item in bar"
      :key="item.to"
      :to="item.to"
      :class="[tabClass, labelClass(isNavActive(item.to, path, visible))]"
    >
      <span :class="pillClass(isNavActive(item.to, path, visible))">
        <UIcon
          :name="item.icon"
          class="w-5 h-5"
        />
      </span>
      <span class="truncate max-w-full px-1">{{ item.label }}</span>
    </NuxtLink>

    <button
      type="button"
      :class="[tabClass, labelClass(menuActive)]"
      aria-haspopup="dialog"
      :aria-expanded="menuOpen"
      @click="emit('open-menu')"
    >
      <span :class="pillClass(menuActive)">
        <UIcon
          name="i-lucide-menu"
          class="w-5 h-5"
        />
        <span
          v-if="menuActive"
          class="absolute top-0.5 right-3 w-1.5 h-1.5 rounded-full bg-[var(--color-primary)]"
          aria-hidden="true"
        />
      </span>
      <span>Menu</span>
    </button>
  </nav>
</template>
