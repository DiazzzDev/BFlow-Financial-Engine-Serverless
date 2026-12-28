package files

import "testing"

func TestValidateUploadAcceptsSupportedReceiptTypes(t *testing.T) {
	for _, test := range []UploadInput{
		{OriginalFilename: "receipt.jpg", ContentType: "image/jpeg", SizeBytes: 12},
		{OriginalFilename: "receipt.png", ContentType: "image/png", SizeBytes: 12},
		{OriginalFilename: "receipt.pdf", ContentType: "application/pdf", SizeBytes: 12},
	} {
		if _, _, err := validateUpload(test); err != nil {
			t.Errorf("validateUpload(%+v): %v", test, err)
		}
	}
}

func TestValidateUploadRejectsMismatchedAndUnsafeFiles(t *testing.T) {
	for _, test := range []UploadInput{
		{OriginalFilename: "receipt.jpg", ContentType: "application/pdf", SizeBytes: 12},
		{OriginalFilename: "../receipt.jpg", ContentType: "image/jpeg", SizeBytes: 12},
		{OriginalFilename: "receipt.exe", ContentType: "application/octet-stream", SizeBytes: 12},
		{OriginalFilename: "receipt.jpg", ContentType: "image/jpeg", SizeBytes: maxUploadBytes + 1},
	} {
		if _, _, err := validateUpload(test); err == nil {
			t.Errorf("validateUpload(%+v) unexpectedly succeeded", test)
		}
	}
}

func TestSignatureTypeRecognizesSupportedFormats(t *testing.T) {
	checks := []struct {
		data []byte
		want string
	}{
		{[]byte{0x89, 'P', 'N', 'G', 0x0d, 0x0a, 0x1a, 0x0a}, "image/png"},
		{[]byte{0xff, 0xd8, 0xff}, "image/jpeg"},
		{[]byte("%PDF-1"), "application/pdf"},
	}
	for _, check := range checks {
		if got := signatureType(check.data); got != check.want {
			t.Errorf("signatureType(%x) = %q, want %q", check.data, got, check.want)
		}
	}
}
