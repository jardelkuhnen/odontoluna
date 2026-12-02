<script setup lang="ts">
/**
 * "Nova Receita": receituário simples com atalhos de prescrições comuns e
 * itens livres. Emite pela API (que gera o PDF e o guarda no histórico do
 * paciente) e, pronto, oferece abrir o PDF para imprimir. O admin escolhe o
 * dentista emissor; o dentista emite em seu nome. A recepção não vê este modal
 * (o menu a esconde e a API recusa com 403).
 */
import type { PrescriptionItem, Professional } from '~/types/api'
import { ApiError } from '~/composables/useApi'

const props = defineProps<{ open: boolean, patientId: string }>()
const emit = defineEmits<{
  'update:open': [value: boolean]
  /** Receita emitida: quem lista os documentos recarrega. */
  'issued': []
}>()

const auth = useAuth()
const clinicalDocs = useClinicalDocs()
const documents = useDocuments()
const appointments = useAppointments()
const toast = useToast()

const needsDentist = computed(() => auth.user.value?.role === 'admin')
const form = ref(emptyPrescriptionForm())
const errors = ref<Record<string, string>>({})
const formError = ref<string | null>(null)
const isSubmitting = ref(false)
const issuedDocumentId = ref<string | null>(null)
const isOpening = ref(false)
const professionals = ref<Professional[]>([])
const dentistItems = computed(() => professionals.value.map(p => ({ value: p.id, label: p.cro ? `${p.name} · ${p.cro}` : p.name })))

watch(() => props.open, async (isOpen) => {
  if (!isOpen) return
  form.value = emptyPrescriptionForm()
  errors.value = {}
  formError.value = null
  issuedDocumentId.value = null
  if (needsDentist.value && !professionals.value.length) {
    try {
      professionals.value = await appointments.professionals()
    } catch {
      formError.value = 'Não foi possível carregar os dentistas. Feche e abra de novo.'
    }
  }
}, { immediate: true })

function pickShortcut(shortcut: PrescriptionShortcut) {
  if (form.value.items.length >= PRESCRIPTION_MAX_ITEMS) return
  form.value.items = addShortcut(form.value.items, shortcut)
  errors.value = {}
}

function addItem() {
  if (form.value.items.length < PRESCRIPTION_MAX_ITEMS) form.value.items.push(emptyPrescriptionItem())
}

function removeItem(index: number) {
  form.value.items.splice(index, 1)
  errors.value = {}
}

const itemError = (i: number, field: keyof PrescriptionItem) => errors.value[`items[${i}].${field}`]

function close() {
  emit('update:open', false)
}

async function submit() {
  errors.value = prescriptionFormErrors(form.value, needsDentist.value)
  formError.value = null
  if (Object.keys(errors.value).length) return
  isSubmitting.value = true
  try {
    const issued = await clinicalDocs.issuePrescription(props.patientId, form.value)
    issuedDocumentId.value = issued.document_id
    toast.add({ title: 'Receita emitida', color: 'success' })
    emit('issued')
  } catch (err) {
    if (!(err instanceof ApiError)) throw err
    errors.value = err.fields
    if (!Object.keys(err.fields).length) {
      formError.value = err.status === 403 ? 'Você não tem permissão para emitir receitas.' : err.message
    }
  } finally {
    isSubmitting.value = false
  }
}

async function openPdf() {
  if (!issuedDocumentId.value) return
  isOpening.value = true
  try {
    await documents.view(issuedDocumentId.value)
  } catch (err) {
    toast.add({
      title: 'Erro',
      description: err instanceof ApiError && err.status !== 0 && err.status < 500
        ? err.message
        : 'Não foi possível abrir o PDF. Ele está na lista de documentos.',
      color: 'error'
    })
  } finally {
    isOpening.value = false
  }
}
</script>

