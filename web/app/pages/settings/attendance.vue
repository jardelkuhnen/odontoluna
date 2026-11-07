<script setup lang="ts">
/**
 * /settings/attendance — antecedência de cancelamento/remarcação e provedor
 * de IA da clínica. O prazo usa GET/PUT /clinic/self-service. O provedor usa
 * /clinic/assistant, que também devolve o estado da integração (simulador,
 * provedor sem chave ou chave no servidor). Não há campo de chave.
 */
import { ApiError } from '~/composables/useApi'
import {
  ASSISTANT_PROVIDERS,
  assistantFormErrors,
  assistantPayload,
  integrationStatus,
  noticeFormErrors,
  noticeMinutes,
  noticeSummary,
  selectedProvider,
  splitNotice,
  toAttendanceForm,
  type AssistantProvider,
  type AttendanceForm
} from '~/utils/attendanceSettings'
import type { AssistantSettings } from '~/types/api'

definePageMeta({ roles: ['admin'] })

useSeoMeta({ title: 'Atendimento automático · OdontoLuna' })

const settings = useAttendanceSettings()
const toast = useToast()

const { data, error, pending } = await useAsyncData('settings:attendance', async () => {
  const [notice, assistant] = await Promise.all([
    settings.getNotice(),
    settings.getAssistant()
  ])
  return { notice, assistant }
})

const form = ref<AttendanceForm | null>(null)
watch(data, (value) => {
  if (value && !form.value) form.value = toAttendanceForm(value.notice, value.assistant)
}, { immediate: true })

// Estado gravado, como o servidor o devolveu na última leitura ou gravação.
const integration = ref<AssistantSettings | null>(null)
watch(data, (value) => {
  if (value && !integration.value) integration.value = value.assistant
}, { immediate: true })
const status = computed(() => (integration.value ? integrationStatus(integration.value) : null))

const fieldErrors = ref<Record<string, string>>({})
const formError = ref<string | null>(null)
const saved = ref(false)
const isSubmitting = ref(false)

const provider = computed({
  get: (): AssistantProvider => selectedProvider(form.value?.provider),
  set: (value: AssistantProvider) => {
    if (!form.value) return
    form.value.provider = value
    if (value === 'simulator') form.value.model = ''
    saved.value = false
  }
})

const summary = computed(() => {
  if (!form.value) return ''
  const minutes = noticeMinutes(form.value.hours, form.value.minutes)
  if (minutes === null) return 'Informe as horas e os minutos do prazo.'
  return noticeSummary(minutes)
})

function edit() {
  saved.value = false
}

function mapApiFields(fields: Record<string, string>): Record<string, string> {
  const out: Record<string, string> = {}
  if (fields.change_notice_minutes) out.hours = fields.change_notice_minutes
  if (fields.provider) out.provider = fields.provider
  if (fields.model) out.model = fields.model
  return out
}

async function save() {
  if (!form.value) return
  saved.value = false
  fieldErrors.value = {
    ...noticeFormErrors(form.value.hours, form.value.minutes),
    ...assistantFormErrors(form.value.provider, form.value.model)
  }
  formError.value = null
  if (Object.keys(fieldErrors.value).length) return
  const minutes = noticeMinutes(form.value.hours, form.value.minutes)
  const assistant = assistantPayload(form.value.provider, form.value.model)
  if (minutes === null || !assistant) return
  isSubmitting.value = true
  let noticeSaved = false
  try {
    const notice = await settings.updateNotice(minutes)
    noticeSaved = true
    const parts = splitNotice(notice.change_notice_minutes)
    form.value.hours = parts.hours
    form.value.minutes = parts.minutes
    const stored = await settings.updateAssistant(assistant)
    form.value.provider = stored.provider
    form.value.model = stored.model
    integration.value = stored
    saved.value = true
    toast.add({ title: 'Configurações de atendimento salvas', color: 'success' })
  } catch (err) {
    if (!(err instanceof ApiError)) {
      toast.add({ title: 'Erro', description: 'Não foi possível salvar o atendimento automático.', color: 'error' })
      throw err
    }
    fieldErrors.value = mapApiFields(err.fields)
    if (noticeSaved) {
      formError.value = Object.keys(fieldErrors.value).length
        ? 'O prazo foi salvo. Corrija o provedor e o modelo para gravá-los.'
        : 'O prazo foi salvo. Não foi possível salvar o provedor e o modelo.'
    } else if (!Object.keys(fieldErrors.value).length) {
      formError.value = err.message
    }
  } finally {
    isSubmitting.value = false
  }
}
</script>

