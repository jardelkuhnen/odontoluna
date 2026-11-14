<script setup lang="ts">
/**
 * Odontograma em 3D: arcadas, crânio e mandíbula com as mesmas marcações das
 * vistas Arcada e Compacta. Só roda no cliente; o WebGL e a geometria vêm de
 * um chunk carregado ao montar (fora do carregamento inicial da ficha).
 * `readonly` (apresentação) mantém girar e aproximar, mas não seleciona.
 * Sem WebGL, mostra um aviso e não quebra.
 */
import type { OdontogramMark, OdontogramSurface } from '~/types/api'
import { surfaceLabel, toothSummary } from '~/utils/odontogram'
import type { PresetName } from '~/utils/odontogram3d/camera'
import { JAW_MAX } from '~/utils/odontogram3d/scene'
import type { BoneMode } from '~/utils/odontogram3d/scene'
import type { DeviceInfo, LabelPosition, Viewer } from '~/utils/odontogram3d/gl/viewer'
import { frameStats, makeReport } from '~/utils/odontogram3d/perf'
import type { FrameStats, RecoveryResult, ViewerTiming } from '~/utils/odontogram3d/perf'

const props = defineProps<{
  marks: OdontogramMark[]
  selectedTooth?: number | null
  selectedSurface?: OdontogramSurface | null
  readonly?: boolean
}>()

const emit = defineEmits<{
  select: [tooth: number, surface: OdontogramSurface | null]
  clear: []
}>()

const PRESET_OPTIONS = [
  { value: 'default', label: 'Perspectiva' },
  { value: 'front', label: 'Frente' },
  { value: 'right', label: 'Direita' },
  { value: 'left', label: 'Esquerda' },
  { value: 'upper', label: 'Superior' },
  { value: 'lower', label: 'Inferior' },
  { value: 'skull', label: 'Crânio' }
]
const BONE_OPTIONS = [
  { value: 'solid', label: 'Sólido' },
  { value: 'xray', label: 'Raio-X' },
  { value: 'none', label: 'Oculto' }
]

// Medição em aparelho real (O3D-10): `?perf=1` mostra o painel. O relógio parte daqui, da escolha da vista.
const perfStart = performance.now()
const perfOn = useRoute().query.perf === '1'
const NO_TIMING: ViewerTiming = { firstFrame: null, skullMs: null, mandibleMs: null, ready: null }
const timing = shallowRef<ViewerTiming>(NO_TIMING)
const spin = ref<FrameStats | null>(null)
const recovery = ref<RecoveryResult | null>(null)
const device = shallowRef<DeviceInfo | null>(null)
const busy = ref<'spin' | 'context' | null>(null)
const report = computed(() => makeReport(perfStart, timing.value, spin.value, recovery.value))

async function measureSpin() {
  if (!viewer || busy.value) return
  busy.value = 'spin'
  spin.value = frameStats(await viewer.spin())
  busy.value = null
}

async function measureContext() {
  if (!viewer || busy.value) return
  busy.value = 'context'
  recovery.value = await viewer.simulateContextLoss()
  busy.value = null
}

const canvas = ref<HTMLCanvasElement>()
const stage = ref<HTMLElement>()
let viewer: Viewer | null = null

const unsupported = ref(false)
const ready = ref(false)
const labels = shallowRef<LabelPosition[]>([])
const preset = ref<string>('default')
const bone = ref<BoneMode>('xray')
const jaw = ref(5)
const numbers = ref(true)
const announcement = ref('')
// `useId()` desloca os ids da hidratação do Nuxt; o componente só existe no cliente, então o uid da instância basta.
const hintId = `odontogram-3d-hint-${getCurrentInstance()?.uid}`

// Na apresentação não há troca de vista: o caminho é fechar e voltar à ficha.
const unsupportedHint = computed(() => props.readonly
  ? 'O navegador não liberou o WebGL. Feche a apresentação e use a vista Arcada ou Compacta na ficha, que mostram as mesmas marcações.'
  : 'O navegador não liberou o WebGL. Use a vista Arcada ou Compacta, que mostram as mesmas marcações.')

const coarse = import.meta.client && window.matchMedia('(pointer: coarse)').matches
// A geometria é gerada, não um exame: o aviso acompanha a dica em todos os modos (ficha, dente
// selecionado e apresentação).
const ILLUSTRATIVE = 'O modelo 3D é ilustrativo.'
const hint = computed(() => props.readonly
  ? `Arraste para girar. ${ILLUSTRATIVE}`
  : coarse
    ? `Arraste para girar e use dois dedos para aproximar. Toque em um dente para ver as faces. ${ILLUSTRATIVE}`
    : `Arraste para girar; depois de clicar no modelo, a roda do mouse aproxima. Clique em um dente para ver as faces. Com o modelo em foco, as setas percorrem os dentes. ${ILLUSTRATIVE}`)

