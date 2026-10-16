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
