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

La solicitud de subida crea metadatos pendientes y una clave `private/<usuario>/<uuid>` independiente del nombre visible, despues genera PUT prefirmado. El navegador envia directamente a R2 con `Content-Type`. La confirmacion usa HEAD y solo cambia a disponible si existen coincidencias de existencia, tamano y tipo.

La descarga solo acepta archivos disponibles y genera un GET prefirmado nuevo por solicitud. Los cambios de nombre o carpeta conservan la clave. Las eliminaciones primero actuan sobre R2 y despues hacen borrado logico en MySQL. Las carpetas no vacias requieren `?recursivo=true`.

## Cloudflare R2

1. Crea una cuenta y activa R2.
2. Crea un bucket privado.
3. Crea un API token con permisos de lectura/escritura solo para ese bucket.
4. Obtiene Account ID, Access Key ID, Secret Access Key y el endpoint S3.
5. Configura las variables de `.env.example`. El endpoint recomendado es `https://<ACCOUNT_ID>.r2.cloudflarestorage.com`.
6. Configura CORS en el bucket para permitir solo los origenes del frontend:

`methods`: GET, PUT, HEAD.

`allowed origins`: dominios reales del frontend.

`allowed headers`: Content-Type.

El frontend debe enviar `Content-Type` en el PUT exactamente igual al `mime_type` firmado.

## Variables

- `STORAGE_PROVIDER=cloudflare_r2`
- `R2_ACCOUNT_ID`
- `R2_ACCESS_KEY_ID`
- `R2_SECRET_ACCESS_KEY`
- `R2_BUCKET_NAME`
- `R2_ENDPOINT`
- `R2_REGION=auto`
- `R2_PRESIGNED_UPLOAD_TTL_SECONDS`
- `R2_PRESIGNED_DOWNLOAD_TTL_SECONDS`
- `STORAGE_MAX_FILE_BYTES`
- `STORAGE_ALLOWED_MIME`

No se deben guardar credenciales reales en el repositorio ni registrar URLs prefirmadas.

## Migraciones

El backend crea/verifica las tablas al iniciar. Tambien existe `database/storage_uuid_migration.sql` para aplicarlas manualmente. Se usan tablas nuevas con UUID para no modificar las tablas existentes `carpetas` o `archivos`.

## Integracion

`cmd/api/main.go` reutiliza `database.Abrir()`, carga `storage/config` y registra las rutas con `auth.RequerirAutenticado` y `auth.RequerirRol`.

## Pruebas

Las pruebas unitarias usan implementaciones simuladas de `StorageProvider` y repositorio. No requieren credenciales. Ejecutar:

```sh
go test ./...
go vet ./...
```
