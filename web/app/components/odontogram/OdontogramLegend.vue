<script setup lang="ts">
/** Legenda do odontograma: cores da situação e símbolo de cada tipo. `large` é a da apresentação ao paciente. */
defineProps<{ large?: boolean }>()

const KINDS = [...SURFACE_KINDS, ...STATE_KINDS, ...ORTHO_KINDS]
</script>

<template>
  <div
    :class="large ? 'space-y-4' : 'space-y-2'"
    data-testid="odontogram-legend"
  >
    <ul
      class="flex flex-wrap"
      :class="large ? 'justify-center gap-x-8 gap-y-3 text-h1 text-default' : 'gap-x-4 gap-y-1 text-caption text-muted'"
    >
      <li
        v-for="status in (['existing', 'planned'] as const)"
        :key="status"
        class="flex items-center"
        :class="large ? 'gap-3' : 'gap-1.5'"
      >
        <span
          class="inline-block rounded-sm"
          :class="large ? 'size-6' : 'size-3'"
          :style="{ background: statusColor(status) }"
          aria-hidden="true"
        />
        {{ STATUS_LABELS[status] }} ({{ status === 'existing' ? 'azul' : 'vermelho' }})
      </li>
    </ul>
    <ul
      class="flex flex-wrap"
      :class="large ? 'justify-center gap-x-8 gap-y-3 text-h1 text-default' : 'gap-x-4 gap-y-1 text-caption text-muted'"
    >
      <li
        v-for="kind in KINDS"
        :key="kind"
        class="flex items-center"
        :class="large ? 'gap-2' : 'gap-1'"
      >
        <OdontogramGlyph
          :kind="kind"
          status="existing"
          :class="large ? 'size-9' : 'size-5'"
        />
        {{ KIND_LABELS[kind] }}
      </li>
    </ul>
  </div>
</template>
