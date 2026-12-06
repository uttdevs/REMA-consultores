## Actualización de verificación visual y Nuxt (05-12-2026)

## Validación real de descargas R2 (06-12-2026)

### Evidencia ejecutada con sesión administrativa

- Tras recompilar y reiniciar el backend local para que el proceso activo incluyera la implementación actual, la cuenta administrativa volvió a entrar al panel y se abrió «Almacenamiento».
- PDF `Aplicaciones Web.pdf`: R2 respondió HTTP 200, `Content-Type: application/pdf`, `Content-Disposition: attachment; filename="Aplicaciones Web.pdf"`, `Content-Length: 52076`. El navegador dejó el archivo en `C:\Users\crist\Downloads\Aplicaciones Web.pdf` con 52076 bytes. SHA-256 local: `C646AE8C684FD492E3452635E4F3F1DC7028F9E3F3934B40EF5F8D8C44F52ADB`.
- JPEG `images.jpeg`: HTTP 200, `Content-Type: image/jpeg`, `Content-Disposition: attachment; filename=images.jpeg`, `Content-Length: 43428`. La URL se solicitó desde el botón y el panel permaneció en `http://localhost:3000/admin`.
- PNG `La Catrina entre mariposas y marigolds.png`: HTTP 200, `Content-Type: image/png`, `Content-Disposition: attachment; filename="La Catrina entre mariposas y marigolds.png"`, `Content-Length: 3350392`. La respuesta se recibió desde R2 y el panel permaneció abierto; el navegador integrado no dejó una copia visible en la carpeta local para calcular SHA-256.
- En las tres pruebas la URL observada contenía los parámetros firmados `response-content-disposition` y `response-content-type`. Las URL completas no se registran para evitar exponer accesos temporales.
- El navegador integrado registró `ERR_ABORTED` para la solicitud de descarga, pero la respuesta de R2 fue HTTP 200, con los encabezados de adjunto, y la página no navegó fuera del panel. No se abrió una pestaña adicional mediante la implementación.

### Pruebas no ejecutadas

- No había un archivo DOCX existente en el almacenamiento mostrado; no se creó ni subió uno para evitar modificar datos reales.
- No se obtuvo SHA-256 del JPEG ni del PNG porque el navegador integrado no expuso el cuerpo de las descargas y la lectura mediante `fetch` está bloqueada por CORS de R2, como corresponde a una descarga directa.
- No se ejecutaron subida, renombrado, movimiento, eliminación ni creación de carpetas; se evitó modificar archivos reales. La regresión estructural queda cubierta por la conservación de rutas y contratos, pero no se declara como prueba funcional ejecutada.

- Backend comprobado activo en `127.0.0.1:8080`; `GET /api/salud` respondió HTTP 200. Nuxt está activo en `localhost:3000`.
- La página compartida se comprobó dos veces, pero permaneció en `/admin/login` y la API protegida devolvió HTTP 401. No existió una sesión administrativa válida para generar una URL firmada real.
- No se solicitaron ni imprimieron contraseñas, cookies, tokens ni URLs prefirmadas. No se accedió a archivos reales de R2 ni se ejecutaron operaciones CRUD.
- Por ausencia de sesión no pudieron ejecutarse: comprobación de parámetros firmados contra R2, descarga real PDF/JPEG/PNG/DOCX, comparación SHA-256, verificación visual de «Preparando…», selección de ubicación, permanencia del panel y regresión autenticada del CRUD.
- Estas pruebas quedan expresamente pendientes y no se marcan como exitosas. La implementación compilada y las validaciones estáticas anteriores no sustituyen una descarga autenticada real.

## Mejora de descarga tradicional del almacenamiento (05-12-2026)

### Diagnóstico

- El botón de almacenamiento llamaba a `GET /api/v1/storage/archivos/{id}/descargar`, recibía una URL GET prefirmada de R2 y creaba un enlace con `download`.
- La URL era cross-origin y no incluía un parámetro de respuesta `Content-Disposition: attachment`; por ello el navegador podía tratar PDF e imágenes como contenido inline y abrirlos en vez de descargarlos.
- El endpoint conserva autenticación, autorización, registro de actividad y validación del estado del archivo.

