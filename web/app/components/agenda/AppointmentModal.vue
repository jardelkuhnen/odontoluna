<script setup lang="ts">
/**
 * Criação, edição e cancelamento da consulta. Sem `appointment`, cria com
 * os valores de `preset` (slot clicado ou arrastado na grade). Conflito de
 * horário (409) mostra a consulta que ocupa a sala ou o dentista.
 */
import type { Anamnesis, Appointment, ClinicHour, Patient, Professional, Room } from '~/types/api'
import type { AppointmentForm } from '~/composables/useAppointments'
import { ApiError } from '~/composables/useApi'

interface Props {
  open: boolean
  /** Consulta em edição; null cria uma nova. */
  appointment?: Appointment | null
  /** Valores iniciais da criação. */
  preset?: AppointmentForm | null
  /** Paciente já escolhido (ficha do paciente): a criação não mostra a busca. */
  lockedPatient?: Patient | null
  rooms: Room[]
  professionals: (Professional & { color: string })[]
  /** Horário de funcionamento; marcar fora dele avisa, não bloqueia. */
  clinicHours?: ClinicHour[]
}

const props = withDefaults(defineProps<Props>(), {
  appointment: null,
  preset: null,
  lockedPatient: null,
  clinicHours: () => []
})

const emit = defineEmits<{
  'update:open': [value: boolean]
  'saved': [appointment: Appointment]
  'cancelled': [appointment: Appointment]
}>()
// `saved` também sai quando o status avança (AppointmentStatusActions), com o modal aberto.

const appointments = useAppointments()
const toast = useToast()
const auth = useAuth()
const patients = usePatients()

const form = reactive<AppointmentForm>(newAppointmentForm({ date: '', start: 0, end: 0 }))
const patient = ref<Patient | null>(null)
const fieldErrors = ref<Record<string, string>>({})
const formError = ref<string | null>(null)
const conflict = ref<Appointment | null>(null)
const isSubmitting = ref(false)
const isCancelling = ref(false)
const isQuickPatient = ref(false)
const cancelReason = ref('')
const isConfirmingClose = ref(false)
/** Destino do link ("Abrir ficha", "Abrir odontograma") que pediu a confirmação; null: fechar o modal. */
const leaveTo = ref<string | null>(null)

/** Painéis que gravam por conta própria; o modal grava o que ficou pendente neles. */
interface PendingPanel { isDirty: boolean, saveIfDirty: () => Promise<boolean> }
const visitNoteRef = ref<PendingPanel | null>(null)
const performedRef = ref<PendingPanel & { reload: () => Promise<void> } | null>(null)
const hasUnsaved = computed(() => !!(visitNoteRef.value?.isDirty || performedRef.value?.isDirty))

const isEdit = computed(() => !!props.appointment)
const isFinal = computed(() => !!props.appointment && isFinalStatus(props.appointment.status))
const title = computed(() => isEdit.value ? 'Consulta' : 'Nova consulta')
const canWriteNote = computed(() => auth.hasRole(...NOTE_ROLES))
const canRegisterSession = computed(() => auth.hasRole(...SESSION_ROLES))

const hoursWarning = computed(() => {
  const start = timeToMinutes(form.start)
  const end = timeToMinutes(form.end)
  if (isFinal.value || !isDateOnly(form.date) || start === null || end === null || end <= start) return null
  return outsideHoursWarning(props.clinicHours, form.date, start, end)
})
const shownPatientName = computed(() =>
  props.appointment?.patient_name ?? (props.lockedPatient ? patientDisplayName(props.lockedPatient) : '')
)
const roomItems = computed(() => props.rooms.map(r => ({ label: r.name, value: r.id })))
const patientPath = computed(() => props.appointment ? `/patients/${props.appointment.patient_id}` : '')

/**
 * Alerta clínico do paciente da consulta (ou do escolhido na nova consulta):
 * undefined enquanto carrega ou sem paciente, null sem anamnese (JBK-164).
 */
