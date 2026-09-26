<script setup lang="ts">
interface Props {
  /** Valor em centavos (AGENTS.md §8). null/undefined → placeholder */
  cents: number | null | undefined
  /** Valores negativos em `--color-danger-text` */
  signed?: boolean
  /** Peso forte (ex.: linhas de total) */
  strong?: boolean
  /** Texto quando não há valor */
  placeholder?: string
}

const props = withDefaults(defineProps<Props>(), {
  signed: false,
  strong: false,
  placeholder: '—'
})

const formatted = computed(() => props.cents == null ? props.placeholder : formatMoney(props.cents))

const isNegative = computed(() => props.signed && props.cents != null && props.cents < 0)
</script>

<template>
  <span
    class="tnum"
    :class="[
      strong ? 'font-semibold' : '',
      isNegative ? 'text-[var(--color-danger-text)]' : 'text-default'
    ]"
  >
    {{ formatted }}
  </span>
</template>
