package effects

import (
	"context"
	"fmt"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/sqs"
)

type SQSClient interface {
	SendMessage(context.Context, *sqs.SendMessageInput, ...func(*sqs.Options)) (*sqs.SendMessageOutput, error)
}

type SQSReceiptPublisher struct {
	client   SQSClient
	queueURL string
}

func NewSQSReceiptPublisher(client SQSClient, queueURL string) *SQSReceiptPublisher {
	return &SQSReceiptPublisher{client: client, queueURL: queueURL}
}

func (publisher *SQSReceiptPublisher) Publish(ctx context.Context, receiptID string) error {
	if _, err := publisher.client.SendMessage(ctx, &sqs.SendMessageInput{
		QueueUrl: aws.String(publisher.queueURL), MessageBody: aws.String(receiptID),
	}); err != nil {
		return fmt.Errorf("publish receipt OCR request: %w", err)
	}
	return nil
}
