import type { Usuario } from '~~/types/api'

export function useAuth() {
  const user = useState<Usuario | null>('auth:user', () => null)
  const loaded = useState('auth:loaded', () => false)
  const { api } = useApi()

  async function fetchMe() {
    try { user.value = (await api<{ user: Usuario }>('/auth/me')).user }
    catch { user.value = null }
    finally { loaded.value = true }
  }
  async function login(email: string, password: string) {
    user.value = (await api<{ user: Usuario }>('/auth/login', { method: 'POST', body: { email, password } })).user
    loaded.value = true
  }
  async function logout() {
    try { await api('/auth/logout', { method: 'POST' }) } finally {
      user.value = null
      await navigateTo('/admin/login')
    }
  }
  return { user, loaded, fetchMe, login, logout }
}
