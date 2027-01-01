# ADR-0013: Gmail token compatibility and auto-sync fan-out

- **Status:** Accepted for Q25; external AWS calls still need stage verification.
- **Date:** 2026-12-29
- **Scope:** Six Gmail operations, OAuth refresh token, scheduled auto-sync, and
  the import consumer.

## Decision

Preserve the monolith's KMS contract exactly: alias
alias/bflow-gmail-refresh-tokens, UTF-8 text, standard Base64, and encryption
context purpose=bflow-gmail-refresh-token. Go uses the AWS KMS Encrypt/Decrypt
APIs and Secrets Manager GetSecretValue for the existing OAuth secret. Do not
create a new key or secret. These AWS clients are limited to Gmail credential
compatibility.

Separate gmailAutoSync execution. The scheduler keeps the monolith lock, writes
idempotent state, and produces one FIFO message per account. The consumer keeps
a one-day lookback and processes at most 100 messages. Maximum concurrency is
5, MessageGroupId is user_id, and the DLQ receives a message after five
attempts. The serverless-only V48 table gmail_auto_sync_jobs records
logical_run_id, user, integration, and status. gmail_imports continues to
deduplicate imports by email. Both schedules remain DISABLED.

## Contract evidence

- BFlow-Backend/src/main/java/bflow/gmail/service/GmailTokenCipher.java
  defines the alias, context, Base64 encoding, and UTF-8 bytes.
- GmailOAuthService.java uses the cipher when storing and reading the refresh
  token.
- internal/gmail/token_cipher.go mirrors these fields;
  internal/gmail/token_cipher_test.go inspects KMS inputs with a fake.
- internal/gmail/repository_auto_sync.go and auto_sync_worker.go implement the
  application contract. The persistent key, FIFO queue, and concurrency limit
  are declared in the [central serverless stack](https://github.com/DiazzzDev/BFlow-Infrastructure/blob/main/stacks/serverless/production/gmail.tf).

## Verification still needed

Local tests confirm the code-level contract but do not decrypt ciphertext
created with the existing AWS key. The target account's key/alias, OAuth
secret, Gmail quotas, KMS/Secrets Manager, Gmail API, SQS, S3, Textract, SNS,
SES, stage, and production remain NOT VERIFIED. Do not apply infrastructure
outside the central workflow or enable schedules from this repository.
