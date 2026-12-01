<script setup lang="ts">
/**
 * /quotes/[id] — editor e decisão do orçamento. Em rascunho, admin e
 * dentista editam dados e itens e salvam tudo de uma vez (PUT); nos demais
 * estados a página é leitura, com as ações de estado permitidas. Preços,
 * subtotal e total são da API; o total na tela é só prévia.
 *
 * Itens e dados só vão para a API ao salvar. Para não perder edições:
 * "Imprimir" salva antes de abrir a impressão, sair da página com alterações
 * pendentes pede confirmação e fechar a aba dispara o aviso do navegador.
 */
import type { Quote, QuoteAction } from '~/types/api'
import { ApiError } from '~/composables/useApi'

const route = useRoute()
const quotesApi = useQuotes()
const appointments = useAppointments()
const auth = useAuth()
const toast = useToast()

const quoteId = computed(() => String(route.params.id))

// 404 (inclusive de outra clínica) vira null: a página mostra "não encontrado".
const { data: quote, status, error } = await useAsyncData(
  () => `quote:${quoteId.value}`,
  async () => {
    try {
      return await quotesApi.get(quoteId.value)
    } catch (err) {
      if (err instanceof ApiError && err.status === 404) return null
      throw err
    }
  }
)
const { data: professionals } = await useAsyncData(
  'quotes:professionals',
  () => appointments.professionals(),
  { default: () => [] }
)

const notFound = computed(() => quote.value === null && !error.value)
const canWrite = computed(() => auth.hasRole(...QUOTE_WRITE_ROLES))
const isEditable = computed(() => canWrite.value && !!quote.value && isQuoteEditable(quote.value.status, quote.value.plan_id))
const actions = computed(() => canWrite.value && quote.value ? quoteActions(quote.value.status) : [])
const dentistItems = computed(() => {
  const items = professionals.value.map(p => ({ value: p.id, label: p.name }))
  const q = quote.value
  // Dentista que saiu da clínica continua visível no orçamento antigo.
  if (q && !items.some(i => i.value === q.dentist_id)) {
    items.unshift({ value: q.dentist_id, label: q.dentist_name ?? 'Dentista removido' })
  }
  return items
})

useSeoMeta({
  title: () => quote.value ? `Orçamento ${formatQuoteNumber(quote.value.number)} · OdontoLuna` : 'Orçamento · OdontoLuna'
})

// --- Formulário ---------------------------------------------------------

const form = reactive<QuoteForm>({
  patient_id: '', dentist_id: '', valid_until: '', notes: '', discount: '', items: []
})
const fieldErrors = ref<Record<string, string>>({})
const formError = ref<string | null>(null)
const isDirty = ref(false)

function load(q: Quote) {
  Object.assign(form, quoteToForm(q))
  fieldErrors.value = {}
  formError.value = null
  isDirty.value = false
}

watch(quote, (q) => {
  if (q) load(q)
}, { immediate: true })

// Síncrono, para que o `isDirty = false` de load() (depois de preencher) prevaleça.
watch(form, () => {
  isDirty.value = true
}, { deep: true, flush: 'sync' })

const totals = computed(() => isEditable.value
  ? formTotals(form)
  : { subtotal: quote.value?.subtotal_cents ?? 0, total: quote.value?.total_cents ?? 0 })
const discountCents = computed(() => isEditable.value
  ? parseDiscount(form.discount) ?? 0
  : quote.value?.discount_cents ?? 0)

// --- Itens --------------------------------------------------------------

const isItemOpen = ref(false)
const editingIndex = ref<number | null>(null)
const editingItem = computed(() => editingIndex.value === null ? null : form.items[editingIndex.value] ?? null)

function addItem() {
  editingIndex.value = null
  isItemOpen.value = true
}

function editItem(i: number) {
  editingIndex.value = i
  isItemOpen.value = true
}

function onItemSaved(item: QuoteItemForm) {
  if (editingIndex.value === null) form.items.push(item)
  else form.items.splice(editingIndex.value, 1, item)
}

// Remover pede confirmação: o item só sai do formulário depois do "Remover item".
const removingIndex = ref<number | null>(null)
const removingItem = computed(() => removingIndex.value === null ? null : form.items[removingIndex.value] ?? null)

function removeItem(i: number) {
  removingIndex.value = i
}

