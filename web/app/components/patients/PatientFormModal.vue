<script setup lang="ts">
/**
 * Cadastro e edição do paciente num só formulário. Sem `patient`, cria;
 * com `patient`, edita. Erros de validação da API aparecem nos campos.
 */
import type { Patient } from '~/types/api'
import { ApiError } from '~/composables/useApi'

interface Props {
  open: boolean
  /** Paciente em edição; null cria um novo. */
  patient?: Patient | null
}

const props = withDefaults(defineProps<Props>(), {
  patient: null
})

const emit = defineEmits<{
  'update:open': [value: boolean]
  'saved': [patient: Patient]
}>()

const patients = usePatients()
const toast = useToast()

const form = reactive(emptyPatientForm())
const fieldErrors = ref<Record<string, string>>({})
const formError = ref<string | null>(null)
const isSubmitting = ref(false)

const isEdit = computed(() => !!props.patient)
const title = computed(() => isEdit.value ? 'Editar paciente' : 'Novo paciente')
const maxBirthDate = computed(() => todayInSaoPaulo(new Date()))
const formAge = computed(() => patientAge(form.birth_date || null, maxBirthDate.value))
// Menor de 18: o responsável legal é obrigatório (a API devolve 422 sem ele).
const isMinorForm = computed(() => isMinor(form.birth_date || null, maxBirthDate.value))

// Reka (USelect) não aceita item com valor vazio: "não informado" usa um marcador.
const NONE = 'none'
const NONE_REL = 'none'
const relationshipItems = [{ label: 'Selecione', value: NONE_REL }, ...GUARDIAN_RELATIONSHIPS.map(r => ({ label: r, value: r }))]
const sexItems = [
  { label: 'Não informado', value: NONE },
  ...Object.entries(SEX_LABEL).map(([value, label]) => ({ label, value }))
]
const ufItems = [{ label: '—', value: NONE }, ...UF_OPTIONS.map(uf => ({ label: uf, value: uf }))]
const sex = computed({
  get: () => form.sex || NONE,
  set: (v: string) => { form.sex = v === NONE ? '' : v }
})
const state = computed({
  get: () => form.state || NONE,
  set: (v: string) => { form.state = v === NONE ? '' : v }
})
const relationship = computed({
  get: () => form.guardian_relationship || NONE_REL,
  set: (v: string) => { form.guardian_relationship = v === NONE_REL ? '' : v }
})

watch(() => props.open, (isOpen) => {
  if (!isOpen) return
  Object.assign(form, props.patient ? patientToForm(props.patient) : emptyPatientForm())
  fieldErrors.value = {}
  formError.value = null
}, { immediate: true })

function close() {
  emit('update:open', false)
}

async function save() {
  if (!form.full_name.trim()) {
    fieldErrors.value = { full_name: 'Campo obrigatório' }
    return
  }
  isSubmitting.value = true
  fieldErrors.value = {}
  formError.value = null
  try {
    const input = formToPatientInput(form)
    const saved = props.patient
      ? await patients.update(props.patient.id, input)
      : await patients.create(input)
    toast.add({
      title: isEdit.value ? 'Paciente atualizado' : 'Paciente cadastrado',
      color: 'success'
    })
    close()
    emit('saved', saved)
  } catch (err) {
    if (!(err instanceof ApiError)) {
      // Falha fora da API (bug): avisa o usuário e deixa o erro chegar ao log.
      toast.add({ title: 'Erro', description: 'Não foi possível salvar o paciente.', color: 'error' })
      throw err
    }
    fieldErrors.value = err.fields
    // 403/5xx/rede já viram aviso no useApi; aqui fica o que é do formulário.
    if (!Object.keys(err.fields).length) formError.value = err.message
  } finally {
    isSubmitting.value = false
  }
}
</script>

