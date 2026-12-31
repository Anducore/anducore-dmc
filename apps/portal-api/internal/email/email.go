// Package email implementa remetentes transacionais do portal.
package email

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"mime"
	"net"
	"net/http"
	"net/mail"
	"net/smtp"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/anducore/anducore-dmc/apps/portal-api/internal/config"
)

type Sender interface {
	Send(ctx context.Context, to, subject, textBody string) error
}

type disabledSender struct{}

func DisabledSender() Sender { return disabledSender{} }

func (disabledSender) Send(context.Context, string, string, string) error {
	return errors.New("entrega de e-mail desabilitada")
}

type logSender struct {
	logger *slog.Logger
}

func (s logSender) Send(_ context.Context, to, subject, textBody string) error {
	s.logger.Warn("e-mail transacional registrado em modo log; use apenas em desenvolvimento/laboratório controlado", "to", to, "subject", subject, "body", textBody)
	return nil
}

type postmarkSender struct {
	client *http.Client
	token  string
	from   string
}

func (s postmarkSender) Send(ctx context.Context, to, subject, textBody string) error {
	payload, err := json.Marshal(map[string]any{
		"From":          s.from,
		"To":            to,
		"Subject":       subject,
		"TextBody":      textBody,
		"MessageStream": "outbound",
	})
	if err != nil {
		return err
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://api.postmarkapp.com/email", bytes.NewReader(payload))
	if err != nil {
		return err
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Accept", "application/json")
	request.Header.Set("X-Postmark-Server-Token", s.token)
	response, err := s.client.Do(request)
	if err != nil {
		return fmt.Errorf("enviar e-mail pelo Postmark: %w", err)
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return fmt.Errorf("Postmark retornou status %d", response.StatusCode)
	}
	return nil
}

type smtpSender struct {
	host     string
	port     int
	username string
	password string
	from     string
	tlsMode  string
	timeout  time.Duration
}

func (s smtpSender) Send(ctx context.Context, to, subject, textBody string) error {
	if strings.ContainsAny(subject, "\r\n") {
		return errors.New("assunto de e-mail não pode conter quebras de linha")
	}
	fromAddress, err := mailboxAddress(s.from)
	if err != nil {
		return fmt.Errorf("remetente inválido: %w", err)
	}
	toAddress, err := mailboxAddress(to)
	if err != nil {
		return fmt.Errorf("destinatário inválido: %w", err)
	}

	address := net.JoinHostPort(s.host, strconv.Itoa(s.port))
	dialer := net.Dialer{Timeout: s.timeout}
	connection, err := dialer.DialContext(ctx, "tcp", address)
	if err != nil {
		return fmt.Errorf("conectar ao SMTP %s: %w", address, err)
	}
	defer connection.Close()

	deadline := time.Now().Add(s.timeout)
	if contextDeadline, ok := ctx.Deadline(); ok && contextDeadline.Before(deadline) {
		deadline = contextDeadline
	}
	_ = connection.SetDeadline(deadline)

	if s.tlsMode == "tls" {
		tlsConnection := tls.Client(connection, &tls.Config{ServerName: s.host, MinVersion: tls.VersionTLS12})
		if err := tlsConnection.HandshakeContext(ctx); err != nil {
			return fmt.Errorf("iniciar TLS implícito SMTP: %w", err)
		}
		connection = tlsConnection
	}

	client, err := smtp.NewClient(connection, s.host)
	if err != nil {
		return fmt.Errorf("inicializar cliente SMTP: %w", err)
	}
	defer client.Close()

	if s.tlsMode == "starttls" {
		if ok, _ := client.Extension("STARTTLS"); !ok {
			return errors.New("servidor SMTP não anunciou STARTTLS")
		}
		if err := client.StartTLS(&tls.Config{ServerName: s.host, MinVersion: tls.VersionTLS12}); err != nil {
			return fmt.Errorf("iniciar STARTTLS SMTP: %w", err)
		}
	}

	if s.username != "" || s.password != "" {
		if s.username == "" || s.password == "" {
			return errors.New("smtp_username e smtp_password devem ser configurados juntos")
		}
		if err := client.Auth(smtp.PlainAuth("", s.username, s.password, s.host)); err != nil {
			return fmt.Errorf("autenticar no SMTP: %w", err)
		}
	}

	if err := client.Mail(fromAddress.Address); err != nil {
		return fmt.Errorf("definir remetente SMTP: %w", err)
	}
	if err := client.Rcpt(toAddress.Address); err != nil {
		return fmt.Errorf("definir destinatário SMTP: %w", err)
	}
	writer, err := client.Data()
	if err != nil {
		return fmt.Errorf("iniciar dados SMTP: %w", err)
	}
	message := buildTextMessage(fromAddress, toAddress, subject, textBody)
	if _, err := io.Copy(writer, bytes.NewReader(message)); err != nil {
		_ = writer.Close()
		return fmt.Errorf("escrever mensagem SMTP: %w", err)
	}
	if err := writer.Close(); err != nil {
		return fmt.Errorf("concluir mensagem SMTP: %w", err)
	}
	if err := client.Quit(); err != nil {
		return fmt.Errorf("encerrar sessão SMTP: %w", err)
	}
	return nil
}

func mailboxAddress(value string) (*mail.Address, error) {
	address, err := mail.ParseAddress(strings.TrimSpace(value))
	if err != nil {
		return nil, err
	}
	if address.Address == "" || strings.ContainsAny(address.Address, "\r\n") {
		return nil, errors.New("endereço vazio ou inválido")
	}
	return address, nil
}

func buildTextMessage(from, to *mail.Address, subject, textBody string) []byte {
	normalizedBody := strings.ReplaceAll(textBody, "\r\n", "\n")
	normalizedBody = strings.ReplaceAll(normalizedBody, "\r", "\n")
	normalizedBody = strings.ReplaceAll(normalizedBody, "\n", "\r\n")
	var message bytes.Buffer
	message.WriteString("From: " + from.String() + "\r\n")
	message.WriteString("To: " + to.String() + "\r\n")
	message.WriteString("Subject: " + mime.QEncoding.Encode("utf-8", subject) + "\r\n")
	message.WriteString("Date: " + time.Now().Format(time.RFC1123Z) + "\r\n")
	message.WriteString("MIME-Version: 1.0\r\n")
	message.WriteString("Content-Type: text/plain; charset=utf-8\r\n")
	message.WriteString("Content-Transfer-Encoding: 8bit\r\n")
	message.WriteString("\r\n")
	message.WriteString(normalizedBody)
	if !strings.HasSuffix(normalizedBody, "\r\n") {
		message.WriteString("\r\n")
	}
	return message.Bytes()
}

func normalizeTLSMode(mode string) string {
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case "", "starttls":
		return "starttls"
	case "tls", "ssl", "implicit-tls":
		return "tls"
	case "none", "plain", "insecure":
		return "none"
	default:
		return ""
	}
}

func NewSender(cfg config.Config, logger *slog.Logger) (Sender, error) {
	switch strings.ToLower(strings.TrimSpace(cfg.EmailDelivery)) {
	case "disabled", "none", "off":
		return disabledSender{}, nil
	case "log":
		return logSender{logger: logger}, nil
	case "postmark":
		token := strings.TrimSpace(cfg.PostmarkServerToken)
		if token == "" && cfg.PostmarkServerTokenFile != "" {
			data, err := os.ReadFile(cfg.PostmarkServerTokenFile)
			if err != nil {
				return nil, fmt.Errorf("ler token do Postmark: %w", err)
			}
			token = strings.TrimSpace(string(data))
		}
		if token == "" {
			return nil, errors.New("postmark_server_token obrigatório quando email_delivery=postmark")
		}
		return postmarkSender{client: &http.Client{Timeout: 10 * time.Second}, token: token, from: cfg.EmailFrom}, nil
	case "smtp":
		host := strings.TrimSpace(cfg.SMTPHost)
		if host == "" {
			return nil, errors.New("smtp_host obrigatório quando email_delivery=smtp")
		}
		if strings.ContainsAny(host, "\r\n") {
			return nil, errors.New("smtp_host inválido")
		}
		if cfg.SMTPPort <= 0 || cfg.SMTPPort > 65535 {
			return nil, errors.New("smtp_port deve estar entre 1 e 65535")
		}
		tlsMode := normalizeTLSMode(cfg.SMTPTLSMode)
		if tlsMode == "" {
			return nil, fmt.Errorf("smtp_tls_mode inválido: %s", cfg.SMTPTLSMode)
		}
		password := strings.TrimSpace(cfg.SMTPPassword)
		if password == "" && cfg.SMTPPasswordFile != "" {
			data, err := os.ReadFile(cfg.SMTPPasswordFile)
			if err != nil {
				return nil, fmt.Errorf("ler senha SMTP: %w", err)
			}
			password = strings.TrimSpace(string(data))
		}
		if strings.TrimSpace(cfg.SMTPUsername) != "" && password == "" {
			return nil, errors.New("smtp_password obrigatório quando smtp_username está configurado")
		}
		if _, err := mailboxAddress(cfg.EmailFrom); err != nil {
			return nil, fmt.Errorf("email_from inválido: %w", err)
		}
		return smtpSender{
			host:     host,
			port:     cfg.SMTPPort,
			username: strings.TrimSpace(cfg.SMTPUsername),
			password: password,
			from:     cfg.EmailFrom,
			tlsMode:  tlsMode,
			timeout:  10 * time.Second,
		}, nil
	default:
		return nil, fmt.Errorf("email_delivery inválido: %s", cfg.EmailDelivery)
	}
}
