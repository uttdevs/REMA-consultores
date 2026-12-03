import type { H3Event } from 'h3'
import type { Rol } from '~~/types/api'

export type SesionUsuario = { id: string; nombre: string; email: string; rol: Rol }

export const slugify = (s: string) =>
  s.toLowerCase().normalize('NFD').replace(/[\u0300-\u036f]/g, '').replace(/[^a-z0-9]+/g, '-').replace(/(^-|-$)/g, '')

export function paginate<T>(list: T[], page: unknown, size = 10) {
  const p = Math.max(1, Number(page) || 1)
  return { items: list.slice((p - 1) * size, p * size), total: list.length, page: p }
}

/** Mismo formato de error del contrato: { error: { code, message } } */
export const apiError = (status: number, code: string, message: string) =>
  createError({ statusCode: status, data: { error: { code, message } } })

export const publicUser = ({ password: _p, ...u }: UsuarioDb) => u

/**
 * Valida la sesión de los mocks.
 * - Sin BACKEND_URL: usa los usuarios de prueba en memoria.
 * - Con BACKEND_URL: pregunta al backend Go (GET /api/v1/auth/me) con la misma cookie,
 *   así los mocks de artículos/citas/archivos funcionan con tu login real.
 */
export async function requireRole(event: H3Event, roles?: Rol[]): Promise<SesionUsuario> {
  let u: SesionUsuario | undefined
  const backend = process.env.BACKEND_URL?.replace(/\/$/, '')
  if (backend) {
    try {
      const r = await $fetch<{ user: SesionUsuario }>(`${backend}/api/v1/auth/me`, { headers: { cookie: getHeader(event, 'cookie') ?? '' } })
      u = r.user
    } catch { /* sin sesión válida */ }
  } else {
    const id = getCookie(event, 'rema_session')
    const found = db.usuarios.find(x => x.id === id && x.activo)
    u = found && publicUser(found)
  }
  if (!u) throw apiError(401, 'UNAUTHORIZED', 'Tu sesión expiró. Inicia sesión de nuevo.')
  if (roles && !roles.includes(u.rol)) throw apiError(403, 'FORBIDDEN', 'No tienes permiso para esta acción.')
  return u
}
