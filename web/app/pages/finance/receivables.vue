<script setup lang="ts">
/** /finance/receivables — a tela "A receber" entra em outra entrega; aqui só a casca da página. */
definePageMeta({ roles: ['admin', 'reception'] })

useSeoMeta({ title: 'A receber · Financeiro · OdontoLuna' })
</script>

<template>
  <div>
    <FinanceHeader active="receivables" />
    <UCard>
      <EmptyState
        icon="i-lucide-hourglass"
        title="Em breve"
        description="As contas a receber aparecem aqui."
      />
    </UCard>
  </div>
</template>
