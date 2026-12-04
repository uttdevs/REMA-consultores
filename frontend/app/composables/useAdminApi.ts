export interface AdminUser {
  id: string
  nombre: string
  email: string
  rol: 'admin' | 'editor' | 'empleado'
}

export interface ProfessionalProfile {
  cedula_profesional: string
  especialidad: string
  area_practica: string
  descripcion: string
  anos_experiencia: number | null
  fotografia_url: string
  activo: boolean
}

export interface ManagedUser extends AdminUser {
  apellido_paterno: string
  apellido_materno: string
  nombre_usuario: string
  telefono: string
  activo: boolean
  es_abogado: boolean
  perfil_profesional?: ProfessionalProfile
  creado_en: string
}

export interface UserStatistics {
  total: number
  administradores: number
  editores: number
  empleados: number
  abogados: number
  no_abogados: number
  activos: number
  inactivos: number
}

export interface StorageFolder {
  id: string
  nombre: string
  tipo: 'carpeta'
  carpeta_padre_id: string | null
  tamano_bytes: null
  mime_type: null
  subido_por: string
  creado_en: string
}

export interface StorageFile {
  id: string
  nombre: string
  tipo: 'archivo'
  carpeta_padre_id: string | null
  tamano_bytes: number | null
  mime_type: string | null
  subido_por: string
  creado_en: string
}

export interface StorageActivity {
  usuario_id: string
  usuario_nombre: string
  accion: 'subida' | 'descarga' | 'eliminacion'
  archivo_id: string
  archivo_nombre: string
  fecha: string
}

export interface ArticleFile {
  id: string
  name: string
  mime_type?: string
  tamano_bytes?: number
  url?: string
}

export interface Article {
  id: string
  slug: string
  title: string
  subtitle: string
  content: string
  cover_file_id?: string | null
  status: 'draft' | 'published'
  author_id: string
  created_at: string
  published_at?: string | null
  updated_at: string
  attachments: ArticleFile[]
  cover_url?: string
}

