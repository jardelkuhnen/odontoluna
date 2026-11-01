<script setup lang="ts">
/**
 * "A receber" na ficha do paciente: uma linha por cobrança de visita
 * (manutenção do plano ou procedimento de consulta avulsa), com data,
 * procedimento, valor e situação. Admin e recepção recebem
 * (o mesmo modal de pagamento do orçamento) e lançam desconto.
 */
import type { Patient, VisitCharge } from '~/types/api'

const props = defineProps<{ patient: Pick<Patient, 'id'> }>()

const api = useVisitCharges()
const auth = useAuth()

const { data, status } = await useAsyncData(
  () => `patient:${props.patient.id}:visit-charges`,
  async () => activeCharges(await api.list({ patientId: props.patient.id }))
)

const canWrite = computed(() => auth.hasRole(...VISIT_CHARGE_WRITE_ROLES))
const charges = computed(() => data.value ?? [])
const receivable = computed(() => totalReceivableCents(charges.value))

const paying = ref<VisitCharge | null>(null)
const isPayOpen = ref(false)
const discounting = ref<VisitCharge | null>(null)
const isDiscountOpen = ref(false)

function startPay(c: VisitCharge) {
  paying.value = c
  isPayOpen.value = true
}

function startDiscount(c: VisitCharge) {
  discounting.value = c
  isDiscountOpen.value = true
}

// O extrato da ficha mostra as mesmas visitas: os dois recarregam juntos.
const refreshAll = () => refreshNuxtData([
  `patient:${props.patient.id}:visit-charges`, `patient:${props.patient.id}:statement`
])
</script>

<template>
  <SectionCard
    v-if="status === 'pending' || charges.length"
    icon="i-lucide-calendar-check"
    title="A receber"
  >
    <USkeleton
      v-if="status === 'pending' && !data"
      class="h-12 w-full"
    />
    <template v-else>
      <p
        class="text-body text-muted mb-3"
        data-testid="visit-charges-total"
      >
        {{ receivable > 0 ? 'Total a receber' : 'Nada a receber' }}
        <Money
          v-if="receivable > 0"
          :cents="receivable"
          strong
        />
      </p>
      <ul
        class="divide-y divide-[var(--color-border)] -my-2"
        data-testid="visit-charges"
      >
        <li
          v-for="c in charges"
          :key="c.id"
          class="py-2 flex items-center justify-between gap-3"
          data-testid="visit-charge"
        >
          <div class="min-w-0">
            <p class="text-ui text-default">
              <span class="tnum">{{ formatDate(c.charge_date) }}</span> · {{ chargeTitle(c) }}
            </p>
            <p class="text-caption text-muted">
              <Money :cents="c.amount_cents" /><template v-if="c.discount_cents">
                · desconto <Money :cents="c.discount_cents" />
              </template>
            </p>
            <p
              v-if="c.discount_reason"
              class="text-caption text-muted"
            >
              {{ c.discount_reason }}
            </p>
          </div>
          <div class="flex items-center gap-2 shrink-0">
            <VisitChargeStatusBadge :status="c.status" />
            <template v-if="canWrite && isReceivable(c)">
              <UButton
                size="xs"
                variant="ghost"
                color="neutral"
                icon="i-lucide-percent"
                aria-label="Dar desconto"
                data-testid="discount-visit-charge"
                @click="startDiscount(c)"
              />
              <UButton
                size="xs"
                variant="soft"
                color="primary"
                icon="i-lucide-wallet"
                data-testid="receive-visit-charge"
                @click="startPay(c)"
              >
                Receber
              </UButton>
            </template>
          </div>
        </li>
      </ul>

      <PaymentCreateModal
        v-model:open="isPayOpen"
        :visit-charge-id="paying?.id"
        :due-cents="paying?.due_cents ?? 0"
        @created="refreshAll()"
      />
      <VisitChargeDiscountModal
        v-model:open="isDiscountOpen"
        :charge="discounting"
        @saved="refreshAll()"
      />
    </template>
  </SectionCard>
</template>
