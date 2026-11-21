<script setup lang="ts">
/**
 * Cabeçalho fixo da ficha: identidade (avatar, nome, situação, idade, CPF,
 * atalhos de contato) e as ações do paciente.
 */
import type { Patient } from '~/types/api'

interface Props {
  patient: Patient
  age: number | null
  /** Rótulo do botão de voltar (vindo da consulta: "Voltar para a consulta"). */
  backLabel?: string
}

const props = withDefaults(defineProps<Props>(), { backLabel: 'Voltar para pacientes' })

const emit = defineEmits<{
  back: []
  edit: []
  archive: []
  unarchive: []
}>()

const name = computed(() => patientDisplayName(props.patient))
const isArchived = computed(() => !!props.patient.archived_at)

const actionItems = computed(() => [
  isArchived.value
    ? { label: 'Reativar paciente', icon: 'i-lucide-archive-restore', onSelect: () => emit('unarchive') }
    : { label: 'Arquivar paciente', icon: 'i-lucide-archive', color: 'error' as const, onSelect: () => emit('archive') }
])
</script>

<template>
  <header
    class="sticky top-14 z-30 -mx-3 sm:-mx-4 md:mx-0 bg-surface/90 backdrop-blur border-b border-subtle px-3 sm:px-4 md:px-3 py-2.5"
    aria-label="Paciente"
  >
    <div class="flex items-center gap-3 sm:gap-4">
      <UButton
        variant="ghost"
        color="neutral"
        size="sm"
        icon="i-lucide-arrow-left"
        :aria-label="backLabel"
        :title="backLabel"
        class="shrink-0"
        @click="emit('back')"
      />

      <UAvatar
        :text="patientInitials(name)"
        size="lg"
        class="shrink-0 ring-2 ring-[var(--color-border-subtle)] hidden sm:inline-flex"
        :ui="{ fallback: 'font-semibold' }"
      />

      <div class="min-w-0 flex-1 flex flex-col gap-0.5">
        <div class="flex items-center gap-2 min-w-0">
          <h1 class="text-h1 text-default font-semibold truncate">
            {{ name }}
          </h1>
          <StatusBadge
            v-if="isArchived"
            role="neutral"
            label="Arquivado"
            size="xs"
            class="shrink-0"
          />
          <span
            v-else
            class="status-dot shrink-0"
            role="img"
            aria-label="Ativo"
          />
        </div>

        <div class="flex items-center gap-x-2.5 gap-y-1 flex-wrap text-caption text-muted">
          <span
            v-if="age !== null"
            class="tnum"
          >{{ age }} anos</span>
          <span
            v-if="patient.social_name"
            class="text-subtle truncate"
          >
            <span aria-hidden="true">· </span>Nome civil: {{ patient.full_name }}
          </span>
          <span
            v-if="patient.cpf"
            class="tnum text-subtle inline-flex items-center gap-1"
          >
            <span aria-hidden="true">·</span>
            <UIcon
              name="i-lucide-id-card"
              class="w-3.5 h-3.5"
            />
            <span>CPF {{ formatCPF(patient.cpf) }}</span>
          </span>

          <UTooltip
            v-if="patient.phone"
            :text="formatPhone(patient.phone)"
          >
            <a
              :href="telUrl(patient.phone)"
              class="inline-flex items-center justify-center w-7 h-7 rounded-token-sm text-primary-accent hover:bg-surface-muted transition-colors"
              :aria-label="`Telefone: ${formatPhone(patient.phone)}`"
            >
              <UIcon
                name="i-lucide-phone"
                class="w-4 h-4"
              />
            </a>
          </UTooltip>
          <UTooltip
            v-if="patient.whatsapp"
            :text="formatPhone(patient.whatsapp)"
          >
            <a
              :href="whatsappUrl(patient.whatsapp)"
              target="_blank"
              rel="noopener noreferrer"
              class="inline-flex items-center justify-center w-7 h-7 rounded-token-sm text-primary-accent hover:bg-surface-muted transition-colors"
              :aria-label="`WhatsApp: ${formatPhone(patient.whatsapp)}`"
            >
              <UIcon
                name="i-lucide-message-circle"
                class="w-4 h-4"
              />
            </a>
          </UTooltip>
          <UTooltip
            v-if="patient.email"
            :text="patient.email"
          >
            <a
              :href="`mailto:${patient.email}`"
              class="inline-flex items-center justify-center w-7 h-7 rounded-token-sm text-primary-accent hover:bg-surface-muted transition-colors"
              :aria-label="`E-mail: ${patient.email}`"
            >
              <UIcon
                name="i-lucide-mail"
                class="w-4 h-4"
              />
            </a>
          </UTooltip>
        </div>
      </div>

      <UButton
        variant="outline"
        color="neutral"
        size="sm"
        icon="i-lucide-pencil"
        aria-label="Editar paciente"
        class="shrink-0"
        @click="emit('edit')"
      >
        <span class="hidden sm:inline">Editar</span>
      </UButton>

      <UDropdownMenu :items="actionItems">
        <UButton
          color="neutral"
          variant="ghost"
          size="sm"
          icon="i-lucide-ellipsis-vertical"
          aria-label="Mais ações"
          class="shrink-0"
        />
      </UDropdownMenu>
    </div>
  </header>
</template>

<style scoped>
.status-dot {
  width: 0.5rem;
  height: 0.5rem;
  border-radius: 9999px;
  background-color: var(--color-success-accent);
  box-shadow: 0 0 0 3px color-mix(in oklab, var(--color-success-accent) 18%, transparent);
}
</style>
