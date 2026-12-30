# Preparación de k6 para stage

## Estado y límites

Diseño preparado; no se ejecutó k6, no se llamó AWS y no se hizo apply. La
imagen fijada es `grafana/k6:2.4.0`. La primera carga usa `baseline`: recoge
métricas sin hacer fallar por latencia; `enforce` aplica los límites iniciales
de [`tools/loadtest/thresholds.json`](../tools/loadtest/thresholds.json). k6
admite thresholds como criterios de salida y se distribuye con una imagen
Docker oficial de Grafana ([instalación](https://grafana.com/docs/k6/latest/set-up/install-k6/),
[release 2.4.0](https://github.com/grafana/k6/releases/tag/v2.4.0)).

Las cargas usan solo hosts HTTPS de `execute-api`. No aceptan dominios custom,
localhost, hosts del monolito ni URLs con query o credenciales. `read-load` y
`compare` exigen `LOADTEST_CONFIRM=yes`; cualquier escritura también exige
`TARGET_DB_IS_DISPOSABLE=yes`. El máximo es 20 VUs, el valor por defecto es 20
y la duración máxima es 10 minutos. La repetición de idempotencia envía una
transferencia sintética una sola vez y la reintenta con la misma key.

Los scripts no escriben en consola, no guardan el token en tags y no imprimen
cuerpos. `read-load` y `smoke` descartan cuerpos. `compare` conserva en memoria
la respuesta pública de planes para comparar v1/v2. La repetición solo usa
wallets sintéticas de una DB desechable; usa el token del entorno protegido y
no lo registra. La respuesta de idempotencia se compara en memoria.

## Workflow manual protegido

Ejecuta `loadtest.yml` desde `main` y configura los GitHub Environments
`loadtest` y `loadtest-write` con required reviewers y branch restriction a
`main`. El segundo se usa solo para `idempotency-replay`. Configura estos
nombres, sin guardar sus valores en el repo:

- En ambos environments: variable `LOADTEST_API_BASE_URL` con el output
  `read_api_base_url` de Terraform.
- En `loadtest-write`: variable `TARGET_DB_IS_DISPOSABLE` con `yes` solo tras
  confirmar que la DB de destino es desechable; variables
  `LOADTEST_FROM_WALLET_ID`, `LOADTEST_TO_WALLET_ID` y, opcionalmente,
  `LOADTEST_AMOUNT` con fixtures sintéticos.
- En `loadtest-write`: secret `LOADTEST_BEARER_TOKEN` de una cuenta sintética.

El workflow pide `confirm=yes` en cada corrida. Para `read-load`, empieza con
`threshold_mode=baseline`, `vus=20` y `duration=2m`; guarda el summary como
baseline y revisa 429, errores y latencias. Usa `threshold_mode=enforce` solo
después de acordar que los límites iniciales del archivo aplican al stage.
`compare` contrasta `GET /api/v1/plans` y `GET /api/v2/plans` en el mismo API
Gateway; no llama al monolito. `idempotency-replay` hace una única escritura,
no una carga sostenida. El wallet origen debe pertenecer al usuario del token,
tener fondos para el monto sintético y usar la misma moneda que el wallet
destino; ambos IDs deben pertenecer solo a fixtures desechables.

Para ejecutar localmente el lector, desde la raíz del repo:

```sh
export API_BASE_URL='https://<api-id>.execute-api.<region>.amazonaws.com/read'
export LOADTEST_CONFIRM=yes
export LOADTEST_THRESHOLD_MODE=baseline
docker run --rm -v "$PWD/tools/loadtest:/work:ro" -w /work \
  -e API_BASE_URL -e LOADTEST_CONFIRM -e LOADTEST_THRESHOLD_MODE \
  grafana/k6:2.4.0 run read-load.js
```

No ejecutes `idempotency-replay` contra una DB compartida. No uses un archivo
`.env`: k6 no lo carga automáticamente y el workflow usa variables y secrets
del environment protegido.

## Smoke después del apply

`deploy.yml` exporta `read_api_base_url` después del apply y ejecuta
`smoke.js` como job dependiente. Este smoke hace un solo `GET
/api/v2/legal/terms?lang=en`, es de solo lectura y corre únicamente en la
ejecución manual del workflow desde `main`; no se ejecuta en pull requests.

## Cold start en stage

1. Despliega en stage y anota SHA, región, memoria, versión Lambda y hora. Para
   medir el lector de planes, evita tráfico previo a esa Lambda. No cambies ni
   borres recursos para forzar un cold start.
2. Desde el environment protegido, corre `read-load` con 1 VU, 1 segundo y
   `baseline`. Esto da una invocación candidata a primer arranque. Lambda puede
   reutilizar execution environments y no garantiza que una pausa produzca un
   cold start; confirma la evidencia en el log de la función.
3. En CloudWatch Logs Insights, elige `/aws/lambda/bflow-plans` y guarda esta
   consulta como `bflow-stage-lambda-init-duration`:

```text
fields @timestamp, @logStream, @message
| filter @message like /REPORT RequestId/ and @message like /Init Duration/
| parse @message /Init Duration: (?<initMs>[0-9.]+) ms/
| sort @timestamp desc
| limit 100
```

4. El grupo `/aws/apigateway/bflow-read-api` usa access logs JSON con
   requestId, routeKey, status, integration status y responseLatency. Guarda
   esta consulta sin campos de identidad como `bflow-stage-api-read-latency`:

```text
fields @timestamp, requestId, routeKey, status, integration, responseLatency
| filter routeKey = "GET /api/v2/plans"
| sort @timestamp desc
| limit 500
```

5. Conserva el summary de k6 y las dos consultas con SHA, ventana, stage,
   memoria y versión. Separa latencia de API Gateway de `Init Duration` de
   Lambda. Un request lento sin `Init Duration` no prueba un cold start.

Lambda crea un execution environment cuando necesita capacidad y reutiliza
entornos cuando puede; AWS no garantiza su vida útil. `Init Duration` aparece
en los logs cuando la invocación incluye init ([ciclo de vida](https://docs.aws.amazon.com/lambda/latest/dg/lambda-runtime-environment.html),
[Logs Insights](https://docs.aws.amazon.com/lambda/latest/dg/monitoring-cloudwatchlogs-view.html)).

## Throttling

El test de lectura observa el comportamiento configurado por route en API
Gateway, pero no demuestra cuotas por usuario ni sustituye el rate limiter del
monolito. Los valores de Terraform no cambian en este bloque. ADR-0003 mantiene
la comparación de Cloudflare por IP/ruta, API Gateway por ruta y PostgreSQL por
usuario; la decisión del dueño y el plan de Cloudflare siguen **NO VERIFICADO**.
