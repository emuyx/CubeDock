package redact

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestSanitizeRedactsCredentialForms(t *testing.T) {
	cases := []struct {
		name  string
		input string
	}{
		{"unquoted access token", `auth failed: access_token=SECRET123`},
		{"quoted token", `{"token":"SECRET123"}`},
		{"refresh token", `{"refresh_token":"SECRET123"}`},
		{"otp token", `{"otp_token":"SECRET123"}`},
		{"password", `{"password":"SECRET123"}`},
		{"client secret", `{"client_secret":"SECRET123"}`},
		{"nested json", `{"sauth_json":"{\"access_token\":\"SECRET123\"}"}`},
		{"escaped json", `{\"token\":\"SECRET123\"}`},
		{"login token", `login_token: SECRET123`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := Sanitize(tc.input, "")
			if strings.Contains(got, "SECRET123") {
				t.Fatalf("secret survived redaction: %q", got)
			}
		})
	}
}

func TestSanitizeTextKeepsJSONValid(t *testing.T) {
	inputs := []string{
		`{"room_password": "SECRET123", "name": "ok"}`,
		`{"sauth_json":"{\"access_token\":\"SECRET123\"}","ok":true}`,
		`{"password":"SECRET123"}`,
	}
	for _, input := range inputs {
		got := SanitizeText(input)
		if strings.Contains(got, "SECRET123") {
			t.Fatalf("secret survived redaction: %q", got)
		}
		if !json.Valid([]byte(got)) {
			t.Fatalf("redaction broke JSON: %q -> %q", input, got)
		}
	}
}

func TestSanitizeKeepsNonCredentialFields(t *testing.T) {
	input := `{"token_set":false,"token_count":3}`
	if got := Sanitize(input, ""); got != input {
		t.Fatalf("non-credential fields changed: %q", got)
	}
}

func TestSanitizeReplacesExactToken(t *testing.T) {
	const token = "raw-session-value"
	got := Sanitize("upstream rejected "+token, token)
	if strings.Contains(got, token) {
		t.Fatalf("exact token survived: %q", got)
	}
}

func TestSanitizeClipsLongText(t *testing.T) {
	got := Sanitize(strings.Repeat("错", maxReportRunes+50), "")
	if len([]rune(got)) != maxReportRunes+1 {
		t.Fatalf("clipped length = %d", len([]rune(got)))
	}
}

func TestSanitizeTextMasksEmailsWithoutClip(t *testing.T) {
	input := "account a@example.com failed; " + strings.Repeat("x ", maxReportRunes+50)
	got := SanitizeText(input)
	if strings.Contains(got, "a@example.com") {
		t.Fatalf("email survived: %q", got)
	}
	if !strings.Contains(got, "***@***") {
		t.Fatalf("email was not masked: %q", got)
	}
	if len([]rune(got)) <= maxReportRunes {
		t.Fatalf("SanitizeText must not clip long text")
	}
}