const alertPatientId = computed(() => props.appointment?.patient_id ?? patient.value?.id ?? null)
const anamnesis = ref<Anamnesis | null | undefined>(undefined)
watch([() => props.open, alertPatientId], async ([isOpen, id]) => {
  anamnesis.value = undefined
  if (!isOpen || !id) return
  try {
    const a = await patients.getAnamnesis(id)
    if (alertPatientId.value === id) anamnesis.value = a
  } catch {
    // Sem o alerta a consulta continua utilizável; o useApi já avisou.
  }
}, { immediate: true })
const odontogramPath = computed(() =>
  props.appointment ? `${patientPath.value}?tab=odontogram&appointment=${props.appointment.id}` : ''
)

/**
 * Consulta existente mostra a agenda resumida numa faixa e os campos só ao
 * remarcar, para o prontuário ficar no topo durante o atendimento (JBK-161).
 * Agendada ou confirmada abre com os campos; da chegada em diante, recolhida.
 * Finalizada não muda de agenda: recolhida e sem o botão.
 */
const isEditingSchedule = ref(false)
const showScheduleFields = computed(() => !isEdit.value || isEditingSchedule.value)
const summaryRoom = computed(() => props.rooms.find(r => r.id === form.roomId))
const summaryDentist = computed(() =>
  props.professionals.find(p => p.id === form.dentistId)?.name ?? props.appointment?.dentist_name ?? ''
)

function resetScheduleEditing() {
  const status = props.appointment?.status
  isEditingSchedule.value = status === 'scheduled' || status === 'confirmed'
}

// Avançar o status com o modal aberto (ex.: chegada) recolhe a agenda.
watch(() => props.appointment?.status, resetScheduleEditing)

// Erro de validação ou conflito de horário abre os campos para corrigir.
watch([fieldErrors, conflict], ([errors, busy]) => {
  if (busy || Object.keys(errors).length) isEditingSchedule.value = true
})

watch(() => props.open, (isOpen) => {
  if (!isOpen) return
  const a = props.appointment
  resetScheduleEditing()
  Object.assign(form, a ? appointmentToForm(a) : props.preset ?? newAppointmentForm({ date: '', start: 0, end: 0 }))
  patient.value = a ? null : props.lockedPatient
  fieldErrors.value = {}
  formError.value = null
  conflict.value = null
  isCancelling.value = false
  isQuickPatient.value = false
  cancelReason.value = ''
  isConfirmingClose.value = false
}, { immediate: true })

watch(patient, (p) => {
  if (!isEdit.value) form.patientId = p?.id ?? ''
})

function onPatientCreated(created: Patient) {
  patient.value = created
  isQuickPatient.value = false
}

function close() {
  isConfirmingClose.value = false
  emit('update:open', false)
}

/** Abre a confirmação; `leaveTo` só é lido enquanto ela está aberta, por isso não precisa ser limpo. */
function confirmUnsaved(to: string | null) {
  isCancelling.value = false
  leaveTo.value = to
  isConfirmingClose.value = true
}

/** Fechar (X, "Fechar", Esc, fora do modal): com nota ou procedimentos não salvos, pede confirmação. */
function requestClose() {
  if (hasUnsaved.value) confirmUnsaved(null)
  else close()
}

/**
 * "Abrir ficha" e "Abrir odontograma" são links reais. Com pendência, o
 * clique normal pede a mesma confirmação do fechar, mas sai para `to`;
 * clique do meio ou com Ctrl/Cmd/Shift abre outra aba e a consulta fica aqui.
 */
function onLeaveClick(e: MouseEvent, to: string) {
  if (!hasUnsaved.value || e.button !== 0 || e.ctrlKey || e.metaKey || e.shiftKey || e.altKey) return
  e.preventDefault()
  confirmUnsaved(to)
}

/**
 * Sai pelo link sem emitir o fechar, como o link sem pendência: a navegação
 * desmonta a agenda e o modal. Fechar faria a agenda reescrever a query
 * (tirar `?appointment`), o que cancela ou estraga a navegação para a ficha.
 */
async function leave(to: string) {
  isConfirmingClose.value = false
  await navigateTo(to)
}

async function discard() {
  if (leaveTo.value) await leave(leaveTo.value)
  else close()
}

function onModalOpen(value: boolean) {
  if (value) emit('update:open', true)
  else requestClose()
}

/**
 * Grava nota e procedimentos pendentes, em paralelo. false quando um deles
 * falha: o erro aparece no painel e o modal não fecha nem avança.
 */
