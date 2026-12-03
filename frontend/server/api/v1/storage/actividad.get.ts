// Pendiente en el panel: pantalla de actividad (RF-10). El mock devuelve la forma del contrato.
export default defineEventHandler(async (event) => {
  await requireRole(event, ['admin'])
  return paginate([{ usuario_id: 'u-editor', accion: 'subida', archivo_id: 'f-4', fecha: new Date().toISOString() }], getQuery(event).page)
})
