//go:build unit

package service

import (
	"bufio"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"errors"
	"math/big"
	"net"
	"net/textproto"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// newSMTPTestCert 生成 127.0.0.1/localhost 的自签证书及其信任池。
func newSMTPTestCert(t *testing.T) (tls.Certificate, *x509.CertPool) {
	t.Helper()
	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatalf("generate key: %v", err)
	}
	template := x509.Certificate{
		SerialNumber:          big.NewInt(1),
		Subject:               pkix.Name{CommonName: "127.0.0.1"},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(time.Hour),
		KeyUsage:              x509.KeyUsageDigitalSignature | x509.KeyUsageCertSign,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		BasicConstraintsValid: true,
		IsCA:                  true,
		IPAddresses:           []net.IP{net.ParseIP("127.0.0.1")},
		DNSNames:              []string{"localhost"},
	}
	der, err := x509.CreateCertificate(rand.Reader, &template, &template, &priv.PublicKey, priv)
	if err != nil {
		t.Fatalf("create certificate: %v", err)
	}
	leaf, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatalf("parse certificate: %v", err)
	}
	pool := x509.NewCertPool()
	pool.AddCert(leaf)
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: priv}, pool
}

// fakeSMTPServer 是覆盖三种连接形态的最小 SMTP 服务器：
// 隐式 TLS（465 语义）、明文+STARTTLS（587 语义）、纯明文。
type fakeSMTPServer struct {
	listener          net.Listener
	tlsConfig         *tls.Config
	advertiseStartTLS bool
	reply             func(command, defaultReply string) string

	mu       sync.Mutex
	commands []string
	messages []string
	conns    atomic.Int64
	wg       sync.WaitGroup
}

func startFakeSMTPServer(t *testing.T, implicitTLS, advertiseStartTLS bool) (*fakeSMTPServer, int) {
	t.Helper()
	return startScriptedSMTPServer(t, implicitTLS, advertiseStartTLS, nil)
}

func startScriptedSMTPServer(t *testing.T, implicitTLS, advertiseStartTLS bool, reply func(string, string) string) (*fakeSMTPServer, int) {
	t.Helper()
	cert, pool := newSMTPTestCert(t)
	prevPool := smtpTestRootCAs
	smtpTestRootCAs = pool
	t.Cleanup(func() { smtpTestRootCAs = prevPool })

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	srv := &fakeSMTPServer{
		listener:          listener,
		tlsConfig:         &tls.Config{Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS12},
		advertiseStartTLS: advertiseStartTLS,
		reply:             reply,
	}
	if implicitTLS {
		srv.listener = tls.NewListener(listener, srv.tlsConfig)
	}
	t.Cleanup(func() {
		_ = srv.listener.Close()
		srv.wg.Wait()
	})

	srv.wg.Add(1)
	go func() {
		defer srv.wg.Done()
		for {
			conn, err := srv.listener.Accept()
			if err != nil {
				return
			}
			srv.conns.Add(1)
			srv.wg.Add(1)
			go func() {
				defer srv.wg.Done()
				defer func() { _ = conn.Close() }()
				_ = conn.SetDeadline(time.Now().Add(10 * time.Second))
				srv.serve(conn, srv.advertiseStartTLS)
			}()
		}
	}()

	port := listener.Addr().(*net.TCPAddr).Port
	return srv, port
}

func (srv *fakeSMTPServer) record(cmd string) {
	srv.mu.Lock()
	defer srv.mu.Unlock()
	srv.commands = append(srv.commands, cmd)
}

func (srv *fakeSMTPServer) sawCommand(prefix string) bool {
	srv.mu.Lock()
	defer srv.mu.Unlock()
	for _, cmd := range srv.commands {
		if strings.HasPrefix(strings.ToUpper(cmd), prefix) {
			return true
		}
	}
	return false
}

