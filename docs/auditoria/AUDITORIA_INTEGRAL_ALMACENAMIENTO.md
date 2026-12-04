# Auditoría integral del almacenamiento

**Fecha:** 2026-12-03
**Alcance:** permisos de almacenamiento, CRUD, consistencia MySQL/R2, flujo de subida, configuración CORS disponible en el repositorio y validaciones ejecutables localmente. No se mostraron ni registraron valores de `.env`, no se inspeccionaron datos de producción y no se consultó la política CORS de la cuenta Cloudflare.

## Actualización de validación (2026-12-03)

La fase 2 documentó el CRUD aislado y el bloqueo CORS inicial. La fase 3, registrada abajo, prevalece para el estado actual de la política CORS y de las cargas del navegador.

- `go test ./...`, `go vet ./...`, `go build ./...`, `pnpm run typecheck` y `pnpm run build` terminaron correctamente.
- La prueba real de R2 `TestR2IntegrationObjectRoundTrip` pasó con objetos temporales aleatorios bajo `audit-integration/`: confirmó subida, HEAD de metadatos/tamaño/MIME, descarga con SHA-256 coincidente y eliminación seguida de verificación de ausencia, tanto para un objeto pequeño como para uno de 5 MiB. No modificó MySQL ni documentos existentes.
- `TestR2IntegrationBrowserPUTCORS` obtuvo HTTP 403 para la preflight desde `http://localhost:3000`, sin encabezados `Access-Control-Allow-*`. R2 no permitió esa solicitud de navegador; la política debe permitir el origen exacto, `PUT` y `Content-Type`. No se inspeccionó ni modificó la política remota.
- La primera prueba de MySQL de solo lectura no pudo conectarse al puerto habitual 3306. Para la fase 2 se usó MariaDB 10.4.32 en `127.0.0.1:3307`, con un datadir y esquema `rema_test` aislados fuera del repositorio; no se inició ni modificó el datadir existente de XAMPP.
- `go run ./cmd/check-r2` terminó con código 1 porque Code Integrity bloqueó el ejecutable temporal no firmado generado por Go. El proceso fue `C:\Program Files\Go\bin\go.exe`; el ejecutable bloqueado fue `C:\Users\crist\AppData\Local\go-build\f4\f432c05def8234649d775de1a772053bc1ec1d6632cc1ea4de59f003e06110ce-d\check-r2.exe` (SHA-256 `F432C05DEF8234649D775DE1A772053BC1EC1D6632CC1EA4DE59F003E06110CE`, firma `NotSigned`). Code Integrity registró los eventos 3033 y 3077 indicando que no cumplía la política de firma empresarial. No hubo eventos coincidentes de Defender; no se desactivaron controles ni se intentó evadir la política. La alternativa `go test` sí ejecutó satisfactoriamente el ciclo remoto de R2.

### Fase 2: CRUD autenticado y CORS

- La preflight `OPTIONS` a la API desde `http://localhost:3000` respondió 204 con los encabezados CORS esperados. Esto es independiente de la política CORS de R2.
- En la base aislada, el flujo API con administrador completó login, solicitud de subida, PUT prefirmado directo a R2, confirmación, listado, descarga con SHA-256 coincidente, cambio de nombre y eliminación. Un empleado de prueba recibió 403 al intentar descargar un archivo ajeno.
- En la UI se inició sesión, apareció el archivo de prueba y el cambio de nombre y la eliminación terminaron correctamente. La descarga abrió el contenido de R2 en el navegador; Playwright no produjo un evento de descarga, por lo que la verificación de bytes y SHA-256 se atribuye a la prueba API. La carga desde UI fue rechazada por CORS de R2 y la UI mostró el error, sin indicar éxito.
- `GetBucketCors` devolvió `AccessDenied` y el panel de Cloudflare requiere autenticación. No se consultó ni cambió la política del bucket. La preflight actual volvió a dar 403, con `Access-Control-Allow-Origin`, `Access-Control-Allow-Methods` y `Access-Control-Allow-Headers` vacíos.
- El archivo API de prueba quedó eliminado con estado de limpieza `completado`. El worker y la base aislada se mantuvieron activos hasta después de expirar la URL de la carga de navegador cancelada; la verificación final encontró ambos objetos E2E ausentes en R2 y cero tombstones pendientes en MySQL.