<template>
  <div class="max-w-3xl">
    <DetailPageHeader
      title="Atendimento automático"
      subtitle="Prazo para o paciente cancelar ou remarcar, e o provedor desta clínica."
      :back-to="{ to: '/settings', label: 'Configurações' }"
      class="mb-6"
    />

    <UAlert
      class="mb-4"
      color="info"
      variant="soft"
      icon="i-lucide-info"
      title="Atendimento ainda desligado"
      description="Esta tela não chama Claude, Gemini nem outro modelo e não ativa o WhatsApp. A chave de API fica só no servidor: não é pedida, gravada nem mostrada aqui. A escolha vale somente para esta clínica."
    />

    <p
      v-if="pending && !form"
      class="text-muted"
      data-testid="attendance-loading"
    >
      Carregando configurações…
    </p>

    <UAlert
      v-else-if="error && !form"
      color="error"
      variant="soft"
      icon="i-lucide-alert-circle"
      description="Não foi possível carregar o atendimento automático."
      data-testid="attendance-load-error"
    />

    <form
      v-else-if="form"
      class="space-y-[var(--density-gap,1rem)]"
      novalidate
      @submit.prevent="save"
    >
      <UAlert
        v-if="saved"
        color="success"
        variant="soft"
        icon="i-lucide-check"
        description="Configurações salvas nesta clínica."
        data-testid="attendance-saved"
      />
      <UAlert
        v-if="formError"
        color="error"
        variant="soft"
        icon="i-lucide-alert-circle"
        :description="formError"
        data-testid="attendance-form-error"
      />

      <SectionCard
        icon="i-lucide-clock"
        title="Prazo para cancelar ou remarcar"
      >
        <p class="text-muted text-pretty mb-4">
          O paciente só altera a consulta se faltar pelo menos este tempo até o início.
          O valor é gravado em minutos. O padrão é 2 horas e o máximo é 7 dias.
          Zero permite alterar até o horário de início.
        </p>
        <div class="grid grid-cols-1 sm:grid-cols-2 gap-4">
          <UFormField
            label="Horas"
            name="hours"
            required
            hint="De 0 a 168"
            :error="fieldErrors.hours"
          >
            <UInput
              v-model="form.hours"
              inputmode="numeric"
              autocomplete="off"
              maxlength="3"
              class="w-full tnum"
              data-testid="attendance-hours"
              @update:model-value="edit"
            />
          </UFormField>
          <UFormField
            label="Minutos"
            name="minutes"
            required
            hint="De 0 a 59"
            :error="fieldErrors.minutes"
          >
            <UInput
              v-model="form.minutes"
              inputmode="numeric"
              autocomplete="off"
              maxlength="2"
              class="w-full tnum"
              data-testid="attendance-minutes"
              @update:model-value="edit"
            />
          </UFormField>
        </div>
        <p
          class="mt-4 text-default text-pretty"
          data-testid="attendance-summary"
        >
          {{ summary }}
        </p>
      </SectionCard>

      <SectionCard
        icon="i-lucide-bot"
        title="Provedor e modelo"
      >
        <p class="text-muted text-pretty mb-4">
          A simulação é o padrão e não usa rede. O atendimento desta clínica usa o
          provedor e o modelo salvos aqui, quando o canal for ativado, e só se o
          servidor tiver a chave do provedor; sem ela, a conversa vai para a
          recepção. O identificador é o nome do modelo, por exemplo
          claude-sonnet-4-5 ou gemini-2.5-flash.
        </p>
        <UAlert
          v-if="status"
          class="mb-4"
          :color="status.color"
          variant="soft"
          :icon="status.icon"
          :title="`Estado salvo: ${status.title}`"
          :description="status.description"
          data-testid="attendance-integration"
        />
        <div class="grid grid-cols-1 gap-4">
          <UFormField
            label="Provedor"
            name="provider"
            required
            :error="fieldErrors.provider"
          >
            <USelect
              v-model="provider"
              :items="ASSISTANT_PROVIDERS"
              class="w-full"
              data-testid="attendance-provider"
            />
          </UFormField>
          <UFormField
            v-if="form.provider !== 'simulator'"
            label="Modelo"
            name="model"
            required
            hint="Sem chave de API"
            :error="fieldErrors.model"
          >
            <UInput
              v-model="form.model"
              autocomplete="off"
              spellcheck="false"
              maxlength="128"
              class="w-full"
              data-testid="attendance-model"
              @update:model-value="edit"
            />
          </UFormField>
        </div>
      </SectionCard>

      <div class="flex justify-end">
        <UButton
          type="submit"
          color="primary"
          :loading="isSubmitting"
          data-testid="attendance-save"
        >
          Salvar alterações
        </UButton>
      </div>
    </form>
  </div>
</template>
