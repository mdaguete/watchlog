package mail

import (
	"bufio"
	"net"
	"strings"
	"testing"
)

func fakeSMTP(t *testing.T) (host, port string, stop func()) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		r := bufio.NewReader(conn)
		w := bufio.NewWriter(conn)
		write := func(s string) { w.WriteString(s); w.Flush() }
		write("220 localhost ESMTP\r\n")
		inData := false
		for {
			line, err := r.ReadString('\n')
			if err != nil {
				return
			}
			if inData {
				if strings.TrimRight(line, "\r\n") == "." {
					inData = false
					write("250 OK\r\n")
				}
				continue
			}
			upper := strings.ToUpper(strings.TrimSpace(line))
			switch {
			case strings.HasPrefix(upper, "EHLO"), strings.HasPrefix(upper, "HELO"):
				write("250 localhost\r\n")
			case strings.HasPrefix(upper, "MAIL FROM"), strings.HasPrefix(upper, "RCPT TO"):
				write("250 OK\r\n")
			case upper == "DATA":
				inData = true
				write("354 End data with <CR><LF>.<CR><LF>\r\n")
			case upper == "QUIT":
				write("221 Bye\r\n")
				return
			default:
				write("250 OK\r\n")
			}
		}
	}()
	h, p, _ := net.SplitHostPort(ln.Addr().String())
	return h, p, func() { ln.Close(); <-done }
}

func TestSendPlainSMTP(t *testing.T) {
	host, port, stop := fakeSMTP(t)
	defer stop()
	cfg := Config{Host: host, Port: port, From: "watchlog@example.com"}
	if err := Send(cfg, "user@example.com", "Subject", "<p>Body</p>"); err != nil {
		t.Fatalf("Send: %v", err)
	}
}

func TestSendErrors(t *testing.T) {
	if err := Send(Config{}, "u@example.com", "s", "b"); err == nil {
		t.Error("expected error for unconfigured SMTP")
	}
	// Closed port for STARTTLS path.
	ln, _ := net.Listen("tcp", "127.0.0.1:0")
	addr := ln.Addr().String()
	ln.Close()
	host, port, _ := net.SplitHostPort(addr)
	if err := Send(Config{Host: host, Port: port, From: "f@example.com"}, "u@example.com", "s", "b"); err == nil {
		t.Error("expected STARTTLS dial error")
	}
	// Closed port for implicit TLS path.
	if err := Send(Config{Host: host, Port: port, From: "f@example.com", TLS: true}, "u@example.com", "s", "b"); err == nil {
		t.Error("expected TLS dial error")
	}
}
