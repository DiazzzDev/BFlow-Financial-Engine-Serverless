# Medición de rendimiento

El procedimiento vigente de k6, sus salvaguardas de URL/VUs/escrituras,
baseline, cold start y consultas CloudWatch está en
[`loadtest.md`](loadtest.md). Las instrucciones anteriores de 50/200 VUs y
URLs arbitrarias quedaron retiradas: el entrypoint heredado
`tools/perf/read-api.js` delega ahora al lector limitado a 20 VUs.

No se ejecutó carga ni se midió AWS/stage. No hay resultados de cold start,
latencia o memoria que puedan tratarse como observados.
