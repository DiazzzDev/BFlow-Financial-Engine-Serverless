package files

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"time"
	"unicode"

	"github.com/diazzzdev/bflow-serverless/internal/idempotency"
	"github.com/diazzzdev/bflow-serverless/internal/platform/httpx"
)

const maxUploadBytes = int64(10 << 20)

var allowedTypes = map[string]string{".jpg": "image/jpeg", ".jpeg": "image/jpeg", ".png": "image/png", ".pdf": "application/pdf"}

// Service coordinates file metadata, object storage, and upload moderation.
type Service struct {
	repository Repository
	presigner  Presigner
	storage    ObjectStore
	moderator  Moderator
	urlTTL     time.Duration
	clock      func() time.Time
}

// NewService constructs the file service with its storage adapters.
func NewService(repository Repository, presigner Presigner, storage ObjectStore, moderator Moderator, urlTTL time.Duration) *Service {
	return &Service{repository: repository, presigner: presigner, storage: storage, moderator: moderator, urlTTL: urlTTL, clock: time.Now}
}

// ResolveUser maps an authenticated subject to the local file owner.
func (service *Service) ResolveUser(ctx context.Context, subject string) (string, error) {
	userID, err := service.repository.ResolveActiveUser(ctx, subject)
	if err != nil {
		return "", fmt.Errorf("resolve file owner: %w", err)
	}
	return userID, nil
}

// Presign validates an upload request and creates its signed upload URL.
func (service *Service) Presign(ctx context.Context, userID string, input UploadInput) (UploadResponse, error) {
	return service.presign(ctx, userID, input, func(ctx context.Context, file File) error {
		return service.repository.CreatePending(ctx, file)
	})
}

// PresignInTransaction creates a pending upload within an idempotency transaction.
func (service *Service) PresignInTransaction(ctx context.Context, tx idempotency.Transaction, userID string, input UploadInput) (UploadResponse, error) {
	return service.presign(ctx, userID, input, func(ctx context.Context, file File) error {
		return service.repository.CreatePendingInTransaction(ctx, tx, file)
	})
}

func (service *Service) presign(ctx context.Context, userID string, input UploadInput, createPending func(context.Context, File) error) (UploadResponse, error) {
	contentType, extension, err := validateUpload(input)
	if err != nil {
		return UploadResponse{}, err
	}
	fileID, err := newUUID()
	if err != nil {
		return UploadResponse{}, fmt.Errorf("generate stored file id: %w", err)
	}
	keyID, err := newUUID()
	if err != nil {
		return UploadResponse{}, fmt.Errorf("generate S3 object key: %w", err)
	}
	objectKey := "users/" + userID + "/" + keyID + extension
	file := File{ID: fileID, UserID: userID, ObjectKey: objectKey, OriginalFilename: input.OriginalFilename,
		ContentType: contentType, SizeBytes: input.SizeBytes, Status: "PENDING", CreatedAt: service.clock().UTC()}
	if err := createPending(ctx, file); err != nil {
		return UploadResponse{}, fmt.Errorf("create pending stored file: %w", err)
	}
	url, err := service.presigner.PresignUpload(ctx, objectKey, contentType, service.urlTTL)
	if err != nil {
		return UploadResponse{}, fmt.Errorf("presign stored file upload: %w", err)
	}
	return UploadResponse{FileID: file.ID, UploadURL: url, ObjectKey: objectKey,
		ExpiresAt: service.clock().UTC().Add(service.urlTTL), RequiredHeaders: map[string]string{"Content-Type": contentType}}, nil
}

