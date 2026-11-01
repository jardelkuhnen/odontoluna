<script setup lang="ts">
/**
 * Conclusão da consulta com a baixa de estoque: mostra os materiais que a
 * ficha técnica dos procedimentos feitos manda baixar, com a quantidade
 * editável. Sem mudança, a API usa a ficha; com mudança, a lista daqui a
 * substitui. O estoque é só aviso: a consulta conclui mesmo com saldo
 * insuficiente.
 */
import type { Appointment, Material, NextMaintenanceChoice, VisitChargePreviewItem } from '~/types/api'
import { ApiError } from '~/composables/useApi'

const props = defineProps<{ open: boolean, appointment: Appointment }>()

const emit = defineEmits<{
  'update:open': [value: boolean]
  'completed': [appointment: Appointment]
}>()

const appointments = useAppointments()
const inventory = useInventory()
const lowStock = useLowStock()
const visitCharges = useVisitCharges()
const toast = useToast()

const expected = ref<Awaited<ReturnType<typeof inventory.expectedForAppointment>>>([])
const rows = ref<UsageDraft[]>([])
const catalog = ref<Material[]>([])
const chargePreview = ref<VisitChargePreviewItem[]>([])
const isLoading = ref(false)
const isSaving = ref(false)
const error = ref<string | null>(null)
const rowErrors = ref<Record<number, string>>({})
const picked = ref('')
const nextMaintenance = ref<NextMaintenanceChoice | null>(null)

const available = computed(() => {
  const used = new Set(rows.value.map(r => r.material_id))
  return catalog.value
    .filter(m => m.active && !used.has(m.id))
    .map(m => ({ value: m.id, label: m.name }))
})
const balanceOf = (id: string) => catalog.value.find(m => m.id === id)?.balance

async function load() {
  isLoading.value = true
  error.value = null
  rowErrors.value = {}
  picked.value = ''
  try {
    const [exp, list, charges] = await Promise.all([
      inventory.expectedForAppointment(props.appointment.id),
      inventory.list({ page: 1, pageSize: 100 }),
      // A prévia é informativa: se falhar, a conclusão segue sem ela.
      visitCharges.preview(props.appointment.id).catch(() => [] as VisitChargePreviewItem[])
    ])
    chargePreview.value = charges
    expected.value = exp
    rows.value = exp.map(usageToDraft)
    catalog.value = list.data
  } catch (err) {
    if (!(err instanceof ApiError)) throw err
    error.value = err.message || 'Não foi possível carregar os materiais.'
  } finally {
    isLoading.value = false
  }
}

watch(() => props.open, (isOpen) => {
  if (isOpen) load()
}, { immediate: true })

function close() {
  emit('update:open', false)
}

function add(materialId: string) {
  const m = catalog.value.find(x => x.id === materialId)
  if (!m) return
  rows.value.push({ material_id: m.id, material_name: m.name, unit: m.unit, quantity: '1' })
  picked.value = ''
}

function remove(index: number) {
  rows.value.splice(index, 1)
  rowErrors.value = {}
}

async function complete() {
  rowErrors.value = usageDraftErrors(rows.value)
  error.value = null
  if (Object.keys(rowErrors.value).length) return
  isSaving.value = true
  try {
    const correction = correctionFor(expected.value, rows.value)
    const updated = await appointments.setStatus(props.appointment.id, 'completed', correction ?? undefined, nextMaintenance.value ?? undefined)
    toast.add({ title: STATUS_LABEL.completed, color: 'success' })
    close()
    emit('completed', updated)
    lowStock.refresh()
  } catch (err) {
    if (!(err instanceof ApiError)) throw err
    error.value = err.message
  } finally {
    isSaving.value = false
  }
}
</script>

