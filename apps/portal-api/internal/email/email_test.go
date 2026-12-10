package email

import (
	"bufio"
	"context"
	"encoding/base64"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"log/slog"

	"github.com/superard/anducore-dmc/apps/portal-api/internal/config"
)

type smtpCapture struct {
	username string
	password string
	mailFrom string
	rcptTo   string
	data     string
}

func TestSMTPSenderDeliversAuthenticatedMessage(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()

	captures := make(chan smtpCapture, 1)
	errorsCh := make(chan error, 1)
	go serveFakeSMTP(listener, captures, errorsCh)

	_, portText, err := net.SplitHostPort(listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	port, err := strconv.Atoi(portText)
	if err != nil {
		t.Fatal(err)
	}

	sender := smtpSender{
		host:     "127.0.0.1",
		port:     port,
		username: "usuario-teste",
		password: "senha-teste",
		from:     "Anducore Teste <remetente@example.com>",
		tlsMode:  "none",
		timeout:  3 * time.Second,
	}

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	body := "Olá, confirme sua conta.\n\nhttp://portal.example/#/confirmar-email?token=abc"
	if err := sender.Send(ctx, "destino@example.com", "Confirmação — Anducore", body); err != nil {
		t.Fatalf("enviar mensagem SMTP fake: %v", err)
	}

	select {
	case capture := <-captures:
		if capture.username != "usuario-teste" || capture.password != "senha-teste" {
			t.Fatalf("autenticação capturada incorreta: %q/%q", capture.username, capture.password)
		}
		if capture.mailFrom != "remetente@example.com" {
			t.Fatalf("MAIL FROM inesperado: %q", capture.mailFrom)
		}
		if capture.rcptTo != "destino@example.com" {
			t.Fatalf("RCPT TO inesperado: %q", capture.rcptTo)
		}
		for _, expected := range []string{
			"From: \"Anducore Teste\" <remetente@example.com>",
			"To: <destino@example.com>",
			"Subject: ",
			"Content-Type: text/plain; charset=utf-8",
			"http://portal.example/#/confirmar-email?token=abc",
		} {
			if !strings.Contains(capture.data, expected) {
				t.Fatalf("mensagem não contém %q:\n%s", expected, capture.data)
			}
		}
	case err := <-errorsCh:
		t.Fatalf("servidor SMTP fake falhou: %v", err)
	case <-time.After(2 * time.Second):
		t.Fatal("servidor SMTP fake não capturou mensagem")
	}
}

func TestNewSMTPSenderReadsPasswordFile(t *testing.T) {
	passwordFile := filepath.Join(t.TempDir(), "smtp-password")
	if err := os.WriteFile(passwordFile, []byte("senha-em-arquivo\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	cfg := config.Default()
	cfg.EmailDelivery = "smtp"
	cfg.SMTPHost = "smtp.example.com"
	cfg.SMTPPort = 587
	cfg.SMTPUsername = "usuario@example.com"
	cfg.SMTPPasswordFile = passwordFile
	cfg.EmailFrom = "Anducore DMC <no-reply@example.com>"

	sender, err := NewSender(cfg, slog.Default())
	if err != nil {
		t.Fatalf("criar sender SMTP: %v", err)
	}
	smtp, ok := sender.(smtpSender)
	if !ok {
		t.Fatalf("tipo inesperado: %T", sender)
	}
	if smtp.password != "senha-em-arquivo" {
		t.Fatalf("senha lida incorretamente: %q", smtp.password)
	}
	if smtp.tlsMode != "starttls" {
		t.Fatalf("modo TLS padrão inesperado: %q", smtp.tlsMode)
	}
}

func TestNewSMTPSenderValidatesRequiredFields(t *testing.T) {
	cfg := config.Default()
	cfg.EmailDelivery = "smtp"
	if _, err := NewSender(cfg, slog.Default()); err == nil || !strings.Contains(err.Error(), "smtp_host") {
		t.Fatalf("esperava erro de smtp_host, obtido: %v", err)
	}

	cfg.SMTPHost = "smtp.example.com"
	cfg.SMTPUsername = "usuario@example.com"
	if _, err := NewSender(cfg, slog.Default()); err == nil || !strings.Contains(err.Error(), "smtp_password") {
		t.Fatalf("esperava erro de smtp_password, obtido: %v", err)
	}
}

func TestSMTPSenderRejectsSubjectHeaderInjection(t *testing.T) {
	sender := smtpSender{host: "127.0.0.1", port: 25, tlsMode: "none", timeout: time.Second}
	err := sender.Send(context.Background(), "destino@example.com", "assunto\r\nBcc: atacante@example.com", "corpo")
	if err == nil || !strings.Contains(err.Error(), "quebras de linha") {
		t.Fatalf("esperava rejeição de injeção no assunto, obtido: %v", err)
	}
}

func fakeSMTPAddress(value string) string {
	value = strings.TrimSpace(value)
	if end := strings.Index(value, ">"); end >= 0 {
		value = value[:end+1]
	}
	return strings.Trim(value, "<>")
}

func serveFakeSMTP(listener net.Listener, captures chan<- smtpCapture, errorsCh chan<- error) {
	connection, err := listener.Accept()
	if err != nil {
		errorsCh <- err
		return
	}
	defer connection.Close()

	capture := smtpCapture{}
	reader := bufio.NewReader(connection)
	writer := bufio.NewWriter(connection)
	write := func(value string) {
		_, _ = writer.WriteString(value)
		_ = writer.Flush()
	}
	write("220 fake-smtp pronto\r\n")

	for {
		line, err := reader.ReadString('\n')
		if err != nil {
			errorsCh <- err
			return
		}
		trimmed := strings.TrimRight(line, "\r\n")
		upper := strings.ToUpper(trimmed)
		switch {
		case strings.HasPrefix(upper, "EHLO") || strings.HasPrefix(upper, "HELO"):
			write("250-fake-smtp\r\n250-AUTH PLAIN\r\n250 8BITMIME\r\n")
		case strings.HasPrefix(upper, "AUTH PLAIN "):
			encoded := strings.TrimSpace(trimmed[len("AUTH PLAIN "):])
			decoded, err := base64.StdEncoding.DecodeString(encoded)
			if err != nil {
				write("535 autenticação inválida\r\n")
				continue
			}
			parts := strings.Split(string(decoded), "\x00")
			if len(parts) == 3 {
				capture.username = parts[1]
				capture.password = parts[2]
			}
			write("235 autenticado\r\n")
		case strings.HasPrefix(upper, "MAIL FROM:"):
			capture.mailFrom = fakeSMTPAddress(trimmed[len("MAIL FROM:"):])
			write("250 ok\r\n")
		case strings.HasPrefix(upper, "RCPT TO:"):
			capture.rcptTo = fakeSMTPAddress(trimmed[len("RCPT TO:"):])
			write("250 ok\r\n")
		case upper == "DATA":
			write("354 envie os dados\r\n")
			var data strings.Builder
			for {
				dataLine, err := reader.ReadString('\n')
				if err != nil {
					errorsCh <- err
					return
				}
				if strings.TrimRight(dataLine, "\r\n") == "." {
					break
				}
				data.WriteString(dataLine)
			}
			capture.data = data.String()
			write("250 mensagem aceita\r\n")
		case upper == "QUIT":
			write("221 encerrando\r\n")
			captures <- capture
			return
		default:
			write("250 ok\r\n")
		}
	}
}
