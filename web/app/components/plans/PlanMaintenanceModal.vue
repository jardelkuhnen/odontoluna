<script setup lang="ts">
/**
 * Agenda a próxima manutenção do plano pela tela do plano: dentista, sala,
 * data e hora. A data já vem sugerida (hoje + intervalo do plano). Sobreposição
 * com outra consulta do dentista só avisa; sala ocupada volta como erro da API.
 */
import type { Appointment, PlanMaintenance, Professional, Room, TreatmentPlan } from '~/types/api'
import { ApiError } from '~/composables/useApi'

const props = defineProps<{ open: boolean, plan: TreatmentPlan, professionals: Professional[] }>()
const emit = defineEmits<{
  'update:open': [value: boolean]
  'scheduled': [maintenance: PlanMaintenance]
}>()

/** Duração padrão da manutenção agendada à mão. */
const DURATION_MINUTES = 30

const maintenance = useNextMaintenance()
const appointments = useAppointments()
const roomsApi = useRooms()
const toast = useToast()

const rooms = ref<Room[]>([])
const dentistId = ref('')
const roomId = ref('')
const date = ref('')
const time = ref('09:00')
const conflicts = ref<Appointment[]>([])
const isSaving = ref(false)
const error = ref<string | null>(null)
const errors = ref<Record<string, string>>({})

const dentistItems = computed(() => props.professionals.map(p => ({ value: p.id, label: p.name })))
const roomItems = computed(() => rooms.value.map(r => ({ value: r.id, label: r.name })))
const window = computed(() => maintenanceWindow(date.value, time.value, DURATION_MINUTES))

watch(() => props.open, async (isOpen) => {
  if (!isOpen) return
  error.value = null
  errors.value = {}
  conflicts.value = []
  dentistId.value = props.plan.dentist_id
  const suggested = new Date(Date.now() + props.plan.maintenance_interval_days * 86_400_000).toISOString()
  date.value = splitWallClock(suggested).date
  time.value = '09:00'
  rooms.value = await roomsApi.list()
  roomId.value = rooms.value[0]?.id ?? ''
}, { immediate: true })

let check = 0
watch([window, dentistId], async ([w, dentist]) => {
  const mine = ++check
  if (!w || !dentist) {
    conflicts.value = []
    return
  }
  try {
    const list = await appointments.list({ from: w.starts_at, to: w.ends_at }, { dentistId: dentist })
    if (mine === check) conflicts.value = dentistConflicts(list, dentist, w.starts_at, w.ends_at, '')
  } catch {
    if (mine === check) conflicts.value = []
  }
})

function close() {
  emit('update:open', false)
}

async function save() {
  error.value = null
  errors.value = {}
  const w = window.value
  if (!dentistId.value) errors.value.dentist_id = 'Escolha o dentista'
  if (!roomId.value) errors.value.room_id = 'Escolha a sala'
  if (!w) errors.value.starts_at = 'Informe data e hora válidas'
  if (Object.keys(errors.value).length || !w) return
  isSaving.value = true
  try {
    const created = await maintenance.schedule(props.plan.id, { dentist_id: dentistId.value, room_id: roomId.value, ...w })
    toast.add({ title: 'Manutenção agendada', color: 'success' })
    close()
    emit('scheduled', created)
  } catch (err) {
    if (!(err instanceof ApiError)) throw err
    errors.value = err.fields
    const conflict = scheduleConflict(err)
    error.value = conflict ? `${err.message}: ${conflictSummary(conflict)}` : (Object.keys(err.fields).length ? null : err.message)
  } finally {
    isSaving.value = false
  }
}
</script>

<template>
  <UModal
    :open="open"
    title="Agendar próxima manutenção"
    @update:open="emit('update:open', $event)"
  >
    <template #content>
      <UCard :ui="{ root: 'w-full max-w-lg' }">
        <template #header>
          <div class="flex items-center justify-between">
            <h2 class="text-h1 text-default">
              Agendar próxima manutenção
            </h2>
            <UButton
              variant="ghost"
              color="neutral"
              icon="i-lucide-x"
              size="sm"
              aria-label="Fechar"
              @click="close"
            />
          </div>
        </template>

        <form
          id="plan-maintenance-form"
          class="space-y-4"
          novalidate
          @submit.prevent="save"
        >
          <UAlert
            v-if="error"
            color="error"
            variant="soft"
            icon="i-lucide-alert-circle"
            :description="error"
          />
          <div class="grid grid-cols-2 gap-3">
            <UFormField
              label="Dentista"
              name="dentist_id"
              required
              :error="errors.dentist_id"
            >
              <USelect
                v-model="dentistId"
                :items="dentistItems"
                class="w-full"
              />
            </UFormField>
            <UFormField
              label="Sala"
              name="room_id"
              required
              :error="errors.room_id"
            >
              <USelect
                v-model="roomId"
                :items="roomItems"
                class="w-full"
              />
            </UFormField>
            <UFormField
              label="Data"
              name="starts_at"
              required
              :error="errors.starts_at"
            >
              <UInput
                v-model="date"
                type="date"
                class="w-full"
                data-testid="plan-maintenance-date"
              />
            </UFormField>
            <UFormField
              label="Início"
              name="time"
              required
            >
              <UInput
                v-model="time"
                type="time"
                step="900"
                class="w-full"
                data-testid="plan-maintenance-time"
              />
            </UFormField>
          </div>
          <UAlert
            v-if="conflicts.length"
            color="warning"
            variant="soft"
            icon="i-lucide-triangle-alert"
            title="O dentista já tem consulta neste horário"
            :description="conflicts.map(conflictSummary).join('; ')"
          />
        </form>

        <template #footer>
          <div class="flex justify-end gap-3">
            <UButton
              variant="outline"
              color="neutral"
              @click="close"
            >
              Cancelar
            </UButton>
            <UButton
              type="submit"
              form="plan-maintenance-form"
              color="primary"
              icon="i-lucide-calendar-plus"
              :loading="isSaving"
              data-testid="plan-maintenance-save"
            >
              Agendar
            </UButton>
          </div>
        </template>
      </UCard>
    </template>
  </UModal>
</template>
