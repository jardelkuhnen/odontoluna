<script setup lang="ts">
// PROTÓTIPO JBK-136. Heatmap dia da semana × hora (média das últimas 4 semanas): uma matiz
// (primário) em 5 faixas, número em cada célula e legenda. Fechado (almoço, tarde de sábado) é
// "—" em cinza, diferente de "0% ocupado".
import { HEATMAP_DAYS, HEATMAP_DAYS_LONG, HEATMAP_HOURS, HEAT_BIN_LABELS, heatBin } from '~/utils/prototypes/jbk136'

const MIX = [8, 24, 44, 68, 100]

const active = ref<{ r: number, c: number }>({ r: 2, c: 1 })

function cellStyle(pct: number | null) {
  if (pct == null) return {}
  const bin = heatBin(pct)
  return {
    background: `color-mix(in srgb, var(--color-primary) ${MIX[bin]}%, var(--color-surface))`,
    // Faixas altas ficam claras nos dois temas: tinta escura fixa mantém contraste AA.
    color: bin >= 3 ? '#0F1116' : 'var(--color-text)'
  }
}

const detail = computed(() => {
  const { r, c } = active.value
  const row = HEATMAP_HOURS[r]!
  const value = row.values[c]
  return { day: HEATMAP_DAYS_LONG[c]!, hour: row.hour, value }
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
      <span
        v-for="d in HEATMAP_DAYS"
        :key="d"
        class="text-caption text-muted text-center pb-1"
        aria-hidden="true"
      >{{ d }}</span>

      <template
        v-for="(row, r) in HEATMAP_HOURS"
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
            v == null ? 'bg-surface-muted text-subtle' : '',
            active.r === r && active.c === c ? 'outline-2 outline-offset-1 outline-[var(--color-text)]' : ''
          ]"
          :style="cellStyle(v)"
          :aria-label="v == null
            ? `${HEATMAP_DAYS_LONG[c]} ${row.hour}: fechado`
            : `${HEATMAP_DAYS_LONG[c]} ${row.hour}: ${v}% ocupado`"
          @click="active = { r, c }"
          @focus="active = { r, c }"
          @mouseenter="active = { r, c }"
        >
          {{ v == null ? '—' : v }}
        </button>
      </template>
    </div>

    <div class="mt-4 flex flex-wrap items-center gap-x-4 gap-y-2 text-caption text-muted">
      <span>% ocupado:</span>
      <span
        v-for="(label, i) in HEAT_BIN_LABELS"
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
      <template v-if="detail.value == null">
        fora do horário de funcionamento (não entra na conta).
      </template>
      <template v-else>
        <span class="tnum font-semibold">{{ detail.value }}%</span> ocupado, média das últimas 4 semanas.
      </template>
    </p>
  </div>
</template>
