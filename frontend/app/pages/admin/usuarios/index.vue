<script setup lang="ts">
import type { Usuario, Paginado, Rol } from '~~/types/api'

definePageMeta({ roles: ['admin'] })
const { api } = useApi()
const toast = useToast()
const { user: me } = useAuth()

const page = ref(1)
const { data, refresh } = await useAsyncData('usuarios', () =>
  api<Paginado<Usuario>>('/usuarios', { query: { page: page.value } }), { watch: [page] })

const showNew = ref(false)
const formError = ref('')
const blank = () => ({ nombre: '', email: '', rol: 'editor' as Rol, password_temporal: '' })
const form = reactive(blank())

async function crear() {
  formError.value = ''
  try {
    await api('/usuarios', { method: 'POST', body: form })
    toast.ok('Usuario creado')
    showNew.value = false
    Object.assign(form, blank())
    await refresh()
  } catch (e: any) { formError.value = e.message }
}
async function cambiar(u: Usuario, body: Partial<Usuario>) {
  try { await api(`/usuarios/${u.id}`, { method: 'PATCH', body }); await refresh() }
  catch (e: any) { toast.err(e.message) }
}
async function eliminar(u: Usuario) {
  if (!confirm(`¿Eliminar a ${u.nombre}? Esta acción no se puede deshacer.`)) return
  try { await api(`/usuarios/${u.id}`, { method: 'DELETE' }); toast.ok('Usuario eliminado'); await refresh() }
  catch (e: any) { toast.err(e.message) }
}
</script>

<template>
  <div>
    <div class="head">
      <div><h1>Usuarios</h1><p class="muted">No hay registro público: las cuentas las creas aquí.</p></div>
      <button class="btn primary" @click="showNew = true">Crear usuario</button>
    </div>

    <div class="panel tablewrap">
      <table v-if="data?.items.length">
        <thead><tr><th>Nombre</th><th>Correo</th><th>Rol</th><th>Estado</th><th>Creado</th><th /></tr></thead>
        <tbody>
          <tr v-for="u in data.items" :key="u.id">
            <td>{{ u.nombre }}</td>
            <td>{{ u.email }}</td>
            <td>
              <select :value="u.rol" :disabled="u.id === me?.id" :aria-label="`Rol de ${u.nombre}`"
                @change="cambiar(u, { rol: ($event.target as HTMLSelectElement).value as Rol })">
                <option value="admin">Admin</option><option value="editor">Editor</option><option value="empleado">Empleado</option>
              </select>
            </td>
            <td>
              <button class="link" :disabled="u.id === me?.id" @click="cambiar(u, { activo: !u.activo })">
                {{ u.activo ? 'Activo' : 'Desactivado' }}
              </button>
            </td>
            <td>{{ fmtFecha(u.creado_en) }}</td>
            <td class="right"><button class="btn danger sm" :disabled="u.id === me?.id" @click="eliminar(u)">Eliminar</button></td>
          </tr>
        </tbody>
      </table>
      <p v-else class="empty">Aún no hay usuarios.</p>
      <AdmPager v-if="data" v-model:page="page" :total="data.total" />
    </div>

    <AdmModal v-if="showNew" title="Crear usuario" @close="showNew = false">
      <form @submit.prevent="crear">
        <div class="field"><label for="n">Nombre</label><input id="n" v-model="form.nombre" required></div>
        <div class="field"><label for="e">Correo</label><input id="e" v-model="form.email" type="email" required></div>
        <div class="grid2">
          <div class="field"><label for="r">Rol</label>
            <select id="r" v-model="form.rol"><option value="admin">Admin</option><option value="editor">Editor</option><option value="empleado">Empleado</option></select>
          </div>
          <div class="field"><label for="p">Contraseña temporal</label><input id="p" v-model="form.password_temporal" type="text" minlength="8" required></div>
        </div>
        <p v-if="formError" class="err" role="alert">{{ formError }}</p>
        <footer><button type="button" class="btn" @click="showNew = false">Cancelar</button><button class="btn primary">Crear usuario</button></footer>
      </form>
    </AdmModal>
  </div>
</template>
