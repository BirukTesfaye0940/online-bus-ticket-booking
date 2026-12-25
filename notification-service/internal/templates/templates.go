package templates

import (
	"bytes"
	"fmt"
	"html/template"

	"github.com/biruk/bus-ticket/notification-service/internal/domain"
)

type RenderedMessage struct {
	Subject   string
	TextBody  string
	HTMLBody  string
	SMSBody   string
	PushTitle string
	PushBody  string
	Sensitive bool
}

type viewData struct {
	Name           string
	Code           string
	BookingID      string
	Route          string
	SeatNumber     string
	DepartureTime  string
	Price          string
	ReminderWindow string
}

var htmlBase = template.Must(template.New("base").Parse(
	`<!DOCTYPE html><html><body style="font-family:Arial,sans-serif;line-height:1.5;color:#222;">{{.}}</body></html>`,
))

var (
	verificationHTML = template.Must(template.New("verify").Parse(
		`<h2>Verify your email</h2><p>Hi {{.Name}},</p><p>Use the 6-digit code below to verify your email address:</p><p style="font-size:24px;font-weight:bold;letter-spacing:4px;">{{.Code}}</p><p>If you didn't request this, you can safely ignore this email.</p>`,
	))
	welcomeHTML = template.Must(template.New("welcome").Parse(
		`<h2>Welcome aboard!</h2><p>Hi {{.Name}},</p><p>Your bus ticket booking account is ready. Safe travels!</p>`,
	))
	confirmedHTML = template.Must(template.New("confirmed").Parse(
		`<h2>Booking Confirmed</h2><p>Hi {{.Name}},</p><p>Your ticket is confirmed.</p><ul><li><strong>Booking ID:</strong> {{.BookingID}}</li><li><strong>Route:</strong> {{.Route}}</li><li><strong>Seat:</strong> {{.SeatNumber}}</li><li><strong>Departure:</strong> {{.DepartureTime}}</li><li><strong>Price:</strong> {{.Price}}</li></ul>`,
	))
	cancelledHTML = template.Must(template.New("cancelled").Parse(
		`<h2>Booking Cancelled</h2><p>Hi {{.Name}},</p><p>Your booking has been cancelled.</p><ul><li><strong>Booking ID:</strong> {{.BookingID}}</li><li><strong>Route:</strong> {{.Route}}</li><li><strong>Seat:</strong> {{.SeatNumber}}</li><li><strong>Departure:</strong> {{.DepartureTime}}</li></ul>`,
	))
	reminderHTML = template.Must(template.New("reminder").Parse(
		`<h2>Upcoming Trip Reminder</h2><p>Hi {{.Name}},</p><p>Your bus departs in <strong>{{.ReminderWindow}}</strong>.</p><ul><li><strong>Booking ID:</strong> {{.BookingID}}</li><li><strong>Route:</strong> {{.Route}}</li><li><strong>Seat:</strong> {{.SeatNumber}}</li><li><strong>Departure:</strong> {{.DepartureTime}}</li></ul><p>Please arrive at the terminal early.</p>`,
	))
)

