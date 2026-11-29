<script setup lang="ts">
definePageMeta({ layout: false })
useSeoMeta({ title: 'Acceso administrativo | REMA Consultores', robots: 'noindex,nofollow' })

const api = useAdminApi()
const auth = useState('admin-auth', () => ({ user: null as AdminUser | null, checked: false }))
const email = ref('')
const password = ref('')
const showPassword = ref(false)
const loading = ref(false)
const errorMessage = ref('')

onMounted(async () => {
  if (auth.value.checked && auth.value.user) {
    await navigateTo('/admin')
    return
  }
  try {
    const response = await api.me()
    auth.value = { user: response.user, checked: true }
    await navigateTo('/admin')
  } catch {
    auth.value = { user: null, checked: true }
  }
})

async function login() {
  errorMessage.value = ''
  if (!email.value.trim() || !password.value) {
    errorMessage.value = 'Ingresa tu correo y contraseña.'
    return
  }
  loading.value = true
  try {
    const response = await api.login(email.value.trim(), password.value)
    auth.value = { user: response.user, checked: true }
    password.value = ''
    await navigateTo('/admin')
  } catch (error: any) {
    const status = error?.status || error?.response?.status
    if (status === 401) errorMessage.value = 'Credenciales incorrectas o sesión no válida.'
    else if (status === 429) errorMessage.value = 'Demasiados intentos. Espera antes de volver a iniciar sesión.'
    else errorMessage.value = 'No se pudo iniciar sesión. Comprueba la conexión con el servidor.'
  } finally {
    loading.value = false
  }
}
</script>

<template>
  <main class="admin-login-page">
    <section class="admin-login-card" aria-labelledby="login-title">
      <NuxtLink class="admin-login-logo" to="/" aria-label="Volver al sitio de REMA Consultores">
        <img src="/images/logo-rema-original.png" alt="REMA Consultores" width="120" height="100">
      </NuxtLink>
      <p class="eyebrow">PANEL ADMINISTRATIVO</p>
      <h1 id="login-title">Acceso <span>seguro</span></h1>
      <p class="admin-login-help">Ingresa con la cuenta proporcionada por el administrador.</p>
      <form @submit.prevent="login">
        <label for="admin-email">Correo electrónico</label>
        <input id="admin-email" v-model.trim="email" type="email" autocomplete="username" required placeholder="nombre@empresa.com">
        <label for="admin-password">Contraseña</label>
        <div class="password-field">
          <input id="admin-password" v-model="password" :type="showPassword ? 'text' : 'password'" autocomplete="current-password" required>
          <button type="button" :aria-label="showPassword ? 'Ocultar contraseña' : 'Mostrar contraseña'" @click="showPassword = !showPassword">
            {{ showPassword ? 'Ocultar' : 'Mostrar' }}
          </button>
        </div>
        <p v-if="errorMessage" class="admin-inline-error" role="alert">{{ errorMessage }}</p>
        <button class="admin-primary-button" type="submit" :disabled="loading">
          {{ loading ? 'Iniciando sesión…' : 'Iniciar sesión' }}
        </button>
      </form>
      <NuxtLink class="admin-back-link" to="/">← Volver al sitio público</NuxtLink>
    </section>
  </main>
</template>
