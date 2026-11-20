<script setup lang="ts">
/**
 * Sparkline em SVG próprio (JBK-136): linha de 2px, ponto final com anel de 2px na cor da
 * superfície, o período atual em primário e o histórico em cinza recessivo. Decorativa para o
 * leitor de tela: o `label` resume a série e a tabela alternativa traz os números.
 */
interface Props {
  values: number[]
  /** Resumo da série para leitor de tela. */
  label: string
}

const props = defineProps<Props>()

const W = 120
const H = 40
const PAD = 4

const points = computed(() => {
  const min = Math.min(...props.values)
  const span = Math.max(...props.values) - min || 1
  const step = (W - PAD * 2) / Math.max(props.values.length - 1, 1)
  return props.values.map((v, i) => ({
    x: PAD + i * step,
    y: H - PAD - ((v - min) / span) * (H - PAD * 2)
  }))
})

const history = computed(() => points.value.slice(0, -1).map(p => `${p.x},${p.y}`).join(' '))
const lastSegment = computed(() => points.value.slice(-2).map(p => `${p.x},${p.y}`).join(' '))
const area = computed(() => {
  const pts = points.value
  if (!pts.length) return ''
  return `M${pts[0]!.x},${H} ` + pts.map(p => `L${p.x},${p.y}`).join(' ') + ` L${pts.at(-1)!.x},${H} Z`
})
const last = computed(() => points.value.at(-1)!)
</script>

<template>
  <div
    class="relative h-10 w-full"
    role="img"
    :aria-label="label"
    data-testid="sparkline"
  >
    <svg
      :viewBox="`0 0 ${W} ${H}`"
      preserveAspectRatio="none"
      class="absolute inset-0 w-full h-full overflow-visible"
      aria-hidden="true"
    >
      <path
        :d="area"
        fill="var(--color-primary)"
        fill-opacity="0.10"
      />
      <polyline
        :points="history"
        fill="none"
        stroke="var(--color-text-subtle)"
        stroke-width="2"
        stroke-linecap="round"
        stroke-linejoin="round"
        vector-effect="non-scaling-stroke"
      />
      <polyline
        :points="lastSegment"
        fill="none"
        stroke="var(--color-primary-hover)"
        stroke-width="2"
        stroke-linecap="round"
        stroke-linejoin="round"
        vector-effect="non-scaling-stroke"
      />
    </svg>
    <span
      class="absolute block w-2.5 h-2.5 -translate-x-1/2 -translate-y-1/2 rounded-full bg-[var(--color-primary-hover)] ring-2 ring-[var(--color-surface)]"
      :style="{ left: `${(last.x / W) * 100}%`, top: `${(last.y / H) * 100}%` }"
    />
  </div>
</template>
