# WIP notes

## Q5 complete - Q6 next

Q3 period audit and correction: commits 8be85b3 and b4b4755. Nineteen date/type vectors covered DAILY, WEEKLY, MONTHLY, and YEARLY, including 29/30/31, leap February, December-to-January, and the monolith's stored current-period start. Nine monthly vectors differ from the prior Go calculation; none of the other vectors changed.

Q4 dashboard extraction: commit 89a1647. Q5 removed internal/readapi, moved claims and response under internal/platform, and removed the empty internal/db, internal/logging, and internal/secrets directories.

After Q5, gofmt -l was empty, go vet ./... passed, go test -count=1 ./... passed, and isolated Compose parity passed 32/32 cases against baseline with zero changed responses.

Next: Q6 Polar.