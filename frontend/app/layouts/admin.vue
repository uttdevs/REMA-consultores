<script setup lang="ts">
import type { Rol } from '~~/types/api'

useHead({ title: 'Panel | REMA Consultores', meta: [{ name: 'robots', content: 'noindex, nofollow' }] })

const { user, logout } = useAuth()
const { toasts } = useToast()
const route = useRoute()

const nav: { to: string; label: string; roles: Rol[] }[] = [
  { to: '/admin', label: 'Resumen', roles: ['admin', 'editor', 'empleado'] },
  { to: '/admin/citas', label: 'Citas', roles: ['admin', 'editor'] },
  { to: '/admin/articulos', label: 'Artículos', roles: ['admin', 'editor'] },
  { to: '/admin/storage', label: 'Archivos', roles: ['admin', 'editor', 'empleado'] },
  { to: '/admin/usuarios', label: 'Usuarios', roles: ['admin'] },
]
const items = computed(() => nav.filter(n => user.value && n.roles.includes(user.value.rol)))
const active = (to: string) => (to === '/admin' ? route.path === '/admin' : route.path.startsWith(to))
</script>

<template>
  <div class="adm">
    <div class="shell">
      <aside class="side">
        <NuxtLink to="/admin" class="brand" aria-label="Inicio del panel">
          <img src="/images/logo-rema-blanco.png" alt="REMA Consultores">
        </NuxtLink>
        <nav aria-label="Principal">
          <NuxtLink v-for="n in items" :key="n.to" :to="n.to" :class="{ on: active(n.to) }">{{ n.label }}</NuxtLink>
        </nav>
        <div v-if="user" class="me">
          <strong>{{ user.nombre }}</strong>
          <AdmStatusBadge :value="user.rol" />
          <NuxtLink to="/" class="sitelink">Ver el sitio</NuxtLink>
          <button class="btn ghost light" @click="logout">Cerrar sesión</button>
        </div>
      </aside>
      <main class="main"><slot /></main>
      <div class="toasts" role="status" aria-live="polite">
        <div v-for="t in toasts" :key="t.id" class="toast" :class="t.kind">{{ t.text }}</div>
      </div>
    </div>
  </div>
</template>