| Operación | Resultado | Método de prueba | Evidencia |
|---|---|---|---|
| CREATE | Correcto en R2 y API | PUT prefirmado y confirmación API en base aislada | El archivo se listó y descargó; UI bloqueada únicamente por CORS del navegador |
| READ | Correcto en R2, API y permisos | HEAD/GET, SHA-256 y descarga autenticada | SHA-256 coincidente; empleado ajeno recibió 403 |
| UPDATE | Correcto en API y UI | PATCH API y cambio de nombre desde UI | El nombre actualizado persistió en MySQL y apareció en la interfaz |
| DELETE | Correcto en R2, API y UI | DELETE desde API/UI y verificación MySQL | Estado `eliminado`, limpieza `completado` y archivo retirado de la lista |

### Fase 3: validación final de CORS y carga desde navegador

- La política CORS fue actualizada manualmente en Cloudflare; no se modificó código ni configuración remota durante esta fase.
- Se generó una URL PUT prefirmada nueva, con 15 minutos de vigencia, y se envió `OPTIONS` con `Origin: http://localhost:3000`, `Access-Control-Request-Method: PUT` y `Access-Control-Request-Headers: content-type`. Resultado: HTTP 204; `Access-Control-Allow-Origin: http://localhost:3000`, `Access-Control-Allow-Methods: PUT` y `Access-Control-Allow-Headers: content-type`.
- La interfaz mantiene el flujo de URL prefirmada: solicita la URL al backend y hace un XHR `PUT` directamente a `https://<account>.r2.cloudflarestorage.com`, estableciendo `Content-Type`. Una carga real desde el navegador terminó con PUT HTTP 200; la URL observada tenía `X-Amz-Expires=900`. La consola no registró errores durante esa carga. Playwright capturó el PUT; el navegador no expuso el `OPTIONS` interno como evento, por lo que la preflight se comprobó separadamente con la solicitud anterior.
- Se subieron cuatro fixtures exclusivas de prueba. En MySQL se observaron cuatro filas `disponible`, con tamaños de 48, 49, 41 y 41 bytes y una fila por nombre. Los GET prefirmados emitidos por la aplicación devolvieron HTTP 200 y los tamaños esperados para los cuatro objetos.
- La descarga de `rema-cors-browser-test.txt` mediante el endpoint de descarga de la aplicación devolvió HTTP 200 desde R2, 48 bytes y SHA-256 `09bdef7237470ea9f0a93b5f697bc73967d01eaada5078bfd013c4889006d748`, coincidente con el fixture local. Esta comprobación usó el endpoint de aplicación y el GET prefirmado; no se completó un clic de descarga en la UI.
- Los cuatro objetos se eliminaron por el endpoint normal de eliminación de la aplicación (HTTP 204). Después, los GET prefirmados devolvieron HTTP 404. MySQL conserva las cuatro filas como `eliminado/completado`; no hubo nombres duplicados, cargas pendientes ni eliminaciones incompletas. La actividad aislada registró 4 subidas, 7 descargas y 4 eliminaciones.

## Resumen ejecutivo

El código conserva el aislamiento de archivos y carpetas por propietario para empleados, el acceso compartido de administradores y editores, y el seguimiento de borrados para permitir reintentos cuando una operación entre MySQL y R2 falla parcialmente. Tras la actualización manual de CORS, la preflight desde `http://localhost:3000` respondió 204 con los tres encabezados requeridos, y una carga real XHR desde la interfaz llegó a R2 con HTTP 200. Los metadatos de cuatro fixtures se persistieron en MySQL aislado; los GET a R2 y la verificación SHA-256 confirmaron lectura, y las cuatro pruebas quedaron eliminadas en R2/MySQL.

