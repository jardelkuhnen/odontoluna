<script setup lang="ts">
/** Legenda do odontograma: cores da situação e símbolo de cada tipo. */
const KINDS = [...SURFACE_KINDS, ...STATE_KINDS, ...ORTHO_KINDS]
</script>

<template>
  <div
    class="space-y-2"
    data-testid="odontogram-legend"
  >
    <ul class="flex flex-wrap gap-x-4 gap-y-1 text-caption text-muted">
      <li
        v-for="status in (['existing', 'planned'] as const)"
        :key="status"
        class="flex items-center gap-1.5"
      >
        <span
          class="inline-block size-3 rounded-sm"
          :style="{ background: statusColor(status) }"
          aria-hidden="true"
        />
        {{ STATUS_LABELS[status] }} ({{ status === 'existing' ? 'azul' : 'vermelho' }})
      </li>
    </ul>
    <ul class="flex flex-wrap gap-x-4 gap-y-1 text-caption text-muted">
      <li
        v-for="kind in KINDS"
        :key="kind"
        class="flex items-center gap-1"
      >
        <OdontogramGlyph
          :kind="kind"
          status="existing"
          class="size-5"
        />
        {{ KIND_LABELS[kind] }}
      </li>
    </ul>
  </div>
</template>
