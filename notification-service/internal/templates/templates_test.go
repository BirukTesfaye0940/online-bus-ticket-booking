package templates

import (
	"strings"
	"testing"

	"github.com/biruk/bus-ticket/notification-service/internal/domain"
)

func TestRender_EmailVerification(t *testing.T) {
	msg, err := Render(domain.TypeEmailVerification, map[string]string{
		"passenger_name": "Yonas",
	}, "482910")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !msg.Sensitive {
		t.Fatal("expected verification message to be marked Sensitive")
	}
	if !strings.Contains(msg.TextBody, "482910") || !strings.Contains(msg.HTMLBody, "482910") {
		t.Fatalf("expected 6-digit code in text and html bodies")
	}
	if strings.Contains(msg.PushBody, "482910") {
		t.Fatal("push body should not expose raw verification code")
	}
}

func TestRender_EmailVerificationRequiresCode(t *testing.T) {
	if _, err := Render(domain.TypeEmailVerification, map[string]string{"passenger_name": "Yonas"}, ""); err == nil {
		t.Fatal("expected error when verification code is empty")
	}
}

func TestRender_BookingTemplatesAndHTMLEscaping(t *testing.T) {
	meta := map[string]string{
		"passenger_name":  "<script>alert(1)</script>",
		"booking_id":      "b-123",
		"route":           "Addis Ababa -> Hawassa",
		"seat_number":     "A4",
		"departure_time":  "2026-12-30 06:00",
		"price":           "950.00 ETB",
		"reminder_window": "1h",
	}

	confirmed, err := Render(domain.TypeBookingConfirmed, meta, "")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if strings.Contains(confirmed.HTMLBody, "<script>") {
		t.Fatal("expected HTML body to escape unsafe input")
	}
	if !strings.Contains(confirmed.SMSBody, "A4") || !strings.Contains(confirmed.TextBody, "950.00 ETB") {
		t.Fatalf("expected booking details in rendered message: %+v", confirmed)
	}

	cancelled, err := Render(domain.TypeBookingCancelled, meta, "")
	if err != nil || !strings.Contains(cancelled.Subject, "Cancelled") {
		t.Fatalf("unexpected cancelled template: %+v err=%v", cancelled, err)
	}

	reminder, err := Render(domain.TypeDepartureReminder, meta, "")
	if err != nil || !strings.Contains(reminder.Subject, "1h") || !strings.Contains(reminder.PushBody, "1h") {
		t.Fatalf("unexpected reminder template: %+v err=%v", reminder, err)
	}

	welcome, err := Render(domain.TypeWelcome, meta, "")
	if err != nil || !strings.Contains(welcome.Subject, "Welcome") {
		t.Fatalf("unexpected welcome template: %+v err=%v", welcome, err)
	}
}

func TestRender_UnsupportedType(t *testing.T) {
	if _, err := Render(domain.NotificationType("UNKNOWN"), nil, ""); err == nil {
		t.Fatal("expected error for unsupported notification type")
	}
}
