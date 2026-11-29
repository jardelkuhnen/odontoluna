<script setup lang="ts">
import type { Patient } from '~/types/api'

interface Props {
  patient: Patient
  age: number | null
}

const props = defineProps<Props>()

const emit = defineEmits<{ edit: [] }>()

const birthDisplay = computed(() => {
  const formatted = formatDate(props.patient.birth_date)
  if (!formatted) return null
  return props.age === null ? formatted : `${formatted} (${props.age} anos)`
})

const sexLabel = computed(() => props.patient.sex ? SEX_LABEL[props.patient.sex] : null)

// Responsável legal: destacado para menor de 18; para adulto só aparece se preenchido.
const isMinorPatient = computed(() => props.age !== null && props.age < 18)
const hasGuardian = computed(() => !!(props.patient.guardian_name || props.patient.guardian_cpf || props.patient.guardian_phone))
const showGuardian = computed(() => isMinorPatient.value || hasGuardian.value)
const guardianName = computed(() => [props.patient.guardian_name, props.patient.guardian_relationship]
  .filter(Boolean).join(' · ') || null)
</script>

<template>
  <UCard
    role="region"
    aria-labelledby="personal-info-title"
  >
    <template #header>
      <div class="flex items-center justify-between gap-3">
        <div class="flex items-center gap-2 min-w-0">
          <UIcon
            name="i-lucide-user"
            class="w-5 h-5 text-default shrink-0"
            aria-hidden="true"
          />
          <h2
            id="personal-info-title"
            class="text-h2 text-default truncate"
          >
            Dados pessoais
          </h2>
        </div>
        <UButton
          variant="soft"
          color="neutral"
          icon="i-lucide-pencil"
          size="sm"
          aria-label="Editar dados pessoais"
          @click="emit('edit')"
        >
          <span class="hidden lg:inline">Editar</span>
        </UButton>
      </div>
    </template>

    <dl class="divide-y divide-[var(--color-border-subtle)]">
      <CopyableField
        icon="i-lucide-id-card"
        label="Nome civil"
        :value="patient.full_name"
      />
      <CopyableField
        v-if="patient.social_name"
        icon="i-lucide-user-round"
        label="Nome social"
        :value="patient.social_name"
      />
      <CopyableField
        icon="i-lucide-file-badge"
        label="CPF"
        :value="formatCPF(patient.cpf)"
        :copy-value="patient.cpf"
      />
      <CopyableField
        icon="i-lucide-cake"
        label="Nascimento"
        :value="birthDisplay"
      />
      <CopyableField
        icon="i-lucide-user-2"
        label="Sexo"
        :value="sexLabel"
      />
    </dl>

    <section
      v-if="showGuardian"
      class="mt-3 rounded-token-md px-4 py-3"
      :class="isMinorPatient ? 'alert-surface-warning' : 'bg-surface-muted'"
      aria-labelledby="guardian-title"
      data-testid="guardian-section"
    >
      <h3
        id="guardian-title"
        class="flex items-center gap-2 text-ui font-semibold"
      >
        <UIcon
          name="i-lucide-users"
          class="w-4 h-4 shrink-0"
          :class="isMinorPatient ? 'text-[var(--color-warning-accent)]' : 'text-subtle'"
          aria-hidden="true"
        />
        Responsável legal<template v-if="isMinorPatient">
          · paciente menor de 18 anos
        </template>
      </h3>
      <dl
        v-if="hasGuardian"
        class="mt-1 text-default divide-y divide-[var(--color-border-subtle)]"
      >
        <CopyableField
          icon="i-lucide-user-round"
          label="Nome e parentesco"
          :value="guardianName"
        />
        <CopyableField
          icon="i-lucide-file-badge"
          label="CPF"
          :value="formatCPF(patient.guardian_cpf)"
          :copy-value="patient.guardian_cpf"
        />
        <CopyableField
          icon="i-lucide-phone"
          label="Telefone"
          :value="formatPhone(patient.guardian_phone)"
          :copy-value="patient.guardian_phone"
          :href="patient.guardian_phone ? telUrl(patient.guardian_phone) : undefined"
        />
      </dl>
      <p
        v-else
        class="mt-1 text-body"
      >
        Responsável não informado.
        <button
          type="button"
          class="underline underline-offset-2 font-semibold"
          @click="emit('edit')"
        >
          Informar agora
        </button>
      </p>
    </section>

    <div
      v-if="patient.notes"
      class="mt-4 pt-4 border-t border-subtle"
    >
      <p class="text-caption text-subtle mb-1">
        Observações
      </p>
      <p class="text-body text-default whitespace-pre-wrap break-words">
        {{ patient.notes }}
      </p>
    </div>
  </UCard>
</template>
