<script setup lang="ts">
/** Histórico de movimentações de um material (só leitura), do mais recente ao mais antigo. */
import type { Material, StockMovement } from '~/types/api'
import { formatDateTime } from '~/utils/format'

const props = defineProps<{ open: boolean, material: Material | null }>()

const emit = defineEmits<{ 'update:open': [value: boolean] }>()

const inventory = useInventory()

const rows = ref<StockMovement[]>([])
const total = ref(0)
const page = ref(1)
const isLoading = ref(false)
const failed = ref(false)

async function load(next: number) {
  if (!props.material) return
  isLoading.value = true
  failed.value = false
  try {
    const res = await inventory.movements(props.material.id, next)
    rows.value = next === 1 ? res.data : [...rows.value, ...res.data]
    total.value = res.meta.total
    page.value = next
  } catch {
    failed.value = true
  } finally {
    isLoading.value = false
  }
}

watch(() => [props.open, props.material?.id] as const, ([isOpen]) => {
  if (!isOpen) return
  rows.value = []
  total.value = 0
  load(1)
}, { immediate: true })

function signed(m: StockMovement): string {
  const q = formatQuantity(m.quantity)
  return m.quantity > 0 ? `+${q}` : q
}
</script>

<template>
  <UModal
    :open="open"
    title="Histórico do material"
    @update:open="emit('update:open', $event)"
  >
    <template #content>
      <UCard
        v-if="material"
        :ui="{ root: 'w-full max-w-2xl' }"
      >
        <template #header>
          <div class="flex items-center justify-between">
            <h2 class="text-h1 text-default">
              Histórico: {{ material.name }}
            </h2>
            <UButton
              variant="ghost"
              color="neutral"
              icon="i-lucide-x"
              size="sm"
              aria-label="Fechar"
              @click="emit('update:open', false)"
            />
          </div>
        </template>

        <UAlert
          v-if="failed"
          color="error"
          variant="soft"
          icon="i-lucide-alert-circle"
          description="Não foi possível carregar o histórico."
        />
        <USkeleton
          v-else-if="isLoading && !rows.length"
          class="h-24 w-full"
        />
        <p
          v-else-if="!rows.length"
          class="text-body text-muted"
        >
          Nenhuma movimentação ainda.
        </p>
        <ul
          v-else
          class="divide-y divide-[var(--color-border)] max-h-[55vh] overflow-y-auto"
          data-testid="stock-history"
        >
          <li
            v-for="m in rows"
            :key="m.id"
            class="py-2 flex items-start justify-between gap-3"
          >
            <div class="min-w-0">
              <p class="text-ui text-default">
                {{ MOVEMENT_LABEL[m.kind] }}
              </p>
              <p class="text-caption text-muted tnum">
                {{ formatDateTime(m.created_at) }}
                <template v-if="m.unit_cost_cents !== null">
                  · <Money :cents="m.unit_cost_cents" /> por {{ unitLabel(material.unit, 1) }}
                </template>
              </p>
              <p
                v-if="m.reason"
                class="text-caption text-muted"
              >
                {{ m.reason }}
              </p>
            </div>
            <span
              class="text-ui tnum shrink-0"
              :class="m.quantity < 0 ? 'text-[var(--color-danger-text)]' : 'text-default'"
            >{{ signed(m) }} {{ unitLabel(material.unit, m.quantity) }}</span>
          </li>
        </ul>

        <template #footer>
          <div class="flex items-center justify-between gap-3">
            <span class="text-caption text-muted tnum">{{ rows.length }} de {{ total }}</span>
            <UButton
              v-if="rows.length < total"
              variant="outline"
              color="neutral"
              size="sm"
              :loading="isLoading"
              @click="load(page + 1)"
            >
              Carregar mais
            </UButton>
          </div>
        </template>
      </UCard>
    </template>
  </UModal>
</template>
