# Reporte de auditoría — REMA Consultores

**Fecha:** 2026-12-02
**Alcance:** revisión del código y configuración del workspace, pruebas automatizadas disponibles y comprobaciones reales de R2 y conectividad SQL. No se incluyeron credenciales ni datos de usuarios en este reporte.

## A. Resumen ejecutivo

El backend compila y sus pruebas habituales pasan; el frontend ahora pasa la comprobación de tipos, la compilación de producción y las tres pruebas E2E existentes. Se comprobó el acceso real al bucket R2 y un ciclo aislado de subida, descarga, consulta de metadatos y eliminación. La consulta SQL de solo lectura `SELECT 1` también se completó correctamente.

Se corrigió un riesgo CSRF en las mutaciones de gestión administrativa. También se corrigieron dos problemas de validación del frontend: dependencias de Vue Router/Node incompatibles con Nuxt y la restauración de scroll en la carga inicial. El workspace tenía cambios previos sin confirmar; se conservaron.

**Evaluación general: APROBADO CON OBSERVACIONES.** Hay evidencia suficiente para una demostración controlada de la interfaz y del proveedor R2. No se certifica todavía el flujo completo de autenticación, permisos, CRUD y persistencia de documentos contra la base de datos configurada: no se confirmó que fuera una base aislada, y el arranque de la API crea/verifica tablas y ejecuta migraciones.

## B. Auditoría del backend

- `go test ./...`: correcto. Algunos paquetes se validaron desde la caché de Go.
- `go vet ./...`: correcto.
- `go build -o bin\rema-api-audit.exe ./cmd/api`: correcto; el binario temporal se eliminó.
- `go test ./... -count=1`: la ejecución llegó a los paquetes, pero Windows Application Control bloqueó el inicio de `storage.test.exe`. No fue un fallo de una aserción. La ejecución estándar posterior terminó correctamente.
- `go test -race ./...`: no ejecutable en este entorno porque requiere CGO y no hay compilador C (`gcc`) disponible.
- No se arrancó el servidor API: el arranque crea/verifica tablas y la autenticación ejecuta cambios de esquema; no había una base de demostración aislada confirmada.

## C. Auditoría de Cloudflare R2

- `go run ./cmd/check-r2`: **correcto**. `HeadBucket` respondió para el bucket configurado.
- La prueba optativa `R2_INTEGRATION_TESTS=1` completó un ciclo real con una clave aleatoria bajo `audit-integration/`: PUT, HEAD de metadatos, GET con comparación exacta del contenido y DELETE. Al final se confirmó que el objeto ya no existía.
- No se probó listado de objetos: el proveedor implementado no expone esa operación y el flujo de archivos lista registros de la base de datos.
- No se mostraron ni registraron valores del archivo local `backend/.env`.

## D. Auditoría de base de datos

- El puerto local 3306 respondió y la prueba optativa `DB_INTEGRATION_TESTS=1` conectó usando la configuración del proceso y ejecutó `SELECT 1`.
- No se inspeccionaron tablas ni se ejecutaron operaciones CRUD: no se confirmó que la base estuviera vacía o aislada. Tampoco se verificaron integridad referencial, índices ni consistencia SQL/R2 en datos existentes.
- No se modificaron registros ni esquema durante esta comprobación.

## E. Auditoría del frontend

- `nuxt typecheck`: correcto tras alinear `vue-router` con la versión requerida por Nuxt e incorporar `@types/node`, requerido por `process` en `nuxt.config.ts`.
- `nuxt build`: correcto.
- Playwright: **3 pruebas aprobadas**, incluyendo navegación, hash, scroll y tamaños de pantalla.
- La navegación de administración y sus formularios no tienen pruebas E2E en la suite actual; no se certificaron con cuentas reales.
- Se ajustó el scroll de la navegación inicial para volver al inicio en una carga completa sin interferir con los enlaces hash ni el retorno atrás/adelante.

## F. Autenticación y permisos

- Las pruebas unitarias existentes de autenticación y gestión de usuarios pasan en la ejecución habitual.
- Se agregaron pruebas para rechazar orígenes no permitidos, solicitudes JSON enviadas con tipos de contenido inadecuados y mutaciones con cookie sin `Origin`; también se comprueban solicitudes legítimas desde el origen permitido y clientes Bearer.
- No se hicieron inicios de sesión ni operaciones por rol contra usuarios reales, porque eso requeriría modificar datos de la base.

