<script setup lang="ts">
import type { SemanticRole } from '~/utils/semantic'

// Vitrine do design system: só existe em desenvolvimento.
if (!import.meta.dev) {
  throw createError({ statusCode: 404, statusMessage: 'Página não encontrada', fatal: true })
}

definePageMeta({ public: true })

useSeoMeta({ title: 'Design system · OdontoLuna' })

const roles: SemanticRole[] = ['primary', 'success', 'info', 'warning', 'danger', 'neutral']

const search = ref('')
const debounced = ref('')
const view = ref('day')
const page = ref(2)
const listPage = ref(1)
const listState = ref('rows')

const viewOptions = [
  { value: 'day', label: 'Dia', icon: 'i-lucide-calendar-days' },
  { value: 'week', label: 'Semana', icon: 'i-lucide-calendar-range', badge: 3 },
  { value: 'month', label: 'Mês', icon: 'i-lucide-calendar', badge: 'Deve R$ 320,00', badgeColor: 'warning' as const }
]

const listStateOptions = [
  { value: 'rows', label: 'Com dados' },
  { value: 'loading', label: 'Carregando' },
  { value: 'empty', label: 'Vazio' },
  { value: 'error', label: 'Erro' }
]

const patients = [
  { id: '1', name: 'Ana Beatriz Souza', phone: '(11) 98765-4321', balance: 150000, status: 'success' as const, label: 'Ativo' },
  { id: '2', name: 'Carlos Eduardo Lima', phone: '(21) 99876-5432', balance: -32000, status: 'warning' as const, label: 'Pendente' },
  { id: '3', name: 'Mariana Oliveira', phone: '(31) 91234-5678', balance: 0, status: 'neutral' as const, label: 'Arquivado' }
]

const infoItems = [
  { key: 'cpf', label: 'CPF', value: '123.456.789-09', copyable: true },
  { key: 'phone', label: 'Telefone', value: '(11) 98765-4321' },
  { key: 'email', label: 'E-mail', value: 'ana.souza@exemplo.com.br', copyable: true },
  { key: 'dentist', label: 'Dentista', value: 'Dra. Luna Martins', link: { to: '/_design' } },
  { key: 'notes', label: 'Observações', value: null }
]
</script>

