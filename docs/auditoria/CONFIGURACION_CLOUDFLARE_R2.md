# Configuración de Cloudflare R2 para REMA

La configuración detallada de creación del bucket, permisos del token, comprobación de conectividad y pruebas está en [configuracion-cloudflare-r2.md](../configuracion-cloudflare-r2.md). Esta nota resume las reglas para guardar secretos y configurar CORS sin ampliar permisos innecesariamente.

## Dónde guardar los datos de la cuenta

Guarda las credenciales reales solo en `backend\.env` en desarrollo local, o en el gestor de secretos/variables privadas del alojamiento del backend en producción. No las pongas en `backend\.env.example`, archivos del frontend, variables `NUXT_PUBLIC_*`, documentación ni issues. El `.env.example` debe contener solo nombres de variable y marcadores ficticios.

Variables necesarias del proveedor:

```dotenv
STORAGE_PROVIDER=cloudflare_r2
R2_ACCOUNT_ID=REEMPLAZAR_CON_ACCOUNT_ID
R2_ACCESS_KEY_ID=REEMPLAZAR_CON_ACCESS_KEY_ID
R2_SECRET_ACCESS_KEY=REEMPLAZAR_CON_SECRET_ACCESS_KEY
R2_BUCKET_NAME=REEMPLAZAR_CON_NOMBRE_DEL_BUCKET
R2_ENDPOINT=https://REEMPLAZAR_CON_ACCOUNT_ID.r2.cloudflarestorage.com
R2_REGION=auto
```

Los valores `REEMPLAZAR_...` son marcadores, no credenciales funcionales. El token debe tener acceso de lectura/escritura al bucket específico que usa REMA; no uses la Global API Key ni permisos globales si no son necesarios. No se leyó el archivo local `backend\.env` durante esta auditoría.

## CORS para la subida del navegador

El navegador envía a R2 un `PUT` con el encabezado `Content-Type`. Para desarrollo local, la regla mínima documentada es:

```json
[
  {
    "AllowedOrigins": ["http://localhost:3000"],
    "AllowedMethods": ["PUT"],
    "AllowedHeaders": ["Content-Type"],
    "MaxAgeSeconds": 3600
  }
]
```

El origen productivo debe ser el dominio HTTPS real del frontend. La política del bucket no se consultó; fusiona la regla necesaria con las políticas existentes y no las reemplaces sin revisarlas. No uses `*`. `CORS_ORIGINS` del backend controla otro límite y no sustituye la política CORS de R2.

La confirmación `HEAD` y la eliminación `DELETE` son llamadas backend-a-R2, no solicitudes del navegador. La descarga actual navega a una URL GET prefirmada y no lee encabezados mediante XHR/fetch.

## Comprobaciones antes de aceptar cambios

- Confirmar el Account ID, bucket privado, endpoint S3 y región `auto`.
- Confirmar en DevTools que la preflight `OPTIONS` y el `PUT` envían el origen exacto y el `Content-Type` esperado.
- Probar en una cuenta/bucket aislado y con un archivo ficticio. No hacer pruebas destructivas contra datos reales.
- Tratar cada URL prefirmada como un secreto temporal. La cancelación conserva un tombstone, intenta borrar el objeto inmediatamente y repite la limpieza cada cinco minutos durante una hora después del TTL más un minuto de margen, ya que R2 no puede revocar una URL emitida.
- Un `HeadBucket` exitoso prueba conectividad/autorización del backend, no CORS desde el navegador.

No se certificó la política CORS real ni una transferencia de navegador contra el bucket durante esta revisión. Para comandos de diagnóstico y pruebas de integración, consulta la guía completa vinculada al inicio de este documento.
