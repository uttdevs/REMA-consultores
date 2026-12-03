<script setup lang="ts">
import type { Cita, EstadoCita, Oficina, Paginado, Servicio } from '~~/types/api'

definePageMeta({ roles: ['admin', 'editor'] })
const { api } = useApi()
const toast = useToast()

const estado = ref('')
const fecha = ref('')
const servicioId = ref('')
const page = ref(1)

const { data: servicios } = await useAsyncData('servicios', () => api<Servicio[]>('/servicios'))
const { data: oficinas } = await useAsyncData('oficinas', () => api<Oficina[]>('/oficinas'))
const { data, refresh } = await useAsyncData('citas', () =>
  api<Paginado<Cita>>('/citas', { query: { estado: estado.value || undefined, fecha: fecha.value || undefined, servicio_id: servicioId.value || undefined, page: page.value } }),
  { watch: [estado, fecha, servicioId, page] })

const nombreServicio = (id: string) => servicios.value?.find(s => s.id === id)?.nombre ?? '—'
const nombreOficina = (id: string | null) => oficinas.value?.find(o => o.id === id)?.nombre

const sel = ref<Cita | null>(null)
const edit = reactive({ estado: 'pendiente' as EstadoCita, notas: '' })
function abrir(c: Cita) { sel.value = c; edit.estado = c.estado; edit.notas = c.notas ?? '' }

async function actualizar(c: Cita, body: { estado?: EstadoCita; notas?: string }) {
  try {
    await api(`/citas/${c.id}`, { method: 'PATCH', body })
    toast.ok('Cita actualizada')
    sel.value = null
    await refresh()
  } catch (e: any) { toast.err(e.message) }
}
</script>

<template>
  <div>
    <div class="head"><div><h1>Citas</h1><p class="muted">Asesorías reservadas desde el sitio.</p></div></div>

    <div class="toolbar">
      <select v-model="estado" aria-label="Estado">
        <option value="">Todos los estados</option><option value="pendiente">Pendiente</option><option value="confirmada">Confirmada</option>
        <option value="completada">Completada</option><option value="cancelada">Cancelada</option>
      </select>
      <select v-model="servicioId" aria-label="Servicio">
        <option value="">Todos los servicios</option><option v-for="s in servicios" :key="s.id" :value="s.id">{{ s.nombre }}</option>
      </select>
      <input v-model="fecha" type="date" aria-label="Fecha">
    </div>

    <div class="panel tablewrap">
      <table v-if="data?.items.length">
        <thead><tr><th>Fecha y hora</th><th>Cliente</th><th>Servicio</th><th>Modalidad</th><th>Estado</th><th /></tr></thead>
        <tbody>
          <tr v-for="c in data.items" :key="c.id">
            <td>{{ fmtFecha(c.fecha_hora) }}<div class="muted small">{{ c.duracion_minutos }} min</div></td>
            <td>{{ c.nombre }}<div class="muted small">{{ c.correo }}<template v-if="c.telefono">, {{ c.telefono }}</template></div></td>
            <td>{{ nombreServicio(c.servicio_id) }}</td>
            <td>{{ c.modalidad === 'presencial' ? `Presencial, ${nombreOficina(c.oficina_id) ?? 'sin sede'}` : 'En línea' }}</td>
            <td><AdmStatusBadge :value="c.estado" /></td>
            <td>
              <div class="actions">
                <button v-if="c.estado === 'pendiente'" class="btn primary sm" @click="actualizar(c, { estado: 'confirmada' })">Confirmar</button>
                <button class="btn sm" @click="abrir(c)">Detalle</button>
              </div>
            </td>
          </tr>
        </tbody>
      </table>
      <p v-else class="empty">No hay citas con ese filtro.</p>
      <AdmPager v-if="data" v-model:page="page" :total="data.total" />
    </div>

    <AdmModal v-if="sel" :title="`Cita de ${sel.nombre}`" @close="sel = null">
      <p class="muted">{{ nombreServicio(sel.servicio_id) }}, {{ fmtFecha(sel.fecha_hora) }}</p>
      <form @submit.prevent="actualizar(sel, { estado: edit.estado, notas: edit.notas })">
        <div class="field"><label for="es">Estado</label>
          <select id="es" v-model="edit.estado"><option value="pendiente">Pendiente</option><option value="confirmada">Confirmada</option><option value="completada">Completada</option><option value="cancelada">Cancelada</option></select>
        </div>
        <div class="field"><label for="no">Notas internas</label><textarea id="no" v-model="edit.notas" rows="4" /></div>
        <footer><button type="button" class="btn" @click="sel = null">Cerrar</button><button class="btn primary">Guardar cambios</button></footer>
      </form>
    </AdmModal>
  </div>
</template>
