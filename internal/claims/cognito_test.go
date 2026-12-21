package claims

import "testing"

func TestFromJWTClaimsRequiresCognitoAccessToken(t *testing.T) {
	tests := []struct {
		name    string
		claims  map[string]string
		wantErr bool
	}{
		{
			name: "access token",
			claims: map[string]string{
				"sub":       "parity-user",
				"token_use": "access",
			},
		},
		{
			name: "id token",
			claims: map[string]string{
				"sub":       "parity-user",
				"token_use": "id",
			},
			wantErr: true,
		},
		{
			name: "missing token type",
			claims: map[string]string{
				"sub": "parity-user",
			},
			wantErr: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := FromJWTClaims(tt.claims)
			if (err != nil) != tt.wantErr {
				t.Fatalf("FromJWTClaims() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}