<template>
  <UModal
    :open="open"
    title="Nova Receita"
    @update:open="emit('update:open', $event)"
  >
    <template #content>
      <UCard :ui="{ root: 'w-full max-w-2xl' }">
        <template #header>
          <div class="flex items-center justify-between">
            <h2 class="text-h1 text-default">
              Nova Receita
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

        <div
          v-if="issuedDocumentId"
          class="space-y-4 text-center py-4"
          data-testid="prescription-issued"
        >
          <UIcon
            name="i-lucide-circle-check"
            class="size-10 text-success"
          />
          <p class="text-body text-default">
            Receita emitida. O PDF já está nos documentos do paciente.
          </p>
          <UButton
            icon="i-lucide-printer"
            :loading="isOpening"
            data-testid="prescription-open-pdf"
            @click="openPdf"
          >
            Ver PDF para imprimir
          </UButton>
        </div>

        <form
          v-else
          id="prescription-form"
          class="space-y-4"
          novalidate
          @submit.prevent="submit"
        >
          <UAlert
            v-if="formError"
            color="error"
            variant="soft"
            icon="i-lucide-alert-circle"
            :description="formError"
            data-testid="prescription-error"
          />

          <UFormField
            v-if="needsDentist"
            label="Dentista emissor"
            name="dentist_id"
            required
            :error="errors.dentist_id"
          >
            <USelect
              v-model="form.dentist_id"
              :items="dentistItems"
              placeholder="Selecione o dentista"
              class="w-full"
              data-testid="prescription-dentist"
            />
          </UFormField>

          <div class="space-y-2">
            <p class="text-ui text-default">
              Atalhos de prescrição
            </p>
            <div
              class="flex flex-wrap gap-2"
              data-testid="prescription-shortcuts"
            >
              <UButton
                v-for="s in PRESCRIPTION_SHORTCUTS"
                :key="s.label"
                size="xs"
                color="neutral"
                variant="soft"
                :disabled="form.items.length >= PRESCRIPTION_MAX_ITEMS"
                @click="pickShortcut(s)"
              >
                {{ s.label }}
              </UButton>
            </div>
            <p class="text-caption text-muted">
              Cada atalho é um ponto de partida: confira dose e duração antes de emitir.
            </p>
          </div>

          <p
            v-if="errors.items"
            class="alert-surface-danger rounded-token-md px-3 py-2 text-body"
            role="alert"
          >
            {{ errors.items }}
          </p>

          <ol
            class="space-y-3"
            data-testid="prescription-items"
          >
            <li
              v-for="(item, i) in form.items"
              :key="i"
              class="rounded-token-md border border-default p-3 space-y-3"
              data-testid="prescription-item"
            >
              <div class="flex items-center justify-between gap-2">
                <span class="text-ui text-default">Item {{ i + 1 }}</span>
                <UButton
                  variant="ghost"
                  color="error"
                  size="xs"
                  icon="i-lucide-trash-2"
                  :aria-label="`Remover item ${i + 1}`"
                  @click="removeItem(i)"
                />
              </div>
              <UFormField
                label="Medicamento"
                :name="`items[${i}].medication`"
                required
                :error="itemError(i, 'medication')"
              >
                <UInput
                  v-model="item.medication"
                  :maxlength="PRESCRIPTION_FIELD_MAX"
                  placeholder="Amoxicilina"
                  autocomplete="off"
                  class="w-full"
                />
              </UFormField>
              <div class="grid grid-cols-1 sm:grid-cols-2 gap-3">
                <UFormField
                  label="Concentração"
                  :name="`items[${i}].dosage`"
                  required
                  :error="itemError(i, 'dosage')"
                >
                  <UInput
                    v-model="item.dosage"
                    :maxlength="PRESCRIPTION_FIELD_MAX"
                    placeholder="500 mg"
                    autocomplete="off"
                    class="w-full"
                  />
                </UFormField>
                <UFormField
                  label="Quantidade"
                  :name="`items[${i}].quantity`"
                  required
                  :error="itemError(i, 'quantity')"
                >
                  <UInput
                    v-model="item.quantity"
                    :maxlength="PRESCRIPTION_FIELD_MAX"
                    placeholder="21 cápsulas"
                    autocomplete="off"
                    class="w-full"
                  />
                </UFormField>
              </div>
              <UFormField
                label="Posologia e orientações"
                :name="`items[${i}].instructions`"
                hint="Opcional"
                :error="itemError(i, 'instructions')"
              >
                <UTextarea
                  v-model="item.instructions"
                  :maxlength="PRESCRIPTION_INSTRUCTIONS_MAX"
                  :rows="2"
                  placeholder="Tomar 1 cápsula a cada 8 horas, por 7 dias."
                  class="w-full"
                />
              </UFormField>
            </li>
          </ol>

          <UButton
            variant="outline"
            color="neutral"
            size="sm"
            icon="i-lucide-plus"
            :disabled="form.items.length >= PRESCRIPTION_MAX_ITEMS"
            data-testid="prescription-add-item"
            @click="addItem"
          >
            Adicionar item livre
          </UButton>

          <UFormField
            label="Observações"
            name="notes"
            hint="Opcional"
            :error="errors.notes"
          >
            <UTextarea
              v-model="form.notes"
              :maxlength="PRESCRIPTION_NOTES_MAX"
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
              {{ issuedDocumentId ? 'Fechar' : 'Cancelar' }}
            </UButton>
            <UButton
              v-if="!issuedDocumentId"
              type="submit"
              form="prescription-form"
              color="primary"
              :loading="isSubmitting"
              data-testid="prescription-submit"
            >
              Emitir receita
            </UButton>
          </div>
        </template>
      </UCard>
    </template>
  </UModal>
</template>
