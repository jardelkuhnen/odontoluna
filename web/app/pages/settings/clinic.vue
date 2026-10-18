<script setup lang="ts">
/**
 * /settings/clinic — dados cadastrais da clínica num formulário só. Erros de
 * validação da API (documento, telefone, CEP, UF, e-mail) aparecem nos campos.
 */
import type { DocumentType } from '~/types/api'
import { ApiError } from '~/composables/useApi'

definePageMeta({ roles: ['admin'] })

useSeoMeta({ title: 'Dados da clínica · OdontoLuna' })

const clinics = useClinic()
const toast = useToast()

const { data: clinic, error } = await useAsyncData('settings:clinic', () => clinics.get())

const form = ref<ClinicForm | null>(null)
watch(clinic, (c) => {
  if (c) form.value = clinicToForm(c)
}, { immediate: true })

const fieldErrors = ref<Record<string, string>>({})
const formError = ref<string | null>(null)
const isSubmitting = ref(false)

const documentTypeItems = (Object.entries(DOCUMENT_TYPE_LABEL) as [DocumentType, string][])
  .map(([value, label]) => ({ value, label }))

// Reka (USelect) não aceita item com valor vazio: "sem UF" usa um marcador.
const NONE = 'none'
const ufItems = [{ label: '—', value: NONE }, ...UF_OPTIONS.map(uf => ({ label: uf, value: uf }))]
const state = computed({
  get: () => form.value?.state || NONE,
  set: (v: string) => {
    if (form.value) form.value.state = v === NONE ? '' : v
  }
})

async function save() {
  if (!form.value) return
  fieldErrors.value = clinicFormErrors(form.value)
  formError.value = null
  if (Object.keys(fieldErrors.value).length) return
  isSubmitting.value = true
  try {
    clinic.value = await clinics.update(formToClinicInput(form.value))
    toast.add({ title: 'Dados da clínica salvos', color: 'success' })
  } catch (err) {
    if (!(err instanceof ApiError)) {
      toast.add({ title: 'Erro', description: 'Não foi possível salvar os dados da clínica.', color: 'error' })
      throw err
    }
    fieldErrors.value = err.fields
    if (!Object.keys(err.fields).length) formError.value = err.message
  } finally {
    isSubmitting.value = false
  }
}
</script>

<template>
  <div class="max-w-3xl">
    <DetailPageHeader
      title="Dados da clínica"
      subtitle="Aparecem nos orçamentos e recibos."
      :back-to="{ to: '/settings', label: 'Configurações' }"
      class="mb-6"
    />

    <UAlert
      v-if="error"
      color="error"
      variant="soft"
      icon="i-lucide-alert-circle"
      description="Não foi possível carregar os dados da clínica."
    />

    <form
      v-else-if="form"
      class="space-y-[var(--density-gap,1rem)]"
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

      <SectionCard
        icon="i-lucide-building-2"
        title="Identificação"
      >
        <div class="grid grid-cols-1 md:grid-cols-2 gap-4">
          <UFormField
            label="Nome fantasia"
            name="trade_name"
            required
            :error="fieldErrors.trade_name"
          >
            <UInput
              v-model="form.trade_name"
              class="w-full"
            />
          </UFormField>
          <UFormField
            label="Razão social"
            name="legal_name"
            hint="Opcional"
            :error="fieldErrors.legal_name"
          >
            <UInput
              v-model="form.legal_name"
              class="w-full"
            />
          </UFormField>
          <UFormField
            label="Tipo de documento"
            name="document_type"
            required
            :error="fieldErrors.document_type"
          >
            <USelect
              v-model="form.document_type"
              :items="documentTypeItems"
              class="w-full"
            />
          </UFormField>
          <UFormField
            :label="DOCUMENT_TYPE_LABEL[form.document_type]"
            name="document"
            required
            :error="fieldErrors.document"
          >
            <UInput
              v-model="form.document"
              :placeholder="form.document_type === 'cnpj' ? '00.000.000/0000-00' : '000.000.000-00'"
              :maxlength="form.document_type === 'cnpj' ? 18 : 14"
              class="w-full tnum"
            />
          </UFormField>
          <UFormField
            label="CRO do responsável técnico"
            name="cro_responsible"
            hint="Opcional"
            :error="fieldErrors.cro_responsible"
          >
            <UInput
              v-model="form.cro_responsible"
              placeholder="SP-12345"
              class="w-full tnum"
            />
          </UFormField>
          <UFormField
            label="Fuso horário"
            name="timezone"
            required
            :error="fieldErrors.timezone"
          >
            <USelect
              v-model="form.timezone"
              :items="TIMEZONE_OPTIONS"
              class="w-full"
            />
          </UFormField>
        </div>
      </SectionCard>

      <SectionCard
        icon="i-lucide-phone"
        title="Contato"
      >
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
            label="E-mail"
            name="email"
            :error="fieldErrors.email"
          >
            <UInput
              v-model="form.email"
              type="email"
              class="w-full"
            />
          </UFormField>
        </div>
      </SectionCard>

      <SectionCard
        icon="i-lucide-map-pin"
        title="Endereço"
      >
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
      </SectionCard>

      <div class="flex justify-end">
        <UButton
          type="submit"
          color="primary"
          :loading="isSubmitting"
        >
          Salvar alterações
        </UButton>
      </div>
    </form>
  </div>
</template>
