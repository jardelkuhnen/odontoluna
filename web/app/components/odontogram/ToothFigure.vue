<script setup lang="ts">
/**
 * Um dente do mapa: botão com as cinco faces desenhadas (oclusal no centro,
 * as quatro bordas pela posição da face), o símbolo do estado por cima e o
 * aparelho (bráquete ou banda) do lado de fora da arcada. Clicar ou tocar
 * seleciona o dente.
 */
import type { OdontogramMark } from '~/types/api'

const props = defineProps<{
  tooth: number
  upper: boolean
  /** Todas as marcações do paciente; o dente filtra as suas. */
  marks: OdontogramMark[]
  selected: boolean
}>()

const POLYGONS: Record<'top' | 'bottom' | 'left' | 'right', string> = {
  top: '0,0 40,0 28,12 12,12',
  bottom: '12,28 28,28 40,40 0,40',
  left: '0,0 12,12 12,28 0,40',
  right: '40,0 40,40 28,28 28,12'
}

const faces = computed(() => SURFACES.map((surface) => {
  const top = surfaceMarks(props.marks, props.tooth, surface)[0]
  return {
    surface,
    position: facePosition(props.tooth, surface),
    fill: top ? faceFill(top.kind, top.status) : 'var(--color-surface)'
  }
}))

const state = computed(() => toothState(props.marks, props.tooth))
const ortho = computed(() => toothOrtho(props.marks, props.tooth))
const summary = computed(() => toothSummary(props.marks, props.tooth))
</script>

<template>
  <button
    type="button"
    class="odo-tooth flex w-11 shrink-0 flex-col items-center gap-0.5 rounded-token-md p-0.5 focus-visible:outline-2 focus-visible:outline-[var(--color-primary)]"
    :class="[upper ? '' : 'flex-col-reverse', selected ? 'bg-[var(--color-primary-soft)]' : 'hover:bg-[var(--color-surface-muted)]']"
    :aria-label="summary"
    :aria-pressed="selected"
    :title="summary"
    :data-testid="`tooth-${tooth}`"
    :data-state="state?.kind ?? 'present'"
  >
    <span class="flex h-4 items-center justify-center">
      <OdontogramGlyph
        v-if="ortho"
        :kind="ortho.kind"
        :status="ortho.status"
        class="size-4"
        :data-testid="`tooth-${tooth}-ortho`"
      />
    </span>
    <svg
      viewBox="-3 -3 46 46"
      class="size-10"
      :class="state?.kind === 'absent' ? 'opacity-60' : ''"
      aria-hidden="true"
      focusable="false"
    >
      <rect
        v-for="f in faces.filter(f => f.position === 'center')"
        :key="f.surface"
        x="12"
        y="12"
        width="16"
        height="16"
        :fill="f.fill"
        stroke="var(--color-border-strong)"
        stroke-width="1"
        :data-face="f.surface"
      />
      <polygon
        v-for="f in faces.filter(f => f.position !== 'center')"
        :key="f.surface"
        :points="POLYGONS[f.position as 'top' | 'bottom' | 'left' | 'right']"
        :fill="f.fill"
        stroke="var(--color-border-strong)"
        stroke-width="1"
        :data-face="f.surface"
      />
      <OdontogramGlyph
        v-if="state"
        :kind="state.kind"
        :status="state.status"
        x="-3"
        y="-3"
        width="46"
        height="46"
      />
    </svg>
    <span class="text-caption tabular-nums text-muted">{{ tooth }}</span>
  </button>
</template>
