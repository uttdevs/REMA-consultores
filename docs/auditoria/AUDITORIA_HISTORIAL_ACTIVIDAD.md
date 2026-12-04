# Auditoría del historial de actividad

**Fecha:** 2026-12-03
**Alcance:** historial de actividad del almacenamiento privado. No se leyó `backend/.env`, no se consultaron datos de producción y no se ejecutó ninguna migración en la base configurada para la aplicación.

## Causa raíz

La vista administrativa consultaba `GET /api/v1/storage/actividad`, pero la respuesta contenía únicamente `usuario_id`, `archivo_id`, acción y fecha. El repositorio de MySQL también seleccionaba solo esos campos; por eso la UI mostraba UUID en lugar de nombres descriptivos.

El historial activo reside en `storage_actividad`. La tabla heredada `bitacora` no participa en el endpoint actual. `storage_actividad` conserva una FK a usuarios con `ON DELETE RESTRICT` y no tiene FK a archivos. La ruta administrativa de eliminación de usuarios desactiva la cuenta (`activo = 0`), no borra físicamente su fila. La eliminación normal de archivos es lógica y mantiene sus metadatos; la limpieza de una subida pendiente puede borrar físicamente su fila, pero no crea actividad.

## Cambio implementado

- La actividad conserva sus UUID y ahora incluye `usuario_nombre` y `archivo_nombre`.
- Las nuevas subidas, descargas y eliminaciones guardan los nombres disponibles al ocurrir el evento. La subida y eliminación persisten la actividad dentro de la misma transacción que confirma el cambio del archivo.
- Si el objeto llega a R2 pero falla la transacción MySQL que confirma la subida y la actividad, el archivo queda pendiente y el endpoint responde error. El frontend intenta cancelar; además, el job periódico ahora recoge pendientes expirados incluso si esa cancelación no pudo persistirse. Solo transiciona pendientes o tombstones de cancelación, borra/reintenta el objeto y conserva el tombstone hasta vencer la URL y el margen; no selecciona archivos disponibles.
- La vista administrativa muestra los nombres, conserva los UUID en `title` como detalle y trunca visualmente nombres largos sin perder el texto completo accesible al pasar el cursor.
- No cambiaron el endpoint, los filtros, el orden, la paginación ni la autorización: la consulta sigue restringida a administradores.
- El DDL de instalaciones nuevas incluye ambas columnas. La migración para instalaciones existentes es explícita y no se ejecuta al arrancar.

## Backfill histórico y limitaciones

`database/storage_activity_snapshots_migration.sql` añade las columnas si faltan y completa valores nulos, vacíos o los placeholders conocidos. Usa el nombre completo actualmente disponible en `usuarios` y el nombre actualmente registrado en `storage_archivos`, incluidos los archivos con estado eliminado. Conserva snapshots descriptivos no-placeholder. Si una relación ya no está disponible, mantiene `Usuario no disponible`, `Nombre no disponible` o `Archivo eliminado (nombre no disponible)`; no inventa nombres.

Antes de esta migración no se guardaba un snapshot por evento. Por ello, si el perfil de una persona o el nombre del archivo fue cambiado después de la actividad, no existe información para reconstruir el nombre exacto de aquel momento. El backfill utiliza la última información recuperable; las actividades nuevas sí conservan el valor observado al registrar el evento.

## Aplicación y reversión de la migración

1. Respaldar la base autorizada y seleccionar explícitamente el esquema correcto.
2. Confirmar que existen `storage_actividad`, `storage_archivos` y las columnas `usuarios.nombre`, `usuarios.apellido_paterno` y `usuarios.apellido_materno`.
3. Ejecutar `database/storage_activity_snapshots_migration.sql` con el cliente MySQL/MariaDB antes de desplegar esta versión. No usar la conexión de `.env` para validaciones locales.
4. Verificar que no quedan snapshots nulos o vacíos y que el endpoint de actividad responde antes de habilitar la versión nueva.

Para revertir el código, desplegar primero la versión anterior y, solo después de exportar o respaldar los snapshots, ejecutar:

```sql
ALTER TABLE storage_actividad
  DROP COLUMN archivo_nombre,
  DROP COLUMN usuario_nombre;
```

