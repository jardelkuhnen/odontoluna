<script setup lang="ts">
/**
 * Padrões SVG das marcações de face (cárie listrada, selante pontilhado) nas
 * duas situações. Renderizar uma vez por tela: `OdontogramGlyph` e o mapa
 * referenciam pelo id (`odo-<tipo>-<situação>`).
 */
</script>

<template>
  <svg
    width="0"
    height="0"
    class="absolute"
    aria-hidden="true"
    focusable="false"
  >
    <defs>
      <pattern
        v-for="status in (['existing', 'planned'] as const)"
        :id="`odo-cavity-${status}`"
        :key="`cavity-${status}`"
        width="4"
        height="4"
        patternUnits="userSpaceOnUse"
        patternTransform="rotate(45)"
      >
        <rect
          width="4"
          height="4"
          fill="var(--color-surface)"
        />
        <rect
          width="2"
          height="4"
          :fill="statusColor(status)"
        />
      </pattern>
      <pattern
        v-for="status in (['existing', 'planned'] as const)"
        :id="`odo-sealant-${status}`"
        :key="`sealant-${status}`"
        width="5"
        height="5"
        patternUnits="userSpaceOnUse"
      >
        <rect
          width="5"
          height="5"
          fill="var(--color-surface)"
        />
        <circle
          cx="2.5"
          cy="2.5"
          r="1.2"
          :fill="statusColor(status)"
        />
      </pattern>
    </defs>
  </svg>
</template>
