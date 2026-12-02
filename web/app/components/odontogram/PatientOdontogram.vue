<script setup lang="ts">
/**
 * Odontograma do paciente: arcada (ou grade compacta) FDI, apresentação, legenda e painel do dente. Carrega as
 * marcações, grava pelas ações do painel (admin e dentista) e recarrega.
 * `appointmentId`, quando vem da consulta, registra a consulta em cada
 * alteração do histórico.
 */
import type {
  OdontogramEvent, OdontogramKind, OdontogramMark, OdontogramStatus, OdontogramSurface
} from '~/types/api'
import { ApiError } from '~/composables/useApi'

const props = defineProps<{
  patientId: string
  appointmentId?: string | null
}>()

const odontogram = useOdontogram()
const auth = useAuth()
const toast = useToast()

const canEdit = computed(() => auth.hasRole(...ODONTOGRAM_EDIT_ROLES))

const { data: loaded, status: loadStatus, error: loadError, refresh } = await useAsyncData(
  () => `patient:${props.patientId}:odontogram`,
  () => odontogram.list(props.patientId)
)
const marks = computed<OdontogramMark[]>(() => loaded.value ?? [])

const dentition = ref<Dentition>(defaultDentition(marks.value))
// A arcada é a vista padrão; a grade é a "Compacta", mais rápida para marcar.
const view = ref<OdontogramView>('arch')
const presenting = ref(false)
const selected = ref<number | null>(null)
const selectedSurface = ref<OdontogramSurface | null>(null)
const events = ref<OdontogramEvent[]>([])
const isBusy = ref(false)

const VIEW_OPTIONS = (Object.keys(VIEW_LABELS) as OdontogramView[])
  .map(value => ({ value, label: VIEW_LABELS[value] }))
const DENTITION_OPTIONS = (Object.keys(DENTITION_LABELS) as Dentition[])
  .map(value => ({ value, label: DENTITION_LABELS[value] }))

async function loadHistory() {
  if (selected.value === null) return
  const tooth = selected.value
  try {
    const list = await odontogram.history(props.patientId, tooth)
    if (selected.value === tooth) events.value = list
  } catch (err) {
    if (!(err instanceof ApiError)) throw err
  }
}

/** `surface` vem da arcada (toque numa face); a grade compacta seleciona só o dente. */
function select(tooth: number, surface: OdontogramSurface | null = null) {
  if (selected.value !== tooth) events.value = []
  selected.value = tooth
  selectedSurface.value = surface
  loadHistory()
}

/** Fecha o painel e zera tudo que dependia do dente: face em foco e histórico. */
function clear() {
  selected.value = null
  selectedSurface.value = null
  events.value = []
}

/** Roda uma gravação e recarrega marcações e histórico; erro de regra vira aviso. */
async function run(action: () => Promise<unknown>) {
  isBusy.value = true
  try {
    await action()
    await Promise.all([refresh(), loadHistory()])
  } catch (err) {
    if (!(err instanceof ApiError)) throw err
    // 403/5xx/rede já viram aviso no useApi.
    if (err.status < 500 && err.status !== 403 && err.status !== 0) {
      toast.add({ title: 'Não foi possível salvar', description: err.message, color: 'error' })
    }
  } finally {
    isBusy.value = false
  }
}

function set(change: { surface: OdontogramSurface | null, kind: OdontogramKind, status: OdontogramStatus }) {
  if (selected.value === null) return
  const tooth = selected.value
  run(() => odontogram.set(props.patientId, { tooth, ...change, appointment_id: props.appointmentId ?? null }))
}

function perform(mark: OdontogramMark) {
  run(() => odontogram.perform(props.patientId, mark.id, props.appointmentId))
}

function remove(mark: OdontogramMark) {
  run(() => odontogram.remove(props.patientId, mark.id, props.appointmentId))
}
</script>

<template>
  <div
    class="space-y-3"
    data-testid="patient-odontogram"
  >
    <OdontogramDefs />

    <div
      v-if="appointmentId"
      class="alert-surface-info rounded-token-md px-3 py-2 flex flex-wrap items-center justify-between gap-3"
      role="status"
      data-testid="origin-appointment"
    >
      <span class="text-body">
        {{ canEdit ? 'As alterações feitas aqui ficam registradas na consulta de origem.' : 'Você veio de uma consulta.' }}
      </span>
      <UButton
        variant="soft"
        color="primary"
        size="sm"
        icon="i-lucide-arrow-left"
        :to="appointmentAgendaPath(appointmentId)"
        data-testid="back-to-appointment"
      >
        Voltar para a consulta
      </UButton>
    </div>

    <SectionCard
      icon="i-lucide-smile"
      title="Odontograma"
    >
      <template #actions>
        <div class="flex flex-wrap items-center justify-end gap-2">
          <SegmentedControl
            v-model="view"
            :options="VIEW_OPTIONS"
            size="sm"
          />
          <SegmentedControl
            v-model="dentition"
            :options="DENTITION_OPTIONS"
            size="sm"
          />
          <UButton
            variant="soft"
            color="neutral"
            size="sm"
            icon="i-lucide-maximize"
            data-testid="open-presentation"
            @click="presenting = true"
          >
            Apresentar
          </UButton>
        </div>
      </template>

      <USkeleton
        v-if="loadStatus === 'pending' && !loaded"
        class="h-64 w-full"
      />
      <EmptyState
        v-else-if="loadError"
        icon="i-lucide-alert-circle"
        title="Não foi possível carregar o odontograma"
        description="Tente novamente em instantes."
      />
      <div
        v-else
        class="space-y-4"
      >
        <EmptyState
          v-if="!viewSupportsDentition(view, dentition)"
          icon="i-lucide-box"
          title="A vista 3D mostra só os dentes permanentes"
          description="Escolha a dentição permanente ou use a vista Arcada ou Compacta."
          data-testid="odontogram-3d-permanent-only"
        >
          <template #actions>
            <UButton
              variant="soft"
              color="neutral"
              data-testid="show-permanent"
              @click="dentition = 'permanent'"
            >
              Ver permanentes
            </UButton>
          </template>
        </EmptyState>
        <OdontogramArch
          v-else-if="view === 'arch'"
          :dentition="dentition"
          :marks="marks"
          :selected-tooth="selected"
          :selected-surface="selectedSurface"
          @select="select"
        />
        <LazyOdontogram3D
          v-else-if="view === '3d'"
          :marks="marks"
          :selected-tooth="selected"
          :selected-surface="selectedSurface"
          @select="select"
          @clear="clear"
        />
        <OdontogramChart
          v-else
          :dentition="dentition"
          :marks="marks"
          :selected-tooth="selected"
          @select="select($event)"
        />
        <p
          v-if="selected === null"
          class="text-center text-caption text-muted"
        >
          Toque em um dente para ver as faces e o histórico.
        </p>
        <OdontogramLegend />
      </div>
    </SectionCard>

    <UCard v-if="selected !== null">
      <ToothPanel
        :tooth="selected"
        :marks="marks"
        :events="events"
        :can-edit="canEdit"
        :busy="isBusy"
        :focus-surface="selectedSurface"
        @set="set"
        @remove="remove"
        @perform="perform"
        @close="clear"
      />
    </UCard>

    <OdontogramPresentation
      v-if="presenting"
      :dentition="dentition"
      :marks="marks"
      :view="view"
      @close="presenting = false"
    />
  </div>
</template>
