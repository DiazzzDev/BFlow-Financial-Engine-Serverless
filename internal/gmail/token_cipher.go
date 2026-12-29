package gmail

import (
	"context"
	"encoding/base64"
	"fmt"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/kms"
)

const (
	tokenKMSAlias = "alias/bflow-gmail-refresh-tokens"
	tokenPurpose  = "bflow-gmail-refresh-token"
)

type kmsClient interface {
	Encrypt(context.Context, *kms.EncryptInput, ...func(*kms.Options)) (*kms.EncryptOutput, error)
	Decrypt(context.Context, *kms.DecryptInput, ...func(*kms.Options)) (*kms.DecryptOutput, error)
}

type tokenCipher struct{ client kmsClient }

// NewTokenCipher uses the same KMS key, context, and Base64 ciphertext format as the monolith.
func NewTokenCipher(client kmsClient) TokenCipher { return &tokenCipher{client: client} }

func (cipher *tokenCipher) Encrypt(ctx context.Context, plaintext string) (string, error) {
	output, err := cipher.client.Encrypt(ctx, &kms.EncryptInput{
		KeyId:     aws.String(tokenKMSAlias),
		Plaintext: []byte(plaintext),
		EncryptionContext: map[string]string{
			"purpose": tokenPurpose,
		},
	})
	if err != nil {
		return "", fmt.Errorf("encrypt Gmail refresh token: %w", err)
	}
	return base64.StdEncoding.EncodeToString(output.CiphertextBlob), nil
}

func (cipher *tokenCipher) Decrypt(ctx context.Context, encoded string) (string, error) {
	payload, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return "", fmt.Errorf("decode Gmail refresh token ciphertext: %w", err)
	}
	defer clear(payload)
	output, err := cipher.client.Decrypt(ctx, &kms.DecryptInput{
		CiphertextBlob: payload,
		EncryptionContext: map[string]string{
			"purpose": tokenPurpose,
		},
	})
	if err != nil {
		return "", fmt.Errorf("decrypt Gmail refresh token: %w", err)
	}
	return string(output.Plaintext), nil
}
