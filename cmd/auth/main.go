package main

import (
	"context"
	"log"
	"os"
	"strings"
	"time"

	"github.com/aws/aws-lambda-go/lambda"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/cognitoidentityprovider"
	"github.com/diazzzdev/bflow-serverless/internal/authn"
	"github.com/diazzzdev/bflow-serverless/internal/platform/effects"
	"github.com/diazzzdev/bflow-serverless/internal/session"
)

func main() {
	awsConfig, err := config.LoadDefaultConfig(context.Background())
	if err != nil {
		log.Fatalf("load AWS configuration: %v", err)
	}
	poolID := os.Getenv("COGNITO_USER_POOL_ID")
	client := cognitoidentityprovider.NewFromConfig(awsConfig)
	handler := session.New(session.Config{
		ClientID:           os.Getenv("COGNITO_WEB_CLIENT_ID"),
		AllowedOrigins:     strings.Split(os.Getenv("ALLOWED_ORIGINS"), ","),
		SecureCookies:      os.Getenv("SECURE_COOKIES") != "false",
		RefreshTokenMaxAge: 5 * 24 * time.Hour,
	}, session.Dependencies{
		Cognito:  effects.NewCognitoSessionAdapter(client),
		Verifier: authn.NewVerifier(awsConfig.Region, poolID, strings.Split(os.Getenv("COGNITO_CLIENT_IDS"), ",")),
		Password: effects.NewCognitoAdapter(client, poolID),
	})
	lambda.Start(handler.Handle)
}
