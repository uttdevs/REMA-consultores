export default defineEventHandler(async (event) => {
  await requireRole(event, ['admin'])
  const i = db.articulos.findIndex(x => x.id === getRouterParam(event, 'id'))
  if (i < 0) throw apiError(404, 'no_encontrado', 'Artículo no encontrado.')
  db.articulos.splice(i, 1)
  return sendNoContent(event)
})
