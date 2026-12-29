package files

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/diazzzdev/bflow-serverless/internal/platform/httpx"
	"github.com/diazzzdev/bflow-serverless/internal/platform/i18n"
)

// Download returns the monolith-compatible presigned attachment URL for an uploaded file.
func (service *Service) Download(ctx context.Context, userID, fileID, language string) (DownloadResponse, error) {
	file, err := service.repository.FindForUser(ctx, userID, fileID)
	if err != nil {
		if errors.Is(err, ErrFileAccessDenied) {
			return DownloadResponse{}, fileAccessDenied(language)
		}
		return DownloadResponse{}, err
	}
	if file.Status != "UPLOADED" {
		message, messageErr := i18n.Message("file.download.notAvailable", language)
		if messageErr != nil {
			return DownloadResponse{}, httpx.InternalError("resolve file download message", messageErr)
		}
		return DownloadResponse{}, httpx.NewAPIError(409, "CONFLICT", fmt.Sprintf(message, file.Status), nil)
	}
	disposition := `attachment; filename="` + safeFilename(file.OriginalFilename) + `"`
	url, err := service.presigner.PresignDownload(ctx, file.ObjectKey, disposition, service.urlTTL)
	if err != nil {
		return DownloadResponse{}, httpx.InternalError("presign stored file download", err)
	}
	return DownloadResponse{FileID: file.ID, DownloadURL: url, OriginalFilename: file.OriginalFilename,
		ContentType: file.ContentType, SizeBytes: file.SizeBytes, ExpiresAt: service.clock().UTC().Add(service.urlTTL)}, nil
}

func fileAccessDenied(language string) error {
	message, err := i18n.Message("file.accessDenied", language)
	if err != nil {
		return httpx.InternalError("resolve file access message", err)
	}
	return httpx.NewAPIError(403, "FILE_ACCESS_DENIED", message, ErrFileAccessDenied)
}

func safeFilename(filename string) string {
	if strings.TrimSpace(filename) == "" {
		return "download"
	}
	return strings.NewReplacer("\"", "_", "\r", "_", "\n", "_").Replace(filename)
}
