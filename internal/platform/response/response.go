package response

import (
	"github.com/aws/aws-lambda-go/events"
	"github.com/diazzzdev/bflow-serverless/internal/platform/httpx"
)

// Envelope is the API response envelope re-exported for handlers.
type Envelope = httpx.Envelope

// Success constructs a successful API response envelope.
func Success(message string, data any, path string) Envelope {
	return httpx.Success(message, data, path)
}

// Error constructs a failed API response envelope.
func Error(message, path, code string) Envelope {
	return httpx.Failure(message, path, code)
}

// JSON serializes an API response with the standard HTTP headers.
func JSON(status int, value any) (events.APIGatewayV2HTTPResponse, error) {
	return httpx.JSON(status, value)
}

// Marshal encodes a value with the shared JSON compatibility rules.
func Marshal(value any) ([]byte, error) {
	return httpx.Marshal(value)
}