### Solución

- Se añadió una capacidad opcional de proveedor para firmar parámetros de respuesta de descarga, sin modificar el contrato existente de `StorageProvider` ni la conexión, bucket, credenciales o cliente S3.
- Solo `Service.DownloadURL` administrativo usa esa capacidad, enviando el nombre original y MIME del archivo. `PublicDownloadURL` permanece sin cambios para conservar la visualización pública de artículos.
- Cloudflare R2 recibe en la URL firmada los parámetros equivalentes a `Content-Disposition: attachment; filename="..."` y `Content-Type`. El nombre se formatea con `mime.FormatMediaType` antes de firmarlo.
- El frontend mantiene el enlace temporal, no usa `window.open`, no navega fuera del panel y muestra `Preparando…` mientras solicita la URL. Los clics repetidos se bloquean y los errores se muestran dentro del panel.

### Alcance

- No se modificaron subida, renombrado, movimiento, eliminación, carpetas, permisos, autenticación, base de datos, migraciones ni configuración de R2.
- El CRUD y el endpoint HTTP de descarga conservan su ruta y contrato JSON (`url_descarga`).
- El diálogo nativo para elegir ubicación depende de la configuración del navegador; la aplicación solo inicia una descarga convencional.

### Validación

- `go vet ./...`: PASS.
- `go build ./...`: PASS.
- `pnpm run typecheck`: PASS.
- `pnpm run build`: PASS.
- El test específico de `cloudflare_r2` no pudo ejecutar su binario `.test.exe`: Windows Application Control lo bloqueó. El código compila mediante `go build`, pero la prueba de integración real contra R2 queda pendiente.
- No se ejecutó una descarga autenticada real de PDF, JPEG, PNG, Word, archivo grande, nombres especiales o carpetas porque no hay una sesión administrativa/R2 de prueba disponible en esta ejecución. No se marcan como exitosas.

## Revisión del módulo Gestión de artículos (05-12-2026)

### Diagnóstico

- La página administrativa `frontend/app/pages/admin/index.vue` ya gestionaba creación, edición, publicación, despublicación y eliminación.
- `frontend/app/composables/useAdminApi.ts` tipa correctamente las respuestas como `Article`, incluyendo `status` y `published_at`.
- El backend `backend/internal/modules/articles/routes.go` valida, persiste y devuelve el artículo creado con HTTP 201. Los estados permitidos son únicamente `draft` y `published`; no existe programación.
- La notificación anterior era un párrafo genérico (`notice`) y no distinguía el estado confirmado por la API. El formulario tampoco bloqueaba el botón durante la solicitud.

### Cambios implementados

- Se añadió un toast institucional en `frontend/app/pages/admin/index.vue` y estilos responsivos en `frontend/app/assets/css/main.css`.
- El toast se muestra después de recibir el artículo persistido del backend y usa `saved.status`, no `articleForm.status`.
- `published`: «¡Artículo creado correctamente!», nombre del artículo, mensaje de publicación y estado «Publicado».
- `draft`: «¡Borrador guardado!», nombre del artículo, aviso de que todavía no es visible públicamente y estado «Borrador».
- Las ediciones también muestran el estado real devuelto. No se añadió un estado programado inexistente.
- El botón de guardado se deshabilita durante la operación y muestra «Guardando…» con indicador; los clics repetidos quedan protegidos por `savingArticle`.
- Ante error, no se cierra ni limpia el formulario y se muestra un toast de error. Tras éxito, se cierra el modal y se recarga la lista. El toast se cierra en 5 segundos o manualmente.

### Pruebas

