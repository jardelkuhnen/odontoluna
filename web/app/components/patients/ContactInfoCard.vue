<script setup lang="ts">
import type { Patient } from '~/types/api'

interface Props {
  patient: Patient
}

const props = defineProps<Props>()

const emit = defineEmits<{ edit: [] }>()

const address = computed(() => patientAddressLines(props.patient))
</script>

<template>
  <UCard
    role="region"
    aria-labelledby="contact-info-title"
  >
    <template #header>
      <div class="flex items-center justify-between gap-3">
        <div class="flex items-center gap-2 min-w-0">
          <UIcon
            name="i-lucide-phone"
            class="w-5 h-5 text-default shrink-0"
            aria-hidden="true"
          />
          <h2
            id="contact-info-title"
            class="text-h2 text-default truncate"
          >
            Contato
          </h2>
        </div>
        <UButton
          variant="soft"
          color="neutral"
          icon="i-lucide-pencil"
          size="sm"
          aria-label="Editar contato"
          @click="emit('edit')"
        >
          <span class="hidden lg:inline">Editar</span>
        </UButton>
      </div>
    </template>

    <dl class="divide-y divide-[var(--color-border-subtle)]">
      <CopyableField
        icon="i-lucide-phone"
        label="Telefone"
        :value="formatPhone(patient.phone)"
        :copy-value="patient.phone"
        :href="patient.phone ? telUrl(patient.phone) : undefined"
      />
      <CopyableField
        icon="i-lucide-message-circle"
        label="WhatsApp"
        :value="formatPhone(patient.whatsapp)"
        :copy-value="patient.whatsapp"
        :href="patient.whatsapp ? whatsappUrl(patient.whatsapp) : undefined"
        external
      />
      <CopyableField
        icon="i-lucide-mail"
        label="E-mail"
        :value="patient.email"
        :href="patient.email ? mailtoUrl(patient.email) : undefined"
      />

      <div class="flex items-start gap-3 py-2">
        <UIcon
          name="i-lucide-map-pin"
          class="w-4 h-4 text-subtle shrink-0 mt-1"
          aria-hidden="true"
        />
        <div class="flex-1 min-w-0 flex flex-col sm:flex-row sm:gap-3">
          <dt class="text-caption text-subtle sm:w-32 sm:shrink-0">
            Endereço
          </dt>
          <dd class="text-body text-default break-words">
            <template v-if="address.length">
              <span
                v-for="(line, idx) in address"
                :key="idx"
                class="block"
              >{{ line }}</span>
            </template>
            <span
              v-else
              class="text-subtle"
            >—</span>
          </dd>
        </div>
      </div>
    </dl>

    <h3 class="mt-4 mb-1 flex items-center gap-1.5 text-caption uppercase tracking-wide text-subtle">
      <UIcon
        name="i-lucide-circle-alert"
        class="w-3.5 h-3.5"
        aria-hidden="true"
      />
      Contato de emergência
    </h3>
    <dl
      class="divide-y divide-[var(--color-border-subtle)]"
      data-testid="emergency-contact"
    >
      <CopyableField
        icon="i-lucide-user-round"
        label="Nome"
        :value="patient.emergency_contact_name"
      />
      <CopyableField
        icon="i-lucide-phone"
        label="Telefone"
        :value="formatPhone(patient.emergency_contact_phone)"
        :copy-value="patient.emergency_contact_phone"
        :href="patient.emergency_contact_phone ? telUrl(patient.emergency_contact_phone) : undefined"
      />
    </dl>
  </UCard>
</template>
