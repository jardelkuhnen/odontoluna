<script setup lang="ts">
/**
 * /settings/team — equipe da clínica: busca, cadastro, edição e ativação.
 * Membro desativado não entra no sistema; nada é apagado.
 */
import type { TeamMember } from '~/types/api'
import { ApiError } from '~/composables/useApi'

definePageMeta({ roles: ['admin'] })

useSeoMeta({ title: 'Equipe · OdontoLuna' })

const users = useUsers()
const auth = useAuth()
const toast = useToast()

const search = ref('')
const filters = reactive({ q: '', page: 1 })

const { data, status, error, refresh } = await useAsyncData(
  'settings:team',
  () => users.list(filters),
  { watch: [filters] }
)

const rows = computed(() => data.value?.data ?? [])
const total = computed(() => data.value?.meta.total ?? 0)
const totalPages = computed(() => Math.max(1, Math.ceil(total.value / TEAM_PAGE_SIZE)))
const isLoading = computed(() => status.value === 'pending' && !data.value)

function onSearch(q: string) {
  if (q.trim() === filters.q) return
  filters.q = q.trim()
  filters.page = 1
}

const isFormOpen = ref(false)
const editing = ref<TeamMember | null>(null)

function openCreate() {
  editing.value = null
  isFormOpen.value = true
}

function openEdit(member: TeamMember) {
  editing.value = member
  isFormOpen.value = true
}

const deactivating = ref<TeamMember | null>(null)
const isDeactivateOpen = computed({
  get: () => !!deactivating.value,
  set: (open: boolean) => {
    if (!open) deactivating.value = null
  }
})
const changingId = ref<string | null>(null)

async function setActive(member: TeamMember, active: boolean) {
  changingId.value = member.id
  try {
    await (active ? users.activate(member.id) : users.deactivate(member.id))
    toast.add({ title: active ? 'Membro reativado' : 'Membro desativado', color: 'success' })
    deactivating.value = null
    await refresh()
  } catch (err) {
    if (!(err instanceof ApiError)) throw err
    // 409 (a própria conta, último administrador) não vira aviso no useApi.
    if (err.status === 409) toast.add({ title: 'Erro', description: err.message, color: 'error' })
  } finally {
    changingId.value = null
  }
}
</script>

<template>
  <div>
    <UButton
      variant="ghost"
      color="neutral"
      icon="i-lucide-arrow-left"
      size="sm"
      to="/settings"
      class="-ml-2 mb-3"
    >
      Configurações
    </UButton>

    <DataListLayout
      title="Equipe"
      :loading="isLoading"
      :empty="!rows.length"
      :error="error ? 'Não foi possível carregar a equipe.' : null"
      :page="filters.page"
      :page-size="TEAM_PAGE_SIZE"
      :total="total"
      :total-pages="totalPages"
      @update:page="(page) => filters.page = page"
    >
      <template #actions>
        <UButton
          color="primary"
          variant="soft"
          icon="i-lucide-plus"
          @click="openCreate"
        >
          <span class="hidden sm:inline">Novo membro</span>
          <span class="sm:hidden">Novo</span>
        </UButton>
      </template>

      <template #toolbar>
        <SearchBar
          v-model="search"
          placeholder="Buscar por nome ou e-mail"
          max-width="w-full sm:max-w-md"
          @update:debounced="onSearch"
        />
      </template>

      <template #empty>
        <EmptyState
          icon="i-lucide-users"
          title="Nenhum membro encontrado"
          description="Confira a busca."
        />
      </template>

      <template #rows>
        <ListRow
          v-for="member in rows"
          :key="member.id"
        >
          <template #leading>
            <UAvatar
              :alt="member.name"
              size="sm"
              :class="member.active ? '' : 'opacity-60'"
            />
          </template>
          <template #title>
            <span class="truncate">{{ member.name }}</span>
            <span
              v-if="member.id === auth.user.value?.id"
              class="text-caption text-subtle"
            >(você)</span>
          </template>
          <template #subtitle>
            {{ [member.email, member.cro && `CRO ${member.cro}`].filter(Boolean).join(' · ') }}
          </template>
          <template #meta>
            <StatusBadge
              v-if="!member.active"
              role="neutral"
              label="Inativo"
            />
            <StatusBadge
              :role="member.role === 'admin' ? 'primary' : 'neutral'"
              :label="ROLE_LABEL[member.role]"
              class="hidden sm:inline-flex"
            />
          </template>
          <template #actions>
            <UButton
              icon="i-lucide-pencil"
              size="xs"
              variant="ghost"
              color="neutral"
              :aria-label="`Editar ${member.name}`"
              @click="openEdit(member)"
            />
            <UButton
              v-if="member.active && member.id !== auth.user.value?.id"
              icon="i-lucide-user-x"
              size="xs"
              variant="ghost"
              color="neutral"
              :aria-label="`Desativar ${member.name}`"
              @click="deactivating = member"
            />
            <UButton
              v-else-if="!member.active"
              icon="i-lucide-user-check"
              size="xs"
              variant="ghost"
              color="neutral"
              :loading="changingId === member.id"
              :aria-label="`Reativar ${member.name}`"
              @click="setActive(member, true)"
            />
          </template>
        </ListRow>
      </template>
    </DataListLayout>

    <TeamMemberFormModal
      v-model:open="isFormOpen"
      :member="editing"
      @saved="refresh()"
    />

    <UModal
      v-model:open="isDeactivateOpen"
      title="Desativar membro"
    >
      <template #content>
        <UCard v-if="deactivating">
          <template #header>
            <h2 class="text-h1 text-default">
              Desativar {{ deactivating.name }}?
            </h2>
          </template>
          <p class="text-body text-muted">
            O membro perde o acesso ao sistema na hora. Nenhum dado é apagado e você pode reativá-lo depois.
          </p>
          <template #footer>
            <div class="flex justify-end gap-3">
              <UButton
                variant="outline"
                color="neutral"
                @click="deactivating = null"
              >
                Cancelar
              </UButton>
              <UButton
                color="error"
                :loading="changingId === deactivating.id"
                @click="setActive(deactivating, false)"
              >
                Desativar
              </UButton>
            </div>
          </template>
        </UCard>
      </template>
    </UModal>
  </div>
</template>
