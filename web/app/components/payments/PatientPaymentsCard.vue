<script setup lang="ts">
/** Cartão "Pagamentos" da ficha do paciente: saldo por orçamento, visitas de manutenção e extrato. */
import type { Patient } from '~/types/api'

const props = defineProps<{ patient: Pick<Patient, 'id'> }>()

const payments = usePayments()

const { data, status } = await useAsyncData(
  () => `patient:${props.patient.id}:statement`,
  () => payments.statement(props.patient.id)
)

const debts = computed(() => (data.value?.quotes ?? []).filter(q => q.due_cents > 0))
const visits = computed(() => activeCharges(data.value?.visit_charges ?? []))
</script>

<template>
  <SectionCard
    icon="i-lucide-wallet"
    title="Pagamentos"
  >
    <USkeleton
      v-if="status === 'pending' && !data"
      class="h-12 w-full"
    />
    <template v-else-if="data && (data.payments.length || data.quotes.length || visits.length)">
      <ul
        v-if="debts.length"
        class="divide-y divide-[var(--color-border)] -my-2 mb-3"
        data-testid="patient-debts"
      >
        <li
          v-for="q in debts"
          :key="q.quote_id"
        >
          <NuxtLink
            :to="`/quotes/${q.quote_id}`"
            class="flex items-center justify-between gap-3 py-2"
          >
            <span class="text-ui text-default tnum">{{ formatQuoteNumber(q.number) }}</span>
            <span class="text-body text-muted">
              Devido <Money
                :cents="q.due_cents"
                strong
              />
            </span>
          </NuxtLink>
        </li>
      </ul>
      <p
        v-else
        class="text-body text-muted mb-3"
      >
        Sem saldo devedor.
      </p>
      <ul
        v-if="visits.length"
        class="divide-y divide-[var(--color-border)] -my-2 mb-3"
        data-testid="statement-visits"
      >
        <li
          v-for="v in visits"
          :key="v.id"
          class="py-2 flex items-center justify-between gap-3"
        >
          <div class="min-w-0">
            <p class="text-ui text-default">
              {{ chargeTitle(v) }} · <span class="tnum">{{ formatDate(v.charge_date) }}</span>
            </p>
            <p
              v-if="v.discount_cents"
              class="text-caption text-muted"
            >
              Desconto <Money :cents="v.discount_cents" />: {{ v.discount_reason }}
            </p>
          </div>
          <div class="flex items-center gap-2 shrink-0">
            <Money
              :cents="chargeNetCents(v)"
              strong
            />
            <VisitChargeStatusBadge :status="v.status" />
          </div>
        </li>
      </ul>
      <PaymentList
        v-if="data.payments.length"
        :payments="data.payments"
      />
    </template>
    <p
      v-else
      class="text-body text-muted"
    >
      Nenhum pagamento ainda.
    </p>
  </SectionCard>
</template>
