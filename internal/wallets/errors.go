package wallets

import (
	"errors"
	"fmt"
)

var ErrWalletNotAccessible = errors.New("wallet is not accessible")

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

type invalidSortError struct {
	cause error
}

func (err *invalidSortError) Error() string {
	return err.cause.Error()
}

func (err *invalidSortError) Unwrap() error {
	return err.cause
}

type operationError struct {
	operation string
	cause     error
}

func (err *operationError) Error() string {
	return fmt.Sprintf("%s: %v", err.operation, err.cause)
}

func (err *operationError) Unwrap() error {
	return err.cause
}

type accessStage int

const (
	resolveUserStage accessStage = iota
	validateWalletStage
	checkWalletMembershipStage
)

type accessError struct {
	stage accessStage
	cause error
}

func (err *accessError) Error() string {
	return err.cause.Error()
}

func (err *accessError) Unwrap() error {
	return err.cause
}
