<script setup lang="ts">
/**
 * /plans/[id] — editor e ciclo do plano de tratamento. Em rascunho, admin e
 * dentista editam os dados e os itens (cada mudança vai direto à API, que
 * regenera o orçamento em rascunho); no plano ativo só se acrescentam itens
 * (orçamento complementar) e se lançam reajustes da manutenção. A recepção
 * só consulta. Preços, totais e orçamentos são da API.
 */
import type { PlanAction, PlanCloseReason, PlanItem, Quote, TreatmentPlan } from '~/types/api'
import { ApiError } from '~/composables/useApi'

const route = useRoute()
const plansApi = useTreatmentPlans()
const quotesApi = useQuotes()
const appointments = useAppointments()
const auth = useAuth()
const toast = useToast()

const planId = computed(() => String(route.params.id))

// 404 (inclusive de outra clínica) vira null: a página mostra "não encontrado".
const { data: plan, status, error } = await useAsyncData(
  () => `plan:${planId.value}`,
  async () => {
    try {
      return await plansApi.get(planId.value)
    } catch (err) {
      if (err instanceof ApiError && err.status === 404) return null
      throw err
    }
  }
)
const { data: professionals } = await useAsyncData(
  'plans:professionals',
  () => appointments.professionals(),
  { default: () => [] }
)
// Orçamentos gerados do plano (a lista de orçamentos não filtra por plano).
const { data: planQuotes, refresh: refreshQuotes } = await useAsyncData(
  () => `plan:${planId.value}:quotes`,
  async (): Promise<Quote[]> => {
    if (!plan.value) return []
    const res = await quotesApi.list({ status: '', patientId: plan.value.patient_id, page: 1, pageSize: 100 })
    return res.data.filter(q => q.plan_id === planId.value)
  },
  { default: () => [] }
)

// Cobranças das visitas de manutenção do plano (uma por sessão, com o valor congelado).
const visitChargesApi = useVisitCharges()
const { data: visitCharges } = await useAsyncData(
  () => `plan:${planId.value}:visit-charges`,
  async () => activeCharges(await visitChargesApi.list({ planId: planId.value })),
  { default: () => [] }
)
const chargesOf = (itemId: string) => visitCharges.value.filter(c => c.item_id === itemId)

// Próxima manutenção: a recepção também agenda (AGENTS.md §7), só em plano ativo.
const isMaintenanceOpen = ref(false)
const canSchedule = computed(() => plan.value?.status === 'active')

async function onMaintenanceScheduled() {
  plan.value = await plansApi.get(planId.value)
}

const notFound = computed(() => plan.value === null && !error.value)
const canWrite = computed(() => auth.hasRole(...PLAN_WRITE_ROLES))
const isEditable = computed(() => canWrite.value && !!plan.value && isPlanEditable(plan.value.status))
const canAdd = computed(() => canWrite.value && !!plan.value && canAddPlanItem(plan.value.status))
const canAdjust = computed(() => canWrite.value && !!plan.value && !['completed', 'closed'].includes(plan.value.status))
const actions = computed(() => canWrite.value && plan.value ? planActions(plan.value.status) : [])
const items = computed(() => plan.value?.items ?? [])
const today = computed(() => todayInSaoPaulo(new Date()))
const dentistItems = computed(() => {
  const list = professionals.value.map(p => ({ value: p.id, label: p.name }))
  const p = plan.value
  // Dentista que saiu da clínica continua visível no plano antigo.
  if (p && !list.some(i => i.value === p.dentist_id)) {
    list.unshift({ value: p.dentist_id, label: p.dentist_name ?? 'Dentista removido' })
  }
  return list
})
const dentistName = (id: string | null) => id ? professionals.value.find(p => p.id === id)?.name ?? null : null

useSeoMeta({
  title: () => plan.value ? `Plano ${formatPlanNumber(plan.value.number)} · OdontoLuna` : 'Plano · OdontoLuna'
})

