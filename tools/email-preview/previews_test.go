package main

import "testing"

func TestPreviewRendersSevenMessagesWithoutExternalSender(t *testing.T) {
	previews, err := renderPreviews("es")
	if err != nil {
		t.Fatal(err)
	}
	if len(previews) != 7 {
		t.Fatalf("rendered %d previews, want 7", len(previews))
	}
	for _, item := range previews {
		wantLocale := "es"
		if item.name == "contact message (English support template)" {
			wantLocale = "en"
		}
		if item.locale != wantLocale || item.email.HTML == "" || item.email.To == "" || item.email.Subject == "" {
			t.Errorf("incomplete preview: %+v", item)
		}
	}
}

func TestPreviewRejectsUnsupportedLocale(t *testing.T) {
	if _, err := renderPreviews("fr"); err == nil {
		t.Fatal("unsupported locale was accepted")
	}
}