function handleSelect(tooth: number | null, surface: OdontogramSurface | null) {
  if (props.readonly) return
  if (tooth === null) emit('clear')
  else emit('select', tooth, surface)
}

/** Segue a troca de tema (claro/escuro) e devolve a função que para de seguir. */
function followTheme(onChange: () => void): () => void {
  const media = window.matchMedia('(prefers-color-scheme: dark)')
  media.addEventListener('change', onChange)
  const observer = new MutationObserver(onChange)
  observer.observe(document.documentElement, { attributes: true, attributeFilter: ['class', 'data-theme'] })
  return () => {
    media.removeEventListener('change', onChange)
    observer.disconnect()
  }
}

function showFallback() {
  viewer?.dispose()
  viewer = null
  unsupported.value = true
}

// Registrados antes do `await` de `onMounted`: depois dele o Vue já não tem instância ativa.
let unmounted = false
let stopTheme = () => {}
onBeforeUnmount(() => {
  unmounted = true
  stopTheme()
  viewer?.dispose()
  viewer = null
})

onMounted(async () => {
  // Em componente `.client` o Nuxt monta o gancho antes de renderizar o palco: espera o DOM.
  await nextTick()
  if (unmounted || !canvas.value || !stage.value) return
  stopTheme = followTheme(() => viewer?.themeChanged())
  try {
    const { Viewer: ViewerClass } = await import('~/utils/odontogram3d/gl/viewer')
    // Desmontou enquanto o chunk carregava: não cria um Viewer sem dono.
    if (unmounted) return
    viewer = new ViewerClass(canvas.value, stage.value, {
      onSelect: handleSelect,
      onLabels: (list) => {
        labels.value = list
      },
      onManualView: () => {
        preset.value = ''
      },
      onReady: () => {
        ready.value = true
        if (perfOn && viewer) {
          timing.value = { ...viewer.timing }
          device.value = viewer.device()
        }
      },
      onError: showFallback
    })
  } catch {
    // Sem WebGL (ou contexto negado): o aviso toma o lugar do palco.
    showFallback()
    return
  }
  viewer.setReadonly(!!props.readonly)
  viewer.setMarks(props.marks)
  viewer.setSelection(props.selectedTooth ?? null, props.selectedSurface ?? null)
})

watch(() => props.marks, marks => viewer?.setMarks(marks))
watch(() => [props.selectedTooth, props.selectedSurface] as const, ([tooth, surface]) => {
  viewer?.setSelection(tooth ?? null, surface ?? null)
  // Para o leitor de tela: dente e face a cada mudança, e o aviso de que a seleção saiu.
  if (!tooth) announcement.value = 'Seleção removida'
  else if (surface) announcement.value = `${toothSummary(props.marks, tooth)}. Face ${surfaceLabel(tooth, surface).toLowerCase()}`
  else announcement.value = toothSummary(props.marks, tooth)
})
watch(() => props.readonly, on => viewer?.setReadonly(!!on))
watch(bone, mode => viewer?.setBone(mode))
watch(jaw, degrees => viewer?.setJaw(degrees))
watch(numbers, on => viewer?.setNumbers(on))

function applyPreset(name: string) {
  preset.value = name
  viewer?.applyPreset(name as PresetName)
}

function zoomBy(factor: number) {
  viewer?.zoomBy(factor)
}

/** Centro do dente na tela (pixels CSS do palco), ou null se não está visível. */
function screenOf(tooth: number) {
  return viewer?.screenOf(tooth) ?? null
}

defineExpose({ screenOf })
</script>

