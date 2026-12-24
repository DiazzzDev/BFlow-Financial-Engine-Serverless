package categories

import (
	"errors"
	"fmt"

	"github.com/diazzzdev/bflow-serverless/internal/platform/httpx"
)

type repositoryError struct {
	operation string
	cause     error
}

func (err *repositoryError) Error() string {
	return fmt.Sprintf("%s: %v", err.operation, err.cause)
}

func (err *repositoryError) Unwrap() error {
	return err.cause
}

func mapError(err error) error {
	var apiErr *httpx.APIError
	if errors.As(err, &apiErr) {
		return err
	}
	var repositoryErr *repositoryError
	if errors.As(err, &repositoryErr) {
		return httpx.InternalError(repositoryErr.operation, err)
	}
	return httpx.InternalError("categories request", err)
}
