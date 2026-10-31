<script setup lang="ts">
/**
 * /plans — lista de planos de tratamento com filtro de estado e paginação na
 * URL. `?patient_id=` limita a um paciente. Admin e dentista criam; a
 * recepção só consulta.
 */
import type { TreatmentPlan } from '~/types/api'

useSeoMeta({ title: 'Planos de tratamento · OdontoLuna' })

const route = useRoute()
const router = useRouter()
const plans = useTreatmentPlans()
const auth = useAuth()

const filters = computed(() => parsePlanListQuery(route.query))

const { data, status, error } = await useAsyncData(
  'plans:list',
  () => plans.list(filters.value),
  { watch: [filters] }
)

const rows = computed(() => data.value?.data ?? [])
const total = computed(() => data.value?.meta.total ?? 0)
const totalPages = computed(() => Math.max(1, Math.ceil(total.value / PLANS_PAGE_SIZE)))
const isLoading = computed(() => status.value === 'pending' && !data.value)
const isFiltered = computed(() => !!filters.value.status || !!filters.value.patientId)
const canWrite = computed(() => auth.hasRole(...PLAN_WRITE_ROLES))

const statusOptions = [{ value: '', label: 'Todos' }, ...PLAN_STATUS_OPTIONS]

function setFilters(patch: Partial<PlanListQuery>) {
  // Mudar o filtro volta para a primeira página.
  router.replace({ query: planListRouteQuery({ ...filters.value, page: 1, ...patch }) })
}

const isCreateOpen = ref(false)

async function onCreated(p: TreatmentPlan) {
  await router.push(`/plans/${p.id}`)
}
</script>

<template>
  <div>
    <DataListLayout
      title="Planos de tratamento"
      :loading="isLoading"
      :empty="!rows.length"
      :error="error ? 'Não foi possível carregar os planos.' : null"
      :page="filters.page"
      :page-size="PLANS_PAGE_SIZE"
      :total="total"
      :total-pages="totalPages"
      @update:page="(page) => setFilters({ page })"
    >
      <template #actions>
        <UButton
          to="/plans/pending-maintenance"
          variant="soft"
          color="neutral"
          icon="i-lucide-calendar-clock"
          data-testid="pending-maintenance-link"
        >
          <span class="hidden sm:inline">Sem próxima manutenção</span>
          <span class="sm:hidden">Pendentes</span>
        </UButton>
        <UButton
          v-if="canWrite"
          color="primary"
          variant="soft"
          icon="i-lucide-plus"
          data-testid="new-plan"
          @click="isCreateOpen = true"
        >
          <span class="hidden sm:inline">Novo plano</span>
          <span class="sm:hidden">Novo</span>
        </UButton>
      </template>

      <template #toolbar>
        <div class="flex flex-col sm:flex-row sm:items-center gap-2">
          <SegmentedControl
            :model-value="filters.status"
            :options="statusOptions"
            class="self-start"
            @update:model-value="(v) => setFilters({ status: v as PlanListQuery['status'] })"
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
          icon="i-lucide-clipboard-list"
          :title="isFiltered ? 'Nenhum plano encontrado' : 'Nenhum plano ainda'"
          :description="isFiltered
            ? 'Troque o filtro de estado.'
            : 'Crie o primeiro plano pela ficha do paciente ou pelo botão acima.'"
        />
      </template>

      <template #rows>
        <ListRow
          v-for="p in rows"
          :key="p.id"
          :to="`/plans/${p.id}`"
        >
          <template #title>
            <span class="tnum shrink-0">{{ formatPlanNumber(p.number) }}</span>
            <span class="truncate">{{ p.title }}</span>
          </template>
          <template #subtitle>
            <span class="truncate">
              {{ p.patient_name }} · {{ PLAN_KIND_LABEL[p.kind] }}{{ p.dentist_name ? ` · ${p.dentist_name}` : '' }}
            </span>
          </template>
          <template #meta>
            <PlanStatusBadge
              :status="p.status"
              :reason="p.close_reason"
            />
          </template>
        </ListRow>
      </template>
    </DataListLayout>

    <PlanCreateModal
      v-model:open="isCreateOpen"
      @created="onCreated"
    />
  </div>
</template>
