export default defineEventHandler(async (event) => {
  await requireRole(event, ['admin'])
  const page = paginate(db.usuarios.map(publicUser), getQuery(event).page)
  return page
})
