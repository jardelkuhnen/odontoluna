<script setup lang="ts">
/**
 * Aba "Orçamentos" da ficha do paciente: os orçamentos recentes dele e o
 * atalho para criar um novo (admin e dentista).
 */
import type { Patient, Quote } from '~/types/api'

const props = defineProps<{ patient: Pick<Patient, 'id' | 'full_name' | 'social_name'>, archived?: boolean }>()

const quotes = useQuotes()
const auth = useAuth()
const router = useRouter()

const { data, status } = await useAsyncData(
  () => `patient:${props.patient.id}:quotes`,
  async () => (await quotes.list({ status: '', patientId: props.patient.id, page: 1, pageSize: 5 })).data
)

const canWrite = computed(() => auth.hasRole(...QUOTE_WRITE_ROLES) && !props.archived)
const isCreateOpen = ref(false)

async function onCreated(q: Quote) {
  await router.push(`/quotes/${q.id}`)
}
</script>

<template>
  <SectionCard
    icon="i-lucide-file-text"
    title="Orçamentos"
  >
    <template
      v-if="canWrite"
      #actions
    >
      <UButton
        size="xs"
        variant="soft"
        color="primary"
        icon="i-lucide-plus"
        data-testid="new-quote"
        @click="isCreateOpen = true"
      >
        Novo
      </UButton>
    </template>

    <USkeleton
      v-if="status === 'pending' && !data"
      class="h-12 w-full"
    />
    <ul
      v-else-if="data?.length"
      class="divide-y divide-[var(--color-border)] -my-2"
    >
      <li
        v-for="q in data"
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
    <p
      v-else
      class="text-body text-muted"
    >
      Nenhum orçamento ainda.
    </p>

    <template
      v-if="data?.length"
      #footer
    >
      <NuxtLink
        :to="{ path: '/quotes', query: { patient_id: patient.id } }"
        class="text-body text-primary"
      >
        Ver todos
      </NuxtLink>
    </template>

    <QuoteCreateModal
      v-model:open="isCreateOpen"
      :patient="patient"
      @created="onCreated"
    />
  </SectionCard>
</template>
