# Configuración de Cloudflare R2

Esta guía prepara el módulo privado de almacenamiento para usar un bucket R2 mediante la API compatible con S3. Las credenciales se quedan en el backend. No se conectó a una cuenta real durante el desarrollo ni las pruebas automatizadas.

## A. Crear o abrir una cuenta

Ingresa a [Cloudflare Dashboard](https://dash.cloudflare.com/) y selecciona la cuenta en la que crearás el bucket.

## B. Activar R2

En el Dashboard abre **Storage & databases > R2 object storage** (o **R2 Object Storage**). Completa la activación del servicio si es la primera vez que lo usas.

## C. Crear un bucket privado

1. En **R2 Object Storage**, selecciona **Create bucket**.
2. Escribe un nombre único, por ejemplo `rema-private-prod`. El nombre debe coincidir exactamente con `R2_BUCKET_NAME`.
3. Selecciona la ubicación y la clase de almacenamiento que correspondan.
4. Crea el bucket y mantenlo privado; no habilites acceso público.
5. Conserva el nombre del bucket. El backend usa URLs prefirmadas para las operaciones autorizadas.

## D. Crear las credenciales de API S3

Desde **Storage & databases > R2 > Overview**, abre **Manage** en API Tokens y crea un token de cuenta o de usuario. Selecciona permisos de **Object Read & Write** y limita el alcance al bucket específico de REMA. No uses una Global API Key ni concedas acceso a todos los buckets si no es necesario.

Guarda los datos que Cloudflare muestra al crear el token; el Secret Access Key no se vuelve a mostrar:

| Variable del backend | Dato de Cloudflare |
| --- | --- |
| `R2_ACCOUNT_ID` | Account ID de la cuenta que contiene el bucket |
| `R2_ACCESS_KEY_ID` | Access Key ID del token de API R2 |
| `R2_SECRET_ACCESS_KEY` | Secret Access Key del mismo token |
| `R2_BUCKET_NAME` | Nombre exacto del bucket privado |
| `R2_ENDPOINT` | Endpoint S3: `https://<ACCOUNT_ID>.r2.cloudflarestorage.com` |
| `R2_REGION` | `auto`, requerido por el SDK |

El endpoint debe usar el Account ID de esa misma cuenta. La configuración rechaza endpoints de AWS, dominios distintos y endpoints que no coincidan con el Account ID.

## E. Guardar credenciales localmente

1. Abre PowerShell y cambia a la carpeta del backend:

   ```powershell
   Set-Location C:\Users\crist\OneDrive\Escritorio\REMA-consultores\backend
   ```

2. El archivo local es `backend\.env`, junto a `go.mod`. En este workspace ya está preparado con los campos de R2 vacíos. Si no existe (por ejemplo, después de clonar el repositorio), créalo desde la plantilla:

   ```powershell
   if (-not (Test-Path .env)) { Copy-Item .env.example .env }
   ```

3. Edita `.env` y sustituye los marcadores de R2 por tus valores. Por ejemplo, la sección tendrá esta forma ficticia:

   ```dotenv
   STORAGE_PROVIDER=cloudflare_r2
   R2_ACCOUNT_ID=REEMPLAZAR_CON_ACCOUNT_ID
   R2_ACCESS_KEY_ID=REEMPLAZAR_CON_ACCESS_KEY_ID
   R2_SECRET_ACCESS_KEY=REEMPLAZAR_CON_SECRET_ACCESS_KEY
   R2_BUCKET_NAME=REEMPLAZAR_CON_NOMBRE_DEL_BUCKET
   R2_ENDPOINT=https://REEMPLAZAR_CON_ACCOUNT_ID.r2.cloudflarestorage.com
   R2_REGION=auto
   R2_PRESIGNED_UPLOAD_TTL_SECONDS=900
   R2_PRESIGNED_DOWNLOAD_TTL_SECONDS=900
   ```

   Los valores anteriores son marcadores y la configuración los rechaza; no sirven para conectarse. No compartas ni pegues tus credenciales en el frontend, archivos TypeScript/JavaScript, GitHub o registros.

4. Guarda el archivo. Desde la raíz del repositorio puedes verificar que Git lo ignora:

   ```powershell
   Set-Location C:\Users\crist\OneDrive\Escritorio\REMA-consultores
   git check-ignore -v backend/.env
   ```

   Debe aparecer la regla `.env` de `backend/.gitignore`. Sube únicamente `backend/.env.example`, que contiene marcadores ficticios.

En producción no se necesita un archivo `.env`: configura las mismas variables como secretos/variables de entorno privadas en el servicio de alojamiento del backend. Nunca uses variables `NUXT_PUBLIC_` para estas claves.

## F. Ejecutar el backend

El cargador busca el `.env` junto al `go.mod` del módulo más cercano al directorio actual. Las variables ya definidas en el proceso o en el alojamiento tienen prioridad sobre el archivo. Desde PowerShell:

```powershell
Set-Location C:\Users\crist\OneDrive\Escritorio\REMA-consultores\backend
go run ./cmd/api
```

La API también requiere que MySQL/MariaDB esté disponible y correctamente configurado (`DB_HOST`, `DB_PORT`, `DB_USER`, `DB_PASS`, `DB_NAME`). Esos datos no son credenciales de R2. Sin R2 configurado el servidor mantiene un proveedor no disponible y registra un mensaje claro; las operaciones de almacenamiento fallarán hasta completar la configuración.

## G. Comprobar conexión con R2

Desde `backend\`, ejecuta:

```powershell
go run ./cmd/check-r2
```

El comando llama a `HeadBucket` con un límite de diez segundos. No crea, sube, lee ni elimina objetos. Un resultado exitoso es:

```text
Conexion comprobada: Cloudflare R2 responde para el bucket configurado.
```

El resultado confirma que el backend alcanzó el endpoint y que R2 autorizó la comprobación para ese bucket; no es una prueba de subida/descarga. El diagnóstico no muestra credenciales. Ante un error:

- **Configuración incompleta o inválida:** revisa las variables indicadas, que no queden marcadores `REEMPLAZAR_...`, que el endpoint use el Account ID correcto y que la región sea `auto`.
- **Credenciales/permisos rechazados:** comprueba que Access Key ID y Secret Access Key pertenezcan al mismo token, que el token no haya sido revocado y tenga permisos de lectura/escritura limitados al bucket correcto.
- **Bucket no disponible:** confirma el nombre, la cuenta donde existe y el alcance del token.
- **Problema de conexión:** revisa conectividad de red, DNS y que el endpoint sea `https://<ACCOUNT_ID>.r2.cloudflarestorage.com`.

El diagnóstico informa que la conexión está pendiente si faltan valores, confirma que el cliente SDK se inicializó antes de llamar a R2 y distingue errores de autenticación, permisos, bucket y conectividad. Usa la configuración actual del proceso; si cambiaste `.env`, ejecútalo de nuevo en una terminal nueva.

## H. Probar una subida y una descarga

Con MySQL, el backend y el frontend disponibles, inicia sesión en el panel administrativo y usa la sección de almacenamiento:

1. Selecciona un archivo permitido (PDF, JPEG, PNG, WebP, texto plano o DOCX), de hasta 100 MiB, y súbelo.
2. El panel solicita una URL `PUT` prefirmada, envía el archivo directamente a R2 y llama a la confirmación. El backend verifica el objeto con `HeadObject`, además de comparar tamaño y tipo de contenido, antes de marcarlo disponible.
3. Descarga el archivo desde el panel. El backend genera una nueva URL `GET` prefirmada temporal.
4. Si necesitas probar la eliminación, usa la acción de eliminar del panel; el backend borra el objeto de R2 y después marca el registro eliminado.

Las rutas existentes y autenticadas que usa el módulo son:

- `POST /api/v1/storage/archivos/solicitar-subida`
- `POST /api/v1/storage/archivos/{id}/confirmar`
- `DELETE /api/v1/storage/archivos/{id}/pendiente` (cancela un intento no confirmado; la limpieza final espera la expiración de la URL temporal)
- `GET /api/v1/storage/archivos/{id}/descargar`
- `DELETE /api/v1/storage/archivos/{id}`

No uses las credenciales de R2 desde esas llamadas del navegador. La respuesta de solicitud de subida incluye una URL temporal, que debe tratarse como un secreto hasta que expire. La cancelación no puede revocar esa URL: el backend conserva un tombstone, intenta borrar el objeto y repite la eliminación cada cinco minutos durante una hora después del TTL más un minuto de margen antes de retirar el registro.

## CORS de las subidas directas

R2 tiene una política CORS independiente del CORS del backend Go. El panel actual envía un `PUT` directo a R2 con el encabezado `Content-Type` que se firmó. La descarga abre una URL `GET` prefirmada como navegación, no mediante `fetch`/XHR, por lo que no requiere `GET` en CORS en el flujo actual. La confirmación `HEAD` y la eliminación se hacen desde el backend y tampoco requieren esos métodos en CORS del navegador.

En el Dashboard abre **R2 > tu bucket > Settings > CORS Policy > Add CORS policy**. Permite solo los orígenes reales del frontend, los métodos que utiliza y el encabezado enviado. Para el desarrollo local de este proyecto:

```json
[
  {
    "AllowedOrigins": [
      "http://localhost:3000"
    ],
    "AllowedMethods": ["PUT"],
    "AllowedHeaders": ["Content-Type"],
    "MaxAgeSeconds": 3600
  }
]
```

Agrega el origen HTTPS exacto del frontend de producción cuando lo tengas desplegado; no uses `*`. Guarda la regla. El valor de `Content-Type` del `PUT` debe coincidir con `mime_type` usado al solicitar la URL prefirmada. Una política CORS incorrecta puede bloquear el navegador aunque las credenciales sean válidas y el diagnóstico `HeadBucket` funcione; si la UI indica que falló el PUT, revisa la política del bucket y el origen exacto del sitio.

Para comprobar la preflight de navegador sin escribir objetos ni acceder a MySQL, desde `backend\` puedes ejecutar:

```powershell
$env:R2_INTEGRATION_TESTS='1'
$env:R2_INTEGRATION_TEST_ORIGIN='http://localhost:3000'
go test ./internal/modules/storage/providers/cloudflare_r2 -run '^TestR2IntegrationBrowserPUTCORS$' -count=1
Remove-Item Env:\R2_INTEGRATION_TESTS
Remove-Item Env:\R2_INTEGRATION_TEST_ORIGIN
```

Para probar además la firma y el ciclo real de objetos, ejecuta `-run '^TestR2IntegrationObjectRoundTrip$'`; crea dos claves aleatorias temporales, verifica el SHA-256 de las descargas (objeto pequeño y 5 MiB) y las elimina al finalizar. Este ciclo no modifica la base de datos.

## Pruebas y estado de la conexión

Desde `backend\`, las pruebas automatizadas no requieren credenciales reales ni se conectan a Cloudflare:

```powershell
go test ./...
go vet ./...
```

La configuración local, la creación del cliente y la firma de URLs se prueban con datos ficticios; el diagnóstico se prueba con un cliente simulado. La conexión real solo queda comprobada cuando ejecutas `go run ./cmd/check-r2` con tus credenciales y el bucket reales. La creación del bucket, el token y su alcance, la carga de secretos al alojamiento y la política CORS son pasos manuales en Cloudflare.

## Referencias oficiales

- [Cloudflare R2: API compatible con S3](https://developers.cloudflare.com/r2/get-started/s3/)
- [Cloudflare R2: URLs prefirmadas](https://developers.cloudflare.com/r2/api/s3/presigned-urls/)
- [Cloudflare R2: configuración de CORS](https://developers.cloudflare.com/r2/buckets/cors/)
