package gmail

import (
	"context"
	"encoding/base64"
	"testing"

	"github.com/aws/aws-sdk-go-v2/service/kms"
)

type fakeKMS struct {
	encryptInput *kms.EncryptInput
	decryptInput *kms.DecryptInput
}

func (client *fakeKMS) Encrypt(_ context.Context, input *kms.EncryptInput, _ ...func(*kms.Options)) (*kms.EncryptOutput, error) {
	client.encryptInput = input
	return &kms.EncryptOutput{CiphertextBlob: []byte{1, 2, 3, 4}}, nil
}

func (client *fakeKMS) Decrypt(_ context.Context, input *kms.DecryptInput, _ ...func(*kms.Options)) (*kms.DecryptOutput, error) {
	copy := *input
	copy.CiphertextBlob = append([]byte(nil), input.CiphertextBlob...)
	client.decryptInput = &copy
	return &kms.DecryptOutput{Plaintext: []byte("refresh-token")}, nil
}

func TestTokenCipherUsesMonolithKMSContract(t *testing.T) {
	client := &fakeKMS{}
	cipher := NewTokenCipher(client)
	encoded, err := cipher.Encrypt(context.Background(), "refresh-token")
	if err != nil {
		t.Fatal(err)
	}
	if encoded != base64.StdEncoding.EncodeToString([]byte{1, 2, 3, 4}) {
		t.Fatalf("ciphertext encoding = %q", encoded)
	}
	if got := *client.encryptInput.KeyId; got != tokenKMSAlias {
		t.Fatalf("KMS key = %q, want %q", got, tokenKMSAlias)
	}
	if got := string(client.encryptInput.Plaintext); got != "refresh-token" {
		t.Fatalf("plaintext = %q", got)
	}
	if got := client.encryptInput.EncryptionContext["purpose"]; got != tokenPurpose {
		t.Fatalf("encryption context = %q", got)
	}

	decoded, err := cipher.Decrypt(context.Background(), encoded)
	if err != nil {
		t.Fatal(err)
	}
	if decoded != "refresh-token" {
		t.Fatalf("decrypted token = %q", decoded)
	}
	if string(client.decryptInput.CiphertextBlob) != string([]byte{1, 2, 3, 4}) || client.decryptInput.EncryptionContext["purpose"] != tokenPurpose {
		t.Fatalf("decrypt input does not match the monolith KMS contract: %#v", client.decryptInput)
	}
}
