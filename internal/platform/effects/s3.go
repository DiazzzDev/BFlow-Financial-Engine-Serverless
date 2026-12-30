package effects

import (
	"context"
	"fmt"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	v4 "github.com/aws/aws-sdk-go-v2/aws/signer/v4"
	"github.com/aws/aws-sdk-go-v2/service/s3"
)

type s3Presigner interface {
	PresignPutObject(context.Context, *s3.PutObjectInput, ...func(*s3.PresignOptions)) (*v4.PresignedHTTPRequest, error)
	PresignGetObject(context.Context, *s3.GetObjectInput, ...func(*s3.PresignOptions)) (*v4.PresignedHTTPRequest, error)
}

// S3Adapter is the public type used by this package.
type S3Adapter struct {
	client s3Presigner
	bucket string
}

// NewS3Adapter constructs a new S3Adapter.
func NewS3Adapter(client s3Presigner, bucket string) *S3Adapter {
	return &S3Adapter{client: client, bucket: bucket}
}

// NewS3PresignClient creates a presigner using the repository's S3 endpoint configuration.
func NewS3PresignClient(configuration aws.Config) *s3.PresignClient {
	client := s3.NewFromConfig(configuration, func(options *s3.Options) {
		if configuration.Region == "us-east-1" {
			options.BaseEndpoint = aws.String("https://s3.amazonaws.com")
		}
	})
	return s3.NewPresignClient(client)
}

// PresignUpload performs the corresponding operation for this package.
func (adapter *S3Adapter) PresignUpload(ctx context.Context, key, contentType string, expiry time.Duration) (PresignedRequest, error) {
	request, err := adapter.client.PresignPutObject(ctx, &s3.PutObjectInput{
		Bucket: aws.String(adapter.bucket), Key: aws.String(key), ContentType: aws.String(contentType),
	}, func(options *s3.PresignOptions) { options.Expires = expiry })
	if err != nil {
		return PresignedRequest{}, fmt.Errorf("presign S3 upload: %w", err)
	}
	return PresignedRequest{URL: request.URL, Method: request.Method}, nil
}

// PresignDownload performs the corresponding operation for this package.
func (adapter *S3Adapter) PresignDownload(ctx context.Context, key string, expiry time.Duration) (PresignedRequest, error) {
	request, err := adapter.client.PresignGetObject(ctx, &s3.GetObjectInput{
		Bucket: aws.String(adapter.bucket), Key: aws.String(key),
	}, func(options *s3.PresignOptions) { options.Expires = expiry })
	if err != nil {
		return PresignedRequest{}, fmt.Errorf("presign S3 download: %w", err)
	}
	return PresignedRequest{URL: request.URL, Method: request.Method}, nil
}

// PresignDownloadAttachment returns a temporary S3 URL with attachment disposition.
func (adapter *S3Adapter) PresignDownloadAttachment(ctx context.Context, key, disposition string, expiry time.Duration) (PresignedRequest, error) {
	request, err := adapter.client.PresignGetObject(ctx, &s3.GetObjectInput{
		Bucket: aws.String(adapter.bucket), Key: aws.String(key), ResponseContentDisposition: aws.String(disposition),
	}, func(options *s3.PresignOptions) { options.Expires = expiry })
	if err != nil {
		return PresignedRequest{}, fmt.Errorf("presign S3 download attachment: %w", err)
	}
	return PresignedRequest{URL: request.URL, Method: request.Method}, nil
}
