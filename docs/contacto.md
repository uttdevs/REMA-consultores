# Configuración del módulo de contacto (variables de entorno)

Módulo: formulario "Envíanos un mensaje" (`POST /api/contacto`). Guarda el mensaje
en la tabla `mensajes_contacto` (base de datos `correccion_rema`) y envía un correo
de confirmación a quien escribe.

Estas variables se configuran en el `.env` (local) o en el panel de variables de
entorno del hosting (producción). **Nunca se suben al repositorio.**

## Variables

| Variable | Obligatoria | Qué poner |
|---|---|---|
| `DB_NAME` | Sí | `correccion_rema` (la base de `rema_consultores_F.sql`) |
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

- Los datos del formulario se guardan en **texto normal** (sin cifrar) en las columnas
  de `mensajes_contacto`.
- `correo_hash` es el SHA-256 del correo (sin espacios y en minúsculas), en hexadecimal
  (64 caracteres). Se calcula en el backend.
- Si más adelante el equipo decide cifrar los datos, se agregarán aquí las variables
  de clave correspondientes.

## Recomendaciones

- En producción usar una cuenta de correo del negocio, no una personal.
- Si una contraseña de aplicación se expone (captura, chat, repositorio), revocarla y crear otra.