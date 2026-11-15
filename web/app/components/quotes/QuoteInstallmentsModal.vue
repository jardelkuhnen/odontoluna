<script setup lang="ts">
/**
 * Define ou edita as parcelas de um orçamento aceito. O gerador divide o total
 * em partes iguais (a sobra vai para a última) com vencimentos mensais; cada
 * linha pode ser ajustada depois. Só salva com a soma igual ao total.
 */
import { ApiError } from '~/composables/useApi'
import type { Installment } from '~/types/installments'

const props = defineProps<{
  open: boolean
  quote: { id: string, number: number, patient_name: string }
  totalCents: number
  /** Recebido até agora, já descontados os estornos. */
  receivedCents: number
  installments: Installment[]
}>()

const emit = defineEmits<{
  'update:open': [value: boolean]
  'saved': []
}>()

const api = useInstallments()
const toast = useToast()

const form = reactive<InstallmentsForm>(newInstallmentsForm(0, ''))
const errors = ref<Record<string, string>>({})
const formError = ref<string | null>(null)
const isSubmitting = ref(false)

const isEditing = computed(() => props.installments.length > 0)
const title = computed(() => isEditing.value ? 'Editar parcelas' : 'Parcelar orçamento')
const sumCents = computed(() => rowsTotalCents(form.rows))
const difference = computed(() => totalDifference(props.totalCents, sumCents.value))
const countOptions = INSTALLMENT_OPTIONS

watch(() => props.open, (isOpen) => {
  if (!isOpen) return
  Object.assign(form, isEditing.value
    ? editInstallmentsForm(props.installments)
    : newInstallmentsForm(props.totalCents, todayInSaoPaulo(new Date())))
  errors.value = {}
  formError.value = null
}, { immediate: true })

/** Mudar um campo do gerador recalcula todas as linhas. */
function regenerate() {
  form.rows = generateRows(props.totalCents, form.count, form.first_due, form.method)
  errors.value = {}
}

function setGenerator(patch: Partial<Pick<InstallmentsForm, 'count' | 'first_due' | 'method'>>) {
  Object.assign(form, patch)
  regenerate()
}

async function submit() {
  if (difference.value.kind !== 'equal') return
  errors.value = installmentsFormErrors(form.rows)
  formError.value = null
  if (Object.keys(errors.value).length) return
  isSubmitting.value = true
  try {
    await api.replace(props.quote.id, rowsToInput(form.rows))
    toast.add({ title: 'Parcelas salvas', color: 'success' })
    emit('saved')
    emit('update:open', false)
  } catch (err) {
    if (!(err instanceof ApiError)) throw err
    errors.value = err.fields
    formError.value = Object.keys(err.fields).length && !err.fields.installments ? null : (err.fields.installments ?? err.message)
  } finally {
    isSubmitting.value = false
  }
}
</script>

