<script setup lang="ts">
import type { ManagedUser, ProfessionalProfile, UserStatistics } from '../composables/useAdminApi'

const api = useAdminApi()
const items = ref<ManagedUser[]>([])
const stats = ref<UserStatistics>({
  total: 0,
  administradores: 0,
  editores: 0,
  empleados: 0,
  abogados: 0,
  no_abogados: 0,
  activos: 0,
  inactivos: 0
})
const total = ref(0)
const page = ref(1)
const limit = 20
const search = ref('')
const roleFilter = ref('')
const lawyerFilter = ref('')
const statusFilter = ref('')
const loading = ref(false)
const saving = ref(false)
const errorMessage = ref('')
const notice = ref('')
const modal = ref<'user' | 'password' | null>(null)
const editing = ref<ManagedUser | null>(null)
const resetting = ref<ManagedUser | null>(null)
const temporaryPassword = ref('')
let searchTimer: ReturnType<typeof setTimeout> | undefined

const emptyProfile = (): ProfessionalProfile => ({
  cedula_profesional: '',
  especialidad: '',
  area_practica: '',
  descripcion: '',
  anos_experiencia: null,
  fotografia_url: '',
  activo: true
})

const form = reactive({
  nombre: '',
  apellido_paterno: '',
  apellido_materno: '',
  email: '',
  nombre_usuario: '',
  telefono: '',
  rol: 'empleado' as 'admin' | 'editor' | 'empleado',
  activo: true,
  es_abogado: false,
  password_temporal: '',
  perfil_profesional: emptyProfile()
})

const pageCount = computed(() => Math.max(1, Math.ceil(total.value / limit)))

onMounted(loadUsers)

watch([search, roleFilter, lawyerFilter, statusFilter], () => {
  page.value = 1
  if (searchTimer) clearTimeout(searchTimer)
  searchTimer = setTimeout(loadUsers, 250)
})

watch(page, loadUsers)

async function loadUsers() {
  loading.value = true
  errorMessage.value = ''
  try {
    const response = await api.users({
      page: page.value,
      limit,
      q: search.value.trim(),
      rol: roleFilter.value,
      es_abogado: lawyerFilter.value,
      activo: statusFilter.value
    })
    items.value = response.items
    total.value = response.total
    stats.value = response.stats
  } catch (error: any) {
    items.value = []
    total.value = 0
    errorMessage.value = requestErrorMessage(error, 'No se pudieron consultar los usuarios.')
  } finally {
    loading.value = false
  }
}

function openCreate() {
  editing.value = null
  Object.assign(form, {
    nombre: '',
    apellido_paterno: '',
    apellido_materno: '',
    email: '',
    nombre_usuario: '',
    telefono: '',
    rol: 'empleado',
    activo: true,
    es_abogado: false,
    password_temporal: '',
    perfil_profesional: emptyProfile()
  })
  modal.value = 'user'
}

function openEdit(user: ManagedUser) {
  editing.value = user
  Object.assign(form, {
    nombre: user.nombre,
    apellido_paterno: user.apellido_paterno,
    apellido_materno: user.apellido_materno,
    email: user.email,
    nombre_usuario: user.nombre_usuario,
    telefono: user.telefono,
    rol: user.rol,
    activo: user.activo,
    es_abogado: user.es_abogado,
    password_temporal: '',
    perfil_profesional: user.perfil_profesional
      ? { ...user.perfil_profesional, activo: true }
      : emptyProfile()
  })
  modal.value = 'user'
}

async function saveUser() {
  if (editing.value?.es_abogado && !form.es_abogado &&
    !window.confirm('Este usuario tiene información profesional. Se conservará archivada y no será eliminada. ¿Continuar?')) {
    return
  }
  saving.value = true
  errorMessage.value = ''
  try {
    const body: Record<string, unknown> = {
      nombre: form.nombre.trim(),
      apellido_paterno: form.apellido_paterno.trim(),
      apellido_materno: form.apellido_materno.trim(),
      email: form.email.trim(),
      nombre_usuario: form.nombre_usuario.trim(),
      telefono: form.telefono.trim(),
      rol: form.rol,
      activo: form.activo,
      es_abogado: form.es_abogado
    }
    if (form.es_abogado) body.perfil_profesional = { ...form.perfil_profesional }
    if (editing.value) await api.updateUser(editing.value.id, body)
    else {
      body.password_temporal = form.password_temporal
      await api.createUser(body)
    }
    notice.value = editing.value ? 'Usuario actualizado correctamente.' : 'Usuario registrado correctamente.'
    modal.value = null
    await loadUsers()
  } catch (error: any) {
    errorMessage.value = requestErrorMessage(error, 'No se pudo guardar el usuario.')
  } finally {
    saving.value = false
  }
}

