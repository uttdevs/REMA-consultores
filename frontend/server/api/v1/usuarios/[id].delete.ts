export default defineEventHandler(async (event) => {
  const me = await requireRole(event, ['admin'])
  const id = getRouterParam(event, 'id')
  if (id === me.id) throw apiError(409, 'auto_eliminacion', 'No puedes eliminar tu propia cuenta.')
  const i = db.usuarios.findIndex(x => x.id === id)
  if (i < 0) throw apiError(404, 'no_encontrado', 'Usuario no encontrado.')
  db.usuarios.splice(i, 1)
  return sendNoContent(event)
})