<template>
  <UModal
    :open="open"
    title="Concluir consulta"
    @update:open="emit('update:open', $event)"
  >
    <template #content>
      <UCard :ui="{ root: 'w-full max-w-xl' }">
        <template #header>
          <div class="flex items-center justify-between">
            <h2 class="text-h1 text-default">
              Concluir consulta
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
          class="space-y-4"
          data-testid="complete-modal"
        >
          <UAlert
            v-if="error"
            color="error"
            variant="soft"
            icon="i-lucide-alert-circle"
            :description="error"
          />
          <p class="text-body text-muted">
            Confira os materiais usados. Ao concluir, o sistema dá baixa no estoque com estas quantidades; corrija se gastou mais ou menos.
          </p>
          <USkeleton
            v-if="isLoading"
            class="h-16 w-full"
          />
          <template v-else>
            <p
              v-if="!rows.length"
              class="text-body text-muted"
              data-testid="complete-no-materials"
            >
              Nenhum material a baixar.
            </p>
            <ul
              v-else
              class="space-y-2"
            >
              <li
                v-for="(r, i) in rows"
                :key="r.material_id"
                class="flex items-start gap-2"
                data-testid="complete-row"
              >
                <div class="flex-1 min-w-0 pt-1">
                  <p class="text-ui text-default truncate">
                    {{ r.material_name }}
                  </p>
                  <p
                    v-if="balanceOf(r.material_id) !== undefined"
                    class="text-caption text-muted tnum"
                  >
                    Saldo: {{ formatStock(balanceOf(r.material_id)!, r.unit) }}
                  </p>
                </div>
                <UFormField
                  :error="rowErrors[i]"
                  class="w-28"
                >
                  <UInput
                    v-model="r.quantity"
                    inputmode="decimal"
                    autocomplete="off"
                    :aria-label="`Quantidade de ${r.material_name}`"
                    data-testid="complete-quantity"
                  />
                </UFormField>
                <span class="pt-1.5 w-10 text-caption text-muted">{{ unitLabel(r.unit, parseQuantity(r.quantity) ?? 2) }}</span>
                <UButton
                  variant="ghost"
                  color="neutral"
                  size="xs"
                  icon="i-lucide-trash-2"
                  :aria-label="`Remover ${r.material_name}`"
                  @click="remove(i)"
                />
              </li>
            </ul>
            <USelect
              v-if="available.length"
              v-model="picked"
              :items="available"
              placeholder="Adicionar outro material"
              icon="i-lucide-plus"
              class="w-full"
              @update:model-value="add"
            />
          </template>
        </div>

        <div
          v-if="chargePreview.length"
          class="mt-4 space-y-2"
          data-testid="complete-charges"
        >
          <p class="text-ui text-default">
            Cobrança
          </p>
          <ul class="divide-y divide-[var(--color-border)]">
            <li
              v-for="(c, i) in chargePreview"
              :key="i"
              class="py-1.5 flex items-center justify-between gap-3"
              data-testid="complete-charge"
            >
              <span class="text-body text-default min-w-0 truncate">
                {{ c.procedure_name }} <span class="text-muted tnum">× {{ c.quantity }}</span>
              </span>
              <span
                class="text-caption shrink-0 tnum"
                :class="c.covered ? 'text-muted' : 'text-default'"
              >{{ previewLabel(c) }}</span>
            </li>
          </ul>
        </div>

        <NextMaintenanceBlock
          v-model="nextMaintenance"
          :appointment-id="appointment.id"
          :open="open"
          class="mt-4"
        />

        <template #footer>
          <div class="flex justify-end gap-3">
            <UButton
              variant="outline"
              color="neutral"
              @click="close"
            >
              Voltar
            </UButton>
            <UButton
              color="primary"
              icon="i-lucide-check-check"
              :loading="isSaving"
              :disabled="isLoading"
              data-testid="complete-confirm"
              @click="complete"
            >
              Concluir consulta
            </UButton>
          </div>
        </template>
      </UCard>
    </template>
  </UModal>
</template>
