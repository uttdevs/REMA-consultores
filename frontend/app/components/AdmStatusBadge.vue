<script setup lang="ts">
const props = defineProps<{ value: string }>()
const labels: Record<string, string> = {
  borrador: 'Borrador', programado: 'Programado', publicado: 'Publicado',
  pendiente: 'Pendiente', confirmada: 'Confirmada', cancelada: 'Cancelada', completada: 'Completada',
  admin: 'Admin', editor: 'Editor', empleado: 'Empleado',
}
</script>

<template>
  <span class="badge" :class="`b-${props.value}`">{{ labels[props.value] ?? props.value }}</span>
</template>
