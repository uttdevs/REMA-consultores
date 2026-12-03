export default defineEventHandler(async (event) => {
  await requireRole(event)
  const f = db.archivos.find(i => i.id === getRouterParam(event, 'id'))
  if (!f) throw apiError(404, 'no_encontrado', 'Archivo no encontrado.')
  f.disponible = true
  return f
})
