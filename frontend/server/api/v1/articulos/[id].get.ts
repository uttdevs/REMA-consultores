export default defineEventHandler(async (event) => {
  await requireRole(event, ['admin', 'editor'])
  const a = db.articulos.find(x => x.id === getRouterParam(event, 'id'))
  if (!a) throw apiError(404, 'no_encontrado', 'Artículo no encontrado.')
  return a
})
