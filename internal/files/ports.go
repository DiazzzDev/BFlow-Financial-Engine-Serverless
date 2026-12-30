package files

import (
	"context"
	"time"

	"github.com/diazzzdev/bflow-serverless/internal/idempotency"
)

// Repository persists file metadata and user references.
type Repository interface {
	ResolveActiveUser(context.Context, string) (string, error)
	CreatePending(context.Context, File) error
	CreatePendingInTransaction(context.Context, idempotency.Transaction, File) error
	CreateUploaded(context.Context, File) (File, error)
	FindForUser(context.Context, string, string) (File, error)
	MarkStatus(context.Context, string, string) (File, error)
}

// Presigner creates time-limited upload and download URLs.
type Presigner interface {
	PresignUpload(context.Context, string, string, time.Duration) (string, error)
	PresignDownload(context.Context, string, string, time.Duration) (string, error)
}

// ObjectStore reads and writes stored objects.
type ObjectStore interface {
	Put(context.Context, string, []byte, string) error
	Head(context.Context, string) (ObjectMetadata, bool, error)
	Signature(context.Context, string) ([]byte, error)
	Delete(context.Context, string) error
}

// ObjectMetadata describes the size and MIME type of an uploaded object.
type ObjectMetadata struct {
	ContentType string
	SizeBytes   int64
}

// Moderator checks uploaded content before it is made available.
type Moderator interface {
	Moderate(context.Context, string) error
}
