<script setup lang="ts">
/**
 * Bloco "Próxima manutenção" do modal de conclusão: sugere a data (consulta +
 * intervalo do plano, no mesmo dia da semana e horário), deixa ajustar,
 * confirmar ou pular. Sem manutenção de plano ativo na consulta, não aparece.
 * Antes de salvar confere a agenda do dentista: horário ocupado mostra o aviso
 * e já sugere o próximo livre do dia (mesma duração, dentro do expediente). Se
 * insistir, a API devolve 409 e a conclusão não se perde: pular é o mesmo que
 * desligar o bloco.
 */
import type { Appointment, ClinicHour, NextMaintenanceChoice, NextMaintenanceSuggestion } from '~/types/api'

const props = defineProps<{ appointmentId: string, open: boolean }>()
const model = defineModel<NextMaintenanceChoice | null>({ default: null })

const maintenance = useNextMaintenance()
const clinicHours = useClinicHours()
const appointments = useAppointments()

const suggestion = ref<NextMaintenanceSuggestion | null>(null)
const enabled = ref(true)
const date = ref('')
const time = ref('')
const dayList = ref<Appointment[]>([])
const hours = ref<ClinicHour[]>([])
const autoMoved = ref<{ from: string, to: string } | null>(null)
let settling = false
const loadError = ref(false)

const duration = computed(() => suggestion.value?.suggested ? durationMinutes(suggestion.value.suggested) : 0)
const window = computed(() => maintenanceWindow(date.value, time.value, duration.value))
const conflicts = computed(() => {
  const w = window.value
  const dentist = suggestion.value?.suggested?.dentist_id
  return w && dentist ? dentistConflicts(dayList.value, dentist, w.starts_at, w.ends_at, props.appointmentId) : []
})
const freeStart = computed(() => {
  const dentist = suggestion.value?.suggested?.dentist_id
  const from = timeToMinutes(time.value)
  if (!conflicts.value.length || !dentist || from === null || !isDateOnly(date.value)) return null
  return nextFreeStart(dayList.value, hours.value, date.value, from, duration.value, dentist, props.appointmentId)
})
const dateError = computed(() => (enabled.value && !window.value ? 'Informe data e hora válidas' : ''))

async function load() {
  suggestion.value = null
  model.value = null
  dayList.value = []
  autoMoved.value = null
  settling = true
  loadError.value = false
  enabled.value = true
  try {
    const s = await maintenance.suggestion(props.appointmentId)
    suggestion.value = s
    if (s?.suggested) {
      const parts = splitWallClock(s.suggested.starts_at)
      date.value = parts.date
      time.value = parts.time
      hours.value = await clinicHours.list().catch(() => [])
      await loadDay(true)
    }
  } catch {
    // Sem a sugestão, a conclusão segue normalmente.
    loadError.value = true
  } finally {
    settling = false
  }
}

watch(() => props.open, (isOpen) => {
  if (isOpen) load()
}, { immediate: true })

// Escolha enviada à conclusão: nada quando pulado, sem sugestão ou com data inválida.
watch([enabled, window, suggestion], () => {
  const s = suggestion.value
  model.value = enabled.value && s?.suggested && window.value
    ? { plan_id: s.plan_id, ...window.value }
    : null
})

// Agenda do dentista no dia escolhido. Na abertura, se o horário sugerido está
// ocupado, já passa para o próximo livre; depois só oferece o botão.
let check = 0
async function loadDay(initial = false) {
  const dentist = suggestion.value?.suggested?.dentist_id
  const mine = ++check
  if (!dentist || !isDateOnly(date.value)) {
    dayList.value = []
    return
  }
  try {
    const list = await appointments.list(
      { from: fromWallClock(date.value, 0), to: fromWallClock(date.value, 24 * 60) }, { dentistId: dentist }
    )
    if (mine !== check) return
    dayList.value = list
    if (initial && freeStart.value) {
      autoMoved.value = { from: time.value, to: freeStart.value }
      time.value = freeStart.value
    }
  } catch {
    if (mine === check) dayList.value = []
  }
}
watch(date, () => {
  autoMoved.value = null
  if (suggestion.value && !settling) loadDay()
})
</script>

<template>
  <section
    v-if="suggestion"
    class="space-y-3 rounded-lg border border-default p-3"
    data-testid="next-maintenance"
  >
    <div class="flex items-center justify-between gap-3">
      <div class="min-w-0">
        <h3 class="text-ui text-default">
          Próxima manutenção
        </h3>
        <p class="text-caption text-muted truncate">
          Plano {{ formatPlanNumber(suggestion.plan_number) }} · {{ suggestion.plan_title }}
        </p>
      </div>
      <USwitch
        v-if="suggestion.suggested"
        v-model="enabled"
        label="Agendar"
        data-testid="next-maintenance-toggle"
      />
    </div>

    <p
      v-if="suggestion.existing"
      class="text-body text-default"
      data-testid="next-maintenance-existing"
    >
      Já marcada para
      <NuxtLink
        :to="`/agenda?date=${splitWallClock(suggestion.existing.starts_at).date}`"
        class="text-primary underline"
      >
        {{ maintenanceSummary(suggestion.existing) }}
      </NuxtLink>.
    </p>

    <template v-else-if="suggestion.suggested">
      <p class="text-caption text-muted">
        Sugerida a cada {{ suggestion.interval_days }} dias · {{ suggestion.suggested.dentist_name }}
        · {{ suggestion.suggested.room_name }}
      </p>
      <div
        v-if="enabled"
        class="grid grid-cols-2 gap-3"
      >
        <UFormField
          label="Data"
          name="next_date"
          :error="dateError || undefined"
        >
          <UInput
            v-model="date"
            type="date"
            class="w-full"
            data-testid="next-maintenance-date"
          />
        </UFormField>
        <UFormField
          label="Início"
          name="next_time"
        >
          <UInput
            v-model="time"
            type="time"
            step="900"
            class="w-full"
            data-testid="next-maintenance-time"
          />
        </UFormField>
      </div>
      <UAlert
        v-if="enabled && autoMoved && autoMoved.to === time && !conflicts.length"
        color="warning"
        variant="soft"
        icon="i-lucide-triangle-alert"
        :title="`O dentista já tem consulta às ${autoMoved.from}`"
        :description="`Passamos para o próximo horário livre do dia, ${autoMoved.to}.`"
        data-testid="next-maintenance-moved"
      />
      <UAlert
        v-if="enabled && conflicts.length"
        color="warning"
        variant="soft"
        icon="i-lucide-triangle-alert"
        title="O dentista já tem consulta neste horário"
        :description="conflicts.map(conflictSummary).join('; ')"
        :actions="freeStart ? [{ label: `Usar ${freeStart}`, color: 'neutral', variant: 'outline', onClick: () => { time = freeStart! } }] : []"
        data-testid="next-maintenance-conflict"
      />
    </template>
  </section>
</template>
