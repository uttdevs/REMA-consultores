// Tipos derivados del contrato de API. Fuente de verdad: el documento "Contrato de API".
export type Rol = 'admin' | 'editor' | 'empleado'

export interface Usuario { id: string; nombre: string; email: string; rol: Rol; activo: boolean; creado_en: string }
export interface Paginado<T> { items: T[]; total: number; page: number }

export type EstadoArticulo = 'borrador' | 'programado' | 'publicado'
export interface Articulo {
  id: string; titulo: string; slug: string; cuerpo: string; extracto: string
  imagen_portada: string | null; meta_titulo: string; meta_descripcion: string
  estado: EstadoArticulo; fecha_publicacion: string | null
  autor_id: string; creado_en: string; actualizado_en: string
}

export type EstadoCita = 'pendiente' | 'confirmada' | 'cancelada' | 'completada'
export interface Cita {
  id: string; usuario_id: string | null; nombre: string; correo: string; telefono: string | null
  servicio_id: string; oficina_id: string | null; modalidad: 'presencial' | 'en_linea'
  fecha_hora: string; duracion_minutos: number; estado: EstadoCita; notas: string | null
}
export interface Servicio { id: string; nombre: string; duracion_minutos: number }
export interface Oficina { id: string; nombre: string }

export interface ItemStorage {
  id: string; nombre: string; tipo: 'archivo' | 'carpeta'; carpeta_padre_id: string | null
  tamano_bytes: number | null; mime_type: string | null; subido_por: string; creado_en: string
}
