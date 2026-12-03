export default defineEventHandler(async (event) => {
  const u = await requireRole(event)
  const b = await readBody(event)
  const f: ItemDb = { id: newId(), nombre: b.nombre, tipo: 'archivo', carpeta_padre_id: b.carpeta_padre_id ?? null, tamano_bytes: b.tamano_bytes, mime_type: b.mime_type, subido_por: u.id, creado_en: new Date().toISOString(), disponible: false }
  db.archivos.push(f)
  // En producción esta URL es una URL prefirmada del bucket (S3/MinIO)
  return { url_subida: `/api/v1/storage/mock-upload/${f.id}`, archivo_id: f.id }
})