- `go vet ./...`: PASS.
- `go build ./...`: PASS.
- `go test ./...`: paquetes de artículos, almacenamiento, auth y configuración ejecutados correctamente; el paquete `internal/database` no pudo ejecutar `database.test.exe` porque Windows Application Control lo bloqueó. No se marca el conjunto como PASS.
- `pnpm run typecheck`: PASS.
- `pnpm run build`: PASS.
- `problems` sobre `index.vue` y `main.css`: sin errores.
- Playwright lista 4 pruebas existentes, pero ninguna cubre creación/publicación de artículos. No se inventó cobertura.
- Las pruebas funcionales autenticadas de crear publicado, crear borrador, validación vacía, error, pérdida de conexión, doble clic, persistencia tras recarga y visibilidad pública quedan pendientes de una sesión administrativa válida. No se usaron credenciales ni se marcaron como exitosas.

## Diagnóstico definitivo del entorno habitual (05-12-2026)

### Entorno identificado

- Backend real: `C:/Users/crist/OneDrive/Escritorio/REMA-consultores/backend/bin/api.exe`, PID original 7384, puerto 8080. Su fecha de compilación era 01-12-2026, anterior a la corrección de `mysql.go` del 05-12-2026; por ello no contenía la migración de snapshots.
- Base real: MariaDB 10.4.32 en `127.0.0.1:3306`, base `rema_consultores`. Las credenciales no se incluyen. `backend/.env` no define `DB_*`; el código aplica los valores por defecto de esa base y puerto.
- Frontend real: Nuxt/Node en `http://localhost:3000`. El proceso anterior conservaba `NUXT_PUBLIC_API_BASE=http://localhost:8081` de la sesión de pruebas; se reinició sin esa variable. El Nuxt actual usa el valor de desarrollo `http://localhost:8080`.

### Evidencia de la causa

- Antes del reinicio, `storage_actividad` en `rema_consultores` no tenía `usuario_nombre` ni `archivo_nombre`; por eso el binario anterior no podía devolver esos campos y la tabla mostraba sus fallbacks.
- El endpoint sin sesión respondió HTTP 401, como exige el control de acceso. No se intentó eludirlo ni se usaron credenciales no proporcionadas.
- Las consultas de diagnóstico fueron de solo lectura: `information_schema.columns`, conteos de placeholders y `LEFT JOIN` entre `storage_actividad`, `usuarios` y `storage_archivos`.

### Corrección y verificación real

- Se conservó una copia temporal del ejecutable antiguo y se recompiló `backend/bin/api.exe` desde `backend/cmd/api` usando el `mysql.go` corregido.
- El backend arrancó desde `backend`; `GET /api/salud` respondió HTTP 200.
- La migración automática agregó `usuario_nombre` y `archivo_nombre`. Después del arranque: 20 actividades, 0 usuarios con placeholder y 0 archivos con placeholder. Los registros de eliminación conservan sus nombres históricos.
- La consulta posterior mostró, entre otros, `CRISTOBAL TORRES RAMOS RAMOS` con `images.jpeg` y registros eliminados con sus nombres originales.
- No se eliminaron, recrearon ni sobrescribieron filas. La migración solo actualizó columnas nuevas o valores vacíos/placeholders conforme a la lógica idempotente existente.

### Verificación visual pendiente por autenticación

- El frontend habitual se abrió en la pantalla de acceso y el control de sesión respondió correctamente. No se pudo abrir la tabla autenticada porque no se proporcionó una cuenta administrativa para esta sesión; no se afirma esa parte como verificada visualmente.
- Para completar la última comprobación, iniciar sesión manualmente en `http://localhost:3000/admin/login`, abrir «Actividad» y confirmar que las filas de subida y eliminación muestran los nombres ya comprobados por SQL/API. No compartir la contraseña en el informe.

### EPERM de Nuxt

