package effects

import (
	"context"
	"fmt"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/sesv2"
	"github.com/aws/aws-sdk-go-v2/service/sesv2/types"
)

type sesClient interface {
	SendEmail(context.Context, *sesv2.SendEmailInput, ...func(*sesv2.Options)) (*sesv2.SendEmailOutput, error)
}

// SESAdapter is the public type used by this package.
type SESAdapter struct {
	client sesClient
	from   string
}

// NewSESAdapter constructs a new SESAdapter.
func NewSESAdapter(client sesClient, from string) *SESAdapter {
	return &SESAdapter{client: client, from: from}
}

// Send performs the corresponding operation for this package.
func (adapter *SESAdapter) Send(ctx context.Context, email Email) error {
	input := &sesv2.SendEmailInput{
		FromEmailAddress: aws.String(adapter.from),
		Destination:      &types.Destination{ToAddresses: []string{email.To}},
		Content: &types.EmailContent{Simple: &types.Message{
			Subject: &types.Content{Data: aws.String(email.Subject), Charset: aws.String("UTF-8")},
			Body:    &types.Body{Html: &types.Content{Data: aws.String(email.HTML), Charset: aws.String("UTF-8")}},
		}},
	}
	if _, err := adapter.client.SendEmail(ctx, input); err != nil {
		return fmt.Errorf("send SES email: %w", err)
	}
	return nil
}
