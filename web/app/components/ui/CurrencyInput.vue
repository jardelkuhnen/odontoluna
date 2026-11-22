<script setup lang="ts">
// Campo de valor em reais: prefixo `R$`, números tabulares e, ao sair do
// campo, o texto reescrito no padrão brasileiro (`150.5` → `150,50`), para o
// usuário ver o valor que o sistema entendeu (JBK-162). O modelo continua
// texto; a conversão para centavos é de quem envia (`parsePriceToCents`).
// Demais atributos (placeholder, class, data-testid, aria-label, color, ui)
// vão direto para o UInput.
import { normalizePriceInput } from '~/composables/useProcedures'

const model = defineModel<string>({ required: true })

// O defineModel não emite valor igual ao atual: sair de um campo já
// formatado não marca o formulário como alterado.
function onBlur() {
  model.value = normalizePriceInput(model.value)
}
</script>

<template>
  <UInput
    v-model="model"
    inputmode="decimal"
    autocomplete="off"
    :ui="{ base: 'tnum', leading: 'pointer-events-none' }"
    @blur="onBlur"
  >
    <template #leading>
      <span
        class="tnum text-muted"
        aria-hidden="true"
      >R$</span>
    </template>
  </UInput>
</template>
