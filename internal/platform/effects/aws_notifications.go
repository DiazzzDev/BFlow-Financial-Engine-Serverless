package effects

import (
	"context"
	"fmt"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/sesv2"
	"github.com/aws/aws-sdk-go-v2/service/ssm"
	"github.com/diazzzdev/bflow-serverless/internal/platform/secrets"
)

// NewAWSNotificationDispatcher constructs a new AWSNotificationDispatcher.
func NewAWSNotificationDispatcher(ctx context.Context, config aws.Config, store NotificationStore, settings EmailSettings) (*NotificationDispatcher, *TemplateMailer, error) {
	ssmClient := ssm.NewFromConfig(config)
	fromValue, err := secrets.Value(ctx, "AWS_SES_FROM_EMAIL", "AWS_SES_FROM_EMAIL_PARAMETER_NAME")
	if err != nil {
		return nil, nil, err
	}
	from, err := secrets.Resolve(ctx, ssmClient, fromValue)
	if err != nil {
		return nil, nil, fmt.Errorf("resolve SES sender: %w", err)
	}
	mail := NewSESAdapter(sesv2.NewFromConfig(config), from)
	return NewNotificationDispatcher(store, mail, settings), NewTemplateMailer(mail, settings), nil
}