function confirmRemoveItem() {
  if (removingIndex.value !== null) form.items.splice(removingIndex.value, 1)
  removingIndex.value = null
}

// --- Gravar e decidir ---------------------------------------------------

const isSaving = ref(false)
const isActing = ref<QuoteAction | null>(null)
const isRejectOpen = ref(false)
const rejectError = ref('')

function showError(err: unknown, fallback: string): string | null {
  if (!(err instanceof ApiError)) {
    toast.add({ title: 'Erro', description: fallback, color: 'error' })
    throw err
  }
  fieldErrors.value = err.fields
  // 403/5xx/rede já viram aviso no useApi; aqui fica o que é do formulário.
  return Object.keys(err.fields).length ? null : err.message
}

/** Grava o rascunho; devolve se deu certo. */
async function save(): Promise<boolean> {
  if (!quote.value) return false
  fieldErrors.value = quoteFormErrors(form)
  formError.value = null
  if (Object.keys(fieldErrors.value).length) return false
  isSaving.value = true
  try {
    quote.value = await quotesApi.update(quote.value.id, formToQuoteInput(form))
    // Já, sem esperar o watch(quote): a navegação logo após salvar não pede confirmação.
    isDirty.value = false
    toast.add({ title: 'Orçamento salvo', color: 'success' })
    return true
  } catch (err) {
    formError.value = showError(err, 'Não foi possível salvar o orçamento.')
    return false
  } finally {
    isSaving.value = false
  }
}

async function act(action: QuoteAction, reason?: string) {
  if (!quote.value) return
  if (action === 'reject' && !reason) {
    rejectError.value = ''
    isRejectOpen.value = true
    return
  }
  // Apresentar vale para o que está na tela: grava as edições antes.
  if (action === 'present' && isDirty.value && !(await save())) return
  isActing.value = action
  try {
    quote.value = await quotesApi.transition(quote.value.id, action, reason)
    toast.add({ title: ACTION_DONE[action], color: 'success' })
    isRejectOpen.value = false
  } catch (err) {
    const message = showError(err, 'Não foi possível mudar o estado do orçamento.')
    if (action === 'reject') rejectError.value = message ?? fieldErrors.value.reason ?? ''
    else formError.value = message
  } finally {
    isActing.value = null
  }
}

const ACTION_DONE: Record<QuoteAction, string> = {
  present: 'Orçamento apresentado',
  accept: 'Orçamento aceito',
  reject: 'Orçamento recusado',
  reopen: 'Orçamento reaberto como rascunho'
}

// --- Alterações pendentes -----------------------------------------------

const hasUnsavedChanges = computed(() => isEditable.value && isDirty.value)

/** Salva o que está pendente e abre a impressão; se salvar falhar, fica. */
async function printQuote() {
  if (!quote.value) return
  if (hasUnsavedChanges.value && !(await save())) return
  await navigateTo(`/quotes/${quote.value.id}/print`)
}

/**
 * "Imprimir" é um link real. O clique normal salva antes (printQuote); o do
 * meio ou com Ctrl/Cmd/Shift deixa o navegador abrir outra aba, que mostra a
 * versão salva: não dá para salvar antes de a aba carregar, então só avisa.
 */
function onPrintClick(e: MouseEvent) {
  if (e.button === 0 && !e.ctrlKey && !e.metaKey && !e.shiftKey && !e.altKey) {
    e.preventDefault()
    return printQuote()
  }
  warnPrintsSavedVersion()
}

function onPrintAuxClick(e: MouseEvent) {
  if (e.button === 1) warnPrintsSavedVersion()
}

function warnPrintsSavedVersion() {
  if (!hasUnsavedChanges.value) return
  toast.add({
    title: 'A impressão mostra a versão salva',
    description: 'As alterações não salvas não aparecem na outra aba. Salve o orçamento e imprima de novo.',
    color: 'warning'
  })
}

const isLeaveOpen = ref(false)
let resolveLeave: ((leave: boolean) => void) | null = null

function confirmLeave(): boolean | Promise<boolean> {
  if (!hasUnsavedChanges.value) return true
  isLeaveOpen.value = true
  return new Promise<boolean>((resolve) => {
    resolveLeave = resolve
  })
}

