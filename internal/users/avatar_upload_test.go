package users

import (
	"bytes"
	"encoding/base64"
	"mime/multipart"
	"net/textproto"
	"testing"

	"github.com/diazzzdev/bflow-serverless/internal/platform/apigw"
)

func TestParseAvatarUploadFromBase64MultipartBody(t *testing.T) {
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	part, err := writer.CreatePart(textproto.MIMEHeader{
		"Content-Disposition": {`form-data; name="file"; filename="avatar.png"`},
		"Content-Type":        {"image/png"},
	})
	if err != nil {
		t.Fatal(err)
	}
	want := []byte("\x89PNG\r\n\x1a\n")
	if _, err := part.Write(want); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	request := apigw.Request{Body: base64.StdEncoding.EncodeToString(body.Bytes()), IsBase64Encoded: true,
		Headers: map[string]string{"Content-Type": writer.FormDataContentType()}}
	filename, contentType, content, err := parseAvatarUpload(request, 1024)
	if err != nil || filename != "avatar.png" || contentType != "image/png" || !bytes.Equal(content, want) {
		t.Fatalf("parsed file=%q type=%q content=%x err=%v", filename, contentType, content, err)
	}
}