async function savePanels(): Promise<boolean> {
  const results = await Promise.all([
    visitNoteRef.value?.saveIfDirty() ?? true,
    performedRef.value?.saveIfDirty() ?? true
  ])
  if (results.every(Boolean)) return true
  formError.value = 'Não foi possível salvar a nota da visita ou os procedimentos. Confira o erro no painel.'
  return false
}

async function beforeComplete(): Promise<boolean> {
  formError.value = null
  conflict.value = null
  return await savePanels()
}

function showError(err: unknown, fallback: string) {
  if (!(err instanceof ApiError)) {
    // Falha fora da API (bug): avisa o usuário e deixa o erro chegar ao log.
    toast.add({ title: 'Erro', description: fallback, color: 'error' })
    throw err
  }
  conflict.value = scheduleConflict(err)
  fieldErrors.value = err.fields
  // 403/5xx/rede já viram aviso no useApi; aqui fica o que é do formulário.
  if (!Object.keys(err.fields).length) formError.value = err.message
}

/** Resultado de persist(): a consulta gravada, ou null quando só os painéis foram gravados. */
interface Persisted { saved: Appointment | null }

/**
 * Grava nota e procedimentos pendentes e, se a consulta não está finalizada,
 * a agenda; mostra um aviso só (os painéis gravam sem aviso próprio). null
 * quando algo falhou: o erro fica na tela e o modal não fecha.
 */
async function persist(): Promise<Persisted | null> {
  formError.value = null
  conflict.value = null
  if (!isFinal.value) {
    fieldErrors.value = appointmentFormErrors(form)
    if (Object.keys(fieldErrors.value).length) return null
  }
  isSubmitting.value = true
  try {
    if (!await savePanels()) return null
    if (isFinal.value) {
      toast.add({ title: 'Alterações salvas', color: 'success' })
      return { saved: null }
    }
    const saved = props.appointment
      ? await appointments.update(props.appointment.id, formToSchedule(form))
      : await appointments.create(formToAppointmentInput(form))
    toast.add({ title: isEdit.value ? 'Consulta atualizada' : 'Consulta agendada', color: 'success' })
    return { saved }
  } catch (err) {
    showError(err, 'Não foi possível salvar a consulta.')
    return null
  } finally {
    isSubmitting.value = false
  }
}

function finish({ saved }: Persisted) {
  close()
  if (saved) emit('saved', saved)
}

async function save() {
  const done = await persist()
  if (done) finish(done)
}

/** "Salvar e fechar" / "Salvar e sair" da confirmação: consulta finalizada não regrava a agenda, só os painéis. */
async function saveAndClose() {
  const to = leaveTo.value
  const done = await persist()
  if (!done) return
  if (!to) return finish(done)
  if (done.saved) emit('saved', done.saved)
  await leave(to)
}

async function confirmCancel() {
  const a = props.appointment
  if (!a) return
  formError.value = null
  conflict.value = null
  isSubmitting.value = true
  try {
    const cancelled = await appointments.cancel(a.id, cancelReason.value)
    toast.add({ title: 'Consulta cancelada', color: 'success' })
    close()
    emit('cancelled', cancelled)
  } catch (err) {
    showError(err, 'Não foi possível cancelar a consulta.')
  } finally {
    isSubmitting.value = false
  }
}
</script>

