package response

import (
	"github.com/aws/aws-lambda-go/events"
	"github.com/diazzzdev/bflow-serverless/internal/platform/httpx"
)

type Envelope = httpx.Envelope

func Success(message string, data any, path string) Envelope {
	return httpx.Success(message, data, path)
}

func Error(message, path, code string) Envelope {
	return httpx.Failure(message, path, code)
}

func JSON(status int, value any) (events.APIGatewayV2HTTPResponse, error) {
	return httpx.JSON(status, value)
}

func Marshal(value any) ([]byte, error) {
	return httpx.Marshal(value)
}
