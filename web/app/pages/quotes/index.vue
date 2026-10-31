<script setup lang="ts">
/**
 * /quotes — lista de orçamentos com filtro de estado e paginação na URL.
 * `?patient_id=` limita a um paciente. Admin e dentista criam; recepção lê.
 */
import type { Quote } from '~/types/api'

useSeoMeta({ title: 'Orçamentos · OdontoLuna' })

const route = useRoute()
const router = useRouter()
const quotes = useQuotes()
const auth = useAuth()

const filters = computed(() => parseQuoteListQuery(route.query))

const { data, status, error } = await useAsyncData(
  'quotes:list',
  () => quotes.list(filters.value),
  { watch: [filters] }
)

const rows = computed(() => data.value?.data ?? [])
const total = computed(() => data.value?.meta.total ?? 0)
const totalPages = computed(() => Math.max(1, Math.ceil(total.value / QUOTES_PAGE_SIZE)))
const isLoading = computed(() => status.value === 'pending' && !data.value)
const isFiltered = computed(() => !!filters.value.status || !!filters.value.patientId)
const canWrite = computed(() => auth.hasRole(...QUOTE_WRITE_ROLES))

const statusOptions = [{ value: '', label: 'Todos' }, ...QUOTE_STATUS_OPTIONS]

function setFilters(patch: Partial<QuoteListQuery>) {
  // Mudar o filtro volta para a primeira página.
  router.replace({ query: quoteListRouteQuery({ ...filters.value, page: 1, ...patch }) })
}

const isCreateOpen = ref(false)

async function onCreated(q: Quote) {
  await router.push(`/quotes/${q.id}`)
}
</script>

<template>
  <div>
    <DataListLayout
      title="Orçamentos"
      :loading="isLoading"
      :empty="!rows.length"
      :error="error ? 'Não foi possível carregar os orçamentos.' : null"
      :page="filters.page"
      :page-size="QUOTES_PAGE_SIZE"
      :total="total"
      :total-pages="totalPages"
      @update:page="(page) => setFilters({ page })"
    >
      <template
        v-if="canWrite"
        #actions
      >
        <UButton
          color="primary"
          variant="soft"
          icon="i-lucide-plus"
          data-testid="new-quote"
          @click="isCreateOpen = true"
        >
          <span class="hidden sm:inline">Novo orçamento</span>
          <span class="sm:hidden">Novo</span>
        </UButton>
      </template>

      <template #toolbar>
        <div class="flex flex-col sm:flex-row sm:items-center gap-2">
          <SegmentedControl
            :model-value="filters.status"
            :options="statusOptions"
            class="self-start"
            @update:model-value="(v) => setFilters({ status: v as QuoteListQuery['status'] })"
          />
          <UButton
            v-if="filters.patientId"
            variant="soft"
            color="neutral"
            size="sm"
            icon="i-lucide-x"
            class="sm:ml-auto self-start"
            @click="setFilters({ patientId: '' })"
          >
            Limpar filtro de paciente
          </UButton>
        </div>
      </template>

      <template #empty>
        <EmptyState
          icon="i-lucide-file-text"
          :title="isFiltered ? 'Nenhum orçamento encontrado' : 'Nenhum orçamento ainda'"
          :description="isFiltered
            ? 'Troque o filtro de estado.'
            : 'Crie o primeiro orçamento pela ficha do paciente ou pelo botão acima.'"
        />
      </template>

      <template #rows>
        <ListRow
          v-for="q in rows"
          :key="q.id"
          :to="`/quotes/${q.id}`"
        >
          <template #title>
            <span class="tnum shrink-0">{{ formatQuoteNumber(q.number) }}</span>
            <span class="truncate">{{ q.patient_name }}</span>
          </template>
          <template #subtitle>
            <span class="tnum">
              {{ formatDate(q.created_at) }}{{ q.dentist_name ? ` · ${q.dentist_name}` : '' }}
            </span>
          </template>
          <template #meta>
            <div class="flex items-center gap-3">
              <Money
                :cents="q.total_cents"
                strong
              />
              <QuoteStatusBadge :status="q.status" />
            </div>
          </template>
        </ListRow>
      </template>
    </DataListLayout>

    <QuoteCreateModal
      v-model:open="isCreateOpen"
      @created="onCreated"
    />
  </div>
</template>