// Render builds email, SMS, and push copy for the given notification type.
// sensitiveCode is used in-memory for EMAIL_VERIFICATION and must not be stored in metadata.
func Render(nType domain.NotificationType, metadata map[string]string, sensitiveCode string) (RenderedMessage, error) {
	data := viewData{
		Name:           valueOrDefault(metadata, "passenger_name", "Traveler"),
		Code:           sensitiveCode,
		BookingID:      valueOrDefault(metadata, "booking_id", "-"),
		Route:          valueOrDefault(metadata, "route", "Scheduled Route"),
		SeatNumber:     valueOrDefault(metadata, "seat_number", "-"),
		DepartureTime:  valueOrDefault(metadata, "departure_time", "-"),
		Price:          valueOrDefault(metadata, "price", "-"),
		ReminderWindow: valueOrDefault(metadata, "reminder_window", "soon"),
	}

	switch nType {
	case domain.TypeEmailVerification:
		if sensitiveCode == "" {
			return RenderedMessage{}, fmt.Errorf("verification code is required for EMAIL_VERIFICATION")
		}
		html, err := renderHTML(verificationHTML, data)
		if err != nil {
			return RenderedMessage{}, err
		}
		text := fmt.Sprintf("Hi %s,\n\nYour 6-digit verification code is: %s\n\nIf you didn't request this, ignore this email.", data.Name, data.Code)
		return RenderedMessage{
			Subject:   "Your verification code",
			TextBody:  text,
			HTMLBody:  html,
			SMSBody:   fmt.Sprintf("Your verification code is %s", data.Code),
			PushTitle: "Verify your email",
			PushBody:  "Enter the verification code sent to your email.",
			Sensitive: true,
		}, nil

	case domain.TypeWelcome:
		html, err := renderHTML(welcomeHTML, data)
		if err != nil {
			return RenderedMessage{}, err
		}
		text := fmt.Sprintf("Hi %s,\n\nWelcome to Bus Ticket Booking! Your account is ready.", data.Name)
		return RenderedMessage{
			Subject:   "Welcome to Bus Ticket Booking",
			TextBody:  text,
			HTMLBody:  html,
			SMSBody:   fmt.Sprintf("Welcome %s! Your Bus Ticket Booking account is ready.", data.Name),
			PushTitle: "Welcome!",
			PushBody:  "Your Bus Ticket Booking account is ready.",
		}, nil

	case domain.TypeBookingConfirmed:
		html, err := renderHTML(confirmedHTML, data)
		if err != nil {
			return RenderedMessage{}, err
		}
		text := fmt.Sprintf("Hi %s,\n\nYour booking is confirmed!\nBooking ID: %s\nRoute: %s\nSeat: %s\nDeparture: %s\nPrice: %s",
			data.Name, data.BookingID, data.Route, data.SeatNumber, data.DepartureTime, data.Price)
		sms := fmt.Sprintf("Ticket confirmed! ID: %s, Route: %s, Seat: %s, Departure: %s, Price: %s",
			data.BookingID, data.Route, data.SeatNumber, data.DepartureTime, data.Price)
		return RenderedMessage{
			Subject:   "Booking Confirmed - " + data.Route,
			TextBody:  text,
			HTMLBody:  html,
			SMSBody:   sms,
			PushTitle: "Booking Confirmed",
			PushBody:  fmt.Sprintf("%s • Seat %s • %s", data.Route, data.SeatNumber, data.DepartureTime),
		}, nil

	case domain.TypeBookingCancelled:
		html, err := renderHTML(cancelledHTML, data)
		if err != nil {
			return RenderedMessage{}, err
		}
		text := fmt.Sprintf("Hi %s,\n\nYour booking has been cancelled.\nBooking ID: %s\nRoute: %s\nSeat: %s\nDeparture: %s",
			data.Name, data.BookingID, data.Route, data.SeatNumber, data.DepartureTime)
		sms := fmt.Sprintf("Booking cancelled. ID: %s, Route: %s, Seat: %s.",
			data.BookingID, data.Route, data.SeatNumber)
		return RenderedMessage{
			Subject:   "Booking Cancelled - " + data.Route,
			TextBody:  text,
			HTMLBody:  html,
			SMSBody:   sms,
			PushTitle: "Booking Cancelled",
			PushBody:  fmt.Sprintf("Your booking for %s (seat %s) was cancelled.", data.Route, data.SeatNumber),
		}, nil

	case domain.TypeDepartureReminder:
		html, err := renderHTML(reminderHTML, data)
		if err != nil {
			return RenderedMessage{}, err
		}
		text := fmt.Sprintf("Hi %s,\n\nReminder: your bus departs in %s.\nBooking ID: %s\nRoute: %s\nSeat: %s\nDeparture: %s",
			data.Name, data.ReminderWindow, data.BookingID, data.Route, data.SeatNumber, data.DepartureTime)
		sms := fmt.Sprintf("Trip reminder (%s): %s, Seat %s, Departure %s. ID: %s",
			data.ReminderWindow, data.Route, data.SeatNumber, data.DepartureTime, data.BookingID)
		return RenderedMessage{
			Subject:   fmt.Sprintf("Trip Reminder (%s) - %s", data.ReminderWindow, data.Route),
			TextBody:  text,
			HTMLBody:  html,
			SMSBody:   sms,
			PushTitle: "Trip Reminder",
			PushBody:  fmt.Sprintf("Departs in %s: %s (seat %s)", data.ReminderWindow, data.Route, data.SeatNumber),
		}, nil

	default:
		return RenderedMessage{}, fmt.Errorf("unsupported notification type: %s", nType)
	}
}

func renderHTML(inner *template.Template, data viewData) (string, error) {
	var body bytes.Buffer
	if err := inner.Execute(&body, data); err != nil {
		return "", err
	}
	var out bytes.Buffer
	if err := htmlBase.Execute(&out, template.HTML(body.String())); err != nil {
		return "", err
	}
	return out.String(), nil
}

func valueOrDefault(m map[string]string, key, fallback string) string {
	if m == nil {
		return fallback
	}
	if v := m[key]; v != "" {
		return v
	}
	return fallback
}
