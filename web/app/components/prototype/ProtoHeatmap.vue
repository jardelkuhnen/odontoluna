<script setup lang="ts">
// PROTÓTIPO JBK-136. Heatmap dia × hora: uma matiz (primário) em 5 faixas, o número em cada
// célula (cor nunca é o único sinal), média do dia sob o nome do dia e legenda. "—" cinza é
// horário fechado, diferente de "0% ocupado".
import { BIN_LABELS, DAYS, DAYS_LONG, ROWS, dayAverages, heatBin } from '~/utils/prototypes/jbk136Heatmap'

const MIX = [8, 24, 44, 68, 100]
const averages = dayAverages()

const active = ref({ r: 2, c: 1 })

function cellStyle(pct: number | null) {
  if (pct === null) return {}
  const bin = heatBin(pct)
  return {
    background: `color-mix(in srgb, var(--color-primary) ${MIX[bin]}%, var(--color-surface))`,
    // Faixas altas ficam claras nos dois temas: tinta escura fixa mantém contraste AA.
    color: bin >= 3 ? '#0F1116' : 'var(--color-text)'
  }
}

const detail = computed(() => {
  const { r, c } = active.value
  const row = ROWS[r]!
  return { day: DAYS_LONG[c]!, hour: row.hour, value: row.values[c] ?? null }
})
</script>

<template>
  <div>
    <div
      class="grid gap-0.5"
      style="grid-template-columns: 2.5rem repeat(6, minmax(0, 1fr))"
      role="group"
      aria-label="Ocupação por dia da semana e hora. Use Tab para percorrer as células."
    >
      <span aria-hidden="true" />
      <div
        v-for="(d, i) in DAYS"
        :key="d"
        class="text-center pb-1.5"
        aria-hidden="true"
      >
        <div class="text-caption text-default font-medium">
          {{ d }}
        </div>
        <div class="text-micro text-muted tnum">
          {{ averages[i] }}%
        </div>
      </div>

      <template
        v-for="(row, r) in ROWS"
        :key="row.hour"
      >
        <span
          class="text-caption text-muted tnum flex items-center"
          aria-hidden="true"
        >{{ row.hour }}</span>
        <button
          v-for="(v, c) in row.values"
          :key="c"
          type="button"
          class="h-7 rounded-token-xs text-micro tnum flex items-center justify-center focus-visible:outline-2 focus-visible:outline-offset-1 focus-visible:outline-[var(--color-primary)]"
          :class="[
            v === null ? 'bg-surface-muted text-subtle' : '',
            active.r === r && active.c === c ? 'outline-2 outline-offset-1 outline-[var(--color-text)]' : ''
          ]"
          :style="cellStyle(v)"
          :aria-label="v === null ? `${DAYS_LONG[c]} ${row.hour}: fechado` : `${DAYS_LONG[c]} ${row.hour}: ${v}% ocupado`"
          @click="active = { r, c }"
          @focus="active = { r, c }"
          @mouseenter="active = { r, c }"
        >
          {{ v === null ? '—' : v }}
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
    >
      <span class="inline-block font-semibold first-letter:uppercase">{{ detail.day }}, {{ detail.hour }}</span>:
      <template v-if="detail.value === null">
        fora do horário de funcionamento (não entra na conta).
      </template>
      <template v-else>
        <span class="tnum font-semibold">{{ detail.value }}%</span> ocupado, em média nas últimas 4 semanas.
      </template>
    </p>
  </div>
</template>
