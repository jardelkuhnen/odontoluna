<script setup lang="ts">
/**
 * Edição da anamnese (admin e dentista). Grava o formulário inteiro e mostra,
 * ao vivo, como o alerta vai aparecer na ficha e na consulta.
 */
import type { Anamnesis, AnamnesisCondition, AsaStatus } from '~/types/api'
import type { AnamnesisForm } from '~/utils/anamnesis'
import { ApiError } from '~/composables/useApi'

interface Props {
  open: boolean
  patientId: string
  patientName: string
  anamnesis: Anamnesis | null
}

const props = defineProps<Props>()

const emit = defineEmits<{
  'update:open': [value: boolean]
  'saved': [anamnesis: Anamnesis]
}>()

const patients = usePatients()
const toast = useToast()

const form = reactive<AnamnesisForm>(anamnesisToForm(null))
const fieldErrors = ref<Record<string, string>>({})
const formError = ref<string | null>(null)
const isSubmitting = ref(false)

watch(() => props.open, (isOpen) => {
  if (!isOpen) return
  Object.assign(form, anamnesisToForm(props.anamnesis))
  fieldErrors.value = {}
  formError.value = null
}, { immediate: true })

/** Anamnese que o formulário gravaria, para a prévia do alerta. */
const preview = computed<Anamnesis>(() => ({
  ...formToAnamnesisInput(form),
  patient_id: props.patientId,
  updated_by: '',
  updated_by_name: '',
  updated_at: ''
}))
const previewIsClear = computed(() => {
  const a = patientAlerts(preview.value)
  return !a.danger && !a.warning
})

function toggleAllergy(name: string) {
  form.presetAllergies = toggleItem(form.presetAllergies, name)
}

function toggleCondition(c: AnamnesisCondition) {
  form.conditions = toggleItem(form.conditions, c)
}

function setAsa(v: AsaStatus) {
  form.asa_status = v
}

function close() {
  emit('update:open', false)
}