// UploadDirect stores an already-complete file and marks it uploaded in the repository.
func (service *Service) UploadDirect(ctx context.Context, userID, filename, contentType string, content []byte) (File, error) {
	input := UploadInput{OriginalFilename: filename, ContentType: contentType, SizeBytes: int64(len(content))}
	if err := validateDirectUpload(input); err != nil {
		return File{}, err
	}
	if !strings.EqualFold(signatureType(content), input.ContentType) {
		return File{}, httpx.NewAPIError(400, "INVALID_FILE", "File content does not match its declared type.", nil)
	}
	fileID, err := newUUID()
	if err != nil {
		return File{}, fmt.Errorf("generate stored file id: %w", err)
	}
	keyID, err := newUUID()
	if err != nil {
		return File{}, fmt.Errorf("generate S3 object key: %w", err)
	}
	file := File{ID: fileID, UserID: userID, ObjectKey: "users/" + userID + "/" + keyID + strings.ToLower(filepath.Ext(filename)),
		OriginalFilename: filename, ContentType: contentType, SizeBytes: int64(len(content)), Status: "UPLOADED", CreatedAt: service.clock().UTC()}
	if err := service.storage.Put(ctx, file.ObjectKey, content, contentType); err != nil {
		return File{}, fmt.Errorf("upload direct receipt file: %w", err)
	}
	if contentType != "application/pdf" {
		if err := service.moderator.Moderate(ctx, file.ObjectKey); err != nil {
			return File{}, service.cleanupDirectUpload(ctx, file.ObjectKey, httpx.NewAPIError(400, "INVALID_FILE", "Uploaded image did not pass moderation.", err))
		}
	}
	created, err := service.repository.CreateUploaded(ctx, file)
	if err != nil {
		return File{}, service.cleanupDirectUpload(ctx, file.ObjectKey, err)
	}
	return created, nil
}

func (service *Service) cleanupDirectUpload(ctx context.Context, key string, original error) error {
	if err := service.storage.Delete(ctx, key); err != nil {
		return fmt.Errorf("%w (failed to remove rejected direct upload: %v)", original, err)
	}
	return original
}

func validateDirectUpload(input UploadInput) error {
	if strings.TrimSpace(input.OriginalFilename) == "" || strings.TrimSpace(input.ContentType) == "" || input.SizeBytes <= 0 || input.SizeBytes > maxUploadBytes {
		return httpx.NewAPIError(400, "INVALID_FILE", "File name, supported content type and size from 1 byte to 10 MiB are required.", nil)
	}
	extension := strings.ToLower(filepath.Ext(input.OriginalFilename))
	if expectedType := allowedTypes[extension]; expectedType == "" || !strings.EqualFold(expectedType, input.ContentType) {
		return httpx.NewAPIError(400, "INVALID_FILE", "File extension and content type are not supported.", nil)
	}
	return nil
}

// Complete validates the stored object before marking an upload complete.
func (service *Service) Complete(ctx context.Context, userID, fileID, language string) (Response, error) {
	file, err := service.repository.FindForUser(ctx, userID, fileID)
	if err != nil {
		if errors.Is(err, ErrFileAccessDenied) {
			return Response{}, fileAccessDenied(language)
		}
		return Response{}, err
	}
	if file.Status == "UPLOADED" {
		return response(file), nil
	}
	if file.Status != "PENDING" {
		return Response{}, httpx.NewAPIError(409, "CONFLICT", "File upload is no longer pending.", nil)
	}
	if err := service.verifyUploadMetadata(ctx, file); err != nil {
		return Response{}, err
	}
	if err := service.verifyUploadContent(ctx, file); err != nil {
		return Response{}, err
	}
	updated, err := service.repository.MarkStatus(ctx, file.ID, "UPLOADED")
	if err != nil {
		return Response{}, fmt.Errorf("mark stored file uploaded: %w", err)
	}
	return response(updated), nil
}

func (service *Service) verifyUploadMetadata(ctx context.Context, file File) error {
	metadata, found, err := service.storage.Head(ctx, file.ObjectKey)
	if err != nil {
		return fmt.Errorf("verify uploaded file in S3: %w", err)
	}
	if !found {
		_, markErr := service.repository.MarkStatus(ctx, file.ID, "FAILED")
		if markErr != nil {
			return fmt.Errorf("mark missing file upload failed: %w", markErr)
		}
		return httpx.NewAPIError(404, "RESOURCE_NOT_FOUND", "Uploaded file was not found in storage.", nil)
	}
	if metadata.SizeBytes != file.SizeBytes || metadata.ContentType != file.ContentType || metadata.SizeBytes <= 0 || metadata.SizeBytes > maxUploadBytes {
		_, err := service.rejectObject(ctx, file, "Uploaded file metadata does not match the request.")
		return err
	}
	return nil
}

