export default defineEventHandler(async (event) => {
  const u = await requireRole(event)
  const b = await readBody(event)
  if (!b.nombre) throw apiError(422, 'validacion', 'El nombre es obligatorio.')
  const c: ItemDb = { id: newId(), nombre: b.nombre, tipo: 'carpeta', carpeta_padre_id: b.carpeta_padre_id ?? null, tamano_bytes: null, mime_type: null, subido_por: u.id, creado_en: new Date().toISOString(), disponible: true }
  db.archivos.push(c)
  setResponseStatus(event, 201)
  return c
})