async function save() {
  isSubmitting.value = true
  fieldErrors.value = {}
  formError.value = null
  try {
    const saved = await patients.saveAnamnesis(props.patientId, formToAnamnesisInput(form))
    toast.add({ title: 'Anamnese salva', color: 'success' })
    close()
    emit('saved', saved)
  } catch (err) {
    if (!(err instanceof ApiError)) {
      toast.add({ title: 'Erro', description: 'Não foi possível salvar a anamnese.', color: 'error' })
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
    title="Anamnese"
    :ui="{ content: 'sm:max-w-3xl' }"
    @update:open="emit('update:open', $event)"
  >
    <template #content>
      <UCard :ui="{ root: 'w-full', body: 'overflow-visible' }">
        <template #header>
          <div class="flex items-start justify-between gap-3">
            <div class="min-w-0">
              <h2 class="text-h1 text-default">
                Anamnese
              </h2>
              <p class="text-caption text-muted mt-1">
                {{ patientName }}<template v-if="anamnesis">
                  · última atualização {{ formatDate(anamnesis.updated_at) }} por {{ anamnesis.updated_by_name }}
                </template>
              </p>
            </div>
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
          id="anamnesis-form"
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

          <section
            class="space-y-2.5"
            aria-live="polite"
            data-testid="anamnesis-preview"
          >
            <h3 class="text-caption uppercase tracking-wide text-subtle">
              Como o alerta vai aparecer
            </h3>
            <div
              v-if="previewIsClear"
              class="rounded-token-md bg-surface-muted px-3 py-2 text-ui text-muted flex items-center gap-2"
            >
              <UIcon
                name="i-lucide-check"
                class="w-4 h-4"
                aria-hidden="true"
              />
              Sem alertas clínicos
            </div>
            <PatientAlertsBanner
              v-else
              :anamnesis="preview"
              compact
              no-link
            />
          </section>

          <fieldset class="space-y-2.5">
            <legend class="text-caption uppercase tracking-wide text-subtle mb-2.5">
              Alergias
            </legend>
            <div class="flex flex-wrap gap-2">
              <label
                v-for="a in ALLERGY_PRESETS"
                :key="a"
                class="allergy-pill"
                :class="{ 'allergy-pill--on': form.presetAllergies.includes(a) }"
              >
                <input
                  type="checkbox"
                  class="sr-only"
                  :checked="form.presetAllergies.includes(a)"
                  :data-testid="`allergy-${a}`"
                  @change="toggleAllergy(a)"
                >
                <UIcon
                  v-if="form.presetAllergies.includes(a)"
                  name="i-lucide-check"
                  class="w-3.5 h-3.5"
                  aria-hidden="true"
                />
                {{ a }}
              </label>
            </div>
            <UFormField
              label="Outras alergias"
              name="allergies"
              :error="fieldErrors.allergies"
            >
              <UInput
                v-model="form.otherAllergies"
                placeholder="Separe por vírgula. Ex.: iodo, frutos do mar"
                class="w-full"
                data-testid="other-allergies"
              />
            </UFormField>
          </fieldset>

          <fieldset class="space-y-2.5">
            <legend class="text-caption uppercase tracking-wide text-subtle">
              Condições sistêmicas
            </legend>
            <p class="text-caption text-muted">
              "Crítico" e "atenção" indicam o que aparece no alerta da ficha e da consulta.
            </p>
            <div class="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-3 gap-2">
              <label
                v-for="c in CONDITION_OPTIONS"
                :key="c.value"
                class="condition-item"
                :class="{ 'condition-item--on': form.conditions.includes(c.value) }"
              >
                <input
                  type="checkbox"
                  class="w-4 h-4 accent-[var(--color-primary)]"
                  :checked="form.conditions.includes(c.value)"
                  :data-testid="`condition-${c.value}`"
                  @change="toggleCondition(c.value)"
                >
                <span class="text-body">{{ c.label }}</span>
                <span
                  v-if="c.severity"
                  class="severity-tag ml-auto"
                  :class="c.severity === 'danger' ? 'severity-tag--danger' : 'severity-tag--warning'"
                >{{ c.severity === 'danger' ? 'crítico' : 'atenção' }}</span>
              </label>
            </div>
            <p
              v-if="fieldErrors.conditions"
              class="text-caption text-[var(--color-danger-text)]"
            >
              {{ fieldErrors.conditions }}
            </p>
          </fieldset>

          <fieldset class="space-y-2.5">
            <legend class="text-caption uppercase tracking-wide text-subtle mb-2.5">
              Classificação ASA
            </legend>
            <div
              class="grid grid-cols-2 sm:grid-cols-4 gap-2"
              role="radiogroup"
              aria-label="Classificação ASA"
            >
              <button
                v-for="o in ASA_OPTIONS"
                :key="o.value"
                type="button"
                role="radio"
                class="asa-option"
                :class="{ 'asa-option--on': form.asa_status === o.value }"
                :aria-checked="form.asa_status === o.value"
                :data-testid="`asa-${o.value}`"
                @click="setAsa(o.value)"
              >
                <span class="text-ui font-semibold">{{ o.label }}</span>
                <span class="text-caption text-muted">{{ o.short }}</span>
              </button>
            </div>
          </fieldset>

          <UFormField
            label="Medicamentos em uso contínuo"
            name="medications"
            :error="fieldErrors.medications"
          >
            <UTextarea
              v-model="form.medications"
              :rows="2"
              :maxlength="2000"
              placeholder="Ex.: Varfarina 5 mg, 1x ao dia"
              class="w-full"
            />
          </UFormField>

          <UFormField
            label="Alertas rápidos"
            name="clinical_alerts"
            hint="Aparece no alerta crítico"
            :error="fieldErrors.clinical_alerts"
          >
            <UInput
              v-model="form.clinical_alerts"
              :maxlength="500"
              placeholder="O que o dentista precisa ver antes de começar"
              class="w-full"
              data-testid="clinical-alerts"
            />
          </UFormField>

          <UFormField
            label="Histórico médico e cirúrgico"
            name="notes"
            :error="fieldErrors.notes"
          >
            <UTextarea
              v-model="form.notes"
              :rows="3"
              :maxlength="5000"
              class="w-full text-body-prose"
            />
          </UFormField>
        </form>

        <template #footer>
          <div class="flex flex-col-reverse gap-3 sm:flex-row sm:justify-end">
            <UButton
              variant="outline"
              color="neutral"
              @click="close"
            >
              Cancelar
            </UButton>
            <UButton
              type="submit"
              form="anamnesis-form"
              color="primary"
              variant="solid"
              :loading="isSubmitting"
              data-testid="save-anamnesis"
            >
              Salvar anamnese
            </UButton>
          </div>
        </template>
      </UCard>
    </template>
  </UModal>
</template>

<style scoped>
.allergy-pill {
  position: relative;
  display: inline-flex;
  align-items: center;
  gap: 6px;
  min-height: 36px;
  padding: 0 12px;
  border-radius: var(--radius-pill);
  font-size: 14px;
  font-weight: 500;
  cursor: pointer;
  background-color: var(--color-surface);
  box-shadow: inset 0 0 0 1px var(--color-border);
  transition: background-color var(--motion-base) var(--motion-ease), box-shadow var(--motion-base) var(--motion-ease);
}
.allergy-pill:focus-within {
  outline: 2px solid var(--color-primary);
  outline-offset: 2px;
}
.allergy-pill--on {
  background-color: var(--color-danger-soft);
  color: var(--color-danger-text);
  box-shadow: inset 0 0 0 1px var(--color-danger-accent);
}
.condition-item {
  display: flex;
  align-items: center;
  gap: 10px;
  min-height: 40px;
  padding: 0 12px;
  border-radius: var(--radius-md);
  cursor: pointer;
  box-shadow: inset 0 0 0 1px var(--color-border);
}
.condition-item--on {
  background-color: var(--color-surface-muted);
  box-shadow: inset 0 0 0 1px var(--color-border-strong);
}
.severity-tag {
  font-size: 11px;
  font-weight: 600;
  padding: 1px 6px;
  border-radius: var(--radius-pill);
}
.severity-tag--danger { background-color: var(--color-danger-soft); color: var(--color-danger-text); }
.severity-tag--warning { background-color: var(--color-warning-soft); color: var(--color-warning-text); }
.asa-option {
  display: flex;
  flex-direction: column;
  gap: 2px;
  padding: 10px 12px;
  border-radius: var(--radius-md);
  text-align: left;
  cursor: pointer;
  background-color: var(--color-surface);
  box-shadow: inset 0 0 0 1px var(--color-border);
}
.asa-option:focus-visible {
  outline: 2px solid var(--color-primary);
  outline-offset: 2px;
}
.asa-option--on {
  background-color: var(--color-primary-soft);
  box-shadow: inset 0 0 0 2px var(--color-primary);
}
@media (max-width: 1023px) {
  .allergy-pill, .condition-item { min-height: 44px; }
}
</style>
