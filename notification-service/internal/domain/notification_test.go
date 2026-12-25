package domain

import "testing"

func TestSanitizeMetadata_StripsSensitiveKeys(t *testing.T) {
	input := map[string]string{
		"passenger_name":    "Yonas",
		"seat_number":       "A1",
		"code":              "123456",
		"verification_code": "654321",
		"OTP":               "999999",
		"sensitive_code":    "111222",
		"reset_token":       "abc",
		"password":          "secret",
		"client_secret":     "cs_123",
	}

	got := SanitizeMetadata(input)

	if got["passenger_name"] != "Yonas" || got["seat_number"] != "A1" {
		t.Fatalf("expected non-sensitive fields to remain, got %v", got)
	}
	if len(got) != 2 {
		t.Fatalf("expected exactly 2 safe keys, got %v", got)
	}
}

func TestSanitizeMetadata_NilInputReturnsEmptyMap(t *testing.T) {
	got := SanitizeMetadata(nil)
	if got == nil || len(got) != 0 {
		t.Fatalf("expected non-nil empty map, got %v", got)
	}
}
