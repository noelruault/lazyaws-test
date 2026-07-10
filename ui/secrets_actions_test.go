package ui

import (
	"strings"
	"testing"
)

func TestParseSecretsRecoveryWindow(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		want    int64
		wantErr bool
	}{
		{name: "blank uses AWS default", input: "", want: 0},
		{name: "minimum", input: "7", want: 7},
		{name: "maximum", input: "30", want: 30},
		{name: "too low", input: "6", wantErr: true},
		{name: "too high", input: "31", wantErr: true},
		{name: "not a number", input: "soon", wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parseSecretsRecoveryWindow(tt.input)
			if tt.wantErr != (err != nil) {
				t.Fatalf("parseSecretsRecoveryWindow(%q) error = %v, wantErr %v", tt.input, err, tt.wantErr)
			}
			if !tt.wantErr && got != tt.want {
				t.Errorf("parseSecretsRecoveryWindow(%q) = %d, want %d", tt.input, got, tt.want)
			}
		})
	}
}

func TestSecretsDeletePrompt(t *testing.T) {
	if got := secretsDeletePrompt("db-password", 0); !strings.Contains(got, "db-password") || !strings.Contains(got, "30 days (AWS default)") {
		t.Errorf("secretsDeletePrompt(default) = %q", got)
	}
	if got := secretsDeletePrompt("db-password", 14); !strings.Contains(got, "14 days") {
		t.Errorf("secretsDeletePrompt(14) = %q", got)
	}
}
