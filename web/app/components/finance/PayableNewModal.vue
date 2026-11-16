<script setup lang="ts">
/**
 * Nova conta a pagar. Descrição, valor e vencimento são obrigatórios; o anexo
 * (PDF ou imagem) segue o fluxo dos documentos do paciente: cria a conta, pede
 * a URL assinada, envia o arquivo ao storage e confirma.
 */
import { ApiError } from '~/composables/useApi'
import type { Payable } from '~/types/payables'

const props = defineProps<{ open: boolean }>()

const emit = defineEmits<{
  'update:open': [value: boolean]
  'created': [payable: Payable]
}>()

const payables = usePayables()
const toast = useToast()

const form = reactive<PayableForm>(emptyPayableForm())
const errors = ref<Record<string, string>>({})
const formError = ref<string | null>(null)
const isSubmitting = ref(false)

const file = ref<File | null>(null)
const fileError = ref<string | null>(null)
const fileInput = ref<HTMLInputElement | null>(null)
const progress = ref(0)

watch(() => props.open, (isOpen) => {
  if (!isOpen) return
  Object.assign(form, emptyPayableForm())
  errors.value = {}
  formError.value = null
  file.value = null
  fileError.value = null
  progress.value = 0
}, { immediate: true })

function onFilePicked(event: Event) {
  const input = event.target as HTMLInputElement
  const picked = input.files?.[0]
  input.value = ''
  if (!picked) return
  fileError.value = documentFileError(picked)
  file.value = fileError.value ? null : picked
}

async function submit() {
  errors.value = payableFormErrors(form)
  formError.value = null
  if (Object.keys(errors.value).length) return
  isSubmitting.value = true
  progress.value = 0
  try {
    const { payable, attachmentFailed } = await payables.create(
      formToPayableInput(form), file.value, (percent) => {
        progress.value = percent
      }
    )
    if (attachmentFailed) {
      toast.add({
        title: 'Conta criada, mas o anexo não foi enviado',
        description: 'Tente anexar o arquivo de novo mais tarde.',
        color: 'warning'
      })
    } else {
      toast.add({ title: 'Conta criada', color: 'success' })
    }
    emit('created', payable)
    emit('update:open', false)
  } catch (err) {
    if (!(err instanceof ApiError)) throw err
    errors.value = err.fields
    formError.value = Object.keys(err.fields).length ? null : err.message
  } finally {
    isSubmitting.value = false
  }
}
</script>