- La causa operativa observada fue un servidor Nuxt anterior (PID 14264) que mantenía el directorio `.nuxt` activo, junto con la lectura restringida del archivo materializado `frontend/node_modules/.pnpm/nuxt@4.6.4_.../node_modules/nuxt/bin/nuxt.mjs` en el entorno Windows/OneDrive. También se localizaron procesos Node antiguos; se detuvieron únicamente esos procesos de desarrollo.
- La ACL del archivo no contenía una denegación explícita para el usuario, no se encontraron eventos de Defender asociados al archivo y no se modificaron ACL, Defender, Smart App Control ni Application Control.
- Se reparó la instalación de forma reproducible con `pnpm.cmd install --force --offline --frozen-lockfile --allow-build=esbuild`. Durante la ejecución pnpm materializó temporalmente la autorización de build de esbuild en `frontend/pnpm-workspace.yaml`; se restauró inmediatamente su contenido original. El lockfile y `package.json` conservaron sus versiones; `pnpm store status` indicó que el store no fue alterado. `nuxt prepare` finalizó correctamente.
- Ejecutados con permisos elevados por la restricción de lectura del entorno: `pnpm.cmd run typecheck` PASS y `pnpm.cmd run build` PASS (Nuxt 4.6.4). No fue necesario actualizar dependencias ni borrar `node_modules`.

### Verificación visual y de API

- Se inició el backend en el puerto local 8081 y el frontend en `http://localhost:3000`, usando exclusivamente el datadir MariaDB aislado de prueba en `127.0.0.1:3307`; no se usó la base de producción.
- El login administrativo de prueba funcionó y se abrió realmente el apartado «Actividad». La tabla mostró las columnas Usuario, Acción, Archivo y Fecha con estas evidencias sintéticas: `Operador Visual López Pruebas`/`subida`/`contrato-visual.pdf`, `descarga`/`contrato-visual.pdf` y `eliminacion`/`reporte-eliminado-visual.pdf`.
- La API `GET /api/v1/storage/actividad` respondió HTTP 200 y devolvió `usuario_nombre` y `archivo_nombre` para las tres filas, incluida la eliminación con snapshot del archivo eliminado.
- Se verificó el filtro por tipo (`subida`) y el filtro por UUID de usuario en el panel; ambos devolvieron la fila esperada sin errores. Se capturó una imagen de la tabla mediante el navegador integrado.
- Tras recargar la página, el panel continuó operativo; se volvió a abrir «Actividad» y las tres filas siguieron mostrando los nombres disponibles. Los 401 observados antes del login correspondieron a las comprobaciones de sesión de la pantalla de acceso, no a la vista autenticada.

### Alcance y pendientes

- La prueba visual usa datos sintéticos en la base aislada y demuestra el recorrido API--panel; no modifica datos reales. Los procesos de MariaDB, backend y frontend de prueba se detienen al terminar la validación.
- La ejecución no elevada desde el sandbox de Codex sigue sin poder leer directamente ciertos archivos de `node_modules` bajo OneDrive; por eso las dos comprobaciones de pnpm se ejecutaron en el contexto elevado autorizado. No se evadió ninguna política de seguridad.
- La instantánea de accesibilidad del navegador mostró una discrepancia de codificación en la vocal acentuada del nombre; la API y la fuente de datos contienen el nombre UTF-8 esperado. Esto no afecta los nombres de archivo ni la relación de auditoría.

### Configuración segura de MySQL/MariaDB

### Configuración segura de MySQL/MariaDB

La prueba de integración está en `backend/internal/modules/storage/repositories/mysql_activity_integration_test.go` y exige un DSN local cuyo nombre termine en `_test`:

```powershell
$env:STORAGE_ACTIVITY_TEST_DSN = 'rema_ci:CONTRASENA_TEMPORAL@tcp(127.0.0.1:3307)/rema_activity_test?parseTime=true'
go test ./internal/modules/storage/repositories -run '^TestMySQLActivitySnapshotsIntegration$' -count=1
Remove-Item Env:STORAGE_ACTIVITY_TEST_DSN
```

El workflow `.github/workflows/rema-integration-tests.yml` crea MariaDB 10.11 aislada en el puerto 3307. No se ejecutó ninguna sentencia contra `rema_consultores`: no hay servicio MySQL/MariaDB local activo y `backend/.env` no contiene configuración de base de datos.

### Resultados reales

