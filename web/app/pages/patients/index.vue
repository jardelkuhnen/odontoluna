<script setup lang="ts">
/**
 * /patients — lista com busca (nome, CPF ou telefone), filtro de ativos e
 * arquivados e paginação; tudo na URL. `?new=1` abre o cadastro.
 */
import type { Patient } from '~/types/api'

useSeoMeta({ title: 'Pacientes · OdontoLuna' })

const route = useRoute()
const router = useRouter()
const patients = usePatients()

const filters = computed(() => parsePatientListQuery(route.query))

const { data, status, error } = await useAsyncData(
  'patients:list',
  () => patients.list(filters.value),
  { watch: [filters] }
)

const rows = computed(() => data.value?.data ?? [])
const total = computed(() => data.value?.meta.total ?? 0)
const totalPages = computed(() => Math.max(1, Math.ceil(total.value / PATIENTS_PAGE_SIZE)))
const isLoading = computed(() => status.value === 'pending' && !data.value)
const isFiltered = computed(() => !!filters.value.q || filters.value.archived)

const search = ref(filters.value.q)
watch(() => filters.value.q, (q) => {
  if (q !== search.value.trim()) search.value = q
})

function onSearch(q: string) {
  if (q.trim() !== filters.value.q) setFilters({ q: q.trim() })
}

function setFilters(patch: Partial<PatientListQuery>) {
  // Mudar busca ou situação volta para a primeira página.
  const next = { ...filters.value, page: 1, ...patch }
  router.replace({ query: patientListRouteQuery(next) })
}

const statusOptions = [
  { value: 'active', label: 'Ativos' },
  { value: 'archived', label: 'Arquivados' }
]
const statusValue = computed(() => filters.value.archived ? 'archived' : 'active')

const isCreateOpen = ref(false)

// `?new=1` (busca global, atalhos) abre o cadastro; no mount e também com a
// página já aberta, quando só o parâmetro muda.
function openCreateFromQuery() {
  if (route.query.new !== '1') return
  isCreateOpen.value = true
  router.replace({ query: { ...route.query, new: undefined } })
}

onMounted(openCreateFromQuery)
watch(() => route.query.new, openCreateFromQuery)

async function onCreated(p: Patient) {
  await router.push(`/patients/${p.id}`)
}
</script>

<template>
  <div>
    <DataListLayout
      title="Pacientes"
      :loading="isLoading"
      :empty="!rows.length"
      :error="error ? 'Não foi possível carregar os pacientes.' : null"
      :page="filters.page"
      :page-size="PATIENTS_PAGE_SIZE"
      :total="total"
      :total-pages="totalPages"
      @update:page="(page) => setFilters({ page })"
    >
      <template #actions>
        <UButton
          color="primary"
          variant="soft"
          icon="i-lucide-plus"
          @click="isCreateOpen = true"
        >
          <span class="hidden sm:inline">Novo paciente</span>
          <span class="sm:hidden">Novo</span>
        </UButton>
      </template>

      <template #toolbar>
        <div class="flex flex-col sm:flex-row sm:items-center gap-2">
          <SearchBar
            v-model="search"
            placeholder="Buscar por nome, CPF ou telefone"
            max-width="w-full sm:max-w-md"
            @update:debounced="onSearch"
          />
          <SegmentedControl
            :model-value="statusValue"
            :options="statusOptions"
            class="sm:ml-auto self-start"
            @update:model-value="(v) => setFilters({ archived: v === 'archived' })"
          />
        </div>
      </template>

      <template #empty>
        <EmptyState
          icon="i-lucide-users"
          :title="isFiltered ? 'Nenhum paciente encontrado' : 'Nenhum paciente cadastrado'"
          :description="isFiltered
            ? 'Confira a busca ou troque o filtro de situação.'
            : 'Cadastre o primeiro paciente da clínica.'"
        >
          <template
            v-if="!isFiltered"
            #actions
          >
            <UButton
              color="primary"
              variant="soft"
              icon="i-lucide-plus"
              @click="isCreateOpen = true"
            >
              Novo paciente
            </UButton>
          </template>
        </EmptyState>
      </template>

      <template #rows>
        <ListRow
          v-for="patient in rows"
          :key="patient.id"
          :to="`/patients/${patient.id}`"
        >
          <template #leading>
            <UAvatar
              :text="patientInitials(patientDisplayName(patient))"
              size="sm"
            />
          </template>
          <template #title>
            <span class="truncate">{{ patientDisplayName(patient) }}</span>
            <span
              v-if="patient.social_name"
              class="text-caption text-subtle truncate"
            >{{ patient.full_name }}</span>
          </template>
          <template #subtitle>
            <span class="tnum">
              {{ [formatCPF(patient.cpf), formatPhone(patient.whatsapp || patient.phone)].filter(Boolean).join(' · ') || patient.email || '—' }}
            </span>
          </template>
          <template
            v-if="patient.archived_at"
            #meta
          >
            <StatusBadge
              role="neutral"
              label="Arquivado"
            />
          </template>
        </ListRow>
      </template>
    </DataListLayout>

    <PatientFormModal
      v-model:open="isCreateOpen"
      @saved="onCreated"
    />
  </div>
</template>
