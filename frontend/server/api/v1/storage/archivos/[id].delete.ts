export default defineEventHandler(async (event) => {
  await requireRole(event)
  db.archivos = db.archivos.filter(i => i.id !== getRouterParam(event, 'id'))
  return sendNoContent(event)
})
