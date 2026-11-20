<script setup lang="ts">
/** Carregando, vazio, erro ou conteúdo, para qualquer gráfico. */
import type { ChartStateName } from '~/utils/charts'

interface Props {
  state: ChartStateName
  /** Altura do esqueleto de carregamento (px) */
  height?: number
  emptyTitle: string
  emptyDescription: string
  errorMessage?: string
}

withDefaults(defineProps<Props>(), { height: 200, errorMessage: 'Não foi possível carregar o gráfico.' })

defineEmits<{ retry: [] }>()
</script>

<template>
  <div
    v-if="state === 'loading'"
    role="status"
    aria-busy="true"
    class="space-y-3"
    data-testid="chart-loading"
  >
    <span class="sr-only">Carregando gráfico…</span>
    <div
      class="flex items-end gap-2 motion-safe:animate-pulse"
      :style="{ height: `${height}px` }"
      aria-hidden="true"
    >
      <div
        v-for="h in [38, 52, 46, 64, 58, 72, 66, 80, 90, 76, 96, 60]"
        :key="h"
        class="flex-1 rounded-token-xs bg-surface-muted"
        :style="{ height: `${h}%` }"
      />
    </div>
  </div>
  <EmptyState
    v-else-if="state === 'empty'"
    icon="i-lucide-chart-column"
    :title="emptyTitle"
    :description="emptyDescription"
    data-testid="chart-empty"
  />
  <EmptyState
    v-else-if="state === 'error'"
    icon="i-lucide-triangle-alert"
    title="Não foi possível carregar"
    :description="errorMessage"
    data-testid="chart-error"
  >
    <template #actions>
      <UButton
        icon="i-lucide-refresh-cw"
        @click="$emit('retry')"
      >
        Tentar de novo
      </UButton>
    </template>
  </EmptyState>
  <slot v-else />
</template>
