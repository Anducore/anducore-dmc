package httpapi

import (
	"fmt"
	"strconv"
	"time"

	"github.com/superard/anducore-dmc/apps/portal-api/internal/billing"
	"github.com/superard/anducore-dmc/apps/portal-api/internal/store"
)

// Templates transacionais de e-mail em pt-BR e en. O idioma segue a
// preferência persistida da conta (preferred_language); contas antigas ou
// sem preferência recebem pt-BR — idioma juridicamente prevalente.

func accountLanguage(account store.Account) string {
	if account.PreferredLanguage == "en" {
		return "en"
	}
	return "pt-BR"
}

// mailCycleLabel traduz o rótulo de ciclo de cobrança nos e-mails — o
// billing.BillingCycleLabel fixo em pt-BR não serve para mensagens em inglês.
func mailCycleLabel(cycle, lang string) string {
	if lang == "en" {
		if cycle == billing.CycleAnnual {
			return "annual"
		}
		return "monthly"
	}
	return billing.BillingCycleLabel(cycle)
}

func mailEmailVerification(account store.Account, link string) (string, string) {
	if accountLanguage(account) == "en" {
		return "Confirm your e-mail — Anducore DMC",
			"Hello, " + account.DisplayName + ".\n\nConfirm the e-mail for your Anducore DMC account by opening this link:\n\n" + link + "\n\nThe link expires in 24 hours. If you did not create this account, ignore this e-mail."
	}
	return "Confirme seu e-mail — Anducore DMC",
		"Olá, " + account.DisplayName + ".\n\nConfirme o e-mail da sua conta Anducore DMC abrindo este link:\n\n" + link + "\n\nO link expira em 24 horas. Se você não criou esta conta, ignore este e-mail."
}

func mailPasswordReset(account store.Account, link string) (string, string) {
	if accountLanguage(account) == "en" {
		return "Password recovery — Anducore DMC",
			"Hello, " + account.DisplayName + ".\n\nWe received a password recovery request for your Anducore DMC account. Open this link to set a new password:\n\n" + link + "\n\nThe link expires in 30 minutes and can only be used once. If you did not request recovery, ignore this e-mail."
	}
	return "Recuperação de senha — Anducore DMC",
		"Olá, " + account.DisplayName + ".\n\nRecebemos uma solicitação de recuperação de senha da sua conta Anducore DMC. Abra este link para definir uma nova senha:\n\n" + link + "\n\nO link expira em 30 minutos e só pode ser usado uma vez. Se você não solicitou a recuperação, ignore este e-mail."
}

func mailSubscriptionCancelRequested(account store.Account, subscriptionID string) (string, string) {
	if accountLanguage(account) == "en" {
		return "Subscription cancellation — Anducore DMC",
			"Hello, " + account.DisplayName + ".\n\nCancellation of renewal for subscription " + subscriptionID + " has been requested. The contracted capacity remains available until the end of the already paid period.\n\nIf you do not recognize this operation, open the portal and review your account immediately."
	}
	return "Cancelamento de assinatura — Anducore DMC",
		"Olá, " + account.DisplayName + ".\n\nO cancelamento da renovação da assinatura " + subscriptionID + " foi solicitado. A capacidade contratada permanecerá disponível até o fim do período já pago.\n\nSe você não reconhece esta operação, acesse o portal e revise sua conta imediatamente."
}

func mailBillingSubscriptionEvent(account store.Account, eventType, productName, cycleLabel, installationName, portalURL string, capacity int64) (string, string, bool) {
	lang := accountLanguage(account)
	if lang == "en" {
		switch eventType {
		case "subscription.created", "subscription.activated", "subscription.trialing":
			return "Subscription activated — Anducore DMC",
				"Hello, " + account.DisplayName + ".\n\nThe subscription " + productName + " (" + cycleLabel + ") has been activated for installation \"" + installationName + "\". It adds " + strconv.FormatInt(capacity, 10) + " devices to the commercial capacity while active.\n\nThe self-hosted server will reflect the new capacity on the next license renewal. You can follow the status at: " + portalURL + "\n\nThe fiscal receipt for the charge is issued by Paddle separately.", true
		case "subscription.past_due":
			return "Subscription payment failed — Anducore DMC",
				"Hello, " + account.DisplayName + ".\n\nWe could not charge the renewal of subscription " + productName + " (" + cycleLabel + ") for installation \"" + installationName + "\".\n\nThe contracted capacity remains counted during the initial grace period of up to seven days, per the commercial policy, while Paddle performs retries. Update the payment method via the link sent by Paddle or follow the subscription at: " + portalURL + "\n\nAfter the grace period ends without regularization, paid capacity may stop being included in the next license tokens. Your server's data and devices are not deleted by this reduction.", true
		case "subscription.canceled":
			return "Subscription ended — Anducore DMC",
				"Hello, " + account.DisplayName + ".\n\nThe subscription " + productName + " (" + cycleLabel + ") for installation \"" + installationName + "\" has ended. The corresponding paid capacity will no longer be included in the next license tokens renewed by the server.\n\nYou can subscribe again whenever needed at: " + portalURL, true
		default:
			return "", "", false
		}
	}
	switch eventType {
	case "subscription.created", "subscription.activated", "subscription.trialing":
		return "Assinatura ativada — Anducore DMC",
			"Olá, " + account.DisplayName + ".\n\nA assinatura " + productName + " (" + cycleLabel + ") foi ativada para a instalação \"" + installationName + "\". Ela adiciona " + strconv.FormatInt(capacity, 10) + " dispositivos à capacidade comercial enquanto estiver ativa.\n\nO servidor self-hosted refletirá a nova capacidade na próxima renovação de licença. Você pode acompanhar o estado em: " + portalURL + "\n\nO recibo fiscal da cobrança é emitido pelo Paddle separadamente.", true
	case "subscription.past_due":
		return "Falha no pagamento da assinatura — Anducore DMC",
			"Olá, " + account.DisplayName + ".\n\nNão foi possível cobrar a renovação da assinatura " + productName + " (" + cycleLabel + ") da instalação \"" + installationName + "\".\n\nA capacidade contratada permanece considerada durante a tolerância inicial de até sete dias, conforme a política comercial, enquanto o Paddle realiza as retentativas. Atualize o método de pagamento pelo link enviado pelo Paddle ou acompanhe a assinatura em: " + portalURL + "\n\nApós o fim da tolerância sem regularização, a capacidade paga poderá deixar de entrar nos próximos tokens de licença. Os dados e dispositivos do servidor não são apagados por essa redução.", true
	case "subscription.canceled":
		return "Assinatura encerrada — Anducore DMC",
			"Olá, " + account.DisplayName + ".\n\nA assinatura " + productName + " (" + cycleLabel + ") da instalação \"" + installationName + "\" foi encerrada. A capacidade paga correspondente deixará de ser incluída nos próximos tokens de licença renovados pelo servidor.\n\nVocê pode contratar novamente quando necessário em: " + portalURL, true
	default:
		return "", "", false
	}
}