<template>
  <div class="space-y-10 max-w-5xl">
    <PageHeader
      title="Design system"
      subtitle="Vitrine dos componentes de components/ui. Alterne claro/escuro e densidade no cabeçalho."
    >
      <template #actions>
        <UButton
          icon="i-lucide-plus"
          color="primary"
          variant="solid"
        >
          Novo paciente
        </UButton>
      </template>
    </PageHeader>

    <section class="space-y-3">
      <SectionHeader
        icon="i-lucide-tag"
        title="StatusBadge"
      />
      <div class="flex flex-wrap gap-2">
        <StatusBadge
          v-for="role in roles"
          :key="role"
          :role="role"
          :label="role"
        />
      </div>
      <div class="flex flex-wrap gap-2">
        <StatusBadge
          v-for="role in roles"
          :key="role"
          :role="role"
          :label="role"
          dot
          icon="i-lucide-circle-check"
          trailing-icon="i-lucide-chevron-right"
        />
      </div>
    </section>

    <section class="space-y-3">
      <SectionHeader
        icon="i-lucide-banknote"
        title="Money"
      />
      <div class="flex flex-wrap gap-6 text-body">
        <Money :cents="150000" />
        <Money
          :cents="-32050"
          signed
        />
        <Money
          :cents="987654321"
          strong
        />
        <Money :cents="null" />
      </div>
    </section>

    <section class="space-y-3">
      <SectionHeader
        icon="i-lucide-toggle-left"
        title="SegmentedControl e DensityToggle"
      >
        <template #action>
          <DensityToggle />
        </template>
      </SectionHeader>
      <SegmentedControl
        v-model="view"
        :options="viewOptions"
      />
      <SegmentedControl
        v-model="view"
        :options="viewOptions"
        size="md"
        full-width
      />
    </section>

    <section class="space-y-3">
      <SectionHeader
        icon="i-lucide-search"
        title="SearchBar e FilterBar"
      />
      <FilterBar :active-count="2">
        <template #search>
          <SearchBar
            v-model="search"
            placeholder="Buscar por nome, CPF ou telefone"
            @update:debounced="debounced = $event"
          />
        </template>
        <UButton
          variant="outline"
          trailing-icon="i-lucide-chevron-down"
        >
          Status: Ativo
        </UButton>
        <UButton
          variant="outline"
          trailing-icon="i-lucide-chevron-down"
        >
          Dentista: Dra. Luna
        </UButton>
        <template #right>
          <UButton
            variant="ghost"
            icon="i-lucide-arrow-down-up"
          >
            Nome
          </UButton>
        </template>
      </FilterBar>
      <p class="text-caption text-subtle">
        Busca após o debounce: “{{ debounced }}”
      </p>
    </section>

    <section class="grid gap-6 md:grid-cols-2">
      <SectionCard
        icon="i-lucide-user"
        title="SectionCard"
      >
        <template #subtitle>
          Atualizado há 2 dias
        </template>
        <template #actions>
          <UButton
            size="xs"
            variant="ghost"
            icon="i-lucide-pencil"
            aria-label="Editar"
          />
        </template>
        <dl class="grid grid-cols-2 gap-4">
          <DataField
            label="Nome"
            value="Ana Beatriz Souza"
          />
          <DataField
            label="Nascimento"
            value="12/03/1988"
          />
          <DataField
            label="Convênio"
            :value="null"
          />
          <DataField label="Saldo">
            <Money :cents="150000" />
          </DataField>
          <DataField
            class="col-span-2"
            label="Observações"
            :value="'Prefere horários pela manhã.\nAlergia a dipirona.'"
            multiline
          />
        </dl>
        <template #footer>
          <div class="flex justify-end">
            <UButton size="xs">
              Ver histórico
            </UButton>
          </div>
        </template>
      </SectionCard>

      <EntityInfoCard :items="infoItems" />

      <SectionCard
        icon="i-lucide-triangle-alert"
        icon-role="warning"
        title="SectionCard com ícone warning"
      >
        <div class="alert-surface-warning rounded-token-md px-3 py-2 text-body">
          Orçamento vence em 3 dias.
        </div>
      </SectionCard>

      <UCard>
        <EmptyState
          icon="i-lucide-users"
          title="Nenhum paciente"
          description="Cadastre o primeiro paciente da clínica para começar."
        >
          <template #actions>
            <UButton
              color="primary"
              variant="solid"
              icon="i-lucide-plus"
            >
              Novo paciente
            </UButton>
          </template>
        </EmptyState>
      </UCard>
    </section>

    <section class="space-y-3">
      <SectionHeader
        icon="i-lucide-list"
        title="ListRow e PaginationBar"
      />
      <UCard>
        <div class="divide-y divide-[var(--color-border-subtle)]">
          <ListRow
            v-for="p in patients"
            :key="p.id"
            to="/_design"
          >
            <template #leading>
              <UAvatar
                :alt="p.name"
                size="sm"
              />
            </template>
            <template #title>
              {{ p.name }}
            </template>
            <template #subtitle>
              {{ p.phone }}
            </template>
            <template #meta>
              <StatusBadge
                :role="p.status"
                :label="p.label"
              />
              <Money
                :cents="p.balance"
                signed
              />
            </template>
          </ListRow>
          <ListRow clickable>
            <template #title>
              Linha clicável sem link
            </template>
            <template #actions>
              <UButton
                size="xs"
                variant="ghost"
                icon="i-lucide-ellipsis"
                aria-label="Ações"
              />
            </template>
          </ListRow>
        </div>
        <PaginationBar
          v-model:page="page"
          :total-pages="5"
        />
      </UCard>
    </section>

    <section class="space-y-3">
      <SectionHeader
        icon="i-lucide-panel-top"
        title="DetailPageHeader"
      />
      <UCard>
        <DetailPageHeader
          title="Orçamento #0042"
          version="2"
          subtitle="Ana Beatriz Souza · criado em 12/09/2026"
          :back-to="{ to: '/_design', label: 'Orçamentos' }"
        >
          <template #status>
            <StatusBadge
              role="info"
              label="Enviado"
              dot
            />
          </template>
          <template #actions>
            <UButton
              color="primary"
              variant="solid"
              icon="i-lucide-check"
            >
              Aprovar
            </UButton>
          </template>
        </DetailPageHeader>
      </UCard>
      <UCard>
        <DetailPageHeader
          title="Carregando"
          loading
        />
      </UCard>
    </section>

    <section class="space-y-3">
      <SectionHeader
        icon="i-lucide-table"
        title="DataListLayout"
      >
        <template #action>
          <SegmentedControl
            v-model="listState"
            :options="listStateOptions"
          />
        </template>
      </SectionHeader>
      <DataListLayout
        title="Pacientes"
        subtitle="134 pacientes ativos"
        :loading="listState === 'loading'"
        :empty="listState === 'empty'"
        :error="listState === 'error' ? 'Não foi possível carregar os pacientes.' : null"
        :page="listPage"
        :page-size="20"
        :total="134"
        :total-pages="7"
        @update:page="listPage = $event"
      >
        <template #actions>
          <UButton
            color="primary"
            variant="solid"
            icon="i-lucide-plus"
          >
            Novo paciente
          </UButton>
        </template>
        <template #toolbar>
          <SearchBar
            v-model="search"
            placeholder="Buscar paciente"
          />
        </template>
        <template #rows>
          <ListRow
            v-for="p in patients"
            :key="p.id"
            to="/_design"
          >
            <template #title>
              {{ p.name }}
            </template>
            <template #subtitle>
              {{ p.phone }}
            </template>
            <template #meta>
              <Money
                :cents="p.balance"
                signed
              />
            </template>
          </ListRow>
        </template>
      </DataListLayout>
    </section>
  </div>
</template>
