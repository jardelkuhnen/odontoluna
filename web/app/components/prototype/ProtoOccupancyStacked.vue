<script setup lang="ts">
// PROTÓTIPO JBK-136. Barras empilhadas por semana: ocupado (primário) + livre (cinza), 100% da
// capacidade (horário de funcionamento × salas). Gap de 2px entre segmentos, sem borda.
import type { OccupancyWeek } from '~/utils/prototypes/jbk136'
import { occupancyPct, formatPct } from '~/utils/prototypes/jbk136'

interface Props {
  weeks: OccupancyWeek[]
}

const props = defineProps<Props>()

const active = ref(props.weeks.length - 1)
const current = computed(() => props.weeks[active.value]!)
const currentPct = computed(() => occupancyPct(current.value.bookedHours, current.value.capacityHours))
</script>

<template>
  <div>
    <ul
      class="flex items-center gap-4 mb-4 text-caption text-muted"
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
              :key="w.short"
              type="button"
              class="relative flex flex-col justify-end items-center gap-0.5 rounded-token-xs focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-[var(--color-primary)]"
              :aria-pressed="i === active"
              :aria-label="`${w.label}: ${formatPct(occupancyPct(w.bookedHours, w.capacityHours))} ocupado, ${w.bookedHours} de ${w.capacityHours} horas`"
              @click="active = i"
              @focus="active = i"
              @mouseenter="active = i"
            >
              <span
                v-if="i === active"
                class="absolute text-caption font-semibold text-default tnum"
                :style="{ bottom: `calc(100% + 4px)` }"
              >{{ formatPct(occupancyPct(w.bookedHours, w.capacityHours)) }}</span>
              <span
                class="block w-[70%] max-w-6 rounded-t-[var(--radius-xs)] bg-[color-mix(in_srgb,var(--color-text-subtle)_28%,var(--color-surface))]"
                :style="{ height: `${100 - occupancyPct(w.bookedHours, w.capacityHours)}%` }"
              />
              <span
                class="block w-[70%] max-w-6"
                :style="{
                  height: `${occupancyPct(w.bookedHours, w.capacityHours)}%`,
                  // Mark >= 3:1 contra a superfície (WCAG 1.4.11): primary-hover no atual, cinza nos demais.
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
            :key="w.short"
            class="text-center tnum"
            :class="[(weeks.length - 1 - i) % 2 === 0 ? '' : 'max-md:invisible', i === active ? 'text-default font-semibold' : '']"
          >{{ w.short }}{{ w.partial ? '*' : '' }}</span>
        </div>
      </div>
    </div>

    <p
      class="mt-4 pt-4 border-t border-subtle text-body text-default"
      aria-live="polite"
    >
      <span class="inline-block font-semibold first-letter:uppercase">{{ current.label }}</span>:
      <span class="tnum">{{ current.bookedHours }} de {{ current.capacityHours }} h</span> ocupadas
      (<span class="tnum font-semibold">{{ formatPct(currentPct) }}</span>),
      <span class="tnum">{{ current.capacityHours - current.bookedHours }} h</span> livres.
    </p>
    <p
      v-if="weeks.some(w => w.partial)"
      class="mt-2 text-caption text-subtle"
    >
      * Semana em andamento: capacidade contada só até quinta (seg a qui).
    </p>
  </div>
</template>
