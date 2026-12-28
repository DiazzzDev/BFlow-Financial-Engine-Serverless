# ADR-0010: external effect adapters

Status: accepted for Q20 and Q25 OCR.

## Decision

Use narrow ports in `internal/platform/effects`, with fakes at adapter and domain
tests. Q20 and Q25 add these AWS SDK modules and operations:

| Go module | Operation used |
| --- | --- |
| `github.com/aws/aws-sdk-go-v2/service/sesv2` | `SendEmail` for budget alerts, group budget completion, and recurring failure templates |
| `github.com/aws/aws-sdk-go-v2/service/s3` | `PresignPutObject` and `PresignGetObject` |
| `github.com/aws/aws-sdk-go-v2/service/cognitoidentityprovider` | `AdminDeleteUser`, `AdminGetUser`, and `AdminSetUserPassword` |
| `github.com/aws/aws-sdk-go-v2/service/textract` | `StartExpenseAnalysis` and paginated `GetExpenseAnalysis` |
| `github.com/aws/aws-sdk-go-v2/service/sqs` | Publish OCR requests and consume request/result queues |
| `github.com/aws/aws-sdk-go-v2/service/rekognition` | `DetectModerationLabels` on uploaded JPG/PNG receipts |

SNS forwards Textract completion notifications to the result SQS queue. FCM
uses the Go standard library: service-account JWT RS256,
the OAuth token exchange, and FCM HTTP v1 calls use `crypto`, `encoding`, and
`net/http`. This avoids an additional Firebase or OAuth dependency.

FCM retries mirror Firebase Admin Java 9.11.0: up to four retries for HTTP 503
only, honor `Retry-After` through 60 seconds, otherwise exponential delays
starting at 500 ms; transport errors and other status codes are not retried.
The source is Firebase Admin Java 9.11.0 [`ApiClientUtils`](https://github.com/firebase/firebase-admin-java/blob/v9.11.0/src/main/java/com/google/firebase/internal/ApiClientUtils.java), [`RetryConfig`](https://github.com/firebase/firebase-admin-java/blob/v9.11.0/src/main/java/com/google/firebase/internal/RetryConfig.java), and [`RetryUnsuccessfulResponseHandler`](https://github.com/firebase/firebase-admin-java/blob/v9.11.0/src/main/java/com/google/firebase/internal/RetryUnsuccessfulResponseHandler.java).
Unregistered device tokens are disabled after the saved notification is
committed. SES budget email is sent before the transaction commits, matching
the monolith's rollback on delivery failure; FCM is dispatched after commit.

The original localized monolith HTML templates are embedded for
`budget-group-success` and `recurring-transaction-failed`. S3 presign and
Cognito admin adapters have fake-client tests. SES/FCM live delivery, S3
signatures against AWS, and Cognito admin calls are **NO VERIFICADO**; no real
AWS account was contacted.

Q25 OCR uses a presigned S3 upload, verifies object size/content type/signature,
then moderates images with the monolith's blocked label families and 60 percent
confidence threshold. The receipt request queue invokes Textract asynchronously;
SNS forwards the result into a second SQS queue with partial batch failure
handling and DLQs. Receipt confirmation calls the existing transaction write
service inside the locked receipt transaction. These AWS permissions and event
deliveries have only been validated statically; no AWS account, live S3 object,
Rekognition, Textract job, SNS topic, or SQS queue was contacted (**NO VERIFICADO**).
