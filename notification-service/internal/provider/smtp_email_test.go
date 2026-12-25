package provider

import (
	"bufio"
	"context"
	"net"
	"strings"
	"testing"

	"go.uber.org/zap"
)

func TestSMTPEmailSender_SendMultipartAndSanitizesHeaders(t *testing.T) {
	clientConn, serverConn := net.Pipe()

	receivedCh := make(chan string, 1)
	go func() {
		defer serverConn.Close()

		r := bufio.NewReader(serverConn)
		_, _ = serverConn.Write([]byte("220 localhost ESMTP test\r\n"))

		var dataBuf strings.Builder
		inData := false
		for {
			line, err := r.ReadString('\n')
			if err != nil {
				return
			}
			if inData {
				if line == ".\r\n" {
					inData = false
					_, _ = serverConn.Write([]byte("250 OK\r\n"))
					continue
				}
				dataBuf.WriteString(line)
				continue
			}

			upper := strings.ToUpper(line)
			switch {
			case strings.HasPrefix(upper, "EHLO"), strings.HasPrefix(upper, "HELO"):
				_, _ = serverConn.Write([]byte("250 localhost\r\n"))
			case strings.HasPrefix(upper, "MAIL FROM"), strings.HasPrefix(upper, "RCPT TO"):
				_, _ = serverConn.Write([]byte("250 OK\r\n"))
			case strings.HasPrefix(upper, "DATA"):
				inData = true
				_, _ = serverConn.Write([]byte("354 End data with <CR><LF>.<CR><LF>\r\n"))
			case strings.HasPrefix(upper, "QUIT"):
				_, _ = serverConn.Write([]byte("221 Bye\r\n"))
				receivedCh <- dataBuf.String()
				return
			default:
				_, _ = serverConn.Write([]byte("250 OK\r\n"))
			}
		}
	}()

	sender := NewSMTPEmailSender("localhost", 1025, "no-reply@busticket.local", "", "")
	sender.dialFunc = func(ctx context.Context, network, addr string) (net.Conn, error) {
		return clientConn, nil
	}
	err := sender.Send(context.Background(), EmailMessage{
		To:       "user@example.com\r\nBcc: evil@example.com",
		Subject:  "Booking\r\nInjected: yes",
		TextBody: "Plain body",
		HTMLBody: "<p>HTML body</p>",
	})
	if err != nil {
		t.Fatalf("unexpected send error: %v", err)
	}

	raw := <-receivedCh
	if !strings.Contains(raw, "multipart/alternative") {
		t.Fatalf("expected multipart MIME message, got:\n%s", raw)
	}
	if !strings.Contains(raw, "Plain body") || !strings.Contains(raw, "<p>HTML body</p>") {
		t.Fatalf("expected both text and HTML bodies, got:\n%s", raw)
	}
	if strings.Contains(raw, "\r\nBcc:") || strings.Contains(raw, "\r\nInjected:") {
		t.Fatalf("expected CRLF header injection to be stripped, got:\n%s", raw)
	}
}

func TestMockSenders(t *testing.T) {
	logger := zap.NewNop()
	if err := NewMockSMSSender(logger).Send(context.Background(), SMSMessage{To: "+251911000000", Body: "hi"}); err != nil {
		t.Fatalf("unexpected sms error: %v", err)
	}
	if err := NewMockPushSender(logger).Send(context.Background(), PushMessage{To: "u-1", Title: "Hello", Body: "World"}); err != nil {
		t.Fatalf("unexpected push error: %v", err)
	}
}
