import type { Rol } from '~~/types/api'

// Protege solo /admin. El sitio público no se ve afectado.
// En cada página: definePageMeta({ roles: ['admin'] })
export default defineNuxtRouteMiddleware(async (to) => {
  if (to.path !== '/admin' && !to.path.startsWith('/admin/')) return

  const { user, loaded, fetchMe } = useAuth()
  if (!loaded.value) await fetchMe()

  if (to.path === '/admin/login') return user.value ? navigateTo('/admin') : undefined
  if (!user.value) return navigateTo('/admin/login')

  const roles = to.meta.roles as Rol[] | undefined
  if (roles && !roles.includes(user.value.rol)) return navigateTo('/admin')
})
