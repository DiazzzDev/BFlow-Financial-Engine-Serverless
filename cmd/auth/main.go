package main

import (
	"os"
	"strings"

	"github.com/aws/aws-lambda-go/lambda"
	"github.com/diazzzdev/bflow-serverless/internal/session"
)

func main() {
	handler := session.New(session.Config{
		CognitoDomain: os.Getenv("COGNITO_DOMAIN"), ClientID: os.Getenv("COGNITO_WEB_CLIENT_ID"),
		RedirectURI: os.Getenv("COGNITO_REDIRECT_URI"), AllowedOrigins: strings.Split(os.Getenv("ALLOWED_ORIGINS"), ","),
	})
	lambda.Start(handler.Handle)
}