La reversión elimina los nombres snapshot, pero no borra filas de actividad. No se ejecutó sobre ninguna base real.

## Validación final aislada (2026-12-03)

Se inicializó MariaDB 10.4.32 desde los binarios locales de XAMPP, pero con un datadir nuevo y temporal, ligado solo a `127.0.0.1:3307`. No se conectó ni modificó el servicio/datadir de XAMPP en `3306`. El esquema `rema_activity_test` y un usuario de prueba limitado a ese esquema se usaron solo para el intento de integración. La instancia y sus credenciales temporales se limpiaron al terminar; no se consultó `backend/.env`.

- La migración se ejecutó con el cliente MariaDB sobre una tabla legacy sin columnas snapshot y confirmó que añade ambas columnas.
- Se cargaron seis fixtures A–F y se ejecutó la migración dos veces. Las aserciones SQL pasaron: A conserva snapshots descriptivos; B recupera el actor sin reemplazar el nombre snapshot del archivo; C conserva el snapshot válido del actor y recupera el nombre del archivo; D recupera ambos; E mantiene el placeholder del actor inexistente y conserva el snapshot del documento; F conserva el placeholder para el documento sin metadatos. Se verificaron seis filas, UUID, acción y fecha intactos y el nombre UTF-8 `Ana López Ruiz`.
- La prueba de integración Go ampliada también contiene casos de migración, filtros, orden, paginación y serialización JSON. Se intentó ejecutar `TestMySQLActivitySnapshotsIntegration` con `STORAGE_ACTIVITY_TEST_DSN` temporal, pero Windows Application Control bloqueó `repositories.test.exe` antes de que comenzara la prueba. Por tanto, esos asserts Go y la comparación real de la respuesta API no se ejecutaron.
- Se añadió una prueba unitaria simulada para el fallo de escritura de actividad tras la subida, la limpieza posterior del objeto pendiente expirado y la conservación de un documento disponible. El binario `internal/modules/storage/tests.test.exe` fue bloqueado por la misma política, así que esta prueba está implementada pero no ejecutada aquí.
- `go vet ./...` y `go build ./...`: correctos.
- `pnpm run typecheck` y `pnpm run build`: correctos.
- `go test ./...`: los paquetes que pudieron ejecutarse reportaron éxito; Windows Application Control bloqueó los binarios de prueba de `internal/modules/storage/repositories` y `internal/modules/storage/tests`. No se desactivó ni eludió ninguna protección.
- La validación MariaDB fue de SQL y fixtures aislados; no se consultaron datos operativos ni se inició una sesión web.

## Seguimiento del síntoma de placeholders

El defecto adicional confirmado en la migración anterior es que consideraba válido cualquier snapshot no vacío. Si una actividad ya contenía literalmente `Usuario no disponible`, `Nombre no disponible` o `Archivo eliminado (nombre no disponible)`, el backfill no intentaba recuperar el nombre disponible en `usuarios` o `storage_archivos`. Este comportamiento podía dejar los placeholders visibles después de aplicar la migración; no se inspeccionó la base real para confirmar qué filas están afectadas.

La corrección actual:

- Hace que `ListActivity` prefiera snapshots descriptivos reales y consulte las tablas relacionadas cuando un snapshot está vacío o contiene uno de esos placeholders.
- Actualiza la migración para reemplazar esos placeholders con el nombre recuperable y conserva snapshots no-placeholder.
- Impide que las nuevas actividades se inserten con nombres de usuario o archivo faltantes: la operación devuelve un error explícito en vez de guardar un placeholder.
- Añade cobertura de integración aislada para lectura de una actividad histórica con placeholders y para aplicar la migración dos veces.

La cantidad de filas históricas recuperables o irrecuperables en una base operativa sigue sin determinarse. No se leyó `backend/.env`, no se consultaron bases reales, no se inició sesión, y no se hizo una subida real a R2 en esta validación. La migración sigue requiriendo respaldo, aprobación y ejecución manual en el entorno autorizado.

## Pendientes

