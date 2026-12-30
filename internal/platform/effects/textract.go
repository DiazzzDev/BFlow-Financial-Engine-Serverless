package effects

import (
	"context"
	"fmt"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/textract"
	"github.com/aws/aws-sdk-go-v2/service/textract/types"
)

// TextractExpenseField is the public type used by this package.
type TextractExpenseField struct {
	Type       string
	Value      *string
	Confidence *float64
}

// TextractClient is the public type used by this package.
type TextractClient interface {
	StartExpenseAnalysis(context.Context, *textract.StartExpenseAnalysisInput, ...func(*textract.Options)) (*textract.StartExpenseAnalysisOutput, error)
	GetExpenseAnalysis(context.Context, *textract.GetExpenseAnalysisInput, ...func(*textract.Options)) (*textract.GetExpenseAnalysisOutput, error)
}

// TextractAdapter is the public type used by this package.
type TextractAdapter struct {
	client   TextractClient
	bucket   string
	topicARN string
	roleARN  string
}

// NewTextractAdapter constructs a new TextractAdapter.
func NewTextractAdapter(client TextractClient, bucket, topicARN, roleARN string) *TextractAdapter {
	return &TextractAdapter{client: client, bucket: bucket, topicARN: topicARN, roleARN: roleARN}
}

// StartExpenseAnalysis performs the corresponding operation for this package.
func (adapter *TextractAdapter) StartExpenseAnalysis(ctx context.Context, key, requestToken string) (string, error) {
	output, err := adapter.client.StartExpenseAnalysis(ctx, &textract.StartExpenseAnalysisInput{
		DocumentLocation:    &types.DocumentLocation{S3Object: &types.S3Object{Bucket: aws.String(adapter.bucket), Name: aws.String(key)}},
		NotificationChannel: &types.NotificationChannel{SNSTopicArn: aws.String(adapter.topicARN), RoleArn: aws.String(adapter.roleARN)},
		ClientRequestToken:  aws.String(requestToken),
	})
	if err != nil {
		return "", fmt.Errorf("start Textract AnalyzeExpense job: %w", err)
	}
	if output.JobId == nil || *output.JobId == "" {
		return "", fmt.Errorf("textract returned an empty job id")
	}
	return *output.JobId, nil
}

// GetExpenseAnalysis performs the corresponding operation for this package.
func (adapter *TextractAdapter) GetExpenseAnalysis(ctx context.Context, jobID string) ([]TextractExpenseField, error) {
	fields := make([]TextractExpenseField, 0)
	var nextToken *string
	seen := make(map[string]bool)
	for {
		output, err := adapter.client.GetExpenseAnalysis(ctx, &textract.GetExpenseAnalysisInput{JobId: aws.String(jobID), NextToken: nextToken})
		if err != nil {
			return nil, fmt.Errorf("get Textract AnalyzeExpense results: %w", err)
		}
		appendExpenseFields(&fields, output)
		if output.NextToken == nil || *output.NextToken == "" {
			return fields, nil
		}
		if seen[*output.NextToken] {
			return nil, fmt.Errorf("textract repeated pagination token")
		}
		seen[*output.NextToken] = true
		nextToken = output.NextToken
	}
}

func appendExpenseFields(fields *[]TextractExpenseField, output *textract.GetExpenseAnalysisOutput) {
	for _, document := range output.ExpenseDocuments {
		for _, field := range document.SummaryFields {
			mapped := TextractExpenseField{}
			if field.Type != nil {
				mapped.Type = aws.ToString(field.Type.Text)
			}
			if field.ValueDetection != nil {
				if field.ValueDetection.Text != nil {
					value := aws.ToString(field.ValueDetection.Text)
					mapped.Value = &value
				}
				if field.ValueDetection.Confidence != nil {
					confidence := float64(*field.ValueDetection.Confidence)
					mapped.Confidence = &confidence
				}
			}
			*fields = append(*fields, mapped)
		}
	}
}
