package i18n

import "testing"

func TestLanguageUsesPreferredSupportedLocale(t *testing.T) {
	tests := []struct {
		name    string
		headers map[string]string
		want    string
	}{
		{name: "English first", headers: map[string]string{"Accept-Language": "en-US,en;q=0.9,es;q=0.8"}, want: "en"},
		{name: "Spanish first", headers: map[string]string{"Accept-Language": "es,en;q=0.9"}, want: "es"},
		{name: "quality order", headers: map[string]string{"Accept-Language": "es;q=0.2,en-US;q=0.9"}, want: "en"},
		{name: "unsupported locale", headers: map[string]string{"Accept-Language": "fr-FR,fr;q=0.9"}, want: "es"},
		{name: "header casing", headers: map[string]string{"accept-language": "en"}, want: "en"},
		{name: "missing header", headers: map[string]string{}, want: "es"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := Language(test.headers); got != test.want {
				t.Fatalf("Language() = %q, want %q", got, test.want)
			}
		})
	}
}

func TestMessageResolvesCatalogAndReportsUnknownEntries(t *testing.T) {
	tests := []struct {
		key      string
		language string
		want     string
		wantErr  bool
	}{
		{key: "category.retrieved", language: "en", want: "Categories retrieved."},
		{key: "wallet.accessDenied", language: "en", want: "You don''t have access to this wallet."},
		{key: "budget.list.retrieved", language: "es", want: "Presupuestos obtenidos exitosamente."},
		{key: "unknown", language: "en", wantErr: true},
		{key: "category.retrieved", language: "fr", wantErr: true},
	}
	for _, test := range tests {
		t.Run(test.key+"/"+test.language, func(t *testing.T) {
			got, err := Message(test.key, test.language)
			if (err != nil) != test.wantErr {
				t.Fatalf("Message() error = %v, wantErr %v", err, test.wantErr)
			}
			if got != test.want {
				t.Fatalf("Message() = %q, want %q", got, test.want)
			}
		})
	}
}
