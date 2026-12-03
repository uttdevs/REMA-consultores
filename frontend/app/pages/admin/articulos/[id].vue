<script setup lang="ts">
import type { Articulo, EstadoArticulo } from '~~/types/api'

definePageMeta({ roles: ['admin', 'editor'] })
const route = useRoute()
const { api } = useApi()
const toast = useToast()

const isNew = route.params.id === 'nuevo'
const form = reactive({
  titulo: '', slug: '', cuerpo: '', extracto: '', imagen_portada: null as string | null,
  meta_titulo: '', meta_descripcion: '', estado: 'borrador' as EstadoArticulo, fecha_publicacion: null as string | null,
})

if (!isNew) {
  try { Object.assign(form, await api<Articulo>(`/articulos/${route.params.id}`)) }
  catch (e: any) { throw createError({ statusCode: e.status, statusMessage: e.message, fatal: true }) }
}

const fechaLocal = computed({
  get: () => isoToLocalInput(form.fecha_publicacion),
  set: (v: string) => { form.fecha_publicacion = v ? new Date(v).toISOString() : null },
})
const verPreview = ref(false)
const saving = ref(false)
const importing = ref(false)

async function guardar() {
  if (form.estado === 'programado' && (!form.fecha_publicacion || new Date(form.fecha_publicacion) <= new Date())) {
    return toast.err('Un artículo programado necesita una fecha de publicación futura.')
  }
  saving.value = true
  try {
    const { titulo, slug, cuerpo, extracto, imagen_portada, meta_titulo, meta_descripcion, estado, fecha_publicacion } = form
    const body = { titulo, slug: slug || undefined, cuerpo, extracto, imagen_portada, meta_titulo, meta_descripcion, estado, fecha_publicacion }
    if (isNew) {
      const a = await api<Articulo>('/articulos', { method: 'POST', body })
      toast.ok('Artículo creado')
      await navigateTo(`/admin/articulos/${a.id}`)
    } else {
      Object.assign(form, await api<Articulo>(`/articulos/${route.params.id}`, { method: 'PATCH', body }))
      toast.ok('Cambios guardados')
    }
  } catch (e: any) { toast.err(e.message) } finally { saving.value = false }
}

// El resultado NO se guarda solo: llena el editor para que lo revises (contrato §2)
async function importar(e: Event) {
  const input = e.target as HTMLInputElement
  const file = input.files?.[0]
  if (!file) return
  importing.value = true
  try {
    const fd = new FormData()
    fd.append('archivo', file) // nombre del campo: confirmar con backend
    const r = await api<{ cuerpo_html: string; imagenes_subidas: string[] }>('/articulos/importar-docx', { method: 'POST', body: fd })
    form.cuerpo = r.cuerpo_html
    toast.ok(`Documento importado (${r.imagenes_subidas.length} imágenes). Revísalo antes de guardar.`)
  } catch (err: any) { toast.err(err.message) } finally { importing.value = false; input.value = '' }
}
</script>

<template>
  <form @submit.prevent="guardar">
    <div class="head">
      <div><h1>{{ isNew ? 'Nuevo artículo' : 'Editar artículo' }}</h1><p><NuxtLink to="/admin/articulos">Volver a artículos</NuxtLink></p></div>
      <button class="btn primary" :disabled="saving">{{ saving ? 'Guardando…' : 'Guardar' }}</button>
    </div>

    <div class="editor-cols">
      <div class="panel pad">
        <div class="field"><label for="t">Título</label><input id="t" v-model="form.titulo" required></div>
        <div class="field"><label for="x">Extracto</label><textarea id="x" v-model="form.extracto" rows="2" /></div>
        <div class="toolbar">
          <label class="btn" :aria-busy="importing">{{ importing ? 'Importando…' : 'Importar .docx' }}
            <input type="file" accept=".docx" hidden @change="importar">
          </label>
          <button type="button" class="btn" @click="verPreview = !verPreview">{{ verPreview ? 'Editar HTML' : 'Vista previa' }}</button>
        </div>
        <!-- El backend sanitiza con bluemonday al guardar. Para edición visual, cambia este textarea por TipTap. -->
        <div v-if="verPreview" class="preview" v-html="form.cuerpo" />
        <textarea v-else v-model="form.cuerpo" rows="18" aria-label="Cuerpo (HTML)" style="font-family:ui-monospace,monospace" />
      </div>

      <div class="panel pad">
        <div class="field"><label for="e">Estado</label>
          <select id="e" v-model="form.estado"><option value="borrador">Borrador</option><option value="programado">Programado</option><option value="publicado">Publicado</option></select>
        </div>
        <div v-if="form.estado === 'programado'" class="field"><label for="f">Fecha de publicación</label><input id="f" v-model="fechaLocal" type="datetime-local" required></div>
        <div class="field"><label for="s">Slug</label><input id="s" v-model="form.slug" placeholder="Se genera del título"><p class="hint">Si ya existe, se agrega un sufijo numérico.</p></div>
        <div class="field"><label for="i">Imagen de portada (URL)</label><input id="i" v-model="form.imagen_portada" type="url"></div>
        <div class="field"><label for="mt">Meta título</label><input id="mt" v-model="form.meta_titulo"></div>
        <div class="field"><label for="md">Meta descripción</label><textarea id="md" v-model="form.meta_descripcion" rows="3" /></div>
      </div>
    </div>
  </form>
</template>
