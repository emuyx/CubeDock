// Package redact masks credentials in diagnostic strings without hiding the
// surrounding error text.
package redact

import (
	"regexp"
	"strings"
)

const maxReportRunes = 500

var (
	embeddedJWT = regexp.MustCompile(`eyJ[A-Za-z0-9_-]{10,}\.[A-Za-z0-9_-]{10,}\.[A-Za-z0-9_-]{10,}`)
	longBlob    = regexp.MustCompile(`[A-Za-z0-9+/_-]{80,}={0,2}`)
	// Keys are matched with optional JSON escaping (\") so credentials inside a
	// doubly-encoded value such as {"sauth_json":"{\"access_token\":\"...\"}"}
	// are still redacted. Longer keys come before their suffixes.
	secretField  = regexp.MustCompile(`(?i)(\\?"?(?:sauth_json|access_token|refresh_token|login_token|otp_token|client_secret|client_token|token|password|passwd|pwd|sessionid|cookie|chaininfo|sdkuid|udid|deviceid|userid|xuid|jwt)\\?"?\s*[:=]\s*)(\\?"(?:\\.|[^"\\])*\\?"|[^,;}\s]+)`)
	emailAddress = regexp.MustCompile(`[A-Za-z0-9._%+\-]+@[A-Za-z0-9.\-]+\.[A-Za-z]{2,}`)
)

// secretFieldRedact replaces credential values while keeping their surrounding
// quotes, so JSON text (including doubly encoded JSON) stays parseable after
// redaction.
var secretFieldRedact = func(match string) string {
	sub := secretField.FindStringSubmatch(match)
	if len(sub) < 3 {
		return "[已隐藏]"
	}
	prefix, value := sub[1], sub[2]
	switch {
	case strings.HasPrefix(value, `\"`) && strings.HasSuffix(value, `\"`):
		return prefix + `\"[已隐藏]\"`
	case strings.HasPrefix(value, `"`) && strings.HasSuffix(value, `"`):
		return prefix + `"[已隐藏]"`
	default:
		return prefix + "[已隐藏]"
	}
}

func applySubstitutions(text string) string {
	text = embeddedJWT.ReplaceAllString(text, "[已隐藏JWT]")
	text = longBlob.ReplaceAllString(text, "[已隐藏数据]")
	return secretField.ReplaceAllStringFunc(text, secretFieldRedact)
}

// Sanitize removes the operator token and obvious credential values while
// preserving the actual error reason.
func Sanitize(text, token string) string {
	if token != "" {
		text = strings.ReplaceAll(text, token, "[已隐藏令牌]")
	}
	text = applySubstitutions(text)
	return clipRunes(text, maxReportRunes)
}

// SanitizeText applies the credential substitutions and masks email addresses
// without the 500-rune report cap. Diagnostic bundles export longer text (for
// example a log tail), so they need the rules without the short-report clip.
func SanitizeText(text string) string {
	text = applySubstitutions(text)
	return emailAddress.ReplaceAllString(text, "***@***")
}

func clipRunes(text string, limit int) string {
	runes := []rune(text)
	if len(runes) <= limit {
		return text
	}
	return string(runes[:limit]) + "…"
}