func (srv *fakeSMTPServer) serve(conn net.Conn, allowStartTLS bool) {
	reader := bufio.NewReader(conn)
	writer := bufio.NewWriter(conn)
	writeLine := func(line string) bool {
		if _, err := writer.WriteString(line + "\r\n"); err != nil {
			return false
		}
		return writer.Flush() == nil
	}
	respond := func(command, line string) bool {
		if srv.reply != nil {
			line = srv.reply(command, line)
		}
		return line != "" && writeLine(line)
	}
	if !respond("GREETING", "220 fake.test ESMTP ready") {
		return
	}
	for {
		line, err := reader.ReadString('\n')
		if err != nil {
			return
		}
		cmd := strings.TrimSpace(line)
		srv.record(cmd)
		upper := strings.ToUpper(cmd)
		switch {
		case strings.HasPrefix(upper, "EHLO"), strings.HasPrefix(upper, "HELO"):
			ok := writeLine("250-fake.test")
			if allowStartTLS {
				ok = ok && writeLine("250-STARTTLS")
			}
			if !(ok && writeLine("250-AUTH PLAIN LOGIN") && writeLine("250 8BITMIME")) {
				return
			}
		case upper == "STARTTLS" && allowStartTLS:
			if !writeLine("220 2.0.0 ready to start TLS") {
				return
			}
			tlsConn := tls.Server(conn, srv.tlsConfig)
			if err := tlsConn.Handshake(); err != nil {
				return
			}
			reader = bufio.NewReader(tlsConn)
			writer = bufio.NewWriter(tlsConn)
			allowStartTLS = false
		case strings.HasPrefix(upper, "AUTH"):
			if !respond(cmd, "235 2.7.0 authentication successful") {
				return
			}
		case strings.HasPrefix(upper, "MAIL"), strings.HasPrefix(upper, "RCPT"):
			if !respond(cmd, "250 ok") {
				return
			}
		case upper == "DATA":
			if !respond(cmd, "354 go ahead") {
				return
			}
			var message strings.Builder
			for {
				dataLine, err := reader.ReadString('\n')
				if err != nil {
					return
				}
				if strings.TrimRight(dataLine, "\r\n") == "." {
					break
				}
				message.WriteString(dataLine)
			}
			srv.mu.Lock()
			srv.messages = append(srv.messages, message.String())
			srv.mu.Unlock()
			if !respond(".", "250 message accepted") {
				return
			}
		case upper == "QUIT":
			_ = writeLine("221 bye")
			return
		default:
			if !writeLine("250 ok") {
				return
			}
		}
	}
}

func smtpTestConfig(port int, useTLS bool) *SMTPConfig {
	return &SMTPConfig{
		Host:     "127.0.0.1",
		Port:     port,
		Username: "user",
		Password: "pass",
		From:     "noreply@example.com",
		FromName: "Test",
		UseTLS:   useTLS,
	}
}

// 465 语义：UseTLS=true + 隐式 TLS 服务器，原有路径保持可用。
func TestSMTPConnectionImplicitTLS(t *testing.T) {
	srv, port := startFakeSMTPServer(t, true, false)
	svc := &EmailService{}

	if err := svc.TestSMTPConnectionWithConfig(smtpTestConfig(port, true)); err != nil {
		t.Fatalf("expected implicit TLS connection to succeed, got: %v", err)
	}
	if !srv.sawCommand("EHLO") {
		t.Fatal("expected server to receive EHLO")
	}
}

// 587 语义（#1470/#1488 核心场景）：UseTLS=true + 明文问候的 STARTTLS 服务器，
// 隐式 TLS 失败后必须自动降级为强制 STARTTLS 并成功。
func TestSMTPConnectionStartTLSFallbackWhenTLSEnabled(t *testing.T) {
	srv, port := startFakeSMTPServer(t, false, true)
	svc := &EmailService{}

	if err := svc.TestSMTPConnectionWithConfig(smtpTestConfig(port, true)); err != nil {
		t.Fatalf("expected STARTTLS fallback to succeed, got: %v", err)
	}
	if !srv.sawCommand("STARTTLS") {
		t.Fatal("expected server to receive STARTTLS command")
	}
	if got := srv.conns.Load(); got < 2 {
		t.Fatalf("expected implicit TLS attempt before STARTTLS fallback (>=2 connections), got %d", got)
	}
}

