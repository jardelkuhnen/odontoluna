<script setup lang="ts">
/** Variação com ícone, sinal e texto: a cor nunca é o único sinal (WCAG 1.4.1). */
import { formatSignedPercent } from '~/utils/charts'

interface Props {
  value: number | null
  unit?: string
  /** Subir é bom? (receita e ocupação: sim) */
  goodWhenUp?: boolean
}

const props = withDefaults(defineProps<Props>(), { unit: '%', goodWhenUp: true })

const direction = computed(() => {
  if (props.value === null || Math.abs(props.value) < 0.05) return 'flat'
  return props.value > 0 ? 'up' : 'down'
})

const tone = computed(() => {
  if (direction.value === 'flat') return 'neutral'
  return (direction.value === 'up') === props.goodWhenUp ? 'success' : 'danger'
})

const icon = computed(() => ({
  up: 'i-lucide-trending-up',
  down: 'i-lucide-trending-down',
  flat: 'i-lucide-minus'
})[direction.value])

const toneClass = computed(() => ({
  success: 'bg-[var(--color-success-soft)] text-[var(--color-success-text)]',
  danger: 'bg-[var(--color-danger-soft)] text-[var(--color-danger-text)]',
  neutral: 'bg-surface-muted text-muted'
})[tone.value])

const accent = computed(() => ({
  success: 'var(--color-success-accent)',
  danger: 'var(--color-danger-accent)',
  neutral: 'var(--color-text-subtle)'
})[tone.value])
</script>

<template>
  <span
    class="inline-flex items-center gap-1 rounded-token-pill px-2 py-0.5 text-caption tnum"
    :class="toneClass"
    data-testid="chart-delta"
  >
    <UIcon
      :name="icon"
      class="w-3.5 h-3.5"
      :style="{ color: accent }"
    />
    <span v-if="value === null">sem base</span>
    <span v-else>{{ formatSignedPercent(value, unit) }}</span>
  </span>
</template>
