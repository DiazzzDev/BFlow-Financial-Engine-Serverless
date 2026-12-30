package main

import (
	"context"
	"fmt"
	"os"
	"strings"

	"github.com/aws/aws-lambda-go/events"
	"github.com/aws/aws-lambda-go/lambda"
	"github.com/diazzzdev/bflow-serverless/internal/authn"
)

var verify *authn.Verifier
var allowedOrigins map[string]bool

func main() {
	verify = authn.NewVerifier(os.Getenv("AWS_REGION"), os.Getenv("COGNITO_USER_POOL_ID"), strings.Split(os.Getenv("COGNITO_CLIENT_IDS"), ","))
	allowedOrigins = map[string]bool{}
	for _, origin := range strings.Split(os.Getenv("ALLOWED_ORIGINS"), ",") {
		if origin = strings.TrimSpace(origin); origin != "" {
			allowedOrigins[origin] = true
		}
	}
	lambda.Start(authorize)
}

//nolint:funlen,gocognit,gocyclo // Preserve the ordered Cognito and origin checks for one authorizer request.
func authorize(ctx context.Context, request events.APIGatewayV2CustomAuthorizerV2Request) (events.APIGatewayV2CustomAuthorizerSimpleResponse, error) {
	var access, id string
	for _, raw := range request.Cookies {
		for _, pair := range strings.Split(raw, ";") {
			name, value, ok := strings.Cut(strings.TrimSpace(pair), "=")
			if !ok {
				continue
			}
			switch name {
			case "bflow_access":
				access = value
			case "bflow_id":
				id = value
			}
		}
	}
	cookieSession := access != ""
	if access == "" {
		auth := request.Headers["authorization"]
		if auth == "" {
			auth = request.Headers["Authorization"]
		}
		if strings.HasPrefix(strings.ToLower(auth), "bearer ") {
			access = strings.TrimSpace(auth[7:])
		}
	}
	if cookieSession {
		origin := request.Headers["origin"]
		if origin == "" {
			origin = request.Headers["Origin"]
		}
		if !allowedOrigins[origin] {
			return events.APIGatewayV2CustomAuthorizerSimpleResponse{IsAuthorized: false}, nil
		}
	}
	accessClaims, err := verify.Verify(ctx, access, "access")
	if err != nil {
		return events.APIGatewayV2CustomAuthorizerSimpleResponse{IsAuthorized: false}, nil
	}
	identityClaims := accessClaims
	if id != "" {
		idClaims, err := verify.Verify(ctx, id, "id")
		if err != nil || idClaims["sub"] != accessClaims["sub"] {
			return events.APIGatewayV2CustomAuthorizerSimpleResponse{IsAuthorized: false}, nil
		}
		identityClaims = idClaims
	}
	value, _ := accessClaims["sub"].(string)
	email, _ := accessClaims["email"].(string)
	if fromID, ok := identityClaims["email"].(string); ok && fromID != "" {
		email = fromID
	}
	name, _ := identityClaims["name"].(string)
	picture, _ := identityClaims["picture"].(string)
	emailVerified, _ := identityClaims["email_verified"].(bool)
	return events.APIGatewayV2CustomAuthorizerSimpleResponse{IsAuthorized: true, Context: map[string]interface{}{"sub": value, "email": email, "name": name, "picture": picture, "email_verified": fmt.Sprint(emailVerified), "token_use": "access"}}, nil
}
