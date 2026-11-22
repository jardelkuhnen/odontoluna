<script setup lang="ts">
/**
 * /agenda — calendário das consultas em visão semanal (uma coluna por dia)
 * ou diária (uma coluna por dentista), com filtro por sala e dentista. Visão,
 * dia e filtros ficam na URL (`?view=day&date=&room=&dentist=`).
 */
import type { Appointment, AppointmentSchedule } from '~/types/api'
import type { AgendaColumn, AgendaQuery, AgendaView, AppointmentForm, GridBlock } from '~/composables/useAppointments'
import { ApiError } from '~/composables/useApi'

useSeoMeta({ title: 'Agenda · OdontoLuna' })

const route = useRoute()
const router = useRouter()
const toast = useToast()
const appointments = useAppointments()
const roomsApi = useRooms()
const hoursApi = useClinicHours()

const today = todayInSaoPaulo(new Date())
const q = computed(() => parseAgendaQuery(route.query, today))

/** Muda visão, dia ou filtros; mantém `?appointment` para o modal aberto continuar na URL. */
function setQuery(patch: Partial<AgendaQuery>) {
  const appointment = appointmentIdFromQuery(route.query) ?? undefined
  router.replace({ query: { ...agendaRouteQuery({ ...q.value, ...patch }, today), appointment } })
}

const [{ data: rooms }, { data: professionals }, { data: clinicHours }, { data: list, status, error, refresh }] = await Promise.all([
  useAsyncData('agenda:rooms', () => roomsApi.list(), { default: () => [] }),
  useAsyncData('agenda:professionals', () => appointments.professionals(), { default: () => [] }),
  useAsyncData('agenda:hours', () => hoursApi.list(), { default: () => [] }),
  useAsyncData(
    'agenda:appointments',
    () => appointments.list(agendaRange(q.value), q.value),
    { watch: [q], default: () => [] }
  )
])

const dentists = computed(() => professionals.value.map((p, i) => ({ ...p, color: dentistColor(i) })))
const roomColor = computed(() => new Map(rooms.value.map(r => [r.id, r.color])))
const dentistIndex = computed(() => new Map(dentists.value.map((d, i) => [d.id, i])))

// Cancelada libera o horário e sai da grade.
const visible = computed(() => list.value.filter(a => a.status !== 'cancelled'))

const columns = computed<AgendaColumn[]>(() => {
  if (q.value.view === 'week') {
    return agendaDays(q.value).map(date => ({ key: date, label: dayColumnLabel(date), date, today: date === today }))
  }
  const cols: AgendaColumn[] = dentists.value
    .filter(d => !q.value.dentistId || d.id === q.value.dentistId)
    .map(d => ({ key: d.id, label: d.name, date: q.value.date, color: d.color }))
  // Consulta de dentista que saiu da lista de ativos ganha coluna própria.
  for (const a of visible.value) {
    if (!cols.some(c => c.key === a.dentist_id)) {
      cols.push({ key: a.dentist_id, label: a.dentist_name, date: q.value.date, color: NEUTRAL_COLOR })
    }
  }
  return cols
})

const blocks = computed<GridBlock[]>(() => visible.value.map((a) => {
  const b = toBlock(a)
  return q.value.view === 'week'
    ? { ...b, column: b.date, color: roomColor.value.get(a.room_id) ?? NEUTRAL_COLOR, detail: `${a.room_name} · ${a.dentist_name}` }
    : { ...b, column: a.dentist_id, color: dentistColor(dentistIndex.value.get(a.dentist_id) ?? -1), detail: a.room_name }
}))

const hours = computed(() => gridHours(blocks.value))
const isLoading = computed(() => status.value === 'pending' && !list.value.length)

const viewOptions = [
  { value: 'week', label: 'Semana', icon: 'i-lucide-calendar-days' },
  { value: 'day', label: 'Dia', icon: 'i-lucide-calendar' }
]

// Reka (USelect) não aceita item com valor vazio: "todos" usa um marcador.
const ALL = 'all'
const roomItems = computed(() => [
  { label: 'Todas as salas', value: ALL },
  ...rooms.value.map(r => ({ label: r.name, value: r.id }))
])
const dentistItems = computed(() => [
  { label: 'Todos os dentistas', value: ALL },
  ...dentists.value.map(d => ({ label: d.name, value: d.id }))
])
const roomFilter = computed({
  get: () => q.value.roomId || ALL,
  set: (v: string) => setQuery({ roomId: v === ALL ? '' : v })
})
const dentistFilter = computed({
  get: () => q.value.dentistId || ALL,
  set: (v: string) => setQuery({ dentistId: v === ALL ? '' : v })
})

