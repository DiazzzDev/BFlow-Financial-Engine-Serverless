# Q25: Gmail migration evidence and state

## HTTP routes

`internal/gmail/handler.go` and `terraform/write-path.tf` expose the six monolith routes under canonical v2 and compatible v1 aliases: status, connect, callback, imports, sync, and disconnect. The callback is public so Google can redirect without a Cognito token; other routes resolve the Cognito subject to the local user. `POST /sync` keeps limits of 1–90 days and 1–100 messages, checks wallet membership and a connected integration, and returns HTTP 202.

Isolated parity compares all six responses and verifies that connect creates one OAuth state row in each database. The sync case covers the disconnected account response. This does not prove a live Google authorization, token refresh, Gmail API response, SQS delivery, imported financial transaction, or the connected-account sync path; those remain **NO VERIFICADO**.

## Token compatibility

The monolith's `BFlow-Backend/src/main/java/bflow/gmail/service/GmailTokenCipher.java:12,19-25,31-40` uses `alias/bflow-gmail-refresh-tokens`, UTF-8 plaintext, standard Base64 ciphertext, and encryption context `purpose=bflow-gmail-refresh-token`. Go uses the same alias and context at `internal/gmail/token_cipher.go:12-15,27-38,41-56`; `internal/gmail/token_cipher_test.go` checks both KMS request shapes and ciphertext encoding. This verifies source-level compatibility. Decrypting a previously stored production ciphertext against the account's KMS key is **NO VERIFICADO**.

`cmd/gmail` and both Gmail consumers load OAuth client credentials from the existing Secrets Manager secret ARN. No credential values are stored in this repo. The secret's live resource, KMS key policy, and Lambda IAM access are **NO VERIFICADO**.

## Jobs and queues

- `gmailOAuthStateCleanup` uses the exact ShedLock name, runs daily at 03:20 America/El_Salvador, and deletes expired OAuth states set-wise.
- `gmailAutoSync` uses the exact ShedLock name in the producer. It sends one FIFO message per connected account with a wallet. V48 stores `logical_run_id`, integration, user, and state; the message group is the user and its deduplication ID is persistent. The consumer retains one-day lookback and 100 messages. FIFO source concurrency and Lambda reserved concurrency are both 5.
- Gmail message imports use `bflow-gmail-imports`, an SQS standard queue with a 14-day DLQ and five receives. A persistent `gmail_imports` unique key and atomic claim prevent duplicate financial writes. The worker uses the existing transaction write service, in the same transaction as the import completion and notification row.
- Both EventBridge schedules are `DISABLED`. The SQS workers are provisioned but receive no scheduler messages until the owner enables the matching schedule.

The monolith's auto-sync uses lookback 1/max 100 and catches per-account failures in `BFlow-Backend/src/main/java/bflow/gmail/service/GmailAutoSyncScheduler.java:17-35`; its initial delay is 60 seconds followed by a 10-minute fixed delay (`:22`). OAuth state cleanup runs at 03:20 in the configured scheduler timezone and deletes expired rows (`BFlow-Backend/src/main/java/bflow/gmail/scheduler/GmailOAuthStateCleanupTask.java:19-24`). The exact ShedLock names are `gmailAutoSync` and `gmailOAuthStateCleanup` at those scheduler annotations. Go's matching lock names and job dispatch are in `internal/gmail/jobs.go`; the 10-minute EventBridge schedule remains disabled and does not model the monolith's one-minute startup delay.

Other monolith evidence is `BFlow-Backend/src/main/java/bflow/gmail/controller/GmailIntegrationController.java`, `GmailIntegrationService.java`, `GmailOAuthService.java`, `GmailImportProcessor.java`, and `GmailExpenseRegistrar.java`. External Gmail, KMS, Secrets Manager, SQS, S3, Textract, SNS, SES/FCM and AWS stage execution remain **NO VERIFICADO**. Connected-account auto-sync and the full SQS import-to-transaction flow have fake-based unit coverage but no cross-backend parity run; report them as **implementado, sin paridad**.
