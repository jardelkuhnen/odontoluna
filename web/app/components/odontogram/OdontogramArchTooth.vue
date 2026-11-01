<script setup lang="ts">
/**
 * Um dente da arcada, desenhado em SVG pelo tipo (incisivo, canino,
 * pré-molar, molar) com as cinco faces clicáveis. A vestibular fica para fora
 * da curva; o símbolo do estado e o aparelho giram de volta para ficarem de
 * pé. Em `readonly` (apresentação) nada é clicável.
 */
import type { OdontogramMark, OdontogramSurface } from '~/types/api'

const props = defineProps<{
  placement: ArchSlot
  marks: OdontogramMark[]
  selected: boolean
  selectedSurface: OdontogramSurface | null
  readonly?: boolean
}>()

const emit = defineEmits<{ select: [tooth: number, surface: OdontogramSurface] }>()

const shape = computed(() => TOOTH_SHAPES[props.placement.type])
const tooth = computed(() => props.placement.tooth)

const faces = computed(() => SURFACES.map((surface) => {
  const top = surfaceMarks(props.marks, tooth.value, surface)[0]
  return {
    surface,
    points: facePolygon(archFacePosition(tooth.value, surface), shape.value.w, shape.value.h),
    fill: top ? faceFill(top.kind, top.status) : 'var(--color-odo-tooth)',
    label: `Dente ${tooth.value}, ${surfaceLabel(tooth.value, surface)}: ${surfaceSummary(props.marks, tooth.value, surface)}`
  }
}))

const state = computed(() => toothState(props.marks, tooth.value))
const ortho = computed(() => toothOrtho(props.marks, tooth.value))
const summary = computed(() => toothSummary(props.marks, tooth.value))

const transform = computed(() => {
  const { x, y, rotation, scale } = props.placement
  return `translate(${x} ${y}) rotate(${rotation}) scale(${scale}) translate(${-shape.value.w / 2} ${-shape.value.h / 2})`
})
/** Gira de volta ao centro do dente, para o símbolo ficar de pé. */
const upright = computed(() => `translate(${shape.value.w / 2} ${shape.value.h / 2}) rotate(${-props.placement.rotation})`)
const glyphSize = computed(() => Math.min(shape.value.w, shape.value.h) * 0.95)
</script>

<template>
  <g
    :transform="transform"
    role="group"
    :aria-label="summary"
    :data-testid="`tooth-${tooth}`"
    :data-state="state?.kind ?? 'present'"
    :class="selected ? 'odo-selected' : ''"
  >
    <g :opacity="state?.kind === 'absent' ? 0.45 : 1">
      <g :clip-path="`url(#odo-clip-${placement.type})`">
        <polygon
          v-for="f in faces"
          :key="f.surface"
          :points="f.points"
          :fill="f.fill"
          stroke="var(--color-odo-outline)"
          stroke-width="0.8"
          stroke-opacity="0.7"
          :class="readonly ? '' : 'odo-face'"
          :role="readonly ? undefined : 'button'"
          :tabindex="readonly ? undefined : (f.surface === 'occlusal' ? 0 : -1)"
          :aria-label="readonly ? undefined : f.label"
          :aria-pressed="readonly ? undefined : selected && selectedSurface === f.surface"
          :data-face="f.surface"
          :data-testid="`face-${tooth}-${f.surface}`"
          @click="!readonly && emit('select', tooth, f.surface)"
          @keydown.enter.prevent="!readonly && emit('select', tooth, f.surface)"
          @keydown.space.prevent="!readonly && emit('select', tooth, f.surface)"
        />
      </g>
      <polygon
        v-if="selected && selectedSurface"
        :points="faces.find(f => f.surface === selectedSurface)!.points"
        fill="none"
        stroke="var(--color-odo-gold)"
        stroke-width="2"
        stroke-linejoin="round"
        pointer-events="none"
        :clip-path="`url(#odo-clip-${placement.type})`"
      />
      <path
        :d="shape.outline"
        fill="none"
        :stroke="selected ? 'var(--color-odo-gold)' : 'var(--color-odo-outline)'"
        :stroke-width="selected ? 2.4 : 1.4"
        stroke-linejoin="round"
        pointer-events="none"
      />
    </g>
    <g
      :transform="upright"
      pointer-events="none"
    >
      <OdontogramGlyph
        v-if="state"
        :kind="state.kind"
        :status="state.status"
        :x="-glyphSize / 2"
        :y="-glyphSize / 2"
        :width="glyphSize"
        :height="glyphSize"
      />
    </g>
    <g
      v-if="ortho"
      :transform="`translate(${shape.w / 2} ${shape.h * 0.15}) rotate(${-placement.rotation})`"
      pointer-events="none"
      :data-testid="`tooth-${tooth}-ortho`"
    >
      <OdontogramGlyph
        :kind="ortho.kind"
        :status="ortho.status"
        x="-7"
        y="-7"
        width="14"
        height="14"
      />
    </g>
  </g>
</template>

<style scoped>
.odo-face {
  cursor: pointer;
  transition: opacity var(--motion-fast) var(--motion-ease);
}
.odo-face:hover {
  opacity: 0.8;
}
.odo-face:focus {
  outline: none;
}
.odo-face:focus-visible {
  stroke: var(--color-odo-gold);
  stroke-width: 2;
}
.odo-selected {
  filter: drop-shadow(0 0 4px var(--color-odo-gold-glow));
}
@media (prefers-reduced-motion: reduce) {
  .odo-face {
    transition: none;
  }
}
</style>