La compilación, análisis estático, suite Go y comprobación de tipos de Nuxt pasaron en la validación previa. No se accedió a documentos reales ni se modificó código o configuración de Cloudflare en esta fase. La descarga se validó con el endpoint de aplicación y GET prefirmado; no se ejecutó el clic de descarga de la UI.

## Matriz de permisos acordada

| Rol | Lectura | Alta / modificación | Eliminación |
|---|---|---|---|
| Administrador | Todo el almacenamiento compartido | Todo | Todo, incluida eliminación recursiva |
| Editor | Todo el almacenamiento compartido | Todo | Todo, incluida eliminación recursiva |
| Empleado | Sus propios archivos y carpetas | CRUD sobre sus recursos | Sus propios recursos; la eliminación recursiva se rechaza antes de modificar objetos si encuentra contenido ajeno o subidas pendientes |

Las rutas de almacenamiento requieren autenticación. La capa de servicio aplica el rol y la propiedad antes de generar URLs firmadas, modificar archivos o eliminar objetos. Un empleado que solicita una carpeta ajena recibe un resultado de no encontrado; las operaciones sobre archivos ajenos se rechazan. El selector de archivos de artículos está disponible solo para administrador y editor. Actividad y gestión de usuarios permanecen exclusivas del administrador.

## Hallazgos y cambios

### Aislamiento por propietario

Antes de este cambio, la autenticación no bastaba para aislar los recursos de empleados: varias operaciones recibían solo el ID del archivo o carpeta. Ahora los listados filtran por `subido_por` para empleados, las operaciones de archivo validan propiedad y las carpetas destino también deben ser accesibles. Administradores y editores conservan el acceso compartido que se acordó.

La eliminación recursiva primero inspecciona la jerarquía completa y todos sus archivos. Se rechaza antes de llamar a R2 si encuentra un recurso de otro propietario o un archivo todavía pendiente de subida. Las pruebas verifican tanto el rechazo sin efectos parciales como la eliminación recursiva de contenido propio.

### Consistencia entre MySQL y R2

MySQL y R2 no comparten una transacción distribuida. El borrado ahora registra un estado recuperable antes de modificar el objeto remoto. Si R2 falla, se guarda un estado fallido con diagnóstico sanitizado; si R2 ya borró el objeto pero falla la finalización SQL, la operación queda pendiente para reintentarse. La finalización del archivo y el registro de actividad de eliminación se confirman en una transacción SQL.

La eliminación de una clave R2 inexistente es idempotente para los errores reconocidos `NoSuchKey`, `NotFound` y HTTP 404. Errores distintos, como un bucket inexistente, no se silencian. Las lecturas de filas SQL comprueban `rows.Err()` para no devolver listados aparentemente exitosos después de un error de iteración.

Una URL prefirmada emitida previamente no se puede revocar en R2. Para evitar que un PUT tardío cree un objeto huérfano sin seguimiento, la cancelación conserva un tombstone en MySQL e intenta borrar el objeto de inmediato. Después de la expiración más un minuto de margen, el backend repite el borrado cada cinco minutos durante una ventana de estabilidad de una hora; solo entonces retira el tombstone. La rutina se ejecuta cada minuto cuando R2 y las tablas están disponibles; los fallos quedan registrados y se reintentan.

### Transferencia y CORS

El navegador envía un `PUT` directo a R2 con el `Content-Type` firmado. El origen local documentado es `http://localhost:3000`; el origen de producción no está definido en los archivos revisados. La preflight del navegador necesita permitir el origen exacto, método `PUT` y encabezado `Content-Type`. El CORS del bucket y el CORS de la API son controles independientes.

La UI distingue errores HTTP del PUT (incluidos 403 y 404) de un error de transporte sin respuesta HTTP, que también puede deberse a DNS, TLS o red. Si la cancelación recibe 404, conserva el error original y advierte que el backend podría no incluir esa ruta.

La política real guardada en Cloudflare no se consultó directamente. La preflight nueva desde el origen local obtuvo HTTP 204 y los encabezados permitieron el origen exacto, `PUT` y `content-type`; una carga XHR real posterior respondió HTTP 200. Por tanto, CORS queda validado funcionalmente para este origen, método y encabezado. No se infiere que otros orígenes, métodos o encabezados estén permitidos.