// UseTLS=true 但服务器不支持 STARTTLS：必须报错，且绝不能把凭据发到明文连接上。
func TestSMTPConnectionMandatoryStartTLSRefusesPlaintext(t *testing.T) {
	srv, port := startFakeSMTPServer(t, false, false)
	svc := &EmailService{}

	err := svc.TestSMTPConnectionWithConfig(smtpTestConfig(port, true))
	if err == nil {
		t.Fatal("expected error when server does not support STARTTLS")
	}
	if !strings.Contains(err.Error(), "STARTTLS") {
		t.Fatalf("expected STARTTLS-related error, got: %v", err)
	}
	if srv.sawCommand("AUTH") {
		t.Fatal("credentials must not be sent over plaintext when TLS is required")
	}
}

// UseTLS=false + 服务器支持 STARTTLS：测试连接与发送路径一致，机会式升级后认证成功。
// 这是 #1488 评论"测试连接不成功，发送测试邮件实际上能发"的回归用例。
func TestSMTPConnectionOpportunisticStartTLSWhenTLSDisabled(t *testing.T) {
	srv, port := startFakeSMTPServer(t, false, true)
	svc := &EmailService{}

	if err := svc.TestSMTPConnectionWithConfig(smtpTestConfig(port, false)); err != nil {
		t.Fatalf("expected opportunistic STARTTLS test connection to succeed, got: %v", err)
	}
	if !srv.sawCommand("STARTTLS") {
		t.Fatal("expected test connection to upgrade via STARTTLS like the send path")
	}
}

// UseTLS=false + 服务器不支持 STARTTLS：保持明文直连（既有行为不回归）。
func TestSMTPConnectionPlainWhenNoStartTLS(t *testing.T) {
	srv, port := startFakeSMTPServer(t, false, false)
	svc := &EmailService{}

	if err := svc.TestSMTPConnectionWithConfig(smtpTestConfig(port, false)); err != nil {
		t.Fatalf("expected plain connection to succeed, got: %v", err)
	}
	if srv.sawCommand("STARTTLS") {
		t.Fatal("did not expect STARTTLS command when server does not advertise it")
	}
}

// 发送路径全流程：UseTLS=true + STARTTLS 服务器（587 语义）完整走完 MAIL/RCPT/DATA。
func TestSendEmailWithConfigStartTLSFallback(t *testing.T) {
	srv, port := startFakeSMTPServer(t, false, true)
	svc := &EmailService{}

	err := svc.SendEmailWithConfig(smtpTestConfig(port, true), "rcpt@example.com", "subject", "<p>body</p>")
	if err != nil {
		t.Fatalf("expected send via STARTTLS fallback to succeed, got: %v", err)
	}
	if !srv.sawCommand("STARTTLS") {
		t.Fatal("expected send path to upgrade via STARTTLS")
	}
	if !srv.sawCommand("DATA") {
		t.Fatal("expected send path to reach DATA")
	}
}

// 发送路径全流程：UseTLS=true + 隐式 TLS 服务器（465 语义）保持既有行为。
func TestSendEmailWithConfigImplicitTLS(t *testing.T) {
	srv, port := startFakeSMTPServer(t, true, false)
	svc := &EmailService{}

	err := svc.SendEmailWithConfig(smtpTestConfig(port, true), "rcpt@example.com", "subject", "<p>body</p>")
	if err != nil {
		t.Fatalf("expected send via implicit TLS to succeed, got: %v", err)
	}
	if !srv.sawCommand("DATA") {
		t.Fatal("expected send path to reach DATA")
	}
}

