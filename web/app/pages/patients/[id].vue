<script setup lang="ts">
/**
 * Ficha do paciente: cabeçalho fixo, dados pessoais, contato, próxima consulta
 * notas e orçamentos. "Pagamentos" é preenchido pela entrega dele.
 */
import type { Anamnesis, Patient } from '~/types/api'
import { ApiError } from '~/composables/useApi'

const route = useRoute()
const router = useRouter()
const patients = usePatients()
const toast = useToast()
const auth = useAuth()

const patientId = computed(() => String(route.params.id))

// Aba da ficha na URL (?tab=odontogram|documents), para a consulta abrir direto nela.
const TAB_OPTIONS = [
  { value: 'summary', label: 'Resumo', icon: 'i-lucide-layout-dashboard' },
  { value: 'odontogram', label: 'Odontograma', icon: 'i-lucide-smile' },
  { value: 'documents', label: 'Documentos', icon: 'i-lucide-folder-open' }
]
const tab = computed(() =>
  TAB_OPTIONS.some(o => o.value === route.query.tab) ? String(route.query.tab) : 'summary'
)
// Consulta de origem (?appointment=): as alterações do odontograma ficam
// registradas nela; trocar de aba não pode perdê-la.
const odontogramAppointment = computed(() => appointmentIdFromQuery(route.query))

function setTab(value: string) {
  router.replace({ query: patientTabQuery(route.query, value) })
}

// 404 (inclusive de outra clínica) vira null: a página mostra "não encontrado".
const { data: patient, status, error } = await useAsyncData(
  () => `patient:${patientId.value}`,
  async () => {
    try {
      return await patients.get(patientId.value)
    } catch (err) {
      if (err instanceof ApiError && err.status === 404) return null
      throw err
    }
  }
)

const notFound = computed(() => patient.value === null && !error.value)

// Anamnese: undefined enquanto carrega, null quando ainda não foi preenchida.
// Falha ao carregar não derruba a ficha (o useApi já avisou).
const anamnesis = ref<Anamnesis | null | undefined>(undefined)
const canEditAnamnesis = computed(() => auth.hasRole(...ANAMNESIS_EDIT_ROLES))
const isAnamnesisOpen = ref(false)

async function loadAnamnesis(id: string) {
  anamnesis.value = undefined
  try {
    anamnesis.value = await patients.getAnamnesis(id)
  } catch {
    anamnesis.value = undefined
  }
}

watch(() => patient.value?.id, (id) => {
  if (id) loadAnamnesis(id)
}, { immediate: true })

function onAnamnesisSaved(a: Anamnesis) {
  anamnesis.value = a
}

/** "Ver anamnese": abre o resumo e rola até o card. */
async function showAnamnesis() {
  if (tab.value !== 'summary') setTab('summary')
  await nextTick()
  document.getElementById('anamnese')?.scrollIntoView({ behavior: 'smooth', block: 'start' })
}

useSeoMeta({
  title: () => patient.value ? `${patientDisplayName(patient.value)} · OdontoLuna` : 'Paciente · OdontoLuna'
})

const age = computed(() => patientAge(patient.value?.birth_date ?? null, todayInSaoPaulo(new Date())))
const isArchived = computed(() => !!patient.value?.archived_at)

const isEditOpen = ref(false)
const isArchiveOpen = ref(false)
const isChangingStatus = ref(false)

function onSaved(p: Patient) {
  patient.value = p
}

async function setArchived(archived: boolean) {
  if (!patient.value) return
  isChangingStatus.value = true
  try {
    patient.value = archived
      ? await patients.archive(patient.value.id)
      : await patients.unarchive(patient.value.id)
    toast.add({ title: archived ? 'Paciente arquivado' : 'Paciente reativado', color: 'success' })
    isArchiveOpen.value = false
  } catch (err) {
    // 403/5xx/rede já viram aviso no useApi.
    if (err instanceof ApiError && err.status < 500 && err.status !== 403 && err.status !== 0) {
      toast.add({ title: 'Erro', description: err.message, color: 'error' })
    }
  } finally {
    isChangingStatus.value = false
  }
}

// Vindo da consulta, "Voltar" reabre a consulta na agenda.
function goBack() {
  router.push(odontogramAppointment.value ? appointmentAgendaPath(odontogramAppointment.value) : '/patients')
}
</script>

