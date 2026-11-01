<script setup lang="ts">
/**
 * Odontograma do paciente: mapa FDI, legenda e painel do dente. Carrega as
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
const selected = ref<number | null>(null)
const events = ref<OdontogramEvent[]>([])
const isBusy = ref(false)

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

function select(tooth: number) {
  selected.value = tooth
  events.value = []
  loadHistory()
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
      v-if="appointmentId && canEdit"
      class="alert-surface-info rounded-token-md px-3 py-2 text-body"
      role="status"
    >
      As alterações feitas aqui ficam registradas na consulta de origem.
    </div>

    <SectionCard
      icon="i-lucide-smile"
      title="Odontograma"
    >
      <template #actions>
        <SegmentedControl
          v-model="dentition"
          :options="DENTITION_OPTIONS"
          size="sm"
        />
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
        <OdontogramChart
          :dentition="dentition"
          :marks="marks"
          :selected-tooth="selected"
          @select="select"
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
        @set="set"
        @remove="remove"
        @close="selected = null"
      />
    </UCard>
  </div>
</template>
