<script setup lang="ts">
/**
 * Heatmap de ocupação por dia da semana e hora (JBK-136): uma matiz (primário) em 5 faixas, o
 * número em cada célula (a cor nunca é o único sinal), média do dia sob o nome do dia e legenda.
 * "—" cinza é horário fechado, diferente de "0% ocupado". Ao lado, uma leitura rápida.
 */
import type { OccupancyHeatmap } from '~/types/api'
import {
  busiestSlots, dayRanking, emptiestSlots, formatMinutes, formatPct, heatBin, slotLabel, toHeatGrid
} from '~/utils/charts'
import type { HeatSlot } from '~/utils/charts'

interface Props {
  heatmap: OccupancyHeatmap
}

const props = defineProps<Props>()

const BIN_LABELS = ['menos de 25%', '25 a 49%', '50 a 74%', '75 a 89%', '90% ou mais']
/** % do primário misturado à superfície em cada faixa. */
const MIX = [8, 24, 44, 68, 100]

const grid = computed(() => toHeatGrid(props.heatmap))
const columns = computed(() => `2.5rem repeat(${grid.value?.days.length ?? 0}, minmax(0, 1fr))`)

const active = ref<{ row: number, col: number } | null>(null)
watch(() => props.heatmap, () => {
  active.value = null
})

function cellStyle(cell: HeatSlot | null) {
  if (!cell) return {}
  const bin = heatBin(cell.pct)
  return {
    background: `color-mix(in srgb, var(--color-primary) ${MIX[bin]}%, var(--color-surface))`,
    // As faixas altas ficam claras nos dois temas: tinta escura fixa mantém contraste AA.
    color: bin >= 3 ? '#0F1116' : 'var(--color-text)'
  }
}

const detail = computed(() => {
  if (!grid.value || !active.value) return null
  const day = grid.value.days[active.value.col]!
  const row = grid.value.rows[active.value.row]!
  const cell = row.cells[active.value.col] ?? null
  return { title: slotLabel(day.long, row.label), cell }
})

const free = computed(() => grid.value ? emptiestSlots(grid.value, 3) : [])
const full = computed(() => grid.value ? busiestSlots(grid.value, 3) : [])
const ranking = computed(() => grid.value ? dayRanking(grid.value) : null)

const dayLong = (weekday: number) => grid.value!.days.find(d => d.weekday === weekday)!.long
const hourText = (hour: number) => grid.value!.rows.find(r => r.hour === hour)!.label
</script>

