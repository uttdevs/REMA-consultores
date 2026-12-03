// Base en memoria para desarrollar el panel sin backend. Se reinicia al reiniciar `nuxt dev`.
import type { Usuario, Articulo, Cita, Servicio, Oficina, ItemStorage } from '~~/types/api'

export type UsuarioDb = Usuario & { password: string }
export type ItemDb = ItemStorage & { disponible: boolean }

// Local a propósito: evita import circular con helpers.ts
const slug = (s: string) => s.toLowerCase().normalize('NFD').replace(/[\u0300-\u036f]/g, '').replace(/[^a-z0-9]+/g, '-').replace(/(^-|-$)/g, '')

const iso = (diasDesdeHoy: number, hora = 10) => {
  const d = new Date(); d.setDate(d.getDate() + diasDesdeHoy); d.setHours(hora, 0, 0, 0); return d.toISOString()
}

function seed() {
  const usuarios: UsuarioDb[] = [
    { id: 'u-admin', nombre: 'Rosa Medina', email: 'admin@rema.mx', password: 'admin123', rol: 'admin', activo: true, creado_en: iso(-90) },
    { id: 'u-editor', nombre: 'Eduardo Ramos', email: 'editor@rema.mx', password: 'editor123', rol: 'editor', activo: true, creado_en: iso(-60) },
    { id: 'u-emp', nombre: 'Marta Ortiz', email: 'empleado@rema.mx', password: 'empleado123', rol: 'empleado', activo: true, creado_en: iso(-30) },
  ]
  const servicios: Servicio[] = [
    { id: 's-fiscal', nombre: 'Asesoría fiscal', duracion_minutos: 60 },
    { id: 's-conta', nombre: 'Contabilidad para pymes', duracion_minutos: 45 },
    { id: 's-diag', nombre: 'Diagnóstico inicial', duracion_minutos: 30 },
  ]
  const oficinas: Oficina[] = [{ id: 'o-puebla', nombre: 'Puebla centro' }, { id: 'o-tez', nombre: 'Teziutlán' }]
  const cita = (n: number, nombre: string, s: string, estado: Cita['estado'], dias: number, hora: number, pres = true): Cita => ({
    id: `c-${n}`, usuario_id: null, nombre, correo: `${nombre.split(' ')[0].toLowerCase()}@correo.com`, telefono: '+52 231 555 01' + n,
    servicio_id: s, oficina_id: pres ? 'o-tez' : null, modalidad: pres ? 'presencial' : 'en_linea',
    fecha_hora: iso(dias, hora), duracion_minutos: servicios.find(x => x.id === s)!.duracion_minutos, estado, notas: null,
  })
  const citas: Cita[] = [
    cita(1, 'Laura Vega', 's-fiscal', 'pendiente', 1, 10), cita(2, 'Pedro Ríos', 's-diag', 'pendiente', 2, 12, false),
    cita(3, 'Ana Torres', 's-conta', 'confirmada', 3, 9), cita(4, 'Jorge Luna', 's-fiscal', 'completada', -4, 11),
    cita(5, 'Sofía Cruz', 's-diag', 'cancelada', -2, 16, false), cita(6, 'Iván Mora', 's-conta', 'pendiente', 5, 13),
  ]
  const art = (n: number, titulo: string, estado: Articulo['estado'], autor: string, fp: string | null): Articulo => ({
    id: `a-${n}`, titulo, slug: slug(titulo), cuerpo: `<p>Contenido de ejemplo de <strong>${titulo}</strong>.</p>`, extracto: `Resumen de ${titulo}.`,
    imagen_portada: null, meta_titulo: titulo, meta_descripcion: '', estado, fecha_publicacion: fp, autor_id: autor, creado_en: iso(-n * 3), actualizado_en: iso(-n),
  })
  const articulos: Articulo[] = [
    art(1, 'Cambios fiscales para 2027', 'publicado', 'u-admin', iso(-5)), art(2, 'Cómo preparar tu declaración anual', 'borrador', 'u-editor', null),
    art(3, 'Guía de facturación electrónica', 'programado', 'u-editor', iso(6)), art(4, 'Errores comunes en nómina', 'publicado', 'u-editor', iso(-12)),
    art(5, 'Deducciones para pymes', 'borrador', 'u-admin', null),
  ]
  const archivos: ItemDb[] = [
    { id: 'f-1', nombre: 'Contratos', tipo: 'carpeta', carpeta_padre_id: null, tamano_bytes: null, mime_type: null, subido_por: 'u-admin', creado_en: iso(-40), disponible: true },
    { id: 'f-2', nombre: 'Plantillas', tipo: 'carpeta', carpeta_padre_id: null, tamano_bytes: null, mime_type: null, subido_por: 'u-admin', creado_en: iso(-35), disponible: true },
    { id: 'f-3', nombre: 'Manual de procesos.pdf', tipo: 'archivo', carpeta_padre_id: null, tamano_bytes: 482113, mime_type: 'application/pdf', subido_por: 'u-admin', creado_en: iso(-20), disponible: true },
    { id: 'f-4', nombre: 'Contrato tipo.docx', tipo: 'archivo', carpeta_padre_id: 'f-1', tamano_bytes: 38120, mime_type: 'application/vnd.openxmlformats-officedocument.wordprocessingml.document', subido_por: 'u-editor', creado_en: iso(-18), disponible: true },
  ]
  return { usuarios, servicios, oficinas, citas, articulos, archivos }
}

const g = globalThis as any
export const db: ReturnType<typeof seed> = (g.__remaDb ??= seed())
export const newId = () => crypto.randomUUID()