- Aplicar y verificar la migración en cada entorno autorizado, con respaldo y aprobación operativa.
- No es posible recuperar los nombres históricos exactos de eventos anteriores a cambios de perfil o renombres de archivos que no se registraron en el historial.
- Repetir `go test ./...` y la prueba de integración en un entorno autorizado por Windows Application Control, para ejecutar los asserts del repositorio y la API.
- Para completar la validación real de extremo a extremo faltan credenciales autorizadas para un bucket R2 de pruebas y acceso a la aplicación local con un usuario de pruebas. No se utilizó el bucket operativo; CORS, PUT desde navegador, persistencia API, descarga/SHA-256 y limpieza R2/MySQL siguen pendientes.

## Comprobaciones operacionales adicionales (2026-12-03)

### Runner y bloqueo de pruebas Go

- El repositorio solo tiene workflows de GitHub Actions para Dependabot (`Dependabot Updates` y `Dependency Graph`); no hay un workflow de pruebas Go ni se encontró un servicio local de runner autorizado.
- `go test ./...` compiló e intentó ejecutar las pruebas, pero Windows las bloqueó antes de iniciar los cuerpos de test: los paquetes afectados fueron `internal/modules/storage/repositories` (`repositories.test.exe`) e `internal/modules/storage/tests` (`tests.test.exe`).
- El registro `Microsoft-Windows-CodeIntegrity/Operational` contiene eventos 3077 y 3033 para esos ejecutables temporales, iniciados por `go.exe`. La política indicada es `VerifiedAndReputableDesktop`; los eventos muestran nivel de firma solicitado 2, validado 1 y estado `0xc0e90002`. No se encontraron eventos AppLocker coincidentes. Esto apunta al control de firma/reputación de Code Integrity, no a un fallo de aserción; no se modificó ninguna política.
- Se requiere que el responsable habilite un runner de CI Linux/autorizado o proporcione un entorno aprobado por la política actual. No se intentó eludir el bloqueo.

### Compensación R2/MySQL: revisión del flujo

- A (R2 y MySQL confirman): `ConfirmUpload` consulta metadatos con HEAD; la transición a disponible y el evento de subida se guardan en la misma transacción. Si la transacción no confirma, el archivo no queda disponible.
- B (fallo al persistir actividad tras PUT): la transacción revierte y deja el registro pendiente; el frontend intenta cancelar y el job recupera el pendiente vencido si no pudo persistirse esa cancelación.
- C/D (pendiente vencido o cancelación no persistida): el job selecciona solo estado `pendiente` cuya creación superó el TTL más un minuto. Las cancelaciones persistidas se reintentan cada cinco minutos y se conservan hasta el TTL más el margen de una hora.
- E (archivo disponible): no forma parte de la consulta de limpieza; el test unitario añadido también lo comprueba, pero el ejecutable de tests fue bloqueado y esa aserción no se ejecutó.
- F (fallo de R2): `DeleteObject` devuelve un error diagnosticable; se intenta persistirlo y se vuelve a intentar después. Para una clave inexistente, el proveedor trata `NoSuchKey`/`NotFound`/`404` como eliminación exitosa. El job no hace HEAD antes de borrar: usa DELETE idempotente sobre una clave de un registro pendiente/cancelado, nunca sobre uno disponible.
- G (fallo de MySQL): los errores al listar, iniciar o completar la cancelación se propagan y el job periódico los registra. Si R2 ya se borró pero falla la finalización MySQL, el tombstone permite repetir el DELETE idempotente. No se insertan actividades durante la limpieza, por lo que este camino no crea duplicados.
- Los escenarios de mocks A, B, C, E y F tienen cobertura en el código de pruebas; D/G se revisaron en el flujo de error, pero no se inyectaron todos los fallos de escritura individualmente. Ninguno de estos tests simulados pudo ejecutarse por el bloqueo de Code Integrity. No se hicieron operaciones R2 reales.

### API, Nuxt, R2 y requisitos faltantes