<template>
  <div
    v-if="grid"
    class="grid gap-6 lg:grid-cols-[minmax(0,1fr)_18rem]"
    data-testid="occupancy-heatmap"
  >
    <div class="min-w-0">
      <div
        class="grid gap-0.5"
        :style="{ gridTemplateColumns: columns }"
        role="group"
        aria-label="Ocupação por dia da semana e hora. Use Tab para percorrer as células."
        data-testid="heatmap-grid"
      >
        <span aria-hidden="true" />
        <div
          v-for="d in grid.days"
          :key="d.weekday"
          class="text-center pb-1.5"
          aria-hidden="true"
        >
          <div class="text-caption text-default font-medium">
            {{ d.short }}
          </div>
          <div class="text-micro text-muted tnum">
            {{ formatPct(d.avgPct) }}
          </div>
        </div>

        <template
          v-for="(row, r) in grid.rows"
          :key="row.hour"
        >
          <span
            class="text-caption text-muted tnum flex items-center"
            aria-hidden="true"
          >{{ row.label }}</span>
          <button
            v-for="(cell, c) in row.cells"
            :key="c"
            type="button"
            class="h-7 rounded-token-xs text-micro tnum flex items-center justify-center focus-visible:outline-2 focus-visible:outline-offset-1 focus-visible:outline-[var(--color-primary)]"
            :class="[
              cell === null ? 'bg-surface-muted text-subtle' : '',
              active?.row === r && active?.col === c ? 'outline-2 outline-offset-1 outline-[var(--color-text)]' : ''
            ]"
            :style="cellStyle(cell)"
            :aria-label="cell === null
              ? `${grid.days[c]!.long} ${row.label}: fechado`
              : `${grid.days[c]!.long} ${row.label}: ${formatPct(cell.pct)} ocupado`"
            data-testid="heatmap-cell"
            @click="active = { row: r, col: c }"
            @focus="active = { row: r, col: c }"
            @mouseenter="active = { row: r, col: c }"
          >
            {{ cell === null ? '—' : Math.round(cell.pct) }}
          </button>
        </template>
      </div>

      <div class="mt-4 flex flex-wrap items-center gap-x-4 gap-y-2 text-caption text-muted">
        <span>% ocupado:</span>
        <span
          v-for="(label, i) in BIN_LABELS"
          :key="label"
          class="flex items-center gap-1.5"
        >
          <span
            class="w-3.5 h-3.5 rounded-token-xs"
            :style="{ background: `color-mix(in srgb, var(--color-primary) ${MIX[i]}%, var(--color-surface))` }"
          />
          {{ label }}
        </span>
        <span class="flex items-center gap-1.5">
          <span class="w-3.5 h-3.5 rounded-token-xs bg-surface-muted" /> — fechado
        </span>
      </div>

      <p
        class="mt-4 pt-4 border-t border-subtle text-body text-default"
        aria-live="polite"
        data-testid="heatmap-detail"
      >
        <template v-if="!detail">
          Passe o mouse, toque ou use Tab em uma célula para ver o detalhe.
        </template>
        <template v-else-if="detail.cell === null">
          <span class="font-semibold">{{ detail.title }}</span>: fora do horário de funcionamento (não entra na conta).
        </template>
        <template v-else>
          <span class="font-semibold">{{ detail.title }}</span>:
          <span class="tnum font-semibold">{{ formatPct(detail.cell.pct) }}</span> ocupado
          (<span class="tnum">{{ formatMinutes(detail.cell.bookedMinutes) }} de {{ formatMinutes(detail.cell.capacityMinutes) }}</span>
          nas últimas {{ heatmap.weeks }} semanas, somando as salas).
        </template>
      </p>
    </div>

    <aside
      class="space-y-5 lg:border-l lg:border-subtle lg:pl-6"
      aria-label="Leitura rápida"
      data-testid="heatmap-quick"
    >
      <h3 class="text-h3 text-default">
        Leitura rápida
      </h3>
      <div>
        <h4 class="text-caption font-semibold text-muted mb-1.5">
          Mais vazios (bons para encaixes)
        </h4>
        <ul class="space-y-1 text-body">
          <li
            v-for="s in free"
            :key="`${s.weekday}:${s.hour}`"
            class="flex items-baseline justify-between gap-3"
          >
            <span>{{ slotLabel(dayLong(s.weekday), hourText(s.hour)) }}</span>
            <span class="tnum text-muted">{{ formatPct(s.pct) }}</span>
          </li>
        </ul>
      </div>
      <div>
        <h4 class="text-caption font-semibold text-muted mb-1.5">
          Mais cheios
        </h4>
        <ul class="space-y-1 text-body">
          <li
            v-for="s in full"
            :key="`${s.weekday}:${s.hour}`"
            class="flex items-baseline justify-between gap-3"
          >
            <span>{{ slotLabel(dayLong(s.weekday), hourText(s.hour)) }}</span>
            <span class="tnum text-muted">{{ formatPct(s.pct) }}</span>
          </li>
        </ul>
      </div>
      <div v-if="ranking">
        <h4 class="text-caption font-semibold text-muted mb-1.5">
          Dia mais e menos cheio
        </h4>
        <p class="text-body">
          <span class="inline-block first-letter:uppercase">{{ ranking.busiest.name }}</span>
          <span class="tnum text-muted"> ({{ formatPct(ranking.busiest.pct) }})</span> e
          <span>{{ ranking.emptiest.name }}</span>
          <span class="tnum text-muted"> ({{ formatPct(ranking.emptiest.pct) }})</span>.
        </p>
      </div>
    </aside>
  </div>
</template>