<template>
  <div class="space-y-4">
    <div
      v-if="status === 'pending' && !patient"
      class="space-y-4"
    >
      <USkeleton class="h-14 w-full" />
      <USkeleton class="h-96 w-full" />
    </div>

    <UCard v-else-if="!patient">
      <EmptyState
        :icon="notFound ? 'i-lucide-user-x' : 'i-lucide-alert-circle'"
        :title="notFound ? 'Paciente não encontrado' : 'Não foi possível carregar o paciente'"
        :description="notFound ? 'O paciente não existe ou não pertence a esta clínica.' : 'Tente novamente em instantes.'"
      >
        <template #actions>
          <UButton
            variant="soft"
            color="neutral"
            icon="i-lucide-arrow-left"
            to="/patients"
          >
            Voltar para pacientes
          </UButton>
        </template>
      </EmptyState>
    </UCard>

    <template v-else>
      <PatientStickyHeader
        :patient="patient"
        :age="age"
        :back-label="odontogramAppointment ? 'Voltar para a consulta' : 'Voltar para pacientes'"
        @back="goBack"
        @edit="isEditOpen = true"
        @archive="isArchiveOpen = true"
        @unarchive="setArchived(false)"
      />

      <PatientAlertsBanner
        :anamnesis="anamnesis"
        :can-edit="canEditAnamnesis"
        @open="showAnamnesis"
        @edit="isAnamnesisOpen = true"
      />

      <div
        v-if="isArchived"
        class="alert-surface-info rounded-token-md px-3 py-2 flex flex-wrap items-center justify-between gap-3"
        role="status"
      >
        <span class="text-body">
          Paciente arquivado em {{ formatDate(patient.archived_at) }}. Ele não aparece na lista de ativos.
        </span>
        <UButton
          variant="soft"
          color="primary"
          size="sm"
          icon="i-lucide-archive-restore"
          :loading="isChangingStatus"
          @click="setArchived(false)"
        >
          Reativar
        </UButton>
      </div>

      <SegmentedControl
        :model-value="tab"
        :options="TAB_OPTIONS"
        @update:model-value="setTab"
      />

      <PatientOdontogram
        v-if="tab === 'odontogram'"
        :patient-id="patient.id"
        :appointment-id="odontogramAppointment"
      />

      <PatientDocuments
        v-else-if="tab === 'documents'"
        :patient-id="patient.id"
      />

      <div
        v-else
        class="grid grid-cols-1 lg:grid-cols-3 gap-3 lg:gap-4 items-start"
      >
        <div class="lg:col-span-2 space-y-3 lg:space-y-4 min-w-0">
          <PersonalInfoCard
            :patient="patient"
            :age="age"
            @edit="isEditOpen = true"
          />
          <PatientAnamnesisCard
            :anamnesis="anamnesis"
            :can-edit="canEditAnamnesis"
            @edit="isAnamnesisOpen = true"
          />
          <ContactInfoCard
            :patient="patient"
            @edit="isEditOpen = true"
          />

          <div
            v-if="!isArchived"
            class="alert-surface-danger rounded-token-lg px-4 py-3 flex flex-wrap items-center justify-between gap-4"
          >
            <div class="min-w-0">
              <div class="text-ui">
                Arquivar paciente
              </div>
              <div class="text-caption">
                Sai da lista de ativos; os dados são mantidos e ele pode ser reativado.
              </div>
            </div>
            <UButton
              variant="outline"
              color="error"
              icon="i-lucide-archive"
              size="sm"
              @click="isArchiveOpen = true"
            >
              Arquivar
            </UButton>
          </div>
        </div>

        <div class="space-y-3 lg:space-y-4 min-w-0">
          <NextAppointmentCard
            :patient="patient"
            :archived="isArchived"
          />
          <PatientAppointmentsCard :patient="patient" />
          <PatientNotesCard
            v-if="auth.hasRole(...NOTE_ROLES)"
            :patient-id="patient.id"
          />
          <PatientPlansCard
            :patient="patient"
            :archived="isArchived"
          />
          <PatientQuotesCard
            :patient="patient"
            :archived="isArchived"
          />
          <PatientVisitChargesCard :patient="patient" />
          <PatientPaymentsCard :patient="patient" />
        </div>
      </div>

      <PatientAnamnesisModal
        v-if="canEditAnamnesis && anamnesis !== undefined"
        v-model:open="isAnamnesisOpen"
        :patient-id="patient.id"
        :patient-name="patientDisplayName(patient)"
        :anamnesis="anamnesis"
        @saved="onAnamnesisSaved"
      />

      <PatientFormModal
        v-model:open="isEditOpen"
        :patient="patient"
        @saved="onSaved"
      />

      <UModal
        v-model:open="isArchiveOpen"
        title="Arquivar paciente"
      >
        <template #content>
          <UCard>
            <template #header>
              <h2 class="text-h1 text-default">
                Arquivar {{ patientDisplayName(patient) }}?
              </h2>
            </template>
            <p class="text-body text-muted">
              O paciente sai da lista de ativos. Nenhum dado é apagado e você pode reativá-lo depois.
            </p>
            <template #footer>
              <div class="flex justify-end gap-3">
                <UButton
                  variant="outline"
                  color="neutral"
                  @click="isArchiveOpen = false"
                >
                  Cancelar
                </UButton>
                <UButton
                  color="error"
                  :loading="isChangingStatus"
                  @click="setArchived(true)"
                >
                  Arquivar
                </UButton>
              </div>
            </template>
          </UCard>
        </template>
      </UModal>
    </template>
  </div>
</template>
