<script setup lang="ts">
// PROTÓTIPO JBK-136. Carregando / vazio / com dados para qualquer gráfico.
import type { ChartState } from '~/utils/prototypes/jbk136'

interface Props {
  state: ChartState
  height?: number
  emptyTitle: string
  emptyDescription: string
}

withDefaults(defineProps<Props>(), { height: 200 })
</script>

<template>
  <div
    v-if="state === 'loading'"
    role="status"
    aria-busy="true"
    class="space-y-3"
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
    <div
      class="h-4 w-2/3 rounded-token-xs bg-surface-muted motion-safe:animate-pulse"
      aria-hidden="true"
    />
  </div>
  <EmptyState
    v-else-if="state === 'empty'"
    icon="i-lucide-chart-column"
    :title="emptyTitle"
    :description="emptyDescription"
  />
  <slot v-else />
</template>