// --- Modal ----------------------------------------------------------------

const isModalOpen = ref(false)
const selected = ref<Appointment | null>(null)
const preset = ref<AppointmentForm | null>(null)

function openCreate(date: string, start: number, end: number, dentistId = q.value.dentistId) {
  selected.value = null
  preset.value = newAppointmentForm({ date, start, end, dentistId, roomId: q.value.roomId })
  isModalOpen.value = true
}

// `?new=1` (busca global) abre "Nova consulta" no mesmo horário do botão; sem
// sala cadastrada o botão fica desabilitado e o parâmetro só é descartado.
function openCreateFromQuery() {
  if (route.query.new !== '1') return
  router.replace({ query: { ...route.query, new: undefined } })
  if (rooms.value.length) openCreate(q.value.date, 9 * 60, 9 * 60 + DEFAULT_DURATION)
}

onMounted(openCreateFromQuery)
watch(() => route.query.new, openCreateFromQuery)

function onCreate(column: AgendaColumn, start: number, end: number) {
  openCreate(column.date, start, end, q.value.view === 'day' ? column.key : undefined)
}

function onOpen(a: Appointment) {
  selected.value = a
  preset.value = null
  isModalOpen.value = true
}

// `?appointment=<id>` (voltar da ficha, link direto) abre a consulta: busca
// pelo id quando ela não está no período carregado e leva a agenda ao dia
// dela. Fechar o modal tira o parâmetro da URL.
async function openFromQuery() {
  const id = appointmentIdFromQuery(route.query)
  if (!id) return
  let a = list.value.find(x => x.id === id)
  if (!a) {
    try {
      a = await appointments.get(id)
    } catch (err) {
      if (!(err instanceof ApiError)) throw err
      // 403, 5xx e falta de conexão já viram aviso no useApi.
      if (err.status === 404) {
        toast.add({ title: 'Consulta não encontrada', description: 'A consulta não existe ou não pertence a esta clínica.', color: 'warning' })
      }
      router.replace({ query: { ...route.query, appointment: undefined } })
      return
    }
    // Outra consulta foi pedida enquanto esta carregava.
    if (appointmentIdFromQuery(route.query) !== id) return
  }
  const shown = agendaQueryShowing(q.value, a.starts_at)
  if (shown !== q.value) router.replace({ query: { ...agendaRouteQuery(shown, today), appointment: id } })
  onOpen(a)
}

onMounted(openFromQuery)
watch(() => route.query.appointment, openFromQuery)
watch(isModalOpen, (open) => {
  if (!open && appointmentIdFromQuery(route.query)) router.replace({ query: { ...route.query, appointment: undefined } })
})

// --- Mover e redimensionar -------------------------------------------------

/** Consulta que causou o último 409, destacada na grade por alguns segundos. */
const conflictId = ref<string | null>(null)
let conflictTimer: ReturnType<typeof setTimeout> | undefined

function highlightConflict(id: string) {
  clearTimeout(conflictTimer)
  conflictId.value = id
  conflictTimer = setTimeout(() => (conflictId.value = null), 6000)
}

onBeforeUnmount(() => clearTimeout(conflictTimer))

async function reschedule(a: Appointment, schedule: AppointmentSchedule) {
  // Mostra o novo horário enquanto salva; em erro, a lista é relida.
  list.value = list.value.map(x => x.id === a.id ? { ...x, ...schedule } : x)
  try {
    const saved = await appointments.update(a.id, schedule)
    list.value = list.value.map(x => x.id === a.id ? saved : x)
    toast.add({ title: 'Consulta remarcada', description: `${saved.patient_name} · ${formatDateTime(saved.starts_at)}`, color: 'success' })
    const b = toBlock(saved)
    const warning = outsideHoursWarning(clinicHours.value, b.date, b.start, b.end)
    if (warning) toast.add({ title: 'Fora do horário', description: warning, color: 'warning', icon: 'i-lucide-clock-alert' })
  } catch (err) {
    if (!(err instanceof ApiError)) throw err
    const conflict = scheduleConflict(err)
    if (conflict) {
      highlightConflict(conflict.id)
      toast.add({
        title: err.message,
        description: `Ocupado por: ${conflictSummary(conflict)}`,
        color: 'error',
        icon: 'i-lucide-triangle-alert'
      })
    } else if (err.status !== 403 && err.status !== 0 && err.status < 500) {
      // 403, 5xx e falta de conexão já viram aviso no useApi.
      toast.add({ title: 'Não foi possível remarcar', description: err.message, color: 'error' })
    }
    await refresh()
  }
}

