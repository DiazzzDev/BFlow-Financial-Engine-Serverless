package files

import (
	"context"
	"time"
)

type Repository interface {
	ResolveActiveUser(context.Context, string) (string, error)
	CreatePending(context.Context, File) error
	FindForUser(context.Context, string, string) (File, error)
	MarkStatus(context.Context, string, string) (File, error)
}

type Presigner interface {
	PresignUpload(context.Context, string, string, time.Duration) (string, error)
}

type ObjectStore interface {
	Head(context.Context, string) (ObjectMetadata, bool, error)
	Signature(context.Context, string) ([]byte, error)
	Delete(context.Context, string) error
}

type ObjectMetadata struct {
	ContentType string
	SizeBytes   int64
}

type Moderator interface {
	Moderate(context.Context, string) error
}
