export default defineEventHandler(async (event) => {
  const u = await requireRole(event, ['admin', 'editor'])
  const b = await readBody(event)
  if (!b.titulo) throw apiError(422, 'validacion', 'El título es obligatorio.')
  if (b.estado === 'programado' && (!b.fecha_publicacion || new Date(b.fecha_publicacion) <= new Date()))
    throw apiError(422, 'validacion', 'Un artículo programado necesita una fecha futura.')
  const base = b.slug || slugify(b.titulo)
  let slug = base, n = 2
  while (db.articulos.some(a => a.slug === slug)) slug = `${base}-${n++}`
  const now = new Date().toISOString()
  const a = { id: newId(), titulo: b.titulo, slug, cuerpo: b.cuerpo ?? '', extracto: b.extracto ?? '', imagen_portada: b.imagen_portada ?? null,
    meta_titulo: b.meta_titulo ?? '', meta_descripcion: b.meta_descripcion ?? '', estado: b.estado ?? 'borrador',
    fecha_publicacion: b.fecha_publicacion ?? null, autor_id: u.id, creado_en: now, actualizado_en: now }
  db.articulos.push(a)
  setResponseStatus(event, 201)
  return a
})
