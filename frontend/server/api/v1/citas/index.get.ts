export default defineEventHandler(async (event) => {
  await requireRole(event, ['admin', 'editor'])
  const { estado, fecha, servicio_id, oficina_id, page } = getQuery(event) as Record<string, string>
  let list = [...db.citas].sort((a, b) => a.fecha_hora.localeCompare(b.fecha_hora))
  if (estado) list = list.filter(c => c.estado === estado)
  if (servicio_id) list = list.filter(c => c.servicio_id === servicio_id)
  if (oficina_id) list = list.filter(c => c.oficina_id === oficina_id)
  if (fecha) list = list.filter(c => new Date(c.fecha_hora).toLocaleDateString('en-CA') === fecha)
  return paginate(list, page)
})
