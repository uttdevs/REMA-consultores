export default defineEventHandler(async (event) => {
  await requireRole(event)
  const id = getRouterParam(event, 'id')
  const padre = id === 'raiz' ? null : id
  const items = db.archivos.filter(i => i.carpeta_padre_id === padre && i.disponible)
  return { carpetas: items.filter(i => i.tipo === 'carpeta'), archivos: items.filter(i => i.tipo === 'archivo') }
})
