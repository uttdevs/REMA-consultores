<script setup lang="ts">
import type { Articulo, Paginado } from '~~/types/api'

definePageMeta({ roles: ['admin', 'editor'] })
const { api } = useApi()
const { user } = useAuth()
const toast = useToast()

const q = ref('')
const estado = ref('')
const page = ref(1)
const { data, refresh } = await useAsyncData('articulos', () =>
  api<Paginado<Articulo>>('/articulos', { query: { q: q.value || undefined, estado: estado.value || undefined, page: page.value } }),
  { watch: [estado, page] })

const buscar = () => { page.value = 1; refresh() }
const puedeEditar = (a: Articulo) => user.value?.rol === 'admin' || a.autor_id === user.value?.id

async function eliminar(a: Articulo) {
  if (!confirm(`¿Eliminar "${a.titulo}"?`)) return
  try { await api(`/articulos/${a.id}`, { method: 'DELETE' }); toast.ok('Artículo eliminado'); await refresh() }
  catch (e: any) { toast.err(e.message) }
}
</script>

<template>
  <div>
    <div class="head">
      <div><h1>Artículos</h1><p class="muted">Blog del sitio institucional.</p></div>
      <NuxtLink to="/admin/articulos/nuevo" class="btn primary">Nuevo artículo</NuxtLink>
    </div>

    <form class="toolbar" @submit.prevent="buscar">
      <input v-model="q" type="search" placeholder="Buscar por título" aria-label="Buscar por título">
      <select v-model="estado" aria-label="Filtrar por estado">
        <option value="">Todos los estados</option><option value="borrador">Borrador</option>
        <option value="programado">Programado</option><option value="publicado">Publicado</option>
      </select>
      <button class="btn">Buscar</button>
    </form>

    <div class="panel tablewrap">
      <table v-if="data?.items.length">
        <thead><tr><th>Título</th><th>Estado</th><th>Publicación</th><th>Actualizado</th><th /></tr></thead>
        <tbody>
          <tr v-for="a in data.items" :key="a.id">
            <td><NuxtLink v-if="puedeEditar(a)" :to="`/admin/articulos/${a.id}`">{{ a.titulo }}</NuxtLink><span v-else>{{ a.titulo }}</span><div class="muted small">/{{ a.slug }}</div></td>
            <td><AdmStatusBadge :value="a.estado" /></td>
            <td>{{ fmtFecha(a.fecha_publicacion) }}</td>
            <td>{{ fmtFecha(a.actualizado_en) }}</td>
            <td class="right"><button v-if="user?.rol === 'admin'" class="btn danger sm" @click="eliminar(a)">Eliminar</button></td>
          </tr>
        </tbody>
      </table>
      <p v-else class="empty">No hay artículos con ese filtro.</p>
      <AdmPager v-if="data" v-model:page="page" :total="data.total" />
    </div>
  </div>
</template>
