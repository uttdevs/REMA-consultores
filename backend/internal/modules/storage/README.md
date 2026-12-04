# Modulo privado de almacenamiento

## Arquitectura

El modulo esta aislado en `internal/modules/storage`. Los handlers dependen de `services.Service`, el servicio depende de `StorageRepository` y `StorageProvider`, y el adaptador R2 contiene exclusivamente el SDK AWS/S3.

## Paquetes

- `domain`: modelos publicos e internos.
- `config`: variables y limites del modulo.
- `providers`: interfaz agnostica del proveedor.
- `providers/cloudflare_r2`: adaptador compatible S3 de Cloudflare R2.
- `repositories`: persistencia MySQL parametrizada.
- `services`: reglas de carpetas, archivos, confirmacion y actividad.
- `handlers`: rutas HTTP y formato de errores.

## Flujos

La solicitud de subida crea metadatos pendientes y una clave `private/<usuario>/<uuid>` independiente del nombre visible, despues genera PUT prefirmado. Si la firma falla, se limpia el registro pendiente; si el PUT o la confirmacion fallan en el navegador, Nuxt solicita cancelar el intento. La cancelacion intenta borrar el objeto y conserva un tombstone hasta que expire la URL prefirmada; si falla la persistencia de esa cancelacion, el worker tambien recoge subidas pendientes expiradas. El worker procesa solo pendientes o tombstones de cancelacion, repite el borrado cada cinco minutos durante una hora despues del TTL mas un minuto de margen y nunca incluye archivos disponibles. El navegador envia directamente a R2 con `Content-Type`. La confirmacion usa HEAD y solo cambia a disponible si existen coincidencias de existencia, tamano y tipo.

La descarga solo acepta archivos disponibles y genera un GET prefirmado nuevo por solicitud. Los cambios de nombre o carpeta conservan la clave. Las eliminaciones primero actuan sobre R2 y despues hacen borrado logico en MySQL. Las carpetas no vacias requieren `?recursivo=true`.

## Cloudflare R2

1. Crea una cuenta y activa R2.
2. Crea un bucket privado.
3. Crea un API token con permisos de lectura/escritura solo para ese bucket.
4. Obtiene Account ID, Access Key ID, Secret Access Key y el endpoint S3.
5. Configura las variables de `.env.example`. El endpoint recomendado es `https://<ACCOUNT_ID>.r2.cloudflarestorage.com`.
6. Configura CORS en el bucket para permitir solo los origenes del frontend:

`methods`: PUT.

`allowed origins`: dominios reales del frontend.

`allowed headers`: Content-Type.

El navegador solo sube directamente a R2 mediante PUT; la descarga y las consultas HEAD se realizan mediante URLs o llamadas del backend y no requieren esos métodos en CORS del bucket. El frontend debe enviar `Content-Type` en el PUT exactamente igual al `mime_type` firmado.

## Variables

- `STORAGE_PROVIDER=cloudflare_r2`
- `R2_ACCOUNT_ID`
- `R2_ACCESS_KEY_ID`
- `R2_SECRET_ACCESS_KEY`
- `R2_BUCKET_NAME`
- `R2_ENDPOINT`
- `R2_REGION=auto`
- `STORAGE_OBJECT_PREFIX=private` (opcional; conserva `private/` por defecto)
- `R2_PRESIGNED_UPLOAD_TTL_SECONDS`
- `R2_PRESIGNED_DOWNLOAD_TTL_SECONDS`
- `STORAGE_MAX_FILE_BYTES`
- `STORAGE_ALLOWED_MIME`

No se deben guardar credenciales reales en el repositorio ni registrar URLs prefirmadas.

## Migraciones

El backend crea las tablas que faltan al iniciar. `CREATE TABLE IF NOT EXISTS` no agrega columnas a una tabla ya existente. Las instalaciones nuevas incluyen los snapshots `usuario_nombre` y `archivo_nombre`; en instalaciones existentes se debe respaldar la base y ejecutar manualmente `database/storage_activity_snapshots_migration.sql` antes de desplegar esta versión. La migración rellena valores nulos, vacíos y los placeholders conocidos con los nombres actualmente recuperables, y conserva snapshots descriptivos válidos. No se ejecuta automáticamente al iniciar el backend.

El endpoint también resuelve snapshots nulos, vacíos o placeholder mediante las filas actuales de `usuarios` y `storage_archivos`; esto permite mostrar registros recuperables mientras se programa la migración. El backfill histórico refleja el nombre actual en esas tablas; los cambios de nombre anteriores al snapshot no se pueden reconstruir porque no se guardaban por evento. Los archivos eliminados lógicamente conservan su metadato y pueden resolverse. Los UUID siguen en la actividad y el endpoint mantiene su protección de administrador.

## Integracion

`cmd/api/main.go` reutiliza `database.Abrir()`, carga `storage/config` y registra las rutas con `auth.RequerirAutenticado` y `auth.RequerirRol`.

## Pruebas

Las pruebas unitarias usan implementaciones simuladas de `StorageProvider` y repositorio. No requieren credenciales. Ejecutar:

```sh
go test ./...
go vet ./...
```

La prueba optativa `STORAGE_ACTIVITY_TEST_DSN` valida la migración de snapshots, la recuperación histórica, la consulta filtrada y paginada y la serialización JSON en una base local cuyo nombre termina en `_test`; no usa la configuración `.env`.

Las pruebas optativas `R2_INTEGRATION_TESTS=1` comprueban la preflight CORS para `R2_INTEGRATION_TEST_ORIGIN` y el ciclo PUT/HEAD/GET/SHA-256/DELETE de objetos temporales con tamaños pequeño y de 5 MiB. Leen R2 exclusivamente de variables de entorno; no cargan `.env`. Para evitar operaciones sobre buckets operativos, requieren la confirmación `R2_TEST_BUCKET_CONFIRMATION=I_CONFIRM_THIS_IS_A_TEST_BUCKET`, un bucket llamado `rema-test-*` y un `R2_INTEGRATION_TEST_PREFIX` único bajo `rema-integration/`. No usan MySQL; cada objeto se elimina individualmente por la prueba que lo creó.

El workflow manual `.github/workflows/rema-integration-tests.yml` ejecuta Go/MariaDB y Nuxt/Playwright en jobs aislados. R2 y el E2E autenticado quedan omitidos si falta cualquier secreto/variable o confirmación. Cuando se habilitan, la API usa `STORAGE_OBJECT_PREFIX` con un prefijo exclusivo por ejecución; el valor predeterminado de la aplicación sigue siendo `private`.
