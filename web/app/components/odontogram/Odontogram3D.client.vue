<script setup lang="ts">
/**
 * Odontograma em 3D: arcadas, crânio e mandíbula com as mesmas marcações das
 * vistas Arcada e Compacta. Só roda no cliente; o WebGL e a geometria vêm de
 * um chunk carregado ao montar (fora do carregamento inicial da ficha).
 * `readonly` (apresentação) mantém girar e aproximar, mas não seleciona.
 * Com um dente selecionado, o botão "Ver estrutura do dente" abre o dente em
 * corte (esmalte, dentina, polpa, cemento, ligamento, osso e gengiva); o painel
 * do dente não muda. Sem WebGL, mostra um aviso e não quebra.
 */
import type { OdontogramMark, OdontogramSurface } from '~/types/api'
import { DEPTH_MAX, hasNaturalStructure } from '~/utils/odontogram3d/anatomy'
import type { CutAxis, LayerKey } from '~/utils/odontogram3d/anatomy'
import { surfaceLabel, toothSummary } from '~/utils/odontogram'
import type { PresetName } from '~/utils/odontogram3d/camera'
import { JAW_MAX } from '~/utils/odontogram3d/scene'
import type { BoneMode } from '~/utils/odontogram3d/scene'
import type { CutState, DeviceInfo, LabelPosition, Viewer } from '~/utils/odontogram3d/gl/viewer'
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

const CUT_OPTIONS = [
  { value: 'md', label: 'Mésio-distal' },
  { value: 'vl', label: 'Vestíbulo-lingual' }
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

// Estrutura do dente em corte: o dente aberto (null: vista da arcada) e os controles do corte.
const structureTooth = ref<number | null>(null)
const cutAxis = ref<CutAxis>('md')
const depth = ref(50)
const support = ref(true)
const focus = ref<LayerKey | null>(null)

const coarse = import.meta.client && window.matchMedia('(pointer: coarse)').matches
const natural = computed(() => !!props.selectedTooth && hasNaturalStructure(props.marks, props.selectedTooth))
// A geometria é gerada, não um exame: o aviso acompanha a dica em todos os modos (ficha, dente
// selecionado, estrutura e apresentação).
const ILLUSTRATIVE = 'O modelo 3D é ilustrativo.'
const hint = computed(() => {
  if (structureTooth.value) {
    return `Arraste para girar. Mova a profundidade para o corte atravessar o dente. ${coarse ? 'Toque' : 'Clique'} em uma camada para vê-la inteira dentro do dente. ${ILLUSTRATIVE}`
  }
  if (props.readonly) return `Arraste para girar. ${ILLUSTRATIVE}`
  return coarse
    ? `Arraste para girar e use dois dedos para aproximar. Toque em um dente para ver as faces. ${ILLUSTRATIVE}`
    : `Arraste para girar; depois de clicar no modelo, a roda do mouse aproxima. Clique em um dente para ver as faces. Com o modelo em foco, as setas percorrem os dentes. ${ILLUSTRATIVE}`
})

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
      onExitStructure: closeStructure,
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
// A estrutura é do dente selecionado: sem ele, ou se ele perdeu a estrutura natural (ausente, implante), fecha.
watch(() => [props.selectedTooth, natural.value] as const, ([tooth, ok]) => {
  if (structureTooth.value && (tooth !== structureTooth.value || !ok)) closeStructure()
})
watch(() => props.readonly, on => viewer?.setReadonly(!!on))
watch(bone, mode => viewer?.setBone(mode))
watch(jaw, degrees => viewer?.setJaw(degrees))
watch(numbers, on => viewer?.setNumbers(on))

function applyPreset(name: string) {
  preset.value = name
  viewer?.applyPreset(name as PresetName)
}

function showCut(cut: CutState) {
  cutAxis.value = cut.axis
  depth.value = cut.depth
}

function openStructure() {
  const tooth = props.selectedTooth
  if (!viewer || !tooth || structureTooth.value || !natural.value) return
  const cut = viewer.enterStructure(tooth)
  if (!cut) return
  structureTooth.value = tooth
  support.value = true
  focus.value = null
  showCut(cut)
  announcement.value = `Estrutura do dente ${tooth} em corte.`
}

function closeStructure() {
  if (!structureTooth.value) return
  viewer?.exitStructure()
  structureTooth.value = null
  focus.value = null
}

function setCutAxis(axis: string) {
  const cut = viewer?.setCutAxis(axis as CutAxis)
  if (cut) showCut(cut)
}

function setDepth(value: number) {
  depth.value = value
  viewer?.setCutDepth(value)
}

function setSupport(on: boolean) {
  support.value = on
  viewer?.setSupport(on)
}

function setFocus(layer: LayerKey | null) {
  focus.value = layer
  viewer?.setLayerFocus(layer)
}

function zoomBy(factor: number) {
  viewer?.zoomBy(factor)
}

/** Volta à vista inicial: a da arcada, ou o enquadramento do corte. */
function resetView() {
  if (structureTooth.value) viewer?.frameStructure()
  else applyPreset('default')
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
      <div
        v-if="structureTooth"
        class="flex flex-wrap items-center gap-3"
      >
        <UButton
          icon="i-lucide-arrow-left"
          color="neutral"
          variant="outline"
          label="Voltar à arcada"
          data-testid="structure-back"
          @click="closeStructure"
        />
        <h3
          class="text-h3 text-default"
          data-testid="structure-title"
        >
          Estrutura do dente {{ structureTooth }}
        </h3>
      </div>
      <SegmentedControl
        v-else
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
          @click="resetView"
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

      <div
        v-if="!unsupported && selectedTooth && !structureTooth"
        class="absolute left-2 top-2 flex flex-col items-start gap-1.5 max-w-[calc(100%-4rem)]"
      >
        <UButton
          icon="i-lucide-layers"
          size="sm"
          label="Ver estrutura do dente"
          :disabled="!natural"
          data-testid="structure-open"
          @click="openStructure"
        />
        <p
          v-if="!natural"
          class="px-2 py-0.5 rounded-token-pill bg-surface text-muted text-[12px] shadow-token-xs"
          data-testid="structure-unavailable"
        >
          Dente ausente ou com implante: a estrutura natural não se aplica.
        </p>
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
      v-if="!unsupported && structureTooth"
      class="flex flex-wrap items-center gap-x-5 gap-y-2.5"
    >
      <div class="flex items-center gap-2">
        <span class="text-caption text-subtle">Corte</span>
        <SegmentedControl
          :model-value="cutAxis"
          :options="CUT_OPTIONS"
          aria-label="Corte"
          @update:model-value="setCutAxis"
        />
      </div>
      <label class="flex items-center gap-2 grow min-w-[200px] max-w-xs">
        <span class="text-caption text-subtle whitespace-nowrap">Profundidade</span>
        <USlider
          :model-value="depth"
          :min="0"
          :max="DEPTH_MAX"
          :step="1"
          class="grow"
          aria-label="Profundidade"
          @update:model-value="(v: number | number[] | undefined) => setDepth(Array.isArray(v) ? v[0] ?? 0 : v ?? 0)"
        />
        <output
          class="text-caption text-muted tnum min-w-[4ch] text-right"
          data-testid="cut-output"
        >{{ depth }}%</output>
      </label>
      <USwitch
        :model-value="support"
        label="Osso e gengiva"
        @update:model-value="setSupport"
      />
    </div>

    <ToothLayersLegend
      v-if="!unsupported && structureTooth"
      :model-value="focus"
      @update:model-value="setFocus"
    />

    <div
      v-if="!unsupported && !readonly && !structureTooth"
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
