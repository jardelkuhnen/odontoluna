<script setup lang="ts">
/**
 * Colunas de receita líquida por mês, em HTML/CSS (sem biblioteca; JBK-136).
 * Coluna <= 24px, topo arredondado, base reta; a selecionada em primário e as
 * demais em cinza recessivo (>= 3:1 contra a superfície, WCAG 1.4.11). O valor
 * aparece na coluna selecionada; o resto, na faixa de detalhe (toque e
 * teclado) e na tabela alternativa.
 */
import type { RevenueByMonth } from '~/types/api'
import { axisScale, compactMoney, monthDelta, refundCents, toChartMonths } from '~/utils/charts'

interface Props {
  revenue: RevenueByMonth
  /** Quantos meses mostrar (os últimos). */
  count: number
}

const props = defineProps<Props>()

const all = computed(() => toChartMonths(props.revenue))
const months = computed(() => all.value.slice(-props.count))

const active = ref(0)
watch(months, (list) => {
  active.value = list.length - 1
}, { immediate: true })

const scale = computed(() => axisScale(Math.max(...months.value.map(m => m.netCents))))
const ticks = computed(() => scale.value.ticks)

/** Altura em % do eixo; estorno maior que o recebido (líquido negativo) fica em 0. */
function height(cents: number): number {
  return (Math.max(cents, 0) / scale.value.max) * 100
}

const current = computed(() => months.value[active.value]!)
const delta = computed(() => monthDelta(all.value, all.value.length - months.value.length + active.value, props.revenue))

// No celular, um rótulo de mês sim, outro não, para não se sobreporem.
function showShort(i: number): boolean {
  return (months.value.length - 1 - i) % 2 === 0
}
</script>

<template>
  <div data-testid="revenue-columns">
    <div class="flex gap-3">
      <div
        class="relative w-14 shrink-0 h-[180px] text-caption text-muted tnum"
        aria-hidden="true"
      >
        <span
          v-for="t in ticks"
          :key="t"
          class="absolute right-0 translate-y-1/2 whitespace-nowrap"
          :style="{ bottom: `${height(t)}%` }"
        >{{ compactMoney(t) }}</span>
      </div>

      <div class="flex-1 min-w-0">
        <div class="relative h-[180px]">
          <div
            v-for="t in ticks"
            :key="t"
            class="absolute inset-x-0 border-t border-subtle"
            :style="{ bottom: `${height(t)}%` }"
            aria-hidden="true"
          />
          <div
            class="absolute inset-0 grid"
            :style="{ gridTemplateColumns: `repeat(${months.length}, minmax(0, 1fr))` }"
            role="group"
            aria-label="Receita líquida por mês. Use Tab para ver cada mês."
          >
            <button
              v-for="(m, i) in months"
              :key="m.key"
              type="button"
              class="relative flex items-end justify-center rounded-token-xs focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-[var(--color-primary)]"
              :aria-pressed="i === active"
              :aria-label="`${m.label}: receita líquida ${formatMoney(m.netCents)}`"
              data-testid="revenue-column"
              @click="active = i"
              @focus="active = i"
              @mouseenter="active = i"
            >
              <span
                v-if="i === active"
                class="absolute max-md:hidden text-caption font-semibold text-default tnum whitespace-nowrap"
                :class="i >= months.length - 2 ? 'right-0' : ''"
                :style="{ bottom: `calc(${height(m.netCents)}% + 6px)` }"
              >{{ compactMoney(m.netCents) }}</span>
              <span
                class="block w-[70%] max-w-6 rounded-t-[var(--radius-xs)] transition-colors"
                :style="{
                  height: `${height(m.netCents)}%`,
                  // Marca >= 3:1 contra a superfície (WCAG 1.4.11): o atual em primary-hover, os demais em cinza.
                  background: i === active ? 'var(--color-primary-hover)' : 'var(--color-text-subtle)'
                }"
              />
            </button>
          </div>
        </div>
        <div
          class="grid mt-2 text-caption text-muted"
          :style="{ gridTemplateColumns: `repeat(${months.length}, minmax(0, 1fr))` }"
          aria-hidden="true"
        >
          <span
            v-for="(m, i) in months"
            :key="m.key"
            class="text-center"
            :class="[showShort(i) ? '' : 'max-md:invisible', i === active ? 'text-default font-semibold' : '']"
          >{{ m.short }}{{ m.partial ? '*' : '' }}</span>
        </div>
      </div>
    </div>

    <dl
      class="mt-4 pt-4 border-t border-subtle grid grid-cols-2 sm:grid-cols-4 gap-x-6 gap-y-3"
      aria-live="polite"
      data-testid="revenue-detail"
    >
      <div class="col-span-2 sm:col-span-4 text-ui text-default first-letter:uppercase">
        {{ current.label }}
      </div>
      <div>
        <dt class="text-caption text-muted">
          Receita líquida
        </dt>
        <dd class="text-h3 text-default">
          <Money :cents="current.netCents" />
        </dd>
      </div>
      <div>
        <dt class="text-caption text-muted">
          Recebido
        </dt>
        <dd class="text-body">
          <Money :cents="current.receivedCents" />
        </dd>
      </div>
      <div>
        <dt class="text-caption text-muted">
          Estornos
        </dt>
        <dd class="text-body">
          <Money
            :cents="refundCents(current.refundedCents)"
            signed
          />
        </dd>
      </div>
      <div>
        <dt class="text-caption text-muted">
          vs. {{ delta.base || 'mês anterior' }}
        </dt>
        <dd class="mt-0.5">
          <ChartDelta :value="delta.value" />
        </dd>
      </div>
    </dl>
    <p
      v-if="months.some(m => m.partial)"
      class="mt-3 text-caption text-subtle"
    >
      * Mês em andamento: comparado com o mesmo período do mês anterior, não com o mês inteiro.
    </p>
  </div>
</template>
