<script setup lang="ts">
/**
 * "Registrar sessão do plano" na consulta: lista os itens dos planos ativos
 * do paciente e registra (ou desfaz) a sessão feita nesta consulta. Admin,
 * dentista e recepção usam; a nota clínica continua na nota da visita. Só
 * aparece com a consulta em atendimento ou concluída.
 */
import type { Appointment, PlanItem, PlanSession, TreatmentPlan } from '~/types/api'
import { ApiError } from '~/composables/useApi'

const props = defineProps<{ appointment: Pick<Appointment, 'id' | 'patient_id' | 'status'> }>()
/** Sessão registrada ou desfeita: a API mudou os procedimentos realizados da consulta. */
const emit = defineEmits<{ changed: [] }>()

const plansApi = useTreatmentPlans()
const toast = useToast()

interface Row {
  plan: TreatmentPlan
  sessions: PlanSession[]
}

const rows = ref<Row[]>([])
const isLoading = ref(true)
const busy = ref<string | null>(null)
const error = ref<string | null>(null)

const eligible = computed(() => props.appointment.status === 'in_treatment' || props.appointment.status === 'completed')

async function load() {
  isLoading.value = true
  try {
    const list = (await plansApi.list({ status: 'active', patientId: props.appointment.patient_id, page: 1, pageSize: 20 })).data
    rows.value = await Promise.all(list.map(async p => ({
      plan: await plansApi.get(p.id),
      sessions: await plansApi.sessions(p.id, props.appointment.id)
    })))
  } catch (err) {
    if (!(err instanceof ApiError)) throw err
    rows.value = []
  } finally {
    isLoading.value = false
  }
}

const sessionOf = (row: Row, item: PlanItem) => row.sessions.find(s => s.item_id === item.id)

/** Item fixo já completo (e sem sessão nesta consulta) não aceita mais. */
const canRegister = (row: Row, item: PlanItem) => !sessionOf(row, item) && !item.done

async function run(key: string, fn: () => Promise<unknown>, done: string) {
  busy.value = key
  error.value = null
  try {
    await fn()
    emit('changed')
    toast.add({ title: done, color: 'success' })
    await load()
  } catch (err) {
    if (!(err instanceof ApiError)) throw err
    error.value = err.fields.appointment_id ?? err.message
  } finally {
    busy.value = null
  }
}

const register = (row: Row, item: PlanItem) =>
  run(item.id, () => plansApi.registerSession(row.plan.id, item.id, props.appointment.id), 'Sessão registrada')

const undo = (row: Row, item: PlanItem) => {
  const s = sessionOf(row, item)
  if (s) run(item.id, () => plansApi.undoSession(row.plan.id, s.id), 'Sessão desfeita')
}

watch(() => [props.appointment.id, props.appointment.status] as const, () => {
  if (eligible.value) load()
}, { immediate: true })
</script>

<template>
  <section
    v-if="eligible && (isLoading || rows.length)"
    class="space-y-3"
    data-testid="plan-session-panel"
  >
    <h3 class="text-caption uppercase tracking-wide text-subtle">
      Registrar sessão do plano
    </h3>
    <USkeleton
      v-if="isLoading && !rows.length"
      class="h-12 w-full"
    />
    <UAlert
      v-if="error"
      color="error"
      variant="soft"
      icon="i-lucide-alert-circle"
      :description="error"
    />
    <div
      v-for="row in rows"
      :key="row.plan.id"
      class="space-y-1"
    >
      <p class="text-ui text-default">
        {{ row.plan.title }} <span class="text-caption text-muted tnum">{{ formatPlanNumber(row.plan.number) }}</span>
      </p>
      <ul class="divide-y divide-[var(--color-border)]">
        <li
          v-for="it in row.plan.items"
          :key="it.id"
          class="py-2 flex items-center justify-between gap-3"
        >
          <div class="min-w-0">
            <p class="text-body text-default truncate">
              {{ it.description }}<span
                v-if="it.tooth"
                class="text-muted tnum"
              > · dente {{ it.tooth }}</span>
            </p>
            <p class="text-caption text-muted tnum">
              {{ itemProgressLabel(it) }}
            </p>
          </div>
          <UButton
            v-if="sessionOf(row, it)"
            size="xs"
            variant="outline"
            color="neutral"
            icon="i-lucide-undo-2"
            :loading="busy === it.id"
            data-testid="undo-session"
            @click="undo(row, it)"
          >
            Desfazer
          </UButton>
          <UButton
            v-else-if="canRegister(row, it)"
            size="xs"
            variant="soft"
            color="primary"
            icon="i-lucide-check"
            :loading="busy === it.id"
            data-testid="register-session"
            @click="register(row, it)"
          >
            Registrar sessão
          </UButton>
          <span
            v-else
            class="text-caption text-muted shrink-0"
          >Concluído</span>
        </li>
      </ul>
    </div>
  </section>
</template>
