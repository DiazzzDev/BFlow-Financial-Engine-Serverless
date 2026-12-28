package effects

import (
	"context"
	"errors"
	"testing"
	"time"

	v4 "github.com/aws/aws-sdk-go-v2/aws/signer/v4"
	"github.com/aws/aws-sdk-go-v2/service/cognitoidentityprovider"
	"github.com/aws/aws-sdk-go-v2/service/cognitoidentityprovider/types"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/sesv2"
)

func TestSESAdapterSendsUTF8HTML(t *testing.T) {
	client := &fakeSESClient{}
	adapter := NewSESAdapter(client, "sender@example.test")
	if err := adapter.Send(context.Background(), Email{To: "recipient@example.test", Subject: "Aviso", HTML: "<b>á</b>"}); err != nil {
		t.Fatal(err)
	}
	if *client.input.FromEmailAddress != "sender@example.test" || client.input.Destination.ToAddresses[0] != "recipient@example.test" {
		t.Fatalf("SES addresses = %+v", client.input)
	}
	content := client.input.Content.Simple
	if *content.Subject.Charset != "UTF-8" || *content.Body.Html.Charset != "UTF-8" || *content.Body.Html.Data != "<b>á</b>" {
		t.Fatalf("SES content = %+v", content)
	}
}

func TestS3AdapterSignsUploadAndDownload(t *testing.T) {
	expiry := 7 * time.Minute
	client := &fakeS3Presigner{}
	adapter := NewS3Adapter(client, "private-bucket")
	put, err := adapter.PresignUpload(context.Background(), "users/1/receipt.pdf", "application/pdf", expiry)
	if err != nil || put.Method != "PUT" || put.URL == "" {
		t.Fatalf("upload request=%+v, error=%v", put, err)
	}
	if *client.put.Bucket != "private-bucket" || *client.put.ContentType != "application/pdf" || client.putExpiry != expiry {
		t.Fatalf("put input/options=%+v/%s", client.put, client.putExpiry)
	}
	get, err := adapter.PresignDownload(context.Background(), "users/1/receipt.pdf", expiry)
	if err != nil || get.Method != "GET" || client.getExpiry != expiry {
		t.Fatalf("download request=%+v expiry=%s error=%v", get, client.getExpiry, err)
	}
}

func TestCognitoAdapterMirrorsAdminRules(t *testing.T) {
	client := &fakeCognitoClient{deleteErr: &types.UserNotFoundException{}, status: types.UserStatusTypeExternalProvider}
	adapter := NewCognitoAdapter(client, "pool-id")
	if err := adapter.DeleteUser(context.Background(), "missing-sub"); err != nil || client.deleted != 1 {
		t.Fatalf("idempotent Cognito deletion count=%d error=%v", client.deleted, err)
	}
	if err := adapter.DeleteUser(context.Background(), ""); err != nil || client.deleted != 1 {
		t.Fatalf("blank Cognito subject called API: deletes=%d error=%v", client.deleted, err)
	}
	if err := adapter.SetPermanentPassword(context.Background(), "federated-sub", "unused-test-password"); err != nil || !client.permanent {
		t.Fatalf("external provider password update=%v error=%v", client.permanent, err)
	}
	passwordCalls := client.passwordCalls
	client.status = types.UserStatusTypeConfirmed
	if err := adapter.SetPermanentPassword(context.Background(), "local-sub", "unused-test-password"); !errors.Is(err, ErrLocalPasswordNotAllowed) || client.passwordCalls != passwordCalls {
		t.Fatalf("local password policy error=%v password calls=%d", err, client.passwordCalls)
	}
}

type fakeSESClient struct{ input *sesv2.SendEmailInput }

func (client *fakeSESClient) SendEmail(_ context.Context, input *sesv2.SendEmailInput, _ ...func(*sesv2.Options)) (*sesv2.SendEmailOutput, error) {
	client.input = input
	return &sesv2.SendEmailOutput{}, nil
}

type fakeS3Presigner struct {
	put                  *s3.PutObjectInput
	get                  *s3.GetObjectInput
	putExpiry, getExpiry time.Duration
}

func (client *fakeS3Presigner) PresignPutObject(_ context.Context, input *s3.PutObjectInput, options ...func(*s3.PresignOptions)) (*v4.PresignedHTTPRequest, error) {
	client.put = input
	for _, option := range options {
		values := &s3.PresignOptions{}
		option(values)
		client.putExpiry = values.Expires
	}
	return &v4.PresignedHTTPRequest{URL: "https://example.test/put", Method: "PUT"}, nil
}

func (client *fakeS3Presigner) PresignGetObject(_ context.Context, input *s3.GetObjectInput, options ...func(*s3.PresignOptions)) (*v4.PresignedHTTPRequest, error) {
	client.get = input
	for _, option := range options {
		values := &s3.PresignOptions{}
		option(values)
		client.getExpiry = values.Expires
	}
	return &v4.PresignedHTTPRequest{URL: "https://example.test/get", Method: "GET"}, nil
}

type fakeCognitoClient struct {
	deleteErr     error
	status        types.UserStatusType
	deleted       int
	permanent     bool
	passwordCalls int
}

func (client *fakeCognitoClient) AdminDeleteUser(context.Context, *cognitoidentityprovider.AdminDeleteUserInput, ...func(*cognitoidentityprovider.Options)) (*cognitoidentityprovider.AdminDeleteUserOutput, error) {
	client.deleted++
	return &cognitoidentityprovider.AdminDeleteUserOutput{}, client.deleteErr
}

func (client *fakeCognitoClient) AdminGetUser(context.Context, *cognitoidentityprovider.AdminGetUserInput, ...func(*cognitoidentityprovider.Options)) (*cognitoidentityprovider.AdminGetUserOutput, error) {
	return &cognitoidentityprovider.AdminGetUserOutput{UserStatus: client.status}, nil
}

func (client *fakeCognitoClient) AdminSetUserPassword(_ context.Context, input *cognitoidentityprovider.AdminSetUserPasswordInput, _ ...func(*cognitoidentityprovider.Options)) (*cognitoidentityprovider.AdminSetUserPasswordOutput, error) {
	client.permanent = input.Permanent
	client.passwordCalls++
	return &cognitoidentityprovider.AdminSetUserPasswordOutput{}, nil
}
