<script setup lang="ts">
import type { Paginado, Cita, Articulo } from '~~/types/api'

const { user } = useAuth()
const { api } = useApi()
const canManage = computed(() => user.value?.rol !== 'empleado')

const { data: stats } = await useAsyncData('resumen', async () => {
  if (!canManage.value) return null
  const [citas, borradores] = await Promise.all([
    api<Paginado<Cita>>('/citas', { query: { estado: 'pendiente' } }),
    api<Paginado<Articulo>>('/articulos', { query: { estado: 'borrador' } }),
  ])
  return { citas: citas.total, borradores: borradores.total }
})
</script>

<template>
  <div>
    <div class="head"><div><h1>Hola, {{ user?.nombre }}</h1><p class="muted">Esto es lo que necesita tu atención.</p></div></div>
    <div v-if="stats" class="stats">
      <NuxtLink to="/admin/citas" class="panel" style="text-decoration:none;color:inherit"><strong>{{ stats.citas }}</strong>citas pendientes de confirmar</NuxtLink>
      <NuxtLink to="/admin/articulos" class="panel" style="text-decoration:none;color:inherit"><strong>{{ stats.borradores }}</strong>artículos en borrador</NuxtLink>
    </div>
    <div v-else class="panel pad">Tu cuenta tiene acceso al <NuxtLink to="/admin/storage">almacenamiento de archivos</NuxtLink>.</div>
  </div>
</template>
