package dashboard

import "context"

const dashboardIncomeAveragesSQL = "SELECT " +
	"COALESCE(SUM(amount) FILTER (WHERE date BETWEEN $2::date AND $3::date), 0)::text, " +
	"COALESCE(SUM(amount) FILTER (WHERE date BETWEEN $4::date AND $5::date), 0)::text, " +
	"COALESCE(SUM(amount) FILTER (WHERE date BETWEEN $6::date AND $7::date), 0)::text " +
	"FROM incomes WHERE wallet_id IN (SELECT wallet_id FROM wallet_users WHERE user_id = $1::uuid)"

const dashboardExpenseAveragesSQL = "SELECT " +
	"COALESCE(SUM(amount) FILTER (WHERE date BETWEEN $2::date AND $3::date), 0)::text, " +
	"COALESCE(SUM(amount) FILTER (WHERE date BETWEEN $4::date AND $5::date), 0)::text, " +
	"COALESCE(SUM(amount) FILTER (WHERE date BETWEEN $6::date AND $7::date), 0)::text " +
	"FROM expenses WHERE wallet_id IN (SELECT wallet_id FROM wallet_users WHERE user_id = $1::uuid)"

func (repository *postgresRepository) AverageTotals(ctx context.Context, userID string, ranges AverageRanges) (AverageTotals, error) {
	var result AverageTotals
	args := []any{
		userID,
		ranges.Current.Start, ranges.Current.End,
		ranges.Previous.Start, ranges.Previous.End,
		ranges.YearToDate.Start, ranges.YearToDate.End,
	}
	if err := repository.database.QueryRow(ctx, dashboardIncomeAveragesSQL, args...).Scan(
		&result.IncomeThisMonth, &result.IncomeLastMonth, &result.IncomeYearToDate,
	); err != nil {
		return AverageTotals{}, &repositoryError{operation: "query dashboard income totals", cause: err}
	}
	if err := repository.database.QueryRow(ctx, dashboardExpenseAveragesSQL, args...).Scan(
		&result.ExpensesThisMonth, &result.ExpensesLastMonth, &result.ExpensesYearToDate,
	); err != nil {
		return AverageTotals{}, &repositoryError{operation: "query dashboard expense totals", cause: err}
	}
	result.IncomeThisMonth = zeroIfEmpty(result.IncomeThisMonth)
	result.IncomeLastMonth = zeroIfEmpty(result.IncomeLastMonth)
	result.IncomeYearToDate = zeroIfEmpty(result.IncomeYearToDate)
	result.ExpensesThisMonth = zeroIfEmpty(result.ExpensesThisMonth)
	result.ExpensesLastMonth = zeroIfEmpty(result.ExpensesLastMonth)
	result.ExpensesYearToDate = zeroIfEmpty(result.ExpensesYearToDate)
	return result, nil
}
