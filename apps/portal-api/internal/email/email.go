// Package email implementa remetentes transacionais do portal.
package email

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/superard/anducore-dmc/apps/portal-api/internal/config"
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
	default:
		return nil, fmt.Errorf("email_delivery inválido: %s", cfg.EmailDelivery)
	}
}