<template>
  <UModal
    :open="open"
    title="Nova conta a pagar"
    description="Despesa da clínica com data de vencimento."
    :ui="{ content: 'max-w-xl' }"
    @update:open="emit('update:open', $event)"
  >
    <template #content>
      <UCard>
        <template #header>
          <div class="flex items-start justify-between gap-3">
            <div class="min-w-0">
              <h2 class="text-h1 text-default">
                Nova conta a pagar
              </h2>
              <p class="mt-1 text-body text-muted">
                Despesa da clínica com data de vencimento.
              </p>
            </div>
            <UButton
              variant="ghost"
              color="neutral"
              icon="i-lucide-x"
              aria-label="Fechar"
              @click="emit('update:open', false)"
            />
          </div>
        </template>

        <form
          class="grid grid-cols-1 sm:grid-cols-2 gap-4"
          @submit.prevent="submit"
        >
          <UAlert
            v-if="formError"
            class="sm:col-span-2"
            color="error"
            variant="soft"
            icon="i-lucide-alert-circle"
            :description="formError"
          />
          <UFormField
            label="Descrição"
            name="description"
            required
            class="sm:col-span-2"
            :error="errors.description"
          >
            <UInput
              v-model="form.description"
              autocomplete="off"
              class="w-full"
              data-testid="payable-description"
            />
          </UFormField>
          <UFormField
            label="Fornecedor"
            name="supplier"
            :error="errors.supplier"
          >
            <UInput
              v-model="form.supplier"
              autocomplete="off"
              class="w-full"
              data-testid="payable-supplier"
            />
          </UFormField>
          <UFormField
            label="Categoria"
            name="category"
            :error="errors.category"
          >
            <USelect
              v-model="form.category"
              :items="PAYABLE_CATEGORY_OPTIONS"
              value-key="value"
              class="w-full"
              data-testid="payable-category"
            />
          </UFormField>
          <UFormField
            label="Valor"
            name="amount_cents"
            required
            :error="errors.amount_cents"
          >
            <UInput
              v-model="form.amount"
              inputmode="decimal"
              autocomplete="off"
              placeholder="0,00"
              class="w-full"
              data-testid="payable-amount"
            />
          </UFormField>
          <UFormField
            label="Vencimento"
            name="due_date"
            required
            :error="errors.due_date"
          >
            <UInput
              v-model="form.due_date"
              type="date"
              class="w-full"
              data-testid="payable-due-date"
            />
          </UFormField>
          <UFormField
            label="Forma de pagamento"
            name="method"
            :error="errors.method"
          >
            <USelect
              v-model="form.method"
              :items="PAYMENT_METHOD_OPTIONS"
              value-key="value"
              placeholder="Não informada"
              class="w-full"
              data-testid="payable-method"
            />
          </UFormField>
          <UFormField
            label="Repetição"
            name="recurrence"
            :error="errors.recurrence"
          >
            <USelect
              v-model="form.recurrence"
              :items="[...PAYABLE_RECURRENCE_OPTIONS]"
              value-key="value"
              class="w-full"
              data-testid="payable-recurrence"
            />
          </UFormField>
          <p class="sm:col-span-2 -mt-2 text-caption text-muted">
            Com repetição, a conta do período seguinte é criada com o mesmo valor e dia de vencimento.
          </p>

          <UFormField
            label="Anexo"
            name="attachment"
            class="sm:col-span-2"
            :error="fileError ?? undefined"
          >
            <div class="flex flex-wrap items-center gap-2">
              <UButton
                variant="outline"
                color="neutral"
                icon="i-lucide-paperclip"
                :disabled="isSubmitting"
                @click="fileInput?.click()"
              >
                {{ file ? 'Trocar arquivo' : 'Anexar boleto ou nota fiscal' }}
              </UButton>
              <span
                v-if="file"
                class="inline-flex items-center gap-1 min-w-0 text-body text-default"
              >
                <span class="truncate">{{ file.name }}</span>
                <span class="text-caption text-muted tnum shrink-0">{{ formatFileSize(file.size) }}</span>
                <UButton
                  variant="ghost"
                  color="neutral"
                  size="xs"
                  icon="i-lucide-x"
                  aria-label="Remover anexo"
                  :disabled="isSubmitting"
                  @click="file = null"
                />
              </span>
              <input
                ref="fileInput"
                type="file"
                class="hidden"
                data-testid="payable-file"
                :accept="DOCUMENT_ACCEPT"
                @change="onFilePicked"
              >
            </div>
            <p class="mt-1 text-caption text-muted">
              PDF ou imagem.
            </p>
            <UProgress
              v-if="isSubmitting && file"
              class="mt-2"
              :model-value="progress"
            />
          </UFormField>

          <UFormField
            label="Observações"
            name="notes"
            class="sm:col-span-2"
            :error="errors.notes"
          >
            <UTextarea
              v-model="form.notes"
              :rows="3"
              placeholder="Opcional"
              class="w-full"
              data-testid="payable-notes"
            />
          </UFormField>
          <button
            type="submit"
            class="hidden"
          />
        </form>

        <template #footer>
          <div class="flex justify-end gap-3">
            <UButton
              variant="outline"
              color="neutral"
              @click="emit('update:open', false)"
            >
              Cancelar
            </UButton>
            <UButton
              color="primary"
              variant="solid"
              :loading="isSubmitting"
              data-testid="payable-submit"
              @click="submit"
            >
              Salvar conta
            </UButton>
          </div>
        </template>
      </UCard>
    </template>
  </UModal>
</template>
