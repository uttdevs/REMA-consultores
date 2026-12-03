<script setup lang="ts">
const props = withDefaults(defineProps<{ page: number; total: number; size?: number }>(), { size: 10 })
const emit = defineEmits<{ 'update:page': [number] }>()
const pages = computed(() => Math.max(1, Math.ceil(props.total / props.size)))
</script>

<template>
  <div v-if="total > size" class="pager">
    <button class="btn" :disabled="page <= 1" @click="emit('update:page', page - 1)">Anterior</button>
    <span class="muted">Página {{ page }} de {{ pages }}, {{ total }} registros</span>
    <button class="btn" :disabled="page >= pages" @click="emit('update:page', page + 1)">Siguiente</button>
  </div>
</template>
