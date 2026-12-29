package gmail

import (
	"context"
	"fmt"

	json "github.com/diazzzdev/bflow-serverless/internal/platform/jsonx"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/sqs"
)

type sqsSender interface {
	SendMessage(context.Context, *sqs.SendMessageInput, ...func(*sqs.Options)) (*sqs.SendMessageOutput, error)
}

type sqsMessageQueue struct {
	client sqsSender
	url    string
}

// NewSQSMessageQueue publishes the monolith-compatible camelCase Gmail import message.
func NewSQSMessageQueue(client sqsSender, queueURL string) MessageQueue {
	return &sqsMessageQueue{client: client, url: queueURL}
}

func (queue *sqsMessageQueue) Send(ctx context.Context, message ImportMessage) error {
	body, err := json.Marshal(message)
	if err != nil {
		return fmt.Errorf("encode Gmail import message: %w", err)
	}
	if _, err := queue.client.SendMessage(ctx, &sqs.SendMessageInput{QueueUrl: aws.String(queue.url), MessageBody: aws.String(string(body))}); err != nil {
		return fmt.Errorf("send Gmail import message: %w", err)
	}
	return nil
}

type autoSyncSQSQueue struct {
	client sqsSender
	url    string
}

// NewAutoSyncSQSQueue sends one FIFO message per connected Gmail account.
func NewAutoSyncSQSQueue(client sqsSender, queueURL string) AutoSyncQueue {
	return &autoSyncSQSQueue{client: client, url: queueURL}
}

func (queue *autoSyncSQSQueue) SendAutoSync(ctx context.Context, message AutoSyncMessage) error {
	body, err := json.Marshal(message)
	if err != nil {
		return fmt.Errorf("encode Gmail auto-sync message: %w", err)
	}
	_, err = queue.client.SendMessage(ctx, &sqs.SendMessageInput{
		QueueUrl: aws.String(queue.url), MessageBody: aws.String(string(body)),
		MessageGroupId: aws.String(message.UserID), MessageDeduplicationId: aws.String(message.IdempotencyKey),
	})
	if err != nil {
		return fmt.Errorf("send Gmail auto-sync message: %w", err)
	}
	return nil
}
