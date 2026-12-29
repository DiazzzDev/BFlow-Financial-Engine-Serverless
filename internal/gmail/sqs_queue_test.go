package gmail

import (
	"context"
	"testing"

	json "github.com/diazzzdev/bflow-serverless/internal/platform/jsonx"

	"github.com/aws/aws-sdk-go-v2/service/sqs"
)

type fakeSQSSender struct{ body, group, dedup string }

func (client *fakeSQSSender) SendMessage(_ context.Context, input *sqs.SendMessageInput, _ ...func(*sqs.Options)) (*sqs.SendMessageOutput, error) {
	client.body = *input.MessageBody
	if input.MessageGroupId != nil {
		client.group = *input.MessageGroupId
	}
	if input.MessageDeduplicationId != nil {
		client.dedup = *input.MessageDeduplicationId
	}
	return &sqs.SendMessageOutput{}, nil
}

func TestAutoSyncQueueUsesFIFOUserGroupAndPersistentKey(t *testing.T) {
	client := &fakeSQSSender{}
	queue := NewAutoSyncSQSQueue(client, "queue.fifo")
	message := AutoSyncMessage{JobName: "gmailAutoSync", UserID: "user", WalletID: "wallet", IntegrationID: "integration",
		LogicalRunID: "run", IdempotencyKey: "stable-key"}
	if err := queue.SendAutoSync(context.Background(), message); err != nil {
		t.Fatal(err)
	}
	var decoded AutoSyncMessage
	if err := json.Unmarshal([]byte(client.body), &decoded); err != nil {
		t.Fatal(err)
	}
	if decoded != message || client.group != message.UserID || client.dedup != message.IdempotencyKey {
		t.Fatalf("queue message = %#v group=%q dedup=%q", decoded, client.group, client.dedup)
	}
}

func TestSQSImportMessageUsesMonolithFieldNames(t *testing.T) {
	client := &fakeSQSSender{}
	queue := NewSQSMessageQueue(client, "queue-url")
	message := ImportMessage{ImportID: "import", UserID: "user", WalletID: "wallet", IntegrationID: "integration",
		MessageID: "message", AttachmentID: "part", MIMEType: "text/plain"}
	if err := queue.Send(context.Background(), message); err != nil {
		t.Fatal(err)
	}
	var fields map[string]any
	if err := json.Unmarshal([]byte(client.body), &fields); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"importId", "userId", "walletId", "integrationId", "messageId", "attachmentId", "mimeType"} {
		if _, exists := fields[key]; !exists {
			t.Errorf("message is missing %q: %s", key, client.body)
		}
	}
	if len(fields) != 7 {
		t.Fatalf("message contains unexpected fields: %s", client.body)
	}
}
