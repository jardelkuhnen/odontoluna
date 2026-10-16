<script setup lang="ts">
interface Props {
  icon: string
  label: string
  value?: string | null
  /** Texto copiado; padrão é o próprio valor exibido. */
  copyValue?: string | null
  href?: string
  /** Abre o link em nova aba (WhatsApp). */
  external?: boolean
  placeholder?: string
}

const props = withDefaults(defineProps<Props>(), {
  value: null,
  copyValue: null,
  href: undefined,
  external: false,
  placeholder: '—'
})

const toast = useToast()

const hasValue = computed(() => !!props.value)

async function copy() {
  const text = props.copyValue || props.value
  if (!text) return
  try {
    await navigator.clipboard.writeText(text)
    toast.add({ title: 'Copiado', color: 'success', icon: 'i-lucide-check' })
  } catch {
    toast.add({ title: 'Não foi possível copiar', color: 'error' })
  }
}
</script>

<template>
  <div class="flex items-start gap-3 py-2">
    <UIcon
      :name="icon"
      class="w-4 h-4 text-subtle shrink-0 mt-1"
      aria-hidden="true"
    />
    <div class="flex-1 min-w-0 flex flex-col sm:flex-row sm:items-center sm:gap-3">
      <dt class="text-caption text-subtle sm:w-32 sm:shrink-0">
        {{ label }}
      </dt>
      <dd class="text-body text-default min-w-0 break-words tnum">
        <a
          v-if="hasValue && href"
          :href="href"
          :target="external ? '_blank' : undefined"
          :rel="external ? 'noopener noreferrer' : undefined"
          class="text-primary-accent hover:underline"
        >
          {{ value }}
        </a>
        <span v-else-if="hasValue">{{ value }}</span>
        <span
          v-else
          class="text-subtle"
        >{{ placeholder }}</span>
      </dd>
    </div>
    <UButton
      v-if="hasValue"
      variant="ghost"
      color="neutral"
      size="sm"
      icon="i-lucide-copy"
      :aria-label="`Copiar ${label.toLowerCase()}`"
      class="shrink-0"
      @click="copy"
    />
  </div>
</template>
