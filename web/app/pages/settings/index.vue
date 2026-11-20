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
  },
  {
    icon: 'i-lucide-package',
    title: 'Estoque',
    subtitle: 'Materiais, saldos e mínimos usados nos procedimentos.',
    to: '/inventory'
  },
  {
    icon: 'i-lucide-clock',
    title: 'Horário de funcionamento',
    subtitle: 'Dias e faixas de horário em que a clínica atende.',
    to: '/settings/hours'
  },
  {
    icon: 'i-lucide-message-circle',
    title: 'Atendimento automático',
    subtitle: 'Prazo para cancelar ou remarcar e provedor de IA desta clínica.',
    to: '/settings/attendance'
  }
]
</script>

<template>
  <div>
    <PageHeader
      title="Configurações"
      subtitle="Ajustes da clínica, da equipe, das salas, do horário e do atendimento automático."
    />
    <div class="grid grid-cols-1 md:grid-cols-2 xl:grid-cols-3 gap-4">
      <SettingsSection
        v-for="s in sections"
        :key="s.to"
        v-bind="s"
      />
    </div>

    <p class="mt-6 flex items-center gap-2 text-caption text-muted">
      <UIcon
        name="i-lucide-keyboard"
        class="w-4 h-4 shrink-0"
      />
      Atalhos de teclado: ⌘K (Mac) ou Ctrl+K (Windows) abre a busca global.
    </p>
  </div>
</template>