- `go test ./internal/modules/storage -count=1`: pasa usando caché temporal.
- `go vet ./...`: pasa usando caché temporal.
- `go build ./...`: pasa usando caché temporal.
- `go test ./...`: no concluyente; Windows Application Control rechazó `auth.test.exe`, `database.test.exe` y `repositories.test.exe`.
- `pnpm.cmd run typecheck` y `pnpm.cmd run build`: bloqueados por `EPERM` al abrir `frontend/node_modules/.../nuxt/bin/nuxt.mjs`.
- Integración MySQL/MariaDB y verificación visual: no ejecutadas por falta de instancia local aislada y por el bloqueo de lectura de la dependencia Nuxt.

### Evidencia de bloqueos

El evento `Microsoft-Windows-CodeIntegrity/Operational` 3077 indica que `go.exe` intentó ejecutar esos binarios sin el nivel de firma requerido por la política empresarial `{0283ac0f-fff1-49ae-ada1-8a933130cad6}`. Se usó caché Go temporal y no se desactivaron protecciones.

El archivo Nuxt no pudo leerse ni por Node ni por PowerShell; `Get-Acl` también devolvió acceso denegado. No se eliminaron dependencias ni se modificaron permisos. Las pruebas de integración que crean usuario/archivo, migran una estructura antigua, comprueban idempotencia, snapshots válidos, eliminación y relaciones faltantes no se presentan como exitosas porque no fueron ejecutadas.

# Informe técnico: auditoría de actividades

## Actualización de validación con entorno aislado (05-12-2026)

- XAMPP contiene MariaDB 10.4.32. Su datadir original no se utilizó: el log mostraba tablespaces ausentes de bases ajenas y el servidor se apagaba.
- Se inicializó un datadir nuevo en `%TEMP%\rema-mariadb-activity-test`, escuchando solo en `127.0.0.1:3307`.
- Se creó `rema_activity_test` y el usuario `rema_ci`, con privilegios únicamente sobre esa base. La conexión verificada fue `rema_ci@127.0.0.1`, puerto `3307`.
- Con `STORAGE_ACTIVITY_TEST_DSN` configurado, `TestMySQLActivitySnapshotsIntegration` terminó con `PASS` y el paquete `repositories` reportó `ok`. Esta prueba cubre migración desde estructura antigua, segunda ejecución idempotente, preservación de snapshots, usuario/archivo, subida, descarga, eliminación, filtros y relaciones faltantes.
- El comando específico terminó con código 1 al limpiar un `.test.exe` bloqueado por otro proceso; esto no fue un fallo de las aserciones del test. En la ejecución completa, `repositories` pasó; `internal/database` fue bloqueado por Application Control.
- `go vet ./...` y `go build ./...` pasaron usando caché temporal.
- `pnpm.cmd run typecheck` y `pnpm.cmd run build` continúan bloqueados por `EPERM` al leer `nuxt.mjs`. El archivo no puede ser leído ni por Node ni por PowerShell; no se eliminaron dependencias ni se cambiaron permisos.
- La verificación visual no se realizó: el frontend no pudo iniciar y no se afirma como exitosa.

## 1. Causa raíz

El contrato de la actividad estaba correctamente definido de extremo a extremo (`usuario_nombre` y `archivo_nombre`). El problema estaba en instalaciones cuya tabla `storage_actividad` fue creada antes de incorporar snapshots descriptivos, o cuyos registros históricos conservaban placeholders. `CREATE TABLE IF NOT EXISTS` no modifica tablas existentes y el arranque no ejecutaba el backfill de `storage_activity_snapshots_migration.sql`.

Por eso los `LEFT JOIN` de lectura no podían recuperar un nombre si el archivo ya no existía, y los placeholders históricos tampoco se corregían cuando sí había una relación válida.

## 2. Cadena revisada