<template>
  <UModal
    :open="open"
    :title="title"
    @update:open="emit('update:open', $event)"
  >
    <template #content>
      <UCard :ui="{ root: 'w-full max-w-2xl', body: 'overflow-visible' }">
        <template #header>
          <div class="flex items-center justify-between">
            <h2 class="text-h1 text-default">
              {{ title }}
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
          id="patient-form"
          class="space-y-6 max-h-[65vh] overflow-y-auto pr-1"
          novalidate
          @submit.prevent="save"
        >
          <UAlert
            v-if="formError"
            color="error"
            variant="soft"
            icon="i-lucide-alert-circle"
            :description="formError"
          />

          <section class="space-y-4">
            <h3 class="text-caption uppercase tracking-wide text-subtle">
              Identificação
            </h3>
            <div class="grid grid-cols-1 md:grid-cols-2 gap-4">
              <UFormField
                label="Nome completo"
                name="full_name"
                required
                :error="fieldErrors.full_name"
                class="md:col-span-2"
              >
                <UInput
                  v-model="form.full_name"
                  autocomplete="off"
                  class="w-full"
                />
              </UFormField>
              <UFormField
                label="Nome social"
                name="social_name"
                hint="Opcional"
                :error="fieldErrors.social_name"
                class="md:col-span-2"
              >
                <UInput
                  v-model="form.social_name"
                  autocomplete="off"
                  class="w-full"
                />
              </UFormField>
              <UFormField
                label="CPF"
                name="cpf"
                :error="fieldErrors.cpf"
              >
                <UInput
                  v-model="form.cpf"
                  inputmode="numeric"
                  placeholder="000.000.000-00"
                  maxlength="14"
                  class="w-full tnum"
                />
              </UFormField>
              <UFormField
                label="Data de nascimento"
                name="birth_date"
                :error="fieldErrors.birth_date"
              >
                <UInput
                  v-model="form.birth_date"
                  type="date"
                  min="1900-01-01"
                  :max="maxBirthDate"
                  class="w-full tnum"
                />
                <template
                  v-if="formAge !== null"
                  #help
                >
                  <span
                    class="tnum"
                    data-testid="form-age"
                  >{{ formAge }} {{ formAge === 1 ? 'ano' : 'anos' }}<template v-if="isMinorForm"> · menor de idade</template></span>
                </template>
              </UFormField>
              <UFormField
                label="Sexo"
                name="sex"
                :error="fieldErrors.sex"
              >
                <USelect
                  v-model="sex"
                  :items="sexItems"
                  class="w-full"
                />
              </UFormField>
            </div>
          </section>

          <section class="space-y-4">
            <h3 class="text-caption uppercase tracking-wide text-subtle">
              Contato
            </h3>
            <div class="grid grid-cols-1 md:grid-cols-2 gap-4">
              <UFormField
                label="Telefone"
                name="phone"
                :error="fieldErrors.phone"
              >
                <UInput
                  v-model="form.phone"
                  type="tel"
                  placeholder="(00) 00000-0000"
                  class="w-full tnum"
                />
              </UFormField>
              <UFormField
                label="WhatsApp"
                name="whatsapp"
                :error="fieldErrors.whatsapp"
              >
                <UInput
                  v-model="form.whatsapp"
                  type="tel"
                  placeholder="(00) 00000-0000"
                  class="w-full tnum"
                />
              </UFormField>
              <UFormField
                label="E-mail"
                name="email"
                :error="fieldErrors.email"
                class="md:col-span-2"
              >
                <UInput
                  v-model="form.email"
                  type="email"
                  class="w-full"
                />
              </UFormField>
            </div>
          </section>

          <section
            class="space-y-4"
            :class="isMinorForm ? 'alert-surface-warning rounded-token-md p-4' : ''"
            aria-labelledby="guardian-form-title"
            data-testid="guardian-form"
          >
            <h3
              id="guardian-form-title"
              class="flex items-center gap-1.5 text-caption uppercase tracking-wide"
              :class="isMinorForm ? '' : 'text-subtle'"
            >
              <UIcon
                name="i-lucide-users"
                class="w-3.5 h-3.5"
                aria-hidden="true"
              />
              Responsável legal
            </h3>
            <p
              v-if="isMinorForm"
              class="text-ui"
              data-testid="guardian-required"
            >
              Paciente menor de 18 anos: informe o nome e o CPF ou o telefone do responsável.
            </p>
            <p
              v-else
              class="text-caption text-muted"
            >
              Opcional para maiores de idade (ex.: paciente tutelado).
            </p>
            <div class="grid grid-cols-1 md:grid-cols-2 gap-4 text-default">
              <UFormField
                label="Nome do responsável"
                name="guardian_name"
                :required="isMinorForm"
                :error="fieldErrors.guardian_name"
              >
                <UInput
                  v-model="form.guardian_name"
                  autocomplete="off"
                  class="w-full"
                />
              </UFormField>
              <UFormField
                label="Parentesco"
                name="guardian_relationship"
                :error="fieldErrors.guardian_relationship"
              >
                <USelect
                  v-model="relationship"
                  :items="relationshipItems"
                  class="w-full"
                />
              </UFormField>
              <UFormField
                label="CPF do responsável"
                name="guardian_cpf"
                :error="fieldErrors.guardian_cpf"
              >
                <UInput
                  v-model="form.guardian_cpf"
                  inputmode="numeric"
                  placeholder="000.000.000-00"
                  maxlength="14"
                  class="w-full tnum"
                />
              </UFormField>
              <UFormField
                label="Telefone do responsável"
                name="guardian_phone"
                :error="fieldErrors.guardian_phone"
              >
                <UInput
                  v-model="form.guardian_phone"
                  type="tel"
                  placeholder="(00) 00000-0000"
                  class="w-full tnum"
                />
              </UFormField>
            </div>
          </section>

          <section class="space-y-4">
            <h3 class="flex items-center gap-1.5 text-caption uppercase tracking-wide text-subtle">
              <UIcon
                name="i-lucide-circle-alert"
                class="w-3.5 h-3.5"
                aria-hidden="true"
              />
              Contato de emergência
            </h3>
            <div class="grid grid-cols-1 md:grid-cols-2 gap-4">
              <UFormField
                label="Nome"
                name="emergency_contact_name"
                :error="fieldErrors.emergency_contact_name"
              >
                <UInput
                  v-model="form.emergency_contact_name"
                  autocomplete="off"
                  placeholder="Ex.: Rafael Ribeiro (marido)"
                  class="w-full"
                />
              </UFormField>
              <UFormField
                label="Telefone"
                name="emergency_contact_phone"
                :error="fieldErrors.emergency_contact_phone"
              >
                <UInput
                  v-model="form.emergency_contact_phone"
                  type="tel"
                  placeholder="(00) 00000-0000"
                  class="w-full tnum"
                />
              </UFormField>
            </div>
          </section>

          <section class="space-y-4">
            <h3 class="text-caption uppercase tracking-wide text-subtle">
              Endereço
            </h3>
            <div class="grid grid-cols-1 md:grid-cols-6 gap-4">
              <UFormField
                label="CEP"
                name="zip_code"
                :error="fieldErrors.zip_code"
                class="md:col-span-2"
              >
                <UInput
                  v-model="form.zip_code"
                  inputmode="numeric"
                  placeholder="00000-000"
                  maxlength="9"
                  class="w-full tnum"
                />
              </UFormField>
              <UFormField
                label="Logradouro"
                name="street"
                :error="fieldErrors.street"
                class="md:col-span-4"
              >
                <UInput
                  v-model="form.street"
                  class="w-full"
                />
              </UFormField>
              <UFormField
                label="Número"
                name="number"
                :error="fieldErrors.number"
                class="md:col-span-2"
              >
                <UInput
                  v-model="form.number"
                  class="w-full"
                />
              </UFormField>
              <UFormField
                label="Complemento"
                name="complement"
                :error="fieldErrors.complement"
                class="md:col-span-4"
              >
                <UInput
                  v-model="form.complement"
                  class="w-full"
                />
              </UFormField>
              <UFormField
                label="Bairro"
                name="district"
                :error="fieldErrors.district"
                class="md:col-span-2"
              >
                <UInput
                  v-model="form.district"
                  class="w-full"
                />
              </UFormField>
              <UFormField
                label="Cidade"
                name="city"
                :error="fieldErrors.city"
                class="md:col-span-3"
              >
                <UInput
                  v-model="form.city"
                  class="w-full"
                />
              </UFormField>
              <UFormField
                label="UF"
                name="state"
                :error="fieldErrors.state"
                class="md:col-span-1"
              >
                <USelect
                  v-model="state"
                  :items="ufItems"
                  class="w-full"
                />
              </UFormField>
            </div>
          </section>

          <UFormField
            label="Observações"
            name="notes"
            :error="fieldErrors.notes"
          >
            <UTextarea
              v-model="form.notes"
              :rows="3"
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
              form="patient-form"
              color="primary"
              :loading="isSubmitting"
            >
              Salvar
            </UButton>
          </div>
        </template>
      </UCard>
    </template>
  </UModal>
</template>
