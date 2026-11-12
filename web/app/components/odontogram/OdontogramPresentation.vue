<script setup lang="ts">
/**
 * Apresentação ao paciente: arcada em tela cheia, só leitura, com a legenda
 * grande. Usa a tela cheia do navegador quando existe (monitor, tablet) e
 * cai para uma camada sobre a página. Esc ou o botão fecham.
 */
import type { OdontogramMark } from '~/types/api'

const props = withDefaults(defineProps<{
  dentition: Dentition
  marks: OdontogramMark[]
  /** Vista que estava ativa na ficha; a 3D só vale para dentição permanente. */
  view?: OdontogramView
}>(), { view: 'arch' })

const show3d = computed(() => props.view === '3d' && viewSupportsDentition(props.view, props.dentition))

const emit = defineEmits<{ close: [] }>()

const root = ref<HTMLElement | null>(null)

function onFullscreenChange() {
  if (!document.fullscreenElement) emit('close')
}

function onKeydown(e: KeyboardEvent) {
  if (e.key === 'Escape') emit('close')
}

onMounted(async () => {
  document.addEventListener('keydown', onKeydown)
  document.addEventListener('fullscreenchange', onFullscreenChange)
  try {
    await root.value?.requestFullscreen?.()
  } catch {
    // Sem tela cheia nativa (ou negada): a camada sobre a página basta.
  }
  root.value?.querySelector<HTMLElement>('[data-testid="close-presentation"]')?.focus()
})

onBeforeUnmount(() => {
  document.removeEventListener('keydown', onKeydown)
  document.removeEventListener('fullscreenchange', onFullscreenChange)
  if (document.fullscreenElement) document.exitFullscreen().catch(() => {})
})
</script>

<template>
  <Teleport to="body">
    <div
      ref="root"
      class="fixed inset-0 z-[100] flex flex-col gap-4 overflow-y-auto bg-[var(--color-odo-canvas)] p-6"
      role="dialog"
      aria-modal="true"
      aria-label="Odontograma em apresentação"
      data-testid="odontogram-presentation"
    >
      <header class="flex items-center justify-between gap-4">
        <div>
          <h2 class="text-display text-default">
            Odontograma
          </h2>
          <p class="text-body text-muted">
            Dentição {{ DENTITION_LABELS[dentition].toLowerCase() }} · numeração FDI
          </p>
        </div>
        <UButton
          variant="soft"
          color="neutral"
          size="xl"
          icon="i-lucide-x"
          data-testid="close-presentation"
          @click="emit('close')"
        >
          Fechar
        </UButton>
      </header>

      <div class="flex flex-1 items-center">
        <LazyOdontogram3D
          v-if="show3d"
          :marks="marks"
          readonly
          class="w-full"
        />
        <OdontogramArch
          v-else
          :dentition="dentition"
          :marks="marks"
          readonly
        />
      </div>

      <OdontogramLegend large />
    </div>
  </Teleport>
</template>
