<script setup lang="ts">
/**
 * Card de planos na ficha do paciente: os planos dele, com o progresso de
 * cada item dos ativos ("3/6 sessões", "6 manutenções, última em 12/03") e o
 * atalho para criar um plano novo (admin e dentista).
 */
import type { Patient, TreatmentPlan } from '~/types/api'

const props = defineProps<{ patient: Pick<Patient, 'id' | 'full_name' | 'social_name'>, archived?: boolean }>()

const plans = useTreatmentPlans()
const auth = useAuth()
const router = useRouter()

const { data, status } = await useAsyncData(
  () => `patient:${props.patient.id}:plans`,
  async (): Promise<TreatmentPlan[]> => {
    const list = (await plans.list({ status: '', patientId: props.patient.id, page: 1, pageSize: 5 })).data
    // A lista não traz itens; o progresso só interessa nos planos ativos.
    return Promise.all(list.map(p => p.status === 'active' ? plans.get(p.id) : p))
  }
)

const canWrite = computed(() => auth.hasRole(...PLAN_WRITE_ROLES) && !props.archived)
const isCreateOpen = ref(false)

async function onCreated(p: TreatmentPlan) {
  await router.push(`/plans/${p.id}`)
}
</script>

<template>
  <SectionCard
    icon="i-lucide-clipboard-check"
    title="Planos de tratamento"
  >
    <template
      v-if="canWrite"
      #actions
    >
      <UButton
        size="xs"
        variant="soft"
        color="primary"
        icon="i-lucide-plus"
        data-testid="new-plan"
        @click="isCreateOpen = true"
      >
        Novo
      </UButton>
    </template>

    <USkeleton
      v-if="status === 'pending' && !data"
      class="h-12 w-full"
    />
    <ul
      v-else-if="data?.length"
      class="divide-y divide-[var(--color-border)] -my-2"
      data-testid="patient-plans"
    >
      <li
        v-for="p in data"
        :key="p.id"
        class="py-2 space-y-1"
      >
        <NuxtLink
          :to="`/plans/${p.id}`"
          class="flex items-center justify-between gap-3"
        >
          <span class="min-w-0">
            <span class="text-ui text-default truncate block">{{ p.title }}</span>
            <span class="block text-caption text-muted tnum">{{ formatPlanNumber(p.number) }} · {{ PLAN_KIND_LABEL[p.kind] }}</span>
          </span>
          <PlanStatusBadge
            :status="p.status"
            :reason="p.close_reason"
          />
        </NuxtLink>
        <ul
          v-if="p.items?.length"
          class="space-y-0.5"
        >
          <li
            v-for="it in p.items"
            :key="it.id"
            class="flex items-baseline justify-between gap-3 text-caption"
            data-testid="plan-progress"
          >
            <span class="text-muted truncate">{{ it.description }}</span>
            <span
              class="tnum shrink-0"
              :class="it.done ? 'text-[var(--color-success-text)]' : 'text-default'"
            >{{ itemProgressLabel(it) }}</span>
          </li>
        </ul>
      </li>
    </ul>
    <p
      v-else
      class="text-body text-muted"
    >
      Nenhum plano ainda.
    </p>

    <template
      v-if="data?.length"
      #footer
    >
      <NuxtLink
        :to="{ path: '/plans', query: { patient_id: patient.id } }"
        class="text-body text-primary"
      >
        Ver todos
      </NuxtLink>
    </template>

    <PlanCreateModal
      v-model:open="isCreateOpen"
      :patient="patient"
      @created="onCreated"
    />
  </SectionCard>
</template>