<template>
  <UModal
    :open="open"
    :title="title"
    :ui="{ content: 'max-w-[560px]' }"
    @update:open="emit('update:open', $event)"
  >
    <template #content>
      <UCard>
        <template #header>
          <div class="flex items-start justify-between gap-3">
            <div class="min-w-0">
              <h2 class="text-h1 text-default">
                {{ title }}
              </h2>
              <p class="text-body text-muted">
                Orçamento {{ formatQuoteNumber(quote.number) }} · {{ quote.patient_name }}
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
          class="space-y-4"
          @submit.prevent="submit"
        >
          <UAlert
            v-if="formError"
            color="error"
            variant="soft"
            icon="i-lucide-alert-circle"
            :description="formError"
            data-testid="installments-error"
          />

          <dl class="grid grid-cols-2 gap-x-4 gap-y-3 rounded-lg bg-[var(--color-surface-muted)] px-4 py-3">
            <div>
              <dt class="text-caption text-muted">
                Total do orçamento
              </dt>
              <dd class="mt-0.5">
                <Money
                  :cents="totalCents"
                  strong
                />
              </dd>
            </div>
            <div>
              <dt class="text-caption text-muted">
                Já recebido
              </dt>
              <dd
                class="mt-0.5"
                data-testid="installments-received"
              >
                <Money :cents="receivedCents" />
              </dd>
            </div>
          </dl>

          <div>
            <div class="grid grid-cols-1 sm:grid-cols-[112px_minmax(0,1fr)_minmax(0,1fr)] gap-4">
              <UFormField
                label="Parcelas"
                name="count"
                required
              >
                <USelect
                  :model-value="form.count"
                  :items="countOptions"
                  value-key="value"
                  class="w-full"
                  data-testid="installments-count"
                  @update:model-value="setGenerator({ count: $event })"
                />
              </UFormField>
              <UFormField
                label="Primeiro vencimento"
                name="first_due"
                required
              >
                <UInput
                  :model-value="form.first_due"
                  type="date"
                  class="w-full"
                  data-testid="installments-first-due"
                  @update:model-value="setGenerator({ first_due: $event as string })"
                />
              </UFormField>
              <UFormField
                label="Forma de pagamento"
                name="method"
              >
                <USelect
                  :model-value="form.method"
                  :items="PAYMENT_METHOD_OPTIONS"
                  value-key="value"
                  class="w-full"
                  data-testid="installments-method"
                  @update:model-value="setGenerator({ method: $event })"
                />
              </UFormField>
            </div>
            <p class="mt-1 text-caption text-muted">
              As parcelas vencem todo mês no mesmo dia. Mudar estes campos recalcula as linhas abaixo.
            </p>
          </div>

          <div>
            <div
              class="hidden sm:grid grid-cols-[24px_minmax(0,1fr)_120px_150px] gap-x-3 items-center pb-2 text-caption font-semibold text-muted"
              aria-hidden="true"
            >
              <span>Nº</span>
              <span>Vencimento</span>
              <span>Valor (R$)</span>
              <span>Forma</span>
            </div>
            <ul
              class="space-y-3 sm:space-y-2"
              data-testid="installments-rows"
            >
              <li
                v-for="(row, i) in form.rows"
                :key="i"
              >
                <!-- No celular a forma desce para uma segunda linha, em vez de rolar na horizontal. -->
                <div class="grid grid-cols-[24px_minmax(0,1fr)_minmax(0,1fr)] sm:grid-cols-[24px_minmax(0,1fr)_120px_150px] gap-x-3 gap-y-2 items-center">
                  <span class="row-span-2 sm:row-span-1 text-ui text-muted tnum">{{ i + 1 }}</span>
                  <UInput
                    v-model="row.due_date"
                    type="date"
                    class="w-full"
                    :aria-label="`Vencimento da parcela ${i + 1}`"
                    :color="errors[`installments[${i}].due_date`] ? 'error' : undefined"
                  />
                  <UInput
                    v-model="row.amount"
                    inputmode="decimal"
                    autocomplete="off"
                    class="w-full"
                    :ui="{ base: 'text-right tnum' }"
                    :aria-label="`Valor da parcela ${i + 1}`"
                    :color="errors[`installments[${i}].amount_cents`] ? 'error' : undefined"
                  />
                  <USelect
                    v-model="row.method"
                    :items="PAYMENT_METHOD_OPTIONS"
                    value-key="value"
                    class="w-full col-span-2 sm:col-span-1"
                    :aria-label="`Forma de pagamento da parcela ${i + 1}`"
                  />
                </div>
                <p
                  v-for="field in ['due_date', 'amount_cents']"
                  :key="field"
                  class="mt-1 pl-9 text-caption text-[var(--color-danger-text)]"
                >
                  {{ errors[`installments[${i}].${field}`] }}
                </p>
              </li>
            </ul>
          </div>

          <div class="flex flex-wrap items-center justify-between gap-2 border-t border-[var(--color-border-subtle)] pt-3">
            <span class="text-body text-muted">Soma das parcelas</span>
            <div class="flex items-center gap-3">
              <span
                class="inline-flex items-center gap-1 text-caption font-medium"
                :class="difference.kind === 'equal' ? 'text-[var(--color-success-text)]' : 'text-[var(--color-danger-text)]'"
                data-testid="installments-difference"
              >
                <UIcon
                  :name="difference.kind === 'equal' ? 'i-lucide-check' : 'i-lucide-alert-circle'"
                  class="w-3.5 h-3.5"
                  aria-hidden="true"
                />
                {{ totalDifferenceText(difference) }}
              </span>
              <Money
                :cents="sumCents"
                strong
              />
            </div>
          </div>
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
              :loading="isSubmitting"
              :disabled="difference.kind !== 'equal'"
              data-testid="installments-submit"
              @click="submit"
            >
              Salvar parcelas
            </UButton>
          </div>
        </template>
      </UCard>
    </template>
  </UModal>
</template>
