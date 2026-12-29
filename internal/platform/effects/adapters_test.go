package effects

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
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

func TestS3AdapterPresignsDownloadWithAttachmentDisposition(t *testing.T) {
	expiry := 15 * time.Minute
	client := &fakeS3Presigner{}
	adapter := NewS3Adapter(client, "private-bucket")
	disposition := `attachment; filename="receipt.pdf"`
	request, err := adapter.PresignDownloadAttachment(context.Background(), "users/1/receipt.pdf", disposition, expiry)
	if err != nil || request.Method != "GET" || client.getExpiry != expiry {
		t.Fatalf("request=%+v expiry=%s error=%v", request, client.getExpiry, err)
	}
	if aws.ToString(client.get.ResponseContentDisposition) != disposition {
		t.Fatalf("content disposition = %q, want %q", aws.ToString(client.get.ResponseContentDisposition), disposition)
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

func TestCognitoSessionAdapterUsesAppClientAndRefreshToken(t *testing.T) {
	client := &fakeCognitoClient{sessionOutput: &cognitoidentityprovider.GetTokensFromRefreshTokenOutput{
		AuthenticationResult: &types.AuthenticationResultType{
			AccessToken: aws.String("access"), IdToken: aws.String("id"),
			RefreshToken: aws.String("rotated"), ExpiresIn: 900,
		},
	}}
	adapter := NewCognitoSessionAdapter(client)
	tokens, err := adapter.RefreshSession(context.Background(), "web-client", "refresh")
	if err != nil {
		t.Fatal(err)
	}
	if aws.ToString(client.refreshInput.ClientId) != "web-client" || aws.ToString(client.refreshInput.RefreshToken) != "refresh" {
		t.Fatalf("refresh input=%+v", client.refreshInput)
	}
	if tokens.AccessToken != "access" || tokens.IDToken != "id" || tokens.RefreshToken != "rotated" || tokens.ExpiresIn != 900 || !tokens.HasExpiry {
		t.Fatalf("session tokens=%+v", tokens)
	}
	if err := adapter.RevokeSession(context.Background(), "web-client", "rotated"); err != nil {
		t.Fatal(err)
	}
	if aws.ToString(client.revokeInput.ClientId) != "web-client" || aws.ToString(client.revokeInput.Token) != "rotated" {
		t.Fatalf("revoke input=%+v", client.revokeInput)
	}
}

func TestCognitoSessionAdapterClassifiesInvalidRefresh(t *testing.T) {
	client := &fakeCognitoClient{sessionErr: &types.NotAuthorizedException{}}
	_, err := NewCognitoSessionAdapter(client).RefreshSession(context.Background(), "web-client", "expired")
	if !errors.Is(err, ErrCognitoSessionInvalid) {
		t.Fatalf("refresh error=%v, want invalid session", err)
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
	refreshInput  *cognitoidentityprovider.GetTokensFromRefreshTokenInput
	sessionOutput *cognitoidentityprovider.GetTokensFromRefreshTokenOutput
	sessionErr    error
	revokeInput   *cognitoidentityprovider.RevokeTokenInput
	revokeErr     error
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

func (client *fakeCognitoClient) GetTokensFromRefreshToken(_ context.Context, input *cognitoidentityprovider.GetTokensFromRefreshTokenInput, _ ...func(*cognitoidentityprovider.Options)) (*cognitoidentityprovider.GetTokensFromRefreshTokenOutput, error) {
	client.refreshInput = input
	return client.sessionOutput, client.sessionErr
}

func (client *fakeCognitoClient) RevokeToken(_ context.Context, input *cognitoidentityprovider.RevokeTokenInput, _ ...func(*cognitoidentityprovider.Options)) (*cognitoidentityprovider.RevokeTokenOutput, error) {
	client.revokeInput = input
	return &cognitoidentityprovider.RevokeTokenOutput{}, client.revokeErr
}
