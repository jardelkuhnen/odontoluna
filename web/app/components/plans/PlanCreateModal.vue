<script setup lang="ts">
/**
 * Cria o plano em rascunho e abre o editor. Com `patient` (ficha do
 * paciente) o paciente já vem escolhido; sem ele, busca-se um. O dentista
 * padrão é o próprio usuário, se for dentista.
 */
import type { Patient, Professional, TreatmentPlan } from '~/types/api'
import { ApiError } from '~/composables/useApi'

interface Props {
  open: boolean
  patient?: Pick<Patient, 'id' | 'full_name' | 'social_name'> | null
}

const props = withDefaults(defineProps<Props>(), { patient: null })

const emit = defineEmits<{
  'update:open': [value: boolean]
  'created': [plan: TreatmentPlan]
}>()

const plans = useTreatmentPlans()
const appointments = useAppointments()
const { user } = useAuth()
const toast = useToast()

const { data: professionals } = await useAsyncData(
  'plans:professionals',
  () => appointments.professionals(),
  { default: (): Professional[] => [] }
)
const dentistItems = computed(() => professionals.value.map(p => ({ value: p.id, label: p.name })))

const picked = ref<Patient | null>(null)
const form = reactive<PlanForm>(emptyPlanForm())
const errors = ref<Record<string, string>>({})
const formError = ref<string | null>(null)
const isSubmitting = ref(false)

watch(() => props.open, (isOpen) => {
  if (!isOpen) return
  picked.value = null
  Object.assign(form, emptyPlanForm())
  errors.value = {}
  formError.value = null
  const me = user.value?.id
  form.dentist_id = professionals.value.some(p => p.id === me) ? me! : ''
}, { immediate: true })

function close() {
  emit('update:open', false)
}

async function create() {
  form.patient_id = props.patient?.id ?? picked.value?.id ?? ''
  errors.value = planFormErrors(form)
  if (Object.keys(errors.value).length) return
  isSubmitting.value = true
  formError.value = null
  try {
    const created = await plans.create({ ...formToPlanInput(form), items: [] })
    close()
    emit('created', created)
  } catch (err) {
    if (!(err instanceof ApiError)) {
      toast.add({ title: 'Erro', description: 'Não foi possível criar o plano.', color: 'error' })
      throw err
    }
    errors.value = err.fields
    if (!Object.keys(err.fields).length) formError.value = err.message
  } finally {
    isSubmitting.value = false
  }
}
</script>

<template>
  <UModal
    :open="open"
    title="Novo plano de tratamento"
    @update:open="emit('update:open', $event)"
  >
    <template #content>
      <UCard :ui="{ root: 'w-full max-w-lg', body: 'overflow-visible' }">
        <template #header>
          <div class="flex items-center justify-between">
            <h2 class="text-h1 text-default">
              Novo plano de tratamento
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
          id="plan-create-form"
          class="space-y-4"
          novalidate
          @submit.prevent="create"
        >
          <UAlert
            v-if="formError"
            color="error"
            variant="soft"
            icon="i-lucide-alert-circle"
            :description="formError"
          />

          <UFormField
            label="Paciente"
            name="patient_id"
            required
            :error="errors.patient_id"
          >
            <p
              v-if="patient"
              class="text-ui text-default"
            >
              {{ patientDisplayName(patient) }}
            </p>
            <PatientSearch
              v-else
              v-model="picked"
              placeholder="Buscar paciente"
            />
          </UFormField>

          <UFormField
            label="Título"
            name="title"
            required
            :error="errors.title"
          >
            <UInput
              v-model="form.title"
              maxlength="200"
              placeholder="Ex.: Aparelho fixo"
              autocomplete="off"
              class="w-full"
              data-testid="plan-title"
            />
          </UFormField>

          <div class="grid grid-cols-1 sm:grid-cols-2 gap-4">
            <UFormField
              label="Tipo"
              name="kind"
              :error="errors.kind"
            >
              <USelect
                v-model="form.kind"
                :items="PLAN_KIND_OPTIONS"
                class="w-full"
              />
            </UFormField>
            <UFormField
              label="Dentista"
              name="dentist_id"
              required
              :error="errors.dentist_id"
            >
              <USelect
                v-model="form.dentist_id"
                :items="dentistItems"
                placeholder="Selecione"
                class="w-full"
              />
            </UFormField>
            <UFormField
              label="Dias entre manutenções"
              name="maintenance_interval_days"
              :error="errors.maintenance_interval_days"
            >
              <UInput
                v-model.number="form.maintenance_interval_days"
                type="number"
                min="1"
                :max="MAX_INTERVAL_DAYS"
                class="w-full"
              />
            </UFormField>
          </div>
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
              form="plan-create-form"
              color="primary"
              :loading="isSubmitting"
              data-testid="create-plan"
            >
              Criar plano
            </UButton>
          </div>
        </template>
      </UCard>
    </template>
  </UModal>
</template>
