# Despliegue en Dokploy

La aplicación tiene dos servicios que se despliegan por separado: frontend Nuxt (Node.js, puerto `3000`) y API Go (puerto `8080`). Ambos usan el mismo `Dockerfile` de la raíz; el campo **Docker Build Stage** selecciona la etapa que se construye. MySQL/MariaDB y Cloudflare R2 son servicios externos y no se incluyen en el contenedor.

## 1. Preparar la base de datos

1. En Dokploy, crea una base de datos MySQL o MariaDB y anota el host interno, puerto, nombre de la base, usuario y contraseña. Usa `rema_consultores` como nombre.
2. Para una instalación nueva, importa `database/rema_consultores_F.sql` a esa base antes de desplegar la API. El esquema incluye usuarios, sesiones, contacto, artículos y metadatos de almacenamiento.
3. Si la base ya existe, haz un respaldo y aplica las migraciones pendientes de `database/` antes de actualizar. No asumas que el arranque aplica todas las migraciones históricas.

## 2. Desplegar la API

En Dokploy, crea una aplicación desde este repositorio y configura:

- **Build type:** Dockerfile.
- **Build context / Docker build path:** raíz del repositorio.
- **Dockerfile path:** `Dockerfile`.
- **Docker Build Stage:** `backend-runtime`.
- **Puerto del contenedor:** `8080`.
- Asigna un dominio, por ejemplo `api.tudominio.com`, con HTTPS.

Agrega estas variables de entorno a la API:

```dotenv
APP_ENV=production
PORT=8080
DB_HOST=<host-interno-de-mysql>
DB_PORT=3306
DB_USER=<usuario>
DB_PASS=<contraseña>
DB_NAME=rema_consultores
CORS_ORIGINS=https://tudominio.com,https://www.tudominio.com
COOKIE_SECURE=true
ADMIN_INITIAL_EMAIL=admin@tudominio.com
ADMIN_INITIAL_PASSWORD=<contraseña-larga-y-unica>
CONTACT_ENCRYPTION_KEY=<clave-hexadecimal-de-64-caracteres>
```

Genera la clave de cifrado una sola vez con `openssl rand -hex 32`. Consérvala en un gestor de secretos y en un respaldo seguro: perderla impedirá descifrar los datos de contacto existentes. El administrador inicial solo se crea cuando la tabla de usuarios está vacía; cambiar después `ADMIN_INITIAL_PASSWORD` no cambia la contraseña de una cuenta ya creada.

Para habilitar el almacenamiento privado, configura además las variables `STORAGE_PROVIDER`, `R2_ACCOUNT_ID`, `R2_ACCESS_KEY_ID`, `R2_SECRET_ACCESS_KEY`, `R2_BUCKET_NAME`, `R2_ENDPOINT` y `R2_REGION` de `backend/.env.example`. Usa un bucket privado y credenciales limitadas a ese bucket. Sin R2, el resto de la API puede iniciar, pero las funciones de archivos no estarán disponibles.

SMTP (`SMTP_HOST`, `SMTP_PORT`, `SMTP_USER`, `SMTP_PASS`, `SMTP_FROM` y `SMTP_FROM_NAME`) es necesario para los correos de confirmación. No añadas `TLS_CERT` ni `TLS_KEY` si Dokploy termina HTTPS en su proxy.

## 3. Desplegar el frontend

Crea otra aplicación desde el mismo repositorio y configura:

- **Build type:** Dockerfile.
- **Build context / Docker build path:** raíz del repositorio.
- **Dockerfile path:** `Dockerfile`.
- **Docker Build Stage:** `frontend-runtime`.
- **Puerto del contenedor:** `3000`.
- Asigna el dominio público, por ejemplo `www.tudominio.com`, con HTTPS.

Agrega esta variable de entorno al frontend:

```dotenv
NUXT_PUBLIC_API_BASE=https://api.tudominio.com
```

El frontend envía las llamadas de contacto, blog y administración al dominio de la API. Asegúrate de que `CORS_ORIGINS` en la API contenga todos los orígenes públicos del sitio, exactamente (protocolo y dominio, sin `/` final). Si el sitio también se publica en el dominio sin `www`, inclúyelo.

## 4. Verificar el despliegue

1. Comprueba `https://api.tudominio.com/api/salud`; debe responder `{"ok":true}`.
2. Abre el sitio público y confirma que carga sin errores.
3. Inicia sesión en `/admin/login` con el correo y la contraseña inicial configurados.
4. Prueba el formulario de contacto y la carga/publicación de un artículo. Para probar archivos, verifica también la configuración CORS del bucket R2 para permitir el origen del frontend, método `PUT` y encabezado `Content-Type`.

## Actualizaciones y datos

Ambas aplicaciones se reconstruyen desde la raíz del repositorio; conserva sus respectivas etapas (`backend-runtime` y `frontend-runtime`) al volver a desplegar. La base de datos y los archivos de R2 permanecen fuera de las imágenes, por lo que no se borran al publicar una versión nueva. Configura respaldos regulares para la base y guarda las claves de cifrado y acceso a R2 fuera del repositorio.
