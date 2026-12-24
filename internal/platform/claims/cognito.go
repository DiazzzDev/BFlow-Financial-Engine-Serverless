package claims

import (
	"fmt"

	"github.com/aws/aws-lambda-go/events"
)

type Cognito struct {
	Subject string
	Email   string
	Raw     map[string]string
}

func FromHTTPAPI(request events.APIGatewayV2HTTPRequest) (Cognito, error) {
	authorizer := request.RequestContext.Authorizer
	if authorizer == nil || authorizer.JWT == nil {
		return Cognito{}, fmt.Errorf("Cognito JWT authorizer context is missing")
	}
	return FromJWTClaims(authorizer.JWT.Claims)
}

func FromJWTClaims(values map[string]string) (Cognito, error) {
	subject := values["sub"]
	if subject == "" {
		return Cognito{}, fmt.Errorf("Cognito JWT is missing the sub claim")
	}
	if values["token_use"] != "access" {
		return Cognito{}, fmt.Errorf("Cognito JWT must be an access token")
	}
	return Cognito{
		Subject: subject,
		Email:   values["email"],
		Raw:     values,
	}, nil
}
