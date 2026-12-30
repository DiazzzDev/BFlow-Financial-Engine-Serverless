package files

import "time"

// UploadInput describes the requested presigned upload.
type UploadInput struct {
	OriginalFilename string `json:"originalFilename"`
	ContentType      string `json:"contentType"`
	SizeBytes        int64  `json:"sizeBytes"`
}

// UploadResponse contains the upload URL and its object metadata.
type UploadResponse struct {
	FileID          string            `json:"fileId"`
	UploadURL       string            `json:"uploadUrl"`
	ObjectKey       string            `json:"objectKey"`
	ExpiresAt       time.Time         `json:"expiresAt"`
	RequiredHeaders map[string]string `json:"requiredHeaders"`
}

// DownloadResponse describes the temporary attachment URL returned to a file owner.
type DownloadResponse struct {
	FileID           string    `json:"fileId"`
	DownloadURL      string    `json:"downloadUrl"`
	OriginalFilename string    `json:"originalFilename"`
	ContentType      string    `json:"contentType"`
	SizeBytes        int64     `json:"sizeBytes"`
	ExpiresAt        time.Time `json:"expiresAt"`
}

// File is the persisted metadata for a stored object.
type File struct {
	ID               string
	UserID           string
	ObjectKey        string
	OriginalFilename string
	ContentType      string
	SizeBytes        int64
	Status           string
	CreatedAt        time.Time
}

// Response is the public representation of a stored file.
type Response struct {
	ID               string    `json:"id"`
	ObjectKey        string    `json:"objectKey"`
	OriginalFilename string    `json:"originalFilename"`
	ContentType      string    `json:"contentType"`
	SizeBytes        int64     `json:"sizeBytes"`
	Status           string    `json:"status"`
	CreatedAt        time.Time `json:"createdAt"`
}

func response(file File) Response {
	return Response{ID: file.ID, ObjectKey: file.ObjectKey, OriginalFilename: file.OriginalFilename,
		ContentType: file.ContentType, SizeBytes: file.SizeBytes, Status: file.Status, CreatedAt: file.CreatedAt}
}
