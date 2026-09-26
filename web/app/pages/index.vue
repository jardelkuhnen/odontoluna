<script setup lang="ts">
useSeoMeta({ title: 'Início · OdontoLuna' })

const { user } = useAuth()

const firstName = computed(() => user.value?.name.split(' ')[0] ?? '')
</script>

<template>
  <div>
    <PageHeader :title="`Olá, ${firstName}`" />
    <UCard>
      <EmptyState
        icon="i-lucide-layout-dashboard"
        title="Tudo pronto para começar"
        description="As áreas da clínica aparecem no menu à medida que forem liberadas."
      />
    </UCard>
  </div>
</template>
