package billing

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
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

// SubscriptionUpdateRequest descreve a troca de itens de uma assinatura
// existente. O Paddle exige a lista completa de itens — cada assinatura do
// portal tem exatamente um item, então basta informar o novo preço e
// quantidade. ProrationBillingMode é obrigatório pela API:
// "prorated_immediately" (upgrade cobrado na hora), "do_not_bill" (mudança
// aplicada sem cobrança — usado pelo agendamento de downgrade no fim do
// ciclo), "full_immediately" e "prorated_next_billing_period".
type SubscriptionUpdateRequest struct {
	PriceID              string
	Quantity             int64
	ProrationBillingMode string
}

// PaymentTransaction é a visão normalizada de uma transação do provedor
// para o histórico de cobranças da área do cliente.
type PaymentTransaction struct {
	ID             string
	Status         string
	CustomerID     string
	SubscriptionID string
	Origin         string
	TotalCents     int64
	Currency       string
	PriceID        string
	InvoiceNumber  string
	CreatedAt      int64
	BilledAt       int64
}

type PaymentProvider interface {
	CreateCheckout(ctx context.Context, request CheckoutRequest) (CheckoutResult, error)
	CancelSubscription(ctx context.Context, providerSubscriptionID string) error
	UpdateSubscription(ctx context.Context, providerSubscriptionID string, request SubscriptionUpdateRequest) error
	ListTransactions(ctx context.Context, customerID string, limit int) ([]PaymentTransaction, error)
	GetTransaction(ctx context.Context, transactionID string) (PaymentTransaction, error)
	GetTransactionInvoice(ctx context.Context, transactionID string) (string, error)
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

// UpdateSubscription troca o item único da assinatura no Paddle. A API exige
// a lista completa de itens e o modo de proration; assinaturas do portal
// sempre têm exatamente um item de preço único.
func (c *PaddleClient) UpdateSubscription(ctx context.Context, providerSubscriptionID string, request SubscriptionUpdateRequest) error {
	if strings.TrimSpace(request.PriceID) == "" || request.Quantity < 1 || strings.TrimSpace(request.ProrationBillingMode) == "" {
		return fmt.Errorf("atualização de assinatura exige price_id, quantidade e modo de proration")
	}
	payload := map[string]any{
		"items": []map[string]any{{
			"price_id": request.PriceID,
			"quantity": request.Quantity,
		}},
		"proration_billing_mode": request.ProrationBillingMode,
	}
	return c.do(ctx, http.MethodPatch, "/subscriptions/"+providerSubscriptionID, payload, nil)
}

func parseTransactionMillis(value string) int64 {
	if strings.TrimSpace(value) == "" {
		return 0
	}
	parsed, err := time.Parse(time.RFC3339Nano, value)
	if err != nil {
		return 0
	}
	return parsed.UnixMilli()
}

type paddleTransactionResponse struct {
	ID             string `json:"id"`
	Status         string `json:"status"`
	CustomerID     string `json:"customer_id"`
	SubscriptionID string `json:"subscription_id"`
	Origin         string `json:"origin"`
	InvoiceNumber  string `json:"invoice_number"`
	Details        struct {
		Totals struct {
			Total        string `json:"total"`
			CurrencyCode string `json:"currency_code"`
		} `json:"totals"`
	} `json:"details"`
	Items []struct {
		Price struct {
			ID string `json:"id"`
		} `json:"price"`
	} `json:"items"`
	CreatedAt string `json:"created_at"`
	BilledAt  string `json:"billed_at"`
}

func (t paddleTransactionResponse) normalized() PaymentTransaction {
	transaction := PaymentTransaction{
		ID:             t.ID,
		Status:         t.Status,
		CustomerID:     t.CustomerID,
		SubscriptionID: t.SubscriptionID,
		Origin:         t.Origin,
		Currency:       t.Details.Totals.CurrencyCode,
		InvoiceNumber:  t.InvoiceNumber,
		CreatedAt:      parseTransactionMillis(t.CreatedAt),
		BilledAt:       parseTransactionMillis(t.BilledAt),
	}
	if total, err := strconv.ParseInt(t.Details.Totals.Total, 10, 64); err == nil {
		transaction.TotalCents = total
	}
	if len(t.Items) > 0 {
		transaction.PriceID = t.Items[0].Price.ID
	}
	return transaction
}

// ListTransactions devolve as transações cobradas do cliente Paddle, mais
// recentes primeiro. Uma página de per_page basta para o histórico exibido
// na área do cliente.
func (c *PaddleClient) ListTransactions(ctx context.Context, customerID string, limit int) ([]PaymentTransaction, error) {
	if limit < 1 || limit > 200 {
		limit = 50
	}
	var response struct {
		Data []paddleTransactionResponse `json:"data"`
	}
	path := fmt.Sprintf("/transactions?customer_id=%s&per_page=%d&order_by=id[DESC]", url.QueryEscape(customerID), limit)
	if err := c.do(ctx, http.MethodGet, path, nil, &response); err != nil {
		return nil, err
	}
	transactions := make([]PaymentTransaction, 0, len(response.Data))
	for _, item := range response.Data {
		transactions = append(transactions, item.normalized())
	}
	return transactions, nil
}

func (c *PaddleClient) GetTransaction(ctx context.Context, transactionID string) (PaymentTransaction, error) {
	var response struct {
		Data paddleTransactionResponse `json:"data"`
	}
	if err := c.do(ctx, http.MethodGet, "/transactions/"+transactionID, nil, &response); err != nil {
		return PaymentTransaction{}, err
	}
	return response.Data.normalized(), nil
}

// GetTransactionInvoice devolve a URL temporária do PDF da fatura (~1h de
// validade). O Paddle só emite fatura para transações completed/billed.
func (c *PaddleClient) GetTransactionInvoice(ctx context.Context, transactionID string) (string, error) {
	var response struct {
		Data struct {
			URL string `json:"url"`
		} `json:"data"`
	}
	if err := c.do(ctx, http.MethodGet, "/transactions/"+transactionID+"/invoice", nil, &response); err != nil {
		return "", err
	}
	if response.Data.URL == "" {
		return "", fmt.Errorf("Paddle não devolveu URL de fatura")
	}
	return response.Data.URL, nil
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
