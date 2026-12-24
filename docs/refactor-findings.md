# Hallazgos y decisiones de Fase 0

## Alcance 3: ruta de transferencias (Q13, pendiente)

`ControllerTransfer` declara `POST /api/v1/tranfers`, mientras que
`IdempotencyFilter` y `AuditFilter` listan `/api/v1/transfers`. El endpoint del
controller, por tanto, no usa idempotencia ni crea auditoría; el prefijo de los
filtros no tiene controller. Go replica el endpoint que realmente existe, sin
key ni auditoría, para conservar el comportamiento observable. La solicitud de
Q13 de idempotencia en transferencias no es implementable con paridad mientras
el monolito esté así; cambiarlo requiere un alcance autorizado aparte.

Decisiones recibidas para Fase 1:

- Alinear HALF_UP negativo con Java, incluso donde el resultado observable
  cambie.
- Devolver error tipado `money.ErrOutOfRange` cuando el entero no cabe.
- Registrar `defer pool.Close()` al abrir el pool.
- No crear `calc.go` vacío; conservar el tope de concurrencia solo como
  propuesta condicionada a mediciones.

La posibilidad de datos negativos y los límites reales del pooler siguen sin
medirse y se conservan como **NO VERIFICADO**.

1. **Redondeo HALF_UP con valores negativos.** El helper previo
   `roundRationalHalfUp` en `internal/readapi/budgets.go` usaba
   `big.Int.QuoRem`, que trunca hacia cero, y comparaba el resto como si
   siempre fuera positivo. Para un valor como `-1.5` devolvía `-1`; Java
   `BigDecimal` con `RoundingMode.HALF_UP` devuelve `-2`.
   Los cálculos de porcentaje de presupuesto y promedio diario pueden recibir
   un `spent` negativo si el agregado de gastos lo fuera: la implementación no
   lo prohíbe, pero no verifiqué restricciones de esquema ni datos reales. Se
   aprobó alinear este caso con Java HALF_UP; no se presupone que los datos
   actuales contengan negativos.

2. **Conversión de redondeo sin chequeo de rango.** El mismo helper convertía
   `big.Int` con `Int64()` y luego a `int` sin comprobar el rango. Para importes
   extremos el resultado podía perder información. No se verificó si el rango
   es alcanzable con datos válidos. Se aprobó producir un error tipado
   `money.ErrOutOfRange`.

3. **Cierre del pool tras `lambda.Start`.** En `internal/readapi/bootstrap.go`,
   `pool.Close()` está después de `lambda.Start`, que mantiene el event loop;
   el cierre no se ejecuta en el flujo normal. Se aprobó registrar el cierre
   con `defer` inmediatamente después de abrir el pool, para cerrarlo si el
   event loop retorna. Se aplicará en la migración de `pg`.

4. **Entradas negativas para porcentajes del dashboard.** La lógica Java de
   cambio porcentual usa el valor absoluto del período anterior como divisor y
   no rechaza importes negativos. El cálculo puede procesarlos; no se verificó
   qué restricciones de datos hacen posible ese caso en producción.

5. **Authorizer JWT nulo.** `claims.FromHTTPAPI` desreferencia
   `RequestContext.Authorizer.JWT` sin comprobar si alguno es nulo. En una
   petición GET sin ese contexto la Lambda entra en pánico en vez de devolver
   una respuesta de autorización. El usuario aprobó responder `401
   UNAUTHORIZED`; la corrección se valida junto con la normalización de `apigw`.

6. **Fin mensual de budgets en Go difiere del monolito — corregido en Q3.**
   El commit de extracción `8be85b3` preservó temporalmente el cálculo previo:
   `2026-01-31 + MONTHLY` daba `2026-03-03`; el commit de comportamiento
   posterior lo alinea con `LocalDate.plusMonths(1)` (`2026-02-28`) mediante
   `timex.AddMonthsClamped`. `AddYearsClamped` conserva `plusYears` para el 29
   de febrero. El enum monolítico contiene DAILY, WEEKLY, MONTHLY y YEARLY:
   sus fines son plusDays(1), plusWeeks(1), plusMonths(1), plusYears(1). El
   inicio vigente no se calcula desde el calendario: `BudgetCalculationService`
   y `BudgetService.getBudgetDetail` usan `budget.startDate`; al vencer el
   período, `resetBudgetPeriod` lo reemplaza con la fecha de hoy del reloj de
   negocio. El cálculo de spending health del dashboard ahora también recibe
   el fin calculado por `timex`.

   La tabla de regresión audita 19 vectores con días 29/30/31, febrero
   bisiesto, diciembre→enero y los cuatro tipos. Nueve vectores mensuales
   difieren del Go anterior; anual, semanal y diario no cambian. Los fixtures
   de paridad usan como inicio el primer día del mes, así que 0 de los 32 casos
   de paridad cambió de respuesta. El commit correctivo de Q3 pasa gofmt, go vet, go test -count=1 ./... y la paridad aislada 32/32; ninguno de los 32 resultados difiere de la linea base.

## Divergencia autorizada de Alcance 3: atomicidad de idempotencia

En el monolito, IdempotencyFilter ejecuta el handler y, tras la respuesta, guarda idempotency_keys en otra transacción. El dueño autorizó que Go use internal/idempotency.Execute y guarde write de negocio y key en la misma transacción. Esto cambia el resultado solo si falla guardar la key o cuando hay requests Go concurrentes con la misma key; las respuestas de éxito siguen iguales.

El contrato de tabla compartida no cambia: header Idempotency-Key; valor opaco preservado exacto; scope (idempotency_key, user_id, endpoint), endpoint requestURI path; SHA-256 lowercase hex del body crudo; TTL 24 horas; solo 2xx; repetir el mismo status y body UTF-8. Una key vencida conserva su fila unique: el monolito vuelve a ejecutar, pero no reemplaza esa fila. Go debe mantenerlo durante canary.

La implementacion comprobada usa un advisory transaction lock por scope Go, `ON CONFLICT DO NOTHING` y consulta de fila vencida para no actualizarla. Los tests PostgreSQL comprueban key con espacios sin normalizar, usuario, endpoint, hash SHA-256 del body crudo, TTL, status/body, rollback ante fallo de persistencia y una sola escritura ante dos requests Go concurrentes.

Q9 debe comprobar columnas persistidas, error de key con rollback Go, dos requests Go simultáneos que ejecutan una vez, replay igual, y la carrera conocida entre commit de negocio monolito y persistencia posterior de la key. El riesgo entre backends está en docs/adr/0006-write-path.md.
