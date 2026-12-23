# WIP notes

## 2026-12-23 — Q3 budgets two-commit sequence

The first Q3 commit extracts budgets from readapi while preserving the existing Go period calculation, including the known 2026-01-31 + MONTHLY result of 2026-03-03. The divergence is recorded in `docs/refactor-findings.md` and pinned by `TestPeriodEnd/known_legacy_monthly_overflow`.

The second, separate behavior commit will add clipped calendar arithmetic to `platform/timex`, align monthly and yearly end dates with Java LocalDate, and use the shared period logic from budgets and dashboard budget health. The monolith audit confirms DAILY, WEEKLY, MONTHLY, and YEARLY; current period starts use the stored budget start date, and `resetBudgetPeriod` resets it to today's business date. Month-end cases for days 29, 30, and 31, leap February, and December-to-January are pending tests in the behavior commit.

Initial focused test failed on the preserved monthly overflow as expected. After setting the extraction expectation to the old Go result, `go test -count=1 ./internal/budgets ./internal/readapi ./internal/parity ./cmd/budgets` passes. For commit 1, `gofmt -l .` is empty, `go vet ./...` passes, `go test -count=1 ./...` passes, and isolated Compose parity passes all 32 cases. Commit 1 is ready; Q3 remains in progress until the separate period behavior commit is complete.
