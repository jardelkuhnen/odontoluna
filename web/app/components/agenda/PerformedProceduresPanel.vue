<script setup lang="ts">
/**
 * "Procedimentos realizados" na consulta: o que foi feito, que serve de base
 * para a baixa de estoque ao concluir. As linhas do plano (sessões) são só
 * leitura aqui; as lançadas à mão podem ser trocadas até a consulta
 * concluir. Admin, dentista e recepção usam.
 */
import type { Appointment, PerformedProcedure, Procedure } from '~/types/api'
import { ApiError } from '~/composables/useApi'

const props = defineProps<{ appointment: Pick<Appointment, 'id' | 'status'> }>()

const appointments = useAppointments()
const procedures = useProcedures()
const toast = useToast()

interface ManualRow {
  procedure_id: string
  name: string
  quantity: string
}

const planRows = ref<PerformedProcedure[]>([])
const manual = ref<ManualRow[]>([])
const isLoading = ref(true)
const isSaving = ref(false)
const error = ref<string | null>(null)
const rowErrors = ref<Record<number, string>>({})
const dirty = ref(false)

const search = ref('')
const results = ref<Procedure[]>([])
const isSearching = ref(false)

const eligible = computed(() => ['checked_in', 'in_treatment', 'completed'].includes(props.appointment.status))
const editable = computed(() => props.appointment.status !== 'completed')

async function load() {
  isLoading.value = true
  error.value = null
  try {
    const all = await appointments.performed(props.appointment.id)
    planRows.value = all.filter(p => p.plan_item_id)
    manual.value = all.filter(p => !p.plan_item_id).map(p => ({
      procedure_id: p.procedure_id, name: p.procedure_name, quantity: quantityToInput(p.quantity)
    }))
    dirty.value = false
  } catch (err) {
    if (!(err instanceof ApiError)) throw err
    error.value = err.message || 'Não foi possível carregar os procedimentos.'
  } finally {
    isLoading.value = false
  }
}

let timer: ReturnType<typeof setTimeout> | null = null
let controller: AbortController | null = null

watch(search, (q) => {
  if (timer) clearTimeout(timer)
  if (!q.trim()) {
    results.value = []
    return
  }
  timer = setTimeout(async () => {
    controller?.abort()
    const current = new AbortController()
    controller = current
    isSearching.value = true
    try {
      results.value = (await procedures.list({ q: q.trim(), categoryId: '', page: 1 }, current.signal)).data
    } catch {
      if (!current.signal.aborted) results.value = []
    } finally {
      if (controller === current) isSearching.value = false
    }
  }, 250)
})

function add(p: Procedure) {
  manual.value.push({ procedure_id: p.id, name: p.name, quantity: '1' })
  dirty.value = true
  search.value = ''
  results.value = []
}

function remove(index: number) {
  manual.value.splice(index, 1)
  rowErrors.value = {}
  dirty.value = true
}

async function save() {
  const errors: Record<number, string> = {}
  manual.value.forEach((r, i) => {
    const q = parseQuantity(r.quantity, 2)
    if (q === null || q <= 0) errors[i] = 'Informe uma quantidade maior que zero, com até 2 casas'
  })
  rowErrors.value = errors
  error.value = null
  if (Object.keys(errors).length) return
  isSaving.value = true
  try {
    await appointments.savePerformed(props.appointment.id, manual.value.map(r => ({
      procedure_id: r.procedure_id, quantity: parseQuantity(r.quantity, 2) ?? 0
    })))
    toast.add({ title: 'Procedimentos salvos', color: 'success' })
    await load()
  } catch (err) {
    if (!(err instanceof ApiError)) throw err
    error.value = err.message
  } finally {
    isSaving.value = false
  }
}

watch(() => [props.appointment.id, props.appointment.status] as const, () => {
  if (eligible.value) load()
}, { immediate: true })
</script>

<template>
  <section
    v-if="eligible"
    class="space-y-3"
    data-testid="performed-procedures"
  >
    <h3 class="text-caption uppercase tracking-wide text-subtle">
      Procedimentos realizados
    </h3>
    <UAlert
      v-if="error"
      color="error"
      variant="soft"
      icon="i-lucide-alert-circle"
      :description="error"
    />
    <USkeleton
      v-if="isLoading"
      class="h-10 w-full"
    />
    <template v-else>
      <p
        v-if="!planRows.length && !manual.length"
        class="text-body text-muted"
      >
        Nenhum procedimento lançado. {{ editable ? 'Adicione o que foi feito para a baixa de estoque.' : '' }}
      </p>

      <ul
        v-if="planRows.length || manual.length"
        class="divide-y divide-[var(--color-border)]"
      >
        <li
          v-for="p in planRows"
          :key="p.id"
          class="py-2 flex items-center justify-between gap-3"
          data-testid="performed-plan-row"
        >
          <span class="text-body text-default truncate">{{ p.procedure_name }}</span>
          <span class="text-caption text-muted shrink-0">
            <span class="tnum">{{ formatQuantity(p.quantity) }}×</span> · sessão do plano
          </span>
        </li>
        <li
          v-for="(r, i) in manual"
          :key="`${r.procedure_id}-${i}`"
          class="py-2 flex items-start gap-2"
          data-testid="performed-row"
        >
          <span class="flex-1 min-w-0 pt-1.5 text-body text-default truncate">{{ r.name }}</span>
          <template v-if="editable">
            <UFormField
              :error="rowErrors[i]"
              class="w-24"
            >
              <UInput
                v-model="r.quantity"
                inputmode="decimal"
                autocomplete="off"
                :aria-label="`Quantidade de ${r.name}`"
                data-testid="performed-quantity"
                @update:model-value="dirty = true"
              />
            </UFormField>
            <UButton
              variant="ghost"
              color="neutral"
              size="xs"
              icon="i-lucide-trash-2"
              :aria-label="`Remover ${r.name}`"
              @click="remove(i)"
            />
          </template>
          <span
            v-else
            class="pt-1.5 text-caption text-muted tnum shrink-0"
          >{{ formatQuantity(parseQuantity(r.quantity) ?? 0) }}×</span>
        </li>
      </ul>

      <template v-if="editable">
        <UInput
          v-model="search"
          icon="i-lucide-search"
          placeholder="Adicionar procedimento do catálogo"
          autocomplete="off"
          class="w-full"
          data-testid="performed-search"
        />
        <div
          v-if="search.trim()"
          class="max-h-48 overflow-y-auto -mx-1"
        >
          <p
            v-if="!results.length && !isSearching"
            class="text-body text-muted px-1 py-2"
          >
            Nenhum procedimento encontrado.
          </p>
          <button
            v-for="p in results"
            :key="p.id"
            type="button"
            class="w-full text-left px-2 py-2 rounded-token-md text-ui text-default hover:bg-surface-muted"
            data-testid="performed-option"
            @click="add(p)"
          >
            {{ p.name }}
          </button>
        </div>
        <div
          v-if="dirty"
          class="flex justify-end"
        >
          <UButton
            size="sm"
            color="primary"
            variant="soft"
            :loading="isSaving"
            data-testid="performed-save"
            @click="save"
          >
            Salvar procedimentos
          </UButton>
        </div>
      </template>
    </template>
  </section>
</template>