async function toggleStatus(user: ManagedUser) {
  const action = user.activo ? 'desactivar' : 'activar'
  if (!window.confirm(`¿${action.charAt(0).toUpperCase() + action.slice(1)} la cuenta de ${user.nombre}?`)) return
  errorMessage.value = ''
  try {
    await api.updateUserStatus(user.id, !user.activo)
    notice.value = `Cuenta ${user.activo ? 'desactivada' : 'activada'} correctamente.`
    await loadUsers()
  } catch (error: any) {
    errorMessage.value = requestErrorMessage(error, 'No se pudo cambiar el estado de la cuenta.')
  }
}

function openPasswordReset(user: ManagedUser) {
  resetting.value = user
  temporaryPassword.value = ''
  modal.value = 'password'
}

function updateExperience(event: Event) {
  const rawValue = (event.target as HTMLInputElement).value
  form.perfil_profesional.anos_experiencia = rawValue === '' ? null : Number(rawValue)
}

async function resetPassword() {
  if (!resetting.value) return
  saving.value = true
  errorMessage.value = ''
  try {
    const response = await api.resetUserPassword(resetting.value.id, temporaryPassword.value)
    notice.value = response.mensaje
    modal.value = null
    resetting.value = null
    temporaryPassword.value = ''
  } catch (error: any) {
    errorMessage.value = requestErrorMessage(error, 'No se pudo restablecer la contraseña.')
  } finally {
    saving.value = false
  }
}

function requestErrorMessage(error: any, fallback: string) {
  const apiMessage = error?.data?.error?.message || error?.data?.message
  if (apiMessage) return apiMessage

  const status = error?.statusCode || error?.status || error?.response?.status
  if (status === 401) return 'Tu sesión no es válida. Inicia sesión de nuevo.'
  if (status === 403) return 'Tu cuenta no tiene permisos para administrar usuarios.'
  if (status === 404) return 'El backend activo no reconoce esta ruta. Reinicia el servicio Go actualizado y vuelve a intentarlo.'
  if (!status) return 'No se pudo conectar con el backend. Comprueba que Go esté activo y que la URL de API sea correcta.'
  return fallback
}

function formatDate(value: string) {
  return new Intl.DateTimeFormat('es-MX', { dateStyle: 'medium' }).format(new Date(value))
}

function roleName(role: ManagedUser['rol']) {
  return { admin: 'Administrador', editor: 'Editor', empleado: 'Empleado' }[role]
}
</script>