// --- Dados do plano -----------------------------------------------------

const form = reactive<PlanForm>(emptyPlanForm())
const fieldErrors = ref<Record<string, string>>({})
const formError = ref<string | null>(null)
const isDirty = ref(false)

function load(p: TreatmentPlan) {
  Object.assign(form, planToForm(p))
  fieldErrors.value = {}
  formError.value = null
  isDirty.value = false
}

watch(plan, (p) => {
  if (p) load(p)
}, { immediate: true })

// Síncrono, para que o `isDirty = false` de load() (depois de preencher) prevaleça.
watch(form, () => {
  isDirty.value = true
}, { deep: true, flush: 'sync' })

function showError(err: unknown, fallback: string): string | null {
  if (!(err instanceof ApiError)) {
    toast.add({ title: 'Erro', description: fallback, color: 'error' })
    throw err
  }
  fieldErrors.value = err.fields
  // 403/5xx/rede já viram aviso no useApi; aqui fica o que é do formulário.
  return Object.keys(err.fields).length ? null : err.message
}

const isSaving = ref(false)

async function save() {
  if (!plan.value) return
  fieldErrors.value = planFormErrors(form)
  formError.value = null
  if (Object.keys(fieldErrors.value).length) return
  isSaving.value = true
  try {
    plan.value = await plansApi.update(plan.value.id, formToPlanInput(form))
    toast.add({ title: 'Plano salvo', color: 'success' })
    await refreshQuotes()
  } catch (err) {
    formError.value = showError(err, 'Não foi possível salvar o plano.')
  } finally {
    isSaving.value = false
  }
}

// --- Itens --------------------------------------------------------------

const isItemOpen = ref(false)
const editing = ref<PlanItem | null>(null)
const editingForm = computed(() => editing.value ? planItemToForm(editing.value) : null)
const itemErrors = ref<Record<string, string>>({})
const isItemSaving = ref(false)

function addItem() {
  editing.value = null
  itemErrors.value = {}
  isItemOpen.value = true
}

function editItem(it: PlanItem) {
  editing.value = it
  itemErrors.value = {}
  isItemOpen.value = true
}

async function onItemSave(f: PlanItemForm) {
  if (!plan.value) return
  isItemSaving.value = true
  itemErrors.value = {}
  try {
    const input = formToItemInput(f)
    plan.value = editing.value
      ? await plansApi.updateItem(plan.value.id, editing.value.id, input)
      : await plansApi.addItem(plan.value.id, input)
    toast.add({ title: editing.value ? 'Item atualizado' : 'Item adicionado', color: 'success' })
    isItemOpen.value = false
    await refreshQuotes()
  } catch (err) {
    formError.value = showError(err, 'Não foi possível salvar o item.')
    itemErrors.value = fieldErrors.value
    if (formError.value) isItemOpen.value = false
  } finally {
    isItemSaving.value = false
  }
}

async function removeItem(it: PlanItem) {
  if (!plan.value) return
  try {
    await plansApi.deleteItem(plan.value.id, it.id)
    plan.value = await plansApi.get(plan.value.id)
    await refreshQuotes()
  } catch (err) {
    formError.value = showError(err, 'Não foi possível remover o item.')
  }
}

// --- Reajuste da manutenção --------------------------------------------

const isPriceOpen = ref(false)
const priceItem = ref<PlanItem | null>(null)
const priceErrors = ref<Record<string, string>>({})
const isPriceSaving = ref(false)

function adjustPrice(it: PlanItem) {
  priceItem.value = it
  priceErrors.value = {}
  isPriceOpen.value = true
}

