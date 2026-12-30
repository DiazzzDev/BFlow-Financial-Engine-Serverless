package httpx

import (
	"time"

	json "github.com/diazzzdev/bflow-serverless/internal/platform/jsonx"

	"github.com/aws/aws-lambda-go/events"
)

// Envelope is the standard JSON response shape used by HTTP handlers.
type Envelope struct {
	Success   bool      `json:"success"`
	Message   string    `json:"message"`
	Data      any       `json:"data,omitempty"`
	Timestamp time.Time `json:"timestamp"`
	Path      string    `json:"path"`
	Code      string    `json:"code,omitempty"`
	Errors    any       `json:"errors,omitempty"`
}

// Success constructs a successful response envelope.
func Success(message string, data any, path string) Envelope {
	return Envelope{Success: true, Message: message, Data: data, Timestamp: time.Now().UTC(), Path: path}
}

// Failure constructs a failed response envelope.
func Failure(message, path, code string) Envelope {
	return Envelope{Success: false, Message: message, Timestamp: time.Now().UTC(), Path: path, Code: code}
}

// JSON serializes a value into an API Gateway response.
func JSON(status int, value any) (events.APIGatewayV2HTTPResponse, error) {
	body, err := Marshal(value)
	if err != nil {
		return events.APIGatewayV2HTTPResponse{}, err
	}
	return events.APIGatewayV2HTTPResponse{
		StatusCode: status,
		Headers:    map[string]string{"content-type": "application/json"},
		Body:       string(body),
	}, nil
}

// Marshal encodes a value with the shared JSON compatibility rules.
func Marshal(value any) ([]byte, error) {
	return json.Marshal(value)
}
