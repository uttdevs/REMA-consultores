export default defineEventHandler(async (event) => {
  const u = await requireRole(event, ['admin', 'editor'])
  const a = db.articulos.find(x => x.id === getRouterParam(event, 'id'))
  if (!a) throw apiError(404, 'no_encontrado', 'Artículo no encontrado.')
  if (u.rol === 'editor' && a.autor_id !== u.id) throw apiError(403, 'sin_permiso', 'Solo puedes editar tus propios artículos.')
  const b = await readBody(event)
  if (b.estado === 'programado' && (!b.fecha_publicacion || new Date(b.fecha_publicacion) <= new Date()))
    throw apiError(422, 'validacion', 'Un artículo programado necesita una fecha futura.')
  for (const k of ['titulo', 'slug', 'cuerpo', 'extracto', 'imagen_portada', 'meta_titulo', 'meta_descripcion', 'estado', 'fecha_publicacion']) {
    if (b[k] !== undefined && !(k === 'slug' && !b[k])) (a as any)[k] = b[k]
  }
  a.actualizado_en = new Date().toISOString()
  return a
})