func mailSubscriptionReplacedByUnlimited(account store.Account, productName, cycleLabel, installationName, portalURL string) (string, string) {
	if accountLanguage(account) == "en" {
		return "Subscription replaced by the Unlimited plan — Anducore DMC",
			"Hello, " + account.DisplayName + ".\n\nBecause the Unlimited subscription was activated for installation \"" + installationName + "\", the subscription " + productName + " (" + cycleLabel + ") for the same installation has been scheduled for cancellation at the end of the already paid period, as announced before purchase. There will be no further charges for that subscription after the current period.\n\nThe installation capacity becomes unlimited and no longer depends on the previous packs. You can follow the status at: " + portalURL
	}
	return "Assinatura substituída pelo plano Ilimitado — Anducore DMC",
		"Olá, " + account.DisplayName + ".\n\nComo a assinatura Ilimitado foi ativada para a instalação \"" + installationName + "\", a assinatura " + productName + " (" + cycleLabel + ") da mesma instalação foi agendada para cancelamento ao fim do período já pago, conforme o aviso apresentado antes da compra. Não haverá novas cobranças dessa assinatura após o período vigente.\n\nA capacidade da instalação passa a ser ilimitada e não depende mais dos pacotes anteriores. Você pode acompanhar o estado em: " + portalURL
}

func mailInstallationAction(account store.Account, installation store.Installation, action, reason string) (string, string) {
	if accountLanguage(account) == "en" {
		actionEN := action
		switch action {
		case "revogada":
			actionEN = "revoked"
		case "migrada":
			actionEN = "migrated"
		}
		return "Installation change — Anducore DMC",
			"Hello, " + account.DisplayName + ".\n\nThe installation \"" + installation.Name + "\" (" + installation.ID + ") was " + actionEN + " on the Anducore DMC portal.\n\nReason provided: " + reason + "\n\nIf you do not recognize this operation, open the portal, change your password and review the account immediately."
	}
	return "Alteração em instalação — Anducore DMC",
		"Olá, " + account.DisplayName + ".\n\nA instalação \"" + installation.Name + "\" (" + installation.ID + ") foi " + action + " no portal Anducore DMC.\n\nMotivo informado: " + reason + "\n\nSe você não reconhece esta operação, acesse o portal, altere sua senha e revise a conta imediatamente."
}

func mailPromoRedemption(account store.Account, installation store.Installation, redemption store.PromoRedemption) (string, string) {
	expires := time.UnixMilli(redemption.ExpiresAt).UTC().Format("2006-01-02 15:04 UTC")
	benefit := promoProductLabel(redemption.ProductCode)
	capacityText := fmt.Sprintf("%d dispositivos", redemption.Capacity)
	if redemption.ProductCode == billing.ProductUnlimited {
		capacityText = "ilimitada"
	}
	if accountLanguage(account) == "en" {
		capacityText = fmt.Sprintf("%d devices", redemption.Capacity)
		if redemption.ProductCode == billing.ProductUnlimited {
			capacityText = "unlimited"
		}
		return "[Anducore DMC] Promotional grant redeemed",
			"Hello, " + account.DisplayName + ".\n\nA promotional grant has been redeemed on your Anducore commercial account:\n\nBenefit: " + benefit + "\nInstallation: " + installation.Name + " (" + installation.ID + ")\nGranted capacity: " + capacityText + "\nValid until: " + expires + "\n\nThe capacity enters the next license token issued or renewed for the installation — no action on the server is needed. If you do not recognize this redemption, contact support.\n\n— Anducore Team"
	}
	return "[Anducore DMC] Concessão promocional resgatada",
		"Olá, " + account.DisplayName + ".\n\nUma concessão promocional foi resgatada na sua conta comercial Anducore:\n\nBenefício: " + benefit + "\nInstalação: " + installation.Name + " (" + installation.ID + ")\nCapacidade concedida: " + capacityText + "\nVálida até: " + expires + "\n\nA capacidade entra no próximo token de licença emitido ou renovado para a instalação — nenhuma ação no servidor é necessária. Se você não reconhece este resgate, contate o suporte.\n\n— Equipe Anducore"
}
