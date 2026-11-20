<script setup lang="ts">
/**
 * Barras empilhadas por semana (JBK-136): ocupado (primário) + livre (cinza), sobre 100% da
 * capacidade (horário de funcionamento × salas). Segmentos separados por 2px de respiro, sem borda.
 */
import { formatMinutes, formatPct, occupancyPct } from '~/utils/charts'
import type { ChartWeek } from '~/utils/charts'

interface Props {
  weeks: ChartWeek[]
}

const props = defineProps<Props>()

const active = ref(0)
watch(() => props.weeks, (list) => {
  active.value = list.length - 1
}, { immediate: true })

const current = computed(() => props.weeks[active.value]!)
const currentPct = computed(() => occupancyPct(current.value.bookedMinutes, current.value.capacityMinutes))

function pct(w: ChartWeek): number {
  return occupancyPct(w.bookedMinutes, w.capacityMinutes)
}

// No celular, uma semana sim, outra não, para os rótulos não se sobreporem.
function showShort(i: number): boolean {
  return (props.weeks.length - 1 - i) % 2 === 0
}
</script>

<template>
  <div data-testid="occupancy-bars">
    <ul
      class="flex flex-wrap items-center gap-x-4 gap-y-1 mb-4 text-caption text-muted"
      aria-label="Legenda"
    >
      <li class="flex items-center gap-1.5">
        <span class="w-2.5 h-2.5 rounded-token-xs bg-[var(--color-primary-hover)]" /> Ocupado (consultas não canceladas)
      </li>
      <li class="flex items-center gap-1.5">
        <span class="w-2.5 h-2.5 rounded-token-xs bg-[color-mix(in_srgb,var(--color-text-subtle)_28%,var(--color-surface))]" /> Livre
      </li>
    </ul>

    <div class="flex gap-3">
      <div
        class="relative w-9 shrink-0 h-[160px] text-caption text-muted tnum"
        aria-hidden="true"
      >
        <span
          v-for="t in [0, 50, 100]"
          :key="t"
          class="absolute right-0 translate-y-1/2"
          :style="{ bottom: `${t}%` }"
        >{{ t }}%</span>
      </div>
      <div class="flex-1 min-w-0">
        <div class="relative h-[160px]">
          <div
            v-for="t in [0, 50, 100]"
            :key="t"
            class="absolute inset-x-0 border-t border-subtle"
            :style="{ bottom: `${t}%` }"
            aria-hidden="true"
          />
          <div
            class="absolute inset-0 grid"
            :style="{ gridTemplateColumns: `repeat(${weeks.length}, minmax(0, 1fr))` }"
            role="group"
            aria-label="Ocupação por semana. Use Tab para ver cada semana."
          >
            <button
              v-for="(w, i) in weeks"
              :key="w.key"
              type="button"
              class="relative flex flex-col justify-end items-center gap-0.5 rounded-token-xs focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-[var(--color-primary)]"
              :aria-pressed="i === active"
              :aria-label="`${w.label}: ${formatPct(pct(w))} ocupado, ${formatMinutes(w.bookedMinutes)} de ${formatMinutes(w.capacityMinutes)}`"
              data-testid="occupancy-week"
              @click="active = i"
              @focus="active = i"
              @mouseenter="active = i"
            >
              <span
                v-if="i === active"
                class="absolute text-caption font-semibold text-default tnum"
                style="bottom: calc(100% + 4px)"
              >{{ formatPct(pct(w)) }}</span>
              <span
                class="block w-[70%] max-w-6 rounded-t-[var(--radius-xs)] bg-[color-mix(in_srgb,var(--color-text-subtle)_28%,var(--color-surface))]"
                :style="{ height: `${100 - Math.min(pct(w), 100)}%` }"
              />
              <span
                class="block w-[70%] max-w-6"
                :style="{
                  height: `${Math.min(pct(w), 100)}%`,
                  background: i === active ? 'var(--color-primary-hover)' : 'var(--color-text-subtle)'
                }"
              />
            </button>
          </div>
        </div>
        <div
          class="grid mt-2 text-caption text-muted"
          :style="{ gridTemplateColumns: `repeat(${weeks.length}, minmax(0, 1fr))` }"
          aria-hidden="true"
        >
          <span
            v-for="(w, i) in weeks"
            :key="w.key"
            class="text-center tnum"
            :class="[showShort(i) ? '' : 'max-md:invisible', i === active ? 'text-default font-semibold' : '']"
          >{{ w.short }}{{ w.partial ? '*' : '' }}</span>
        </div>
      </div>
    </div>

    <p
      class="mt-4 pt-4 border-t border-subtle text-body text-default"
      aria-live="polite"
      data-testid="occupancy-detail"
    >
      <span class="inline-block font-semibold first-letter:uppercase">{{ current.label }}</span>:
      <span class="tnum">{{ formatMinutes(current.bookedMinutes) }} de {{ formatMinutes(current.capacityMinutes) }}</span> ocupadas
      (<span class="tnum font-semibold">{{ formatPct(currentPct) }}</span>),
      <span class="tnum">{{ formatMinutes(current.capacityMinutes - current.bookedMinutes) }}</span> livres.
    </p>
    <p
      v-if="weeks.some(w => w.partial)"
      class="mt-2 text-caption text-subtle"
    >
      * Semana em andamento: conta só os dias até hoje.
    </p>
  </div>
</template>
