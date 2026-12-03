export default defineEventHandler(async (event) => {
  await requireRole(event)
  // En producción: URL prefirmada de descarga + registro en el log de actividad (RF-10)
  return { url_descarga: 'data:text/plain;charset=utf-8,Archivo%20de%20ejemplo%20(mock)' }
})
