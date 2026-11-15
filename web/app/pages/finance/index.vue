<script setup lang="ts">
/** /finance — leva para a primeira aba que o papel pode ver (A receber; a Recepção não vê "A pagar"). */
definePageMeta({ roles: ['admin', 'reception'] })

const first = financeTabsFor(useAuth().user.value?.role)[0]
await navigateTo(first?.to ?? '/', { replace: true })
</script>

<template>
  <div />
</template>
