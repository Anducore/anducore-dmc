package billing

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

const paddleSignatureTolerance = 5 * time.Second

func VerifyPaddleSignature(rawBody []byte, header, secret string, now time.Time) error {
	if strings.TrimSpace(secret) == "" {
		return errors.New("segredo de webhook Paddle não configurado")
	}
	var timestampText string
	signatures := make([]string, 0, 2)
	for _, part := range strings.Split(header, ";") {
		key, value, ok := strings.Cut(strings.TrimSpace(part), "=")
		if !ok {
			continue
		}
		switch key {
		case "ts":
			timestampText = value
		case "h1":
			if value != "" {
				signatures = append(signatures, value)
			}
		}
	}
	if timestampText == "" || len(signatures) == 0 {
		return errors.New("cabeçalho Paddle-Signature incompleto")
	}
	timestamp, err := strconv.ParseInt(timestampText, 10, 64)
	if err != nil {
		return errors.New("timestamp de assinatura Paddle inválido")
	}
	signedAt := time.Unix(timestamp, 0)
	if signedAt.Before(now.Add(-paddleSignatureTolerance)) || signedAt.After(now.Add(paddleSignatureTolerance)) {
		return errors.New("timestamp de assinatura Paddle fora da tolerância")
	}
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(timestampText))
	mac.Write([]byte{':'})
	mac.Write(rawBody)
	expected := mac.Sum(nil)
	for _, signature := range signatures {
		received, err := hex.DecodeString(signature)
		if err == nil && hmac.Equal(expected, received) {
			return nil
		}
	}
	return fmt.Errorf("assinatura de webhook Paddle inválida")
}
