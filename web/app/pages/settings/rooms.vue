<script setup lang="ts">
/**
 * /settings/rooms — salas (consultórios, cadeiras) usadas na agenda, na
 * ordem em que aparecem lá. Arquivar tira a sala da lista sem apagar nada.
 */
import type { Room } from '~/types/api'
import { ApiError } from '~/composables/useApi'

definePageMeta({ roles: ['admin'] })

useSeoMeta({ title: 'Salas · OdontoLuna' })

const rooms = useRooms()
const toast = useToast()

const { data, status, error, refresh } = await useAsyncData('settings:rooms', () => rooms.list())

const rows = computed(() => data.value ?? [])
const isLoading = computed(() => status.value === 'pending' && !data.value)

const isFormOpen = ref(false)
const editing = ref<Room | null>(null)

function openCreate() {
  editing.value = null
  isFormOpen.value = true
}

function openEdit(room: Room) {
  editing.value = room
  isFormOpen.value = true
}

const archiving = ref<Room | null>(null)
const isArchiveOpen = computed({
  get: () => !!archiving.value,
  set: (open: boolean) => {
    if (!open) archiving.value = null
  }
})
const isArchiving = ref(false)

async function archive(room: Room) {
  isArchiving.value = true
  try {
    await rooms.archive(room.id)
    toast.add({ title: 'Sala arquivada', color: 'success' })
    archiving.value = null
    await refresh()
  } catch (err) {
    if (!(err instanceof ApiError)) throw err
    // 404: outra pessoa já arquivou; a lista atualizada resolve.
    if (err.status === 404) {
      archiving.value = null
      await refresh()
    }
  } finally {
    isArchiving.value = false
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
      title="Salas"
      subtitle="Na agenda, as salas aparecem nesta ordem."
      :loading="isLoading"
      :empty="!rows.length"
      :error="error ? 'Não foi possível carregar as salas.' : null"
      :page="1"
      :page-size="Math.max(rows.length, 1)"
      :total="rows.length"
      :total-pages="1"
    >
      <template #actions>
        <UButton
          color="primary"
          variant="soft"
          icon="i-lucide-plus"
          @click="openCreate"
        >
          <span class="hidden sm:inline">Nova sala</span>
          <span class="sm:hidden">Nova</span>
        </UButton>
      </template>

      <template #empty>
        <EmptyState
          icon="i-lucide-door-open"
          title="Nenhuma sala cadastrada"
          description="Cadastre os consultórios ou cadeiras para usar na agenda."
        >
          <template #actions>
            <UButton
              color="primary"
              variant="soft"
              icon="i-lucide-plus"
              @click="openCreate"
            >
              Nova sala
            </UButton>
          </template>
        </EmptyState>
      </template>

      <template #rows>
        <ListRow
          v-for="room in rows"
          :key="room.id"
        >
          <template #leading>
            <span
              class="block w-3 h-3 rounded-full"
              :style="{ backgroundColor: room.color }"
              aria-hidden="true"
            />
          </template>
          <template #title>
            <span class="truncate">{{ room.name }}</span>
          </template>
          <template #actions>
            <UButton
              icon="i-lucide-pencil"
              size="xs"
              variant="ghost"
              color="neutral"
              :aria-label="`Editar ${room.name}`"
              @click="openEdit(room)"
            />
            <UButton
              icon="i-lucide-archive"
              size="xs"
              variant="ghost"
              color="neutral"
              :aria-label="`Arquivar ${room.name}`"
              @click="archiving = room"
            />
          </template>
        </ListRow>
      </template>
    </DataListLayout>

    <RoomFormModal
      v-model:open="isFormOpen"
      :room="editing"
      @saved="refresh()"
    />

    <UModal
      v-model:open="isArchiveOpen"
      title="Arquivar sala"
    >
      <template #content>
        <UCard v-if="archiving">
          <template #header>
            <h2 class="text-h1 text-default">
              Arquivar {{ archiving.name }}?
            </h2>
          </template>
          <p class="text-body text-muted">
            A sala sai da lista e não recebe novas consultas. As consultas já marcadas continuam como estão.
          </p>
          <template #footer>
            <div class="flex justify-end gap-3">
              <UButton
                variant="outline"
                color="neutral"
                @click="archiving = null"
              >
                Cancelar
              </UButton>
              <UButton
                color="error"
                :loading="isArchiving"
                @click="archive(archiving)"
              >
                Arquivar
              </UButton>
            </div>
          </template>
        </UCard>
      </template>
    </UModal>
  </div>
</template>