function onMove(a: Appointment, column: AgendaColumn, start: number, end: number) {
  const dentistId = q.value.view === 'day' ? column.key : undefined
  return reschedule(a, rescheduled(a, { date: column.date, start, end, dentistId }))
}

function onResize(a: Appointment, end: number) {
  const b = toBlock(a)
  return reschedule(a, rescheduled(a, { date: b.date, start: b.start, end }))
}

async function onSaved(a?: Appointment) {
  // O modal segue aberto quando só o status mudou: ele mostra a consulta nova.
  if (a && selected.value?.id === a.id) selected.value = a
  await refresh()
}
</script>

<template>
  <div class="flex flex-col min-w-0">
    <PageHeader title="Agenda">
      <template #actions>
        <SegmentedControl
          :model-value="q.view"
          :options="viewOptions"
          @update:model-value="(v) => setQuery({ view: v as AgendaView })"
        />
        <UButton
          color="primary"
          variant="soft"
          icon="i-lucide-plus"
          :disabled="!rooms.length"
          @click="openCreate(q.date, 9 * 60, 9 * 60 + DEFAULT_DURATION)"
        >
          <span class="hidden sm:inline">Nova consulta</span>
        </UButton>
      </template>
    </PageHeader>

    <div class="flex flex-wrap items-center gap-2 mb-3">
      <USelect
        v-model="roomFilter"
        :items="roomItems"
        icon="i-lucide-door-open"
        aria-label="Filtrar por sala"
        class="w-full sm:w-48"
      />
      <USelect
        v-model="dentistFilter"
        :items="dentistItems"
        icon="i-lucide-stethoscope"
        aria-label="Filtrar por dentista"
        class="w-full sm:w-56"
      />
    </div>

    <div class="flex flex-wrap items-center justify-between gap-3 mb-4">
      <div class="flex items-center gap-2">
        <UButton
          variant="outline"
          color="neutral"
          icon="i-lucide-chevron-left"
          :aria-label="q.view === 'week' ? 'Semana anterior' : 'Dia anterior'"
          @click="setQuery({ date: shiftAgenda(q, -1) })"
        />
        <UButton
          variant="outline"
          color="neutral"
          @click="setQuery({ date: today })"
        >
          Hoje
        </UButton>
        <UButton
          variant="outline"
          color="neutral"
          icon="i-lucide-chevron-right"
          :aria-label="q.view === 'week' ? 'Próxima semana' : 'Próximo dia'"
          @click="setQuery({ date: shiftAgenda(q, 1) })"
        />
        <UIcon
          v-if="status === 'pending'"
          name="i-lucide-loader-2"
          class="w-4 h-4 animate-spin text-subtle"
          aria-label="Carregando"
        />
      </div>
      <h2
        class="text-h2 first-letter:uppercase"
        :class="q.view === 'day' && q.date === today ? 'text-[var(--color-primary-soft-text)]' : 'text-default'"
        data-testid="agenda-title"
      >
        {{ agendaTitle(q) }}
      </h2>
    </div>

    <UAlert
      v-if="!rooms.length && status !== 'pending'"
      class="mb-4"
      color="warning"
      variant="soft"
      icon="i-lucide-door-open"
      title="Nenhuma sala cadastrada"
      description="Cadastre ao menos uma sala para agendar consultas."
    />

    <UAlert
      v-if="error"
      class="mb-4"
      color="error"
      variant="soft"
      icon="i-lucide-alert-circle"
      description="Não foi possível carregar a agenda."
    >
      <template #actions>
        <UButton
          size="xs"
          variant="outline"
          color="neutral"
          @click="refresh()"
        >
          Tentar de novo
        </UButton>
      </template>
    </UAlert>

    <div
      v-if="isLoading"
      class="flex items-center justify-center py-12"
    >
      <UIcon
        name="i-lucide-loader-2"
        class="w-8 h-8 animate-spin text-[var(--color-primary)]"
      />
    </div>

    <EmptyState
      v-else-if="!columns.length"
      icon="i-lucide-stethoscope"
      title="Nenhum dentista ativo"
      description="A visão diária mostra uma coluna por dentista ativo da clínica."
    />

    <AgendaGrid
      v-else
      class="max-h-[calc(100dvh-15rem)]"
      :columns="columns"
      :blocks="blocks"
      :hours="hours"
      :open-hours="clinicHours"
      :conflict-id="conflictId"
      @create="onCreate"
      @open="onOpen"
      @move="onMove"
      @resize="onResize"
    />

    <AppointmentModal
      v-model:open="isModalOpen"
      :appointment="selected"
      :preset="preset"
      :rooms="rooms"
      :professionals="dentists"
      :clinic-hours="clinicHours"
      @saved="onSaved"
      @cancelled="onSaved"
    />
  </div>
</template>
