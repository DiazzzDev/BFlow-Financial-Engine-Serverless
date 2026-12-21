# Hallazgos de Fase 0 pendientes de decisión

No se cambia lógica de producción en Fase 0. Antes de corregir estos casos,
necesito confirmar el comportamiento deseado:

1. **Redondeo HALF_UP con valores negativos.** `roundRationalHalfUp` en
   `internal/readapi/budgets.go` usa `big.Int.QuoRem`, que trunca hacia cero, y
   compara el resto como si siempre fuera positivo. Para un valor como `-1.5`
   devuelve `-1`; Java `BigDecimal` con `RoundingMode.HALF_UP` devuelve `-2`.
   Los cálculos de porcentaje de presupuesto y promedio diario pueden recibir
   un `spent` negativo si el agregado de gastos lo fuera: la implementación no
   lo prohíbe, pero no verifiqué restricciones de esquema ni datos reales. Se
   conserva el resultado Go actual en la propuesta hasta recibir aprobación.

2. **Conversión de redondeo sin chequeo de rango.** El mismo helper convierte
   `big.Int` con `Int64()` y luego a `int` sin comprobar el rango. Para importes
   extremos el resultado puede perder información. No se verificó si el rango
   es alcanzable con datos válidos. La nueva API de `money` debe evitar casts
   no comprobados; hace falta confirmar si el caso fuera de rango debe producir
   un error tipado o si existe una cota de dominio que deba validarse.

3. **Cierre del pool tras `lambda.Start`.** En `internal/readapi/bootstrap.go`,
   `pool.Close()` está después de `lambda.Start`, que mantiene el event loop;
   el cierre no se ejecuta en el flujo normal. Propongo registrar el cierre
   con `defer` inmediatamente después de abrir el pool, para cerrarlo si el
   event loop retorna. No se ha modificado el bootstrap.

4. **Entradas negativas para porcentajes del dashboard.** La lógica Java de
   cambio porcentual usa el valor absoluto del período anterior como divisor y
   no rechaza importes negativos. El cálculo puede procesarlos; no se verificó
   qué restricciones de datos hacen posible ese caso en producción.

Indica si aprobás conservar el resultado Go para entradas negativas de
HALF_UP durante la migración o si autorizás igualarlo a Java; confirma también
el tratamiento de overflow y el cambio limitado del cierre del pool.