<template>
  <UModal
    :open="open"
    :title="title"
    @update:open="onModalOpen"
  >
    <template #content>
      <UCard :ui="{ root: 'w-full max-w-2xl', body: 'overflow-visible' }">
        <template #header>
          <div class="flex items-start justify-between gap-3">
            <div class="min-w-0">
              <h2 class="text-h1 text-default">
                {{ title }}
              </h2>
              <div
                v-if="appointment"
                class="mt-1 flex items-center gap-2 flex-wrap"
              >
                <UBadge
                  color="neutral"
                  variant="subtle"
                  size="sm"
                  :icon="STATUS_ICON[appointment.status]"
                >
                  {{ STATUS_LABEL[appointment.status] }}
                </UBadge>
                <AppointmentSignature :appointment="appointment" />
              </div>
              <AppointmentStatusActions
                v-if="appointment"
                class="mt-3"
                :appointment="appointment"
                :before-complete="beforeComplete"
                @changed="emit('saved', $event)"
              />
            </div>
            <UButton
              variant="ghost"
              color="neutral"
              icon="i-lucide-x"
              size="sm"
              aria-label="Fechar"
              @click="requestClose"
            />
          </div>
        </template>

        <form
          id="appointment-form"
          class="space-y-6 max-h-[65vh] overflow-y-auto pr-1"
          novalidate
          @submit.prevent="save"
        >
          <UAlert
            v-if="conflict"
            color="error"
            variant="soft"
            icon="i-lucide-triangle-alert"
            :title="formError ?? 'Horário indisponível'"
            :description="`Ocupado por: ${conflictSummary(conflict)}`"
            data-testid="schedule-conflict"
          />
          <UAlert
            v-else-if="formError"
            color="error"
            variant="soft"
            icon="i-lucide-alert-circle"
            :description="formError"
          />
          <UAlert
            v-if="hoursWarning"
            color="warning"
            variant="soft"
            icon="i-lucide-clock-alert"
            :description="hoursWarning"
            data-testid="outside-hours"
          />
          <UAlert
            v-if="isFinal"
            color="neutral"
            variant="soft"
            icon="i-lucide-lock"
            description="Consulta concluída, cancelada ou com falta não pode ser alterada."
          />

          <section class="space-y-3">
            <h3 class="text-caption uppercase tracking-wide text-subtle">
              Paciente
            </h3>
            <div
              v-if="!appointment && !lockedPatient"
              class="space-y-2"
            >
              <UFormField
                label="Paciente"
                name="patient_id"
                required
                :error="fieldErrors.patient_id"
              >
                <PatientSearch
                  v-if="!isQuickPatient"
                  v-model="patient"
                />
                <QuickPatientForm
                  v-else
                  @created="onPatientCreated"
                  @cancel="isQuickPatient = false"
                />
              </UFormField>
              <UButton
                v-if="!isQuickPatient"
                variant="link"
                color="primary"
                size="xs"
                icon="i-lucide-user-plus"
                @click="isQuickPatient = true"
              >
                Cadastrar novo paciente
              </UButton>
            </div>
            <div
              v-else
              class="flex flex-wrap items-center justify-between gap-x-3 gap-y-2"
            >
              <div class="flex items-center gap-3 min-w-0">
                <UAvatar
                  :text="patientInitials(shownPatientName)"
                  size="sm"
                />
                <span class="text-ui text-default truncate">{{ shownPatientName }}</span>
              </div>
              <div
                v-if="appointment"
                class="flex flex-wrap items-center gap-2"
              >
                <UButton
                  :to="patientPath"
                  variant="ghost"
                  color="primary"
                  size="xs"
                  icon="i-lucide-external-link"
                  data-testid="open-patient"
                  @click="onLeaveClick($event, patientPath)"
                >
                  Abrir ficha
                </UButton>
                <UButton
                  v-if="canWriteNote"
                  :to="odontogramPath"
                  variant="soft"
                  color="primary"
                  size="xs"
                  icon="i-lucide-smile"
                  data-testid="open-odontogram"
                  @click="onLeaveClick($event, odontogramPath)"
                >
                  Abrir odontograma
                </UButton>
              </div>
            </div>

            <PatientAlertsBanner
              v-if="alertPatientId"
              :anamnesis="anamnesis"
              compact
              :to="appointment ? patientPath : undefined"
              :no-link="!appointment"
              @link-click="onLeaveClick($event, patientPath)"
            />

            <div
              v-if="appointment"
              class="flex flex-wrap sm:flex-nowrap items-start justify-between gap-x-3 gap-y-1 rounded-token-md bg-surface-muted px-3 py-2"
              data-testid="schedule-summary"
            >
              <dl class="flex sm:flex-1 flex-wrap items-center gap-x-4 gap-y-1 text-ui text-default min-w-0">
                <div class="flex items-center gap-1.5">
                  <dt class="sr-only">
                    Data e horário
                  </dt>
                  <UIcon
                    name="i-lucide-calendar"
                    class="text-subtle shrink-0"
                    aria-hidden="true"
                  />
                  <dd class="tnum">
                    {{ formatDate(form.date) }} · {{ form.start }} – {{ form.end }}
                  </dd>
                </div>
                <div
                  v-if="summaryRoom"
                  class="flex items-center gap-1.5"
                >
                  <dt class="sr-only">
                    Sala
                  </dt>
                  <span
                    class="w-2.5 h-2.5 rounded-full shrink-0"
                    :style="{ backgroundColor: summaryRoom.color }"
                    aria-hidden="true"
                  />
                  <dd>{{ summaryRoom.name }}</dd>
                </div>
                <div class="flex items-center gap-1.5">
                  <dt class="sr-only">
                    Dentista
                  </dt>
                  <UIcon
                    name="i-lucide-stethoscope"
                    class="text-subtle shrink-0"
                    aria-hidden="true"
                  />
                  <dd>{{ summaryDentist }}</dd>
                </div>
                <div
                  v-if="form.reason"
                  class="flex items-center gap-1.5 basis-full min-w-0"
                >
                  <dt class="sr-only">
                    Motivo
                  </dt>
                  <dd class="text-subtle truncate">
                    {{ form.reason }}
                  </dd>
                </div>
              </dl>
              <UButton
                v-if="!isFinal"
                variant="link"
                color="primary"
                size="xs"
                icon="i-lucide-calendar-cog"
                :trailing-icon="isEditingSchedule ? 'i-lucide-chevron-up' : 'i-lucide-chevron-down'"
                :aria-expanded="isEditingSchedule"
                aria-controls="schedule-fields"
                data-testid="toggle-schedule"
                @click="isEditingSchedule = !isEditingSchedule"
              >
                Remarcar / Editar dados
              </UButton>
            </div>
          </section>

          <div
            v-if="showScheduleFields"
            id="schedule-fields"
            class="space-y-6"
            data-testid="schedule-fields"
          >
            <section class="space-y-3">
              <h3 class="text-caption uppercase tracking-wide text-subtle">
                Quando
              </h3>
              <div class="grid grid-cols-1 sm:grid-cols-3 gap-4">
                <UFormField
                  label="Data"
                  name="date"
                  required
                  :error="fieldErrors.date"
                >
                  <UInput
                    v-model="form.date"
                    type="date"
                    class="w-full"
                  />
                </UFormField>
                <UFormField
                  label="Início"
                  name="starts_at"
                  required
                  :error="fieldErrors.starts_at"
                >
                  <UInput
                    v-model="form.start"
                    type="time"
                    step="900"
                    class="w-full"
                  />
                </UFormField>
                <UFormField
                  label="Término"
                  name="ends_at"
                  required
                  :error="fieldErrors.ends_at"
                >
                  <UInput
                    v-model="form.end"
                    type="time"
                    step="900"
                    class="w-full"
                  />
                </UFormField>
              </div>
            </section>

            <section class="space-y-3">
              <h3 class="text-caption uppercase tracking-wide text-subtle">
                Sala e dentista
              </h3>
              <UFormField
                label="Sala"
                name="room_id"
                required
                :error="fieldErrors.room_id"
              >
                <USelect
                  v-model="form.roomId"
                  :items="roomItems"
                  placeholder="Escolha a sala"
                  icon="i-lucide-door-open"
                  class="w-full"
                />
              </UFormField>
              <UFormField
                label="Dentista"
                name="dentist_id"
                required
                :error="fieldErrors.dentist_id"
              >
                <div class="flex flex-wrap gap-2">
                  <button
                    v-for="p in professionals"
                    :key="p.id"
                    type="button"
                    class="inline-flex items-center gap-2 px-3 py-1.5 rounded-token-md text-ui border transition-colors disabled:opacity-60"
                    :class="form.dentistId === p.id
                      ? 'border-[var(--color-primary)] bg-[var(--color-primary-soft)] text-[var(--color-primary-soft-text)]'
                      : 'border-default text-default hover:bg-surface-muted'"
                    :aria-pressed="form.dentistId === p.id"
                    @click="form.dentistId = p.id"
                  >
                    <span
                      class="w-2.5 h-2.5 rounded-full shrink-0"
                      :style="{ backgroundColor: p.color }"
                      aria-hidden="true"
                    />
                    {{ p.name }}
                  </button>
                </div>
              </UFormField>
            </section>

            <section class="space-y-3">
              <UFormField
                label="Motivo"
                name="reason"
                hint="Opcional"
                :error="fieldErrors.reason"
              >
                <UTextarea
                  v-model="form.reason"
                  :rows="2"
                  :maxlength="500"
                  placeholder="Ex.: avaliação, limpeza, retorno"
                  class="w-full"
                />
              </UFormField>
            </section>
          </div>

          <VisitNotePanel
            v-if="appointment && canWriteNote"
            ref="visitNoteRef"
            :appointment-id="appointment.id"
          />

          <PlanSessionPanel
            v-if="appointment && canRegisterSession"
            :appointment="appointment"
            @changed="performedRef?.reload()"
          />

          <PerformedProceduresPanel
            v-if="appointment"
            ref="performedRef"
            :appointment="appointment"
          />

          <section
            v-if="isCancelling"
            class="space-y-3 rounded-token-md border border-[var(--color-danger-accent)] bg-[var(--color-danger-soft)] p-3"
          >
            <p class="text-ui text-[var(--color-danger-text)]">
              Cancelar a consulta libera o horário. Esta ação não pode ser desfeita.
            </p>
            <UFormField
              label="Motivo do cancelamento"
              name="cancel_reason"
              hint="Opcional"
            >
              <UTextarea
                v-model="cancelReason"
                :rows="2"
                :maxlength="500"
                class="w-full"
              />
            </UFormField>
          </section>
        </form>

        <template #footer>
          <div
            v-if="isConfirmingClose"
            class="space-y-3"
            data-testid="unsaved-confirm"
          >
            <UAlert
              color="warning"
              variant="soft"
              icon="i-lucide-triangle-alert"
              title="Alterações não salvas"
              :description="`A nota da visita ou os procedimentos realizados têm alterações que ainda não foram salvas. Ao ${leaveTo ? 'sair' : 'fechar'}, elas são perdidas.`"
            />
            <div class="flex flex-col-reverse gap-3 sm:flex-row sm:justify-end">
              <UButton
                variant="ghost"
                color="neutral"
                data-testid="unsaved-discard"
                @click="discard"
              >
                {{ leaveTo ? 'Descartar e sair' : 'Descartar e fechar' }}
              </UButton>
              <UButton
                variant="outline"
                color="neutral"
                data-testid="unsaved-keep"
                @click="isConfirmingClose = false"
              >
                Continuar editando
              </UButton>
              <UButton
                color="primary"
                icon="i-lucide-save"
                :loading="isSubmitting"
                data-testid="unsaved-save"
                @click="saveAndClose"
              >
                {{ leaveTo ? 'Salvar e sair' : 'Salvar e fechar' }}
              </UButton>
            </div>
          </div>
          <div
            v-else
            class="flex flex-col-reverse gap-3 sm:flex-row sm:items-center sm:justify-between"
          >
            <div>
              <template v-if="appointment && !isFinal">
                <UButton
                  v-if="!isCancelling"
                  variant="outline"
                  color="error"
                  icon="i-lucide-calendar-x"
                  @click="isCancelling = true"
                >
                  Cancelar consulta
                </UButton>
                <div
                  v-else
                  class="flex gap-2"
                >
                  <UButton
                    color="error"
                    icon="i-lucide-calendar-x"
                    :loading="isSubmitting"
                    @click="confirmCancel"
                  >
                    Confirmar cancelamento
                  </UButton>
                  <UButton
                    variant="ghost"
                    color="neutral"
                    @click="isCancelling = false"
                  >
                    Voltar
                  </UButton>
                </div>
              </template>
            </div>
            <div class="flex justify-end gap-3">
              <UButton
                variant="outline"
                color="neutral"
                @click="requestClose"
              >
                Fechar
              </UButton>
              <UButton
                v-if="!isFinal && !isCancelling"
                type="submit"
                form="appointment-form"
                color="primary"
                icon="i-lucide-calendar-check"
                :loading="isSubmitting"
              >
                Salvar
              </UButton>
            </div>
          </div>
        </template>
      </UCard>
    </template>
  </UModal>
</template>
