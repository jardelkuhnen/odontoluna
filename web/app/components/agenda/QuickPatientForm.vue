<script setup lang="ts">
/**
 * Cadastro rápido de paciente dentro do modal da consulta: só o essencial
 * (nome e telefone). O restante se completa depois na ficha.
 */
import type { Patient } from '~/types/api'
import { ApiError } from '~/composables/useApi'

const emit = defineEmits<{
  created: [patient: Patient]
  cancel: []
}>()

const patients = usePatients()
const toast = useToast()

const fullName = ref('')
const phone = ref('')
const fieldErrors = ref<Record<string, string>>({})
const formError = ref<string | null>(null)
const isSubmitting = ref(false)

async function save() {
  if (!fullName.value.trim()) {
    fieldErrors.value = { full_name: 'Campo obrigatório' }
    return
  }
  fieldErrors.value = {}
  formError.value = null
  isSubmitting.value = true
  try {
    const patient = await patients.create({
      ...formToPatientInput(emptyPatientForm()),
      full_name: fullName.value.trim(),
      phone: phone.value.trim() || null
    })
    toast.add({ title: 'Paciente cadastrado', color: 'success' })
    emit('created', patient)
  } catch (err) {
    if (!(err instanceof ApiError)) throw err
    fieldErrors.value = err.fields
    if (!Object.keys(err.fields).length) formError.value = err.message
  } finally {
    isSubmitting.value = false
  }
}
</script>

<template>
  <div
    class="space-y-3 rounded-token-md border border-default bg-surface-muted p-3"
    data-testid="quick-patient-form"
    @keydown.enter.prevent="save"
  >
    <UAlert
      v-if="formError"
      color="error"
      variant="soft"
      icon="i-lucide-alert-circle"
      :description="formError"
    />
    <div class="grid grid-cols-1 sm:grid-cols-2 gap-3">
      <UFormField
        label="Nome completo"
        name="full_name"
        required
        :error="fieldErrors.full_name"
      >
        <UInput
          v-model="fullName"
          autocomplete="off"
          class="w-full"
        />
      </UFormField>
      <UFormField
        label="Telefone"
        name="phone"
        hint="Opcional"
        :error="fieldErrors.phone"
      >
        <UInput
          v-model="phone"
          type="tel"
          autocomplete="off"
          placeholder="(11) 91234-5678"
          class="w-full"
        />
      </UFormField>
    </div>
    <div class="flex justify-end gap-2">
      <UButton
        variant="ghost"
        color="neutral"
        size="sm"
        @click="emit('cancel')"
      >
        Voltar à busca
      </UButton>
      <UButton
        color="primary"
        size="sm"
        icon="i-lucide-user-plus"
        :loading="isSubmitting"
        @click="save"
      >
        Cadastrar paciente
      </UButton>
    </div>
  </div>
</template>
