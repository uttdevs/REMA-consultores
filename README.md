# REMA consultores - Landing page

## Pruebas de integración en GitHub Actions

El workflow manual [REMA integration tests](.github/workflows/rema-integration-tests.yml) ejecuta las verificaciones Go y Nuxt, pruebas Go contra una instancia MariaDB temporal y la suite Playwright existente. Las pruebas reales de R2 y el flujo autenticado de carga/actividad/eliminación solo se ejecutan si se activa el opt-in, se configura un bucket exclusivo y se confirma su uso. Un paso omitido aparece como omitido, nunca como aprobado.

### Configuración segura

En **Settings > Secrets and variables > Actions**, crea estas variables:

- `R2_ACCOUNT_ID`
- `R2_BUCKET_NAME` (debe comenzar por `rema-test-`)
- `R2_ENDPOINT` (`https://<ACCOUNT_ID>.r2.cloudflarestorage.com`)
- `R2_REGION` (`auto`)
- `R2_INTEGRATION_TEST_ORIGIN` (`http://localhost:3000`)

Crea estos secretos:

- `R2_ACCESS_KEY_ID`
- `R2_SECRET_ACCESS_KEY`

En **Settings > Environments**, crea el entorno `r2-integration`; limita sus ramas de despliegue a `main` y configura revisores requeridos. El workflow solo entrega credenciales al job de integración R2, que además requiere aprobación del entorno y una confirmación explícita durante la ejecución.

En Cloudflare R2, crea un bucket independiente llamado `rema-test-<sufijo-unico>`. Crea un token limitado a lectura/escritura de objetos en ese bucket solamente. Configura CORS para permitir el origen exacto `http://localhost:3000`, el método `PUT` y el encabezado `Content-Type`. No uses un bucket operativo ni credenciales con permisos globales.

### Ejecución y resultados

En **Actions > REMA integration tests > Run workflow**, selecciona `main`. Las etapas Go/MariaDB y frontend se ejecutan siempre. Para las operaciones remotas, activa `run_r2_e2e` y escribe exactamente `I_CONFIRM_THIS_IS_A_TEST_BUCKET` en `confirm_test_bucket`. El job valida el nombre/política del bucket antes de usar las credenciales. La integración usa un prefijo único por ejecución, crea una cuenta administradora efímera y elimina el documento de prueba por el flujo autenticado normal.

La suite R2 comprueba preflight CORS, PUT, HEAD/metadatos, GET, SHA-256 y eliminación de objetos propios de la ejecución. Playwright valida el PUT real del navegador a R2, el historial autenticado y la limpieza del archivo de prueba. El job integrado se ejecuta aunque falle la suite frontend independiente, siempre que Go/MariaDB y la preflight de seguridad hayan pasado; así un fallo de UI ajeno al flujo de almacenamiento no oculta el resultado R2. Los artefactos de resultados se conservan 14 días. MariaDB se crea dentro del runner y desaparece al concluir el job.

La plantilla local sin credenciales reales está en [.env.integration.example](.env.integration.example). Si se copia a `.env.integration`, Git la ignora. La configuración local no se carga automáticamente; no sobrescribas `.env` existentes.

