export default defineNuxtRouteMiddleware(async () => {
  if (import.meta.server) return

  const auth = useState<{
    user: { id: string; nombre: string; email: string; rol: 'admin' | 'editor' | 'empleado' } | null
    checked: boolean
  }>('admin-auth', () => ({ user: null, checked: false }))

  if (!auth.value.checked) {
    try {
      const api = useAdminApi()
      const response = await api.me()
      auth.value = { user: response.user, checked: true }
    } catch {
      auth.value = { user: null, checked: true }
      return navigateTo('/admin/login')
    }
  }

  if (!auth.value.user) return navigateTo('/admin/login')
})
