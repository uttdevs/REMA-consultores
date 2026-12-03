export default defineEventHandler(async (event) => {
  await requireRole(event, ['admin'])
  const u = db.usuarios.find(x => x.id === getRouterParam(event, 'id'))
  if (!u) throw apiError(404, 'no_encontrado', 'Usuario no encontrado.')
  const b = await readBody(event)
  for (const k of ['rol', 'activo', 'nombre'] as const) if (b[k] !== undefined) (u as any)[k] = b[k]
  return publicUser(u)
})
