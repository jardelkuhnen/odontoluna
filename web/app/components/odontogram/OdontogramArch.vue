<script setup lang="ts">
/**
 * Odontograma em arcada: cada arcada em ferradura, com o desenho do dente
 * por tipo e a numeração FDI. Na dentição mista a arcada decídua fica dentro
 * da permanente. `readonly` (apresentação ao paciente) tira a interação e
 * aumenta o número.
 */
import type { OdontogramMark, OdontogramSurface } from '~/types/api'

const props = defineProps<{
  dentition: Dentition
  marks: OdontogramMark[]
  selectedTooth?: number | null
  selectedSurface?: OdontogramSurface | null
  readonly?: boolean
}>()

const emit = defineEmits<{ select: [tooth: number, surface: OdontogramSurface] }>()

const arches = computed(() => {
  const rows = archRows(props.dentition)
  return [true, false].map(upper => ({
    upper,
    rows: rows
      .filter(r => r.upper === upper)
      .map((row) => {
        // Na dentição mista a decídua fica dentro da permanente, com números menores.
        const nested = props.dentition === 'mixed' && row.key.endsWith('deciduous')
        return { row, nested, slots: archSlots(row, nested) }
      })
  }))
})

function rowLabel(row: ArchRow) {
  return `${row.upper ? 'Arcada superior' : 'Arcada inferior'}, ${row.key.endsWith('deciduous') ? 'decíduos' : 'permanentes'}`
}
</script>

<template>
  <div
    class="mx-auto flex w-full flex-col gap-2"
    :class="readonly ? 'max-w-[900px]' : 'max-w-[760px]'"
    data-testid="odontogram-arch"
  >
    <svg
      v-for="arch in arches"
      :key="arch.upper ? 'upper' : 'lower'"
      :viewBox="`0 0 ${ARCH_BOX.width} ${ARCH_BOX.height}`"
      class="mx-auto w-full"
      :style="readonly ? { maxHeight: '30vh' } : undefined"
      role="group"
      :aria-label="arch.upper ? 'Arcada superior' : 'Arcada inferior'"
      :data-testid="arch.upper ? 'arch-upper' : 'arch-lower'"
    >
      <template
        v-for="{ row, slots, nested } in arch.rows"
        :key="row.key"
      >
        <g
          role="group"
          :aria-label="rowLabel(row)"
          :data-testid="`row-${row.key}`"
        >
          <OdontogramArchTooth
            v-for="s in slots"
            :key="s.tooth"
            :placement="s"
            :marks="marks"
            :selected="selectedTooth === s.tooth"
            :selected-surface="selectedSurface ?? null"
            :readonly="readonly"
            @select="(tooth, surface) => emit('select', tooth, surface)"
          />
          <text
            v-for="s in slots"
            :key="`n-${s.tooth}`"
            :x="s.labelX"
            :y="s.labelY"
            text-anchor="middle"
            dominant-baseline="central"
            class="tabular-nums"
            :font-size="(readonly ? 15 : 12) * (nested ? 0.75 : 1)"
            :font-weight="selectedTooth === s.tooth ? 700 : 500"
            :fill="selectedTooth === s.tooth ? 'var(--color-odo-gold)' : 'var(--color-odo-outline)'"
            aria-hidden="true"
            pointer-events="none"
          >{{ s.tooth }}</text>
        </g>
      </template>
    </svg>
  </div>
</template>