onBeforeRouteLeave(confirmLeave)
// /quotes/a → /quotes/b fica na mesma rota: só o guard de update vê a troca.
onBeforeRouteUpdate((to, from) => to.path === from.path || confirmLeave())

function finishLeave(leave: boolean) {
  isLeaveOpen.value = false
  const resolve = resolveLeave
  resolveLeave = null
  resolve?.(leave)
}

async function saveAndLeave() {
  finishLeave(await save())
}

function onBeforeUnload(e: BeforeUnloadEvent) {
  if (!hasUnsavedChanges.value) return
  e.preventDefault()
  // Navegadores antigos só mostram o aviso com returnValue preenchido.
  e.returnValue = ''
}

onMounted(() => window.addEventListener('beforeunload', onBeforeUnload))
onBeforeUnmount(() => {
  window.removeEventListener('beforeunload', onBeforeUnload)
  // Página desmontada com o modal aberto (ex.: logout): não deixa a navegação presa.
  finishLeave(false)
})

const actionColor = (a: QuoteAction) => a === 'accept' ? 'success' : a === 'reject' ? 'error' : a === 'present' ? 'primary' : 'neutral'

function itemError(i: number, field: string): string | undefined {
  return fieldErrors.value[`items[${i}].${field}`]
}
</script>

