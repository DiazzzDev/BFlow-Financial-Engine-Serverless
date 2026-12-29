package transactions

import (
	"bytes"
	"encoding/base64"
	"io"
	"mime"
	"mime/multipart"
	"net/http"

	"github.com/diazzzdev/bflow-serverless/internal/platform/apigw"
	"github.com/diazzzdev/bflow-serverless/internal/platform/httpx"
)

func decodeCSVUpload(request apigw.Request) (string, []byte, error) {
	body, err := csvRequestBody(request)
	if err != nil {
		return "", nil, err
	}
	form, err := csvMultipartForm(request, body)
	if err != nil {
		return "", nil, err
	}
	defer func() { _ = form.RemoveAll() }()
	part, err := csvFilePart(form)
	if err != nil {
		return "", nil, err
	}
	content, err := readCSVFile(part)
	if err != nil {
		return "", nil, err
	}
	walletID, err := csvUploadWallet(request, form)
	if err != nil {
		return "", nil, err
	}
	return walletID, content, nil
}

func csvRequestBody(request apigw.Request) ([]byte, error) {
	body := []byte(request.Body)
	if request.IsBase64Encoded {
		decoded, err := base64.StdEncoding.DecodeString(request.Body)
		if err != nil {
			return nil, httpx.NewAPIError(400, "BAD_REQUEST", "Multipart CSV request body is invalid.", err)
		}
		body = decoded
	}
	if len(body) > csvMaxFileBytes+(1<<20) {
		return nil, httpx.NewAPIError(400, "BAD_REQUEST", "CSV file exceeds the maximum allowed size of 2MB", nil)
	}
	return body, nil
}

func csvMultipartForm(request apigw.Request, body []byte) (*multipart.Form, error) {
	contentType := ""
	for key, value := range request.Headers {
		if http.CanonicalHeaderKey(key) == "Content-Type" {
			contentType = value
		}
	}
	mediaType, parameters, err := mime.ParseMediaType(contentType)
	if err != nil || mediaType != "multipart/form-data" || parameters["boundary"] == "" {
		return nil, httpx.NewAPIError(415, "UNSUPPORTED_MEDIA_TYPE", "Content-Type must be multipart/form-data.", err)
	}
	form, err := multipart.NewReader(bytes.NewReader(body), parameters["boundary"]).ReadForm(1 << 20)
	if err != nil {
		return nil, httpx.NewAPIError(400, "BAD_REQUEST", "CSV multipart request is malformed.", err)
	}
	return form, nil
}

func csvFilePart(form *multipart.Form) (*multipart.FileHeader, error) {
	fileParts := form.File["file"]
	if len(fileParts) == 0 {
		return nil, httpx.NewAPIError(400, "BAD_REQUEST", "CSV file is required", nil)
	}
	part := fileParts[0]
	if part.Size > csvMaxFileBytes {
		return nil, httpx.NewAPIError(400, "BAD_REQUEST", "CSV file exceeds the maximum allowed size of 2MB", nil)
	}
	return part, nil
}

func readCSVFile(part *multipart.FileHeader) ([]byte, error) {
	file, err := part.Open()
	if err != nil {
		return nil, httpx.NewAPIError(400, "BAD_REQUEST", "Unable to read CSV file: "+err.Error(), err)
	}
	content, readErr := io.ReadAll(io.LimitReader(file, csvMaxFileBytes+1))
	closeErr := file.Close()
	if readErr != nil {
		return nil, httpx.NewAPIError(400, "BAD_REQUEST", "Unable to read CSV file: "+readErr.Error(), readErr)
	}
	if closeErr != nil {
		return nil, httpx.InternalError("close CSV upload", closeErr)
	}
	if len(content) > csvMaxFileBytes {
		return nil, httpx.NewAPIError(400, "BAD_REQUEST", "CSV file exceeds the maximum allowed size of 2MB", nil)
	}
	return content, nil
}

func csvUploadWallet(request apigw.Request, form *multipart.Form) (string, error) {
	query, err := request.QueryValues()
	if err != nil {
		return "", httpx.NewAPIError(400, "BAD_REQUEST", "CSV request query is invalid.", err)
	}
	if value := query.Get("walletId"); value != "" {
		return value, nil
	}
	if values := form.Value["walletId"]; len(values) > 0 {
		return values[0], nil
	}
	return "", httpx.NewAPIError(400, "BAD_REQUEST", "walletId is required", nil)
}
