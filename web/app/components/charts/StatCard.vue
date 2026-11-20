<script setup lang="ts">
/** Card de indicador do Início (JBK-136): ícone + rótulo e o conteúdo com os estados do gráfico. */
import type { ChartStateName } from '~/utils/charts'

interface Props {
  icon: string
  label: string
  state: ChartStateName
  /** Altura do esqueleto de carregamento (px) */
  height?: number
  emptyTitle: string
  emptyDescription: string
  errorMessage?: string
}

withDefaults(defineProps<Props>(), { height: 96, errorMessage: undefined })

defineEmits<{ retry: [] }>()
</script>

<template>
  <UCard>
    <div class="flex items-center gap-2 text-caption text-muted">
      <UIcon
        :name="icon"
        class="w-4 h-4 text-[var(--color-primary)]"
      />
      {{ label }}
    </div>
    <div class="mt-2">
      <ChartState
        :state="state"
        :height="height"
        :empty-title="emptyTitle"
        :empty-description="emptyDescription"
        :error-message="errorMessage"
        @retry="$emit('retry')"
      >
        <slot />
      </ChartState>
    </div>
  </UCard>
</template>
