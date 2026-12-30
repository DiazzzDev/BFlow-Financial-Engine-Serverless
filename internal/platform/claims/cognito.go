package claims

import (
	"fmt"

	"github.com/aws/aws-lambda-go/events"
)

// Cognito contains identity and profile claims extracted from an access token.
type Cognito struct {
	Subject string
	Email   string
	Raw     map[string]string
}

// FromHTTPAPI extracts the Cognito identity from an API Gateway request.
func FromHTTPAPI(request events.APIGatewayV2HTTPRequest) (Cognito, error) {
	authorizer := request.RequestContext.Authorizer
	if authorizer == nil {
		return Cognito{}, fmt.Errorf("Cognito JWT authorizer context is missing")
	}
	if authorizer.JWT != nil {
		return FromJWTClaims(authorizer.JWT.Claims)
	}
	if authorizer.Lambda != nil {
		values := make(map[string]string, len(authorizer.Lambda))
		for key, raw := range authorizer.Lambda {
			if value, ok := raw.(string); ok {
				values[key] = value
			}
		}
		return FromJWTClaims(values)
	}
	return Cognito{}, fmt.Errorf("Cognito authorizer context is missing")
}

// FromJWTClaims extracts the Cognito identity from validated JWT claims.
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
