package apigw

import (
	"context"
	"errors"
	"testing"

	"github.com/aws/aws-lambda-go/events"
)

func TestChainAppliesMiddlewareInOrder(t *testing.T) {
	request := Normalize(events.APIGatewayV2HTTPRequest{
		RequestContext: events.APIGatewayV2HTTPRequestContext{
			HTTP: events.APIGatewayV2HTTPRequestContextHTTPDescription{Method: "GET"},
			Authorizer: &events.APIGatewayV2HTTPRequestContextAuthorizerDescription{
				JWT: &events.APIGatewayV2HTTPRequestContextAuthorizerJWTDescription{
					Claims: map[string]string{"sub": "subject-1", "token_use": "access"},
				},
			},
		},
	})
	middleware := Chain(
		RequireMethod("GET"),
		RequireClaims(),
		func(_ context.Context, _ Request, identity Identity) (Identity, error) {
			identity.UserID = identity.Cognito.Subject
			return identity, nil
		},
	)

	identity, err := middleware(context.Background(), request, Identity{})
	if err != nil {
		t.Fatalf("Chain() error = %v", err)
	}
	if identity.Cognito.Subject != "subject-1" || identity.UserID != "subject-1" {
		t.Fatalf("Chain() identity = %#v", identity)
	}
}

func TestChainStopsAtFirstError(t *testing.T) {
	called := false
	middleware := Chain(
		RequireMethod("GET"),
		func(context.Context, Request, Identity) (Identity, error) {
			called = true
			return Identity{}, nil
		},
	)
	_, err := middleware(context.Background(), Normalize(events.APIGatewayV2HTTPRequest{}), Identity{})
	if !errors.Is(err, ErrMethodNotAllowed) {
		t.Fatalf("Chain() error = %v, want ErrMethodNotAllowed", err)
	}
	if called {
		t.Fatal("middleware after an error was called")
	}
}

func TestValidatePathUUID(t *testing.T) {
	request := Normalize(events.APIGatewayV2HTTPRequest{
		PathParameters: map[string]string{"id": "00000000-0000-4000-8000-000000000001"},
	})
	identity, err := Chain(ValidatePathUUID("id", "id must be a UUID"))(
		context.Background(), request, Identity{},
	)
	if err != nil {
		t.Fatalf("ValidatePathUUID() error = %v", err)
	}
	if identity.PathID != request.PathParameters["id"] {
		t.Fatalf("validated path ID = %q", identity.PathID)
	}

	request.PathParameters["id"] = "not-a-uuid"
	_, err = Chain(ValidatePathUUID("id", "id must be a UUID"))(
		context.Background(), request, Identity{},
	)
	if err == nil || err.Error() != "id must be a UUID" {
		t.Fatalf("invalid UUID error = %v", err)
	}
}

func TestValidUUID(t *testing.T) {
	for _, test := range []struct {
		value string
		want  bool
	}{
		{value: "00000000-0000-4000-8000-000000000001", want: true},
		{value: "FFFFFFFF-FFFF-4FFF-8FFF-FFFFFFFFFFFF", want: true},
		{value: "{00000000-0000-4000-8000-000000000001}"},
		{value: "00000000000040008000000000000001"},
		{value: "00000000-0000-4000-8000-00000000000g"},
		{value: "not-a-uuid"},
	} {
		if got := ValidUUID(test.value); got != test.want {
			t.Errorf("ValidUUID(%q) = %t, want %t", test.value, got, test.want)
		}
	}
}
