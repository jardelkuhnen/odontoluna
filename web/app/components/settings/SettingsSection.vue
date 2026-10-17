<script setup lang="ts">
/**
 * Cartão de uma página de configurações no hub (/settings): ícone, título e
 * descrição; o cartão inteiro é o link.
 */
interface Props {
  icon: string
  title: string
  subtitle?: string
  to: string
}

defineProps<Props>()
</script>

<template>
  <NuxtLink
    :to="to"
    class="block rounded-[var(--radius-lg)] ring-1 ring-[var(--color-border)] bg-surface transition-shadow duration-150 hover:ring-[var(--color-primary)]/40 hover:shadow-sm focus-visible:outline-2 focus-visible:outline-[var(--color-primary)]"
  >
    <div class="p-4 sm:p-5 flex items-start gap-3">
      <div class="shrink-0 w-9 h-9 rounded-[var(--radius-md)] bg-[var(--color-primary-soft)] flex items-center justify-center">
        <UIcon
          :name="icon"
          class="w-5 h-5 text-primary-accent"
        />
      </div>
      <div class="min-w-0 flex-1">
        <h2 class="text-h3 text-default truncate">
          {{ title }}
        </h2>
        <p
          v-if="subtitle"
          class="mt-1 text-caption text-muted text-pretty"
        >
          {{ subtitle }}
        </p>
      </div>
      <UIcon
        name="i-lucide-chevron-right"
        class="shrink-0 w-5 h-5 text-subtle self-center"
      />
    </div>
  </NuxtLink>
</template>
