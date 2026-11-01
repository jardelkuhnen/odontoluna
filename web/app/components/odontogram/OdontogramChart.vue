<script setup lang="ts">
/**
 * Mapa do odontograma: as arcadas da dentição escolhida, numeração FDI, com
 * uma pequena folga na linha média. Rola na horizontal em telas estreitas.
 */
import type { OdontogramMark } from '~/types/api'

defineProps<{
  dentition: Dentition
  marks: OdontogramMark[]
  selectedTooth: number | null
}>()

defineEmits<{ select: [tooth: number] }>()
</script>

<template>
  <div
    class="overflow-x-auto"
    data-testid="odontogram-chart"
  >
    <div class="mx-auto flex w-max flex-col gap-3 py-1">
      <div
        v-for="row in archRows(dentition)"
        :key="row.key"
        class="flex gap-0.5"
        role="group"
        :aria-label="`${row.upper ? 'Arcada superior' : 'Arcada inferior'}, ${row.key.endsWith('deciduous') ? 'decíduos' : 'permanentes'}`"
        :data-testid="`row-${row.key}`"
      >
        <template
          v-for="(tooth, i) in row.teeth"
          :key="tooth"
        >
          <span
            v-if="i === row.teeth.length / 2"
            class="mx-1 w-px self-stretch bg-[var(--color-border)]"
            aria-hidden="true"
          />
          <ToothFigure
            :tooth="tooth"
            :upper="row.upper"
            :marks="marks"
            :selected="selectedTooth === tooth"
            @click="$emit('select', tooth)"
          />
        </template>
      </div>
    </div>
  </div>
</template>
