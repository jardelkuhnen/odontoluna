<script setup lang="ts">
import type { VisitChargeStatus } from '~/types/api'

defineProps<{ status: VisitChargeStatus }>()
</script>

<template>
  <StatusBadge
    :role="VISIT_CHARGE_STATUS_ROLE[status]"
    :label="VISIT_CHARGE_STATUS_LABEL[status]"
    dot
    data-testid="visit-charge-status"
  />
</template>
