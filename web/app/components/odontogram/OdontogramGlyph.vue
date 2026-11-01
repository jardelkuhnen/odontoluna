<script setup lang="ts">
/**
 * Símbolo de uma marcação (viewBox 24×24), o mesmo no mapa e na legenda:
 * cor pela situação (azul existente, vermelho planejado) e forma pelo tipo.
 * Precisa de `OdontogramDefs` na tela para cárie e selante.
 */
import type { OdontogramKind, OdontogramStatus } from '~/types/api'

const props = defineProps<{ kind: OdontogramKind, status: OdontogramStatus }>()

const color = computed(() => statusColor(props.status))
const fill = computed(() => faceFill(props.kind, props.status))
</script>

<template>
  <svg
    viewBox="0 0 24 24"
    aria-hidden="true"
    focusable="false"
  >
    <rect
      v-if="kind === 'restoration' || kind === 'cavity' || kind === 'sealant'"
      x="4"
      y="4"
      width="16"
      height="16"
      rx="2"
      :fill="fill"
      :stroke="color"
      stroke-width="1.5"
    />
    <g
      v-else-if="kind === 'absent'"
      :stroke="color"
      stroke-width="2.5"
      stroke-linecap="round"
    >
      <line
        x1="4"
        y1="4"
        x2="20"
        y2="20"
      />
      <line
        x1="20"
        y1="4"
        x2="4"
        y2="20"
      />
    </g>
    <line
      v-else-if="kind === 'extraction_indicated'"
      x1="4"
      y1="20"
      x2="20"
      y2="4"
      :stroke="color"
      stroke-width="2.5"
      stroke-linecap="round"
    />
    <path
      v-else-if="kind === 'implant'"
      d="M7 3h10v3H7zM9.5 7h5v10L12 21l-2.5-4z"
      :fill="color"
    />
    <circle
      v-else-if="kind === 'crown'"
      cx="12"
      cy="12"
      r="9"
      fill="none"
      :stroke="color"
      stroke-width="2"
    />
    <rect
      v-else-if="kind === 'bracket'"
      x="7"
      y="7"
      width="10"
      height="10"
      rx="1"
      :fill="color"
    />
    <g
      v-else
      fill="none"
      :stroke="color"
      stroke-width="2"
    >
      <circle
        cx="12"
        cy="12"
        r="7"
      />
      <line
        x1="5"
        y1="12"
        x2="19"
        y2="12"
      />
    </g>
  </svg>
</template>
