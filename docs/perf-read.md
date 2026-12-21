# Medición de rendimiento — API de lectura

## Estado

**No medido en AWS:** no se desplegó este alcance en un stage. No hay valores
reales de cold start, p50/p95, conexiones abiertas ni memoria óptima. No usar
estimaciones locales como resultados de Lambda/Supabase.

## Preparación

Construir las seis funciones ARM64 y desplegarlas en un stage aislado. Usar una
cuenta de prueba con datos sintéticos, un access token temporal y un wallet y
budget accesibles por ese usuario. No guardar tokens, connection strings ni
JWTs en el repositorio ni en los logs.

Configurar en la sesión de PowerShell:

```powershell
$env:READ_API_URL = "https://<api-id>.execute-api.<region>.amazonaws.com/read"
$env:READ_API_TOKEN = "<access-token-de-prueba>"
$env:WALLET_ID = "<uuid-de-wallet>"
$env:BUDGET_ID = "<uuid-de-budget-del-usuario>"
```

El endpoint base del API debe ser el output `read_api_base_url` de Terraform.
El script `tools/perf/read-api.js` ejecuta las 20 rutas con el mismo token y
registra histogramas etiquetados por endpoint. Use k6 versión fijada por el
equipo de stage.

## Cold-start candidate

Tras desplegar una versión nueva y confirmar que no hay tráfico/provisioned
concurrency, ejecutar una vez:

```powershell
$env:MODE = "cold"
k6 run --include-system-env-vars tools/perf/read-api.js
$env:MODE = "load"
```

El primer request a cada uno de los seis dominios es solo un **candidato** a
cold start: k6 mide la latencia percibida e incluye API Gateway y Postgres, y
no demuestra por sí solo que Lambda haya arrancado en frío. Para cold start
confirmado, consultar los logs Lambda posteriores y extraer `Init Duration` de
las líneas `REPORT`, por ejemplo con CloudWatch Logs Insights:

```text
fields @timestamp, @log, @message
| filter @message like /REPORT/ and @message like /Init Duration/
| parse @message /Init Duration: (?<init_ms>[0-9.]+) ms/
| stats count() as cold_starts, pct(init_ms, 50) as init_p50_ms, pct(init_ms, 95) as init_p95_ms by @log
```

Separar las latencias HTTP del cold-init de los resultados de `Init Duration`.
Guardar JSON/CSV de k6 y el resultado de Logs Insights con fecha, región,
commit, memoria y versión Lambda.

## Carga concurrente

Ejecutar separadamente cargas sostenidas de 50 y 200 VUs; cada VU solicita los
20 endpoints en secuencia. Así cada ruta obtiene muestras comparables y hay
hasta el número configurado de peticiones HTTP simultáneas:

```powershell
$env:VUS = "50"
$env:DURATION = "3m"
k6 run --include-system-env-vars --summary-export=read-50-summary.json tools/perf/read-api.js
$env:VUS = "200"
k6 run --include-system-env-vars --summary-export=read-200-summary.json tools/perf/read-api.js
```

Registrar `http_req_duration` p50/p95 por etiqueta `endpoint`, tasa de errores,
429 y throughput del resumen de k6. Cada respuesta debe ser HTTP 200; el
script falla sus checks si una ruta devuelve otro status.

Para muestrear conexiones durante cada ejecución, configurar en una sesión
separada las variables libpq (`PGHOST`, `PGPORT`, `PGDATABASE`, `PGUSER`,
`PGPASSWORD` y `PGSSLMODE=require`) con una cuenta de monitoreo autorizada y
ejecutar:

```powershell
.\tools\perf\sample-connections.ps1 -DurationSeconds 210 -IntervalSeconds 1 -OutputPath "$env:TEMP\connections-50.csv"
```

Iniciar la carga en otra sesión durante el muestreo. La consulta cuenta todas
las conexiones client-backend visibles en esa base; en una base compartida no
atribuye cada conexión a Lambda y la visibilidad de `pg_stat_activity` depende
del rol/permisos del proveedor. Anotar este límite; no presentar el conteo
total como conexiones exclusivas de Go. Comparar además con métricas de
conexiones del pooler Supabase, si el plan permite observarlas.

## Selección de memoria

Terraform empieza con 256 MiB; esto es un valor de partida, no una optimización
medida. En un stage no productivo, ejecutar el mismo workload en cada dominio
con 128, 256, 512 y 1024 MiB mediante despliegues separados. Registrar
`maxMemoryUsed` de `REPORT`, p50/p95 y duración facturable; escoger la memoria
más baja que cumpla el SLO con margen y repetir la carga antes de fijarla.
No cambiar funciones productivas para esta prueba.

## Tabla de resultados

Completar con evidencia de un despliegue; no inferir ni interpolar valores:

| Dominio/ruta | Cold init (ms) | Latencia p50 (ms) | Latencia p95 (ms) | Memoria (MiB) | Conexiones observadas |
|---|---:|---:|---:|---:|---:|
| Todas las rutas | No medido | No medido | No medido | No medida | No medido |