- Los servicios que ya estaban escuchando respondieron HTTP 200 a `GET /api/salud` y `GET http://localhost:3000/`. Es una comprobación de disponibilidad únicamente; no se inició sesión, no se consultó la actividad mediante API y no se validó la representación del panel.
- La inspección confirma que `GET /api/v1/storage/actividad` exige rol administrador y que los handlers toman el UUID desde el contexto autenticado. El nombre del usuario se resuelve en MySQL; el frontend solo lo representa. No se usó cuenta real ni se enviaron mutaciones a los servicios existentes.
- No había variables de entorno R2 ni `STORAGE_ACTIVITY_TEST_DSN` en el proceso. Para la prueba remota se requiere configurar de forma segura: `R2_INTEGRATION_TESTS=1`, `R2_INTEGRATION_TEST_ORIGIN=http://localhost:3000`, `R2_ACCOUNT_ID`, `R2_ACCESS_KEY_ID`, `R2_SECRET_ACCESS_KEY`, `R2_BUCKET_NAME` (exclusivamente de pruebas), `R2_ENDPOINT` y `R2_REGION=auto`. `R2_PRESIGNED_UPLOAD_TTL_SECONDS` y `R2_PRESIGNED_DOWNLOAD_TTL_SECONDS` son opcionales para los valores por defecto.
- Para arrancar la API de extremo a extremo se requiere además una base y usuario de prueba aislados mediante `DB_HOST`, `DB_PORT`, `DB_NAME`, `DB_USER` y `DB_PASS`, junto con una cuenta administrativa de prueba y `NUXT_PUBLIC_API_BASE` apuntando a esa API. Para la integración del repositorio se debe proporcionar `STORAGE_ACTIVITY_TEST_DSN` con host loopback y base terminada en `_test`.
- Se quitó la carga de `config.Cargar()` de `cloudflare_r2/integration_test.go`: la integración R2 ahora obtiene sus credenciales solo de variables de entorno y no intenta leer `.env`. `go vet ./...` y `go build ./...` pasaron después de este cambio.
- No se leyó `backend/.env`, no se verificó si el bucket configurado es de prueba, no se usó el listener MySQL `3306` y no se hicieron PUT, GET, DELETE, CORS ni operaciones de interfaz autenticadas. La instancia aislada anterior fue detenida; su datadir temporal fue eliminado y el puerto `3307` quedó libre.

### Archivos de esta fase

- `backend/internal/modules/storage/providers/cloudflare_r2/integration_test.go`
- `backend/internal/modules/storage/README.md`
- `docs/auditoria/AUDITORIA_HISTORIAL_ACTIVIDAD.md`

## Preparación de CI de integración

Se preparó, pero no se ejecutó en GitHub, el workflow manual `.github/workflows/rema-integration-tests.yml`. Conserva los workflows existentes y define:

- Etapa Go/MariaDB en runner Linux hospedado: `go vet ./...`, `go build ./...`, `go test -v ./...` con una MariaDB 10.11 efímera y `STORAGE_ACTIVITY_TEST_DSN` restringido a loopback y al esquema `rema_activity_test`.
- Etapa frontend: instalación congelada desde `pnpm-lock.yaml`, typecheck, build y la suite Playwright existente.
- Etapa R2/API/navegador optativa: requiere lanzamiento manual desde `main`, confirmación literal `I_CONFIRM_THIS_IS_A_TEST_BUCKET`, variables/secretos presentes, nombre del bucket `rema-test-*`, endpoint/región coherentes y entorno `r2-integration`. La suite provider comprueba preflight, PUT/HEAD/GET/SHA-256/DELETE en claves únicas. La prueba Playwright inicia backend y Nuxt, crea un administrador solo en la base temporal, comprueba el PUT desde el navegador y valida las actividades de subida y eliminación antes de borrar el documento por la UI.
- El prefijo de almacenamiento es configurable mediante `STORAGE_OBJECT_PREFIX`; permanece en `private` si no se configura. En el workflow, los documentos E2E quedan bajo un prefijo `rema-integration/<run>/<attempt>/api`, separado del prefijo de las pruebas directas del proveedor.
- El resumen distingue etapas no solicitadas, omitidas por falta de configuración, bloqueadas por las salvaguardas y completadas. Los logs de Go y reportes Playwright se suben como artefactos por 14 días. La base MariaDB es un servicio efímero del job; no se apunta a XAMPP ni al puerto 3306.
- El job R2/API no depende del éxito de la suite frontend independiente; depende de las pruebas backend/MariaDB y de la preflight segura. Así puede informar el resultado autenticado aunque falle una prueba UI preexistente.

