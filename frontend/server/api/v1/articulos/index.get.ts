export default defineEventHandler(async (event) => {
  await requireRole(event, ['admin', 'editor'])
  const { estado, autor_id, q, page } = getQuery(event) as Record<string, string>
  let list = [...db.articulos].sort((a, b) => b.actualizado_en.localeCompare(a.actualizado_en))
  if (estado) list = list.filter(a => a.estado === estado)
  if (autor_id) list = list.filter(a => a.autor_id === autor_id)
  if (q) list = list.filter(a => a.titulo.toLowerCase().includes(q.toLowerCase()))
  return paginate(list, page)
})
