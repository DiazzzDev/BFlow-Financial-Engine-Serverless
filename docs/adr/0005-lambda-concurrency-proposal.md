# ADR-0005: propuesta de límite de concurrencia y conexiones

**Estado: PROPUESTO — no aprobado y sin cambios a Terraform.**

## Situación actual

Las seis Lambdas de lectura declaran
`reserved_concurrent_executions = -1` (sin límite reservado por función).
`DB_POOL_MAX_CONNS` toma `var.db_pool_max_conns`, cuyo valor predeterminado es
1. Por tanto, para las seis funciones:

```text
conexiones de lectura = sum(concurrencia máxima por función) × DB_POOL_MAX_CONNS
                     = concurrencia agregada no acotada en esta configuración × 1
                     = no hay máximo finito derivable de Terraform
```

La cuota efectiva de concurrencia de Lambda, el número real de entornos y el
límite de conexiones del pooler no fueron medidos: **NO VERIFICADO**. Tampoco
se conoce aquí el consumo concurrente del monolito u otros clientes del
pooler. No se afirma que la capacidad actual del pooler soporte la carga.

## Propuesta de límite

Como punto inicial sujeto a capacidad real, limitar cada una de las seis
funciones de lectura a 5 ejecuciones concurrentes y mantener
`DB_POOL_MAX_CONNS = 1`:

```text
6 funciones × 5 ejecuciones × 1 conexión = 30 conexiones máximas de lectura
```

Comparación con el pooler: **NO VERIFICADO**, porque no se midió su límite ni
la carga concurrente del monolito. Antes de aprobar/aplicar el valor, medir
ambos y ajustar con este presupuesto:

```text
C_read × DB_POOL_MAX_CONNS
  ≤ pooler_max_connections - monolith_peak_connections - safety_reserve
```

La Lambda de suscripciones también debe incluirse si comparte el pooler; su
concurrencia máxima debe fijarse o sumarse por separado. Terraform no se toca
en este cambio; la propuesta solo se incorpora después de medir y aprobar el
límite.
