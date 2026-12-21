package notifications

import "fmt"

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