<template>
  <section class="admin-users">
    <p v-if="notice" class="admin-notice" role="status">{{ notice }}</p>
    <p v-if="errorMessage" class="admin-error" role="alert">{{ errorMessage }}</p>

    <div class="admin-page-heading">
      <div><p class="eyebrow">ADMINISTRACIÓN</p><h1>Gestión de usuarios</h1></div>
      <button type="button" class="admin-primary-button" @click="openCreate">＋ Registrar usuario</button>
    </div>

    <div class="admin-user-stats">
      <article><span>Total</span><strong>{{ stats.total }}</strong></article>
      <article><span>Administradores</span><strong>{{ stats.administradores }}</strong></article>
      <article><span>Editores</span><strong>{{ stats.editores }}</strong></article>
      <article><span>Empleados</span><strong>{{ stats.empleados }}</strong></article>
      <article><span>Abogados</span><strong>{{ stats.abogados }}</strong></article>
      <article><span>No abogados</span><strong>{{ stats.no_abogados }}</strong></article>
      <article><span>Activos</span><strong>{{ stats.activos }}</strong></article>
      <article><span>Inactivos</span><strong>{{ stats.inactivos }}</strong></article>
    </div>

    <section class="admin-user-panel">
      <div class="admin-user-filters">
        <label class="admin-user-search">Buscar
          <input v-model="search" type="search" placeholder="Nombre, correo o usuario">
        </label>
        <label>Rol
          <select v-model="roleFilter">
            <option value="">Todos</option><option value="admin">Administrador</option>
            <option value="editor">Editor</option><option value="empleado">Empleado</option>
          </select>
        </label>
        <label>Profesión
          <select v-model="lawyerFilter">
            <option value="">Todos</option><option value="true">Abogado</option><option value="false">No abogado</option>
          </select>
        </label>
        <label>Estado
          <select v-model="statusFilter">
            <option value="">Todos</option><option value="true">Activo</option><option value="false">Inactivo</option>
          </select>
        </label>
      </div>

      <div v-if="loading" class="admin-empty">Cargando usuarios…</div>
      <div v-else-if="items.length === 0" class="admin-empty">No se encontraron usuarios para estos filtros.</div>
      <div v-else class="admin-user-table-wrap">
        <table class="admin-user-table">
          <colgroup>
            <col class="admin-user-col-name">
            <col class="admin-user-col-email">
            <col class="admin-user-col-role">
            <col class="admin-user-col-profession">
            <col class="admin-user-col-status">
            <col class="admin-user-col-created">
            <col class="admin-user-col-actions">
          </colgroup>
          <thead>
            <tr>
              <th scope="col">Nombre</th>
              <th scope="col">Correo</th>
              <th scope="col">Rol</th>
              <th scope="col">Profesión</th>
              <th scope="col">Estado</th>
              <th scope="col">Registro</th>
              <th scope="col">Acciones</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="item in items" :key="item.id">
              <td :title="[item.nombre, item.apellido_paterno, item.apellido_materno].filter(Boolean).join(' ')">
                {{ [item.nombre, item.apellido_paterno, item.apellido_materno].filter(Boolean).join(' ') }}
              </td>
              <td :title="item.email">{{ item.email }}</td>
              <td>{{ roleName(item.rol) }}</td>
              <td>{{ item.es_abogado ? 'Abogado' : 'No abogado' }}</td>
              <td><span class="admin-user-status" :class="{ inactive: !item.activo }">{{ item.activo ? 'Activo' : 'Inactivo' }}</span></td>
              <td>{{ formatDate(item.creado_en) }}</td>
              <td>
                <div class="admin-user-actions" role="group" :aria-label="`Acciones para ${item.nombre}`">
                  <button type="button" @click="openEdit(item)">Editar</button>
                  <button type="button" @click="openPasswordReset(item)">Restablecer contraseña</button>
                  <button type="button" :class="{ danger: item.activo }" @click="toggleStatus(item)">{{ item.activo ? 'Desactivar' : 'Activar' }}</button>
                </div>
              </td>
            </tr>
          </tbody>
        </table>
      </div>
      <div v-if="total > limit" class="admin-pagination">
        <span>{{ total }} usuarios · Página {{ page }} de {{ pageCount }}</span>
        <button type="button" :disabled="page <= 1 || loading" @click="page--">Anterior</button>
        <button type="button" :disabled="page >= pageCount || loading" @click="page++">Siguiente</button>
      </div>
    </section>

    <div v-if="modal === 'user'" class="admin-modal-backdrop" @click.self="modal = null">
      <section class="admin-modal admin-user-modal" role="dialog" aria-modal="true" :aria-labelledby="editing ? 'edit-user-title' : 'new-user-title'">
        <div class="admin-modal-head">
          <h2 :id="editing ? 'edit-user-title' : 'new-user-title'">{{ editing ? 'Editar usuario' : 'Registrar usuario' }}</h2>
          <button type="button" aria-label="Cerrar" @click="modal = null">×</button>
        </div>
        <form @submit.prevent="saveUser">
          <p v-if="errorMessage" class="admin-error" role="alert">{{ errorMessage }}</p>
          <div class="admin-user-form-grid">
            <label>Nombre<input v-model.trim="form.nombre" required minlength="2" maxlength="150" autocomplete="given-name"></label>
            <label>Apellido paterno<input v-model.trim="form.apellido_paterno" required maxlength="100" autocomplete="family-name"></label>
            <label>Apellido materno<input v-model.trim="form.apellido_materno" maxlength="100"></label>
            <label>Correo electrónico<input v-model.trim="form.email" type="email" required maxlength="190" autocomplete="email"></label>
            <label>Nombre de usuario<input v-model.trim="form.nombre_usuario" maxlength="80" autocomplete="username"></label>
            <label>Teléfono<input v-model.trim="form.telefono" type="tel" maxlength="20" autocomplete="tel"></label>
            <label>Rol del sistema
              <select v-model="form.rol"><option value="admin">Administrador</option><option value="editor">Editor</option><option value="empleado">Empleado</option></select>
            </label>
            <label>Estado de la cuenta
              <select v-model="form.activo"><option :value="true">Activa</option><option :value="false">Inactiva</option></select>
            </label>
          </div>
          <label v-if="!editing">Contraseña temporal
            <input v-model="form.password_temporal" type="password" minlength="12" autocomplete="new-password" required>
          </label>
          <p v-if="!editing" class="admin-field-help">Usa al menos 12 caracteres y comparte la contraseña con el usuario por un canal seguro.</p>

          <fieldset class="admin-user-lawyer">
            <legend>Perfil profesional</legend>
            <label class="admin-user-check"><input v-model="form.es_abogado" type="checkbox"> ¿El usuario es abogado?</label>
            <p class="admin-field-help">La profesión no cambia los permisos del rol asignado.</p>
          </fieldset>

          <fieldset v-if="form.es_abogado" class="admin-user-lawyer">
            <legend>Información profesional</legend>
            <div class="admin-user-form-grid">
              <label>Cédula profesional<input v-model.trim="form.perfil_profesional.cedula_profesional" required minlength="6" maxlength="50" pattern="[A-Za-z0-9-]+"></label>
              <label>Especialidad jurídica<input v-model.trim="form.perfil_profesional.especialidad" required maxlength="150"></label>
              <label>Área de práctica<input v-model.trim="form.perfil_profesional.area_practica" required maxlength="150"></label>
              <label>Años de experiencia<input :value="form.perfil_profesional.anos_experiencia ?? ''" type="number" min="0" max="100" @input="updateExperience"></label>
              <label class="wide">Fotografía profesional (URL)<input v-model.trim="form.perfil_profesional.fotografia_url" type="url" maxlength="1024"></label>
              <label class="wide">Descripción profesional<textarea v-model.trim="form.perfil_profesional.descripcion" rows="3"></textarea></label>
            </div>
            <p class="admin-field-help">La cédula solo se valida por formato y unicidad dentro del sistema; no se verifica ante una autoridad.</p>
          </fieldset>

          <div class="admin-modal-actions">
            <button type="button" class="admin-secondary-button" @click="modal = null">Cancelar</button>
            <button type="submit" class="admin-primary-button" :disabled="saving">{{ saving ? 'Guardando…' : 'Guardar usuario' }}</button>
          </div>
        </form>
      </section>
    </div>

    <div v-if="modal === 'password'" class="admin-modal-backdrop" @click.self="modal = null">
      <section class="admin-modal" role="dialog" aria-modal="true" aria-labelledby="reset-password-title">
        <div class="admin-modal-head"><h2 id="reset-password-title">Restablecer contraseña</h2><button type="button" aria-label="Cerrar" @click="modal = null">×</button></div>
        <p>Define una contraseña temporal para {{ resetting?.nombre }}. Las sesiones actuales se invalidarán y la contraseña no se mostrará de nuevo.</p>
        <form @submit.prevent="resetPassword">
          <p v-if="errorMessage" class="admin-error" role="alert">{{ errorMessage }}</p>
          <label>Nueva contraseña temporal<input v-model="temporaryPassword" type="password" minlength="12" autocomplete="new-password" required></label>
          <div class="admin-modal-actions">
            <button type="button" class="admin-secondary-button" @click="modal = null">Cancelar</button>
            <button type="submit" class="admin-primary-button" :disabled="saving">{{ saving ? 'Guardando…' : 'Restablecer' }}</button>
          </div>
        </form>
      </section>
    </div>
  </section>
</template>
