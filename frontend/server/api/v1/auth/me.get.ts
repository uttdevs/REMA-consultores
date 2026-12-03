export default defineEventHandler(async (event) => ({ user: await requireRole(event) }))
