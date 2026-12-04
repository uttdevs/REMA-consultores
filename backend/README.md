# REMA Backend

Servicio backend en Go para la plataforma de **REMA Consultores**.

## Estructura del Proyecto

Punto de entrada ejecutable (`cmd/`) de la lógica de negocio y utilidades internas (`internal/`):

```text
backend/
├── cmd/
│   └── api/
│       └── main.go          # Punto de entrada de la aplicación HTTP
├── internal/
│   ├── auth/                # Módulo de autenticación y gestión de usuarios
│   │   ├── auth_test.go     # Tests unitarios del módulo auth
│   │   ├── crypto.go        # Hasheo con Argon2id, tokens y UUIDs
│   │   ├── db.go            # Consultas SQL para usuarios y sesiones
│   │   ├── handlers.go      # Endpoints HTTP (/auth/login, /usuarios, etc.)
│   │   ├── limitador.go     # Rate limiting contra ataques de fuerza bruta
│   │   ├── middleware.go    # Autenticación por sesión y control de roles
│   │   └── modelos.go       # Estructuras de dominio y DTOs
│   ├── config/
│   │   └── config.go        # Carga de variables de entorno (.env)
│   ├── contacto/            # Módulo de contacto y prospectos
│   │   ├── contacto.go      # Endpoint POST /api/contacto y validaciones
│   │   ├── correo.go        # Notificaciones automáticas por SMTP
│   │   └── db.go            # Persistencia en mensajes_contacto
│   ├── database/
│   │   └── database.go      # Conexión y pool a MySQL/MariaDB
│   └── middleware/
│       └── middleware.go    # Middlewares globales (CORS y cabeceras de seguridad)
├── go.mod
├── go.sum
└── .env                     # Variables de entorno locales
```

## Comandos Principales

### 1. Ejecutar en desarrollo
Desde el directorio `backend/`:
```bash
go run ./cmd/api
```

### 2. Compilar el binario de producción
```bash
go build -o rema-backend ./cmd/api
```

### 3. Ejecutar los tests unitarios
```bash
go test -v ./...
```

### 4. Inicializar usuarios locales de prueba
El comando crea o verifica usuarios, sin modificar registros existentes:

```powershell
$env:APP_ENV='development'
$env:SEED_ADMIN_PASSWORD='contraseña-local-del-administrador'
$env:SEED_EDITOR_PASSWORD='contraseña-local-del-editor'
go run ./cmd/seed-users
```

En producción el comando se rechaza si `APP_ENV=production` o `ENVIRONMENT=production`.
Las contraseñas se proporcionan únicamente mediante variables de entorno y no se escriben en el repositorio.

### 5. Comprobar Cloudflare R2
Desde `backend/`, después de configurar las variables R2:

```powershell
go run ./cmd/check-r2
```

El diagnóstico ejecuta `HeadBucket`; no sube ni elimina archivos. La guía para crear el bucket, preparar credenciales y configurar CORS está en [docs/configuracion-cloudflare-r2.md](../docs/configuracion-cloudflare-r2.md).

Las pruebas contra servicios reales están desactivadas por defecto. Para comprobar la preflight CORS y un ciclo PUT/HEAD/GET/SHA-256/DELETE con objetos temporales de tamaño pequeño y 5 MiB bajo `audit-integration/`, ejecuta desde `backend/`:

```powershell
$env:R2_INTEGRATION_TESTS='1'
$env:R2_INTEGRATION_TEST_ORIGIN='http://localhost:3000'
go test ./internal/modules/storage/providers/cloudflare_r2 -run '^TestR2Integration' -count=1
Remove-Item Env:\R2_INTEGRATION_TESTS
Remove-Item Env:\R2_INTEGRATION_TEST_ORIGIN
```

La prueba CORS es de solo lectura y no necesita conectividad con MySQL; el ciclo de objetos elimina los dos objetos temporales al terminar. Usa un bucket de pruebas o uno en el que esté autorizado crear y eliminar esos objetos temporales.

La comprobación SQL de solo lectura (conexión y `SELECT 1`) también requiere activación explícita:

```powershell
$env:DB_INTEGRATION_TESTS='1'
go test ./internal/database -run '^TestDatabaseIntegrationReadOnlyConnection$' -count=1
Remove-Item Env:\DB_INTEGRATION_TESTS
```

## Gestión administrativa de usuarios

La gestión se integra en la sección **Gestión de usuarios** del panel existente y solo acepta sesiones activas con rol `admin`. Los roles (`admin`, `editor`, `empleado`) son independientes de `es_abogado`; los perfiles se guardan en `perfiles_profesionales` y se archivan (no se eliminan) al cambiar a no abogado.

Al iniciar el backend, el módulo de autenticación añade de forma idempotente las columnas e índices necesarios y crea la tabla de perfiles. Para una instalación que aplique migraciones manualmente, ejecutar una sola vez `database/gestion_usuarios_migration.sql` desde el cliente MySQL/MariaDB conectado a la base indicada por `DB_NAME`. La migración no elimina ni reescribe los usuarios existentes.

Esta migración presupone el esquema UUID vigente de `database/schema.sql` (`usuarios.id` UUID y `usuarios.email`). El archivo `database/rema_consultores_F.sql` es un esquema anterior con columnas e identificadores distintos; no debe usarse como sustituto del esquema actual sin una migración de datos compatible.

Rutas de administración (todas requieren autenticación y rol `admin`):

- `GET /api/v1/admin/users`: lista paginada, búsqueda, filtros y estadísticas.
- `POST /api/v1/admin/users`: crea una cuenta con contraseña temporal y perfil opcional.
- `GET|PATCH /api/v1/admin/users/{id}`: consultar y actualizar datos, rol, estado y profesión.
- `PATCH /api/v1/admin/users/{id}/role` y `/status`: actualizaciones específicas.
- `GET|PUT /api/v1/admin/users/{id}/professional-profile`: consultar o guardar el perfil.
- `POST /api/v1/admin/users/{id}/password-reset`: establece una contraseña temporal con Argon2id y revoca las sesiones existentes.

La contraseña temporal se introduce por el administrador y no se devuelve en las respuestas. Debe compartirse con el usuario por un canal seguro; el sistema no tiene actualmente un flujo de invitación por correo ni de cambio obligatorio al primer inicio. Las cuentas se desactivan en vez de eliminarse; no se purgan perfiles ni registros relacionados. Las cédulas se validan por estructura básica y unicidad local, no ante una autoridad profesional.
