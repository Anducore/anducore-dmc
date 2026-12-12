package billing

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestCatalogPrices(t *testing.T) {
	products := Catalog()
	if len(products) != 5 {
		t.Fatalf("produtos=%d", len(products))
	}
	expected := map[string][3]int64{
		ProductDevice:    {1, 100, 960},
		ProductPack10:    {10, 900, 8640},
		ProductPack50:    {50, 4000, 38400},
		ProductPack100:   {100, 7500, 72000},
		ProductUnlimited: {UnlimitedUnitCapacity, 35000, 336000},
	}
	for _, product := range products {
		want, ok := expected[product.Code]
		if !ok || product.UnitCapacity != want[0] || product.MonthlyAmountCents != want[1] || product.AnnualAmountCents != want[2] {
			t.Fatalf("produto inesperado: %#v", product)
		}
	}
}

func TestPaddleClientCreatesCheckoutTransaction(t *testing.T) {
	var requestBody map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/transactions" || r.Method != http.MethodPost {
			t.Fatalf("requisição inesperada: %s %s", r.Method, r.URL.Path)
		}
		if r.Header.Get("Authorization") != "Bearer test-key" || r.Header.Get("Paddle-Version") != "1" {
			t.Fatalf("cabeçalhos inesperados: %#v", r.Header)
		}
		if err := json.NewDecoder(r.Body).Decode(&requestBody); err != nil {
			t.Fatalf("decodificar corpo: %v", err)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":{"id":"txn_test","checkout":{"url":"https://pay.example.test?_ptxn=txn_test"}}}`))
	}))
	defer server.Close()
	client := NewPaddleClient(server.URL, "test-key", map[string]string{PriceKey(ProductPack10, CycleAnnual): "pri_test"})
	result, err := client.CreateCheckout(context.Background(), CheckoutRequest{OrderID: "bor_test", CheckoutURL: "https://portal.example.test/checkout", AccountID: "acc_test", InstallationID: "ins_test", ProductCode: ProductPack10, BillingCycle: CycleAnnual, Quantity: 2})
	if err != nil {
		t.Fatalf("criar checkout: %v", err)
	}
	if result.TransactionID != "txn_test" || result.CheckoutURL == "" {
		t.Fatalf("resultado inesperado: %#v", result)
	}
	items, ok := requestBody["items"].([]any)
	if !ok || len(items) != 1 {
		t.Fatalf("items inesperados: %#v", requestBody)
	}
	item := items[0].(map[string]any)
	if item["price_id"] != "pri_test" || item["quantity"] != float64(2) {
		t.Fatalf("item inesperado: %#v", item)
	}
	if _, exists := requestBody["status"]; exists {
		t.Fatalf("transação de checkout não deve ser criada como billed antes dos dados de cobrança: %#v", requestBody)
	}
	checkout := requestBody["checkout"].(map[string]any)
	if checkout["url"] != "https://portal.example.test/checkout" {
		t.Fatalf("URL de checkout inesperada: %#v", checkout)
	}
	customData := requestBody["custom_data"].(map[string]any)
	if customData["order_id"] != "bor_test" || customData["installation_id"] != "ins_test" || customData["billing_cycle"] != CycleAnnual {
		t.Fatalf("custom_data inesperado: %#v", customData)
	}
}

func TestPaddleClientCancelSubscription(t *testing.T) {
	called := false
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
		if r.URL.Path != "/subscriptions/sub_test/cancel" || r.Method != http.MethodPost {
			t.Fatalf("requisição inesperada: %s %s", r.Method, r.URL.Path)
		}
		var body map[string]string
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatalf("decodificar corpo: %v", err)
		}
		if body["effective_from"] != "next_billing_period" {
			t.Fatalf("effective_from inesperado: %#v", body)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":{"id":"sub_test","status":"active"}}`))
	}))
	defer server.Close()
	client := NewPaddleClient(server.URL, "test-key", nil)
	if err := client.CancelSubscription(context.Background(), "sub_test"); err != nil {
		t.Fatalf("cancelar assinatura: %v", err)
	}
	if !called {
		t.Fatal("endpoint de cancelamento não foi chamado")
	}
}

func TestVerifyPaddleSignature(t *testing.T) {
	secret := "pdl_ntfset_test"
	body := []byte(`{"event_id":"evt_test"}`)
	timestamp := strconv.FormatInt(time.Now().Unix(), 10)
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(timestamp))
	mac.Write([]byte{':'})
	mac.Write(body)
	header := "ts=" + timestamp + ";h1=" + hex.EncodeToString(mac.Sum(nil))
	if err := VerifyPaddleSignature(body, header, secret, time.Now()); err != nil {
		t.Fatalf("assinatura válida rejeitada: %v", err)
	}
	if err := VerifyPaddleSignature(body, header, secret+"x", time.Now()); err == nil {
		t.Fatal("assinatura com segredo incorreto foi aceita")
	}
	rotatedHeader := "ts=" + timestamp + ";h1=" + strings.Repeat("00", 32) + ";h1=" + hex.EncodeToString(mac.Sum(nil))
	if err := VerifyPaddleSignature(body, rotatedHeader, secret, time.Now()); err != nil {
		t.Fatalf("assinatura válida durante rotação rejeitada: %v", err)
	}
	old := "ts=" + strconv.FormatInt(time.Now().Add(-time.Minute).Unix(), 10) + ";h1=" + hex.EncodeToString(mac.Sum(nil))
	if err := VerifyPaddleSignature(body, old, secret, time.Now()); err == nil {
		t.Fatal("assinatura fora da tolerância foi aceita")
	}
}
