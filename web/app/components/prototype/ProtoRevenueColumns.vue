<script setup lang="ts">
// PROTÓTIPO JBK-136. Colunas de receita líquida por mês, em HTML/CSS (sem biblioteca).
// Coluna <= 24px, topo arredondado 4px, base reta; a coluna selecionada usa o primário e as
// demais um tom suave dele. Valor só na coluna selecionada; o resto vai na faixa de detalhe
// (funciona no toque e no teclado) e na tabela alternativa.
import type { RevenueMonth } from '~/utils/prototypes/jbk136'
import { REVENUE_PREVIOUS_SAME_PERIOD_CENTS, deltaPercent } from '~/utils/prototypes/jbk136'

interface Props {
  months: RevenueMonth[]
}

const props = defineProps<Props>()

const active = ref(props.months.length - 1)
watch(() => props.months.length, (n) => {
  active.value = n - 1
})

const STEP = 2_000_000 // R$ 20 mil entre linhas de grade
const axisMax = computed(() => Math.ceil(Math.max(...props.months.map(m => m.netCents)) / 1_000_000) * 1_000_000)
const ticks = computed(() => {
  const list: number[] = []
  for (let v = 0; v <= axisMax.value; v += STEP) list.push(v)
  return list
})

function pct(cents: number): number {
  return (cents / axisMax.value) * 100
}

function compactMoney(cents: number): string {
  if (cents === 0) return 'R$ 0'
  const thousands = cents / 100 / 1000
  return `R$ ${new Intl.NumberFormat('pt-BR', { maximumFractionDigits: 1 }).format(thousands)} mil`
}

const current = computed(() => props.months[active.value]!)

const delta = computed(() => {
  const i = active.value
  const m = props.months[i]!
  if (m.partial) return { value: deltaPercent(m.netCents, REVENUE_PREVIOUS_SAME_PERIOD_CENTS), base: 'o mesmo período de outubro' }
  const prev = props.months[i - 1]
  return prev ? { value: deltaPercent(m.netCents, prev.netCents), base: prev.label } : { value: null, base: '' }
})

// A cada 2 meses no celular, para os rótulos não se sobreporem.
function showShort(i: number): boolean {
  return (props.months.length - 1 - i) % 2 === 0
}
</script>

<template>
  <div>
    <div class="flex gap-3">
      <div
        class="relative w-14 shrink-0 h-[180px] text-caption text-muted tnum"
        aria-hidden="true"
      >
        <span
          v-for="t in ticks"
          :key="t"
          class="absolute right-0 translate-y-1/2 whitespace-nowrap"
          :style="{ bottom: `${pct(t)}%` }"
        >{{ compactMoney(t) }}</span>
      </div>

      <div class="flex-1 min-w-0">
        <div class="relative h-[180px]">
          <div
            v-for="t in ticks"
            :key="t"
            class="absolute inset-x-0 border-t border-subtle"
            :style="{ bottom: `${pct(t)}%` }"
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
              :key="m.label"
              type="button"
              class="relative flex items-end justify-center rounded-token-xs focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-[var(--color-primary)]"
              :aria-pressed="i === active"
              :aria-label="`${m.label}: receita líquida ${formatMoney(m.netCents)}`"
              @click="active = i"
              @focus="active = i"
              @mouseenter="active = i"
            >
              <span
                v-if="i === active"
                class="absolute max-md:hidden text-caption font-semibold text-default tnum whitespace-nowrap"
                :class="i >= months.length - 2 ? 'right-0' : ''"
                :style="{ bottom: `calc(${pct(m.netCents)}% + 6px)` }"
              >{{ compactMoney(m.netCents) }}</span>
              <span
                class="block w-[70%] max-w-6 rounded-t-[var(--radius-xs)] transition-colors"
                :style="{
                  height: `${pct(m.netCents)}%`,
                  // Mark >= 3:1 contra a superfície (WCAG 1.4.11): primary-hover no atual, cinza nos demais.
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
            :key="m.label"
            class="text-center"
            :class="[showShort(i) ? '' : 'max-md:invisible', i === active ? 'text-default font-semibold' : '']"
          >{{ m.short }}{{ m.partial ? '*' : '' }}</span>
        </div>
      </div>
    </div>

    <dl
      class="mt-4 pt-4 border-t border-subtle grid grid-cols-2 sm:grid-cols-4 gap-x-6 gap-y-3"
      aria-live="polite"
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
          <Money :cents="current.grossCents" />
        </dd>
      </div>
      <div>
        <dt class="text-caption text-muted">
          Estornos
        </dt>
        <dd class="text-body">
          <Money
            :cents="-current.refundCents"
            signed
          />
        </dd>
      </div>
      <div>
        <dt class="text-caption text-muted">
          vs. {{ delta.base || 'mês anterior' }}
        </dt>
        <dd class="mt-0.5">
          <ProtoDelta :value="delta.value" />
        </dd>
      </div>
    </dl>
    <p
      v-if="months.some(m => m.partial)"
      class="mt-3 text-caption text-subtle"
    >
      * Mês em andamento (até 20/11): comparado com o mesmo período de outubro, não com o mês inteiro.
    </p>
  </div>
</template>