async function onPriceSave(input: { price_cents: number, starts_on: string }) {
  if (!plan.value || !priceItem.value) return
  isPriceSaving.value = true
  priceErrors.value = {}
  try {
    plan.value = await plansApi.addPrice(plan.value.id, priceItem.value.id, input)
    toast.add({ title: 'Reajuste lançado', color: 'success' })
    isPriceOpen.value = false
  } catch (err) {
    const message = showError(err, 'Não foi possível lançar o reajuste.')
    priceErrors.value = message ? { starts_on: message } : fieldErrors.value
  } finally {
    isPriceSaving.value = false
  }
}

async function deletePrice(it: PlanItem, priceId: string) {
  if (!plan.value) return
  try {
    plan.value = await plansApi.deletePrice(plan.value.id, it.id, priceId)
    toast.add({ title: 'Reajuste apagado', color: 'success' })
  } catch (err) {
    formError.value = showError(err, 'Não foi possível apagar o reajuste.')
  }
}

// --- Ciclo --------------------------------------------------------------

const isActing = ref<PlanAction | null>(null)
const isCloseOpen = ref(false)
const closeError = ref('')

const ACTION_DONE: Record<PlanAction, string> = {
  confirm: 'Orçamento gerado',
  complete: 'Plano concluído',
  close: 'Plano encerrado',
  reopen: 'Plano reaberto'
}

const actionColor = (a: PlanAction) => a === 'confirm' ? 'primary' : a === 'complete' ? 'success' : a === 'close' ? 'error' : 'neutral'

async function act(action: PlanAction, reason?: PlanCloseReason) {
  if (!plan.value) return
  if (action === 'close' && !reason) {
    closeError.value = ''
    isCloseOpen.value = true
    return
  }
  isActing.value = action
  try {
    plan.value = await plansApi.transition(plan.value.id, action, reason)
    toast.add({ title: ACTION_DONE[action], color: 'success' })
    isCloseOpen.value = false
    await refreshQuotes()
  } catch (err) {
    const message = showError(err, 'Não foi possível mudar o estado do plano.')
    if (action === 'close') closeError.value = message ?? ''
    else formError.value = message
  } finally {
    isActing.value = null
  }
}

const quoteTotals = computed(() => planFixedTotalCents(items.value))
</script>

