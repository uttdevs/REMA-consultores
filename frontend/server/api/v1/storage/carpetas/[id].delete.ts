export default defineEventHandler(async (event) => {
  await requireRole(event)
  const id = getRouterParam(event, 'id')!
  const recursivo = getQuery(event).recursivo === 'true'
  const hijos = (pid: string): string[] => db.archivos.filter(i => i.carpeta_padre_id === pid).flatMap(i => [i.id, ...hijos(i.id)])
  const ids = hijos(id)
  if (ids.length && !recursivo) throw apiError(409, 'carpeta_no_vacia', 'La carpeta no está vacía.')
  db.archivos = db.archivos.filter(i => i.id !== id && !ids.includes(i.id))
  return sendNoContent(event)
})
