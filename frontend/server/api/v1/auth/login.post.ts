export default defineEventHandler(async (event) => {
  const { email, password } = await readBody(event)
  const u = db.usuarios.find(x => x.email === email)
  if (!u || !u.activo || u.password !== password) throw apiError(401, 'credenciales_invalidas', 'Correo o contraseña incorrectos.')
  setCookie(event, 'rema_session', u.id, { httpOnly: true, sameSite: 'lax', path: '/', maxAge: 60 * 60 * 8 })
  return { user: publicUser(u) }
})