- Modelo: `domain.Actividad` en `backend/internal/modules/storage/domain/models.go`.
- Tablas: `usuarios`, `storage_archivos` y `storage_actividad` en `backend/internal/modules/storage/repositories/mysql.go` y `database/storage_uuid_migration.sql`.
- Escritura de eventos: `insertActivity`, `ConfirmFileUpload`, `DownloadURL` y `CompleteFileDeletion`.
- Consulta: `MySQLRepository.ListActivity`, con filtros parametrizados y `LEFT JOIN` por `usuarios.id = storage_actividad.usuario_id` y `storage_archivos.id = storage_actividad.archivo_id`.
- API: `GET /api/v1/storage/actividad`, restringida al rol administrador.
- Frontend: `useAdminApi().activity()` y la tabla de `frontend/app/pages/admin/index.vue`.

El `Scan` de Go y las etiquetas JSON coinciden con las propiedades TypeScript. El frontend solo muestra `Usuario no disponible` o `Nombre no disponible` cuando la API entrega una cadena vacía o nula.

## 3. Corrección implementada

En `backend/internal/modules/storage/repositories/mysql.go` se añadió `ensureActivitySnapshots`, llamado desde `CreateTables`:

1. Comprueba en `information_schema.columns` si existen `usuario_nombre` y `archivo_nombre`.
2. Agrega las columnas faltantes sin recrear tablas ni borrar datos.
3. Hace backfill solo de valores nulos, vacíos o placeholders.
4. Recupera nombres actuales mediante `LEFT JOIN` cuando existen relaciones válidas.
5. Conserva snapshots reales existentes, de modo que un renombrado posterior no cambia la historia.
6. Mantiene placeholders controlados cuando no existe información suficiente.

Las operaciones de subida, descarga y eliminación ya registraban snapshots al momento del evento; la eliminación conserva el nombre antes de marcar el archivo como eliminado.

## 4. Integridad y compatibilidad

- No se modifican identificadores ni se eliminan registros.
- No se introducen joins obligatorios que oculten eventos huérfanos.
- Los filtros por UUID y tipo siguen parametrizados y conservan la validación existente.
- La actualización es idempotente y compatible con MySQL/MariaDB mediante `information_schema` y `ALTER TABLE` aditivo.
- No se tocaron permisos, autenticación ni otras funcionalidades.

## 5. Archivos modificados

- `backend/internal/modules/storage/repositories/mysql.go`
- Este informe: `docs/informe-auditoria-actividad.md`

No fue necesario modificar el frontend ni el contrato JSON.

## 6. Verificación

| Verificación | Resultado |
|---|---|
| `go vet ./...` | Pasa usando caché temporal |
| `go build ./...` | Pasa usando caché temporal |
| `go test ./...` | No concluyente: Windows Application Control bloqueó varios ejecutables `.test.exe`; los paquetes no bloqueados sí pasaron |
| `pnpm.cmd run typecheck` | No ejecutable: Nuxt recibió `EPERM` al abrir un archivo existente dentro de `frontend/node_modules` |
| `pnpm.cmd run build` | No ejecutable por el mismo `EPERM` de `node_modules` |
| Integración MySQL | No ejecutada: no hay `STORAGE_ACTIVITY_TEST_DSN` configurado y `backend/.env` no contiene configuración de base de datos |

No se marcaron como exitosas las pruebas bloqueadas. La integración existente cubre subida, descarga, eliminación, snapshots, registros antiguos, filtros por usuario/tipo, JSON y relaciones faltantes, pero requiere una base local aislada cuyo nombre termine en `_test`.

## 7. Verificación visual pendiente

1. Aplicar/desplegar el backend corregido y reiniciarlo para que ejecute el backfill.
2. Abrir el panel con un usuario administrador y entrar en **Actividad**.
3. Subir un archivo, confirmar la transferencia y comprobar usuario, acción `subida`, nombre y fecha.
4. Descargarlo y comprobar la fila `descarga`.
5. Eliminarlo y comprobar que la fila `eliminacion` conserva el nombre.
6. Probar los filtros por tipo y por UUID de usuario.
7. Revisar una fila histórica con archivo/usuario existentes y otra huérfana; la primera debe resolverse y la segunda debe conservar un placeholder controlado.