func (service *Service) verifyUploadContent(ctx context.Context, file File) error {
	signature, err := service.storage.Signature(ctx, file.ObjectKey)
	if err != nil {
		return fmt.Errorf("read uploaded file signature: %w", err)
	}
	actualType := signatureType(signature)
	if actualType == "" || actualType != file.ContentType {
		_, err := service.rejectObject(ctx, file, "Uploaded file content does not match its declared type.")
		return err
	}
	if actualType != "application/pdf" {
		if err := service.moderator.Moderate(ctx, file.ObjectKey); err != nil {
			_, rejectErr := service.rejectObject(ctx, file, "Uploaded image did not pass moderation.")
			return rejectErr
		}
	}
	return nil
}

func (service *Service) rejectObject(ctx context.Context, file File, message string) (Response, error) {
	if _, err := service.repository.MarkStatus(ctx, file.ID, "FAILED"); err != nil {
		return Response{}, fmt.Errorf("mark invalid stored file failed: %w", err)
	}
	if err := service.storage.Delete(ctx, file.ObjectKey); err != nil {
		return Response{}, fmt.Errorf("delete rejected upload after %s: %w", message, err)
	}
	return Response{}, httpx.NewAPIError(400, "INVALID_FILE", message, nil)
}

func validateUpload(input UploadInput) (string, string, error) {
	if strings.TrimSpace(input.OriginalFilename) == "" || strings.TrimSpace(input.ContentType) == "" || input.SizeBytes <= 0 || input.SizeBytes > maxUploadBytes {
		return "", "", httpx.NewAPIError(400, "INVALID_FILE", "File name, supported content type and size from 1 byte to 10 MiB are required.", nil)
	}
	extension := strings.ToLower(filepath.Ext(input.OriginalFilename))
	expectedType := allowedTypes[extension]
	if expectedType == "" || !strings.EqualFold(expectedType, input.ContentType) || hasUnsafeFilename(input.OriginalFilename) {
		return "", "", httpx.NewAPIError(400, "INVALID_FILE", "File extension and content type are not supported.", nil)
	}
	return expectedType, extension, nil
}

func hasUnsafeFilename(filename string) bool {
	for _, character := range filename {
		if unicode.IsControl(character) || character == '/' || character == '\\' {
			return true
		}
	}
	return false
}

//nolint:gocyclo // Signature sniffing checks the supported file formats without decoding file contents.
func signatureType(signature []byte) string {
	if len(signature) >= 8 && signature[0] == 0x89 && string(signature[1:4]) == "PNG" && signature[4] == 0x0d && signature[5] == 0x0a && signature[6] == 0x1a && signature[7] == 0x0a {
		return "image/png"
	}
	if len(signature) >= 3 && signature[0] == 0xff && signature[1] == 0xd8 && signature[2] == 0xff {
		return "image/jpeg"
	}
	if len(signature) >= 5 && string(signature[:5]) == "%PDF-" {
		return "application/pdf"
	}
	return ""
}

func newUUID() (string, error) {
	var value [16]byte
	if _, err := rand.Read(value[:]); err != nil {
		return "", err
	}
	value[6] = value[6]&0x0f | 0x40
	value[8] = value[8]&0x3f | 0x80
	encoded := make([]byte, 32)
	hex.Encode(encoded, value[:])
	return string(encoded[:8]) + "-" + string(encoded[8:12]) + "-" + string(encoded[12:16]) + "-" + string(encoded[16:20]) + "-" + string(encoded[20:]), nil
}
