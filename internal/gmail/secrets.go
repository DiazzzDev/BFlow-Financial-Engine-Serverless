package gmail

import (
	"context"
	"fmt"
	"strings"

	json "github.com/diazzzdev/bflow-serverless/internal/platform/jsonx"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/secretsmanager"
)

type secretGetter interface {
	GetSecretValue(context.Context, *secretsmanager.GetSecretValueInput, ...func(*secretsmanager.Options)) (*secretsmanager.GetSecretValueOutput, error)
}

// LoadOAuthCredentials reads the existing monolith Gmail secret without logging its contents.
func LoadOAuthCredentials(ctx context.Context, client secretGetter, secretARN string) (string, string, error) {
	if strings.TrimSpace(secretARN) == "" {
		return "", "", fmt.Errorf("gmail OAuth secret ARN is required")
	}
	output, err := client.GetSecretValue(ctx, &secretsmanager.GetSecretValueInput{SecretId: aws.String(secretARN)})
	if err != nil {
		return "", "", fmt.Errorf("read gmail OAuth secret: %w", err)
	}
	if output.SecretString == nil {
		return "", "", fmt.Errorf("gmail OAuth secret has no string value")
	}
	var values map[string]string
	if err := json.Unmarshal([]byte(*output.SecretString), &values); err != nil {
		return "", "", fmt.Errorf("decode gmail OAuth secret")
	}
	clientID := firstSecretValue(values, "clientId", "client_id", "GMAIL_CLIENT_ID")
	clientSecret := firstSecretValue(values, "clientSecret", "client_secret", "GMAIL_CLIENT_SECRET")
	if clientID == "" || clientSecret == "" {
		return "", "", fmt.Errorf("gmail OAuth secret is missing client credentials")
	}
	return clientID, clientSecret, nil
}

func firstSecretValue(values map[string]string, keys ...string) string {
	for _, key := range keys {
		if value := strings.TrimSpace(values[key]); value != "" {
			return value
		}
	}
	return ""
}
