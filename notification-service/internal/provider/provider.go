package provider

import "context"

type EmailMessage struct {
	To        string
	Subject   string
	TextBody  string
	HTMLBody  string
	Sensitive bool
}

type SMSMessage struct {
	To        string
	Body      string
	Sensitive bool
}

type PushMessage struct {
	To    string
	Title string
	Body  string
	Data  map[string]string
}

type EmailSender interface {
	Send(ctx context.Context, msg EmailMessage) error
}

type SMSSender interface {
	Send(ctx context.Context, msg SMSMessage) error
}

type PushSender interface {
	Send(ctx context.Context, msg PushMessage) error
}
