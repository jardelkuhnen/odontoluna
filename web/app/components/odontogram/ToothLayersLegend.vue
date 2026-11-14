<script setup lang="ts">
/**
 * Camadas do dente na vista de corte: cor, nome e o que cada uma é. Tocar em
 * uma destaca a camada inteira dentro do dente; tocar de novo volta ao corte.
 */
import { LAYERS } from '~/utils/odontogram3d/anatomy'
import type { LayerKey } from '~/utils/odontogram3d/anatomy'

defineProps<{ modelValue: LayerKey | null }>()

defineEmits<{
  'update:modelValue': [layer: LayerKey | null]
}>()
</script>

<template>
  <div
    role="group"
    aria-label="Camadas do dente"
    class="grid gap-1.5 grid-cols-[repeat(auto-fill,minmax(230px,1fr))]"
    data-testid="tooth-layers"
  >
    <button
      v-for="layer in LAYERS"
      :key="layer.key"
      type="button"
      :aria-pressed="modelValue === layer.key"
      :data-testid="`layer-${layer.key}`"
      class="grid grid-cols-[14px_1fr] items-center gap-x-2.5 gap-y-0.5 w-full px-2.5 py-2 text-left cursor-pointer rounded-token-md bg-transparent shadow-[inset_0_0_0_1px_var(--color-border-subtle)] transition-colors duration-150 motion-reduce:transition-none hover:bg-surface-muted aria-pressed:bg-surface-muted aria-pressed:shadow-[inset_0_0_0_1px_var(--color-border-strong)] focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-[var(--color-primary)]"
      @click="$emit('update:modelValue', modelValue === layer.key ? null : layer.key)"
    >
      <span
        class="size-3.5 rounded-[4px] shadow-[inset_0_0_0_1px_var(--color-border)]"
        :style="{ background: `var(--color-anat-${layer.key})` }"
        aria-hidden="true"
      />
      <span class="text-body font-medium text-default">{{ layer.label }}</span>
      <span class="col-start-2 text-caption text-muted">{{ layer.text }}</span>
    </button>
  </div>
</template>
