package effects

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/smithy-go"
)

// S3ObjectClient is the public type used by this package.
type S3ObjectClient interface {
	PutObject(context.Context, *s3.PutObjectInput, ...func(*s3.Options)) (*s3.PutObjectOutput, error)
	HeadObject(context.Context, *s3.HeadObjectInput, ...func(*s3.Options)) (*s3.HeadObjectOutput, error)
	GetObject(context.Context, *s3.GetObjectInput, ...func(*s3.Options)) (*s3.GetObjectOutput, error)
	DeleteObject(context.Context, *s3.DeleteObjectInput, ...func(*s3.Options)) (*s3.DeleteObjectOutput, error)
}

// ObjectMetadata is the public type used by this package.
type ObjectMetadata struct {
	ContentType string
	SizeBytes   int64
}

// S3ObjectStorage is the public type used by this package.
type S3ObjectStorage struct {
	client S3ObjectClient
	bucket string
}

// NewS3ObjectStorage constructs a new S3ObjectStorage.
func NewS3ObjectStorage(client S3ObjectClient, bucket string) *S3ObjectStorage {
	return &S3ObjectStorage{client: client, bucket: bucket}
}

// Head performs the corresponding operation for this package.
func (storage *S3ObjectStorage) Head(ctx context.Context, key string) (ObjectMetadata, bool, error) {
	output, err := storage.client.HeadObject(ctx, &s3.HeadObjectInput{Bucket: aws.String(storage.bucket), Key: aws.String(key)})
	if isMissingObject(err) {
		return ObjectMetadata{}, false, nil
	}
	if err != nil {
		return ObjectMetadata{}, false, fmt.Errorf("head S3 object: %w", err)
	}
	return ObjectMetadata{ContentType: aws.ToString(output.ContentType), SizeBytes: aws.ToInt64(output.ContentLength)}, true, nil
}

// Put stores an object with its content type in S3.
func (storage *S3ObjectStorage) Put(ctx context.Context, key string, content []byte, contentType string) error {
	_, err := storage.client.PutObject(ctx, &s3.PutObjectInput{Bucket: aws.String(storage.bucket), Key: aws.String(key),
		Body: bytes.NewReader(content), ContentLength: aws.Int64(int64(len(content))), ContentType: aws.String(contentType)})
	if err != nil {
		return fmt.Errorf("put S3 object: %w", err)
	}
	return nil
}

// Download returns object bytes, metadata, and false when the key is absent.
func (storage *S3ObjectStorage) Download(ctx context.Context, key string) ([]byte, string, int64, bool, error) {
	output, err := storage.client.GetObject(ctx, &s3.GetObjectInput{Bucket: aws.String(storage.bucket), Key: aws.String(key)})
	if isMissingObject(err) {
		return nil, "", 0, false, nil
	}
	if err != nil {
		return nil, "", 0, false, fmt.Errorf("download S3 object: %w", err)
	}
	content, readErr := io.ReadAll(output.Body)
	closeErr := output.Body.Close()
	if readErr != nil {
		return nil, "", 0, false, fmt.Errorf("read S3 object body: %w", readErr)
	}
	if closeErr != nil {
		return nil, "", 0, false, fmt.Errorf("close S3 object body: %w", closeErr)
	}
	return content, aws.ToString(output.ContentType), aws.ToInt64(output.ContentLength), true, nil
}

// Signature performs the corresponding operation for this package.
func (storage *S3ObjectStorage) Signature(ctx context.Context, key string) ([]byte, error) {
	output, err := storage.client.GetObject(ctx, &s3.GetObjectInput{
		Bucket: aws.String(storage.bucket), Key: aws.String(key), Range: aws.String("bytes=0-11"),
	})
	if err != nil {
		return nil, fmt.Errorf("read S3 object signature: %w", err)
	}
	data, err := io.ReadAll(io.LimitReader(output.Body, 12))
	if err != nil {
		if closeErr := output.Body.Close(); closeErr != nil {
			return nil, fmt.Errorf("read S3 object signature bytes: %w (close body: %v)", err, closeErr)
		}
		return nil, fmt.Errorf("read S3 object signature bytes: %w", err)
	}
	if err := output.Body.Close(); err != nil {
		return nil, fmt.Errorf("close S3 object signature body: %w", err)
	}
	return data, nil
}

// Delete performs the corresponding operation for this package.
func (storage *S3ObjectStorage) Delete(ctx context.Context, key string) error {
	if _, err := storage.client.DeleteObject(ctx, &s3.DeleteObjectInput{Bucket: aws.String(storage.bucket), Key: aws.String(key)}); err != nil {
		return fmt.Errorf("delete S3 object: %w", err)
	}
	return nil
}

func isMissingObject(err error) bool {
	if err == nil {
		return false
	}
	var apiError smithy.APIError
	if errors.As(err, &apiError) {
		return apiError.ErrorCode() == "NotFound" || apiError.ErrorCode() == "NoSuchKey"
	}
	return false
}
