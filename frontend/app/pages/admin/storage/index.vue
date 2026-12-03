<script setup lang="ts">
import type { ItemStorage } from '~~/types/api'

const { api } = useApi()
const toast = useToast()

// Navegación por carpetas: 'raiz' es el nivel superior (contrato §3)
const trail = ref<{ id: string; nombre: string }[]>([])
const carpetaId = computed(() => trail.value.at(-1)?.id ?? 'raiz')
const padre = computed(() => (carpetaId.value === 'raiz' ? null : carpetaId.value))

const { data, refresh } = await useAsyncData('storage', () =>
  api<{ carpetas: ItemStorage[]; archivos: ItemStorage[] }>(`/storage/carpetas/${carpetaId.value}/contenido`),
  { watch: [carpetaId] })

const abrir = (c: ItemStorage) => trail.value.push({ id: c.id, nombre: c.nombre })
const irA = (i: number) => { trail.value = trail.value.slice(0, i + 1) }

const nueva = ref('')
async function crearCarpeta() {
  if (!nueva.value.trim()) return
  try {
    await api('/storage/carpetas', { method: 'POST', body: { nombre: nueva.value.trim(), carpeta_padre_id: padre.value } })
    nueva.value = ''
    await refresh()
  } catch (e: any) { toast.err(e.message) }
}

// Flujo de subida (contrato §3): solicitar URL prefirmada -> PUT directo al bucket -> confirmar
const subiendo = ref(false)
async function subir(e: Event) {
  const input = e.target as HTMLInputElement
  const files = Array.from(input.files ?? [])
  if (!files.length) return
  subiendo.value = true
  try {
    for (const f of files) {
      const mime = f.type || 'application/octet-stream'
      const { url_subida, archivo_id } = await api<{ url_subida: string; archivo_id: string }>('/storage/archivos/solicitar-subida', {
        method: 'POST', body: { nombre: f.name, carpeta_padre_id: padre.value, mime_type: mime, tamano_bytes: f.size },
      })
      // Directo al bucket (sin pasar por la API). El Content-Type debe coincidir con el firmado.
      await $fetch(url_subida, { method: 'PUT', body: f, headers: { 'Content-Type': mime } })
      await api(`/storage/archivos/${archivo_id}/confirmar`, { method: 'POST' })
    }
    toast.ok(files.length === 1 ? 'Archivo subido' : `${files.length} archivos subidos`)
    await refresh()
  } catch (err: any) { toast.err(err.message ?? 'No se pudo subir el archivo') } finally { subiendo.value = false; input.value = '' }
}

async function descargar(a: ItemStorage) {
  try {
    const { url_descarga } = await api<{ url_descarga: string }>(`/storage/archivos/${a.id}/descargar`)
    window.location.href = url_descarga
  } catch (e: any) { toast.err(e.message) }
}

async function eliminar(it: ItemStorage) {
  const ruta = it.tipo === 'carpeta' ? 'carpetas' : 'archivos'
  if (!confirm(`¿Eliminar "${it.nombre}"?`)) return
  try {
    try { await api(`/storage/${ruta}/${it.id}`, { method: 'DELETE' }) }
    catch (e: any) {
      if (e.status !== 409 || !confirm('La carpeta no está vacía. ¿Eliminarla con todo su contenido?')) throw e
      await api(`/storage/${ruta}/${it.id}`, { method: 'DELETE', query: { recursivo: true } })
    }
    toast.ok('Eliminado')
    await refresh()
  } catch (e: any) { toast.err(e.message) }
}
</script>

<template>
  <div>
    <div class="head">
      <div><h1>Archivos</h1><p class="muted">Almacenamiento privado del equipo.</p></div>
      <label class="btn primary">{{ subiendo ? 'Subiendo…' : 'Subir archivos' }}<input type="file" multiple hidden :disabled="subiendo" @change="subir"></label>
    </div>

    <nav class="crumbs" aria-label="Ruta">
      <button @click="trail = []">Inicio</button>
      <template v-for="(t, i) in trail" :key="t.id"><span class="muted">/</span><button @click="irA(i)">{{ t.nombre }}</button></template>
    </nav>

    <form class="toolbar" @submit.prevent="crearCarpeta">
      <input v-model="nueva" placeholder="Nombre de la carpeta" aria-label="Nombre de la carpeta"><button class="btn">Crear carpeta</button>
    </form>

    <div class="panel tablewrap">
      <table v-if="data && (data.carpetas.length || data.archivos.length)">
        <thead><tr><th>Nombre</th><th>Tamaño</th><th>Subido</th><th /></tr></thead>
        <tbody>
          <tr v-for="c in data.carpetas" :key="c.id">
            <td><button class="link" @click="abrir(c)">📁 {{ c.nombre }}</button></td><td>—</td><td>{{ fmtFecha(c.creado_en) }}</td>
            <td class="right"><button class="btn danger sm" @click="eliminar(c)">Eliminar</button></td>
          </tr>
          <tr v-for="a in data.archivos" :key="a.id">
            <td>{{ a.nombre }}</td><td>{{ fmtBytes(a.tamano_bytes) }}</td><td>{{ fmtFecha(a.creado_en) }}</td>
            <td><div class="actions"><button class="btn sm" @click="descargar(a)">Descargar</button><button class="btn danger sm" @click="eliminar(a)">Eliminar</button></div></td>
          </tr>
        </tbody>
      </table>
      <p v-else class="empty">Esta carpeta está vacía. Sube un archivo o crea una subcarpeta.</p>
    </div>
  </div>
</template>