export const useAdminApi = () => {
  const config = useRuntimeConfig()
  const base = String(config.public.apiBase || '').replace(/\/$/, '')

  function url(path: string) {
    return `${base}${path}`
  }

  async function request<T>(path: string, options: Record<string, unknown> = {}) {
    try {
      return await $fetch<T>(url(path), {
        credentials: 'include',
        ...options
      })
    } catch (error: any) {
      const status = error?.statusCode || error?.status || error?.response?.status
      if (status === 401) {
        await navigateTo('/admin/login')
      }
      throw error
    }
  }

  return {
    login(email: string, password: string) {
      return request<{ user: AdminUser }>('/api/v1/auth/login', {
        method: 'POST',
        body: { email, password }
      })
    },
    me() {
      return request<{ user: AdminUser }>('/api/v1/auth/me')
    },
    users(params: { page: number; limit: number; q?: string; rol?: string; es_abogado?: string; activo?: string }) {
      const query = new URLSearchParams()
      for (const [key, value] of Object.entries(params)) {
        if (value !== undefined && value !== '') query.set(key, String(value))
      }
      return request<{ items: ManagedUser[]; total: number; page: number; stats: UserStatistics }>(
        `/api/v1/admin/users?${query.toString()}`
      )
    },
    createUser(body: Record<string, unknown>) {
      return request<ManagedUser>('/api/v1/admin/users', { method: 'POST', body })
    },
    updateUser(id: string, body: Record<string, unknown>) {
      return request<ManagedUser>(`/api/v1/admin/users/${encodeURIComponent(id)}`, { method: 'PATCH', body })
    },
    updateUserRole(id: string, rol: AdminUser['rol']) {
      return request<ManagedUser>(`/api/v1/admin/users/${encodeURIComponent(id)}/role`, {
        method: 'PATCH',
        body: { rol }
      })
    },
    updateUserStatus(id: string, activo: boolean) {
      return request<ManagedUser>(`/api/v1/admin/users/${encodeURIComponent(id)}/status`, {
        method: 'PATCH',
        body: { activo }
      })
    },
    professionalProfile(id: string) {
      return request<ProfessionalProfile>(`/api/v1/admin/users/${encodeURIComponent(id)}/professional-profile`)
    },
    updateProfessionalProfile(id: string, body: ProfessionalProfile) {
      return request<ProfessionalProfile>(`/api/v1/admin/users/${encodeURIComponent(id)}/professional-profile`, {
        method: 'PUT',
        body
      })
    },
    resetUserPassword(id: string, password_temporal: string) {
      return request<{ mensaje: string }>(`/api/v1/admin/users/${encodeURIComponent(id)}/password-reset`, {
        method: 'POST',
        body: { password_temporal }
      })
    },
    logout() {
      return request<void>('/api/v1/auth/logout', { method: 'POST' })
    },
    content(folderId: string) {
      return request<{ carpetas: StorageFolder[]; archivos: StorageFile[] }>(
        `/api/v1/storage/carpetas/${encodeURIComponent(folderId)}/contenido`
      )
    },
    createFolder(nombre: string, carpetaPadreId: string | null) {
      return request<StorageFolder>('/api/v1/storage/carpetas', {
        method: 'POST',
        body: { nombre, carpeta_padre_id: carpetaPadreId }
      })
    },
    requestUpload(nombre: string, carpetaPadreId: string | null, mimeType: string, tamanoBytes: number) {
      return request<{ url_subida: string; archivo_id: string }>('/api/v1/storage/archivos/solicitar-subida', {
        method: 'POST',
        body: {
          nombre,
          carpeta_padre_id: carpetaPadreId,
          mime_type: mimeType,
          tamano_bytes: tamanoBytes
        }
      })
    },
    confirmUpload(id: string) {
      return request<StorageFile>(`/api/v1/storage/archivos/${encodeURIComponent(id)}/confirmar`, { method: 'POST' })
    },
    download(id: string) {
      return request<{ url_descarga: string }>(`/api/v1/storage/archivos/${encodeURIComponent(id)}/descargar`)
    },
    updateFile(id: string, body: { nombre?: string; carpeta_padre_id?: string | null }) {
      return request<StorageFile>(`/api/v1/storage/archivos/${encodeURIComponent(id)}`, {
        method: 'PATCH',
        body
      })
    },
    deleteFile(id: string) {
      return request<void>(`/api/v1/storage/archivos/${encodeURIComponent(id)}`, { method: 'DELETE' })
    },
    cancelUpload(id: string) {
      return request<void>(`/api/v1/storage/archivos/${encodeURIComponent(id)}/pendiente`, { method: 'DELETE' })
    },
    deleteFolder(id: string, recursive = false) {
      return request<void>(`/api/v1/storage/carpetas/${encodeURIComponent(id)}${recursive ? '?recursivo=true' : ''}`, {
        method: 'DELETE'
      })
    },
    activity(usuarioId = '', tipo = '', page = 1) {
      const params = new URLSearchParams()
      if (usuarioId) params.set('usuario_id', usuarioId)
      if (tipo) params.set('tipo', tipo)
      params.set('page', String(page))
      return request<{ items: StorageActivity[]; total: number; page: number }>(
        `/api/v1/storage/actividad?${params.toString()}`
      )
    },
    availableFiles() {
      return request<{ archivos: StorageFile[] }>('/api/v1/storage/archivos')
    },
    articles() {
      return request<{ items: Article[] }>('/api/v1/articles/admin')
    },
    createArticle(body: Record<string, unknown>) {
      return request<Article>('/api/v1/articles', { method: 'POST', body })
    },
    updateArticle(id: string, body: Record<string, unknown>) {
      return request<Article>(`/api/v1/articles/${encodeURIComponent(id)}`, { method: 'PATCH', body })
    },
    publishArticle(id: string) {
      return request<Article>(`/api/v1/articles/${encodeURIComponent(id)}/publish`, { method: 'POST' })
    },
    unpublishArticle(id: string) {
      return request<Article>(`/api/v1/articles/${encodeURIComponent(id)}/unpublish`, { method: 'POST' })
    },
    deleteArticle(id: string) {
      return request<void>(`/api/v1/articles/${encodeURIComponent(id)}`, { method: 'DELETE' })
    }
  }
}
