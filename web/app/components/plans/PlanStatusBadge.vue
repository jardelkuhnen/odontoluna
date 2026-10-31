<script setup lang="ts">
import type { PlanCloseReason, PlanStatus } from '~/types/api'

defineProps<{ status: PlanStatus, reason?: PlanCloseReason | null }>()
</script>

<template>
  <StatusBadge
    :role="PLAN_STATUS_ROLE[status]"
    :label="reason ? `${PLAN_STATUS_LABEL[status]} · ${CLOSE_REASON_LABEL[reason]}` : PLAN_STATUS_LABEL[status]"
    dot
    data-testid="plan-status"
  />
</template>