<template>
  <div
    class="flex flex-col gap-3 min-w-0"
    data-testid="odontogram-3d"
  >
    <template v-if="!unsupported">
      <SegmentedControl
        :model-value="preset"
        :options="PRESET_OPTIONS"
        aria-label="Vista da câmera"
        @update:model-value="applyPreset"
      />
    </template>

    <div
      ref="stage"
      class="relative overflow-hidden rounded-token-md bg-[var(--color-odo-canvas)] h-[clamp(320px,56vh,540px)]"
    >
      <canvas
        v-show="!unsupported"
        ref="canvas"
        tabindex="0"
        role="application"
        aria-roledescription="odontograma em 3D"
        aria-label="Odontograma em 3D"
        :aria-describedby="hintId"
        data-testid="odontogram-3d-canvas"
        class="block w-full h-full touch-none cursor-grab active:cursor-grabbing rounded-token-md outline-offset-[-2px]"
      />

      <div
        v-if="!unsupported"
        class="absolute inset-0 overflow-hidden pointer-events-none"
      >
        <template
          v-for="l in labels"
          :key="l.tooth"
        >
          <span
            v-if="l.badge"
            class="absolute left-0 top-0 will-change-transform"
            :class="l.badge.status === 'planned' ? 'text-[var(--color-odo-planned)]' : 'text-[var(--color-odo-existing)]'"
            :style="{ transform: `translate(${l.badge.x - l.badge.size / 2}px, ${l.badge.y - l.badge.size / 2}px)`, width: `${l.badge.size}px`, height: `${l.badge.size}px` }"
            :data-testid="`tooth-badge-${l.tooth}`"
          >
            <OdontogramGlyph
              :kind="l.badge.kind"
              :status="l.badge.status"
              class="block w-full h-full"
            />
          </span>
          <button
            v-if="l.number"
            type="button"
            :tabindex="l.selected ? 0 : -1"
            :disabled="readonly"
            class="absolute left-0 top-0 will-change-transform px-1 rounded-token-sm text-micro tnum"
            :class="[
              l.selected ? 'bg-[var(--color-odo-gold)] text-[var(--color-surface)]' : 'text-[var(--color-odo-outline)] bg-[var(--color-odo-label-bg)]',
              readonly ? 'pointer-events-none' : 'pointer-events-auto cursor-pointer'
            ]"
            :style="{ transform: `translate(${l.number.x}px, ${l.number.y}px) translate(-50%, -50%)` }"
            :data-testid="`tooth-label-${l.tooth}`"
            :aria-label="`Dente ${l.tooth}`"
            @click="handleSelect(l.tooth, null)"
          >
            {{ l.tooth }}
          </button>
        </template>
      </div>

      <div
        v-if="!unsupported"
        class="absolute right-2 top-2 flex flex-col gap-1.5"
      >
        <UButton
          icon="i-lucide-rotate-ccw"
          color="neutral"
          variant="outline"
          size="sm"
          aria-label="Voltar à vista inicial"
          @click="applyPreset('default')"
        />
        <UButton
          icon="i-lucide-plus"
          color="neutral"
          variant="outline"
          size="sm"
          aria-label="Aproximar"
          @click="zoomBy(0.8)"
        />
        <UButton
          icon="i-lucide-minus"
          color="neutral"
          variant="outline"
          size="sm"
          aria-label="Afastar"
          @click="zoomBy(1.25)"
        />
      </div>

      <p
        v-if="!unsupported && !ready"
        role="status"
        class="absolute left-2.5 bottom-2.5 px-2 py-0.5 rounded-token-pill bg-surface text-muted text-caption shadow-token-xs"
      >
        Gerando o crânio…
      </p>

      <EmptyState
        v-if="unsupported"
        icon="i-lucide-box"
        title="A vista 3D não abriu neste aparelho"
        :description="unsupportedHint"
        class="absolute inset-0"
        data-testid="odontogram-3d-unsupported"
      />
    </div>

    <div
      v-if="!unsupported && !readonly"
      class="flex flex-wrap items-center gap-x-5 gap-y-2.5"
    >
      <div class="flex items-center gap-2">
        <span class="text-caption text-subtle">Osso</span>
        <SegmentedControl
          :model-value="bone"
          :options="BONE_OPTIONS"
          aria-label="Osso"
          @update:model-value="(v: string) => (bone = v as BoneMode)"
        />
      </div>
      <label class="flex items-center gap-2 grow min-w-48 max-w-xs">
        <span class="text-caption text-subtle whitespace-nowrap">Abertura da boca</span>
        <USlider
          v-model="jaw"
          :min="0"
          :max="JAW_MAX"
          :step="1"
          class="grow"
          aria-label="Abertura da boca"
        />
        <output
          class="text-caption text-muted tnum min-w-[4ch] text-right"
          data-testid="jaw-output"
        >{{ jaw }}°</output>
      </label>
      <USwitch
        v-model="numbers"
        label="Números"
      />
    </div>

    <p
      v-if="!unsupported"
      :id="hintId"
      class="text-caption text-muted"
    >
      {{ hint }}
    </p>
    <OdontogramPerfPanel
      v-if="perfOn && !unsupported"
      :report="report"
      :device="device"
      :busy="busy"
      @spin="measureSpin"
      @context="measureContext"
    />
    <p
      class="sr-only"
      aria-live="polite"
    >
      {{ announcement }}
    </p>
  </div>
</template>
