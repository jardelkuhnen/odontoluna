<script setup lang="ts">
/** /settings — hub das configurações da clínica. Só admin (AGENTS.md §7). */
definePageMeta({ roles: ['admin'] })

useSeoMeta({ title: 'Configurações · OdontoLuna' })

const sections = [
  {
    icon: 'i-lucide-building-2',
    title: 'Dados da clínica',
    subtitle: 'Nome, CNPJ ou CPF, contato, endereço e fuso horário.',
    to: '/settings/clinic'
  },
  {
    icon: 'i-lucide-users',
    title: 'Equipe',
    subtitle: 'Administradores, dentistas e recepção que acessam o sistema.',
    to: '/settings/team'
  },
  {
    icon: 'i-lucide-door-open',
    title: 'Salas',
    subtitle: 'Consultórios e cadeiras usados na agenda.',
    to: '/settings/rooms'
  },
  {
    icon: 'i-lucide-clipboard-list',
    title: 'Catálogo',
    subtitle: 'Procedimentos, categorias e preços usados nos orçamentos.',
    to: '/settings/procedures'
  }
]
</script>

<template>
  <div>
    <PageHeader
      title="Configurações"
      subtitle="Ajustes da clínica, da equipe e das salas."
    />
    <div class="grid grid-cols-1 md:grid-cols-2 xl:grid-cols-3 gap-4">
      <SettingsSection
        v-for="s in sections"
        :key="s.to"
        v-bind="s"
      />
    </div>
  </div>
</template>
