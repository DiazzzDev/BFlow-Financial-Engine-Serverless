package effects

import (
	"context"
	"fmt"
	"strings"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/rekognition"
	"github.com/aws/aws-sdk-go-v2/service/rekognition/types"
)

// RekognitionClient is the public type used by this package.
type RekognitionClient interface {
	DetectModerationLabels(context.Context, *rekognition.DetectModerationLabelsInput, ...func(*rekognition.Options)) (*rekognition.DetectModerationLabelsOutput, error)
}

// RekognitionModerator is the public type used by this package.
type RekognitionModerator struct {
	client RekognitionClient
	bucket string
}

// NewRekognitionModerator constructs a new RekognitionModerator.
func NewRekognitionModerator(client RekognitionClient, bucket string) *RekognitionModerator {
	return &RekognitionModerator{client: client, bucket: bucket}
}

// Moderate performs the corresponding operation for this package.
func (moderator *RekognitionModerator) Moderate(ctx context.Context, key string) error {
	output, err := moderator.client.DetectModerationLabels(ctx, &rekognition.DetectModerationLabelsInput{
		Image:         &types.Image{S3Object: &types.S3Object{Bucket: aws.String(moderator.bucket), Name: aws.String(key)}},
		MinConfidence: aws.Float32(60),
	})
	if err != nil {
		return fmt.Errorf("scan receipt image moderation labels: %w", err)
	}
	for _, label := range output.ModerationLabels {
		if blockedModerationLabel(aws.ToString(label.Name)) || blockedModerationLabel(aws.ToString(label.ParentName)) {
			return fmt.Errorf("uploaded image did not pass moderation")
		}
	}
	return nil
}

// ValidateFilename checks that the picture filename extension matches its media type.
func (moderator *RekognitionModerator) ValidateFilename(filename, contentType string) error {
	extension := strings.ToLower(filename[strings.LastIndex(filename, ".")+1:])
	valid := (extension == "jpg" || extension == "jpeg") && contentType == "image/jpeg" || extension == "png" && contentType == "image/png"
	if filename == "" || !valid {
		return fmt.Errorf("profile picture filename extension does not match content type")
	}
	return nil
}

// ModerateBytes rejects picture bytes containing a blocked moderation label.
func (moderator *RekognitionModerator) ModerateBytes(ctx context.Context, content []byte, _ string) error {
	output, err := moderator.client.DetectModerationLabels(ctx, &rekognition.DetectModerationLabelsInput{
		Image: &types.Image{Bytes: content}, MinConfidence: aws.Float32(60),
	})
	if err != nil {
		return fmt.Errorf("scan profile picture moderation labels: %w", err)
	}
	for _, label := range output.ModerationLabels {
		if blockedModerationLabel(aws.ToString(label.Name)) || blockedModerationLabel(aws.ToString(label.ParentName)) {
			return fmt.Errorf("profile picture did not pass moderation")
		}
	}
	return nil
}

func blockedModerationLabel(value string) bool {
	switch strings.ToLower(value) {
	case "explicit nudity", "suggestive", "violence", "visually disturbing", "rude gestures":
		return true
	default:
		return false
	}
}
