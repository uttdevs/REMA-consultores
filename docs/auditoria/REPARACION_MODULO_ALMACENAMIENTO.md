# Reparación del módulo de almacenamiento

**Fecha:** 2026-12-03
**Alcance:** eliminación de carpetas y subida directa desde Nuxt a Cloudflare R2. No se hicieron escrituras en MySQL ni se ejecutaron migraciones.

## 1. Error MySQL 1451 al borrar carpetas

La eliminación recursiva borraba cada objeto de R2 y cambiaba su registro a `estado='eliminado'`, pero conservaba `storage_archivos.carpeta_padre_id`. Después intentaba borrar la carpeta aunque la FK `fk_storage_archivos_padre` todavía apuntaba a ella. MySQL rechazaba el `DELETE` con el error 1451. Esto también afectaba a carpetas aparentemente vacías que conservaban metadatos de archivos eliminados.

La eliminación de carpeta ahora se ejecuta en una transacción: comprueba que no queden subcarpetas ni archivos activos, desvincula de la carpeta los metadatos de archivos ya eliminados y borra la carpeta. Los registros de archivo y su actividad histórica se conservan. Una restricción concurrente se traduce en un conflicto controlado, en vez de un error interno. No se cambió el esquema ni la política de claves foráneas.

La UI requiere marcar una casilla explícita antes de habilitar **Eliminar recursivamente**. Si la carpeta no está vacía y se intenta borrar sin esa opción, la API responde HTTP 409 con un mensaje claro.

## 2. Subidas Nuxt → R2

El flujo es una subida directa del navegador: Nuxt solicita al backend una URL PUT prefirmada, envía el archivo a R2 con el `Content-Type` firmado y luego pide al backend confirmar el objeto mediante HEAD. `HeadBucket` o una subida desde el backend no verifican la política CORS que aplica al navegador.

Se normaliza el MIME antes de solicitar la firma y se envía el mismo valor en el PUT. La UI ahora muestra el error del paso que falló; si el navegador no obtiene respuesta al PUT, indica revisar CORS y el origen del frontend. Si falla la firma, el backend limpia el registro pendiente; si falla el PUT o la confirmación, Nuxt solicita cancelar el intento pendiente. La cancelación verifica la propiedad, intenta borrar el objeto y conserva un tombstone; un proceso periódico repite el borrado después de que expire la URL, con una ventana de estabilidad de una hora antes de retirar el tombstone.

La causa probable de un PUT que falla solo desde Nuxt es una política CORS ausente o que no incluye el origen real del sitio, el método `PUT` y el encabezado `Content-Type`. No se pudo consultar la política actual de la cuenta en esta ejecución, por lo que esa causa queda **pendiente de confirmación**. La política del bucket debe permitir solo los orígenes frontend exactos; las llamadas HEAD y DELETE las hace el backend y no requieren esos métodos en CORS del navegador.

## 3. Pruebas y seguridad de los datos

- No se accedió a registros MySQL para esta reparación, no se ejecutaron migraciones y no se modificaron datos existentes.
- `go vet ./internal/modules/storage/...`: aprobado.
- Compilación del backend (`go build ./cmd/api`): aprobada.
- Compilación de los paquetes de pruebas con `go test -c`: aprobada.
- `go test ./internal/modules/storage/...`: no pudo ejecutar los binarios de prueba porque Windows Application Control bloqueó `*.test.exe`. Por tanto, las aserciones Go no se pudieron ejecutar en este equipo.
- `pnpm exec nuxi typecheck` y `pnpm exec nuxi build`: aprobados.
- Playwright: dos pruebas E2E pasaron; la prueba existente de scroll responsive falló dos veces al ejecutar la suite completa, pero pasó al repetirse de forma aislada. No cubre el módulo de almacenamiento y el fallo no está relacionado con estos cambios.
- Las pruebas optativas R2 para preflight CORS y para PUT/HEAD/GET/SHA-256/DELETE de objetos temporales (uno pequeño y otro de 5 MiB) quedaron añadidas y compilan, pero no se ejecutaron: Windows Application Control también bloqueó el binario generado. No se crearon objetos de prueba en R2 durante esta sesión.

Para comprobar CORS desde un entorno que permita ejecutar Go, usa `R2_INTEGRATION_TEST_ORIGIN` con el origen exacto del frontend. La prueba de preflight no escribe objetos ni usa MySQL. El ciclo de objetos crea y borra claves temporales; ejecútalo solo en un bucket de pruebas o en un bucket donde esas escrituras de prueba estén expresamente autorizadas:

```powershell
$env:R2_INTEGRATION_TESTS='1'
$env:R2_INTEGRATION_TEST_ORIGIN='https://tu-frontend.example'
go test ./internal/modules/storage/providers/cloudflare_r2 -run '^TestR2Integration' -count=1
Remove-Item Env:\R2_INTEGRATION_TESTS
Remove-Item Env:\R2_INTEGRATION_TEST_ORIGIN
```

## 4. Archivos y documentación

Se actualizaron el repositorio y servicio MySQL de almacenamiento, la cancelación HTTP de subidas pendientes, los mensajes del panel Nuxt y las guías de configuración y pruebas de R2. La política CORS de ejemplo en [configuracion-cloudflare-r2.md](../configuracion-cloudflare-r2.md) requiere únicamente `PUT` y `Content-Type` para las subidas directas del navegador.