Se añadió `.env.integration.example` con valores ficticios y un `.gitignore` raíz que ignora únicamente las copias locales `.env.integration` y `.env.integration.local`. La plantilla no se carga automáticamente y no reemplaza `backend/.env`.

### Configuración requerida en GitHub

En **Settings > Secrets and variables > Actions**, configurar las variables `R2_ACCOUNT_ID`, `R2_BUCKET_NAME`, `R2_ENDPOINT`, `R2_REGION=auto` y `R2_INTEGRATION_TEST_ORIGIN=http://localhost:3000`; configurar como secretos `R2_ACCESS_KEY_ID` y `R2_SECRET_ACCESS_KEY`. En **Settings > Environments**, crear `r2-integration`, restringir despliegues a `main` y exigir revisores. El token R2 debe tener acceso de lectura/escritura limitado al bucket reservado `rema-test-<sufijo>`. El bucket debe tener CORS para origen `http://localhost:3000`, método `PUT` y encabezado `Content-Type`.

Desde **Actions > REMA integration tests > Run workflow**, ejecutar en `main`. Go/MariaDB y frontend se ejecutan sin secretos; marcar `run_r2_e2e` y proporcionar la frase de confirmación solo después de comprobar el bucket. No se subió código ni se modificaron secretos/variables de GitHub.

### Validación y estado

En este cambio no se ejecutó el workflow remoto. `go vet ./...` y `go build ./...` pasaron localmente. En una ejecución secuencial de `go test ./...`, los paquetes de almacenamiento, configuración, proveedor R2 y tests de servicio pasaron; la suite R2 optativa quedó omitida porque no había credenciales. El ejecutable de `internal/modules/storage/repositories` fue bloqueado por Windows Application Control antes de ejecutar sus tests. No se alteraron las protecciones y la prueba de integración MariaDB no se ejecutó porque no hay `STORAGE_ACTIVITY_TEST_DSN` local. `pnpm run typecheck`, `pnpm run build`, el chequeo TypeScript de la nueva especificación y el listado de tests Playwright pasaron. El YAML del workflow se parseó correctamente y `git diff --check` no detectó errores de whitespace.

La suite Playwright completa ejecutada contra el Nuxt local terminó con dos tests de scroll aprobados, uno fallido y la nueva prueba autenticada omitida por falta de credenciales. El fallo existente es `home remains at the top and manual scrolling works at desktop, tablet, and phone widths`: después de `mouse.wheel(0, 600)`, `window.scrollY` siguió en 0. No se modificó esa funcionalidad fuera de alcance. Se intentó levantar un servidor frontend aislado en el puerto 3001, pero Nuxt rechazó la segunda instancia por su lock de desarrollo; no se ignoró el lock ni se detuvo el servidor existente. El workflow mantiene esa prueba visible como fallo y permite que el job R2/API independiente publique su propio resultado.

La conexión de R2, OPTIONS/PUT reales contra Cloudflare, E2E autenticado, persistencia en la MariaDB del workflow, descarga R2 y SHA-256 remotos quedan pendientes de la configuración manual y aprobación del entorno. No se declara que GitHub Actions haya completado pruebas. La nueva configuración de prefijo conserva el valor y las claves actuales cuando `STORAGE_OBJECT_PREFIX` no se define.

Archivos añadidos: `.github/workflows/rema-integration-tests.yml`, `.env.integration.example`, `.gitignore` raíz y `frontend/tests/storage-activity.spec.ts`. Archivos modificados: `backend/internal/modules/storage/config/config.go`, `backend/internal/modules/storage/config/config_test.go`, `backend/internal/modules/storage/services/service.go`, `backend/internal/modules/storage/tests/service_test.go`, `backend/internal/modules/storage/providers/cloudflare_r2/integration_test.go`, `backend/internal/modules/storage/README.md`, `frontend/playwright.config.ts`, `README.md` y este informe.