<template>
  <div class="space-y-4">
    <div
      v-if="status === 'pending' && !quote"
      class="space-y-4"
    >
      <USkeleton class="h-14 w-full" />
      <USkeleton class="h-96 w-full" />
    </div>

    <UCard v-else-if="!quote">
      <EmptyState
        :icon="notFound ? 'i-lucide-file-x' : 'i-lucide-alert-circle'"
        :title="notFound ? 'Orçamento não encontrado' : 'Não foi possível carregar o orçamento'"
        :description="notFound ? 'O orçamento não existe ou não pertence a esta clínica.' : 'Tente novamente em instantes.'"
      >
        <template #actions>
          <UButton
            variant="soft"
            color="neutral"
            icon="i-lucide-arrow-left"
            to="/quotes"
          >
            Voltar para orçamentos
          </UButton>
        </template>
      </EmptyState>
    </UCard>

    <template v-else>
      <DetailPageHeader
        :title="`Orçamento ${formatQuoteNumber(quote.number)}`"
        :back-to="{ to: '/quotes', label: 'Orçamentos' }"
      >
        <template #status>
          <QuoteStatusBadge :status="quote.status" />
        </template>
        <template #subtitle>
          <NuxtLink
            :to="`/patients/${quote.patient_id}`"
            class="text-body text-primary"
          >
            {{ quote.patient_name }}
          </NuxtLink>
        </template>
        <template #actions>
          <div class="flex flex-wrap items-center gap-2">
            <UBadge
              v-if="hasUnsavedChanges"
              color="warning"
              variant="soft"
              icon="i-lucide-circle-dot"
              data-testid="unsaved-changes"
            >
              Alterações não salvas
            </UBadge>
            <UButton
              color="neutral"
              variant="outline"
              icon="i-lucide-printer"
              :to="`/quotes/${quote.id}/print`"
              :loading="isSaving"
              :disabled="!!isActing"
              data-testid="print-quote"
              @click="onPrintClick"
              @auxclick="onPrintAuxClick"
            >
              Imprimir
            </UButton>
            <UButton
              v-if="isEditable"
              :color="isDirty ? 'primary' : 'neutral'"
              variant="outline"
              icon="i-lucide-save"
              :loading="isSaving"
              :disabled="!isDirty"
              data-testid="save-quote"
              @click="save"
            >
              Salvar
            </UButton>
            <UButton
              v-for="a in actions"
              :key="a.action"
              :color="actionColor(a.action)"
              :variant="a.action === 'present' || a.action === 'accept' ? 'solid' : 'outline'"
              :icon="a.icon"
              :loading="isActing === a.action"
              :disabled="isSaving || !!isActing"
              :data-testid="`quote-${a.action}`"
              @click="act(a.action)"
            >
              {{ a.label }}
            </UButton>
          </div>
        </template>
      </DetailPageHeader>

      <UAlert
        v-if="formError"
        color="error"
        variant="soft"
        icon="i-lucide-alert-circle"
        :description="formError"
      />
      <UAlert
        v-if="quote.plan_id"
        color="info"
        variant="soft"
        icon="i-lucide-clipboard-check"
        title="Orçamento gerado do plano de tratamento"
        data-testid="plan-managed-alert"
      >
        <template #description>
          Para mudar os itens, edite o <NuxtLink
            :to="`/plans/${quote.plan_id}`"
            class="text-primary underline"
          >
            plano de tratamento
          </NuxtLink>.
        </template>
      </UAlert>
      <UAlert
        v-if="quote.status === 'rejected' && quote.rejection_reason"
        color="error"
        variant="soft"
        icon="i-lucide-x-circle"
        title="Orçamento recusado"
        :description="quote.rejection_reason"
      />
      <UAlert
        v-else-if="quote.status === 'accepted'"
        color="success"
        variant="soft"
        icon="i-lucide-check-circle"
        :title="`Aceito em ${formatDate(quote.decided_at)}`"
        description="Orçamento aceito não pode mais ser alterado."
      />

      <div class="grid grid-cols-1 lg:grid-cols-3 gap-3 lg:gap-4 items-start">
        <div class="lg:col-span-2 space-y-3 lg:space-y-4 min-w-0">
          <SectionCard
            icon="i-lucide-list-checks"
            title="Itens"
          >
            <template
              v-if="isEditable"
              #actions
            >
              <UButton
                size="xs"
                variant="soft"
                color="primary"
                icon="i-lucide-plus"
                data-testid="add-item"
                @click="addItem"
              >
                Adicionar item
              </UButton>
            </template>

            <p
              v-if="!form.items.length"
              class="text-body text-muted"
            >
              Nenhum item. {{ isEditable ? 'Adicione procedimentos do catálogo.' : '' }}
            </p>
            <ul
              v-else
              class="divide-y divide-[var(--color-border)] -my-2"
              data-testid="quote-items"
            >
              <li
                v-for="(it, i) in form.items"
                :key="i"
                class="py-2 flex items-start justify-between gap-3"
              >
                <div class="min-w-0">
                  <p class="text-ui text-default">
                    {{ it.description || it.name }}
                    <span
                      v-if="it.tooth"
                      class="text-caption text-muted tnum"
                    >· dente {{ it.tooth }}</span>
                  </p>
                  <p
                    v-if="it.informational"
                    class="text-caption text-muted"
                    data-testid="informational-item"
                  >
                    Informativo · não entra no total
                  </p>
                  <p
                    v-else
                    class="text-caption text-muted tnum"
                  >
                    {{ it.quantity }} × {{ formatMoney(it.unit_price_cents) }}<template v-if="parseDiscount(it.discount)">
                      − {{ formatMoney(parseDiscount(it.discount) ?? 0) }}
                    </template>
                  </p>
                  <p
                    v-for="f in ['procedure_id', 'tooth', 'quantity', 'discount_cents']"
                    :key="f"
                    class="text-caption text-[var(--color-danger-text)]"
                  >
                    {{ itemError(i, f) }}
                  </p>
                </div>
                <div class="flex items-center gap-1 shrink-0">
                  <Money
                    v-if="!it.informational"
                    :cents="itemFormLineTotal(it)"
                    strong
                  />
                  <template v-if="isEditable">
                    <UButton
                      variant="ghost"
                      color="neutral"
                      size="xs"
                      icon="i-lucide-pencil"
                      aria-label="Editar item"
                      @click="editItem(i)"
                    />
                    <UButton
                      variant="ghost"
                      color="error"
                      size="xs"
                      icon="i-lucide-trash-2"
                      aria-label="Remover item"
                      @click="removeItem(i)"
                    />
                  </template>
                </div>
              </li>
            </ul>
          </SectionCard>

          <QuoteInstallmentsCard
            v-if="quote.status === 'accepted'"
            :quote="quote"
          />

          <SectionCard
            icon="i-lucide-notebook-pen"
            title="Dados do orçamento"
          >
            <div
              v-if="isEditable"
              class="grid grid-cols-1 sm:grid-cols-2 gap-4"
            >
              <UFormField
                label="Dentista"
                name="dentist_id"
                required
                :error="fieldErrors.dentist_id"
              >
                <USelect
                  v-model="form.dentist_id"
                  :items="dentistItems"
                  class="w-full"
                />
              </UFormField>
              <UFormField
                label="Válido até"
                name="valid_until"
                hint="Opcional"
                :error="fieldErrors.valid_until"
              >
                <UInput
                  v-model="form.valid_until"
                  type="date"
                  class="w-full"
                />
              </UFormField>
              <UFormField
                label="Desconto do orçamento (R$)"
                name="discount_cents"
                :error="fieldErrors.discount_cents"
              >
                <CurrencyInput
                  v-model="form.discount"
                  placeholder="0,00"
                  class="w-full"
                  data-testid="quote-discount"
                />
              </UFormField>
              <UFormField
                label="Observações"
                name="notes"
                hint="Opcional"
                class="sm:col-span-2"
                :error="fieldErrors.notes"
              >
                <UTextarea
                  v-model="form.notes"
                  maxlength="2000"
                  :rows="3"
                  class="w-full"
                />
              </UFormField>
            </div>
            <dl
              v-else
              class="grid grid-cols-1 sm:grid-cols-2 gap-3"
            >
              <DataField label="Dentista">
                {{ quote.dentist_name ?? '—' }}
              </DataField>
              <DataField label="Válido até">
                {{ formatDate(quote.valid_until) || '—' }}
              </DataField>
              <DataField
                label="Observações"
                class="sm:col-span-2"
              >
                {{ quote.notes || '—' }}
              </DataField>
            </dl>
          </SectionCard>
        </div>

        <div class="space-y-3 lg:space-y-4 min-w-0">
          <SectionCard
            icon="i-lucide-calculator"
            title="Totais"
          >
            <dl class="space-y-2 text-body">
              <div class="flex justify-between">
                <dt class="text-muted">
                  Subtotal
                </dt>
                <dd><Money :cents="totals.subtotal" /></dd>
              </div>
              <div class="flex justify-between">
                <dt class="text-muted">
                  Desconto
                </dt>
                <dd><Money :cents="-discountCents" /></dd>
              </div>
              <div class="flex justify-between border-t border-[var(--color-border)] pt-2 text-ui">
                <dt>Total</dt>
                <dd data-testid="quote-total">
                  <Money
                    :cents="totals.total"
                    strong
                  />
                </dd>
              </div>
            </dl>
          </SectionCard>
          <QuotePaymentsCard
            v-if="quote.status === 'accepted'"
            :quote="quote"
          />
        </div>
      </div>

      <QuoteItemModal
        v-model:open="isItemOpen"
        :item="editingItem"
        @save="onItemSaved"
      />
      <QuoteItemRemoveModal
        :open="removingItem !== null"
        :description="removingItem?.description || removingItem?.name || ''"
        @update:open="(open) => { if (!open) removingIndex = null }"
        @confirm="confirmRemoveItem"
      />
      <QuoteRejectModal
        v-model:open="isRejectOpen"
        :loading="isActing === 'reject'"
        :error="rejectError"
        @confirm="(reason) => act('reject', reason)"
      />
      <UModal
        :open="isLeaveOpen"
        title="Alterações não salvas"
        @update:open="(open) => { if (!open) finishLeave(false) }"
      >
        <template #content>
          <UCard data-testid="leave-confirm">
            <template #header>
              <h2 class="text-h1 text-default">
                Alterações não salvas
              </h2>
            </template>
            <p class="text-body text-default">
              Há alterações não salvas no orçamento. Deseja salvar antes de sair, sair sem salvar ou continuar editando?
            </p>
            <template #footer>
              <div class="flex flex-col-reverse sm:flex-row sm:justify-end gap-3">
                <UButton
                  variant="outline"
                  color="neutral"
                  data-testid="leave-stay"
                  @click="finishLeave(false)"
                >
                  Continuar editando
                </UButton>
                <UButton
                  variant="soft"
                  color="error"
                  :disabled="isSaving"
                  data-testid="leave-discard"
                  @click="finishLeave(true)"
                >
                  Sair sem salvar
                </UButton>
                <UButton
                  color="primary"
                  icon="i-lucide-save"
                  :loading="isSaving"
                  data-testid="leave-save"
                  @click="saveAndLeave"
                >
                  Salvar e sair
                </UButton>
              </div>
            </template>
          </UCard>
        </template>
      </UModal>
    </template>
  </div>
</template>
