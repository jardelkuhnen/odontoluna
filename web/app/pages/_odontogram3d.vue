<script setup lang="ts">
import type { OdontogramKind, OdontogramMark, OdontogramStatus, OdontogramSurface } from '~/types/api'

// Bancada da vista 3D do odontograma: só existe em desenvolvimento.
if (!import.meta.dev) {
  throw createError({ statusCode: 404, statusMessage: 'Página não encontrada', fatal: true })
}

definePageMeta({ public: true })
useSeoMeta({ title: 'Odontograma 3D · OdontoLuna' })

function mark(tooth: number, kind: OdontogramKind, status: OdontogramStatus, surface: OdontogramSurface | null = null): OdontogramMark {
  return { id: `${tooth}-${kind}-${surface}`, tooth, kind, status, surface, created_at: '', updated_at: '' }
}

// Um de cada tipo de marcação, para conferir o desenho e o glifo.
const marks: OdontogramMark[] = [
  mark(16, 'cavity', 'planned', 'occlusal'),
  mark(26, 'restoration', 'existing', 'mesial'),
  mark(11, 'sealant', 'existing', 'buccal'),
  mark(36, 'implant', 'planned'),
  mark(46, 'implant', 'existing'),
  mark(24, 'absent', 'existing'),
  mark(27, 'crown', 'existing'),
  mark(38, 'extraction_indicated', 'planned'),
  mark(13, 'bracket', 'existing'),
  mark(33, 'band', 'planned')
]

// Ponte para o E2E: onde o dente está na tela (pixels do palco).
const view = ref<{ screenOf: (tooth: number) => { x: number, y: number } | null } | null>(null)
onMounted(() => {
  (window as unknown as { __odontogram3d: unknown }).__odontogram3d = { screenOf: (t: number) => view.value?.screenOf(t) ?? null }
})

const tooth = ref<number | null>(null)
const surface = ref<OdontogramSurface | null>(null)
const readonly = ref(false)

function onSelect(t: number, s: OdontogramSurface | null) {
  tooth.value = t
  surface.value = s
}

function onClear() {
  tooth.value = null
  surface.value = null
}
</script>

<template>
  <div class="space-y-4 max-w-5xl">
    <PageHeader
      title="Odontograma 3D"
      subtitle="Bancada da vista 3D: marcações de exemplo, seleção e apresentação."
    />
    <SectionCard>
      <Odontogram3D
        ref="view"
        :marks="marks"
        :selected-tooth="tooth"
        :selected-surface="surface"
        :readonly="readonly"
        @select="onSelect"
        @clear="onClear"
      />
    </SectionCard>
    <div class="flex items-center gap-4">
      <USwitch
        v-model="readonly"
        label="Somente leitura"
      />
      <p
        class="text-body text-muted"
        data-testid="last-select"
      >
        {{ tooth ? `Dente ${tooth}${surface ? `, face ${surface}` : ''}` : 'Nenhum dente selecionado' }}
      </p>
    </div>
  </div>
</template>
