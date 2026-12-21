package notifications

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

func mapError(err error, fallback string) error {
	var repositoryErr *repositoryError
	if errors.As(err, &repositoryErr) {
		return httpx.InternalError(repositoryErr.operation, err)
	}
	if errors.Is(err, httpx.ErrUserNotFound) || errors.Is(err, httpx.ErrAccountNotActive) {
		return err
	}
	return httpx.InternalError(fallback, err)
}
