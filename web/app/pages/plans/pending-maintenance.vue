<script setup lang="ts">
/**
 * /plans/pending-maintenance — "Planos sem próxima manutenção": planos ativos
 * de ortodontia sem consulta de manutenção marcada, com a data da última
 * visita, para a recepção ligar e reagendar quem faltou ou pulou. Todos os
 * papéis veem; o agendamento é na tela do plano.
 */
useSeoMeta({ title: 'Planos sem próxima manutenção · OdontoLuna' })

const route = useRoute()
const router = useRouter()
const maintenance = useNextMaintenance()

const page = computed(() => Math.max(1, Number.parseInt(String(route.query.page ?? '1'), 10) || 1))

const { data, status, error } = await useAsyncData(
  'plans:pending-maintenance',
  () => maintenance.pending(page.value),
  { watch: [page] }
)

const rows = computed(() => data.value?.data ?? [])
const total = computed(() => data.value?.meta.total ?? 0)
const totalPages = computed(() => Math.max(1, Math.ceil(total.value / PENDING_PAGE_SIZE)))
const isLoading = computed(() => status.value === 'pending' && !data.value)
</script>

<template>
  <DataListLayout
    title="Planos sem próxima manutenção"
    :loading="isLoading"
    :empty="!rows.length"
    :error="error ? 'Não foi possível carregar a lista.' : null"
    :page="page"
    :page-size="PENDING_PAGE_SIZE"
    :total="total"
    :total-pages="totalPages"
    @update:page="(p) => router.replace({ query: p > 1 ? { page: String(p) } : {} })"
  >
    <template #actions>
      <UButton
        to="/plans"
        variant="soft"
        color="neutral"
        icon="i-lucide-arrow-left"
      >
        Planos
      </UButton>
    </template>

    <template #empty>
      <EmptyState
        icon="i-lucide-calendar-check"
        title="Nenhum plano sem próxima manutenção"
        description="Todo plano ativo de ortodontia tem a próxima manutenção marcada."
      />
    </template>

    <template #rows>
      <ListRow
        v-for="p in rows"
        :key="p.plan_id"
        :to="`/plans/${p.plan_id}`"
        data-testid="pending-maintenance-row"
      >
        <template #title>
          <span class="tnum shrink-0">{{ formatPlanNumber(p.plan_number) }}</span>
          <span class="truncate">{{ p.patient_name }}</span>
        </template>
        <template #subtitle>
          <span class="truncate">
            {{ p.title }}{{ p.dentist_name ? ` · ${p.dentist_name}` : '' }}
          </span>
        </template>
        <template #meta>
          <span class="text-caption text-muted tnum">{{ lastVisitLabel(p.last_visit_at) }}</span>
        </template>
      </ListRow>
    </template>
  </DataListLayout>
</template>
