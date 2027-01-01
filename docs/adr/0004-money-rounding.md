# ADR-0004: money rounding modes

**Status:** Approved for Phase 1: use Java HALF_UP for negative values and
return a typed overflow error.

The table was derived only from the calculation expressions in
BudgetCalculationService.java, BudgetService.java, and ServiceDashboard.java in
the local monolith checkout. Keep the modes explicit for each operation; do
not infer one from another.

| Calculation | Java mode | Source | Negative-value scope |
|---|---|---|---|
| Budget percentage (divide at scale 2 before converting to integer) | HALF_UP | bflow/budget/services/BudgetCalculationService.java | spent sums expenses; the calculation does not enforce a sign. Data/schema constraints: NOT VERIFIED. |
| Daily budget average | HALF_UP | bflow/budget/services/BudgetService.java | Divides base.getSpent(); the calculation does not enforce a sign. Data/schema constraints: NOT VERIFIED. |
| Year-to-date income and expense averages on the dashboard | HALF_EVEN | bflow/dashboard/service/ServiceDashboard.java | The expression has no sign guard. Data/schema constraints: NOT VERIFIED. |
| Dashboard percentage change | HALF_EVEN | bflow/dashboard/service/ServiceDashboard.java | The denominator uses previous.abs(), so the formula allows previous < 0; whether such totals occur in production is NOT VERIFIED. |
| Dashboard percentage distributions | HALF_EVEN | bflow/dashboard/service/ServiceDashboard.java | Operands come from aggregates; data/schema constraints: NOT VERIFIED. |

Budget percentage first rounds to two decimal places and then converts to an
integer, truncating the remaining fraction. Preserve both stages and scales;
do not replace them with direct rounding to an integer.

## Current implementation

internal/platform/money/rounding.go applies the Java modes and returns
ErrOutOfRange when the integer does not fit. Rounding, budget, and dashboard
tests cover negative ties and range limits. The frequency of negative values
in production data remains NOT VERIFIED.
