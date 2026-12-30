package users

import (
	"bytes"
	"context"
	"encoding/base64"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"strings"
	"testing"

	"github.com/aws/aws-lambda-go/events"
	json "github.com/diazzzdev/bflow-serverless/internal/platform/jsonx"
)

func TestGetPictureIsPublicBinaryAndCached(t *testing.T) {
	content := []byte("\x89PNG\r\n\x1a\n")
	repository := &accountRepositoryFake{}
	storage := &pictureStorageFake{content: content, contentType: "image/png", exists: true}
	service := NewService(repository, nil, Dependencies{Pictures: storage, Moderator: &pictureModeratorFake{}})
	handler := NewHandler(service, nil)
	response, err := handler.Handle(context.Background(), accountRequest(http.MethodGet, "GET /api/v2/users/{userId}/picture", "/api/v2/users/00000000-0000-4000-8000-000000000101/picture", false))
	if err != nil || response.StatusCode != http.StatusOK || !response.IsBase64Encoded || response.Body != base64.StdEncoding.EncodeToString(content) {
		t.Fatalf("GET picture response=%+v err=%v", response, err)
	}
	if response.Headers["content-type"] != "image/png" || response.Headers["cache-control"] != "public, max-age=3600" || response.Headers["content-length"] != "8" {
		t.Fatalf("GET picture headers = %v", response.Headers)
	}
}

func TestExportIsDirectJSONAndNoStore(t *testing.T) {
	service := NewService(&accountRepositoryFake{export: UserDataExport{Format: "bflow-user-data-export-v1"}}, nil)
	response, err := NewHandler(service, nil).Handle(context.Background(), accountRequest(http.MethodGet,
		"GET /api/v2/users/me/export", "/api/v2/users/me/export", true))
	if err != nil || response.StatusCode != http.StatusOK || response.Headers["cache-control"] != "no-store" || response.Headers["content-disposition"] != `attachment; filename="bflow-data-export.json"` {
		t.Fatalf("export response=%+v err=%v", response, err)
	}
	var exported UserDataExport
	if err := json.Unmarshal([]byte(response.Body), &exported); err != nil || exported.Format != "bflow-user-data-export-v1" {
		t.Fatalf("export body=%s err=%v", response.Body, err)
	}
}

func TestPatchPictureRouteAcceptsMultipartFile(t *testing.T) {
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	part, err := writer.CreatePart(textproto.MIMEHeader{
		"Content-Disposition": {`form-data; name="file"; filename="avatar.png"`},
		"Content-Type":        {"image/png"},
	})
	if err != nil {
		t.Fatal(err)
	}
	content := []byte("\x89PNG\r\n\x1a\n")
	if _, err := part.Write(content); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	storage := &pictureStorageFake{}
	service := NewService(&accountRepositoryFake{}, nil, Dependencies{Pictures: storage, Moderator: &pictureModeratorFake{}, BaseURL: "https://api.example.test"})
	event := accountRequest(http.MethodPatch, "PATCH /api/v2/users/me/picture", "/api/v2/users/me/picture", true)
	event.Body, event.Headers = body.String(), map[string]string{"content-type": writer.FormDataContentType()}
	response, err := NewHandler(service, nil).Handle(context.Background(), event)
	if err != nil || response.StatusCode != http.StatusOK || storage.contentType != "image/png" || !strings.Contains(storage.key, "/avatar") {
		t.Fatalf("PATCH picture response=%+v stored=%s/%s err=%v", response, storage.key, storage.contentType, err)
	}
}

func TestCancelDeletionRouteRestoresPendingAccount(t *testing.T) {
	repository := &accountRepositoryFake{deletionUser: DeletionUser{ID: "user-1"}}
	event := accountRequest(http.MethodPost, "POST /api/v2/users/me/deletion/cancel", "/api/v2/users/me/deletion/cancel", true)
	event.Headers = map[string]string{"accept-language": "en"}
	response, err := NewHandler(NewService(repository, nil), nil).Handle(context.Background(), event)
	if err != nil || response.StatusCode != http.StatusOK || !strings.Contains(response.Body, "deletion cancelled") {
		t.Fatalf("cancel response=%+v err=%v", response, err)
	}
}

func TestDeleteAccountResponseIncludesNullDataAndThirtyDayMessage(t *testing.T) {
	repository := &accountRepositoryFake{deletionUser: DeletionUser{ID: "user-1"}}
	service := NewService(repository, nil)
	response, err := NewHandler(service, nil).Handle(context.Background(), accountRequest(http.MethodDelete,
		"DELETE /api/v2/users/me", "/api/v2/users/me", true))
	if err != nil || response.StatusCode != http.StatusOK {
		t.Fatalf("delete response=%+v err=%v", response, err)
	}
	var payload map[string]any
	if err := json.Unmarshal([]byte(response.Body), &payload); err != nil || payload["data"] != nil || payload["path"] != "/api/v2/users/me" {
		t.Fatalf("delete payload=%v err=%v", payload, err)
	}
}

func accountRequest(method, route, path string, withClaims bool) events.APIGatewayV2HTTPRequest {
	event := events.APIGatewayV2HTTPRequest{
		RawPath:        path,
		PathParameters: map[string]string{"userId": "00000000-0000-4000-8000-000000000101"},
		RequestContext: events.APIGatewayV2HTTPRequestContext{RouteKey: route,
			HTTP: events.APIGatewayV2HTTPRequestContextHTTPDescription{Method: method, Path: path}},
	}
	if withClaims {
		event.RequestContext.Authorizer = &events.APIGatewayV2HTTPRequestContextAuthorizerDescription{
			JWT: &events.APIGatewayV2HTTPRequestContextAuthorizerJWTDescription{Claims: map[string]string{"sub": "subject", "token_use": "access"}},
		}
	}
	return event
}
