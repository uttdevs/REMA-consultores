export default defineEventHandler(async (event) => {
  await requireRole(event, ['admin', 'editor'])
  const c = db.citas.find(x => x.id === getRouterParam(event, 'id'))
  if (!c) throw apiError(404, 'no_encontrado', 'Cita no encontrada.')
  const b = await readBody(event)
  if (b.estado) c.estado = b.estado
  if (b.notas !== undefined) c.notas = b.notas || null
  return c
})
