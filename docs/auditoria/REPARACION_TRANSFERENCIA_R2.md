# Reparación y diagnóstico de transferencia a Cloudflare R2

**Fecha:** 2026-12-02
**Estado:** correcciones de código implementadas; validación real desde la interfaz pendiente.

## Resumen

La transferencia reportó dos fallos diferentes:

1. El `PUT` del navegador no recibió una respuesta accesible. Esto puede deberse a CORS/preflight, DNS, TLS o red; ese evento del navegador no permite afirmar que CORS sea la causa.
2. La limpieza del intento recibió `404`. La ruta de cancelación existe en el código fuente actual, pero el API que estaba ejecutándose no la reconocía. La misma prueba sin autenticación obtuvo `401` en la ruta DELETE de archivos ya existente, lo que confirmó que el API sí estaba atendiendo rutas del módulo. El proceso en ejecución era anterior al cambio que añadió la ruta de cancelación.

La reparación mejora los mensajes para distinguir estos casos, conserva el error original del `PUT` si falla la limpieza, hace idempotente la eliminación de claves inexistentes y confirma el estado del archivo junto con su actividad en una transacción MySQL.

## Orígenes y política CORS

El origen local del frontend configurado en Playwright es `http://localhost:3000`; el API local predeterminado es `http://localhost:8080`. El origen de producción no está definido en la configuración versionada del frontend, así que debe obtenerse de la URL real del sitio desplegado y no se inventa aquí.

Para el flujo actual, el navegador envía a R2 un `PUT` con `Content-Type`. El `HEAD` de confirmación y el `DELETE` los ejecuta el backend. La descarga abre una URL `GET` prefirmada como navegación, no con `fetch`/XHR; por eso actualmente no necesita añadir `GET` a CORS. No se configura `ExposeHeaders` porque la interfaz no lee encabezados de respuesta de R2.

Ejemplo mínimo para desarrollo local; combinarlo con las reglas existentes del bucket, no reemplazarlas sin revisarlas:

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

La política CORS actualmente guardada en Cloudflare no se consultó, y no se ha probado la preflight real contra el bucket. Añadir el origen HTTPS exacto de producción solo cuando se confirme el dominio desplegado. El CORS del bucket y `CORS_ORIGINS` del backend son controles separados.

## Cambios realizados

- La UI ahora muestra los estados HTTP observables del `PUT`: para `403` indica revisar expiración, firma/MIME y permisos; para `404`, bucket/endpoint. Si el navegador no obtiene una respuesta HTTP, informa que puede ser preflight/CORS o un problema de DNS, TLS o red, e indica revisar `OPTIONS` y `PUT` en DevTools. No presenta CORS como causa confirmada.
- Si la cancelación devuelve `404`, la UI advierte que el API puede estar desactualizado y que el intento podría continuar pendiente, sin reemplazar el mensaje original del `PUT`.
- `DeleteObject` tolera únicamente errores identificados como `NoSuchKey`, `NotFound` o código `404`. `NoSuchBucket` y otros errores siguen siendo visibles.
- La cancelación de una subida conserva un tombstone mientras la URL PUT prefirmada pueda estar vigente. El backend intenta borrar el objeto inmediatamente y repite el borrado cada cinco minutos durante una hora, comenzando después del TTL más un minuto de margen; solo entonces retira el tombstone. Un worker periódico reintenta los fallos y registra los errores sin eliminar la evidencia necesaria para la limpieza.
- Los errores R2 ahora conservan su tipo a través del servicio y registran diagnósticos permitidos (operación, código y estado HTTP) sin imprimir URL prefirmada ni credenciales.
- El cambio de estado `pendiente` a `disponible` y el registro de la actividad `subida` ocurren en una transacción. Si falla la persistencia, ambos cambios se revierten y la confirmación puede reintentarse.
- La guía de configuración incluye una regla CORS mínima para el origen local documentado.

## Validación y límites

- `npm run typecheck` en `frontend`: correcto.
- `go vet ./internal/modules/storage/...` en `backend`: correcto.
- `git diff --check`: correcto; Git solo mostró avisos de conversión de finales de línea en archivos del worktree.
- `go test` compiló los paquetes relevantes, pero Windows Application Control bloqueó la ejecución de los binarios de prueba (`*.test.exe`); por ello, los tests unitarios no se consideran ejecutados satisfactoriamente.
- Tras la autorización para usar el entorno aislado, se reinició el API actualizado. `GET /api/salud` respondió `200`; la ruta de cancelación respondió `401` sin sesión, confirmando que el endpoint ya está registrado y protegido.
- No se ejecutó el test de CORS contra R2, no se cargaron objetos y no se verificó la UI con una transferencia real: la página integrada seguía en el acceso administrativo y no se estableció una sesión para esa pestaña.
- El arranque del API conectó a la base de prueba y ejecutó `CreateTables`, que puede crear/verificar tablas. No se hicieron operaciones de archivos ni se modificaron registros de negocio. No se leyó `backend/.env` ni se inspeccionó la política CORS guardada en Cloudflare.

## Prueba de aceptación pendiente

La base MySQL aislada fue confirmada y el API actualizado está en ejecución. Para completar la aceptación, iniciar sesión en la UI local y probar un archivo ficticio en el bucket de prueba:

1. Abrir `http://localhost:3000/admin/login` e iniciar sesión en el panel.
2. Desde la UI, subir un archivo ficticio permitido en el entorno de prueba.
3. En DevTools > Network, comprobar la preflight `OPTIONS` y el `PUT`: origen exacto permitido, método `PUT`, encabezado `Content-Type` permitido y respuesta HTTP del `PUT`.
4. Confirmar que el API valida `HEAD`, registra la fila disponible y la actividad de subida en MySQL.
5. Si falla, conservar el estado HTTP y el código de error; no compartir ni registrar la URL prefirmada.

Hasta completar esta prueba, no se afirma que la transferencia esté resuelta en el entorno real.
