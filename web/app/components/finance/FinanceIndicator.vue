<script setup lang="ts">
/**
 * Indicador do Financeiro: rótulo (com ponto de cor opcional), valor, apoio e,
 * no recebido/pago do mês, a barra de percentual. Não leva borda nem sombra.
 */
import type { SemanticRole } from '~/utils/semantic'

defineProps<{
  label: string
  value: string
  /** Cor do ponto antes do rótulo; sem valor, sem ponto. */
  dot?: SemanticRole
  /** Valor em vermelho (o "Vencido"). */
  danger?: boolean
  hint?: string
  /** Percentual 0–100 da barra de progresso; sem valor, sem barra. */
  progress?: number
}>()
</script>

<template>
  <div class="p-4 rounded-token-md bg-surface">
    <dt class="flex items-center gap-1.5 text-caption text-muted">
      <span
        v-if="dot"
        class="w-1.5 h-1.5 rounded-full"
        :style="{ backgroundColor: roleAccentColor(dot) }"
        aria-hidden="true"
      />
      {{ label }}
    </dt>
    <dd
      class="mt-1 text-h1 tnum"
      :class="danger ? 'text-[var(--color-danger-text)]' : 'text-default'"
    >
      {{ value }}
    </dd>
    <dd
      v-if="hint"
      class="mt-0.5 text-caption text-muted tnum"
    >
      {{ hint }}
      <div
        v-if="progress !== undefined"
        class="mt-2 h-1 rounded-full bg-surface-sunken"
        aria-hidden="true"
      >
        <div
          class="h-1 rounded-full"
          :style="{ width: `${progress}%`, backgroundColor: roleAccentColor('success') }"
        />
      </div>
    </dd>
  </div>
</template>
