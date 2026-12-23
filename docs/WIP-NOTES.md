# WIP notes

## 2026-12-23 - Q5 readapi removal next

Q3 completed in two commits: 8be85b3 extracted budgets while preserving legacy Go behavior; b4b4755 separately aligned period end calculations with the monolith. platform/timex provides clipped month/year arithmetic used by budget calculations and dashboard budget health.

The monolith audit covered 19 date/type vectors across DAILY, WEEKLY, MONTHLY, and YEARLY, including days 29/30/31, leap February, December-to-January, and the stored current-period start. Nine monthly vectors differed from the old Go calculation; no other vector changed.

Q4 extracted dashboard into internal/dashboard, recabled cmd/dashboard, and removed dashboard routes from readapi. Compose parity passed all 32/32 cases against baseline, with zero changed responses. gofmt -l was empty, go vet ./... passed, and go test -count=1 ./... passed.

Next: Q5 remove internal/readapi, move claims and response to platform, and remove empty directories.