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

func TestParseSecretsRotationDays(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		want    int32
		wantErr bool
	}{
		{name: "minimum", input: "1", want: 1},
		{name: "maximum", input: "1000", want: 1000},
		{name: "too low", input: "0", wantErr: true},
		{name: "too high", input: "1001", wantErr: true},
		{name: "blank", input: "", wantErr: true},
		{name: "not a number", input: "often", wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parseSecretsRotationDays(tt.input)
			if tt.wantErr != (err != nil) {
				t.Fatalf("parseSecretsRotationDays(%q) error = %v, wantErr %v", tt.input, err, tt.wantErr)
			}
			if !tt.wantErr && got != tt.want {
				t.Errorf("parseSecretsRotationDays(%q) = %d, want %d", tt.input, got, tt.want)
			}
		})
	}
}

func TestParseSecretsRegionList(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		want    []string
		wantErr bool
	}{
		{name: "single", input: "us-west-2", want: []string{"us-west-2"}},
		{name: "comma-separated with spaces", input: "us-west-2, eu-west-1 ,ap-southeast-1", want: []string{"us-west-2", "eu-west-1", "ap-southeast-1"}},
		{name: "blank", input: "", wantErr: true},
		{name: "only commas", input: " , ,", wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parseSecretsRegionList(tt.input)
			if tt.wantErr != (err != nil) {
				t.Fatalf("parseSecretsRegionList(%q) error = %v, wantErr %v", tt.input, err, tt.wantErr)
			}
			if tt.wantErr {
				return
			}
			if strings.Join(got, ",") != strings.Join(tt.want, ",") {
				t.Errorf("parseSecretsRegionList(%q) = %v, want %v", tt.input, got, tt.want)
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
