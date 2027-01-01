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

SNS forwards Textract completion notifications to the result SQS queue. SES
budget email is evaluated by the transaction write path; delivery failures are
logged while the in-app notification and financial write remain persisted.

The original localized monolith HTML templates are embedded for
`budget-group-success` and `recurring-transaction-failed`. S3 presign and
Cognito admin adapters have fake-client tests. SES live delivery, S3
signatures against AWS, and Cognito admin calls are **NOT VERIFIED**; no real
AWS account was contacted.

Q25 OCR uses a presigned S3 upload, verifies object size/content type/signature,
then moderates images with the monolith's blocked label families and 60 percent
confidence threshold. The receipt request queue invokes Textract asynchronously;
SNS forwards the result into a second SQS queue with partial batch failure
handling and DLQs. Receipt confirmation calls the existing transaction write
service inside the locked receipt transaction. These AWS permissions and event
deliveries have only been validated statically; no AWS account, live S3 object,
Rekognition, Textract job, SNS topic, or SQS queue was contacted (**NOT VERIFIED**).
