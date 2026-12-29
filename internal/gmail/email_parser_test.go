package gmail

import "testing"

func TestParseEmailTransactionMatchesSupportedFormats(t *testing.T) {
	tests := []struct {
		name, body, kind, title, amount, date string
	}{
		{"Spanish purchase", `<p>Compra aprobada</p><p>Comercio: Café Unión</p><p>Total: $12,34</p><p>Fecha: 4/2/2026</p>`, "EXPENSE", "Café Unión", "12.34", "2026-02-04"},
		{"English deposit", `Payment received. Merchant: Acme; Amount USD 1,234.56; Date: 12/31/2025`, "INCOME", "Acme Amount USD 1,234.56 Date: 12/31/2025", "1234.56", ""},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			parsed := ParseEmailTransaction(test.body)
			if parsed == nil || parsed.Type != test.kind || parsed.Title != test.title || parsed.Amount != test.amount {
				t.Fatalf("parsed = %#v", parsed)
			}
			if test.date == "" && parsed.Date != nil || test.date != "" && (parsed.Date == nil || *parsed.Date != test.date) {
				t.Fatalf("parsed date = %v, want %q", parsed.Date, test.date)
			}
		})
	}
	if got := ParseEmailTransaction("Your receipt total is USD 18.00"); got != nil {
		t.Fatalf("non-transaction email parsed as %#v", got)
	}
}

func TestValidateAttachmentRequiresMatchingFileSignature(t *testing.T) {
	cases := []struct {
		mime, body, extension string
		valid                 bool
	}{
		{"application/pdf", "%PDF-1.7", ".pdf", true},
		{"image/jpeg", "\xff\xd8\xff\x00", ".jpg", true},
		{"image/png", "\x89PNG\r\n\x1a\n", ".png", true},
		{"application/pdf", "not a pdf", "", false},
	}
	for _, test := range cases {
		extension, valid := validateAttachment(test.mime, []byte(test.body))
		if extension != test.extension || valid != test.valid {
			t.Fatalf("validateAttachment(%q) = (%q, %v)", test.mime, extension, valid)
		}
	}
}
