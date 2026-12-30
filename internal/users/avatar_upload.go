package users

import (
	"bytes"
	"encoding/base64"
	"io"
	"mime"
	"mime/multipart"
	"net/textproto"
	"strings"

	"github.com/diazzzdev/bflow-serverless/internal/platform/apigw"
	"github.com/diazzzdev/bflow-serverless/internal/platform/httpx"
)

const avatarMultipartOverhead = 64 * 1024

func parseAvatarUpload(request apigw.Request, maxBytes int64) (string, string, []byte, error) {
	body, err := avatarBody(request, maxBytes)
	if err != nil {
		return "", "", nil, err
	}
	mediaType, params, err := mime.ParseMediaType(header(request.Headers, "content-type"))
	if err != nil || mediaType != "multipart/form-data" || params["boundary"] == "" {
		return "", "", nil, httpx.BadRequestError(ErrAvatarInvalid)
	}
	return avatarPart(multipart.NewReader(bytes.NewReader(body), params["boundary"]), maxBytes)
}

func avatarBody(request apigw.Request, maxBytes int64) ([]byte, error) {
	body := []byte(request.Body)
	if request.IsBase64Encoded {
		decoded, err := base64.StdEncoding.DecodeString(request.Body)
		if err != nil {
			return nil, httpx.BadRequestError(ErrAvatarInvalid)
		}
		body = decoded
	}
	if int64(len(body)) > maxBytes+avatarMultipartOverhead {
		return nil, httpx.ValidationFailure(ErrAvatarTooLarge.Error(), nil)
	}
	return body, nil
}

func avatarPart(reader *multipart.Reader, maxBytes int64) (string, string, []byte, error) {
	for {
		part, err := reader.NextPart()
		if err == io.EOF {
			return "", "", nil, httpx.ValidationFailure(ErrAvatarInvalid.Error(), nil)
		}
		if err != nil {
			return "", "", nil, httpx.BadRequestError(err)
		}
		if part.FormName() == "file" {
			return readAvatarPart(part, maxBytes)
		}
		_ = part.Close()
	}
}

func readAvatarPart(part *multipart.Part, maxBytes int64) (string, string, []byte, error) {
	content, err := io.ReadAll(io.LimitReader(part, maxBytes+1))
	if err != nil {
		return "", "", nil, httpx.BadRequestError(err)
	}
	if int64(len(content)) > maxBytes {
		return "", "", nil, httpx.ValidationFailure(ErrAvatarTooLarge.Error(), nil)
	}
	contentType, _, err := mime.ParseMediaType(part.Header.Get("Content-Type"))
	if err != nil {
		return "", "", nil, httpx.ValidationFailure(ErrAvatarInvalid.Error(), nil)
	}
	return part.FileName(), contentType, content, nil
}

func header(headers map[string]string, name string) string {
	for key, value := range headers {
		if strings.EqualFold(key, name) {
			return textproto.TrimString(value)
		}
	}
	return ""
}
