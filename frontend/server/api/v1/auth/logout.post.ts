export default defineEventHandler(async (event) => {
  await requireRole(event)
  deleteCookie(event, 'rema_session', { path: '/' })
  return sendNoContent(event)
})
