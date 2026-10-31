<script setup lang="ts">
import type { QuoteStatus } from '~/types/api'

defineProps<{ status: QuoteStatus }>()
</script>

<template>
  <StatusBadge
    :role="QUOTE_STATUS_ROLE[status]"
    :label="QUOTE_STATUS_LABEL[status]"
    dot
  />
</template>
