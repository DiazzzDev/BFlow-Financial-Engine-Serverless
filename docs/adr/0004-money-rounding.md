# ADR-0004: modos de redondeo de dinero

**Estado:** Aprobado para Fase 1; usar HALF_UP de Java para negativos y devolver
error tipado por overflow.

La tabla se obtuvo leyendo solamente las expresiones de cálculo de
`BudgetCalculationService.java`, `BudgetService.java` y
`ServiceDashboard.java` en el checkout local del monolito. Los modos se
mantienen explícitos por operación; no se infieren unos de otros.

| Cálculo | Modo Java | Fuente | Alcance de valores negativos |
|---|---|---|---|
| Porcentaje de presupuesto (división con escala 2 antes de tomar el entero) | HALF_UP | `bflow/budget/services/BudgetCalculationService.java` | `spent` proviene de sumar gastos; el cálculo no impone signo. Restricciones/datos: NO VERIFICADO. |
| Promedio diario de presupuesto | HALF_UP | `bflow/budget/services/BudgetService.java` | Divide `base.getSpent()`; el cálculo no impone signo. Restricciones/datos: NO VERIFICADO. |
| Promedio anual a la fecha de ingresos y gastos del dashboard | HALF_EVEN | `bflow/dashboard/service/ServiceDashboard.java` | Sin guarda de signo en la expresión. Restricciones/datos: NO VERIFICADO. |
| Cambio porcentual del dashboard | HALF_EVEN | `bflow/dashboard/service/ServiceDashboard.java` | El denominador usa `previous.abs()`: la fórmula contempla `previous < 0`; posibilidad de esos totales en producción: NO VERIFICADO. |
| Distribuciones porcentuales del dashboard | HALF_EVEN | `bflow/dashboard/service/ServiceDashboard.java` | Los operandos proceden de agregados; restricciones/datos: NO VERIFICADO. |

El cálculo del porcentaje de presupuesto redondea primero el porcentaje a dos
decimales y después convierte a entero, truncando la fracción restante. La
migración debe conservar ambas etapas y sus escalas, no sustituirlas por un
redondeo directo a entero.

## Diferencia encontrada en Go

`roundRationalHalfUp` actual trunca hacia cero con valores negativos y no
implementa el HALF_UP de Java para ellos; además convierte el resultado con
`Int64()` sin validar rango. Las entradas negativas y el overflow están
registrados en [`../refactor-findings.md`](../refactor-findings.md). La
aprobación permite alinear negativos con Java y rechazar resultados fuera de
rango; las restricciones de datos que determinan la frecuencia de esos casos
siguen **NO VERIFICADO**.