func TestSMTPSessionAuthenticatesOnceForSeparateMessages(t *testing.T) {
	for _, implicitTLS := range []bool{false, true} {
		name := "STARTTLS"
		if implicitTLS {
			name = "implicit TLS"
		}
		t.Run(name, func(t *testing.T) {
			server, port := startFakeSMTPServer(t, implicitTLS, !implicitTLS)
			session, err := (&EmailService{}).openSMTPSession(smtpTestConfig(port, true))
			if err != nil {
				t.Fatal(err)
			}
			defer session.close()

			recipients := []string{"first@example.com", "second@example.com"}
			for _, address := range recipients {
				// An old deadline must not carry over to a later message.
				if err := session.conn.SetDeadline(time.Now().Add(-time.Second)); err != nil {
					t.Fatal(err)
				}
				if err := session.send(address, "Separate delivery", "Body"); err != nil {
					t.Fatal(err)
				}
			}

			server.mu.Lock()
			defer server.mu.Unlock()
			var transactions []string
			for _, command := range server.commands {
				switch {
				case strings.HasPrefix(command, "AUTH "):
					transactions = append(transactions, "AUTH")
				case strings.HasPrefix(command, "MAIL FROM:"):
					transactions = append(transactions, "MAIL")
				case strings.HasPrefix(command, "RCPT TO:"), command == "DATA":
					transactions = append(transactions, command)
				}
			}
			want := []string{"AUTH", "MAIL", "RCPT TO:<first@example.com>", "DATA", "MAIL", "RCPT TO:<second@example.com>", "DATA"}
			if !slices.Equal(transactions, want) {
				t.Fatalf("SMTP transactions = %q, want %q", transactions, want)
			}
			if len(server.messages) != 2 {
				t.Fatalf("got %d messages, want 2", len(server.messages))
			}
			for i, message := range server.messages {
				if !strings.Contains(message, "To: <"+recipients[i]+">\r\n") || strings.Contains(message, recipients[1-i]) {
					t.Fatalf("message %d contains incorrect recipient headers", i)
				}
			}
		})
	}
}

func TestSMTPSessionClassifiesSubmissionFailure(t *testing.T) {
	for _, tc := range []struct {
		name, at, response string
		reconnect, unknown bool
	}{
		{name: "socket closed before body", at: "DATA", reconnect: true},
		{name: "421 before body", at: "DATA", response: "421 closing connection", reconnect: true},
		{name: "recipient rejected", at: "RCPT TO:<recipient@example.com>", response: "550 no such recipient"},
		{name: "socket closed after body", at: ".", unknown: true},
		{name: "421 explicitly rejects submission", at: ".", response: "421 closing connection", reconnect: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, port := startScriptedSMTPServer(t, false, false, func(command, fallback string) string {
				if command == tc.at {
					return tc.response
				}
				return fallback
			})
			session, err := (&EmailService{}).openSMTPSession(smtpTestConfig(port, false))
			if err != nil {
				t.Fatal(err)
			}
			defer session.close()

			err = session.send("recipient@example.com", "Test", "Body")
			if err == nil || errors.Is(err, errSMTPReconnect) != tc.reconnect ||
				errors.Is(err, errSMTPAcceptanceUnknown) != tc.unknown || errors.Is(err, errSMTPAuthRejected) {
				t.Fatalf("unexpected failure classification: %v", err)
			}
		})
	}
}

func TestSMTPSessionOnlyAuth535PausesQueue(t *testing.T) {
	for _, tc := range []struct {
		name, stage, reply string
		code               int
		rejected           bool
	}{
		{name: "auth rejection", stage: "AUTH ", reply: "535 authentication invalid", code: 535, rejected: true},
		{name: "temporary auth failure", stage: "AUTH ", reply: "454 temporarily unavailable", code: 454},
		{name: "same code during greeting", stage: "GREETING", reply: "535 refused connection", code: 535},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, port := startScriptedSMTPServer(t, false, false, func(command, fallback string) string {
				if strings.HasPrefix(command, tc.stage) {
					return tc.reply
				}
				return fallback
			})
			session, err := (&EmailService{}).openSMTPSession(smtpTestConfig(port, false))
			if session != nil {
				session.close()
				t.Fatal("unexpected authenticated session")
			}
			var reply *textproto.Error
			if !errors.As(err, &reply) || reply.Code != tc.code || errors.Is(err, errSMTPAuthRejected) != tc.rejected {
				t.Fatalf("unexpected SMTP authentication failure: %v", err)
			}
		})
	}
}
