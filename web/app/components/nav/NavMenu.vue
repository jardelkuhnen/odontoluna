<script setup lang="ts">
import type { Role } from '~/types/api'
import { HOME_ITEM, groupsFor, isNavActive, visibleTo, NAV_ITEMS } from '~/utils/navigation'
import type { NavItem } from '~/utils/navigation'

/**
 * Menu agrupado: Início solto e um bloco por grupo (barra lateral e gaveta do
 * celular). Grupos sempre abertos; o grupo sem itens para o papel não existe.
 */
const props = defineProps<{
  role: Role | undefined
  path: string
  /** Barra lateral recolhida: só ícones, com um filete entre grupos. */
  collapsed?: boolean
  /** Gaveta do celular: itens maiores para o toque. */
  touch?: boolean
}>()

const groups = computed(() => groupsFor(props.role))
const visible = computed(() => visibleTo(NAV_ITEMS, props.role))

function isActive(item: NavItem): boolean {
  return isNavActive(item.to, props.path, visible.value)
}

function hasActive(items: NavItem[]): boolean {
  return items.some(isActive)
}

function itemClass(item: NavItem): string {
  const size = props.touch ? 'px-3 py-2.5' : 'px-3 py-2'
  const color = isActive(item)
    ? 'bg-[var(--color-primary-soft)] text-[var(--color-primary-soft-text)]'
    : 'text-muted hover:bg-surface hover:text-default'
  return `flex items-center gap-3 rounded-token-md text-ui transition-colors ${size} ${color}`
}
</script>

<template>
  <nav
    class="px-2 py-2 space-y-3"
    aria-label="Seções"
  >
    <NuxtLink
      :to="HOME_ITEM.to"
      :title="collapsed ? HOME_ITEM.label : undefined"
      :class="itemClass(HOME_ITEM)"
    >
      <UIcon
        :name="HOME_ITEM.icon"
        :class="touch ? 'w-5 h-5 shrink-0' : 'w-[18px] h-[18px] shrink-0'"
      />
      <span
        v-if="!collapsed"
        class="truncate"
      >
        {{ HOME_ITEM.label }}
      </span>
    </NuxtLink>

    <section
      v-for="group in groups"
      :key="group.id"
      :aria-label="group.label"
      :class="collapsed ? 'pt-2 border-t border-subtle' : ''"
    >
      <p
        v-if="!collapsed"
        class="px-3 pb-1 text-caption font-semibold tracking-wide"
        :class="hasActive(group.items) ? 'text-default' : 'text-muted'"
      >
        {{ group.label }}
      </p>
      <div class="space-y-0.5">
        <NuxtLink
          v-for="item in group.items"
          :key="item.to"
          :to="item.to"
          :title="collapsed ? item.label : undefined"
          :class="[itemClass(item), collapsed ? 'justify-center px-0' : '']"
        >
          <UIcon
            :name="item.icon"
            :class="touch ? 'w-5 h-5 shrink-0' : 'w-[18px] h-[18px] shrink-0'"
          />
          <span
            v-if="!collapsed"
            class="truncate"
          >
            {{ item.label }}
          </span>
        </NuxtLink>
      </div>
    </section>
  </nav>
</template>
