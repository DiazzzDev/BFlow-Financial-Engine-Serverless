package httpx

import (
	"errors"
	"fmt"

	"github.com/aws/aws-lambda-go/events"
)

var ErrUnmapped = errors.New("HTTP error is not a typed API error")

type APIError struct {
	statusCode int
	code       string
	message    string
	cause      error
}

func NewAPIError(statusCode int, code, message string, cause error) *APIError {
	return &APIError{statusCode: statusCode, code: code, message: message, cause: cause}
}

func (err *APIError) Error() string {
	if err.cause == nil {
		return err.message
	}
	return fmt.Sprintf("%s: %v", err.message, err.cause)
}

func (err *APIError) Unwrap() error {
	return err.cause
}

func ErrorResponse(err error, path string) (events.APIGatewayV2HTTPResponse, error) {
	var apiError *APIError
	if !errors.As(err, &apiError) || apiError == nil {
		return events.APIGatewayV2HTTPResponse{}, ErrUnmapped
	}
	response, err := JSON(apiError.statusCode, Failure(apiError.message, path, apiError.code))
	if err != nil {
		return events.APIGatewayV2HTTPResponse{}, fmt.Errorf("marshal typed HTTP error response: %w", err)
	}
	return response, nil
}