<template>
  <div class="space-y-4">
    <div
      v-if="status === 'pending' && !plan"
      class="space-y-4"
    >
      <USkeleton class="h-14 w-full" />
      <USkeleton class="h-96 w-full" />
    </div>

    <UCard v-else-if="!plan">
      <EmptyState
        :icon="notFound ? 'i-lucide-file-x' : 'i-lucide-alert-circle'"
        :title="notFound ? 'Plano não encontrado' : 'Não foi possível carregar o plano'"
        :description="notFound ? 'O plano não existe ou não pertence a esta clínica.' : 'Tente novamente em instantes.'"
      >
        <template #actions>
          <UButton
            variant="soft"
            color="neutral"
            icon="i-lucide-arrow-left"
            to="/plans"
          >
            Voltar para planos
          </UButton>
        </template>
      </EmptyState>
    </UCard>

    <template v-else>
      <DetailPageHeader
        :title="`Plano ${formatPlanNumber(plan.number)}`"
        :back-to="{ to: '/plans', label: 'Planos' }"
      >
        <template #status>
          <PlanStatusBadge
            :status="plan.status"
            :reason="plan.close_reason"
          />
        </template>
        <template #subtitle>
          <NuxtLink
            :to="`/patients/${plan.patient_id}`"
            class="text-body text-primary"
          >
            {{ plan.patient_name }}
          </NuxtLink>
        </template>
        <template #actions>
          <div class="flex flex-wrap gap-2">
            <UButton
              v-if="isEditable"
              color="neutral"
              variant="outline"
              icon="i-lucide-save"
              :loading="isSaving"
              :disabled="!isDirty"
              data-testid="save-plan"
              @click="save"
            >
              Salvar
            </UButton>
            <UButton
              v-for="a in actions"
              :key="a.action"
              :color="actionColor(a.action)"
              :variant="a.action === 'confirm' || a.action === 'complete' ? 'solid' : 'outline'"
              :icon="a.icon"
              :loading="isActing === a.action"
              :disabled="isSaving || !!isActing || (a.action === 'confirm' && !items.length) || (a.action === 'confirm' && isDirty)"
              :data-testid="`plan-${a.action}`"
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
        v-if="plan.status === 'pending'"
        color="warning"
        variant="soft"
        icon="i-lucide-hourglass"
        title="Aguardando o aceite do orçamento"
        description="O plano fica ativo quando o orçamento for aceito. Para editar, reabra o orçamento como rascunho."
      />
      <UAlert
        v-else-if="plan.status === 'closed' && plan.close_reason"
        color="error"
        variant="soft"
        icon="i-lucide-x-circle"
        :title="`Plano encerrado · ${CLOSE_REASON_LABEL[plan.close_reason]}`"
      />

      <div class="grid grid-cols-1 lg:grid-cols-3 gap-3 lg:gap-4 items-start">
        <div class="lg:col-span-2 space-y-3 lg:space-y-4 min-w-0">
          <SectionCard
            icon="i-lucide-list-checks"
            title="Itens"
          >
            <template
              v-if="canAdd"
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
              v-if="!items.length"
              class="text-body text-muted"
            >
              Nenhum item. {{ canAdd ? 'Adicione procedimentos do catálogo.' : '' }}
            </p>
            <ul
              v-else
              class="divide-y divide-[var(--color-border)] -my-2"
              data-testid="plan-items"
            >
              <li
                v-for="it in items"
                :key="it.id"
                class="py-3 space-y-2"
                :data-testid="`plan-item-${it.item_type}`"
              >
                <div class="flex items-start justify-between gap-3">
                  <div class="min-w-0">
                    <p class="text-ui text-default">
                      {{ it.description }}
                      <span
                        v-if="it.tooth"
                        class="text-caption text-muted tnum"
                      >· dente {{ it.tooth }}</span>
                    </p>
                    <p
                      v-if="it.item_type === 'fixed'"
                      class="text-caption text-muted tnum"
                    >
                      {{ it.sessions }} {{ it.sessions === 1 ? 'sessão' : 'sessões' }} × {{ formatMoney(it.unit_price_cents ?? 0) }}<template v-if="it.discount_cents">
                        − {{ formatMoney(it.discount_cents) }}
                      </template>
                    </p>
                    <p
                      v-else
                      class="text-caption text-muted tnum"
                    >
                      Manutenção {{ intervalLabel(it.interval_days ?? 0) }} · <Money :cents="it.current_price_cents" /> por visita (não entra no total)
                    </p>
                    <p
                      v-if="it.dentist_id"
                      class="text-caption text-muted"
                    >
                      {{ dentistName(it.dentist_id) ?? 'Dentista removido' }}
                    </p>
                    <p
                      class="text-caption tnum"
                      :class="it.done ? 'text-[var(--color-success-text)]' : 'text-muted'"
                      data-testid="item-progress"
                    >
                      {{ itemProgressLabel(it) }}
                    </p>
                  </div>
                  <div class="flex items-center gap-1 shrink-0">
                    <Money
                      v-if="it.item_type === 'fixed'"
                      :cents="it.total_cents"
                      strong
                    />
                    <template v-if="isEditable">
                      <UButton
                        variant="ghost"
                        color="neutral"
                        size="xs"
                        icon="i-lucide-pencil"
                        aria-label="Editar item"
                        @click="editItem(it)"
                      />
                      <UButton
                        variant="ghost"
                        color="error"
                        size="xs"
                        icon="i-lucide-trash-2"
                        aria-label="Remover item"
                        @click="removeItem(it)"
                      />
                    </template>
                  </div>
                </div>

                <div
                  v-if="it.item_type === 'maintenance'"
                  class="rounded-token-md bg-surface-muted px-3 py-2 space-y-2"
                  data-testid="price-history"
                >
                  <div class="flex items-center justify-between gap-3">
                    <span class="text-caption uppercase tracking-wide text-subtle">Histórico de preço</span>
                    <UButton
                      v-if="canAdjust"
                      size="xs"
                      variant="soft"
                      color="primary"
                      icon="i-lucide-trending-up"
                      data-testid="new-price"
                      @click="adjustPrice(it)"
                    >
                      Novo reajuste
                    </UButton>
                  </div>
                  <ul class="space-y-1">
                    <li
                      v-for="pr in it.prices ?? []"
                      :key="pr.id"
                      class="flex items-center justify-between gap-2 text-body"
                    >
                      <span class="tnum">
                        <Money :cents="pr.price_cents" /> <span class="text-muted">desde {{ formatDate(pr.starts_on) }}</span>
                      </span>
                      <UButton
                        v-if="canAdjust && canDeletePrice(pr.starts_on, today)"
                        variant="ghost"
                        color="error"
                        size="xs"
                        icon="i-lucide-trash-2"
                        aria-label="Apagar reajuste"
                        @click="deletePrice(it, pr.id)"
                      />
                    </li>
                  </ul>
                </div>

                <div
                  v-if="it.item_type === 'maintenance' && chargesOf(it.id).length"
                  class="rounded-token-md bg-surface-muted px-3 py-2 space-y-2"
                  data-testid="visit-charges"
                >
                  <span class="text-caption uppercase tracking-wide text-subtle">Visitas cobradas</span>
                  <ul class="space-y-1">
                    <li
                      v-for="c in chargesOf(it.id)"
                      :key="c.id"
                      class="flex items-center justify-between gap-2 text-body"
                      data-testid="visit-charge"
                    >
                      <span class="tnum">
                        {{ formatDate(c.charge_date) }} · <Money :cents="c.amount_cents" />
                      </span>
                      <VisitChargeStatusBadge :status="c.status" />
                    </li>
                  </ul>
                </div>
              </li>
            </ul>
          </SectionCard>

          <SectionCard
            icon="i-lucide-notebook-pen"
            title="Dados do plano"
          >
            <div
              v-if="isEditable"
              class="grid grid-cols-1 sm:grid-cols-2 gap-4"
            >
              <UFormField
                label="Título"
                name="title"
                required
                class="sm:col-span-2"
                :error="fieldErrors.title"
              >
                <UInput
                  v-model="form.title"
                  maxlength="200"
                  class="w-full"
                  data-testid="plan-title"
                />
              </UFormField>
              <UFormField
                label="Tipo"
                name="kind"
                :error="fieldErrors.kind"
              >
                <USelect
                  v-model="form.kind"
                  :items="PLAN_KIND_OPTIONS"
                  class="w-full"
                />
              </UFormField>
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
                label="Dias entre manutenções"
                name="maintenance_interval_days"
                :error="fieldErrors.maintenance_interval_days"
              >
                <UInput
                  v-model.number="form.maintenance_interval_days"
                  type="number"
                  min="1"
                  :max="MAX_INTERVAL_DAYS"
                  class="w-full"
                  data-testid="plan-maintenance-interval"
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
              <DataField
                label="Título"
                class="sm:col-span-2"
              >
                {{ plan.title }}
              </DataField>
              <DataField label="Tipo">
                {{ PLAN_KIND_LABEL[plan.kind] }}
              </DataField>
              <DataField label="Dentista">
                {{ plan.dentist_name ?? '—' }}
              </DataField>
              <DataField label="Dias entre manutenções">
                {{ plan.maintenance_interval_days }}
              </DataField>
              <DataField
                label="Observações"
                class="sm:col-span-2"
              >
                {{ plan.notes || '—' }}
              </DataField>
            </dl>
          </SectionCard>
        </div>

        <div class="space-y-3 lg:space-y-4 min-w-0">
          <SectionCard
            v-if="plan.status === 'active' || plan.next_maintenance"
            icon="i-lucide-calendar-clock"
            title="Próxima manutenção"
          >
            <div
              v-if="plan.next_maintenance"
              class="space-y-1"
              data-testid="plan-next-maintenance"
            >
              <NuxtLink
                :to="`/agenda?date=${splitWallClock(plan.next_maintenance.starts_at).date}`"
                class="text-ui text-primary underline tnum"
              >
                {{ formatDateTime(plan.next_maintenance.starts_at) }}
              </NuxtLink>
              <p class="text-caption text-muted">
                {{ plan.next_maintenance.dentist_name }} · {{ plan.next_maintenance.room_name }}
                · {{ maintenanceStatusLabel(plan.next_maintenance) }}
              </p>
            </div>
            <div
              v-else
              class="space-y-3"
            >
              <p
                class="text-body text-muted"
                data-testid="plan-no-next-maintenance"
              >
                Sem próxima manutenção.
              </p>
              <UButton
                v-if="canSchedule"
                color="primary"
                variant="soft"
                size="sm"
                icon="i-lucide-calendar-plus"
                data-testid="schedule-maintenance"
                @click="isMaintenanceOpen = true"
              >
                Agendar
              </UButton>
            </div>
          </SectionCard>

          <SectionCard
            icon="i-lucide-calculator"
            title="Total do orçamento"
          >
            <p
              class="text-h1 text-default"
              data-testid="plan-total"
            >
              <Money
                :cents="quoteTotals"
                strong
              />
            </p>
            <p class="text-caption text-muted mt-1">
              Soma dos tratamentos. A manutenção é cobrada a cada visita e fica fora do total.
            </p>
          </SectionCard>

          <SectionCard
            icon="i-lucide-file-text"
            title="Orçamentos do plano"
          >
            <p
              v-if="!planQuotes.length"
              class="text-body text-muted"
            >
              {{ plan.status === 'draft' ? 'Use "Gerar orçamento" quando os itens estiverem prontos.' : 'Nenhum orçamento.' }}
            </p>
            <ul
              v-else
              class="divide-y divide-[var(--color-border)] -my-2"
              data-testid="plan-quotes"
            >
              <li
                v-for="q in planQuotes"
                :key="q.id"
              >
                <NuxtLink
                  :to="`/quotes/${q.id}`"
                  class="flex items-center justify-between gap-3 py-2"
                >
                  <span class="min-w-0">
                    <span class="text-ui text-default tnum">{{ formatQuoteNumber(q.number) }}</span>
                    <span class="block text-caption text-muted tnum">{{ formatDate(q.created_at) }}</span>
                  </span>
                  <span class="flex flex-col items-end gap-1 shrink-0">
                    <Money
                      :cents="q.total_cents"
                      strong
                    />
                    <QuoteStatusBadge :status="q.status" />
                  </span>
                </NuxtLink>
              </li>
            </ul>
          </SectionCard>
        </div>
      </div>

      <PlanItemModal
        v-model:open="isItemOpen"
        :item="editingForm"
        :professionals="professionals"
        :loading="isItemSaving"
        :errors="itemErrors"
        @save="onItemSave"
      />
      <MaintenancePriceModal
        v-model:open="isPriceOpen"
        :item="priceItem"
        :loading="isPriceSaving"
        :errors="priceErrors"
        @save="onPriceSave"
      />
      <PlanMaintenanceModal
        v-model:open="isMaintenanceOpen"
        :plan="plan"
        :professionals="professionals"
        @scheduled="onMaintenanceScheduled"
      />
      <PlanCloseModal
        v-model:open="isCloseOpen"
        :loading="isActing === 'close'"
        :error="closeError"
        @confirm="(reason) => act('close', reason)"
      />
    </template>
  </div>
</template>
