# Diagnóstico de seguridad de Windows

**Fecha de observación:** 2026-12-02
**Método:** lectura de estado y eventos de seguridad de Windows. No se cambiaron políticas, no se restauraron ejecutables y no se intentó evadir Smart App Control, Application Control ni Defender.

## Observaciones

### Bloqueos de ejecutables Go de pruebas

Los registros de Code Integrity contienen eventos 3077 y 3118 atribuidos a Smart App Control/Application Control. El evento 3077 identifica a `go.exe` intentando cargar ejecutables temporales `cloudflare_r2.test.exe` y `tests.test.exe`, que no cumplían el nivel de firma exigido por la política activa. El registro incluía el Policy ID `{0283ac0f-fff1-49ae-ada1-8a933130cad6}`.

Los ejecutables temporales ya no estaban presentes cuando se hizo el diagnóstico; no fue posible obtener sus hashes ni verificar sus firmas. El bloqueo por política no demuestra por sí solo que los archivos fueran maliciosos. Tampoco se modificó ni se intentó debilitar la política.

### Estado reportado por Defender y Device Guard

- Los servicios de antivirus y antispyware estaban activos.
- `RealTimeProtectionEnabled`, `BehaviorMonitorEnabled` e `IoavProtectionEnabled` se reportaron como `False`.
- `IsTamperProtected` se reportó como `True`.
- `Win32_DeviceGuard` reportó estados `2` para los indicadores consultados de CI/VBS; este informe conserva los valores observados y no infiere una configuración más específica a partir de ellos.
- No se encontraron eventos Defender 1116, 1117 o 1121 en los últimos 30 días consultados.

No se hizo ningún cambio de configuración. En particular, el agente no apagó protecciones, no añadió exclusiones, no restauró archivos bloqueados y no firmó ni reemplazó ejecutables temporales.

## Interpretación y límites

El obstáculo comprobado para algunos comandos de prueba fue una decisión de política de integridad de código sobre ejecutables de prueba generados localmente. No hay evidencia en los eventos consultados que permita concluir que se tratara de una detección antivirus de malware. Los valores `False` de varias propiedades de protección se registran como observación y no se interpretan como una autorización para cambiar Defender.

En la validación final, las aserciones de `go test ./internal/auth/... ./internal/modules/storage/...` pasaron. Una ejecución devolvió error de Windows al intentar borrar `tests.test.exe` temporal; la repetición y la suite final desde caché terminaron con código cero. No se intentó sortear Smart App Control.

## Acciones seguras recomendadas

1. Si Windows vuelve a bloquear las pruebas, conservar el evento de Code Integrity y su ruta/política para que el administrador del equipo evalúe el caso.
2. Ejecutar pruebas en un entorno de desarrollo aprobado por la organización o solicitar la revisión del ejecutable/política al equipo de TI.
3. Usar `go vet` y `go build` como validaciones complementarias; no tratan el bloqueo de ejecución como si las aserciones de pruebas hubieran pasado.
4. No desactivar Smart App Control, VBS, Defender o Tamper Protection para hacer pasar una prueba; tampoco restaurar binarios temporales eliminados.

Este diagnóstico es una fotografía del estado observado en la sesión indicada, no una certificación continua del equipo.
