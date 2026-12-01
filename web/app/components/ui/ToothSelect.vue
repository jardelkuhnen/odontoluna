<script setup lang="ts">
/**
 * ToothSelect — seletor de dente na notação FDI (permanentes 11–48, decíduos
 * 51–85). Lista agrupada por quadrante; digitar filtra pelo número ("16",
 * "5" mostra os dentes que o contêm). Só aceita um código da lista, então o
 * valor é sempre um FDI válido ou vazio ("sem dente", é opcional).
 */
import type { InputMenuItem } from '@nuxt/ui'

const model = defineModel<string>({ default: '' })

withDefaults(defineProps<{ placeholder?: string }>(), { placeholder: 'Ex.: 16' })

const items: InputMenuItem[][] = toothGroups().map(g => [
  { type: 'label' as const, label: g.label },
  ...g.teeth.map(t => ({ label: t, value: t }))
])

// O Menu devolve null ao limpar; o formulário guarda texto vazio.
const value = computed({
  get: () => model.value || undefined,
  set: (v: string | null | undefined) => {
    model.value = v ?? ''
  }
})
</script>

<template>
  <UInputMenu
    v-model="value"
    :items="items"
    value-key="value"
    :placeholder="placeholder"
    inputmode="numeric"
    autocomplete="off"
    :clear="{ 'aria-label': 'Limpar dente' }"
    open-on-click
    :ui="{ base: 'tnum', content: 'max-h-64 w-72 max-w-[calc(100vw-3rem)]' }"
  >
    <template #empty>
      Dente inválido: use 11–48 ou 51–85
    </template>
  </UInputMenu>
</template>
