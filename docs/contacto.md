# Configuración del módulo de contacto (variables de entorno)

Módulo: formulario "Envíanos un mensaje" (`POST /api/contacto` y alias `/api/v1/contacto`).
Guarda el mensaje cifrado en la tabla `mensajes_contacto` (base de datos
`rema_consultores`) y envía un correo de confirmación a quien escribe.

Estas variables se configuran en el `.env` (local) o en el panel de variables de
entorno del hosting (producción). **Nunca se suben al repositorio.**

## Variables

| Variable | Obligatoria | Qué poner |
|---|---|---|
| `DB_NAME` | Sí | `rema_consultores` (la base unificada de `database/rema_consultores_F.sql`) |
| `CONTACT_ENCRYPTION_KEY` | Sí | Clave maestra de 32 bytes (64 hex o base64) para cifrar datos personales en `mensajes_contacto` (`AES-256-GCM`) y derivar el `HMAC-SHA256` de `correo_hash` |
| `SMTP_HOST` | Sí | `smtp.gmail.com` (si se usa Gmail) |
| `SMTP_PORT` | No | `587` (STARTTLS, por defecto) o `465` (TLS directo) |
| `SMTP_USER` | Sí | Correo que enviará las confirmaciones |
| `SMTP_PASS` | Sí | Contraseña de aplicación de ese correo (no la contraseña normal) |
| `SMTP_FROM` | No | Remitente. Si se deja vacío usa `SMTP_USER` |
| `SMTP_FROM_NAME` | No | Nombre visible del remitente. Por defecto: `REMA Consultores` |

## Cómo obtener la contraseña de aplicación (Gmail)

1. Activar la verificación en 2 pasos en la cuenta de Google.
2. Entrar a la sección de contraseñas de aplicación de la cuenta.
3. Crear una nueva y copiar los 16 caracteres (sin espacios).
4. Pegarla en `SMTP_PASS`.

## Pasos en el hosting

1. Crear las variables de la tabla en el panel de variables de entorno.
2. Reiniciar el backend.
3. Revisar el log: no debe aparecer `SMTP no configurado` ni `correo de confirmación no enviado`.
4. Enviar un mensaje de prueba y comprobar que llega el correo "Recibimos tu mensaje - REMA Consultores".

## Qué pasa si falta algo

- Si falta alguna variable `SMTP_*` obligatoria, **el mensaje se guarda igual**, pero
  no se envía el correo (solo queda un aviso en el log). El usuario ve el mensaje de éxito.
- Si `DB_NAME` es incorrecto, el backend no conecta con la base y el formulario
  responde error 500.

## Qué se guarda en la base de datos

- Los datos personales del formulario (`nombre`, `empresa`, `telefono`, `correo`,
  `asunto`, `mensaje`) se cifran en la aplicación con **AES-256-GCM** usando un
  nonce aleatorio por campo antes de guardarse en las columnas binarias de
  `mensajes_contacto` (`key_version = 1`).
- `correo_hash` almacena un **HMAC-SHA256** (64 caracteres hexadecimales) sobre
  el correo normalizado (sin espacios y en minúsculas), derivado de
  `CONTACT_ENCRYPTION_KEY` (o de `CONTACT_HASH_KEY` si se configura por separado).
- Si falta `CONTACT_ENCRYPTION_KEY`, el backend rechaza el guardado con HTTP 500
  para evitar almacenar datos personales sin cifrar.
- Para actualizar bases anteriores creadas antes del esquema cifrado, aplicar
  `database/contacto_encryption_migration.sql` (o dejar que el módulo verifique
  y migre la tabla al iniciar).

## Recomendaciones

- En producción usar una cuenta de correo del negocio, no una personal.
- Si una contraseña de aplicación se expone (captura, chat, repositorio), revocarla y crear otra.