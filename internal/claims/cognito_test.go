package claims

import (
	"testing"

	"github.com/aws/aws-lambda-go/events"
)

func TestFromJWTClaimsRequiresCognitoAccessToken(t *testing.T) {
	tests := []struct {
		name    string
		claims  map[string]string
		wantErr bool
	}{
		{
			name: "access token",
			claims: map[string]string{
				"sub":       "parity-user",
				"token_use": "access",
			},
		},
		{
			name: "id token",
			claims: map[string]string{
				"sub":       "parity-user",
				"token_use": "id",
			},
			wantErr: true,
		},
		{
			name: "missing token type",
			claims: map[string]string{
				"sub": "parity-user",
			},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := FromJWTClaims(tt.claims)
			if (err != nil) != tt.wantErr {
				t.Fatalf("FromJWTClaims() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestFromHTTPAPIRejectsMissingAuthorizerOrJWT(t *testing.T) {
	tests := []struct {
		name    string
		context events.APIGatewayV2HTTPRequestContext
	}{
		{name: "missing authorizer"},
		{
			name: "missing JWT",
			context: events.APIGatewayV2HTTPRequestContext{
				Authorizer: &events.APIGatewayV2HTTPRequestContextAuthorizerDescription{},
			},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, err := FromHTTPAPI(events.APIGatewayV2HTTPRequest{RequestContext: test.context})
			if err == nil {
				t.Fatal("FromHTTPAPI() should reject missing authorizer claims")
			}
		})
	}
}
