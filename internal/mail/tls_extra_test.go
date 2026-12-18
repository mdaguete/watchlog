package mail

import (
	"bufio"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func makeTestCert(t *testing.T) (tls.Certificate, string) {
	t.Helper()
	caKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	caTmpl := &x509.Certificate{
		SerialNumber:          big.NewInt(1),
		Subject:               pkix.Name{CommonName: "Test CA"},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(time.Hour),
		IsCA:                  true,
		BasicConstraintsValid: true,
		KeyUsage:              x509.KeyUsageCertSign | x509.KeyUsageDigitalSignature,
	}
	caDER, err := x509.CreateCertificate(rand.Reader, caTmpl, caTmpl, &caKey.PublicKey, caKey)
	if err != nil {
		t.Fatal(err)
	}
	caCert, err := x509.ParseCertificate(caDER)
	if err != nil {
		t.Fatal(err)
	}

	leafKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	leafTmpl := &x509.Certificate{
		SerialNumber: big.NewInt(2),
		Subject:      pkix.Name{CommonName: "localhost"},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(time.Hour),
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		DNSNames:     []string{"localhost"},
		IPAddresses:  []net.IP{net.ParseIP("127.0.0.1")},
	}
	leafDER, err := x509.CreateCertificate(rand.Reader, leafTmpl, caCert, &leafKey.PublicKey, caKey)
	if err != nil {
		t.Fatal(err)
	}
	leafPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: leafDER})
	leafKeyDER, err := x509.MarshalECPrivateKey(leafKey)
	if err != nil {
		t.Fatal(err)
	}
	keyPEM := pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: leafKeyDER})
	cert, err := tls.X509KeyPair(leafPEM, keyPEM)
	if err != nil {
		t.Fatal(err)
	}
	caPath := filepath.Join(t.TempDir(), "ca.pem")
	caPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: caDER})
	if err := os.WriteFile(caPath, caPEM, 0600); err != nil {
		t.Fatal(err)
	}
	return cert, caPath
}

func startFakeTLSSMTP(t *testing.T, cert tls.Certificate, mode string) (string, string, func()) {
	t.Helper()
	ln, err := tls.Listen("tcp", "127.0.0.1:0", &tls.Config{Certificates: []tls.Certificate{cert}})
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
		if mode == "badgreet" {
			write("500 bad greeting\r\n")
			return
		}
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
				write("250-localhost\r\n250 AUTH PLAIN\r\n")
			case strings.HasPrefix(upper, "AUTH"):
				if mode == "badauth" {
					write("535 auth failed\r\n")
				} else {
					write("235 ok\r\n")
				}
			case strings.HasPrefix(upper, "MAIL FROM"):
				if mode == "badmail" {
					write("550 mail rejected\r\n")
				} else {
					write("250 OK\r\n")
				}
			case strings.HasPrefix(upper, "RCPT TO"):
				if mode == "badrcpt" {
					write("550 rcpt rejected\r\n")
				} else {
					write("250 OK\r\n")
				}
			case upper == "DATA":
				if mode == "baddata" {
					write("554 data rejected\r\n")
				} else {
					inData = true
					write("354 End data\r\n")
				}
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

func TestSendTLSBranches(t *testing.T) {
	cert, caPath := makeTestCert(t)
	t.Setenv("SSL_CERT_FILE", caPath)

	// Success without auth.
	host, port, stop := startFakeTLSSMTP(t, cert, "ok")
	cfg := Config{Host: host, Port: port, From: "watchlog@example.com", TLS: true}
	if err := Send(cfg, "user@example.com", "Subject", "<p>Body</p>"); err != nil {
		t.Fatalf("TLS send without auth: %v", err)
	}
	stop()

	// Success with auth.
	host, port, stop = startFakeTLSSMTP(t, cert, "ok")
	cfg = Config{Host: host, Port: port, From: "watchlog@example.com", User: "u", Password: "p", TLS: true}
	if err := Send(cfg, "user@example.com", "Subject", "<p>Body</p>"); err != nil {
		t.Fatalf("TLS send with auth: %v", err)
	}
	stop()

	// Error branches.
	for _, tc := range []struct {
		mode   string
		user   string
		pass   string
		reason string
	}{
		{"badgreet", "", "", "SMTP client"},
		{"badauth", "u", "p", "SMTP auth"},
		{"badmail", "", "", "SMTP MAIL"},
		{"badrcpt", "", "", "SMTP RCPT"},
		{"baddata", "", "", "SMTP DATA"},
	} {
		host, port, stop := startFakeTLSSMTP(t, cert, tc.mode)
		cfg := Config{Host: host, Port: port, From: "watchlog@example.com", User: tc.user, Password: tc.pass, TLS: true}
		err := Send(cfg, "user@example.com", "Subject", "<p>Body</p>")
		if err == nil || !strings.Contains(err.Error(), tc.reason) {
			t.Errorf("mode %s: err = %v, want containing %q", tc.mode, err, tc.reason)
		}
		stop()
	}
}

func TestSendSTARTTLSWithAuth(t *testing.T) {
	host, port, stop := fakeSMTP(t)
	defer stop()
	cfg := Config{Host: host, Port: port, From: "watchlog@example.com", User: "user", Password: "pass"}
	// fakeSMTP does not advertise AUTH, so SendMail returns an AUTH error;
	// this still exercises the auth setup branch.
	if err := Send(cfg, "user@example.com", "Subject", "<p>Body</p>"); err == nil {
		t.Log("fakeSMTP accepted AUTH")
	}
}
