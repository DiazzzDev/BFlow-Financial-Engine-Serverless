package pg

import "testing"

func TestRequireTLSRejectsPlaintextOrMissingMode(t *testing.T) {
	tests := []struct {
		name string
		url  string
		want bool
	}{
		{name: "TLS required", url: "postgresql://user:pass@db.example:5432/postgres?sslmode=require", want: true},
		{name: "certificate verified", url: "postgres://user:pass@db.example/postgres?sslmode=verify-full", want: true},
		{name: "TLS disabled", url: "postgres://user:pass@db.example/postgres?sslmode=disable"},
		{name: "TLS unspecified", url: "postgres://user:pass@db.example/postgres"},
		{name: "non-Postgres URL", url: "https://db.example"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			err := requireTLS(test.url)
			if (err == nil) != test.want {
				t.Fatalf("requireTLS() error = %v, want success %v", err, test.want)
			}
		})
	}
}
