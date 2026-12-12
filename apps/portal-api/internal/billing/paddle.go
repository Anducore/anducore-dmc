package billing

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

const ProviderPaddle = "paddle"

type CheckoutRequest struct {
	OrderID        string
	CheckoutURL    string
	AccountID      string
	InstallationID string
	ProductCode    string
	BillingCycle   string
	Quantity       int64
}

type CheckoutResult struct {
	TransactionID string
	CheckoutURL   string
}

type PaymentProvider interface {
	CreateCheckout(ctx context.Context, request CheckoutRequest) (CheckoutResult, error)
	CancelSubscription(ctx context.Context, providerSubscriptionID string) error
}

type PaddleClient struct {
	baseURL    string
	apiKey     string
	priceIDs   map[string]string
	httpClient *http.Client
}

func NewPaddleClient(baseURL, apiKey string, priceIDs map[string]string) *PaddleClient {
	return &PaddleClient{
		baseURL:  strings.TrimRight(baseURL, "/"),
		apiKey:   strings.TrimSpace(apiKey),
		priceIDs: priceIDs,
		httpClient: &http.Client{
			Timeout: 20 * time.Second,
		},
	}
}

func (c *PaddleClient) Configured() bool {
	if c == nil || c.baseURL == "" || c.apiKey == "" {
		return false
	}
	for _, product := range Catalog() {
		for _, cycle := range []string{CycleMonthly, CycleAnnual} {
			if strings.TrimSpace(c.priceIDs[PriceKey(product.Code, cycle)]) == "" {
				return false
			}
		}
	}
	return true
}

func (c *PaddleClient) CreateCheckout(ctx context.Context, request CheckoutRequest) (CheckoutResult, error) {
	priceID := strings.TrimSpace(c.priceIDs[PriceKey(request.ProductCode, request.BillingCycle)])
	if priceID == "" {
		return CheckoutResult{}, fmt.Errorf("preço Paddle não configurado para %s/%s", request.ProductCode, request.BillingCycle)
	}
	payload := map[string]any{
		"collection_mode": "automatic",
		"currency_code":   "USD",
		"checkout": map[string]string{
			"url": request.CheckoutURL,
		},
		"items": []map[string]any{{
			"price_id": priceID,
			"quantity": request.Quantity,
		}},
		"custom_data": map[string]string{
			"order_id":        request.OrderID,
			"account_id":      request.AccountID,
			"installation_id": request.InstallationID,
			"product_code":    request.ProductCode,
			"billing_cycle":   request.BillingCycle,
		},
	}
	var response struct {
		Data struct {
			ID       string `json:"id"`
			Checkout struct {
				URL string `json:"url"`
			} `json:"checkout"`
		} `json:"data"`
	}
	if err := c.do(ctx, http.MethodPost, "/transactions", payload, &response); err != nil {
		return CheckoutResult{}, err
	}
	if response.Data.ID == "" || response.Data.Checkout.URL == "" {
		return CheckoutResult{}, fmt.Errorf("resposta Paddle sem transação ou URL de checkout")
	}
	return CheckoutResult{TransactionID: response.Data.ID, CheckoutURL: response.Data.Checkout.URL}, nil
}

func (c *PaddleClient) CancelSubscription(ctx context.Context, providerSubscriptionID string) error {
	payload := map[string]any{"effective_from": "next_billing_period"}
	return c.do(ctx, http.MethodPost, "/subscriptions/"+providerSubscriptionID+"/cancel", payload, nil)
}

func (c *PaddleClient) do(ctx context.Context, method, path string, payload any, target any) error {
	var body io.Reader
	if payload != nil {
		encoded, err := json.Marshal(payload)
		if err != nil {
			return err
		}
		body = bytes.NewReader(encoded)
	}
	request, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, body)
	if err != nil {
		return err
	}
	request.Header.Set("Accept", "application/json")
	request.Header.Set("Authorization", "Bearer "+c.apiKey)
	request.Header.Set("Paddle-Version", "1")
	if payload != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	response, err := c.httpClient.Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	data, err := io.ReadAll(io.LimitReader(response.Body, 1<<20))
	if err != nil {
		return err
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		var apiError struct {
			Error struct {
				Type   string `json:"type"`
				Code   string `json:"code"`
				Detail string `json:"detail"`
			} `json:"error"`
		}
		_ = json.Unmarshal(data, &apiError)
		message := apiError.Error.Detail
		if message == "" {
			message = fmt.Sprintf("Paddle respondeu HTTP %d", response.StatusCode)
		}
		return fmt.Errorf("%s", message)
	}
	if target != nil {
		if err := json.Unmarshal(data, target); err != nil {
			return fmt.Errorf("decodificar resposta Paddle: %w", err)
		}
	}
	return nil
}