## Validación realizada

| Comprobación | Resultado |
|---|---|
| `gofmt` en archivos Go modificados | Correcto |
| `go vet ./...` desde `backend` | Correcto |
| `go build ./...` desde `backend` | Correcto |
| `go test ./...` desde `backend` | Correcto; una ejecución sin caché de `go test ./internal/modules/storage/... -count=1` también pasó |
| `go test ./internal/modules/storage/providers/cloudflare_r2 -run 'TestR2Integration' -count=1 -v` | El ciclo real de objetos pasó para tamaños pequeño y 5 MiB; la preflight original de fase 2 falló con HTTP 403 |
| `go run ./cmd/check-r2` desde `backend` | Bloqueado por política Code Integrity al ejecutar el binario temporal no firmado; eventos 3033/3077. No se trató como fallo de conectividad |
| `DB_INTEGRATION_TESTS=1 go test ./internal/database -run '^TestDatabaseIntegrationReadOnlyConnection$' -count=1 -v` | No pudo conectarse a MySQL/MariaDB; el listener local `127.0.0.1:3306` tampoco está disponible |
| `pnpm run typecheck` desde `frontend` | Correcto |
| `pnpm run build` desde `frontend` | Correcto |
| `git diff --check` | Correcto; solo avisos de conversión de LF/CRLF de Git |
| PUT/HEAD/GET/DELETE real de objetos R2 | Correcto en claves aleatorias temporales, con contenido descargado verificado por SHA-256 y comprobación de eliminación |
| Preflight CORS de API desde el navegador | 204 con encabezados CORS esperados |
| Preflight OPTIONS PUT contra R2, URL nueva | HTTP 204; ACAO `http://localhost:3000`, métodos `PUT`, encabezados `content-type` |
| PUT XHR directo desde la interfaz autenticada | HTTP 200; URL R2 prefirmada con vigencia observada de 900 s; consola sin errores |
| Descarga del objeto de prueba | Endpoint de descarga de la aplicación + GET R2 HTTP 200, 48 bytes; SHA-256 coincidente |
| Objetos de las cuatro cargas antes de limpieza | GET R2 HTTP 200 para cada objeto, con tamaño coincidente con MySQL |
| Limpieza de cuatro objetos de prueba | DELETE de la aplicación HTTP 204; GET R2 posterior HTTP 404 para los cuatro |
| Estado final MySQL | Cuatro filas `eliminado/completado`, una por nombre; 0 cargas pendientes y 0 eliminaciones incompletas |
| Captura de Network/Console | PUT y status capturados; sin errores de consola; OPTIONS no se expuso como evento y se comprobó mediante probe separado |
| CRUD E2E autenticado en MariaDB aislada | Login, subida, confirmación, listado, descarga/SHA-256, PATCH, DELETE y autorización negativa completados |
| Interfaz autenticada | Fase 2: carga bloqueada por CORS; fase 3: XHR de subida con HTTP 200. La descarga/hash final se validó por el endpoint de aplicación, no mediante un clic de UI |
| Limpieza de objetos E2E y tombstone | MySQL del archivo API `eliminado/completado`, cero tombstones pendientes; HEAD autenticado de ambos objetos E2E devolvió 404 después de expirar la URL |
| Inspección o modificación de datos de producción | No realizada |

## Pendientes operativos

1. Repetir la verificación con el origen HTTPS productivo cuando se confirme y esté disponible.
2. Probar el ciclo de tombstone con un fallo transitorio de R2 en un entorno aislado.
3. Si se requiere el comando dedicado `check-r2`, solicitar a TI una vía aprobada para ejecutar binarios Go no firmados o una herramienta firmada equivalente; no eludir Code Integrity.

## Referencias

- [Configuración de Cloudflare R2](../configuracion-cloudflare-r2.md)
- [Diagnóstico de transferencia anterior](./REPARACION_TRANSFERENCIA_R2.md)
- [Auditoría previa del proyecto](./REPORTE_AUDITORIA_REMA.md)
