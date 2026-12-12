// Package billing contém o catálogo comercial interno e a integração com provedores de pagamento.
package billing

import (
	"errors"
	"fmt"
)

const (
	ProductDevice    = "device"
	ProductPack10    = "pack10"
	ProductPack50    = "pack50"
	ProductPack100   = "pack100"
	ProductUnlimited = "unlimited"

	CycleMonthly = "monthly"
	CycleAnnual  = "annual"

	// UnlimitedUnitCapacity é a capacidade sentinela emitida no token de licença
	// para assinaturas ilimitadas. Um milhão de dispositivos é ilimitado na
	// prática para instalações self-hosted single-tenant e permite que
	// servidores antigos imponham o limite sem alteração de protocolo.
	UnlimitedUnitCapacity = int64(1000000)
)

type Product struct {
	Code               string `json:"code"`
	Name               string `json:"name"`
	Description        string `json:"description"`
	UnitCapacity       int64  `json:"unit_capacity"`
	MonthlyAmountCents int64  `json:"monthly_amount_cents"`
	AnnualAmountCents  int64  `json:"annual_amount_cents"`
	MaxQuantity        int64  `json:"max_quantity"`
}

func Catalog() []Product {
	return []Product{
		{Code: ProductDevice, Name: "Licença individual", Description: "Um dispositivo adicional por unidade contratada.", UnitCapacity: 1, MonthlyAmountCents: 100, AnnualAmountCents: 960, MaxQuantity: 1000},
		{Code: ProductPack10, Name: "Pacote 10", Description: "Dez dispositivos adicionais por unidade contratada.", UnitCapacity: 10, MonthlyAmountCents: 900, AnnualAmountCents: 8640, MaxQuantity: 100},
		{Code: ProductPack50, Name: "Pacote 50", Description: "Cinquenta dispositivos adicionais por unidade contratada.", UnitCapacity: 50, MonthlyAmountCents: 4000, AnnualAmountCents: 38400, MaxQuantity: 40},
		{Code: ProductPack100, Name: "Pacote 100", Description: "Cem dispositivos adicionais por unidade contratada.", UnitCapacity: 100, MonthlyAmountCents: 7500, AnnualAmountCents: 72000, MaxQuantity: 20},
		{Code: ProductUnlimited, Name: "Ilimitado", Description: "Capacidade ilimitada de dispositivos na instalação, substituindo as demais assinaturas dela.", UnitCapacity: UnlimitedUnitCapacity, MonthlyAmountCents: 35000, AnnualAmountCents: 336000, MaxQuantity: 1},
	}
}

// ReplacesInstallationSubscriptions indica se a ativação do produto cancela
// automaticamente as demais assinaturas da mesma instalação.
func ReplacesInstallationSubscriptions(product Product) bool {
	return product.Code == ProductUnlimited
}

func FindProduct(code string) (Product, bool) {
	for _, product := range Catalog() {
		if product.Code == code {
			return product, true
		}
	}
	return Product{}, false
}

func ValidBillingCycle(cycle string) bool {
	return cycle == CycleMonthly || cycle == CycleAnnual
}

func PriceKey(productCode, billingCycle string) string {
	return productCode + "." + billingCycle
}

func AmountCents(product Product, billingCycle string, quantity int64) (int64, error) {
	if quantity < 1 || quantity > product.MaxQuantity {
		return 0, fmt.Errorf("quantidade deve estar entre 1 e %d", product.MaxQuantity)
	}
	amount := product.MonthlyAmountCents
	switch billingCycle {
	case CycleMonthly:
	case CycleAnnual:
		amount = product.AnnualAmountCents
	default:
		return 0, errors.New("ciclo de cobrança inválido")
	}
	return amount * quantity, nil
}

func BillingCycleLabel(cycle string) string {
	if cycle == CycleAnnual {
		return "anual"
	}
	return "mensal"
}
