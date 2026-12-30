package transfers

import (
	"context"

	"github.com/diazzzdev/bflow-serverless/internal/platform/paging"
)

// TransferPage is one page of transfer history and its total row count.
type TransferPage struct {
	Items []TransferResponse
	Total int64
}

// ReadRepository lists transfers visible to a user.
type ReadRepository interface {
	List(context.Context, string, string, paging.Request) (TransferPage, error)
	Get(context.Context, string, string) (TransferResponse, error)
}

// ReadService resolves users and lists their transfer history.
type ReadService interface {
	ResolveUser(context.Context, string) (string, error)
	List(context.Context, string, string, paging.Request) (TransferPage, error)
	Get(context.Context, string, string) (TransferResponse, error)
}

// UserResolver maps an authenticated subject to its active user ID.
type UserResolver func(context.Context, string) (string, error)
