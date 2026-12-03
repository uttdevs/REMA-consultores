export default defineEventHandler(async (event) => {
  await requireRole(event, ['admin'])
  const b = await readBody(event)
  if (!b.nombre || !b.email || !b.password_temporal) throw apiError(422, 'validacion', 'Nombre, correo y contraseña temporal son obligatorios.')
  if (db.usuarios.some(u => u.email === b.email)) throw apiError(409, 'correo_duplicado', 'Ya existe un usuario con ese correo.')
  const u: UsuarioDb = { id: newId(), nombre: b.nombre, email: b.email, rol: b.rol ?? 'editor', activo: true, password: b.password_temporal, creado_en: new Date().toISOString() }
  db.usuarios.push(u)
  setResponseStatus(event, 201)
  return publicUser(u)
})
