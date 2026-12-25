package provider

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"net"
	"net/smtp"
	"strings"
	"time"
)

type SMTPEmailSender struct {
	host     string
	port     int
	from     string
	user     string
	pass     string
	timeout  time.Duration
	dialFunc func(ctx context.Context, network, addr string) (net.Conn, error)
}

func NewSMTPEmailSender(host string, port int, from, user, pass string) *SMTPEmailSender {
	s := &SMTPEmailSender{
		host:    host,
		port:    port,
		from:    from,
		user:    user,
		pass:    pass,
		timeout: 10 * time.Second,
	}
	dialer := &net.Dialer{Timeout: s.timeout}
	s.dialFunc = dialer.DialContext
	return s
}

func (s *SMTPEmailSender) Send(ctx context.Context, msg EmailMessage) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	to := sanitizeHeader(msg.To)
	from := sanitizeHeader(s.from)
	subject := sanitizeHeader(msg.Subject)
	if to == "" {
		return fmt.Errorf("email recipient is required")
	}

	addr := net.JoinHostPort(s.host, fmt.Sprintf("%d", s.port))
	conn, err := s.dialFunc(ctx, "tcp", addr)
	if err != nil {
		return fmt.Errorf("failed dialing smtp server %s: %w", addr, err)
	}
	if deadline, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(deadline)
	} else {
		_ = conn.SetDeadline(time.Now().Add(s.timeout))
	}

	client, err := smtp.NewClient(conn, s.host)
	if err != nil {
		_ = conn.Close()
		return fmt.Errorf("failed creating smtp client: %w", err)
	}
	defer client.Close()

	if s.user != "" {
		auth := smtp.PlainAuth("", s.user, s.pass, s.host)
		if err := client.Auth(auth); err != nil {
			return fmt.Errorf("smtp auth failed: %w", err)
		}
	}

	if err := client.Mail(from); err != nil {
		return fmt.Errorf("smtp MAIL FROM failed: %w", err)
	}
	if err := client.Rcpt(to); err != nil {
		return fmt.Errorf("smtp RCPT TO failed: %w", err)
	}

	wc, err := client.Data()
	if err != nil {
		return fmt.Errorf("smtp DATA failed: %w", err)
	}

	payload := buildMIME(from, to, subject, msg.TextBody, msg.HTMLBody)
	if _, err := wc.Write([]byte(payload)); err != nil {
		_ = wc.Close()
		return fmt.Errorf("smtp write failed: %w", err)
	}
	if err := wc.Close(); err != nil {
		return fmt.Errorf("smtp close data failed: %w", err)
	}

	return client.Quit()
}

func buildMIME(from, to, subject, textBody, htmlBody string) string {
	var b strings.Builder
	b.WriteString("From: " + from + "\r\n")
	b.WriteString("To: " + to + "\r\n")
	b.WriteString("Subject: " + subject + "\r\n")
	b.WriteString("MIME-Version: 1.0\r\n")

	if htmlBody == "" {
		b.WriteString("Content-Type: text/plain; charset=UTF-8\r\n\r\n")
		b.WriteString(textBody)
		return b.String()
	}

	boundary := randomBoundary()
	b.WriteString("Content-Type: multipart/alternative; boundary=\"" + boundary + "\"\r\n\r\n")
	b.WriteString("--" + boundary + "\r\n")
	b.WriteString("Content-Type: text/plain; charset=UTF-8\r\n\r\n")
	b.WriteString(textBody + "\r\n\r\n")
	b.WriteString("--" + boundary + "\r\n")
	b.WriteString("Content-Type: text/html; charset=UTF-8\r\n\r\n")
	b.WriteString(htmlBody + "\r\n\r\n")
	b.WriteString("--" + boundary + "--\r\n")
	return b.String()
}

func sanitizeHeader(v string) string {
	v = strings.ReplaceAll(v, "\r", "")
	v = strings.ReplaceAll(v, "\n", "")
	return strings.TrimSpace(v)
}

func randomBoundary() string {
	buf := make([]byte, 12)
	_, _ = rand.Read(buf)
	return "bt_" + hex.EncodeToString(buf)
}
