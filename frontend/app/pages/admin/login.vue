<script setup lang="ts">
definePageMeta({ layout: 'admin-blank' })
const { login } = useAuth()
const email = ref('')
const password = ref('')
const error = ref('')
const loading = ref(false)

async function submit() {
  error.value = ''
  loading.value = true
  try {
    await login(email.value, password.value)
    await navigateTo('/admin')
  } catch (e: any) {
    error.value = e.status === 429 ? 'Demasiados intentos fallidos. Espera 15 minutos.' : e.message
  } finally {
    loading.value = false
  }
}
</script>

<template>
  <div class="login">
    <div class="panel">
      <img src="/images/logo-rema.png" alt="REMA Consultores" class="logo">
      <h1>Panel del equipo</h1>
      <p class="muted">Entra con la cuenta que te creó un administrador.</p>
      <form @submit.prevent="submit">
        <div class="field">
          <label for="email">Correo</label>
          <input id="email" v-model="email" type="email" autocomplete="username" required>
        </div>
        <div class="field">
          <label for="pw">Contraseña</label>
          <input id="pw" v-model="password" type="password" autocomplete="current-password" required>
        </div>
        <p v-if="error" class="err" role="alert">{{ error }}</p>
        <button class="btn primary" :disabled="loading" style="width:100%">{{ loading ? 'Entrando…' : 'Entrar' }}</button>
      </form>
    </div>
  </div>
</template>