## G. Auditoría de seguridad

La revisión de seguridad encontró un riesgo de severidad media en las mutaciones administrativas: los handlers aceptaban cuerpos JSON aunque el `Content-Type` fuese `text/plain` y no comprobaban el `Origin`. Un subdominio hostil podía intentar un POST same-site con la cookie de sesión `SameSite=Lax`.

| # | Severity | File | Lines | Vulnerability | Confidence |
|---|----------|------|-------|---------------|------------|
| 1 | 🟡 MEDIUM | [user_management.go](../../backend/internal/auth/user_management.go) | 396-398, 771-775 | CSRF: mutaciones administrativas aceptaban JSON enviado como `text/plain` y no validaban el origen. | 9/10 |

**Corrección:** las rutas de gestión requieren `application/json` válido y, si hay `Origin`, lo comparan con `CORS_ORIGINS`; una mutación autenticada con cookie y sin `Origin` se rechaza. Se agregaron pruebas de regresión en [user_management_test.go](../../backend/internal/auth/user_management_test.go). No se encontraron otros hallazgos concretos en la revisión delegada; las limitaciones de alcance y de pruebas de integración se enumeran en este reporte.

## H. Pruebas de integración

| Flujo | Resultado | Límite |
|---|---|---|
| Bucket R2 (`HeadBucket`) | Aprobado | No modifica objetos |
| Objeto R2 PUT/GET/HEAD/DELETE | Aprobado | Objeto único de prueba eliminado |
| Conectividad SQL | Aprobado | Solo `SELECT 1` |
| Roles y sesiones reales | No verificado | Requeriría usuarios y operaciones en una DB aislada |
| CRUD y consistencia DB/R2 | No verificado | No se realizaron escrituras en la DB configurada |
| E2E de interfaz pública | Aprobado | 3 pruebas actuales; no cubren el panel autenticado |

## I. Cambios realizados

- Protección CSRF de las rutas administrativas de usuarios; pruebas de origen y `Content-Type`.
- Pruebas optativas y explícitas para una conexión SQL de solo lectura y para el ciclo de vida de un objeto R2.
- Documentación de esas pruebas en [backend/README.md](../../backend/README.md).
- Dependencias de tipos y Vue Router alineadas con Nuxt en [frontend/package.json](../../frontend/package.json) y `frontend/pnpm-lock.yaml`.
- Restauración de scroll en la navegación inicial en [router.options.ts](../../frontend/app/router.options.ts).

## J. Pendientes

1. Validar tablas, constraints, índices y CRUD en una **base de demostración aislada**, incluidas operaciones por rol.
2. Ejecutar el flujo completo del panel (login, permisos y gestión documental) con usuarios de prueba en esa base.
3. Repetir la suite Go sin caché en un entorno donde Application Control permita ejecutar `storage.test.exe`; habilitar `-race` solo cuando haya compilador C disponible.
4. Confirmar el procedimiento de arranque y cierre del backend en un entorno aislado que permita las migraciones idempotentes.

## K. Resultado final

| Área | Estado | Evidencia |
|---|---|---|
| Backend: compilación y análisis estático | APROBADO | `go build` y `go vet` correctos |
| Backend: pruebas Go | APROBADO CON OBSERVACIONES | Suite estándar correcta; la ejecución forzada sin caché fue bloqueada por Windows Application Control para un binario de prueba |
| Cloudflare R2 | APROBADO | Conexión real y ciclo PUT/GET/HEAD/DELETE verificado |
| Base de datos | APROBADO CON OBSERVACIONES | Conexión y `SELECT 1`; esquema y CRUD no verificados |
| Frontend | APROBADO | Typecheck, build y 3 pruebas E2E correctos |
| Autenticación y permisos | APROBADO CON OBSERVACIONES | Pruebas unitarias; faltan flujos con usuarios reales |
| Seguridad | APROBADO CON OBSERVACIONES | Hallazgo CSRF medio corregido; falta validar el panel autenticado de extremo a extremo |
| Integración completa | NO VERIFICADO | No se ejecutó el flujo conjunto contra una base aislada |

**Preparación para demostración:** adecuada para una demostración controlada de la interfaz y R2, pero no se debe presentar como validación integral del sistema hasta completar los flujos autenticados y CRUD en una base aislada y confirmar el arranque de la API allí.
