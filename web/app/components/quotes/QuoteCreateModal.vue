<script setup lang="ts">
/**
 * Cria o orçamento em rascunho e abre o editor. Com `patient` (ficha do
 * paciente) o paciente já vem escolhido; sem ele, busca-se um. O dentista
 * padrão é o próprio usuário, se for dentista.
 */
import type { Patient, Professional, Quote } from '~/types/api'
import { ApiError } from '~/composables/useApi'

interface Props {
  open: boolean
  patient?: Pick<Patient, 'id' | 'full_name' | 'social_name'> | null
}

const props = withDefaults(defineProps<Props>(), { patient: null })

const emit = defineEmits<{
  'update:open': [value: boolean]
  'created': [quote: Quote]
}>()

const quotes = useQuotes()
const appointments = useAppointments()
const { user } = useAuth()
const toast = useToast()

const { data: professionals } = await useAsyncData(
  'quotes:professionals',
  () => appointments.professionals(),
  { default: (): Professional[] => [] }
)
const dentistItems = computed(() => professionals.value.map(p => ({ value: p.id, label: p.name })))

const picked = ref<Patient | null>(null)
const dentistId = ref('')
const errors = ref<Record<string, string>>({})
const formError = ref<string | null>(null)
const isSubmitting = ref(false)

const patientId = computed(() => props.patient?.id ?? picked.value?.id ?? '')

watch(() => props.open, (isOpen) => {
  if (!isOpen) return
  picked.value = null
  errors.value = {}
  formError.value = null
  const me = user.value?.id
  dentistId.value = professionals.value.some(p => p.id === me) ? me! : ''
}, { immediate: true })

function close() {
  emit('update:open', false)
}

async function create() {
  errors.value = {}
  if (!patientId.value) errors.value.patient_id = 'Escolha o paciente'
  if (!dentistId.value) errors.value.dentist_id = 'Campo obrigatório'
  if (Object.keys(errors.value).length) return
  isSubmitting.value = true
  formError.value = null
  try {
    const created = await quotes.create({
      patient_id: patientId.value, dentist_id: dentistId.value,
      valid_until: null, notes: null, discount_cents: 0, items: []
    })
    close()
    emit('created', created)
  } catch (err) {
    if (!(err instanceof ApiError)) {
      toast.add({ title: 'Erro', description: 'Não foi possível criar o orçamento.', color: 'error' })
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
    title="Novo orçamento"
    @update:open="emit('update:open', $event)"
  >
    <template #content>
      <UCard :ui="{ root: 'w-full max-w-lg', body: 'overflow-visible' }">
        <template #header>
          <div class="flex items-center justify-between">
            <h2 class="text-h1 text-default">
              Novo orçamento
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
          id="quote-create-form"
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
            label="Dentista"
            name="dentist_id"
            required
            :error="errors.dentist_id"
          >
            <USelect
              v-model="dentistId"
              :items="dentistItems"
              placeholder="Selecione"
              class="w-full"
            />
          </UFormField>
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
              form="quote-create-form"
              color="primary"
              :loading="isSubmitting"
            >
              Criar orçamento
            </UButton>
          </div>
        </template>
      </UCard>
    </template>
  </UModal>
</template>
