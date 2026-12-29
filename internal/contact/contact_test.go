package contact

import (
	"context"
	"testing"

	json "github.com/diazzzdev/bflow-serverless/internal/platform/jsonx"

	"github.com/aws/aws-lambda-go/events"
)

func TestSendContactValidatesAndSends(t *testing.T) {
	sender := &fakeSender{}
	handler := NewHandler(sender, nil)
	event := contactEvent(`{"name":"Ada","email":"ada@example.test","subject":"Hello","message":"Please contact me"}`)
	response, err := handler.Handle(context.Background(), event)
	if err != nil {
		t.Fatal(err)
	}
	if response.StatusCode != 202 {
		t.Fatalf("status = %d, want 202", response.StatusCode)
	}
	if sender.message.Email != "ada@example.test" || sender.message.Name != "Ada" {
		t.Fatalf("sent message = %+v", sender.message)
	}
}

func TestSendContactRejectsInvalidEmail(t *testing.T) {
	handler := NewHandler(&fakeSender{}, nil)
	response, err := handler.Handle(context.Background(), contactEvent(`{"name":"Ada","email":"invalid","subject":"Hello","message":"Text"}`))
	if err != nil {
		t.Fatal(err)
	}
	if response.StatusCode != 400 {
		t.Fatalf("status = %d, want 400", response.StatusCode)
	}
	var envelope struct {
		Errors []struct {
			Field string `json:"field"`
		} `json:"errors"`
	}
	if err := json.Unmarshal([]byte(response.Body), &envelope); err != nil {
		t.Fatal(err)
	}
	if len(envelope.Errors) != 1 || envelope.Errors[0].Field != "email" {
		t.Fatalf("validation errors = %+v", envelope.Errors)
	}
}

type fakeSender struct{ message Message }

func (sender *fakeSender) SendContact(_ context.Context, name, email, subject, message string) error {
	sender.message = Message{Name: name, Email: email, Subject: subject, Message: message}
	return nil
}

func contactEvent(body string) events.APIGatewayV2HTTPRequest {
	return events.APIGatewayV2HTTPRequest{
		Body:    body,
		Headers: map[string]string{"content-type": "application/json"},
		RawPath: "/api/v1/contact",
		RequestContext: events.APIGatewayV2HTTPRequestContext{
			RouteKey: "POST /api/v1/contact",
			HTTP:     events.APIGatewayV2HTTPRequestContextHTTPDescription{Method: "POST", Path: "/api/v1/contact"},
			Authorizer: &events.APIGatewayV2HTTPRequestContextAuthorizerDescription{
				JWT: &events.APIGatewayV2HTTPRequestContextAuthorizerJWTDescription{Claims: map[string]string{"sub": "test-user", "token_use": "access"}},
			},
		},
	}
}
