// Mock: no procesa el .docx; devuelve HTML de ejemplo con la forma del contrato.
export default defineEventHandler(async (event) => {
  await requireRole(event, ['admin', 'editor'])
  await readMultipartFormData(event)
  return { cuerpo_html: '<h2>Documento importado</h2><p>Este texto simula la conversión de Mammoth/Pandoc.</p>', imagenes_subidas: [] }
})
